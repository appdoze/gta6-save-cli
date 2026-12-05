package gta6

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"gta6-save-cli/internal/joaat"
	"gta6-save-cli/internal/jsav"
)

// ParseMoneyAmount parses human-friendly GTA VI money amounts (Vice Editor shorthand):
// plain integers ("20000"), comma/dollar formatted ("$20,000", "20,000"), and k/m/b
// decimal suffixes ("20k", "1.5m", "$2.5M", "1b"). Rejects negative values, scientific
// notation ("1e6"), bad comma grouping ("20,0"), non-integer dollar results ("1.2345k"),
// or overflow.
func ParseMoneyAmount(raw string) (int64, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, fmt.Errorf("empty money amount")
	}
	s = strings.TrimPrefix(s, "$")
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, fmt.Errorf("invalid money amount %q", raw)
	}
	if strings.HasPrefix(s, "-") {
		return 0, fmt.Errorf("money amount %q cannot be negative", raw)
	}
	if strings.HasPrefix(s, "+") {
		return 0, fmt.Errorf("invalid money amount %q", raw)
	}
	if strings.ContainsAny(s, "eE") {
		return 0, fmt.Errorf("scientific notation is not allowed in money amount %q (use k/m/b suffixes like 1m or 20k)", raw)
	}

	scale := 0
	switch s[len(s)-1] {
	case 'k', 'K':
		scale = 3
		s = s[:len(s)-1]
	case 'm', 'M':
		scale = 6
		s = s[:len(s)-1]
	case 'b', 'B':
		scale = 9
		s = s[:len(s)-1]
	}
	if s == "" {
		return 0, fmt.Errorf("invalid money amount %q", raw)
	}

	// Split integer and optional fractional parts before validating grouping
	intRaw := s
	fracPart := ""
	if dot := strings.IndexByte(s, '.'); dot >= 0 {
		if strings.IndexByte(s[dot+1:], '.') >= 0 {
			return 0, fmt.Errorf("invalid money amount %q", raw)
		}
		intRaw = s[:dot]
		fracPart = s[dot+1:]
		if intRaw == "" || fracPart == "" {
			return 0, fmt.Errorf("invalid money amount %q", raw)
		}
		if strings.ContainsAny(fracPart, ",_") {
			return 0, fmt.Errorf("invalid separator in fractional part of money amount %q", raw)
		}
	}

	// Reject malformed comma grouping (e.g. "20,0", "1,23", ",000", "1,,000"); commas must be strict 3-digit groups
	if strings.Contains(intRaw, ",") {
		if strings.Contains(intRaw, "_") {
			return 0, fmt.Errorf("cannot mix commas and underscores in money amount %q", raw)
		}
		groups := strings.Split(intRaw, ",")
		if len(groups[0]) < 1 || len(groups[0]) > 3 || !allASCIIDigits(groups[0]) {
			return 0, fmt.Errorf("invalid comma grouping in money amount %q", raw)
		}
		for _, g := range groups[1:] {
			if len(g) != 3 || !allASCIIDigits(g) {
				return 0, fmt.Errorf("invalid comma grouping in money amount %q", raw)
			}
		}
		intRaw = strings.ReplaceAll(intRaw, ",", "")
	} else if strings.Contains(intRaw, "_") {
		groups := strings.Split(intRaw, "_")
		for _, g := range groups {
			if len(g) == 0 || !allASCIIDigits(g) {
				return 0, fmt.Errorf("invalid underscore grouping in money amount %q", raw)
			}
		}
		intRaw = strings.ReplaceAll(intRaw, "_", "")
	}

	if !allASCIIDigits(intRaw) || (fracPart != "" && !allASCIIDigits(fracPart)) {
		return 0, fmt.Errorf("invalid money amount %q (examples: 20000, 20k, 1.5m, $20,000)", raw)
	}

	// Trim trailing zeroes from fractional digits and require an exact whole-dollar result
	fracTrim := strings.TrimRight(fracPart, "0")
	if len(fracTrim) > scale {
		return 0, fmt.Errorf("money amount %q is not a whole dollar amount", raw)
	}

	// Build exact decimal integer string: intRaw + fracTrim + (scale - len(fracTrim)) zeroes
	digits := strings.TrimLeft(intRaw, "0")
	if digits == "" {
		digits = "0"
	}
	if digits == "0" && fracTrim == "" {
		return 0, nil
	}
	fullDigits := digits + fracTrim + strings.Repeat("0", scale-len(fracTrim))
	fullDigits = strings.TrimLeft(fullDigits, "0")
	if fullDigits == "" {
		return 0, nil
	}
	v, err := strconv.ParseInt(fullDigits, 10, 64)
	if err != nil || v < 0 || v > math.MaxInt64/2 {
		return 0, fmt.Errorf("money amount %q overflows range", raw)
	}
	return v, nil
}

func allASCIIDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// Money stats fallback base indices in Stats block 0x0635cbd9 -> $0x97232209
// (Save Garage engine/money.py:118-123). Resolved dynamically via $0x50983a95 when present.
const (
	statFallbackChecking = int64(262) // moneyownednowbank
	statFallbackCash     = int64(265) // moneyownednowpocket
	statFallbackStash    = int64(266) // moneyownednowstash
	statFallbackCombined = int64(274) // moneyownednow (cash + checking + stash)
	statFallbackSavings  = int64(275) // moneyownednowsavings
)

var itemBankChecking = joaat.Hash("bank_checking")

// MoneyEdit specifies optional cap-aware money updates. Nil fields are left untouched.
type MoneyEdit struct {
	LuciaCash      *int64
	JasonCash      *int64
	Bank           *int64
	FamilySavings  *int64
	HouseStash     *int64 // 0..20,000 (cash child under 0xf03af3b9 / property_storage)
	RainyDayFund   *int64 // 0..1,000,000 (cash child under 0x809f0363 / property_storage)
	ClearCheatFlag bool   // Clears SimpleVariables 0x765fb4e3 -> $0xa3808255 (moneyCheated) to 0
	MakeSpendable  bool   // R3: strips excess extra bank stacks & foreign checking boxes, fills normal checking boxes (up to $2,000,000)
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
//   - R2: adds a currency_cash row under any empty checking box (e.g. 0xdb44180c $1,500,000 box) when filling bank
//   - R3: when MakeSpendable is true, removes excess non-spendable extra stacks & foreign boxes and refills normal checking boxes
//   - Stats block 0x0635cbd9 ($0x97232209): stats 262 (bank), 265 (pocket), 274 (combined), 275 (savings), 266 (stash)
//   - Ledger block 0x6296c122 ($0x45a134ec): last checking ($0x1e1e8a08) and savings ($0xf4a14422) entries
//
// Source: Save Garage engine/money.py:33-37, 66-95, 118-129, 538-571, 603-676, 773-1057.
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
	if curMon.FrozenAccount && !req.ForceFrozen && (req.Bank != nil || req.MaxAll || req.MakeSpendable) {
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

	// R3: If MakeSpendable is requested, strip extra checking stacks and any foreign Family Savings boxes
	// from inv[0] FIRST (compacting $0xfc8f2620, $0xabb1e011, $0xd558e4da, and $0xc5730137 across all 5 tables),
	// then re-decode inv so subsequent box-filling sees the exact compacted rows!
	preSpendOldBank := curMon.Bank
	strippedStacks := 0
	if req.MakeSpendable {
		nextBlk, removedCount, stripErr := stripExcessBankStacks(ent, curBlk, inv)
		if stripErr != nil {
			return nil, nil, stripErr
		}
		if removedCount > 0 {
			curBlk = nextBlk
			strippedStacks = removedCount
			actions = append(actions, fmt.Sprintf("removed %d non-spendable extra bank stack / foreign box row(s)", removedCount))
			// Re-decode updated Inventory block for subsequent edits
			dec, dErr := decodeInventoryBlockMap(curBlk)
			if dErr != nil {
				return nil, nil, dErr
			}
			inv = dec
			containers, _ = inv["$0x789bdd41"].([]any)
		}
	}

	// Collect all existing UIDs across both inventories for R2 empty-box row insertion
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

	// Helper to edit $0xe3fead7a (and insert missing checking-box rows for R2) inside inv[invIdx].$0xfc8f2620
	updateContainer := func(invIdx int, wantCash *int64, wantBank *int64, wantSav *int64, maxAll bool, makeSpendable bool) error {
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
		uids := extractInt64Data(sub["$0xb4bfeab1"])
		parents := extractInt64Data(sub["$0xc5730137"])
		items := extractUint32Data(sub["$0xbe8e255c"])
		slots := extractUint32Data(sub["$0x12ae4287"])
		amts := extractInt64Data(sub["$0xe3fead7a"])
		reg := extractInt64Data(cm["$0xd558e4da"])
		n := min3(len(items), len(slots), len(amts))
		changedQty := false

		type newBankRow struct {
			uid       int64
			parentIdx int64
			slot      uint32
			amt       int64
		}
		var inserts []newBankRow
		regChanged := false

		ensureParentIdx := func(boxUID int64) int64 {
			for idx, g := range reg {
				if g == boxUID {
					return int64(idx)
				}
			}
			reg = append(reg, boxUID)
			regChanged = true
			return int64(len(reg) - 1)
		}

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
						changedQty = true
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
						changedQty = true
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

		// Bank / Checking (inv[0] only) — R2 (fill empty checking boxes by adding currency_cash rows) & R3 (MakeSpendable)
		if invIdx == 0 && (wantBank != nil || maxAll || makeSpendable) {
			type boxState struct {
				spec      CheckingBoxSpec
				boxRow    int
				boxUID    int64
				childRows []int
				capFirst  int64
			}
			var foundBoxes []boxState
			if len(uids) >= n && len(parents) >= n && len(reg) > 0 {
				for _, spec := range KnownCheckingBoxes {
					boxRow := -1
					for i := 0; i < n; i++ {
						if items[i] == spec.BoxItem {
							boxRow = i
							break
						}
					}
					if boxRow < 0 {
						continue
					}
					bUID := uids[boxRow]
					var children []int
					for i := 0; i < n; i++ {
						if items[i] != ItemMoneyCat {
							continue
						}
						p := parents[i]
						if p >= 0 && int(p) < len(reg) && reg[p] == bUID {
							children = append(children, i)
						}
					}
					cFirst := spec.Cap
					if len(children) > 0 && amts[children[0]] > cFirst && !makeSpendable {
						cFirst = amts[children[0]]
					}
					foundBoxes = append(foundBoxes, boxState{
						spec:      spec,
						boxRow:    boxRow,
						boxUID:    bUID,
						childRows: children,
						capFirst:  cFirst,
					})
				}
			}

			if len(foundBoxes) > 0 {
				// Real PS5 checking-box layout (Save Garage engine/money.py:76-79, 650-676)
				var ownCap int64
				var oldTotal int64
				var extraRows []int
				for _, b := range foundBoxes {
					ownCap += b.capFirst
					for ci, r := range b.childRows {
						oldTotal += amts[r]
						if ci > 0 {
							extraRows = append(extraRows, r)
						}
					}
				}
				if makeSpendable && strippedStacks > 0 {
					oldTotal = preSpendOldBank
				}
				maxCap := ownCap
				if !makeSpendable {
					for _, r := range extraRows {
						if amts[r] > 0 {
							maxCap += amts[r]
						}
					}
				}
				if maxCap > MaxBankBalance {
					maxCap = MaxBankBalance
				}

				target := ownCap
				if !makeSpendable && maxAll && maxCap > target {
					target = maxCap
				}
				if wantBank != nil {
					target = *wantBank
				}
				if target < 0 || target > MaxBankBalance {
					return fmt.Errorf("bank balance %d out of safe bounds 0..%d", target, MaxBankBalance)
				}
				limit := maxCap
				if makeSpendable {
					limit = ownCap
				}
				if target > limit {
					target = limit
				}

				rem := target
				rowChanged := strippedStacks > 0
				addedBoxes := 0
				for _, b := range foundBoxes {
					set := rem
					if set > b.capFirst {
						set = b.capFirst
					}
					rem -= set
					if len(b.childRows) > 0 {
						r0 := b.childRows[0]
						if amts[r0] != set {
							amts[r0] = set
							changedQty = true
							rowChanged = true
						}
					} else if set > 0 {
						// R2: Empty checking box — add a currency_cash row under this box's GUID (Save Garage engine/money.py:665-671)
						pIdx := ensureParentIdx(b.boxUID)
						inserts = append(inserts, newBankRow{
							uid:       allocUID(),
							parentIdx: pIdx,
							slot:      b.spec.MoneySlot,
							amt:       set,
						})
						addedBoxes++
						rowChanged = true
					}
				}
				// Distribute any remaining amount across existing extra stack rows (or zero them when target <= ownCap)
				for _, r := range extraRows {
					capR := amts[r]
					if capR < 85000 {
						capR = 85000
					}
					set := rem
					if set > capR {
						set = capR
					}
					rem -= set
					if amts[r] != set {
						amts[r] = set
						changedQty = true
						rowChanged = true
					}
				}
				newTotal := target - rem
				if rowChanged || newTotal != oldTotal {
					bankDelta = moneyDelta{changed: true, oldVal: oldTotal, newVal: newTotal}
					if addedBoxes > 0 {
						actions = append(actions, fmt.Sprintf("Bank balance -> $%d (across %d checking boxes, populated %d empty box(es), cap $%d)", newTotal, len(foundBoxes), addedBoxes, limit))
					} else {
						actions = append(actions, fmt.Sprintf("Bank balance -> $%d (across %d checking boxes, spendable cap $%d)", newTotal, len(foundBoxes), limit))
					}
				}
			} else {
				// Fallback for simplified synthetic saves without explicit checking box parent rows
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
							changedQty = true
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
		}

		// House stash (0xf03af3b9) and Jason's Rainy Day Fund (0x809f0363) under property_storage (0xbad2e902)
		updateBoxCash := func(boxItem uint32, want *int64, capAmt int64, label string, trackStash bool) error {
			if want == nil {
				return nil
			}
			if *want < 0 || *want > capAmt {
				return fmt.Errorf("%s %d out of safe bounds 0..%d", label, *want, capAmt)
			}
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
						changedQty = true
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

		// Persist any newly added checking-box rows (R2) + quantity edits
		prefix := fmt.Sprintf("$0x789bdd41.%d.$0xfc8f2620", invIdx)
		if len(inserts) > 0 {
			oldLen := len(uids)
			for _, nr := range inserts {
				uids = append(uids, nr.uid)
				parents = append(parents, nr.parentIdx)
				items = append(items, ItemMoneyCat)
				slots = append(slots, nr.slot)
				amts = append(amts, nr.amt)
			}
			added := len(inserts)
			if regChanged {
				regPath := fmt.Sprintf("$0x789bdd41.%d.$0xd558e4da.$data", invIdx)
				if _, isArr := cm["$0xd558e4da"].([]any); isArr {
					regPath = fmt.Sprintf("$0x789bdd41.%d.$0xd558e4da", invIdx)
				}
				rp := jsav.ExpandBlockPath(ent, curBlk, regPath)
				curBlk, _, _, err = jsav.EditJSONPath(curBlk, rp, formatInt64ArrayJSON(reg), false)
				if err != nil {
					return fmt.Errorf("update parent register inv[%d]: %w", invIdx, err)
				}
			}
			keys := make([]string, 0, len(sub))
			for k := range sub {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				switch k {
				case "$0xb4bfeab1":
					p := jsav.ExpandBlockPath(ent, curBlk, prefix+".$0xb4bfeab1.$data")
					curBlk, _, _, err = jsav.EditJSONPath(curBlk, p, formatInt64ArrayJSON(uids), false)
				case "$0xc5730137":
					p := jsav.ExpandBlockPath(ent, curBlk, prefix+".$0xc5730137.$data")
					curBlk, _, _, err = jsav.EditJSONPath(curBlk, p, formatInt64ArrayJSON(parents), false)
				case "$0xbe8e255c":
					p := jsav.ExpandBlockPath(ent, curBlk, prefix+".$0xbe8e255c.$data")
					curBlk, _, _, err = jsav.EditJSONPath(curBlk, p, formatUint32ArrayJSON(items), false)
				case "$0x12ae4287":
					p := jsav.ExpandBlockPath(ent, curBlk, prefix+".$0x12ae4287.$data")
					curBlk, _, _, err = jsav.EditJSONPath(curBlk, p, formatUint32ArrayJSON(slots), false)
				case "$0xe3fead7a":
					p := jsav.ExpandBlockPath(ent, curBlk, prefix+".$0xe3fead7a.$data")
					curBlk, _, _, err = jsav.EditJSONPath(curBlk, p, formatInt64ArrayJSON(amts), false)
				default:
					if rawArr, isRaw := sub[k].([]any); isRaw && len(rawArr) == oldLen {
						nextArr := make([]any, 0, oldLen+added)
						nextArr = append(nextArr, rawArr...)
						for j := 0; j < added; j++ {
							nextArr = append(nextArr, false)
						}
						enc, mErr := json.Marshal(nextArr)
						if mErr != nil {
							return mErr
						}
						p := jsav.ExpandBlockPath(ent, curBlk, prefix+"."+k)
						curBlk, _, _, err = jsav.EditJSONPath(curBlk, p, string(enc), false)
					} else if colMap, isMap := sub[k].(map[string]any); isMap {
						arr, okArr := colMap["$data"].([]any)
						if !okArr || len(arr) != oldLen {
							continue
						}
						content, _ := colMap["$content"].(string)
						var repJSON string
						if content == "float_array" {
							vals := extractFloat64Data(colMap)
							for j := 0; j < added; j++ {
								vals = append(vals, 0)
							}
							repJSON = formatFloat64ArrayJSON(vals)
						} else {
							vals := extractInt64Data(colMap)
							for j := 0; j < added; j++ {
								vals = append(vals, 0)
							}
							repJSON = formatInt64ArrayJSON(vals)
						}
						p := jsav.ExpandBlockPath(ent, curBlk, prefix+"."+k+".$data")
						curBlk, _, _, err = jsav.EditJSONPath(curBlk, p, repJSON, false)
					}
				}
				if err != nil {
					return fmt.Errorf("insert bank row inv[%d] col %s: %w", invIdx, k, err)
				}
			}
			// Register every newly inserted row in $0xabb1e011 as (row << 4) | 1
			if idxNode, hasIdx := cm["$0xabb1e011"]; hasIdx {
				oldIdx := extractInt64Data(idxNode)
				newIdx := make([]int64, 0, len(oldIdx)+added)
				newIdx = append(newIdx, oldIdx...)
				for j := 0; j < added; j++ {
					newIdx = append(newIdx, (int64(oldLen+j)<<4)|1)
				}
				idxPath := fmt.Sprintf("$0x789bdd41.%d.$0xabb1e011.$data", invIdx)
				if _, isArr := idxNode.([]any); isArr {
					idxPath = fmt.Sprintf("$0x789bdd41.%d.$0xabb1e011", invIdx)
				}
				p := jsav.ExpandBlockPath(ent, curBlk, idxPath)
				curBlk, _, _, err = jsav.EditJSONPath(curBlk, p, formatInt64ArrayJSON(newIdx), false)
				if err != nil {
					return fmt.Errorf("insert bank row inv[%d] $0xabb1e011: %w", invIdx, err)
				}
			}
		} else if changedQty {
			path := jsav.ExpandBlockPath(ent, curBlk, prefix+".$0xe3fead7a.$data")
			nextBlk, _, _, err := jsav.EditJSONPath(curBlk, path, formatInt64ArrayJSON(amts), false)
			if err != nil {
				return fmt.Errorf("update money array inv[%d]: %w", invIdx, err)
			}
			curBlk = nextBlk
		}
		return nil
	}

	if err := updateContainer(0, req.LuciaCash, req.Bank, req.FamilySavings, req.MaxAll, req.MakeSpendable); err != nil {
		return nil, nil, err
	}
	if err := updateContainer(1, req.JasonCash, nil, nil, req.MaxAll, false); err != nil {
		return nil, nil, err
	}

	replacements := map[uint32][]byte{}
	if string(curBlk) != string(blkBytes) {
		replacements[BlockInventory] = curBlk
	}

	// G6: Sync Stats block 0x0635cbd9 ($0x97232209) mirrors: 262 (bank), 265 (pocket), 274 (combined), 275 (savings), 266 (stash)
	if bankDelta.changed || savDelta.changed || cashDelta[0].changed || cashDelta[1].changed || stashDelta.changed {
		if statsBytes, hasStats := c.BlockBytes(BlockStats); hasStats {
			if statsBody, okS, _ := c.DecodeBlock(BlockStats); okS && statsBody != nil {
				updatedStats, statNotes, sErr := syncMoneyStats(c, statsBytes, statsBody, bankDelta, savDelta, cashDelta, stashDelta, req.MakeSpendable)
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

func decodeInventoryBlockMap(blkBytes []byte) (map[string]any, error) {
	raw, err := decodeRawJSONMap(blkBytes)
	if err != nil {
		return nil, err
	}
	for _, v := range raw {
		if outer, ok := v.(map[string]any); ok {
			if inner, okI := outer["$0xd3f59a5e"].(map[string]any); okI {
				return inner, nil
			}
		}
	}
	return nil, fmt.Errorf("inventory payload missing $0xd3f59a5e")
}

// stripExcessBankStacks implements R3: removes all extra currency_cash rows beyond the first row
// of each checking box AND removes any foreign Family Savings boxes placed under bank_checking,
// compacting $0xfc8f2620, $0xabb1e011, $0xd558e4da, and renumbering $0xc5730137 across all 5 tables
// (Save Garage engine/money.py:773-882).
func stripExcessBankStacks(ent jsav.BlockEntry, blkBytes []byte, inv map[string]any) ([]byte, int, error) {
	containers, _ := inv["$0x789bdd41"].([]any)
	if len(containers) == 0 {
		return blkBytes, 0, nil
	}
	inv0, ok := containers[0].(map[string]any)
	if !ok {
		return blkBytes, 0, nil
	}
	sub, ok := inv0["$0xfc8f2620"].(map[string]any)
	if !ok {
		return blkBytes, 0, nil
	}
	reg := extractInt64Data(inv0["$0xd558e4da"])
	uids := extractInt64Data(sub["$0xb4bfeab1"])
	parents := extractInt64Data(sub["$0xc5730137"])
	items := extractUint32Data(sub["$0xbe8e255c"])
	n := min3(len(uids), len(parents), len(items))
	if n == 0 || len(reg) == 0 {
		return blkBytes, 0, nil
	}

	// Find bank_checking GUID (if present) and all checking boxes + any foreign boxes under bank_checking
	checkingAcctUIDs := map[uint64]bool{}
	for i := 0; i < n; i++ {
		if items[i] == itemBankChecking {
			checkingAcctUIDs[uint64(uids[i])] = true
		}
	}
	ownBoxUIDs := map[uint64]bool{}
	for _, spec := range KnownCheckingBoxes {
		for i := 0; i < n; i++ {
			if items[i] == spec.BoxItem {
				ownBoxUIDs[uint64(uids[i])] = true
			}
		}
	}

	delSet := map[int]bool{}
	deletedUIDs := map[uint64]bool{}

	// 1. Mark all extra money rows after the first row under each checking box
	seenFirst := map[uint64]bool{}
	for i := 0; i < n; i++ {
		if items[i] != ItemMoneyCat {
			continue
		}
		p := parents[i]
		if p < 0 || int(p) >= len(reg) {
			continue
		}
		pUID := uint64(reg[p])
		if !ownBoxUIDs[pUID] {
			continue
		}
		if !seenFirst[pUID] {
			seenFirst[pUID] = true
			continue
		}
		delSet[i] = true
		deletedUIDs[uint64(uids[i])] = true
	}

	// 2. Mark any foreign Family Savings boxes placed under bank_checking and their money children
	foreignBoxUIDs := map[uint64]bool{}
	if len(checkingAcctUIDs) > 0 {
		for i := 0; i < n; i++ {
			if !ForeignBankBoxHashes[items[i]] {
				continue
			}
			p := parents[i]
			if p >= 0 && int(p) < len(reg) && checkingAcctUIDs[uint64(reg[p])] {
				delSet[i] = true
				deletedUIDs[uint64(uids[i])] = true
				foreignBoxUIDs[uint64(uids[i])] = true
			}
		}
		if len(foreignBoxUIDs) > 0 {
			for i := 0; i < n; i++ {
				p := parents[i]
				if p >= 0 && int(p) < len(reg) && foreignBoxUIDs[uint64(reg[p])] {
					delSet[i] = true
					deletedUIDs[uint64(uids[i])] = true
				}
			}
		}
	}

	if len(delSet) == 0 {
		return blkBytes, 0, nil
	}

	cur := blkBytes
	rowCount := len(uids)
	keys := make([]string, 0, len(sub))
	for k := range sub {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var err error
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
				return nil, 0, mErr
			}
			p := jsav.ExpandBlockPath(ent, cur, fmt.Sprintf("$0x789bdd41.0.$0xfc8f2620.%s", k))
			cur, _, _, err = jsav.EditJSONPath(cur, p, string(enc), false)
			if err != nil {
				return nil, 0, err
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
		p := jsav.ExpandBlockPath(ent, cur, fmt.Sprintf("$0x789bdd41.0.$0xfc8f2620.%s.$data", k))
		cur, _, _, err = jsav.EditJSONPath(cur, p, repJSON, false)
		if err != nil {
			return nil, 0, err
		}
	}

	// Compact $0xabb1e011 for table 1 ($0xfc8f2620)
	if idxNode, hasIdx := inv0["$0xabb1e011"]; hasIdx {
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
		idxPath := "$0x789bdd41.0.$0xabb1e011.$data"
		if _, isArr := idxNode.([]any); isArr {
			idxPath = "$0x789bdd41.0.$0xabb1e011"
		}
		p := jsav.ExpandBlockPath(ent, cur, idxPath)
		cur, _, _, err = jsav.EditJSONPath(cur, p, formatInt64ArrayJSON(newIdx), false)
		if err != nil {
			return nil, 0, err
		}
	}

	// Compact $0xd558e4da and renumber $0xc5730137 across all 5 tables
	if regNode, hasReg := inv0["$0xd558e4da"]; hasReg && len(reg) > 0 {
		keptRefs := make(map[int64]bool)
		for ti, tkey := range inventoryTableKeys {
			tNum := ti + 1
			tsub, ok := inv0[tkey].(map[string]any)
			if !ok {
				continue
			}
			for row, p := range extractInt64Data(tsub["$0xc5730137"]) {
				if tNum == 1 && delSet[row] {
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
			regPath := "$0x789bdd41.0.$0xd558e4da.$data"
			if _, isArr := regNode.([]any); isArr {
				regPath = "$0x789bdd41.0.$0xd558e4da"
			}
			p := jsav.ExpandBlockPath(ent, cur, regPath)
			cur, _, _, err = jsav.EditJSONPath(cur, p, formatInt64ArrayJSON(newReg), false)
			if err != nil {
				return nil, 0, err
			}
			for ti, tkey := range inventoryTableKeys {
				tNum := ti + 1
				tsub, ok := inv0[tkey].(map[string]any)
				if !ok {
					continue
				}
				pNode, hasP := tsub["$0xc5730137"]
				if !hasP {
					continue
				}
				pidxs := extractInt64Data(pNode)
				remapped := make([]int64, 0, len(pidxs))
				tableChanged := false
				for row, oldP := range pidxs {
					if tNum == 1 && delSet[row] {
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
					pPath := fmt.Sprintf("$0x789bdd41.0.%s.$0xc5730137.$data", tkey)
					if _, isArr := pNode.([]any); isArr {
						pPath = fmt.Sprintf("$0x789bdd41.0.%s.$0xc5730137", tkey)
					}
					pp := jsav.ExpandBlockPath(ent, cur, pPath)
					cur, _, _, err = jsav.EditJSONPath(cur, pp, formatInt64ArrayJSON(remapped), false)
					if err != nil {
						return nil, 0, err
					}
				}
			}
		}
	}

	return cur, len(delSet), nil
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
	resetBankExact bool,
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

	// 2. Bank / Checking (shared account stored in inv 0 -> owner 1)
	if bankD.changed {
		var oldStat262 int64 = bankD.oldVal
		for _, si := range ownRows(baseChecking, 1) {
			oldStat262 = vals[si]
			next := bankD.newVal
			if !resetBankExact && vals[si] > bankD.oldVal {
				next = vals[si] - bankD.oldVal + bankD.newVal
			}
			if vals[si] != next {
				vals[si] = next
				changed = true
			}
		}
		delta := bankD.newVal - oldStat262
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
