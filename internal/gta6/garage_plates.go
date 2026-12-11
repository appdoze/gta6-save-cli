package gta6

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"strings"

	"gta6-save-cli/internal/joaat"
	"gta6-save-cli/internal/jsav"
)

// vehRecordTLV describes one trailing TLV section (Tags 2..9) after Tag 1 in a block 0x7e56d644 vehicle record.
type vehRecordTLV struct {
	Tag    uint32
	Offset int // offset of payload data (12 bytes after TLV header)
	Length int
	Flags  uint32
}

// parseVehicleRecordLayout parses a game-authentic block 0x7e56d644 binary vehicle customisation blob,
// returning its Tag-1 word list, all trailing TLV sections (before 0xFFFFFFFF), and the 12-byte terminator.
func parseVehicleRecordLayout(blob []byte) ([]uint32, []vehRecordTLV, error) {
	if len(blob) < 54 {
		return nil, nil, fmt.Errorf("vehicle payload too short (%d bytes)", len(blob))
	}
	u32 := func(off int) uint32 {
		return binary.LittleEndian.Uint32(blob[off : off+4])
	}
	if int(u32(0)) != len(blob) || u32(4) != 0 || u32(8) != 10 || u32(12) != 1 || u32(26) != 1 {
		return nil, nil, fmt.Errorf("unsupported vehicle payload header")
	}
	partsSize := int(u32(30))
	partsCount := int(u32(38))
	if partsCount < 0 || partsSize != 4+partsCount*4 || 38+partsSize > len(blob)-12 {
		return nil, nil, fmt.Errorf("invalid vehicle payload parts length")
	}
	words := make([]uint32, partsCount)
	for i := 0; i < partsCount; i++ {
		words[i] = u32(42 + i*4)
	}
	p := 38 + partsSize
	seen := make(map[uint32]bool)
	var tlvs []vehRecordTLV
	for p+12 <= len(blob) {
		tag := u32(p)
		length := int(u32(p + 4))
		flags := u32(p + 8)
		if tag == 0xffffffff {
			if p+12 != len(blob) {
				return nil, nil, fmt.Errorf("trailing bytes after vehicle payload terminator")
			}
			return words, tlvs, nil
		}
		if length < 0 || seen[tag] || p+12+length > len(blob)-12 {
			return nil, nil, fmt.Errorf("corrupt vehicle payload TLV section 0x%08x", tag)
		}
		seen[tag] = true
		tlvs = append(tlvs, vehRecordTLV{
			Tag:    tag,
			Offset: p + 12,
			Length: length,
			Flags:  flags,
		})
		p += 12 + length
	}
	return nil, nil, fmt.Errorf("vehicle payload missing terminator")
}

// recordSetWords replaces the Tag-1 word list in a block 0x7e56d644 vehicle record, recalculating
// total record length [0:4], TLV-1 byte length [30:34], and word count [38:42], preserving every
// other header byte, trailing TLV (Tags 2..9 including Tag 7 plate), and 12-byte terminator byte-for-byte
// (port of Save Garage v1.57.0 engine/garage.py:1905-1929 record_set_words).
func recordSetWords(blob []byte, newWords []uint32) ([]byte, error) {
	oldWords, oldTLVs, err := parseVehicleRecordLayout(blob)
	if err != nil {
		return nil, err
	}
	if len(newWords) > 0xffff {
		return nil, fmt.Errorf("vehicle record word count %d exceeds uint16 max", len(newWords))
	}
	same := len(oldWords) == len(newWords)
	if same {
		for i := range oldWords {
			if oldWords[i] != newWords[i] {
				same = false
				break
			}
		}
	}
	if same {
		out := make([]byte, len(blob))
		copy(out, blob)
		return out, nil
	}

	tailStart := 42 + 4*len(oldWords)
	shift := 4 * (len(newWords) - len(oldWords))
	out := make([]byte, 0, len(blob)+shift)
	out = append(out, blob[:42]...)
	var wbuf [4]byte
	for _, w := range newWords {
		binary.LittleEndian.PutUint32(wbuf[:], w)
		out = append(out, wbuf[:]...)
	}
	out = append(out, blob[tailStart:]...)
	binary.LittleEndian.PutUint32(out[0:4], uint32(len(out)))
	binary.LittleEndian.PutUint32(out[30:34], uint32(4*len(newWords)+4))
	binary.LittleEndian.PutUint32(out[38:42], uint32(len(newWords)))

	// Strict round-trip readback verification (matches Save Garage record_set_words verify_failed guard)
	gotWords, gotTLVs, err := parseVehicleRecordLayout(out)
	if err != nil || len(gotWords) != len(newWords) || len(gotTLVs) != len(oldTLVs) {
		return nil, fmt.Errorf("vehicle record word rewrite failed readback verification")
	}
	for i := range newWords {
		if gotWords[i] != newWords[i] {
			return nil, fmt.Errorf("vehicle record word mismatch at %d after rewrite", i)
		}
	}
	if !bytes.Equal(out[4:26], blob[4:26]) || !bytes.Equal(out[len(out)-12:], blob[len(blob)-12:]) {
		return nil, fmt.Errorf("vehicle record header/terminator mutated unexpectedly")
	}
	for i := range oldTLVs {
		a, b := oldTLVs[i], gotTLVs[i]
		if a.Tag != b.Tag || a.Length != b.Length || a.Flags != b.Flags || b.Offset != a.Offset+shift ||
			!bytes.Equal(blob[a.Offset:a.Offset+a.Length], out[b.Offset:b.Offset+b.Length]) {
			return nil, fmt.Errorf("vehicle record TLV 0x%08x corrupted after word rewrite", a.Tag)
		}
	}
	return out, nil
}

// recordDropWords strips any Tag-1 words present in drop from a block 0x7e56d644 vehicle record,
// returning the rewritten blob and the number of stripped words
// (port of Save Garage v1.57.0 engine/garage.py:1880-1902 record_drop_words).
func recordDropWords(blob []byte, drop map[uint32]bool) ([]byte, int, error) {
	words, _, err := parseVehicleRecordLayout(blob)
	if err != nil {
		return nil, 0, err
	}
	keep := make([]uint32, 0, len(words))
	dropped := 0
	for _, w := range words {
		if drop[w] {
			dropped++
			continue
		}
		keep = append(keep, w)
	}
	if dropped == 0 {
		out := make([]byte, len(blob))
		copy(out, blob)
		return out, 0, nil
	}
	res, err := recordSetWords(blob, keep)
	if err != nil {
		return nil, 0, err
	}
	return res, dropped, nil
}

// plateDesignWordInfo maps every car/bike plate design word (188 words across 94 designs) to its design and kind.
var plateDesignWordKind = func() map[uint32]string {
	m := make(map[uint32]string, len(allPlateDesigns)*2)
	for _, d := range allPlateDesigns {
		m[d.CarWord] = "car"
		m[d.BikeWord] = "bike"
	}
	return m
}()

// ListPlateDesigns returns all 94 GTA VI license plate designs (38 shop-sold + 56 specialty/state/military/service/dealer).
func ListPlateDesigns() []PlateDesign {
	out := make([]PlateDesign, len(allPlateDesigns))
	copy(out, allPlateDesigns)
	return out
}

// ResolvePlateDesign resolves a plate design by 8-hex design ID, car/bike word hash, exact name, or unique substring.
func ResolvePlateDesign(query string) (PlateDesign, error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return PlateDesign{}, fmt.Errorf("plate design query is empty")
	}
	qLower := strings.ToLower(q)
	qHex := strings.TrimPrefix(strings.TrimPrefix(qLower, "$"), "0x")
	if h, err := joaat.ParseHash(q); err == nil {
		for _, d := range allPlateDesigns {
			if d.CarWord == h || d.BikeWord == h || d.ID == qHex {
				return d, nil
			}
		}
	}
	for _, d := range allPlateDesigns {
		if strings.ToLower(d.ID) == qHex || strings.ToLower(d.Name) == qLower {
			return d, nil
		}
	}
	var matches []PlateDesign
	for _, d := range allPlateDesigns {
		if strings.Contains(strings.ToLower(d.Name), qLower) || strings.Contains(strings.ToLower(d.Group), qLower) {
			matches = append(matches, d)
		}
	}
	if len(matches) == 1 {
		return matches[0], nil
	}
	if len(matches) > 1 {
		names := make([]string, 0, 5)
		for i, m := range matches {
			if i >= 5 {
				names = append(names, fmt.Sprintf("... (%d total)", len(matches)))
				break
			}
			names = append(names, fmt.Sprintf("%s (%s)", m.Name, m.ID))
		}
		return PlateDesign{}, fmt.Errorf("ambiguous plate design %q matched %d designs: %s", query, len(matches), strings.Join(names, ", "))
	}
	return PlateDesign{}, fmt.Errorf("unknown plate design %q (run `garage --list-plate-designs` to see all 94 designs)", query)
}

// SetVehiclePlateDesign sets the license plate background design word (slot plate_front_rear) in Tag 1
// for garage vehicle vehIdx inside block 0x7e56d644 and recomputes its IEEE CRC-32 checksum.
// Non-shop designs (56 specialty/state/military/service/dealer plates) require allowExperimental = true.
// Port of Save Garage v1.57.0 engine/garageplatedesigns.py + engine/garage.py.
func SetVehiclePlateDesign(raw []byte, vehIdx int, designQuery string, allowExperimental bool) ([]byte, string, error) {
	design, err := ResolvePlateDesign(designQuery)
	if err != nil {
		return nil, "", err
	}
	if !design.Shop && !allowExperimental {
		return nil, "", fmt.Errorf("plate design %q (%s) is not sold in the in-game mod shop (pass --allow-experimental to apply non-shop designs)", design.Name, design.Group)
	}

	c, err := jsav.Parse(raw)
	if err != nil {
		return nil, "", err
	}
	inv, ok, err := c.DecodeBlock(BlockInventory)
	if err != nil || !ok {
		return nil, "", fmt.Errorf("inventory block 0xd3f59a5e missing")
	}
	if err := checkInventoryNotDamaged(inv); err != nil {
		return nil, "", err
	}
	containers, _ := inv["$0x789bdd41"].([]any)
	if len(containers) == 0 {
		return nil, "", fmt.Errorf("primary inventory missing")
	}
	vsub, ok := containers[0].(map[string]any)["$0x6ebbccb1"].(map[string]any)
	if !ok {
		return nil, "", fmt.Errorf("vehicle sub-table $0x6ebbccb1 missing")
	}
	models := extractUint32Data(vsub["$0xbe8e255c"])
	carIDs := extractUint32Data(vsub["$0xd65b1f97"])
	altIDs := extractUint32Data(vsub["$0x6a775761"])
	if vehIdx < 0 || vehIdx >= len(models) {
		return nil, "", fmt.Errorf("vehicle index %d out of range (0..%d)", vehIdx, len(models)-1)
	}
	var wantID1, wantID2 uint32
	if vehIdx < len(carIDs) {
		wantID1 = carIDs[vehIdx]
	}
	if vehIdx < len(altIDs) {
		wantID2 = altIDs[vehIdx]
	}

	pBody, ok, err := c.DecodeBlock(BlockVehPayloads)
	if err != nil || !ok {
		return nil, "", fmt.Errorf("vehicle payload block 0x7e56d644 missing")
	}
	list, _ := pBody["$0x74b31be3"].([]any)
	matchIdx := -1
	var matchElem map[string]any
	var blobInts []int64
	for i, rawElem := range list {
		em, ok := rawElem.(map[string]any)
		if !ok {
			continue
		}
		k2, _ := asUint32(em["$0x1b60404d"])
		if (wantID1 != 0 && k2 == wantID1) || (wantID2 != 0 && k2 == wantID2) {
			b := extractInt64Data(em["$0x08ccb621"])
			if len(b) >= 54 {
				matchIdx = i
				matchElem = em
				blobInts = b
				break
			}
		}
	}
	if matchIdx < 0 {
		return nil, "", fmt.Errorf("vehicle #%d (%s) has no linked payload in 0x7e56d644", vehIdx, vehicleDisplayName(models[vehIdx]))
	}

	blob := make([]byte, len(blobInts))
	for i, v := range blobInts {
		blob[i] = byte(v & 0xff)
	}
	words, _, err := parseVehicleRecordLayout(blob)
	if err != nil {
		return nil, "", fmt.Errorf("vehicle #%d payload: %w", vehIdx, err)
	}

	// Detect car vs bike plate word from any existing plate_front_rear word in Tag 1 (default: car).
	kind := "car"
	for _, w := range words {
		if k, ok := plateDesignWordKind[w]; ok {
			kind = k
			break
		}
	}
	targetWord := design.CarWord
	if kind == "bike" {
		targetWord = design.BikeWord
	}

	// Replace first existing plate design word in place (dropping any duplicates), or append if none present.
	newWords := make([]uint32, 0, len(words)+1)
	replaced := false
	for _, w := range words {
		if _, isDesign := plateDesignWordKind[w]; isDesign {
			if !replaced {
				newWords = append(newWords, targetWord)
				replaced = true
			}
			continue
		}
		newWords = append(newWords, w)
	}
	if !replaced {
		newWords = append(newWords, targetWord)
	}

	newBlob, err := recordSetWords(blob, newWords)
	if err != nil {
		return nil, "", fmt.Errorf("vehicle #%d plate design rewrite: %w", vehIdx, err)
	}

	newInts := make([]int64, len(newBlob))
	for i, b := range newBlob {
		newInts[i] = int64(b)
	}
	newCRC := crc32.ChecksumIEEE(newBlob)
	oldCRC, _ := asInt64(matchElem["$0x5405a4f4"])
	var crcVal int64 = int64(newCRC)
	if oldCRC < 0 && newCRC >= 0x80000000 {
		crcVal = int64(int32(newCRC))
	}

	blkBytes, _ := c.BlockBytes(BlockVehPayloads)
	ent, _ := c.ResolveBlock(fmt.Sprintf("0x%08x", BlockVehPayloads))
	cur := blkBytes
	dataPath := jsav.ExpandBlockPath(ent, cur, fmt.Sprintf("$0x74b31be3.%d.$0x08ccb621.$data", matchIdx))
	cur, _, _, err = jsav.EditJSONPath(cur, dataPath, formatInt64ArrayJSON(newInts), false)
	if err != nil {
		return nil, "", err
	}
	crcPath := jsav.ExpandBlockPath(ent, cur, fmt.Sprintf("$0x74b31be3.%d.$0x5405a4f4", matchIdx))
	cur, _, _, err = jsav.EditJSONPath(cur, crcPath, fmt.Sprintf("%d", crcVal), false)
	if err != nil {
		return nil, "", err
	}
	rebuilt, err := c.ReplaceBlocks(map[uint32][]byte{BlockVehPayloads: cur})
	if err != nil {
		return nil, "", err
	}
	seenNote := ""
	if !seenPlateDesignWords[targetWord] {
		seenNote = ", never seen in a game save"
	}
	msg := fmt.Sprintf("vehicle #%d (%s) plate design -> %q (%s, %s word 0x%08x, CRC32 0x%08x%s) [experimental]",
		vehIdx, vehicleDisplayName(models[vehIdx]), design.Name, design.Group, kind, targetWord, newCRC, seenNote)
	return rebuilt, msg, nil
}

// VehicleTrunkSize returns the Save Garage v1.57.0 game-authentic trunk size (2, 4, 6, or 10 slots)
// for a vehicle model/item hash, or 0 if no trunk size is known (e.g. motorcycles/aircraft/boats).
func VehicleTrunkSize(modelHash, itemHash uint32) int {
	if sz, ok := vehicleTrunkSizeByModel[modelHash]; ok {
		return sz
	}
	if itemHash != 0 && itemHash != modelHash {
		if sz, ok := vehicleTrunkSizeByModel[itemHash]; ok {
			return sz
		}
	}
	return 0
}
