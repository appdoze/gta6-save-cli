package gta6

import (
	"fmt"
	"strconv"
	"strings"

	"gta6-save-cli/internal/joaat"
	"gta6-save-cli/internal/jsav"
)

// PropertyContainerSpec defines one container + optional garage child row under a property
// (Save Garage 1.49.0 engine/garagedata.py:1310-1361).
type PropertyContainerSpec struct {
	ContainerItem uint32
	ContainerSlot uint32
	ContainerOff  int
	GarageItem    uint32 // 0 if no garage child row
	GarageOff     int
}

// PropertySpec defines one GTA VI garage, edition garage, safehouse, story property, or impound lot
// (Save Garage 1.49.0 engine/garagedata.py:1321-1361).
type PropertySpec struct {
	ID            uint32
	Kind          string // "garage", "edition", "unavailable", "safehouse", "story", "impound"
	CodeName      string
	Label         string
	StorageItem   uint32 // 0xbad2e902 (property_storage) or 0xf773fc77 (property_storage_impound)
	Containers    []PropertyContainerSpec
	UnlockSection uint32 // 0x6df5d2cf, 0x7f587594, or 0 if none
	UnlockState   int    // >= 0 target state in unlock list, -1 if none
	Counted       bool   // increments propertiesowned stat
	Sold          bool   // sold by Vice City Real Estate -> appends $0 checking ledger entry
	StoryGiven    bool
}

const (
	itemPropertyStorage        uint32 = 0xbad2e902 // joaat("property_storage")
	itemPropertyStorageImpound uint32 = 0xf773fc77 // joaat("property_storage_impound")

	ledgerOwnerLucia    uint32 = 0xc0000002
	ledgerRealEstateLbl uint32 = 0xbde010d8
	ledgerRealEstate706 int64  = 6980245290434382473
	ledgerCheckingCap   int    = 100
)

var (
	slotProperty = joaat.Hash("slotid_property")
	slotGarage   = joaat.Hash("slotid_garage")
)

func isExperimentalPropertyKind(kind string) bool {
	switch kind {
	case "safehouse", "story", "impound", "unavailable":
		return true
	default:
		return false
	}
}

// KnownProperties lists all 39 GTA VI properties from Save Garage 1.49.0 engine/garagedata.py.
var KnownProperties = []PropertySpec{
	{0x72254fb4, "garage", "", "Story Garage (0x72254fb4)", 0xbad2e902, []PropertyContainerSpec{{0x6dbb8edf, 0x8d67a626, 1, 0x87d55cde, 2}}, 0x6df5d2cf, 15, true, false, true},
	{0x82398b06, "garage", "", "Shore Court Garage", 0xbad2e902, []PropertyContainerSpec{{0x25f58e12, 0x8d67a626, 1, 0xb614395b, 2}, {0x25f58e12, 0xbbaa729f, 3, 0xb614395b, 4}}, 0x7f587594, 15, true, false, true},
	{0xbb1c2bf6, "garage", "property_stockyard_garage", "Stockyard garage", 0xbad2e902, []PropertyContainerSpec{{0x30824fc9, 0x8d67a626, 1, 0x87d55cde, 2}}, 0x6df5d2cf, 14, true, false, true},
	{0x3ce76600, "garage", "property_starlet_garage", "Mitchel Auto Center", 0xbad2e902, []PropertyContainerSpec{{0xeaaf1456, 0x8d67a626, 1, 0xb614395b, 2}}, 0x6df5d2cf, 15, true, true, false},
	{0xd11302f8, "garage", "property_salton_garage", "7th Ave Garage", 0xbad2e902, []PropertyContainerSpec{{0x7b8b2cca, 0x8d67a626, 1, 0xb614395b, 2}}, 0x6df5d2cf, 15, true, true, false},
	{0x4035403b, "garage", "", "Vela Rota Drive Garage", 0xbad2e902, []PropertyContainerSpec{{0x2e05a8a7, 0x8d67a626, 1, 0xb614395b, 2}}, 0x6df5d2cf, 15, true, true, false},
	{0x846ae545, "garage", "", "Persistence Road Garage", 0xbad2e902, []PropertyContainerSpec{{0xfe9710ed, 0x8d67a626, 1, 0xb614395b, 2}}, 0x7f587594, 15, true, true, false},
	{0x7223969a, "garage", "", "Wyatt Motors", 0xbad2e902, []PropertyContainerSpec{{0x8c8d5df7, 0x8d67a626, 1, 0xb614395b, 2}}, 0x7f587594, 15, true, true, false},
	{0x1d2920c4, "garage", "property_washington_beach_garage", "Bonita Court Garage", 0xbad2e902, []PropertyContainerSpec{{0x3e3e4b9b, 0x8d67a626, 1, 0xb614395b, 2}}, 0x6df5d2cf, 15, true, true, false},
	{0x25797657, "garage", "", "Atlantic Court Garage", 0xbad2e902, []PropertyContainerSpec{{0x204cfc5a, 0x8d67a626, 1, 0xb614395b, 2}}, 0x6df5d2cf, 15, true, true, false},
	{0x4b6dc92f, "garage", "", "Garage 0x4b6dc92f", 0xbad2e902, []PropertyContainerSpec{{0xfe11e285, 0x8d67a626, 1, 0xb614395b, 2}}, 0x7f587594, 15, true, true, false},
	{0xba1ca319, "garage", "", "Garage 0xba1ca319", 0xbad2e902, []PropertyContainerSpec{{0xf28b5966, 0x8d67a626, 1, 0xb614395b, 2}}, 0x7f587594, 15, true, true, false},
	{0x03a8c82a, "garage", "", "Del Rio Boulevard Garage", 0xbad2e902, []PropertyContainerSpec{{0x1fae1f1c, 0x8d67a626, 1, 0xb614395b, 2}}, 0x7f587594, 15, true, false, true},
	{0x1d285cdb, "garage", "property_ocean_beach_garage", "Ocean Beach garage", 0xbad2e902, []PropertyContainerSpec{{0x1323e58b, 0x8d67a626, 1, 0x87d55cde, 2}}, 0x6df5d2cf, 15, true, true, false},
	{0x3bb3ec12, "garage", "", "Garage 0x3bb3ec12", 0xbad2e902, []PropertyContainerSpec{{0xac1c7a46, 0x8d67a626, 1, 0xb614395b, 2}}, 0x7f587594, 15, true, true, false},
	{0x6a1e2fa5, "garage", "", "Southside Storage", 0xbad2e902, []PropertyContainerSpec{{0x7af61c90, 0x8d67a626, 1, 0xb614395b, 2}}, 0x6df5d2cf, 15, true, false, true},
	{0x242f09fb, "garage", "", "Garage 0x242f09fb", 0xbad2e902, []PropertyContainerSpec{{0xf8639559, 0x8d67a626, 1, 0xb614395b, 2}}, 0x6df5d2cf, 15, true, true, false},
	{0xa5e222d4, "edition", "", "Crosstown Garage (GTA+)", 0xbad2e902, []PropertyContainerSpec{{0x66070d76, 0x8d67a626, 1, 0xb614395b, 2}}, 0x6df5d2cf, 6, true, false, false},
	{0x3a65e599, "edition", "", "Paradise Garage (Ultimate Edition)", 0xbad2e902, []PropertyContainerSpec{{0xbd18c60d, 0x8d67a626, 1, 0xb614395b, 2}, {0xbd18c60d, 0xbbaa729f, 3, 0xb614395b, 4}}, 0x7f587594, 15, true, false, false},
	{0x6b73f22b, "edition", "", "Port Gellhorn Station Garage", 0xbad2e902, []PropertyContainerSpec{{0xfb720888, 0x8d67a626, 1, 0xb614395b, 2}}, 0, -1, true, false, false},
	{0x54b80379, "unavailable", "", "Unavailable Garage 0x54b80379", 0xbad2e902, []PropertyContainerSpec{{0x1c1b96ff, 0x8d67a626, 1, 0xb614395b, 2}}, 0x6df5d2cf, 0, true, false, false},
	{0x5f5294a6, "unavailable", "", "Unavailable Garage 0x5f5294a6", 0xbad2e902, []PropertyContainerSpec{{0x2b19af29, 0x8d67a626, 1, 0xb614395b, 2}}, 0x7f587594, 0, true, false, false},
	{0x85e736e9, "safehouse", "property_jason_safehouse", "Jason's safehouse", 0xbad2e902, []PropertyContainerSpec{{0x29a5f3a0, 0xbbaa729f, 1, 0xb614395b, 2}}, 0, -1, false, false, false},
	{0x2bfc1c7d, "safehouse", "property_motel_portgellhorn", "Port Gellhorn motel", 0xbad2e902, []PropertyContainerSpec{{0x29a5f3a0, 0xbbaa729f, 1, 0x87d55cde, 2}}, 0, -1, false, false, false},
	{0x3bbf01dd, "safehouse", "property_apartment_bayside", "Bayside Apartment", 0xbad2e902, []PropertyContainerSpec{{0x29a5f3a0, 0xbbaa729f, 1, 0x87d55cde, 2}}, 0, -1, false, false, false},
	{0x5c9c70e7, "safehouse", "", "Safehouse 0x5c9c70e7", 0xbad2e902, []PropertyContainerSpec{{0x29a5f3a0, 0xbbaa729f, 1, 0x87d55cde, 2}}, 0, -1, false, false, false},
	{0x01c675fb, "safehouse", "property_bil_penthouse", "Billionaire penthouse", 0xbad2e902, []PropertyContainerSpec{{0x29a5f3a0, 0xbbaa729f, 1, 0xfb904456, 2}, {0x39a4ca32, 0x8d67a626, 3, 0xfb904456, 4}}, 0, -1, false, false, false},
	{0x398a64a7, "story", "", "Story Property 0x398a64a7", 0xbad2e902, nil, 0x6df5d2cf, 15, false, false, false},
	{0xd6b5e984, "impound", "property_impound_ambrosia", "Ambrosia Impound", 0xf773fc77, []PropertyContainerSpec{{0x7bcb4aba, 0x8d67a626, 1, 0x46e1135f, 2}, {0x3d306c43, 0xbbaa729f, 3, 0x5919b7d0, 4}, {0x5d9de759, 0xefae1e3a, 5, 0, 0}}, 0x7f587594, 0, false, false, false},
	{0xa59cc17f, "impound", "property_impound_capri", "Capri Impound", 0xf773fc77, []PropertyContainerSpec{{0x7bcb4aba, 0x8d67a626, 1, 0x46e1135f, 2}, {0x3d306c43, 0xbbaa729f, 3, 0x5919b7d0, 4}, {0x5d9de759, 0xefae1e3a, 5, 0, 0}}, 0x7f587594, 0, false, false, false},
	{0xe1c83441, "impound", "property_impound_gellhorn", "Gellhorn Impound", 0xf773fc77, []PropertyContainerSpec{{0x7bcb4aba, 0x8d67a626, 1, 0x46e1135f, 2}, {0x3d306c43, 0xbbaa729f, 3, 0x5919b7d0, 4}, {0x5d9de759, 0xefae1e3a, 5, 0, 0}}, 0x6df5d2cf, 0, false, false, false},
	{0x5cb1c6eb, "impound", "property_impound_hamlet", "Hamlet Impound", 0xf773fc77, []PropertyContainerSpec{{0x7bcb4aba, 0x8d67a626, 1, 0x46e1135f, 2}, {0x3d306c43, 0xbbaa729f, 3, 0x5919b7d0, 4}, {0x5d9de759, 0xefae1e3a, 5, 0, 0}}, 0x7f587594, 0, false, false, false},
	{0x5c495342, "impound", "property_impound_key_lento", "Key Lento Impound", 0xf773fc77, []PropertyContainerSpec{{0x7bcb4aba, 0x8d67a626, 1, 0x46e1135f, 2}, {0x3d306c43, 0xbbaa729f, 3, 0x5919b7d0, 4}, {0x5d9de759, 0xefae1e3a, 5, 0, 0}}, 0x6df5d2cf, 0, false, false, false},
	{0xbaaae931, "impound", "property_impound_leonard", "Leonard County Sheriff Impound", 0xf773fc77, []PropertyContainerSpec{{0x7bcb4aba, 0x8d67a626, 1, 0x46e1135f, 2}, {0x3d306c43, 0xbbaa729f, 3, 0x46e1135f, 4}, {0x5d9de759, 0xefae1e3a, 5, 0, 0}}, 0x7f587594, 0, false, false, false},
	{0x0190d798, "impound", "property_impound_vice_beach", "Vice Beach Impound", 0xf773fc77, []PropertyContainerSpec{{0x7bcb4aba, 0x8d67a626, 1, 0x46e1135f, 2}, {0x3d306c43, 0xbbaa729f, 3, 0x5919b7d0, 4}, {0x5d9de759, 0xefae1e3a, 5, 0, 0}}, 0x7f587594, 0, false, false, false},
	{0xeb56e815, "impound", "", "Impound 0xeb56e815", 0xf773fc77, []PropertyContainerSpec{{0x7bcb4aba, 0x8d67a626, 1, 0x46e1135f, 2}, {0x3d306c43, 0xbbaa729f, 3, 0x5919b7d0, 4}, {0x5d9de759, 0xefae1e3a, 5, 0, 0}}, 0x7f587594, 0, false, false, false},
	{0x93e591d7, "impound", "property_impound_vice_city", "Vice City Impound", 0xf773fc77, []PropertyContainerSpec{{0x7bcb4aba, 0x8d67a626, 1, 0x46e1135f, 2}, {0x3d306c43, 0xbbaa729f, 3, 0x5919b7d0, 4}, {0x5d9de759, 0xefae1e3a, 5, 0, 0}}, 0x7f587594, 0, false, false, false},
	{0x007845b8, "impound", "property_impound_vice_dale", "Vice-Dale Police Impound", 0xf773fc77, []PropertyContainerSpec{{0x7bcb4aba, 0x8d67a626, 1, 0x46e1135f, 2}, {0x3d306c43, 0xbbaa729f, 3, 0x5919b7d0, 4}, {0x5d9de759, 0xefae1e3a, 5, 0, 0}}, 0x6df5d2cf, 0, false, false, false},
	{0xdf585731, "impound", "property_impound_lumox", "Lummox Impound", 0xf773fc77, []PropertyContainerSpec{{0x7bcb4aba, 0x8d67a626, 1, 0x46e1135f, 2}, {0x3d306c43, 0xbbaa729f, 3, 0x5919b7d0, 4}, {0x5d9de759, 0xefae1e3a, 5, 0, 0}}, 0x6df5d2cf, 0, false, false, false},
}

// PropertyStatus summarizes one property's ownership in a save.
type PropertyStatus struct {
	Hash         string `json:"hash"`
	Kind         string `json:"kind"`
	CodeName     string `json:"code_name,omitempty"`
	Label        string `json:"label"`
	Owned        bool   `json:"owned"`
	Sold         bool   `json:"sold"`
	Experimental bool   `json:"experimental"`
}

func lookupProperties(query string) ([]PropertySpec, error) {
	var out []PropertySpec
	seen := make(map[uint32]bool)
	addSpec := func(p PropertySpec) {
		if !seen[p.ID] {
			seen[p.ID] = true
			out = append(out, p)
		}
	}
	for _, rawTok := range strings.Split(query, ",") {
		tok := strings.TrimSpace(rawTok)
		if tok == "" {
			continue
		}
		low := strings.ToLower(tok)
		if low == "all-garages" || low == "garages" {
			for _, p := range KnownProperties {
				if p.Kind == "garage" {
					addSpec(p)
				}
			}
			continue
		}
		if low == "all-edition" || low == "edition" {
			for _, p := range KnownProperties {
				if p.Kind == "edition" {
					addSpec(p)
				}
			}
			continue
		}
		if h, err := joaat.ParseHash(tok); err == nil {
			matched := false
			for _, p := range KnownProperties {
				if p.ID == h {
					addSpec(p)
					matched = true
					break
				}
			}
			if !matched {
				return nil, fmt.Errorf("unknown property hash %s", tok)
			}
			continue
		}
		// Match by code_name, exact label, or unique substring
		var hits []PropertySpec
		for _, p := range KnownProperties {
			if strings.EqualFold(p.CodeName, tok) || strings.EqualFold(p.Label, tok) {
				hits = []PropertySpec{p}
				break
			}
			if (p.CodeName != "" && strings.Contains(strings.ToLower(p.CodeName), low)) ||
				strings.Contains(strings.ToLower(p.Label), low) {
				hits = append(hits, p)
			}
		}
		if len(hits) == 0 {
			return nil, fmt.Errorf("unknown property %q (use --list-properties or pass 'all-garages' or 0x hash)", tok)
		}
		if len(hits) > 1 {
			var names []string
			for _, h := range hits {
				names = append(names, fmt.Sprintf("%s (0x%08x)", h.Label, h.ID))
			}
			return nil, fmt.Errorf("ambiguous property %q matches: %s", tok, strings.Join(names, ", "))
		}
		addSpec(hits[0])
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no property specified")
	}
	return out, nil
}

// ListProperties reports all 39 known properties and whether each is owned in the save.
func ListProperties(raw []byte) ([]PropertyStatus, error) {
	c, err := jsav.Parse(raw)
	if err != nil {
		return nil, err
	}
	inv, ok, err := c.DecodeBlock(BlockInventory)
	if err != nil || !ok || inv == nil {
		return nil, fmt.Errorf("inventory block 0xd3f59a5e missing")
	}
	containers, _ := inv["$0x789bdd41"].([]any)
	if len(containers) == 0 {
		return nil, fmt.Errorf("primary inventory missing")
	}
	inv0, _ := containers[0].(map[string]any)
	mainSub, _ := inv0["$0xfc8f2620"].(map[string]any)
	mItems := extractUint32Data(mainSub["$0xbe8e255c"])
	owned := make(map[uint32]bool, len(mItems))
	for _, it := range mItems {
		owned[it] = true
	}
	out := make([]PropertyStatus, 0, len(KnownProperties))
	for _, p := range KnownProperties {
		out = append(out, PropertyStatus{
			Hash:         fmt.Sprintf("0x%08x", p.ID),
			Kind:         p.Kind,
			CodeName:     p.CodeName,
			Label:        p.Label,
			Owned:        owned[p.ID],
			Sold:         p.Sold,
			Experimental: isExperimentalPropertyKind(p.Kind),
		})
	}
	return out, nil
}

// GiveProperties grants one or more garages or properties matching Save Garage 1.49.0's
// `properties.give` (engine/garage.py:1773-1785, 2515-2577):
//   - Appends property + container + garage_0N rows to inv[0].$0xfc8f2620 (and updates $0xd558e4da & $0xabb1e011)
//   - Updates unlock list state in 0x6df5d2cf / 0x7f587594 when mapped
//   - Increments propertiesowned stat in 0x0635cbd9 for counted properties
//   - Appends a $0 "Vice City Real Estate" checking ledger entry in 0x6296c122 for sold garages
//
// Story safehouses, story properties, impounds, and unavailable garages require allowExperimental=true.
// Idempotent: already-owned properties are skipped cleanly.
func GiveProperties(raw []byte, query string, allowExperimental bool) ([]byte, []string, error) {
	specs, err := lookupProperties(query)
	if err != nil {
		return nil, nil, err
	}
	for _, p := range specs {
		if isExperimentalPropertyKind(p.Kind) && !allowExperimental {
			return nil, nil, fmt.Errorf("property %q (%s, 0x%08x) is experimental (pass --allow-experimental to override)", p.Label, p.Kind, p.ID)
		}
	}

	c, err := jsav.Parse(raw)
	if err != nil {
		return nil, nil, err
	}
	inv, ok, err := c.DecodeBlock(BlockInventory)
	if err != nil || !ok || inv == nil {
		return nil, nil, fmt.Errorf("inventory block 0xd3f59a5e missing")
	}
	containers, _ := inv["$0x789bdd41"].([]any)
	if len(containers) == 0 {
		return nil, nil, fmt.Errorf("primary inventory missing")
	}
	inv0, ok := containers[0].(map[string]any)
	if !ok {
		return nil, nil, fmt.Errorf("primary inventory malformed")
	}
	mainSub, ok := inv0["$0xfc8f2620"].(map[string]any)
	if !ok {
		return nil, nil, fmt.Errorf("main inventory sub-table $0xfc8f2620 missing")
	}
	if err := checkSafeInventoryForGarageEdit(inv); err != nil {
		return nil, nil, err
	}

	mGUIDs := extractInt64Data(mainSub["$0xb4bfeab1"])
	mItems := extractUint32Data(mainSub["$0xbe8e255c"])
	owned := make(map[uint32]bool, len(mItems))
	var propStorageUID, impoundStorageUID int64
	for i := 0; i < len(mGUIDs) && i < len(mItems); i++ {
		owned[mItems[i]] = true
		if mItems[i] == itemPropertyStorage && propStorageUID == 0 {
			propStorageUID = mGUIDs[i]
		}
		if mItems[i] == itemPropertyStorageImpound && impoundStorageUID == 0 {
			impoundStorageUID = mGUIDs[i]
		}
	}

	var toGive []PropertySpec
	for _, p := range specs {
		if !owned[p.ID] {
			toGive = append(toGive, p)
		}
	}
	if len(toGive) == 0 {
		return raw, []string{"give property: all requested properties are already owned (no changes)"}, nil
	}

	usedUIDs := collectAllInventoryUIDs(inv)
	var newRows []inv0MainRowSpec
	var actions []string
	countedNew := int64(0)
	soldNew := 0

	for _, p := range toGive {
		var storageUID int64
		if p.StorageItem == itemPropertyStorage {
			storageUID = propStorageUID
		} else if p.StorageItem == itemPropertyStorageImpound {
			storageUID = impoundStorageUID
		}
		if storageUID == 0 {
			return nil, nil, fmt.Errorf("cannot give %q: parent storage row 0x%08x not found in primary inventory", p.Label, p.StorageItem)
		}
		maxOff := 0
		for _, cs := range p.Containers {
			if cs.ContainerOff > maxOff {
				maxOff = cs.ContainerOff
			}
			if cs.GarageItem != 0 && cs.GarageOff > maxOff {
				maxOff = cs.GarageOff
			}
		}
		block := allocInv0GUIDBlock(inv, usedUIDs, maxOff+1)
		beforeLen := len(newRows)
		newRows = append(newRows, inv0MainRowSpec{
			GUID:       block[0],
			ParentGUID: storageUID,
			ItemHash:   p.ID,
			SlotHash:   slotProperty,
			Qty:        1,
			Equipped:   false,
		})
		for _, cs := range p.Containers {
			newRows = append(newRows, inv0MainRowSpec{
				GUID:       block[cs.ContainerOff],
				ParentGUID: block[0],
				ItemHash:   cs.ContainerItem,
				SlotHash:   cs.ContainerSlot,
				Qty:        1,
				Equipped:   false,
			})
			if cs.GarageItem != 0 {
				newRows = append(newRows, inv0MainRowSpec{
					GUID:       block[cs.GarageOff],
					ParentGUID: block[cs.ContainerOff],
					ItemHash:   cs.GarageItem,
					SlotHash:   slotGarage,
					Qty:        1,
					Equipped:   false,
				})
			}
		}
		if p.Counted {
			countedNew++
		}
		if p.Sold {
			soldNew++
		}
		tag := ""
		if isExperimentalPropertyKind(p.Kind) {
			tag = " [experimental]"
		}
		actions = append(actions, fmt.Sprintf("gave property %s (0x%08x, kind=%s, +%d rows)%s", p.Label, p.ID, p.Kind, len(newRows)-beforeLen, tag))
	}

	repl := make(map[uint32][]byte)

	// 1. Update Inventory block 0xd3f59a5e
	invBytes, _ := c.BlockBytes(BlockInventory)
	invEnt, _ := c.ResolveBlock(fmt.Sprintf("0x%08x", BlockInventory))
	nextInv, err := appendInv0MainRows(invEnt, invBytes, inv0, newRows)
	if err != nil {
		return nil, nil, err
	}
	repl[BlockInventory] = nextInv

	// 2. Update unlock list states (0x6df5d2cf / 0x7f587594) to exact target UnlockState
	wantStateBySec := make(map[uint32]map[uint32]int)
	for _, p := range toGive {
		if p.UnlockSection != 0 && p.UnlockState >= 0 {
			if wantStateBySec[p.UnlockSection] == nil {
				wantStateBySec[p.UnlockSection] = make(map[uint32]int)
			}
			wantStateBySec[p.UnlockSection][p.ID] = p.UnlockState
		}
	}
	unlockChanged := 0
	for secHash, wantMap := range wantStateBySec {
		blkBytes, ok := c.BlockBytes(secHash)
		if !ok {
			continue
		}
		body, okDec, err := c.DecodeBlock(secHash)
		if err != nil || !okDec || body == nil {
			continue
		}
		idKey := "$0xc17a88eb" // UnlockItemHashArray
		stKey := "$0xd681b464" // UnlockItemPackedDataArray
		ids := extractUint32Data(body[idKey])
		states := extractInt64Data(body[stKey])
		if len(ids) == 0 || len(ids) != len(states) {
			continue
		}
		dirty := make(map[int]string)
		for i, id := range ids {
			if targetSt, want := wantMap[id]; want && states[i] != int64(targetSt) {
				dirty[i] = strconv.Itoa(targetSt)
				unlockChanged++
			}
		}
		if len(dirty) > 0 {
			ent, _ := c.ResolveBlock(fmt.Sprintf("0x%08x", secHash))
			rel := stKey
			if _, isMap := body[stKey].(map[string]any); isMap {
				rel += ".$data"
			}
			full := jsav.ExpandBlockPath(ent, blkBytes, rel)
			origArr, err := jsav.GetJSONPath(blkBytes, full)
			if err != nil {
				return nil, nil, fmt.Errorf("read unlock list 0x%08x: %w", secHash, err)
			}
			spliced, err := spliceJSONArrayTokens(origArr, dirty)
			if err != nil {
				return nil, nil, fmt.Errorf("splice unlock list 0x%08x: %w", secHash, err)
			}
			nextBlk, _, _, err := jsav.EditJSONPath(blkBytes, full, spliced, false)
			if err != nil {
				return nil, nil, fmt.Errorf("edit unlock list 0x%08x: %w", secHash, err)
			}
			repl[secHash] = nextBlk
		}
	}
	if unlockChanged > 0 {
		actions = append(actions, fmt.Sprintf("updated %d property catalog unlock state(s)", unlockChanged))
	}

	// 3. Increment propertiesowned stat in 0x0635cbd9
	if countedNew > 0 {
		if st, err := newStatsEditor(c); err == nil {
			if oldOwned, ok := st.getInt("propertiesowned", uint32(0), nil); ok {
				st.setInt("propertiesowned", uint32(0), nil, oldOwned+countedNew)
				if stBlk, changed, err := st.writeBlock(c); err == nil && changed {
					repl[BlockStats] = stBlk
					actions = append(actions, fmt.Sprintf("propertiesowned stat: %d -> %d", oldOwned, oldOwned+countedNew))
				}
			}
		}
	}

	// 4. Append $0 "Vice City Real Estate" checking ledger entry for sold garages
	if soldNew > 0 {
		if ledBytes, ok := c.BlockBytes(BlockLedger); ok {
			if ledBody, okDec, err := c.DecodeBlock(BlockLedger); err == nil && okDec && ledBody != nil {
				if book, okB := ledBody["$0x45a134ec"].(map[string]any); okB {
					checking, _ := book["$0x1e1e8a08"].([]any)
					var lastBal int64
					var maxRealEID int64 = -1
					hasReal := false
					for _, rawE := range checking {
						em, ok := rawE.(map[string]any)
						if !ok {
							continue
						}
						owner, _ := asInt64(em["$0x6d0bd92f"])
						uOwner := uint32(owner)
						if uOwner != ledgerOwnerLucia && uOwner != ledgerOwnerLucia+1 {
							continue
						}
						eid, _ := asInt64(em["$0x9d8e7980"])
						if !hasReal || eid > maxRealEID {
							maxRealEID = eid
							lastBal, _ = asInt64(em["$0x818f6f6d"])
							hasReal = true
						}
					}
					if hasReal {
						var maxAllEID int64 = -1
						for _, lk := range []string{"$0x92a8e532", "$0x1e1e8a08", "$0xf4a14422"} {
							arr, _ := book[lk].([]any)
							for _, rawE := range arr {
								if em, ok := rawE.(map[string]any); ok {
									if eid, okID := asInt64(em["$0x9d8e7980"]); okID && eid > maxAllEID {
										maxAllEID = eid
									}
								}
							}
						}
						nextID := maxAllEID + 1
						drop := len(checking) + soldNew - ledgerCheckingCap
						if drop < 0 {
							drop = 0
						}
						ledEnt, _ := c.ResolveBlock(fmt.Sprintf("0x%08x", BlockLedger))
						arrPath := jsav.ExpandBlockPath(ledEnt, ledBytes, "$0x45a134ec.$0x1e1e8a08")
						curArrJSON, err := jsav.GetJSONPath(ledBytes, arrPath)
						if err == nil {
							elems, errSplit := splitTopLevelJSONArrayElems(curArrJSON)
							if errSplit == nil && drop <= len(elems) {
								kept := elems[drop:]
								for i := 0; i < soldNew; i++ {
									entry := fmt.Sprintf(
										`{"$0x9d8e7980":%d,"$0x6d0bd92f":%d,"$0xf0e40798":{"$data":"0x00000000"},"$0x37f7ebed":{"$data":"0x00000000"},"$0xd876c338":{"$data":"0x%08x"},"$0xcfcdc72c":0,"$0x706a1287":%d,"$0xa662d8be":0,"$0x818f6f6d":%d}`,
										nextID+int64(i), uint64(ledgerOwnerLucia), ledgerRealEstateLbl, ledgerRealEstate706, lastBal,
									)
									kept = append(kept, entry)
								}
								newArr := "[" + strings.Join(kept, ",") + "]"
								if nextLed, _, _, errEd := jsav.EditJSONPath(ledBytes, arrPath, newArr, false); errEd == nil {
									repl[BlockLedger] = nextLed
									actions = append(actions, fmt.Sprintf("appended %d $0 Vice City Real Estate checking ledger entry(s) (balance=$%d)", soldNew, lastBal))
								}
							}
						}
					}
				}
			}
		}
	}

	rebuilt, err := c.ReplaceBlocks(repl)
	if err != nil {
		return nil, nil, err
	}
	return rebuilt, actions, nil
}

// splitTopLevelJSONArrayElems splits a JSON array string `[elem0,elem1,...]` into raw
// element substrings without re-serializing or re-ordering object keys.
func splitTopLevelJSONArrayElems(arrJSON string) ([]string, error) {
	s := strings.TrimSpace(arrJSON)
	if len(s) < 2 || s[0] != '[' || s[len(s)-1] != ']' {
		return nil, fmt.Errorf("expected JSON array")
	}
	inner := strings.TrimSpace(s[1 : len(s)-1])
	if inner == "" {
		return nil, nil
	}
	var out []string
	depth := 0
	inStr := false
	esc := false
	start := 0
	for i := 0; i < len(inner); i++ {
		ch := inner[i]
		if inStr {
			if esc {
				esc = false
			} else if ch == '\\' {
				esc = true
			} else if ch == '"' {
				inStr = false
			}
			continue
		}
		switch ch {
		case '"':
			inStr = true
		case '{', '[':
			depth++
		case '}', ']':
			depth--
		case ',':
			if depth == 0 {
				out = append(out, strings.TrimSpace(inner[start:i]))
				start = i + 1
			}
		}
	}
	if depth != 0 || inStr {
		return nil, fmt.Errorf("malformed JSON array")
	}
	out = append(out, strings.TrimSpace(inner[start:]))
	return out, nil
}
