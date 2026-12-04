package gta6

import (
	"fmt"

	"gta6-save-cli/internal/jsav"
)

// MoneyEdit specifies optional cap-aware money updates. Nil fields are left untouched.
type MoneyEdit struct {
	LuciaCash      *int64
	JasonCash      *int64
	Bank           *int64
	FamilySavings  *int64
	HouseStash     *int64 // 0..20,000 (cash child under 0xf03af3b9 / property_storage)
	RainyDayFund   *int64 // 0..1,000,000 (cash child under 0x809f0363 / property_storage)
	ClearCheatFlag bool   // Clears SimpleVariables 0x765fb4e3 -> $0xa3808255 (moneyCheated) to 0
	MaxAll         bool
	ForceFrozen    bool
}

// EditMoney surgically updates money amounts inside Inventory block 0xd3f59a5e
// while strictly honoring GTA VI stack/deposit-box caps and frozen-account guards.
func EditMoney(raw []byte, req MoneyEdit) ([]byte, []string, error) {
	c, err := jsav.Parse(raw)
	if err != nil {
		return nil, nil, err
	}
	inv, ok, err := c.DecodeBlock(BlockInventory)
	if err != nil || !ok || inv == nil {
		return nil, nil, fmt.Errorf("inventory block 0xd3f59a5e missing or unreadable")
	}
	containers, ok := inv["$0x789bdd41"].([]any)
	if !ok || len(containers) == 0 {
		return nil, nil, fmt.Errorf("inventory container list missing")
	}

	var curMon MoneySummary
	var dummyInv InventoryInfo
	parseInventory(inv, nil, false, &curMon, &dummyInv)
	if curMon.FrozenAccount && !req.ForceFrozen && (req.Bank != nil || req.MaxAll) {
		return nil, nil, fmt.Errorf("save has an early-story frozen bank account (0xb26ad4a1); pass --force-frozen to override")
	}

	blkBytes, _ := c.BlockBytes(BlockInventory)
	ent, _ := c.ResolveBlock(fmt.Sprintf("0x%08x", BlockInventory))
	curBlk := blkBytes
	var actions []string

	// Helper to edit $0xe3fead7a.$data inside inv[invIdx].$0xfc8f2620
	updateContainer := func(invIdx int, wantCash *int64, wantBank *int64, wantSav *int64, maxAll bool) error {
		if invIdx >= len(containers) {
			return nil
		}
		cm, ok := containers[invIdx].(map[string]any)
		if !ok {
			return nil
		}
		sub, ok := cm["$0xfc8f2620"].(map[string]any)
		if !ok {
			return nil
		}
		items := extractUint32Data(sub["$0xbe8e255c"])
		slots := extractUint32Data(sub["$0x12ae4287"])
		amts := extractInt64Data(sub["$0xe3fead7a"])
		n := min3(len(items), len(slots), len(amts))
		changed := false

		// Pocket cash
		if wantCash != nil || maxAll {
			target := MaxPocketCash
			if wantCash != nil {
				target = *wantCash
			}
			if target < 0 || target > MaxPocketCash {
				return fmt.Errorf("pocket cash %d out of safe bounds 0..%d", target, MaxPocketCash)
			}
			var cashRows []int
			for i := 0; i < n; i++ {
				if items[i] == ItemMoneyCat && slots[i] == SlotCash {
					cashRows = append(cashRows, i)
				}
			}
			if len(cashRows) > 0 {
				rem := target
				for _, r := range cashRows {
					set := rem
					if set > MaxPocketCash {
						set = MaxPocketCash
					}
					if amts[r] != set {
						amts[r] = set
						changed = true
					}
					rem -= set
				}
				who := "Lucia"
				if invIdx == 1 {
					who = "Jason"
				}
				actions = append(actions, fmt.Sprintf("%s pocket cash -> $%d", who, target-rem))
			} else if wantCash != nil {
				who := "Lucia"
				if invIdx == 1 {
					who = "Jason"
				}
				actions = append(actions, fmt.Sprintf("%s has no pocket cash row in this save (skipped)", who))
			}
		}

		// Family Savings (inv[0] only)
		if invIdx == 0 && (wantSav != nil || maxAll) {
			var savRows []int
			var maxCap int64
			for i := 0; i < n; i++ {
				if items[i] == ItemMoneyCat && savingsSlotCaps[slots[i]] > 0 {
					savRows = append(savRows, i)
					maxCap += savingsSlotCaps[slots[i]]
				}
			}
			target := maxCap
			if wantSav != nil {
				target = *wantSav
			}
			if target < 0 || target > MaxFamilySavings {
				return fmt.Errorf("family savings %d out of safe bounds 0..%d", target, MaxFamilySavings)
			}
			if len(savRows) > 0 {
				if target > maxCap {
					target = maxCap
				}
				rem := target
				for _, r := range savRows {
					capBox := savingsSlotCaps[slots[r]]
					set := rem
					if set > capBox {
						set = capBox
					}
					if amts[r] != set {
						amts[r] = set
						changed = true
					}
					rem -= set
				}
				actions = append(actions, fmt.Sprintf("Family Savings -> $%d (across %d stash boxes, cap $%d)", target-rem, len(savRows), maxCap))
			}
		}

		// Bank / Checking (inv[0] only) — preserve existing higher per-row balance so --max never lowers a save's bank!
		if invIdx == 0 && (wantBank != nil || maxAll) {
			var bankRows []int
			rowCaps := make(map[int]int64)
			var maxCap int64
			for i := 0; i < n; i++ {
				if items[i] == ItemMoneyCat && bankSlotCaps[slots[i]] > 0 {
					bankRows = append(bankRows, i)
					cBox := bankSlotCaps[slots[i]]
					if amts[i] > cBox {
						cBox = amts[i]
					}
					rowCaps[i] = cBox
					maxCap += cBox
				}
			}
			if maxCap > MaxBankBalance {
				maxCap = MaxBankBalance
			}
			target := maxCap
			if wantBank != nil {
				target = *wantBank
			}
			if target < 0 || target > MaxBankBalance {
				return fmt.Errorf("bank balance %d out of safe bounds 0..%d", target, MaxBankBalance)
			}
			if len(bankRows) > 0 {
				actualCap := maxCap
				if target > actualCap {
					target = actualCap
				}
				rem := target
				for _, r := range bankRows {
					capBox := rowCaps[r]
					set := rem
					if set > capBox {
						set = capBox
					}
					if amts[r] != set {
						amts[r] = set
						changed = true
					}
					rem -= set
				}
				actions = append(actions, fmt.Sprintf("Bank balance -> $%d (across %d checking stacks, existing capacity $%d)", target-rem, len(bankRows), actualCap))
			}
		}

		// House stash (0xf03af3b9) and Jason's Rainy Day Fund (0x809f0363) under property_storage (0xbad2e902)
		updateBoxCash := func(boxItem uint32, want *int64, capAmt int64, label string) error {
			if want == nil {
				return nil
			}
			if *want < 0 || *want > capAmt {
				return fmt.Errorf("%s %d out of safe bounds 0..%d", label, *want, capAmt)
			}
			reg := extractInt64Data(cm["$0xd558e4da"])
			uids := extractInt64Data(sub["$0xb4bfeab1"])
			parents := extractInt64Data(sub["$0xc5730137"])
			if len(reg) == 0 || len(uids) == 0 || len(parents) == 0 {
				return nil
			}
			boxUIDs := map[uint64]bool{}
			for i := 0; i < n && i < len(uids); i++ {
				if items[i] == boxItem {
					boxUIDs[uint64(uids[i])] = true
				}
			}
			if len(boxUIDs) == 0 {
				return nil
			}
			updated := 0
			for i := 0; i < n && i < len(parents); i++ {
				if items[i] != ItemMoneyCat {
					continue
				}
				p := parents[i]
				if p >= 0 && int(p) < len(reg) && boxUIDs[uint64(reg[p])] {
					if amts[i] != *want {
						amts[i] = *want
						changed = true
					}
					updated++
					break
				}
			}
			if updated > 0 {
				actions = append(actions, fmt.Sprintf("%s -> $%d", label, *want))
			}
			return nil
		}
		if err := updateBoxCash(ItemHouseStash, req.HouseStash, MaxHouseStash, "House Stash"); err != nil {
			return err
		}
		if err := updateBoxCash(ItemRainyDayFund, req.RainyDayFund, MaxRainyDayFund, "Rainy Day Fund"); err != nil {
			return err
		}

		if changed {
			path := jsav.ExpandBlockPath(ent, curBlk, fmt.Sprintf("$0x789bdd41.%d.$0xfc8f2620.$0xe3fead7a.$data", invIdx))
			nextBlk, _, _, err := jsav.EditJSONPath(curBlk, path, formatInt64ArrayJSON(amts), false)
			if err != nil {
				return fmt.Errorf("update money array inv[%d]: %w", invIdx, err)
			}
			curBlk = nextBlk
		}
		return nil
	}

	if err := updateContainer(0, req.LuciaCash, req.Bank, req.FamilySavings, req.MaxAll); err != nil {
		return nil, nil, err
	}
	if err := updateContainer(1, req.JasonCash, nil, nil, req.MaxAll); err != nil {
		return nil, nil, err
	}

	replacements := map[uint32][]byte{}
	if string(curBlk) != string(blkBytes) {
		replacements[BlockInventory] = curBlk
	}

	// Clear moneyCheated flag ($0xa3808255 in SimpleVariables 0x765fb4e3) if requested
	if req.ClearCheatFlag {
		if svBytes, hasSV := c.BlockBytes(BlockWorldClock); hasSV {
			if svBody, okSV, _ := c.DecodeBlock(BlockWorldClock); okSV && svBody != nil {
				if curFlag, hasF := asInt64(svBody["$0xa3808255"]); hasF {
					if curFlag != 0 {
						svEnt, _ := c.ResolveBlock(fmt.Sprintf("0x%08x", BlockWorldClock))
						p := jsav.ExpandBlockPath(svEnt, svBytes, "$0xa3808255")
						newSV, _, _, eErr := jsav.EditJSONPath(svBytes, p, "0", false)
						if eErr != nil {
							return nil, nil, fmt.Errorf("clear moneyCheated flag: %w", eErr)
						}
						replacements[BlockWorldClock] = newSV
						actions = append(actions, fmt.Sprintf("cleared moneyCheated flag ($0xa3808255: %d -> 0)", curFlag))
					} else {
						actions = append(actions, "moneyCheated flag ($0xa3808255) already 0")
					}
				}
			}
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
