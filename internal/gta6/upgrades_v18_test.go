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
	for _, bad := range []string{"", "-100", "abc", "$", "20x", "NaN", "Inf"} {
		if _, err := ParseMoneyAmount(bad); err == nil {
			t.Fatalf("ParseMoneyAmount(%q) expected error, got nil", bad)
		}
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
		"$0xd558e4da":{"$content":"int64_array","$data":[100000]},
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
