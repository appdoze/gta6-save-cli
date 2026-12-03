package gta6

import (
	"fmt"

	"gta6-save-cli/internal/jsav"
)

// ArmoryEdit specifies safe armory & tool updates.
type ArmoryEdit struct {
	RefillAmmoCap  int64 // if > 0, refills existing ammo rows up to min(RefillAmmoCap, per-ammo PS5-safe cap) unless AllowOvercap
	RefillSafeAmmo bool  // if true, refills every existing ammo row to its exact PS5-safe per-ammo cap (KnownAmmoCaps)
	AllowOvercap   bool  // if true, allows RefillAmmoCap above per-ammo PS5-safe caps (up to 999)
	GrantAllTools  bool  // grants all 11 known unlockable tools (state |= 2) across 0x6df5d2cf and 0x7f587594
}

// EditArmory surgically updates existing ammo rows (honoring per-ammo PS5-safe caps) and/or grants unlockable tools.
func EditArmory(raw []byte, req ArmoryEdit) ([]byte, []string, error) {
	c, err := jsav.Parse(raw)
	if err != nil {
		return nil, nil, err
	}
	replacements := map[uint32][]byte{}
	var actions []string

	if req.RefillSafeAmmo || req.RefillAmmoCap > 0 {
		if req.RefillAmmoCap > 999 {
			return nil, nil, fmt.Errorf("ammo cap %d exceeds safe upper limit 999", req.RefillAmmoCap)
		}
		inv, ok, err := c.DecodeBlock(BlockInventory)
		if err != nil || !ok || inv == nil {
			return nil, nil, fmt.Errorf("inventory block 0xd3f59a5e missing")
		}
		containers, _ := inv["$0x789bdd41"].([]any)
		blkBytes, _ := c.BlockBytes(BlockInventory)
		ent, _ := c.ResolveBlock(fmt.Sprintf("0x%08x", BlockInventory))
		cur := blkBytes
		totalUpdated := 0
		for invIdx := 0; invIdx < len(containers) && invIdx < 2; invIdx++ {
			cm, ok := containers[invIdx].(map[string]any)
			if !ok {
				continue
			}
			sub, ok := cm["$0xfc8f2620"].(map[string]any)
			if !ok {
				continue
			}
			items := extractUint32Data(sub["$0xbe8e255c"])
			slots := extractUint32Data(sub["$0x12ae4287"])
			amts := extractInt64Data(sub["$0xe3fead7a"])
			n := min3(len(items), len(slots), len(amts))
			changed := false
			for i := 0; i < n; i++ {
				if slots[i] != SlotAmmo {
					continue
				}
				safeCap, known := KnownAmmoCaps[items[i]]
				target := req.RefillAmmoCap
				if req.RefillSafeAmmo {
					if !known {
						continue
					}
					target = safeCap
				} else if known && !req.AllowOvercap && target > safeCap {
					target = safeCap
				}
				if target > 0 && amts[i] < target {
					amts[i] = target
					changed = true
					totalUpdated++
				}
			}
			if changed {
				p := jsav.ExpandBlockPath(ent, cur, fmt.Sprintf("$0x789bdd41.%d.$0xfc8f2620.$0xe3fead7a.$data", invIdx))
				cur, _, _, err = jsav.EditJSONPath(cur, p, formatInt64ArrayJSON(amts), false)
				if err != nil {
					return nil, nil, err
				}
			}
		}
		if totalUpdated > 0 {
			replacements[BlockInventory] = cur
			actions = append(actions, fmt.Sprintf("refilled %d ammo row(s) to PS5-safe caps", totalUpdated))
		} else {
			actions = append(actions, "all existing ammo rows already at/above safe caps (no change)")
		}
	}

	if req.GrantAllTools {
		wantTool := make(map[uint32]string, len(KnownTools))
		for _, kt := range KnownTools {
			wantTool[kt.Hash] = kt.Name
		}
		granted := 0
		foundAnyBlock := false
		for _, blkH := range []uint32{BlockUnlockList0, BlockToolsUnlock} {
			body, ok, err := c.DecodeBlock(blkH)
			if err != nil || !ok || body == nil {
				continue
			}
			foundAnyBlock = true
			hashes := extractUint32Data(body["$0xc17a88eb"])
			states := extractInt64Data(body["$0xd681b464"])
			n := len(hashes)
			if len(states) < n {
				n = len(states)
			}
			blkGranted := 0
			for i := 0; i < n; i++ {
				if _, ok := wantTool[hashes[i]]; ok && (states[i]&2) == 0 {
					states[i] |= 2
					blkGranted++
					granted++
				}
			}
			if blkGranted > 0 {
				blkBytes, _ := c.BlockBytes(blkH)
				ent, _ := c.ResolveBlock(fmt.Sprintf("0x%08x", blkH))
				p := jsav.ExpandBlockPath(ent, blkBytes, "$0xd681b464.$data")
				newBlk, _, _, err := jsav.EditJSONPath(blkBytes, p, formatInt64ArrayJSON(states), false)
				if err != nil {
					return nil, nil, err
				}
				replacements[blkH] = newBlk
			}
		}
		if !foundAnyBlock {
			return nil, nil, fmt.Errorf("unlock list blocks 0x6df5d2cf / 0x7f587594 missing")
		}
		if granted > 0 {
			actions = append(actions, fmt.Sprintf("granted %d locked tool(s) across unlock lists", granted))
		} else {
			actions = append(actions, "all known tools already granted")
		}
	}

	if len(replacements) == 0 {
		return raw, actions, nil
	}
	rebuilt, err := c.ReplaceBlocks(replacements)
	if err != nil {
		return nil, nil, err
	}
	return rebuilt, actions, nil
}
