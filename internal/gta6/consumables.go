package gta6

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"gta6-save-cli/internal/joaat"
	"gta6-save-cli/internal/jsav"
)

const SlotPocket uint32 = 0xdfb35a06

// Character root item & slot hashes for pocket consumable parenting
// (Save Garage engine/guns.py:86-87,196 and engine/consumables.py:152).
var (
	itemCharacterRoot = joaat.Hash("character")
	slotCharacterRoot = [2]uint32{
		joaat.Hash("slotid_character_0"), // Lucia (inv[0])
		joaat.Hash("slotid_character_1"), // Jason (inv[1])
	}
)

// ConsumableItem defines one PS5-confirmed carried consumable and its game cap.
type ConsumableItem struct {
	Key    string
	Hash   uint32
	MaxCap int64
}

// DefaultConsumables holds the 8 PS5-confirmed carryable consumables and their game caps.
var DefaultConsumables = []ConsumableItem{
	{Key: "adrenaline", Hash: 0x11b52f05, MaxCap: 3},
	{Key: "zombix", Hash: 0x2d06662e, MaxCap: 5},
	{Key: "cigarettes", Hash: 0x3c9c3511, MaxCap: 40},
	{Key: "cigar", Hash: 0x2c9435b6, MaxCap: 3},
	{Key: "vape", Hash: 0xdbeca8c0, MaxCap: 2},
	{Key: "joint", Hash: 0xa1de5a95, MaxCap: 1},
	{Key: "manifestick", Hash: 0x06210773, MaxCap: 5},
	{Key: "manifestick_pure", Hash: 0x38586be1, MaxCap: 5},
}

// MaxConsumables fills or inserts all provided pocket consumables (slotid_pocket = 0xdfb35a06)
// to their safe game-confirmed caps for both Lucia (inv[0]) and Jason (inv[1]).
// Newly inserted rows update every parallel column of $0xfc8f2620 AND register in $0xabb1e011.
// Never modifies safehouse storage rows.
func MaxConsumables(raw []byte, items []ConsumableItem) ([]byte, []string, error) {
	if len(items) == 0 {
		items = DefaultConsumables
	}
	c, err := jsav.Parse(raw)
	if err != nil {
		return nil, nil, err
	}
	inv, ok, err := c.DecodeBlock(BlockInventory)
	if err != nil || !ok || inv == nil {
		return nil, nil, fmt.Errorf("inventory block 0xd3f59a5e missing")
	}
	containers, ok := inv["$0x789bdd41"].([]any)
	if !ok || len(containers) == 0 {
		return nil, nil, fmt.Errorf("inventory container list missing")
	}

	// Collect all existing UIDs across ALL 5 tables of BOTH inventories so newly inserted rows never collide.
	usedUIDs := collectAllInventoryUIDs(inv)
	var nextUID int64 = 2000000000000
	for u := range usedUIDs {
		if int64(u) > nextUID {
			nextUID = int64(u)
		}
	}
	allocUID := func() int64 {
		nextUID++
		for usedUIDs[uint64(nextUID)] {
			nextUID++
		}
		usedUIDs[uint64(nextUID)] = true
		return nextUID
	}

	blkBytes, _ := c.BlockBytes(BlockInventory)
	ent, _ := c.ResolveBlock(fmt.Sprintf("0x%08x", BlockInventory))
	cur := blkBytes
	var actions []string

	for invIdx := 0; invIdx < len(containers) && invIdx < 2; invIdx++ {
		cm, ok := containers[invIdx].(map[string]any)
		if !ok {
			continue
		}
		sub, ok := cm["$0xfc8f2620"].(map[string]any)
		if !ok {
			continue
		}
		uids := extractInt64Data(sub["$0xb4bfeab1"])
		parents := extractInt64Data(sub["$0xc5730137"])
		itHashes := extractUint32Data(sub["$0xbe8e255c"])
		slots := extractUint32Data(sub["$0x12ae4287"])
		amts := extractInt64Data(sub["$0xe3fead7a"])

		n := len(uids)
		if n == 0 || len(parents) != n || len(itHashes) != n || len(slots) != n || len(amts) != n {
			continue
		}

		// Auto-detect character pocket parent register index from existing slotid_pocket rows
		pocketParent := int64(-1)
		tplRow := -1
		pocketRowByItem := make(map[uint32]int)
		for i := 0; i < n; i++ {
			if slots[i] == SlotPocket {
				pocketParent = parents[i]
				tplRow = i
				pocketRowByItem[itHashes[i]] = i
			}
		}
		if pocketParent < 0 {
			// G7: Find this character's own root row (item "character", slot slotid_character_0/1
			// in list 5 $0x1085013f; Save Garage engine/guns.py:86-87,196 & consumables.py:152)
			// and resolve its GUID in ParentGuids ($0xd558e4da) instead of blindly falling back to 0.
			reg := extractInt64Data(cm["$0xd558e4da"])
			charSub, hasCharSub := cm["$0x1085013f"].(map[string]any)
			var rootUID int64
			foundRoot := false
			if hasCharSub {
				cUIDs := extractInt64Data(charSub["$0xb4bfeab1"])
				cItems := extractUint32Data(charSub["$0xbe8e255c"])
				cSlots := extractUint32Data(charSub["$0x12ae4287"])
				wantSlot := slotCharacterRoot[invIdx]
				for i := 0; i < len(cUIDs) && i < len(cItems) && i < len(cSlots); i++ {
					if cItems[i] == itemCharacterRoot && cSlots[i] == wantSlot {
						rootUID = cUIDs[i]
						foundRoot = true
						break
					}
				}
				if !foundRoot {
					for i := 0; i < len(cUIDs) && i < len(cItems); i++ {
						if cItems[i] == itemCharacterRoot {
							rootUID = cUIDs[i]
							foundRoot = true
							break
						}
					}
				}
			}
			if foundRoot {
				for idx, g := range reg {
					if g == rootUID {
						pocketParent = int64(idx)
						break
					}
				}
				if pocketParent < 0 {
					// Append the character's root GUID to ParentGuids ($0xd558e4da), matching Save Garage money.py:614
					reg = append(reg, rootUID)
					pocketParent = int64(len(reg) - 1)
					regPath := fmt.Sprintf("$0x789bdd41.%d.$0xd558e4da.$data", invIdx)
					if _, isArr := cm["$0xd558e4da"].([]any); isArr {
						regPath = fmt.Sprintf("$0x789bdd41.%d.$0xd558e4da", invIdx)
					}
					p := jsav.ExpandBlockPath(ent, cur, regPath)
					cur, _, _, err = jsav.EditJSONPath(cur, p, formatInt64ArrayJSON(reg), false)
					if err != nil {
						return nil, nil, fmt.Errorf("consumables inv[%d] parent register: %w", invIdx, err)
					}
				}
			}
			// Never fall back blindly to parent 0 when the character's own root row is missing
			if pocketParent < 0 {
				who := "Lucia"
				if invIdx == 1 {
					who = "Jason"
				}
				return nil, nil, fmt.Errorf("cannot add consumables for %s: no existing pocket rows and character root row (0x%08x) missing from $0x1085013f", who, itemCharacterRoot)
			}
			tplRow = 0
		}

		type newRow struct {
			uid    int64
			parent int64
			item   uint32
			slot   uint32
			amt    int64
		}
		var inserts []newRow
		updated := 0
		for _, ci := range items {
			if rowIdx, exists := pocketRowByItem[ci.Hash]; exists {
				if amts[rowIdx] < ci.MaxCap {
					amts[rowIdx] = ci.MaxCap
					updated++
				}
			} else if pocketParent >= 0 {
				inserts = append(inserts, newRow{
					uid:    allocUID(),
					parent: pocketParent,
					item:   ci.Hash,
					slot:   SlotPocket,
					amt:    ci.MaxCap,
				})
			}
		}

		added := len(inserts)
		if updated == 0 && added == 0 {
			continue
		}

		prefix := fmt.Sprintf("$0x789bdd41.%d.$0xfc8f2620", invIdx)
		if added > 0 {
			for _, nr := range inserts {
				uids = append(uids, nr.uid)
				parents = append(parents, nr.parent)
				itHashes = append(itHashes, nr.item)
				slots = append(slots, nr.slot)
				amts = append(amts, nr.amt)
			}

			// Update EVERY parallel column in $0xfc8f2620 in deterministic key order
			keys := make([]string, 0, len(sub))
			for k := range sub {
				keys = append(keys, k)
			}
			sort.Strings(keys)

			for _, k := range keys {
				switch k {
				case "$0xb4bfeab1":
					p := jsav.ExpandBlockPath(ent, cur, prefix+".$0xb4bfeab1.$data")
					cur, _, _, err = jsav.EditJSONPath(cur, p, formatInt64ArrayJSON(uids), false)
				case "$0xc5730137":
					p := jsav.ExpandBlockPath(ent, cur, prefix+".$0xc5730137.$data")
					cur, _, _, err = jsav.EditJSONPath(cur, p, formatInt64ArrayJSON(parents), false)
				case "$0xbe8e255c":
					p := jsav.ExpandBlockPath(ent, cur, prefix+".$0xbe8e255c.$data")
					cur, _, _, err = jsav.EditJSONPath(cur, p, formatUint32ArrayJSON(itHashes), false)
				case "$0x12ae4287":
					p := jsav.ExpandBlockPath(ent, cur, prefix+".$0x12ae4287.$data")
					cur, _, _, err = jsav.EditJSONPath(cur, p, formatUint32ArrayJSON(slots), false)
				case "$0xe3fead7a":
					p := jsav.ExpandBlockPath(ent, cur, prefix+".$0xe3fead7a.$data")
					cur, _, _, err = jsav.EditJSONPath(cur, p, formatInt64ArrayJSON(amts), false)
				default:
					if rawArr, isRaw := sub[k].([]any); isRaw && len(rawArr) == n {
						defVal := any(false)
						if k != "$0x63b44f39" && tplRow >= 0 && tplRow < len(rawArr) {
							defVal = rawArr[tplRow]
						}
						nextArr := make([]any, 0, n+added)
						nextArr = append(nextArr, rawArr...)
						for j := 0; j < added; j++ {
							nextArr = append(nextArr, defVal)
						}
						enc, mErr := json.Marshal(nextArr)
						if mErr != nil {
							return nil, nil, mErr
						}
						p := jsav.ExpandBlockPath(ent, cur, prefix+"."+k)
						cur, _, _, err = jsav.EditJSONPath(cur, p, string(enc), false)
					} else if colMap, isMap := sub[k].(map[string]any); isMap {
						arr, okArr := colMap["$data"].([]any)
						if !okArr || len(arr) != n {
							continue
						}
						content, _ := colMap["$content"].(string)
						var repJSON string
						if content == "float_array" {
							vals := extractFloat64Data(colMap)
							var defF float64
							if tplRow >= 0 && tplRow < len(vals) {
								defF = vals[tplRow]
							}
							for j := 0; j < added; j++ {
								vals = append(vals, defF)
							}
							repJSON = formatFloat64ArrayJSON(vals)
						} else {
							vals := extractInt64Data(colMap)
							var defI int64
							if tplRow >= 0 && tplRow < len(vals) {
								defI = vals[tplRow]
							}
							for j := 0; j < added; j++ {
								vals = append(vals, defI)
							}
							repJSON = formatInt64ArrayJSON(vals)
						}
						p := jsav.ExpandBlockPath(ent, cur, prefix+"."+k+".$data")
						cur, _, _, err = jsav.EditJSONPath(cur, p, repJSON, false)
					}
				}
				if err != nil {
					return nil, nil, fmt.Errorf("consumables inv[%d] col %s: %w", invIdx, k, err)
				}
			}

			// Register every newly inserted row in the master item index ($0xabb1e011) as (row << 4) | 1
			if idxNode, hasIdx := cm["$0xabb1e011"]; hasIdx {
				oldIdx := extractInt64Data(idxNode)
				newIdx := make([]int64, 0, len(oldIdx)+added)
				newIdx = append(newIdx, oldIdx...)
				for j := 0; j < added; j++ {
					newIdx = append(newIdx, (int64(n+j)<<4)|1)
				}
				idxPath := fmt.Sprintf("$0x789bdd41.%d.$0xabb1e011.$data", invIdx)
				if _, isArr := idxNode.([]any); isArr {
					idxPath = fmt.Sprintf("$0x789bdd41.%d.$0xabb1e011", invIdx)
				}
				p := jsav.ExpandBlockPath(ent, cur, idxPath)
				cur, _, _, err = jsav.EditJSONPath(cur, p, formatInt64ArrayJSON(newIdx), false)
				if err != nil {
					return nil, nil, fmt.Errorf("consumables inv[%d] item index: %w", invIdx, err)
				}
			}
		} else {
			p := jsav.ExpandBlockPath(ent, cur, prefix+".$0xe3fead7a.$data")
			cur, _, _, err = jsav.EditJSONPath(cur, p, formatInt64ArrayJSON(amts), false)
			if err != nil {
				return nil, nil, err
			}
		}

		who := "Lucia"
		if invIdx == 1 {
			who = "Jason"
		}
		actions = append(actions, fmt.Sprintf("%s consumables: refilled %d, added %d (safe caps)", who, updated, added))
	}

	if len(actions) == 0 {
		return raw, []string{"all pocket consumables already at safe caps"}, nil
	}
	rebuilt, err := c.ReplaceBlocks(map[uint32][]byte{BlockInventory: cur})
	if err != nil {
		return nil, nil, err
	}
	return rebuilt, actions, nil
}

func formatUint32ArrayJSON(vals []uint32) string {
	var b strings.Builder
	b.Grow(len(vals)*10 + 2)
	b.WriteByte('[')
	for i, v := range vals {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(strconv.FormatUint(uint64(v), 10))
	}
	b.WriteByte(']')
	return b.String()
}

func formatBoolArrayJSON(vals []bool) string {
	var b strings.Builder
	b.Grow(len(vals)*6 + 2)
	b.WriteByte('[')
	for i, v := range vals {
		if i > 0 {
			b.WriteByte(',')
		}
		if v {
			b.WriteString("true")
		} else {
			b.WriteString("false")
		}
	}
	b.WriteByte(']')
	return b.String()
}
