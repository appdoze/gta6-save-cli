package joaat

import (
	"os"
	"path/filepath"
	"testing"
)

func TestHash(t *testing.T) {
	// Known Rockstar JOAAT test vectors
	if got := Hash("total_progress"); got != 0x9e524a5e {
		t.Fatalf("Hash(total_progress) = 0x%08x, want 0x9e524a5e", got)
	}
	if Hash("TOTAL_PROGRESS") != Hash("total_progress") {
		t.Fatal("JOAAT hash must be case-insensitive")
	}
	if got := HashExact("savedChallengeSets"); got != 0x0d01aa6b {
		t.Fatalf("HashExact(savedChallengeSets) = 0x%08x, want 0x0d01aa6b", got)
	}
	if cnt := BuiltinNamedItemCount(); cnt < 14561 {
		t.Fatalf("expected >=14561 built-in named hashes, got %d", cnt)
	}
	if ent, ok := LookupBuiltinItem(0xb0117842); !ok || ent.Name != "slotid_ammo" || ent.Source != "gta6-hash-database slots (MIT)" {
		t.Fatalf("expected MIT gta6-hash-database slots entry 0xb0117842=slotid_ammo, got (%+v, %v)", ent, ok)
	}
	if ent, ok := LookupBuiltinItem(0x9eee75df); !ok || ent.Name != "accuracy" || ent.Source != "gta6-hash-database stat_bases (MIT)" {
		t.Fatalf("expected MIT gta6-hash-database stat_bases entry 0x9eee75df=accuracy, got (%+v, %v)", ent, ok)
	}
	if ent, ok := LookupBuiltinItem(0x000345c0); !ok || ent.Name != "Gait_Run" || ent.Meaning != "" || ent.Source != "tarekmania/gta6-namehash (MIT)" {
		t.Fatalf("expected MIT tarekmania/gta6-namehash confirmed entry 0x000345c0=Gait_Run in Source (not Meaning), got (%+v, %v)", ent, ok)
	}
	// Verify newly merged save-hash names (both lowercase and case-sensitive NULL) and Q5 Source column
	for hashVal, wantName := range map[uint32]string{
		0xb09393b7: "flowchapter1complete",
		0xeddb44f0: "tv/news_nar_wzl_rob_bank",
		0xde5b4ebf: "ant_chase_autolaunch",
		0x99a4bb09: "policestation",
		0x209f39e2: "NULL",
	} {
		ent, ok := LookupBuiltinItem(hashVal)
		if !ok || ent.Name != wantName {
			t.Fatalf("expected builtin 0x%08x=%q, got (%+v, %v)", hashVal, wantName, ent, ok)
		}
		if ent.Meaning != "" || ent.Source != "rpf9/save-hash harvest" {
			t.Fatalf("Q5 regression: 0x%08x (%q) must store provenance in Source, not Meaning: %+v", hashVal, ent.Name, ent)
		}
		if Hash(ent.Name) != hashVal && HashExact(ent.Name) != hashVal {
			t.Fatalf("builtin 0x%08x (%q) failed JOAAT self-verification", hashVal, ent.Name)
		}
	}
	if got, err := ParseHash("$0xd3526971"); err != nil || got != 0xd3526971 {
		t.Fatalf("ParseHash($0xd3526971) = 0x%08x, err=%v", got, err)
	}
	if got, err := ParseHash("-749573775"); err != nil || got != 0xd3526971 {
		t.Fatalf("ParseHash(-749573775) = 0x%08x, err=%v", got, err)
	}
}

func TestLookupTSV(t *testing.T) {
	tmp := t.TempDir()
	db := filepath.Join(tmp, "hashes.tsv")
	content := "hash\tname\tcategory\n0xd3526971\ttotal_progress\tstat\n0x5082e933\trhino\tvehicle\n"
	if err := os.WriteFile(db, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	h := uint32(0x5082e933)
	hits, err := LookupTSV(db, &h, "", 10)
	if err != nil || len(hits) != 1 || hits[0].Name != "rhino" {
		t.Fatalf("hash lookup failed: hits=%+v err=%v", hits, err)
	}
	hits, err = LookupTSV(db, nil, "progress", 10)
	if err != nil || len(hits) != 1 || hits[0].Hash != "0xd3526971" {
		t.Fatalf("name lookup failed: hits=%+v err=%v", hits, err)
	}
}
