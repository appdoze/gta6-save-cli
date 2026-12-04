package gta6

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"gta6-save-cli/internal/joaat"
	"gta6-save-cli/internal/jsav"
)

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

// UnlockOwnedItemsState15 raises every owned inventory item (garments, weapon variants, etc.)
// whose entry in unlock list blocks 0x6df5d2cf / 0x7f587594 is currently at state == 0 up to
// state | 15 (PS5-confirmed Save Garage v1.44.1 / Flailes fix so added garments appear in wardrobe
// and weapon variants become equippable at the weapon locker).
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
	ownedSet := map[uint32]bool{}
	for _, rawC := range containers {
		cm, ok := rawC.(map[string]any)
		if !ok {
			continue
		}
		for _, tkey := range inventoryTableKeys {
			sub, ok := cm[tkey].(map[string]any)
			if !ok {
				continue
			}
			for _, h := range extractUint32Data(sub["$0xbe8e255c"]) {
				if h != 0 {
					ownedSet[h] = true
				}
			}
		}
	}
	if len(ownedSet) == 0 {
		return raw, []string{"no owned inventory items found"}, nil
	}
	hashes := make([]uint32, 0, len(ownedSet))
	for h := range ownedSet {
		hashes = append(hashes, h)
	}
	return SetUnlockListStateMask(raw, hashes, 15, true, "owned garments/variants state 0->15")
}

// ResetBodyArmourVest implements the PS5-confirmed Save Garage #95 vest-color fix:
// removes body armour rows at slotid_wardrobe_armor_torso and slotid_locker_armor_01..03 from
// both Lucia & Jason inventories (compacting $0xabb1e011), and zeroes worn vest armour slots in
// Looks block 0x9653b39d so the player can buy a new vest and choose its color in-game.
func ResetBodyArmourVest(raw []byte) ([]byte, []string, error) {
	c, err := jsav.Parse(raw)
	if err != nil {
		return nil, nil, err
	}
	replacements := map[uint32][]byte{}
	var actions []string

	// 1. Remove vest rows from Lucia (inv[0]) and Jason (inv[1]) main table ($0xfc8f2620)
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
			sub, ok := cm["$0xfc8f2620"].(map[string]any)
			if !ok {
				continue
			}
			slots := extractUint32Data(sub["$0x12ae4287"])
			rowCount := len(slots)
			if rowCount == 0 {
				continue
			}
			delSet := map[int]bool{}
			for i, s := range slots {
				if KnownVestArmorSlots[s] {
					delSet[i] = true
				}
			}
			if len(delSet) == 0 {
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
						return nil, nil, mErr
					}
					p := jsav.ExpandBlockPath(ent, cur, fmt.Sprintf("$0x789bdd41.%d.$0xfc8f2620.%s", invIdx, k))
					cur, _, _, err = jsav.EditJSONPath(cur, p, string(enc), false)
					if err != nil {
						return nil, nil, err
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
				p := jsav.ExpandBlockPath(ent, cur, fmt.Sprintf("$0x789bdd41.%d.$0xfc8f2620.%s.$data", invIdx, k))
				cur, _, _, err = jsav.EditJSONPath(cur, p, repJSON, false)
				if err != nil {
					return nil, nil, err
				}
			}
			// Compact $0xabb1e011 master item index for table 1 ($0xfc8f2620)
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
					if (entry & 15) == 1 {
						oldRow := entry >> 4
						if delSet[int(oldRow)] {
							continue
						}
						if mapped, okM := rowMap[oldRow]; okM {
							newIdx = append(newIdx, (mapped<<4)|1)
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
			removedTotal += len(delSet)
		}
		if removedTotal > 0 {
			replacements[BlockInventory] = cur
			actions = append(actions, fmt.Sprintf("removed %d permanent vest armor row(s) from inventory/locker", removedTotal))
		}
	}

	// 2. Zero active/max armour slots in Looks block (0x9653b39d)
	if blkBytes, ok := c.BlockBytes(BlockLooks); ok {
		root, err := decodeRawJSONMap(blkBytes)
		if err == nil {
			paths := findActiveArmourPaths(root)
			if len(paths) > 0 {
				cur := blkBytes
				for _, ap := range paths {
					cur, _, _, err = jsav.EditJSONPath(cur, ap, "0.000000", false)
					if err != nil {
						return nil, nil, err
					}
					maxP := strings.Replace(ap, "$0x45b925e3", "$0x9f8e2fa0", 1)
					cur, _, _, err = jsav.EditJSONPath(cur, maxP, "0.000000", false)
					if err != nil {
						return nil, nil, err
					}
				}
				replacements[BlockLooks] = cur
				actions = append(actions, fmt.Sprintf("zeroed %d worn vest ArmourParts slot(s) in 0x9653b39d", len(paths)))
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
