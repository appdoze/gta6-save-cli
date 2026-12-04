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

// TestV1_RealRacesRefusesMissingVCPool verifies V1: when ContentPools or VC pool 0x84f50707
// is absent, --real-races refuses cleanly BEFORE mutating any stats.
func TestV1_RealRacesRefusesMissingVCPool(t *testing.T) {
	hStory := joaat.Hash("story000")
	hRacesWon := joaat.Hash("raceswon")
	hRace0 := hitNRunVCRaces[0]
	statsBody := fmt.Sprintf(`{"$0x7a47cb05":{"$0x0635cbd9":{"$0x50983a95":{"$content":"int_array","$data":[%d]},"$0x592f1d24":{"$content":"int_array","$data":[0,%d]},"$0xe93457ea":{"$content":"int_array","$data":[%d]},"$0x085ee24c":{"$0x92f37a48":{"$content":"int_array","$data":[0]},"$0x4d20ff5b":{"$content":"int_array","$data":[1]},"$0x46be9d78":{"$content":"int_array","$data":[0]},"$0x450ce2f0":{"$content":"int_array","$data":[0]}}}}}`,
		hRacesWon, hRace0, hStory)
	emptyPools := `{"$0x7a47cb05":{"$0xba7a26ca":{"$0x86ed7191":[]}}}`
	raw := assembleTestJSAV(t, []struct {
		h      uint32
		script bool
		body   string
	}{
		{BlockStats, false, statsBody},
		{BlockContentPools, false, emptyPools},
	})
	if _, _, err := EditRealCompletion(raw, RealCompletionOptions{Races: true}); err == nil {
		t.Fatalf("V1 regression: expected --real-races to refuse when VC pool 0x84f50707 is missing")
	}
}

// TestV4_CriminalProfileIrredeemableLock verifies V4: permanent Irredeemable lock ($0x5a5b3473 == 3)
// prevents overwriting criminal profile.
func TestV4_CriminalProfileIrredeemableLock(t *testing.T) {
	luH := joaat.Hash("lucia")
	jaH := joaat.Hash("jason")
	raw := assembleTestJSAV(t, []struct {
		h      uint32
		script bool
		body   string
	}{
		{BlockPlayer, false, fmt.Sprintf(`{"$0x7a47cb05":{"$0x22a87829":{"$0xab1347a3":50,"$0xdad204f6":[{"$0xacec22be":{"$data":"0x%08x"},"$0x177caa16":-80.000000,"$0x5a5b3473":3},{"$0xacec22be":{"$data":"0x%08x"},"$0x177caa16":-80.000000,"$0x5a5b3473":0}]}}}`, luH, jaH)},
	})
	v := -10.0
	if _, _, err := EditPlayer(raw, PlayerEdit{LuciaProfile: &v}); err == nil {
		t.Fatalf("V4 regression: expected Irredeemable lock ($0x5a5b3473==3) to refuse criminal profile edit")
	}
}

// TestV5_CR5013CraneExcludedFromKeepStolen verifies V5: crash-prone CR5013 crane (0x5e2e6cb6)
// is never offered as keepable by ListStolenVehicles.
func TestV5_CR5013CraneExcludedFromKeepStolen(t *testing.T) {
	craneModel := uint32(0x5e2e6cb6)
	if _, excluded := CrashProneVehicleModels[craneModel]; !excluded {
		t.Fatalf("V5 regression: CR5013 crane 0x5e2e6cb6 missing from CrashProneVehicleModels")
	}
	blob, crc, err := buildStockVehicleBlob(joaat.Hash("cr5013_base_spec"), craneModel, 0x88000001, []uint32{0x11223344}, "CRANE  1")
	if err != nil {
		t.Fatal(err)
	}
	var sb []string
	for _, b := range blob {
		sb = append(sb, fmt.Sprintf("%d", int(int8(b))))
	}
	g3 := joaat.Hash("garage_03")
	slotGarage := joaat.Hash("slotid_garage")
	invBody := fmt.Sprintf(`{"$0x7a47cb05":{"$0xd3f59a5e":{"$0x789bdd41":[{"$0x3e226822":3221225474,"$0xd558e4da":{"$content":"int64_array","$data":[100,101,102]},"$0xabb1e011":{"$content":"int_array","$data":[1,17,33]},"$0xfc8f2620":{"$0xb4bfeab1":{"$content":"int64_array","$data":[100,101,102]},"$0xc5730137":{"$content":"int_array","$data":[0,0,1]},"$0xbe8e255c":{"$content":"int_array","$data":[1,%d,%d]},"$0x12ae4287":{"$content":"int_array","$data":[0,0,%d]},"$0xe3fead7a":{"$content":"int64_array","$data":[1,1,1]},"$0x63b44f39":[false,false,false]},"$0x6ebbccb1":{"$0xb4bfeab1":{"$content":"int64_array","$data":[]},"$0xc5730137":{"$content":"int_array","$data":[]},"$0xbe8e255c":{"$content":"int_array","$data":[]},"$0x12ae4287":{"$content":"int_array","$data":[]},"$0xe3fead7a":{"$content":"int64_array","$data":[]},"$0x63b44f39":[]}}]}}}`, uint32(0x3a65e599), g3, slotGarage)
	payBody := fmt.Sprintf(`{"$0x7a47cb05":{"$0x7e56d644":{"$0x74b31be3":[{"$0x1b60404d":%d,"$0x4230e8a6":%d,"$0x08ccb621":{"$content":"char_array","$data":[%s]}}]}}}`,
		uint32(0x88000001), crc, string(bytes.Join(func() [][]byte {
			out := make([][]byte, len(sb))
			for i, s := range sb {
				out[i] = []byte(s)
			}
			return out
		}(), []byte(","))))
	raw := assembleTestJSAV(t, []struct {
		h      uint32
		script bool
		body   string
	}{
		{BlockInventory, false, invBody},
		{BlockVehPayloads, false, payBody},
	})
	stolen, err := ListStolenVehicles(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(stolen) != 1 || stolen[0].Keepable {
		t.Fatalf("V5 regression: expected CR5013 crane to be marked Keepable=false, got %+v", stolen)
	}
}

// TestSync149_DronesAndHoops verifies Save Garage 1.49.0 Top Fun Drones & Basketball Hoops + Eris.
func TestSync149_DronesAndHoops(t *testing.T) {
	if len(droneVenues) != 14 || len(droneFeeUnlockNames) != 14 {
		t.Fatalf("expected 14 drone venues & fee unlocks")
	}
	if len(hoopCountyByNum) != 100 {
		t.Fatalf("expected 100 basketball hoops mapped to counties, got %d", len(hoopCountyByNum))
	}

	hStory := joaat.Hash("story000")
	hVenue0 := joaat.Hash(droneVenues[0])
	hFound := joaat.Hash("found")
	hCompState := joaat.Hash("completionstate")
	hAttempts := joaat.Hash("attempts")
	hRoutesComp := joaat.Hash("routescompleted")
	hDroneFound := joaat.Hash("droneracesfound")
	hDroneRoutes := joaat.Hash("droneracesroutescompleted")
	hTP := joaat.Hash("totalprogressmade")
	hHoopFound := joaat.Hash("hoopfound")
	hHoopScored := joaat.Hash("hoopscored")
	hTimesScored := joaat.Hash("timesscored")
	hStreakBest := joaat.Hash("streakbest")
	hChalComp := joaat.Hash("challengescompleted")

	hRouteA := joaat.Hash("routea")
	hHoop0 := joaat.Hash("basketballhoop0")
	hHoopAll := joaat.Hash("basketballhoopalllocations")
	hVD := joaat.Hash("basketballhoopsvicedalecounty")
	hBball := joaat.Hash("basketball")
	hBballShot := joaat.Hash("basketballshot")
	hBballStreak := joaat.Hash("basketballscore")

	statsBody := fmt.Sprintf(`{"$0x7a47cb05":{"$0x0635cbd9":{`+
		`"$0x50983a95":{"$content":"int_array","$data":[%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d]},`+
		`"$0x592f1d24":{"$content":"int_array","$data":[0,%d,%d,%d,%d,%d,%d,%d,%d]},`+
		`"$0xe93457ea":{"$content":"int_array","$data":[%d,%d]},`+
		`"$0x77096582":{"$0x92f37a48":{"$content":"int_array","$data":[0,7,8,11]},"$0x4d20ff5b":{"$content":"int_array","$data":[0,2,2,5]},"$0x46be9d78":{"$content":"int_array","$data":[1,0,0,0]},"$0x450ce2f0":[false,false,false,false]},`+
		`"$0x085ee24c":{"$0x92f37a48":{"$content":"int_array","$data":[1,2,3,4,5,7,7,8,8,9,9,10]},"$0x4d20ff5b":{"$content":"int_array","$data":[1,1,0,0,0,3,4,3,4,5,6,7]},"$0x46be9d78":{"$content":"int_array","$data":[1,1,1,0,0,0,0,0,0,0,0,0]},"$0x450ce2f0":{"$content":"int_array","$data":[0,0,0,0,0,0,0,0,0,0,0,0]}},`+
		`"$0x0d49085d":{"$0x92f37a48":{"$content":"int_array","$data":[6,6,6]},"$0x4d20ff5b":{"$content":"int_array","$data":[0,8,3]},"$0x46be9d78":{"$content":"int_array","$data":[0,0,0]},"$0x450ce2f0":{"$content":"float_array","$data":[0.000000,0.000000,0.000000]}}`+
		`}}}`,
		hFound, hCompState, hAttempts, hRoutesComp, hDroneFound, hDroneRoutes, hTP, hHoopFound, hHoopScored, hTimesScored, hStreakBest, hChalComp,
		hRouteA, hHoop0, hHoopAll, hVD, hBball, hBballShot, hBballStreak, hDroneRoutes,
		hStory, hVenue0)

	fee0 := joaat.Hash(droneFeeUnlockNames[0])
	unlBody := fmt.Sprintf(`{"$0x7a47cb05":{"$0x6df5d2cf":{"$0xc17a88eb":{"$content":"int_array","$data":[%d]},"$0xd681b464":{"$content":"int_array","$data":[0]}}}}`, fee0)
	collBody := fmt.Sprintf(`{"$0x7a47cb05":{"$0xe4fcc5fa":{"%s":{"%s":{"$content":"int_array","$data":[%d]},"%s":{"$content":"int64_array","$data":[0]},"%s":{"$content":"char_array","$data":[0]}}}}}`,
		KeyCollUnique, KeyCollKeys, hHoop0, KeyCollTime, KeyCollFlags)

	raw := assembleTestJSAV(t, []struct {
		h      uint32
		script bool
		body   string
	}{
		{BlockStats, false, statsBody},
		{BlockUnlockList0, false, unlBody},
		{BlockCollectibles, false, collBody},
	})

	next, acts, err := EditRealCompletion(raw, RealCompletionOptions{Drones: true, Hoops: true})
	if err != nil {
		t.Fatalf("EditRealCompletion(Drones+Hoops) failed: %v", err)
	}
	if len(acts) < 2 {
		t.Fatalf("expected >=2 actions, got %v", acts)
	}
	c, _ := jsav.Parse(next)
	st, err := newStatsEditor(c)
	if err != nil {
		t.Fatal(err)
	}
	if v, _ := st.getInt("completionstate", "routea", droneVenues[0]); v != 1 {
		t.Fatalf("expected drone completionstate=1, got %d", v)
	}
	if v, _ := st.getInt("timesscored", "basketball", nil); v != 1 {
		t.Fatalf("expected basketball shots floor raised to 1, got %d", v)
	}
	if v, _ := st.getInt("streakbest", "basketballscore", nil); v != 1 {
		t.Fatalf("expected basketball best streak raised to 1, got %d", v)
	}
	uBody, _, _ := c.DecodeBlock(BlockUnlockList0)
	if states := extractInt64Data(uBody["$0xd681b464"]); len(states) != 1 || (states[0]&2) == 0 {
		t.Fatalf("expected drone venue fee unlock bit 2 set, got %v", states)
	}
	colBodyOut, _, _ := c.DecodeBlock(BlockCollectibles)
	uTab := colBodyOut[KeyCollUnique].(map[string]any)
	if times := extractInt64Data(uTab[KeyCollTime]); len(times) != 1 || times[0] != 1 {
		t.Fatalf("expected hoop0 timestamp=1 in 0xe4fcc5fa, got %v", times)
	}
	if flags := extractInt64Data(uTab[KeyCollFlags]); len(flags) != 1 || flags[0] != 5 {
		t.Fatalf("expected hoop0 stateFlags=5 in 0xe4fcc5fa, got %v", flags)
	}
}

// TestSync149_FogRegionVisitedAndLeaveRegion verifies Save Garage 1.49.0 offline 889 fog regions,
// Region visited (0x0f4a0603) bool stats, and --leave-region auto / named refusals.
func TestSync149_FogRegionVisitedAndLeaveRegion(t *testing.T) {
	if len(BuiltinFogRegions()) != 889 {
		t.Fatalf("expected 889 built-in fog regions, got %d", len(BuiltinFogRegions()))
	}
	hStory := joaat.Hash("story000")
	hMaroon := joaat.Hash("region_maroonkey")
	hAmbrosia := joaat.Hash("region_ambrosia")
	fogBody := `{"$0x7a47cb05":{"$0x6ac593ca":{"$0x31bfd061":[]}}}`
	statsBody := fmt.Sprintf(`{"$0x7a47cb05":{"$0x0635cbd9":{"$0x50983a95":{"$content":"int_array","$data":[%d]},"$0x592f1d24":{"$content":"int_array","$data":[0,%d,%d]},"$0xe93457ea":{"$content":"int_array","$data":[%d]},"$0x77096582":{"$0x92f37a48":{"$content":"int_array","$data":[0,0]},"$0x4d20ff5b":{"$content":"int_array","$data":[1,2]},"$0x46be9d78":{"$content":"int_array","$data":[0,0]},"$0x450ce2f0":[false,false]}}}}`,
		StatRegionVisited, hMaroon, hAmbrosia, hStory)
	raw := assembleTestJSAV(t, []struct {
		h      uint32
		script bool
		body   string
	}{
		{BlockFogOfWar, false, fogBody},
		{BlockStats, false, statsBody},
	})

	// Reveal map leaving Maroon Key unrevealed & unvisited
	next, _, err := RevealAllFogWithOptions(raw, nil, "Maroon Key")
	if err != nil {
		t.Fatalf("RevealAllFogWithOptions(Maroon Key) failed: %v", err)
	}
	c, _ := jsav.Parse(next)
	fBody, _, _ := c.DecodeBlock(BlockFogOfWar)
	regs := fBody["$0x31bfd061"].([]any)
	if len(regs) != 888 {
		t.Fatalf("expected 888 fog regions when 1 left out, got %d", len(regs))
	}
	st, _ := newStatsEditor(c)
	if v, _ := st.getBool(StatRegionVisited, hMaroon, nil); v {
		t.Fatalf("expected Maroon Key Region visited to remain false")
	}
	if v, _ := st.getBool(StatRegionVisited, hAmbrosia, nil); !v {
		t.Fatalf("expected Ambrosia Region visited to be set true")
	}
	// Attempting to leave Ambrosia now must be refused (already visited / revealed)
	if _, _, err := RevealAllFogWithOptions(next, nil, "Ambrosia"); err == nil {
		t.Fatalf("expected leaving an already visited/revealed region to be refused")
	}
}

// TestSync149_InvRepairDupes verifies Save Garage 1.49.0 invrepair duplicate row & repeated index detection + repair.
func TestSync149_InvRepairDupes(t *testing.T) {
	// Duplicate row 0 and row 1 in table 1 ($0xfc8f2620) + repeated entry 1 in $0xabb1e011
	invBody := `{"$0x7a47cb05":{"$0xd3f59a5e":{"$0x789bdd41":[{"$0x3e226822":3221225474,"$0xd558e4da":{"$content":"int64_array","$data":[100]},"$0xabb1e011":{"$content":"int_array","$data":[1,1,17,33]},"$0xfc8f2620":{"$0xb4bfeab1":{"$content":"int64_array","$data":[100,100,200]},"$0xc5730137":{"$content":"int_array","$data":[0,0,0]},"$0xbe8e255c":{"$content":"int_array","$data":[1,1,2]},"$0x12ae4287":{"$content":"int_array","$data":[0,0,0]},"$0xe3fead7a":{"$content":"int64_array","$data":[1,1,5]},"$0x63b44f39":[false,false,false]}}]}}}`
	raw := assembleTestJSAV(t, []struct {
		h      uint32
		script bool
		body   string
	}{
		{BlockInventory, false, invBody},
	})

	rep, err := RunDoctor(raw)
	if err != nil {
		t.Fatal(err)
	}
	foundDupRow, foundTwice := false, false
	for _, iss := range rep.Issues {
		if iss.ID == "inventory_duplicate_rows" && iss.Repairable == "dupes" {
			foundDupRow = true
		}
		if iss.ID == "inventory_items_listed_twice" && iss.Repairable == "dupes" {
			foundTwice = true
		}
	}
	if !foundDupRow || !foundTwice {
		t.Fatalf("expected both inventory_duplicate_rows and inventory_items_listed_twice, got %+v", rep.Issues)
	}

	fixed, acts, err := Repair(raw, []string{"dupes"})
	if err != nil {
		t.Fatalf("Repair(dupes) failed: %v", err)
	}
	if len(acts) == 0 {
		t.Fatalf("expected dupes repair action")
	}
	after, err := RunDoctor(fixed)
	if err != nil {
		t.Fatal(err)
	}
	for _, iss := range after.Issues {
		if iss.Severity == "error" && iss.ID != "missing_block" {
			t.Fatalf("unexpected Doctor error after dupes repair: %+v", iss)
		}
	}
}

// TestW1_RealRacesDoesNotWriteMudClub verifies W1: --real-races only writes the 10 VC ContentIds
// (matching Save Garage's 'vc' choice) and leaves offroad/Mud Club pool 0x9ec1083f untouched.
func TestW1_RealRacesDoesNotWriteMudClub(t *testing.T) {
	hStory := joaat.Hash("story000")
	hRacesWon := joaat.Hash("raceswon")
	hRacesPlayed := joaat.Hash("racesplayed")
	hUniqWon := joaat.Hash("uniqueraceswon")
	hUniqPlayed := joaat.Hash("uniqueracesplayed")
	hVCGroup := joaat.Hash("vcgroup")
	hRace0 := hitNRunVCRaces[0]
	statsBody := fmt.Sprintf(`{"$0x7a47cb05":{"$0x0635cbd9":{"$0x50983a95":{"$content":"int_array","$data":[%d,%d,%d,%d]},"$0x592f1d24":{"$content":"int_array","$data":[0,%d,%d]},"$0xe93457ea":{"$content":"int_array","$data":[%d]},"$0x085ee24c":{"$0x92f37a48":{"$content":"int_array","$data":[0,1,2,2,3]},"$0x4d20ff5b":{"$content":"int_array","$data":[1,1,0,2,2]},"$0x46be9d78":{"$content":"int_array","$data":[0,0,0,0,0]},"$0x450ce2f0":{"$content":"int_array","$data":[0,0,0,0,0]}}}}}`,
		hRacesWon, hRacesPlayed, hUniqWon, hUniqPlayed, hRace0, hVCGroup, hStory)
	poolsBody := `{"$0x7a47cb05":{"$0xba7a26ca":{"$0x86ed7191":[{"$key":"0x84f50707","$0xee18971a":[]},{"$key":"0x9ec1083f","$0xee18971a":[]}]}}}`
	spBody := `{"$0x24d043f2":{"$0xc5c89169":{"$0x45a134ec":{"$0x0924889d":[]}}}}`
	raw := assembleTestJSAV(t, []struct {
		h      uint32
		script bool
		body   string
	}{
		{BlockStats, false, statsBody},
		{BlockContentPools, false, poolsBody},
		{BlockScriptPersistent, true, spBody},
	})
	next, _, err := EditRealCompletion(raw, RealCompletionOptions{Races: true})
	if err != nil {
		t.Fatalf("EditRealCompletion(Races) failed: %v", err)
	}
	c, _ := jsav.Parse(next)
	pm, _, _ := c.DecodeBlock(BlockContentPools)
	states := pm["$0x86ed7191"].([]any)
	vcArr := states[0].(map[string]any)["$0xee18971a"].([]any)
	mudArr := states[1].(map[string]any)["$0xee18971a"].([]any)
	if len(vcArr) != 40 {
		t.Fatalf("W1: expected 40 VC entries (10x4), got %d", len(vcArr))
	}
	if len(mudArr) != 0 {
		t.Fatalf("W1 regression: --real-races must NOT write Mud Club 0x9ec1083f entries, got %d", len(mudArr))
	}
}

// TestW2_RepairUidsSkipsExactCopiesAndAllRestoresOriginal verifies W2:
//   - `doctor --repair uids` does NOT reassign an exact copied row in Jason's inventory
//   - `doctor --repair all` runs `dupes` before `uids`, restoring the exact original inventory bytes
func TestW2_RepairUidsSkipsExactCopiesAndAllRestoresOriginal(t *testing.T) {
	// Original clean 2-character save (Lucia + Jason)
	cleanInv := `{"$0x7a47cb05":{"$0xd3f59a5e":{"$0x789bdd41":[` +
		`{"$0x3e226822":3221225474,"$0xd558e4da":{"$content":"int64_array","$data":[100]},"$0xabb1e011":{"$content":"int_array","$data":[1]},"$0xfc8f2620":{"$0xb4bfeab1":{"$content":"int64_array","$data":[100]},"$0xc5730137":{"$content":"int_array","$data":[0]},"$0xbe8e255c":{"$content":"int_array","$data":[1220906594]},"$0x12ae4287":{"$content":"int_array","$data":[0]},"$0xe3fead7a":{"$content":"int64_array","$data":[1]},"$0x63b44f39":[false]}},` +
		`{"$0x3e226822":3221225475,"$0xd558e4da":{"$content":"int64_array","$data":[100]},"$0xabb1e011":{"$content":"int_array","$data":[1,17]},"$0xfc8f2620":{"$0xb4bfeab1":{"$content":"int64_array","$data":[100,200]},"$0xc5730137":{"$content":"int_array","$data":[0,0]},"$0xbe8e255c":{"$content":"int_array","$data":[1220906594,999]},"$0x12ae4287":{"$content":"int_array","$data":[0,0]},"$0xe3fead7a":{"$content":"int64_array","$data":[1,5]},"$0x63b44f39":[false,false]}}` +
		`]}}}`
	// Damaged save: row 1 in Jason's inventory (UID 200, item 999) is duplicated verbatim at row 2!
	dupInv := `{"$0x7a47cb05":{"$0xd3f59a5e":{"$0x789bdd41":[` +
		`{"$0x3e226822":3221225474,"$0xd558e4da":{"$content":"int64_array","$data":[100]},"$0xabb1e011":{"$content":"int_array","$data":[1]},"$0xfc8f2620":{"$0xb4bfeab1":{"$content":"int64_array","$data":[100]},"$0xc5730137":{"$content":"int_array","$data":[0]},"$0xbe8e255c":{"$content":"int_array","$data":[1220906594]},"$0x12ae4287":{"$content":"int_array","$data":[0]},"$0xe3fead7a":{"$content":"int64_array","$data":[1]},"$0x63b44f39":[false]}},` +
		`{"$0x3e226822":3221225475,"$0xd558e4da":{"$content":"int64_array","$data":[100]},"$0xabb1e011":{"$content":"int_array","$data":[1,17,33]},"$0xfc8f2620":{"$0xb4bfeab1":{"$content":"int64_array","$data":[100,200,200]},"$0xc5730137":{"$content":"int_array","$data":[0,0,0]},"$0xbe8e255c":{"$content":"int_array","$data":[1220906594,999,999]},"$0x12ae4287":{"$content":"int_array","$data":[0,0,0]},"$0xe3fead7a":{"$content":"int64_array","$data":[1,5,5]},"$0x63b44f39":[false,false,false]}}` +
		`]}}}`

	origRaw := assembleTestJSAV(t, []struct {
		h      uint32
		script bool
		body   string
	}{{BlockInventory, false, cleanInv}})
	dupRaw := assembleTestJSAV(t, []struct {
		h      uint32
		script bool
		body   string
	}{{BlockInventory, false, dupInv}})

	// 1. --repair uids alone MUST NOT reassign the exact duplicate row into a real second item!
	afterUIDs, actsUIDs, err := Repair(dupRaw, []string{"uids"})
	if err != nil {
		t.Fatalf("Repair(uids) error: %v", err)
	}
	if !bytes.Equal(afterUIDs, dupRaw) || len(actsUIDs) != 0 {
		t.Fatalf("W2 regression: Repair(uids) mutated an exact copied row! acts=%v", actsUIDs)
	}

	// 2. --repair all runs dupes first and restores the exact original inventory block bytes!
	afterAll, actsAll, err := Repair(dupRaw, []string{"all"})
	if err != nil {
		t.Fatalf("Repair(all) error: %v", err)
	}
	if len(actsAll) == 0 {
		t.Fatalf("W2: expected dupes repair action from Repair(all)")
	}
	cOrig, _ := jsav.Parse(origRaw)
	cFixed, _ := jsav.Parse(afterAll)
	origInvBytes, _ := cOrig.BlockBytes(BlockInventory)
	fixedInvBytes, _ := cFixed.BlockBytes(BlockInventory)
	if !bytes.Equal(origInvBytes, fixedInvBytes) {
		t.Fatalf("W2 regression: Repair(all) did not restore exact original inventory bytes!\nwant: %s\ngot:  %s", string(origInvBytes), string(fixedInvBytes))
	}
}

// TestW3_RealAllSkipsMissingVCPool verifies W3: when SkipMissingVCPool is true (--real-all),
// missing VC pool 0x84f50707 skips races cleanly with a note instead of aborting other modules.
func TestW3_RealAllSkipsMissingVCPool(t *testing.T) {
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
	hJump130 := uint32(0x60b335d5)

	statsBody := fmt.Sprintf(`{"$0x7a47cb05":{"$0x0635cbd9":{"$0x50983a95":{"$content":"int_array","$data":[%d,%d,%d,%d,%d,%d,%d]},"$0x592f1d24":{"$content":"int_array","$data":[0,%d,%d,%d]},"$0xe93457ea":{"$content":"int_array","$data":[%d]},"$0x77096582":{"$0x92f37a48":{"$content":"int_array","$data":[0]},"$0x4d20ff5b":{"$content":"int_array","$data":[1]},"$0x46be9d78":{"$content":"int_array","$data":[0]},"$0x450ce2f0":[false]},"$0x085ee24c":{"$0x92f37a48":{"$content":"int_array","$data":[1,2,3,3,4,5,5]},"$0x4d20ff5b":{"$content":"int_array","$data":[1,1,2,3,3,2,3]},"$0x46be9d78":{"$content":"int_array","$data":[0,0,0,0,0,0,0]},"$0x450ce2f0":{"$content":"int_array","$data":[0,0,0,0,0,0,0]}},"$0x0d49085d":{"$0x92f37a48":{"$content":"int_array","$data":[6,6]},"$0x4d20ff5b":{"$content":"int_array","$data":[0,2]},"$0x46be9d78":{"$content":"int_array","$data":[0,0]},"$0x450ce2f0":{"$content":"float_array","$data":[0.000000,0.000000]}}}}}`,
		hFound, hState, hTimes, hUniq, hNumFound, hStuntsComp, hTP,
		hJump130, hTotalStunts, hStuntJumps, hStory)
	emptyPools := `{"$0x7a47cb05":{"$0xba7a26ca":{"$0x86ed7191":[]}}}`
	raw := assembleTestJSAV(t, []struct {
		h      uint32
		script bool
		body   string
	}{
		{BlockStats, false, statsBody},
		{BlockContentPools, false, emptyPools},
	})
	next, acts, err := EditRealCompletion(raw, RealCompletionOptions{Stunts: true, Races: true, SkipMissingVCPool: true})
	if err != nil {
		t.Fatalf("W3 regression: expected SkipMissingVCPool to succeed and apply stunts, got error: %v", err)
	}
	if bytes.Equal(next, raw) {
		t.Fatalf("W3 regression: expected stunts to be applied")
	}
	foundSkipNote := false
	for _, a := range acts {
		if bytes.Contains([]byte(a), []byte("real races: skipped")) {
			foundSkipNote = true
		}
	}
	if !foundSkipNote {
		t.Fatalf("W3 regression: expected skipped note for missing VC pool, got acts=%v", acts)
	}
}
