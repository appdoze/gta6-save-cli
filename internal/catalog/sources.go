package catalog

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"gta6-save-cli/internal/jsav"
)

// SourceFile defines one upstream public data file to fetch and cache locally.
type SourceFile struct {
	LocalPath string `json:"local_path"`
	URL       string `json:"url"`
	Kind      string `json:"kind"` // "tsv", "csv", "json", "xml", "py", "rs"
}

// SourceDef describes one of the 7 GTA VI community data sources.
type SourceDef struct {
	ID          string       `json:"id"`
	Name        string       `json:"name"`
	Homepage    string       `json:"homepage"`
	License     string       `json:"license"`
	Description string       `json:"description"`
	Files       []SourceFile `json:"files"`
}

// SyncedFile records the cached state and SHA-256 of one downloaded file.
type SyncedFile struct {
	SourceID  string `json:"source_id"`
	LocalPath string `json:"local_path"`
	URL       string `json:"url"`
	SizeBytes int64  `json:"size_bytes"`
	SHA256    string `json:"sha256"`
	SyncedAt  string `json:"synced_at"`
	Error     string `json:"error,omitempty"`
}

// SyncManifest is written to <cacheDir>/catalog_manifest.json after sync.
type SyncManifest struct {
	UpdatedAt string       `json:"updated_at"`
	CacheDir  string       `json:"cache_dir"`
	TotalOK   int          `json:"total_ok"`
	TotalErr  int          `json:"total_err"`
	Files     []SyncedFile `json:"files"`
}

// DefaultCacheDir returns ~/.gta6lab/catalog.
func DefaultCacheDir() string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return filepath.Join(".", ".gta6lab", "catalog")
	}
	return filepath.Join(home, ".gta6lab", "catalog")
}

// DefaultSources returns all 7 GTA VI community data sources from the blueprint.
func DefaultSources() []SourceDef {
	const (
		ghHashDB = "https://raw.githubusercontent.com/NotHGM/gta6-hash-database/main/"
		ghCheats = "https://raw.githubusercontent.com/Eizovoid/GTA-VI-61-CheatCodes-Unlocker/main/"
		ghGarage = "https://raw.githubusercontent.com/NotHGM/save-garage/main/"
		ghVice   = "https://raw.githubusercontent.com/spk-c/ViceHex/main/"
		ghNeon   = "https://raw.githubusercontent.com/NeonTideVI/neon-tide/main/"
		xenoBase = "https://www.xenoverse2saveeditor.fun/"
		micsBase = "https://six.mics.dev/"
	)

	return []SourceDef{
		{
			ID:          "hashdb",
			Name:        "NotHGM/gta6-hash-database",
			Homepage:    "https://github.com/NotHGM/gta6-hash-database",
			License:     "MIT",
			Description: "Decoded PS5 story save tables: sections, json_keys, items, slots, vehicles, stats, collectibles, missions, robberies, radio, game data",
			Files: []SourceFile{
				{LocalPath: "hashdb/sections.tsv", URL: ghHashDB + "data/save/sections.tsv", Kind: "tsv"},
				{LocalPath: "hashdb/json_keys.tsv", URL: ghHashDB + "data/save/json_keys.tsv", Kind: "tsv"},
				{LocalPath: "hashdb/items.tsv", URL: ghHashDB + "data/save/items.tsv", Kind: "tsv"},
				{LocalPath: "hashdb/slots.tsv", URL: ghHashDB + "data/save/slots.tsv", Kind: "tsv"},
				{LocalPath: "hashdb/vehicle_compendium.tsv", URL: ghHashDB + "data/save/vehicle_compendium.tsv", Kind: "tsv"},
				{LocalPath: "hashdb/stat_bases.tsv", URL: ghHashDB + "data/save/stat_bases.tsv", Kind: "tsv"},
				{LocalPath: "hashdb/stat_owners.tsv", URL: ghHashDB + "data/save/stat_owners.tsv", Kind: "tsv"},
				{LocalPath: "hashdb/stat_qualifiers.tsv", URL: ghHashDB + "data/save/stat_qualifiers.tsv", Kind: "tsv"},
				{LocalPath: "hashdb/stat_screen_labels.tsv", URL: ghHashDB + "data/save/stat_screen_labels.tsv", Kind: "tsv"},
				{LocalPath: "hashdb/collectibles.tsv", URL: ghHashDB + "data/save/collectibles.tsv", Kind: "tsv"},
				{LocalPath: "hashdb/gang_operations.tsv", URL: ghHashDB + "data/save/gang_operations.tsv", Kind: "tsv"},
				{LocalPath: "hashdb/missions_and_tasks.tsv", URL: ghHashDB + "data/save/missions_and_tasks.tsv", Kind: "tsv"},
				{LocalPath: "hashdb/robbery_locations.tsv", URL: ghHashDB + "data/save/robbery_locations.tsv", Kind: "tsv"},
				{LocalPath: "hashdb/text_ids.tsv", URL: ghHashDB + "data/save/text_ids.tsv", Kind: "tsv"},
				{LocalPath: "hashdb/game_data.tsv", URL: ghHashDB + "data/game/game_data.tsv", Kind: "tsv"},
				{LocalPath: "hashdb/stations.tsv", URL: ghHashDB + "data/radio/stations.tsv", Kind: "tsv"},
				{LocalPath: "hashdb/song_names.tsv", URL: ghHashDB + "data/radio/song_names.tsv", Kind: "tsv"},
				{LocalPath: "hashdb/tracklist.tsv", URL: ghHashDB + "data/radio/tracklist.tsv", Kind: "tsv"},
				{LocalPath: "hashdb/natives.tsv", URL: ghHashDB + "data/natives/natives.tsv", Kind: "tsv"},
				{LocalPath: "hashdb/traffic_areas.tsv", URL: ghHashDB + "data/traffic/areas.tsv", Kind: "tsv"},
				{LocalPath: "hashdb/traffic_schedules.tsv", URL: ghHashDB + "data/traffic/schedules.tsv", Kind: "tsv"},
				{LocalPath: "hashdb/traffic_zones.tsv", URL: ghHashDB + "data/traffic/zones.tsv", Kind: "tsv"},
			},
		},
		{
			ID:          "community",
			Name:        "NotHGM/gta6-hash-database (2.4M Community Shards — Opt-In ~149 MB)",
			Homepage:    "https://github.com/NotHGM/gta6-hash-database/tree/main/data/community",
			License:     "MIT",
			Description: "All 16 hex-sharded community JOAAT hash tables (hashes_0.tsv .. hashes_f.tsv, 2.42M hashes); streamed on-demand by first hex nibble",
			Files:       communityShardFiles(ghHashDB),
		},
		{
			ID:          "cheats61",
			Name:        "Eizovoid/GTA-VI-61-CheatCodes-Unlocker",
			Homepage:    "https://github.com/Eizovoid/GTA-VI-61-CheatCodes-Unlocker",
			License:     "GPL-3.0",
			Description: "PS5-tested mapping of all 61 GTA VI story cheats (unlock hash, tracker hash, button sequence)",
			Files: []SourceFile{
				{LocalPath: "cheats61/cheats.csv", URL: ghCheats + "src/cheats.csv", Kind: "csv"},
			},
		},
		{
			ID:          "xenoking",
			Name:        "XenoKing GTA VI Editor Data Catalogs",
			Homepage:    "https://www.xenoverse2saveeditor.fun/#/gta-vi",
			License:     "Community / Mixed",
			Description: "Structured JSON catalogs: vehicles_v3, vehicle_variants_v1, car_library, weapons_v3, outfits, and Leonida gamemap POIs",
			Files: []SourceFile{
				{LocalPath: "xenoking/vehicles_v3.json", URL: xenoBase + "data/gta6/vehicles_v3.json", Kind: "json"},
				{LocalPath: "xenoking/vehicle_variants_v1.json", URL: xenoBase + "data/gta6/vehicle_variants_v1.json", Kind: "json"},
				{LocalPath: "xenoking/car_library.json", URL: xenoBase + "data/gta6-cars/car_library-v1.11.0.json", Kind: "json"},
				{LocalPath: "xenoking/weapons_v3.json", URL: xenoBase + "data/gta6/weapons/weapons_v3.json", Kind: "json"},
				{LocalPath: "xenoking/outfit_presets_56.json", URL: xenoBase + "data/gta6/outfit-library/outfit_presets_56.json", Kind: "json"},
				{LocalPath: "xenoking/modded_outfits.json", URL: xenoBase + "data/gta6/modded-outfits/modded_outfits.json", Kind: "json"},
				{LocalPath: "xenoking/gamemap.json", URL: xenoBase + "data/gta6/gamemap/gamemap.json", Kind: "json"},
				{LocalPath: "xenoking/garments_catalog.json", URL: xenoBase + "data/gta6/garments_catalog.json", Kind: "json"},
				{LocalPath: "xenoking/clothing_observations.json", URL: xenoBase + "data/gta6/clothing-observations.json", Kind: "json"},
				{LocalPath: "xenoking/harvested_cars.json", URL: xenoBase + "data/gta6-cars/harvested-cars.json", Kind: "json"},
				{LocalPath: "xenoking/master_database.json", URL: xenoBase + "data/gta6/metadata/master_database.json", Kind: "json"},
			},
		},
		{
			ID:          "savegarage",
			Name:        "NotHGM/save-garage",
			Homepage:    "https://github.com/NotHGM/save-garage",
			License:     "GPL-3.0",
			Description: "Upstream PS5-confirmed Save Garage data modules (consumables, fog regions, trophies, guns, garage stock, items, outfits, completion)",
			Files: []SourceFile{
				{LocalPath: "savegarage/consumables.py", URL: ghGarage + "engine/consumables.py", Kind: "py"},
				{LocalPath: "savegarage/fogdata.py", URL: ghGarage + "engine/fogdata.py", Kind: "py"},
				{LocalPath: "savegarage/trophydata.py", URL: ghGarage + "engine/trophydata.py", Kind: "py"},
				{LocalPath: "savegarage/gundata.py", URL: ghGarage + "engine/gundata.py", Kind: "py"},
				{LocalPath: "savegarage/gunvariants.py", URL: ghGarage + "engine/gunvariants.py", Kind: "py"},
				{LocalPath: "savegarage/garagedata.py", URL: ghGarage + "engine/garagedata.py", Kind: "py"},
				{LocalPath: "savegarage/garagestock.py", URL: ghGarage + "engine/garagestock.py", Kind: "py"},
				{LocalPath: "savegarage/itemcatalog.py", URL: ghGarage + "engine/itemcatalog.py", Kind: "py"},
				{LocalPath: "savegarage/outfitdata.py", URL: ghGarage + "engine/outfitdata.py", Kind: "py"},
				{LocalPath: "savegarage/completiondata.py", URL: ghGarage + "engine/completiondata.py", Kind: "py"},
			},
		},
		{
			ID:          "vicehex",
			Name:        "spk-c/ViceHex",
			Homepage:    "https://github.com/spk-c/ViceHex",
			License:     "GPL-3.0",
			Description: "Cross-platform PS5/Xbox/Victory/Whiplash GTA VI save editor data tables",
			Files: []SourceFile{
				{LocalPath: "vicehex/cheatdata.py", URL: ghVice + "engine/cheatdata.py", Kind: "py"},
				{LocalPath: "vicehex/completiondata.py", URL: ghVice + "engine/completiondata.py", Kind: "py"},
				{LocalPath: "vicehex/fogdata.py", URL: ghVice + "engine/fogdata.py", Kind: "py"},
				{LocalPath: "vicehex/gundata.py", URL: ghVice + "engine/gundata.py", Kind: "py"},
				{LocalPath: "vicehex/hash_database.py", URL: ghVice + "engine/hash_database.py", Kind: "py"},
			},
		},
		{
			ID:          "neontide",
			Name:        "NeonTideVI/neon-tide",
			Homepage:    "https://github.com/NeonTideVI/neon-tide",
			License:     "GPL-3.0",
			Description: "Rust GTA VI garage/vehicle builds (143+ models), fog cell mappings, weapons, garments, and outfit presets",
			Files: []SourceFile{
				{LocalPath: "neontide/builds.rs", URL: ghNeon + "neon-save-editor/src/builds.rs", Kind: "rs"},
				{LocalPath: "neontide/garments.rs", URL: ghNeon + "neon-save-editor/src/garments.rs", Kind: "rs"},
				{LocalPath: "neontide/fog_cells.rs", URL: ghNeon + "neon-save-editor/src/fog_cells.rs", Kind: "rs"},
				{LocalPath: "neontide/vehicles.rs", URL: ghNeon + "neon-save-editor/src/vehicles.rs", Kind: "rs"},
				{LocalPath: "neontide/weapons.rs", URL: ghNeon + "neon-save-editor/src/weapons.rs", Kind: "rs"},
				{LocalPath: "neontide/outfit_presets.rs", URL: ghNeon + "neon-save-editor/src/outfit_presets.rs", Kind: "rs"},
				{LocalPath: "neontide/presets.rs", URL: ghNeon + "neon-save-editor/src/presets.rs", Kind: "rs"},
				{LocalPath: "neontide/api_data.json", URL: "https://neontidevi.netlify.app/api/data", Kind: "json"},
			},
		},
		{
			ID:          "starocean101",
			Name:        "Starocean101/Grand-theft-auto-6-game-save-editor-",
			Homepage:    "https://github.com/Starocean101/Grand-theft-auto-6-game-save-editor-",
			License:     "GPL-3.0",
			Description: "Structured JSON catalogs: 5,960 hash names, 105 real game car templates, 194 vehicle builds, 2,699 garments, 66 weapons, 3,298 item stack limits",
			Files: []SourceFile{
				{LocalPath: "starocean101/names.json", URL: "https://raw.githubusercontent.com/Starocean101/Grand-theft-auto-6-game-save-editor-/main/data/names.json", Kind: "json"},
				{LocalPath: "starocean101/hashdb_labels.json", URL: "https://raw.githubusercontent.com/Starocean101/Grand-theft-auto-6-game-save-editor-/main/data/hashdb_labels.json", Kind: "json"},
				{LocalPath: "starocean101/cars.json", URL: "https://raw.githubusercontent.com/Starocean101/Grand-theft-auto-6-game-save-editor-/main/data/cars.json", Kind: "json"},
				{LocalPath: "starocean101/car_templates.json", URL: "https://raw.githubusercontent.com/Starocean101/Grand-theft-auto-6-game-save-editor-/main/data/car_templates.json", Kind: "json"},
				{LocalPath: "starocean101/vehicle_builds.json", URL: "https://raw.githubusercontent.com/Starocean101/Grand-theft-auto-6-game-save-editor-/main/data/vehicle_builds.json", Kind: "json"},
				{LocalPath: "starocean101/vehicle_mods.json", URL: "https://raw.githubusercontent.com/Starocean101/Grand-theft-auto-6-game-save-editor-/main/data/vehicle_mods.json", Kind: "json"},
				{LocalPath: "starocean101/item_data.json", URL: "https://raw.githubusercontent.com/Starocean101/Grand-theft-auto-6-game-save-editor-/main/data/item_data.json", Kind: "json"},
				{LocalPath: "starocean101/wardrobe.json", URL: "https://raw.githubusercontent.com/Starocean101/Grand-theft-auto-6-game-save-editor-/main/data/wardrobe.json", Kind: "json"},
				{LocalPath: "starocean101/weapon_builds.json", URL: "https://raw.githubusercontent.com/Starocean101/Grand-theft-auto-6-game-save-editor-/main/data/weapon_builds.json", Kind: "json"},
				{LocalPath: "starocean101/weapon_variants.json", URL: "https://raw.githubusercontent.com/Starocean101/Grand-theft-auto-6-game-save-editor-/main/data/weapon_variants.json", Kind: "json"},
			},
		},
		{
			ID:          "sixmics",
			Name:        "GTA 6 Explorer (six.mics.dev)",
			Homepage:    "https://six.mics.dev/",
			License:     "Public Website Index",
			Description: "Public sitemap catalog of 36,020+ GTA VI vehicles, weapons, characters, props, clothes, and Leonida locations",
			Files: []SourceFile{
				{LocalPath: "sixmics/sitemap.xml", URL: micsBase + "sitemap.xml", Kind: "xml"},
			},
		},
	}
}

// Sync fetches selected sources (or all if selected is empty/contains "all") into cacheDir.
func Sync(cacheDir string, sources []SourceDef, selected []string, client *http.Client) (*SyncManifest, error) {
	if cacheDir == "" {
		cacheDir = DefaultCacheDir()
	}
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		return nil, err
	}

	wantAll := len(selected) == 0
	wantFull := false
	want := map[string]bool{}
	for _, s := range selected {
		for _, p := range strings.Split(s, ",") {
			t := strings.ToLower(strings.TrimSpace(p))
			switch t {
			case "all", "":
				wantAll = true
			case "full", "everything":
				wantAll = true
				wantFull = true
			default:
				want[t] = true
			}
		}
	}

	type job struct {
		srcID string
		f     SourceFile
	}
	var jobs []job
	for _, s := range sources {
		idLow := strings.ToLower(s.ID)
		// "all" syncs all 7 fast sources (~8 MB); "community" (~149 MB) is opt-in via "community" or "full".
		if idLow == "community" && !want["community"] && !wantFull {
			continue
		}
		if !wantAll && !want[idLow] {
			continue
		}
		for _, f := range s.Files {
			jobs = append(jobs, job{srcID: s.ID, f: f})
		}
	}
	if len(jobs) == 0 {
		return nil, fmt.Errorf("no matching catalog sources for %v", selected)
	}

	results := make([]SyncedFile, len(jobs))
	sem := make(chan struct{}, 6)
	var wg sync.WaitGroup
	for i, j := range jobs {
		wg.Add(1)
		go func(idx int, jb job) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			sf := SyncedFile{
				SourceID:  jb.srcID,
				LocalPath: jb.f.LocalPath,
				URL:       jb.f.URL,
				SyncedAt:  time.Now().UTC().Format(time.RFC3339),
			}
			req, err := http.NewRequest(http.MethodGet, jb.f.URL, nil)
			if err != nil {
				sf.Error = err.Error()
				results[idx] = sf
				return
			}
			req.Header.Set("User-Agent", "gta6lab-catalog/1.1")
			resp, err := client.Do(req)
			if err != nil {
				sf.Error = err.Error()
				results[idx] = sf
				return
			}
			defer resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				sf.Error = fmt.Sprintf("HTTP %d", resp.StatusCode)
				results[idx] = sf
				return
			}
			data, err := io.ReadAll(io.LimitReader(resp.Body, 32*1024*1024))
			if err != nil {
				sf.Error = err.Error()
				results[idx] = sf
				return
			}
			dst := filepath.Join(cacheDir, filepath.FromSlash(jb.f.LocalPath))
			if err := jsav.AtomicWrite(dst, data); err != nil {
				sf.Error = err.Error()
				results[idx] = sf
				return
			}
			sum := sha256.Sum256(data)
			sf.SizeBytes = int64(len(data))
			sf.SHA256 = hex.EncodeToString(sum[:])
			results[idx] = sf
		}(i, j)
	}
	wg.Wait()

	man := &SyncManifest{
		UpdatedAt: time.Now().UTC().Format(time.RFC3339),
		CacheDir:  cacheDir,
		Files:     results,
	}
	for _, r := range results {
		if r.Error == "" {
			man.TotalOK++
		} else {
			man.TotalErr++
		}
	}
	b, _ := json.MarshalIndent(man, "", "  ")
	_ = jsav.AtomicWrite(filepath.Join(cacheDir, "catalog_manifest.json"), append(b, '\n'))
	return man, nil
}

// LoadManifest reads <cacheDir>/catalog_manifest.json if present.
func LoadManifest(cacheDir string) (*SyncManifest, error) {
	if cacheDir == "" {
		cacheDir = DefaultCacheDir()
	}
	data, err := os.ReadFile(filepath.Join(cacheDir, "catalog_manifest.json"))
	if err != nil {
		return nil, err
	}
	var m SyncManifest
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, err
	}
	return &m, nil
}

func communityShardFiles(ghHashDB string) []SourceFile {
	const hexChars = "0123456789abcdef"
	files := make([]SourceFile, 0, 16)
	for i := 0; i < len(hexChars); i++ {
		c := string(hexChars[i])
		files = append(files, SourceFile{
			LocalPath: "community/hashes_" + c + ".tsv",
			URL:       ghHashDB + "data/community/hashes_" + c + ".tsv",
			Kind:      "tsv",
		})
	}
	return files
}
