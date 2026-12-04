package api

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"gta6-save-cli/internal/catalog"
	"gta6-save-cli/internal/jsav"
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
	// 1 CSV cheat (Parachute) + 62nd cheat (Super Jump, G23) = 2
	if chBody["count"].(float64) != 2 {
		t.Fatalf("expected 2 cheats (Parachute + Super Jump), got %+v", chBody)
	}
}

func makeMinimalAPISave(t *testing.T) []byte {
	t.Helper()
	body := `{"$0x7a47cb05":{"$0x029bbf82":{"$0x00000001":0,"$0x00000002":0,"$0x00000003":0,"$0x00000004":0,"$0x00000005":0,"$0x00000006":0,"$0x00000007":0,"$0x00000008":0,"$0x00000009":0,"$0x0000000a":0,"$0x0000000b":0,"$0x0000000c":0}}}`
	tableEnd := 16 + 20
	padHdr := (16 - (tableEnd % 16)) % 16
	jsonStart := tableEnd + padHdr
	var jb bytes.Buffer
	jb.WriteString("{\"CodeSaveBlocks\":[\r\n")
	off := uint32(jsonStart + jb.Len())
	jb.WriteString(body)
	jb.WriteString("\r\n],\r\n\"ScriptSaveBlocks\":[\r\n]\r\n}")
	var out bytes.Buffer
	out.WriteString("JSAV")
	_ = binary.Write(&out, binary.LittleEndian, uint32(3))
	_ = binary.Write(&out, binary.LittleEndian, uint32(1))
	_ = binary.Write(&out, binary.LittleEndian, uint32(0))
	_ = binary.Write(&out, binary.LittleEndian, uint32(0x029bbf82))
	_ = binary.Write(&out, binary.LittleEndian, uint32(1))
	_ = binary.Write(&out, binary.LittleEndian, uint32(0))
	_ = binary.Write(&out, binary.LittleEndian, off)
	_ = binary.Write(&out, binary.LittleEndian, uint32(len(body)))
	out.Write(make([]byte, padHdr))
	out.Write(jb.Bytes())
	out.WriteByte(0)
	if rem := out.Len() % 16; rem != 0 {
		out.Write(make([]byte, 16-rem))
	}
	return out.Bytes()
}

func TestAPISecurityAndConcurrentMutations(t *testing.T) {
	tmp := t.TempDir()
	savePath := filepath.Join(tmp, "SARC0000")
	if err := os.WriteFile(savePath, makeMinimalAPISave(t), 0o600); err != nil {
		t.Fatal(err)
	}

	srv, err := NewServer(Config{
		CacheDir:    t.TempDir(),
		DefaultSave: jsav.Target{File: savePath},
		AuthToken:   "secret-test-token",
	})
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	// 1. Cross-origin browser request from evil.example must be rejected with 403!
	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/save/recipe", bytes.NewBufferString(`{}`))
	req.Header.Set("Origin", "https://evil.example")
	req.Header.Set("Authorization", "Bearer secret-test-token")
	resp, err := http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for cross-origin request, got status=%v err=%v", resp.StatusCode, err)
	}
	resp.Body.Close()

	// 1b. G20: DNS rebinding defense — non-loopback Host header must be refused on BOTH GET and POST!
	req, _ = http.NewRequest(http.MethodGet, ts.URL+"/api/v1/save/inspect", nil)
	req.Host = "evil-rebind.example:7286"
	resp, err = http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != http.StatusForbidden {
		t.Fatalf("G20 regression: expected 403 for non-loopback Host header on GET, got status=%v err=%v", resp.StatusCode, err)
	}
	resp.Body.Close()

	// 2. POST without auth token must be rejected with 401!
	req, _ = http.NewRequest(http.MethodPost, ts.URL+"/api/v1/save/recipe", bytes.NewBufferString(`{}`))
	resp, err = http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got status=%v err=%v", resp.StatusCode, err)
	}
	resp.Body.Close()

	// 3. ?file= override to another path must be blocked while DefaultSave is locked!
	resp, err = http.Get(ts.URL + "/api/v1/save/blocks?file=" + filepath.Join(tmp, "other_file"))
	if err != nil || resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 when overriding locked DefaultSave, got status=%v err=%v", resp.StatusCode, err)
	}
	resp.Body.Close()

	// 4. 12 concurrent POST mutations to distinct keys must ALL persist (zero lost updates)!
	var wg sync.WaitGroup
	errs := make(chan error, 12)
	for i := 1; i <= 12; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			payload := fmt.Sprintf(`{"apply":true,"recipe":{"raw_edits":[{"block":"0x029bbf82","path":"$0x%08x","value":"%d"}]}}`, n, n*10)
			r, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/save/recipe", bytes.NewBufferString(payload))
			r.Header.Set("Content-Type", "application/json")
			r.Header.Set("X-GTA6Lab-Token", "secret-test-token")
			res, err := http.DefaultClient.Do(r)
			if err != nil {
				errs <- err
				return
			}
			defer res.Body.Close()
			if res.StatusCode != http.StatusOK {
				errs <- fmt.Errorf("req %d got status %d", n, res.StatusCode)
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("concurrent POST failed: %v", err)
	}

	// Verify ALL 12 fields were written and none were clobbered by races!
	for i := 1; i <= 12; i++ {
		got, err := jsav.GetBlock(jsav.Target{File: savePath}, "0x029bbf82", fmt.Sprintf("$0x%08x", i))
		want := fmt.Sprintf("%d", i*10)
		if err != nil || got != want {
			t.Fatalf("lost update on key 0x%08x: got=%q want=%q err=%v", i, got, want, err)
		}
	}
}
