package jsav

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func makeTestJSAV() []byte {
	var body bytes.Buffer
	body.WriteString("{\"CodeSaveBlocks\":[\r\n")
	b0Off := uint32(64 + body.Len())
	b0 := `{"$0x7a47cb05":{"$0x029bbf82":{"$0x2e4a1cda":15,"keep":true}}}`
	body.WriteString(b0)
	body.WriteString("],\r\n\"ScriptSaveBlocks\":[\r\n")
	b1Off := uint32(64 + body.Len())
	b1 := `{"$0x24d043f2":{"$0x1ed95b5e":{"cash":500}}}`
	body.WriteString(b1)
	body.WriteString("]\r\n}")

	total := 64 + body.Len()
	if rem := total % 16; rem != 0 {
		total += 16 - rem
	}
	raw := make([]byte, total)
	copy(raw[0:4], "JSAV")
	binary.LittleEndian.PutUint32(raw[4:8], 3)
	binary.LittleEndian.PutUint32(raw[8:12], 1)
	binary.LittleEndian.PutUint32(raw[12:16], 1)
	binary.LittleEndian.PutUint32(raw[16:20], 0x029bbf82)
	binary.LittleEndian.PutUint32(raw[20:24], 1)
	binary.LittleEndian.PutUint32(raw[28:32], b0Off)
	binary.LittleEndian.PutUint32(raw[32:36], uint32(len(b0)))
	binary.LittleEndian.PutUint32(raw[36:40], 0x1ed95b5e)
	binary.LittleEndian.PutUint32(raw[40:44], 1)
	binary.LittleEndian.PutUint32(raw[48:52], b1Off)
	binary.LittleEndian.PutUint32(raw[52:56], uint32(len(b1)))
	copy(raw[64:], body.Bytes())
	return raw
}

func TestJSAVEditAndUndoAndZip(t *testing.T) {
	tmp := t.TempDir()
	raw := makeTestJSAV()
	p := filepath.Join(tmp, "SARC0000")
	if err := os.WriteFile(p, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	target := Target{File: p}

	// Read shorthand path
	got, err := GetBlock(target, "0x029bbf82", "$0x2e4a1cda")
	if err != nil || got != "15" {
		t.Fatalf("GetBlock got %q err=%v", got, err)
	}

	// Dry-run leaves file untouched
	res, err := EditBlock(target, "0x029bbf82", "$0x2e4a1cda", "999999", false, false)
	if err != nil || res.Applied || res.SizeDelta != 4 {
		t.Fatalf("dry-run failed: res=%+v err=%v", res, err)
	}
	afterDry, _ := os.ReadFile(p)
	if !bytes.Equal(afterDry, raw) {
		t.Fatal("dry-run mutated file")
	}

	// Apply shifts downstream block & creates .orig.bak + .bak
	res, err = EditBlock(target, "0x029bbf82", "$0x2e4a1cda", "999999", false, true)
	if err != nil || !res.Applied || res.BackupPath == "" {
		t.Fatalf("apply failed: res=%+v err=%v", res, err)
	}
	got2, err := GetBlock(target, "0x1ed95b5e", "cash")
	if err != nil || got2 != "500" {
		t.Fatalf("shifted block read failed: got=%q err=%v", got2, err)
	}

	// Undo restores original
	baks, err := ListBackups(p)
	if err != nil || len(baks) < 2 {
		t.Fatalf("expected .orig.bak + .bak, got %+v", baks)
	}
	if _, _, err := RestoreBackup(p, true, true); err != nil {
		t.Fatalf("RestoreBackup failed: %v", err)
	}
	restored, _ := os.ReadFile(p)
	if !bytes.Equal(restored, raw) {
		t.Fatal("undo did not restore bit-exact original")
	}

	// ZIP direct round-trip
	zp := filepath.Join(tmp, "save.zip")
	var zbuf bytes.Buffer
	zw := zip.NewWriter(&zbuf)
	w, _ := zw.Create("slot0/SARC0000")
	_, _ = w.Write(raw)
	_ = zw.Close()
	if err := os.WriteFile(zp, zbuf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	zt := Target{File: zp, ZipEntry: "slot0/SARC0000"}
	if _, err := EditBlock(zt, "0x1ed95b5e", "cash", "7777", false, true); err != nil {
		t.Fatalf("zip edit failed: %v", err)
	}
	gotZ, err := GetBlock(zt, "0x1ed95b5e", "cash")
	if err != nil || gotZ != "7777" {
		t.Fatalf("zip read after edit got %q err=%v", gotZ, err)
	}
}
