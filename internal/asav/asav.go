package asav

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/bits"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"

	"gta6-save-cli/internal/jsav"
)

// ASAV container layout verified against Save Garage engine/xboxsave.py:31-56, 76-86
// (ported from gta6-ps5-to-victory src/asav.rs).
const (
	HeaderSize                = 0x170 // 368 bytes (xboxsave.py:76)
	HeaderChecksumSeed        = uint32(0x4BF672ED)
	FlagEncrypted             = uint32(0x80)  // offset 0x10 (xboxsave.py:79)
	FlagIntegrity             = uint32(0x100) // offset 0x10 (xboxsave.py:79)
	StoryFlags                = FlagEncrypted | FlagIntegrity
	StoryKind                 = uint32(1)
	StoryMode                 = uint32(3)
	TrailerSize               = 32              // 32-byte integrity trailer (xboxsave.py:77)
	PlatformPS5               = uint32(1)       // ASAV version 1 = PS5 (xboxsave.py:82)
	PlatformXbox              = uint32(2)       // ASAV version 2 = Xbox Series (xboxsave.py:82)
	XboxSaveGameHeaderSize    = 0x128           // 296-byte Xbox "Save Game Header" blob (xboxsave.py:92)
	XboxSaveGameHeaderVersion = uint32(6)       // SGH_VERSION = 6 (xboxsave.py:92)
	AutosaveSlot              = "SARC0015"      // PS5 Autosave slot name (xboxsave.py:86)
	PS5AutosaveSize           = 2 * 1024 * 1024 // Fixed 2 MiB PS5 memory.dat file size (xboxsave.py:87)
	AutosaveMaxJSAVLen        = 2080000         // Max JSAV size for Autosave (savedit.py:32)

	offVersion  = 0x04
	offKind     = 0x08
	offMode     = 0x0C
	offFlags    = 0x10
	offHdrSize  = 0x14
	offClear    = 0x18 // 0x170 + raw LZ4 block length (before PKCS#7 padding)
	offDecoded  = 0x1C // 0x170 + JSAV length
	offTime     = 0x20 // u64 UTC seconds
	offTitle    = 0x28 // UTF-16LE title (up to 0x128)
	offSlot     = 0x128
	offAutosave = 0x150
	offList     = 0x154 // SAVEDATA_LIST_PARAM (xboxsave.py:85)
	offChecksum = 0x160 // signed-byte JOAAT seeded 0x4BF672ED of header[0:0x170] with [0x160:0x164] zeroed
	offEnd      = 0x168 // 0x170 + len(ciphertext) + 32
)

// Info describes a Layer-2 Rockstar ASAV save container header.
type Info struct {
	File            string `json:"file,omitempty"`
	Magic           string `json:"magic"`
	Version         uint32 `json:"version"`
	Kind            uint32 `json:"kind"`
	Mode            uint32 `json:"mode"`
	Flags           uint32 `json:"flags"`
	Encrypted       bool   `json:"encrypted"`
	Integrity       bool   `json:"integrity"`
	Compressed      bool   `json:"compressed"`
	HeaderSize      uint32 `json:"header_size"`
	StoredLength    uint32 `json:"stored_length"`
	TotalFileSize   int    `json:"total_file_size"`
	JSAVSize        uint32 `json:"uncompressed_jsav_size"`
	Timestamp       uint64 `json:"timestamp"`
	Title           string `json:"title"`
	Slot            string `json:"slot"`
	HeaderChecksum  string `json:"header_checksum"`
	ChecksumOK      bool   `json:"checksum_ok"`
	HeaderSizeField uint32 `json:"header_size_field"`
	SHA256          string `json:"sha256"`
}

// Keys holds user-supplied Layer-2 cryptographic keys (NEVER embedded in this repo).
// Supports either Save Garage / gta6_save_tool.py pre-absorbed SHA-256 HMAC states
// (InnerState + OuterState, 8 uint32 words each) OR a standard HMACKey.
type Keys struct {
	AESKey     []byte
	AESIV      []byte
	HMACKey    []byte
	InnerState []uint32
	OuterState []uint32
}

// JOAATSigned computes Jenkins one-at-a-time over signed bytes (bytes > 127 sign-extended to int32),
// matching GTA VI and Save Garage engine/xboxsave.py:106-116.
func JOAATSigned(data []byte, seed uint32) uint32 {
	x := seed
	for _, b := range data {
		x += uint32(int32(int8(b)))
		x += x << 10
		x ^= x >> 6
	}
	x += x << 3
	x ^= x >> 11
	x += x << 15
	return x
}

// HeaderChecksum computes the ASAV header checksum at offset 0x160
// (Save Garage engine/xboxsave.py:118-122).
func HeaderChecksum(raw []byte) uint32 {
	var h [HeaderSize]byte
	copy(h[:], raw[:HeaderSize])
	h[offChecksum+0] = 0
	h[offChecksum+1] = 0
	h[offChecksum+2] = 0
	h[offChecksum+3] = 0
	return JOAATSigned(h[:], HeaderChecksumSeed)
}

// Inspect parses an ASAV header without requiring any decryption keys.
func Inspect(raw []byte) (*Info, error) {
	if len(raw) < HeaderSize {
		return nil, fmt.Errorf("file too small to be an ASAV container (%d < %d bytes)", len(raw), HeaderSize)
	}
	if !bytes.Equal(raw[0:4], []byte("ASAV")) {
		return nil, fmt.Errorf("invalid ASAV magic %q (expected \"ASAV\")", string(raw[0:4]))
	}
	ver := binary.LittleEndian.Uint32(raw[offVersion : offVersion+4])
	kind := binary.LittleEndian.Uint32(raw[offKind : offKind+4])
	mode := binary.LittleEndian.Uint32(raw[offMode : offMode+4])
	flags := binary.LittleEndian.Uint32(raw[offFlags : offFlags+4])
	hdrSize := binary.LittleEndian.Uint32(raw[offHdrSize : offHdrSize+4])
	clearLen := binary.LittleEndian.Uint32(raw[offClear : offClear+4])
	decodedLen := binary.LittleEndian.Uint32(raw[offDecoded : offDecoded+4])
	ts := binary.LittleEndian.Uint64(raw[offTime : offTime+8])
	hdrCsum := binary.LittleEndian.Uint32(raw[offChecksum : offChecksum+4])
	totalField := binary.LittleEndian.Uint32(raw[offEnd : offEnd+4])

	var jsavSz uint32
	if decodedLen > hdrSize {
		jsavSz = decodedLen - hdrSize
	}

	encrypted := (flags & FlagEncrypted) != 0
	integrity := (flags & FlagIntegrity) != 0
	// Story saves (mode == 3, flags == 0x180) always store a raw LZ4 block of the JSAV (xboxsave.py:34-37, 483).
	compressed := mode == StoryMode || (clearLen > hdrSize && decodedLen > hdrSize && clearLen != decodedLen)
	csumOK := hdrSize == HeaderSize && hdrCsum == HeaderChecksum(raw)

	sum := sha256.Sum256(raw)
	return &Info{
		Magic:           "ASAV",
		Version:         ver,
		Kind:            kind,
		Mode:            mode,
		Flags:           flags,
		Encrypted:       encrypted,
		Integrity:       integrity,
		Compressed:      compressed,
		HeaderSize:      hdrSize,
		StoredLength:    clearLen,
		TotalFileSize:   len(raw),
		JSAVSize:        jsavSz,
		Timestamp:       ts,
		Title:           decodeUTF16LEZ(raw[offTitle:offSlot]),
		Slot:            decodeASCIIZ(raw[offSlot:offAutosave]),
		HeaderChecksum:  fmt.Sprintf("0x%08x", hdrCsum),
		ChecksumOK:      csumOK,
		HeaderSizeField: totalField,
		SHA256:          hex.EncodeToString(sum[:]),
	}, nil
}

// LoadKeyFile reads user-supplied Layer-2 AES/IV/HMAC keys from either:
//  1. Save Garage JSON: {"key":"<hex>", "counter":"<hex>", "inner":["..."], "outer":["..."]}
//  2. Legacy JSON:      {"aes_key":"<hex>", "aes_iv":"<hex>", "hmac_key":"<hex>"}
//  3. Text/Python key file (e.g. gta6_save_tool.py SAVE_KEY/INITIAL_COUNTER/INNER_STATE/OUTER_STATE; never executed).
func LoadKeyFile(path string) (Keys, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Keys{}, err
	}
	trimmed := bytes.TrimSpace(data)
	var k Keys
	if len(trimmed) > 0 && trimmed[0] == '{' {
		var raw struct {
			AESKey  string   `json:"aes_key"`
			AESIV   string   `json:"aes_iv"`
			HMACKey string   `json:"hmac_key"`
			Key     string   `json:"key"`
			Counter string   `json:"counter"`
			Inner   []string `json:"inner"`
			Outer   []string `json:"outer"`
		}
		if err := json.Unmarshal(trimmed, &raw); err != nil {
			return Keys{}, fmt.Errorf("parse key JSON: %w", err)
		}
		keyHex := strings.TrimSpace(raw.AESKey)
		if keyHex == "" {
			keyHex = strings.TrimSpace(raw.Key)
		}
		ivHex := strings.TrimSpace(raw.AESIV)
		if ivHex == "" {
			ivHex = strings.TrimSpace(raw.Counter)
		}
		var err1, err2, err3 error
		k.AESKey, err1 = hex.DecodeString(keyHex)
		k.AESIV, err2 = hex.DecodeString(ivHex)
		if strings.TrimSpace(raw.HMACKey) != "" {
			k.HMACKey, err3 = hex.DecodeString(strings.TrimSpace(raw.HMACKey))
		}
		if err1 != nil || err2 != nil || err3 != nil {
			return Keys{}, fmt.Errorf("invalid hex in key file")
		}
		if len(raw.Inner) > 0 || len(raw.Outer) > 0 {
			var errI, errO error
			k.InnerState, errI = parseHexWords(raw.Inner)
			k.OuterState, errO = parseHexWords(raw.Outer)
			if errI != nil || errO != nil || len(k.InnerState) != 8 || len(k.OuterState) != 8 {
				return Keys{}, fmt.Errorf("inner/outer states must each contain 8 hex uint32 words")
			}
		}
	} else {
		txt := string(data)
		findHex := func(pat string) []byte {
			re := regexp.MustCompile(pat)
			m := re.FindStringSubmatch(txt)
			if len(m) < 2 {
				return nil
			}
			b, err := hex.DecodeString(strings.ReplaceAll(m[1], " ", ""))
			if err != nil {
				return nil
			}
			return b
		}
		findWords := func(name string) []uint32 {
			re := regexp.MustCompile(`(?m)^` + name + `\s*=\s*\(([^)]*)\)`)
			m := re.FindStringSubmatch(txt)
			if len(m) < 2 {
				return nil
			}
			wre := regexp.MustCompile(`0[xX]([0-9a-fA-F]{1,8})\b`)
			matches := wre.FindAllStringSubmatch(m[1], -1)
			if len(matches) != 8 {
				return nil
			}
			out := make([]uint32, 8)
			for i, wm := range matches {
				v, err := strconv.ParseUint(wm[1], 16, 32)
				if err != nil {
					return nil
				}
				out[i] = uint32(v)
			}
			return out
		}
		k.AESKey = findHex(`(?i)(?:SAVE_KEY|AES_KEY|KEY)\s*=\s*(?:bytes\.fromhex\(\s*)?["']([0-9a-fA-F ]{32,64})["']`)
		k.AESIV = findHex(`(?i)(?:INITIAL_COUNTER|AES_IV|IV)\s*=\s*(?:bytes\.fromhex\(\s*)?["']([0-9a-fA-F ]{32})["']`)
		k.HMACKey = findHex(`(?i)(?:HMAC_KEY|TAG_KEY)\s*=\s*(?:bytes\.fromhex\(\s*)?["']([0-9a-fA-F ]{32,128})["']`)
		k.InnerState = findWords("INNER_STATE")
		k.OuterState = findWords("OUTER_STATE")
	}
	if len(k.AESKey) != 16 && len(k.AESKey) != 24 && len(k.AESKey) != 32 {
		return Keys{}, fmt.Errorf("key file must supply a 16/24/32-byte aes_key (got %d bytes)", len(k.AESKey))
	}
	if len(k.AESIV) != 16 {
		return Keys{}, fmt.Errorf("key file must supply a 16-byte aes_iv/counter (got %d bytes)", len(k.AESIV))
	}
	return k, nil
}

func parseHexWords(ws []string) ([]uint32, error) {
	out := make([]uint32, len(ws))
	for i, w := range ws {
		s := strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(w), "0x"), "0X")
		v, err := strconv.ParseUint(s, 16, 32)
		if err != nil {
			return nil, err
		}
		out[i] = uint32(v)
	}
	return out, nil
}

// SaveTag computes the 32-byte ASAV integrity trailer over header + ciphertext
// using either pre-absorbed SHA-256 HMAC states (Save Garage engine/xboxsave.py:308-317)
// or a raw HMAC-SHA256 key.
func SaveTag(keys Keys, covered []byte) ([]byte, error) {
	if len(keys.InnerState) == 8 && len(keys.OuterState) == 8 {
		inner := sha256Resume(keys.InnerState, covered)
		return sha256Resume(keys.OuterState, inner), nil
	}
	if len(keys.HMACKey) > 0 {
		mac := hmac.New(sha256.New, keys.HMACKey)
		mac.Write(covered)
		return mac.Sum(nil), nil
	}
	return nil, fmt.Errorf("ASAV integrity trailer requires hmac_key or inner/outer SHA-256 states")
}

// Decrypt decrypts and decompresses an ASAV container into validated JSAV bytes using user-supplied keys.
// Pipeline (Save Garage engine/xboxsave.py:466-487):
//  1. Verify header size (0x170) and header checksum at 0x160
//  2. Verify 32-byte integrity trailer (when FlagIntegrity is set)
//  3. AES-256-CTR decrypt + PKCS#7 unpad (when FlagEncrypted is set)
//  4. Verify clear length matches header[0x18]
//  5. Raw LZ4 block decompress (when Compressed) + verify decoded length matches header[0x1C]
//  6. Validate resulting payload is a valid JSAV container
func Decrypt(raw []byte, keys Keys) ([]byte, *Info, error) {
	info, err := Inspect(raw)
	if err != nil {
		return nil, nil, err
	}
	if info.HeaderSize != HeaderSize {
		return nil, info, fmt.Errorf("unsupported ASAV header size %d (expected %d)", info.HeaderSize, HeaderSize)
	}
	if !info.ChecksumOK {
		return nil, info, fmt.Errorf("ASAV header checksum mismatch at 0x160 (got %s, expected 0x%08x)", info.HeaderChecksum, HeaderChecksum(raw))
	}
	end := int(info.HeaderSizeField)
	if end == 0 {
		end = len(raw)
	}
	if end > len(raw) {
		return nil, info, fmt.Errorf("ASAV truncated: header says %d bytes, file has %d", end, len(raw))
	}
	trailer := 0
	if info.Integrity {
		trailer = TrailerSize
	}
	if end < HeaderSize+trailer {
		return nil, info, fmt.Errorf("ASAV payload truncated")
	}
	payload := raw[HeaderSize : end-trailer]
	if trailer == TrailerSize {
		expected, err := SaveTag(keys, raw[:end-trailer])
		if err != nil {
			return nil, info, err
		}
		if !hmac.Equal(expected, raw[end-trailer:end]) {
			return nil, info, fmt.Errorf("ASAV integrity trailer verification failed (wrong key or corrupt file)")
		}
	}

	plain := make([]byte, len(payload))
	copy(plain, payload)
	if info.Encrypted {
		if len(plain) == 0 || len(plain)%aes.BlockSize != 0 {
			return nil, info, fmt.Errorf("ASAV encrypted payload length %d is not a multiple of 16", len(plain))
		}
		blk, err := aes.NewCipher(keys.AESKey)
		if err != nil {
			return nil, info, err
		}
		cipher.NewCTR(blk, keys.AESIV).XORKeyStream(plain, plain)
		unpadded, err := unpadPKCS7(plain)
		if err != nil {
			return nil, info, fmt.Errorf("ASAV PKCS#7 unpad failed (wrong key or corrupt payload): %w", err)
		}
		plain = unpadded
	}
	if info.StoredLength > HeaderSize && HeaderSize+len(plain) != int(info.StoredLength) {
		return nil, info, fmt.Errorf("ASAV packed length mismatch: got %d, header 0x18 says %d", len(plain), int(info.StoredLength)-HeaderSize)
	}
	if info.Compressed {
		decomp, err := DecompressLZ4Block(plain, int(info.JSAVSize))
		if err != nil {
			return nil, info, fmt.Errorf("ASAV LZ4 decompress: %w", err)
		}
		if info.JSAVSize > 0 && len(decomp) != int(info.JSAVSize) {
			return nil, info, fmt.Errorf("ASAV unpacked JSAV length mismatch: got %d, header 0x1C says %d", len(decomp), info.JSAVSize)
		}
		plain = decomp
	}
	if _, err := jsav.Parse(plain); err != nil {
		return nil, info, fmt.Errorf("decrypted ASAV content is not a valid JSAV save: %w", err)
	}
	return plain, info, nil
}

// Encrypt validates jsavBytes, compresses, PKCS#7-pads, AES-CTR encrypts, recomputes the 0x160 header
// checksum, and appends the 32-byte integrity trailer (Save Garage engine/xboxsave.py:490-522).
func Encrypt(jsavBytes, templateASAV []byte, keys Keys) ([]byte, error) {
	if _, err := jsav.Parse(jsavBytes); err != nil {
		return nil, fmt.Errorf("refusing to pack non-JSAV input into ASAV: %w", err)
	}
	info, err := Inspect(templateASAV)
	if err != nil {
		return nil, fmt.Errorf("template ASAV: %w", err)
	}
	if info.HeaderSize != HeaderSize {
		return nil, fmt.Errorf("unsupported template ASAV header size %d", info.HeaderSize)
	}
	// R6: Refuse oversized Autosave JSAV (>2,080,000 bytes; Save Garage engine/savedit.py:32).
	if info.Slot == AutosaveSlot && len(jsavBytes) > AutosaveMaxJSAVLen {
		return nil, fmt.Errorf("autosave (%s) JSAV size %d exceeds maximum %d bytes", info.Slot, len(jsavBytes), AutosaveMaxJSAVLen)
	}

	clearBytes := jsavBytes
	if info.Compressed {
		clearBytes = CompressLZ4Block(jsavBytes)
	}

	payload := clearBytes
	if info.Encrypted {
		padded := padPKCS7(clearBytes, aes.BlockSize)
		blk, err := aes.NewCipher(keys.AESKey)
		if err != nil {
			return nil, err
		}
		ct := make([]byte, len(padded))
		cipher.NewCTR(blk, keys.AESIV).XORKeyStream(ct, padded)
		payload = ct
	}

	trailer := 0
	if info.Integrity {
		trailer = TrailerSize
	}
	totalLen := HeaderSize + len(payload) + trailer
	if info.Slot == AutosaveSlot && info.Version == 1 && totalLen > PS5AutosaveSize {
		return nil, fmt.Errorf("autosave (%s) container size %d exceeds PS5 2 MiB (%d byte) slot", info.Slot, totalLen, PS5AutosaveSize)
	}
	out := make([]byte, totalLen)
	copy(out[:HeaderSize], templateASAV[:HeaderSize])
	// R5: Update save timestamp at 0x20 to max(now, oldTimestamp) so Continue loads the newly edited save,
	// BEFORE computing the 0x160 header checksum and integrity trailer.
	oldTS := binary.LittleEndian.Uint64(out[offTime : offTime+8])
	nowTS := uint64(time.Now().Unix())
	if nowTS < oldTS {
		nowTS = oldTS
	}
	binary.LittleEndian.PutUint64(out[offTime:offTime+8], nowTS)
	// Header 0x18 stores 0x170 + clear (raw LZ4) length BEFORE PKCS#7 padding (xboxsave.py:37, 516).
	binary.LittleEndian.PutUint32(out[offClear:offClear+4], uint32(HeaderSize+len(clearBytes)))
	binary.LittleEndian.PutUint32(out[offDecoded:offDecoded+4], uint32(HeaderSize+len(jsavBytes)))
	binary.LittleEndian.PutUint32(out[offEnd:offEnd+4], uint32(totalLen))
	// Recompute header checksum at 0x160 BEFORE computing the integrity trailer (xboxsave.py:493-496).
	binary.LittleEndian.PutUint32(out[offChecksum:offChecksum+4], HeaderChecksum(out[:HeaderSize]))
	copy(out[HeaderSize:HeaderSize+len(payload)], payload)

	if trailer == TrailerSize {
		tag, err := SaveTag(keys, out[:HeaderSize+len(payload)])
		if err != nil {
			return nil, err
		}
		copy(out[HeaderSize+len(payload):], tag)
	}

	// R7: PS5 Autosave (SARC0015 / memory.dat, version 1) is always a fixed 2 MiB file;
	// keep whatever bytes the original template held past the container end (or zeros)
	// (Save Garage engine/xboxsave.py:547-554, to_ps5_autosave_file).
	if info.Slot == AutosaveSlot && info.Version == 1 {
		paddedFile := make([]byte, PS5AutosaveSize)
		copy(paddedFile, out)
		if len(templateASAV) >= PS5AutosaveSize && len(out) < PS5AutosaveSize {
			copy(paddedFile[len(out):], templateASAV[len(out):PS5AutosaveSize])
		}
		return paddedFile, nil
	}
	return out, nil
}

// joaatSignedSeed computes Jenkins one-at-a-time over signed bytes with an explicit seed
// (Save Garage engine/xboxsave.py:106-115, ported from gta6-ps5-to-victory).
func joaatSignedSeed(data []byte, seed uint32) uint32 {
	h := seed
	for _, b := range data {
		h += uint32(int32(int8(b)))
		h += h << 10
		h ^= h >> 6
	}
	h += h << 3
	h ^= h >> 11
	h += h << 15
	return h
}

// Convert converts a GTA VI story ASAV container 1-to-1 between PS5 (version 1) and Xbox Series (version 2)
// (Save Garage engine/xboxsave.py:524-554, ported from MIT Noamb15/gta6-ps5-to-victory).
// The ciphertext stays bit-for-bit identical; only version (+0x04), header checksum (+0x160), integrity trailer,
// and PS5 autosave 2 MiB padding change. Self-verifies by decrypting the output and matching the inner JSAV.
func Convert(raw []byte, keys Keys, targetVersion uint32) ([]byte, *Info, error) {
	if targetVersion != PlatformPS5 && targetVersion != PlatformXbox {
		return nil, nil, fmt.Errorf("target ASAV platform version must be 1 (ps5) or 2 (xbox), got %d", targetVersion)
	}
	beforeJSAV, info, err := Decrypt(raw, keys)
	if err != nil {
		return nil, nil, fmt.Errorf("source ASAV validation failed: %w", err)
	}
	if info.Kind != StoryKind || info.Mode != StoryMode || info.Flags != StoryFlags {
		return nil, nil, fmt.Errorf("only encrypted+integrity story saves (kind=1 mode=3 flags=0x180) can be converted (got kind=%d mode=%d flags=0x%x)", info.Kind, info.Mode, info.Flags)
	}
	logicalEnd := int(info.HeaderSizeField)
	if logicalEnd < HeaderSize+aes.BlockSize+TrailerSize || logicalEnd > len(raw) {
		return nil, nil, fmt.Errorf("invalid source ASAV logical end %d (file len %d)", logicalEnd, len(raw))
	}
	ct := raw[HeaderSize : logicalEnd-TrailerSize]
	out := make([]byte, logicalEnd)
	copy(out[:HeaderSize], raw[:HeaderSize])
	binary.LittleEndian.PutUint32(out[offVersion:offVersion+4], targetVersion)
	binary.LittleEndian.PutUint32(out[offEnd:offEnd+4], uint32(logicalEnd))
	binary.LittleEndian.PutUint32(out[offChecksum:offChecksum+4], HeaderChecksum(out[:HeaderSize]))
	copy(out[HeaderSize:logicalEnd-TrailerSize], ct)

	tag, err := SaveTag(keys, out[:logicalEnd-TrailerSize])
	if err != nil {
		return nil, nil, err
	}
	copy(out[logicalEnd-TrailerSize:], tag)

	// PS5 Autosave (SARC0015 / memory.dat) is always padded to 2 MiB; Xbox blobs end at logicalEnd (xboxsave.py:526-527, 547-554).
	if targetVersion == PlatformPS5 && info.Slot == AutosaveSlot {
		if len(out) > PS5AutosaveSize {
			return nil, nil, fmt.Errorf("converted autosave (%d bytes) exceeds PS5 2 MiB (%d bytes) limit", len(out), PS5AutosaveSize)
		}
		padded := make([]byte, PS5AutosaveSize)
		copy(padded, out)
		out = padded
	}

	// Self-verify the converted container decodes back to the exact same JSAV bytes!
	afterJSAV, afterInfo, err := Decrypt(out, keys)
	if err != nil {
		return nil, nil, fmt.Errorf("converted ASAV failed self-verification: %w", err)
	}
	if afterInfo.Version != targetVersion || !bytes.Equal(afterJSAV, beforeJSAV) {
		return nil, nil, fmt.Errorf("converted ASAV payload mismatch after round-trip verification")
	}
	return out, afterInfo, nil
}

func sghChain(b []byte) uint32 {
	ranges := [][2]int{
		{0x10, 0x18},
		{0x24, 0x124},
		{0x18, 0x1C},
		{0x1C, 0x20},
		{0x20, 0x24},
		{0x08, 0x0C},
	}
	var x uint32
	for _, r := range ranges {
		x = joaatSignedSeed(b[r[0]:r[1]], x)
	}
	return x
}

// BuildXboxSaveGameHeader builds the 296-byte (0x128) Xbox "Save Game Header" blob from an Xbox (version=2)
// story ASAV container (Save Garage engine/xboxsave.py:557-580, ported from MIT Noamb15/gta6-ps5-to-victory).
func BuildXboxSaveGameHeader(xboxASAV []byte) ([]byte, error) {
	info, err := Inspect(xboxASAV)
	if err != nil {
		return nil, err
	}
	if !info.ChecksumOK || info.Version != PlatformXbox || int(info.HeaderSizeField) != len(xboxASAV) {
		return nil, fmt.Errorf("Save Game Header requires an exact-length Xbox (version=2) ASAV container (got version=%d len=%d end=%d checksum_ok=%v)", info.Version, len(xboxASAV), info.HeaderSizeField, info.ChecksumOK)
	}
	b := make([]byte, XboxSaveGameHeaderSize)
	binary.LittleEndian.PutUint32(b[0x00:0x04], XboxSaveGameHeaderVersion)
	binary.LittleEndian.PutUint32(b[0x04:0x08], uint32(len(xboxASAV)))
	binary.LittleEndian.PutUint32(b[0x08:0x0C], joaatSignedSeed(xboxASAV, 0))
	copy(b[0x10:0x18], xboxASAV[offTime:offTime+8])
	copy(b[0x18:0x1C], xboxASAV[offList:offList+4])
	copy(b[0x1C:0x24], xboxASAV[offClear:offClear+8])
	copy(b[0x24:0x124], xboxASAV[offTitle:offSlot])
	binary.LittleEndian.PutUint32(b[0x0C:0x10], sghChain(b))
	return b, nil
}

// VerifyXboxSaveGameHeader returns true iff blob is the exact 296-byte Save Game Header for xboxASAV.
func VerifyXboxSaveGameHeader(blob, xboxASAV []byte) bool {
	want, err := BuildXboxSaveGameHeader(xboxASAV)
	if err != nil {
		return false
	}
	return bytes.Equal(blob, want)
}

// FIPS 180-4 SHA-256 constants and block compression from an arbitrary 8-word state
// (matching Save Garage engine/xboxsave.py:271-313).
var sha256K = [64]uint32{
	0x428a2f98, 0x71374491, 0xb5c0fbcf, 0xe9b5dba5, 0x3956c25b, 0x59f111f1, 0x923f82a4, 0xab1c5ed5,
	0xd807aa98, 0x12835b01, 0x243185be, 0x550c7dc3, 0x72be5d74, 0x80deb1fe, 0x9bdc06a7, 0xc19bf174,
	0xe49b69c1, 0xefbe4786, 0x0fc19dc6, 0x240ca1cc, 0x2de92c6f, 0x4a7484aa, 0x5cb0a9dc, 0x76f988da,
	0x983e5152, 0xa831c66d, 0xb00327c8, 0xbf597fc7, 0xc6e00bf3, 0xd5a79147, 0x06ca6351, 0x14292967,
	0x27b70a85, 0x2e1b2138, 0x4d2c6dfc, 0x53380d13, 0x650a7354, 0x766a0abb, 0x81c2c92e, 0x92722c85,
	0xa2bfe8a1, 0xa81a664b, 0xc24b8b70, 0xc76c51a3, 0xd192e819, 0xd6990624, 0xf40e3585, 0x106aa070,
	0x19a4c116, 0x1e376c08, 0x2748774c, 0x34b0bcb5, 0x391c0cb3, 0x4ed8aa4a, 0x5b9cca4f, 0x682e6ff3,
	0x748f82ee, 0x78a5636f, 0x84c87814, 0x8cc70208, 0x90befffa, 0xa4506ceb, 0xbef9a3f7, 0xc67178f2,
}

func sha256Resume(state []uint32, message []byte) []byte {
	total := uint64(64 + len(message))
	padZeros := int((55 - (total % 64) + 64) % 64)
	buf := make([]byte, len(message)+1+padZeros+8)
	copy(buf, message)
	buf[len(message)] = 0x80
	binary.BigEndian.PutUint64(buf[len(buf)-8:], total*8)

	a0, b0, c0, d0 := state[0], state[1], state[2], state[3]
	e0, f0, g0, h0 := state[4], state[5], state[6], state[7]
	var w [64]uint32
	for off := 0; off < len(buf); off += 64 {
		for i := 0; i < 16; i++ {
			w[i] = binary.BigEndian.Uint32(buf[off+i*4 : off+i*4+4])
		}
		for i := 16; i < 64; i++ {
			x, y := w[i-15], w[i-2]
			s0 := bits.RotateLeft32(x, -7) ^ bits.RotateLeft32(x, -18) ^ (x >> 3)
			s1 := bits.RotateLeft32(y, -17) ^ bits.RotateLeft32(y, -19) ^ (y >> 10)
			w[i] = w[i-16] + s0 + w[i-7] + s1
		}
		a, b, c, d, e, f, g, h := a0, b0, c0, d0, e0, f0, g0, h0
		for i := 0; i < 64; i++ {
			S1 := bits.RotateLeft32(e, -6) ^ bits.RotateLeft32(e, -11) ^ bits.RotateLeft32(e, -25)
			ch := g ^ (e & (f ^ g))
			t1 := h + S1 + ch + sha256K[i] + w[i]
			S0 := bits.RotateLeft32(a, -2) ^ bits.RotateLeft32(a, -13) ^ bits.RotateLeft32(a, -22)
			maj := (a & b) | (c & (a | b))
			t2 := S0 + maj
			h, g, f, e, d, c, b, a = g, f, e, d+t1, c, b, a, t1+t2
		}
		a0 += a
		b0 += b
		c0 += c
		d0 += d
		e0 += e
		f0 += f
		g0 += g
		h0 += h
	}
	out := make([]byte, 32)
	binary.BigEndian.PutUint32(out[0:4], a0)
	binary.BigEndian.PutUint32(out[4:8], b0)
	binary.BigEndian.PutUint32(out[8:12], c0)
	binary.BigEndian.PutUint32(out[12:16], d0)
	binary.BigEndian.PutUint32(out[16:20], e0)
	binary.BigEndian.PutUint32(out[20:24], f0)
	binary.BigEndian.PutUint32(out[24:28], g0)
	binary.BigEndian.PutUint32(out[28:32], h0)
	return out
}

func padPKCS7(b []byte, blockSize int) []byte {
	pad := blockSize - (len(b) % blockSize)
	out := make([]byte, len(b)+pad)
	copy(out, b)
	for i := len(b); i < len(out); i++ {
		out[i] = byte(pad)
	}
	return out
}

func unpadPKCS7(b []byte) ([]byte, error) {
	if len(b) == 0 || len(b)%aes.BlockSize != 0 {
		return nil, fmt.Errorf("invalid padded length %d", len(b))
	}
	pad := int(b[len(b)-1])
	if pad == 0 || pad > aes.BlockSize || pad > len(b) {
		return nil, fmt.Errorf("invalid PKCS7 pad %d", pad)
	}
	for i := len(b) - pad; i < len(b); i++ {
		if int(b[i]) != pad {
			return nil, fmt.Errorf("inconsistent PKCS7 padding")
		}
	}
	return b[:len(b)-pad], nil
}

func decodeUTF16LEZ(b []byte) string {
	var u16 []uint16
	for i := 0; i+1 < len(b); i += 2 {
		v := binary.LittleEndian.Uint16(b[i : i+2])
		if v == 0 {
			break
		}
		u16 = append(u16, v)
	}
	return string(utf16.Decode(u16))
}

func decodeASCIIZ(b []byte) string {
	idx := bytes.IndexByte(b, 0)
	if idx >= 0 {
		b = b[:idx]
	}
	return strings.TrimSpace(string(b))
}
