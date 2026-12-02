package catalog

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSyncAndUnifiedIndex(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/sections.tsv", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("hash\tname\tconfidence\n3000010d\tChallenges\tconfirmed\nd3f59a5e\tInventory\tconfirmed\n"))
	})
	mux.HandleFunc("/vehicle_compendium.tsv", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("model\tgame_name\tcompendium_key\tpage\nrhino\tRhino Tank\t11111111\tMilitary\n"))
	})
	mux.HandleFunc("/cheats.csv", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("name,unlock_hash,tracker_hash,buttons\n\"$250,000\",7f287fc1,93c167e8,UP RIGHT DOWN LEFT\n"))
	})
	mux.HandleFunc("/vehicles_v3.json", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"vehicles":[{"model":"tempesta","name":"Tempesta","class":"Super","maker":"Pegassi"}]}`))
	})
	mux.HandleFunc("/weapons_v3.json", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"weapons":[{"id":"weapon_pistol","name":"Klose K17","category":"Pistol"}]}`))
	})
	mux.HandleFunc("/sitemap.xml", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`<?xml version="1.0"?><urlset><url><loc>https://six.mics.dev/vehicles/tempesta</loc></url></urlset>`))
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()

	sources := []SourceDef{
		{
			ID: "hashdb",
			Files: []SourceFile{
				{LocalPath: "hashdb/sections.tsv", URL: srv.URL + "/sections.tsv", Kind: "tsv"},
				{LocalPath: "hashdb/vehicle_compendium.tsv", URL: srv.URL + "/vehicle_compendium.tsv", Kind: "tsv"},
			},
		},
		{
			ID: "cheats61",
			Files: []SourceFile{
				{LocalPath: "cheats61/cheats.csv", URL: srv.URL + "/cheats.csv", Kind: "csv"},
			},
		},
		{
			ID: "xenoking",
			Files: []SourceFile{
				{LocalPath: "xenoking/vehicles_v3.json", URL: srv.URL + "/vehicles_v3.json", Kind: "json"},
				{LocalPath: "xenoking/weapons_v3.json", URL: srv.URL + "/weapons_v3.json", Kind: "json"},
			},
		},
		{
			ID: "sixmics",
			Files: []SourceFile{
				{LocalPath: "sixmics/sitemap.xml", URL: srv.URL + "/sitemap.xml", Kind: "xml"},
			},
		},
	}

	tmp := t.TempDir()
	man, err := Sync(tmp, sources, []string{"all"}, srv.Client())
	if err != nil || man.TotalOK != 6 || man.TotalErr != 0 {
		t.Fatalf("Sync failed: man=%+v err=%v", man, err)
	}

	cat, err := Load(tmp)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	st := cat.Stats()
	if st.Sections != 2 || st.Vehicles != 2 || st.Weapons != 1 || st.Cheats != 1 || st.ExplorerPages != 1 {
		t.Fatalf("unexpected stats: %+v", st)
	}
	if cat.SectionName(0x3000010d) != "Challenges" {
		t.Fatalf("expected section Challenges, got %q", cat.SectionName(0x3000010d))
	}
	res := cat.Search("vehicles", "Tempesta", 10)
	if len(res.Vehicles) != 1 || res.Vehicles[0].ExplorerURL != "https://six.mics.dev/vehicles/tempesta" {
		t.Fatalf("expected cross-linked six.mics.dev URL, got %+v", res.Vehicles)
	}
}
