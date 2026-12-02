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
