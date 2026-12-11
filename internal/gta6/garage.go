package gta6

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"hash/crc32"
	"sort"
	"strings"

	"gta6-save-cli/internal/jsav"
)

// VehicleDonor is a portable JSON export of one garage vehicle row and its optional binary payload.
type VehicleDonor struct {
	ModelHash   string         `json:"model_hash"`
	Name        string         `json:"name"`
	Plate       string         `json:"plate,omitempty"`
	RowFields   map[string]any `json:"row_fields"`
	PayloadElem map[string]any `json:"payload_elem,omitempty"`
}

// ListGarage returns all garage vehicles (with resolved names, plates, and aircraft risk flags).
func ListGarage(raw []byte) ([]VehicleEntry, error) {
	rep, err := Inspect(raw, "", true)
	if err != nil {
		return nil, err
	}
	return rep.Inventory.Vehicles, nil
}

// locateVehiclePlateTag parses the binary vehicle customisation blob TLV layout and returns
// the exact byte offset and length of section Tag 7 (license plate, length 8).
// Works for both garage-stored and street-saved vehicles regardless of trailing sections.
func locateVehiclePlateTag(blob []byte) (int, int, error) {
	if len(blob) < 54 {
		return 0, 0, fmt.Errorf("vehicle payload too short (%d bytes)", len(blob))
	}
	u32 := func(off int) uint32 {
		return binary.LittleEndian.Uint32(blob[off : off+4])
	}
	if int(u32(0)) != len(blob) || u32(4) != 0 || u32(8) != 10 || u32(12) != 1 || u32(26) != 1 {
		return 0, 0, fmt.Errorf("unsupported vehicle payload header")
	}
	partsSize := int(u32(30))
	partsCount := int(u32(38))
	if partsSize != 4+partsCount*4 || 38+partsSize > len(blob)-12 {
		return 0, 0, fmt.Errorf("invalid vehicle payload parts length")
	}
	p := 38 + partsSize
	seen := make(map[uint32]bool)
	for p+12 <= len(blob) {
		tag := u32(p)
		length := int(u32(p + 4))
		if tag == 0xffffffff {
			if p+12 != len(blob) {
				return 0, 0, fmt.Errorf("trailing bytes after vehicle payload terminator")
			}
			return 0, 0, fmt.Errorf("vehicle payload has no Tag 7 plate section")
		}
		if seen[tag] || p+12+length > len(blob) {
			return 0, 0, fmt.Errorf("corrupt vehicle payload TLV section 0x%08x", tag)
		}
		seen[tag] = true
		if tag == 7 {
			return p + 12, length, nil
		}
		p += 12 + length
	}
	return 0, 0, fmt.Errorf("vehicle payload missing terminator")
}

// extractVehicleBlobPlate extracts the trimmed ASCII plate string from a vehicle binary blob using TLV Tag 7.
func extractVehicleBlobPlate(blob []byte) (string, bool) {
	off, ln, err := locateVehiclePlateTag(blob)
	if err != nil || ln != 8 {
		return "", false
	}
	plateBytes := make([]byte, 8)
	for i := 0; i < 8; i++ {
		b := blob[off+i]
		if b == 0 {
			b = ' '
		}
		if b < 32 || b > 126 {
			return "", false
		}
		plateBytes[i] = b
	}
	plate := strings.TrimSpace(string(plateBytes))
	return plate, plate != ""
}

// formatPS5Plate validates and formats a GTA VI PS5 license plate using the game's
// 3-character + 2-space + 3-character layout (positions 3..4 sit behind the plate center logo; G19).
// Accepts either "AAA  BBB" (8 chars with spaces at indices 3..4) or 6 chars "AAABBB" (auto-spaced).
func formatPS5Plate(plateText string) (string, error) {
	s := strings.ToUpper(strings.TrimSpace(plateText))
	isAlnum := func(ch byte) bool {
		return (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9')
	}
	if len(s) == 6 {
		for i := 0; i < 6; i++ {
			if !isAlnum(s[i]) {
				return "", fmt.Errorf("license plate must use A-Z and 0-9 in format 'AAA  BBB' (3 chars, 2 spaces, 3 chars; got %q)", plateText)
			}
		}
		return s[:3] + "  " + s[3:], nil
	}
	if len(s) == 8 && s[3] == ' ' && s[4] == ' ' {
		for _, idx := range []int{0, 1, 2, 5, 6, 7} {
			if !isAlnum(s[idx]) {
				return "", fmt.Errorf("license plate must use A-Z and 0-9 in format 'AAA  BBB' (3 chars, 2 spaces, 3 chars; got %q)", plateText)
			}
		}
		return s, nil
	}
	return "", fmt.Errorf("license plate must be 3 characters, 2 spaces, then 3 characters (e.g. 'GTA  LAB' or 6-char 'GTALAB'; middle 2 positions are hidden behind the plate logo; got %q)", plateText)
}

// SetVehiclePlate updates the 8-byte ASCII license plate at TLV Tag 7 for garage vehicle vehIdx
// inside block 0x7e56d644 AND recomputes its CRC-32 checksum ($0x5405a4f4).
func SetVehiclePlate(raw []byte, vehIdx int, plateText string) ([]byte, string, error) {
	padded, err := formatPS5Plate(plateText)
	if err != nil {
		return nil, "", err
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
		return nil, "", fmt.Errorf("vehicle #%d (%s) has no linked custom plate payload in 0x7e56d644", vehIdx, vehicleDisplayName(models[vehIdx]))
	}

	blob := make([]byte, len(blobInts))
	for i, v := range blobInts {
		blob[i] = byte(v & 0xff)
	}
	// Save Garage v1.57.0 PS5 Pro fix (6 Dec 2026): strip any fixed plate_text part word
	// (slot 0xa622a940, 923 words) from Tag 1 BEFORE writing Tag 7, otherwise the PS5
	// ignores Tag 7 and overwrites it back to the fixed plate on load.
	blob, droppedPlateWords, err := recordDropWords(blob, plateTextWords)
	if err != nil {
		return nil, "", fmt.Errorf("vehicle #%d strip fixed plate_text word: %w", vehIdx, err)
	}
	plateOff, plateLen, err := locateVehiclePlateTag(blob)
	if err != nil {
		return nil, "", fmt.Errorf("vehicle #%d payload: %w", vehIdx, err)
	}
	if plateLen != 8 {
		return nil, "", fmt.Errorf("vehicle #%d Tag 7 length is %d (expected 8)", vehIdx, plateLen)
	}

	for i := 0; i < 8; i++ {
		blob[plateOff+i] = padded[i]
	}
	newBlobInts := make([]int64, len(blob))
	for i, b := range blob {
		newBlobInts[i] = int64(b)
	}

	// Recompute IEEE CRC-32 checksum and preserve int32 signedness convention
	newCRC := crc32.ChecksumIEEE(blob)
	oldCRC, _ := asInt64(matchElem["$0x5405a4f4"])
	var crcVal int64 = int64(newCRC)
	if oldCRC < 0 && newCRC >= 0x80000000 {
		crcVal = int64(int32(newCRC))
	}

	blkBytes, _ := c.BlockBytes(BlockVehPayloads)
	ent, _ := c.ResolveBlock(fmt.Sprintf("0x%08x", BlockVehPayloads))
	cur := blkBytes
	dataPath := jsav.ExpandBlockPath(ent, cur, fmt.Sprintf("$0x74b31be3.%d.$0x08ccb621.$data", matchIdx))
	cur, _, _, err = jsav.EditJSONPath(cur, dataPath, formatInt64ArrayJSON(newBlobInts), false)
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
	dropNote := ""
	if droppedPlateWords > 0 {
		dropNote = fmt.Sprintf(", stripped %d fixed plate_text override word(s)", droppedPlateWords)
	}
	msg := fmt.Sprintf("vehicle #%d (%s) plate -> %q (CRC32 0x%08x%s)", vehIdx, vehicleDisplayName(models[vehIdx]), strings.TrimSpace(padded), newCRC, dropNote)
	return rebuilt, msg, nil
}

// RemoveVehicles deletes one or more garage vehicle rows from inv[0].$0x6ebbccb1,
// transitively cleans up any child items/parts in inv[0] parented to the removed vehicle UIDs,
// compacts inv[0]'s master item index ($0xabb1e011), AND removes unreferenced vehicle payloads
// from block 0x7e56d644.
func RemoveVehicles(raw []byte, indices []int) ([]byte, []string, error) {
	c, err := jsav.Parse(raw)
	if err != nil {
		return nil, nil, err
	}
	inv, ok, err := c.DecodeBlock(BlockInventory)
	if err != nil || !ok {
		return nil, nil, fmt.Errorf("inventory block 0xd3f59a5e missing")
	}
	if err := checkInventoryNotDamaged(inv); err != nil {
		return nil, nil, err
	}
	containers, _ := inv["$0x789bdd41"].([]any)
	if len(containers) == 0 {
		return nil, nil, fmt.Errorf("primary inventory missing")
	}
	inv0, ok := containers[0].(map[string]any)
	if !ok {
		return nil, nil, fmt.Errorf("primary inventory container malformed")
	}
	vsub, ok := inv0["$0x6ebbccb1"].(map[string]any)
	if !ok {
		return nil, nil, fmt.Errorf("vehicle sub-table $0x6ebbccb1 missing")
	}
	models := extractUint32Data(vsub["$0xbe8e255c"])
	vUIDs := extractInt64Data(vsub["$0xb4bfeab1"])
	carIDs := extractUint32Data(vsub["$0xd65b1f97"])
	// G10: ScriptVehicleTracking (0x39f9d084) matches the vehicle serial number ($0x851442d9, V_SERIAL;
	// source: Save Garage engine/garage.py:287,308,2152-2215), NOT the inventory row UID!
	serials := extractUint32Data(vsub["$0x851442d9"])

	delByTable := make(map[int]map[int]bool) // 1-based tableNum -> set of row indices to delete
	delByTable[2] = make(map[int]bool, len(indices))
	deletedUIDs := make(map[uint64]bool)
	removedSerials := make(map[uint32]bool)
	removedPayloads := make(map[uint32]bool)
	keptPayloads := make(map[uint32]bool)
	var removedNames []string

	for _, idx := range indices {
		if idx < 0 || idx >= len(models) {
			return nil, nil, fmt.Errorf("vehicle index %d out of range (0..%d)", idx, len(models)-1)
		}
		if !delByTable[2][idx] {
			delByTable[2][idx] = true
			removedNames = append(removedNames, fmt.Sprintf("#%d %s", idx, vehicleDisplayName(models[idx])))
			if idx < len(vUIDs) && vUIDs[idx] != 0 {
				deletedUIDs[uint64(vUIDs[idx])] = true
			}
			if idx < len(carIDs) && carIDs[idx] != 0 {
				removedPayloads[carIDs[idx]] = true
			}
			if idx < len(serials) && serials[idx] != 0 {
				removedSerials[serials[idx]] = true
			}
		}
	}
	if len(delByTable[2]) == 0 {
		return raw, nil, nil
	}
	for i, pid := range carIDs {
		if !delByTable[2][i] && pid != 0 {
			keptPayloads[pid] = true
		}
	}

	// Transitively find any child rows across all 5 tables of inv[0] whose parent UID is in deletedUIDs
	reg := extractInt64Data(inv0["$0xd558e4da"])
	if len(reg) > 0 && len(deletedUIDs) > 0 {
		for {
			foundNew := false
			for ti, tkey := range inventoryTableKeys {
				tNum := ti + 1
				sub, ok := inv0[tkey].(map[string]any)
				if !ok {
					continue
				}
				pidxs := extractInt64Data(sub["$0xc5730137"])
				uids := extractInt64Data(sub["$0xb4bfeab1"])
				for row, p := range pidxs {
					if delByTable[tNum] != nil && delByTable[tNum][row] {
						continue
					}
					if p >= 0 && int(p) < len(reg) && deletedUIDs[uint64(reg[p])] {
						if delByTable[tNum] == nil {
							delByTable[tNum] = make(map[int]bool)
						}
						delByTable[tNum][row] = true
						if row < len(uids) && uids[row] != 0 {
							deletedUIDs[uint64(uids[row])] = true
						}
						foundNew = true
					}
				}
			}
			if !foundNew {
				break
			}
		}
	}

	blkBytes, _ := c.BlockBytes(BlockInventory)
	ent, _ := c.ResolveBlock(fmt.Sprintf("0x%08x", BlockInventory))
	cur := blkBytes

	// Row remapping per table for updating $0xabb1e011
	newRowMaps := make(map[int]map[int64]int64)
	for ti, tkey := range inventoryTableKeys {
		tNum := ti + 1
		delSet := delByTable[tNum]
		if len(delSet) == 0 {
			continue
		}
		sub, ok := inv0[tkey].(map[string]any)
		if !ok {
			continue
		}
		rowCount := len(extractInt64Data(sub["$0xb4bfeab1"]))
		if rowCount == 0 {
			continue
		}
		keys := make([]string, 0, len(sub))
		for k := range sub {
			keys = append(keys, k)
		}
		sort.Strings(keys)

		for _, k := range keys {
			if rawArr, isRaw := sub[k].([]any); isRaw && len(rawArr) == rowCount {
				kept := make([]any, 0, rowCount-len(delSet))
				for i, elem := range rawArr {
					if !delSet[i] {
						kept = append(kept, elem)
					}
				}
				enc, mErr := json.Marshal(kept)
				if mErr != nil {
					return nil, nil, fmt.Errorf("marshal %s raw col %s: %w", tkey, k, mErr)
				}
				p := jsav.ExpandBlockPath(ent, cur, fmt.Sprintf("$0x789bdd41.0.%s.%s", tkey, k))
				cur, _, _, err = jsav.EditJSONPath(cur, p, string(enc), false)
				if err != nil {
					return nil, nil, fmt.Errorf("remove %s raw col %s: %w", tkey, k, err)
				}
				continue
			}
			colMap, ok := sub[k].(map[string]any)
			if !ok {
				continue
			}
			arr, ok := colMap["$data"].([]any)
			if !ok || len(arr) != rowCount {
				continue
			}
			content, _ := colMap["$content"].(string)
			var keptInts []int64
			var keptFloats []float64
			isFloat := content == "float_array"
			for i, elem := range arr {
				if delSet[i] {
					continue
				}
				if isFloat {
					f, _ := asFloat64(elem)
					keptFloats = append(keptFloats, f)
				} else {
					v, _ := asInt64(elem)
					keptInts = append(keptInts, v)
				}
			}
			var repJSON string
			if isFloat {
				repJSON = formatFloat64ArrayJSON(keptFloats)
			} else {
				repJSON = formatInt64ArrayJSON(keptInts)
			}
			p := jsav.ExpandBlockPath(ent, cur, fmt.Sprintf("$0x789bdd41.0.%s.%s.$data", tkey, k))
			cur, _, _, err = jsav.EditJSONPath(cur, p, repJSON, false)
			if err != nil {
				return nil, nil, fmt.Errorf("remove %s col %s: %w", tkey, k, err)
			}
		}

		rm := make(map[int64]int64, rowCount-len(delSet))
		var nr int64
		for i := 0; i < rowCount; i++ {
			if !delSet[i] {
				rm[int64(i)] = nr
				nr++
			}
		}
		newRowMaps[tNum] = rm
	}

	// Update Lucia's master item index ($0xabb1e011) across all modified tables
	if idxNode, hasIdx := inv0["$0xabb1e011"]; hasIdx {
		oldIdx := extractInt64Data(idxNode)
		if len(oldIdx) > 0 {
			newIdx := make([]int64, 0, len(oldIdx))
			for _, entry := range oldIdx {
				tNum := int(entry & 15)
				if delSet := delByTable[tNum]; len(delSet) > 0 {
					oldRow := entry >> 4
					if delSet[int(oldRow)] {
						continue
					}
					if mapped, exists := newRowMaps[tNum][oldRow]; exists {
						newIdx = append(newIdx, (mapped<<4)|int64(tNum))
						continue
					}
				}
				newIdx = append(newIdx, entry)
			}
			idxPath := "$0x789bdd41.0.$0xabb1e011.$data"
			if _, isArr := idxNode.([]any); isArr {
				idxPath = "$0x789bdd41.0.$0xabb1e011"
			}
			p := jsav.ExpandBlockPath(ent, cur, idxPath)
			cur, _, _, err = jsav.EditJSONPath(cur, p, formatInt64ArrayJSON(newIdx), false)
			if err != nil {
				return nil, nil, fmt.Errorf("update master item index: %w", err)
			}
		}
	}

	// G3: Compact ParentGuids ($0xd558e4da) by dropping every parent entry whose GUID was deleted
	// or is no longer referenced by ANY remaining row across all 5 tables, and renumber ParentGuidIndices
	// ($0xc5730137) in all 5 tables (source: Save Garage engine/money.py:775-835).
	if regNode, hasReg := inv0["$0xd558e4da"]; hasReg && len(reg) > 0 {
		// Collect all parent indices still referenced by surviving rows across all 5 tables
		keptRefs := make(map[int64]bool)
		for ti, tkey := range inventoryTableKeys {
			tNum := ti + 1
			sub, ok := inv0[tkey].(map[string]any)
			if !ok {
				continue
			}
			pidxs := extractInt64Data(sub["$0xc5730137"])
			delSet := delByTable[tNum]
			for row, p := range pidxs {
				if delSet != nil && delSet[row] {
					continue
				}
				keptRefs[p] = true
			}
		}
		// Drop any parent entry whose GUID was deleted OR that is unreferenced after deletion
		newReg := make([]int64, 0, len(reg))
		parentRemap := make(map[int64]int64, len(reg))
		regChanged := false
		for i, g := range reg {
			if deletedUIDs[uint64(g)] || !keptRefs[int64(i)] {
				regChanged = true
				continue
			}
			parentRemap[int64(i)] = int64(len(newReg))
			newReg = append(newReg, g)
		}
		if regChanged {
			regPath := "$0x789bdd41.0.$0xd558e4da.$data"
			if _, isArr := regNode.([]any); isArr {
				regPath = "$0x789bdd41.0.$0xd558e4da"
			}
			p := jsav.ExpandBlockPath(ent, cur, regPath)
			cur, _, _, err = jsav.EditJSONPath(cur, p, formatInt64ArrayJSON(newReg), false)
			if err != nil {
				return nil, nil, fmt.Errorf("compact parent register $0xd558e4da: %w", err)
			}
			// Renumber $0xc5730137 in all 5 tables for surviving rows
			for ti, tkey := range inventoryTableKeys {
				tNum := ti + 1
				sub, ok := inv0[tkey].(map[string]any)
				if !ok {
					continue
				}
				pNode, hasP := sub["$0xc5730137"]
				if !hasP {
					continue
				}
				oldP := extractInt64Data(pNode)
				if len(oldP) == 0 {
					continue
				}
				delSet := delByTable[tNum]
				nextP := make([]int64, 0, len(oldP))
				pChanged := false
				for row, pv := range oldP {
					if delSet != nil && delSet[row] {
						continue
					}
					if mapped, okM := parentRemap[pv]; okM {
						if mapped != pv {
							pChanged = true
						}
						nextP = append(nextP, mapped)
					} else {
						nextP = append(nextP, pv)
					}
				}
				if pChanged {
					colPath := fmt.Sprintf("$0x789bdd41.0.%s.$0xc5730137.$data", tkey)
					if _, isArr := pNode.([]any); isArr {
						colPath = fmt.Sprintf("$0x789bdd41.0.%s.$0xc5730137", tkey)
					}
					pp := jsav.ExpandBlockPath(ent, cur, colPath)
					cur, _, _, err = jsav.EditJSONPath(cur, pp, formatInt64ArrayJSON(nextP), false)
					if err != nil {
						return nil, nil, fmt.Errorf("renumber parent indices in %s: %w", tkey, err)
					}
				}
			}
		}
	}

	replacements := map[uint32][]byte{BlockInventory: cur}

	// Remove unreferenced vehicle customisation payloads from block 0x7e56d644
	toDropPayloads := make(map[uint32]bool)
	for pid := range removedPayloads {
		if !keptPayloads[pid] {
			toDropPayloads[pid] = true
		}
	}
	if len(toDropPayloads) > 0 {
		if pBody, ok, err := c.DecodeBlock(BlockVehPayloads); err == nil && ok && pBody != nil {
			if list, ok := pBody["$0x74b31be3"].([]any); ok {
				keptElems := make([]any, 0, len(list))
				dropped := 0
				for _, rawElem := range list {
					if em, ok := rawElem.(map[string]any); ok {
						if pid, okP := asUint32(em["$0x1b60404d"]); okP && toDropPayloads[pid] {
							dropped++
							continue
						}
					}
					keptElems = append(keptElems, rawElem)
				}
				if dropped > 0 {
					enc, mErr := json.Marshal(keptElems)
					if mErr != nil {
						return nil, nil, fmt.Errorf("marshal vehicle payloads: %w", mErr)
					}
					pBytes, _ := c.BlockBytes(BlockVehPayloads)
					pEnt, _ := c.ResolveBlock(fmt.Sprintf("0x%08x", BlockVehPayloads))
					pPath := jsav.ExpandBlockPath(pEnt, pBytes, "$0x74b31be3")
					newP, _, _, eErr := jsav.EditJSONPath(pBytes, pPath, string(enc), false)
					if eErr != nil {
						return nil, nil, fmt.Errorf("remove vehicle payloads: %w", eErr)
					}
					replacements[BlockVehPayloads] = newP
				}
			}
		}
	}

	// G10: Clean references to deleted vehicles' serials ($0x851442d9) from ScriptVehicleTracking (0x39f9d084 -> $0x45a134ec)
	if len(removedSerials) > 0 {
		cleanedTrack, trackChanged, tErr := cleanScriptVehicleTracking(c, removedSerials)
		if tErr != nil {
			return nil, nil, tErr
		}
		if trackChanged {
			replacements[BlockVehTracking] = cleanedTrack
		}
	}

	rebuilt, err := c.ReplaceBlocks(replacements)
	if err != nil {
		return nil, nil, err
	}
	return rebuilt, removedNames, nil
}

// stripTrackerFromVehicleBlob removes ItemAdvancedTracker (0xbcd8a25f) entries from the parts table
// of a binary vehicle customisation blob (bytes 38..38+partsSize), updates totalLength (u32@0),
// partsSize (u32@30), and partsCount (u32@38), and returns the rebuilt blob + removed count.
func stripTrackerFromVehicleBlob(blob []byte) ([]byte, int) {
	if len(blob) < 54 {
		return blob, 0
	}
	u32 := func(off int) uint32 {
		return binary.LittleEndian.Uint32(blob[off : off+4])
	}
	if int(u32(0)) != len(blob) || u32(4) != 0 || u32(8) != 10 || u32(12) != 1 || u32(26) != 1 {
		return blob, 0
	}
	partsSize := int(u32(30))
	partsCount := int(u32(38))
	if partsSize != 4+partsCount*4 || 38+partsSize > len(blob)-12 {
		return blob, 0
	}
	kept := make([]uint32, 0, partsCount)
	removed := 0
	for i := 0; i < partsCount; i++ {
		h := u32(42 + i*4)
		if h == ItemAdvancedTracker {
			removed++
			continue
		}
		kept = append(kept, h)
	}
	if removed == 0 {
		return blob, 0
	}
	tail := blob[38+partsSize:]
	newPartsSize := 4 + len(kept)*4
	newLen := 38 + newPartsSize + len(tail)
	out := make([]byte, 0, newLen)
	out = append(out, blob[:38]...)
	binary.LittleEndian.PutUint32(out[0:4], uint32(newLen))
	binary.LittleEndian.PutUint32(out[30:34], uint32(newPartsSize))
	var cntBuf [4]byte
	binary.LittleEndian.PutUint32(cntBuf[:], uint32(len(kept)))
	out = append(out, cntBuf[:]...)
	for _, h := range kept {
		var hb [4]byte
		binary.LittleEndian.PutUint32(hb[:], h)
		out = append(out, hb[:]...)
	}
	out = append(out, tail...)
	return out, removed
}

// StripVehicleTrackers removes advanced_tracker (0xbcd8a25f) from all vehicle customisation payloads
// in block 0x7e56d644 and recomputes each modified payload's CRC-32 checksum ($0x5405a4f4) so in-game
// mod shops accept stolen/special vehicles.
func StripVehicleTrackers(raw []byte) ([]byte, []string, error) {
	c, err := jsav.Parse(raw)
	if err != nil {
		return nil, nil, err
	}
	pBody, ok, err := c.DecodeBlock(BlockVehPayloads)
	if err != nil || !ok || pBody == nil {
		return nil, nil, fmt.Errorf("vehicle payload block 0x7e56d644 missing")
	}
	list, ok := pBody["$0x74b31be3"].([]any)
	if !ok {
		return raw, []string{"no vehicle payloads found in 0x7e56d644"}, nil
	}
	blkBytes, _ := c.BlockBytes(BlockVehPayloads)
	ent, _ := c.ResolveBlock(fmt.Sprintf("0x%08x", BlockVehPayloads))
	cur := blkBytes
	cleanedCount := 0
	removedWords := 0

	for i, rawElem := range list {
		em, ok := rawElem.(map[string]any)
		if !ok {
			continue
		}
		blobInts := extractInt64Data(em["$0x08ccb621"])
		if len(blobInts) < 54 {
			continue
		}
		blob := make([]byte, len(blobInts))
		for j, b := range blobInts {
			blob[j] = byte(b & 0xff)
		}
		newBlob, rem := stripTrackerFromVehicleBlob(blob)
		if rem == 0 {
			continue
		}
		newInts := make([]int64, len(newBlob))
		for j, b := range newBlob {
			newInts[j] = int64(b)
		}
		newCRC := crc32.ChecksumIEEE(newBlob)
		oldCRC, _ := asInt64(em["$0x5405a4f4"])
		var crcVal int64 = int64(newCRC)
		if oldCRC < 0 && newCRC >= 0x80000000 {
			crcVal = int64(int32(newCRC))
		}
		dataPath := jsav.ExpandBlockPath(ent, cur, fmt.Sprintf("$0x74b31be3.%d.$0x08ccb621.$data", i))
		cur, _, _, err = jsav.EditJSONPath(cur, dataPath, formatInt64ArrayJSON(newInts), false)
		if err != nil {
			return nil, nil, err
		}
		crcPath := jsav.ExpandBlockPath(ent, cur, fmt.Sprintf("$0x74b31be3.%d.$0x5405a4f4", i))
		cur, _, _, err = jsav.EditJSONPath(cur, crcPath, fmt.Sprintf("%d", crcVal), false)
		if err != nil {
			return nil, nil, err
		}
		cleanedCount++
		removedWords += rem
	}
	if cleanedCount == 0 {
		return raw, []string{"no advanced_tracker (0xbcd8a25f) parts found in vehicle payloads"}, nil
	}
	rebuilt, err := c.ReplaceBlocks(map[uint32][]byte{BlockVehPayloads: cur})
	if err != nil {
		return nil, nil, err
	}
	return rebuilt, []string{fmt.Sprintf("stripped %d advanced_tracker part(s) across %d vehicle payload(s) (CRC32 refreshed)", removedWords, cleanedCount)}, nil
}

// cleanScriptVehicleTracking strips references to deleted vehicle serials ($0x851442d9) from
// ScriptVehicleTracking (0x39f9d084 -> $0x45a134ec), matching each object's $0xfc9de891 serial field
// exactly as Save Garage engine/garage.py:2152-2215 (`_clean_tracking`):
//   - $0x7babc747 (last-driven): set $0xfc9de891 = -1
//   - $0xdc7073fc (one-entry) or emptying $0x464def97 (impound): zero all fields in the single object
//   - $0x0e889caa (personal), $0xe2508dec (world-pos), partial $0x464def97 (impound): drop matching objects
//     (refusing if removing the only entry in $0x0e889caa or $0xe2508dec).
func cleanScriptVehicleTracking(c *jsav.Container, dropSerials map[uint32]bool) ([]byte, bool, error) {
	body, ok, err := c.DecodeBlock(BlockVehTracking)
	if err != nil || !ok || body == nil {
		return nil, false, nil
	}
	wrap, ok := body["$0x45a134ec"].(map[string]any)
	if !ok || wrap == nil {
		return nil, false, nil
	}
	blkBytes, _ := c.BlockBytes(BlockVehTracking)
	ent, _ := c.ResolveBlock(fmt.Sprintf("0x%08x", BlockVehTracking))
	cur := blkBytes
	changed := false

	const (
		kTrackSerial   = "$0xfc9de891"
		kTrackPersonal = "$0x0e889caa"
		kTrackImpound  = "$0x464def97"
		kTrackOne      = "$0xdc7073fc"
		kTrackLast     = "$0x7babc747"
		kTrackWorld    = "$0xe2508dec"
	)

	matchesSerial := func(elem any) bool {
		em, ok := elem.(map[string]any)
		if !ok {
			return false
		}
		if sv, okS := asUint32(em[kTrackSerial]); okS && dropSerials[sv] {
			return true
		}
		return false
	}

	zeroTrackObj := func(obj map[string]any) map[string]any {
		out := make(map[string]any, len(obj))
		for k, v := range obj {
			switch vt := v.(type) {
			case bool:
				out[k] = false
			case map[string]any:
				if ds, okD := vt["$data"].(string); okD && strings.HasPrefix(strings.ToLower(ds), "0x") {
					out[k] = map[string]any{"$data": "0x" + strings.Repeat("0", len(ds)-2)}
				} else {
					out[k] = vt
				}
			default:
				if _, okN := asInt64(v); okN {
					out[k] = 0
				} else {
					out[k] = v
				}
			}
		}
		return out
	}

	for _, lk := range []string{kTrackPersonal, kTrackImpound, kTrackOne, kTrackLast, kTrackWorld} {
		arr, ok := wrap[lk].([]any)
		if !ok || len(arr) == 0 {
			continue
		}
		var hitIdxs []int
		for i, el := range arr {
			if matchesSerial(el) {
				hitIdxs = append(hitIdxs, i)
			}
		}
		if len(hitIdxs) == 0 {
			continue
		}
		switch {
		case lk == kTrackLast:
			for _, i := range hitIdxs {
				p := jsav.ExpandBlockPath(ent, cur, fmt.Sprintf("$0x45a134ec.%s.%d.%s", lk, i, kTrackSerial))
				next, _, _, eErr := jsav.EditJSONPath(cur, p, "-1", false)
				if eErr != nil {
					return nil, false, eErr
				}
				cur = next
				changed = true
			}
		case lk == kTrackOne || (lk == kTrackImpound && len(hitIdxs) == len(arr)):
			if len(arr) != 1 {
				return nil, false, fmt.Errorf("cannot empty multi-entry tracking list %s", lk)
			}
			em, ok := arr[0].(map[string]any)
			if !ok {
				return nil, false, fmt.Errorf("malformed tracking object in %s", lk)
			}
			zeroed := zeroTrackObj(em)
			enc, mErr := json.Marshal(zeroed)
			if mErr != nil {
				return nil, false, mErr
			}
			p := jsav.ExpandBlockPath(ent, cur, fmt.Sprintf("$0x45a134ec.%s.0", lk))
			next, _, _, eErr := jsav.EditJSONPath(cur, p, string(enc), false)
			if eErr != nil {
				return nil, false, eErr
			}
			cur = next
			changed = true
		default:
			if len(hitIdxs) == len(arr) {
				return nil, false, fmt.Errorf("refusing to remove active/only tracked vehicle in %s (switch cars in-game first)", lk)
			}
			hitSet := make(map[int]bool, len(hitIdxs))
			for _, i := range hitIdxs {
				hitSet[i] = true
			}
			kept := make([]any, 0, len(arr)-len(hitIdxs))
			for i, el := range arr {
				if !hitSet[i] {
					kept = append(kept, el)
				}
			}
			enc, mErr := json.Marshal(kept)
			if mErr != nil {
				return nil, false, mErr
			}
			p := jsav.ExpandBlockPath(ent, cur, fmt.Sprintf("$0x45a134ec.%s", lk))
			next, _, _, eErr := jsav.EditJSONPath(cur, p, string(enc), false)
			if eErr != nil {
				return nil, false, eErr
			}
			cur = next
			changed = true
		}
	}
	return cur, changed, nil
}

// RemoveAircraftVehicles removes all RiskyAircraftModels from garage slots.
func RemoveAircraftVehicles(raw []byte) ([]byte, []string, error) {
	vehs, err := ListGarage(raw)
	if err != nil {
		return nil, nil, err
	}
	var idxs []int
	for _, v := range vehs {
		if v.Aircraft {
			idxs = append(idxs, v.Index)
		}
	}
	if len(idxs) == 0 {
		return raw, nil, nil
	}
	return RemoveVehicles(raw, idxs)
}

// ExportVehicleDonor exports one vehicle's full column values and optional linked payload.
func ExportVehicleDonor(raw []byte, vehIdx int) (*VehicleDonor, error) {
	c, err := jsav.Parse(raw)
	if err != nil {
		return nil, err
	}
	inv, ok, err := c.DecodeBlock(BlockInventory)
	if err != nil || !ok {
		return nil, fmt.Errorf("inventory block missing")
	}
	containers, _ := inv["$0x789bdd41"].([]any)
	if len(containers) == 0 {
		return nil, fmt.Errorf("primary inventory missing")
	}
	vsub, ok := containers[0].(map[string]any)["$0x6ebbccb1"].(map[string]any)
	if !ok {
		return nil, fmt.Errorf("vehicle sub-table missing")
	}
	models := extractUint32Data(vsub["$0xbe8e255c"])
	if vehIdx < 0 || vehIdx >= len(models) {
		return nil, fmt.Errorf("vehicle index %d out of range (0..%d)", vehIdx, len(models)-1)
	}
	row := make(map[string]any)
	for k, v := range vsub {
		if rawArr, isRaw := v.([]any); isRaw && vehIdx < len(rawArr) {
			row[k] = rawArr[vehIdx]
		} else if cm, ok := v.(map[string]any); ok {
			if arr, ok := cm["$data"].([]any); ok && vehIdx < len(arr) {
				row[k] = arr[vehIdx]
			}
		}
	}
	plates := readVehiclePlates(c)
	carIDs := extractUint32Data(vsub["$0xd65b1f97"])
	altIDs := extractUint32Data(vsub["$0x6a775761"])
	var k1, k2 uint32
	if vehIdx < len(carIDs) {
		k1 = carIDs[vehIdx]
	}
	if vehIdx < len(altIDs) {
		k2 = altIDs[vehIdx]
	}
	plate := plates[k1]
	if plate == "" {
		plate = plates[k2]
	}
	var payloadElem map[string]any
	if pBody, ok, err := c.DecodeBlock(BlockVehPayloads); err == nil && ok {
		if list, ok := pBody["$0x74b31be3"].([]any); ok {
			for _, rawElem := range list {
				em, ok := rawElem.(map[string]any)
				if !ok {
					continue
				}
				e2, _ := asUint32(em["$0x1b60404d"])
				if (k1 != 0 && e2 == k1) || (k2 != 0 && e2 == k2) {
					payloadElem = em
					break
				}
			}
		}
	}
	return &VehicleDonor{
		ModelHash:   fmt.Sprintf("0x%08x", models[vehIdx]),
		Name:        vehicleDisplayName(models[vehIdx]),
		Plate:       plate,
		RowFields:   row,
		PayloadElem: payloadElem,
	}, nil
}
