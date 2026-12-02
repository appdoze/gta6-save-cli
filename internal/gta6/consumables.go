package gta6

import (
	"fmt"
	"strconv"
	"strings"

	"gta6-save-cli/internal/jsav"
)

const SlotPocket uint32 = 0xdfb35a06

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

	// Collect all existing UIDs across inv[0] and inv[1] so newly inserted rows never collide.
	usedUIDs := make(map[int64]bool)
	var nextUID int64 = 2000000000000
	for idx := 0; idx < len(containers) && idx < 2; idx++ {
		if cm, ok := containers[idx].(map[string]any); ok {
			if sub, ok := cm["$0xfc8f2620"].(map[string]any); ok {
				for _, u := range extractInt64Data(sub["$0xb4bfeab1"]) {
					usedUIDs[u] = true
					if u > nextUID {
						nextUID = u
					}
				}
			}
		}
	}
	allocUID := func() int64 {
		nextUID++
		for usedUIDs[nextUID] {
			nextUID++
		}
		usedUIDs[nextUID] = true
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
		rawFlags, _ := sub["$0x63b44f39"].([]any)
		flags := make([]bool, len(rawFlags))
		for i, rf := range rawFlags {
			flags[i], _ = rf.(bool)
		}

		n := len(uids)
		if len(parents) != n || len(itHashes) != n || len(slots) != n || len(amts) != n {
			continue
		}
		// Auto-detect character pocket parent row from existing slotid_pocket rows
		pocketParent := int64(3)
		if invIdx == 1 {
			pocketParent = 2
		}
		pocketRowByItem := make(map[uint32]int)
		for i := 0; i < n; i++ {
			if slots[i] == SlotPocket {
				pocketParent = parents[i]
				pocketRowByItem[itHashes[i]] = i
			}
		}

		updated, added := 0, 0
		for _, ci := range items {
			if rowIdx, exists := pocketRowByItem[ci.Hash]; exists {
				if amts[rowIdx] < ci.MaxCap {
					amts[rowIdx] = ci.MaxCap
					updated++
				}
			} else {
				uids = append(uids, allocUID())
				parents = append(parents, pocketParent)
				itHashes = append(itHashes, ci.Hash)
				slots = append(slots, SlotPocket)
				amts = append(amts, ci.MaxCap)
				if len(flags) == len(uids)-1 {
					flags = append(flags, false)
				}
				added++
			}
		}

		if updated == 0 && added == 0 {
			continue
		}

		prefix := fmt.Sprintf("$0x789bdd41.%d.$0xfc8f2620", invIdx)
		if added > 0 {
			for _, kv := range []struct {
				path string
				val  string
			}{
				{prefix + ".$0xb4bfeab1.$data", formatInt64ArrayJSON(uids)},
				{prefix + ".$0xc5730137.$data", formatInt64ArrayJSON(parents)},
				{prefix + ".$0xbe8e255c.$data", formatUint32ArrayJSON(itHashes)},
				{prefix + ".$0x12ae4287.$data", formatUint32ArrayJSON(slots)},
				{prefix + ".$0xe3fead7a.$data", formatInt64ArrayJSON(amts)},
			} {
				p := jsav.ExpandBlockPath(ent, cur, kv.path)
				cur, _, _, err = jsav.EditJSONPath(cur, p, kv.val, false)
				if err != nil {
					return nil, nil, err
				}
			}
			if len(flags) == len(uids) {
				p := jsav.ExpandBlockPath(ent, cur, prefix+".$0x63b44f39")
				cur, _, _, err = jsav.EditJSONPath(cur, p, formatBoolArrayJSON(flags), false)
				if err != nil {
					return nil, nil, err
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
