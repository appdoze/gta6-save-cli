package gta6

import (
	"fmt"
	"strconv"
	"strings"

	"gta6-save-cli/internal/joaat"
	"gta6-save-cli/internal/jsav"
)

const (
	// VehicleTagBit (0x10) in VehicleBitSets ($0x28ce0fff): inferred red "tagged" bit
	// from Save Garage 1.49.0 engine/garage.py:167-205, 337-348, 1668-1751 (NOT PS5-tested yet).
	VehicleTagBit int64 = 0x10
)

// UntagVehicles clears the inferred red-tag bit (0x10) in inv[0].$0x6ebbccb1.$0x28ce0fff
// on editor-added garage cars matching Save Garage 1.49.0's `untag` rules
// (engine/garage.py:1668-1751, EXPERIMENTAL — not PS5-tested yet):
//   - Refuses on damaged inventories (Z2: allows >40-car garages because untag adds no rows).
//   - Requires allowExperimental=true.
//   - Only clears 0x10 on non-edition, parked garage cars that have a 0x7e56d644 record AND
//     exhibit an editor-added shape (either a slotid_registration child row under the car, or
//     a 0x7e56d644 record with bytes 24..25 == 0). Game-marked cars are left untouched.
//   - selector may be "all", a 0-based garage index, or a 0x... record ID.
func UntagVehicles(raw []byte, selector string, allowExperimental bool) ([]byte, []string, error) {
	if !allowExperimental {
		return nil, nil, fmt.Errorf("--untag is experimental (inferred red-tag bit 0x10, not PS5-tested yet; pass --allow-experimental to override)")
	}
	sel := strings.TrimSpace(selector)
	if sel == "" {
		sel = "all"
	}

	c, err := jsav.Parse(raw)
	if err != nil {
		return nil, nil, err
	}
	inv, ok, err := c.DecodeBlock(BlockInventory)
	if err != nil || !ok || inv == nil {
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

	vUIDs := extractInt64Data(vsub["$0xb4bfeab1"])
	vParents := extractInt64Data(vsub["$0xc5730137"])
	vItems := extractUint32Data(vsub["$0xbe8e255c"])
	vSlots := extractUint32Data(vsub["$0x12ae4287"])
	vKeys := extractUint32Data(vsub["$0xd65b1f97"])
	vBitsNode, hasBits := vsub["$0x28ce0fff"]
	if !hasBits {
		return nil, nil, fmt.Errorf("vehicle bitset column $0x28ce0fff missing")
	}
	vBits := extractInt64Data(vBitsNode)
	n := len(vItems)
	if len(vUIDs) != n || len(vParents) != n || len(vSlots) != n || len(vKeys) != n || len(vBits) != n {
		return nil, nil, fmt.Errorf("vehicle sub-table $0x6ebbccb1 has mismatched column lengths")
	}

	// Build main-table lookup + child rows per parent GUID
	parentsReg := extractInt64Data(inv0["$0xd558e4da"])
	mGUIDs := extractInt64Data(mainSub["$0xb4bfeab1"])
	mParents := extractInt64Data(mainSub["$0xc5730137"])
	mItems := extractUint32Data(mainSub["$0xbe8e255c"])
	mSlots := extractUint32Data(mainSub["$0x12ae4287"])

	type mainRow struct {
		guid       int64
		parentGUID int64
		item       uint32
		slot       uint32
	}
	mainByGUID := make(map[int64]mainRow, len(mGUIDs))
	hasRegChild := make(map[int64]bool)
	slotReg := joaat.Hash("slotid_registration")
	itemExclusive := joaat.Hash("vehicle_storage_exclusive")
	for i := 0; i < len(mGUIDs) && i < len(mParents) && i < len(mItems) && i < len(mSlots); i++ {
		var pg int64
		if pi := int(mParents[i]); pi >= 0 && pi < len(parentsReg) {
			pg = parentsReg[pi]
			if mSlots[i] == slotReg {
				hasRegChild[pg] = true
			}
		}
		mainByGUID[mGUIDs[i]] = mainRow{guid: mGUIDs[i], parentGUID: pg, item: mItems[i], slot: mSlots[i]}
	}

	// Read 16-bit record numbers (bytes 24..25) from 0x7e56d644 payloads
	recNumByKey := make(map[uint32]uint16)
	if pBody, okP, _ := c.DecodeBlock(BlockVehPayloads); okP && pBody != nil {
		if pList, okL := pBody["$0x74b31be3"].([]any); okL {
			for _, rawEl := range pList {
				em, ok := rawEl.(map[string]any)
				if !ok {
					continue
				}
				pid, okID := asUint32(em["$0x1b60404d"])
				if !okID || pid == 0 {
					continue
				}
				blobInts := extractInt64Data(em["$0x08ccb621"])
				if len(blobInts) >= 26 {
					lo := uint16(blobInts[24] & 0xff)
					hi := uint16(blobInts[25] & 0xff)
					recNumByKey[pid] = lo | (hi << 8)
				}
			}
		}
	}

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

	// Classify each tagged vehicle exactly like Save Garage `_untag_state`
	untagReason := func(i int) (tagged bool, blockReason string) {
		if (vBits[i] & VehicleTagBit) == 0 {
			return false, ""
		}
		pi := int(vParents[i])
		var par mainRow
		var hasPar bool
		if pi >= 0 && pi < len(parentsReg) {
			par, hasPar = mainByGUID[parentsReg[pi]]
		}
		if hasPar && par.item == itemExclusive {
			return true, "edition"
		}
		key := vKeys[i]
		if key == 0 {
			return true, "no_record"
		}
		if !hasPar || par.slot != slotGarage || !spotSlots[vSlots[i]] {
			return true, "not_parked"
		}
		if cont, okC := mainByGUID[par.parentGUID]; okC {
			if prop, okP := mainByGUID[cont.parentGUID]; okP && impoundProps[prop.item] {
				return true, "not_parked"
			}
		}
		recNum, hasRec := recNumByKey[key]
		if hasRegChild[vUIDs[i]] || (hasRec && recNum == 0) {
			return true, "" // eligible editor-added car!
		}
		return true, "game"
	}

	// Select targets
	var targets []int
	seen := make(map[int]bool)
	if strings.EqualFold(sel, "all") {
		for i := 0; i < n; i++ {
			tagged, reason := untagReason(i)
			if tagged && reason == "" {
				targets = append(targets, i)
			}
		}
	} else {
		for _, tok := range strings.Split(sel, ",") {
			tok = strings.TrimSpace(tok)
			if tok == "" {
				continue
			}
			idx := -1
			if num, nErr := strconv.Atoi(tok); nErr == nil && num >= 0 && num < n {
				idx = num
			} else if wantKey, hErr := joaat.ParseHash(tok); hErr == nil {
				matches := 0
				for i, k := range vKeys {
					if k == wantKey {
						idx = i
						matches++
					}
				}
				if matches > 1 {
					return nil, nil, fmt.Errorf("record 0x%08x is shared by %d vehicles (refusing untag)", wantKey, matches)
				}
			}
			if idx < 0 {
				return nil, nil, fmt.Errorf("vehicle %q not found in garage", tok)
			}
			tagged, reason := untagReason(idx)
			if !tagged {
				continue // idempotent: already untagged
			}
			if reason != "" {
				return nil, nil, fmt.Errorf("refusing to untag vehicle #%d (%s): %s (Save Garage only clears 0x10 on editor-added parked cars)", idx, vehicleDisplayName(vItems[idx]), reason)
			}
			if !seen[idx] {
				seen[idx] = true
				targets = append(targets, idx)
			}
		}
	}

	if len(targets) == 0 {
		return raw, []string{"untag: no eligible editor-added red-tagged vehicles found (no changes)"}, nil
	}

	dirty := make(map[int]string, len(targets))
	var actions []string
	for _, idx := range targets {
		oldVal := vBits[idx]
		newVal := oldVal &^ VehicleTagBit
		dirty[idx] = strconv.FormatInt(newVal, 10)
		actions = append(actions, fmt.Sprintf("cleared red-tag bit 0x10 on vehicle #%d (%s, record 0x%08x): VehicleBitSets %d -> %d [experimental; not PS5-tested]", idx, vehicleDisplayName(vItems[idx]), vKeys[idx], oldVal, newVal))
	}

	invBytes, _ := c.BlockBytes(BlockInventory)
	ent, _ := c.ResolveBlock(fmt.Sprintf("0x%08x", BlockInventory))
	rel := "$0x789bdd41.0.$0x6ebbccb1.$0x28ce0fff"
	if _, isMap := vBitsNode.(map[string]any); isMap {
		rel += ".$data"
	}
	fullPath := jsav.ExpandBlockPath(ent, invBytes, rel)
	origArr, err := jsav.GetJSONPath(invBytes, fullPath)
	if err != nil {
		return nil, nil, fmt.Errorf("read VehicleBitSets array: %w", err)
	}
	spliced, err := spliceJSONArrayTokens(origArr, dirty)
	if err != nil {
		return nil, nil, fmt.Errorf("splice VehicleBitSets array: %w", err)
	}
	nextInv, _, _, err := jsav.EditJSONPath(invBytes, fullPath, spliced, false)
	if err != nil {
		return nil, nil, fmt.Errorf("write VehicleBitSets array: %w", err)
	}
	rebuilt, err := c.ReplaceBlocks(map[uint32][]byte{BlockInventory: nextInv})
	if err != nil {
		return nil, nil, err
	}
	return rebuilt, actions, nil
}
