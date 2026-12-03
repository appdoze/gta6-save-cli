package catalog

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"gta6-save-cli/internal/joaat"
)

// GarmentSpec is one GTA VI appearance/wardrobe item from garments_catalog.json.
type GarmentSpec struct {
	Hash          string `json:"hash"`
	HashU32       uint32 `json:"-"`
	Name          string `json:"name"`
	InventorySlot string `json:"inventory_slot,omitempty"`
	Type          string `json:"type,omitempty"`
	NameTag       string `json:"name_tag,omitempty"`
	ShopRisk      bool   `json:"shop_risk,omitempty"` // true for hair/makeup/tattoo slots that can break PS5 shops
	Source        string `json:"source"`
}

// ConsumableSpec is a PS5-confirmed carryable consumable with its game-safe stack cap.
type ConsumableSpec struct {
	Key      string `json:"key"`
	ItemName string `json:"item_name"`
	Hash     string `json:"hash"`
	MaxCap   int    `json:"max_cap"`
	Source   string `json:"source"`
}

// TrophySpec is one of the 55 GTA VI story-mode trophies parsed from Save Garage's trophydata.py.
type TrophySpec struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Grade       string `json:"grade"`
	Description string `json:"description"`
	Category    string `json:"category"`
	Hidden      bool   `json:"hidden,omitempty"`
	Source      string `json:"source"`
}

// FogRegionSpec is one Fog of War region (named region_* or numeric cell ID) from Save Garage's fogdata.py.
type FogRegionSpec struct {
	ID     string `json:"id"`
	Hash   string `json:"hash"`
	Kind   string `json:"kind"` // "named" or "cell"
	Source string `json:"source"`
}

// VehicleBuildSpec is a complete stock vehicle build parsed from Neon Tide's builds.rs.
type VehicleBuildSpec struct {
	ModelHash  string   `json:"model_hash"`
	ModelU32   uint32   `json:"-"`
	ModelName  string   `json:"model_name,omitempty"`
	Label      string   `json:"label,omitempty"`
	SpecHash   string   `json:"spec_hash"`
	ConfigHash string   `json:"config_hash"`
	ItemHash   string   `json:"item_hash"`
	PresetHash string   `json:"preset_hash,omitempty"`
	Aircraft   bool     `json:"aircraft"`
	PS5Sure    bool     `json:"ps5_confirmed"`
	Donor      bool     `json:"donor"`
	PartCount  int      `json:"part_count"`
	Parts      []string `json:"parts,omitempty"`
	Source     string   `json:"source"`
}

var riskyShopSlotTokens = []string{"hair", "makeup", "make_up", "tattoo", "beard", "eyebrow", "lipstick", "blush", "facepaint"}

func isShopRiskyGarment(slot, name string) bool {
	s := strings.ToLower(slot + " " + name)
	for _, tok := range riskyShopSlotTokens {
		if strings.Contains(s, tok) {
			return true
		}
	}
	return false
}

// loadGameMapPlaces parses XenoKing's gamemap.json (2,716 POIs + 109 region labels + 25 categories).
func (c *Catalog) loadGameMapPlaces(path string, explorerBySlug map[string]string) {
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var doc struct {
		Cats []struct {
			I     int    `json:"i"`
			ID    string `json:"id"`
			Label string `json:"label"`
		} `json:"cats"`
		Labels []struct {
			H    string  `json:"h"`
			N    string  `json:"n"`
			Key  string  `json:"key"`
			Type string  `json:"type"`
			X    float64 `json:"x"`
			Y    float64 `json:"y"`
			Z    float64 `json:"z"`
		} `json:"labels"`
		POIs [][]any `json:"pois"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return
	}
	catByIdx := make(map[int]string, len(doc.Cats))
	for _, ct := range doc.Cats {
		lbl := ct.Label
		if lbl == "" {
			lbl = ct.ID
		}
		catByIdx[ct.I] = lbl
	}
	for _, lb := range doc.Labels {
		if strings.TrimSpace(lb.N) == "" {
			continue
		}
		x, y, z := lb.X, lb.Y, lb.Z
		slug := strings.ToLower(strings.ReplaceAll(lb.N, " ", "-"))
		c.Places = append(c.Places, PlaceSpec{
			Name:        lb.N,
			Category:    lb.Type,
			X:           &x,
			Y:           &y,
			Z:           &z,
			ExplorerURL: explorerBySlug[slug],
			Source:      "xenoking",
		})
		if h, err := joaat.ParseHash(lb.H); err == nil {
			c.addHash(HashEntry{
				Hash:     joaat.FormatHex(h),
				HashU32:  h,
				Name:     lb.Key,
				Label:    lb.N,
				Category: "places",
				Source:   "xenoking",
			})
		}
	}
	for _, row := range doc.POIs {
		if len(row) < 4 {
			continue
		}
		catF, ok0 := row[0].(float64)
		xF, ok1 := row[1].(float64)
		yF, ok2 := row[2].(float64)
		name, ok3 := row[3].(string)
		if !ok0 || !ok1 || !ok2 || !ok3 || strings.TrimSpace(name) == "" {
			continue
		}
		x, y := xF, yF
		slug := strings.ToLower(strings.ReplaceAll(name, " ", "-"))
		c.Places = append(c.Places, PlaceSpec{
			Name:        strings.TrimSpace(name),
			Category:    catByIdx[int(catF)],
			X:           &x,
			Y:           &y,
			ExplorerURL: explorerBySlug[slug],
			Source:      "xenoking",
		})
	}
}

// loadGarmentsCatalog parses xenoking/garments_catalog.json (4,719 garments + 32 wardrobe slots).
func (c *Catalog) loadGarmentsCatalog(path string) {
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var doc struct {
		Slots []struct {
			Hash string `json:"hash"`
			Name string `json:"name"`
		} `json:"inventory_slots"`
		Items []struct {
			Hash          string  `json:"hash"`
			Name          *string `json:"name"`
			Type          *string `json:"type"`
			NameTag       *string `json:"name_tag"`
			InventorySlot *string `json:"inventory_slot"`
		} `json:"items"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return
	}
	for _, sl := range doc.Slots {
		if h, err := joaat.ParseHash(sl.Hash); err == nil && sl.Name != "" {
			c.addHash(HashEntry{
				Hash:     joaat.FormatHex(h),
				HashU32:  h,
				Name:     sl.Name,
				Category: "slots",
				Source:   "xenoking",
			})
		}
	}
	for _, it := range doc.Items {
		h, err := joaat.ParseHash(it.Hash)
		if err != nil {
			continue
		}
		name := ""
		if it.Name != nil {
			name = strings.TrimSpace(*it.Name)
		}
		slot := ""
		if it.InventorySlot != nil {
			slot = strings.TrimSpace(*it.InventorySlot)
		}
		typ := ""
		if it.Type != nil {
			typ = strings.TrimSpace(*it.Type)
		}
		tag := ""
		if it.NameTag != nil {
			tag = strings.TrimSpace(*it.NameTag)
		}
		gs := GarmentSpec{
			Hash:          joaat.FormatHex(h),
			HashU32:       h,
			Name:          name,
			InventorySlot: slot,
			Type:          typ,
			NameTag:       tag,
			ShopRisk:      isShopRiskyGarment(slot, name),
			Source:        "xenoking",
		}
		c.Garments = append(c.Garments, gs)
		if name != "" {
			c.addHash(HashEntry{
				Hash:     gs.Hash,
				HashU32:  h,
				Name:     name,
				Label:    slot,
				Category: "garments",
				Source:   "xenoking",
			})
		}
	}
}

var reConsumableTuple = regexp.MustCompile(`\(\s*'([^']+)'\s*,\s*'([^']+)'\s*,\s*(\d+)\s*\)`)

// loadConsumablesPy parses Save Garage's consumables.py CONSUMABLES tuple.
func (c *Catalog) loadConsumablesPy(path string) {
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	txt := string(data)
	idx := strings.Index(txt, "CONSUMABLES =")
	if idx < 0 {
		return
	}
	end := strings.Index(txt[idx:], "ORDER =")
	section := txt[idx:]
	if end > 0 {
		section = txt[idx : idx+end]
	}
	matches := reConsumableTuple.FindAllStringSubmatch(section, -1)
	for _, m := range matches {
		capVal, _ := strconv.Atoi(m[3])
		h := joaat.Hash(m[2])
		c.Consumables = append(c.Consumables, ConsumableSpec{
			Key:      m[1],
			ItemName: m[2],
			Hash:     joaat.FormatHex(h),
			MaxCap:   capVal,
			Source:   "savegarage",
		})
		c.addHash(HashEntry{
			Hash:     joaat.FormatHex(h),
			HashU32:  h,
			Name:     m[2],
			Label:    fmt.Sprintf("%s (cap %d)", m[1], capVal),
			Category: "consumables",
			Source:   "savegarage",
		})
	}
}

var reTrophyLine = regexp.MustCompile(`_(n|s)\(\s*'([^']+)'\s*,\s*(?:'((?:\\'|[^'])+)'|"((?:\\"|[^"])+)")\s*,\s*(PLATINUM|GOLD|SILVER|BRONZE)\s*,\s*(?:'((?:\\'|[^'])+)'|"((?:\\"|[^"])+)")\s*,\s*(.+)\)\s*,?\s*$`)

// loadTrophiesPy parses Save Garage's trophydata.py TROPHIES tuple (all 55 GTA VI trophies: both _n and _s entries).
func (c *Catalog) loadTrophiesPy(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		m := reTrophyLine.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		name := m[3]
		if name == "" {
			name = m[4]
		}
		desc := m[6]
		if desc == "" {
			desc = m[7]
		}
		rest := m[8]
		cat := "settable"
		if m[1] == "n" {
			if rm := reQuotedStr.FindStringSubmatch(rest); rm != nil {
				cat = rm[1]
			}
		} else {
			if rm := reQuotedStr.FindStringSubmatch(rest); rm != nil {
				cat = rm[1]
			}
		}
		c.Trophies = append(c.Trophies, TrophySpec{
			ID:          m[2],
			Name:        strings.ReplaceAll(strings.ReplaceAll(name, `\'`, `'`), `\"`, `"`),
			Grade:       strings.ToLower(m[5]),
			Description: strings.ReplaceAll(strings.ReplaceAll(desc, `\'`, `'`), `\"`, `"`),
			Category:    cat,
			Hidden:      strings.Contains(rest, "hidden=True"),
			Source:      "savegarage",
		})
	}
}

var reQuotedStr = regexp.MustCompile(`'([A-Za-z0-9_]+)'`)
var reDigits = regexp.MustCompile(`\b(\d{4,10})\b`)

// loadFogDataPy parses Save Garage's fogdata.py (52 NAMED regions + 836 CELLS).
func (c *Catalog) loadFogDataPy(path string) {
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	txt := string(data)
	namedIdx := strings.Index(txt, "NAMED =")
	cellsIdx := strings.Index(txt, "CELLS =")
	if namedIdx >= 0 {
		end := len(txt)
		if cellsIdx > namedIdx {
			end = cellsIdx
		}
		for _, m := range reQuotedStr.FindAllStringSubmatch(txt[namedIdx:end], -1) {
			name := m[1]
			h := joaat.Hash(name)
			c.FogRegions = append(c.FogRegions, FogRegionSpec{
				ID:     name,
				Hash:   joaat.FormatHex(h),
				Kind:   "named",
				Source: "savegarage",
			})
			c.addHash(HashEntry{
				Hash:     joaat.FormatHex(h),
				HashU32:  h,
				Name:     name,
				Category: "fog",
				Source:   "savegarage",
			})
		}
	}
	if cellsIdx >= 0 {
		rest := txt[cellsIdx:]
		closeP := strings.Index(rest, ")")
		if closeP > 0 {
			rest = rest[:closeP]
		}
		for _, m := range reDigits.FindAllStringSubmatch(rest, -1) {
			v, err := strconv.ParseUint(m[1], 10, 32)
			if err != nil {
				continue
			}
			c.FogRegions = append(c.FogRegions, FogRegionSpec{
				ID:     m[1],
				Hash:   joaat.FormatHex(uint32(v)),
				Kind:   "cell",
				Source: "savegarage",
			})
		}
	}
}

var reRustBuildLine = regexp.MustCompile(`Build\s*\{\s*model:\s*0x([0-9a-fA-F]+),\s*spec:\s*0x([0-9a-fA-F]+),\s*config:\s*0x([0-9a-fA-F]+),\s*item:\s*0x([0-9a-fA-F]+),\s*air:\s*(true|false),\s*sure:\s*(true|false),\s*preset:\s*(?:0x([0-9a-fA-F]+)|0),\s*donor:\s*(true|false),\s*parts:\s*&\[([^\]]*)\]`)
var reHex32 = regexp.MustCompile(`0x([0-9a-fA-F]{1,8})`)

// loadNeonTideBuildsRs parses Neon Tide's builds.rs stock vehicle builds (model, spec, config, item, parts, flags).
func (c *Catalog) loadNeonTideBuildsRs(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
	lastComment := ""
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(line, "//") {
			lastComment = strings.TrimSpace(strings.TrimPrefix(line, "//"))
			continue
		}
		m := reRustBuildLine.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		modelV, err := strconv.ParseUint(m[1], 16, 32)
		if err != nil {
			continue
		}
		specV, _ := strconv.ParseUint(m[2], 16, 32)
		cfgV, _ := strconv.ParseUint(m[3], 16, 32)
		itemV, _ := strconv.ParseUint(m[4], 16, 32)
		var presetStr string
		if m[7] != "" {
			if pv, err := strconv.ParseUint(m[7], 16, 32); err == nil && pv != 0 {
				presetStr = joaat.FormatHex(uint32(pv))
			}
		}
		var parts []string
		for _, pm := range reHex32.FindAllStringSubmatch(m[9], -1) {
			if pv, err := strconv.ParseUint(pm[1], 16, 32); err == nil {
				parts = append(parts, joaat.FormatHex(uint32(pv)))
			}
		}
		mName, mLabel := "", ""
		if partsC := strings.SplitN(lastComment, ":", 2); len(partsC) == 2 {
			mName = strings.TrimSpace(partsC[0])
			mLabel = strings.TrimSpace(partsC[1])
		} else if lastComment != "" {
			mLabel = lastComment
		}
		lastComment = ""

		bs := VehicleBuildSpec{
			ModelHash:  joaat.FormatHex(uint32(modelV)),
			ModelU32:   uint32(modelV),
			ModelName:  mName,
			Label:      mLabel,
			SpecHash:   joaat.FormatHex(uint32(specV)),
			ConfigHash: joaat.FormatHex(uint32(cfgV)),
			ItemHash:   joaat.FormatHex(uint32(itemV)),
			PresetHash: presetStr,
			Aircraft:   m[5] == "true",
			PS5Sure:    m[6] == "true",
			Donor:      m[8] == "true",
			PartCount:  len(parts),
			Parts:      parts,
			Source:     "neontide",
		}
		c.VehicleBuilds = append(c.VehicleBuilds, bs)
		if mName != "" || mLabel != "" {
			disp := mLabel
			if disp == "" {
				disp = mName
			}
			c.addVehicle(VehicleSpec{
				Hash:    bs.ModelHash,
				HashU32: bs.ModelU32,
				Model:   mName,
				Name:    disp,
				Source:  "neontide",
			})
		}
	}
}

// LookupCommunityShard streams ONLY the single hex-sharded community file (hashes_<first-nibble>.tsv)
// if the user opted into syncing the 2.42M community shards. Instant (<30ms), zero RAM bloat.
func (c *Catalog) LookupCommunityShard(h uint32) []HashEntry {
	hexStr := fmt.Sprintf("%08x", h)
	shardPath := filepath.Join(c.CacheDir, "community", "hashes_"+hexStr[:1]+".tsv")
	hits, err := joaat.LookupTSV(shardPath, &h, "", 10)
	if err != nil || len(hits) == 0 {
		return nil
	}
	out := make([]HashEntry, 0, len(hits))
	for _, m := range hits {
		out = append(out, HashEntry{
			Hash:     m.Hash,
			HashU32:  h,
			Name:     m.Name,
			Label:    m.Extra,
			Category: "community",
			Source:   "community",
		})
	}
	return out
}
