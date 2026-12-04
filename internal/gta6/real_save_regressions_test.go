package gta6

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"strings"
	"testing"

	"gta6-save-cli/internal/jsav"
)

// TestR1_DoctorDetectsAndRepairsUnusedAndCrossCharParents verifies R1:
//   - Unused $0xd558e4da parent GUID entries (like the 2 damaged real saves) are flagged as error "inventory_parent_unused"
//   - Parent GUID pointing to the other character's inventory is flagged as error "inventory_parent_cross_char"
//   - RepairSave(..., ["parents"]) removes unused $0xd558e4da entries and renumbers $0xc5730137 across all 5 tables cleanly
func TestR1_DoctorDetectsAndRepairsUnusedAndCrossCharParents(t *testing.T) {
	// Build a save where Lucia has an unused parent GUID (99999) in $0xd558e4da AND Jason has a parent pointing to Lucia's GUID (5001)
	raw := buildSaveGarageStyleSave(t, struct {
		emptyGarage     bool
		plainFloatStats bool
	}{})
	c, err := jsav.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	ent, err := c.ResolveBlock(fmt.Sprintf("0x%08x", BlockInventory))
	if err != nil {
		t.Fatal("missing inventory block")
	}
	blk, _ := c.BlockBytes(BlockInventory)
	// Inject unused GUID 99999 into Lucia's $0xd558e4da (at index 5, unreferenced by any row)
	pLuciaReg := jsav.ExpandBlockPath(ent, blk, "$0x789bdd41.0.$0xd558e4da.$data")
	oldReg, err := jsav.GetJSONPath(blk, pLuciaReg)
	if err != nil {
		t.Fatal(err)
	}
	newReg := strings.TrimSuffix(oldReg, "]") + ",99999]"
	blk, _, _, err = jsav.EditJSONPath(blk, pLuciaReg, newReg, false)
	if err != nil {
		t.Fatal(err)
	}
	// Inject Lucia's GUID (5001) into Jason's $0xd558e4da (index 2) and point Jason's cash row (row 1) to parent 2
	pJasonReg := jsav.ExpandBlockPath(ent, blk, "$0x789bdd41.1.$0xd558e4da.$data")
	oldJReg, err := jsav.GetJSONPath(blk, pJasonReg)
	if err != nil {
		t.Fatal(err)
	}
	blk, _, _, err = jsav.EditJSONPath(blk, pJasonReg, strings.TrimSuffix(oldJReg, "]")+",5001]", false)
	if err != nil {
		t.Fatal(err)
	}
	pJasonParents := jsav.ExpandBlockPath(ent, blk, "$0x789bdd41.1.$0xfc8f2620.$0xc5730137.$data")
	blk, _, _, err = jsav.EditJSONPath(blk, pJasonParents, "[0,2]", false)
	if err != nil {
		t.Fatal(err)
	}
	damaged, err := c.ReplaceBlocks(map[uint32][]byte{BlockInventory: blk})
	if err != nil {
		t.Fatal(err)
	}

	rep, err := RunDoctor(damaged)
	if err != nil {
		t.Fatal(err)
	}
	var sawUnused, sawCrossChar bool
	for _, iss := range rep.Issues {
		if iss.ID == "inventory_parent_unused" && iss.Severity == "error" && iss.Repairable == "parents" {
			sawUnused = true
		}
		if iss.ID == "inventory_parent_cross_char" && iss.Severity == "error" {
			sawCrossChar = true
		}
	}
	if !sawUnused {
		t.Fatalf("R1 regression: expected inventory_parent_unused error, got %+v", rep.Issues)
	}
	if !sawCrossChar {
		t.Fatalf("R1 regression: expected inventory_parent_cross_char error, got %+v", rep.Issues)
	}

	// Repair unused parent entries on a save that ONLY has unused parents
	blkOnlyUnused, _ := c.BlockBytes(BlockInventory)
	blkOnlyUnused, _, _, err = jsav.EditJSONPath(blkOnlyUnused, pLuciaReg, newReg, false)
	if err != nil {
		t.Fatal(err)
	}
	onlyUnused, err := c.ReplaceBlocks(map[uint32][]byte{BlockInventory: blkOnlyUnused})
	if err != nil {
		t.Fatal(err)
	}
	repaired, acts, err := Repair(onlyUnused, []string{"parents"})
	if err != nil {
		t.Fatalf("R1 RepairSave(parents) failed: %v", err)
	}
	if len(acts) == 0 {
		t.Fatalf("R1 expected non-empty repair actions")
	}
	repAfter, err := RunDoctor(repaired)
	if err != nil {
		t.Fatal(err)
	}
	for _, iss := range repAfter.Issues {
		if iss.ID == "inventory_parent_unused" || iss.ID == "inventory_parent_missing" || iss.ID == "inventory_parent_cross_char" {
			t.Fatalf("R1 regression: parent issue remained after parents repair: %+v", iss)
		}
	}

	// R1 (second half): Simulate 000717Z damage where an older uids repair reassigned Jason's sp_player row UID
	// while Jason's $0xd558e4da still references Lucia's shared sp_player UID (-8752488186468253649).
	blkSplitSP, _ := c.BlockBytes(BlockInventory)
	pJasonUIDs := jsav.ExpandBlockPath(ent, blkSplitSP, "$0x789bdd41.1.$0xfc8f2620.$0xb4bfeab1.$data")
	blkSplitSP, _, _, err = jsav.EditJSONPath(blkSplitSP, pJasonUIDs, "[8600000000000000029,2001]", false)
	if err != nil {
		t.Fatal(err)
	}
	// Also add an unused parent entry to Lucia so --repair all fixes BOTH in one pass (matching 000717Z)
	blkSplitSP, _, _, err = jsav.EditJSONPath(blkSplitSP, pLuciaReg, newReg, false)
	if err != nil {
		t.Fatal(err)
	}
	damaged000717Z, err := c.ReplaceBlocks(map[uint32][]byte{BlockInventory: blkSplitSP})
	if err != nil {
		t.Fatal(err)
	}
	repSplitBefore, err := RunDoctor(damaged000717Z)
	if err != nil {
		t.Fatal(err)
	}
	sawCrossRepairable := false
	for _, iss := range repSplitBefore.Issues {
		if iss.ID == "inventory_parent_cross_char" && iss.Severity == "error" && iss.Repairable == "parents" {
			sawCrossRepairable = true
		}
	}
	if !sawCrossRepairable {
		t.Fatalf("R1 second-half regression: expected repairable inventory_parent_cross_char, got %+v", repSplitBefore.Issues)
	}
	fixedAll, actsAll, err := Repair(damaged000717Z, []string{"all"})
	if err != nil {
		t.Fatalf("R1 second-half Repair(all) failed: %v", err)
	}
	if len(actsAll) == 0 {
		t.Fatalf("R1 second-half: expected repair actions from Repair(all)")
	}
	repSplitAfter, err := RunDoctor(fixedAll)
	if err != nil {
		t.Fatal(err)
	}
	for _, iss := range repSplitAfter.Issues {
		if iss.ID == "inventory_parent_unused" || iss.ID == "inventory_parent_missing" || iss.ID == "inventory_parent_cross_char" {
			t.Fatalf("R1 second-half regression: parent issue remained after --repair all: %+v", iss)
		}
	}
	// Verify Jason's sp_player row now matches Lucia's sp_player UID again
	cFixed, _ := jsav.Parse(fixedAll)
	invFixed, _, _ := cFixed.DecodeBlock(BlockInventory)
	cs := invFixed["$0x789bdd41"].([]any)
	luUID := extractInt64Data(cs[0].(map[string]any)["$0xfc8f2620"].(map[string]any)["$0xb4bfeab1"])[0]
	jaUID := extractInt64Data(cs[1].(map[string]any)["$0xfc8f2620"].(map[string]any)["$0xb4bfeab1"])[0]
	if jaUID != luUID {
		t.Fatalf("R1 second-half regression: Jason sp_player UID=%d != Lucia sp_player UID=%d", jaUID, luUID)
	}
	// Idempotency: second --repair all makes zero byte changes
	fixedAllAgain, _, err := Repair(fixedAll, []string{"all"})
	if err != nil || !bytes.Equal(fixedAll, fixedAllAgain) {
		t.Fatalf("R1 second-half regression: second Repair(all) was not idempotent (err=%v)", err)
	}
}

// buildBankTestSave builds a realistic JSAV v3 save with the 4 known checking boxes
// (15k, 85k, 400k, 1.5M) plus optional empty 1.5M box or extra checking stacks.
func buildBankTestSave(t *testing.T, emptyBigBox bool, extraStacks int) []byte {
	t.Helper()
	// Box GUIDs: 1001 (15k), 1002 (85k), 1003 (400k), 1004 (1.5M), 900 (bank_checking), 5001 (char root)
	parentReg := []int64{100, 5001, 900, 1001, 1002, 1003}
	if !emptyBigBox {
		parentReg = append(parentReg, 1004)
	}
	uids := []int64{100, 900, 1001, 1002, 1003, 1004, 2001, 2002, 2003}
	parents := []int64{0, 1, 2, 2, 2, 2, 3, 4, 5}
	items := []int64{
		int64(ItemSPPlayer),
		int64(itemBankChecking),
		int64(0x26457c8e), // 15k box
		int64(0x33894998), // 85k box
		int64(0x00fc0216), // 400k box
		int64(0xdb44180c), // 1.5M box
		int64(ItemMoneyCat),
		int64(ItemMoneyCat),
		int64(ItemMoneyCat),
	}
	slots := []int64{0, 0, 0, 0, 0, 0, int64(0x006854cf), int64(0x81cc2559), int64(0x9e5f7b71)}
	amts := []int64{1, 1, 1, 1, 1, 1, 5000, 10000, 100000}
	eq := []string{"false", "false", "false", "false", "false", "false", "false", "false", "false"}

	if !emptyBigBox {
		uids = append(uids, 2004)
		parents = append(parents, 6)
		items = append(items, int64(ItemMoneyCat))
		slots = append(slots, int64(0x33aff5cf))
		amts = append(amts, 500000)
		eq = append(eq, "false")
	}
	for i := 0; i < extraStacks; i++ {
		uids = append(uids, int64(3000+i))
		parents = append(parents, 5) // extra rows inside 400k box
		items = append(items, int64(ItemMoneyCat))
		slots = append(slots, int64(0x9e5f7b71))
		amts = append(amts, 400000)
		eq = append(eq, "false")
	}
	itemsIdx := make([]int64, 0, len(uids)+1)
	for r := range uids {
		itemsIdx = append(itemsIdx, int64((r<<4)|1))
	}
	itemsIdx = append(itemsIdx, 5) // char root row 0 in table 5

	invJSON := fmt.Sprintf(`{"$0x7a47cb05":{"$0xd3f59a5e":{"$0x789bdd41":[`+
		`{"$0xd558e4da":{"$content":"int64_array","$data":%s},"$0xabb1e011":{"$content":"int_array","$data":%s},`+
		`"$0xfc8f2620":{"$0xb4bfeab1":{"$content":"int64_array","$data":%s},"$0xc5730137":{"$content":"int_array","$data":%s},"$0xbe8e255c":{"$content":"int_array","$data":%s},"$0x12ae4287":{"$content":"int_array","$data":%s},"$0xe3fead7a":{"$content":"int64_array","$data":%s},"$0x63b44f39":[%s]},`+
		`"$0x1085013f":{"$0xb4bfeab1":{"$content":"int64_array","$data":[5001]},"$0xc5730137":{"$content":"int_array","$data":[0]},"$0xbe8e255c":{"$content":"int_array","$data":[%d]},"$0x12ae4287":{"$content":"int_array","$data":[%d]}}}`+
		`]}}}`,
		formatInt64ArrayJSON(parentReg), formatInt64ArrayJSON(itemsIdx),
		formatInt64ArrayJSON(uids), formatInt64ArrayJSON(parents), formatInt64ArrayJSON(items), formatInt64ArrayJSON(slots), formatInt64ArrayJSON(amts), strings.Join(eq, ","),
		itemCharacterRoot, slotCharacterRoot[0])

	statsJSON := `{"$0x7a47cb05":{"$0x0635cbd9":{"$0x97232209":{"$0x92f37a48":{"$content":"int_array","$data":[262,265,274]},"$0x46be9d78":{"$content":"int_array","$data":[1,1,1]},"$0x450ce2f0":{"$content":"int64_array","$data":[115000,0,115000]}}}}}`
	ledgerJSON := `{"$0x24d043f2":{"$0x6296c122":{"$0x45a134ec":{"$0x1e1e8a08":[{"$0x9d8e7980":1,"$0x6d0bd92f":3221225474,"$0xa662d8be":1000,"$0x818f6f6d":115000}]}}}}`

	blocks := []struct {
		h      uint32
		script bool
		body   string
	}{
		{BlockStats, false, statsJSON},
		{BlockInventory, false, invJSON},
		{BlockLedger, true, ledgerJSON},
	}
	return assembleTestJSAV(t, blocks)
}

func assembleTestJSAV(t *testing.T, blocks []struct {
	h      uint32
	script bool
	body   string
}) []byte {
	t.Helper()
	var codeCount, scriptCount int
	for _, b := range blocks {
		if b.script {
			scriptCount++
		} else {
			codeCount++
		}
	}
	jsonStart := (16 + len(blocks)*20 + 15) &^ 15
	var body bytes.Buffer
	type span struct{ h, off, ln uint32 }
	spans := make([]span, 0, len(blocks))
	body.WriteString("{\"CodeSaveBlocks\":[\r\n")
	first := true
	for _, b := range blocks {
		if b.script {
			continue
		}
		if !first {
			body.WriteString(",\r\n")
		}
		first = false
		off := uint32(jsonStart + body.Len())
		body.WriteString(b.body)
		spans = append(spans, span{b.h, off, uint32(len(b.body))})
	}
	body.WriteString("\r\n],\r\n\"ScriptSaveBlocks\":[\r\n")
	first = true
	for _, b := range blocks {
		if !b.script {
			continue
		}
		if !first {
			body.WriteString(",\r\n")
		}
		first = false
		off := uint32(jsonStart + body.Len())
		body.WriteString(b.body)
		spans = append(spans, span{b.h, off, uint32(len(b.body))})
	}
	body.WriteString("\r\n]\r\n}")
	bodyEnd := jsonStart + body.Len()
	pad := 2 + ((16 - ((bodyEnd + 2) % 16)) % 16)
	raw := make([]byte, bodyEnd+pad)
	copy(raw[0:4], "JSAV")
	binary.LittleEndian.PutUint32(raw[4:8], 3)
	binary.LittleEndian.PutUint32(raw[8:12], uint32(codeCount))
	binary.LittleEndian.PutUint32(raw[12:16], uint32(scriptCount))
	for i, s := range spans {
		base := 16 + i*20
		binary.LittleEndian.PutUint32(raw[base:base+4], s.h)
		binary.LittleEndian.PutUint32(raw[base+4:base+8], 1)
		binary.LittleEndian.PutUint32(raw[base+12:base+16], s.off)
		binary.LittleEndian.PutUint32(raw[base+16:base+20], s.ln)
	}
	copy(raw[jsonStart:], body.Bytes())
	return raw
}

// TestR2_MoneyMaxReaches2MAndCreatesEmptyCheckingBoxRow verifies R2:
//   - Slot 0x9e5f7b71 cap is 400,000 (not 123,844)
//   - Empty $1,500,000 checking box (0xdb44180c) gets a fresh currency_cash row created + registered in $0xd558e4da and $0xabb1e011
//   - money --max reaches exactly $2,000,000 and passes RunDoctor with 0 errors
func TestR2_MoneyMaxReaches2MAndCreatesEmptyCheckingBoxRow(t *testing.T) {
	raw := buildBankTestSave(t, true, 0)
	next, _, err := EditMoney(raw, MoneyEdit{MaxAll: true})
	if err != nil {
		t.Fatalf("R2 EditMoney(--max) failed: %v", err)
	}
	summary, err := Inspect(next, "after_r2", false)
	if err != nil {
		t.Fatal(err)
	}
	if summary.Money.Bank != 2000000 {
		t.Fatalf("R2 regression: expected Money.Bank == 2000000, got %d", summary.Money.Bank)
	}
	doc, err := RunDoctor(next)
	if err != nil {
		t.Fatal(err)
	}
	for _, iss := range doc.Issues {
		if iss.Severity == "error" {
			t.Fatalf("R2 regression: expected 0 doctor errors after creating empty checking box row, got %+v", doc.Issues)
		}
	}
}

// TestR3_BankExcessStacksWarningAndMakeSpendable verifies R3:
//   - Doctor warns ("bank_excess_stacks") when a save has >100 extra checking stacks
//   - EditMoney(MakeSpendable: true) strips all excess checking stacks, refills normal boxes to $2,000,000,
//     leaves $0xabb1e011 / $0xd558e4da valid, and clears the warning
func TestR3_BankExcessStacksWarningAndMakeSpendable(t *testing.T) {
	raw := buildBankTestSave(t, false, 120)
	docBefore, err := RunDoctor(raw)
	if err != nil {
		t.Fatal(err)
	}
	sawWarn := false
	for _, iss := range docBefore.Issues {
		if iss.ID == "bank_excess_stacks" && iss.Repairable == "make-spendable" {
			sawWarn = true
		}
	}
	if !sawWarn {
		t.Fatalf("R3 regression: expected bank_excess_stacks warning for 120 extra stacks, got %+v", docBefore.Issues)
	}

	next, _, err := EditMoney(raw, MoneyEdit{MakeSpendable: true})
	if err != nil {
		t.Fatalf("R3 EditMoney(MakeSpendable) failed: %v", err)
	}
	summary, err := Inspect(next, "after_r3", false)
	if err != nil {
		t.Fatal(err)
	}
	if summary.Money.Bank != 2000000 {
		t.Fatalf("R3 regression: expected spendable Money.Bank == 2000000, got %d", summary.Money.Bank)
	}
	docAfter, err := RunDoctor(next)
	if err != nil {
		t.Fatal(err)
	}
	for _, iss := range docAfter.Issues {
		if iss.Severity == "error" {
			t.Fatalf("R3 regression: expected 0 doctor errors after --make-spendable, got %+v", docAfter.Issues)
		}
		if iss.ID == "bank_excess_stacks" {
			t.Fatalf("R3 regression: bank_excess_stacks warning persisted after --make-spendable")
		}
	}
}

// TestR4_UnlockState15ExactSaveGarageAllowlist verifies R4:
//   - Non-allowlisted items even inside wardrobe table 4 ($0x9098d12e) are NOT unlocked
//   - Allowlisted clothing (state 0->15) and variant kits (state |= 15) ARE unlocked
func TestR4_UnlockState15ExactSaveGarageAllowlist(t *testing.T) {
	if len(saveGarageClothingHashes) != 4291 || len(saveGarageVariantKitHashes) != 130 {
		t.Fatalf("R4 regression: unexpected allowlist sizes: clothing=%d variants=%d", len(saveGarageClothingHashes), len(saveGarageVariantKitHashes))
	}
	// Put a real garment (0x0008a1ae), a real variant kit (0x0094be96), and a fake body/hair hash (0xdeadbeef) ALL in wardrobe table 4!
	blocks := []struct {
		h      uint32
		script bool
		body   string
	}{
		{BlockInventory, false, `{"$0x7a47cb05":{"$0xd3f59a5e":{"$0x789bdd41":[{"$0x9098d12e":{"$0xbe8e255c":{"$content":"int_array","$data":[565678,9748118,3735928559]}}}]}}}`},
		{BlockToolsUnlock, false, `{"$0x7a47cb05":{"$0x7f587594":{"$0xc17a88eb":{"$content":"int_array","$data":[565678,9748118,3735928559]},"$0xd681b464":{"$content":"char_array","$data":[0,2,0]}}}}`},
	}
	raw := assembleTestJSAV(t, blocks)
	next, _, err := UnlockOwnedItemsState15(raw)
	if err != nil {
		t.Fatalf("R4 UnlockOwnedItemsState15 failed: %v", err)
	}
	c, _ := jsav.Parse(next)
	ub, _, _ := c.DecodeBlock(BlockToolsUnlock)
	states := extractInt64Data(ub["$0xd681b464"])
	if len(states) != 3 || states[0] != 15 || states[1] != 15 || states[2] != 0 {
		t.Fatalf("R4 regression: expected [clothing=15, variant=15, nonAllowlistedInTable4=0], got %v", states)
	}
}

// TestR8_UnlockTrackerRemovalAndGuards verifies R8:
//   - Refuses with tracker_too_early if 0x86572177 has no 0x7915dfdf slot
//   - Skips as already unlocked if 0x5299e475 marks task 0xe3d0f7e5 complete
//   - Sets exact Save Garage 1.48 values across 0x6df5d2cf, 0x86572177, 0xc5c89169 and is idempotent
func TestR8_UnlockTrackerRemovalAndGuards(t *testing.T) {
	// 1. Too early: 0x86572177 has no 0x7915dfdf entry
	earlyBlocks := []struct {
		h      uint32
		script bool
		body   string
	}{
		{BlockUnlockList0, false, `{"$0x7a47cb05":{"$0x6df5d2cf":{"$0xc17a88eb":{"$content":"int_array","$data":[1947286528,338694612]},"$0xd681b464":{"$content":"char_array","$data":[0,0]}}}}`},
		{BlockAmbientObjective, true, `{"$0x24d043f2":{"$0x86572177":{"$0x45a134ec":{"$0xf0bdb803":[{"$0xe30a73b2":{"$data":"0x00001234"},"$0x4b621302":0}]}}}}`},
		{BlockContentPersistent, true, `{"$0x24d043f2":{"$0xc5c89169":{"$0x45a134ec":{"$0x7e28a2a9":[]}}}}`},
	}
	if _, _, err := UnlockTrackerRemoval(assembleTestJSAV(t, earlyBlocks)); err == nil || !strings.Contains(err.Error(), "tracker_too_early") {
		t.Fatalf("R8 regression: expected tracker_too_early error, got %v", err)
	}

	// 2. Already completed story mission 0xe3d0f7e5 -> clean no-op
	doneBlocks := []struct {
		h      uint32
		script bool
		body   string
	}{
		{BlockGameCompletion, true, `{"$0x24d043f2":{"$0x5299e475":{"$0x45a134ec":{"$0x7ed0c5af":[{"$0xea0ddfb4":{"$data":"0xe3d0f7e5"}}]}}}},`[:len(`{"$0x24d043f2":{"$0x5299e475":{"$0x45a134ec":{"$0x7ed0c5af":[{"$0xea0ddfb4":{"$data":"0xe3d0f7e5"}}]}}}}`)]},
		{BlockUnlockList0, false, `{"$0x7a47cb05":{"$0x6df5d2cf":{"$0xc17a88eb":{"$content":"int_array","$data":[1947286528,338694612]},"$0xd681b464":{"$content":"char_array","$data":[0,0]}}}}`},
	}
	doneRaw := assembleTestJSAV(t, doneBlocks)
	doneOut, acts, err := UnlockTrackerRemoval(doneRaw)
	if err != nil || !bytes.Equal(doneRaw, doneOut) || len(acts) == 0 {
		t.Fatalf("R8 regression: expected already-unlocked no-op, err=%v acts=%v", err, acts)
	}

	// 3. Normal save before mission -> sets 0x74113c00=15, 0x143011d4|=2, 0x7915dfdf $0x4b621302|=0x40, and sets/appends both script bools=true
	normalBlocks := []struct {
		h      uint32
		script bool
		body   string
	}{
		{BlockUnlockList0, false, `{"$0x7a47cb05":{"$0x6df5d2cf":{"$0xc17a88eb":{"$content":"int_array","$data":[1947286528,338694612]},"$0xd681b464":{"$content":"char_array","$data":[0,1]}}}}`},
		{BlockAmbientObjective, true, `{"$0x24d043f2":{"$0x86572177":{"$0x45a134ec":{"$0xf0bdb803":[{"$0xe30a73b2":{"$data":"0x7915dfdf"},"$0x4b621302":1}]}}}}`},
		{BlockContentPersistent, true, `{"$0x24d043f2":{"$0xc5c89169":{"$0x45a134ec":{"$0x7e28a2a9":[{"$0x6098a50e":{"$data":"0x1b81b212"},"$0xf4e53011":false}]}}}}`},
	}
	normRaw := assembleTestJSAV(t, normalBlocks)
	unlocked, acts, err := UnlockTrackerRemoval(normRaw)
	if err != nil {
		t.Fatalf("R8 UnlockTrackerRemoval failed: %v", err)
	}
	if len(acts) < 4 {
		t.Fatalf("R8 expected >= 4 actions, got %v", acts)
	}
	c, err := jsav.Parse(unlocked)
	if err != nil {
		t.Fatal(err)
	}
	u0, _, _ := c.DecodeBlock(BlockUnlockList0)
	st := extractInt64Data(u0["$0xd681b464"])
	if len(st) != 2 || st[0] != 15 || st[1] != 3 {
		t.Fatalf("R8 regression: expected unlock states [15, 3], got %v", st)
	}
	flBlk, _, _ := c.DecodeBlock(BlockAmbientObjective)
	arr := flBlk["$0x45a134ec"].(map[string]any)["$0xf0bdb803"].([]any)
	gotFlag, _ := asInt64(arr[0].(map[string]any)["$0x4b621302"])
	if gotFlag != 0x41 {
		t.Fatalf("R8 regression: expected 0x7915dfdf $0x4b621302 == 0x41, got 0x%x", gotFlag)
	}
	scBlk, _, _ := c.DecodeBlock(BlockContentPersistent)
	scArr := scBlk["$0x45a134ec"].(map[string]any)["$0x7e28a2a9"].([]any)
	if len(scArr) != 2 {
		t.Fatalf("R8 regression: expected 2 script bool entries, got %d", len(scArr))
	}
	for _, elem := range scArr {
		m := elem.(map[string]any)
		if b, _ := m["$0xf4e53011"].(bool); !b {
			t.Fatalf("R8 regression: script bool not true: %+v", m)
		}
	}
	// Idempotency: second run makes zero byte changes
	again, _, err := UnlockTrackerRemoval(unlocked)
	if err != nil || !bytes.Equal(unlocked, again) {
		t.Fatalf("R8 regression: second UnlockTrackerRemoval was not idempotent (err=%v)", err)
	}
}
