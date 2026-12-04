package gta6

import (
	"bytes"
	"fmt"
	"math"
	"testing"

	"gta6-save-cli/internal/joaat"
	"gta6-save-cli/internal/jsav"
)

// TestUpgrade3_CriminalProfile verifies Save Garage engine/player.py criminal profile editing:
//   - Valid range [-100.0, 0.25], formatted as float32 with 6 decimals (-0.0 -> 0.000000)
//   - Refuses out-of-range, NaN, and Inf
//   - Inspect reports both Lucia & Jason profiles
//   - Idempotent on second run
func TestUpgrade3_CriminalProfile(t *testing.T) {
	luH := joaat.Hash("lucia")
	jaH := joaat.Hash("jason")
	blocks := []struct {
		h      uint32
		script bool
		body   string
	}{
		{BlockPlayer, false, fmt.Sprintf(`{"$0x7a47cb05":{"$0x22a87829":{"$0xab1347a3":75,"$0x650b110b":3,"$0x5a51aa09":false,"$0xdad204f6":[{"$0xacec22be":{"$data":"0x%08x"},"$0x177caa16":-25.000000},{"$0xacec22be":{"$data":"0x%08x"},"$0x177caa16":-45.500000}]}}}`, luH, jaH)},
	}
	raw := assembleTestJSAV(t, blocks)

	// Inspect reads both profiles
	sumBefore, err := Inspect(raw, "before", false)
	if err != nil {
		t.Fatal(err)
	}
	if sumBefore.CriminalProfile == nil || sumBefore.CriminalProfile.Lucia == nil || sumBefore.CriminalProfile.Jason == nil {
		t.Fatalf("expected Inspect to populate CriminalProfile, got %+v", sumBefore.CriminalProfile)
	}
	if *sumBefore.CriminalProfile.Lucia != -25.0 || *sumBefore.CriminalProfile.Jason != -45.5 {
		t.Fatalf("unexpected profiles: lu=%v ja=%v", *sumBefore.CriminalProfile.Lucia, *sumBefore.CriminalProfile.Jason)
	}

	// Reject out-of-range / NaN / Inf
	for _, bad := range []float64{-100.01, 10.01, 100.0, math.NaN(), math.Inf(1), math.Inf(-1)} {
		v := bad
		if _, _, err := EditPlayer(raw, PlayerEdit{LuciaProfile: &v}); err == nil {
			t.Fatalf("expected out-of-range/non-finite profile %v to be refused", bad)
		}
	}

	// Edit Lucia to 0.25 and Jason to -0.0 (must normalize to 0.000000)
	luNew, jaNew := 0.25, math.Copysign(0, -1)
	next, acts, err := EditPlayer(raw, PlayerEdit{LuciaProfile: &luNew, JasonProfile: &jaNew})
	if err != nil {
		t.Fatalf("EditPlayer criminal profile failed: %v", err)
	}
	if len(acts) != 2 {
		t.Fatalf("expected 2 actions, got %v", acts)
	}
	// Verify exact JSON tokens
	c, _ := jsav.Parse(next)
	blk, _ := c.BlockBytes(BlockPlayer)
	ent, _ := c.ResolveBlock(fmt.Sprintf("0x%08x", BlockPlayer))
	gotLu, _ := jsav.GetJSONPath(blk, jsav.ExpandBlockPath(ent, blk, "$0xdad204f6.0.$0x177caa16"))
	gotJa, _ := jsav.GetJSONPath(blk, jsav.ExpandBlockPath(ent, blk, "$0xdad204f6.1.$0x177caa16"))
	if gotLu != "0.250000" || gotJa != "0.000000" {
		t.Fatalf("expected exact tokens 0.250000 & 0.000000, got lu=%q ja=%q", gotLu, gotJa)
	}

	// Idempotency: second run makes zero byte changes
	again, acts2, err := EditPlayer(next, PlayerEdit{LuciaProfile: &luNew, JasonProfile: &jaNew})
	if err != nil || !bytes.Equal(next, again) || len(acts2) != 0 {
		t.Fatalf("expected idempotent 2nd run, err=%v acts=%v", err, acts2)
	}
}

// TestUpgrade2_BigVehicles verifies all three PS5-confirmed Save Garage big vehicles
// (Rhino Tank, Brigade, '20 Marshall): lookup, real garage_03 spot placement,
// char_array + unsigned record fields in 0x7e56d644, and Doctor zero-error pass.
func TestUpgrade2_BigVehicles(t *testing.T) {
	if len(BuiltinBigVehicles) != 3 {
		t.Fatalf("expected 3 BuiltinBigVehicles, got %d", len(BuiltinBigVehicles))
	}
	for _, q := range []string{"rhino", "Rhino Tank", "0x2ea68690", "brigade", "0x5a9ec131", "marshall", "'20 Marshall", "0x49863e9c"} {
		spec, ok := LookupBigVehicle(q)
		if !ok || !spec.PS5Sure || len(spec.Parts) == 0 || spec.SpecHash == 0 || spec.ItemHash == 0 {
			t.Fatalf("LookupBigVehicle(%q) invalid: ok=%v spec=%+v", q, ok, spec)
		}
	}

	g3 := joaat.Hash("garage_03")
	slotGarage := joaat.Hash("slotid_garage")
	propHash := uint32(0x3a65e599)
	invBody := fmt.Sprintf(`{"$0x7a47cb05":{"$0xd3f59a5e":{"$0x789bdd41":[{"$0x3e226822":3221225474,"$0xd558e4da":{"$content":"int64_array","$data":[100,101,102]},"$0xabb1e011":{"$content":"int_array","$data":[1,17,33]},"$0xfc8f2620":{"$0xb4bfeab1":{"$content":"int64_array","$data":[100,101,102]},"$0xc5730137":{"$content":"int_array","$data":[0,0,1]},"$0xbe8e255c":{"$content":"int_array","$data":[1,%d,%d]},"$0x12ae4287":{"$content":"int_array","$data":[0,0,%d]},"$0xe3fead7a":{"$content":"int64_array","$data":[1,1,1]},"$0x63b44f39":[false,false,false]},"$0x6ebbccb1":{"$0xb4bfeab1":{"$content":"int64_array","$data":[]},"$0xc5730137":{"$content":"int_array","$data":[]},"$0xbe8e255c":{"$content":"int_array","$data":[]},"$0x12ae4287":{"$content":"int_array","$data":[]},"$0xe3fead7a":{"$content":"int64_array","$data":[]},"$0x63b44f39":[],"$0x3ac987de":{"$content":"int_array","$data":[]},"$0xc63eb2eb":{"$content":"int_array","$data":[]},"$0x851442d9":{"$content":"int_array","$data":[]},"$0xb3d46c50":{"$content":"int_array","$data":[]},"$0xa5a2cfed":{"$content":"int_array","$data":[]},"$0xd65b1f97":{"$content":"int_array","$data":[]},"$0x28ce0fff":{"$content":"int_array","$data":[]},"$0xfb1eff6a":{"$content":"int_array","$data":[]},"$0xb4ca9f4d":{"$content":"int_array","$data":[]},"$0xa0481ea1":{"$content":"int_array","$data":[]},"$0xcba9e511":{"$content":"int_array","$data":[]},"$0x953769aa":[],"$0x6a775761":{"$content":"int_array","$data":[]}}}]}}}`, propHash, g3, slotGarage)
	payBody := `{"$0x7a47cb05":{"$0x7e56d644":{"$0x74b31be3":[]}}}`
	raw := assembleTestJSAV(t, []struct {
		h      uint32
		script bool
		body   string
	}{
		{BlockInventory, false, invBody},
		{BlockVehPayloads, false, payBody},
	})

	cur := raw
	for _, spec := range BuiltinBigVehicles {
		var err error
		cur, _, err = AddStockVehicle(cur, spec, false, false)
		if err != nil {
			t.Fatalf("AddStockVehicle(%s) failed: %v", spec.Name, err)
		}
	}
	// Duplicate must be refused
	if _, _, err := AddStockVehicle(cur, BuiltinBigVehicles[0], false, false); err == nil {
		t.Fatalf("expected duplicate Rhino Tank add to be refused")
	}

	// Verify 3 vehicles + char_array payload records + Doctor clean
	vehs, err := ListGarage(cur)
	if err != nil || len(vehs) != 3 {
		t.Fatalf("expected 3 vehicles, got %d (err=%v)", len(vehs), err)
	}
	c, _ := jsav.Parse(cur)
	pBody, _, _ := c.DecodeBlock(BlockVehPayloads)
	recs, _ := pBody["$0x74b31be3"].([]any)
	if len(recs) != 3 {
		t.Fatalf("expected 3 records in 0x7e56d644, got %d", len(recs))
	}
	for i, r := range recs {
		rm := r.(map[string]any)
		bm := rm["$0x08ccb621"].(map[string]any)
		if bm["$content"] != "char_array" {
			t.Fatalf("record %d $content=%v, want char_array", i, bm["$content"])
		}
	}
	doc, err := RunDoctor(cur)
	if err != nil {
		t.Fatalf("RunDoctor failed: %v", err)
	}
	for _, iss := range doc.Issues {
		if iss.Severity == "error" && iss.ID != "missing_block" {
			t.Fatalf("unexpected Doctor error after adding all 3 big vehicles: %+v", iss)
		}
	}
}

// TestUpgrade1_RealCompletion verifies dataset invariants, pct32 exactness, and
// EditRealCompletion stunts + robberies + Hit 'n' Run VC races + collectibles + idempotency.
func TestUpgrade1_RealCompletion(t *testing.T) {
	// Dataset integrity checks against Save Garage v1.48.0
	if len(stuntJumpHashes) != 130 || len(baseJumpHashes) != 25 || len(bridgeAndKnifeHashes) != 242 {
		t.Fatalf("unexpected stunt counts: %d/%d/%d", len(stuntJumpHashes), len(baseJumpHashes), len(bridgeAndKnifeHashes))
	}
	found130 := false
	for _, h := range stuntJumpHashes {
		if h == 0x60b335d5 {
			found130 = true
		}
	}
	if !found130 {
		t.Fatalf("missing 130th stunt jump 0x60b335d5")
	}
	if len(writableRobberyLocs) != 149 || len(likelyVaultBanks) != 13 {
		t.Fatalf("unexpected robbery counts: locs=%d vaults=%d", len(writableRobberyLocs), len(likelyVaultBanks))
	}
	if len(hitNRunVCRaces) != 9 || len(hitNRunVCContentIDs) != 10 || len(hitNRunVCBestKeys) != 7 {
		t.Fatalf("unexpected VC race counts")
	}
	if len(provenMagazineHashes) != 12 || len(provenWatchHashes) != 34 || len(provenCardHashes) != 480 {
		t.Fatalf("unexpected collectible counts")
	}
	var sumW float32
	for _, lw := range checklistWeights {
		sumW += lw.Weight
	}
	if sumW != 100.0 {
		t.Fatalf("checklist weights must sum to 100, got %v", sumW)
	}
	// pct32 exact Save Garage match (featurelib.py:61)
	if got := fmt.Sprintf("%.6f", pct32(30, 50)); got != "60.000004" {
		t.Fatalf("pct32(30,50)=%s, want 60.000004", got)
	}
	if got := fmt.Sprintf("%.6f", pct32(13, 70)); got != "18.571428" {
		t.Fatalf("pct32(13,70)=%s, want 18.571428", got)
	}

	// Build a minimal multi-block JSAV fixture covering stunts, robberies, VC races, and collectibles
	hStory := joaat.Hash("story000")
	hFound := joaat.Hash("found")
	hState := joaat.Hash("completionstate")
	hTimes := joaat.Hash("numtimescompleted")
	hUniq := joaat.Hash("uniquestuntscompleted")
	hNumFound := joaat.Hash("numfound")
	hStuntsComp := joaat.Hash("stuntscompleted")
	hTP := joaat.Hash("totalprogressmade")
	hTotalStunts := joaat.Hash("totalstunts")
	hStuntJumps := joaat.Hash("stuntjumps")
	hRacesWon := joaat.Hash("raceswon")
	hRacesPlayed := joaat.Hash("racesplayed")
	hUniqRacesWon := joaat.Hash("uniqueraceswon")
	hUniqRacesPlayed := joaat.Hash("uniqueracesplayed")
	hVCGroup := joaat.Hash("vcgroup")
	hNC := joaat.Hash("numcollected")
	hColl := joaat.Hash("collectibles")
	hCards := joaat.Hash("collectiblecards")
	hMagPct := joaat.Hash("booksandmagazines")
	hStylePct := joaat.Hash("styles")
	hCardPct := joaat.Hash("soldsportscards")
	hJump130 := uint32(0x60b335d5)
	hRace0 := hitNRunVCRaces[0]
	hMag0 := provenMagazineHashes[0]
	hWatch0 := provenWatchHashes[0]
	hCard0 := provenCardHashes[0]

	statsBody := fmt.Sprintf(`{"$0x7a47cb05":{"$0x0635cbd9":{`+
		`"$0x50983a95":{"$content":"int_array","$data":[%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d]},`+
		`"$0x592f1d24":{"$content":"int_array","$data":[0,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d]},`+
		`"$0xe93457ea":{"$content":"int_array","$data":[%d]},`+
		`"$0x77096582":{"$0x92f37a48":{"$content":"int_array","$data":[0]},"$0x4d20ff5b":{"$content":"int_array","$data":[1]},"$0x46be9d78":{"$content":"int_array","$data":[0]},"$0x450ce2f0":[false]},`+
		`"$0x085ee24c":{"$0x92f37a48":{"$content":"int_array","$data":[1,2,3,3,4,5,5,7,8,9,9,10,11,11]},"$0x4d20ff5b":{"$content":"int_array","$data":[1,1,2,3,3,2,3,4,4,0,5,5,6,7]},"$0x46be9d78":{"$content":"int_array","$data":[0,0,0,0,0,0,0,0,0,0,0,0,0,0]},"$0x450ce2f0":{"$content":"int_array","$data":[0,0,0,0,0,0,0,0,0,0,0,0,0,0]}},`+
		`"$0x0d49085d":{"$0x92f37a48":{"$content":"int_array","$data":[6,6,6,6,6,6]},"$0x4d20ff5b":{"$content":"int_array","$data":[0,2,8,9,10,11]},"$0x46be9d78":{"$content":"int_array","$data":[0,0,0,0,0,0]},"$0x450ce2f0":{"$content":"float_array","$data":[0.000000,0.000000,0.000000,0.000000,0.000000,0.000000]}}`+
		`}}}`,
		hFound, hState, hTimes, hUniq, hNumFound, hStuntsComp, hTP, hRacesWon, hRacesPlayed, hUniqRacesWon, hUniqRacesPlayed, hNC,
		hJump130, hTotalStunts, hStuntJumps, hRace0, hVCGroup, hColl, hCards, hMagPct, hStylePct, hCardPct, hUniqRacesWon,
		hStory)

	discBody := fmt.Sprintf(`{"$0x7a47cb05":{"$0x940e954d":{"%s":[]}}}`, KeyDiscFlagState)
	poolsBody := `{"$0x7a47cb05":{"$0xba7a26ca":{"$0x86ed7191":[{"$key":"0x84f50707","$0xee18971a":[]}]}}}`
	spBody := `{"$0x24d043f2":{"$0xc5c89169":{"$0x45a134ec":{"$0x0924889d":[]}}}}`
	spawnBody := `{"$0x24d043f2":{"$0xec2a7ce9":{"$0x45a134ec":{"$0xdee94c27":{"$0xebeb1c7f":1796400000}}}}}`
	collBody := fmt.Sprintf(`{"$0x7a47cb05":{"$0xe4fcc5fa":{`+
		`"%s":{"%s":{"$content":"int_array","$data":[%d,%d]},"%s":{"$content":"int64_array","$data":[0,0]},"%s":{"$content":"char_array","$data":[0,0]}},`+
		`"%s":{"%s":{"$content":"int_array","$data":[%d]},"%s":{"$content":"int64_array","$data":[0]},"%s":{"$content":"char_array","$data":[0]},"%s":{"$content":"int_array","$data":[0]},"%s":{"$content":"int_array","$data":[0]}}`+
		`}}}`,
		KeyCollUnique, KeyCollKeys, hMag0, hWatch0, KeyCollTime, KeyCollFlags,
		KeyCollInfinite, KeyCollKeys, hCard0, KeyCollTime, KeyCollFlags, KeyCollCount, KeyCollTurnedIn)

	raw := assembleTestJSAV(t, []struct {
		h      uint32
		script bool
		body   string
	}{
		{BlockStats, false, statsBody},
		{BlockDiscovery, false, discBody},
		{BlockContentPools, false, poolsBody},
		{BlockScriptPersistent, true, spBody},
		{BlockInitialSpawn, true, spawnBody},
		{BlockCollectibles, false, collBody},
	})

	opts := RealCompletionOptions{Stunts: true, Robberies: true, Races: true, Collectibles: true}
	next, acts, err := EditRealCompletion(raw, opts)
	if err != nil {
		t.Fatalf("EditRealCompletion failed: %v", err)
	}
	if len(acts) < 4 {
		t.Fatalf("expected >=4 actions, got %v", acts)
	}

	// Verify Discovery appended all 149 locations, ContentPools added 28 entries (7x4), ScriptContentPersistent added 7 keys
	c, err := jsav.Parse(next)
	if err != nil {
		t.Fatal(err)
	}
	discM, _, _ := c.DecodeBlock(BlockDiscovery)
	if fs, _ := discM[KeyDiscFlagState].([]any); len(fs) != 149 {
		t.Fatalf("expected 149 FlagState entries, got %d", len(fs))
	}
	poolsM, _, _ := c.DecodeBlock(BlockContentPools)
	vcPool := poolsM["$0x86ed7191"].([]any)[0].(map[string]any)["$0xee18971a"].([]any)
	if len(vcPool) != 40 {
		t.Fatalf("expected 40 VC ContentPools entries (10 ContentIds x 4), got %d", len(vcPool))
	}
	spM, _, _ := c.DecodeBlock(BlockScriptPersistent)
	vcBest := spM["$0x45a134ec"].(map[string]any)["$0x0924889d"].([]any)
	if len(vcBest) != 7 {
		t.Fatalf("expected 7 VC ScriptContentPersistent entries, got %d", len(vcBest))
	}

	// Idempotency: running a second time must produce byte-for-byte identical output
	again, _, err := EditRealCompletion(next, opts)
	if err != nil {
		t.Fatalf("second EditRealCompletion failed: %v", err)
	}
	if !bytes.Equal(next, again) {
		t.Fatalf("expected EditRealCompletion to be idempotent on second run")
	}
}

// TestUpgrade5b_KeepStolenVehicles verifies Neon Tide v0.6.14 "Keep it" logic:
//   - Lists unlisted stolen vehicles in 0x7e56d644
//   - Strips advanced_tracker (0xbcd8a25f) and 0x41c9fac3 while preserving plate & street TLVs
//   - Converts stolen police car spec to normal civilian spec while keeping police parts
//   - Excludes boats/aircraft/bicycles and already-owned models
func TestUpgrade5b_KeepStolenVehicles(t *testing.T) {
	// Build two unlisted stolen records:
	// 1. Stolen police Tempesta (model 0x1044926f, spec joaat("tempesta_police_spec")) with tracker 0xbcd8a25f
	// 2. Stolen boat Dinghy (excluded class)
	tempMeta := vehicleModelsByHash[0x1044926f]
	polBlob, polCRC, err := buildStockVehicleBlob(tempMeta.PoliceSpec, 0x1044926f, 0x77000001, []uint32{0xb7ec0dd7, 0x11223344}, "COP  911")
	if err != nil {
		t.Fatal(err)
	}
	// Inject 0xbcd8a25f (advanced_tracker) manually into the blob so cleanStolenVehicleBlob has a real tracker to strip
	polPartsWithTracker := []uint32{0xb7ec0dd7, ItemAdvancedTracker, 0x11223344}
	// build raw blob directly with tracker
	partsLen := 4 + len(polPartsWithTracker)*4
	tot := 38 + partsLen + 20 + 12
	rawPol := make([]byte, tot)
	copy(rawPol, polBlob[:38])
	rawPol[0] = byte(tot & 0xff)
	rawPol[1] = byte((tot >> 8) & 0xff)
	rawPol[30] = byte(partsLen & 0xff)
	rawPol[38] = byte(len(polPartsWithTracker))
	for i, w := range polPartsWithTracker {
		rawPol[42+i*4] = byte(w)
		rawPol[43+i*4] = byte(w >> 8)
		rawPol[44+i*4] = byte(w >> 16)
		rawPol[45+i*4] = byte(w >> 24)
	}
	copy(rawPol[42+len(polPartsWithTracker)*4:], polBlob[len(polBlob)-32:])
	_ = polCRC

	// Boat record (Seashark / Dinghy — pick first excluded model in vehicleModelsByHash)
	var boatModel uint32
	for mh, m := range vehicleModelsByHash {
		if m.Excluded && m.Class == "Watercraft" && m.NormalSpec != 0 {
			boatModel = mh
			break
		}
	}
	boatMeta := vehicleModelsByHash[boatModel]
	boatBlob, boatCRC, err := buildStockVehicleBlob(boatMeta.NormalSpec, boatModel, 0x77000002, []uint32{0x55667788}, "SEA  001")
	if err != nil {
		t.Fatal(err)
	}

	toInts := func(b []byte) string {
		s := make([]int64, len(b))
		for i, v := range b {
			s[i] = int64(v)
		}
		return formatInt64ArrayJSON(s)
	}

	g3 := joaat.Hash("garage_03")
	slotGarage := joaat.Hash("slotid_garage")
	invBody := fmt.Sprintf(`{"$0x7a47cb05":{"$0xd3f59a5e":{"$0x789bdd41":[{"$0x3e226822":3221225474,"$0xd558e4da":{"$content":"int64_array","$data":[100,101,102]},"$0xabb1e011":{"$content":"int_array","$data":[1,17,33]},"$0xfc8f2620":{"$0xb4bfeab1":{"$content":"int64_array","$data":[100,101,102]},"$0xc5730137":{"$content":"int_array","$data":[0,0,1]},"$0xbe8e255c":{"$content":"int_array","$data":[1,979756441,%d]},"$0x12ae4287":{"$content":"int_array","$data":[0,0,%d]},"$0xe3fead7a":{"$content":"int64_array","$data":[1,1,1]},"$0x63b44f39":[false,false,false]},"$0x6ebbccb1":{"$0xb4bfeab1":{"$content":"int64_array","$data":[]},"$0xc5730137":{"$content":"int_array","$data":[]},"$0xbe8e255c":{"$content":"int_array","$data":[]},"$0x12ae4287":{"$content":"int_array","$data":[]},"$0xe3fead7a":{"$content":"int64_array","$data":[]},"$0x63b44f39":[],"$0x3ac987de":{"$content":"int_array","$data":[]},"$0xc63eb2eb":{"$content":"int_array","$data":[]},"$0x851442d9":{"$content":"int_array","$data":[]},"$0xb3d46c50":{"$content":"int_array","$data":[]},"$0xa5a2cfed":{"$content":"int_array","$data":[]},"$0xd65b1f97":{"$content":"int_array","$data":[]},"$0x28ce0fff":{"$content":"int_array","$data":[]},"$0xfb1eff6a":{"$content":"int_array","$data":[]},"$0xb4ca9f4d":{"$content":"int_array","$data":[]},"$0xa0481ea1":{"$content":"int_array","$data":[]},"$0xcba9e511":{"$content":"int_array","$data":[]},"$0x953769aa":[],"$0x6a775761":{"$content":"int_array","$data":[]}}}]}}}`, g3, slotGarage)
	payBody := fmt.Sprintf(`{"$0x7a47cb05":{"$0x7e56d644":{"$0x74b31be3":[{"$0x1b60404d":1996488705,"$0x68c27e33":1,"$0x5405a4f4":0,"$0x08ccb621":{"$content":"char_array","$data":%s}},{"$0x1b60404d":1996488706,"$0x68c27e33":1,"$0x5405a4f4":%d,"$0x08ccb621":{"$content":"char_array","$data":%s}}]}}}`, toInts(rawPol), boatCRC, toInts(boatBlob))

	raw := assembleTestJSAV(t, []struct {
		h      uint32
		script bool
		body   string
	}{
		{BlockInventory, false, invBody},
		{BlockVehPayloads, false, payBody},
	})

	list, err := ListStolenVehicles(raw)
	if err != nil || len(list) != 2 {
		t.Fatalf("expected 2 stolen vehicles, got %d (err=%v)", len(list), err)
	}
	if !list[0].IsPolice || !list[0].HasTracker || !list[0].Keepable {
		t.Fatalf("expected list[0] to be keepable police car with tracker, got %+v", list[0])
	}
	if !list[1].ExcludedClass || list[1].Keepable {
		t.Fatalf("expected list[1] boat to be excluded, got %+v", list[1])
	}

	// Refuses keeping boat explicitly without --allow-experimental
	if _, _, err := KeepStolenVehicles(raw, "0x77000002", false); err == nil {
		t.Fatalf("expected keeping stolen boat to be refused")
	}

	// Keeping "all" keeps only the Tempesta, strips tracker, converts police spec -> normal spec, keeps light bar 0xb7ec0dd7 & plate COP  911
	next, acts, err := KeepStolenVehicles(raw, "all", false)
	if err != nil || len(acts) != 1 {
		t.Fatalf("KeepStolenVehicles(all) failed: err=%v acts=%v", err, acts)
	}
	vehs, err := ListGarage(next)
	if err != nil || len(vehs) != 1 {
		t.Fatalf("expected 1 owned vehicle after Keep-it, got %d (err=%v)", len(vehs), err)
	}
	// Verify cleaned record in 0x7e56d644
	c, _ := jsav.Parse(next)
	pBody, _, _ := c.DecodeBlock(BlockVehPayloads)
	rec0 := pBody["$0x74b31be3"].([]any)[0].(map[string]any)
	bInts := extractInt64Data(rec0["$0x08ccb621"])
	blob := make([]byte, len(bInts))
	for i, v := range bInts {
		blob[i] = byte(v)
	}
	gotSpec := uint32(blob[16]) | uint32(blob[17])<<8 | uint32(blob[18])<<16 | uint32(blob[19])<<24
	if gotSpec != tempMeta.NormalSpec {
		t.Fatalf("expected police spec normalized to 0x%08x, got 0x%08x", tempMeta.NormalSpec, gotSpec)
	}
	if extractPlateFromRecord(blob) != "COP  911" {
		t.Fatalf("expected plate COP  911 preserved, got %q", extractPlateFromRecord(blob))
	}
	if wc := uint32(blob[38]) | uint32(blob[39])<<8; wc != 2 {
		t.Fatalf("expected tracker stripped (2 parts left: lightbar + 0x11223344), got %d", wc)
	}
}
