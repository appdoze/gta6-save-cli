package catalog

import (
	"bufio"
	"encoding/csv"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"gta6-save-cli/internal/joaat"
)

// HashEntry represents a decoded JOAAT-32 hash from any synced source.
type HashEntry struct {
	Hash       string `json:"hash"`
	HashU32    uint32 `json:"-"`
	Name       string `json:"name"`
	Label      string `json:"label,omitempty"`
	Category   string `json:"category"` // sections, json_keys, items, slots, stats, vehicles, cheats, collectibles, missions, robberies, radio, game
	Confidence string `json:"confidence,omitempty"`
	Source     string `json:"source"`
}

// VehicleSpec is a merged GTA VI vehicle entry across hashdb, xenoking, and six.mics.dev.
type VehicleSpec struct {
	Hash        string `json:"hash"`
	HashU32     uint32 `json:"-"`
	Model       string `json:"model"`
	Name        string `json:"name"`
	Class       string `json:"class,omitempty"`
	Maker       string `json:"maker,omitempty"`
	ExplorerURL string `json:"explorer_url,omitempty"`
	Source      string `json:"source"`
}

// WeaponSpec is a merged GTA VI weapon/kit entry.
type WeaponSpec struct {
	Hash        string `json:"hash,omitempty"`
	Model       string `json:"model"`
	Name        string `json:"name"`
	Category    string `json:"category,omitempty"`
	ExplorerURL string `json:"explorer_url,omitempty"`
	Source      string `json:"source"`
}

// CheatSpec is one of the 61 GTA VI story cheat codes from Eizovoid/GTA-VI-61-CheatCodes-Unlocker.
type CheatSpec struct {
	Name        string `json:"name"`
	UnlockHash  string `json:"unlock_hash"`
	TrackerHash string `json:"tracker_hash"`
	Buttons     string `json:"buttons"`
	Source      string `json:"source"`
}

// OutfitSpec is a wardrobe outfit preset from xenoking / neon-tide catalogs.
type OutfitSpec struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Owner    string `json:"owner,omitempty"`
	Category string `json:"category,omitempty"`
	Source   string `json:"source"`
}

// PlaceSpec is a named Leonida map place / coordinate from gamemap.json / six.mics.dev.
type PlaceSpec struct {
	Name        string   `json:"name"`
	Category    string   `json:"category,omitempty"`
	X           *float64 `json:"x,omitempty"`
	Y           *float64 `json:"y,omitempty"`
	Z           *float64 `json:"z,omitempty"`
	ExplorerURL string   `json:"explorer_url,omitempty"`
	Source      string   `json:"source"`
}

// ExplorerEntry is a page discovered from six.mics.dev/sitemap.xml.
type ExplorerEntry struct {
	Category string `json:"category"`
	Slug     string `json:"slug"`
	Name     string `json:"name"`
	URL      string `json:"url"`
}

// CatalogStats reports indexed entity counts across all synced community sources.
type CatalogStats struct {
	CacheDir        string         `json:"cache_dir"`
	Synced          bool           `json:"synced"`
	UpdatedAt       string         `json:"updated_at,omitempty"`
	TotalHashes     int            `json:"total_hashes"`
	Sections        int            `json:"sections"`
	Vehicles        int            `json:"vehicles"`
	VehicleBuilds   int            `json:"vehicle_builds"`
	Weapons         int            `json:"weapons"`
	Cheats          int            `json:"cheats"`
	Consumables     int            `json:"consumables"`
	Trophies        int            `json:"trophies"`
	FogRegions      int            `json:"fog_regions"`
	Garments        int            `json:"garments"`
	Outfits         int            `json:"outfits"`
	Places          int            `json:"places"`
	ExplorerPages   int            `json:"explorer_pages"`
	CommunityShards int            `json:"community_shards_cached"`
	ByCategory      map[string]int `json:"hashes_by_category"`
}

// Catalog is the unified in-memory index loaded from local cached files.
type Catalog struct {
	CacheDir string
	Manifest *SyncManifest

	Hashes        map[uint32][]HashEntry
	Sections      map[uint32]HashEntry
	Vehicles      []VehicleSpec
	VehByH        map[uint32]VehicleSpec
	VehicleBuilds []VehicleBuildSpec
	Weapons       []WeaponSpec
	Cheats        []CheatSpec
	Consumables   []ConsumableSpec
	Trophies      []TrophySpec
	FogRegions    []FogRegionSpec
	Garments      []GarmentSpec
	Outfits       []OutfitSpec
	Places        []PlaceSpec
	Explorer      []ExplorerEntry
}

// Load parses all available synced catalog files from cacheDir into a unified Catalog.
// Missing files are gracefully skipped so partial syncs work seamlessly.
func Load(cacheDir string) (*Catalog, error) {
	if cacheDir == "" {
		cacheDir = DefaultCacheDir()
	}
	cat := &Catalog{
		CacheDir: cacheDir,
		Hashes:   make(map[uint32][]HashEntry),
		Sections: make(map[uint32]HashEntry),
		VehByH:   make(map[uint32]VehicleSpec),
	}
	if m, err := LoadManifest(cacheDir); err == nil {
		cat.Manifest = m
	}

	// 1. Load six.mics.dev sitemap first so vehicle/weapon/place URLs can cross-link!
	explorerBySlug := make(map[string]string)
	cat.loadSixMicsSitemap(filepath.Join(cacheDir, "sixmics", "sitemap.xml"), explorerBySlug)

	// 2. Load hashdb TSV tables
	tsvTables := []struct {
		file     string
		category string
	}{
		{"hashdb/sections.tsv", "sections"},
		{"hashdb/json_keys.tsv", "json_keys"},
		{"hashdb/items.tsv", "items"},
		{"hashdb/slots.tsv", "slots"},
		{"hashdb/stat_bases.tsv", "stats"},
		{"hashdb/stat_owners.tsv", "stats"},
		{"hashdb/stat_qualifiers.tsv", "stats"},
		{"hashdb/stat_screen_labels.tsv", "stats"},
		{"hashdb/collectibles.tsv", "collectibles"},
		{"hashdb/gang_operations.tsv", "gangs"},
		{"hashdb/missions_and_tasks.tsv", "missions"},
		{"hashdb/robbery_locations.tsv", "robberies"},
		{"hashdb/text_ids.tsv", "text"},
		{"hashdb/game_data.tsv", "game"},
		{"hashdb/stations.tsv", "radio"},
		{"hashdb/song_names.tsv", "radio"},
		{"hashdb/natives.tsv", "natives"},
		{"hashdb/traffic_areas.tsv", "traffic"},
		{"hashdb/traffic_schedules.tsv", "traffic"},
		{"hashdb/traffic_zones.tsv", "traffic"},
	}
	for _, tb := range tsvTables {
		cat.loadHashTSV(filepath.Join(cacheDir, filepath.FromSlash(tb.file)), tb.category)
	}
	cat.loadVehicleCompendiumTSV(filepath.Join(cacheDir, "hashdb", "vehicle_compendium.tsv"), explorerBySlug)

	// 3. Load Eizovoid 61 cheats CSV
	cat.loadCheatsCSV(filepath.Join(cacheDir, "cheats61", "cheats.csv"))

	// 4. Load XenoKing JSON catalogs (vehicles, weapons, outfits, garments, map places)
	cat.loadVehiclesJSON(filepath.Join(cacheDir, "xenoking", "vehicles_v3.json"), explorerBySlug)
	cat.loadVehiclesJSON(filepath.Join(cacheDir, "xenoking", "car_library.json"), explorerBySlug)
	cat.loadVehiclesJSON(filepath.Join(cacheDir, "xenoking", "harvested_cars.json"), explorerBySlug)
	cat.loadWeaponsJSON(filepath.Join(cacheDir, "xenoking", "weapons_v3.json"), explorerBySlug)
	cat.loadOutfitsJSON(filepath.Join(cacheDir, "xenoking", "outfit_presets_56.json"), "preset")
	cat.loadOutfitsJSON(filepath.Join(cacheDir, "xenoking", "modded_outfits.json"), "modded")
	cat.loadGarmentsCatalog(filepath.Join(cacheDir, "xenoking", "garments_catalog.json"))
	cat.loadGameMapPlaces(filepath.Join(cacheDir, "xenoking", "gamemap.json"), explorerBySlug)

	// 5. Load Save Garage Python data tables (consumables, trophies, fog regions)
	cat.loadConsumablesPy(filepath.Join(cacheDir, "savegarage", "consumables.py"))
	cat.loadTrophiesPy(filepath.Join(cacheDir, "savegarage", "trophydata.py"))
	cat.loadFogDataPy(filepath.Join(cacheDir, "savegarage", "fogdata.py"))

	// 6. Load Neon Tide Rust stock vehicle builds (builds.rs)
	cat.loadNeonTideBuildsRs(filepath.Join(cacheDir, "neontide", "builds.rs"))

	// 7. Load Starocean101 JSON catalogs (names, hashdb labels, vehicle metadata)
	cat.loadStaroceanNamesJSON(filepath.Join(cacheDir, "starocean101", "names.json"), "items")
	cat.loadStaroceanNamesJSON(filepath.Join(cacheDir, "starocean101", "hashdb_labels.json"), "game")
	cat.loadStaroceanCarsJSON(filepath.Join(cacheDir, "starocean101", "cars.json"), explorerBySlug)

	// Sort vehicle/weapon/place slices deterministically
	sort.Slice(cat.Vehicles, func(i, j int) bool {
		return strings.ToLower(cat.Vehicles[i].Name) < strings.ToLower(cat.Vehicles[j].Name)
	})
	sort.Slice(cat.Weapons, func(i, j int) bool {
		return strings.ToLower(cat.Weapons[i].Name) < strings.ToLower(cat.Weapons[j].Name)
	})
	sort.Slice(cat.Places, func(i, j int) bool { return strings.ToLower(cat.Places[i].Name) < strings.ToLower(cat.Places[j].Name) })

	return cat, nil
}

// Stats returns counts across every indexed entity type.
func (c *Catalog) Stats() CatalogStats {
	byCat := map[string]int{}
	totalH := 0
	for _, list := range c.Hashes {
		for _, e := range list {
			byCat[e.Category]++
			totalH++
		}
	}
	shards := 0
	if ents, err := os.ReadDir(filepath.Join(c.CacheDir, "community")); err == nil {
		for _, e := range ents {
			if !e.IsDir() && strings.HasSuffix(e.Name(), ".tsv") {
				shards++
			}
		}
	}
	st := CatalogStats{
		CacheDir:        c.CacheDir,
		Synced:          c.Manifest != nil || totalH > 0 || len(c.Vehicles) > 0,
		TotalHashes:     totalH,
		Sections:        len(c.Sections),
		Vehicles:        len(c.Vehicles),
		VehicleBuilds:   len(c.VehicleBuilds),
		Weapons:         len(c.Weapons),
		Cheats:          len(c.Cheats),
		Consumables:     len(c.Consumables),
		Trophies:        len(c.Trophies),
		FogRegions:      len(c.FogRegions),
		Garments:        len(c.Garments),
		Outfits:         len(c.Outfits),
		Places:          len(c.Places),
		ExplorerPages:   len(c.Explorer),
		CommunityShards: shards,
		ByCategory:      byCat,
	}
	if c.Manifest != nil {
		st.UpdatedAt = c.Manifest.UpdatedAt
	}
	return st
}

// LookupHash returns all known catalog decodings for a uint32 hash,
// falling back to on-demand hex-sharded community lookup when cached.
func (c *Catalog) LookupHash(h uint32) []HashEntry {
	out := append([]HashEntry(nil), c.Hashes[h]...)
	if len(out) == 0 {
		out = c.LookupCommunityShard(h)
	}
	return out
}

// SectionName returns the decoded human name of a JSAV block hash if known.
func (c *Catalog) SectionName(h uint32) string {
	if s, ok := c.Sections[h]; ok {
		return s.Name
	}
	return ""
}

// VehicleName returns the resolved display name for a vehicle model hash if present in the catalog.
func (c *Catalog) VehicleName(h uint32) (VehicleSpec, bool) {
	v, ok := c.VehByH[h]
	return v, ok
}

// SearchResult is returned by unified catalog search across categories.
type SearchResult struct {
	Query         string             `json:"query"`
	Category      string             `json:"category"`
	Count         int                `json:"count"`
	Hashes        []HashEntry        `json:"hashes,omitempty"`
	Vehicles      []VehicleSpec      `json:"vehicles,omitempty"`
	VehicleBuilds []VehicleBuildSpec `json:"vehicle_builds,omitempty"`
	Weapons       []WeaponSpec       `json:"weapons,omitempty"`
	Cheats        []CheatSpec        `json:"cheats,omitempty"`
	Consumables   []ConsumableSpec   `json:"consumables,omitempty"`
	Trophies      []TrophySpec       `json:"trophies,omitempty"`
	FogRegions    []FogRegionSpec    `json:"fog_regions,omitempty"`
	Garments      []GarmentSpec      `json:"garments,omitempty"`
	Outfits       []OutfitSpec       `json:"outfits,omitempty"`
	Places        []PlaceSpec        `json:"places,omitempty"`
	Explorer      []ExplorerEntry    `json:"explorer,omitempty"`
}

// Search queries the unified catalog across one or all categories.
func (c *Catalog) Search(category, query string, limit int) SearchResult {
	if limit <= 0 {
		limit = 50
	}
	catLow := strings.ToLower(strings.TrimSpace(category))
	if catLow == "" {
		catLow = "all"
	}
	qLow := strings.ToLower(strings.TrimSpace(query))
	res := SearchResult{Query: query, Category: catLow}

	matchStr := func(fields ...string) bool {
		if qLow == "" {
			return true
		}
		for _, f := range fields {
			if strings.Contains(strings.ToLower(f), qLow) {
				return true
			}
		}
		return false
	}

	if catLow == "all" || catLow == "vehicles" {
		for _, v := range c.Vehicles {
			if matchStr(v.Name, v.Model, v.Hash, v.Class, v.Maker) {
				res.Vehicles = append(res.Vehicles, v)
				if len(res.Vehicles) >= limit {
					break
				}
			}
		}
	}
	if catLow == "all" || catLow == "weapons" {
		for _, w := range c.Weapons {
			if matchStr(w.Name, w.Model, w.Hash, w.Category) {
				res.Weapons = append(res.Weapons, w)
				if len(res.Weapons) >= limit {
					break
				}
			}
		}
	}
	if catLow == "all" || catLow == "cheats" {
		for _, ch := range c.Cheats {
			if matchStr(ch.Name, ch.UnlockHash, ch.TrackerHash, ch.Buttons) {
				res.Cheats = append(res.Cheats, ch)
				if len(res.Cheats) >= limit {
					break
				}
			}
		}
	}
	if catLow == "all" || catLow == "outfits" {
		for _, o := range c.Outfits {
			if matchStr(o.Name, o.ID, o.Owner, o.Category) {
				res.Outfits = append(res.Outfits, o)
				if len(res.Outfits) >= limit {
					break
				}
			}
		}
	}
	if catLow == "all" || catLow == "places" {
		for _, p := range c.Places {
			if matchStr(p.Name, p.Category) {
				res.Places = append(res.Places, p)
				if len(res.Places) >= limit {
					break
				}
			}
		}
	}
	if catLow == "all" || catLow == "explorer" {
		for _, ex := range c.Explorer {
			if matchStr(ex.Name, ex.Slug, ex.Category, ex.URL) {
				res.Explorer = append(res.Explorer, ex)
				if len(res.Explorer) >= limit {
					break
				}
			}
		}
	}
	if catLow == "all" || catLow == "garments" {
		for _, g := range c.Garments {
			if matchStr(g.Name, g.Hash, g.InventorySlot, g.Type, g.NameTag) {
				res.Garments = append(res.Garments, g)
				if len(res.Garments) >= limit {
					break
				}
			}
		}
	}
	if catLow == "all" || catLow == "consumables" {
		for _, co := range c.Consumables {
			if matchStr(co.Key, co.ItemName, co.Hash) {
				res.Consumables = append(res.Consumables, co)
				if len(res.Consumables) >= limit {
					break
				}
			}
		}
	}
	if catLow == "all" || catLow == "trophies" {
		for _, tr := range c.Trophies {
			if matchStr(tr.ID, tr.Name, tr.Grade, tr.Description, tr.Category) {
				res.Trophies = append(res.Trophies, tr)
				if len(res.Trophies) >= limit {
					break
				}
			}
		}
	}
	if catLow == "all" || catLow == "fog" || catLow == "fog-regions" {
		for _, fg := range c.FogRegions {
			if matchStr(fg.ID, fg.Hash, fg.Kind) {
				res.FogRegions = append(res.FogRegions, fg)
				if len(res.FogRegions) >= limit {
					break
				}
			}
		}
	}
	if catLow == "all" || catLow == "builds" || catLow == "vehicle-builds" {
		for _, vb := range c.VehicleBuilds {
			if matchStr(vb.ModelHash, vb.ModelName, vb.Label, vb.SpecHash) {
				res.VehicleBuilds = append(res.VehicleBuilds, vb)
				if len(res.VehicleBuilds) >= limit {
					break
				}
			}
		}
	}
	if catLow == "all" || catLow == "hashes" || catLow == "sections" || catLow == "items" || catLow == "stats" || catLow == "json_keys" || catLow == "slots" || catLow == "missions" || catLow == "collectibles" || catLow == "robberies" || catLow == "radio" || catLow == "natives" || catLow == "traffic" {
		for _, list := range c.Hashes {
			for _, h := range list {
				if catLow != "all" && catLow != "hashes" && h.Category != catLow {
					continue
				}
				if matchStr(h.Hash, h.Name, h.Label, h.Category) {
					res.Hashes = append(res.Hashes, h)
					if len(res.Hashes) >= limit {
						goto doneHashes
					}
				}
			}
		}
	doneHashes:
	}

	res.Count = len(res.Hashes) + len(res.Vehicles) + len(res.VehicleBuilds) + len(res.Weapons) + len(res.Cheats) + len(res.Consumables) + len(res.Trophies) + len(res.FogRegions) + len(res.Garments) + len(res.Outfits) + len(res.Places) + len(res.Explorer)
	return res
}

func (c *Catalog) addHash(e HashEntry) {
	// Avoid exact duplicate (hash + name + category)
	for _, ex := range c.Hashes[e.HashU32] {
		if ex.Name == e.Name && ex.Category == e.Category {
			return
		}
	}
	c.Hashes[e.HashU32] = append(c.Hashes[e.HashU32], e)
	if e.Category == "sections" {
		c.Sections[e.HashU32] = e
	}
}

func (c *Catalog) loadHashTSV(path, category string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
	first := true
	nameCol, labelCol, confCol := 1, -1, 2
	for sc.Scan() {
		cols := strings.Split(sc.Text(), "\t")
		if len(cols) < 2 {
			continue
		}
		if first {
			first = false
			// Detect column positions from header if non-hash
			if _, err := joaat.ParseHash(cols[0]); err != nil {
				for i, col := range cols {
					switch strings.ToLower(strings.TrimSpace(col)) {
					case "name", "key", "title", "station":
						nameCol = i
					case "game_label", "label", "screen_label", "text":
						labelCol = i
					case "confidence":
						confCol = i
					}
				}
				continue
			}
		}
		h, err := joaat.ParseHash(cols[0])
		if err != nil {
			continue
		}
		if nameCol >= len(cols) {
			continue
		}
		name := strings.TrimSpace(cols[nameCol])
		if name == "" {
			continue
		}
		lbl := ""
		if labelCol >= 0 && labelCol < len(cols) {
			lbl = strings.TrimSpace(cols[labelCol])
		}
		conf := ""
		if confCol >= 0 && confCol < len(cols) {
			conf = strings.TrimSpace(cols[confCol])
		}
		c.addHash(HashEntry{
			Hash:       joaat.FormatHex(h),
			HashU32:    h,
			Name:       name,
			Label:      lbl,
			Category:   category,
			Confidence: conf,
			Source:     "hashdb",
		})
	}
}

func (c *Catalog) loadVehicleCompendiumTSV(path string, explorerBySlug map[string]string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	first := true
	for sc.Scan() {
		cols := strings.Split(sc.Text(), "\t")
		if len(cols) < 4 {
			continue
		}
		if first {
			first = false
			if strings.EqualFold(strings.TrimSpace(cols[0]), "model") {
				continue
			}
		}
		model := strings.TrimSpace(cols[0])
		gname := strings.TrimSpace(cols[1])
		page := strings.TrimSpace(cols[3])
		if model == "" {
			continue
		}
		if gname == "" {
			gname = model
		}
		h := joaat.Hash(model)
		spec := VehicleSpec{
			Hash:        joaat.FormatHex(h),
			HashU32:     h,
			Model:       model,
			Name:        gname,
			Class:       page,
			ExplorerURL: explorerBySlug[strings.ToLower(model)],
			Source:      "hashdb",
		}
		c.addVehicle(spec)
		c.addHash(HashEntry{
			Hash:     spec.Hash,
			HashU32:  h,
			Name:     model,
			Label:    gname,
			Category: "vehicles",
			Source:   "hashdb",
		})
	}
}

func (c *Catalog) addVehicle(v VehicleSpec) {
	if existing, ok := c.VehByH[v.HashU32]; ok {
		// Merge richer display name / class / maker / explorer URL
		changed := false
		if (existing.Name == "" || existing.Name == existing.Model) && v.Name != "" && v.Name != v.Model {
			existing.Name = v.Name
			changed = true
		}
		if existing.Class == "" && v.Class != "" {
			existing.Class = v.Class
			changed = true
		}
		if existing.Maker == "" && v.Maker != "" {
			existing.Maker = v.Maker
			changed = true
		}
		if existing.ExplorerURL == "" && v.ExplorerURL != "" {
			existing.ExplorerURL = v.ExplorerURL
			changed = true
		}
		if changed {
			c.VehByH[v.HashU32] = existing
			for i := range c.Vehicles {
				if c.Vehicles[i].HashU32 == v.HashU32 {
					c.Vehicles[i] = existing
					break
				}
			}
		}
		return
	}
	c.VehByH[v.HashU32] = v
	c.Vehicles = append(c.Vehicles, v)
}

func (c *Catalog) loadCheatsCSV(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	r := csv.NewReader(f)
	rows, err := r.ReadAll()
	if err != nil {
		return
	}
	for i, row := range rows {
		if len(row) < 4 {
			continue
		}
		if i == 0 && strings.EqualFold(strings.TrimSpace(row[0]), "name") {
			continue
		}
		name := strings.TrimSpace(row[0])
		uHash := strings.TrimSpace(row[1])
		tHash := strings.TrimSpace(row[2])
		btns := strings.TrimSpace(row[3])
		if !strings.HasPrefix(uHash, "0x") && uHash != "" {
			uHash = "0x" + strings.ToLower(uHash)
		}
		if !strings.HasPrefix(tHash, "0x") && tHash != "" {
			tHash = "0x" + strings.ToLower(tHash)
		}
		c.Cheats = append(c.Cheats, CheatSpec{
			Name:        name,
			UnlockHash:  uHash,
			TrackerHash: tHash,
			Buttons:     btns,
			Source:      "cheats61",
		})
		if h, err := joaat.ParseHash(uHash); err == nil {
			c.addHash(HashEntry{
				Hash:     joaat.FormatHex(h),
				HashU32:  h,
				Name:     name,
				Label:    btns,
				Category: "cheats",
				Source:   "cheats61",
			})
		}
	}
	// G23: Include the 62nd PS5-verified cheat (Super Jump, Save Garage engine/cheatdata.py:37)
	// alongside the 61 cheats from Eizovoid/GTA-VI-61-CheatCodes-Unlocker.
	hasSuperJump := false
	for _, ch := range c.Cheats {
		if strings.EqualFold(ch.UnlockHash, "0x5469bc9c") {
			hasSuperJump = true
			break
		}
	}
	if len(c.Cheats) > 0 && !hasSuperJump {
		c.Cheats = append(c.Cheats, CheatSpec{
			Name:        "Super Jump",
			UnlockHash:  "0x5469bc9c",
			TrackerHash: "0x0c7d4ae2",
			Buttons:     "DOWN UP UP DOWN UP DOWN UP DOWN UP UP",
			Source:      "savegarage",
		})
		c.addHash(HashEntry{
			Hash:     "0x5469bc9c",
			HashU32:  0x5469bc9c,
			Name:     "Super Jump",
			Label:    "DOWN UP UP DOWN UP DOWN UP DOWN UP UP",
			Category: "cheats",
			Source:   "savegarage",
		})
	}
}

func (c *Catalog) loadStaroceanNamesJSON(path, category string) {
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var m map[string]string
	if err := json.Unmarshal(data, &m); err != nil {
		return
	}
	for k, v := range m {
		name := strings.TrimSpace(v)
		if name == "" {
			continue
		}
		h, err := joaat.ParseHash(k)
		if err != nil {
			continue
		}
		c.addHash(HashEntry{
			Hash:     joaat.FormatHex(h),
			HashU32:  h,
			Name:     name,
			Category: category,
			Source:   "starocean101",
		})
	}
}

func (c *Catalog) loadStaroceanCarsJSON(path string, explorerBySlug map[string]string) {
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	// Format: {"0x<hash>": [model, display_name, maker, class, tag]} (Starocean101 data/cars.json)
	var m map[string][]string
	if err := json.Unmarshal(data, &m); err != nil {
		return
	}
	for k, arr := range m {
		if len(arr) < 2 {
			continue
		}
		h, err := joaat.ParseHash(k)
		if err != nil {
			continue
		}
		model := strings.TrimSpace(arr[0])
		name := strings.TrimSpace(arr[1])
		maker := ""
		cls := ""
		if len(arr) > 2 {
			maker = strings.TrimSpace(arr[2])
		}
		if len(arr) > 3 {
			cls = strings.TrimSpace(arr[3])
		}
		if name == "" {
			name = model
		}
		if model == "" {
			model = name
		}
		spec := VehicleSpec{
			Hash:        joaat.FormatHex(h),
			HashU32:     h,
			Model:       model,
			Name:        name,
			Class:       cls,
			Maker:       maker,
			ExplorerURL: explorerBySlug[strings.ToLower(model)],
			Source:      "starocean101",
		}
		c.addVehicle(spec)
		c.addHash(HashEntry{
			Hash:     spec.Hash,
			HashU32:  h,
			Name:     model,
			Label:    name,
			Category: "vehicles",
			Source:   "starocean101",
		})
	}
}

func (c *Catalog) loadVehiclesJSON(path string, explorerBySlug map[string]string) {
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var root any
	if err := json.Unmarshal(data, &root); err != nil {
		return
	}
	var items []any
	switch t := root.(type) {
	case []any:
		items = t
	case map[string]any:
		for _, k := range []string{"vehicles", "cars", "items", "entries"} {
			if arr, ok := t[k].([]any); ok {
				items = arr
				break
			}
		}
		if len(items) == 0 {
			for _, v := range t {
				if m, ok := v.(map[string]any); ok {
					items = append(items, m)
				}
			}
		}
	}
	for _, raw := range items {
		m, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		model := pickStr(m, "model", "spawn", "spawnName", "internalName", "id", "code")
		name := pickStr(m, "name", "displayName", "label", "title")
		if name == "" {
			name = model
		}
		if model == "" {
			model = name
		}
		if model == "" {
			continue
		}
		var h uint32
		if hs := pickStr(m, "hash", "modelHash", "model_hash"); hs != "" {
			if parsed, err := joaat.ParseHash(hs); err == nil {
				h = parsed
			}
		}
		if h == 0 {
			h = joaat.Hash(model)
		}
		spec := VehicleSpec{
			Hash:        joaat.FormatHex(h),
			HashU32:     h,
			Model:       model,
			Name:        name,
			Class:       pickStr(m, "class", "category", "type"),
			Maker:       pickStr(m, "maker", "manufacturer", "brand"),
			ExplorerURL: explorerBySlug[strings.ToLower(model)],
			Source:      "xenoking",
		}
		c.addVehicle(spec)
		c.addHash(HashEntry{
			Hash:     spec.Hash,
			HashU32:  h,
			Name:     model,
			Label:    name,
			Category: "vehicles",
			Source:   "xenoking",
		})
	}
}

func (c *Catalog) loadWeaponsJSON(path string, explorerBySlug map[string]string) {
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var root any
	if err := json.Unmarshal(data, &root); err != nil {
		return
	}
	var items []any
	switch t := root.(type) {
	case []any:
		items = t
	case map[string]any:
		for _, k := range []string{"weapons", "items", "entries"} {
			if arr, ok := t[k].([]any); ok {
				items = arr
				break
			}
		}
	}
	seen := map[string]bool{}
	for _, raw := range items {
		m, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		model := pickStr(m, "id", "model", "key", "internalName", "code")
		name := pickStr(m, "name", "label", "displayName", "title")
		if name == "" {
			name = model
		}
		if name == "" || seen[strings.ToLower(name)] {
			continue
		}
		seen[strings.ToLower(name)] = true
		hStr := pickStr(m, "hash", "itemHash", "item_hash")
		if hStr == "" && model != "" {
			hStr = joaat.FormatHex(joaat.Hash(model))
		}
		c.Weapons = append(c.Weapons, WeaponSpec{
			Hash:        strings.ToLower(hStr),
			Model:       model,
			Name:        name,
			Category:    pickStr(m, "category", "group", "type", "class"),
			ExplorerURL: explorerBySlug[strings.ToLower(model)],
			Source:      "xenoking",
		})
	}
}

func (c *Catalog) loadOutfitsJSON(path, cat string) {
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var root any
	if err := json.Unmarshal(data, &root); err != nil {
		return
	}
	var items []any
	switch t := root.(type) {
	case []any:
		items = t
	case map[string]any:
		for _, k := range []string{"outfits", "presets", "items"} {
			if arr, ok := t[k].([]any); ok {
				items = arr
				break
			}
		}
	}
	for i, raw := range items {
		m, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		name := pickStr(m, "name", "title", "label")
		if name == "" {
			continue
		}
		id := pickStr(m, "id", "slug")
		if id == "" {
			id = fmt.Sprintf("%s_%d", cat, i)
		}
		c.Outfits = append(c.Outfits, OutfitSpec{
			ID:       id,
			Name:     name,
			Owner:    pickStr(m, "character", "owner", "ped"),
			Category: cat,
			Source:   "xenoking",
		})
	}
}

func (c *Catalog) loadGameMapJSON(path string, explorerBySlug map[string]string) {
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var root any
	if err := json.Unmarshal(data, &root); err != nil {
		return
	}
	var items []any
	switch t := root.(type) {
	case []any:
		items = t
	case map[string]any:
		for _, k := range []string{"places", "locations", "markers", "pois", "features", "regions"} {
			if arr, ok := t[k].([]any); ok {
				items = append(items, arr...)
			}
		}
	}
	for _, raw := range items {
		m, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		name := pickStr(m, "name", "label", "title")
		if name == "" {
			continue
		}
		p := PlaceSpec{
			Name:        name,
			Category:    pickStr(m, "category", "type", "region"),
			ExplorerURL: explorerBySlug[strings.ToLower(strings.ReplaceAll(name, " ", "-"))],
			Source:      "xenoking",
		}
		if x, ok := m["x"].(float64); ok {
			p.X = &x
		}
		if y, ok := m["y"].(float64); ok {
			p.Y = &y
		}
		if z, ok := m["z"].(float64); ok {
			p.Z = &z
		}
		c.Places = append(c.Places, p)
	}
}

func (c *Catalog) loadSixMicsSitemap(path string, bySlug map[string]string) {
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var doc struct {
		URLs []struct {
			Loc string `xml:"loc"`
		} `xml:"url"`
	}
	if err := xml.Unmarshal(data, &doc); err != nil {
		return
	}
	for _, u := range doc.URLs {
		parsed, err := url.Parse(strings.TrimSpace(u.Loc))
		if err != nil {
			continue
		}
		parts := strings.Split(strings.Trim(parsed.Path, "/"), "/")
		if len(parts) < 2 {
			continue
		}
		cat := strings.ToLower(parts[0])
		slug := parts[len(parts)-1]
		name := strings.ReplaceAll(slug, "-", " ")
		c.Explorer = append(c.Explorer, ExplorerEntry{
			Category: cat,
			Slug:     slug,
			Name:     name,
			URL:      u.Loc,
		})
		bySlug[strings.ToLower(slug)] = u.Loc
	}
}

func pickStr(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := m[k]; ok {
			if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
				return strings.TrimSpace(s)
			}
		}
	}
	return ""
}
