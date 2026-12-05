package gta6

import (
	"bytes"
	"encoding/json"
	"fmt"
	"hash/crc32"
	"strings"
	"testing"

	"gta6-save-cli/internal/joaat"
	"gta6-save-cli/internal/jsav"
)

func makeSyntheticJSAV(t *testing.T, blocks map[uint32]string) []byte {
	t.Helper()
	var specs []struct {
		h      uint32
		script bool
		body   string
	}
	for h, body := range blocks {
		isScript := strings.Contains(body, `"$0x24d043f2"`)
		specs = append(specs, struct {
			h      uint32
			script bool
			body   string
		}{h: h, script: isScript, body: body})
	}
	return assembleTestJSAV(t, specs)
}

func TestU6_ParseMoneyAmount(t *testing.T) {
	cases := []struct {
		in   string
		want int64
	}{
		{"0", 0},
		{"20000", 20000},
		{"20,000", 20000},
		{"$20,000", 20000},
		{"20k", 20000},
		{"$20K", 20000},
		{"1.5m", 1500000},
		{"$1.5M", 1500000},
		{"2.5m", 2500000},
		{"1b", 1000000000},
		{"1_500_000", 1500000},
	}
	for _, tc := range cases {
		got, err := ParseMoneyAmount(tc.in)
		if err != nil {
			t.Fatalf("ParseMoneyAmount(%q) unexpected error: %v", tc.in, err)
		}
		if got != tc.want {
			t.Fatalf("ParseMoneyAmount(%q) = %d, want %d", tc.in, got, tc.want)
		}
	}
	for _, bad := range []string{"", "-100", "abc", "$", "20x", "NaN", "Inf", "1e6", "1E6", "20,0", "1,23", ",000", "1,,000", "1.2345k", "10.5", "+100", "1_000,000"} {
		if _, err := ParseMoneyAmount(bad); err == nil {
			t.Fatalf("ParseMoneyAmount(%q) expected error, got nil", bad)
		}
	}
	// Exact whole-dollar decimals should succeed
	if got, err := ParseMoneyAmount("1.234k"); err != nil || got != 1234 {
		t.Fatalf("ParseMoneyAmount(1.234k) = %d, %v; want 1234", got, err)
	}
	if got, err := ParseMoneyAmount("1.50m"); err != nil || got != 1500000 {
		t.Fatalf("ParseMoneyAmount(1.50m) = %d, %v; want 1500000", got, err)
	}
}

func TestU1_CarPerformanceUpgrades(t *testing.T) {
	// Build a minimal save with a parked Tempesta and a valid 0x7e56d644 record
	tempestaSpec, ok, err := LookupNormalSpecPoliceBuild("tempesta", "")
	if err != nil || !ok {
		t.Fatalf("LookupNormalSpecPoliceBuild tempesta: %v %v", ok, err)
	}
	blob, crc, err := buildStockVehicleBlob(tempestaSpec.SpecHash, tempestaSpec.ModelHash, 0x11223344, tempestaSpec.Parts[:5], "GTA  LAB")
	if err != nil {
		t.Fatal(err)
	}
	blobInts := make([]int64, len(blob))
	for i, b := range blob {
		blobInts[i] = int64(b)
	}
	invJSON := fmt.Sprintf(`{"$0x3f438985":{"$0xd3f59a5e":{"$0x789bdd41":[{
		"$0xd558e4da":{"$content":"int64_array","$data":[100001]},
		"$0xabb1e011":{"$content":"uint_array","$data":[1,2]},
		"$0xfc8f2620":{
			"$0xb4bfeab1":{"$content":"int64_array","$data":[100001]},
			"$0xc5730137":{"$content":"uint_array","$data":[0]},
			"$0xbe8e255c":{"$content":"uint_array","$data":[%d]},
			"$0x12ae4287":{"$content":"uint_array","$data":[%d]},
			"$0xe3fead7a":{"$content":"int_array","$data":[1]},
			"$0x63b44f39":[false]
		},
		"$0x6ebbccb1":{
			"$0xb4bfeab1":{"$content":"int64_array","$data":[100002]},
			"$0xc5730137":{"$content":"uint_array","$data":[0]},
			"$0xbe8e255c":{"$content":"uint_array","$data":[%d]},
			"$0x12ae4287":{"$content":"uint_array","$data":[%d]},
			"$0xe3fead7a":{"$content":"int_array","$data":[1]},
			"$0x63b44f39":[false],
			"$0xd65b1f97":{"$content":"int_array","$data":[%d]}
		}
	}]}}}`, joaat.Hash("garage_02"), joaat.Hash("slotid_garage"), tempestaSpec.ItemHash, joaat.Hash("slotid_vehicle_0"), 0x11223344)

	recObj, _ := json.Marshal(map[string]any{
		"$0x3f438985": map[string]any{
			"$0x7e56d644": map[string]any{
				"$0x74b31be3": []any{
					map[string]any{
						"$0x1b60404d": 0x11223344,
						"$0x68c27e33": 1,
						"$0x5405a4f4": int64(crc),
						"$0x08ccb621": map[string]any{"$content": "char_array", "$data": blobInts},
					},
				},
			},
		},
	})
	raw := makeSyntheticJSAV(t, map[uint32]string{
		BlockInventory:   invJSON,
		BlockVehPayloads: string(recObj),
	})

	// Apply Turbo, Transmission, Nitrous
	out, acts, err := UpgradeGarageVehicles(raw, "0", []string{"turbo,transmission,nitrous"})
	if err != nil {
		t.Fatalf("UpgradeGarageVehicles failed: %v", err)
	}
	if len(acts) != 1 || !strings.Contains(acts[0], "Turbo") || !strings.Contains(acts[0], "Transmission") || !strings.Contains(acts[0], "Nitrous") {
		t.Fatalf("unexpected upgrade actions: %v", acts)
	}

	// Verify all 3 child rows + all 3 record words + CRC-32
	c, err := jsav.Parse(out)
	if err != nil {
		t.Fatal(err)
	}
	inv, _, _ := c.DecodeBlock(BlockInventory)
	inv0 := inv["$0x789bdd41"].([]any)[0].(map[string]any)
	mainSub := inv0["$0xfc8f2620"].(map[string]any)
	mItems := extractUint32Data(mainSub["$0xbe8e255c"])
	if len(mItems) != 4 {
		t.Fatalf("expected 4 main rows (1 orig + 3 upgrades), got %d", len(mItems))
	}
	pBody, _, _ := c.DecodeBlock(BlockVehPayloads)
	rec := pBody["$0x74b31be3"].([]any)[0].(map[string]any)
	bInts := extractInt64Data(rec["$0x08ccb621"])
	newBlob := make([]byte, len(bInts))
	for i, b := range bInts {
		newBlob[i] = byte(b & 0xff)
	}
	gotCRC, _ := asUint32(rec["$0x5405a4f4"])
	if crc32.ChecksumIEEE(newBlob) != gotCRC {
		t.Fatalf("upgraded vehicle record CRC mismatch")
	}
	words, _, err := parseVehicleRecordWords(newBlob)
	if err != nil {
		t.Fatal(err)
	}
	wSet := make(map[uint32]bool)
	for _, w := range words {
		wSet[w] = true
	}
	for _, k := range GarageUpgradeOrder {
		if !wSet[GarageUpgradeSpecs[k].RecordWord] {
			t.Fatalf("missing upgrade word for %s", k)
		}
	}

	// Idempotency: running again makes zero byte changes
	out2, _, err := UpgradeGarageVehicles(out, "0", []string{"turbo,transmission,nitrous"})
	if err != nil {
		t.Fatalf("idempotent upgrade failed: %v", err)
	}
	if !bytes.Equal(out, out2) {
		t.Fatalf("expected idempotent upgrade to produce identical bytes")
	}
}

func TestU5_GiveProperties(t *testing.T) {
	mitchelID := uint32(0x3ce76600) // Mitchel Auto Center (sold garage, unlock 0x6df5d2cf state=15)
	invJSON := fmt.Sprintf(`{"$0x3f438985":{"$0xd3f59a5e":{"$0x789bdd41":[{
		"$0xd558e4da":{"$content":"int64_array","$data":[100001]},
		"$0xabb1e011":{"$content":"uint_array","$data":[1]},
		"$0xfc8f2620":{
			"$0xb4bfeab1":{"$content":"int64_array","$data":[100001]},
			"$0xc5730137":{"$content":"uint_array","$data":[0]},
			"$0xbe8e255c":{"$content":"uint_array","$data":[%d]},
			"$0x12ae4287":{"$content":"uint_array","$data":[0]},
			"$0xe3fead7a":{"$content":"int_array","$data":[1]},
			"$0x63b44f39":[false]
		}
	}]}}}`, itemPropertyStorage)

	unlockJSON := fmt.Sprintf(`{"$0x3f438985":{"$0x6df5d2cf":{
		"$0xc17a88eb":{"$content":"uint_array","$data":[%d]},
		"$0xd681b464":{"$content":"uint_array","$data":[0]}
	}}}`, mitchelID)

	statsJSON := fmt.Sprintf(`{"$0x3f438985":{"$0x0635cbd9":{
		"$0x50983a95":{"$content":"uint_array","$data":[%d]},
		"$0x592f1d24":{"$content":"uint_array","$data":[0]},
		"$0xe93457ea":{"$content":"uint_array","$data":[%d]},
		"$0x085ee24c":{
			"$0x92f37a48":{"$content":"uint_array","$data":[0]},
			"$0x4d20ff5b":{"$content":"uint_array","$data":[0]},
			"$0x46be9d78":{"$content":"uint_array","$data":[0]},
			"$0x450ce2f0":{"$content":"int_array","$data":[1]}
		}
	}}}`, joaat.Hash("propertiesowned"), joaat.Hash("story000"))

	ledgerJSON := fmt.Sprintf(`{"$0x24d043f2":{"$0x6296c122":{"$0x45a134ec":{
		"$0x92a8e532":[],
		"$0x1e1e8a08":[{"$0x9d8e7980":5,"$0x6d0bd92f":%d,"$0xa662d8be":500,"$0x818f6f6d":50000}],
		"$0xf4a14422":[]
	}}}}`, uint64(ledgerOwnerLucia))

	raw := makeSyntheticJSAV(t, map[uint32]string{
		BlockInventory:   invJSON,
		BlockUnlockList0: unlockJSON,
		BlockStats:       statsJSON,
		BlockLedger:      ledgerJSON,
	})

	// Experimental safehouse refused without allowExperimental
	if _, _, err := GiveProperties(raw, "Jason's safehouse", false); err == nil {
		t.Fatalf("expected experimental safehouse to be refused without allowExperimental")
	}

	// Give Mitchel Auto Center
	out, acts, err := GiveProperties(raw, "Mitchel Auto Center", false)
	if err != nil {
		t.Fatalf("GiveProperties failed: %v", err)
	}
	if len(acts) < 3 {
		t.Fatalf("expected property + unlock + stat + ledger actions, got %v", acts)
	}

	c, _ := jsav.Parse(out)
	st, _ := newStatsEditor(c)
	if v, _ := st.getInt("propertiesowned", uint32(0), nil); v != 2 {
		t.Fatalf("expected propertiesowned=2, got %d", v)
	}
	ul, _, _ := c.DecodeBlock(BlockUnlockList0)
	if states := extractInt64Data(ul["$0xd681b464"]); len(states) != 1 || states[0] != 15 {
		t.Fatalf("expected unlock state 15, got %v", states)
	}
	led, _, _ := c.DecodeBlock(BlockLedger)
	chk := led["$0x45a134ec"].(map[string]any)["$0x1e1e8a08"].([]any)
	if len(chk) != 2 {
		t.Fatalf("expected 2 checking ledger entries, got %d", len(chk))
	}
	lastE := chk[1].(map[string]any)
	if eid, _ := asInt64(lastE["$0x9d8e7980"]); eid != 6 {
		t.Fatalf("expected new ledger entry ID 6, got %d", eid)
	}
	if bal, _ := asInt64(lastE["$0x818f6f6d"]); bal != 50000 {
		t.Fatalf("expected balance 50000, got %d", bal)
	}

	// Idempotent second call
	out2, _, err := GiveProperties(out, "Mitchel Auto Center", false)
	if err != nil || !bytes.Equal(out, out2) {
		t.Fatalf("expected idempotent GiveProperties no-op")
	}
}

func TestU7_SkillsLevelsAndJasonStrengthCapAndRepair(t *testing.T) {
	// Synthetic save with 0x22a87829 (37 attrs), 0x46f14889 (physique), 0x0635cbd9 (levels stats)
	attrs37 := make([]int64, 37)
	for i := range attrs37 {
		attrs37[i] = 50
	}
	attrsJSON := formatInt64ArrayJSON(attrs37)
	playerJSON := fmt.Sprintf(`{"$0x3f438985":{"$0x22a87829":{"$0xdad204f6":[
		{"$0xacec22be":{"$data":"0x%08x"},"$0x749dbb9e":{"$content":"int_array","$data":%s},"$0x177caa16":-25.000000},
		{"$0xacec22be":{"$data":"0x%08x"},"$0x749dbb9e":{"$content":"int_array","$data":%s},"$0x177caa16":-25.000000}
	]}}}`, joaat.Hash("lucia"), attrsJSON, joaat.Hash("jason"), attrsJSON)

	physJSON := `{"$0x24d043f2":{"$0x46f14889":{"$0x45a134ec":{
		"$0x149f1b42":{"$0x2c4379f2":1,"$0x6d5fdcac":10,"$0x98a91935":4,"$0x381bd0ae":1,"$0xbbacaf36":20,"$0xd3de8c6b":1,"$0x168792d9":30},
		"$0x6e3c5198":{"$0x2c4379f2":4,"$0x6d5fdcac":5,"$0x98a91935":16,"$0x381bd0ae":1,"$0xbbacaf36":15,"$0xd3de8c6b":1,"$0x168792d9":25}
	}}}}`

	statsJSON := fmt.Sprintf(`{"$0x3f438985":{"$0x0635cbd9":{
		"$0x50983a95":{"$content":"uint_array","$data":[%d,%d,%d]},
		"$0x592f1d24":{"$content":"uint_array","$data":[%d,%d,%d]},
		"$0xe93457ea":{"$content":"uint_array","$data":[%d,%d,%d]},
		"$0x085ee24c":{
			"$0x92f37a48":{"$content":"uint_array","$data":[0,0,0,0,0,0,1,1,2,2]},
			"$0x4d20ff5b":{"$content":"uint_array","$data":[0,1,2,0,1,2,1,2,1,2]},
			"$0x46be9d78":{"$content":"uint_array","$data":[1,1,1,2,2,2,1,1,1,1]},
			"$0x450ce2f0":{"$content":"int_array","$data":[1,1,1,4,1,1,2,1,1,0]}
		}
	}}}`,
		joaat.Hash("currentlevel"), joaat.Hash("numlevelups"), joaat.Hash("numleveldowns"),
		joaat.Hash("muscle"), joaat.Hash("cardio"), joaat.Hash("focus"),
		joaat.Hash("story000"), joaat.Hash("charlucia"), joaat.Hash("charjason"),
	)

	raw := makeSyntheticJSAV(t, map[uint32]string{
		BlockPlayer:       playerJSON,
		BlockCharPhysique: physJSON,
		BlockStats:        statsJSON,
	})

	// 1. Save Doctor detects Jason strength > 3!
	doc, err := RunDoctor(raw)
	if err != nil {
		t.Fatal(err)
	}
	foundStuck := false
	for _, iss := range doc.Issues {
		if iss.ID == "jason_strength_over_3" && iss.Repairable == "jason-strength" {
			foundStuck = true
		}
	}
	if !foundStuck {
		t.Fatalf("expected Save Doctor to detect jason_strength_over_3, got %+v", doc.Issues)
	}

	// 2. Repair jason-strength restores Jason to level 3, points 0, progress 12
	repaired, acts, err := Repair(raw, []string{"jason-strength"})
	if err != nil {
		t.Fatalf("Repair jason-strength failed: %v", err)
	}
	if len(acts) == 0 {
		t.Fatalf("expected repair action for jason-strength")
	}
	doc2, _ := RunDoctor(repaired)
	for _, iss := range doc2.Issues {
		if iss.ID == "jason_strength_over_3" {
			t.Fatalf("jason_strength_over_3 still reported after repair")
		}
	}

	// 3. Refusing explicit Jason strength 4
	four := 4
	if _, _, err := EditCharacterLevels(repaired, CharacterLevelsEdit{Character: "jason", Strength: &four}); err == nil {
		t.Fatalf("expected explicit Jason strength 4 to be refused")
	}

	// 4. --levels-max sets Lucia=4/3/3, Jason=3/3/3
	maxed, _, err := EditCharacterLevels(repaired, CharacterLevelsEdit{MaxAll: true})
	if err != nil {
		t.Fatalf("EditCharacterLevels MaxAll failed: %v", err)
	}
	c, _ := jsav.Parse(maxed)
	pb, _, _ := c.DecodeBlock(BlockCharPhysique)
	wrap := pb[physiqueWrapKey].(map[string]any)
	lu := wrap[physiqueLuciaKey].(map[string]any)
	ja := wrap[physiqueJasonKey].(map[string]any)
	if v, _ := asInt64(lu[physiqueMuscleLevel]); v != 4 {
		t.Fatalf("expected Lucia strength 4, got %d", v)
	}
	if v, _ := asInt64(lu[physiqueMuscleProgress]); v != 16 {
		t.Fatalf("expected Lucia strength progress 16, got %d", v)
	}
	if v, _ := asInt64(ja[physiqueMuscleLevel]); v != 3 {
		t.Fatalf("expected Jason strength capped at 3, got %d", v)
	}
	if v, _ := asInt64(ja[physiqueMuscleProgress]); v != 12 {
		t.Fatalf("expected Jason strength progress 12, got %d", v)
	}

	// 5. Special meter (100) + Skills (99) raise-only
	meter, skill := 100, 99
	pOut, pActs, err := EditPlayer(maxed, PlayerEdit{SpecialMeter: &meter, Skills: &skill})
	if err != nil {
		t.Fatalf("EditPlayer meter/skills failed: %v", err)
	}
	if len(pActs) != 4 {
		t.Fatalf("expected 4 actions (meter+skills x 2 chars), got %v", pActs)
	}
	// Lower values must be ignored (raise-only)
	low := 40
	pOut2, _, err := EditPlayer(pOut, PlayerEdit{SpecialMeter: &low, Skills: &low})
	if err != nil || !bytes.Equal(pOut, pOut2) {
		t.Fatalf("expected raise-only meter/skills to leave higher values untouched")
	}
}

func TestU3_RealRacesFull(t *testing.T) {
	// Build stats block with all 41 races + 6 groups + uniqueraceswon + totalprogressmade
	baseNames := []string{
		"raceswon", "racesplayed", "uniqueraceswon", "uniqueracesplayed",
		"racescompleted", "firstplacereached", "totalprogressmade",
	}
	baseArr := make([]uint32, len(baseNames))
	for i, n := range baseNames {
		baseArr[i] = joaat.Hash(n)
	}
	qualArr := []uint32{0, joaat.Hash("uniqueraceswon")}
	qualIdx := map[uint32]int{0: 0, joaat.Hash("uniqueraceswon"): 1}
	addQual := func(h uint32) int {
		if idx, ok := qualIdx[h]; ok {
			return idx
		}
		idx := len(qualArr)
		qualArr = append(qualArr, h)
		qualIdx[h] = idx
		return idx
	}
	var bI, qI, oI, vI []int64
	addIntRow := func(bi, qi int) {
		bI = append(bI, int64(bi))
		qI = append(qI, int64(qi))
		oI = append(oI, 0)
		vI = append(vI, 0)
	}
	for _, r := range allRaceHashes {
		qi := addQual(r)
		addIntRow(0, qi) // raceswon
		addIntRow(1, qi) // racesplayed
	}
	for _, g := range allRaceGroups {
		qi := addQual(joaat.Hash(g.Key))
		for bi := 0; bi <= 5; bi++ {
			addIntRow(bi, qi)
		}
	}
	addIntRow(2, 0) // uniqueraceswon/story000

	statsJSON := fmt.Sprintf(`{"$0x3f438985":{"$0x0635cbd9":{
		"$0x50983a95":{"$content":"uint_array","$data":%s},
		"$0x592f1d24":{"$content":"uint_array","$data":%s},
		"$0xe93457ea":{"$content":"uint_array","$data":[%d]},
		"$0x085ee24c":{
			"$0x92f37a48":{"$content":"uint_array","$data":%s},
			"$0x4d20ff5b":{"$content":"uint_array","$data":%s},
			"$0x46be9d78":{"$content":"uint_array","$data":%s},
			"$0x450ce2f0":{"$content":"int_array","$data":%s}
		},
		"$0x0d49085d":{
			"$0x92f37a48":{"$content":"uint_array","$data":[6,6]},
			"$0x4d20ff5b":{"$content":"uint_array","$data":[0,1]},
			"$0x46be9d78":{"$content":"uint_array","$data":[0,0]},
			"$0x450ce2f0":{"$content":"float_array","$data":[0.000000,0.000000]}
		}
	}}}`,
		formatUint32ArrayJSON(baseArr), formatUint32ArrayJSON(qualArr), joaat.Hash("story000"),
		formatInt64ArrayJSON(bI), formatInt64ArrayJSON(qI), formatInt64ArrayJSON(oI), formatInt64ArrayJSON(vI),
	)

	poolsJSON := `{"$0x3f438985":{"$0xba7a26ca":{"$0x86ed7191":[
		{"$key":"0x84f50707","$0xee18971a":[]},
		{"$key":"0x9ec1083f","$0xee18971a":[]}
	]}}}`
	unlockHashes := make([]uint32, len(raceSeriesUnlockNames))
	unlockStates := make([]int64, len(raceSeriesUnlockNames))
	for i, n := range raceSeriesUnlockNames {
		unlockHashes[i] = joaat.Hash(n)
	}
	unlockJSON := fmt.Sprintf(`{"$0x3f438985":{"$0x6df5d2cf":{
		"$0xc17a88eb":{"$content":"uint_array","$data":%s},
		"$0xd681b464":{"$content":"uint_array","$data":%s}
	}}}`, formatUint32ArrayJSON(unlockHashes), formatInt64ArrayJSON(unlockStates))

	raw := makeSyntheticJSAV(t, map[uint32]string{
		BlockStats:        statsJSON,
		BlockContentPools: poolsJSON,
		BlockUnlockList0:  unlockJSON,
	})

	out, acts, err := EditRealCompletion(raw, RealCompletionOptions{RacesFull: true})
	if err != nil {
		t.Fatalf("EditRealCompletion RacesFull failed: %v", err)
	}
	if len(acts) == 0 || !strings.Contains(acts[0], "+41/41") {
		t.Fatalf("unexpected races-full actions: %v", acts)
	}

	c, _ := jsav.Parse(out)
	st, _ := newStatsEditor(c)
	if cnt, _ := st.getInt("uniqueraceswon", uint32(0), nil); cnt != 41 {
		t.Fatalf("expected uniqueraceswon=41, got %d", cnt)
	}
	if pct, _ := st.getFloat("totalprogressmade", "uniqueraceswon", nil); pct < 99.9 {
		t.Fatalf("expected totalprogressmade.uniqueraceswon=100, got %f", pct)
	}
	// Verify Mud Club ContentId (2039622518256011525) was written (4 entries) alongside 10 VC ContentIds (40 entries)
	pb, _, _ := c.DecodeBlock(BlockContentPools)
	states := pb["$0x86ed7191"].([]any)
	vcArr := states[0].(map[string]any)["$0xee18971a"].([]any)
	mcArr := states[1].(map[string]any)["$0xee18971a"].([]any)
	if len(vcArr) != 40 || len(mcArr) != 4 {
		t.Fatalf("expected 40 VC entries and 4 Mud Club entries, got vc=%d mc=%d", len(vcArr), len(mcArr))
	}
	ul, _, _ := c.DecodeBlock(BlockUnlockList0)
	for i, s := range extractInt64Data(ul["$0xd681b464"]) {
		if (s & 2) == 0 {
			t.Fatalf("racing series unlock[%d] bit 2 not set", i)
		}
	}
}

func TestX1_X2_PoliceItemHashesAndChildRows(t *testing.T) {
	// X1: Police Tempesta and '19 Buffalo MUST use exact vehicleModelsByHash ItemHash values
	tempSpec, ok, err := LookupNormalSpecPoliceBuild("tempesta", "")
	if err != nil || !ok {
		t.Fatalf("LookupNormalSpecPoliceBuild(tempesta): %v %v", ok, err)
	}
	if tempSpec.ItemHash != 0x30261540 || tempSpec.ItemHash != vehicleModelsByHash[0x1044926f].ItemHash {
		t.Fatalf("X1 regression: Police Tempesta ItemHash = 0x%08x, want 0x30261540", tempSpec.ItemHash)
	}
	if len(tempSpec.ChildRows) != 27 {
		t.Fatalf("X2 regression: Police Tempesta ChildRows = %d, want 27", len(tempSpec.ChildRows))
	}

	bufSpec, ok, err := LookupNormalSpecPoliceBuild("buffalo", "Vice City")
	if err != nil || !ok {
		t.Fatalf("LookupNormalSpecPoliceBuild(buffalo): %v %v", ok, err)
	}
	if bufSpec.ItemHash != 0xa6818353 || bufSpec.ItemHash != vehicleModelsByHash[0x36f2d2cf].ItemHash {
		t.Fatalf("X1 regression: Police '19 Buffalo ItemHash = 0x%08x, want 0xa6818353", bufSpec.ItemHash)
	}

	// Verify all embedded Starocean101 car templates match vehicleModelsByHash when known
	loadEmbeddedCarTemplates()
	for _, tpl := range carTemplatesList {
		if meta, ok := vehicleModelsByHash[tpl.ModelHash]; ok && meta.ItemHash != 0 && tpl.ItemHash != meta.ItemHash {
			t.Fatalf("embedded template %s (0x%08x) ItemHash=0x%08x != vehicleModelsByHash ItemHash=0x%08x", tpl.ModelID, tpl.ModelHash, tpl.ItemHash, meta.ItemHash)
		}
	}

	// X2: Adding Police Tempesta appends all 27 child rows parented to the new vehicle GUID and passes Save Doctor cleanly
	invJSON := fmt.Sprintf(`{"$0x3f438985":{"$0xd3f59a5e":{"$0x789bdd41":[{
		"$0xd558e4da":{"$content":"int64_array","$data":[100001]},
		"$0xabb1e011":{"$content":"uint_array","$data":[1]},
		"$0xfc8f2620":{
			"$0xb4bfeab1":{"$content":"int64_array","$data":[100001]},
			"$0xc5730137":{"$content":"uint_array","$data":[0]},
			"$0xbe8e255c":{"$content":"uint_array","$data":[%d]},
			"$0x12ae4287":{"$content":"uint_array","$data":[%d]},
			"$0xe3fead7a":{"$content":"int_array","$data":[1]},
			"$0x63b44f39":[false]
		},
		"$0x6ebbccb1":{
			"$0xb4bfeab1":{"$content":"int64_array","$data":[]},
			"$0xc5730137":{"$content":"uint_array","$data":[]},
			"$0xbe8e255c":{"$content":"uint_array","$data":[]},
			"$0x12ae4287":{"$content":"uint_array","$data":[]},
			"$0xe3fead7a":{"$content":"int_array","$data":[]},
			"$0x63b44f39":[],
			"$0xd65b1f97":{"$content":"int_array","$data":[]},
			"$0x28ce0fff":{"$content":"int_array","$data":[]},
			"$0x851442d9":{"$content":"int_array","$data":[]},
			"$0x3ac987de":{"$content":"int_array","$data":[]},
			"$0xc63eb2eb":{"$content":"int_array","$data":[]},
			"$0xb3d46c50":{"$content":"int_array","$data":[]},
			"$0xa5a2cfed":{"$content":"int_array","$data":[]},
			"$0xfb1eff6a":{"$content":"int_array","$data":[]},
			"$0xb4ca9f4d":{"$content":"int_array","$data":[]},
			"$0xa0481ea1":{"$content":"int_array","$data":[]},
			"$0xcba9e511":{"$content":"int_array","$data":[]},
			"$0x6a775761":{"$content":"int_array","$data":[]}
		}
	}]}}}`, joaat.Hash("garage_02"), joaat.Hash("slotid_garage"))
	payloadJSON := `{"$0x3f438985":{"$0x7e56d644":{"$0x74b31be3":[]}}}`
	statsJSON := fmt.Sprintf(`{"$0x3f438985":{"$0x0635cbd9":{
		"$0x50983a95":{"$content":"uint_array","$data":[0]},
		"$0x592f1d24":{"$content":"uint_array","$data":[0]},
		"$0xe93457ea":{"$content":"uint_array","$data":[%d]}
	}}}`, joaat.Hash("story000"))

	raw := makeSyntheticJSAV(t, map[uint32]string{
		BlockInventory:   invJSON,
		BlockVehPayloads: payloadJSON,
		BlockStats:       statsJSON,
	})
	out, msg, err := AddStockVehicle(raw, tempSpec, false, false)
	if err != nil {
		t.Fatalf("AddStockVehicle Police Tempesta failed: %v", err)
	}
	if !strings.Contains(msg, "0x30261540") || !strings.Contains(msg, "+27 mod rows") {
		t.Fatalf("unexpected Police Tempesta msg: %s", msg)
	}
	c, err := jsav.Parse(out)
	if err != nil {
		t.Fatal(err)
	}
	inv, _, _ := c.DecodeBlock(BlockInventory)
	if issues := checkInventoryTableIntegrity(inv); len(issues) != 0 {
		t.Fatalf("inventory integrity issues after Police Tempesta add: %+v", issues)
	}
	inv0 := inv["$0x789bdd41"].([]any)[0].(map[string]any)
	mainSub := inv0["$0xfc8f2620"].(map[string]any)
	vsub := inv0["$0x6ebbccb1"].(map[string]any)
	vUID := extractInt64Data(vsub["$0xb4bfeab1"])[0]
	parentsReg := extractInt64Data(inv0["$0xd558e4da"])
	mParents := extractInt64Data(mainSub["$0xc5730137"])
	mItems := extractUint32Data(mainSub["$0xbe8e255c"])
	childCount := 0
	for i := 0; i < len(mParents) && i < len(mItems); i++ {
		if int(mParents[i]) >= 0 && int(mParents[i]) < len(parentsReg) && parentsReg[mParents[i]] == vUID {
			childCount++
		}
	}
	if childCount != 27 {
		t.Fatalf("expected 27 child rows parented to Police Tempesta UID %d, got %d", vUID, childCount)
	}
}

func TestX3_ChallengeTrackerMirroring(t *testing.T) {
	// Synthetic save with a race group stat that moves 2 -> target and an incomplete challenge tracker mirroring it
	targetGrp := allRaceGroups[0]
	bRacesWon := joaat.Hash("raceswon")
	qTarget := joaat.Hash(targetGrp.Key)
	oStory := joaat.Hash("story000")
	wantFinal := targetGrp.Size

	baseNames := []string{
		"raceswon", "racesplayed", "uniqueraceswon", "uniqueracesplayed",
		"racescompleted", "firstplacereached", "totalprogressmade",
	}
	baseArr := make([]uint32, len(baseNames))
	for i, n := range baseNames {
		baseArr[i] = joaat.Hash(n)
	}
	qualArr := []uint32{0, joaat.Hash("uniqueraceswon")}
	qualIdx := map[uint32]int{0: 0, joaat.Hash("uniqueraceswon"): 1}
	addQ := func(h uint32) int {
		if idx, ok := qualIdx[h]; ok {
			return idx
		}
		qualIdx[h] = len(qualArr)
		qualArr = append(qualArr, h)
		return qualIdx[h]
	}
	var bI, qI, oI, vI []int64
	addInt := func(bi, qi int, val int64) {
		bI = append(bI, int64(bi))
		qI = append(qI, int64(qi))
		oI = append(oI, 0)
		vI = append(vI, val)
	}
	for _, r := range allRaceHashes {
		qi := addQ(r)
		addInt(0, qi, 0)
		addInt(1, qi, 0)
	}
	for _, g := range allRaceGroups {
		qi := addQ(joaat.Hash(g.Key))
		initVal := int64(0)
		if g.Key == targetGrp.Key {
			initVal = 2
		}
		for bi := 0; bi <= 5; bi++ {
			addInt(bi, qi, initVal)
		}
	}
	addInt(2, 0, 2) // uniqueraceswon
	addInt(3, 0, 2) // uniqueracesplayed

	statsJSON := fmt.Sprintf(`{"$0x3f438985":{"$0x0635cbd9":{
		"$0x50983a95":{"$content":"uint_array","$data":%s},
		"$0x592f1d24":{"$content":"uint_array","$data":%s},
		"$0xe93457ea":{"$content":"uint_array","$data":[%d]},
		"$0x085ee24c":{
			"$0x92f37a48":{"$content":"uint_array","$data":%s},
			"$0x4d20ff5b":{"$content":"uint_array","$data":%s},
			"$0x46be9d78":{"$content":"uint_array","$data":%s},
			"$0x450ce2f0":{"$content":"int_array","$data":%s}
		},
		"$0x0d49085d":{
			"$0x92f37a48":{"$content":"uint_array","$data":[6,6]},
			"$0x4d20ff5b":{"$content":"uint_array","$data":[0,1]},
			"$0x46be9d78":{"$content":"uint_array","$data":[0,0]},
			"$0x450ce2f0":{"$content":"float_array","$data":[0.000000,0.000000]}
		}
	}}}`,
		formatUint32ArrayJSON(baseArr), formatUint32ArrayJSON(qualArr), oStory,
		formatInt64ArrayJSON(bI), formatInt64ArrayJSON(qI), formatInt64ArrayJSON(oI), formatInt64ArrayJSON(vI),
	)

	// Incomplete tracker (nested inside saveParams like real PS5 SARC0006 0x9a79a2b4) pointing to raceswon.<targetGrp>/story000 with score=2 (should move to wantFinal)
	// plus another incomplete tracker with score=1 != 2 (should be kept as 1)
	// plus a completed tracker with score=2 (should be untouched)
	chJSON := fmt.Sprintf(`{"$0x7a47cb05":{"$0x3000010d":{"$0xd0372968":1,"$0x0d01aa6b":[{
		"$0xe3232852":{"$data":"0xd6d53427"},
		"$0x272d68ad":[
			{"$0xb96168ee":{"$data":"0x9a79a2b4"},"$0x5b6d61b8":false,"$0xb7440b46":{"$0xa0f018c6":[{"$0x7f35e4f5":2,"$0x371c022c":{"$0xf489d8ba":{"$data":"0x%08x"},"$0xf50c1b43":{"$data":"0x%08x"},"$0x24d122e8":{"$data":"0x%08x"}}}]}},
			{"$0xb96168ee":{"$data":"0x11111111"},"$0x5b6d61b8":false,"$0xb7440b46":{"$0x7f35e4f5":1,"$0x371c022c":{"$0xf489d8ba":{"$data":"0x%08x"},"$0xf50c1b43":{"$data":"0x%08x"},"$0x24d122e8":{"$data":"0x%08x"}}}},
			{"$0xb96168ee":{"$data":"0x22222222"},"$0x5b6d61b8":true,"$0xb7440b46":{"$0x7f35e4f5":2,"$0x371c022c":{"$0xf489d8ba":{"$data":"0x%08x"},"$0xf50c1b43":{"$data":"0x%08x"},"$0x24d122e8":{"$data":"0x%08x"}}}}
		]
	}]}}}`,
		bRacesWon, qTarget, oStory,
		bRacesWon, qTarget, oStory,
		bRacesWon, qTarget, oStory,
	)

	poolsJSON := `{"$0x3f438985":{"$0xba7a26ca":{"$0x86ed7191":[
		{"$key":"0x84f50707","$0xee18971a":[]},
		{"$key":"0x9ec1083f","$0xee18971a":[]}
	]}}}`

	raw := makeSyntheticJSAV(t, map[uint32]string{
		BlockStats:        statsJSON,
		BlockContentPools: poolsJSON,
		BlockChallenges:   chJSON,
	})
	out, _, err := EditRealCompletion(raw, RealCompletionOptions{RacesFull: true})
	if err != nil {
		t.Fatalf("EditRealCompletion RacesFull with challenges failed: %v", err)
	}
	c, _ := jsav.Parse(out)
	chBlk, _, _ := c.DecodeBlock(BlockChallenges)
	recs := chBlk[keyChallengeSets].([]any)[0].(map[string]any)[keyChallengeList].([]any)
	s0, _ := asInt64(recs[0].(map[string]any)[keyChallengeParam].(map[string]any)[keyChallengeSub].([]any)[0].(map[string]any)[keyChallengeScore])
	s1, _ := asInt64(recs[1].(map[string]any)[keyChallengeParam].(map[string]any)[keyChallengeScore])
	s2, _ := asInt64(recs[2].(map[string]any)[keyChallengeParam].(map[string]any)[keyChallengeScore])
	if s0 != wantFinal {
		t.Fatalf("X3 regression: mirrored tracker 0x9a79a2b4 score = %d, want %d", s0, wantFinal)
	}
	if s1 != 1 {
		t.Fatalf("X3 regression: mismatched tracker 0x11111111 score = %d, want 1 (preserved)", s1)
	}
	if s2 != 2 {
		t.Fatalf("X3 regression: completed tracker 0x22222222 score = %d, want 2 (untouched)", s2)
	}
}

func TestX4_EmerusNitrousSlotAndOver40Guard(t *testing.T) {
	// Emerus nitrous slot exception must resolve to 0x493f91ad
	got := vehicleUpgradeSlotHash("emerus", GarageUpgradeSpecs["nitrous"])
	if got != 0x493f91ad {
		t.Fatalf("X4 regression: Emerus nitrous slot = 0x%08x, want 0x493f91ad", got)
	}
	// Other models still use standard slotid_vmod_<model>_base_boost
	if normal := vehicleUpgradeSlotHash("tempesta", GarageUpgradeSpecs["nitrous"]); normal != joaat.Hash("slotid_vmod_tempesta_base_boost") {
		t.Fatalf("unexpected normal nitrous slot: 0x%08x", normal)
	}

	// Over-40 garage must be refused by BOTH UpgradeGarageVehicles and GiveProperties
	nCars := 41
	vUIDs := make([]int64, nCars)
	vP := make([]int64, nCars)
	vItems := make([]uint32, nCars)
	vSlots := make([]uint32, nCars)
	vQty := make([]int64, nCars)
	vEq := make([]bool, nCars)
	vKeys := make([]int64, nCars)
	idxArr := []int64{1} // row 0 of main table
	for i := 0; i < nCars; i++ {
		vUIDs[i] = int64(200000 + i)
		vP[i] = 0
		vItems[i] = 0x30261540
		vSlots[i] = joaat.Hash("slotid_vehicle_0")
		vQty[i] = 1
		vKeys[i] = 0
		idxArr = append(idxArr, (int64(i)<<4)|2)
	}
	invJSON := fmt.Sprintf(`{"$0x3f438985":{"$0xd3f59a5e":{"$0x789bdd41":[{
		"$0xd558e4da":{"$content":"int64_array","$data":[100001]},
		"$0xabb1e011":{"$content":"uint_array","$data":%s},
		"$0xfc8f2620":{
			"$0xb4bfeab1":{"$content":"int64_array","$data":[100001]},
			"$0xc5730137":{"$content":"uint_array","$data":[0]},
			"$0xbe8e255c":{"$content":"uint_array","$data":[%d]},
			"$0x12ae4287":{"$content":"uint_array","$data":[%d]},
			"$0xe3fead7a":{"$content":"int_array","$data":[1]},
			"$0x63b44f39":[false]
		},
		"$0x6ebbccb1":{
			"$0xb4bfeab1":{"$content":"int64_array","$data":%s},
			"$0xc5730137":{"$content":"uint_array","$data":%s},
			"$0xbe8e255c":{"$content":"uint_array","$data":%s},
			"$0x12ae4287":{"$content":"uint_array","$data":%s},
			"$0xe3fead7a":{"$content":"int_array","$data":%s},
			"$0x63b44f39":%s,
			"$0xd65b1f97":{"$content":"int_array","$data":%s}
		}
	}]}}}`,
		formatInt64ArrayJSON(idxArr),
		itemPropertyStorage, joaat.Hash("slotid_property"),
		formatInt64ArrayJSON(vUIDs), formatInt64ArrayJSON(vP), formatUint32ArrayJSON(vItems),
		formatUint32ArrayJSON(vSlots), formatInt64ArrayJSON(vQty), formatBoolArrayJSON(vEq),
		formatInt64ArrayJSON(vKeys),
	)
	raw := makeSyntheticJSAV(t, map[uint32]string{
		BlockInventory:   invJSON,
		BlockVehPayloads: `{"$0x3f438985":{"$0x7e56d644":{"$0x74b31be3":[]}}}`,
	})
	if _, _, err := UpgradeGarageVehicles(raw, "0", []string{"all"}); err == nil || !strings.Contains(err.Error(), "41 vehicles") {
		t.Fatalf("X4 regression: expected >40 garage refusal in UpgradeGarageVehicles, got %v", err)
	}
	if _, _, err := GiveProperties(raw, "Mitchel Auto Center", false); err == nil || !strings.Contains(err.Error(), "41 vehicles") {
		t.Fatalf("X4 regression: expected >40 garage refusal in GiveProperties, got %v", err)
	}
}

func TestZ1_DamagedInventoryRefusedAcrossAllGarageCommands(t *testing.T) {
	// Damaged inventory: parent UID 999999 does not exist in own inventory
	damagedInv := fmt.Sprintf(`{"$0x3f438985":{"$0xd3f59a5e":{"$0x789bdd41":[{
		"$0xd558e4da":{"$content":"int64_array","$data":[999999]},
		"$0xabb1e011":{"$content":"uint_array","$data":[1]},
		"$0xfc8f2620":{
			"$0xb4bfeab1":{"$content":"int64_array","$data":[100001]},
			"$0xc5730137":{"$content":"uint_array","$data":[0]},
			"$0xbe8e255c":{"$content":"uint_array","$data":[%d]},
			"$0x12ae4287":{"$content":"uint_array","$data":[%d]},
			"$0xe3fead7a":{"$content":"int_array","$data":[1]},
			"$0x63b44f39":[false]
		},
		"$0x6ebbccb1":{
			"$0xb4bfeab1":{"$content":"int64_array","$data":[]},
			"$0xc5730137":{"$content":"uint_array","$data":[]},
			"$0xbe8e255c":{"$content":"uint_array","$data":[]},
			"$0x12ae4287":{"$content":"uint_array","$data":[]},
			"$0xe3fead7a":{"$content":"int_array","$data":[]},
			"$0x63b44f39":[],
			"$0xd65b1f97":{"$content":"int_array","$data":[]},
			"$0x28ce0fff":{"$content":"int_array","$data":[]}
		}
	}]}}}`, joaat.Hash("garage_02"), joaat.Hash("slotid_garage"))

	raw := makeSyntheticJSAV(t, map[uint32]string{
		BlockInventory:   damagedInv,
		BlockVehPayloads: `{"$0x3f438985":{"$0x7e56d644":{"$0x74b31be3":[]}}}`,
	})
	tempSpec, _, _ := LookupNormalSpecPoliceBuild("tempesta", "")
	if _, _, err := AddStockVehicle(raw, tempSpec, false, false); err == nil || !strings.Contains(err.Error(), "damaged inventory") {
		t.Fatalf("Z1 regression: AddStockVehicle must refuse damaged inventory, got %v", err)
	}
	donor := &VehicleDonor{
		ModelHash: "0x30261540",
		Name:      "Tempesta",
		RowFields: map[string]any{"$0xbe8e255c": int64(0x30261540)},
	}
	if _, _, err := ImportVehicleDonor(raw, donor, false); err == nil || !strings.Contains(err.Error(), "damaged inventory") {
		t.Fatalf("Z1 regression: ImportVehicleDonor must refuse damaged inventory, got %v", err)
	}
	if _, _, err := KeepStolenVehicles(raw, "all", true); err == nil || !strings.Contains(err.Error(), "damaged inventory") {
		t.Fatalf("Z1 regression: KeepStolenVehicles must refuse damaged inventory, got %v", err)
	}
	if _, _, err := UntagVehicles(raw, "all", true); err == nil || !strings.Contains(err.Error(), "damaged inventory") {
		t.Fatalf("Z1 regression: UntagVehicles must refuse damaged inventory, got %v", err)
	}
	if _, _, err := RemoveVehicles(raw, []int{0}); err == nil || !strings.Contains(err.Error(), "damaged inventory") {
		t.Fatalf("Z2 regression: RemoveVehicles must refuse damaged inventory, got %v", err)
	}
	if _, _, err := SetVehiclePlate(raw, 0, "GTA  LAB"); err == nil || !strings.Contains(err.Error(), "damaged inventory") {
		t.Fatalf("Z2 regression: SetVehiclePlate must refuse damaged inventory, got %v", err)
	}
}

func TestZ2_Over40AllowsNonRowAddingEdits(t *testing.T) {
	// 41-car clean inventory: row-adding edits (--upgrade-idx, --give-property, --add-car) MUST refuse,
	// while non-row-adding edits (--untag, --plate, --remove) MUST be allowed (Save Garage parity).
	tempSpec, _, _ := LookupNormalSpecPoliceBuild("tempesta", "")
	blobZero, crcZero, err := buildStockVehicleBlob(tempSpec.SpecHash, tempSpec.ModelHash, 0x11111111, tempSpec.Parts[:4], "OLD  PLT")
	if err != nil {
		t.Fatal(err)
	}
	blobZero[24] = 0
	blobZero[25] = 0
	crcZero = crc32.ChecksumIEEE(blobZero)

	toInts := func(b []byte) string {
		xs := make([]int64, len(b))
		for i, v := range b {
			xs[i] = int64(v)
		}
		return formatInt64ArrayJSON(xs)
	}

	nCars := 41
	vUIDs := make([]int64, nCars)
	vP := make([]int64, nCars)
	vItems := make([]uint32, nCars)
	vSlots := make([]uint32, nCars)
	vQty := make([]int64, nCars)
	vEq := make([]bool, nCars)
	vKeys := make([]int64, nCars)
	vBits := make([]int64, nCars)
	idxArr := []int64{1} // row 0 of main table
	for i := 0; i < nCars; i++ {
		vUIDs[i] = int64(200000 + i)
		vP[i] = 0
		vItems[i] = tempSpec.ItemHash
		vSlots[i] = joaat.Hash(fmt.Sprintf("slotid_vehicle_%d", i))
		vQty[i] = 1
		vBits[i] = 32
		if i == 0 {
			vKeys[i] = 0x11111111
			vBits[i] = 48 // editor-added tagged car
		}
		idxArr = append(idxArr, (int64(i)<<4)|2)
	}
	invJSON := fmt.Sprintf(`{"$0x3f438985":{"$0xd3f59a5e":{"$0x789bdd41":[{
		"$0xd558e4da":{"$content":"int64_array","$data":[100001]},
		"$0xabb1e011":{"$content":"uint_array","$data":%s},
		"$0xfc8f2620":{
			"$0xb4bfeab1":{"$content":"int64_array","$data":[100001]},
			"$0xc5730137":{"$content":"uint_array","$data":[0]},
			"$0xbe8e255c":{"$content":"uint_array","$data":[%d]},
			"$0x12ae4287":{"$content":"uint_array","$data":[%d]},
			"$0xe3fead7a":{"$content":"int_array","$data":[1]},
			"$0x63b44f39":[false]
		},
		"$0x6ebbccb1":{
			"$0xb4bfeab1":{"$content":"int64_array","$data":%s},
			"$0xc5730137":{"$content":"uint_array","$data":%s},
			"$0xbe8e255c":{"$content":"uint_array","$data":%s},
			"$0x12ae4287":{"$content":"uint_array","$data":%s},
			"$0xe3fead7a":{"$content":"int_array","$data":%s},
			"$0x63b44f39":%s,
			"$0xd65b1f97":{"$content":"int_array","$data":%s},
			"$0x28ce0fff":{"$content":"int_array","$data":%s}
		}
	}]}}}`,
		formatInt64ArrayJSON(idxArr),
		joaat.Hash("garage_02"), joaat.Hash("slotid_garage"),
		formatInt64ArrayJSON(vUIDs), formatInt64ArrayJSON(vP), formatUint32ArrayJSON(vItems),
		formatUint32ArrayJSON(vSlots), formatInt64ArrayJSON(vQty), formatBoolArrayJSON(vEq),
		formatInt64ArrayJSON(vKeys), formatInt64ArrayJSON(vBits),
	)
	payloadJSON := fmt.Sprintf(`{"$0x3f438985":{"$0x7e56d644":{"$0x74b31be3":[
		{"$0x1b60404d":%d,"$0x68c27e33":1,"$0x5405a4f4":%d,"$0x08ccb621":{"$content":"char_array","$data":%s}}
	]}}}`, 0x11111111, crcZero, toInts(blobZero))

	raw := makeSyntheticJSAV(t, map[uint32]string{
		BlockInventory:   invJSON,
		BlockVehPayloads: payloadJSON,
	})

	// Row-adding edits MUST still refuse >40
	if _, _, err := AddStockVehicle(raw, tempSpec, false, false); err == nil || !strings.Contains(err.Error(), "41 vehicles") {
		t.Fatalf("expected AddStockVehicle to refuse >40 cars, got %v", err)
	}
	if _, _, err := UpgradeGarageVehicles(raw, "0", []string{"all"}); err == nil || !strings.Contains(err.Error(), "41 vehicles") {
		t.Fatalf("expected UpgradeGarageVehicles to refuse >40 cars, got %v", err)
	}

	// Non-row-adding edits MUST succeed on 41-car clean save
	untagged, acts, err := UntagVehicles(raw, "all", true)
	if err != nil || len(acts) != 1 {
		t.Fatalf("Z2 regression: UntagVehicles must succeed on clean 41-car save, err=%v acts=%v", err, acts)
	}
	plated, pMsg, err := SetVehiclePlate(untagged, 0, "NEW  PLT")
	if err != nil || !strings.Contains(pMsg, "NEW  PLT") {
		t.Fatalf("Z2 regression: SetVehiclePlate must succeed on clean 41-car save, err=%v msg=%q", err, pMsg)
	}
	removed, rActs, err := RemoveVehicles(plated, []int{40})
	if err != nil || len(rActs) == 0 {
		t.Fatalf("Z2 regression: RemoveVehicles must succeed on clean 41-car save, err=%v acts=%v", err, rActs)
	}
	list, err := ListGarage(removed)
	if err != nil || len(list) != 40 {
		t.Fatalf("expected 40 vehicles after removal, got %d (err=%v)", len(list), err)
	}
}

func TestUntagVehicles_Experimental(t *testing.T) {
	// Car 0: editor-added parked car with TAG_BIT (0x30 = 0x20|0x10) and record bytes 24..25 == 0 -> eligible
	// Car 1: game-marked parked car with TAG_BIT (0x30) and nonzero record bytes 24..25 -> protected ("game")
	tempSpec, _, _ := LookupNormalSpecPoliceBuild("tempesta", "")
	blobZero, crcZero, err := buildStockVehicleBlob(tempSpec.SpecHash, tempSpec.ModelHash, 0x11111111, tempSpec.Parts[:4], "GTA  LAB")
	if err != nil {
		t.Fatal(err)
	}
	blobZero[24] = 0
	blobZero[25] = 0
	crcZero = crc32.ChecksumIEEE(blobZero)

	blobGame, crcGame, err := buildStockVehicleBlob(tempSpec.SpecHash, tempSpec.ModelHash, 0x22222222, tempSpec.Parts[:4], "GAME CAR")
	if err != nil {
		t.Fatal(err)
	}

	toInts := func(b []byte) string {
		xs := make([]int64, len(b))
		for i, v := range b {
			xs[i] = int64(v)
		}
		return formatInt64ArrayJSON(xs)
	}

	invJSON := fmt.Sprintf(`{"$0x3f438985":{"$0xd3f59a5e":{"$0x789bdd41":[{
		"$0xd558e4da":{"$content":"int64_array","$data":[100001]},
		"$0xabb1e011":{"$content":"uint_array","$data":[1,2,18]},
		"$0xfc8f2620":{
			"$0xb4bfeab1":{"$content":"int64_array","$data":[100001]},
			"$0xc5730137":{"$content":"uint_array","$data":[0]},
			"$0xbe8e255c":{"$content":"uint_array","$data":[%d]},
			"$0x12ae4287":{"$content":"uint_array","$data":[%d]},
			"$0xe3fead7a":{"$content":"int_array","$data":[1]},
			"$0x63b44f39":[false]
		},
		"$0x6ebbccb1":{
			"$0xb4bfeab1":{"$content":"int64_array","$data":[100002,100003]},
			"$0xc5730137":{"$content":"uint_array","$data":[0,0]},
			"$0xbe8e255c":{"$content":"uint_array","$data":[%d,%d]},
			"$0x12ae4287":{"$content":"uint_array","$data":[%d,%d]},
			"$0xe3fead7a":{"$content":"int_array","$data":[1,1]},
			"$0x63b44f39":[false,false],
			"$0xd65b1f97":{"$content":"int_array","$data":[%d,%d]},
			"$0x28ce0fff":{"$content":"int_array","$data":[48,48]}
		}
	}]}}}`,
		joaat.Hash("garage_02"), joaat.Hash("slotid_garage"),
		tempSpec.ItemHash, tempSpec.ItemHash,
		joaat.Hash("slotid_vehicle_0"), joaat.Hash("slotid_vehicle_1"),
		0x11111111, 0x22222222,
	)
	payloadJSON := fmt.Sprintf(`{"$0x3f438985":{"$0x7e56d644":{"$0x74b31be3":[
		{"$0x1b60404d":%d,"$0x68c27e33":1,"$0x5405a4f4":%d,"$0x08ccb621":{"$content":"char_array","$data":%s}},
		{"$0x1b60404d":%d,"$0x68c27e33":1,"$0x5405a4f4":%d,"$0x08ccb621":{"$content":"char_array","$data":%s}}
	]}}}`,
		0x11111111, crcZero, toInts(blobZero),
		0x22222222, crcGame, toInts(blobGame),
	)
	raw := makeSyntheticJSAV(t, map[uint32]string{
		BlockInventory:   invJSON,
		BlockVehPayloads: payloadJSON,
	})

	// Must require allowExperimental=true
	if _, _, err := UntagVehicles(raw, "all", false); err == nil {
		t.Fatalf("expected UntagVehicles to require --allow-experimental")
	}
	// Targeting game-marked car #1 directly must refuse
	if _, _, err := UntagVehicles(raw, "1", true); err == nil || !strings.Contains(err.Error(), "game") {
		t.Fatalf("expected refusal when untagging game-marked car #1, got %v", err)
	}
	// Untag all clears ONLY car #0 (48 -> 32) and preserves car #1 (48)
	out, acts, err := UntagVehicles(raw, "all", true)
	if err != nil {
		t.Fatalf("UntagVehicles(all) failed: %v", err)
	}
	if len(acts) != 1 || !strings.Contains(acts[0], "48 -> 32") {
		t.Fatalf("unexpected untag actions: %v", acts)
	}
	c, _ := jsav.Parse(out)
	inv, _, _ := c.DecodeBlock(BlockInventory)
	bits := extractInt64Data(inv["$0x789bdd41"].([]any)[0].(map[string]any)["$0x6ebbccb1"].(map[string]any)["$0x28ce0fff"])
	if len(bits) != 2 || bits[0] != 32 || bits[1] != 48 {
		t.Fatalf("expected VehicleBitSets [32, 48], got %v", bits)
	}
	// Idempotent second call
	out2, _, err := UntagVehicles(out, "all", true)
	if err != nil || !bytes.Equal(out, out2) {
		t.Fatalf("expected idempotent UntagVehicles no-op")
	}
}
