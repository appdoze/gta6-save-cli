package gta6

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"hash/crc32"
	"sort"
	"strings"
	"sync"

	"gta6-save-cli/internal/joaat"
)

//go:embed data/car_templates.json.gz
var embeddedCarTemplatesGZ []byte

type rawCarTemplateJSON struct {
	BlobB64 string `json:"b"`
	CRC32   int64  `json:"u"`
	Kind    int64  `json:"k"`
	Cfg     int64  `json:"cfg"`
	Plate   string `json:"plate"`
	Item    int64  `json:"item"`
}

// EmbeddedCarTemplate represents one of the 105 real game-written vehicle templates
// from Starocean101's car_templates.json (GPL-3.0).
type EmbeddedCarTemplate struct {
	ModelID   string
	Name      string
	ModelHash uint32
	ItemHash  uint32
	SpecHash  uint32
	Kind      int64
	Plate     string
	Blob      []byte
	CRC32     uint32
}

var (
	carTemplatesOnce sync.Once
	carTemplatesByID map[string]EmbeddedCarTemplate
	carTemplatesList []EmbeddedCarTemplate
)

func loadEmbeddedCarTemplates() {
	carTemplatesOnce.Do(func() {
		carTemplatesByID = make(map[string]EmbeddedCarTemplate, 128)
		gr, err := gzip.NewReader(bytes.NewReader(embeddedCarTemplatesGZ))
		if err != nil {
			return
		}
		defer gr.Close()
		var rawMap map[string]rawCarTemplateJSON
		if err := json.NewDecoder(gr).Decode(&rawMap); err != nil {
			return
		}
		keys := make([]string, 0, len(rawMap))
		for k := range rawMap {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, mid := range keys {
			entry := rawMap[mid]
			blob, err := base64.StdEncoding.DecodeString(entry.BlobB64)
			if err != nil || len(blob) < 54 {
				continue
			}
			specH := binary.LittleEndian.Uint32(blob[16:20])
			modH := binary.LittleEndian.Uint32(blob[20:24])
			name := mid
			itemH := uint32(entry.Item)
			if meta, ok := vehicleModelsByHash[modH]; ok {
				if meta.Name != "" {
					name = meta.Name
				}
				if meta.ItemHash != 0 {
					itemH = meta.ItemHash
				}
			}
			kind := entry.Kind
			if kind == 0 {
				kind = 1
			}
			tpl := EmbeddedCarTemplate{
				ModelID:   mid,
				Name:      name,
				ModelHash: modH,
				ItemHash:  itemH,
				SpecHash:  specH,
				Kind:      kind,
				Plate:     strings.TrimSpace(entry.Plate),
				Blob:      blob,
				CRC32:     uint32(entry.CRC32),
			}
			carTemplatesByID[strings.ToLower(mid)] = tpl
			carTemplatesList = append(carTemplatesList, tpl)
		}
	})
}

// EmbeddedCarTemplateCount returns the number of offline real game-written car templates (105).
func EmbeddedCarTemplateCount() int {
	loadEmbeddedCarTemplates()
	return len(carTemplatesList)
}

// LookupEmbeddedCarTemplate resolves a query (model ID, display name, model hash, or item hash)
// against the 105 embedded Starocean101 real game-written car templates.
func LookupEmbeddedCarTemplate(query string) (StockVehicleInput, bool) {
	loadEmbeddedCarTemplates()
	q := strings.TrimSpace(query)
	if q == "" {
		return StockVehicleInput{}, false
	}
	ql := strings.ToLower(q)
	if tpl, ok := carTemplatesByID[ql]; ok {
		return templateToStockInput(tpl), true
	}
	var wantH uint32
	hasH := false
	if h, err := joaat.ParseHash(q); err == nil {
		wantH = h
		hasH = true
	}
	// Exact name or hash match first
	for _, tpl := range carTemplatesList {
		if strings.EqualFold(tpl.Name, q) || (hasH && (tpl.ModelHash == wantH || tpl.ItemHash == wantH)) {
			return templateToStockInput(tpl), true
		}
	}
	// Substring fallback on name or model ID
	for _, tpl := range carTemplatesList {
		if strings.Contains(strings.ToLower(tpl.Name), ql) || strings.Contains(strings.ToLower(tpl.ModelID), ql) {
			return templateToStockInput(tpl), true
		}
	}
	return StockVehicleInput{}, false
}

func templateToStockInput(tpl EmbeddedCarTemplate) StockVehicleInput {
	blobCopy := make([]byte, len(tpl.Blob))
	copy(blobCopy, tpl.Blob)
	return StockVehicleInput{
		ModelHash:     tpl.ModelHash,
		ItemHash:      tpl.ItemHash,
		Name:          tpl.Name + " [game template]",
		SpecHash:      tpl.SpecHash,
		Plate:         tpl.Plate,
		RawRecordBlob: blobCopy,
		RecordKind:    tpl.Kind,
		Aircraft:      RiskyAircraftModels[tpl.ModelHash] || RiskyAircraftModels[tpl.ItemHash],
		PS5Sure:       true,
	}
}

// PoliceMarking defines a department livery swap for the normal-spec Police '19 Buffalo
// (Save Garage garagepolice.py / Starocean101 vehicle_builds.json / Neon Tide GPL-3.0-or-later).
type PoliceMarking struct {
	Name     string
	Paint    uint32
	BareRoof bool
}

const (
	policeBuffaloDefaultPaint uint32 = 93608229   // Vice Beach Police default paint hash in patrol list
	policeRoofBarHash         uint32 = 0xb7ec0dd7 // cmn_siren_roofbar1_02
)

// PoliceBuffaloMarkings lists all 9 department liveries for the PS5-tested normal-spec Police '19 Buffalo.
var PoliceBuffaloMarkings = []PoliceMarking{
	{Name: "Vice Beach Police", Paint: 93608229, BareRoof: false},
	{Name: "Leonida Highway Patrol", Paint: 2578937034, BareRoof: false},
	{Name: "Leonida Highway Patrol (no roof bar)", Paint: 2578937034, BareRoof: true},
	{Name: "Vice City Police", Paint: 2290440650, BareRoof: false},
	{Name: "Capri Police", Paint: 2126416080, BareRoof: false},
	{Name: "Vice-Dale Police", Paint: 591775750, BareRoof: false},
	{Name: "Vice-Dale Police (two-tone)", Paint: 3914211732, BareRoof: false},
	{Name: "Waning Sands Police", Paint: 3482850771, BareRoof: false},
	{Name: "Belville Police", Paint: 3904106192, BareRoof: false},
}

// Save Garage 1.49.0 / Neon Tide PS5-tested normal-spec patrol car part lists (garagepolice.py:59-100).
// Uses NORMAL spec/item/config so added police cars fuel at gas stations and tune at mod shops on PS5!
var policeTempestaParts = []uint32{
	0x3074256e, 0x56544852, 0x8725995c, 0xb3ee1d37, 0x502b23b2, 0x5f4312f0, 0xf805cc9d, 0x9aead1e9,
	0x9d6d6b4c, 0x842b1b08, 0xe476e880, 0xbbde1e93, 0x184dd2f3, 0xf33fd98e, 0x6fdfbf3f, 0xfb76ceb1,
	0xa54c4888, 0x4fd248b1, 0xbae6a806, 0xeceabcd5, 0x8b99f1d5, 0xbcae8fe5, 0xd892273a, 0xf61e7bb8,
	0xe5f0cdef, 0x812ff3fe, 0xaa45a056, 0x37691cad, 0x5d95d924, 0x105dbed7, 0x68a66f5c, 0xe98f6ca0,
	0x50caf167, 0x9286facc, 0xf9b66459, 0x94c04466, 0x5c01236e, 0xe4d3d6e9, 0xe5ae71eb, 0xf5a0cb8f,
	0x42e8c7cb, 0x7aded864, 0xfb5a0386, 0x984e7c00, 0x620d6c50, 0xf70234df, 0x6a601ae9, 0x2954c7e7,
	0x547568b0, 0x0d4b6f95, 0xf1cf0d89, 0xcf38e03f, 0x3a5e7f0c, 0xb0ce883c, 0xa86b1720, 0x8f6c99f0,
	0x86dc1a2a, 0xc90f0651, 0x18b078d1, 0x66579eb2, 0xfa62e35f, 0x8b1ea617, 0x8c8bc67f, 0xa47c7007,
	0x79af9353, 0xaf1f7f10, 0x5dbe22d4, 0xbeeaae72, 0x6e48e7fb, 0x97452b3f, 0xe0955b45, 0xf57e42d1,
	0x2e6744ee, 0x0cb1e248, 0x0d60b6ba, 0x33d650d9, 0xf8273c61, 0xf3228b66, 0x6f2fdc35, 0x73070847,
	0x9aa0f688, 0x2b2c47f5, 0xfae7257c, 0x5b57d780, 0xeecdd543, 0x8a50b79b, 0x1b246f88, 0x35ded11f,
	0xe7250c34, 0x4e5294cf, 0xf3424678, 0x68bc3b8f, 0x70ba620a, 0xde3bab4f, 0xc9248267, 0xf18eb3fd,
	0x2ea443fe, 0xce9f0cf4, 0xd10fed8f, 0x1fd97ccb, 0x80a43924, 0xed0e1eda, 0x0180c1fb, 0x6ea87d37,
	0xd2f9d6bd, 0x6dbc6f63, 0xf3518aa1, 0x16f1ee64, 0xe04db9f2, 0xa139da57, 0x876f6d18, 0x19f49b7b,
	0x83f17461, 0xde6c6db6, 0x3d6b5b2b, 0x951d9c0c, 0x4260a2ca, 0xa8f4ca22, 0xd8882d17, 0xb6831b62,
	0x232be68a, 0xeaa8af33, 0x1a0723f2, 0x4dbcb422, 0x3bb5c845, 0xcaace9fb, 0x052ab420,
}

var policeBuffalo6Parts = []uint32{
	0xb1044309, 0xd50a2e64, 0x5497bf7d, 0xf3228b66, 0x4fd248b1, 0x8b1ea617, 0xdc4ac3ff, 0xfa62e35f,
	0x66579eb2, 0x93a45642, 0xc59a03ab, 0xc90f0651, 0x18b078d1, 0x26f620f5, 0xa47c7007, 0x28cfa1c2,
	0xb980334c, 0x84d34f89, 0xabafccff, 0x86dc1a2a, 0x547568b0, 0x8f6c99f0, 0xa86b1720, 0xb0ce883c,
	0xcf38e03f, 0x3a5e7f0c, 0xf1cf0d89, 0x16a89d3c, 0x2954c7e7, 0xb652a0bb, 0x81c0c69b, 0x683f9392,
	0xfdc9d78a, 0x19acf96a, 0xd2a86560, 0xcba0e700, 0x77f205b7, 0x39c92275, 0xdc70043b, 0xf8273c61,
	0xfdde2f44, 0x670f8d4c, 0x4b253772, 0x9f3e274a, 0x5dbe22d4, 0x6e48e7fb, 0x99f16c5d, 0x6e105158,
	0x68bc3b8f, 0x70ba620a, 0x0eac3be5, 0x0180c1fb, 0x9f2c2be3, 0xfb76ceb1, 0x6fdfbf3f, 0xf33fd98e,
	0xaf1f7f10, 0xbeeaae72, 0x2e64f7b5, 0xbbcb332c, 0xfb8e1b67, 0x72999fd2, 0x2c6f452a, 0x5e132e28,
	0x27aae761, 0x172cc303, 0xf95b2eb3, 0xaacce8a4, 0x1179bc01, 0xc387adfc, 0x4f1b49cc, 0xebf8b742,
	0x3a9b58ea, 0xc5ac62aa, 0x310bca53, 0xbc61f4c6, 0xe3ce7611, 0x119237e7, 0x708876eb, 0xebca8308,
	0x67d53b08, 0x6ea87d37, 0xd2f9d6bd, 0xf20d3e14, 0xeab2ba57, 0x31ca7ef5, 0x46564c08, 0x82a28e34,
	0x71b8a62b, 0x138a13f1, 0x7491b3a0, 0x9dbf0777, 0x80a306cf, 0x785d7af9, 0x78a686bb, 0xb5b05fd4,
	0x19e54102, 0x2a99048e, 0xbcf151cd, 0x674d1aa8, 0x89f88ab3, 0x5ecf4c3f, 0x1771567a, 0x13dfa405,
	0x4b52fc69, 0x09ad1256, 0x2798da69, 0x05f50f71, 0x7f8f4e97, 0x56544852, 0x5aa7d621, 0x0d98acea,
	0xdd737041, 0x74151025, 0x5131ca5f, 0x866734bd, 0xcc3b7d09, 0x3dc7f07d, 0x951d9c0c, 0x3d6b5b2b,
	0xde6c6db6, 0x83f17461, 0x19f49b7b, 0x876f6d18, 0xc7962957, 0x978b6c9f, 0x041746ac, 0x3a402c7e,
	0x1a0723f2, 0xeaa8af33, 0x232be68a, 0x96959320, 0x05945925, 0xbae6a806, 0xe98f6ca0, 0x454727a6,
	0xb7ec0dd7, 0xe367c789, 0x5a5c160c, 0xcd483452, 0xd063ced8, 0x82b443e2, 0xd9359958, 0x5efdceed,
	0xc3a8a3fb, 0xaf1cb339, 0x578ab018, 0x5603ac09, 0x1b295a4c, 0x56dfecd0, 0x882f98e8, 0x216d337a,
	0x04f82ca9, 0x6cd224d5, 0x9d6d6b4c, 0xbbde1e93, 0x9aead1e9,
}

// policeTempestaChildRows holds the 27 game-made vehiclemod child rows under the
// Police Tempesta (0x1044926f) in inv[0].$0xfc8f2620 (Save Garage 1.49.0 engine/garagepolice.py:101-131).
var policeTempestaChildRows = []VehicleChildRowSpec{
	{ItemHash: 0x37055c7c, SlotHash: 0x23c538be},
	{ItemHash: 0x2d8f078c, SlotHash: 0x9943c09c},
	{ItemHash: 0x885c3821, SlotHash: 0xcf21a1b7},
	{ItemHash: 0x522f96e6, SlotHash: 0xda287229},
	{ItemHash: 0x2e213e8b, SlotHash: 0x7b80d2d4},
	{ItemHash: 0xf3907540, SlotHash: 0x91687658},
	{ItemHash: 0xe7481c10, SlotHash: 0x5e95f3a0},
	{ItemHash: 0x05f395d2, SlotHash: 0xd193f1bb},
	{ItemHash: 0x8c474378, SlotHash: 0xf65f2f60},
	{ItemHash: 0xe3e36685, SlotHash: 0xfa57cb1b},
	{ItemHash: 0x526d470e, SlotHash: 0x6f54fae9},
	{ItemHash: 0xe6ea6d2c, SlotHash: 0x629e7636},
	{ItemHash: 0xdb6bd880, SlotHash: 0x5758e788},
	{ItemHash: 0x4b1fcfda, SlotHash: 0x1a4ef027},
	{ItemHash: 0x2052f82b, SlotHash: 0xe990404c},
	{ItemHash: 0x2650b00f, SlotHash: 0x94e5b446},
	{ItemHash: 0x3be742c4, SlotHash: 0x9f6c488e},
	{ItemHash: 0x36167500, SlotHash: 0x302c2bcd},
	{ItemHash: 0x70818b4c, SlotHash: 0x4b251743},
	{ItemHash: 0x96690f0b, SlotHash: 0xca95cb0f},
	{ItemHash: 0x6a145445, SlotHash: 0x9b1c971f},
	{ItemHash: 0x3b27b6db, SlotHash: 0x1d475b7f},
	{ItemHash: 0x4ae65476, SlotHash: 0x1373dd63},
	{ItemHash: 0x99d6475a, SlotHash: 0x46f48b43},
	{ItemHash: 0x959bcd43, SlotHash: 0x2cae4214},
	{ItemHash: 0xa6339ed2, SlotHash: 0x4428c120},
	{ItemHash: 0x4b8259f1, SlotHash: 0x4d149c1b},
}

func resolveVehicleItemHash(modelHash uint32, fallbackSpecName string) uint32 {
	if meta, ok := vehicleModelsByHash[modelHash]; ok && meta.ItemHash != 0 {
		return meta.ItemHash
	}
	return joaat.Hash(fallbackSpecName)
}

// LookupNormalSpecPoliceBuild returns a PS5-tested normal-spec police look build
// (Save Garage 1.48.0–1.49.0 / Neon Tide method: patrol parts under NORMAL spec/item/config
// so the car takes fuel and mod-shop tuning). Supported models: Tempesta and '19 Buffalo.
func LookupNormalSpecPoliceBuild(query, marking string) (StockVehicleInput, bool, error) {
	ql := strings.ToLower(strings.TrimSpace(query))
	ql = strings.TrimPrefix(ql, "police ")
	ql = strings.TrimPrefix(ql, "police-")
	ql = strings.TrimSpace(ql)

	switch ql {
	case "tempesta", "pegassi tempesta", "0x1044926f":
		if strings.TrimSpace(marking) != "" {
			return StockVehicleInput{}, true, fmt.Errorf("Police Tempesta only has its default Vice Beach patrol livery (--police-marking is only for '19 Buffalo)")
		}
		parts := append([]uint32(nil), policeTempestaParts...)
		children := append([]VehicleChildRowSpec(nil), policeTempestaChildRows...)
		return StockVehicleInput{
			ModelHash: 0x1044926f,
			ItemHash:  resolveVehicleItemHash(0x1044926f, "vehiclespec_tempesta_base_spec_item"), // 0x30261540
			Name:      "Police Tempesta (Normal-Spec Look, PS5-tested)",
			SpecHash:  joaat.Hash("tempesta_base_spec"),
			Parts:     parts,
			ChildRows: children,
			Plate:     "VCP  911",
			PS5Sure:   true,
		}, true, nil

	case "buffalo6", "buffalo", "'19 buffalo", "19 buffalo", "bravado buffalo", "0x36f2d2cf":
		chosen := PoliceBuffaloMarkings[0]
		if m := strings.TrimSpace(marking); m != "" {
			matched := false
			ml := strings.ToLower(m)
			for i, pm := range PoliceBuffaloMarkings {
				if fmt.Sprintf("%d", i) == ml || strings.Contains(strings.ToLower(pm.Name), ml) {
					chosen = pm
					matched = true
					break
				}
			}
			if !matched {
				return StockVehicleInput{}, true, fmt.Errorf("unknown --police-marking %q (use 0..8 or e.g. 'Vice Beach', 'Leonida Highway Patrol', 'Vice City', 'Capri', 'Vice-Dale', 'Waning Sands', 'Belville')", m)
			}
		}
		parts := make([]uint32, 0, len(policeBuffalo6Parts))
		for _, p := range policeBuffalo6Parts {
			if chosen.BareRoof && p == policeRoofBarHash {
				continue
			}
			if p == policeBuffaloDefaultPaint {
				parts = append(parts, chosen.Paint)
			} else {
				parts = append(parts, p)
			}
		}
		return StockVehicleInput{
			ModelHash: 0x36f2d2cf,
			ItemHash:  resolveVehicleItemHash(0x36f2d2cf, "vehiclespec_buffalo6_base_spec_item"), // 0xa6818353
			Name:      fmt.Sprintf("Police '19 Buffalo (%s, Normal-Spec Look, PS5-tested)", chosen.Name),
			SpecHash:  joaat.Hash("buffalo6_base_spec"),
			Parts:     parts,
			Plate:     "LHP  911",
			PS5Sure:   true,
		}, true, nil
	default:
		// Search all 40 Save Garage v1.57.0 normal-spec police & emergency variants (garagepolicevariants.py)
		rawQ := strings.ToLower(strings.TrimSpace(query))
		var matches []PoliceVariantBuild
		for _, pv := range allPoliceVariantBuilds {
			if strings.ToLower(pv.Key) == rawQ ||
				strings.ToLower(pv.Label) == rawQ ||
				strings.ToLower(pv.ModelName) == ql ||
				fmt.Sprintf("0x%08x", pv.ModelHash) == rawQ ||
				fmt.Sprintf("0x%08x", pv.PresetHash) == rawQ {
				matches = append(matches, pv)
			}
		}
		if len(matches) == 0 {
			for _, pv := range allPoliceVariantBuilds {
				if strings.Contains(strings.ToLower(pv.Label), rawQ) || (ql != "" && strings.Contains(strings.ToLower(pv.Label), ql)) {
					matches = append(matches, pv)
				}
			}
		}
		if len(matches) == 1 {
			pv := matches[0]
			parts := append([]uint32(nil), pv.Parts...)
			return StockVehicleInput{
				ModelHash: pv.ModelHash,
				ItemHash:  pv.ItemHash,
				Name:      fmt.Sprintf("%s (Normal-Spec %s Look)", pv.Label, pv.Kind),
				SpecHash:  pv.SpecHash,
				Parts:     parts,
				Plate:     "VCP  911",
				PS5Sure:   pv.PS5Tested && !pv.Experimental,
			}, true, nil
		}
		if len(matches) > 1 {
			names := make([]string, 0, 5)
			for i, m := range matches {
				if i >= 5 {
					names = append(names, fmt.Sprintf("... (%d total)", len(matches)))
					break
				}
				names = append(names, fmt.Sprintf("%s (key %s)", m.Label, m.Key))
			}
			return StockVehicleInput{}, true, fmt.Errorf("ambiguous police variant %q matched %d builds: %s (run `garage --list-police`)", query, len(matches), strings.Join(names, ", "))
		}
		return StockVehicleInput{}, false, nil
	}
}

// ListPoliceVariants returns all 40 Save Garage v1.57.0 normal-spec police & emergency builds.
func ListPoliceVariants() []PoliceVariantBuild {
	out := make([]PoliceVariantBuild, len(allPoliceVariantBuilds))
	copy(out, allPoliceVariantBuilds)
	return out
}

// finalizeRawTemplateBlob prepares a real game-written template record for insertion into 0x7e56d644:
// ensures bytes 24..25 carry a nonzero record number and returns (blob, crc32).
func finalizeRawTemplateBlob(rawBlob []byte, recordKey uint32) ([]byte, uint32, error) {
	if len(rawBlob) < 54 {
		return nil, 0, fmt.Errorf("raw vehicle template blob too short (%d bytes)", len(rawBlob))
	}
	out := make([]byte, len(rawBlob))
	copy(out, rawBlob)
	if out[24] == 0 && out[25] == 0 {
		recNum := uint16(((recordKey >> 16) ^ recordKey) & 0xffff)
		if recNum == 0 {
			recNum = 1
		}
		binary.LittleEndian.PutUint16(out[24:26], recNum)
	}
	return out, crc32.ChecksumIEEE(out), nil
}
