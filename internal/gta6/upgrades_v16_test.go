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
