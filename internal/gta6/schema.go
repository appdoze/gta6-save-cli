package gta6

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"gta6-save-cli/internal/joaat"
)

// Core GTA VI JSAV v3 block hashes (observed on real PS5 PPSA38500 & PPSA01547 saves).
const (
	BlockInventory         uint32 = 0xd3f59a5e
	BlockStats             uint32 = 0x0635cbd9
	BlockWorldClock        uint32 = 0x765fb4e3 // SimpleVariables
	BlockWorldPersist      uint32 = 0x5399d3f4 // Persistence clock mirror
	BlockInitialSpawn      uint32 = 0xec2a7ce9 // ScriptInitialSpawn (LastTimeOfDay + active character mirror)
	BlockActivePed         uint32 = 0xe528fe31
	BlockPlayer            uint32 = 0x22a87829
	BlockLooks             uint32 = 0x9653b39d
	BlockFogOfWar          uint32 = 0x6ac593ca
	BlockChallenges        uint32 = 0x3000010d
	BlockUnlockList0       uint32 = 0x6df5d2cf // Unlock list page 0 (36 of 62 cheats + tools)
	BlockToolsUnlock       uint32 = 0x7f587594 // Unlock list page 1 (26 of 62 cheats incl. Super Jump + tools)
	BlockVehPayloads       uint32 = 0x7e56d644
	BlockVehTracking       uint32 = 0x39f9d084 // ScriptVehicleTracking
	BlockPhone             uint32 = 0x96f1a1c3 // Phone apps bitfield ($0x13964c2c)
	BlockLedger            uint32 = 0x6296c122
	BlockAmbientObjective  uint32 = 0x86572177 // ScriptAmbientObjective (Save Garage engine/garagetracker.py:47)
	BlockContentPersistent uint32 = 0xc5c89169 // ScriptContentPersistent (Save Garage engine/garagetracker.py:49)
	BlockGameCompletion    uint32 = 0x5299e475 // ScriptGameCompletion (Save Garage engine/tasks.py:11)

	ItemMoneyCat        uint32 = 0x7c407083
	ItemSPPlayer        uint32 = 0x48c58e62 // joaat("sp_player") — shared root UID between Lucia & Jason in normal saves (Save Garage engine/consumables.py:157)
	ItemHouseStash      uint32 = 0xf03af3b9 // House stash cash box ($0..$20,000)
	ItemRainyDayFund    uint32 = 0x809f0363 // Jason's rainy day fund ($0..$1,000,000)
	ItemAdvancedTracker uint32 = 0xbcd8a25f // joaat("advanced_tracker") — causes mod shop refusal

	SlotCash               uint32 = 0xf8248dc6
	FrozenParent           uint32 = 0xb26ad4a1 // joaat("bank_frozen")
	SlotAmmo               uint32 = 0xb0117842
	SlotWardrobeArmorTorso uint32 = 0x9fd13851 // joaat("slotid_wardrobe_armor_torso")
	SlotLockerArmor01      uint32 = 0x1d9bc810 // joaat("slotid_locker_armor_01")
	SlotLockerArmor02      uint32 = 0xf4c2765e // joaat("slotid_locker_armor_02")
	SlotLockerArmor03      uint32 = 0xc2cd9275 // joaat("slotid_locker_armor_03")

	StatTotalProgress uint32 = 0xd3526971
	QualOverall       uint32 = 0x00000000
	QualStory         uint32 = 0xae6e9c22

	CharHashLucia uint32 = 0xd058819f
	CharHashJason uint32 = 0x072b3ff4

	StoryCheatMarker uint32 = 0xca39875f
	CheatSuperJumpID uint32 = 0x5469bc9c // joaat("unlock_cheat_player_jump_super") (62nd cheat, Save Garage engine/cheatdata.py:37)

	BankFullyHitFlags   int64 = 0x80680 // hit (0x80000) | fully hit (0x80) | registers (0x200) | safe (0x400)
	PhoneAppsUnlockMask int64 = 8111    // Every app bit seen in played saves (unlocks Scooter Bros in Ch. 1)

	MaxPocketCash     int64   = 20000
	MaxHouseStash     int64   = 20000
	MaxRainyDayFund   int64   = 1000000
	MaxFamilySavings  int64   = 2000000
	MaxBankBalance    int64   = 999999999
	MaxCheckingStack  int64   = 1500000
	MaxSafeHealth     float64 = 250.0
	MaxGaragePhone    int     = 40
	KnownFogTotal     int     = 889
	GarageVehBitSet   int64   = 32   // 0x20: game-authentic garage VehicleBitSets (Save Garage engine/garage.py:287,323)
	MaxSafeBankStacks int     = 100  // Save Garage engine/money.py:95 (STACK_CAP; >100 extra stacks can freeze purchases, issue #21)
	ItemMaxSeen       int     = 5492 // Save Garage v1.56.0 engine/money.py:120 (ITEM_SEEN: fresh retail saves observed up to 5,492 items)
	ItemHeadroom      int     = 300  // Save Garage v1.56.0 engine/money.py:122 (ITEM_HEADROOM above ItemMaxSeen)
)

// ItemCapFor returns the safe Items array budget for an inventory currently holding current entries
// (Save Garage v1.56.0 engine/money.py:126 item_cap: max(5492 + 300, current), never refusing a
// retail save for items it already holds).
func ItemCapFor(current int) int {
	capN := ItemMaxSeen + ItemHeadroom
	if current > capN {
		return current
	}
	return capN
}

// CheckingBoxSpec defines one BuckMe checking money box in game fill order
// (Save Garage engine/money.py:76-79: STANDARD 15k + SILVER 85k + GOLD 400k + BLACK 1.5M = $2,000,000).
type CheckingBoxSpec struct {
	BoxItem   uint32
	MoneySlot uint32
	Cap       int64
}

var KnownCheckingBoxes = []CheckingBoxSpec{
	{BoxItem: 0x26457c8e, MoneySlot: 0x006854cf, Cap: 15000},
	{BoxItem: 0x33894998, MoneySlot: 0x81cc2559, Cap: 85000},
	{BoxItem: 0x00fc0216, MoneySlot: 0x9e5f7b71, Cap: 400000},
	{BoxItem: 0xdb44180c, MoneySlot: 0x33aff5cf, Cap: 1500000},
}

// ForeignBankBoxHashes lists Family Savings big boxes that older editors placed under bank_checking
// (non-spendable in BuckMe; Save Garage engine/money.py:63-65, 867-882).
var ForeignBankBoxHashes = map[uint32]bool{
	0xa61b8949: true, // 400,000 Family Savings box
	0x6ab81283: true, // 500,000 Family Savings box
	0x88e64edf: true, // 1,000,000 Family Savings box
}

var bankSlotCaps = map[uint32]int64{
	0x006854cf: 15000,
	0x81cc2559: 85000,
	0x9e5f7b71: 400000, // Save Garage engine/money.py:78 (GOLD tier: 15k+85k+400k=$500k; BLACK +1.5M=$2M)
	0x33aff5cf: MaxCheckingStack,
}

var savingsSlotCaps = map[uint32]int64{
	0x937a1270: 5000,
	0x788d0627: 95000,
	0xa4373f43: 400000,
	0x8d339a67: 500000,
	0x3afc3978: 1000000,
}

// KnownAmmoCaps maps each ammo item JOAAT hash to its PS5-safe game cap (matching Save Garage item_caps.json).
var KnownAmmoCaps = map[uint32]int64{
	joaat.Hash("ammo_pistol"):                 100,
	joaat.Hash("ammo_shotgun"):                100,
	joaat.Hash("ammo_revolver"):               100,
	joaat.Hash("ammo_marksman"):               120,
	joaat.Hash("ammo_rifle"):                  300,
	joaat.Hash("ammo_smg"):                    300,
	joaat.Hash("ammo_sniper"):                 80,
	joaat.Hash("ammo_mg"):                     200,
	joaat.Hash("ammo_minigun"):                300,
	joaat.Hash("ammo_sporting"):               200,
	joaat.Hash("ammo_thrown_grenade"):         5,
	joaat.Hash("ammo_thrown_bomb"):            5,
	joaat.Hash("ammo_molotov"):                5,
	joaat.Hash("ammo_thrown_flashbang"):       5,
	joaat.Hash("ammo_launched_rpg"):           5,
	joaat.Hash("ammo_launched_homing"):        5,
	joaat.Hash("ammo_special_flare"):          6,
	joaat.Hash("ammo_launched_spear"):         10,
	joaat.Hash("ammo_launched_grenade"):       12,
	joaat.Hash("ammo_launched_grenade_smoke"): 12,
	joaat.Hash("ammo_special_stun"):           12,
	joaat.Hash("ammo_pistol_rubber"):          100,
	joaat.Hash("ammo_shotgun_bag"):            100,
	joaat.Hash("ammo_rifle_rubber"):           300,
	joaat.Hash("ammo_sniper_non_lethal"):      80,
}

// KnownTools lists GTA VI unlockable tool hashes across unlock blocks 0x6df5d2cf / 0x7f587594.
var KnownTools = []struct {
	Hash uint32
	Name string
}{
	{0xa120af7b, "Binoculars"},
	{0x291f11d3, "Bolt cutters"},
	{0x7f0af9fe, "Crowbar"},
	{0xeba4bbde, "Flashlight"},
	{0x80718941, "Key cloner"},
	{0x54e65fba, "Lockpick"},
	{0xd17e2826, "Metal detector"},
	{0x2dec0628, "Plate changer"},
	{0xc7b2d735, "Screwdriver"},
	{0xb1a3c751, "Slim jim"},
	{0x311b5b76, "Tracker jammer"},
}

// KnownCheatUnlockIDs holds all 62 cheat unlock item IDs in blocks 0x6df5d2cf and 0x7f587594
// (61 PS5-verified cheats from EizoVoid's GTA-VI-61-CheatCodes-Unlocker / Save Garage cheatdata.py
// plus the 62nd cheat Super Jump 0x5469bc9c from Save Garage v1.43.7, GPL-3.0).
var KnownCheatUnlockIDs = []uint32{
	0x7f287fc1, 0x1dbf68a3, 0x008ed056, 0xb4d6e48e, 0xc8ebd173, 0x19129ec4,
	0x469e81ec, 0xaa4633e9, 0xd0a22d4c, 0xfde0f9ee, 0x9dee5781, 0x3adb11e6,
	0x813bb5b8, 0x6f326b08, 0x65f55e03, 0x92817186, 0x64957d65, 0xf57f51bf,
	0x6c8e9cd4, 0x56bb6e7c, 0x1e0527b4, 0x8d026b8a, 0x139e9b12, 0xb92c5887,
	0xf0623e2a, 0x2891bfcc, 0xafbb1143, 0x17f89863, 0xd6b40416, 0x298f1645,
	0x04d370a8, 0x2429a411, 0x9cd9ebef, 0x474db6d9, 0x26404ec9, 0xe13de1d8,
	0x6a5de5c5, 0xa7ad0fda, 0xc6d9590b, 0xbb1b89c4, 0x0e0ac767, 0x2f1e4968,
	0xe117791c, 0xd5998d92, 0x9b194b6f, 0xd32171b5, 0xa43f93f2, 0xb5fe376f,
	0x7ec5c8ff, 0x90676c42, 0x5b080184, 0x6cd2a519, 0x8053cbf3, 0x91e96f1e,
	0x5b9e0288, 0xbb75eddf, 0xa8d04890, 0xbb7eeded, 0x853f816f, 0x980126f2,
	0xf1bbda66, CheatSuperJumpID,
}

// KnownOutfitHiderHashes lists PS5-confirmed garment hashes that cause the game to hide an entire saved outfit.
var KnownOutfitHiderHashes = map[uint32]string{
	0xd63d6549: "Jason sports gloves (hides outfit)",
	0x39fc8baa: "Lucia military vest (hides outfit)",
	0xe54125f5: "Work boots (hides outfit)",
	0x03fc7fc1: "Green vest / Bird in the Hand (hides outfit)",
	0x82c4094b: "Bird in the Hand piece (hides outfit)",
}

// KnownVestArmorSlots lists all inventory slots that lock the permanent body armor vest color.
var KnownVestArmorSlots = map[uint32]bool{
	SlotWardrobeArmorTorso: true,
	SlotLockerArmor01:      true,
	SlotLockerArmor02:      true,
	SlotLockerArmor03:      true,
}

// HoopAndAholDiscoveryHashes lists the 5 county basketball hoop discovery categories + Ahol street art (112 pieces).
var HoopAndAholDiscoveryHashes = map[uint32]string{
	0x7cb6fc16: "basketball_vicedalecounty",
	0x3b81b871: "basketball_marianacounty",
	0x007b0d05: "basketball_kellycounty",
	0xd6327067: "basketball_leonardcounty",
	0x08957af2: "basketball_lummoxcounty",
	0x570bff9c: "ahol_street_art",
}

var challengeSetLabels = map[string]string{
	"0x348d4be2": "Achievements",
	"0xe7c89bfd": "Action awards",
	"0xd6d53427": "Cheat unlocks",
	"0xf5d004cf": "Combat",
	"0x073d2400": "Criminal",
	"0x8d42de3f": "Exploration",
	"0xb246908b": "Fitness",
	"0x10ee1f26": "Shopping",
	"0xc7cd04f0": "Sports",
	"0xafab26e8": "Survival",
	"0xfa3d2fd7": "Vehicle",
}

// KnownVehicleNames maps common observed GTA VI vehicle model hashes to readable names.
var KnownVehicleNames = map[uint32]string{
	0xd5f56270: "'70 Ganado",
	0x8c1c772f: "'67 Dominator Buggy",
	0xf856efdb: "'90 Elegy",
	0x381809f8: "'55 Stanier",
	0x76a6c58c: "015A",
	0x5bab7d3f: "Windsor Drop",
	0xb96cacea: "Paragon",
	0x31cd4faf: "Thrax",
	0xea61b00b: "Zorrusso",
	0x2c9fe006: "Comet S2",
	0x383e3797: "Toros",
	0x629d02cc: "'64 Mamba GT",
	0x7a068821: "Furia",
	0x92ed7092: "Emerus",
	0xfd5f2fcb: "Growler",
	0x35aa3a7c: "'64 Coquette",
	0x8c75e61f: "300-H",
	0xfc4e8c1a: "Vitello",
	0xe2d35a72: "500",
	0xe41b75b3: "Itali RSX",
	0x30261540: "Tempesta",
	0xa2b0b1d7: "Jugular",
	0x5f9464ca: "Jubilee",
	0xdeb9baa9: "'96 Infernus",
	0x29975587: "'88 Comet",
	0xe318f7df: "'95 Cheetah",
	0x609e6002: "Mallard",
	0xbaa20821: "Schutzen",
	0x5082e933: "Rhino Tank",
	0xb6d96b85: "Pumper",
	0x97f01789: "P-996 LAZER",
	0xc4132b34: "Valkyrie",
	0x10b20896: "Buzzard",
	0x2d22fa8d: "'95 Bison 900",
	0xe569d872: "Brigade",
	0x3c1d32da: "'99 Stockade",
	0xf3f52084: "Cargobob",
	0xbc658dd9: "Police Riot",
}

// RiskyAircraftModels lists all known GTA VI aircraft model & item hashes (known to cause phone/garage quirks on PS5).
var RiskyAircraftModels = map[uint32]bool{
	0x05071b2d: true, // duster2 (300-H)
	0x10b20896: true, // Buzzard
	0x1517d4d9: true, // polmav (Police Maverick)
	0x15734375: true, // Swift
	0x21a2e919: true, // Dodo
	0x291879d0: true, // Streamer 216-C
	0x2a54c47d: true, // supervolito
	0x2a9f101a: true, // Maverick
	0x2f03547b: true, // buzzard (model)
	0x344e3dbf: true, // Duster
	0x39d6779e: true, // duster (model)
	0x42015956: true, // Sea Sparrow
	0x5d8569f9: true, // Crake
	0x609e6002: true, // Mallard
	0x69e4eb10: true, // 020
	0x755679df: true, // DZY (item ID)
	0x76a6c58c: true, // 015A
	0x8316534f: true, // 216cstreamer
	0x8c75e61f: true, // 300-H
	0x8e6971d3: true, // jet2 (015A model)
	0x8f9c18da: true, // DZY 200 (item ID)
	0x9403e517: true, // Nimbus
	0x97e55d11: true, // mammatus
	0x97f01789: true, // P-996 LAZER
	0x99b9b00b: true, // Shamal
	0x9d0450ca: true, // maverick (model)
	0xa09e15fd: true, // valkyrie (model)
	0xa46a4adb: true, // DZY 80 (item ID)
	0xaae49679: true, // crake (model)
	0xb2cf7250: true, // nimbus (model)
	0xb39b0ae6: true, // lazer (model)
	0xb79c1bf5: true, // shamal (model)
	0xbf2e27ca: true, // SuperVolito
	0xc4132b34: true, // Valkyrie
	0xca495705: true, // dodo (model)
	0xcb7d618d: true, // Mammatus
	0xcda4e5d3: true, // 300-H (item ID)
	0xd3e3d569: true, // Police Maverick (item ID)
	0xd4ae63d9: true, // seasparrow (model)
	0xd5f62121: true, // 015A (item ID)
	0xebc24df2: true, // swift (model)
	0xf3f52084: true, // Cargobob
	0xfcdd5efb: true, // Volatus
	0xfcfcb68b: true, // cargobob (model)
}

// TeleportPresets provides verified/reference Leonida coordinates.
// Note: vice-beach is directly observed from a real PS5 save; ocean-drive, leonida-key, and downtown are approximate reference coordinates.
var TeleportPresets = map[string][3]float64{
	"vice-beach":  {-1826.731445, 376.075958, 2.763506},
	"ocean-drive": {-1650.0, 420.0, 5.0},
	"leonida-key": {-2400.0, -1800.0, 4.0},
	"downtown":    {-950.0, 820.0, 14.0},
}

func vehicleDisplayName(h uint32) string {
	if name, ok := KnownVehicleNames[h]; ok {
		return name
	}
	return fmt.Sprintf("0x%08x", h)
}

func asInt64(v any) (int64, bool) {
	switch t := v.(type) {
	case json.Number:
		if i, err := t.Int64(); err == nil {
			return i, true
		}
		if u, err := strconv.ParseUint(t.String(), 10, 64); err == nil {
			return int64(u), true
		}
		if f, err := t.Float64(); err == nil {
			return int64(f), true
		}
	case float64:
		return int64(t), true
	case int64:
		return t, true
	case int:
		return int64(t), true
	}
	return 0, false
}

func asUint32(v any) (uint32, bool) {
	i, ok := asInt64(v)
	if !ok {
		return 0, false
	}
	return uint32(i), true
}

func asFloat64(v any) (float64, bool) {
	switch t := v.(type) {
	case json.Number:
		f, err := t.Float64()
		return f, err == nil
	case float64:
		return t, true
	case int64:
		return float64(t), true
	}
	return 0, false
}

func extractInt64Data(v any) []int64 {
	var arr []any
	switch t := v.(type) {
	case []any:
		arr = t
	case map[string]any:
		arr, _ = t["$data"].([]any)
	default:
		return nil
	}
	if arr == nil {
		return nil
	}
	out := make([]int64, 0, len(arr))
	for _, elem := range arr {
		if i, ok := asInt64(elem); ok {
			out = append(out, i)
		}
	}
	return out
}

func extractUint32Data(v any) []uint32 {
	raw := extractInt64Data(v)
	if raw == nil {
		return nil
	}
	out := make([]uint32, len(raw))
	for i, x := range raw {
		out[i] = uint32(x)
	}
	return out
}

func extractFloat64Data(v any) []float64 {
	var arr []any
	switch t := v.(type) {
	case []any:
		arr = t
	case map[string]any:
		arr, _ = t["$data"].([]any)
	default:
		return nil
	}
	if arr == nil {
		return nil
	}
	out := make([]float64, 0, len(arr))
	for _, elem := range arr {
		if f, ok := asFloat64(elem); ok {
			out = append(out, f)
		}
	}
	return out
}

func formatInt64ArrayJSON(vals []int64) string {
	var b strings.Builder
	b.Grow(len(vals)*8 + 2)
	b.WriteByte('[')
	for i, v := range vals {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(strconv.FormatInt(v, 10))
	}
	b.WriteByte(']')
	return b.String()
}

func formatFloat64ArrayJSON(vals []float64) string {
	var b strings.Builder
	b.Grow(len(vals)*10 + 2)
	b.WriteByte('[')
	for i, v := range vals {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(strconv.FormatFloat(v, 'f', 6, 64))
	}
	b.WriteByte(']')
	return b.String()
}

func formatFloat6(v float64) string {
	return strconv.FormatFloat(v, 'f', 6, 64)
}

func decodeRawJSONMap(raw []byte) (map[string]any, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var m map[string]any
	if err := dec.Decode(&m); err != nil {
		return nil, err
	}
	return m, nil
}
