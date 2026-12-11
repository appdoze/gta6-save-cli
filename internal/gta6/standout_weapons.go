package gta6

import (
	"fmt"
	"strconv"
	"strings"

	"gta6-save-cli/internal/joaat"
	"gta6-save-cli/internal/jsav"
)

const (
	invWeaponsTableKey = "$0xc500ddf4" // Save Garage money.K_SUBLISTS[1] (list 3: weapons)
	invAwardsKey       = "$0x767f4a33" // Save Garage guns.K_AWARDS
	invAwardIDsKey     = "$0x1234eb01" // Save Garage guns.K_AWARD_IDS
	invAwardCountsKey  = "$0x1085b437" // Save Garage guns.K_AWARD_COUNTS
)

// ListStandoutWeapons returns all 66 Save Garage v1.57.0 standout/reward/story weapon kits.
func ListStandoutWeapons() []StandoutWeaponSpec {
	out := make([]StandoutWeaponSpec, len(allStandoutWeapons))
	copy(out, allStandoutWeapons)
	return out
}

func resolveStandoutWeapons(query string) ([]StandoutWeaponSpec, error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return nil, fmt.Errorf("standout weapon query is empty")
	}
	if strings.EqualFold(q, "all") {
		return ListStandoutWeapons(), nil
	}
	if h, err := joaat.ParseHash(q); err == nil {
		for _, sw := range allStandoutWeapons {
			if sw.KitHash == h || sw.AwardHash == h {
				return []StandoutWeaponSpec{sw}, nil
			}
		}
	}
	ql := strings.ToLower(q)
	var exact, partial []StandoutWeaponSpec
	for _, sw := range allStandoutWeapons {
		if strings.ToLower(sw.Name) == ql {
			exact = append(exact, sw)
		} else if strings.Contains(strings.ToLower(sw.Name), ql) || strings.Contains(strings.ToLower(sw.GunName), ql) {
			partial = append(partial, sw)
		}
	}
	pick := exact
	if len(pick) == 0 {
		pick = partial
	}
	if len(pick) == 1 {
		return pick, nil
	}
	if len(pick) > 1 {
		names := make([]string, 0, 5)
		for i, p := range pick {
			if i >= 5 {
				names = append(names, fmt.Sprintf("... (%d total)", len(pick)))
				break
			}
			names = append(names, fmt.Sprintf("%s (0x%08x)", p.Name, p.KitHash))
		}
		return nil, fmt.Errorf("ambiguous standout weapon %q matched %d kits: %s (run `armory --list-standout-weapons`)", query, len(pick), strings.Join(names, ", "))
	}
	return nil, fmt.Errorf("unknown standout weapon %q (run `armory --list-standout-weapons`)", query)
}

// AddStandoutWeapons adds one or all 66 Save Garage v1.57.0 standout/reward weapon kits
// under each character's owned matching base weapon (list 3 $0xc500ddf4 at slotid_owned_weapons_0),
// appends its award hash (count 1) to AwardIds ($0x767f4a33) when present, equips the new kit on
// the active character (unequipping any prior kit on that gun), and sets unlock state |= 15.
// [EXPERIMENTAL — pickup-style write per Save Garage guns.py.]
func AddStandoutWeapons(raw []byte, query string) ([]byte, []string, error) {
	specs, err := resolveStandoutWeapons(query)
	if err != nil {
		return nil, nil, err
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
	if len(containers) < 2 {
		return nil, nil, fmt.Errorf("inventory block missing Lucia/Jason containers")
	}

	// Detect active character (0 = Lucia, 1 = Jason) so we equip on active character like Save Garage guns.py
	activeInvIdx := 0
	if pedBody, okP, _ := c.DecodeBlock(BlockActivePed); okP && pedBody != nil {
		if ch, okH := asUint32(pedBody["$0x4e97df33"]); okH && ch == CharHashJason {
			activeInvIdx = 1
		}
	}

	ownedSlot := joaat.Hash("slotid_owned_weapons_0")
	charNames := [2]string{"Lucia", "Jason"}

	invBytes, _ := c.BlockBytes(BlockInventory)
	invEnt, _ := c.ResolveBlock(fmt.Sprintf("0x%08x", BlockInventory))
	curInv := invBytes
	invChanged := false
	addedKitHashes := make(map[uint32]bool)
	var actions []string

	// Process Jason (1) before Lucia (0) or re-decode each pass cleanly
	for invIdx := 0; invIdx < 2; invIdx++ {
		decInv, dErr := decodeInventoryBlockMap(curInv)
		if dErr != nil || decInv == nil {
			return nil, nil, fmt.Errorf("re-decode inventory: %w", dErr)
		}
		decConts, _ := decInv["$0x789bdd41"].([]any)
		cm, okC := decConts[invIdx].(map[string]any)
		if !okC {
			continue
		}
		mainSub, okM := cm["$0xfc8f2620"].(map[string]any)
		weapSub, okW := cm[invWeaponsTableKey].(map[string]any)
		if !okM || !okW {
			continue
		}
		reg := extractInt64Data(cm["$0xd558e4da"])
		regIdxByUID := make(map[int64]int, len(reg))
		for i, u := range reg {
			regIdxByUID[u] = i
		}
		wUIDs := extractInt64Data(weapSub["$0xb4bfeab1"])
		wItems := extractUint32Data(weapSub["$0xbe8e255c"])
		wSlots := extractUint32Data(weapSub["$0x12ae4287"])
		ownedGunGUID := make(map[uint32]int64)
		for i := 0; i < len(wUIDs) && i < len(wItems) && i < len(wSlots); i++ {
			if wSlots[i] == ownedSlot {
				if _, exists := ownedGunGUID[wItems[i]]; !exists {
					ownedGunGUID[wItems[i]] = wUIDs[i]
				}
			}
		}

		// Scan main table for existing kits under owned guns
		mParents := extractInt64Data(mainSub["$0xc5730137"])
		mItems := extractUint32Data(mainSub["$0xbe8e255c"])
		mSlots := extractUint32Data(mainSub["$0x12ae4287"])
		mEq := extractBoolData(mainSub["$0x63b44f39"])
		existingItems := make(map[uint32]bool, len(mItems))
		for _, it := range mItems {
			existingItems[it] = true
		}

		// Check AwardIds if present
		var haveAwards map[uint32]bool
		var awardIDs []uint32
		var awardCounts []int64
		awObj, hasAwards := cm[invAwardsKey].(map[string]any)
		if hasAwards {
			awardIDs = extractUint32Data(awObj[invAwardIDsKey])
			awardCounts = extractInt64Data(awObj[invAwardCountsKey])
			if len(awardIDs) == len(awardCounts) {
				haveAwards = make(map[uint32]bool, len(awardIDs))
				for _, a := range awardIDs {
					haveAwards[a] = true
				}
			} else {
				hasAwards = false
			}
		}

		var rowsToAdd []inv0MainRowSpec
		var awardsToAdd []uint32
		unequipRows := make(map[int]string)
		lastKitForGun := make(map[uint32]uint32)
		for _, sw := range specs {
			if _, hasGun := ownedGunGUID[sw.GunHash]; hasGun && !existingItems[sw.KitHash] {
				lastKitForGun[sw.GunHash] = sw.KitHash
			}
		}

		usedUIDs := collectAllInventoryUIDs(decInv)
		guids := allocInv0GUIDBlock(decInv, usedUIDs, len(specs))
		gPos := 0
		addedForChar := 0
		for _, sw := range specs {
			gunGUID, hasGun := ownedGunGUID[sw.GunHash]
			if !hasGun {
				if len(specs) == 1 {
					return nil, nil, fmt.Errorf("%s does not own base gun %s (0x%08x) required for standout weapon %s", charNames[invIdx], sw.GunName, sw.GunHash, sw.Name)
				}
				continue
			}
			if !existingItems[sw.KitHash] {
				eq := (invIdx == activeInvIdx) && (lastKitForGun[sw.GunHash] == sw.KitHash)
				rowsToAdd = append(rowsToAdd, inv0MainRowSpec{
					GUID:       guids[gPos],
					ParentGUID: gunGUID,
					ItemHash:   sw.KitHash,
					SlotHash:   sw.SlotHash,
					Qty:        1,
					Equipped:   eq,
				})
				gPos++
				existingItems[sw.KitHash] = true
				addedKitHashes[sw.KitHash] = true
				addedForChar++
				if eq {
					if pIdx, okP := regIdxByUID[gunGUID]; okP {
						for r := 0; r < len(mParents) && r < len(mSlots) && r < len(mEq); r++ {
							if int(mParents[r]) == pIdx && mSlots[r] == sw.SlotHash && mEq[r] {
								unequipRows[r] = "false"
							}
						}
					}
				}
			}
			if hasAwards && !haveAwards[sw.AwardHash] {
				awardsToAdd = append(awardsToAdd, sw.AwardHash)
				haveAwards[sw.AwardHash] = true
			}
		}

		if len(rowsToAdd) == 0 && len(awardsToAdd) == 0 {
			continue
		}

		// Unequip prior kits on active character's guns first
		if len(unequipRows) > 0 {
			rel := fmt.Sprintf("$0x789bdd41.%d.$0xfc8f2620.$0x63b44f39", invIdx)
			if _, isMap := mainSub["$0x63b44f39"].(map[string]any); isMap {
				rel += ".$data"
			}
			fp := jsav.ExpandBlockPath(invEnt, curInv, rel)
			origArr, err := jsav.GetJSONPath(curInv, fp)
			if err != nil {
				return nil, nil, err
			}
			spliced, err := spliceJSONArrayTokens(origArr, unequipRows)
			if err != nil {
				return nil, nil, err
			}
			curInv, _, _, err = jsav.EditJSONPath(curInv, fp, spliced, false)
			if err != nil {
				return nil, nil, err
			}
		}

		// Append new kit rows into inv[invIdx].$0xfc8f2620 + parent register + $0xabb1e011
		if len(rowsToAdd) > 0 {
			decInv2, _ := decodeInventoryBlockMap(curInv)
			cm2 := decInv2["$0x789bdd41"].([]any)[invIdx].(map[string]any)
			curInv, err = appendInvMainRowsForIndex(invEnt, curInv, invIdx, cm2, rowsToAdd)
			if err != nil {
				return nil, nil, fmt.Errorf("append %s standout weapon rows: %w", charNames[invIdx], err)
			}
		}

		// Append AwardIds + AwardCounts = 1
		if len(awardsToAdd) > 0 {
			newIDs := make([]int64, 0, len(awardIDs)+len(awardsToAdd))
			for _, a := range awardIDs {
				newIDs = append(newIDs, int64(int32(a)))
			}
			for _, a := range awardsToAdd {
				newIDs = append(newIDs, int64(int32(a)))
			}
			newCnts := make([]int64, 0, len(awardCounts)+len(awardsToAdd))
			newCnts = append(newCnts, awardCounts...)
			for range awardsToAdd {
				newCnts = append(newCnts, 1)
			}
			relIDs := fmt.Sprintf("$0x789bdd41.%d.%s.%s", invIdx, invAwardsKey, invAwardIDsKey)
			if _, isMap := awObj[invAwardIDsKey].(map[string]any); isMap {
				relIDs += ".$data"
			}
			pIDs := jsav.ExpandBlockPath(invEnt, curInv, relIDs)
			curInv, _, _, err = jsav.EditJSONPath(curInv, pIDs, formatInt64ArrayJSON(newIDs), false)
			if err != nil {
				return nil, nil, err
			}
			relCnts := fmt.Sprintf("$0x789bdd41.%d.%s.%s", invIdx, invAwardsKey, invAwardCountsKey)
			if _, isMap := awObj[invAwardCountsKey].(map[string]any); isMap {
				relCnts += ".$data"
			}
			pCnts := jsav.ExpandBlockPath(invEnt, curInv, relCnts)
			curInv, _, _, err = jsav.EditJSONPath(curInv, pCnts, formatInt64ArrayJSON(newCnts), false)
			if err != nil {
				return nil, nil, err
			}
		}

		invChanged = true
		actions = append(actions, fmt.Sprintf("%s: added +%d standout weapon kit(s) (+%d AwardIds) [experimental]", charNames[invIdx], addedForChar, len(awardsToAdd)))
	}

	if !invChanged {
		return raw, []string{"standout weapons: all eligible kits for owned base guns are already present"}, nil
	}

	repl := map[uint32][]byte{BlockInventory: curInv}
	// Ensure unlock state |= 15 for every added standout kit across 0x6df5d2cf / 0x7f587594
	for _, blkH := range []uint32{BlockUnlockList0, BlockToolsUnlock} {
		bb, has := c.BlockBytes(blkH)
		if !has {
			continue
		}
		body, okB, _ := c.DecodeBlock(blkH)
		if !okB || body == nil {
			continue
		}
		hashes := extractUint32Data(body["$0xc17a88eb"])
		states := extractInt64Data(body["$0xd681b464"])
		if len(hashes) == 0 || len(hashes) != len(states) {
			continue
		}
		dirty := make(map[int]string)
		for i, h := range hashes {
			if addedKitHashes[h] && (states[i]&15) != 15 {
				dirty[i] = strconv.FormatInt(states[i]|15, 10)
			}
		}
		if len(dirty) > 0 {
			uEnt, _ := c.ResolveBlock(fmt.Sprintf("0x%08x", blkH))
			rel := "$0xd681b464"
			if _, isMap := body["$0xd681b464"].(map[string]any); isMap {
				rel += ".$data"
			}
			fp := jsav.ExpandBlockPath(uEnt, bb, rel)
			origArr, gErr := jsav.GetJSONPath(bb, fp)
			if gErr == nil {
				if spliced, sErr := spliceJSONArrayTokens(origArr, dirty); sErr == nil {
					if nb, _, _, eErr := jsav.EditJSONPath(bb, fp, spliced, false); eErr == nil {
						repl[blkH] = nb
					}
				}
			}
		}
	}

	rebuilt, err := c.ReplaceBlocks(repl)
	if err != nil {
		return nil, nil, err
	}
	return rebuilt, actions, nil
}

// appendInvMainRowsForIndex appends main-table ($0xfc8f2620) rows to inventory container invIdx (0=Lucia, 1=Jason),
// registering any new parent GUIDs in $0xd558e4da and registering every new row as (row<<4)|1 in $0xabb1e011.
func appendInvMainRowsForIndex(ent jsav.BlockEntry, blkBytes []byte, invIdx int, invContainer map[string]any, rows []inv0MainRowSpec) ([]byte, error) {
	if len(rows) == 0 {
		return blkBytes, nil
	}
	mainSub, ok := invContainer["$0xfc8f2620"].(map[string]any)
	if !ok {
		return nil, fmt.Errorf("inventory[%d] main table $0xfc8f2620 missing", invIdx)
	}
	reg := append([]int64(nil), extractInt64Data(invContainer["$0xd558e4da"])...)
	items := append([]int64(nil), extractInt64Data(invContainer["$0xabb1e011"])...)
	if capN := ItemCapFor(len(items)); len(items)+len(rows) > capN {
		return nil, fmt.Errorf("inventory[%d] item budget exceeded (%d + %d > %d)", invIdx, len(items), len(rows), capN)
	}

	guids := append([]int64(nil), extractInt64Data(mainSub["$0xb4bfeab1"])...)
	pidxs := append([]int64(nil), extractInt64Data(mainSub["$0xc5730137"])...)
	itemIDs := append([]uint32(nil), extractUint32Data(mainSub["$0xbe8e255c"])...)
	slotIDs := append([]uint32(nil), extractUint32Data(mainSub["$0x12ae4287"])...)
	qtys := append([]int64(nil), extractInt64Data(mainSub["$0xe3fead7a"])...)
	flags := append([]bool(nil), extractBoolData(mainSub["$0x63b44f39"])...)

	baseRow := len(guids)
	if len(pidxs) != baseRow || len(itemIDs) != baseRow || len(slotIDs) != baseRow || len(qtys) != baseRow || len(flags) != baseRow {
		return nil, fmt.Errorf("inventory[%d] main table $0xfc8f2620 has mismatched column lengths", invIdx)
	}

	regIdxByUID := make(map[int64]int64, len(reg))
	for i, u := range reg {
		regIdxByUID[u] = int64(i)
	}
	regChanged := false
	for i, r := range rows {
		pIdx, okP := regIdxByUID[r.ParentGUID]
		if !okP {
			pIdx = int64(len(reg))
			reg = append(reg, r.ParentGUID)
			regIdxByUID[r.ParentGUID] = pIdx
			regChanged = true
		}
		qty := r.Qty
		if qty <= 0 {
			qty = 1
		}
		guids = append(guids, r.GUID)
		pidxs = append(pidxs, pIdx)
		itemIDs = append(itemIDs, r.ItemHash)
		slotIDs = append(slotIDs, r.SlotHash)
		qtys = append(qtys, qty)
		flags = append(flags, r.Equipped)
		items = append(items, int64(((baseRow+i)<<4)|1))
	}

	cur := blkBytes
	var err error
	prefix := fmt.Sprintf("$0x789bdd41.%d", invIdx)
	editCol := func(rel string, node any, valJSON string) error {
		if _, isMap := node.(map[string]any); isMap {
			rel += ".$data"
		}
		p := jsav.ExpandBlockPath(ent, cur, rel)
		cur, _, _, err = jsav.EditJSONPath(cur, p, valJSON, false)
		return err
	}
	if regChanged {
		if err = editCol(prefix+".$0xd558e4da", invContainer["$0xd558e4da"], formatInt64ArrayJSON(reg)); err != nil {
			return nil, err
		}
	}
	if err = editCol(prefix+".$0xfc8f2620.$0xb4bfeab1", mainSub["$0xb4bfeab1"], formatInt64ArrayJSON(guids)); err != nil {
		return nil, err
	}
	if err = editCol(prefix+".$0xfc8f2620.$0xc5730137", mainSub["$0xc5730137"], formatInt64ArrayJSON(pidxs)); err != nil {
		return nil, err
	}
	if err = editCol(prefix+".$0xfc8f2620.$0xbe8e255c", mainSub["$0xbe8e255c"], formatUint32ArrayJSON(itemIDs)); err != nil {
		return nil, err
	}
	if err = editCol(prefix+".$0xfc8f2620.$0x12ae4287", mainSub["$0x12ae4287"], formatUint32ArrayJSON(slotIDs)); err != nil {
		return nil, err
	}
	if err = editCol(prefix+".$0xfc8f2620.$0xe3fead7a", mainSub["$0xe3fead7a"], formatInt64ArrayJSON(qtys)); err != nil {
		return nil, err
	}
	if err = editCol(prefix+".$0xfc8f2620.$0x63b44f39", mainSub["$0x63b44f39"], formatBoolArrayJSON(flags)); err != nil {
		return nil, err
	}
	if err = editCol(prefix+".$0xabb1e011", invContainer["$0xabb1e011"], formatInt64ArrayJSON(items)); err != nil {
		return nil, err
	}
	return cur, nil
}
