package gta6

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// Core GTA VI JSAV v3 block hashes (observed on real PS5 PPSA38500 & PPSA01547 saves).
const (
	BlockInventory   uint32 = 0xd3f59a5e
	BlockStats       uint32 = 0x0635cbd9
	BlockWorldClock  uint32 = 0x765fb4e3
	BlockActivePed   uint32 = 0xe528fe31
	BlockPlayer      uint32 = 0x22a87829
	BlockLooks       uint32 = 0x9653b39d
	BlockFogOfWar    uint32 = 0x6ac593ca
	BlockChallenges  uint32 = 0x3000010d
	BlockToolsUnlock uint32 = 0x7f587594
	BlockVehPayloads uint32 = 0x7e56d644
	BlockLedger      uint32 = 0x6296c122

	ItemMoneyCat  uint32 = 0x7c407083
	SlotCash      uint32 = 0xf8248dc6
	FrozenParent  uint32 = 0xb26ad4a1
	SlotAmmo      uint32 = 0xb0117842

	StatTotalProgress uint32 = 0xd3526971
	QualOverall       uint32 = 0x00000000
	QualStory         uint32 = 0xae6e9c22

	CharHashLucia uint32 = 0xd058819f
	CharHashJason uint32 = 0x072b3ff4

	MaxPocketCash    int64 = 20000
	MaxFamilySavings int64 = 2000000
	MaxBankBalance   int64 = 999999999
	MaxCheckingStack int64 = 1500000
	MaxGaragePhone   int   = 40
	KnownFogTotal    int   = 888
)

var bankSlotCaps = map[uint32]int64{
	0x006854cf: 15000,
	0x81cc2559: 85000,
	0x9e5f7b71: 100000,
	0x33aff5cf: MaxCheckingStack,
}

var savingsSlotCaps = map[uint32]int64{
	0x937a1270: 5000,
	0x788d0627: 95000,
	0xa4373f43: 400000,
	0x8d339a67: 500000,
	0x3afc3978: 1000000,
}

// KnownTools lists GTA VI unlockable tool hashes in block 0x7f587594.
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
	{0x2db88fb4, "Plate changer"},
	{0x6c246465, "Screwdriver"},
	{0x7bf9ba37, "Slim jim"},
	{0x1e5c8e58, "Tracker jammer"},
}

var challengeSetLabels = map[string]string{
	"0x348d4be2": "Achievements",
	"0xe7c89bfd": "Action awards",
	"0xd6d53427": "Cheat unlocks",
	"0xf5d004cf": "Combat",
	"0x073d2400": "Criminal",
	"0x8d42de3f": "Exploration",
	"0xb246908b": "Fitness",
	"0x10ee1f26": "Highroller",
	"0xc7cd04f0": "Shopping",
	"0xafab26e8": "Sports",
	"0xfa3d2fd7": "Survivalist",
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

// RiskyAircraftModels lists aircraft hashes known to cause phone/garage quirks on PS5.
var RiskyAircraftModels = map[uint32]bool{
	0x609e6002: true, // Mallard
	0x97f01789: true, // P-996 LAZER
	0xc4132b34: true, // Valkyrie
	0x10b20896: true, // Buzzard
	0xf3f52084: true, // Cargobob
}

// TeleportPresets provides named Leonida reference coordinates.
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
	m, ok := v.(map[string]any)
	if !ok {
		return nil
	}
	arr, ok := m["$data"].([]any)
	if !ok {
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
	m, ok := v.(map[string]any)
	if !ok {
		return nil
	}
	arr, ok := m["$data"].([]any)
	if !ok {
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
