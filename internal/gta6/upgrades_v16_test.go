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
