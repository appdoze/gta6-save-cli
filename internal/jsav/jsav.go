package jsav

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// BlockEntry describes one indexed JSON save block inside a Rockstar JSAV v3 container.
type BlockEntry struct {
	Index    int    `json:"index"`
	Kind     string `json:"kind"` // "code" or "script"
	KindIdx  int    `json:"kind_index"`
	Hash     string `json:"hash"`
	HashU32  uint32 `json:"-"`
	Flag1    uint32 `json:"-"`
	Flag2    uint32 `json:"-"`
	Offset   uint32 `json:"offset"`
	Length   uint32 `json:"length"`
	OuterKey string `json:"outer_key,omitempty"`
}

// Container is a parsed in-memory Rockstar JSAV v3 container.
type Container struct {
	Raw         []byte
	Version     uint32
	CodeCount   int
	ScriptCount int
	JSONStart   int
	JSONEnd     int
	Aligned16   bool
	Entries     []BlockEntry
	byHash      map[uint32]int
}

// Report summarizes a JSAV container header and its indexed blocks.
type Report struct {
	File             string       `json:"file"`
	Version          uint32       `json:"version"`
	SizeBytes        int          `json:"size_bytes"`
	Aligned16        bool         `json:"aligned_16"`
	SHA256           string       `json:"sha256"`
	JSONOffset       int          `json:"json_offset"`
	JSONLength       int          `json:"json_length"`
	CodeBlockCount   int          `json:"code_block_count"`
	ScriptBlockCount int          `json:"script_block_count"`
	Blocks           []BlockEntry `json:"blocks"`
}

// EditResult summarizes a surgical single-block JSAV edit.
type EditResult struct {
	File        string `json:"file"`
	Block       string `json:"block"`
	BlockHash   string `json:"block_hash"`
	Path        string `json:"path"`
	OldValue    any    `json:"old_value"`
	NewValue    any    `json:"new_value"`
	OldBlockLen uint32 `json:"old_block_len"`
	NewBlockLen uint32 `json:"new_block_len"`
	SizeDelta   int64  `json:"size_delta"`
	OldFileSize int    `json:"old_file_size"`
	NewFileSize int    `json:"new_file_size"`
	Applied     bool   `json:"applied"`
	BackupPath  string `json:"backup_path,omitempty"`
	SHA256      string `json:"sha256,omitempty"`
}

// Parse validates and parses a Rockstar JSAV byte slice.
func Parse(raw []byte) (*Container, error) {
	if len(raw) < 16 {
		return nil, fmt.Errorf("file too small to be a JSAV container (%d bytes)", len(raw))
	}
	if !bytes.Equal(raw[0:4], []byte("JSAV")) {
		if bytes.Equal(raw[0:4], []byte("ASAV")) {
			return nil, fmt.Errorf("file is a Layer-2 encrypted ASAV container (decode with `gta6lab asav-decrypt` or GarlicSaves first)")
		}
		return nil, fmt.Errorf("invalid JSAV magic %q (expected \"JSAV\")", string(raw[0:4]))
	}
	ver := binary.LittleEndian.Uint32(raw[4:8])
	codeCount := int(binary.LittleEndian.Uint32(raw[8:12]))
	scriptCount := int(binary.LittleEndian.Uint32(raw[12:16]))
	total := codeCount + scriptCount
	if codeCount < 0 || scriptCount < 0 || total == 0 || total > 100000 {
		return nil, fmt.Errorf("unreasonable JSAV block counts (code=%d, script=%d)", codeCount, scriptCount)
	}
	tableEnd := 16 + total*20
	padHdr := (16 - (tableEnd % 16)) % 16
	jsonStart := tableEnd + padHdr
	if jsonStart >= len(raw) {
		return nil, fmt.Errorf("JSAV index table exceeds file length (%d >= %d)", jsonStart, len(raw))
	}

	jsonEnd := len(raw)
	for jsonEnd > jsonStart && raw[jsonEnd-1] == 0 {
		jsonEnd--
	}
	if jsonEnd <= jsonStart || raw[jsonStart] != '{' || raw[jsonEnd-1] != '}' {
		return nil, fmt.Errorf("JSAV JSON body boundaries invalid (start=%d, end=%d)", jsonStart, jsonEnd)
	}

	entries := make([]BlockEntry, total)
	byHash := make(map[uint32]int, total)
	pos := 16
	for i := 0; i < total; i++ {
		h := binary.LittleEndian.Uint32(raw[pos : pos+4])
		f1 := binary.LittleEndian.Uint32(raw[pos+4 : pos+8])
		f2 := binary.LittleEndian.Uint32(raw[pos+8 : pos+12])
		off := binary.LittleEndian.Uint32(raw[pos+12 : pos+16])
		ln := binary.LittleEndian.Uint32(raw[pos+16 : pos+20])
		pos += 20

		if int(off) < jsonStart || int(off)+int(ln) > jsonEnd || ln < 2 {
			return nil, fmt.Errorf("JSAV block %d (0x%08x) out of bounds: off=%d len=%d (json %d..%d)", i, h, off, ln, jsonStart, jsonEnd)
		}
		if raw[off] != '{' || raw[off+ln-1] != '}' {
			return nil, fmt.Errorf("JSAV block %d (0x%08x) does not delimit a JSON object", i, h)
		}
		kind := "code"
		kIdx := i
		if i >= codeCount {
			kind = "script"
			kIdx = i - codeCount
		}
		entries[i] = BlockEntry{
			Index:    i,
			Kind:     kind,
			KindIdx:  kIdx,
			Hash:     fmt.Sprintf("0x%08x", h),
			HashU32:  h,
			Flag1:    f1,
			Flag2:    f2,
			Offset:   off,
			Length:   ln,
			OuterKey: peekFirstObjectKey(raw[off : off+ln]),
		}
		byHash[h] = i
	}
	return &Container{
		Raw:         raw,
		Version:     ver,
		CodeCount:   codeCount,
		ScriptCount: scriptCount,
		JSONStart:   jsonStart,
		JSONEnd:     jsonEnd,
		Aligned16:   len(raw)%16 == 0,
		Entries:     entries,
		byHash:      byHash,
	}, nil
}

// BlockBytes returns the exact raw JSON slice of the block with hash h.
func (c *Container) BlockBytes(h uint32) ([]byte, bool) {
	idx, ok := c.byHash[h]
	if !ok {
		return nil, false
	}
	e := c.Entries[idx]
	return c.Raw[e.Offset : e.Offset+e.Length], true
}

// DecodeBlock decodes one block's unwrapped body using json.Number for exact 64-bit integers.
func (c *Container) DecodeBlock(h uint32) (map[string]any, bool, error) {
	slice, ok := c.BlockBytes(h)
	if !ok {
		return nil, false, nil
	}
	dec := json.NewDecoder(bytes.NewReader(slice))
	dec.UseNumber()
	var root map[string]any
	if err := dec.Decode(&root); err != nil {
		return nil, true, fmt.Errorf("decode block 0x%08x: %w", h, err)
	}
	return UnwrapBlock(root), true, nil
}

// UnwrapBlock strips the standard {outerKey: {$hash: {...}}} wrapper around a JSAV block.
func UnwrapBlock(root map[string]any) map[string]any {
	if len(root) != 1 {
		return root
	}
	for _, v := range root {
		outer, ok := v.(map[string]any)
		if !ok {
			return root
		}
		if len(outer) == 1 {
			for _, v2 := range outer {
				if inner, ok2 := v2.(map[string]any); ok2 {
					return inner
				}
			}
		}
		return outer
	}
	return root
}

// ReplaceBlocks surgically replaces one or more blocks (keyed by block uint32 hash)
// while keeping every untouched block and separator byte-for-byte identical,
// recalculating every downstream index-table offset, preserving 16-byte alignment,
// and self-verifying the rebuilt container + full JSON validity.
func (c *Container) ReplaceBlocks(replacements map[uint32][]byte) ([]byte, error) {
	if len(replacements) == 0 {
		out := make([]byte, len(c.Raw))
		copy(out, c.Raw)
		return out, nil
	}
	// Validate replacement blocks are valid JSON objects
	for h, rep := range replacements {
		if _, ok := c.byHash[h]; !ok {
			return nil, fmt.Errorf("cannot replace missing JSAV block 0x%08x", h)
		}
		tr := bytes.TrimSpace(rep)
		if len(tr) < 2 || tr[0] != '{' || tr[len(tr)-1] != '}' || !json.Valid(tr) {
			return nil, fmt.Errorf("replacement for block 0x%08x is not a valid JSON object", h)
		}
	}
	byIdx := make(map[int][]byte, len(replacements))
	for i, e := range c.Entries {
		if rep, ok := replacements[e.HashU32]; ok {
			byIdx[i] = rep
		}
	}
	return c.ReplaceBlocksByIndex(byIdx)
}

// ReplaceBlocksByIndex splices one or more modified block bodies by exact table position (flat index),
// so duplicate block hashes never overwrite the wrong block (G21), preserving exact Save Garage
// jsav_padding (`2 + (-(body_end + 2)) % 16`, 2..17 zero bytes) and never shrinking below len(c.Raw) (G4).
func (c *Container) ReplaceBlocksByIndex(replacements map[int][]byte) ([]byte, error) {
	for idx, rep := range replacements {
		if idx < 0 || idx >= len(c.Entries) {
			return nil, fmt.Errorf("block index %d out of range (0..%d)", idx, len(c.Entries)-1)
		}
		tr := bytes.TrimSpace(rep)
		if len(tr) < 2 || tr[0] != '{' || tr[len(tr)-1] != '}' || !json.Valid(tr) {
			return nil, fmt.Errorf("replacement for block #%d is not a valid JSON object", idx)
		}
	}
	var jsonBuf bytes.Buffer
	newOffsets := make([]uint32, len(c.Entries))
	newLengths := make([]uint32, len(c.Entries))
	cursor := c.JSONStart
	for i, e := range c.Entries {
		// Copy verbatim gap before this block
		if int(e.Offset) > cursor {
			jsonBuf.Write(c.Raw[cursor:e.Offset])
		}
		newOffsets[i] = uint32(c.JSONStart + jsonBuf.Len())
		if rep, ok := replacements[i]; ok {
			tr := bytes.TrimSpace(rep)
			jsonBuf.Write(tr)
			newLengths[i] = uint32(len(tr))
		} else {
			jsonBuf.Write(c.Raw[e.Offset : e.Offset+e.Length])
			newLengths[i] = e.Length
		}
		cursor = int(e.Offset + e.Length)
	}
	if cursor < c.JSONEnd {
		jsonBuf.Write(c.Raw[cursor:c.JSONEnd])
	}

	if !json.Valid(jsonBuf.Bytes()) {
		return nil, fmt.Errorf("rebuilt JSAV JSON body failed validation")
	}

	totalLen := c.JSONStart + jsonBuf.Len()
	if c.Aligned16 {
		// G4: Match Save Garage engine/money.py:153-158 jsav_padding:
		// a NUL byte plus 1..16 padding zeros to the next 16-byte boundary (2..17 zero bytes total),
		// and never shrink below original len(c.Raw) (min_len).
		totalLen += 2
		if rem := totalLen % 16; rem != 0 {
			totalLen += 16 - rem
		}
		if totalLen < len(c.Raw) {
			totalLen = len(c.Raw)
		}
	}
	out := make([]byte, totalLen)
	// Copy original header + header padding verbatim
	copy(out[:c.JSONStart], c.Raw[:c.JSONStart])
	// Patch index table offsets & lengths
	pos := 16
	for i := range c.Entries {
		binary.LittleEndian.PutUint32(out[pos+12:pos+16], newOffsets[i])
		binary.LittleEndian.PutUint32(out[pos+16:pos+20], newLengths[i])
		pos += 20
	}
	copy(out[c.JSONStart:], jsonBuf.Bytes())

	// Self-verify the rebuilt container!
	if _, err := Parse(out); err != nil {
		return nil, fmt.Errorf("rebuilt JSAV failed self-verification: %w", err)
	}
	return out, nil
}

// ResolveBlock selects one block by hash ("0x029bbf82"), "code:N", "script:N", or flat index.
func (c *Container) ResolveBlock(sel string) (BlockEntry, error) {
	s := strings.TrimSpace(sel)
	if s == "" {
		return BlockEntry{}, fmt.Errorf("block selector is required (e.g. 0x029bbf82, code:0, script:0)")
	}
	low := strings.ToLower(s)
	if strings.HasPrefix(low, "code:") {
		n, err := strconv.Atoi(low[5:])
		if err != nil || n < 0 || n >= c.CodeCount {
			return BlockEntry{}, fmt.Errorf("code block index %q out of range (0..%d)", s, c.CodeCount-1)
		}
		return c.Entries[n], nil
	}
	if strings.HasPrefix(low, "script:") {
		n, err := strconv.Atoi(low[7:])
		if err != nil || n < 0 || n >= c.ScriptCount {
			return BlockEntry{}, fmt.Errorf("script block index %q out of range (0..%d)", s, c.ScriptCount-1)
		}
		return c.Entries[c.CodeCount+n], nil
	}
	hexStr := strings.TrimPrefix(strings.TrimPrefix(low, "$"), "0x")
	if len(hexStr) == 8 {
		if h, err := strconv.ParseUint(hexStr, 16, 32); err == nil {
			if idx, ok := c.byHash[uint32(h)]; ok {
				return c.Entries[idx], nil
			}
			return BlockEntry{}, fmt.Errorf("JSAV block hash 0x%08x not found", uint32(h))
		}
	}
	if n, err := strconv.Atoi(s); err == nil && n >= 0 && n < len(c.Entries) {
		return c.Entries[n], nil
	}
	return BlockEntry{}, fmt.Errorf("unrecognized block selector %q", sel)
}

// InspectBytes builds a Report for raw JSAV bytes, optionally filtered by substring/hash.
func InspectBytes(raw []byte, label, findText string) (*Report, error) {
	c, err := Parse(raw)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(raw)
	needle := strings.ToLower(strings.TrimSpace(findText))
	blocks := make([]BlockEntry, 0, len(c.Entries))
	for _, e := range c.Entries {
		if needle != "" {
			slice := raw[e.Offset : e.Offset+e.Length]
			if !strings.Contains(strings.ToLower(e.Hash), needle) &&
				!strings.Contains(strings.ToLower(string(slice)), needle) {
				continue
			}
		}
		blocks = append(blocks, e)
	}
	return &Report{
		File:             label,
		Version:          c.Version,
		SizeBytes:        len(raw),
		Aligned16:        c.Aligned16,
		SHA256:           hex.EncodeToString(sum[:]),
		JSONOffset:       c.JSONStart,
		JSONLength:       c.JSONEnd - c.JSONStart,
		CodeBlockCount:   c.CodeCount,
		ScriptBlockCount: c.ScriptCount,
		Blocks:           blocks,
	}, nil
}

// ExpandBlockPath automatically prefixes shorthand paths like "$0x2e4a1cda" to "$outer.$hash.$0x2e4a1cda".
func ExpandBlockPath(e BlockEntry, blockBytes []byte, dotPath string) string {
	if dotPath == "" {
		return ""
	}
	if e.OuterKey == "" {
		return dotPath
	}
	if strings.HasPrefix(dotPath, e.OuterKey+".") || dotPath == e.OuterKey {
		return dotPath
	}
	hashKey := "$" + e.Hash
	if strings.HasPrefix(dotPath, hashKey+".") || dotPath == hashKey {
		return e.OuterKey + "." + dotPath
	}
	// Verify e.OuterKey.hashKey exists inside blockBytes before auto-prefixing
	if _, err := locatePathSpan(blockBytes, []string{e.OuterKey, hashKey}); err == nil {
		return e.OuterKey + "." + hashKey + "." + dotPath
	}
	return e.OuterKey + "." + dotPath
}

// EditBlock performs a surgical JSON edit on one block of Target (dry-run unless apply==true).
func EditBlock(t Target, blockSel, dotPath, valueJSON string, createMissing, apply bool) (*EditResult, error) {
	raw, err := ReadTarget(t)
	if err != nil {
		return nil, err
	}
	c, err := Parse(raw)
	if err != nil {
		return nil, err
	}
	e, err := c.ResolveBlock(blockSel)
	if err != nil {
		return nil, err
	}
	blockBytes := raw[e.Offset : e.Offset+e.Length]
	fullPath := ExpandBlockPath(e, blockBytes, dotPath)
	newBlock, oldVal, newVal, err := EditJSONPathStrict(blockBytes, fullPath, valueJSON, createMissing)
	if err != nil {
		return nil, err
	}
	rebuilt, err := c.ReplaceBlocksByIndex(map[int][]byte{e.Index: newBlock})
	if err != nil {
		return nil, err
	}
	res := &EditResult{
		File:        t.Display(),
		Block:       fmt.Sprintf("%s:%d", e.Kind, e.KindIdx),
		BlockHash:   e.Hash,
		Path:        fullPath,
		OldValue:    oldVal,
		NewValue:    newVal,
		OldBlockLen: e.Length,
		NewBlockLen: uint32(len(newBlock)),
		SizeDelta:   int64(len(newBlock)) - int64(e.Length),
		OldFileSize: len(raw),
		NewFileSize: len(rebuilt),
		Applied:     apply,
	}
	if apply {
		bak, err := WriteTarget(t, rebuilt)
		if err != nil {
			return nil, err
		}
		sum := sha256.Sum256(rebuilt)
		res.BackupPath = bak
		res.SHA256 = hex.EncodeToString(sum[:])
	}
	return res, nil
}

// GetBlock reads a JSON value from one block of Target.
func GetBlock(t Target, blockSel, dotPath string) (string, error) {
	raw, err := ReadTarget(t)
	if err != nil {
		return "", err
	}
	c, err := Parse(raw)
	if err != nil {
		return "", err
	}
	e, err := c.ResolveBlock(blockSel)
	if err != nil {
		return "", err
	}
	blockBytes := raw[e.Offset : e.Offset+e.Length]
	fullPath := ExpandBlockPath(e, blockBytes, dotPath)
	return GetJSONPath(blockBytes, fullPath)
}

func peekFirstObjectKey(b []byte) string {
	i := skipWS(b, 1)
	if i >= len(b) || b[i] != '"' {
		return ""
	}
	end, err := scanStringEnd(b, i)
	if err != nil {
		return ""
	}
	var key string
	if err := json.Unmarshal(b[i:end], &key); err != nil {
		return ""
	}
	return key
}
