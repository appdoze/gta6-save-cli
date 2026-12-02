package gta6

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func buildRichSyntheticSave(t *testing.T) []byte {
	t.Helper()
	type blk struct {
		hash uint32
		body string
	}
	// Synthetic vehicle payload containing "RHINO 01" at len-20 (len=28, plate at 8..16)
	var blobArr bytes.Buffer
	blobArr.WriteByte('[')
	blob := make([]byte, 28)
	copy(blob[8:16], "RHINO 01")
	for i, b := range blob {
		if i > 0 {
			blobArr.WriteByte(',')
		}
		blobArr.WriteString(string([]byte{byte('0' + b/100), byte('0' + (b/10)%10), byte('0' + b%10)}))
	}
	blobArr.WriteByte(']')
	// Format cleanly without leading zeros
	blobInts := make([]int64, len(blob))
	for i, b := range blob {
		blobInts[i] = int64(b)
	}

	codeBlocks := []blk{
		{
			hash: BlockWorldClock,
			body: `{"$0x7a47cb05":{"$0x765fb4e3":{"$0x9ebbbabf":2019,"$0xbb64a995":8,"$0xdbcb068b":7,"$0xc8893d05":12,"$0xfb8c5018":18,"$0xae65d6cb":7}}}`,
		},
		{
			hash: BlockActivePed,
			body: `{"$0x7a47cb05":{"$0xe528fe31":{"$0x4e97df33":3495461279,"$0x0c928991":{"$x":-1826.731445,"$y":376.075958,"$z":2.763506},"$0x0834e1d0":85.000000,"$0x4802abf7":100.000000}}}`,
		},
		{
			hash: BlockPlayer,
			body: `{"$0x7a47cb05":{"$0x22a87829":{"$0xab1347a3":70,"$0x650b110b":2,"$0x5a51aa09":false}}}`,
		},
		{
			hash: BlockLooks,
			body: `{"$0x7a47cb05":{"$0x9653b39d":{"$0x32fe6867":[{}],"$0x5e8a4ee1":[{"$0x45b925e3":50.000000,"$0x9f8e2fa0":150.000000}]}}}`,
		},
		{
			hash: BlockFogOfWar,
			body: `{"$0x7a47cb05":{"$0x6ac593ca":{"$0x3521b964":9,"$0x31bfd061":[{"$0xbf2c8a79":1},{"$0xbf2c8a79":2}]}}}`,
		},
		{
			hash: BlockStats,
			body: `{"$0x7a47cb05":{"$0x0635cbd9":{"$0x50983a95":{"$content":"int_array","$data":[3545393521]},"$0x592f1d24":{"$content":"int_array","$data":[0,2926484514]},"$0x0d49085d":{"$0x92f37a48":{"$content":"int_array","$data":[0,0]},"$0x4d20ff5b":{"$content":"int_array","$data":[0,1]},"$0x450ce2f0":{"$content":"float_array","$data":[57.688381,81.180000]}}}}}`,
		},
		{
			hash: BlockInventory,
			body: `{"$0x7a47cb05":{"$0xd3f59a5e":{"$0x789bdd41":[` +
				`{"$0xfc8f2620":{"$0xb4bfeab1":{"$content":"int64_array","$data":[111,-8752488186468253649,222,333,444]},"$0xc5730137":{"$content":"int_array","$data":[0,0,0,0,0]},"$0xbe8e255c":{"$content":"int_array","$data":[2084597891,2084597891,2084597891,2084597891,999]},"$0x12ae4287":{"$content":"int_array","$data":[4163145158,867169743,2474250864,989608312,2953934914]},"$0xe3fead7a":{"$content":"int64_array","$data":[500,10000,1000,50000,12]}},"$0x6ebbccb1":{"$0xb4bfeab1":{"$content":"int64_array","$data":[10,20]},"$0xc5730137":{"$content":"int_array","$data":[1,1]},"$0xbe8e255c":{"$content":"int_array","$data":[1350756659,2549094281]},"$0x12ae4287":{"$content":"int_array","$data":[1,2]},"$0xd65b1f97":{"$content":"int_array","$data":[3521125486,999]}},"$0xc500ddf4":{"$0xb4bfeab1":{"$content":"int64_array","$data":[1,2,3]}}},` +
				`{"$0xfc8f2620":{"$0xb4bfeab1":{"$content":"int64_array","$data":[-8752488186468253649,555]},"$0xc5730137":{"$content":"int_array","$data":[0,0]},"$0xbe8e255c":{"$content":"int_array","$data":[2084597891,999]},"$0x12ae4287":{"$content":"int_array","$data":[4163145158,2953934914]},"$0xe3fead7a":{"$content":"int64_array","$data":[250,5]}},"$0xc500ddf4":{"$0xb4bfeab1":{"$content":"int64_array","$data":[4,5]}}}` +
				`]}}}`,
		},
		{
			hash: BlockChallenges,
			body: `{"$0x7a47cb05":{"$0x3000010d":{"$0x0d01aa6b":[{"$0xe3232852":{"$data":"0x348d4be2"},"$0x272d68ad":[{"$0x5b6d61b8":true},{"$0x5b6d61b8":false}]},{"$0xe3232852":{"$data":"0xd6d53427"},"$0x272d68ad":[{"$0x5b6d61b8":false},{"$0x5b6d61b8":false}]}]}}}`,
		},
		{
			hash: BlockToolsUnlock,
			body: `{"$0x7a47cb05":{"$0x7f587594":{"$0xc17a88eb":{"$content":"int_array","$data":[2703257467,2154924353]},"$0xd681b464":{"$content":"char_array","$data":[0,2]}}}}`,
		},
		{
			hash: BlockVehPayloads,
			body: `{"$0x7a47cb05":{"$0x7e56d644":{"$0x74b31be3":[{"$0x5405a4f4":3521125486,"$0x08ccb621":{"$content":"char_array","$data":` + formatInt64ArrayJSON(blobInts) + `}}]}}}`,
		},
	}

	tableEnd := 16 + len(codeBlocks)*20
	padHdr := (16 - (tableEnd % 16)) % 16
	jsonStart := tableEnd + padHdr

	var jsonBuf bytes.Buffer
	jsonBuf.WriteString("{\"CodeSaveBlocks\":[\r\n")
	offs := make([]uint32, len(codeBlocks))
	lens := make([]uint32, len(codeBlocks))
	for i, b := range codeBlocks {
		if i > 0 {
			jsonBuf.WriteString(",\r\n")
		}
		offs[i] = uint32(jsonStart + jsonBuf.Len())
		lens[i] = uint32(len(b.body))
		jsonBuf.WriteString(b.body)
	}
	jsonBuf.WriteString("\r\n],\r\n\"ScriptSaveBlocks\":[\r\n]\r\n}")

	var out bytes.Buffer
	out.WriteString("JSAV")
	_ = binary.Write(&out, binary.LittleEndian, uint32(3))
	_ = binary.Write(&out, binary.LittleEndian, uint32(len(codeBlocks)))
	_ = binary.Write(&out, binary.LittleEndian, uint32(0))
	for i, b := range codeBlocks {
		_ = binary.Write(&out, binary.LittleEndian, b.hash)
		_ = binary.Write(&out, binary.LittleEndian, uint32(1))
		_ = binary.Write(&out, binary.LittleEndian, uint32(0))
		_ = binary.Write(&out, binary.LittleEndian, offs[i])
		_ = binary.Write(&out, binary.LittleEndian, lens[i])
	}
	out.Write(make([]byte, padHdr))
	out.Write(jsonBuf.Bytes())
	if rem := out.Len() % 16; rem != 0 {
		out.Write(make([]byte, 16-rem))
	}
	return out.Bytes()
}

func TestAllFivePhasesEndToEnd(t *testing.T) {
	orig := buildRichSyntheticSave(t)

	// Phase 1: Inspect + Doctor
	rep, err := Inspect(orig, "synth", true)
	if err != nil {
		t.Fatalf("Inspect failed: %v", err)
	}
	if rep.Inventory.GarageVehicles != 2 || rep.Inventory.AircraftCount != 1 {
		t.Fatalf("unexpected garage: %+v", rep.Inventory)
	}
	if rep.Inventory.Vehicles[0].Plate != "RHINO 01" {
		t.Fatalf("expected plate RHINO 01, got %q", rep.Inventory.Vehicles[0].Plate)
	}
	if len(rep.Doctor.DuplicateInventoryUIDs) != 1 {
		t.Fatalf("expected 1 dup UID, got %+v", rep.Doctor)
	}

	// Phase 5 Recipe running Phase 1–5 operations in one chained pass
	v100 := 100.0
	v150 := 150.0
	vRel := int64(100)
	vCash := int64(19999)
	rec := &Recipe{
		Name:          "all-phases",
		DoctorRepairs: []string{"uids"},
		Money:         &MoneyEdit{LuciaCash: &vCash, MaxAll: true},
		Player:        &PlayerEdit{ActiveCharacter: "jason", Health: &v100, VestArmour: &v150, Relationship: &vRel},
		World:         &WorldRecipe{Time: "23:59:59", Date: "2026-12-02", Teleport: "downtown"},
		UnlockSets:    []string{"cheats"},
		Armory:        &ArmoryEdit{RefillAmmoCap: 500, GrantAllTools: true},
		RemoveAir:     true,
		Plates:        map[int]string{0: "GTA6LAB"},
		Completion:    &CompletionEdit{OverallPercent: &v100, StoryPercent: &v100},
	}

	edited, acts, err := ApplyRecipe(orig, rec)
	if err != nil {
		t.Fatalf("ApplyRecipe failed: %v", err)
	}
	if len(acts) < 8 {
		t.Fatalf("expected >=8 recipe actions, got %v", acts)
	}

	// Verify all post-edit state
	after, err := Inspect(edited, "after", true)
	if err != nil {
		t.Fatalf("Inspect after failed: %v", err)
	}
	if len(after.Doctor.DuplicateInventoryUIDs) != 0 {
		t.Fatalf("expected dup UIDs repaired, got %+v", after.Doctor.DuplicateInventoryUIDs)
	}
	if after.ActiveCharacter != "Jason" {
		t.Fatalf("expected Jason, got %q", after.ActiveCharacter)
	}
	if after.WorldClock != "2026-12-02 23:59:59" {
		t.Fatalf("unexpected clock %q", after.WorldClock)
	}
	if after.Money.LuciaCash != 19999 || after.Money.JasonCash != 20000 || after.Money.FamilySavings != 1005000 || after.Money.Bank != 1500000 {
		t.Fatalf("unexpected money after: %+v", after.Money)
	}
	if after.Inventory.GarageVehicles != 1 || after.Inventory.AircraftCount != 0 {
		t.Fatalf("expected aircraft removed leaving 1 vehicle, got %+v", after.Inventory)
	}
	if after.Inventory.Vehicles[0].Plate != "GTA6LAB" {
		t.Fatalf("expected plate GTA6LAB, got %q", after.Inventory.Vehicles[0].Plate)
	}
	if *after.Completion.OverallPercent != 100.0 || *after.Completion.StoryPercent != 100.0 {
		t.Fatalf("expected 100/100 completion, got %+v", after.Completion)
	}
	if after.HealthStat.Armour != 150.0 {
		t.Fatalf("expected vest armour 150, got %+v", after.HealthStat)
	}
	if after.Challenges[1].Done != 2 {
		t.Fatalf("expected cheats unlocked 2/2, got %+v", after.Challenges[1])
	}

	// Phase 1 Diff
	d, err := Diff(orig, edited, "before", "after")
	if err != nil || d.Identical || len(d.VehiclesRemoved) != 1 {
		t.Fatalf("unexpected diff: %+v err=%v", d, err)
	}

	// Phase 4 Donor Export + Transplant
	donorCar, err := ExportVehicleDonor(edited, 0)
	if err != nil || donorCar.Plate != "GTA6LAB" {
		t.Fatalf("ExportVehicleDonor failed: %+v err=%v", donorCar, err)
	}
	transplanted, tActs, err := Transplant(edited, orig, []string{"clock", "challenges"})
	if err != nil || len(tActs) != 2 {
		t.Fatalf("Transplant failed: acts=%v err=%v", tActs, err)
	}
	tRep, err := Inspect(transplanted, "trans", false)
	if err != nil || tRep.WorldClock != "2026-12-02 23:59:59" {
		t.Fatalf("Transplant verify failed: %+v err=%v", tRep, err)
	}

	// Phase 3 Wardrobe inspect
	wRep, err := InspectWardrobe(edited, "after")
	if err != nil || wRep.OutfitSlots != 1 || wRep.ActiveArmour != 150.0 {
		t.Fatalf("InspectWardrobe failed: %+v err=%v", wRep, err)
	}
}

func TestV13FogConsumablesGarageAddAndPresets(t *testing.T) {
	orig := buildRichSyntheticSave(t)

	// 1. RevealAllFog
	regions := []FogRegionInput{
		{Hash: 1, Kind: "cell"},
		{Hash: 0x19d17b17, Kind: "named"},
		{Hash: 3191252, Kind: "cell"},
	}
	fogged, fActs, err := RevealAllFog(orig, regions)
	if err != nil || len(fActs) != 1 {
		t.Fatalf("RevealAllFog failed: acts=%v err=%v", fActs, err)
	}
	fRep, _ := Inspect(fogged, "fog", false)
	if fRep.FogOfWar.DiscoveredRegions != 4 {
		t.Fatalf("expected 4 fog regions, got %d", fRep.FogOfWar.DiscoveredRegions)
	}

	// 2. MaxConsumables (inserts all 8 for Lucia & Jason!)
	consSave, cActs, err := MaxConsumables(fogged, DefaultConsumables)
	if err != nil || len(cActs) != 2 {
		t.Fatalf("MaxConsumables failed: acts=%v err=%v", cActs, err)
	}

	// 3. AddStockVehicle (aircraft rejected by default, PS5-confirmed car succeeds!)
	if _, _, err := AddStockVehicle(consSave, StockVehicleInput{ModelHash: 0x609e6002, Name: "Mallard", Aircraft: true, PS5Sure: true}, false, false); err == nil {
		t.Fatal("expected aircraft add refused without --allow-aircraft")
	}
	withCar, msg, err := AddStockVehicle(consSave, StockVehicleInput{ModelHash: 0x00abb0c0, Name: "Carbon RS", Aircraft: false, PS5Sure: true}, false, false)
	if err != nil || msg == "" {
		t.Fatalf("AddStockVehicle failed: msg=%q err=%v", msg, err)
	}
	carRep, _ := Inspect(withCar, "withCar", true)
	if carRep.Inventory.GarageVehicles != 3 {
		t.Fatalf("expected 3 garage vehicles, got %d", carRep.Inventory.GarageVehicles)
	}

	// 4. Donor export + import round-trip
	donor, err := ExportVehicleDonor(withCar, 0)
	if err != nil {
		t.Fatal(err)
	}
	imported, _, err := ImportVehicleDonor(withCar, donor, false)
	if err != nil {
		t.Fatalf("ImportVehicleDonor failed: %v", err)
	}
	impRep, _ := Inspect(imported, "imp", false)
	if impRep.Inventory.GarageVehicles != 4 {
		t.Fatalf("expected 4 vehicles after donor import, got %d", impRep.Inventory.GarageVehicles)
	}

	// 5. Built-in 100pct and modded-mega presets
	p100, pActs, err := ApplyPreset(orig, "100pct", PresetOptions{FogRegions: regions})
	if err != nil || len(pActs) < 5 {
		t.Fatalf("100pct preset failed: acts=%v err=%v", pActs, err)
	}
	r100, _ := Inspect(p100, "100pct", false)
	if *r100.Completion.OverallPercent != 100 || r100.Challenges[0].Done != 2 || r100.Challenges[1].Done != 0 {
		t.Fatalf("100pct should unlock achievements (2/2) without forcing cheats (0/2): %+v", r100.Challenges)
	}

	pMega, mActs, err := ApplyPreset(orig, "modded-mega", PresetOptions{FogRegions: regions, Consumables: DefaultConsumables})
	if err != nil || len(mActs) < 8 {
		t.Fatalf("modded-mega preset failed: acts=%v err=%v", mActs, err)
	}
	rMega, _ := Inspect(pMega, "mega", false)
	if rMega.Challenges[1].Done != 2 || rMega.Inventory.AircraftCount != 0 || rMega.Money.LuciaCash != MaxPocketCash {
		t.Fatalf("modded-mega verify failed: ch=%+v inv=%+v mon=%+v", rMega.Challenges, rMega.Inventory, rMega.Money)
	}
}
