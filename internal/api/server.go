package api

import (
	"bytes"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"

	"gta6-save-cli/internal/catalog"
	"gta6-save-cli/internal/gta6"
	"gta6-save-cli/internal/joaat"
	"gta6-save-cli/internal/jsav"
)

// Config configures the local gta6lab REST API server.
type Config struct {
	CacheDir     string
	DefaultSave  jsav.Target
	Sources      []catalog.SourceDef
	HTTPClient   *http.Client
	AuthToken    string // when non-empty, required via Authorization: Bearer or X-GTA6Lab-Token on POST endpoints
	AllowAnyPath bool   // if false and DefaultSave is set, ?file= cannot override to a different file path
	AllowLAN     bool   // if false (default), refuse any HTTP Host header that is not localhost / 127.0.0.1 / ::1
}

// Server serves the unified GTA VI community catalog + save inspection/edit JSON API.
type Server struct {
	cfg    Config
	mu     sync.RWMutex
	saveMu sync.Mutex // serializes read-modify-write save mutations so concurrent edits never race
	cat    *catalog.Catalog
}

// NewServer initializes a Server and loads any already-cached catalog data from cfg.CacheDir.
func NewServer(cfg Config) (*Server, error) {
	if cfg.CacheDir == "" {
		cfg.CacheDir = catalog.DefaultCacheDir()
	}
	if len(cfg.Sources) == 0 {
		cfg.Sources = catalog.DefaultSources()
	}
	cat, err := catalog.Load(cfg.CacheDir)
	if err != nil {
		return nil, err
	}
	return &Server{cfg: cfg, cat: cat}, nil
}

// ValidateListenAddr ensures the API binds only to localhost unless allowLAN is explicitly true.
func ValidateListenAddr(addr string, allowLAN bool) error {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("invalid listen address %q: %w", addr, err)
	}
	if allowLAN {
		return nil
	}
	low := strings.ToLower(strings.TrimSpace(host))
	if low == "localhost" || low == "127.0.0.1" || low == "::1" {
		return nil
	}
	ip := net.ParseIP(low)
	if ip != nil && ip.IsLoopback() {
		return nil
	}
	return fmt.Errorf("refusing to bind API to non-loopback address %q (use 127.0.0.1:7286 or pass --allow-lan)", addr)
}

// Handler returns the http.Handler implementing all /api/v1/* endpoints.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", s.handleRoot)
	mux.HandleFunc("/api/v1/health", s.handleHealth)
	mux.HandleFunc("/api/v1/sources", s.handleSources)
	mux.HandleFunc("/api/v1/sync", s.handleSync)
	mux.HandleFunc("/api/v1/hash/", s.handleHashLookup)
	mux.HandleFunc("/api/v1/joaat", s.handleJOAAT)
	mux.HandleFunc("/api/v1/search", s.handleSearch)
	mux.HandleFunc("/api/v1/sections", s.handleSections)
	mux.HandleFunc("/api/v1/vehicles", s.handleVehicles)
	mux.HandleFunc("/api/v1/vehicle-builds", s.handleVehicleBuilds)
	mux.HandleFunc("/api/v1/weapons", s.handleWeapons)
	mux.HandleFunc("/api/v1/cheats", s.handleCheats)
	mux.HandleFunc("/api/v1/consumables", s.handleConsumables)
	mux.HandleFunc("/api/v1/trophies", s.handleTrophies)
	mux.HandleFunc("/api/v1/fog-regions", s.handleFogRegions)
	mux.HandleFunc("/api/v1/garments", s.handleGarments)
	mux.HandleFunc("/api/v1/outfits", s.handleOutfits)
	mux.HandleFunc("/api/v1/places", s.handlePlaces)
	mux.HandleFunc("/api/v1/explorer", s.handleExplorer)
	mux.HandleFunc("/api/v1/save/inspect", s.handleSaveInspect)
	mux.HandleFunc("/api/v1/save/doctor", s.handleSaveDoctor)
	mux.HandleFunc("/api/v1/save/blocks", s.handleSaveBlocks)
	mux.HandleFunc("/api/v1/save/garage", s.handleSaveGarage)
	mux.HandleFunc("/api/v1/save/recipe", s.handleSaveRecipe)
	mux.HandleFunc("/api/v1/save/preset", s.handleSavePreset)
	mux.HandleFunc("/api/v1/save/reveal-map", s.handleSaveRevealMap)
	mux.HandleFunc("/api/v1/save/consumables", s.handleSaveConsumables)
	mux.HandleFunc("/api/v1/save/add-car", s.handleSaveAddCar)
	return s.withSecurity(mux)
}

func isLoopbackOrigin(origin string) bool {
	u, err := url.Parse(origin)
	if err != nil {
		return false
	}
	host := strings.ToLower(u.Hostname())
	if host == "localhost" || host == "127.0.0.1" || host == "::1" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func isLoopbackHostHeader(hostHeader string) bool {
	h := strings.TrimSpace(hostHeader)
	if h == "" {
		return false
	}
	hostname := h
	if parsedHost, _, err := net.SplitHostPort(h); err == nil {
		hostname = parsedHost
	} else if strings.HasPrefix(h, "[") && strings.HasSuffix(h, "]") {
		hostname = strings.TrimSuffix(strings.TrimPrefix(h, "["), "]")
	}
	low := strings.ToLower(strings.TrimSpace(hostname))
	if low == "localhost" || low == "127.0.0.1" || low == "::1" {
		return true
	}
	ip := net.ParseIP(low)
	return ip != nil && ip.IsLoopback()
}

func (s *Server) withSecurity(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// G20: Prevent DNS rebinding reads/writes by rejecting non-loopback Host headers on ALL methods (GET/POST/OPTIONS).
		if !s.cfg.AllowLAN && !isLoopbackHostHeader(r.Host) {
			writeErr(w, http.StatusForbidden, "requests with non-loopback Host header are forbidden (DNS rebinding protection)")
			return
		}
		origin := strings.TrimSpace(r.Header.Get("Origin"))
		if origin != "" {
			if !isLoopbackOrigin(origin) {
				writeErr(w, http.StatusForbidden, "cross-origin requests from non-loopback origins are forbidden")
				return
			}
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-GTA6Lab-Token")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if r.Method == http.MethodPost && s.cfg.AuthToken != "" {
			got := strings.TrimSpace(r.Header.Get("X-GTA6Lab-Token"))
			if got == "" {
				if auth := strings.TrimSpace(r.Header.Get("Authorization")); strings.HasPrefix(strings.ToLower(auth), "bearer ") {
					got = strings.TrimSpace(auth[7:])
				}
			}
			if subtle.ConstantTimeCompare([]byte(got), []byte(s.cfg.AuthToken)) != 1 {
				writeErr(w, http.StatusUnauthorized, "missing or invalid API token (pass Authorization: Bearer <token> or X-GTA6Lab-Token)")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func parseLimit(r *http.Request, def int) int {
	s := r.URL.Query().Get("limit")
	if s == "" {
		return def
	}
	n, err := strconv.Atoi(s)
	if err != nil || n <= 0 {
		return def
	}
	if n > 2000 {
		return 2000
	}
	return n
}

func (s *Server) getCat() *catalog.Catalog {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cat
}

func (s *Server) handleRoot(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		writeErr(w, http.StatusNotFound, "unknown endpoint")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"name": "gta6lab unified GTA VI catalog & save API",
		"endpoints": []string{
			"GET  /api/v1/health",
			"GET  /api/v1/sources",
			"POST /api/v1/sync",
			"GET  /api/v1/hash/{hex-or-dec}",
			"GET  /api/v1/joaat?name=<string>",
			"GET  /api/v1/search?q=<text>&category=<all|vehicles|weapons|cheats|items|sections|stats|outfits|places|explorer>&limit=50",
			"GET  /api/v1/sections",
			"GET  /api/v1/vehicles?q=&class=&limit=100",
			"GET  /api/v1/vehicle-builds?q=&sure_only=1&no_aircraft=1&limit=100",
			"GET  /api/v1/weapons?q=&limit=100",
			"GET  /api/v1/cheats?q=",
			"GET  /api/v1/consumables",
			"GET  /api/v1/trophies?q=&grade=",
			"GET  /api/v1/fog-regions?q=&kind=named|cell|all&limit=200",
			"GET  /api/v1/garments?q=&slot=&safe_only=1&limit=100",
			"GET  /api/v1/outfits?q=&limit=100",
			"GET  /api/v1/places?q=&limit=100",
			"GET  /api/v1/explorer?category=&q=&limit=100",
			"GET  /api/v1/save/inspect?full=1[&file=...&zip_entry=...]",
			"GET  /api/v1/save/doctor[?file=...&zip_entry=...]",
			"GET  /api/v1/save/blocks?find=[&file=...&zip_entry=...]",
			"GET  /api/v1/save/garage[?file=...&zip_entry=...]",
			"POST /api/v1/save/recipe",
			"POST /api/v1/save/preset",
			"POST /api/v1/save/reveal-map",
			"POST /api/v1/save/consumables",
			"POST /api/v1/save/add-car",
		},
	})
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	cat := s.getCat()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":           true,
		"default_save": s.cfg.DefaultSave.Display(),
		"catalog":      cat.Stats(),
	})
}

func (s *Server) handleSources(w http.ResponseWriter, r *http.Request) {
	cat := s.getCat()
	writeJSON(w, http.StatusOK, map[string]any{
		"sources":  s.cfg.Sources,
		"manifest": cat.Manifest,
	})
}

func (s *Server) handleSync(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "POST required")
		return
	}
	var selected []string
	if q := r.URL.Query().Get("sources"); q != "" {
		selected = strings.Split(q, ",")
	} else if r.Body != nil {
		var body struct {
			Sources []string `json:"sources"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		selected = body.Sources
	}
	man, err := catalog.Sync(s.cfg.CacheDir, s.cfg.Sources, selected, s.cfg.HTTPClient)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	newCat, err := catalog.Load(s.cfg.CacheDir)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.mu.Lock()
	s.cat = newCat
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{
		"manifest": man,
		"stats":    newCat.Stats(),
	})
}

func (s *Server) handleHashLookup(w http.ResponseWriter, r *http.Request) {
	raw := strings.TrimPrefix(r.URL.Path, "/api/v1/hash/")
	h, err := joaat.ParseHash(raw)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	cat := s.getCat()
	matches := cat.LookupHash(h)
	resp := map[string]any{
		"hash":     joaat.FormatHex(h),
		"json_key": "$" + joaat.FormatHex(h),
		"u32":      h,
		"i32":      int32(h),
		"matches":  matches,
	}
	if v, ok := cat.VehicleName(h); ok {
		resp["vehicle"] = v
	} else if vn, ok := gta6.KnownVehicleNames[h]; ok {
		resp["vehicle"] = catalog.VehicleSpec{Hash: joaat.FormatHex(h), Name: vn, Source: "builtin"}
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleJOAAT(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("name")
	if name == "" {
		writeErr(w, http.StatusBadRequest, "query parameter ?name=... is required")
		return
	}
	h := joaat.Hash(name)
	cat := s.getCat()
	writeJSON(w, http.StatusOK, map[string]any{
		"input":    name,
		"hash":     joaat.FormatHex(h),
		"json_key": "$" + joaat.FormatHex(h),
		"u32":      h,
		"i32":      int32(h),
		"matches":  cat.LookupHash(h),
	})
}

func (s *Server) handleSearch(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query().Get("q")
	category := r.URL.Query().Get("category")
	limit := parseLimit(r, 50)
	res := s.getCat().Search(category, q, limit)
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleSections(w http.ResponseWriter, r *http.Request) {
	cat := s.getCat()
	list := make([]catalog.HashEntry, 0, len(cat.Sections))
	for _, e := range cat.Sections {
		list = append(list, e)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Hash < list[j].Hash })
	writeJSON(w, http.StatusOK, map[string]any{"count": len(list), "sections": list})
}

func (s *Server) handleVehicles(w http.ResponseWriter, r *http.Request) {
	cat := s.getCat()
	q := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
	cls := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("class")))
	limit := parseLimit(r, 100)
	var out []catalog.VehicleSpec
	for _, v := range cat.Vehicles {
		if cls != "" && !strings.Contains(strings.ToLower(v.Class), cls) {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(v.Name), q) && !strings.Contains(strings.ToLower(v.Model), q) && !strings.Contains(strings.ToLower(v.Hash), q) {
			continue
		}
		out = append(out, v)
		if len(out) >= limit {
			break
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"count": len(out), "total": len(cat.Vehicles), "vehicles": out})
}

func (s *Server) handleWeapons(w http.ResponseWriter, r *http.Request) {
	cat := s.getCat()
	res := cat.Search("weapons", r.URL.Query().Get("q"), parseLimit(r, 100))
	writeJSON(w, http.StatusOK, map[string]any{"count": len(res.Weapons), "total": len(cat.Weapons), "weapons": res.Weapons})
}

func (s *Server) handleCheats(w http.ResponseWriter, r *http.Request) {
	cat := s.getCat()
	res := cat.Search("cheats", r.URL.Query().Get("q"), parseLimit(r, 100))
	writeJSON(w, http.StatusOK, map[string]any{"count": len(res.Cheats), "total": len(cat.Cheats), "cheats": res.Cheats})
}

func (s *Server) handleVehicleBuilds(w http.ResponseWriter, r *http.Request) {
	cat := s.getCat()
	q := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
	sureOnly := r.URL.Query().Get("sure_only") == "1" || r.URL.Query().Get("sure_only") == "true"
	noAir := r.URL.Query().Get("no_aircraft") == "1" || r.URL.Query().Get("no_aircraft") == "true"
	limit := parseLimit(r, 100)
	var out []catalog.VehicleBuildSpec
	for _, b := range cat.VehicleBuilds {
		if sureOnly && !b.PS5Sure {
			continue
		}
		if noAir && b.Aircraft {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(b.Label), q) && !strings.Contains(strings.ToLower(b.ModelName), q) && !strings.Contains(strings.ToLower(b.ModelHash), q) {
			continue
		}
		out = append(out, b)
		if len(out) >= limit {
			break
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"count": len(out), "total": len(cat.VehicleBuilds), "vehicle_builds": out})
}

func (s *Server) handleConsumables(w http.ResponseWriter, r *http.Request) {
	cat := s.getCat()
	writeJSON(w, http.StatusOK, map[string]any{"count": len(cat.Consumables), "consumables": cat.Consumables})
}

func (s *Server) handleTrophies(w http.ResponseWriter, r *http.Request) {
	cat := s.getCat()
	q := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
	grade := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("grade")))
	var out []catalog.TrophySpec
	for _, tr := range cat.Trophies {
		if grade != "" && tr.Grade != grade {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(tr.Name), q) && !strings.Contains(strings.ToLower(tr.Description), q) && !strings.Contains(strings.ToLower(tr.Category), q) {
			continue
		}
		out = append(out, tr)
	}
	writeJSON(w, http.StatusOK, map[string]any{"count": len(out), "total": len(cat.Trophies), "trophies": out})
}

func (s *Server) handleFogRegions(w http.ResponseWriter, r *http.Request) {
	cat := s.getCat()
	q := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
	kind := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("kind")))
	limit := parseLimit(r, 200)
	var out []catalog.FogRegionSpec
	for _, fg := range cat.FogRegions {
		if kind != "" && kind != "all" && fg.Kind != kind {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(fg.ID), q) && !strings.Contains(strings.ToLower(fg.Hash), q) {
			continue
		}
		out = append(out, fg)
		if len(out) >= limit {
			break
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"count": len(out), "total": len(cat.FogRegions), "fog_regions": out})
}

func (s *Server) handleGarments(w http.ResponseWriter, r *http.Request) {
	cat := s.getCat()
	q := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
	slot := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("slot")))
	safeOnly := r.URL.Query().Get("safe_only") == "1" || r.URL.Query().Get("safe_only") == "true"
	limit := parseLimit(r, 100)
	var out []catalog.GarmentSpec
	for _, g := range cat.Garments {
		if safeOnly && g.ShopRisk {
			continue
		}
		if slot != "" && !strings.Contains(strings.ToLower(g.InventorySlot), slot) {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(g.Name), q) && !strings.Contains(strings.ToLower(g.Hash), q) && !strings.Contains(strings.ToLower(g.InventorySlot), q) {
			continue
		}
		out = append(out, g)
		if len(out) >= limit {
			break
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"count": len(out), "total": len(cat.Garments), "garments": out})
}

func (s *Server) handleOutfits(w http.ResponseWriter, r *http.Request) {
	cat := s.getCat()
	res := cat.Search("outfits", r.URL.Query().Get("q"), parseLimit(r, 100))
	writeJSON(w, http.StatusOK, map[string]any{"count": len(res.Outfits), "total": len(cat.Outfits), "outfits": res.Outfits})
}

func (s *Server) handlePlaces(w http.ResponseWriter, r *http.Request) {
	cat := s.getCat()
	res := cat.Search("places", r.URL.Query().Get("q"), parseLimit(r, 100))
	writeJSON(w, http.StatusOK, map[string]any{"count": len(res.Places), "total": len(cat.Places), "places": res.Places})
}

func (s *Server) handleExplorer(w http.ResponseWriter, r *http.Request) {
	cat := s.getCat()
	catFilter := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("category")))
	q := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
	limit := parseLimit(r, 100)
	var out []catalog.ExplorerEntry
	for _, ex := range cat.Explorer {
		if catFilter != "" && ex.Category != catFilter {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(ex.Name), q) && !strings.Contains(strings.ToLower(ex.Slug), q) {
			continue
		}
		out = append(out, ex)
		if len(out) >= limit {
			break
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"count": len(out), "total": len(cat.Explorer), "items": out})
}

func (s *Server) resolveTarget(r *http.Request) (jsav.Target, error) {
	f := r.URL.Query().Get("file")
	ze := r.URL.Query().Get("zip_entry")
	if f != "" {
		if s.cfg.DefaultSave.File != "" && !s.cfg.AllowAnyPath {
			cleanReq, err1 := filepath.Abs(f)
			cleanDef, err2 := filepath.Abs(s.cfg.DefaultSave.File)
			if err1 != nil || err2 != nil || !strings.EqualFold(cleanReq, cleanDef) {
				return jsav.Target{}, fmt.Errorf("file override blocked while --save is locked (pass --allow-any-path to permit arbitrary paths)")
			}
		}
		return jsav.Target{File: f, ZipEntry: ze}, nil
	}
	if s.cfg.DefaultSave.File != "" {
		return s.cfg.DefaultSave, nil
	}
	return jsav.Target{}, fmt.Errorf("no save loaded (start server with --save <path> or pass ?file=<path>)")
}

func (s *Server) handleSaveInspect(w http.ResponseWriter, r *http.Request) {
	t, err := s.resolveTarget(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	raw, err := jsav.ReadTarget(t)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	full := r.URL.Query().Get("full") == "1" || r.URL.Query().Get("full") == "true"
	rep, err := gta6.Inspect(raw, t.Display(), full)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	// Enrich vehicle names from synced community catalog!
	cat := s.getCat()
	for i := range rep.Inventory.Vehicles {
		if h, err := joaat.ParseHash(rep.Inventory.Vehicles[i].ModelHash); err == nil {
			if spec, ok := cat.VehicleName(h); ok && strings.HasPrefix(rep.Inventory.Vehicles[i].Name, "0x") {
				rep.Inventory.Vehicles[i].Name = spec.Name
			}
		}
	}
	writeJSON(w, http.StatusOK, rep)
}

func (s *Server) handleSaveDoctor(w http.ResponseWriter, r *http.Request) {
	t, err := s.resolveTarget(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	raw, err := jsav.ReadTarget(t)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	rep, err := gta6.RunDoctor(raw)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, rep)
}

func (s *Server) handleSaveBlocks(w http.ResponseWriter, r *http.Request) {
	t, err := s.resolveTarget(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	raw, err := jsav.ReadTarget(t)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	rep, err := jsav.InspectBytes(raw, t.Display(), r.URL.Query().Get("find"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	type enrichedBlock struct {
		jsav.BlockEntry
		SectionName string `json:"section_name,omitempty"`
	}
	cat := s.getCat()
	blocks := make([]enrichedBlock, len(rep.Blocks))
	for i, b := range rep.Blocks {
		blocks[i] = enrichedBlock{BlockEntry: b, SectionName: cat.SectionName(b.HashU32)}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"file":               rep.File,
		"version":            rep.Version,
		"size_bytes":         rep.SizeBytes,
		"code_block_count":   rep.CodeBlockCount,
		"script_block_count": rep.ScriptBlockCount,
		"blocks":             blocks,
	})
}

func (s *Server) handleSaveGarage(w http.ResponseWriter, r *http.Request) {
	t, err := s.resolveTarget(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	raw, err := jsav.ReadTarget(t)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	vehs, err := gta6.ListGarage(raw)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	type enrichedVeh struct {
		gta6.VehicleEntry
		Class       string `json:"class,omitempty"`
		ExplorerURL string `json:"explorer_url,omitempty"`
	}
	cat := s.getCat()
	out := make([]enrichedVeh, len(vehs))
	for i, v := range vehs {
		ev := enrichedVeh{VehicleEntry: v}
		if h, err := joaat.ParseHash(v.ModelHash); err == nil {
			if spec, ok := cat.VehicleName(h); ok {
				if strings.HasPrefix(ev.Name, "0x") && spec.Name != "" {
					ev.Name = spec.Name
				}
				ev.Class = spec.Class
				ev.ExplorerURL = spec.ExplorerURL
			}
		}
		out[i] = ev
	}
	writeJSON(w, http.StatusOK, map[string]any{"count": len(out), "vehicles": out})
}

func (s *Server) handleSaveRecipe(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "POST required")
		return
	}
	t, err := s.resolveTarget(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	var body struct {
		Recipe gta6.Recipe `json:"recipe"`
		Apply  bool        `json:"apply"`
	}
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, fmt.Sprintf("invalid JSON body: %v", err))
		return
	}
	s.saveMu.Lock()
	defer s.saveMu.Unlock()
	raw, err := jsav.ReadTarget(t)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	next, actions, err := gta6.ApplyRecipe(raw, &body.Recipe)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	resp := map[string]any{
		"file":     t.Display(),
		"actions":  actions,
		"old_size": len(raw),
		"new_size": len(next),
		"applied":  body.Apply,
	}
	if body.Apply {
		bak, err := jsav.WriteTarget(t, next)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		sum := sha256.Sum256(next)
		resp["backup_path"] = bak
		resp["sha256"] = hex.EncodeToString(sum[:])
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) finishSaveMutation(w http.ResponseWriter, t jsav.Target, oldRaw, newRaw []byte, actions []string, apply bool) {
	changed := !bytes.Equal(oldRaw, newRaw)
	if actions == nil {
		actions = []string{}
	}
	if !changed {
		if len(actions) == 0 {
			actions = []string{"no changes made to save"}
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"file":     t.Display(),
			"actions":  actions,
			"old_size": len(oldRaw),
			"new_size": len(newRaw),
			"applied":  false,
			"changed":  false,
		})
		return
	}
	resp := map[string]any{
		"file":     t.Display(),
		"actions":  actions,
		"old_size": len(oldRaw),
		"new_size": len(newRaw),
		"applied":  apply,
		"changed":  true,
	}
	if apply {
		bak, err := jsav.WriteTarget(t, newRaw)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		sum := sha256.Sum256(newRaw)
		resp["backup_path"] = bak
		resp["sha256"] = hex.EncodeToString(sum[:])
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) catalogFogInputs() []gta6.FogRegionInput {
	cat := s.getCat()
	out := make([]gta6.FogRegionInput, 0, len(cat.FogRegions))
	for _, r := range cat.FogRegions {
		if h, err := joaat.ParseHash(r.Hash); err == nil {
			out = append(out, gta6.FogRegionInput{Hash: h, Kind: r.Kind})
		}
	}
	return out
}

func (s *Server) catalogConsumables() []gta6.ConsumableItem {
	cat := s.getCat()
	if len(cat.Consumables) == 0 {
		return gta6.DefaultConsumables
	}
	out := make([]gta6.ConsumableItem, 0, len(cat.Consumables))
	for _, c := range cat.Consumables {
		if h, err := joaat.ParseHash(c.Hash); err == nil {
			out = append(out, gta6.ConsumableItem{Key: c.Key, Hash: h, MaxCap: int64(c.MaxCap)})
		}
	}
	return out
}

func (s *Server) handleSavePreset(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "POST required")
		return
	}
	t, err := s.resolveTarget(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	var body struct {
		Preset       string `json:"preset"`
		KeepAircraft bool   `json:"keep_aircraft"`
		ForceFrozen  bool   `json:"force_frozen"`
		Apply        bool   `json:"apply"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	s.saveMu.Lock()
	defer s.saveMu.Unlock()
	raw, err := jsav.ReadTarget(t)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	next, actions, err := gta6.ApplyPreset(raw, body.Preset, gta6.PresetOptions{
		FogRegions:   s.catalogFogInputs(),
		Consumables:  s.catalogConsumables(),
		KeepAircraft: body.KeepAircraft,
		ForceFrozen:  body.ForceFrozen,
	})
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	s.finishSaveMutation(w, t, raw, next, actions, body.Apply)
}

func (s *Server) handleSaveRevealMap(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "POST required")
		return
	}
	t, err := s.resolveTarget(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	var body struct {
		Apply bool `json:"apply"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	s.saveMu.Lock()
	defer s.saveMu.Unlock()
	raw, err := jsav.ReadTarget(t)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	next, actions, err := gta6.RevealAllFog(raw, s.catalogFogInputs())
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	s.finishSaveMutation(w, t, raw, next, actions, body.Apply)
}

func (s *Server) handleSaveConsumables(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "POST required")
		return
	}
	t, err := s.resolveTarget(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	var body struct {
		Apply bool `json:"apply"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	s.saveMu.Lock()
	defer s.saveMu.Unlock()
	raw, err := jsav.ReadTarget(t)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	next, actions, err := gta6.MaxConsumables(raw, s.catalogConsumables())
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	s.finishSaveMutation(w, t, raw, next, actions, body.Apply)
}

func (s *Server) handleSaveAddCar(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "POST required")
		return
	}
	t, err := s.resolveTarget(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	var body struct {
		Query             string `json:"query"`
		AllowAircraft     bool   `json:"allow_aircraft"`
		AllowExperimental bool   `json:"allow_experimental"`
		Apply             bool   `json:"apply"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	cat := s.getCat()
	qLow := strings.ToLower(strings.TrimSpace(body.Query))
	var chosen *catalog.VehicleBuildSpec
	for i := range cat.VehicleBuilds {
		b := &cat.VehicleBuilds[i]
		if strings.EqualFold(b.Label, qLow) || strings.EqualFold(b.ModelName, qLow) || strings.EqualFold(b.ModelHash, qLow) {
			chosen = b
			break
		}
	}
	if chosen == nil {
		for i := range cat.VehicleBuilds {
			b := &cat.VehicleBuilds[i]
			if strings.Contains(strings.ToLower(b.Label), qLow) || strings.Contains(strings.ToLower(b.ModelName), qLow) {
				chosen = b
				break
			}
		}
	}
	if chosen == nil {
		writeErr(w, http.StatusNotFound, fmt.Sprintf("no stock vehicle build matching %q", body.Query))
		return
	}
	s.saveMu.Lock()
	defer s.saveMu.Unlock()
	raw, err := jsav.ReadTarget(t)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	specH, _ := joaat.ParseHash(chosen.SpecHash)
	itemH, _ := joaat.ParseHash(chosen.ItemHash)
	var parts []uint32
	for _, ps := range chosen.Parts {
		if ph, pErr := joaat.ParseHash(ps); pErr == nil {
			parts = append(parts, ph)
		}
	}
	name := chosen.Label
	if name == "" {
		name = chosen.ModelName
	}
	next, msg, err := gta6.AddStockVehicle(raw, gta6.StockVehicleInput{
		ModelHash: chosen.ModelU32,
		ItemHash:  itemH,
		Name:      name,
		SpecHash:  specH,
		Parts:     parts,
		Aircraft:  chosen.Aircraft,
		PS5Sure:   chosen.PS5Sure,
	}, body.AllowAircraft, body.AllowExperimental)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	s.finishSaveMutation(w, t, raw, next, []string{msg}, body.Apply)
}
