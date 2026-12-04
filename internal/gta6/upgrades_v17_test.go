package gta6

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"testing"

	"gta6-save-cli/internal/joaat"
	"gta6-save-cli/internal/jsav"
)

func TestV17_UnlockAllActivityMenus(t *testing.T) {
	if len(AllActivityUnlockNames) != 32 {
		t.Fatalf("expected 32 activity menu unlocks, got %d", len(AllActivityUnlockNames))
	}
	h0 := joaat.Hash(AllActivityUnlockNames[0])
	h31 := joaat.Hash(AllActivityUnlockNames[31])
	unlBody := fmt.Sprintf(`{"$0x7a47cb05":{"$0x6df5d2cf":{"$0xc17a88eb":{"$content":"int_array","$data":[%d,%d]},"$0xd681b464":{"$content":"int_array","$data":[0,0]}}}}`, h0, h31)
	raw := assembleTestJSAV(t, []struct {
		h      uint32
		script bool
		body   string
	}{{BlockUnlockList0, false, unlBody}})

	next, acts, err := UnlockAllActivityMenus(raw)
	if err != nil || len(acts) == 0 {
		t.Fatalf("UnlockAllActivityMenus failed: err=%v acts=%v", err, acts)
	}
	c, _ := jsav.Parse(next)
	ub, _, _ := c.DecodeBlock(BlockUnlockList0)
	states := extractInt64Data(ub["$0xd681b464"])
	if len(states) != 2 || states[0] != 2 || states[1] != 2 {
		t.Fatalf("expected both activity unlock states == 2, got %v", states)
	}
}

func TestV17_DiscoveryCollectibleCategories(t *testing.T) {
	// Partial Vice-Dale record exists + partial Kelly record exists (so Kelly IS writable), Leonard has NO record (UNCONFIRMED -> must NOT be added!)
	discBody := fmt.Sprintf(`{"$0x7a47cb05":{"$0x940e954d":{"%s":[],"%s":[{"%s":{"$data":"0x%08x"},"$0x00000001":1},{"%s":{"$data":"0x%08x"},"$0x00000001":2}]}}}`,
		KeyDiscDiscovered, KeyDiscRecords, KeyDiscRecName, DiscCatHoopsViceDale, KeyDiscRecName, DiscCatHoopsKelly)
	raw := assembleTestJSAV(t, []struct {
		h      uint32
		script bool
		body   string
	}{{BlockDiscovery, false, discBody}})

	next, _, err := CompleteCollectibleDiscovery(raw)
	if err != nil {
		t.Fatalf("CompleteCollectibleDiscovery failed: %v", err)
	}
	c, _ := jsav.Parse(next)
	dm, _, _ := c.DecodeBlock(BlockDiscovery)
	recs := dm[KeyDiscRecords].([]any)
	if len(recs) != 0 {
		t.Fatalf("expected moved records removed from %s, got %d remaining", KeyDiscRecords, len(recs))
	}
	discArr := dm[KeyDiscDiscovered].([]any)
	got := make(map[uint32]bool)
	for _, el := range discArr {
		ds := el.(map[string]any)["$data"].(string)
		h, _ := joaat.ParseHash(ds)
		got[h] = true
	}
	for _, want := range []uint32{DiscCatHoopsViceDale, DiscCatHoopsMariana, DiscCatHoopsKelly, DiscCatAhol} {
		if !got[want] {
			t.Fatalf("expected 0x%08x in Discovered, got %+v", want, got)
		}
	}
	if got[DiscCatHoopsLeonard] || got[DiscCatHoopsLummox] {
		t.Fatalf("unconfirmed categories without game records must NOT be written, got %+v", got)
	}
}

func TestV17_RealExtrasAholDoubloonsMeteorites(t *testing.T) {
	hStory := joaat.Hash("story000")
	hNC := joaat.Hash("numcollected")
	hColl := joaat.Hash("collectibles")
	hAhol1 := joaat.Hash("streetartaholtrashloc001")
	hDoub1 := joaat.Hash("golddoubloonlocation001")
	hMet269 := joaatFromState(0xd693c97f, "269")
	if hMet269 != 0xbb37d528 {
		t.Fatalf("expected meteorite #269 == 0xbb37d528, got 0x%08x", hMet269)
	}

	statsBody := fmt.Sprintf(`{"$0x7a47cb05":{"$0x0635cbd9":{"$0x50983a95":{"$content":"int_array","$data":[%d]},"$0x592f1d24":{"$content":"int_array","$data":[0,%d]},"$0xe93457ea":{"$content":"int_array","$data":[%d]},"$0x085ee24c":{"$0x92f37a48":{"$content":"int_array","$data":[0]},"$0x4d20ff5b":{"$content":"int_array","$data":[1]},"$0x46be9d78":{"$content":"int_array","$data":[0]},"$0x450ce2f0":{"$content":"int_array","$data":[10]}}}}}`,
		hNC, hColl, hStory)
	spawnBody := `{"$0x24d043f2":{"$0xec2a7ce9":{"$0x45a134ec":{"$0xdee94c27":{"$0xebeb1c7f":1796400123}}}}}`
	// Include duplicate listing of 0xbb37d528 in InfiniteCollectibles to verify 2nd listing stays (0,0,0,0)
	collBody := fmt.Sprintf(`{"$0x7a47cb05":{"$0xe4fcc5fa":{`+
		`"%s":{"%s":{"$content":"int_array","$data":[%d]},"%s":{"$content":"int64_array","$data":[0]},"%s":{"$content":"char_array","$data":[0]}},`+
		`"%s":{"%s":{"$content":"int_array","$data":[%d,%d,%d]},"%s":{"$content":"int64_array","$data":[0,0,0]},"%s":{"$content":"char_array","$data":[0,0,0]},"%s":{"$content":"int_array","$data":[0,0,0]},"%s":{"$content":"int_array","$data":[0,0,0]}}`+
		`}}}`,
		KeyCollUnique, KeyCollKeys, hAhol1, KeyCollTime, KeyCollFlags,
		KeyCollInfinite, KeyCollKeys, hDoub1, hMet269, hMet269, KeyCollTime, KeyCollFlags, KeyCollCount, KeyCollTurnedIn)

	raw := assembleTestJSAV(t, []struct {
		h      uint32
		script bool
		body   string
	}{
		{BlockStats, false, statsBody},
		{BlockInitialSpawn, true, spawnBody},
		{BlockCollectibles, false, collBody},
	})

	next, _, err := EditRealCompletion(raw, RealCompletionOptions{Extras: true})
	if err != nil {
		t.Fatalf("EditRealCompletion(Extras) failed: %v", err)
	}
	c, _ := jsav.Parse(next)
	st, _ := newStatsEditor(c)
	if v, _ := st.getInt("numcollected", "collectibles", nil); v != 12 {
		t.Fatalf("expected numcollected.collectibles=12 (10 + 1 doubloon + 1 meteorite), got %d", v)
	}
	cb, _, _ := c.DecodeBlock(BlockCollectibles)
	iTab := cb[KeyCollInfinite].(map[string]any)
	flags := extractInt64Data(iTab[KeyCollFlags])
	if len(flags) != 3 || flags[0] != 5 || flags[1] != 5 || flags[2] != 0 {
		t.Fatalf("expected [5, 5, 0] (keeping 2nd duplicate of 0xbb37d528 empty), got %v", flags)
	}
}

func TestV17_HouseRepairs(t *testing.T) {
	bTasks := `{"$0x24d043f2":{"$0xbb410330":{"$0x45a134ec":{"$0x17c865dc":[{"$0x4fadc447":{"$data":"0x61b2e512"},"$0x6b5e08c1":false},{"$0x4fadc447":{"$data":"0xe763b972"},"$0x6b5e08c1":false},{"$0x4fadc447":{"$data":"0x1b57da67"},"$0x6b5e08c1":false},{"$0x4fadc447":{"$data":"0x916b2443"},"$0x6b5e08c1":false},{"$0x4fadc447":{"$data":"0xf2d17858"},"$0x6b5e08c1":false}]}}}}`
	bSEI := `{"$0x24d043f2":{"$0xd7bab5ff":{"$0x45a134ec":{"$0x047f70c2":[{"$0xe30a73b2":{"$data":"0x00000000"}}],"$0x8bd0696d":[{"$0xe30a73b2":{"$data":"0xbc48fc28"}},{"$0xe30a73b2":{"$data":"0x11111111"}}]}}}}`
	bAmb := `{"$0x24d043f2":{"$0xa59a2a6d":{"$0x45a134ec":{"$0x5e202b2a":[{"$0xe30a73b2":{"$data":"0x00000000"}}]}}}}`
	bComp := `{"$0x24d043f2":{"$0x5299e475":{"$0x45a134ec":{"$0x7ed0c5af":[{"$0xea0ddfb4":{"$data":"0x10000000"},"$0x56a4ee91":2},{"$0xea0ddfb4":{"$data":"0x50000000"},"$0x56a4ee91":2}]}}}}`
	bNews := `{"$0x24d043f2":{"$0x94038a79":{"$0x45a134ec":{"$0xfd98f03c":[]}}}}`
	bGlob := `{"$0x24d043f2":{"$0xc5c89169":{"$0x45a134ec":{"$0x0924889d":[]}}}}`
	bTimer := `{"$0x24d043f2":{"$0x46f14889":{"$0x45a134ec":{"$0x6e3c5198":{"$0x119dc4e7":321871}}}}}`

	raw := assembleTestJSAV(t, []struct {
		h      uint32
		script bool
		body   string
	}{
		{0xbb410330, true, bTasks},
		{0xd7bab5ff, true, bSEI},
		{0xa59a2a6d, true, bAmb},
		{0x5299e475, true, bComp},
		{0x94038a79, true, bNews},
		{0xc5c89169, true, bGlob},
		{0x46f14889, true, bTimer},
	})

	next, _, err := CompleteHouseRepairs(raw)
	if err != nil {
		t.Fatalf("CompleteHouseRepairs failed: %v", err)
	}
	c, _ := jsav.Parse(next)
	// Verify sorted insertion in 0x5299e475 (0x449725be between 0x10000000 and 0x50000000)
	compM, _, _ := c.DecodeBlock(0x5299e475)
	compList := compM["$0x45a134ec"].(map[string]any)["$0x7ed0c5af"].([]any)
	if len(compList) != 3 || compList[1].(map[string]any)["$0xea0ddfb4"].(map[string]any)["$data"] != "0x449725be" {
		t.Fatalf("expected 0x449725be inserted at index 1 in signed sorted order, got %+v", compList)
	}
	// Verify idempotency
	again, _, err := CompleteHouseRepairs(next)
	if err != nil || !bytes.Equal(next, again) {
		t.Fatalf("expected CompleteHouseRepairs idempotent on second run: err=%v", err)
	}
}

func TestV17_EmbeddedCarTemplatesAndNormalSpecPoliceBuilds(t *testing.T) {
	if n := EmbeddedCarTemplateCount(); n != 105 {
		t.Fatalf("expected 105 embedded Starocean101 car templates, got %d", n)
	}
	tpl, ok := LookupEmbeddedCarTemplate("ganado")
	if !ok || len(tpl.RawRecordBlob) < 54 || tpl.ItemHash == 0 || !tpl.PS5Sure {
		t.Fatalf("LookupEmbeddedCarTemplate(ganado) invalid: ok=%v tpl=%+v", ok, tpl)
	}

	// Normal-spec Police Tempesta & Police '19 Buffalo (with department marking swap)
	pt, okPT, err := LookupNormalSpecPoliceBuild("Police Tempesta", "")
	if err != nil || !okPT || pt.SpecHash != joaat.Hash("tempesta_base_spec") || len(pt.Parts) != 127 {
		t.Fatalf("LookupNormalSpecPoliceBuild(Tempesta) invalid: ok=%v err=%v parts=%d", okPT, err, len(pt.Parts))
	}
	pb, okPB, err := LookupNormalSpecPoliceBuild("buffalo6", "Leonida Highway Patrol (no roof bar)")
	if err != nil || !okPB || pb.SpecHash != joaat.Hash("buffalo6_base_spec") {
		t.Fatalf("LookupNormalSpecPoliceBuild(Buffalo6 LHP bare roof) invalid: ok=%v err=%v", okPB, err)
	}
	for _, p := range pb.Parts {
		if p == policeRoofBarHash {
			t.Fatalf("expected bare-roof LHP Buffalo to omit roof bar 0x%08x", policeRoofBarHash)
		}
	}

	// Add both a real embedded template car AND a normal-spec Police Tempesta to a test save!
	g3 := joaat.Hash("garage_03")
	slotGarage := joaat.Hash("slotid_garage")
	invBody := fmt.Sprintf(`{"$0x7a47cb05":{"$0xd3f59a5e":{"$0x789bdd41":[{"$0x3e226822":3221225474,"$0xd558e4da":{"$content":"int64_array","$data":[100,101,102]},"$0xabb1e011":{"$content":"int_array","$data":[1,17,33]},"$0xfc8f2620":{"$0xb4bfeab1":{"$content":"int64_array","$data":[100,101,102]},"$0xc5730137":{"$content":"int_array","$data":[0,0,1]},"$0xbe8e255c":{"$content":"int_array","$data":[1,%d,%d]},"$0x12ae4287":{"$content":"int_array","$data":[0,0,%d]},"$0xe3fead7a":{"$content":"int64_array","$data":[1,1,1]},"$0x63b44f39":[false,false,false]},"$0x6ebbccb1":{"$0xb4bfeab1":{"$content":"int64_array","$data":[]},"$0xc5730137":{"$content":"int_array","$data":[]},"$0xbe8e255c":{"$content":"int_array","$data":[]},"$0x12ae4287":{"$content":"int_array","$data":[]},"$0xe3fead7a":{"$content":"int64_array","$data":[]},"$0x63b44f39":[],"$0x3ac987de":{"$content":"int_array","$data":[]},"$0xc63eb2eb":{"$content":"int_array","$data":[]},"$0x851442d9":{"$content":"int_array","$data":[]},"$0xb3d46c50":{"$content":"int_array","$data":[]},"$0xa5a2cfed":{"$content":"int_array","$data":[]},"$0xd65b1f97":{"$content":"int_array","$data":[]},"$0x28ce0fff":{"$content":"int_array","$data":[]},"$0xfb1eff6a":{"$content":"int_array","$data":[]},"$0xb4ca9f4d":{"$content":"int_array","$data":[]},"$0xa0481ea1":{"$content":"int_array","$data":[]},"$0xcba9e511":{"$content":"int_array","$data":[]},"$0x953769aa":[],"$0x6a775761":{"$content":"int_array","$data":[]}}}]}}}`, uint32(0x3a65e599), g3, slotGarage)
	payBody := `{"$0x7a47cb05":{"$0x7e56d644":{"$0x74b31be3":[]}}}`
	raw := assembleTestJSAV(t, []struct {
		h      uint32
		script bool
		body   string
	}{
		{BlockInventory, false, invBody},
		{BlockVehPayloads, false, payBody},
	})
	next, _, err := AddStockVehicle(raw, tpl, false, false)
	if err != nil {
		t.Fatalf("AddStockVehicle(ganado template) failed: %v", err)
	}
	next, _, err = AddStockVehicle(next, pt, false, false)
	if err != nil {
		t.Fatalf("AddStockVehicle(Police Tempesta) failed: %v", err)
	}
	c, _ := jsav.Parse(next)
	pbod, _, _ := c.DecodeBlock(BlockVehPayloads)
	recs := pbod["$0x74b31be3"].([]any)
	if len(recs) != 2 {
		t.Fatalf("expected 2 vehicle records, got %d", len(recs))
	}
	// Verify Police Tempesta uses NORMAL spec (not police spec!)
	bInts := extractInt64Data(recs[1].(map[string]any)["$0x08ccb621"])
	var specBuf [4]byte
	for i := 0; i < 4; i++ {
		specBuf[i] = byte(bInts[16+i] & 0xff)
	}
	if gotSpec := binary.LittleEndian.Uint32(specBuf[:]); gotSpec != joaat.Hash("tempesta_base_spec") {
		t.Fatalf("expected Police Tempesta normal spec 0x%08x, got 0x%08x", joaat.Hash("tempesta_base_spec"), gotSpec)
	}
}
