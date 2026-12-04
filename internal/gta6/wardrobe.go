package gta6

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"gta6-save-cli/internal/joaat"
	"gta6-save-cli/internal/jsav"
)

// Vest garment item hashes verified from Save Garage engine/items.py:894-895.
var KnownVestGarmentHashes = map[uint32]bool{
	joaat.Hash("garment_s01_armortorsomilitary_fr1_000_001"): true,
	joaat.Hash("garment_s01_armortorsomilitary_fr1_000_002"): true,
	joaat.Hash("garment_s01_armortorsomilitary_fr1_000_003"): true,
	joaat.Hash("garment_s01_armortorsomilitary_fr1_000_004"): true,
	joaat.Hash("garment_s01_armortorsomilitary_mr1_000_001"): true,
	joaat.Hash("garment_s01_armortorsomilitary_mr1_000_002"): true,
	joaat.Hash("garment_s01_armortorsomilitary_mr1_000_003"): true,
	joaat.Hash("garment_s01_armortorsomilitary_mr1_000_004"): true,
	0xc07229a3: true, // unnamed vest at slotid_wardrobe_armor_torso (items.py:895)
	0x6ef3077f: true, // unnamed vest at slotid_wardrobe_armor_torso (items.py:895)
}

// Non-clothing wardrobe slots excluded from UnlockOwnedItemsState15
// (Save Garage engine/items.py:8-9, 20-22 & weaponunlocks.py:97-103).
var excludedWardrobeUnlockSlots = map[uint32]bool{
	SlotWardrobeArmorTorso:             true,
	SlotLockerArmor01:                  true,
	SlotLockerArmor02:                  true,
	SlotLockerArmor03:                  true,
	joaat.Hash("slotid_wardrobe_body"): true,
}

// WardrobeSummary inspects outfit / appearance slots inside Looks block 0x9653b39d.
type WardrobeSummary struct {
	File            string   `json:"file"`
	LooksBlockBytes int      `json:"looks_block_bytes"`
	OutfitSlots     int      `json:"outfit_slots"`
	ArmourSlots     int      `json:"armour_slots"`
	ActiveArmour    float64  `json:"active_armour"`
	ActiveMaxArmour float64  `json:"active_max_armour"`
	OutfitHiders    []string `json:"outfit_hiders,omitempty"`
	SafetyNote      string   `json:"safety_note"`
}

// InspectWardrobe returns a read-only summary of wardrobe/looks data in 0x9653b39d.
func InspectWardrobe(raw []byte, label string) (*WardrobeSummary, error) {
	c, err := jsav.Parse(raw)
	if err != nil {
		return nil, err
	}
	blkBytes, ok := c.BlockBytes(BlockLooks)
	if !ok {
		return nil, fmt.Errorf("looks/wardrobe block 0x9653b39d missing")
	}
	body, _, err := c.DecodeBlock(BlockLooks)
	if err != nil {
		return nil, err
	}
	arm, maxArm := scanMaxVestArmour(body)
	outfits, armSlots := countWardrobeNodes(body)
	hiders := scanOutfitHiders(body)
	return &WardrobeSummary{
		File:            label,
		LooksBlockBytes: len(blkBytes),
		OutfitSlots:     outfits,
		ArmourSlots:     armSlots,
		ActiveArmour:    arm,
		ActiveMaxArmour: maxArm,
		OutfitHiders:    hiders,
		SafetyNote:      "PS5 shop-safety rule: never bulk-unlock hair, makeup, nail polish, grillz, or tattoos; set state |= 15 on added garments/variants so they appear and equip.",
	}, nil
}

func scanOutfitHiders(v any) []string {
	seen := map[uint32]bool{}
	var walk func(any)
	walk = func(node any) {
		switch t := node.(type) {
		case map[string]any:
			if dm, ok := t["$0x65121749"].(map[string]any); ok {
				if s, okS := dm["$data"].(string); okS {
					if h, err := joaat.ParseHash(s); err == nil {
						if _, bad := KnownOutfitHiderHashes[h]; bad {
							seen[h] = true
						}
					}
				}
			}
			for _, child := range t {
				walk(child)
			}
		case []any:
			for _, child := range t {
				walk(child)
			}
		}
	}
	walk(v)
	var out []string
	for h := range seen {
		out = append(out, fmt.Sprintf("0x%08x (%s)", h, KnownOutfitHiderHashes[h]))
	}
	sort.Strings(out)
	return out
}

// UnlockOwnedItemsState15 raises ONLY owned clothes (wardrobe table 4 $0x9098d12e) and owned
// weapon styles/variants (direct kit children of weapons in table 3 $0xc500ddf4) whose entry in
// unlock list blocks 0x6df5d2cf / 0x7f587594 is currently at state == 0 up to state 15.
// Never touches hair, makeup, nail polish, grillz, tattoos, money, consumables, or other main-list items.
// Source: Save Garage engine/items.py:20-22 & engine/weaponunlocks.py:97-103, 133-168.
func UnlockOwnedItemsState15(raw []byte) ([]byte, []string, error) {
	c, err := jsav.Parse(raw)
	if err != nil {
		return nil, nil, err
	}
	inv, ok, err := c.DecodeBlock(BlockInventory)
	if err != nil || !ok || inv == nil {
		return nil, nil, fmt.Errorf("inventory block 0xd3f59a5e missing")
	}
	containers, _ := inv["$0x789bdd41"].([]any)
	eligible := map[uint32]bool{}

	for invIdx := 0; invIdx < len(containers) && invIdx < 2; invIdx++ {
		cm, ok := containers[invIdx].(map[string]any)
		if !ok {
			continue
		}

		// 1. Clothes live in wardrobe table 4 ($0x9098d12e), never in main list ($0xfc8f2620) where
		// shop-risky cosmetics (hair, makeup, nail polish, grillz, tattoos) sit (Save Garage engine/items.py:20-22).
		if wsub, okW := cm["$0x9098d12e"].(map[string]any); okW {
			wItems := extractUint32Data(wsub["$0xbe8e255c"])
			wSlots := extractUint32Data(wsub["$0x12ae4287"])
			for i, h := range wItems {
				if h == 0 || KnownVestGarmentHashes[h] {
					continue
				}
				if i < len(wSlots) && excludedWardrobeUnlockSlots[wSlots[i]] {
					continue
				}
				eligible[h] = true
			}
		}

		// 2. Weapon styles / variant kits sit in main list ($0xfc8f2620) directly parented to a weapon
		// row in weapons table 3 ($0xc500ddf4) (Save Garage engine/items.py:28-29 & weaponunlocks.py:26-37).
		reg := extractInt64Data(cm["$0xd558e4da"])
		wepUIDs := map[uint64]bool{}
		if wepSub, okG := cm["$0xc500ddf4"].(map[string]any); okG {
			for _, u := range extractInt64Data(wepSub["$0xb4bfeab1"]) {
				if u != 0 {
					wepUIDs[uint64(u)] = true
				}
			}
		}
		if len(wepUIDs) > 0 && len(reg) > 0 {
			if msub, okM := cm["$0xfc8f2620"].(map[string]any); okM {
				mItems := extractUint32Data(msub["$0xbe8e255c"])
				mSlots := extractUint32Data(msub["$0x12ae4287"])
				mParents := extractInt64Data(msub["$0xc5730137"])
				n := min3(len(mItems), len(mSlots), len(mParents))
				for i := 0; i < n; i++ {
					if mItems[i] == 0 || mSlots[i] == SlotAmmo {
						continue
					}
					p := mParents[i]
					if p >= 0 && int(p) < len(reg) && wepUIDs[uint64(reg[p])] {
						eligible[mItems[i]] = true
					}
				}
			}
		}
	}

	if len(eligible) == 0 {
		return raw, []string{"no owned clothes or weapon variants found"}, nil
	}
	hashes := make([]uint32, 0, len(eligible))
	for h := range eligible {
		hashes = append(hashes, h)
	}
	return SetUnlockListStateMask(raw, hashes, 15, true, "owned garments/variants state 0->15")
}

// ResetBodyArmourVest implements the PS5-confirmed Save Garage #95 vest-color fix:
//  1. Removes vest rows (KnownVestGarmentHashes or KnownVestArmorSlots) from wardrobe table 4 ($0x9098d12e)
//     in Lucia & Jason inventories, updates $0xabb1e011 ((row << 4) | 4), AND compacts ParentGuids ($0xd558e4da)
//     + renumbers $0xc5730137 across all 5 tables so an emptied container_locker leaves no dangling parent entry.
//  2. In Looks block 0x9653b39d: removes any vest kit from each character's active worn outfit's IncludedKits
//     ($0xfb5bb20d), zeroes ArmourParts ($0x5e8a4ee1 fArmour/fMaxArmour), and sets bCachedArmourValues ($0x65be54f8) to false.
//
// Source: Save Garage engine/items.py:865-943 & engine/player.py:38-52, 388-460.
func ResetBodyArmourVest(raw []byte) ([]byte, []string, error) {
	c, err := jsav.Parse(raw)
	if err != nil {
		return nil, nil, err
	}
	replacements := map[uint32][]byte{}
	var actions []string

	// 1. Remove vest rows from wardrobe table 4 ($0x9098d12e) for Lucia (inv[0]) and Jason (inv[1])
	if inv, ok, err := c.DecodeBlock(BlockInventory); err == nil && ok && inv != nil {
		containers, _ := inv["$0x789bdd41"].([]any)
		blkBytes, _ := c.BlockBytes(BlockInventory)
		ent, _ := c.ResolveBlock(fmt.Sprintf("0x%08x", BlockInventory))
		cur := blkBytes
		removedTotal := 0

		for invIdx := 0; invIdx < len(containers) && invIdx < 2; invIdx++ {
			cm, ok := containers[invIdx].(map[string]any)
			if !ok {
				continue
			}
			// Vests live in table 4 ($0x9098d12e), NEVER in main list ($0xfc8f2620) (Save Garage engine/items.py:873).
			wsub, ok := cm["$0x9098d12e"].(map[string]any)
			if !ok {
				continue
			}
			wItems := extractUint32Data(wsub["$0xbe8e255c"])
			wSlots := extractUint32Data(wsub["$0x12ae4287"])
			wUIDs := extractInt64Data(wsub["$0xb4bfeab1"])
			rowCount := len(wSlots)
			if len(wItems) > rowCount {
				rowCount = len(wItems)
			}
			if rowCount == 0 {
				continue
			}
			delSet := map[int]bool{}
			deletedUIDs := map[uint64]bool{}
			for i := 0; i < rowCount; i++ {
				isVestItem := i < len(wItems) && KnownVestGarmentHashes[wItems[i]]
				isVestSlot := i < len(wSlots) && KnownVestArmorSlots[wSlots[i]]
				if isVestItem || isVestSlot {
					delSet[i] = true
					if i < len(wUIDs) && wUIDs[i] != 0 {
						deletedUIDs[uint64(wUIDs[i])] = true
					}
				}
			}
			if len(delSet) == 0 {
				continue
			}

			keys := make([]string, 0, len(wsub))
			for k := range wsub {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				if rawArr, isRaw := wsub[k].([]any); isRaw && len(rawArr) == rowCount {
					kept := make([]any, 0, rowCount-len(delSet))
					for i, elem := range rawArr {
						if !delSet[i] {
							kept = append(kept, elem)
						}
					}
					enc, mErr := json.Marshal(kept)
					if mErr != nil {
						return nil, nil, mErr
					}
					p := jsav.ExpandBlockPath(ent, cur, fmt.Sprintf("$0x789bdd41.%d.$0x9098d12e.%s", invIdx, k))
					cur, _, _, err = jsav.EditJSONPath(cur, p, string(enc), false)
					if err != nil {
						return nil, nil, err
					}
					continue
				}
				colMap, ok := wsub[k].(map[string]any)
				if !ok {
					continue
				}
				arr, ok := colMap["$data"].([]any)
				if !ok || len(arr) != rowCount {
					continue
				}
				content, _ := colMap["$content"].(string)
				isFloat := content == "float_array"
				var keptInts []int64
				var keptFloats []float64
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
				repJSON := formatInt64ArrayJSON(keptInts)
				if isFloat {
					repJSON = formatFloat64ArrayJSON(keptFloats)
				}
				p := jsav.ExpandBlockPath(ent, cur, fmt.Sprintf("$0x789bdd41.%d.$0x9098d12e.%s.$data", invIdx, k))
				cur, _, _, err = jsav.EditJSONPath(cur, p, repJSON, false)
				if err != nil {
					return nil, nil, err
				}
			}

			// Compact $0xabb1e011 master item index for table 4 ($0x9098d12e -> (row << 4) | 4)
			if idxNode, hasIdx := cm["$0xabb1e011"]; hasIdx {
				oldIdx := extractInt64Data(idxNode)
				rowMap := make(map[int64]int64, rowCount-len(delSet))
				var nr int64
				for i := 0; i < rowCount; i++ {
					if !delSet[i] {
						rowMap[int64(i)] = nr
						nr++
					}
				}
				newIdx := make([]int64, 0, len(oldIdx))
				for _, entry := range oldIdx {
					if (entry & 15) == 4 {
						oldRow := entry >> 4
						if delSet[int(oldRow)] {
							continue
						}
						if mapped, okM := rowMap[oldRow]; okM {
							newIdx = append(newIdx, (mapped<<4)|4)
							continue
						}
					}
					newIdx = append(newIdx, entry)
				}
				idxPath := fmt.Sprintf("$0x789bdd41.%d.$0xabb1e011.$data", invIdx)
				if _, isArr := idxNode.([]any); isArr {
					idxPath = fmt.Sprintf("$0x789bdd41.%d.$0xabb1e011", invIdx)
				}
				p := jsav.ExpandBlockPath(ent, cur, idxPath)
				cur, _, _, err = jsav.EditJSONPath(cur, p, formatInt64ArrayJSON(newIdx), false)
				if err != nil {
					return nil, nil, err
				}
			}

			// Compact ParentGuids ($0xd558e4da) if removing the vest(s) emptied a parent (e.g. container_locker),
			// and renumber $0xc5730137 across all 5 tables (Save Garage engine/items.py:884-887, 937-942).
			if regNode, hasReg := cm["$0xd558e4da"]; hasReg {
				reg := extractInt64Data(regNode)
				if len(reg) > 0 {
					keptRefs := make(map[int64]bool)
					for ti, tkey := range inventoryTableKeys {
						tNum := ti + 1
						sub, ok := cm[tkey].(map[string]any)
						if !ok {
							continue
						}
						pidxs := extractInt64Data(sub["$0xc5730137"])
						for row, p := range pidxs {
							if tNum == 4 && delSet[row] {
								continue
							}
							keptRefs[p] = true
						}
					}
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
						regPath := fmt.Sprintf("$0x789bdd41.%d.$0xd558e4da.$data", invIdx)
						if _, isArr := regNode.([]any); isArr {
							regPath = fmt.Sprintf("$0x789bdd41.%d.$0xd558e4da", invIdx)
						}
						p := jsav.ExpandBlockPath(ent, cur, regPath)
						cur, _, _, err = jsav.EditJSONPath(cur, p, formatInt64ArrayJSON(newReg), false)
						if err != nil {
							return nil, nil, fmt.Errorf("compact vest parent register inv[%d]: %w", invIdx, err)
						}
						for ti, tkey := range inventoryTableKeys {
							tNum := ti + 1
							sub, ok := cm[tkey].(map[string]any)
							if !ok {
								continue
							}
							pNode, hasP := sub["$0xc5730137"]
							if !hasP {
								continue
							}
							pidxs := extractInt64Data(pNode)
							remapped := make([]int64, 0, len(pidxs))
							tableChanged := false
							for row, oldP := range pidxs {
								if tNum == 4 && delSet[row] {
									continue
								}
								newP, okM := parentRemap[oldP]
								if !okM {
									newP = oldP
								}
								if newP != oldP {
									tableChanged = true
								}
								remapped = append(remapped, newP)
							}
							if tableChanged {
								pPath := fmt.Sprintf("$0x789bdd41.%d.%s.$0xc5730137.$data", invIdx, tkey)
								if _, isArr := pNode.([]any); isArr {
									pPath = fmt.Sprintf("$0x789bdd41.%d.%s.$0xc5730137", invIdx, tkey)
								}
								pp := jsav.ExpandBlockPath(ent, cur, pPath)
								cur, _, _, err = jsav.EditJSONPath(cur, pp, formatInt64ArrayJSON(remapped), false)
								if err != nil {
									return nil, nil, fmt.Errorf("renumber vest parents inv[%d] %s: %w", invIdx, tkey, err)
								}
							}
						}
					}
				}
			}

			removedTotal += len(delSet)
		}
		if removedTotal > 0 {
			replacements[BlockInventory] = cur
			actions = append(actions, fmt.Sprintf("removed %d permanent vest armor row(s) from wardrobe table $0x9098d12e", removedTotal))
		}
	}

	// 2. Looks block (0x9653b39d): remove vest from active worn outfit's IncludedKits ($0xfb5bb20d),
	//    zero ArmourParts ($0x5e8a4ee1), and set bCachedArmourValues ($0x65be54f8) to false
	//    (Save Garage engine/player.py:38-52, 427-460).
	if blkBytes, ok := c.BlockBytes(BlockLooks); ok {
		root, err := decodeRawJSONMap(blkBytes)
		if err == nil {
			cur := blkBytes
			looksChanged := false

			// 2a. Remove vest garments from active outfit's IncludedKits ($0xfb5bb20d)
			kitPatches := findActiveOutfitVestKitPatches(root)
			for _, kp := range kitPatches {
				enc, mErr := json.Marshal(kp.kept)
				if mErr != nil {
					return nil, nil, mErr
				}
				cur, _, _, err = jsav.EditJSONPath(cur, kp.path, string(enc), false)
				if err != nil {
					return nil, nil, err
				}
				looksChanged = true
			}
			if len(kitPatches) > 0 {
				actions = append(actions, fmt.Sprintf("removed vest kit from %d active worn outfit(s) in 0x9653b39d", len(kitPatches)))
			}

			// 2b. Zero ArmourParts fArmour/fMaxArmour
			paths := findActiveArmourPaths(root)
			zeroedSlots := 0
			for _, ap := range paths {
				maxP := strings.Replace(ap, "$0x45b925e3", "$0x9f8e2fa0", 1)
				next, oldV, _, eErr := jsav.EditJSONPath(cur, ap, "0.000000", false)
				if eErr != nil {
					return nil, nil, eErr
				}
				if oldV != "0.000000" {
					cur = next
					looksChanged = true
					zeroedSlots++
				}
				nextMax, oldM, _, eErr := jsav.EditJSONPath(cur, maxP, "0.000000", false)
				if eErr != nil {
					return nil, nil, eErr
				}
				if oldM != "0.000000" {
					cur = nextMax
					looksChanged = true
				}
			}
			if zeroedSlots > 0 {
				actions = append(actions, fmt.Sprintf("zeroed %d worn vest ArmourParts slot(s) in 0x9653b39d", zeroedSlots))
			}

			// 2c. Set bCachedArmourValues ($0x65be54f8) to false
			cachedPaths := findBoolFieldPaths(root, "$0x65be54f8", true)
			for _, cp := range cachedPaths {
				next, oldV, _, eErr := jsav.EditJSONPath(cur, cp, "false", false)
				if eErr != nil {
					return nil, nil, eErr
				}
				if oldV != "false" {
					cur = next
					looksChanged = true
				}
			}
			if len(cachedPaths) > 0 {
				actions = append(actions, fmt.Sprintf("cleared bCachedArmourValues ($0x65be54f8 -> false) on %d character(s)", len(cachedPaths)))
			}

			if looksChanged {
				replacements[BlockLooks] = cur
			}
		}
	}

	if len(replacements) == 0 {
		return raw, []string{"no body armor vest rows or worn vest slots found to reset"}, nil
	}
	rebuilt, err := c.ReplaceBlocks(replacements)
	if err != nil {
		return nil, nil, err
	}
	return rebuilt, actions, nil
}

type kitArrayPatch struct {
	path string
	kept []any
}

func findActiveOutfitVestKitPatches(root map[string]any) []kitArrayPatch {
	var patches []kitArrayPatch
	var walk func(node any, prefix string)
	walk = func(node any, prefix string) {
		switch t := node.(type) {
		case map[string]any:
			if outfits, ok := t["$0x32fe6867"].([]any); ok {
				outfitsPath := "$0x32fe6867"
				if prefix != "" {
					outfitsPath = prefix + ".$0x32fe6867"
				}
				for oi, rawO := range outfits {
					om, ok := rawO.(map[string]any)
					if !ok {
						continue
					}
					activeHash, okA := parseTypedHash(om["$0x6a7e136d"])
					saved, okS := om["$0x05d6ce7c"].([]any)
					if !okA || !okS {
						continue
					}
					for si, rawRec := range saved {
						rm, ok := rawRec.(map[string]any)
						if !ok {
							continue
						}
						recKey, okK := parseTypedHash(rm["$key"])
						if !okK || recKey != activeHash {
							continue
						}
						kits, okKits := rm["$0xfb5bb20d"].([]any)
						if !okKits {
							continue
						}
						kept := make([]any, 0, len(kits))
						dropped := 0
						for _, elem := range kits {
							if em, okE := elem.(map[string]any); okE {
								if kh, okH := parseTypedHash(em["$0x65121749"]); okH && KnownVestGarmentHashes[kh] {
									dropped++
									continue
								}
							}
							kept = append(kept, elem)
						}
						if dropped > 0 {
							patches = append(patches, kitArrayPatch{
								path: fmt.Sprintf("%s.%d.$0x05d6ce7c.%d.$0xfb5bb20d", outfitsPath, oi, si),
								kept: kept,
							})
						}
					}
				}
			}
			for k, v := range t {
				if k == "$0x32fe6867" {
					continue
				}
				next := k
				if prefix != "" {
					next = prefix + "." + k
				}
				walk(v, next)
			}
		case []any:
			for i, elem := range t {
				walk(elem, fmt.Sprintf("%s.%d", prefix, i))
			}
		}
	}
	walk(root, "")
	return patches
}

func parseTypedHash(v any) (uint32, bool) {
	switch t := v.(type) {
	case string:
		h, err := joaat.ParseHash(t)
		return h, err == nil
	case map[string]any:
		if s, ok := t["$data"].(string); ok {
			h, err := joaat.ParseHash(s)
			return h, err == nil
		}
	}
	if n, ok := asInt64(v); ok {
		return uint32(n), true
	}
	return 0, false
}

func findBoolFieldPaths(root map[string]any, fieldKey string, wantVal bool) []string {
	var paths []string
	var walk func(node any, prefix string)
	walk = func(node any, prefix string) {
		switch t := node.(type) {
		case map[string]any:
			for k, v := range t {
				next := k
				if prefix != "" {
					next = prefix + "." + k
				}
				if k == fieldKey {
					if b, ok := v.(bool); ok && b == wantVal {
						paths = append(paths, next)
					}
					continue
				}
				walk(v, next)
			}
		case []any:
			for i, elem := range t {
				walk(elem, fmt.Sprintf("%s.%d", prefix, i))
			}
		}
	}
	walk(root, "")
	sort.Strings(paths)
	return paths
}

// StripOutfitHiders removes known PS5 outfit-hiding garment entries (e.g. 0xd63d6549, 0x39fc8baa,
// 0xe54125f5, 0x03fc7fc1, 0x82c4094b) from saved outfit kit arrays inside Looks block 0x9653b39d.
func StripOutfitHiders(raw []byte) ([]byte, []string, error) {
	c, err := jsav.Parse(raw)
	if err != nil {
		return nil, nil, err
	}
	blkBytes, ok := c.BlockBytes(BlockLooks)
	if !ok {
		return nil, nil, fmt.Errorf("looks block 0x9653b39d missing")
	}
	root, err := decodeRawJSONMap(blkBytes)
	if err != nil {
		return nil, nil, err
	}
	type patch struct {
		path string
		kept []any
		drop int
	}
	var patches []patch
	var walk func(node any, prefix string)
	walk = func(node any, prefix string) {
		switch t := node.(type) {
		case map[string]any:
			for k, v := range t {
				next := k
				if prefix != "" {
					next = prefix + "." + k
				}
				if arr, isArr := v.([]any); isArr && len(arr) > 0 {
					// Detect kit arrays containing objects with "$0x65121749":{"$data":"0x..."}
					isKitArr := false
					kept := make([]any, 0, len(arr))
					drop := 0
					for _, elem := range arr {
						if em, okE := elem.(map[string]any); okE {
							if dm, okD := em["$0x65121749"].(map[string]any); okD {
								if s, okS := dm["$data"].(string); okS {
									isKitArr = true
									if h, hErr := joaat.ParseHash(s); hErr == nil {
										if _, bad := KnownOutfitHiderHashes[h]; bad {
											drop++
											continue
										}
									}
								}
							}
						}
						kept = append(kept, elem)
					}
					if isKitArr && drop > 0 {
						patches = append(patches, patch{path: next, kept: kept, drop: drop})
						continue
					}
				}
				walk(v, next)
			}
		case []any:
			for i, elem := range t {
				walk(elem, fmt.Sprintf("%s.%d", prefix, i))
			}
		}
	}
	walk(root, "")
	if len(patches) == 0 {
		return raw, []string{"no known outfit-hiding garments found in 0x9653b39d"}, nil
	}
	cur := blkBytes
	totalDropped := 0
	for _, pt := range patches {
		enc, mErr := json.Marshal(pt.kept)
		if mErr != nil {
			return nil, nil, mErr
		}
		cur, _, _, err = jsav.EditJSONPath(cur, pt.path, string(enc), false)
		if err != nil {
			return nil, nil, err
		}
		totalDropped += pt.drop
	}
	rebuilt, err := c.ReplaceBlocks(map[uint32][]byte{BlockLooks: cur})
	if err != nil {
		return nil, nil, err
	}
	return rebuilt, []string{fmt.Sprintf("stripped %d outfit-hiding garment(s) across %d saved outfit(s)", totalDropped, len(patches))}, nil
}

func countWardrobeNodes(v any) (outfits int, armourSlots int) {
	var walk func(any)
	walk = func(node any) {
		switch t := node.(type) {
		case map[string]any:
			if arr, ok := t["$0x32fe6867"].([]any); ok {
				outfits += len(arr)
			}
			if arr, ok := t["$0x5e8a4ee1"].([]any); ok {
				armourSlots += len(arr)
			}
			for _, child := range t {
				walk(child)
			}
		case []any:
			for _, child := range t {
				walk(child)
			}
		}
	}
	walk(v)
	return outfits, armourSlots
}
