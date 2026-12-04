package gta6

import (
	"fmt"

	"gta6-save-cli/internal/joaat"
	"gta6-save-cli/internal/jsav"
)

// Money stats fallback base indices in Stats block 0x0635cbd9 -> $0x97232209
// (Save Garage engine/money.py:118-123). Resolved dynamically via $0x50983a95 when present.
const (
	statFallbackChecking = int64(262) // moneyownednowbank
	statFallbackCash     = int64(265) // moneyownednowpocket
	statFallbackStash    = int64(266) // moneyownednowstash
	statFallbackCombined = int64(274) // moneyownednow (cash + checking + stash)
	statFallbackSavings  = int64(275) // moneyownednowsavings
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

type moneyDelta struct {
	changed bool
	oldVal  int64
	newVal  int64
}

// EditMoney surgically updates money amounts inside Inventory block 0xd3f59a5e
// AND keeps the game's mirrors in sync:
//   - Stats block 0x0635cbd9 ($0x97232209): stats 262 (bank), 265 (pocket), 274 (combined), 275 (savings), 266 (stash)
//   - Ledger block 0x6296c122 ($0x45a134ec): last checking ($0x1e1e8a08) and savings ($0xf4a14422) entries
//
// Source: Save Garage engine/money.py:33-37, 118-129, 538-571, 920-1057.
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

	var (
		cashDelta  [2]moneyDelta
		bankDelta  moneyDelta
		savDelta   moneyDelta
		stashDelta moneyDelta
	)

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
			var oldTotal int64
			for i := 0; i < n; i++ {
				if items[i] == ItemMoneyCat && slots[i] == SlotCash {
					cashRows = append(cashRows, i)
					oldTotal += amts[i]
				}
			}
			if len(cashRows) > 0 {
				rem := target
				rowChanged := false
				for _, r := range cashRows {
					set := rem
					if set > MaxPocketCash {
						set = MaxPocketCash
					}
					if amts[r] != set {
						amts[r] = set
						changed = true
						rowChanged = true
					}
					rem -= set
				}
				newTotal := target - rem
				if rowChanged || newTotal != oldTotal {
					if invIdx < 2 {
						cashDelta[invIdx] = moneyDelta{changed: true, oldVal: oldTotal, newVal: newTotal}
					}
					who := "Lucia"
					if invIdx == 1 {
						who = "Jason"
					}
					actions = append(actions, fmt.Sprintf("%s pocket cash -> $%d", who, newTotal))
				}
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
			var oldTotal int64
			for i := 0; i < n; i++ {
				if items[i] == ItemMoneyCat && savingsSlotCaps[slots[i]] > 0 {
					savRows = append(savRows, i)
					maxCap += savingsSlotCaps[slots[i]]
					oldTotal += amts[i]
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
				rowChanged := false
				for _, r := range savRows {
					capBox := savingsSlotCaps[slots[r]]
					set := rem
					if set > capBox {
						set = capBox
					}
					if amts[r] != set {
						amts[r] = set
						changed = true
						rowChanged = true
					}
					rem -= set
				}
				newTotal := target - rem
				if rowChanged || newTotal != oldTotal {
					savDelta = moneyDelta{changed: true, oldVal: oldTotal, newVal: newTotal}
					actions = append(actions, fmt.Sprintf("Family Savings -> $%d (across %d stash boxes, cap $%d)", newTotal, len(savRows), maxCap))
				}
			}
		}

		// Bank / Checking (inv[0] only) — preserve existing higher per-row balance so --max never lowers a save's bank!
		if invIdx == 0 && (wantBank != nil || maxAll) {
			var bankRows []int
			rowCaps := make(map[int]int64)
			var maxCap int64
			var oldTotal int64
			for i := 0; i < n; i++ {
				if items[i] == ItemMoneyCat && bankSlotCaps[slots[i]] > 0 {
					bankRows = append(bankRows, i)
					oldTotal += amts[i]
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
				rowChanged := false
				for _, r := range bankRows {
					capBox := rowCaps[r]
					set := rem
					if set > capBox {
						set = capBox
					}
					if amts[r] != set {
						amts[r] = set
						changed = true
						rowChanged = true
					}
					rem -= set
				}
				newTotal := target - rem
				if rowChanged || newTotal != oldTotal {
					bankDelta = moneyDelta{changed: true, oldVal: oldTotal, newVal: newTotal}
					actions = append(actions, fmt.Sprintf("Bank balance -> $%d (across %d checking stacks, existing capacity $%d)", newTotal, len(bankRows), actualCap))
				}
			}
		}

		// House stash (0xf03af3b9) and Jason's Rainy Day Fund (0x809f0363) under property_storage (0xbad2e902)
		updateBoxCash := func(boxItem uint32, want *int64, capAmt int64, label string, trackStash bool) error {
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
			for i := 0; i < n && i < len(parents); i++ {
				if items[i] != ItemMoneyCat {
					continue
				}
				p := parents[i]
				if p >= 0 && int(p) < len(reg) && boxUIDs[uint64(reg[p])] {
					oldAmt := amts[i]
					if oldAmt != *want {
						amts[i] = *want
						changed = true
						if trackStash {
							stashDelta = moneyDelta{changed: true, oldVal: oldAmt, newVal: *want}
						}
						actions = append(actions, fmt.Sprintf("%s -> $%d", label, *want))
					}
					break
				}
			}
			return nil
		}
		if err := updateBoxCash(ItemHouseStash, req.HouseStash, MaxHouseStash, "House Stash", true); err != nil {
			return err
		}
		if err := updateBoxCash(ItemRainyDayFund, req.RainyDayFund, MaxRainyDayFund, "Rainy Day Fund", false); err != nil {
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

	// G6: Sync Stats block 0x0635cbd9 ($0x97232209) mirrors: 262 (bank), 265 (pocket), 274 (combined), 275 (savings), 266 (stash)
	// Source: Save Garage engine/money.py:118-123, 538-546, 920-1057.
	if bankDelta.changed || savDelta.changed || cashDelta[0].changed || cashDelta[1].changed || stashDelta.changed {
		if statsBytes, hasStats := c.BlockBytes(BlockStats); hasStats {
			if statsBody, okS, _ := c.DecodeBlock(BlockStats); okS && statsBody != nil {
				updatedStats, statNotes, sErr := syncMoneyStats(c, statsBytes, statsBody, bankDelta, savDelta, cashDelta, stashDelta)
				if sErr != nil {
					return nil, nil, sErr
				}
				if updatedStats != nil {
					replacements[BlockStats] = updatedStats
					actions = append(actions, statNotes...)
				}
			}
		}
		// G6: Sync Ledger block 0x6296c122 ($0x45a134ec) last checking ($0x1e1e8a08) & savings ($0xf4a14422) entries
		// Source: Save Garage engine/money.py:128-129, 550-571, 1005-1036.
		if bankDelta.changed || savDelta.changed {
			if ledBytes, hasLed := c.BlockBytes(BlockLedger); hasLed {
				if ledBody, okL, _ := c.DecodeBlock(BlockLedger); okL && ledBody != nil {
					updatedLed, ledNotes, lErr := syncMoneyLedger(c, ledBytes, ledBody, bankDelta, savDelta)
					if lErr != nil {
						return nil, nil, lErr
					}
					if updatedLed != nil {
						replacements[BlockLedger] = updatedLed
						actions = append(actions, ledNotes...)
					}
				}
			}
		}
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

// resolveMoneyStatBases looks up stat base indices in $0x50983a95 (joaat hashes) with
// game-confirmed fallback indices (Save Garage engine/money.py:118-123).
func resolveMoneyStatBases(statsBody map[string]any) (checking, cash, combined, savings, stash int64) {
	checking = statFallbackChecking
	cash = statFallbackCash
	combined = statFallbackCombined
	savings = statFallbackSavings
	stash = statFallbackStash
	names := extractUint32Data(statsBody["$0x50983a95"])
	if len(names) == 0 {
		return
	}
	hChecking := joaat.Hash("moneyownednowbank")
	hCash := joaat.Hash("moneyownednowpocket")
	hCombined := joaat.Hash("moneyownednow")
	hSavings := joaat.Hash("moneyownednowsavings")
	hStash := joaat.Hash("moneyownednowstash")
	for idx, h := range names {
		switch h {
		case hChecking:
			checking = int64(idx)
		case hCash:
			cash = int64(idx)
		case hCombined:
			combined = int64(idx)
		case hSavings:
			savings = int64(idx)
		case hStash:
			stash = int64(idx)
		}
	}
	return
}

func syncMoneyStats(
	c *jsav.Container,
	statsBytes []byte,
	statsBody map[string]any,
	bankD, savD moneyDelta,
	cashD [2]moneyDelta,
	stashD moneyDelta,
) ([]byte, []string, error) {
	ig, ok := statsBody["$0x97232209"].(map[string]any)
	if !ok {
		return nil, nil, nil
	}
	ids := extractInt64Data(ig["$0x92f37a48"])
	chars := extractInt64Data(ig["$0x46be9d78"])
	vals := extractInt64Data(ig["$0x450ce2f0"])
	n := min3(len(ids), len(chars), len(vals))
	if n == 0 {
		return nil, nil, nil
	}

	baseChecking, baseCash, baseCombined, baseSavings, baseStash := resolveMoneyStatBases(statsBody)
	changed := false
	var notes []string

	ownRows := func(base int64, owner int64) []int {
		var out []int
		for i := 0; i < n; i++ {
			if ids[i] == base && chars[i] == owner {
				out = append(out, i)
			}
		}
		return out
	}

	// 1. Pocket cash per protagonist (inv 0 -> owner 1 Lucia, inv 1 -> owner 2 Jason)
	for invIdx := 0; invIdx < 2; invIdx++ {
		if !cashD[invIdx].changed {
			continue
		}
		owner := int64(invIdx + 1)
		delta := cashD[invIdx].newVal - cashD[invIdx].oldVal
		for _, si := range ownRows(baseCash, owner) {
			if vals[si] != cashD[invIdx].newVal {
				vals[si] = cashD[invIdx].newVal
				changed = true
			}
		}
		for _, si := range ownRows(baseCombined, owner) {
			next := vals[si] + delta
			if next < 0 {
				next = cashD[invIdx].newVal
			}
			if vals[si] != next {
				vals[si] = next
				changed = true
			}
		}
		notes = append(notes, fmt.Sprintf("synced stats %d/%d for owner %d", baseCash, baseCombined, owner))
	}

	// 2. Bank / Checking (shared account stored in inv 0 -> owner 1; update any matching stat 262 & 274)
	if bankD.changed {
		delta := bankD.newVal - bankD.oldVal
		for _, si := range ownRows(baseChecking, 1) {
			// Preserve any pending-balance offset if vals[si] > bankD.oldVal, else set exact newVal
			next := bankD.newVal
			if vals[si] > bankD.oldVal {
				next = vals[si] - bankD.oldVal + bankD.newVal
			}
			if vals[si] != next {
				vals[si] = next
				changed = true
			}
		}
		for _, si := range ownRows(baseCombined, 1) {
			next := vals[si] + delta
			if next < 0 {
				next = bankD.newVal
			}
			if vals[si] != next {
				vals[si] = next
				changed = true
			}
		}
		notes = append(notes, fmt.Sprintf("synced stats %d/%d (bank -> $%d)", baseChecking, baseCombined, bankD.newVal))
	}

	// 3. Family Savings (stat 275)
	if savD.changed {
		for i := 0; i < n; i++ {
			if ids[i] == baseSavings {
				if vals[i] != savD.newVal {
					vals[i] = savD.newVal
					changed = true
				}
			}
		}
		notes = append(notes, fmt.Sprintf("synced stat %d (savings -> $%d)", baseSavings, savD.newVal))
	}

	// 4. House Stash (stat 266 + combined 274)
	if stashD.changed {
		delta := stashD.newVal - stashD.oldVal
		for _, owner := range []int64{1, 2} {
			moved := false
			for _, si := range ownRows(baseStash, owner) {
				if vals[si] == stashD.oldVal || vals[si] != stashD.newVal {
					vals[si] = stashD.newVal
					changed = true
					moved = true
				}
			}
			if moved {
				for _, si := range ownRows(baseCombined, owner) {
					next := vals[si] + delta
					if next >= 0 && vals[si] != next {
						vals[si] = next
						changed = true
					}
				}
			}
		}
		notes = append(notes, fmt.Sprintf("synced stat %d (stash -> $%d)", baseStash, stashD.newVal))
	}

	if !changed {
		return nil, nil, nil
	}
	stEnt, _ := c.ResolveBlock(fmt.Sprintf("0x%08x", BlockStats))
	valPath := "$0x97232209.$0x450ce2f0.$data"
	if _, isRaw := ig["$0x450ce2f0"].([]any); isRaw {
		valPath = "$0x97232209.$0x450ce2f0"
	}
	p := jsav.ExpandBlockPath(stEnt, statsBytes, valPath)
	nextStats, _, _, err := jsav.EditJSONPath(statsBytes, p, formatInt64ArrayJSON(vals), false)
	if err != nil {
		return nil, nil, fmt.Errorf("sync money stats 0x0635cbd9: %w", err)
	}
	return nextStats, notes, nil
}

func syncMoneyLedger(
	c *jsav.Container,
	ledBytes []byte,
	ledBody map[string]any,
	bankD, savD moneyDelta,
) ([]byte, []string, error) {
	book, ok := ledBody["$0x45a134ec"].(map[string]any)
	if !ok {
		return nil, nil, nil
	}
	ledEnt, _ := c.ResolveBlock(fmt.Sprintf("0x%08x", BlockLedger))
	cur := ledBytes
	var notes []string

	updateLedgerList := func(listKey string, newBalance int64, matchProtag bool, label string) error {
		entries, ok := book[listKey].([]any)
		if !ok || len(entries) == 0 {
			return nil
		}
		// Pick the newest entry (highest $0x9d8e7980 entry id among protagonist entries for checking,
		// or last entry for savings; Save Garage engine/money.py:559-570).
		targetIdx := -1
		var maxEID int64 = -1
		if matchProtag {
			for i, rawE := range entries {
				em, ok := rawE.(map[string]any)
				if !ok {
					continue
				}
				owner, _ := asInt64(em["$0x6d0bd92f"])
				uOwner := uint32(owner)
				if uOwner != 0xc0000002 && uOwner != 0xc0000003 {
					continue
				}
				eid, _ := asInt64(em["$0x9d8e7980"])
				if targetIdx < 0 || eid >= maxEID {
					maxEID = eid
					targetIdx = i
				}
			}
		}
		if targetIdx < 0 {
			targetIdx = len(entries) - 1
		}
		em, ok := entries[targetIdx].(map[string]any)
		if !ok {
			return nil
		}
		oldBal, hasBal := asInt64(em["$0x818f6f6d"])
		oldAmt, hasAmt := asInt64(em["$0xa662d8be"])
		if !hasBal || oldBal == newBalance {
			return nil
		}
		balPath := jsav.ExpandBlockPath(ledEnt, cur, fmt.Sprintf("$0x45a134ec.%s.%d.$0x818f6f6d", listKey, targetIdx))
		var err error
		cur, _, _, err = jsav.EditJSONPath(cur, balPath, fmt.Sprintf("%d", newBalance), false)
		if err != nil {
			return fmt.Errorf("sync %s ledger balance: %w", label, err)
		}
		if hasAmt {
			newAmt := oldAmt + (newBalance - oldBal)
			amtPath := jsav.ExpandBlockPath(ledEnt, cur, fmt.Sprintf("$0x45a134ec.%s.%d.$0xa662d8be", listKey, targetIdx))
			cur, _, _, err = jsav.EditJSONPath(cur, amtPath, fmt.Sprintf("%d", newAmt), false)
			if err != nil {
				return fmt.Errorf("sync %s ledger amount: %w", label, err)
			}
		}
		notes = append(notes, fmt.Sprintf("synced %s ledger entry #%d balance -> $%d", label, targetIdx, newBalance))
		return nil
	}

	if bankD.changed {
		if err := updateLedgerList("$0x1e1e8a08", bankD.newVal, true, "checking"); err != nil {
			return nil, nil, err
		}
	}
	if savD.changed {
		if err := updateLedgerList("$0xf4a14422", savD.newVal, false, "savings"); err != nil {
			return nil, nil, err
		}
	}
	if string(cur) == string(ledBytes) {
		return nil, nil, nil
	}
	return cur, notes, nil
}
