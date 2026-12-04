package gta6

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"math"
	"strings"
	"testing"

	"gta6-save-cli/internal/joaat"
	"gta6-save-cli/internal/jsav"
)

// buildSaveGarageStyleSave creates a realistic Save Garage-style JSAV v3 save
// (modeled after Save Garage tests/synth.py) containing all 5 inventory tables,
// shared sp_player root ID, character root rows in table 5, stats 262/265/274/275/266,
// checking & savings ledger 0x6296c122, vehicle payloads 0x7e56d644, real $0x45a134ec
// ScriptVehicleTracking 0x39f9d084, wardrobe table 4 $0x9098d12e with vest + locker,
// weapon table 3 $0xc500ddf4 with variant kit, and Looks 0x9653b39d.
func buildSaveGarageStyleSave(t *testing.T, opts struct {
	emptyGarage     bool
	plainFloatStats bool
}) []byte {
	t.Helper()
	type blk struct {
		h      uint32
		script bool
		body   string
	}

	vestLucia := joaat.Hash("garment_s01_armortorsomilitary_fr1_000_001")
	lockerItem := joaat.Hash("container_locker")
	slotVeh0 := joaat.Hash("slotid_vehicle_0")
	sharedSPPlayerUID := int64(-8752488186468253649)

	// Vehicle table: either 1 car with trunk child & status 48, OR completely empty garage with missing $data
	var vehTable, payloadsJSON, trackingJSON string
	var luciaMainUIDs, luciaMainParents, luciaMainItems, luciaMainSlots, luciaMainAmts, luciaMainEq string
	var luciaParentReg, luciaItemsIdx string
	if opts.emptyGarage {
		vehTable = `"$0x6ebbccb1":{"$0xb4bfeab1":{"$content":"int64_array"},"$0xc5730137":{"$content":"int_array"},"$0xbe8e255c":{"$content":"int_array"},"$0x12ae4287":{"$content":"int_array"},"$0xe3fead7a":{"$content":"int64_array"},"$0x63b44f39":[],"$0xd65b1f97":{"$content":"int_array"},"$0x28ce0fff":{"$content":"int_array"},"$0x851442d9":{"$content":"int_array"}}`
		payloadsJSON = `{"$0x7a47cb05":{"$0x7e56d644":{"$0x74b31be3":[]}}}`
		trackingJSON = `{"$0x24d043f2":{"$0x39f9d084":{"$0x45a134ec":{"$0x44390c33":[],"$0x0e889caa":[]}}}}`
		luciaParentReg = fmt.Sprintf(`[%d,5001,6001,7001]`, sharedSPPlayerUID) // 0=sp_player, 1=lucia char root, 2=locker, 3=weapon
		luciaMainUIDs = fmt.Sprintf(`[%d,1001,1002,1003,6001,8001,8002]`, sharedSPPlayerUID)
		luciaMainParents = `[0,1,1,1,1,3,1]` // row 5 (8001) = weapon variant under weapon 7001; row 6 (8002) = cosmetic hair under char
		luciaMainItems = fmt.Sprintf(`[%d,%d,%d,%d,%d,9748118,305419896]`, ItemSPPlayer, ItemMoneyCat, ItemMoneyCat, ItemMoneyCat, lockerItem)
		luciaMainSlots = fmt.Sprintf(`[0,%d,867169743,2474250864,0,123456,654321]`, SlotCash)
		luciaMainAmts = `[1,500,10000,2500,1,1,1]`
		luciaMainEq = `[false,false,false,false,false,false,false]`
		luciaItemsIdx = `[1,17,33,49,65,81,97,3,4,20,36,5]`
	} else {
		carBlob, carCRC := makeValidVehicleBlob("ABC  123", false)
		vehTable = fmt.Sprintf(`"$0x6ebbccb1":{"$0xb4bfeab1":{"$content":"int64_array","$data":[20001]},"$0xc5730137":{"$content":"int_array","$data":[1]},"$0xbe8e255c":{"$content":"int_array","$data":[1350756659]},"$0x12ae4287":{"$content":"int_array","$data":[%d]},"$0xe3fead7a":{"$content":"int64_array","$data":[1]},"$0x63b44f39":[false],"$0xd65b1f97":{"$content":"int_array","$data":[90001]},"$0x28ce0fff":{"$content":"int_array","$data":[48]},"$0x851442d9":{"$content":"int_array","$data":[77001]}}`, slotVeh0)
		payloadsJSON = fmt.Sprintf(`{"$0x7a47cb05":{"$0x7e56d644":{"$0x74b31be3":[{"$0x1b60404d":90001,"$0x5405a4f4":%d,"$0x08ccb621":{"$content":"char_array","$data":%s}}]}}}`, carCRC, formatInt64ArrayJSON(blobToInt64s(carBlob)))
		trackingJSON = `{"$0x24d043f2":{"$0x39f9d084":{"$0x45a134ec":{"$0x0e889caa":[{"$0xfc9de891":77001},{"$0xfc9de891":88888}],"$0x464def97":[{"$0xfc9de891":77001},{"$0xfc9de891":88888}],"$0xdc7073fc":[{"$0xfc9de891":77001,"$0x11111111":9}],"$0x7babc747":[{"$0xfc9de891":77001}],"$0xe2508dec":[{"$0xfc9de891":77001},{"$0xfc9de891":88888}]}}}}`
		// ParentGuids: 0=sp_player, 1=lucia char root (5001), 2=car (20001), 3=locker (6001), 4=weapon (7001)
		luciaParentReg = fmt.Sprintf(`[%d,5001,20001,6001,7001]`, sharedSPPlayerUID)
		luciaMainUIDs = fmt.Sprintf(`[%d,1001,1002,1003,20099,6001,8001,8002]`, sharedSPPlayerUID)
		luciaMainParents = `[0,1,1,1,2,1,4,1]` // row 4 (20099) is car trunk child (parent=2)! row 6 (8001) = variant under weapon (parent=4)!
		luciaMainItems = fmt.Sprintf(`[%d,%d,%d,%d,999999,%d,9748118,305419896]`, ItemSPPlayer, ItemMoneyCat, ItemMoneyCat, ItemMoneyCat, lockerItem)
		luciaMainSlots = fmt.Sprintf(`[0,%d,867169743,2474250864,0,0,123456,654321]`, SlotCash)
		luciaMainAmts = `[1,500,10000,2500,1,1,1,1]`
		luciaMainEq = `[false,false,false,false,false,false,false,false]`
		luciaItemsIdx = `[1,17,33,49,65,81,97,113,2,3,4,20,36,5]`
	}

	// Lucia wardrobe table 4 ($0x9098d12e): row 0=normal garment (0x0008a1ae, parent=1), row 1=worn vest (parent=1), row 2=locker vest (parent=lockerIdx)
	lockerParentIdx := 3
	if opts.emptyGarage {
		lockerParentIdx = 2
	}
	luciaWardrobe := fmt.Sprintf(`"$0x9098d12e":{"$0xb4bfeab1":{"$content":"int64_array","$data":[30001,30002,30003]},"$0xc5730137":{"$content":"int_array","$data":[1,1,%d]},"$0xbe8e255c":{"$content":"int_array","$data":[565678,%d,%d]},"$0x12ae4287":{"$content":"int_array","$data":[11111,%d,%d]},"$0xe3fead7a":{"$content":"int64_array","$data":[1,1,1]},"$0x63b44f39":[false,true,false],"$0x9dac6294":{"$content":"int_array","$data":[0,1155669136,0]}}`,
		lockerParentIdx, vestLucia, vestLucia, SlotWardrobeArmorTorso, SlotLockerArmor01)

	// Jason inv[1]: shares SAME sp_player UID, carries NO pocket consumables! ParentGuids=[sharedSPPlayerUID, 5002 (jason character root)]
	invJSON := fmt.Sprintf(`{"$0x7a47cb05":{"$0xd3f59a5e":{"$0x789bdd41":[`+
		`{"$0xd558e4da":{"$content":"int64_array","$data":%s},"$0xabb1e011":{"$content":"int_array","$data":%s},`+
		`"$0xfc8f2620":{"$0xb4bfeab1":{"$content":"int64_array","$data":%s},"$0xc5730137":{"$content":"int_array","$data":%s},"$0xbe8e255c":{"$content":"int_array","$data":%s},"$0x12ae4287":{"$content":"int_array","$data":%s},"$0xe3fead7a":{"$content":"int64_array","$data":%s},"$0x63b44f39":%s},`+
		`%s,`+
		`"$0xc500ddf4":{"$0xb4bfeab1":{"$content":"int64_array","$data":[7001]},"$0xc5730137":{"$content":"int_array","$data":[1]},"$0xbe8e255c":{"$content":"int_array","$data":[999001]},"$0x12ae4287":{"$content":"int_array","$data":[0]}},`+
		`%s,`+
		`"$0x1085013f":{"$0xb4bfeab1":{"$content":"int64_array","$data":[5001]},"$0xc5730137":{"$content":"int_array","$data":[0]},"$0xbe8e255c":{"$content":"int_array","$data":[%d]},"$0x12ae4287":{"$content":"int_array","$data":[%d]}}},`+
		`{"$0xd558e4da":{"$content":"int64_array","$data":[%d,5002]},"$0xabb1e011":{"$content":"int_array","$data":[1,17,5]},`+
		`"$0xfc8f2620":{"$0xb4bfeab1":{"$content":"int64_array","$data":[%d,2001]},"$0xc5730137":{"$content":"int_array","$data":[0,1]},"$0xbe8e255c":{"$content":"int_array","$data":[%d,%d]},"$0x12ae4287":{"$content":"int_array","$data":[0,%d]},"$0xe3fead7a":{"$content":"int64_array","$data":[1,250]},"$0x63b44f39":[false,false]},`+
		`"$0x1085013f":{"$0xb4bfeab1":{"$content":"int64_array","$data":[5002]},"$0xc5730137":{"$content":"int_array","$data":[0]},"$0xbe8e255c":{"$content":"int_array","$data":[%d]},"$0x12ae4287":{"$content":"int_array","$data":[%d]}}}`+
		`]}}}`,
		luciaParentReg, luciaItemsIdx,
		luciaMainUIDs, luciaMainParents, luciaMainItems, luciaMainSlots, luciaMainAmts, luciaMainEq,
		vehTable, luciaWardrobe, itemCharacterRoot, slotCharacterRoot[0],
		sharedSPPlayerUID, sharedSPPlayerUID, ItemSPPlayer, ItemMoneyCat, SlotCash, itemCharacterRoot, slotCharacterRoot[1])

	floatValsJSON := `{"$content":"float_array","$data":[50.0,60.0]}`
	if opts.plainFloatStats {
		floatValsJSON = `[50.0,60.0]`
	}
	statsJSON := fmt.Sprintf(`{"$0x7a47cb05":{"$0x0635cbd9":{"$0x50983a95":{"$content":"int_array","$data":[%d]},"$0x592f1d24":{"$content":"int_array","$data":[0,%d]},"$0x0d49085d":{"$0x92f37a48":{"$content":"int_array","$data":[0,0]},"$0x4d20ff5b":{"$content":"int_array","$data":[0,1]},"$0x450ce2f0":%s},"$0x97232209":{"$0x92f37a48":{"$content":"int_array","$data":[262,265,274,275,265,274]},"$0x46be9d78":{"$content":"int_array","$data":[1,1,1,1,2,2]},"$0x450ce2f0":{"$content":"int64_array","$data":[10000,500,10500,2500,250,250]}}}}}`,
		StatTotalProgress, QualStory, floatValsJSON)

	ledgerJSON := `{"$0x24d043f2":{"$0x6296c122":{"$0x45a134ec":{"$0x1e1e8a08":[{"$0x9d8e7980":1,"$0x6d0bd92f":3221225474,"$0xa662d8be":5000,"$0x818f6f6d":10000}],"$0xf4a14422":[{"$0x9d8e7980":2,"$0x6d0bd92f":3221225474,"$0xa662d8be":2500,"$0x818f6f6d":2500}]}}}}`

	looksJSON := fmt.Sprintf(`{"$0x7a47cb05":{"$0x9653b39d":{"$0x32fe6867":[{"$key":{"$data":"0x%08x"},"$0x6a7e136d":{"$data":"0x00000001"},"$0x05d6ce7c":[{"$key":{"$data":"0x00000001"},"$0xfb5bb20d":[{"$0x65121749":{"$data":"0x%08x"}},{"$0x65121749":{"$data":"0xabcdef01"}}]}],"$0x5e8a4ee1":[{"$0x45b925e3":0.000000,"$0x9f8e2fa0":0.000000,"$0x8034969a":false},{"$0x45b925e3":150.000000,"$0x9f8e2fa0":150.000000,"$0x8034969a":false}],"$0x65be54f8":true}]}}}`,
		joaat.Hash("player_lucia"), vestLucia)

	// Unlock list 0x7f587594 holds: verified garment 0x0008a1ae (565678), verified weapon variant kit 0x0094be96 (9748118), and non-allowlisted cosmetic 0x12345678 (305419896) — ALL at state 0!
	unlock0JSON := `{"$0x7a47cb05":{"$0x6df5d2cf":{"$0xc17a88eb":{"$content":"int_array","$data":[11111]},"$0xd681b464":{"$content":"char_array","$data":[0]}}}}`
	unlock1JSON := `{"$0x7a47cb05":{"$0x7f587594":{"$0xc17a88eb":{"$content":"int_array","$data":[565678,9748118,305419896]},"$0xd681b464":{"$content":"char_array","$data":[0,0,0]}}}}`

	blocks := []blk{
		{BlockWorldClock, false, `{"$0x7a47cb05":{"$0x765fb4e3":{"$0x9ebbbabf":2026,"$0xbb64a995":10,"$0xdbcb068b":1,"$0xc8893d05":10,"$0xfb8c5018":0,"$0xae65d6cb":0}}}`},
		{BlockWorldPersist, false, `{"$0x7a47cb05":{"$0x5399d3f4":{"$0x9ebbbabf":2026,"$0xbb64a995":10,"$0xdbcb068b":1,"$0xc8893d05":10,"$0xfb8c5018":0,"$0xae65d6cb":0}}}`},
		{BlockActivePed, false, `{"$0x7a47cb05":{"$0xe528fe31":{"$0x4e97df33":3495461279,"$0x0c928991":{"$x":10.000000,"$y":20.000000,"$z":5.000000},"$0x0834e1d0":200.000000,"$0x4802abf7":200.000000}}}`},
		{BlockPlayer, false, `{"$0x7a47cb05":{"$0x22a87829":{"$0xab1347a3":75,"$0x650b110b":3,"$0x5a51aa09":false}}}`},
		{BlockLooks, false, looksJSON},
		{BlockFogOfWar, false, `{"$0x7a47cb05":{"$0x6ac593ca":{"$0x3521b964":9,"$0x31bfd061":[{"$0xbf2c8a79":1,"$0x9e96c714":1}]}}}`},
		{BlockStats, false, statsJSON},
		{BlockInventory, false, invJSON},
		{BlockChallenges, false, `{"$0x7a47cb05":{"$0x3000010d":{"$0x0d01aa6b":[{"$0xe3232852":{"$data":"0x348d4be2"},"$0x272d68ad":[{"$0x5b6d61b8":false}]}]}}}`},
		{BlockUnlockList0, false, unlock0JSON},
		{BlockToolsUnlock, false, unlock1JSON},
		{BlockVehPayloads, false, payloadsJSON},
		{BlockVehTracking, true, trackingJSON},
		{BlockLedger, true, ledgerJSON},
		{BlockInitialSpawn, true, `{"$0x24d043f2":{"$0xec2a7ce9":{"$0x45a134ec":{"$0xdee94c27":{"$0x72f469e2":-799506017,"$0x98775f68":1761991200,"$0x2118c848":{"$x":10.0,"$y":20.0,"$z":5.0}}}}}}`},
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
	jsonStart := (tableEnd + 15) &^ 15
	var jsonBuf bytes.Buffer
	jsonBuf.WriteString("{\"CodeSaveBlocks\":[\r\n")
	offs := make([]uint32, len(blocks))
	lens := make([]uint32, len(blocks))
	firstCode, firstScript := true, true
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
	jsonBuf.WriteString("\r\n]\r\n}")

	bodyEnd := jsonStart + jsonBuf.Len()
	pad := 2 + ((16 - ((bodyEnd + 2) % 16)) % 16)
	raw := make([]byte, bodyEnd+pad)
	copy(raw[0:4], "JSAV")
	binary.LittleEndian.PutUint32(raw[4:8], 3)
	binary.LittleEndian.PutUint32(raw[8:12], uint32(codeCount))
	binary.LittleEndian.PutUint32(raw[12:16], uint32(scriptCount))
	for i, b := range blocks {
		base := 16 + i*20
		binary.LittleEndian.PutUint32(raw[base:base+4], b.h)
		binary.LittleEndian.PutUint32(raw[base+4:base+8], 1)
		binary.LittleEndian.PutUint32(raw[base+12:base+16], offs[i])
		binary.LittleEndian.PutUint32(raw[base+16:base+20], lens[i])
	}
	copy(raw[jsonStart:], jsonBuf.Bytes())
	return raw
}

// TestG1_SPPlayerSharedUIDNeverReportedOrChanged verifies Bug G1.
func TestG1_SPPlayerSharedUIDNeverReportedOrChanged(t *testing.T) {
	raw := buildSaveGarageStyleSave(t, struct {
		emptyGarage     bool
		plainFloatStats bool
	}{})
	doc, err := RunDoctor(raw)
	if err != nil {
		t.Fatalf("RunDoctor: %v", err)
	}
	if len(doc.DuplicateInventoryUIDs) != 0 {
		t.Fatalf("G1 regression: shared sp_player UID was falsely flagged as duplicate: %+v", doc.DuplicateInventoryUIDs)
	}
	repaired, _, err := ApplyPreset(raw, "clean-doctor", PresetOptions{})
	if err != nil {
		t.Fatalf("clean-doctor failed: %v", err)
	}
	c, _ := jsav.Parse(repaired)
	inv, _, _ := c.DecodeBlock(BlockInventory)
	cs := inv["$0x789bdd41"].([]any)
	u0 := extractInt64Data(cs[0].(map[string]any)["$0xfc8f2620"].(map[string]any)["$0xb4bfeab1"])[0]
	u1 := extractInt64Data(cs[1].(map[string]any)["$0xfc8f2620"].(map[string]any)["$0xb4bfeab1"])[0]
	if u0 != u1 {
		t.Fatalf("G1 regression: clean-doctor split sp_player UID! Lucia=%d Jason=%d", u0, u1)
	}
}

// TestG2_G11_G12_AddCarRecordAndEmptyGarage verifies Bugs G2, G11, and G12.
func TestG2_G11_G12_AddCarRecordAndEmptyGarage(t *testing.T) {
	// 1. Existing garage with car status 48 -> added car must get full 0x7e56d644 record + status 32 on $0x28ce0fff
	raw := buildSaveGarageStyleSave(t, struct {
		emptyGarage     bool
		plainFloatStats bool
	}{})

	// G2: Refuse when Parts / SpecHash missing
	if _, _, err := AddStockVehicle(raw, StockVehicleInput{ModelHash: 0x00abb0c0, ItemHash: 0x12345678, Name: "NoParts", PS5Sure: true}, false, false); err == nil {
		t.Fatal("G2 regression: expected AddStockVehicle to refuse missing spec/parts data")
	}

	next, _, err := AddStockVehicle(raw, StockVehicleInput{
		ModelHash: 0x00abb0c0,
		ItemHash:  0x12345678,
		SpecHash:  0xdeadbeef,
		Parts:     []uint32{0x11111111, 0x22222222, 0x33333333},
		Name:      "Carbon RS",
		PS5Sure:   true,
	}, false, false)
	if err != nil {
		t.Fatalf("AddStockVehicle failed: %v", err)
	}
	c, _ := jsav.Parse(next)
	inv, _, _ := c.DecodeBlock(BlockInventory)
	vsub := inv["$0x789bdd41"].([]any)[0].(map[string]any)["$0x6ebbccb1"].(map[string]any)
	carIDs := extractUint32Data(vsub["$0xd65b1f97"])
	bitsets := extractInt64Data(vsub["$0x28ce0fff"])
	if len(carIDs) != 2 || carIDs[1] == 0 {
		t.Fatalf("G2 regression: expected nonzero record ID for new car, got %v", carIDs)
	}
	if len(bitsets) != 2 || bitsets[0] != 48 || bitsets[1] != 32 {
		t.Fatalf("G11 regression: expected $0x28ce0fff=[48, 32], got %v", bitsets)
	}
	pBody, _, _ := c.DecodeBlock(BlockVehPayloads)
	pList := pBody["$0x74b31be3"].([]any)
	if len(pList) != 2 {
		t.Fatalf("G2 regression: expected 2 records in 0x7e56d644, got %d", len(pList))
	}
	newRec := pList[1].(map[string]any)
	recID, _ := asUint32(newRec["$0x1b60404d"])
	if recID != carIDs[1] {
		t.Fatalf("G2 regression: record ID mismatch: veh=%d rec=%d", carIDs[1], recID)
	}
	blobInts := extractInt64Data(newRec["$0x08ccb621"])
	blob := make([]byte, len(blobInts))
	for i, v := range blobInts {
		blob[i] = byte(v & 0xff)
	}
	gotCRC, _ := asUint32(newRec["$0x5405a4f4"])
	if gotCRC != crc32.ChecksumIEEE(blob) {
		t.Fatalf("G2 regression: new vehicle record CRC32 mismatch: got 0x%08x want 0x%08x", gotCRC, crc32.ChecksumIEEE(blob))
	}

	// 2. G12: Empty garage where columns lack "$data"
	emptyRaw := buildSaveGarageStyleSave(t, struct {
		emptyGarage     bool
		plainFloatStats bool
	}{emptyGarage: true})
	addedEmpty, _, err := AddStockVehicle(emptyRaw, StockVehicleInput{
		ModelHash: 0x00abb0c0,
		ItemHash:  0x12345678,
		SpecHash:  0xdeadbeef,
		Parts:     []uint32{0x11111111},
		Name:      "Carbon RS",
		PS5Sure:   true,
	}, false, false)
	if err != nil {
		t.Fatalf("G12 regression: AddStockVehicle on empty garage failed: %v", err)
	}
	cE, _ := jsav.Parse(addedEmpty)
	invE, _, _ := cE.DecodeBlock(BlockInventory)
	vsubE := invE["$0x789bdd41"].([]any)[0].(map[string]any)["$0x6ebbccb1"].(map[string]any)
	for _, col := range []string{"$0xb4bfeab1", "$0xc5730137", "$0xbe8e255c", "$0x12ae4287", "$0xd65b1f97", "$0x28ce0fff"} {
		if len(extractInt64Data(vsubE[col])) != 1 {
			t.Fatalf("G12 regression: column %s not created in empty garage", col)
		}
	}
}

// TestG3_G10_RemoveCarParentCompactionAndTracking verifies Bugs G3 and G10.
func TestG3_G10_RemoveCarParentCompactionAndTracking(t *testing.T) {
	raw := buildSaveGarageStyleSave(t, struct {
		emptyGarage     bool
		plainFloatStats bool
	}{})
	next, _, err := RemoveVehicles(raw, []int{0})
	if err != nil {
		t.Fatalf("RemoveVehicles failed: %v", err)
	}
	c, _ := jsav.Parse(next)
	inv, _, _ := c.DecodeBlock(BlockInventory)
	inv0 := inv["$0x789bdd41"].([]any)[0].(map[string]any)
	reg := extractInt64Data(inv0["$0xd558e4da"])
	for _, g := range reg {
		if g == 20001 {
			t.Fatalf("G3 regression: deleted car UID 20001 remained in ParentGuids $0xd558e4da: %v", reg)
		}
	}
	// Verify every remaining row's $0xc5730137 points to a valid index in compacted reg AND locker/weapon children still point to their real parents!
	wsub := inv0["$0x9098d12e"].(map[string]any)
	wParents := extractInt64Data(wsub["$0xc5730137"])
	if reg[wParents[2]] != 6001 {
		t.Fatalf("G3 regression: locker vest parent broken after renumber! reg=%v wParents=%v", reg, wParents)
	}

	// G10: ScriptVehicleTracking must have cleaned serial 77001 from ALL 5 lists (matching Save Garage _clean_tracking)
	// while preserving unrelated serial 88888!
	trBody, _, _ := c.DecodeBlock(BlockVehTracking)
	inner := trBody["$0x45a134ec"].(map[string]any)
	// $0x0e889caa (personal), $0x464def97 (impound), $0xe2508dec (world-pos): drop 77001, keep only 88888
	for _, lk := range []string{"$0x0e889caa", "$0x464def97", "$0xe2508dec"} {
		lst := inner[lk].([]any)
		if len(lst) != 1 {
			t.Fatalf("G10 regression: %s expected len 1 after dropping 77001, got %d (%v)", lk, len(lst), lst)
		}
		if s, _ := asInt64(lst[0].(map[string]any)["$0xfc9de891"]); s != 88888 {
			t.Fatalf("G10 regression: %s remaining entry serial=%d, want 88888", lk, s)
		}
	}
	// $0xdc7073fc (one-entry): zeroed in place
	if sOne, _ := asInt64(inner["$0xdc7073fc"].([]any)[0].(map[string]any)["$0xfc9de891"]); sOne != 0 {
		t.Fatalf("G10 regression: $0xdc7073fc serial=%d, want 0", sOne)
	}
	// $0x7babc747 (last-driven): set to -1
	if sLast, _ := asInt64(inner["$0x7babc747"].([]any)[0].(map[string]any)["$0xfc9de891"]); sLast != -1 {
		t.Fatalf("G10 regression: $0x7babc747 serial=%d, want -1", sLast)
	}
}

// TestG6_MoneySyncsStatsAndLedger verifies Bug G6.
func TestG6_MoneySyncsStatsAndLedger(t *testing.T) {
	raw := buildSaveGarageStyleSave(t, struct {
		emptyGarage     bool
		plainFloatStats bool
	}{})
	newBank := int64(500000)
	newSav := int64(4000)
	newLuciaCash := int64(1500)
	newJasonCash := int64(750)
	next, _, err := EditMoney(raw, MoneyEdit{
		Bank:          &newBank,
		FamilySavings: &newSav,
		LuciaCash:     &newLuciaCash,
		JasonCash:     &newJasonCash,
	})
	if err != nil {
		t.Fatalf("EditMoney failed: %v", err)
	}
	c, _ := jsav.Parse(next)
	stBody, _, _ := c.DecodeBlock(BlockStats)
	ig := stBody["$0x97232209"].(map[string]any)
	vals := extractInt64Data(ig["$0x450ce2f0"])
	// Order in fixture: [262(L), 265(L), 274(L), 275(L), 265(J), 274(J)]
	if vals[0] != 500000 || vals[1] != 1500 || vals[2] != 501500 || vals[3] != 4000 || vals[4] != 750 || vals[5] != 750 {
		t.Fatalf("G6 regression: stats mirrors disagree: got %v want [500000 1500 501500 4000 750 750]", vals)
	}
	ledBody, _, _ := c.DecodeBlock(BlockLedger)
	book := ledBody["$0x45a134ec"].(map[string]any)
	chk := book["$0x1e1e8a08"].([]any)[0].(map[string]any)
	sav := book["$0xf4a14422"].([]any)[0].(map[string]any)
	chkBal, _ := asInt64(chk["$0x818f6f6d"])
	chkAmt, _ := asInt64(chk["$0xa662d8be"])
	savBal, _ := asInt64(sav["$0x818f6f6d"])
	if chkBal != 500000 || chkAmt != 495000 || savBal != 4000 {
		t.Fatalf("G6 regression: ledger mirrors disagree: chk=(bal=%d amt=%d) sav=(bal=%d)", chkBal, chkAmt, savBal)
	}
}

// TestG7_MaxConsumablesUsesCharacterRootParent verifies Bug G7.
func TestG7_MaxConsumablesUsesCharacterRootParent(t *testing.T) {
	raw := buildSaveGarageStyleSave(t, struct {
		emptyGarage     bool
		plainFloatStats bool
	}{})
	next, _, err := MaxConsumables(raw, DefaultConsumables)
	if err != nil {
		t.Fatalf("MaxConsumables failed: %v", err)
	}
	c, _ := jsav.Parse(next)
	inv, _, _ := c.DecodeBlock(BlockInventory)
	jason := inv["$0x789bdd41"].([]any)[1].(map[string]any)
	reg := extractInt64Data(jason["$0xd558e4da"])
	sub := jason["$0xfc8f2620"].(map[string]any)
	slots := extractUint32Data(sub["$0x12ae4287"])
	parents := extractInt64Data(sub["$0xc5730137"])
	foundPocket := 0
	for i, s := range slots {
		if s == SlotPocket {
			foundPocket++
			if reg[parents[i]] != 5002 {
				t.Fatalf("G7 regression: Jason's new pocket item parented to %d (reg[%d]=%d), want character root 5002", parents[i], parents[i], reg[parents[i]])
			}
		}
	}
	if foundPocket != len(DefaultConsumables) {
		t.Fatalf("expected %d pocket consumables for Jason, got %d", len(DefaultConsumables), foundPocket)
	}
	// Idempotency: running a second time changes nothing!
	again, _, err := MaxConsumables(next, DefaultConsumables)
	if err != nil {
		t.Fatalf("second MaxConsumables failed: %v", err)
	}
	if !bytes.Equal(next, again) {
		t.Fatalf("MaxConsumables not idempotent on second run")
	}
}

// TestG8_ResetVestRemovesFromWardrobeAndCleansLockerParent verifies Bug G8.
func TestG8_ResetVestRemovesFromWardrobeAndCleansLockerParent(t *testing.T) {
	raw := buildSaveGarageStyleSave(t, struct {
		emptyGarage     bool
		plainFloatStats bool
	}{})
	next, _, err := ResetBodyArmourVest(raw)
	if err != nil {
		t.Fatalf("ResetBodyArmourVest failed: %v", err)
	}
	c, _ := jsav.Parse(next)
	inv, _, _ := c.DecodeBlock(BlockInventory)
	inv0 := inv["$0x789bdd41"].([]any)[0].(map[string]any)
	wsub := inv0["$0x9098d12e"].(map[string]any)
	wItems := extractUint32Data(wsub["$0xbe8e255c"])
	if len(wItems) != 1 || wItems[0] != 565678 {
		t.Fatalf("G8 regression: expected only non-vest garment left in $0x9098d12e, got %v", wItems)
	}
	// Locker parent (6001) had ONLY the locker vest -> must be removed from ParentGuids $0xd558e4da!
	reg := extractInt64Data(inv0["$0xd558e4da"])
	for _, g := range reg {
		if g == 6001 {
			t.Fatalf("G8 regression: empty container_locker GUID 6001 remained in $0xd558e4da: %v", reg)
		}
	}
	// Looks block: vest removed from active outfit IncludedKits, ArmourParts 0, bCachedArmourValues false!
	looks, _, _ := c.DecodeBlock(BlockLooks)
	ent0 := looks["$0x32fe6867"].([]any)[0].(map[string]any)
	if cached, _ := ent0["$0x65be54f8"].(bool); cached {
		t.Fatalf("G8 regression: bCachedArmourValues ($0x65be54f8) remained true")
	}
	kits := ent0["$0x05d6ce7c"].([]any)[0].(map[string]any)["$0xfb5bb20d"].([]any)
	if len(kits) != 1 {
		t.Fatalf("G8 regression: vest was not removed from active outfit IncludedKits: %v", kits)
	}
	wRep, _ := InspectWardrobe(next, "after")
	if wRep.ActiveArmour != 0 || wRep.ActiveMaxArmour != 0 {
		t.Fatalf("G8 regression: vest armour not zeroed: %+v", wRep)
	}
	// Idempotency: second run changes nothing!
	again, _, err := ResetBodyArmourVest(next)
	if err != nil || !bytes.Equal(next, again) {
		t.Fatalf("G8 regression: second ResetBodyArmourVest modified bytes (err=%v)", err)
	}
}

// TestG9_UnlockState15OnlyClothesAndWeaponVariants verifies Bug G9.
func TestG9_UnlockState15OnlyClothesAndWeaponVariants(t *testing.T) {
	raw := buildSaveGarageStyleSave(t, struct {
		emptyGarage     bool
		plainFloatStats bool
	}{})
	next, _, err := UnlockOwnedItemsState15(raw)
	if err != nil {
		t.Fatalf("UnlockOwnedItemsState15 failed: %v", err)
	}
	c, _ := jsav.Parse(next)
	ub, _, _ := c.DecodeBlock(BlockToolsUnlock)
	states := extractInt64Data(ub["$0xd681b464"])
	// [0]=garment in $0x9098d12e -> 15, [1]=weapon variant under $0xc500ddf4 -> 15, [2]=non-clothing main-list item -> MUST STAY 0!
	if len(states) != 3 || states[0] != 15 || states[1] != 15 || states[2] != 0 {
		t.Fatalf("G9 regression: expected [garment=15, variant=15, nonClothing=0], got %v", states)
	}
}

// TestG14_G15_G16_G17_G18_G19_SmallerBugs verifies Bugs G14, G15, G16, G17, G18, G19.
func TestG14_G15_G16_G17_G18_G19_SmallerBugs(t *testing.T) {
	raw := buildSaveGarageStyleSave(t, struct {
		emptyGarage     bool
		plainFloatStats bool
	}{plainFloatStats: true})

	// G14: Impossible teleport coordinates refused
	for _, bad := range []string{"1e9,0,0", "0,-25000,0", "NaN,0,0", "0,Inf,0"} {
		if _, _, err := EditWorld(raw, WorldEdit{Teleport: bad}); err == nil {
			t.Fatalf("G14 regression: expected teleport %q to be refused", bad)
		}
	}

	// G15 + G13: Plain JSON float array in stats $0x0d49085d.$0x450ce2f0 works, NaN refused
	nanV := math.NaN()
	if _, _, err := EditCompletion(raw, CompletionEdit{OverallPercent: &nanV}); err == nil {
		t.Fatal("G13 regression: expected NaN overall completion to be refused")
	}
	v100 := 100.0
	compSave, _, err := EditCompletion(raw, CompletionEdit{OverallPercent: &v100, StoryPercent: &v100})
	if err != nil {
		t.Fatalf("G15 regression: EditCompletion failed on plain-array stats: %v", err)
	}
	rep, _ := Inspect(compSave, "comp", false)
	if rep.Completion.OverallPercent == nil || *rep.Completion.OverallPercent != 100.0 || rep.Completion.StoryPercent == nil || *rep.Completion.StoryPercent != 100.0 {
		t.Fatalf("G15 regression: expected 100/100, got %+v", rep.Completion)
	}

	// G16: 100pct preset warns when FogRegions empty
	_, acts, err := ApplyPreset(raw, "100pct", PresetOptions{})
	if err != nil {
		t.Fatalf("100pct preset failed: %v", err)
	}
	sawWarn := false
	for _, a := range acts {
		if strings.Contains(a, "WARNING") && strings.Contains(a, "Fog") {
			sawWarn = true
		}
	}
	if !sawWarn {
		t.Fatalf("G16 regression: expected warning when FogRegions missing, got %v", acts)
	}

	// G17: Transplant tools copies BOTH 0x7f587594 AND 0x6df5d2cf; clock copies 0x765fb4e3, 0x5399d3f4, AND 0xec2a7ce9 time
	donor, _, err := EditWorld(raw, WorldEdit{TimeStr: "22:30:00", DateStr: "2026-12-04"})
	if err != nil {
		t.Fatal(err)
	}
	donor, _, err = SetUnlockListStateMask(donor, []uint32{11111}, 2, false, "mark page0")
	if err != nil {
		t.Fatal(err)
	}
	trans, _, err := Transplant(donor, raw, []string{"tools", "clock"})
	if err != nil {
		t.Fatalf("G17 regression: Transplant failed: %v", err)
	}
	cT, _ := jsav.Parse(trans)
	u0, _, _ := cT.DecodeBlock(BlockUnlockList0)
	if extractInt64Data(u0["$0xd681b464"])[0] != 2 {
		t.Fatal("G17 regression: tools transplant did not copy 0x6df5d2cf")
	}
	pers, _, _ := cT.DecodeBlock(BlockWorldPersist)
	if hr, _ := asInt64(pers["$0xc8893d05"]); hr != 22 {
		t.Fatalf("G17 regression: clock transplant did not copy 0x5399d3f4 (hour=%d)", hr)
	}
	sp, _, _ := cT.DecodeBlock(BlockInitialSpawn)
	if ep, ok := extractInitialSpawnTime(sp); !ok || ep == 1761991200 {
		t.Fatalf("G17 regression: clock transplant did not sync LastTimeOfDay in 0xec2a7ce9 (got %d)", ep)
	}

	// G18: All 6 previously missing aircraft item IDs are present in RiskyAircraftModels
	for _, id := range []uint32{0x755679df, 0x8f9c18da, 0xa46a4adb, 0xcda4e5d3, 0xd5f62121, 0xd3e3d569} {
		if !RiskyAircraftModels[id] {
			t.Fatalf("G18 regression: aircraft item ID 0x%08x missing from RiskyAircraftModels", id)
		}
	}

	// G19: Plate format enforces 3 chars + 2 spaces + 3 chars (auto-spaces 6-char, rejects 7-char)
	if _, _, err := SetVehiclePlate(raw, 0, "GTA6LAB"); err == nil {
		t.Fatal("G19 regression: expected 7-char plate GTA6LAB to be rejected")
	}
	plated, _, err := SetVehiclePlate(raw, 0, "GTALAB")
	if err != nil {
		t.Fatalf("G19 regression: 6-char plate GTALAB failed: %v", err)
	}
	vehs, _ := ListGarage(plated)
	if vehs[0].Plate != "GTA  LAB" {
		t.Fatalf("G19 regression: expected auto-spaced 'GTA  LAB', got %q", vehs[0].Plate)
	}
}
