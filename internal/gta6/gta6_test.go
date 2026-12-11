package gta6

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"os"
	"path/filepath"
	"testing"

	"gta6-save-cli/internal/joaat"
	"gta6-save-cli/internal/jsav"
)

// makeValidVehicleBlob builds a real Rockstar TLV vehicle customisation payload:
// header(38) + partsSize(4+0*4=4) + Tag 7 (8-byte plate) + optional extra trailing Tag 9 (like street-saved cars) + Terminator(0xffffffff).
func makeValidVehicleBlob(plate string, extraTrailingSection bool) ([]byte, uint32) {
	padded := fmt.Sprintf("%-8s", plate)
	var body bytes.Buffer
	// 38-byte header (size patched at end)
	hdr := make([]byte, 38)
	binary.LittleEndian.PutUint32(hdr[4:8], 0)
	binary.LittleEndian.PutUint32(hdr[8:12], 10)
	binary.LittleEndian.PutUint32(hdr[12:16], 1)
	binary.LittleEndian.PutUint32(hdr[26:30], 1)
	binary.LittleEndian.PutUint32(hdr[30:34], 4) // partsSize = 4 + 0*4
	body.Write(hdr)
	// partsCount = 0 (at offset 38..42)
	_ = binary.Write(&body, binary.LittleEndian, uint32(0))
	// Tag 7 (plate, length 8)
	_ = binary.Write(&body, binary.LittleEndian, uint32(7))
	_ = binary.Write(&body, binary.LittleEndian, uint32(8))
	_ = binary.Write(&body, binary.LittleEndian, uint32(0))
	body.WriteString(padded[:8])
	// Optional extra section after Tag 7 (street-saved cars carry extra sections so plate is NOT at len-20!)
	if extraTrailingSection {
		_ = binary.Write(&body, binary.LittleEndian, uint32(9))
		_ = binary.Write(&body, binary.LittleEndian, uint32(16))
		_ = binary.Write(&body, binary.LittleEndian, uint32(0))
		body.Write(bytes.Repeat([]byte{0x41}, 16))
	}
	// Terminator tag 0xffffffff (12 bytes)
	_ = binary.Write(&body, binary.LittleEndian, uint32(0xffffffff))
	_ = binary.Write(&body, binary.LittleEndian, uint32(0))
	_ = binary.Write(&body, binary.LittleEndian, uint32(0))

	b := body.Bytes()
	binary.LittleEndian.PutUint32(b[0:4], uint32(len(b)))
	return b, crc32.ChecksumIEEE(b)
}

func blobToInt64s(b []byte) []int64 {
	out := make([]int64, len(b))
	for i, x := range b {
		out[i] = int64(x)
	}
	return out
}

func buildRichSyntheticSave(t *testing.T) []byte {
	t.Helper()
	type blk struct {
		hash   uint32
		script bool
		body   string
	}
	rhinoBlob, rhinoCRC := makeValidVehicleBlob("RHINO 01", true) // extra trailing section tests street-saved TLV!
	lazerBlob, lazerCRC := makeValidVehicleBlob("LAZER 99", false)

	ammoPistol := joaat.Hash("ammo_pistol")
	ammoRPG := joaat.Hash("ammo_launched_rpg")
	slotVeh0 := joaat.Hash("slotid_vehicle_0")
	slotVeh1 := joaat.Hash("slotid_vehicle_1")

	// Lucia inv[0]:
	//   table 1 ($0xfc8f2620): 6 rows (0=cash, 1=bank, 2=savings5k, 3=savings1m, 4=ammo_pistol, 5=child part parented to lazer UID 20!)
	//   table 2 ($0x6ebbccb1): 2 rows (0=Rhino UID 10 payload 0x11111111, 1=Lazer UID 20 payload 0x22222222)
	//   table 3 ($0xc500ddf4): 3 rows (UIDs 1001, 1002, 1003)
	//   parent register $0xd558e4da: [111, 20] -> index 0=root UID 111, index 1=Lazer UID 20
	//   master index $0xabb1e011: 6 rows of table 1 (1,17,33,49,65,81) + 2 rows of table 2 (2,18) + 3 rows of table 3 (3,19,35) = 11 entries
	// Jason inv[1]:
	//   table 1 ($0xfc8f2620): 2 rows (0=dup UID -8752488186468253649 cash, 1=ammo_rpg parented to register[0] == -8752488186468253649!)
	//   table 3 ($0xc500ddf4): 2 rows (UIDs 2001, 2002)
	//   parent register $0xd558e4da: [-8752488186468253649]
	//   master index $0xabb1e011: [1, 17, 3, 19]
	invJSON := fmt.Sprintf(`{"$0x7a47cb05":{"$0xd3f59a5e":{"$0x789bdd41":[`+
		`{"$0xd558e4da":{"$content":"int64_array","$data":[111,20,90001]},"$0xabb1e011":{"$content":"int_array","$data":[1,17,33,49,65,81,2,18,3,19,35,5]},`+
		`"$0xfc8f2620":{"$0xb4bfeab1":{"$content":"int64_array","$data":[111,-8752488186468253649,222,333,444,445]},"$0xc5730137":{"$content":"int_array","$data":[0,0,0,0,0,1]},"$0xbe8e255c":{"$content":"int_array","$data":[2084597891,2084597891,2084597891,2084597891,%d,777]},"$0x12ae4287":{"$content":"int_array","$data":[4163145158,867169743,2474250864,989608312,2953934914,12345]},"$0xe3fead7a":{"$content":"int64_array","$data":[500,10000,1000,50000,12,1]},"$0x63b44f39":[false,false,false,false,false,false]},`+
		`"$0x6ebbccb1":{"$0xb4bfeab1":{"$content":"int64_array","$data":[10,20]},"$0xc5730137":{"$content":"int_array","$data":[0,0]},"$0xbe8e255c":{"$content":"int_array","$data":[1350756659,2549094281]},"$0x12ae4287":{"$content":"int_array","$data":[%d,%d]},"$0xd65b1f97":{"$content":"int_array","$data":[286331153,572662306]},"$0x28ce0fff":{"$content":"int_array","$data":[48,48]},"$0x851442d9":{"$content":"int_array","$data":[1001,1002]},"$0x63b44f39":[false,false],"$0x953769aa":[true,true]},`+
		`"$0xc500ddf4":{"$0xb4bfeab1":{"$content":"int64_array","$data":[1001,1002,1003]},"$0xc5730137":{"$content":"int_array","$data":[0,0,0]}},`+
		`"$0x1085013f":{"$0xb4bfeab1":{"$content":"int64_array","$data":[90001]},"$0xc5730137":{"$content":"int_array","$data":[2]},"$0xbe8e255c":{"$content":"int_array","$data":[%d]},"$0x12ae4287":{"$content":"int_array","$data":[%d]}}},`+
		`{"$0xd558e4da":{"$content":"int64_array","$data":[-8752488186468253649,90002]},"$0xabb1e011":{"$content":"int_array","$data":[1,17,3,19,5]},`+
		`"$0xfc8f2620":{"$0xb4bfeab1":{"$content":"int64_array","$data":[-8752488186468253649,555]},"$0xc5730137":{"$content":"int_array","$data":[0,0]},"$0xbe8e255c":{"$content":"int_array","$data":[2084597891,%d]},"$0x12ae4287":{"$content":"int_array","$data":[4163145158,2953934914]},"$0xe3fead7a":{"$content":"int64_array","$data":[250,1]},"$0x63b44f39":[false,false]},`+
		`"$0xc500ddf4":{"$0xb4bfeab1":{"$content":"int64_array","$data":[2001,2002]},"$0xc5730137":{"$content":"int_array","$data":[0,0]}},`+
		`"$0x1085013f":{"$0xb4bfeab1":{"$content":"int64_array","$data":[90002]},"$0xc5730137":{"$content":"int_array","$data":[1]},"$0xbe8e255c":{"$content":"int_array","$data":[%d]},"$0x12ae4287":{"$content":"int_array","$data":[%d]}}}`+
		`]}}}`, ammoPistol, slotVeh0, slotVeh1, itemCharacterRoot, slotCharacterRoot[0], ammoRPG, itemCharacterRoot, slotCharacterRoot[1])

	paramKey := "$" + joaat.FormatHex(joaat.Hash("pSaveParam"))
	blocks := []blk{
		{
			hash: BlockWorldClock,
			body: `{"$0x7a47cb05":{"$0x765fb4e3":{"$0x9ebbbabf":2019,"$0xbb64a995":8,"$0xdbcb068b":7,"$0xc8893d05":12,"$0xfb8c5018":18,"$0xae65d6cb":7}}}`,
		},
		{
			hash: BlockWorldPersist,
			body: `{"$0x7a47cb05":{"$0x5399d3f4":{"$0x9ebbbabf":2019,"$0xbb64a995":8,"$0xdbcb068b":7,"$0xc8893d05":12,"$0xfb8c5018":18,"$0xae65d6cb":7}}}`,
		},
		{
			hash: BlockActivePed,
			body: `{"$0x7a47cb05":{"$0xe528fe31":{"$0x4e97df33":3495461279,"$0x0c928991":{"$x":-1826.731445,"$y":376.075958,"$z":2.763506},"$0x0834e1d0":250.000000,"$0x4802abf7":100.000000}}}`,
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
			body: `{"$0x7a47cb05":{"$0x6ac593ca":{"$0x3521b964":9,"$0x31bfd061":[{"$0xbf2c8a79":1,"$0x9e96c714":1},{"$0xbf2c8a79":2,"$0x9e96c714":1}]}}}`,
		},
		{
			hash: BlockStats,
			body: `{"$0x7a47cb05":{"$0x0635cbd9":{"$0x50983a95":{"$content":"int_array","$data":[3545393521]},"$0x592f1d24":{"$content":"int_array","$data":[0,2926484514]},"$0x0d49085d":{"$0x92f37a48":{"$content":"int_array","$data":[0,0]},"$0x4d20ff5b":{"$content":"int_array","$data":[0,1]},"$0x450ce2f0":{"$content":"float_array","$data":[57.688381,81.180000]}}}}}`,
		},
		{
			hash: BlockInventory,
			body: invJSON,
		},
		{
			hash: BlockChallenges,
			body: fmt.Sprintf(`{"$0x7a47cb05":{"$0x3000010d":{"$0x0d01aa6b":[{"$0xe3232852":{"$data":"0x348d4be2"},"$0x272d68ad":[{"$0x5b6d61b8":true,"%s":{"$type":"0x209f39e2"}},{"$0x5b6d61b8":false,"%s":{"$type":"0x11111111"}}]},{"$0xe3232852":{"$data":"0xd6d53427"},"$0x272d68ad":[{"$0x5b6d61b8":false,"%s":{"$type":"0x22222222"}},{"$0x5b6d61b8":false,"%s":{"$type":"0x33333333"}}]}]}}}`, paramKey, paramKey, paramKey, paramKey),
		},
		{
			hash: BlockUnlockList0,
			body: fmt.Sprintf(`{"$0x7a47cb05":{"$0x6df5d2cf":{"$0xc17a88eb":{"$content":"int_array","$data":[%d,%d]},"$0xd681b464":{"$content":"char_array","$data":[0,0]}}}}`, KnownCheatUnlockIDs[0], KnownCheatUnlockIDs[1]),
		},
		{
			hash: BlockToolsUnlock,
			body: fmt.Sprintf(`{"$0x7a47cb05":{"$0x7f587594":{"$0xc17a88eb":{"$content":"int_array","$data":[%d,%d,%d]},"$0xd681b464":{"$content":"char_array","$data":[0,2,0]}}}}`, KnownTools[0].Hash, KnownTools[4].Hash, KnownCheatUnlockIDs[2]),
		},
		{
			hash: BlockVehPayloads,
			body: fmt.Sprintf(`{"$0x7a47cb05":{"$0x7e56d644":{"$0x74b31be3":[{"$0x1b60404d":286331153,"$0x5405a4f4":%d,"$0x08ccb621":{"$content":"char_array","$data":%s}},{"$0x1b60404d":572662306,"$0x5405a4f4":%d,"$0x08ccb621":{"$content":"char_array","$data":%s}}]}}}`,
				rhinoCRC, formatInt64ArrayJSON(blobToInt64s(rhinoBlob)),
				lazerCRC, formatInt64ArrayJSON(blobToInt64s(lazerBlob))),
		},
		{
			hash:   BlockInitialSpawn,
			script: true,
			body:   `{"$0x24d043f2":{"$0xec2a7ce9":{"$0x45a134ec":{"$0xdee94c27":{"$0x72f469e2":-799506017,"$0x98775f68":1567858687}}}}}`,
		},
	}

	var codeCount, scriptCount int
	for _, b := range blocks {
		if b.script {
			scriptCount++
		} else {
			codeCount++
		}
	}
	tableEnd := 16 + len(blocks)*20
	padHdr := (16 - (tableEnd % 16)) % 16
	jsonStart := tableEnd + padHdr

	var jsonBuf bytes.Buffer
	jsonBuf.WriteString("{\"CodeSaveBlocks\":[\r\n")
	offs := make([]uint32, len(blocks))
	lens := make([]uint32, len(blocks))
	firstCode := true
	firstScript := true
	for i, b := range blocks {
		if b.script {
			if firstScript {
				jsonBuf.WriteString("\r\n],\r\n\"ScriptSaveBlocks\":[\r\n")
				firstScript = false
			} else {
				jsonBuf.WriteString(",\r\n")
			}
		} else {
			if !firstCode {
				jsonBuf.WriteString(",\r\n")
			}
			firstCode = false
		}
		offs[i] = uint32(jsonStart + jsonBuf.Len())
		lens[i] = uint32(len(b.body))
		jsonBuf.WriteString(b.body)
	}
	if firstScript {
		jsonBuf.WriteString("\r\n],\r\n\"ScriptSaveBlocks\":[\r\n")
	}
	jsonBuf.WriteString("\r\n]\r\n}")

	var out bytes.Buffer
	out.WriteString("JSAV")
	_ = binary.Write(&out, binary.LittleEndian, uint32(3))
	_ = binary.Write(&out, binary.LittleEndian, uint32(codeCount))
	_ = binary.Write(&out, binary.LittleEndian, uint32(scriptCount))
	for i, b := range blocks {
		_ = binary.Write(&out, binary.LittleEndian, b.hash)
		_ = binary.Write(&out, binary.LittleEndian, uint32(1))
		_ = binary.Write(&out, binary.LittleEndian, uint32(0))
		_ = binary.Write(&out, binary.LittleEndian, offs[i])
		_ = binary.Write(&out, binary.LittleEndian, lens[i])
	}
	out.Write(make([]byte, padHdr))
	out.Write(jsonBuf.Bytes())
	// Always at least 1 NUL byte before 16-byte alignment
	out.WriteByte(0)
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
	v250 := 250.0
	v150 := 150.0
	v100 := 100.0
	vRel := int64(100)
	vCash := int64(19999)
	rec := &Recipe{
		Name:          "all-phases",
		DoctorRepairs: []string{"uids"},
		Money:         &MoneyEdit{LuciaCash: &vCash, MaxAll: true},
		Player:        &PlayerEdit{ActiveCharacter: "jason", Health: &v250, VestArmour: &v150, Relationship: &vRel},
		World:         &WorldRecipe{Time: "23:59:59", Date: "2026-12-02", Teleport: "downtown"},
		UnlockSets:    []string{"cheats"},
		Armory:        &ArmoryEdit{RefillSafeAmmo: true, GrantAllTools: true},
		RemoveAir:     true,
		Plates:        map[int]string{0: "GTA  LAB"},
		Completion:    &CompletionEdit{OverallPercent: &v100, StoryPercent: &v100},
	}

	edited, acts, err := ApplyRecipe(orig, rec)
	if err != nil {
		t.Fatalf("ApplyRecipe failed: %v", err)
	}
	if len(acts) < 8 {
		t.Fatalf("expected >=8 recipe actions, got %v", acts)
	}

	// Verify all post-edit state + ZERO doctor issues!
	after, err := Inspect(edited, "after", true)
	if err != nil {
		t.Fatalf("Inspect after failed: %v", err)
	}
	if len(after.Doctor.Issues) != 0 {
		t.Fatalf("expected ZERO doctor issues after full recipe, got %+v", after.Doctor.Issues)
	}
	if after.ActiveCharacter != "Jason" || after.HealthStat.Health != 250.0 {
		t.Fatalf("expected Jason hp=250, got char=%q hp=%+v", after.ActiveCharacter, after.HealthStat)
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
	if after.Inventory.Vehicles[0].Plate != "GTA  LAB" {
		t.Fatalf("expected plate GTA  LAB, got %q", after.Inventory.Vehicles[0].Plate)
	}

	// Verify removed aircraft's payload was ALSO removed from 0x7e56d644 AND Rhino's CRC32 was updated!
	cAfter, _ := jsav.Parse(edited)
	pBody, _, _ := cAfter.DecodeBlock(BlockVehPayloads)
	pList := pBody["$0x74b31be3"].([]any)
	if len(pList) != 1 {
		t.Fatalf("expected 1 vehicle payload after removing Lazer, got %d", len(pList))
	}
	rhinoElem := pList[0].(map[string]any)
	blobInts := extractInt64Data(rhinoElem["$0x08ccb621"])
	blob := make([]byte, len(blobInts))
	for i, v := range blobInts {
		blob[i] = byte(v & 0xff)
	}
	gotCRC, _ := asUint32(rhinoElem["$0x5405a4f4"])
	if gotCRC != crc32.ChecksumIEEE(blob) {
		t.Fatalf("plate edit CRC32 mismatch: got 0x%08x want 0x%08x", gotCRC, crc32.ChecksumIEEE(blob))
	}

	// Verify Persistence clock mirror & ScriptInitialSpawn clock + active char mirrors were synced!
	persBody, _, _ := cAfter.DecodeBlock(BlockWorldPersist)
	if hr, _ := asInt64(persBody["$0xc8893d05"]); hr != 23 {
		t.Fatalf("Persistence clock mirror not synced: hour=%d", hr)
	}
	spawnBody, _, _ := cAfter.DecodeBlock(BlockInitialSpawn)
	spawnData := spawnBody["$0x45a134ec"].(map[string]any)["$0xdee94c27"].(map[string]any)
	if spChar, _ := asUint32(spawnData["$0x72f469e2"]); spChar != CharHashJason {
		t.Fatalf("ScriptInitialSpawn active char mirror not synced: got 0x%08x", spChar)
	}

	// Verify cheat unlock bit 2 was actually set in BOTH 0x6df5d2cf and 0x7f587594!
	for _, blkH := range []uint32{BlockUnlockList0, BlockToolsUnlock} {
		ub, _, _ := cAfter.DecodeBlock(blkH)
		states := extractInt64Data(ub["$0xd681b464"])
		for i, st := range states {
			if (st & 2) == 0 {
				t.Fatalf("expected bit 2 unlocked in 0x%08x[%d], got %d", blkH, i, st)
			}
		}
	}

	// Verify per-ammo safe caps (pistol=100, RPG=5 — NOT 999!)
	invAfter, _, _ := cAfter.DecodeBlock(BlockInventory)
	c0 := invAfter["$0x789bdd41"].([]any)[0].(map[string]any)["$0xfc8f2620"].(map[string]any)
	c1 := invAfter["$0x789bdd41"].([]any)[1].(map[string]any)["$0xfc8f2620"].(map[string]any)
	amts0 := extractInt64Data(c0["$0xe3fead7a"])
	amts1 := extractInt64Data(c1["$0xe3fead7a"])
	// Note: row 5 of Lucia (child part of removed Lazer!) must ALSO have been deleted, leaving 5 rows!
	if len(amts0) != 5 {
		t.Fatalf("expected Lazer child part row removed from Lucia $0xfc8f2620 (len 5), got len %d", len(amts0))
	}
	if amts0[4] != 100 || amts1[1] != 5 {
		t.Fatalf("expected PS5-safe ammo caps pistol=100 rpg=5, got pistol=%d rpg=%d", amts0[4], amts1[1])
	}

	// Phase 1 Diff
	d, err := Diff(orig, edited, "before", "after")
	if err != nil || d.Identical || len(d.VehiclesRemoved) != 1 {
		t.Fatalf("unexpected diff: %+v err=%v", d, err)
	}

	// Phase 4 Donor Export + Transplant
	donorCar, err := ExportVehicleDonor(edited, 0)
	if err != nil || donorCar.Plate != "GTA  LAB" {
		t.Fatalf("ExportVehicleDonor failed: %+v err=%v", donorCar, err)
	}
	transplanted, tActs, err := Transplant(edited, orig, []string{"clock", "challenges"})
	if err != nil || len(tActs) < 3 {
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

	// 2. MaxConsumables (inserts all 8 for Lucia & Jason AND registers all in $0xabb1e011!)
	consSave, cActs, err := MaxConsumables(fogged, DefaultConsumables)
	if err != nil || len(cActs) != 2 {
		t.Fatalf("MaxConsumables failed: acts=%v err=%v", cActs, err)
	}
	if doc, err := RunDoctor(consSave); err != nil {
		t.Fatal(err)
	} else {
		for _, iss := range doc.Issues {
			if iss.Severity == "error" {
				t.Fatalf("MaxConsumables broke inventory integrity: %+v", iss)
			}
		}
	}

	// 3. AddStockVehicle (aircraft rejected, free slotid_vehicle_2 picked, ItemHash used!)
	if _, _, err := AddStockVehicle(consSave, StockVehicleInput{ModelHash: 0x76a6c58c, Name: "015A", Aircraft: false, PS5Sure: true}, false, false); err == nil {
		t.Fatal("expected aircraft 015A refused via RiskyAircraftModels even if Aircraft flag false")
	}
	withCar, msg, err := AddStockVehicle(consSave, StockVehicleInput{
		ModelHash: 0x00abb0c0,
		ItemHash:  0x12345678,
		SpecHash:  0xdeadbeef,
		Parts:     []uint32{0x11111111, 0x22222222},
		Name:      "Carbon RS",
		Aircraft:  false,
		PS5Sure:   true,
	}, false, false)
	if err != nil || msg == "" {
		t.Fatalf("AddStockVehicle failed: msg=%q err=%v", msg, err)
	}
	carRep, _ := Inspect(withCar, "withCar", true)
	if carRep.Inventory.GarageVehicles != 3 {
		t.Fatalf("expected 3 garage vehicles, got %d", carRep.Inventory.GarageVehicles)
	}
	if carRep.Inventory.Vehicles[2].ModelHash != "0x12345678" {
		t.Fatalf("expected ItemHash 0x12345678 written, got %s", carRep.Inventory.Vehicles[2].ModelHash)
	}
	wantSlot2 := fmt.Sprintf("0x%08x", joaat.Hash("slotid_vehicle_2"))
	if carRep.Inventory.Vehicles[2].SlotHash != wantSlot2 {
		t.Fatalf("expected unused slotid_vehicle_2 (%s), got %s", wantSlot2, carRep.Inventory.Vehicles[2].SlotHash)
	}

	// 4. Donor export + import round-trip (must mint fresh non-colliding payload ID + free slot + zero errors!)
	donor, err := ExportVehicleDonor(withCar, 0)
	if err != nil {
		t.Fatal(err)
	}
	imported, _, err := ImportVehicleDonor(withCar, donor, false)
	if err != nil {
		t.Fatalf("ImportVehicleDonor failed: %v", err)
	}
	impRep, _ := Inspect(imported, "imp", true)
	if impRep.Inventory.GarageVehicles != 4 {
		t.Fatalf("expected 4 vehicles after donor import, got %d", impRep.Inventory.GarageVehicles)
	}
	if impRep.Inventory.Vehicles[3].SlotHash == impRep.Inventory.Vehicles[0].SlotHash {
		t.Fatalf("ImportVehicleDonor collided on vehicle slot %s", impRep.Inventory.Vehicles[3].SlotHash)
	}
	for _, iss := range impRep.Doctor.Issues {
		if iss.Severity == "error" {
			t.Fatalf("ImportVehicleDonor caused error: %+v", iss)
		}
	}

	// 5. Empty garage AddStockVehicle must succeed with zero integrity errors!
	emptyGarage, _, err := RemoveVehicles(orig, []int{0, 1})
	if err != nil {
		t.Fatalf("RemoveVehicles(all) failed: %v", err)
	}
	reAdded, _, err := AddStockVehicle(emptyGarage, StockVehicleInput{
		ModelHash: 0x00abb0c0,
		ItemHash:  0x12345678,
		SpecHash:  0xdeadbeef,
		Parts:     []uint32{0x11111111, 0x22222222},
		Name:      "Carbon RS",
		PS5Sure:   true,
	}, false, false)
	if err != nil {
		t.Fatalf("AddStockVehicle on empty garage failed: %v", err)
	}
	reRep, _ := Inspect(reAdded, "empty-add", true)
	if reRep.Inventory.GarageVehicles != 1 {
		t.Fatalf("expected 1 vehicle after adding to empty garage, got %d", reRep.Inventory.GarageVehicles)
	}
	for _, iss := range reRep.Doctor.Issues {
		if iss.Severity == "error" {
			t.Fatalf("AddStockVehicle on empty garage caused doctor error: %+v", iss)
		}
	}

	// 6. Built-in 100pct and modded-mega presets must preserve health 250 and NEVER lower rel level 4 to 3!
	lvl4 := int64(4)
	withLvl4, _, err := EditPlayer(orig, PlayerEdit{RelLevel: &lvl4})
	if err != nil {
		t.Fatal(err)
	}
	pMega, mActs, err := ApplyPreset(withLvl4, "modded-mega", PresetOptions{FogRegions: regions, Consumables: DefaultConsumables})
	if err != nil || len(mActs) < 8 {
		t.Fatalf("modded-mega preset failed: acts=%v err=%v", mActs, err)
	}
	rMega, _ := Inspect(pMega, "mega", false)
	if len(rMega.Doctor.Issues) != 0 {
		t.Fatalf("expected ZERO doctor issues after modded-mega preset, got %+v", rMega.Doctor.Issues)
	}
	if rMega.HealthStat.Health != 250.0 {
		t.Fatalf("modded-mega dropped health from 250 to %.2f", rMega.HealthStat.Health)
	}
	if rMega.Relationship.Level != 4 {
		t.Fatalf("modded-mega lowered relationship level 4 to %d", rMega.Relationship.Level)
	}
}

func TestAuditEdgeCasesMoneyTyposAndParentLinks(t *testing.T) {
	orig := buildRichSyntheticSave(t)

	// 1. Typo rejection on repair, cheats, and recipe unknown fields
	if _, _, err := Repair(orig, []string{"uidz"}); err == nil {
		t.Fatal("expected error for unknown repair 'uidz'")
	}
	if _, _, err := UnlockChallengeSet(orig, []string{"cheatzz"}); err == nil {
		t.Fatal("expected error for unknown challenge set 'cheatzz'")
	}
	badRecPath := filepath.Join(t.TempDir(), "bad_recipe.json")
	_ = os.WriteFile(badRecPath, []byte(`{"moneys":{"max":true}}`), 0o600)
	if _, err := LoadRecipe(badRecPath); err == nil {
		t.Fatal("expected LoadRecipe to reject unknown JSON field 'moneys'")
	}

	// 2. money --max must NEVER lower an existing $2,000,000 bank row to $1,700,000!
	c, _ := jsav.Parse(orig)
	blk, _ := c.BlockBytes(BlockInventory)
	ent, _ := c.ResolveBlock("0xd3f59a5e")
	// Raise Lucia's bank row (idx 1) to 2,000,000
	p := jsav.ExpandBlockPath(ent, blk, "$0x789bdd41.0.$0xfc8f2620.$0xe3fead7a.$data.1")
	nb, _, _, err := jsav.EditJSONPath(blk, p, "2000000", false)
	if err != nil {
		t.Fatal(err)
	}
	richSave, err := c.ReplaceBlocks(map[uint32][]byte{BlockInventory: nb})
	if err != nil {
		t.Fatal(err)
	}
	afterMax, _, err := EditMoney(richSave, MoneyEdit{MaxAll: true})
	if err != nil {
		t.Fatal(err)
	}
	rep, _ := Inspect(afterMax, "rich", false)
	if rep.Money.Bank < 2000000 {
		t.Fatalf("money --max lowered $2,000,000 bank to $%d!", rep.Money.Bank)
	}

	// 3. Repair("uids") MUST update Jason's $0xd558e4da parent register so Jason's child items keep their parent!
	repaired, _, err := Repair(orig, []string{"uids"})
	if err != nil {
		t.Fatal(err)
	}
	cRep, _ := jsav.Parse(repaired)
	invRep, _, _ := cRep.DecodeBlock(BlockInventory)
	jason := invRep["$0x789bdd41"].([]any)[1].(map[string]any)
	jasonUID0 := extractInt64Data(jason["$0xfc8f2620"].(map[string]any)["$0xb4bfeab1"])[0]
	jasonReg0 := extractInt64Data(jason["$0xd558e4da"])[0]
	if jasonReg0 != jasonUID0 {
		t.Fatalf("Repair(uids) broke Jason parent register link: uid0=%d reg0=%d", jasonUID0, jasonReg0)
	}
}

func TestBlueprintV15Upgrades(t *testing.T) {
	// Verify 62 cheats (including Super Jump 0x5469bc9c) and 889 fog total
	if len(KnownCheatUnlockIDs) != 62 {
		t.Fatalf("expected 62 KnownCheatUnlockIDs (incl. Super Jump), got %d", len(KnownCheatUnlockIDs))
	}
	if KnownFogTotal != 889 {
		t.Fatalf("expected KnownFogTotal == 889, got %d", KnownFogTotal)
	}

	// Build a rich synthetic JSAV containing:
	// - SimpleVariables with moneyCheated=1 ($0xa3808255)
	// - ActivePed + ScriptInitialSpawn with coords
	// - Player with locked=true and disabled ($0xa166f47a)=true
	// - Phone block 0x96f1a1c3 with $0x13964c2c=3
	// - Unlock list 0x7f587594 containing Super Jump (0x5469bc9c), StoryCheatMarker (0xca39875f), and an owned garment/variant at state 0 (0x11223344)
	// - Inventory with house stash (0xf03af3b9), rainy day fund (0x809f0363), vest armor row (0x9fd13851), and owned item 0x11223344
	// - Looks block with worn vest armour + an outfit-hiding piece (0xd63d6549)
	// - Vehicle payload with advanced_tracker (0xbcd8a25f) + ScriptVehicleTracking (0x39f9d084)
	blob := make([]byte, 0, 80)
	// Build valid vehicle payload blob: header(38) + partsCount(4) + 2 parts(8) + Tag 7(20) + terminator(12) = 82 bytes
	blob = make([]byte, 82)
	binary.LittleEndian.PutUint32(blob[0:4], 82)
	binary.LittleEndian.PutUint32(blob[4:8], 0)
	binary.LittleEndian.PutUint32(blob[8:12], 10)
	binary.LittleEndian.PutUint32(blob[12:16], 1)
	binary.LittleEndian.PutUint32(blob[26:30], 1)
	binary.LittleEndian.PutUint32(blob[30:34], 12) // 4 + 2*4
	binary.LittleEndian.PutUint32(blob[38:42], 2)  // 2 parts
	binary.LittleEndian.PutUint32(blob[42:46], 0x12345678)
	binary.LittleEndian.PutUint32(blob[46:50], ItemAdvancedTracker)
	// Tag 7 (plate) at offset 50
	binary.LittleEndian.PutUint32(blob[50:54], 7)
	binary.LittleEndian.PutUint32(blob[54:58], 8)
	copy(blob[62:70], "TEST1234")
	// Terminator at offset 70
	binary.LittleEndian.PutUint32(blob[70:74], 0xffffffff)
	initCRC := crc32.ChecksumIEEE(blob)
	blobInts := make([]int64, len(blob))
	for i, b := range blob {
		blobInts[i] = int64(b)
	}

	type blkSpec struct {
		h uint32
		b string
	}
	codeBlks := []blkSpec{
		{BlockWorldClock, `{"$0x7a47cb05":{"$0x765fb4e3":{"$0x9ebbbabf":2026,"$0xbb64a995":11,"$0xdbcb068b":4,"$0xc8893d05":12,"$0xfb8c5018":0,"$0xae65d6cb":0,"$0xa3808255":1}}}`},
		{BlockActivePed, `{"$0x7a47cb05":{"$0xe528fe31":{"$0x4e97df33":3495461279,"$0x0834e1d0":100.0,"$0x4802abf7":100.0,"$0x0c928991":{"$x":1.0,"$y":2.0,"$z":3.0}}}}`},
		{BlockPlayer, `{"$0x7a47cb05":{"$0x22a87829":{"$0xab1347a3":50,"$0x650b110b":2,"$0x5a51aa09":true,"$0xa166f47a":true}}}`},
		{BlockPhone, `{"$0x7a47cb05":{"$0x96f1a1c3":{"$0x87435872":{"$0x13964c2c":3},"$0x1786051b":{"$0x13964c2c":1}}}}`},
		{BlockToolsUnlock, fmt.Sprintf(`{"$0x7a47cb05":{"$0x7f587594":{"$0xc17a88eb":{"$content":"int_array","$data":[%d,%d,%d,%d]},"$0xd681b464":{"$content":"int_array","$data":[0,0,0,0]}}}}`, CheatSuperJumpID, StoryCheatMarker, uint32(0x0008a1ae), uint32(0x55667788))},
		{BlockChallenges, `{"$0x7a47cb05":{"$0x3000010d":{"$0x0d01aa6b":[{"$0xe3232852":{"$data":"0xd6d53427"},"$0x272d68ad":[{"$0x5b6d61b8":false}]}]}}}`},
		{BlockLooks, fmt.Sprintf(`{"$0x7a47cb05":{"$0x9653b39d":{"$0x32fe6867":[{"$key":{"$data":"0x%08x"},"$0x6a7e136d":{"$data":"0x00000001"},"$0x05d6ce7c":[{"$key":{"$data":"0x00000001"},"$0xfb5bb20d":[{"$0x65121749":{"$data":"0xd63d6549"}},{"$0x65121749":{"$data":"0x%08x"}},{"$0x65121749":{"$data":"0xabcdef01"}}]}],"$0x5e8a4ee1":[{"$0x45b925e3":150.0,"$0x9f8e2fa0":150.0,"$0x8034969a":false}],"$0x65be54f8":true}]}}}`,
			joaat.Hash("player_lucia"), joaat.Hash("garment_s01_armortorsomilitary_fr1_000_001"))},
		{BlockVehPayloads, fmt.Sprintf(`{"$0x7a47cb05":{"$0x7e56d644":{"$0x74b31be3":[{"$0x1b60404d":9001,"$0x5405a4f4":%d,"$0x08ccb621":{"$content":"byte_array","$data":%s}}]}}}`, initCRC, formatInt64ArrayJSON(blobInts))},
		{BlockVehTracking, `{"$0x24d043f2":{"$0x39f9d084":{"$0x45a134ec":{"$0x0e889caa":[{"$0xfc9de891":55555},{"$0xfc9de891":99999}],"$0x7babc747":[{"$0xfc9de891":55555}]}}}}`},
		{BlockInventory, fmt.Sprintf(`{"$0x7a47cb05":{"$0xd3f59a5e":{"$0x789bdd41":[{"$0xd558e4da":{"$content":"int64_array","$data":[100,200,300,800]},"$0xabb1e011":{"$content":"int64_array","$data":[1,17,33,49,65,81,2,4,20]},"$0xfc8f2620":{"$0xb4bfeab1":{"$content":"int64_array","$data":[100,200,300,400,500,800]},"$0xc5730137":{"$content":"int_array","$data":[0,0,1,2,0,0]},"$0xbe8e255c":{"$content":"int_array","$data":[%d,%d,%d,%d,%d,%d]},"$0x12ae4287":{"$content":"int_array","$data":[0,0,0,0,0,0]},"$0xe3fead7a":{"$content":"int64_array","$data":[1,1,1000,500,1,1]}},"$0x6ebbccb1":{"$0xb4bfeab1":{"$content":"int64_array","$data":[77777]},"$0xc5730137":{"$content":"int_array","$data":[0]},"$0xbe8e255c":{"$content":"int_array","$data":[%d]},"$0x12ae4287":{"$content":"int_array","$data":[0]},"$0xe3fead7a":{"$content":"int64_array","$data":[1]},"$0xd65b1f97":{"$content":"int_array","$data":[9001]},"$0x851442d9":{"$content":"int_array","$data":[55555]}},"$0x9098d12e":{"$0xb4bfeab1":{"$content":"int64_array","$data":[901,902]},"$0xc5730137":{"$content":"int_array","$data":[0,3]},"$0xbe8e255c":{"$content":"int_array","$data":[%d,%d]},"$0x12ae4287":{"$content":"int_array","$data":[0,%d]},"$0xe3fead7a":{"$content":"int64_array","$data":[1,1]},"$0x63b44f39":[false,true]}}]}}}`,
			ItemHouseStash, ItemRainyDayFund, ItemMoneyCat, ItemMoneyCat, uint32(0x55667788), joaat.Hash("container_locker"),
			uint32(0x30261540),
			uint32(0x0008a1ae), joaat.Hash("garment_s01_armortorsomilitary_fr1_000_001"), SlotWardrobeArmorTorso)},
	}
	scriptBlks := []blkSpec{
		{BlockInitialSpawn, `{"$0x24d043f2":{"$0xec2a7ce9":{"$0x45a134ec":{"$0xdee94c27":{"$0x2118c848":{"$x":1.0,"$y":2.0,"$z":3.0},"$0x72f469e2":3495461279}}}}}`},
	}

	// Build valid JSAV v3 bytes
	total := len(codeBlks) + len(scriptBlks)
	jsonStart := (16 + total*20 + 15) &^ 15
	var body bytes.Buffer
	body.WriteString("{\"CodeSaveBlocks\":[\r\n")
	type span struct{ h, off, ln uint32 }
	spans := make([]span, 0, total)
	for i, b := range codeBlks {
		if i > 0 {
			body.WriteString(",\r\n")
		}
		off := uint32(jsonStart + body.Len())
		body.WriteString(b.b)
		spans = append(spans, span{b.h, off, uint32(len(b.b))})
	}
	body.WriteString("\r\n],\r\n\"ScriptSaveBlocks\":[\r\n")
	for i, b := range scriptBlks {
		if i > 0 {
			body.WriteString(",\r\n")
		}
		off := uint32(jsonStart + body.Len())
		body.WriteString(b.b)
		spans = append(spans, span{b.h, off, uint32(len(b.b))})
	}
	body.WriteString("\r\n]\r\n}")
	outLen := ((jsonStart + body.Len() + 1) + 15) &^ 15
	raw := make([]byte, outLen)
	copy(raw[0:4], "JSAV")
	binary.LittleEndian.PutUint32(raw[4:8], 3)
	binary.LittleEndian.PutUint32(raw[8:12], uint32(len(codeBlks)))
	binary.LittleEndian.PutUint32(raw[12:16], uint32(len(scriptBlks)))
	for i, s := range spans {
		base := 16 + i*20
		binary.LittleEndian.PutUint32(raw[base:base+4], s.h)
		binary.LittleEndian.PutUint32(raw[base+4:base+8], 1)
		binary.LittleEndian.PutUint32(raw[base+12:base+16], s.off)
		binary.LittleEndian.PutUint32(raw[base+16:base+20], s.ln)
	}
	copy(raw[jsonStart:], body.Bytes())

	// 1. Cheats (Super Jump 0x5469bc9c) + cheats-before-ending marker (0xca39875f)
	cur, _, err := UnlockChallengeSet(raw, []string{"cheats"})
	if err != nil {
		t.Fatalf("UnlockChallengeSet(cheats): %v", err)
	}
	cur, _, err = EnableCheatsBeforeEnding(cur)
	if err != nil {
		t.Fatalf("EnableCheatsBeforeEnding: %v", err)
	}
	// 2. Unlock owned garments/variants state 0 -> 15 (G9: clothes 0x11223344 -> 15, non-clothing main-list 0x55667788 stays 0!)
	cur, _, err = UnlockOwnedItemsState15(cur)
	if err != nil {
		t.Fatalf("UnlockOwnedItemsState15: %v", err)
	}
	cCheck, _ := jsav.Parse(cur)
	uBody, _, _ := cCheck.DecodeBlock(BlockToolsUnlock)
	uStates := extractInt64Data(uBody["$0xd681b464"])
	if len(uStates) != 4 || (uStates[0]&2) == 0 || (uStates[1]&2) == 0 || uStates[2] != 15 || uStates[3] != 0 {
		t.Fatalf("expected [SuperJump=2, StoryMarker=2, Garment=15, NonClothing=0], got %v", uStates)
	}

	// 3. Money: clear cheat flag + house stash + rainy day fund
	stashV, rainyV := int64(15000), int64(250000)
	cur, _, err = EditMoney(cur, MoneyEdit{ClearCheatFlag: true, HouseStash: &stashV, RainyDayFund: &rainyV})
	if err != nil {
		t.Fatalf("EditMoney v1.5: %v", err)
	}
	cCheck, _ = jsav.Parse(cur)
	svBody, _, _ := cCheck.DecodeBlock(BlockWorldClock)
	if fl, _ := asInt64(svBody["$0xa3808255"]); fl != 0 {
		t.Fatalf("expected moneyCheated cleared to 0, got %d", fl)
	}

	// 4. Player: unlock relationship (clears $0xa166f47a) + unlock phone apps ($0x13964c2c |= 8111)
	fFalse := false
	cur, _, err = EditPlayer(cur, PlayerEdit{RelLocked: &fFalse, UnlockPhoneApps: true})
	if err != nil {
		t.Fatalf("EditPlayer v1.5: %v", err)
	}
	cCheck, _ = jsav.Parse(cur)
	pBody, _, _ := cCheck.DecodeBlock(BlockPlayer)
	if dis, _ := pBody["$0xa166f47a"].(bool); dis {
		t.Fatal("expected $0xa166f47a cleared to false when unlocking relationship")
	}
	phBody, _, _ := cCheck.DecodeBlock(BlockPhone)
	jBits, _ := asInt64(phBody["$0x87435872"].(map[string]any)["$0x13964c2c"])
	if (jBits & PhoneAppsUnlockMask) != PhoneAppsUnlockMask {
		t.Fatalf("expected phone apps unlocked (mask %d), got %d", PhoneAppsUnlockMask, jBits)
	}

	// 5. World: dual-copy teleport syncs both ActivePed and ScriptInitialSpawn
	cur, _, err = EditWorld(cur, WorldEdit{Teleport: "100.5,-200.25,12.75"})
	if err != nil {
		t.Fatalf("EditWorld teleport: %v", err)
	}
	cCheck, _ = jsav.Parse(cur)
	spBody, _, _ := cCheck.DecodeBlock(BlockInitialSpawn)
	spPos := spBody["$0x45a134ec"].(map[string]any)["$0xdee94c27"].(map[string]any)["$0x2118c848"].(map[string]any)
	if sx, _ := asFloat64(spPos["$x"]); sx != 100.5 {
		t.Fatalf("expected ScriptInitialSpawn synced to x=100.5, got %v", sx)
	}

	// 6. Wardrobe: strip outfit hiders + reset body armor vest
	cur, _, err = StripOutfitHiders(cur)
	if err != nil {
		t.Fatalf("StripOutfitHiders: %v", err)
	}
	cur, _, err = ResetBodyArmourVest(cur)
	if err != nil {
		t.Fatalf("ResetBodyArmourVest: %v", err)
	}
	wRep, err := InspectWardrobe(cur, "after")
	if err != nil || len(wRep.OutfitHiders) != 0 || wRep.ActiveArmour != 0 || wRep.ActiveMaxArmour != 0 {
		t.Fatalf("expected outfit hiders & vest cleared, got %+v (err=%v)", wRep, err)
	}

	// 7. Garage: strip advanced_tracker (0xbcd8a25f) with CRC32 refresh, then remove vehicle & verify ScriptVehicleTracking cleanup
	cur, _, err = StripVehicleTrackers(cur)
	if err != nil {
		t.Fatalf("StripVehicleTrackers: %v", err)
	}
	cCheck, _ = jsav.Parse(cur)
	vpBody, _, _ := cCheck.DecodeBlock(BlockVehPayloads)
	ve0 := vpBody["$0x74b31be3"].([]any)[0].(map[string]any)
	newBlobInts := extractInt64Data(ve0["$0x08ccb621"])
	if len(newBlobInts) != 78 {
		t.Fatalf("expected tracker-stripped vehicle blob length 78 (82-4), got %d", len(newBlobInts))
	}
	newBlob := make([]byte, len(newBlobInts))
	for i, b := range newBlobInts {
		newBlob[i] = byte(b)
	}
	gotCRC, _ := asUint32(ve0["$0x5405a4f4"])
	if gotCRC != crc32.ChecksumIEEE(newBlob) {
		t.Fatalf("CRC32 mismatch after StripVehicleTrackers: got 0x%08x, want 0x%08x", gotCRC, crc32.ChecksumIEEE(newBlob))
	}

	cur, _, err = RemoveVehicles(cur, []int{0})
	if err != nil {
		t.Fatalf("RemoveVehicles: %v", err)
	}
	cCheck, _ = jsav.Parse(cur)
	trBody, _, _ := cCheck.DecodeBlock(BlockVehTracking)
	trInner := trBody["$0x45a134ec"].(map[string]any)
	list0e := trInner["$0x0e889caa"].([]any)
	sRem, _ := asInt64(list0e[0].(map[string]any)["$0xfc9de891"])
	sLast, _ := asInt64(trInner["$0x7babc747"].([]any)[0].(map[string]any)["$0xfc9de891"])
	if len(list0e) != 1 || sRem != 99999 || sLast != -1 {
		t.Fatalf("expected ScriptVehicleTracking cleaned (0x0e889caa=[99999], 0x7babc747=[-1]), got len=%d sRem=%d sLast=%d", len(list0e), sRem, sLast)
	}
}
