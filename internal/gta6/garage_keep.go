package gta6

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"hash/crc32"
	"strconv"
	"strings"

	"gta6-save-cli/internal/joaat"
	"gta6-save-cli/internal/jsav"
)

// StolenVehicleEntry describes an unlisted vehicle record in block 0x7e56d644
// (a street/stolen vehicle not yet on the player's owned vehicle list in inv[0].$0x6ebbccb1).
type StolenVehicleEntry struct {
	Index         int      `json:"index"`
	RecordID      string   `json:"record_id"`
	ModelHash     string   `json:"model_hash"`
	ItemHash      string   `json:"item_hash"`
	SpecHash      string   `json:"spec_hash"`
	Name          string   `json:"name"`
	Class         string   `json:"class"`
	Plate         string   `json:"plate,omitempty"`
	IsPolice      bool     `json:"is_police"`
	HasTracker    bool     `json:"has_tracker"`
	AlreadyOwned  bool     `json:"already_owned"`
	ExcludedClass bool     `json:"excluded_class"`
	Keepable      bool     `json:"keepable"`
	SkipReason    string   `json:"skip_reason,omitempty"`
	PartCount     int      `json:"part_count"`
	RawRecordIdx  int      `json:"-"`
	RecordIDVal   uint32   `json:"-"`
	ModelHashVal  uint32   `json:"-"`
	ItemHashVal   uint32   `json:"-"`
	SpecHashVal   uint32   `json:"-"`
	NormalSpecVal uint32   `json:"-"`
	Notes         []string `json:"notes,omitempty"`
}

// CrashProneVehicleModels lists models known to crash the game if added or kept
// (Save Garage 1.49.0 engine/garage.py:228: CR5013 crane 0x5e2e6cb6).
var CrashProneVehicleModels = map[uint32]string{
	0x5e2e6cb6: "CR5013 crane",
}

// StolenOnlyParts lists tracker / stolen-only word hashes stripped when keeping a stolen car
// (Save Garage garage.py:341 OMITTED_PARTS + Neon Tide v0.6.14 Keep-it tracker removal).
var StolenOnlyParts = map[uint32]bool{
	0x41c9fac3:          true, // non-spawnable / street-car tracker marker
	ItemAdvancedTracker: true, // 0xbcd8a25f advanced_tracker
}

// cleanStolenVehicleBlob strips stolen-only tracker words (0x41c9fac3, 0xbcd8a25f) from a
// vehicle record's tag-1 word list while preserving every other TLV (fuel, damage, plate),
// optionally converting a stolen police car's spec hash to the normal civilian spec while
// keeping all its police parts (light bar, livery, markings).
// Returns (cleanedBlob, crc32, removedPartsCount, convertedPoliceSpec, err).
func cleanStolenVehicleBlob(blob []byte, recordKey uint32, normalSpec uint32, isPolice bool) ([]byte, uint32, int, bool, error) {
	if len(blob) < 54 {
		return nil, 0, 0, false, fmt.Errorf("vehicle record too short (%d bytes)", len(blob))
	}
	totalLen := binary.LittleEndian.Uint32(blob[0:4])
	if int(totalLen) != len(blob) {
		return nil, 0, 0, false, fmt.Errorf("vehicle record header length %d != blob length %d", totalLen, len(blob))
	}
	tag1 := binary.LittleEndian.Uint32(blob[26:30])
	partsLen := binary.LittleEndian.Uint32(blob[30:34])
	wc := binary.LittleEndian.Uint32(blob[38:42])
	wordsEnd := 42 + int(wc)*4
	if tag1 != 1 || int(partsLen) != 4+int(wc)*4 || wordsEnd > len(blob)-12 {
		return nil, 0, 0, false, fmt.Errorf("unexpected vehicle record tag-1 layout")
	}

	kept := make([]uint32, 0, wc)
	removed := 0
	for i := 0; i < int(wc); i++ {
		w := binary.LittleEndian.Uint32(blob[42+i*4 : 46+i*4])
		if StolenOnlyParts[w] {
			removed++
			continue
		}
		kept = append(kept, w)
	}

	tail := blob[wordsEnd:]
	newPartsLen := uint32(4 + len(kept)*4)
	newTotal := 42 + len(kept)*4 + len(tail)
	out := make([]byte, newTotal)
	copy(out[:42], blob[:42])
	binary.LittleEndian.PutUint32(out[0:4], uint32(newTotal))

	convertedPolice := false
	if isPolice && normalSpec != 0 {
		binary.LittleEndian.PutUint32(out[16:20], normalSpec)
		convertedPolice = true
	}
	if out[24] == 0 && out[25] == 0 {
		recNum := uint16(((recordKey >> 16) ^ recordKey) & 0xffff)
		if recNum == 0 {
			recNum = 1
		}
		binary.LittleEndian.PutUint16(out[24:26], recNum)
	}
	binary.LittleEndian.PutUint32(out[30:34], newPartsLen)
	binary.LittleEndian.PutUint32(out[38:42], uint32(len(kept)))
	for i, w := range kept {
		binary.LittleEndian.PutUint32(out[42+i*4:46+i*4], w)
	}
	copy(out[42+len(kept)*4:], tail)

	return out, crc32.ChecksumIEEE(out), removed, convertedPolice, nil
}

func extractPlateFromRecord(blob []byte) string {
	if len(blob) < 54 {
		return ""
	}
	wc := int(binary.LittleEndian.Uint16(blob[38:40]))
	pos := 42 + wc*4
	for pos+12 <= len(blob) {
		tag := binary.LittleEndian.Uint32(blob[pos : pos+4])
		n := int(binary.LittleEndian.Uint32(blob[pos+4 : pos+8]))
		if tag == 0xffffffff {
			break
		}
		if pos+12+n > len(blob) {
			break
		}
		if tag == 7 && n == 8 {
			raw := blob[pos+12 : pos+20]
			var sb strings.Builder
			for _, b := range raw {
				if b >= 32 && b < 127 {
					sb.WriteByte(b)
				}
			}
			return strings.TrimSpace(sb.String())
		}
		pos += 12 + n
	}
	return ""
}

// ListStolenVehicles returns every unlisted vehicle record in block 0x7e56d644
// (cars driven/stolen on the street that are not yet listed in inv[0].$0x6ebbccb1),
// annotated with Keep-it eligibility (Neon Tide v0.6.14 rules).
func ListStolenVehicles(raw []byte) ([]StolenVehicleEntry, error) {
	c, err := jsav.Parse(raw)
	if err != nil {
		return nil, err
	}
	inv, ok, err := c.DecodeBlock(BlockInventory)
	if err != nil || !ok || inv == nil {
		return nil, fmt.Errorf("inventory block 0xd3f59a5e missing")
	}
	containers, _ := inv["$0x789bdd41"].([]any)
	if len(containers) == 0 {
		return nil, fmt.Errorf("primary inventory missing")
	}
	inv0, ok := containers[0].(map[string]any)
	if !ok {
		return nil, fmt.Errorf("primary inventory malformed")
	}
	vsub, ok := inv0["$0x6ebbccb1"].(map[string]any)
	if !ok {
		return nil, fmt.Errorf("vehicle sub-table $0x6ebbccb1 missing")
	}

	listedKeys := make(map[uint32]bool)
	ownedItems := make(map[uint32]bool)
	for _, k := range extractUint32Data(vsub["$0xd65b1f97"]) {
		if k != 0 {
			listedKeys[k] = true
		}
	}
	for _, it := range extractUint32Data(vsub["$0xbe8e255c"]) {
		if it != 0 {
			ownedItems[it] = true
		}
	}

	pBody, okP, err := c.DecodeBlock(BlockVehPayloads)
	if err != nil || !okP || pBody == nil {
		return nil, fmt.Errorf("vehicle payload block 0x7e56d644 missing")
	}
	pList, _ := pBody["$0x74b31be3"].([]any)

	// Also mark model hashes of already-listed records as owned
	ownedModels := make(map[uint32]bool)
	for _, rawElem := range pList {
		em, ok := rawElem.(map[string]any)
		if !ok {
			continue
		}
		rid, okID := asUint32(em["$0x1b60404d"])
		if !okID || !listedKeys[rid] {
			continue
		}
		if bInts := extractInt64Data(em["$0x08ccb621"]); len(bInts) >= 24 {
			var mh [4]byte
			for j := 0; j < 4; j++ {
				mh[j] = byte(bInts[20+j] & 0xff)
			}
			ownedModels[binary.LittleEndian.Uint32(mh[:])] = true
		}
	}

	var out []StolenVehicleEntry
	for idx, rawElem := range pList {
		em, ok := rawElem.(map[string]any)
		if !ok {
			continue
		}
		rid, okID := asUint32(em["$0x1b60404d"])
		if !okID || rid == 0 || listedKeys[rid] {
			continue
		}
		bInts := extractInt64Data(em["$0x08ccb621"])
		if len(bInts) < 54 {
			continue
		}
		blob := make([]byte, len(bInts))
		for i, b := range bInts {
			blob[i] = byte(b & 0xff)
		}
		specH := binary.LittleEndian.Uint32(blob[16:20])
		modH := binary.LittleEndian.Uint32(blob[20:24])
		wc := int(binary.LittleEndian.Uint32(blob[38:42]))
		hasTracker := false
		if 42+wc*4 <= len(blob) {
			for i := 0; i < wc; i++ {
				w := binary.LittleEndian.Uint32(blob[42+i*4 : 46+i*4])
				if StolenOnlyParts[w] {
					hasTracker = true
					break
				}
			}
		}

		meta, hasMeta := vehicleModelsByHash[modH]
		name := fmt.Sprintf("0x%08x", modH)
		cls := "Unknown"
		itemH := modH
		normSpec := specH
		isPolice := false
		excluded := false
		if hasMeta {
			name = meta.Name
			cls = meta.Class
			itemH = meta.ItemHash
			normSpec = meta.NormalSpec
			isPolice = meta.PoliceSpec != 0 && specH == meta.PoliceSpec
			excluded = meta.Excluded
		}
		if RiskyAircraftModels[modH] || RiskyAircraftModels[itemH] {
			excluded = true
		}
		crashName, isCrashProne := CrashProneVehicleModels[modH]
		if !isCrashProne {
			crashName, isCrashProne = CrashProneVehicleModels[itemH]
		}
		if isCrashProne {
			excluded = true
		}
		alreadyOwned := ownedModels[modH] || ownedItems[itemH] || ownedItems[modH]
		keepable := !alreadyOwned && !excluded && itemH != 0
		skipReason := ""
		if alreadyOwned {
			skipReason = "model already owned in garage"
		} else if isCrashProne {
			skipReason = fmt.Sprintf("excluded crash-prone model (%s 0x%08x — crashes PS5 per Save Garage 1.49.0)", crashName, modH)
		} else if excluded {
			skipReason = fmt.Sprintf("excluded class (%s — boats, aircraft, bicycles, trains, trailers not keepable)", cls)
		}

		entry := StolenVehicleEntry{
			Index:         len(out),
			RecordID:      fmt.Sprintf("0x%08x", rid),
			ModelHash:     fmt.Sprintf("0x%08x", modH),
			ItemHash:      fmt.Sprintf("0x%08x", itemH),
			SpecHash:      fmt.Sprintf("0x%08x", specH),
			Name:          name,
			Class:         cls,
			Plate:         extractPlateFromRecord(blob),
			IsPolice:      isPolice,
			HasTracker:    hasTracker,
			AlreadyOwned:  alreadyOwned,
			ExcludedClass: excluded,
			Keepable:      keepable,
			SkipReason:    skipReason,
			PartCount:     wc,
			RawRecordIdx:  idx,
			RecordIDVal:   rid,
			ModelHashVal:  modH,
			ItemHashVal:   itemH,
			SpecHashVal:   specH,
			NormalSpecVal: normSpec,
		}
		if isPolice {
			entry.Notes = append(entry.Notes, "stolen police car: Keep-it converts spec to normal civilian spec while keeping all police parts (light bar & livery)")
		}
		out = append(out, entry)
	}
	return out, nil
}

// KeepStolenVehicles converts one or all unlisted stolen street vehicles into owned
// garage vehicles ("Keep it", modeled on Neon Tide v0.6.14 + Save Garage garage row rules):
//   - Strips stolen-only tracker parts (0xbcd8a25f, 0x41c9fac3) from the 0x7e56d644 record
//     while preserving fuel, damage, and plate TLVs;
//   - Converts stolen police vehicles to their normal civilian spec while keeping police parts;
//   - Adds a game-authentic owned row in inv[0].$0x6ebbccb1 (VehicleBitSets=32, owned=true,
//     free garage spot via resolveFreeGarageSpot, fresh serial, $0xabb1e011 registration).
//
// selector may be "all", a 0-based stolen index, a record hex ID (0x...), or a model name/code.
func KeepStolenVehicles(raw []byte, selector string, allowExperimental bool) ([]byte, []string, error) {
	cPre, err := jsav.Parse(raw)
	if err != nil {
		return nil, nil, err
	}
	invPre, okInv, err := cPre.DecodeBlock(BlockInventory)
	if err != nil || !okInv || invPre == nil {
		return nil, nil, fmt.Errorf("inventory block 0xd3f59a5e missing")
	}
	if err := checkSafeInventoryForGarageEdit(invPre); err != nil {
		return nil, nil, err
	}
	stolen, err := ListStolenVehicles(raw)
	if err != nil {
		return nil, nil, err
	}
	if len(stolen) == 0 {
		return nil, nil, fmt.Errorf("no unlisted stolen vehicles found in vehicle payload block 0x7e56d644")
	}

	sel := strings.ToLower(strings.TrimSpace(selector))
	if sel == "" {
		sel = "all"
	}

	var targets []StolenVehicleEntry
	if sel == "all" {
		for _, s := range stolen {
			if s.Keepable || (allowExperimental && !s.AlreadyOwned) {
				targets = append(targets, s)
			}
		}
		if len(targets) == 0 {
			return nil, nil, fmt.Errorf("found %d unlisted stolen vehicle(s), but none are eligible to keep (already owned or excluded class: boats/aircraft/bicycles)", len(stolen))
		}
	} else {
		var matched *StolenVehicleEntry
		if idxNum, nErr := strconv.Atoi(sel); nErr == nil && idxNum >= 0 && idxNum < len(stolen) {
			matched = &stolen[idxNum]
		} else {
			wantH, isHex := joaat.ParseHash(sel)
			for i := range stolen {
				s := &stolen[i]
				if isHex == nil && (s.RecordIDVal == wantH || s.ModelHashVal == wantH || s.ItemHashVal == wantH) {
					matched = s
					break
				}
				if strings.EqualFold(s.Name, sel) || strings.Contains(strings.ToLower(s.Name), sel) {
					matched = s
					break
				}
				if meta, ok := vehicleModelsByHash[s.ModelHashVal]; ok && strings.EqualFold(meta.Code, sel) {
					matched = s
					break
				}
			}
		}
		if matched == nil {
			return nil, nil, fmt.Errorf("stolen vehicle %q not found (run `garage --list-stolen` to inspect available stolen vehicles)", selector)
		}
		if matched.AlreadyOwned {
			return nil, nil, fmt.Errorf("refusing to keep %s (%s): model is already owned in your garage", matched.Name, matched.RecordID)
		}
		if matched.ExcludedClass && !allowExperimental {
			return nil, nil, fmt.Errorf("refusing to keep %s (%s): %s (pass --allow-experimental to override)", matched.Name, matched.RecordID, matched.SkipReason)
		}
		targets = []StolenVehicleEntry{*matched}
	}

	cur := raw
	var actions []string
	for _, tgt := range targets {
		var msg string
		cur, msg, err = keepOneStolenVehicle(cur, tgt)
		if err != nil {
			return nil, nil, err
		}
		actions = append(actions, msg)
	}
	return cur, actions, nil
}

func keepOneStolenVehicle(raw []byte, tgt StolenVehicleEntry) ([]byte, string, error) {
	c, err := jsav.Parse(raw)
	if err != nil {
		return nil, "", err
	}
	inv, ok, err := c.DecodeBlock(BlockInventory)
	if err != nil || !ok {
		return nil, "", fmt.Errorf("inventory block 0xd3f59a5e missing")
	}
	inv0 := inv["$0x789bdd41"].([]any)[0].(map[string]any)
	vsub := inv0["$0x6ebbccb1"].(map[string]any)
	models := extractUint32Data(vsub["$0xbe8e255c"])
	if len(models) >= MaxGaragePhone {
		return nil, "", fmt.Errorf("garage already has %d vehicles (at/above 40-vehicle phone delivery cap)", len(models))
	}

	// 1. Clean the existing 0x7e56d644 record in place (strip trackers, optionally normalize police spec, recalc CRC32)
	pBody, okP, err := c.DecodeBlock(BlockVehPayloads)
	if err != nil || !okP || pBody == nil {
		return nil, "", fmt.Errorf("vehicle payload block 0x7e56d644 missing")
	}
	pList, _ := pBody["$0x74b31be3"].([]any)
	recIdx := -1
	for i, rawElem := range pList {
		if em, ok := rawElem.(map[string]any); ok {
			if rid, okID := asUint32(em["$0x1b60404d"]); okID && rid == tgt.RecordIDVal {
				recIdx = i
				break
			}
		}
	}
	if recIdx < 0 {
		return nil, "", fmt.Errorf("stolen record %s disappeared from 0x7e56d644", tgt.RecordID)
	}
	recElem := pList[recIdx].(map[string]any)
	bInts := extractInt64Data(recElem["$0x08ccb621"])
	origBlob := make([]byte, len(bInts))
	for i, b := range bInts {
		origBlob[i] = byte(b & 0xff)
	}
	cleanBlob, newCRC, removedParts, convertedPolice, err := cleanStolenVehicleBlob(origBlob, tgt.RecordIDVal, tgt.NormalSpecVal, tgt.IsPolice)
	if err != nil {
		return nil, "", fmt.Errorf("clean stolen record %s: %w", tgt.RecordID, err)
	}
	newBlobInts := make([]int64, len(cleanBlob))
	for i, b := range cleanBlob {
		newBlobInts[i] = int64(b)
	}
	recElem["$0x5405a4f4"] = int64(newCRC)
	recElem["$0x08ccb621"] = map[string]any{
		"$content": "char_array",
		"$data":    newBlobInts,
	}
	encElem, err := json.Marshal(recElem)
	if err != nil {
		return nil, "", err
	}
	pBytes, _ := c.BlockBytes(BlockVehPayloads)
	pEnt, _ := c.ResolveBlock(fmt.Sprintf("0x%08x", BlockVehPayloads))
	elemPath := jsav.ExpandBlockPath(pEnt, pBytes, fmt.Sprintf("$0x74b31be3.%d", recIdx))
	newPBytes, _, _, err := jsav.EditJSONPath(pBytes, elemPath, string(encElem), false)
	if err != nil {
		return nil, "", fmt.Errorf("update cleaned stolen record %s in 0x7e56d644: %w", tgt.RecordID, err)
	}

	// 2. Append owned vehicle row in inv[0].$0x6ebbccb1 pointing to the cleaned record
	tplIdx := -1
	if len(models) > 0 {
		tplIdx = 0
	}
	parentIdx, slotHash, propHash, appendParentUID, foundRealSpot := resolveFreeGarageSpot(inv0, vsub)
	if !foundRealSpot {
		parentIdx, err = resolveGarageParentIdx(inv0, vsub, tplIdx)
		if err != nil {
			return nil, "", err
		}
		slotHash, err = findFreeVehicleSlot(vsub)
		if err != nil {
			return nil, "", err
		}
	}
	newUID := nextFreeInventoryUID(inv)
	usedSerials := make(map[uint32]bool, len(models))
	for _, s := range extractUint32Data(vsub["$0x851442d9"]) {
		usedSerials[s] = true
	}
	freshSerial := uint32(0x61000001)
	for usedSerials[freshSerial] {
		freshSerial++
	}

	rowOverrides := map[string]int64{
		"$0xb4bfeab1": newUID,
		"$0xc5730137": parentIdx,
		"$0xbe8e255c": int64(tgt.ItemHashVal),
		"$0x12ae4287": int64(slotHash),
		"$0xe3fead7a": 1,
		"$0x3ac987de": 0,
		"$0xc63eb2eb": int64(int32(slotHash)),
		"$0x851442d9": int64(int32(freshSerial)),
		"$0xb3d46c50": 0,
		"$0xa5a2cfed": 0,
		"$0xd65b1f97": int64(int32(tgt.RecordIDVal)),
		"$0x28ce0fff": GarageVehBitSet, // 32 (owned, parked, not tagged/stolen)
		"$0xfb1eff6a": 0,
		"$0xb4ca9f4d": int64(int32(propHash)),
		"$0xa0481ea1": 0,
		"$0xcba9e511": 0,
		"$0x6a775761": 0,
	}

	blkBytes, _ := c.BlockBytes(BlockInventory)
	ent, _ := c.ResolveBlock(fmt.Sprintf("0x%08x", BlockInventory))
	if appendParentUID != 0 {
		reg := extractInt64Data(inv0["$0xd558e4da"])
		reg = append(append([]int64(nil), reg...), appendParentUID)
		regPath := "$0x789bdd41.0.$0xd558e4da.$data"
		if _, isArr := inv0["$0xd558e4da"].([]any); isArr {
			regPath = "$0x789bdd41.0.$0xd558e4da"
		}
		p := jsav.ExpandBlockPath(ent, blkBytes, regPath)
		var rErr error
		blkBytes, _, _, rErr = jsav.EditJSONPath(blkBytes, p, formatInt64ArrayJSON(reg), false)
		if rErr != nil {
			return nil, "", fmt.Errorf("register empty garage parent UID: %w", rErr)
		}
	}
	newInvBytes, err := appendVehicleRow(ent, blkBytes, inv0, vsub, len(models), tplIdx, rowOverrides)
	if err != nil {
		return nil, "", err
	}

	replacements := map[uint32][]byte{
		BlockInventory:   newInvBytes,
		BlockVehPayloads: newPBytes,
	}
	if err := syncAddedVehicleOwnershipAndCompendium(c, replacements, tgt.ModelHashVal); err != nil {
		return nil, "", fmt.Errorf("sync kept vehicle ownership/compendium: %w", err)
	}
	rebuilt, err := c.ReplaceBlocks(replacements)
	if err != nil {
		return nil, "", err
	}

	extra := ""
	if convertedPolice {
		extra = fmt.Sprintf(", police spec -> normal spec 0x%08x (police parts kept)", tgt.NormalSpecVal)
	}
	plateNote := ""
	if tgt.Plate != "" {
		plateNote = fmt.Sprintf(", plate=%q", tgt.Plate)
	}
	msg := fmt.Sprintf("[EXPERIMENTAL — Neon Tide v0.6.14 Keep-it] kept stolen %s (record %s, item 0x%08x, stripped %d tracker word(s)%s%s, CRC32 0x%08x) at garage index %d",
		tgt.Name, tgt.RecordID, tgt.ItemHashVal, removedParts, plateNote, extra, newCRC, len(models))
	return rebuilt, msg, nil
}
