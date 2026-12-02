package gta6

import (
	"fmt"

	"gta6-save-cli/internal/jsav"
)

// ArmoryEdit specifies safe armory & tool updates.
type ArmoryEdit struct {
	RefillAmmoCap int64 // if > 0, sets existing ammo rows (slot 0xb0117842) up to this safe cap (max 999)
	GrantAllTools bool  // grants all 11 known unlockable tools in block 0x7f587594
}

// EditArmory surgically updates existing ammo rows (within safe game caps) and/or grants unlockable tools.
func EditArmory(raw []byte, req ArmoryEdit) ([]byte, []string, error) {
	c, err := jsav.Parse(raw)
	if err != nil {
		return nil, nil, err
	}
	replacements := map[uint32][]byte{}
	var actions []string

	if req.RefillAmmoCap > 0 {
		capVal := req.RefillAmmoCap
		if capVal > 999 {
			return nil, nil, fmt.Errorf("ammo cap %d exceeds safe upper limit 999", capVal)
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
			slots := extractUint32Data(sub["$0x12ae4287"])
			amts := extractInt64Data(sub["$0xe3fead7a"])
			n := len(slots)
			if len(amts) < n {
				n = len(amts)
			}
			changed := false
			for i := 0; i < n; i++ {
				if slots[i] == SlotAmmo && amts[i] < capVal {
					amts[i] = capVal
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
			actions = append(actions, fmt.Sprintf("refilled %d ammo row(s) to cap %d", totalUpdated, capVal))
		} else {
			actions = append(actions, fmt.Sprintf("all existing ammo rows already >= %d (no change)", capVal))
		}
	}

	if req.GrantAllTools {
		body, ok, err := c.DecodeBlock(BlockToolsUnlock)
		if err != nil || !ok || body == nil {
			return nil, nil, fmt.Errorf("tools unlock block 0x7f587594 missing")
		}
		hashes := extractUint32Data(body["$0xc17a88eb"])
		states := extractInt64Data(body["$0xd681b464"])
		wantTool := make(map[uint32]string, len(KnownTools))
		for _, kt := range KnownTools {
			wantTool[kt.Hash] = kt.Name
		}
		n := len(hashes)
		if len(states) < n {
			n = len(states)
		}
		granted := 0
		for i := 0; i < n; i++ {
			if _, ok := wantTool[hashes[i]]; ok && states[i] == 0 {
				states[i] = 2
				granted++
			}
		}
		if granted > 0 {
			blkBytes, _ := c.BlockBytes(BlockToolsUnlock)
			ent, _ := c.ResolveBlock(fmt.Sprintf("0x%08x", BlockToolsUnlock))
			p := jsav.ExpandBlockPath(ent, blkBytes, "$0xd681b464.$data")
			newBlk, _, _, err := jsav.EditJSONPath(blkBytes, p, formatInt64ArrayJSON(states), false)
			if err != nil {
				return nil, nil, err
			}
			replacements[BlockToolsUnlock] = newBlk
			actions = append(actions, fmt.Sprintf("granted %d locked tool(s) in 0x7f587594", granted))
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
