package gta6

import (
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"strconv"
	"strings"

	"gta6-save-cli/internal/joaat"
	"gta6-save-cli/internal/jsav"
)

// GarageUpgradeSpec defines a PS5-tested performance upgrade whose inventory item and
// binary record word are identical across every GTA VI vehicle class
// (Save Garage 1.49.0 engine/garage.py:409-421, "Confirmed on a PS5").
type GarageUpgradeSpec struct {
	Key        string
	Label      string
	SlotSuffix string
	ItemHash   uint32
	RecordWord uint32
}

var (
	GarageUpgradeOrder = []string{"turbo", "transmission", "nitrous"}
	GarageUpgradeSpecs = map[string]GarageUpgradeSpec{
		"turbo": {
			Key:        "turbo",
			Label:      "Turbo",
			SlotSuffix: "induction",
			ItemHash:   0xd543d54b,
			RecordWord: 0x03b0dbd7,
		},
		"transmission": {
			Key:        "transmission",
			Label:      "Transmission",
			SlotSuffix: "transmission",
			ItemHash:   0xd82793df,
			RecordWord: 0x20d4dd0a,
		},
		"nitrous": {
			Key:        "nitrous",
			Label:      "Nitrous",
			SlotSuffix: "boost",
			ItemHash:   joaat.Hash("vehiclemod_nitrous_boost_basic"),
			RecordWord: joaat.Hash("nitrous_boost_basic"),
		},
	}
)

type inv0MainRowSpec struct {
	GUID       int64
	ParentGUID int64
	ItemHash   uint32
	SlotHash   uint32
	Qty        int64
	Equipped   bool
}

// allocInv0GUIDBlock allocates n contiguous 64-bit GUIDs under the save's own 32-bit
// high prefix (matching Save Garage engine/garage.py _Guids), guaranteed unused across
// every table of every inventory container in the save.
func allocInv0GUIDBlock(inv map[string]any, used map[uint64]bool, n int) []int64 {
	var ownHi uint64
	containers, _ := inv["$0x789bdd41"].([]any)
	if len(containers) > 0 {
		if inv0, ok := containers[0].(map[string]any); ok {
			if mainSub, ok := inv0["$0xfc8f2620"].(map[string]any); ok {
				for _, g := range extractInt64Data(mainSub["$0xb4bfeab1"]) {
					if g != 0 {
						ownHi = uint64(g) >> 32
						break
					}
				}
			}
		}
	}
	var maxLo uint64
	for u := range used {
		if (u >> 32) == ownHi {
			lo := u & 0xffffffff
			if lo > maxLo {
				maxLo = lo
			}
		}
	}
	startLo := maxLo + 1000
	if startLo+uint64(n) >= 0xffffffff {
		// Fall back to scanning from 1000 for a free gap
		startLo = 1000
	}
	for {
		ok := true
		for i := 0; i < n; i++ {
			cand := (ownHi << 32) | ((startLo + uint64(i)) & 0xffffffff)
			if cand == 0 || used[cand] {
				ok = false
				startLo += uint64(i) + 1
				break
			}
		}
		if ok {
			break
		}
	}
	out := make([]int64, n)
	for i := 0; i < n; i++ {
		cand := (ownHi << 32) | ((startLo + uint64(i)) & 0xffffffff)
		used[cand] = true
		out[i] = int64(cand)
	}
	return out
}

// appendInv0MainRows appends one or more main-table rows to inv[0].$0xfc8f2620,
// registers any newly referenced parent GUIDs in inv[0].$0xd558e4da, and registers
// each new row as ((rowIdx << 4) | 1) in inv[0].$0xabb1e011.
func appendInv0MainRows(ent jsav.BlockEntry, blkBytes []byte, inv0 map[string]any, rows []inv0MainRowSpec) ([]byte, error) {
	if len(rows) == 0 {
		return blkBytes, nil
	}
	mainSub, ok := inv0["$0xfc8f2620"].(map[string]any)
	if !ok {
		return nil, fmt.Errorf("primary inventory main table $0xfc8f2620 missing")
	}

	parents := append([]int64(nil), extractInt64Data(inv0["$0xd558e4da"])...)
	parentIdx := make(map[int64]int64, len(parents)+len(rows))
	for i, pg := range parents {
		if _, exists := parentIdx[pg]; !exists {
			parentIdx[pg] = int64(i)
		}
	}
	parentsAdded := false
	resolvedParents := make([]int64, len(rows))
	for i, r := range rows {
		if idx, exists := parentIdx[r.ParentGUID]; exists {
			resolvedParents[i] = idx
		} else {
			idx := int64(len(parents))
			parents = append(parents, r.ParentGUID)
			parentIdx[r.ParentGUID] = idx
			resolvedParents[i] = idx
			parentsAdded = true
		}
	}

	items := append([]int64(nil), extractInt64Data(inv0["$0xabb1e011"])...)
	// Save Garage v1.56.0 (money.py item_cap): never refuse a retail save for items it already has (observed up to 5,492).
	if capN := ItemCapFor(len(items)); len(items)+len(rows) > capN {
		return nil, fmt.Errorf("inventory item budget exceeded (%d + %d > %d)", len(items), len(rows), capN)
	}

	guids := append([]int64(nil), extractInt64Data(mainSub["$0xb4bfeab1"])...)
	pidxs := append([]int64(nil), extractInt64Data(mainSub["$0xc5730137"])...)
	itemIDs := append([]uint32(nil), extractUint32Data(mainSub["$0xbe8e255c"])...)
	slotIDs := append([]uint32(nil), extractUint32Data(mainSub["$0x12ae4287"])...)
	qtys := append([]int64(nil), extractInt64Data(mainSub["$0xe3fead7a"])...)
	flags := append([]bool(nil), extractBoolData(mainSub["$0x63b44f39"])...)

	baseRow := len(guids)
	if len(pidxs) != baseRow || len(itemIDs) != baseRow || len(slotIDs) != baseRow || len(qtys) != baseRow || len(flags) != baseRow {
		return nil, fmt.Errorf("primary inventory main table $0xfc8f2620 has mismatched column lengths")
	}

	for i, r := range rows {
		guids = append(guids, r.GUID)
		pidxs = append(pidxs, resolvedParents[i])
		itemIDs = append(itemIDs, r.ItemHash)
		slotIDs = append(slotIDs, r.SlotHash)
		qtys = append(qtys, r.Qty)
		flags = append(flags, r.Equipped)
		items = append(items, (int64(baseRow+i)<<4)|1)
	}

	cur := blkBytes
	editCol := func(node any, rel string, literal string) error {
		path := rel + ".$data"
		if _, isArr := node.([]any); isArr {
			path = rel
		}
		full := jsav.ExpandBlockPath(ent, cur, path)
		var err error
		cur, _, _, err = jsav.EditJSONPath(cur, full, literal, false)
		return err
	}

	if parentsAdded {
		if err := editCol(inv0["$0xd558e4da"], "$0x789bdd41.0.$0xd558e4da", formatInt64ArrayJSON(parents)); err != nil {
			return nil, fmt.Errorf("update ParentGuids $0xd558e4da: %w", err)
		}
	}
	if err := editCol(inv0["$0xabb1e011"], "$0x789bdd41.0.$0xabb1e011", formatInt64ArrayJSON(items)); err != nil {
		return nil, fmt.Errorf("update Items $0xabb1e011: %w", err)
	}
	if err := editCol(mainSub["$0xb4bfeab1"], "$0x789bdd41.0.$0xfc8f2620.$0xb4bfeab1", formatInt64ArrayJSON(guids)); err != nil {
		return nil, fmt.Errorf("update main GUIDs: %w", err)
	}
	if err := editCol(mainSub["$0xc5730137"], "$0x789bdd41.0.$0xfc8f2620.$0xc5730137", formatInt64ArrayJSON(pidxs)); err != nil {
		return nil, fmt.Errorf("update main parents: %w", err)
	}
	if err := editCol(mainSub["$0xbe8e255c"], "$0x789bdd41.0.$0xfc8f2620.$0xbe8e255c", formatUint32ArrayJSON(itemIDs)); err != nil {
		return nil, fmt.Errorf("update main items: %w", err)
	}
	if err := editCol(mainSub["$0x12ae4287"], "$0x789bdd41.0.$0xfc8f2620.$0x12ae4287", formatUint32ArrayJSON(slotIDs)); err != nil {
		return nil, fmt.Errorf("update main slots: %w", err)
	}
	if err := editCol(mainSub["$0xe3fead7a"], "$0x789bdd41.0.$0xfc8f2620.$0xe3fead7a", formatInt64ArrayJSON(qtys)); err != nil {
		return nil, fmt.Errorf("update main qty: %w", err)
	}
	if err := editCol(mainSub["$0x63b44f39"], "$0x789bdd41.0.$0xfc8f2620.$0x63b44f39", formatBoolArrayJSON(flags)); err != nil {
		return nil, fmt.Errorf("update main equipped: %w", err)
	}
	return cur, nil
}

// resolveModelCodeForUpgrade returns the lowercase GTA VI model code name
// (e.g. "tempesta", "comet6", "buffalo4") required to build slotid_vmod_<model>_base_<slot>.
func resolveModelCodeForUpgrade(itemHash uint32, recModelHash uint32) string {
	if recModelHash != 0 {
		if m, ok := vehicleModelsByHash[recModelHash]; ok && m.Code != "" {
			return strings.ToLower(m.Code)
		}
	}
	if itemHash != 0 {
		if m, ok := vehicleModelsByHash[itemHash]; ok && m.Code != "" {
			return strings.ToLower(m.Code)
		}
		for _, m := range vehicleModelsByHash {
			if m.ItemHash == itemHash && m.Code != "" {
				return strings.ToLower(m.Code)
			}
		}
	}
	// Fallback to embedded Starocean101 templates
	loadEmbeddedCarTemplates()
	for _, tpl := range carTemplatesList {
		if (recModelHash != 0 && tpl.ModelHash == recModelHash) || (itemHash != 0 && tpl.ItemHash == itemHash) {
			if tpl.ModelID != "" {
				return strings.ToLower(tpl.ModelID)
			}
		}
	}
	return ""
}

// parseVehicleRecordWords validates the binary vehicle record header & TLV framing
// and returns the Tag-1 word list and header model hash (bytes 20..24).
func parseVehicleRecordWords(blob []byte) ([]uint32, uint32, error) {
	if len(blob) < 54 {
		return nil, 0, fmt.Errorf("vehicle record too short (%d bytes)", len(blob))
	}
	u32 := func(off int) uint32 { return binary.LittleEndian.Uint32(blob[off : off+4]) }
	if int(u32(0)) != len(blob) || u32(4) != 0 || u32(8) != 10 || u32(12) != 1 || u32(26) != 1 {
		return nil, 0, fmt.Errorf("unsupported vehicle record header")
	}
	partsSize := int(u32(30))
	wc := int(u32(38))
	if partsSize != 4+wc*4 || 42+wc*4 > len(blob)-12 {
		return nil, 0, fmt.Errorf("invalid vehicle record Tag-1 parts layout")
	}
	words := make([]uint32, wc)
	for i := 0; i < wc; i++ {
		words[i] = u32(42 + i*4)
	}
	return words, u32(20), nil
}

// appendVehicleRecordWords appends missing u32 mod words to the end of Tag-1 in a
// 0x7e56d644 binary record, updating total length, Tag-1 payload length, and word count
// (Save Garage 1.49.0 engine/garage.py:811-835 `record_add_words`).
func appendVehicleRecordWords(blob []byte, addWords []uint32) ([]byte, int, error) {
	words, _, err := parseVehicleRecordWords(blob)
	if err != nil {
		return nil, 0, err
	}
	have := make(map[uint32]bool, len(words))
	for _, w := range words {
		have[w] = true
	}
	var toAdd []uint32
	for _, w := range addWords {
		if !have[w] {
			have[w] = true
			toAdd = append(toAdd, w)
		}
	}
	if len(toAdd) == 0 {
		return blob, 0, nil
	}
	wc := len(words)
	wc2 := wc + len(toAdd)
	cut := 42 + wc*4
	out := make([]byte, 0, len(blob)+len(toAdd)*4)
	out = append(out, blob[:cut]...)
	var tmp [4]byte
	for _, w := range toAdd {
		binary.LittleEndian.PutUint32(tmp[:], w)
		out = append(out, tmp[:]...)
	}
	out = append(out, blob[cut:]...)
	binary.LittleEndian.PutUint32(out[0:4], uint32(len(out)))
	binary.LittleEndian.PutUint32(out[30:34], uint32(4*wc2+4))
	binary.LittleEndian.PutUint32(out[38:42], uint32(wc2))
	return out, len(toAdd), nil
}

// UpgradeGarageVehicles installs PS5-tested performance upgrades (turbo, transmission, nitrous)
// on one or more garage vehicles (target: "all" or comma-separated indices like "0,2").
// Writes both the inventory child row in inv[0].$0xfc8f2620 (under the vehicle's UID at
// slotid_vmod_<model>_base_<slot>) AND the matching Tag-1 word in block 0x7e56d644 with updated CRC-32.
// Idempotent: upgrades already installed are skipped cleanly.
func UpgradeGarageVehicles(raw []byte, target string, upgradeNames []string) ([]byte, []string, error) {
	var specs []GarageUpgradeSpec
	seenSpec := make(map[string]bool)
	if len(upgradeNames) == 0 {
		for _, k := range GarageUpgradeOrder {
			specs = append(specs, GarageUpgradeSpecs[k])
		}
	} else {
		for _, rawName := range upgradeNames {
			for _, tok := range strings.Split(rawName, ",") {
				k := strings.ToLower(strings.TrimSpace(tok))
				if k == "" {
					continue
				}
				if k == "all" {
					for _, ak := range GarageUpgradeOrder {
						if !seenSpec[ak] {
							seenSpec[ak] = true
							specs = append(specs, GarageUpgradeSpecs[ak])
						}
					}
					continue
				}
				sp, ok := GarageUpgradeSpecs[k]
				if !ok {
					return nil, nil, fmt.Errorf("unknown car upgrade %q (valid: turbo, transmission, nitrous, all)", tok)
				}
				if !seenSpec[k] {
					seenSpec[k] = true
					specs = append(specs, sp)
				}
			}
		}
	}
	if len(specs) == 0 {
		return nil, nil, fmt.Errorf("no valid car upgrades specified (valid: turbo, transmission, nitrous, all)")
	}

	c, err := jsav.Parse(raw)
	if err != nil {
		return nil, nil, err
	}
	inv, ok, err := c.DecodeBlock(BlockInventory)
	if err != nil || !ok || inv == nil {
		return nil, nil, fmt.Errorf("inventory block 0xd3f59a5e missing")
	}
	containers, _ := inv["$0x789bdd41"].([]any)
	if len(containers) == 0 {
		return nil, nil, fmt.Errorf("primary inventory missing")
	}
	inv0, ok := containers[0].(map[string]any)
	if !ok {
		return nil, nil, fmt.Errorf("primary inventory malformed")
	}
	vsub, ok := inv0["$0x6ebbccb1"].(map[string]any)
	if !ok {
		return nil, nil, fmt.Errorf("vehicle sub-table $0x6ebbccb1 missing")
	}
	mainSub, ok := inv0["$0xfc8f2620"].(map[string]any)
	if !ok {
		return nil, nil, fmt.Errorf("main inventory sub-table $0xfc8f2620 missing")
	}
	if err := checkSafeInventoryForGarageEdit(inv); err != nil {
		return nil, nil, err
	}

	vItems := extractUint32Data(vsub["$0xbe8e255c"])
	vUIDs := extractInt64Data(vsub["$0xb4bfeab1"])
	vKeys := extractUint32Data(vsub["$0xd65b1f97"])
	if len(vItems) == 0 {
		return nil, nil, fmt.Errorf("garage has no vehicles")
	}

	// Resolve requested vehicle indices
	allMode := strings.EqualFold(strings.TrimSpace(target), "all")
	var indices []int
	seenIdx := make(map[int]bool)
	if allMode {
		for i := range vItems {
			indices = append(indices, i)
		}
	} else {
		for _, tok := range strings.Split(target, ",") {
			tok = strings.TrimSpace(tok)
			if tok == "" {
				continue
			}
			idx, err := strconv.Atoi(tok)
			if err != nil || idx < 0 || idx >= len(vItems) {
				return nil, nil, fmt.Errorf("vehicle index %q out of range (0..%d)", tok, len(vItems)-1)
			}
			if !seenIdx[idx] {
				seenIdx[idx] = true
				indices = append(indices, idx)
			}
		}
	}
	if len(indices) == 0 {
		return nil, nil, fmt.Errorf("no vehicle index specified (use --upgrade-idx N or --upgrade-idx all)")
	}

	// Decode vehicle payload block 0x7e56d644
	pBody, okP, err := c.DecodeBlock(BlockVehPayloads)
	if err != nil || !okP || pBody == nil {
		return nil, nil, fmt.Errorf("vehicle payload block 0x7e56d644 missing")
	}
	pList, _ := pBody["$0x74b31be3"].([]any)
	recIndexByID := make(map[uint32]int, len(pList))
	recCountByID := make(map[uint32]int, len(pList))
	for i, rawEl := range pList {
		em, ok := rawEl.(map[string]any)
		if !ok {
			continue
		}
		if id, okID := asUint32(em["$0x1b60404d"]); okID && id != 0 {
			recIndexByID[id] = i
			recCountByID[id]++
		}
	}
	// Check record sharing across vehicles
	vehRefCount := make(map[uint32]int, len(vKeys))
	for _, k := range vKeys {
		if k != 0 {
			vehRefCount[k]++
		}
	}

	// Index main-table rows by GUID and child rows by parent GUID so we verify
	// parked garage spots (Save Garage garage.py: only cars parked in a garage_0N spot,
	// never personal/phone/impound/exclusive cars) and check existing mod slots.
	parentsReg := extractInt64Data(inv0["$0xd558e4da"])
	mGUIDs := extractInt64Data(mainSub["$0xb4bfeab1"])
	mParentIdxs := extractInt64Data(mainSub["$0xc5730137"])
	mItems := extractUint32Data(mainSub["$0xbe8e255c"])
	mSlots := extractUint32Data(mainSub["$0x12ae4287"])
	type mainRowInfo struct {
		guid       int64
		parentGUID int64
		item       uint32
		slot       uint32
	}
	mainByGUID := make(map[int64]mainRowInfo, len(mGUIDs))
	type childItem struct {
		item uint32
		slot uint32
	}
	childrenByParent := make(map[int64][]childItem)
	for i := 0; i < len(mGUIDs) && i < len(mParentIdxs) && i < len(mItems) && i < len(mSlots); i++ {
		var pg int64
		pi := int(mParentIdxs[i])
		if pi >= 0 && pi < len(parentsReg) {
			pg = parentsReg[pi]
			childrenByParent[pg] = append(childrenByParent[pg], childItem{item: mItems[i], slot: mSlots[i]})
		}
		mainByGUID[mGUIDs[i]] = mainRowInfo{guid: mGUIDs[i], parentGUID: pg, item: mItems[i], slot: mSlots[i]}
	}
	vParentIdxs := extractInt64Data(vsub["$0xc5730137"])
	vSlots := extractUint32Data(vsub["$0x12ae4287"])
	spotSlots := map[uint32]bool{
		joaat.Hash("slotid_vehicle_0"): true,
		joaat.Hash("slotid_vehicle_1"): true,
		joaat.Hash("slotid_vehicle_2"): true,
	}
	impoundProps := make(map[uint32]bool)
	for _, p := range KnownProperties {
		if p.Kind == "impound" {
			impoundProps[p.ID] = true
		}
	}
	isParkedGarageCar := func(idx int) bool {
		if idx >= len(vParentIdxs) || idx >= len(vSlots) || !spotSlots[vSlots[idx]] {
			return false
		}
		pi := int(vParentIdxs[idx])
		if pi < 0 || pi >= len(parentsReg) {
			return false
		}
		par, ok := mainByGUID[parentsReg[pi]]
		if !ok || par.slot != slotGarage {
			return false
		}
		if cont, okC := mainByGUID[par.parentGUID]; okC {
			if prop, okP := mainByGUID[cont.parentGUID]; okP && impoundProps[prop.item] {
				return false
			}
		}
		return true
	}

	usedUIDs := collectAllInventoryUIDs(inv)
	var newMainRows []inv0MainRowSpec
	type recEdit struct {
		recIdx int
		blob   []byte
		crcVal int64
	}
	var recEdits []recEdit
	var actions []string

	for _, idx := range indices {
		if idx >= len(vUIDs) || idx >= len(vKeys) {
			continue
		}
		vUID := vUIDs[idx]
		vKey := vKeys[idx]
		vItem := vItems[idx]
		vName := vehicleDisplayName(vItem)

		if !isParkedGarageCar(idx) {
			if allMode {
				continue
			}
			return nil, nil, fmt.Errorf("vehicle #%d (%s) is not parked in a garage spot (Save Garage only upgrades parked garage cars)", idx, vName)
		}

		if vKey == 0 {
			if allMode {
				continue
			}
			return nil, nil, fmt.Errorf("vehicle #%d (%s) has no 0x7e56d644 vehicle record", idx, vName)
		}
		if vehRefCount[vKey] > 1 || recCountByID[vKey] != 1 {
			if allMode {
				continue
			}
			return nil, nil, fmt.Errorf("vehicle #%d (%s) record 0x%08x is missing or shared", idx, vName, vKey)
		}
		recIdx := recIndexByID[vKey]
		em, _ := pList[recIdx].(map[string]any)
		blobInts := extractInt64Data(em["$0x08ccb621"])
		blob := make([]byte, len(blobInts))
		for i, b := range blobInts {
			blob[i] = byte(b & 0xff)
		}
		words, recModelHash, err := parseVehicleRecordWords(blob)
		if err != nil {
			if allMode {
				continue
			}
			return nil, nil, fmt.Errorf("vehicle #%d (%s): %w", idx, vName, err)
		}
		modelCode := resolveModelCodeForUpgrade(vItem, recModelHash)
		if modelCode == "" {
			if allMode {
				continue
			}
			return nil, nil, fmt.Errorf("vehicle #%d (%s) has unknown model code (cannot compute slotid_vmod_<model>_base_<slot>)", idx, vName)
		}

		wordSet := make(map[uint32]bool, len(words))
		for _, w := range words {
			wordSet[w] = true
		}
		kids := childrenByParent[vUID]

		var addWords []uint32
		var rowSpecs []struct {
			item uint32
			slot uint32
		}
		var installedLabels []string

		for _, sp := range specs {
			slotHash := vehicleUpgradeSlotHash(modelCode, sp)
			hasRow := false
			slotBusy := false
			for _, k := range kids {
				if k.slot == slotHash {
					if k.item == sp.ItemHash {
						hasRow = true
					} else {
						slotBusy = true
					}
				}
			}
			if slotBusy {
				if allMode {
					continue
				}
				return nil, nil, fmt.Errorf("vehicle #%d (%s) %s slot (0x%08x) is already occupied by another part", idx, vName, sp.Label, slotHash)
			}
			hasWord := wordSet[sp.RecordWord]
			if hasRow && hasWord {
				continue
			}
			if !hasRow {
				rowSpecs = append(rowSpecs, struct {
					item uint32
					slot uint32
				}{item: sp.ItemHash, slot: slotHash})
			}
			if !hasWord {
				addWords = append(addWords, sp.RecordWord)
			}
			installedLabels = append(installedLabels, sp.Label)
		}

		if len(installedLabels) == 0 {
			continue
		}
		if len(rowSpecs) > 0 {
			guids := allocInv0GUIDBlock(inv, usedUIDs, len(rowSpecs))
			for i, rs := range rowSpecs {
				newMainRows = append(newMainRows, inv0MainRowSpec{
					GUID:       guids[i],
					ParentGUID: vUID,
					ItemHash:   rs.item,
					SlotHash:   rs.slot,
					Qty:        1,
					Equipped:   false,
				})
			}
		}
		if len(addWords) > 0 {
			newBlob, addedCount, err := appendVehicleRecordWords(blob, addWords)
			if err != nil {
				return nil, nil, fmt.Errorf("vehicle #%d (%s) record edit: %w", idx, vName, err)
			}
			if addedCount > 0 {
				newCRC := crc32.ChecksumIEEE(newBlob)
				oldCRC, _ := asInt64(em["$0x5405a4f4"])
				crcVal := int64(newCRC)
				if oldCRC < 0 && newCRC >= 0x80000000 {
					crcVal = int64(int32(newCRC))
				}
				recEdits = append(recEdits, recEdit{recIdx: recIdx, blob: newBlob, crcVal: crcVal})
			}
		}
		actions = append(actions, fmt.Sprintf("upgraded vehicle #%d (%s, record 0x%08x): +%s [PS5-tested]", idx, vName, vKey, strings.Join(installedLabels, ", ")))
	}

	if len(newMainRows) == 0 && len(recEdits) == 0 {
		return raw, []string{"car upgrades: all requested upgrades already installed (no changes)"}, nil
	}

	repl := make(map[uint32][]byte)
	if len(newMainRows) > 0 {
		invBytes, _ := c.BlockBytes(BlockInventory)
		invEnt, _ := c.ResolveBlock(fmt.Sprintf("0x%08x", BlockInventory))
		nextInv, err := appendInv0MainRows(invEnt, invBytes, inv0, newMainRows)
		if err != nil {
			return nil, nil, err
		}
		repl[BlockInventory] = nextInv
	}
	if len(recEdits) > 0 {
		pBytes, _ := c.BlockBytes(BlockVehPayloads)
		pEnt, _ := c.ResolveBlock(fmt.Sprintf("0x%08x", BlockVehPayloads))
		curP := pBytes
		for _, re := range recEdits {
			bInts := make([]int64, len(re.blob))
			for i, b := range re.blob {
				bInts[i] = int64(b)
			}
			dataPath := jsav.ExpandBlockPath(pEnt, curP, fmt.Sprintf("$0x74b31be3.%d.$0x08ccb621.$data", re.recIdx))
			curP, _, _, err = jsav.EditJSONPath(curP, dataPath, formatInt64ArrayJSON(bInts), false)
			if err != nil {
				return nil, nil, fmt.Errorf("write upgraded vehicle blob[%d]: %w", re.recIdx, err)
			}
			crcPath := jsav.ExpandBlockPath(pEnt, curP, fmt.Sprintf("$0x74b31be3.%d.$0x5405a4f4", re.recIdx))
			curP, _, _, err = jsav.EditJSONPath(curP, crcPath, strconv.FormatInt(re.crcVal, 10), false)
			if err != nil {
				return nil, nil, fmt.Errorf("write upgraded vehicle CRC[%d]: %w", re.recIdx, err)
			}
		}
		repl[BlockVehPayloads] = curP
	}

	rebuilt, err := c.ReplaceBlocks(repl)
	if err != nil {
		return nil, nil, err
	}
	return rebuilt, actions, nil
}

// vehicleUpgradeSlotHash returns the inventory slot hash for a car upgrade,
// applying verified per-model exceptions (Emerus nitrous slot 0x493f91ad; Astra XO / Save Garage).
func vehicleUpgradeSlotHash(modelCode string, sp GarageUpgradeSpec) uint32 {
	if strings.EqualFold(modelCode, "emerus") && sp.Key == "nitrous" {
		return 0x493f91ad
	}
	return joaat.Hash(fmt.Sprintf("slotid_vmod_%s_base_%s", strings.ToLower(modelCode), sp.SlotSuffix))
}

// checkInventoryNotDamaged refuses any garage edit (including --remove, --untag,
// and --plate) on saves whose inventory tables have structural damage (column
// mismatch, broken parents, bad index, or duplicate rows). Unlike
// checkSafeInventoryForGarageEdit, it does NOT apply the >40-vehicle cap, because
// non-row-adding edits (--remove, --untag, --plate) are safe on >40-car garages
// (and --remove is how a user gets back under 40 cars).
func checkInventoryNotDamaged(inv map[string]any) error {
	for _, iss := range checkInventoryTableIntegrity(inv) {
		if iss.Severity == "error" {
			return fmt.Errorf("refusing garage edit: damaged inventory detected (%s: %s); run 'gta6lab doctor --repair all --apply' first", iss.ID, iss.Message)
		}
	}
	return nil
}

// checkSafeInventoryForGarageEdit refuses row-adding garage edits (--add-car,
// --add-big, --import-car, --keep-stolen, --upgrade-idx, --give-property) on
// saves whose garage exceeds the 40-vehicle phone delivery cap or whose inventory
// tables have structural damage.
func checkSafeInventoryForGarageEdit(inv map[string]any) error {
	if containers, ok := inv["$0x789bdd41"].([]any); ok && len(containers) > 0 {
		if inv0, ok0 := containers[0].(map[string]any); ok0 {
			if vsub, okV := inv0["$0x6ebbccb1"].(map[string]any); okV {
				if n := len(extractUint32Data(vsub["$0xbe8e255c"])); n > MaxGaragePhone {
					return fmt.Errorf("refusing garage edit: garage has %d vehicles (>%d phone delivery cap; remove excess cars first with 'gta6lab garage --remove ...')", n, MaxGaragePhone)
				}
			}
		}
	}
	return checkInventoryNotDamaged(inv)
}
