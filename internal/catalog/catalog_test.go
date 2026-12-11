package catalog

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestRemovedAndUnknownSources checks that the taken-down Neon Tide source is gone from the defaults and
// that asking for it, or for an unknown ID, fails with a clear error before any download starts.
func TestRemovedAndUnknownSources(t *testing.T) {
	for _, s := range DefaultSources() {
		if strings.EqualFold(s.ID, "neontide") {
			t.Fatalf("neontide is still a default source")
		}
		for _, f := range s.Files {
			if u := strings.ToLower(f.URL); strings.Contains(u, "neontidevi") || strings.Contains(u, "neon-tide") {
				t.Fatalf("dead Neon Tide URL still synced: %s", f.URL)
			}
		}
	}
	tmp := t.TempDir()
	if _, err := Sync(tmp, DefaultSources(), []string{"neontide"}, nil); err == nil || !strings.Contains(err.Error(), "no longer available") {
		t.Fatalf("expected a 'no longer available' error for neontide, got %v", err)
	}
	if _, err := Sync(tmp, DefaultSources(), []string{"hashdb,typo"}, nil); err == nil || !strings.Contains(err.Error(), `unknown catalog source "typo"`) {
		t.Fatalf("expected an unknown-source error, got %v", err)
	}
}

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
	mux.HandleFunc("/star_names.json", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"0x000b31de":"clothingstorerobberylocations"}`))
	})
	mux.HandleFunc("/star_cars.json", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"0x9d45fc69":["montagnepolice","Vapid Montagne Police","Vapid","Emergency","g"]}`))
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
		{
			ID: "starocean101",
			Files: []SourceFile{
				{LocalPath: "starocean101/names.json", URL: srv.URL + "/star_names.json", Kind: "json"},
				{LocalPath: "starocean101/cars.json", URL: srv.URL + "/star_cars.json", Kind: "json"},
			},
		},
	}

	tmp := t.TempDir()
	man, err := Sync(tmp, sources, []string{"all"}, srv.Client())
	if err != nil || man.TotalOK != 8 || man.TotalErr != 0 {
		t.Fatalf("Sync failed: man=%+v err=%v", man, err)
	}

	cat, err := Load(tmp)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	st := cat.Stats()
	// G23: cheats includes the 62nd cheat (Super Jump 0x5469bc9c) -> 1 CSV cheat + 1 Super Jump = 2; starocean101 adds 1 vehicle -> 3
	if st.Sections != 2 || st.Vehicles != 3 || st.Weapons != 1 || st.Cheats != 2 || st.ExplorerPages != 1 {
		t.Fatalf("unexpected stats: %+v", st)
	}
	if hits := cat.LookupHash(0x000b31de); len(hits) == 0 || hits[0].Name != "clothingstorerobberylocations" {
		t.Fatalf("G23 regression: starocean101/names.json was not loaded: %+v", hits)
	}
	if hits := cat.LookupHash(0x5469bc9c); len(hits) == 0 || hits[0].Name != "Super Jump" {
		t.Fatalf("G23 regression: 62nd cheat Super Jump missing from catalog: %+v", hits)
	}
	if cat.SectionName(0x3000010d) != "Challenges" {
		t.Fatalf("expected section Challenges, got %q", cat.SectionName(0x3000010d))
	}
	res := cat.Search("vehicles", "Tempesta", 10)
	if len(res.Vehicles) != 1 || res.Vehicles[0].ExplorerURL != "https://six.mics.dev/vehicles/tempesta" {
		t.Fatalf("expected cross-linked six.mics.dev URL, got %+v", res.Vehicles)
	}
}

func TestHeavyParsersAndCommunityShard(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/gamemap.json", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"cats":[{"i":0,"id":"named","label":"Named places"}],"labels":[{"h":"f060edf5","n":"Leonida","key":"region_leonida_name","type":"state","x":-3157.8,"y":1850.7,"z":100.0}],"pois":[[0,-2246.2,-5274.1,"The Rusty Anchor"]]}`))
	})
	mux.HandleFunc("/garments_catalog.json", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"inventory_slots":[{"hash":"0x01add2ee","name":"slotid_wardrobe_wristwear_left"}],"items":[{"hash":"0xe3c07ceb","name":"outfit_robes_001","inventory_slot":"slotid_wardrobe_tops"},{"hash":"0x11223344","name":"hair_style_01","inventory_slot":"slotid_hair"}]}`))
	})
	mux.HandleFunc("/consumables.py", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("CONSUMABLES = (('adrenaline', 'consumable_pocket_bullshark_001', 3), ('cigarettes', 'consumable_pocket_cigarettes_001', 40))\nORDER = []\n"))
	})
	mux.HandleFunc("/trophydata.py", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("TROPHIES = (\n" +
			"    _n('vice_got_a_price', 'Vice Got a Price!', PLATINUM, 'Earn every other trophy.', 'platinum'),\n" +
			"    _n('family_matters', 'Family Matters', BRONZE, \"Finish the mission Child's Play.\", 'story', hidden=True),\n" +
			"    _s('cunning_stunts', 'Cunning Stunts', SILVER, 'Complete 250 unique stunts.', ('stunts', 250)),\n" +
			"    _s('dont_touch_my_deck', \"Don't Touch My Deck\", BRONZE, 'Finish three full card collections.', ('line', 'cardsets', 3, 'count')),\n" +
			")\n"))
	})
	mux.HandleFunc("/fogdata.py", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("NAMED = ('region_vice_beach', 'region_kalaga')\nCELLS = (3191252, 8927397)\n"))
	})
	mux.HandleFunc("/builds.rs", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("// carbonrs: Carbon RS\nBuild { model: 0x00abb0c0, spec: 0xc71540cc, config: 0x0990f6ab, item: 0xa0abd19c, air: false, sure: true, preset: 0, donor: false, parts: &[0x347f22b5, 0x2def39fa] },\n"))
	})
	mux.HandleFunc("/hashes_a.tsv", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("hash\tname\naabbccdd\tsecret_community_asset\n"))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	sources := []SourceDef{
		{ID: "xenoking", Files: []SourceFile{
			{LocalPath: "xenoking/gamemap.json", URL: srv.URL + "/gamemap.json", Kind: "json"},
			{LocalPath: "xenoking/garments_catalog.json", URL: srv.URL + "/garments_catalog.json", Kind: "json"},
		}},
		{ID: "savegarage", Files: []SourceFile{
			{LocalPath: "savegarage/consumables.py", URL: srv.URL + "/consumables.py", Kind: "py"},
			{LocalPath: "savegarage/trophydata.py", URL: srv.URL + "/trophydata.py", Kind: "py"},
			{LocalPath: "savegarage/fogdata.py", URL: srv.URL + "/fogdata.py", Kind: "py"},
		}},
		{ID: "neontide", Files: []SourceFile{
			{LocalPath: "neontide/builds.rs", URL: srv.URL + "/builds.rs", Kind: "rs"},
		}},
		{ID: "community", Files: []SourceFile{
			{LocalPath: "community/hashes_a.tsv", URL: srv.URL + "/hashes_a.tsv", Kind: "tsv"},
		}},
	}

	tmp := t.TempDir()
	man, err := Sync(tmp, sources, []string{"full"}, srv.Client())
	if err != nil || man.TotalOK != 7 || man.TotalErr != 0 {
		t.Fatalf("full sync failed: man=%+v err=%v", man, err)
	}
	cat, err := Load(tmp)
	if err != nil {
		t.Fatal(err)
	}
	st := cat.Stats()
	if st.Places != 2 || st.Garments != 2 || st.Consumables != 2 || st.Trophies != 4 || st.FogRegions != 4 || st.VehicleBuilds != 1 || st.CommunityShards != 1 {
		t.Fatalf("unexpected stats: %+v", st)
	}
	if !cat.Garments[1].ShopRisk || cat.Garments[0].ShopRisk {
		t.Fatalf("expected hair flagged ShopRisk=true and tops false: %+v", cat.Garments)
	}
	if hits := cat.LookupHash(0xaabbccdd); len(hits) != 1 || hits[0].Name != "secret_community_asset" {
		t.Fatalf("expected community shard fallback hit, got %+v", hits)
	}
}
