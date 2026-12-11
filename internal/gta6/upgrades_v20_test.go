package gta6

import (
	"fmt"
	"strings"
	"testing"

	"gta6-save-cli/internal/joaat"
	"gta6-save-cli/internal/jsav"
)

func TestV20_ItemCapRelaxation(t *testing.T) {
	if got := ItemCapFor(1000); got != 5792 {
		t.Fatalf("ItemCapFor(1000) = %d, want 5792 (5492 + 300)", got)
	}
	if got := ItemCapFor(5492); got != 5792 {
		t.Fatalf("ItemCapFor(5492) = %d, want 5792", got)
	}
	if got := ItemCapFor(6100); got != 6100 {
		t.Fatalf("ItemCapFor(6100) = %d, want 6100 (never refuse save for items it already has)", got)
	}
}

func TestV20_StandoutSerialDetectionAndRepair(t *testing.T) {
	const presetHash uint32 = 0x1234abcd
	// Vehicle #0 has V_SERIAL == V_PRESET (0x1234abcd) — classic standout/story car bug!
	// Vehicle #1 and #2 share duplicate serial 0x22223333.
	invJSON := fmt.Sprintf(`{"$0x3f438985":{"$0xd3f59a5e":{"$0x789bdd41":[{`+
		`"$0xd558e4da":{"$data":[100]},`+
		`"$0xfc8f2620":{"$0xb4bfeab1":{"$data":[100]},"$0xc5730137":{"$data":[0]},"$0xbe8e255c":{"$data":[%d]},"$0x12ae4287":{"$data":[%d]},"$0xe3fead7a":{"$data":[1]},"$0x63b44f39":{"$data":[false]}},`+
		`"$0x6ebbccb1":{"$0xb4bfeab1":{"$data":[200,201,202]},"$0xc5730137":{"$data":[0,0,0]},"$0xbe8e255c":{"$data":[%d,%d,%d]},"$0x12ae4287":{"$data":[%d,%d,%d]},"$0x851442d9":{"$data":[%d,%d,%d]},"$0xcba9e511":{"$data":[%d,0,0]}},`+
		`"$0xabb1e011":{"$data":[1,2,18,34]}`+
		`}]}}}`,
		joaat.Hash("sp_player"), joaat.Hash("slotid_character_0"),
		joaat.Hash("slamvan"), joaat.Hash("comet7"), joaat.Hash("tempesta"),
		joaat.Hash("slotid_vehicle_0"), joaat.Hash("slotid_vehicle_1"), joaat.Hash("slotid_vehicle_2"),
		presetHash, uint32(0x22223333), uint32(0x22223333),
		presetHash)

	trackJSON := fmt.Sprintf(`{"$0x3f438985":{"$0x39f9d084":{"$0x45a134ec":{"$0x0e889caa":[{"$0xfc9de891":%d}]}}}}`, int32(presetHash))

	raw := makeSyntheticJSAV(t, map[uint32]string{
		BlockInventory:   invJSON,
		BlockVehTracking: trackJSON,
	})

	doc, err := RunDoctor(raw)
	if err != nil {
		t.Fatal(err)
	}
	foundIssue := false
	for _, iss := range doc.Issues {
		if iss.ID == "vehicle_preset_serial_collision" && iss.Repairable == "standout-serials" {
			foundIssue = true
		}
	}
	if !foundIssue {
		t.Fatalf("expected Save Doctor to flag vehicle_preset_serial_collision, got %+v", doc.Issues)
	}

	repaired, acts, err := Repair(raw, []string{"standout-serials"})
	if err != nil {
		t.Fatalf("Repair standout-serials failed: %v", err)
	}
	if len(acts) != 2 {
		t.Fatalf("expected 2 serial reassignments (preset collision + duplicate), got %v", acts)
	}

	// Re-run Doctor: zero collisions left!
	doc2, _ := RunDoctor(repaired)
	for _, iss := range doc2.Issues {
		if iss.ID == "vehicle_preset_serial_collision" {
			t.Fatalf("collision still reported after repair: %+v", iss)
		}
	}
	// Verify ScriptVehicleTracking was synced to new serial!
	c2, _ := jsav.Parse(repaired)
	inv2, _, _ := c2.DecodeBlock(BlockInventory)
	s2 := extractUint32Data(inv2["$0x789bdd41"].([]any)[0].(map[string]any)["$0x6ebbccb1"].(map[string]any)["$0x851442d9"])
	if s2[0] == presetHash || s2[1] == s2[2] {
		t.Fatalf("serials not fixed: %x", s2)
	}
	t2, _, _ := c2.DecodeBlock(BlockVehTracking)
	trSerial, _ := asUint32(t2["$0x45a134ec"].(map[string]any)["$0x0e889caa"].([]any)[0].(map[string]any)["$0xfc9de891"])
	if trSerial != s2[0] {
		t.Fatalf("expected ScriptVehicleTracking serial synced to 0x%08x, got 0x%08x", s2[0], trSerial)
	}
}

func TestV20_Exact114TeleportSpots(t *testing.T) {
	spots := ListTeleportSpots()
	if len(spots) != 114 {
		t.Fatalf("expected 114 Save Garage v1.57.0 exact teleport spots, got %d", len(spots))
	}
	for _, query := range []string{"vice-beach", "ocean-drive", "leonida-key", "downtown", "s-1365_373", "Delivery Method"} {
		coords, isApprox, err := parseCoordsOrPreset(query)
		if err != nil || isApprox {
			t.Fatalf("parseCoordsOrPreset(%q) failed or marked approx: coords=%v approx=%v err=%v", query, coords, isApprox, err)
		}
	}
}

func TestV20_37PS5TestedSavedOutfitsAndHiddenSlotGuard(t *testing.T) {
	all := ListPS5TestedOutfits("")
	if len(all) != 37 {
		t.Fatalf("expected 37 PS5-tested saved outfits, got %d", len(all))
	}
	lu := ListPS5TestedOutfits("lucia")
	ja := ListPS5TestedOutfits("jason")
	if len(lu) != 29 || len(ja) != 8 {
		t.Fatalf("expected 29 Lucia + 8 Jason outfits, got %d + %d", len(lu), len(ja))
	}

	// Build a BlockLooks where ONLY hidden slot 6 (0xa1205245) and one listed slot (0x563e915a) are empty
	// (hidden slot appears BEFORE the listed slot to prove hidden slot is skipped!).
	recHidden := formatSavedOutfitRecordJSON(OutfitHiddenSlot, 0, 0, nil)
	recListed := formatSavedOutfitRecordJSON(savedOutfitSlotOrder[0], 0, 0, nil)
	looksJSON := fmt.Sprintf(`{"$0x3f438985":{"$0x9653b39d":{"$0x32fe6867":[`+
		`{"$key":"0x%08x","$0x6a7e136d":{"$data":"0x00000000"},"$0x05d6ce7c":[%s,%s]},`+
		`{"$key":"0x%08x","$0x6a7e136d":{"$data":"0x%08x"},"$0x05d6ce7c":[%s,%s]}`+
		`]}}}`,
		CharHashJason, recHidden, recListed,
		CharHashLucia, savedOutfitSlotOrder[0], recHidden, recListed)

	raw := makeSyntheticJSAV(t, map[uint32]string{BlockLooks: looksJSON})

	// Add Jason's first PS5-tested outfit -> must skip OutfitHiddenSlot and land in savedOutfitSlotOrder[0]!
	next, acts, err := AddSavedOutfit(raw, ja[0].ID, "jason")
	if err != nil {
		t.Fatalf("AddSavedOutfit Jason failed: %v", err)
	}
	wantSlotHex := fmt.Sprintf("0x%08x", savedOutfitSlotOrder[0])
	if !strings.Contains(strings.Join(acts, " "), wantSlotHex) {
		t.Fatalf("expected outfit placed in listed slot %s (not hidden 0xa1205245), got %v", wantSlotHex, acts)
	}
	// Clear Jason's slot back to empty
	cleared, cActs, err := ClearSavedOutfit(next, "jason", savedOutfitSlotOrder[0])
	if err != nil || len(cActs) == 0 {
		t.Fatalf("ClearSavedOutfit Jason failed: %v %v", cActs, err)
	}
	// Refusal: Lucia is wearing savedOutfitSlotOrder[0] -> ClearSavedOutfit must refuse!
	if _, _, err := ClearSavedOutfit(cleared, "lucia", savedOutfitSlotOrder[0]); err == nil {
		t.Fatal("expected ClearSavedOutfit to refuse clearing Lucia's currently worn ActiveOutfitSlot")
	}
}

func TestV20_40PoliceVariantsAnd66StandoutWeapons(t *testing.T) {
	pvs := ListPoliceVariants()
	if len(pvs) != 40 {
		t.Fatalf("expected 40 Save Garage v1.57.0 normal-spec police variants, got %d", len(pvs))
	}
	// Lookup Valiant Tempesta (PS5-tested)
	spec, ok, err := LookupNormalSpecPoliceBuild("Valiant Tempesta", "")
	if err != nil || !ok || !spec.PS5Sure || len(spec.Parts) == 0 {
		t.Fatalf("expected PS5-tested Valiant Tempesta build, got ok=%v err=%v ps5=%v parts=%d", ok, err, spec.PS5Sure, len(spec.Parts))
	}
	// Lookup slicktop variant (not PS5-tested yet -> PS5Sure == false)
	slick, okS, errS := LookupNormalSpecPoliceBuild("Police Tempesta slicktop", "")
	if errS != nil || !okS || slick.PS5Sure || len(slick.Parts) == 0 {
		t.Fatalf("expected non-PS5-tested slicktop build, got ok=%v err=%v ps5=%v parts=%d", okS, errS, slick.PS5Sure, len(slick.Parts))
	}

	// Standout weapons (66 kits)
	sws := ListStandoutWeapons()
	if len(sws) != 66 {
		t.Fatalf("expected 66 Save Garage v1.57.0 standout weapons, got %d", len(sws))
	}
	// Test adding Gil's Kalinga .50 (0x64572c77) under owned base gun for Lucia & Jason
	var gils StandoutWeaponSpec
	for _, s := range sws {
		if s.KitHash == 0x64572c77 {
			gils = s
			break
		}
	}
	if gils.KitHash == 0 {
		t.Fatal("Gil's Kalinga .50 (0x64572c77) missing from standout weapons")
	}
	ownedSlot := joaat.Hash("slotid_owned_weapons_0")
	makeCharInv := func(rootUID, gunUID int64) string {
		return fmt.Sprintf(`{`+
			`"$0xd558e4da":{"$data":[%d]},`+
			`"$0xfc8f2620":{"$0xb4bfeab1":{"$data":[%d]},"$0xc5730137":{"$data":[0]},"$0xbe8e255c":{"$data":[%d]},"$0x12ae4287":{"$data":[%d]},"$0xe3fead7a":{"$data":[1]},"$0x63b44f39":{"$data":[false]}},`+
			`"%s":{"$0xb4bfeab1":{"$data":[%d]},"$0xc5730137":{"$data":[0]},"$0xbe8e255c":{"$data":[%d]},"$0x12ae4287":{"$data":[%d]}},`+
			`"%s":{"%s":{"$data":[]},"%s":{"$data":[]}},`+
			`"$0xabb1e011":{"$data":[1,3]}`+
			`}`,
			rootUID, rootUID, ItemSPPlayer, joaat.Hash("slotid_character_0"),
			invWeaponsTableKey, gunUID, gils.GunHash, ownedSlot,
			invAwardsKey, invAwardIDsKey, invAwardCountsKey)
	}
	invJSON := fmt.Sprintf(`{"$0x3f438985":{"$0xd3f59a5e":{"$0x789bdd41":[%s,%s]}}}`, makeCharInv(100, 101), makeCharInv(200, 201))
	pedJSON := fmt.Sprintf(`{"$0x3f438985":{"$0xe528fe31":{"$0x4e97df33":%d}}}`, CharHashLucia)
	unlockJSON := fmt.Sprintf(`{"$0x3f438985":{"$0x6df5d2cf":{"$0xc17a88eb":{"$data":[%d]},"$0xd681b464":{"$data":[0]}}}}`, gils.KitHash)

	raw := makeSyntheticJSAV(t, map[uint32]string{
		BlockInventory:   invJSON,
		BlockActivePed:   pedJSON,
		BlockUnlockList0: unlockJSON,
	})

	next, acts, err := AddStandoutWeapons(raw, "0x64572c77")
	if err != nil {
		t.Fatalf("AddStandoutWeapons failed: %v", err)
	}
	if len(acts) != 2 {
		t.Fatalf("expected standout kit added for both Lucia & Jason, got %v", acts)
	}
	c, _ := jsav.Parse(next)
	invOut, _, _ := c.DecodeBlock(BlockInventory)
	for i := 0; i < 2; i++ {
		cm := invOut["$0x789bdd41"].([]any)[i].(map[string]any)
		mItems := extractUint32Data(cm["$0xfc8f2620"].(map[string]any)["$0xbe8e255c"])
		mEq := extractBoolData(cm["$0xfc8f2620"].(map[string]any)["$0x63b44f39"])
		if len(mItems) != 2 || mItems[1] != gils.KitHash {
			t.Fatalf("char %d missing standout kit 0x%08x: %x", i, gils.KitHash, mItems)
		}
		if (i == 0 && !mEq[1]) || (i == 1 && mEq[1]) {
			t.Fatalf("char %d equipped=%v (active char Lucia=0 must be equipped, inactive Jason=1 unequipped)", i, mEq[1])
		}
		awIDs := extractUint32Data(cm[invAwardsKey].(map[string]any)[invAwardIDsKey])
		if len(awIDs) != 1 || awIDs[0] != gils.AwardHash {
			t.Fatalf("char %d AwardIds=%x, want [0x%08x]", i, awIDs, gils.AwardHash)
		}
	}
	uOut, _, _ := c.DecodeBlock(BlockUnlockList0)
	if st := extractInt64Data(uOut["$0xd681b464"]); len(st) != 1 || (st[0]&15) != 15 {
		t.Fatalf("expected standout kit unlock state |= 15, got %v", st)
	}
}
