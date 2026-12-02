package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"gta6-save-cli/internal/catalog"
)

func TestAPIValidationAndEndpoints(t *testing.T) {
	if err := ValidateListenAddr("127.0.0.1:7286", false); err != nil {
		t.Fatalf("expected loopback allowed: %v", err)
	}
	if err := ValidateListenAddr("0.0.0.0:7286", false); err == nil {
		t.Fatal("expected non-loopback rejected without --allow-lan")
	}

	// Mock upstream source server
	upMux := http.NewServeMux()
	upMux.HandleFunc("/sections.tsv", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("hash\tname\n3000010d\tChallenges\n"))
	})
	upMux.HandleFunc("/cheats.csv", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("name,unlock_hash,tracker_hash,buttons\nParachute,469e81ec,e29bc6d2,RIGHT UP LEFT UP\n"))
	})
	upSrv := httptest.NewServer(upMux)
	defer upSrv.Close()

	sources := []catalog.SourceDef{
		{ID: "hashdb", Files: []catalog.SourceFile{{LocalPath: "hashdb/sections.tsv", URL: upSrv.URL + "/sections.tsv", Kind: "tsv"}}},
		{ID: "cheats61", Files: []catalog.SourceFile{{LocalPath: "cheats61/cheats.csv", URL: upSrv.URL + "/cheats.csv", Kind: "csv"}}},
	}

	srv, err := NewServer(Config{
		CacheDir:   t.TempDir(),
		Sources:    sources,
		HTTPClient: upSrv.Client(),
	})
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	// POST /api/v1/sync
	resp, err := http.Post(ts.URL+"/api/v1/sync", "application/json", bytes.NewBufferString(`{"sources":["all"]}`))
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("sync failed: resp=%v err=%v", resp, err)
	}
	resp.Body.Close()

	// GET /api/v1/hash/0x3000010d
	resp, err = http.Get(ts.URL + "/api/v1/hash/0x3000010d")
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("hash lookup failed: err=%v", err)
	}
	var hashBody map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&hashBody)
	resp.Body.Close()
	if len(hashBody["matches"].([]any)) != 1 {
		t.Fatalf("expected 1 hash match, got %+v", hashBody)
	}

	// GET /api/v1/cheats
	resp, err = http.Get(ts.URL + "/api/v1/cheats")
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("cheats endpoint failed: err=%v", err)
	}
	var chBody map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&chBody)
	resp.Body.Close()
	if chBody["count"].(float64) != 1 {
		t.Fatalf("expected 1 cheat, got %+v", chBody)
	}
}
