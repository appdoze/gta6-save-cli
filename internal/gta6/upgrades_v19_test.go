package gta6

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"hash/crc32"
	"strings"
	"testing"

	"gta6-save-cli/internal/joaat"
	"gta6-save-cli/internal/jsav"
)

func TestV19_SetVehiclePlateStripsFixedPlateTextWord(t *testing.T) {
	// Build a synthetic vehicle payload carrying a real Save Garage v1.57.0 fixed plate_text
	// override word (0x8ef0e7d4 = "BN8  21X"), a non-plate part word, an extra Tag 2 TLV,
	// and a Tag 7 license plate.
	const fixedPlateWord uint32 = 0x8ef0e7d4
	const normalPartWord uint32 = 0x11223344
	const carPlateWord uint32 = 0x2d08d0f8 // Leonida Classic White (car)
	words := []uint32{normalPartWord, fixedPlateWord, carPlateWord}
	partsLen := 4 + len(words)*4
	tag2Payload := []byte{0xde, 0xad, 0xbe, 0xef}
	total := 38 + partsLen + (12 + len(tag2Payload)) + 20 + 12
	blob := make([]byte, total)
	binary.LittleEndian.PutUint32(blob[0:4], uint32(total))
	binary.LittleEndian.PutUint32(blob[8:12], 10)
	binary.LittleEndian.PutUint32(blob[12:16], 1)
	binary.LittleEndian.PutUint32(blob[16:20], 0xaaaa1111)
	binary.LittleEndian.PutUint32(blob[20:24], joaat.Hash("comet7"))
	binary.LittleEndian.PutUint16(blob[24:26], 0x0042)
	binary.LittleEndian.PutUint32(blob[26:30], 1)
	binary.LittleEndian.PutUint32(blob[30:34], uint32(partsLen))
	binary.LittleEndian.PutUint32(blob[38:42], uint32(len(words)))
	for i, w := range words {
		binary.LittleEndian.PutUint32(blob[42+i*4:46+i*4], w)
	}
	p := 42 + len(words)*4
	binary.LittleEndian.PutUint32(blob[p:p+4], 2)
	binary.LittleEndian.PutUint32(blob[p+4:p+8], uint32(len(tag2Payload)))
	copy(blob[p+12:p+12+len(tag2Payload)], tag2Payload)
	p += 12 + len(tag2Payload)
	binary.LittleEndian.PutUint32(blob[p:p+4], 7)
	binary.LittleEndian.PutUint32(blob[p+4:p+8], 8)
	copy(blob[p+12:p+20], "BN8  21X")
	p += 20
	binary.LittleEndian.PutUint32(blob[p:p+4], 0xffffffff)
	binary.LittleEndian.PutUint32(blob[p+4:p+8], 2)

	blobInts := make([]int64, len(blob))
	for i, b := range blob {
		blobInts[i] = int64(b)
	}
	origCRC := crc32.ChecksumIEEE(blob)

	invJSON := fmt.Sprintf(`{"$0x789bdd41":[{`+
		`"$0xd558e4da":{"$data":[100]},`+
		`"$0xfc8f2620":{"$0xb4bfeab1":{"$data":[100]},"$0xc5730137":{"$data":[0]},"$0xbe8e255c":{"$data":[%d]},"$0x12ae4287":{"$data":[%d]},"$0xe3fead7a":{"$data":[1]},"$0x2084152a":{"$data":[false]}},`+
		`"$0x6ebbccb1":{"$0xb4bfeab1":{"$data":[200]},"$0xc5730137":{"$data":[0]},"$0xbe8e255c":{"$data":[%d]},"$0x12ae4287":{"$data":[%d]},"$0xd65b1f97":{"$data":[%d]},"$0x6a775761":{"$data":[0]}},`+
		`"$0xabb1e011":{"$data":[1,2]}`+
		`}]}`, joaat.Hash("garage_01"), joaat.Hash("slotid_garage"), joaat.Hash("comet7"), joaat.Hash("slotid_vehicle_0"), 0x12345678)

	payJSON := fmt.Sprintf(`{"$0x74b31be3":[{"$0x1b60404d":%d,"$0x68c27e33":1,"$0x5405a4f4":%d,"$0x08ccb621":{"$content":"char_array","$data":%s}}]}`,
		0x12345678, origCRC, formatInt64ArrayJSON(blobInts))

	raw := makeSyntheticJSAV(t, map[uint32]string{
		BlockInventory:   invJSON,
		BlockVehPayloads: payJSON,
	})

	next, msg, err := SetVehiclePlate(raw, 0, "GTALAB")
	if err != nil {
		t.Fatalf("SetVehiclePlate failed: %v", err)
	}
	if !strings.Contains(msg, "stripped 1 fixed plate_text override word") {
		t.Fatalf("expected stripped plate_text note in message, got %q", msg)
	}

	c, err := jsav.Parse(next)
	if err != nil {
		t.Fatal(err)
	}
	pBody, _, _ := c.DecodeBlock(BlockVehPayloads)
	el := pBody["$0x74b31be3"].([]any)[0].(map[string]any)
	gotInts := extractInt64Data(el["$0x08ccb621"])
	gotBlob := make([]byte, len(gotInts))
	for i, v := range gotInts {
		gotBlob[i] = byte(v & 0xff)
	}
	if len(gotBlob) != len(blob)-4 {
		t.Fatalf("expected blob shrunk by 4 bytes (%d -> %d), got %d", len(blob), len(blob)-4, len(gotBlob))
	}
	gotWords, gotTLVs, err := parseVehicleRecordLayout(gotBlob)
	if err != nil {
		t.Fatalf("parseVehicleRecordLayout after edit: %v", err)
	}
	if len(gotWords) != 2 || gotWords[0] != normalPartWord || gotWords[1] != carPlateWord {
		t.Fatalf("expected [0x%08x, 0x%08x] after stripping fixed plate word, got %x", normalPartWord, carPlateWord, gotWords)
	}
	if len(gotTLVs) != 2 || gotTLVs[0].Tag != 2 || gotTLVs[1].Tag != 7 {
		t.Fatalf("expected Tag 2 and Tag 7 preserved, got %+v", gotTLVs)
	}
	if string(gotBlob[gotTLVs[0].Offset:gotTLVs[0].Offset+4]) != string(tag2Payload) {
		t.Fatalf("Tag 2 payload corrupted after shift")
	}
	if plate, ok := extractVehicleBlobPlate(gotBlob); !ok || plate != "GTA  LAB" {
		t.Fatalf("expected plate 'GTA  LAB', got (%q, %v)", plate, ok)
	}
	gotCRC, _ := asUint32(el["$0x5405a4f4"])
	if wantCRC := crc32.ChecksumIEEE(gotBlob); gotCRC != wantCRC {
		t.Fatalf("CRC32 mismatch: got 0x%08x, want 0x%08x", gotCRC, wantCRC)
	}
}

func TestV19_PlateDesignsListAndSet(t *testing.T) {
	designs := ListPlateDesigns()
	if len(designs) != 94 {
		t.Fatalf("expected 94 Save Garage v1.57.0 plate designs, got %d", len(designs))
	}
	shopCnt := 0
	for _, d := range designs {
		if d.Shop {
			shopCnt++
		}
	}
	if shopCnt != 38 {
		t.Fatalf("expected 38 shop-sold plate designs, got %d", shopCnt)
	}

	// Build a car payload with Leonida Classic White (car word 0x2d08d0f8) and a bike payload with bike word 0x78f898f6
	carBlob, carCRC, err := buildStockVehicleBlob(0x11112222, joaat.Hash("comet7"), 0x10000001, []uint32{0x12345678, 0x2d08d0f8}, "CAR  001")
	if err != nil {
		t.Fatal(err)
	}
	bikeBlob, bikeCRC, err := buildStockVehicleBlob(0x33334444, joaat.Hash("bati"), 0x10000002, []uint32{0x87654321, 0x78f898f6}, "BIK  002")
	if err != nil {
		t.Fatal(err)
	}
	toInts := func(b []byte) []int64 {
		out := make([]int64, len(b))
		for i, v := range b {
			out[i] = int64(v)
		}
		return out
	}

	invJSON := fmt.Sprintf(`{"$0x789bdd41":[{`+
		`"$0xd558e4da":{"$data":[100]},`+
		`"$0xfc8f2620":{"$0xb4bfeab1":{"$data":[100]},"$0xc5730137":{"$data":[0]},"$0xbe8e255c":{"$data":[%d]},"$0x12ae4287":{"$data":[%d]},"$0xe3fead7a":{"$data":[1]},"$0x2084152a":{"$data":[false]}},`+
		`"$0x6ebbccb1":{"$0xb4bfeab1":{"$data":[200,201]},"$0xc5730137":{"$data":[0,0]},"$0xbe8e255c":{"$data":[%d,%d]},"$0x12ae4287":{"$data":[%d,%d]},"$0xd65b1f97":{"$data":[%d,%d]},"$0x6a775761":{"$data":[0,0]}},`+
		`"$0xabb1e011":{"$data":[1,2,18]}`+
		`}]}`, joaat.Hash("garage_02"), joaat.Hash("slotid_garage"), joaat.Hash("comet7"), joaat.Hash("bati"), joaat.Hash("slotid_vehicle_0"), joaat.Hash("slotid_vehicle_1"), 0x10000001, 0x10000002)

	payJSON := fmt.Sprintf(`{"$0x74b31be3":[`+
		`{"$0x1b60404d":%d,"$0x68c27e33":1,"$0x5405a4f4":%d,"$0x08ccb621":{"$content":"char_array","$data":%s}},`+
		`{"$0x1b60404d":%d,"$0x68c27e33":1,"$0x5405a4f4":%d,"$0x08ccb621":{"$content":"char_array","$data":%s}}`+
		`]}`, 0x10000001, carCRC, formatInt64ArrayJSON(toInts(carBlob)), 0x10000002, bikeCRC, formatInt64ArrayJSON(toInts(bikeBlob)))

	raw := makeSyntheticJSAV(t, map[uint32]string{
		BlockInventory:   invJSON,
		BlockVehPayloads: payJSON,
	})

	// Non-shop design refused without allowExperimental
	if _, _, err := SetVehiclePlateDesign(raw, 0, "San Andreas", false); err == nil {
		t.Fatal("expected non-shop plate design 'San Andreas' to be refused without --allow-experimental")
	}
	// Apply San Andreas to car #0 (with allowExperimental) -> must write car word 0x53053264
	step1, msg1, err := SetVehiclePlateDesign(raw, 0, "San Andreas", true)
	if err != nil {
		t.Fatalf("SetVehiclePlateDesign car failed: %v", err)
	}
	if !strings.Contains(msg1, "0x53053264") {
		t.Fatalf("expected car word 0x53053264 in message, got %q", msg1)
	}
	// Apply Leonida Oranges (shop-sold) to bike #1 (without allowExperimental) -> must write bike word 0xc56e03b4
	step2, msg2, err := SetVehiclePlateDesign(step1, 1, "Leonida Oranges", false)
	if err != nil {
		t.Fatalf("SetVehiclePlateDesign bike failed: %v", err)
	}
	if !strings.Contains(msg2, "0xc56e03b4") || !strings.Contains(msg2, "bike word") {
		t.Fatalf("expected bike word 0xc56e03b4 in message, got %q", msg2)
	}

	c, _ := jsav.Parse(step2)
	pBody, _, _ := c.DecodeBlock(BlockVehPayloads)
	for i, want := range []struct {
		word  uint32
		plate string
	}{
		{0x53053264, "CAR  001"},
		{0xc56e03b4, "BIK  002"},
	} {
		el := pBody["$0x74b31be3"].([]any)[i].(map[string]any)
		gi := extractInt64Data(el["$0x08ccb621"])
		gb := make([]byte, len(gi))
		for j, v := range gi {
			gb[j] = byte(v & 0xff)
		}
		words, _, err := parseVehicleRecordLayout(gb)
		if err != nil {
			t.Fatalf("veh #%d layout error: %v", i, err)
		}
		if len(words) != 2 || words[1] != want.word {
			t.Fatalf("veh #%d words=%x, want second word 0x%08x", i, words, want.word)
		}
		if pl, ok := extractVehicleBlobPlate(gb); !ok || pl != want.plate {
			t.Fatalf("veh #%d plate=%q (%v), want %q", i, pl, ok, want.plate)
		}
	}
}

func TestV19_AddCarTrunkAndFactoryCarSpotGuard(t *testing.T) {
	// 2-car garage with a factory car (key == 0) parked in slotid_vehicle_1 (V_PARK = slotid_vehicle_1).
	// Save Garage's 2-car spot order tries slot 1 before slot 0 — our guard MUST see the factory car
	// and place the newly added Tempesta in slotid_vehicle_0 with a 2-slot trunk row!
	slot0 := joaat.Hash("slotid_vehicle_0")
	slot1 := joaat.Hash("slotid_vehicle_1")
	invJSON := fmt.Sprintf(`{"$0x3f438985":{"$0xd3f59a5e":{"$0x789bdd41":[{`+
		`"$0xd558e4da":{"$data":[100,101]},`+
		`"$0xfc8f2620":{"$0xb4bfeab1":{"$data":[100,101]},"$0xc5730137":{"$data":[0,0]},"$0xbe8e255c":{"$data":[%d,%d]},"$0x12ae4287":{"$data":[%d,%d]},"$0xe3fead7a":{"$data":[1,1]},"$0x63b44f39":{"$data":[false,false]}},`+
		`"$0x6ebbccb1":{"$0xb4bfeab1":{"$data":[200]},"$0xc5730137":{"$data":[1]},"$0xbe8e255c":{"$data":[%d]},"$0x12ae4287":{"$data":[0]},"$0xe3fead7a":{"$data":[1]},"$0x3ac987de":{"$data":[0]},"$0xc63eb2eb":{"$data":[%d]},"$0x851442d9":{"$data":[1001]},"$0xb3d46c50":{"$data":[0]},"$0xa5a2cfed":{"$data":[0]},"$0xd65b1f97":{"$data":[0]},"$0x28ce0fff":{"$data":[32]},"$0xfb1eff6a":{"$data":[0]},"$0xb4ca9f4d":{"$data":[0]},"$0xa0481ea1":{"$data":[0]},"$0xcba9e511":{"$data":[0]},"$0x6a775761":{"$data":[0]}},`+
		`"$0xabb1e011":{"$data":[1,17,2]}`+
		`}]}}}`,
		joaat.Hash("sp_player"), joaat.Hash("garage_02"),
		joaat.Hash("slotid_character_0"), joaat.Hash("slotid_garage"),
		joaat.Hash("tulip"), int32(slot1))

	raw := makeSyntheticJSAV(t, map[uint32]string{
		BlockInventory:   invJSON,
		BlockVehPayloads: `{"$0x3f438985":{"$0x7e56d644":{"$0x74b31be3":[]}}}`,
	})

	spec := StockVehicleInput{
		ModelHash: joaat.Hash("tempesta"),
		Name:      "Pegassi Tempesta",
		SpecHash:  0x22334455,
		Parts:     []uint32{0x11111111, 0x22222222},
		PS5Sure:   true,
	}
	next, msg, err := AddStockVehicle(raw, spec, false, false)
	if err != nil {
		t.Fatalf("AddStockVehicle failed: %v", err)
	}
	if !strings.Contains(msg, "+2-slot trunk") {
		t.Fatalf("expected '+2-slot trunk' note in message, got %q", msg)
	}

	c, _ := jsav.Parse(next)
	inv, _, _ := c.DecodeBlock(BlockInventory)
	inv0 := inv["$0x789bdd41"].([]any)[0].(map[string]any)
	vsub := inv0["$0x6ebbccb1"].(map[string]any)
	vSlots := extractUint32Data(vsub["$0x12ae4287"])
	if len(vSlots) != 2 || vSlots[1] != slot0 {
		t.Fatalf("expected added car to avoid factory car's slot1 and land in slot0 (0x%08x), got %x", slot0, vSlots)
	}
	vUIDs := extractInt64Data(vsub["$0xb4bfeab1"])
	addedUID := vUIDs[1]
	reg := extractInt64Data(inv0["$0xd558e4da"])
	mainSub := inv0["$0xfc8f2620"].(map[string]any)
	mItems := extractUint32Data(mainSub["$0xbe8e255c"])
	mSlots := extractUint32Data(mainSub["$0x12ae4287"])
	mParents := extractInt64Data(mainSub["$0xc5730137"])
	mEq := extractBoolData(mainSub["$0x63b44f39"])

	wantTrunkItem := joaat.Hash("vehicle_trunk_storage_2")
	wantTrunkSlot := joaat.Hash("slotid_trunk")
	foundTrunk := false
	for i := range mItems {
		if mItems[i] == wantTrunkItem && mSlots[i] == wantTrunkSlot {
			pIdx := int(mParents[i])
			if pIdx >= 0 && pIdx < len(reg) && reg[pIdx] == addedUID && !mEq[i] {
				foundTrunk = true
			}
		}
	}
	if !foundTrunk {
		t.Fatalf("expected vehicle_trunk_storage_2 row at slotid_trunk (eq=false) parented to added vehicle UID %d", addedUID)
	}
}

func TestV19_CollectiblesHideoutWatchAndWymanShellGuards(t *testing.T) {
	// Verify every one of the 8 hideout watch keys matches an entry in provenWatchHashes!
	provenSet := make(map[uint32]bool, len(provenWatchHashes))
	for _, h := range provenWatchHashes {
		provenSet[h] = true
	}
	for _, hw := range hideoutWatchPairs {
		if h := joaat.Hash("watch" + hw.WatchName); !provenSet[h] {
			t.Fatalf("hideout watch %q (0x%08x) missing from provenWatchHashes", hw.WatchName, h)
		}
	}
	// Include:
	//  - watchcrowex013 (Kingpin Bowling hideout watch) -> hideout NOT taken -> MUST be held out!
	//  - watchcrowex009 (Palmer Fishing Warehouse hideout watch) -> hideout watch slot IS taken -> MUST be marked!
	//  - watchcrowex001 (regular luxury watch) -> MUST be marked!
	//  - 0x459290fb (Wyman classic car shell) -> MUST NEVER be marked!
	wHeld := joaat.Hash("watchcrowex013")
	wTaken := joaat.Hash("watchcrowex009")
	wNormal := joaat.Hash("watchcrowex001")
	const wymanShell uint32 = 0x459290fb

	colJSON := fmt.Sprintf(`{"$0x3f438985":{"$0xe4fcc5fa":{`+
		`%q:{%q:{"$data":[%d,%d,%d,%d]},%q:{"$data":[0,0,0,0]},%q:{"$data":[0,0,0,0]}},`+
		`%q:{%q:{"$data":[%d]},%q:{"$data":[0]},%q:{"$data":[0]},%q:{"$data":[0]},%q:{"$data":[0]}}`+
		`}}}`,
		KeyCollUnique, KeyCollKeys, wHeld, wTaken, wNormal, wymanShell, KeyCollTime, KeyCollFlags,
		KeyCollInfinite, KeyCollKeys, joaat.Hash("collectible_card_01"), KeyCollTime, KeyCollFlags, KeyCollCount, KeyCollTurnedIn)

	// Stats block: Palmer Fishing Warehouse has watch slot 0x1a4b1e08 with item=0x6a3946ae (Crowex Watch) and taken=true.
	// Kingpin Bowling has watch slot 0x1a4b1e08 with item=0x6a3946ae and taken=false.
	bItem := uint32(0x6112a557)
	bTaken := uint32(0x0e3a164e)
	bNumColl := joaat.Hash("numcollected")
	qSlot := uint32(0x1a4b1e08)
	qColl := joaat.Hash("collectibles")
	oStory := joaat.Hash("story")
	oPalmer := joaat.Hash("compoundlapolillanegrafishwarehouse")
	oKingpin := joaat.Hash("compoundkoltbowlingalley")

	statsJSON := fmt.Sprintf(`{"$0x3f438985":{"$0x0635cbd9":{`+
		`"$0x50983a95":{"$data":[%d,%d,%d]},`+
		`"$0x592f1d24":{"$data":[%d,%d]},`+
		`"$0xe93457ea":{"$data":[%d,%d,%d]},`+
		`"$0x085ee24c":{"$0x92f37a48":{"$data":[0,0,2]},"$0x4d20ff5b":{"$data":[0,0,1]},"$0x46be9d78":{"$data":[1,2,0]},"$0x450ce2f0":{"$data":[%d,%d,0]}},`+
		`"$0x77096582":{"$0x92f37a48":{"$data":[1,1]},"$0x4d20ff5b":{"$data":[0,0]},"$0x46be9d78":{"$data":[1,2]},"$0x450ce2f0":{"$data":[true,false]}}`+
		`}}}`, bItem, bTaken, bNumColl, qSlot, qColl, oStory, oPalmer, oKingpin, uint32(0x6a3946ae), uint32(0x6a3946ae))

	raw := makeSyntheticJSAV(t, map[uint32]string{
		BlockCollectibles: colJSON,
		BlockStats:        statsJSON,
	})

	next, acts, err := EditRealCompletion(raw, RealCompletionOptions{Collectibles: true})
	if err != nil {
		t.Fatalf("EditRealCompletion Collectibles failed: %v", err)
	}
	joined := strings.Join(acts, " | ")
	if !strings.Contains(joined, "held out 1 uncleared gang hideout watch") {
		t.Fatalf("expected hideout watch hold-out notice, got %q", joined)
	}

	c, _ := jsav.Parse(next)
	colBody, _, _ := c.DecodeBlock(BlockCollectibles)
	uFlags := extractInt64Data(colBody[KeyCollUnique].(map[string]any)[KeyCollFlags])
	if uFlags[0] != 0 {
		t.Fatalf("uncleared hideout watch crowex013 MUST remain unmarked (0), got %d", uFlags[0])
	}
	if uFlags[1] != 5 {
		t.Fatalf("taken hideout watch crowex009 MUST be marked (5), got %d", uFlags[1])
	}
	if uFlags[2] != 5 {
		t.Fatalf("normal watch crowex001 MUST be marked (5), got %d", uFlags[2])
	}
	if uFlags[3] != 0 {
		t.Fatalf("Wyman shell 0x459290fb MUST NEVER be marked (0), got %d", uFlags[3])
	}
}

func TestV19_PhysiqueBodyLookSyncAndSlot14Protected(t *testing.T) {
	luH, jaH := joaat.Hash("lucia"), joaat.Hash("jason")
	attrs := make([]int64, 37)
	for i := range attrs {
		attrs[i] = 50
	}
	attrs[14] = 60 // BodyWeight (slot 14) — must NOT be overwritten by --skills!
	attrs[29] = 40 // Muscle look (slot 29)
	attrsJSON, _ := json.Marshal(attrs)

	playerJSON := fmt.Sprintf(`{"$0x3f438985":{"$0x22a87829":{"$0xdad204f6":[`+
		`{"$0xacec22be":{"$data":"0x%08x"},"$0x749dbb9e":{"$content":"int_array","$data":%s},"$0x177caa16":-25.000000},`+
		`{"$0xacec22be":{"$data":"0x%08x"},"$0x749dbb9e":{"$content":"int_array","$data":%s},"$0x177caa16":-25.000000}`+
		`]}}}`, luH, attrsJSON, jaH, attrsJSON)

	physJSON := `{"$0x3f438985":{"$0x46f14889":{"$0x45a134ec":{` +
		`"$0x149f1b42":{"$0x2c4379f2":1,"$0x6d5fdcac":0,"$0x98a91935":5,"$0x1f03ac22":1,"$0x08afad69":0,"$0x381bd0ae":1,"$0xbbacaf36":0,"$0xd3de8c6b":1,"$0x168792d9":0},` +
		`"$0x6e3c5198":{"$0x2c4379f2":4,"$0x6d5fdcac":0,"$0x98a91935":16,"$0x1f03ac22":1,"$0x08afad69":0,"$0x381bd0ae":1,"$0xbbacaf36":0,"$0xd3de8c6b":1,"$0x168792d9":0}` +
		`}}}}`

	bCur := joaat.Hash("currentlevel")
	qMus := joaat.Hash("muscle")
	qCar := joaat.Hash("cardio")
	qFoc := joaat.Hash("focus")
	qWgt := joaat.Hash("weight")
	oLu := joaat.Hash("charlucia")
	oJa := joaat.Hash("charjason")
	statsJSON := fmt.Sprintf(`{"$0x3f438985":{"$0x0635cbd9":{`+
		`"$0x50983a95":{"$data":[%d]},`+
		`"$0x592f1d24":{"$data":[%d,%d,%d,%d]},`+
		`"$0xe93457ea":{"$data":[%d,%d]},`+
		`"$0x085ee24c":{"$0x92f37a48":{"$data":[0,0,0,0,0,0,0,0]},"$0x4d20ff5b":{"$data":[0,1,2,3,0,1,2,3]},"$0x46be9d78":{"$data":[0,0,0,0,1,1,1,1]},"$0x450ce2f0":{"$data":[1,1,1,1,4,1,1,1]}}`+
		`}}}`, bCur, qMus, qCar, qFoc, qWgt, oLu, oJa)

	raw := makeSyntheticJSAV(t, map[uint32]string{
		BlockPlayer:       playerJSON,
		BlockCharPhysique: physJSON,
		BlockStats:        statsJSON,
	})

	// 1. --skills 99 must raise the 7 real skill slots and leave slot 14 (BodyWeight = 60) untouched!
	sk := 99
	afterSkills, _, err := EditPlayer(raw, PlayerEdit{Skills: &sk})
	if err != nil {
		t.Fatalf("EditPlayer Skills failed: %v", err)
	}
	c1, _ := jsav.Parse(afterSkills)
	p1, _, _ := c1.DecodeBlock(BlockPlayer)
	luAttrs1 := extractInt64Data(p1["$0xdad204f6"].([]any)[0].(map[string]any)["$0x749dbb9e"])
	if luAttrs1[14] != 60 {
		t.Fatalf("slot 14 (BodyWeight) must NOT be modified by --skills (Save Garage v1.54+), got %d", luAttrs1[14])
	}
	if luAttrs1[9] != 99 || luAttrs1[35] != 99 {
		t.Fatalf("expected skill slots 9 and 35 raised to 99, got %d and %d", luAttrs1[9], luAttrs1[35])
	}

	// 2. RepairJasonStrength must clamp Jason to strength 3, weight 0, AND sync slot 29 -> 100 & slot 14 -> 40!
	repaired, acts, err := RepairJasonStrength(afterSkills)
	if err != nil {
		t.Fatalf("RepairJasonStrength failed: %v", err)
	}
	if !strings.Contains(strings.Join(acts, " | "), "slot 29 muscle=100, slot 14 weight=40") {
		t.Fatalf("expected Jason body look sync in repair actions, got %v", acts)
	}
	c2, _ := jsav.Parse(repaired)
	p2, _, _ := c2.DecodeBlock(BlockPlayer)
	jaAttrs2 := extractInt64Data(p2["$0xdad204f6"].([]any)[1].(map[string]any)["$0x749dbb9e"])
	if jaAttrs2[29] != 100 || jaAttrs2[14] != 40 {
		t.Fatalf("expected Jason 0x22a87829 slot 29=100, slot 14=40, got (%d, %d)", jaAttrs2[29], jaAttrs2[14])
	}
}
