package gta6

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"hash/crc32"
	"sort"

	"gta6-save-cli/internal/joaat"
	"gta6-save-cli/internal/jsav"
)

// StockVehicleInput carries catalog build metadata for adding a stock vehicle to the garage.
type StockVehicleInput struct {
	ModelHash uint32
	ItemHash  uint32 // inventory item hash ($0xbe8e255c); defaults to ModelHash if zero
	Name      string
	SpecHash  uint32
	Parts     []uint32 // stock customisation part hashes for block 0x7e56d644 record (required; G2)
	Plate     string   // optional 8-byte plate (defaults to "GTA  LAB")
	Aircraft  bool
	PS5Sure   bool
}

// buildStockVehicleBlob builds a game-authentic binary vehicle customisation record for block 0x7e56d644
// (source: Save Garage engine/garage.py:1872-1884 `_stock_record_raw`), filtering OMITTED_PARTS
// (0x41c9fac3 and 0xbcd8a25f advanced_tracker), writing nonzero 16-bit record number at bytes 24..25,
// Tag 7 plate, and 0xFFFFFFFF terminator, and returning (blob, crc32).
func buildStockVehicleBlob(specHash, modelHash, recordKey uint32, parts []uint32, plate8 string) ([]byte, uint32, error) {
	if specHash == 0 || modelHash == 0 {
		return nil, 0, fmt.Errorf("cannot build vehicle record: missing spec or model hash")
	}
	filtered := make([]uint32, 0, len(parts))
	for _, h := range parts {
		if h == 0x41c9fac3 || h == ItemAdvancedTracker {
			continue
		}
		filtered = append(filtered, h)
	}
	if len(filtered) == 0 {
		return nil, 0, fmt.Errorf("cannot build vehicle record: build has no stock part hashes (cars without a record spawn without wheels on PS5)")
	}
	if len(plate8) != 8 {
		plate8 = "GTA  LAB"
	}
	partsLen := 4 + len(filtered)*4
	// Header(38) + parts(partsLen) + Tag7(12+8) + Terminator(12)
	total := 38 + partsLen + 20 + 12
	out := make([]byte, total)
	binary.LittleEndian.PutUint32(out[0:4], uint32(total))
	binary.LittleEndian.PutUint32(out[4:8], 0)
	binary.LittleEndian.PutUint32(out[8:12], 10)
	binary.LittleEndian.PutUint32(out[12:16], 1)
	binary.LittleEndian.PutUint32(out[16:20], specHash)
	binary.LittleEndian.PutUint32(out[20:24], modelHash)
	recNum := uint16(((recordKey >> 16) ^ recordKey) & 0xffff)
	if recNum == 0 {
		recNum = 1
	}
	binary.LittleEndian.PutUint16(out[24:26], recNum)
	binary.LittleEndian.PutUint32(out[26:30], 1)
	binary.LittleEndian.PutUint32(out[30:34], uint32(partsLen))
	binary.LittleEndian.PutUint32(out[34:38], 0)
	binary.LittleEndian.PutUint32(out[38:42], uint32(len(filtered)))
	for i, h := range filtered {
		binary.LittleEndian.PutUint32(out[42+i*4:46+i*4], h)
	}
	pAt := 42 + len(filtered)*4
	binary.LittleEndian.PutUint32(out[pAt:pAt+4], 7) // Tag 7 = license plate
	binary.LittleEndian.PutUint32(out[pAt+4:pAt+8], 8)
	binary.LittleEndian.PutUint32(out[pAt+8:pAt+12], 0)
	copy(out[pAt+12:pAt+20], plate8)
	tAt := pAt + 20
	binary.LittleEndian.PutUint32(out[tAt:tAt+4], 0xffffffff)
	binary.LittleEndian.PutUint32(out[tAt+4:tAt+8], 2) // DEFAULT_FOOTER = 2 (Save Garage garage.py:342)
	binary.LittleEndian.PutUint32(out[tAt+8:tAt+12], 0)
	return out, crc32.ChecksumIEEE(out), nil
}

// findFreeVehicleSlot returns the first unused slotid_vehicle_0..39 hash in vsub.
func findFreeVehicleSlot(vsub map[string]any) (uint32, error) {
	used := make(map[uint32]bool)
	for _, s := range extractUint32Data(vsub["$0x12ae4287"]) {
		used[s] = true
	}
	for i := 0; i < MaxGaragePhone; i++ {
		h := joaat.Hash(fmt.Sprintf("slotid_vehicle_%d", i))
		if !used[h] {
			return h, nil
		}
	}
	return 0, fmt.Errorf("all %d vehicle garage slots (slotid_vehicle_0..%d) are occupied", MaxGaragePhone, MaxGaragePhone-1)
}

// resolveGarageParentIdx determines a valid parent register index ($0xc5730137) inside inv0.$0xd558e4da
// for a newly inserted vehicle row. Works both when the garage has existing vehicles and when empty.
func resolveGarageParentIdx(inv0, vsub map[string]any, tplIdx int) (int64, error) {
	reg := extractInt64Data(inv0["$0xd558e4da"])
	if len(reg) == 0 {
		return 0, fmt.Errorf("primary inventory parent register ($0xd558e4da) is empty")
	}
	// 1. Prefer the parent index of an existing garage vehicle row
	if existingParents := extractInt64Data(vsub["$0xc5730137"]); tplIdx >= 0 && tplIdx < len(existingParents) {
		p := existingParents[tplIdx]
		if p >= 0 && int(p) < len(reg) {
			return p, nil
		}
	}
	// 2. Empty garage fallback: search inv0.$0xfc8f2620 for a known garage/vehicle storage container whose UID is in $0xd558e4da
	regIndexByUID := make(map[uint64]int64, len(reg))
	for i, u := range reg {
		regIndexByUID[uint64(u)] = int64(i)
	}
	if mainSub, ok := inv0["$0xfc8f2620"].(map[string]any); ok {
		uids := extractInt64Data(mainSub["$0xb4bfeab1"])
		items := extractUint32Data(mainSub["$0xbe8e255c"])
		slots := extractUint32Data(mainSub["$0x12ae4287"])
		storageSlot := joaat.Hash("slotid_vehicle_storage")
		for i := 0; i < len(uids) && i < len(items); i++ {
			if (i < len(slots) && slots[i] == storageSlot) || items[i] == joaat.Hash("vehicle_storage") {
				if idx, found := regIndexByUID[uint64(uids[i])]; found {
					return idx, nil
				}
			}
		}
		// Fall back to root container (row 0) if present in parent register
		if len(uids) > 0 {
			if idx, found := regIndexByUID[uint64(uids[0])]; found {
				return idx, nil
			}
		}
	}
	return 0, nil
}

// AddStockVehicle appends a stock catalog vehicle row into inv[0].$0x6ebbccb1,
// using the build's inventory ItemHash, picking a free slotid_vehicle_N slot,
// resolving a valid parent register index (including for empty garages),
// updating every parallel column (wrapped and raw), and registering in $0xabb1e011.
func AddStockVehicle(raw []byte, spec StockVehicleInput, allowAircraft, allowUnconfirmed bool) ([]byte, string, error) {
	itemH := spec.ItemHash
	if itemH == 0 {
		itemH = spec.ModelHash
	}
	if (spec.Aircraft || RiskyAircraftModels[spec.ModelHash] || RiskyAircraftModels[itemH]) && !allowAircraft {
		return nil, "", fmt.Errorf("refusing to add aircraft %q to garage (unstable on PS5; pass --allow-aircraft to override)", spec.Name)
	}
	if !spec.PS5Sure && !allowUnconfirmed {
		return nil, "", fmt.Errorf("vehicle build %q is not marked ps5_confirmed (pass --allow-experimental to override)", spec.Name)
	}
	c, err := jsav.Parse(raw)
	if err != nil {
		return nil, "", err
	}
	inv, ok, err := c.DecodeBlock(BlockInventory)
	if err != nil || !ok {
		return nil, "", fmt.Errorf("inventory block 0xd3f59a5e missing")
	}
	containers, _ := inv["$0x789bdd41"].([]any)
	if len(containers) == 0 {
		return nil, "", fmt.Errorf("primary inventory missing")
	}
	inv0, ok := containers[0].(map[string]any)
	if !ok {
		return nil, "", fmt.Errorf("primary inventory malformed")
	}
	vsub, ok := inv0["$0x6ebbccb1"].(map[string]any)
	if !ok {
		return nil, "", fmt.Errorf("vehicle sub-table $0x6ebbccb1 missing")
	}
	models := extractUint32Data(vsub["$0xbe8e255c"])
	if len(models) >= MaxGaragePhone {
		return nil, "", fmt.Errorf("garage already has %d vehicles (at/above 40-vehicle phone delivery cap)", len(models))
	}
	for _, m := range models {
		if m == itemH || (spec.ModelHash != 0 && m == spec.ModelHash) {
			return nil, "", fmt.Errorf("garage already contains %s (0x%08x); phone delivery allows one per model", spec.Name, itemH)
		}
	}

	// Pick a clean template row if garage is non-empty (prefer first non-aircraft row); -1 if empty garage
	tplIdx := -1
	if len(models) > 0 {
		tplIdx = 0
		for i, m := range models {
			if !RiskyAircraftModels[m] {
				tplIdx = i
				break
			}
		}
	}

	parentIdx, err := resolveGarageParentIdx(inv0, vsub, tplIdx)
	if err != nil {
		return nil, "", err
	}
	slotHash, err := findFreeVehicleSlot(vsub)
	if err != nil {
		return nil, "", err
	}
	newUID := nextFreeInventoryUID(inv)

	// G2: Refuse adding a stock car unless we have real build data (spec + model + parts) to write a full 0x7e56d644 record!
	if spec.SpecHash == 0 || spec.ModelHash == 0 || len(spec.Parts) == 0 {
		return nil, "", fmt.Errorf("cannot add %q: missing stock spec/parts data required to build a 0x7e56d644 vehicle record (cars with record ID 0 spawn without wheels on PS5)", spec.Name)
	}
	pBody, okP, pErr := c.DecodeBlock(BlockVehPayloads)
	if pErr != nil || !okP || pBody == nil {
		return nil, "", fmt.Errorf("target save missing vehicle payload block 0x7e56d644")
	}
	pList, okL := pBody["$0x74b31be3"].([]any)
	if !okL {
		return nil, "", fmt.Errorf("target save 0x7e56d644 missing payload list $0x74b31be3")
	}

	// Mint a fresh non-colliding payload record ID ($0x1b60404d) and vehicle serial ($0x851442d9)
	usedPIDs := make(map[uint32]bool, len(pList)+len(models))
	for _, pid := range extractUint32Data(vsub["$0xd65b1f97"]) {
		usedPIDs[pid] = true
	}
	for _, rawElem := range pList {
		if em, ok := rawElem.(map[string]any); ok {
			if pid, okID := asUint32(em["$0x1b60404d"]); okID {
				usedPIDs[pid] = true
			}
		}
	}
	freshPID := uint32(0x50000001)
	for usedPIDs[freshPID] {
		freshPID++
	}

	usedSerials := make(map[uint32]bool, len(models))
	for _, s := range extractUint32Data(vsub["$0x851442d9"]) {
		usedSerials[s] = true
	}
	freshSerial := uint32(0x60000001)
	for usedSerials[freshSerial] {
		freshSerial++
	}

	plate8 := "GTA  LAB"
	if spec.Plate != "" {
		if formatted, pErr := formatPS5Plate(spec.Plate); pErr == nil {
			plate8 = formatted
		}
	}
	blob, crc, err := buildStockVehicleBlob(spec.SpecHash, spec.ModelHash, freshPID, spec.Parts, plate8)
	if err != nil {
		return nil, "", err
	}
	blobInts := make([]int64, len(blob))
	for i, b := range blob {
		blobInts[i] = int64(b)
	}
	newRecord := map[string]any{
		"$0x1b60404d": int64(int32(freshPID)),
		"$0x68c27e33": 1,
		"$0x5405a4f4": int64(int32(crc)),
		"$0x08ccb621": map[string]any{
			"$content": "byte_array",
			"$data":    blobInts,
		},
	}
	pList = append(pList, newRecord)
	encPList, err := json.Marshal(pList)
	if err != nil {
		return nil, "", err
	}
	pBytes, _ := c.BlockBytes(BlockVehPayloads)
	pEnt, _ := c.ResolveBlock(fmt.Sprintf("0x%08x", BlockVehPayloads))
	pPath := jsav.ExpandBlockPath(pEnt, pBytes, "$0x74b31be3")
	newPBytes, _, _, err := jsav.EditJSONPath(pBytes, pPath, string(encPList), false)
	if err != nil {
		return nil, "", fmt.Errorf("append vehicle record to 0x7e56d644: %w", err)
	}

	// G11: Use real game VehicleBitSets column $0x28ce0fff = 32 (source: Save Garage engine/garage.py:287,323)
	// and real V_SERIAL column $0x851442d9 (source: Save Garage engine/garage.py:287).
	rowOverrides := map[string]int64{
		"$0xb4bfeab1": newUID,
		"$0xc5730137": parentIdx,
		"$0xbe8e255c": int64(itemH),
		"$0x12ae4287": int64(slotHash),
		"$0xe3fead7a": 1,
		"$0xd65b1f97": int64(int32(freshPID)),    // linked 0x7e56d644 record ID (G2)
		"$0x851442d9": int64(int32(freshSerial)), // fresh unique serial (Save Garage garage.py:287)
		"$0x28ce0fff": GarageVehBitSet,           // VehicleBitSets = 32 (0x20) (G11)
		"$0x6a775761": 0,                         // LastRadioStations = 0
	}

	blkBytes, _ := c.BlockBytes(BlockInventory)
	ent, _ := c.ResolveBlock(fmt.Sprintf("0x%08x", BlockInventory))
	cur, err := appendVehicleRow(ent, blkBytes, inv0, vsub, len(models), tplIdx, rowOverrides)
	if err != nil {
		return nil, "", err
	}
	rebuilt, err := c.ReplaceBlocks(map[uint32][]byte{
		BlockInventory:   cur,
		BlockVehPayloads: newPBytes,
	})
	if err != nil {
		return nil, "", err
	}
	msg := fmt.Sprintf("added vehicle %s (item 0x%08x, record 0x%08x, CRC32 0x%08x) at garage index %d (uid=%d, slot=0x%08x)", spec.Name, itemH, freshPID, crc, len(models), newUID, slotHash)
	return rebuilt, msg, nil
}

// ImportVehicleDonor imports a VehicleDonor JSON (exported via `garage --export-idx`) into target raw JSAV,
// minting a fresh unique 64-bit UID, resolving a valid target parent index & free vehicle slot,
// and minting a fresh non-colliding payload ID (with verified CRC32) when appending PayloadElem.
func ImportVehicleDonor(raw []byte, donor *VehicleDonor, allowAircraft bool) ([]byte, string, error) {
	if donor == nil || len(donor.RowFields) == 0 {
		return nil, "", fmt.Errorf("empty vehicle donor")
	}
	modelH, err := joaat.ParseHash(donor.ModelHash)
	if err != nil {
		return nil, "", fmt.Errorf("invalid donor model_hash %q: %w", donor.ModelHash, err)
	}
	if RiskyAircraftModels[modelH] && !allowAircraft {
		return nil, "", fmt.Errorf("donor vehicle %q is an aircraft (pass --allow-aircraft to override)", donor.Name)
	}
	c, err := jsav.Parse(raw)
	if err != nil {
		return nil, "", err
	}
	inv, ok, err := c.DecodeBlock(BlockInventory)
	if err != nil || !ok {
		return nil, "", fmt.Errorf("inventory block 0xd3f59a5e missing")
	}
	containers, _ := inv["$0x789bdd41"].([]any)
	if len(containers) == 0 {
		return nil, "", fmt.Errorf("primary inventory missing")
	}
	inv0, ok := containers[0].(map[string]any)
	if !ok {
		return nil, "", fmt.Errorf("primary inventory malformed")
	}
	vsub, ok := inv0["$0x6ebbccb1"].(map[string]any)
	if !ok {
		return nil, "", fmt.Errorf("vehicle sub-table $0x6ebbccb1 missing")
	}
	models := extractUint32Data(vsub["$0xbe8e255c"])
	if len(models) >= MaxGaragePhone {
		return nil, "", fmt.Errorf("garage already has %d vehicles (at/above 40-vehicle cap)", len(models))
	}

	tplIdx := -1
	if len(models) > 0 {
		tplIdx = 0
	}
	parentIdx, err := resolveGarageParentIdx(inv0, vsub, tplIdx)
	if err != nil {
		return nil, "", err
	}
	slotHash, err := findFreeVehicleSlot(vsub)
	if err != nil {
		return nil, "", err
	}
	newUID := nextFreeInventoryUID(inv)

	overrides := make(map[string]int64, len(donor.RowFields)+6)
	for k, v := range donor.RowFields {
		if i, ok := asInt64(v); ok {
			overrides[k] = i
		}
	}
	overrides["$0xb4bfeab1"] = newUID
	overrides["$0xc5730137"] = parentIdx
	overrides["$0xbe8e255c"] = int64(modelH)
	overrides["$0x12ae4287"] = int64(slotHash)
	overrides["$0xd65b1f97"] = 0 // set below only if a valid payload is actually appended

	replacements := map[uint32][]byte{}

	// If donor carries a linked vehicle payload, mint a fresh non-colliding payload ID ($0x1b60404d) and verify CRC32
	if donor.PayloadElem != nil {
		pBody, ok, pErr := c.DecodeBlock(BlockVehPayloads)
		if pErr != nil || !ok || pBody == nil {
			return nil, "", fmt.Errorf("target save missing vehicle payload block 0x7e56d644")
		}
		list, ok := pBody["$0x74b31be3"].([]any)
		if !ok {
			return nil, "", fmt.Errorf("target save 0x7e56d644 missing payload list")
		}
		usedPIDs := make(map[uint32]bool, len(list)+len(models))
		for _, pid := range extractUint32Data(vsub["$0xd65b1f97"]) {
			usedPIDs[pid] = true
		}
		for _, rawElem := range list {
			if em, ok := rawElem.(map[string]any); ok {
				if pid, okP := asUint32(em["$0x1b60404d"]); okP {
					usedPIDs[pid] = true
				}
			}
		}
		// Pick a fresh payload ID starting from donor's ID if free, else incrementing
		freshPID, _ := asUint32(donor.PayloadElem["$0x1b60404d"])
		if freshPID == 0 || usedPIDs[freshPID] {
			freshPID = 0x50000001
			for usedPIDs[freshPID] {
				freshPID++
			}
		}
		// Deep-copy donor payload element so we don't mutate caller's struct
		rawElemJSON, err := json.Marshal(donor.PayloadElem)
		if err != nil {
			return nil, "", err
		}
		clonedElem, err := decodeRawJSONMap(rawElemJSON)
		if err != nil {
			return nil, "", err
		}
		clonedElem["$0x1b60404d"] = int64(int32(freshPID))
		// Enforce Save Garage v1.44.2+ PS5 invariants on imported vehicle blob:
		// 1) Strip advanced_tracker (0xbcd8a25f) so mod shops accept the car
		// 2) Ensure bytes 24..25 hold a nonzero 16-bit record number (((id>>16)^id)&0xffff || 1)
		// 3) Recompute IEEE CRC-32 checksum ($0x5405a4f4)
		if blobInts := extractInt64Data(clonedElem["$0x08ccb621"]); len(blobInts) >= 54 {
			blob := make([]byte, len(blobInts))
			for i, b := range blobInts {
				blob[i] = byte(b & 0xff)
			}
			if cleaned, removed := stripTrackerFromVehicleBlob(blob); removed > 0 {
				blob = cleaned
			}
			if blob[24] == 0 && blob[25] == 0 {
				recNum := uint16(((freshPID >> 16) ^ freshPID) & 0xffff)
				if recNum == 0 {
					recNum = 1
				}
				blob[24] = byte(recNum & 0xff)
				blob[25] = byte(recNum >> 8)
			}
			newInts := make([]int64, len(blob))
			for i, b := range blob {
				newInts[i] = int64(b)
			}
			if bm, ok := clonedElem["$0x08ccb621"].(map[string]any); ok {
				bm["$data"] = newInts
			} else {
				clonedElem["$0x08ccb621"] = newInts
			}
			crc := crc32.ChecksumIEEE(blob)
			oldCRC, _ := asInt64(clonedElem["$0x5405a4f4"])
			var crcVal int64 = int64(crc)
			if oldCRC < 0 && crc >= 0x80000000 {
				crcVal = int64(int32(crc))
			}
			clonedElem["$0x5405a4f4"] = crcVal
		}
		list = append(list, clonedElem)
		encList, err := json.Marshal(list)
		if err != nil {
			return nil, "", err
		}
		pBytes, _ := c.BlockBytes(BlockVehPayloads)
		pEnt, _ := c.ResolveBlock(fmt.Sprintf("0x%08x", BlockVehPayloads))
		pPath := jsav.ExpandBlockPath(pEnt, pBytes, "$0x74b31be3")
		newP, _, _, err := jsav.EditJSONPath(pBytes, pPath, string(encList), false)
		if err != nil {
			return nil, "", fmt.Errorf("append donor vehicle payload: %w", err)
		}
		replacements[BlockVehPayloads] = newP
		overrides["$0xd65b1f97"] = int64(int32(freshPID))
	}

	blkBytes, _ := c.BlockBytes(BlockInventory)
	ent, _ := c.ResolveBlock(fmt.Sprintf("0x%08x", BlockInventory))
	curInv, err := appendVehicleRow(ent, blkBytes, inv0, vsub, len(models), tplIdx, overrides)
	if err != nil {
		return nil, "", err
	}
	replacements[BlockInventory] = curInv

	rebuilt, err := c.ReplaceBlocks(replacements)
	if err != nil {
		return nil, "", err
	}
	msg := fmt.Sprintf("imported donor vehicle %s (%s) at garage index %d (uid=%d, slot=0x%08x)", donor.Name, donor.ModelHash, len(models), newUID, slotHash)
	return rebuilt, msg, nil
}

func nextFreeInventoryUID(inv map[string]any) int64 {
	used := collectAllInventoryUIDs(inv)
	var maxU int64 = 3000000000000
	for u := range used {
		if int64(u) > maxU {
			maxU = int64(u)
		}
	}
	maxU++
	for used[uint64(maxU)] {
		maxU++
	}
	return maxU
}

func appendVehicleRow(ent jsav.BlockEntry, blkBytes []byte, inv0, vsub map[string]any, rowCount, tplIdx int, overrides map[string]int64) ([]byte, error) {
	keys := make([]string, 0, len(vsub))
	for k := range vsub {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	cur := blkBytes
	for _, k := range keys {
		if rawArr, isRaw := vsub[k].([]any); isRaw && len(rawArr) == rowCount {
			var defElem any = false
			if k == "$0x953769aa" {
				defElem = true
			}
			if tplIdx >= 0 && tplIdx < len(rawArr) {
				defElem = rawArr[tplIdx]
			}
			nextArr := append(append([]any(nil), rawArr...), defElem)
			enc, mErr := json.Marshal(nextArr)
			if mErr != nil {
				return nil, fmt.Errorf("marshal vehicle raw col %s: %w", k, mErr)
			}
			p := jsav.ExpandBlockPath(ent, cur, fmt.Sprintf("$0x789bdd41.0.$0x6ebbccb1.%s", k))
			var err error
			cur, _, _, err = jsav.EditJSONPath(cur, p, string(enc), false)
			if err != nil {
				return nil, fmt.Errorf("append vehicle raw col %s: %w", k, err)
			}
			continue
		}
		colMap, ok := vsub[k].(map[string]any)
		if !ok {
			continue
		}
		arr, hasData := colMap["$data"].([]any)
		// G12: In an empty garage (rowCount == 0), columns may omit "$data" completely; treat missing $data as empty list and create it!
		if !hasData {
			if rowCount != 0 {
				continue
			}
			arr = nil
		} else if len(arr) != rowCount {
			continue
		}
		content, _ := colMap["$content"].(string)
		var repJSON string
		if content == "float_array" {
			vals := extractFloat64Data(colMap)
			var defVal float64
			if tplIdx >= 0 && tplIdx < len(vals) {
				defVal = vals[tplIdx]
			}
			vals = append(vals, defVal)
			repJSON = formatFloat64ArrayJSON(vals)
		} else {
			vals := extractInt64Data(colMap)
			var nextV int64
			if ov, has := overrides[k]; has {
				nextV = ov
			} else if tplIdx >= 0 && tplIdx < len(vals) {
				nextV = vals[tplIdx]
			}
			vals = append(vals, nextV)
			repJSON = formatInt64ArrayJSON(vals)
		}
		p := jsav.ExpandBlockPath(ent, cur, fmt.Sprintf("$0x789bdd41.0.$0x6ebbccb1.%s.$data", k))
		var err error
		cur, _, _, err = jsav.EditJSONPath(cur, p, repJSON, !hasData)
		if err != nil {
			return nil, fmt.Errorf("append vehicle col %s: %w", k, err)
		}
	}
	if idxNode, hasIdx := inv0["$0xabb1e011"]; hasIdx {
		oldIdx := extractInt64Data(idxNode)
		newIdx := append(append([]int64(nil), oldIdx...), (int64(rowCount)<<4)|2)
		idxPath := "$0x789bdd41.0.$0xabb1e011.$data"
		if _, isArr := idxNode.([]any); isArr {
			idxPath = "$0x789bdd41.0.$0xabb1e011"
		}
		p := jsav.ExpandBlockPath(ent, cur, idxPath)
		var err error
		cur, _, _, err = jsav.EditJSONPath(cur, p, formatInt64ArrayJSON(newIdx), false)
		if err != nil {
			return nil, fmt.Errorf("append master item index: %w", err)
		}
	}
	return cur, nil
}
