package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gta6-save-cli/internal/jsav"
)

func runCLI(args ...string) (int, string, string) {
	var out, errBuf bytes.Buffer
	code := run(args, &out, &errBuf)
	return code, out.String(), errBuf.String()
}

func makeCLISave() []byte {
	type blk struct {
		h uint32
		s string
	}
	blks := []blk{
		{0x765fb4e3, `{"$0x7a47cb05":{"$0x765fb4e3":{"$0x9ebbbabf":2019,"$0xbb64a995":8,"$0xdbcb068b":7,"$0xc8893d05":12,"$0xfb8c5018":18,"$0xae65d6cb":7}}}`},
		{0xe528fe31, `{"$0x7a47cb05":{"$0xe528fe31":{"$0x4e97df33":3495461279,"$0x0c928991":{"$x":-100.000000,"$y":200.000000,"$z":5.000000},"$0x0834e1d0":80.000000,"$0x4802abf7":100.000000}}}`},
		{0x22a87829, `{"$0x7a47cb05":{"$0x22a87829":{"$0xab1347a3":50,"$0x650b110b":1,"$0x5a51aa09":false}}}`},
		{0x0635cbd9, `{"$0x7a47cb05":{"$0x0635cbd9":{"$0x50983a95":{"$content":"int_array","$data":[3545393521]},"$0x592f1d24":{"$content":"int_array","$data":[0,2926484514]},"$0x0d49085d":{"$0x92f37a48":{"$content":"int_array","$data":[0,0]},"$0x4d20ff5b":{"$content":"int_array","$data":[0,1]},"$0x450ce2f0":{"$content":"float_array","$data":[50.000000,75.000000]}}}}}`},
		{0xd3f59a5e, `{"$0x7a47cb05":{"$0xd3f59a5e":{"$0x789bdd41":[{"$0xd558e4da":{"$content":"int64_array","$data":[1]},"$0xabb1e011":{"$content":"int_array","$data":[1,17,2,3]},"$0xfc8f2620":{"$0xb4bfeab1":{"$content":"int64_array","$data":[1,2]},"$0xc5730137":{"$content":"int_array","$data":[0,0]},"$0xbe8e255c":{"$content":"int_array","$data":[2084597891,2084597891]},"$0x12ae4287":{"$content":"int_array","$data":[4163145158,867169743]},"$0xe3fead7a":{"$content":"int64_array","$data":[100,1000]},"$0x63b44f39":[false,false]},"$0x6ebbccb1":{"$0xb4bfeab1":{"$content":"int64_array","$data":[10]},"$0xc5730137":{"$content":"int_array","$data":[0]},"$0xbe8e255c":{"$content":"int_array","$data":[1350756659]},"$0x12ae4287":{"$content":"int_array","$data":[1]}},"$0xc500ddf4":{"$0xb4bfeab1":{"$content":"int64_array","$data":[1]}}}]}}}`},
	}
	tableEnd := 16 + len(blks)*20
	padHdr := (16 - (tableEnd % 16)) % 16
	jStart := tableEnd + padHdr
	var jb bytes.Buffer
	jb.WriteString("{\"CodeSaveBlocks\":[\r\n")
	offs := make([]uint32, len(blks))
	lens := make([]uint32, len(blks))
	for i, b := range blks {
		if i > 0 {
			jb.WriteString(",\r\n")
		}
		offs[i] = uint32(jStart + jb.Len())
		lens[i] = uint32(len(b.s))
		jb.WriteString(b.s)
	}
	jb.WriteString("\r\n],\r\n\"ScriptSaveBlocks\":[\r\n]\r\n}")
	bodyEnd := jStart + jb.Len()
	pad := 2 + ((16 - ((bodyEnd + 2) % 16)) % 16)
	raw := make([]byte, bodyEnd+pad)
	copy(raw[0:4], "JSAV")
	binary.LittleEndian.PutUint32(raw[4:8], 3)
	binary.LittleEndian.PutUint32(raw[8:12], uint32(len(blks)))
	for i, b := range blks {
		base := 16 + i*20
		binary.LittleEndian.PutUint32(raw[base:base+4], b.h)
		binary.LittleEndian.PutUint32(raw[base+4:base+8], 1)
		binary.LittleEndian.PutUint32(raw[base+12:base+16], offs[i])
		binary.LittleEndian.PutUint32(raw[base+16:base+20], lens[i])
	}
	copy(raw[jStart:], jb.Bytes())
	return raw
}

func TestCLISmokeAllPhases(t *testing.T) {
	tmp := t.TempDir()
	save := filepath.Join(tmp, "SARC0000")
	if err := os.WriteFile(save, makeCLISave(), 0o600); err != nil {
		t.Fatal(err)
	}

	if code, out, errStr := runCLI("version"); code != 0 || !strings.Contains(out, "gta6lab") {
		t.Fatalf("version failed: %d %s %s", code, out, errStr)
	}
	if code, out, errStr := runCLI("hash", "--joaat", "total_progress"); code != 0 || !strings.Contains(out, "0x9e524a5e") {
		t.Fatalf("hash failed: %d %s %s", code, out, errStr)
	}
	if code, out, errStr := runCLI("inspect", "--file", save, "--full"); code != 0 || !strings.Contains(out, "Rhino Tank") {
		t.Fatalf("inspect failed: %d %s %s", code, out, errStr)
	}
	if code, out, errStr := runCLI("money", "--file", save, "--lucia-cash", "15000", "--apply"); code != 0 || !strings.Contains(out, `"applied": true`) {
		t.Fatalf("money apply failed: %d %s %s", code, out, errStr)
	}
	if code, out, errStr := runCLI("player", "--file", save, "--active", "jason", "--relationship", "100", "--apply"); code != 0 || !strings.Contains(out, `"applied": true`) {
		t.Fatalf("player apply failed: %d %s %s", code, out, errStr)
	}
	if code, out, errStr := runCLI("world", "--file", save, "--time", "06:30:00", "--teleport", "vice-beach", "--apply"); code != 0 || !strings.Contains(out, `"applied": true`) {
		t.Fatalf("world apply failed: %d %s %s", code, out, errStr)
	}
	if code, out, errStr := runCLI("complete", "--file", save, "--overall", "100", "--story", "100", "--apply"); code != 0 || !strings.Contains(out, `"applied": true`) {
		t.Fatalf("complete apply failed: %d %s %s", code, out, errStr)
	}
	if code, out, errStr := runCLI("undo", "--file", save, "--orig", "--apply"); code != 0 || !strings.Contains(out, `"restore_orig": true`) {
		t.Fatalf("undo --orig failed: %d %s %s", code, out, errStr)
	}
}

// TestG13_BadValuesAndNoOpNeverReportAppliedOrBackup verifies Bug G13.
func TestG13_BadValuesAndNoOpNeverReportAppliedOrBackup(t *testing.T) {
	savePath := filepath.Join(t.TempDir(), "SARC0000")
	if err := os.WriteFile(savePath, makeCLISave(), 0o600); err != nil {
		t.Fatal(err)
	}

	// 1. Bad values must fail with non-zero exit code!
	badInvocations := [][]string{
		{"money", "--file", savePath, "--bank", "-5", "--apply"},
		{"player", "--file", savePath, "--health", "NaN", "--apply"},
		{"player", "--file", savePath, "--armour", "NaN", "--apply"},
		{"complete", "--file", savePath, "--overall", "NaN", "--apply"},
	}
	for _, args := range badInvocations {
		if code, out, _ := runCLI(args...); code == 0 {
			t.Fatalf("G13 regression: expected %v to fail, got exit 0 (stdout=%s)", args, out)
		}
	}

	// 2. No-op mutations (--house-stash, --rainy-day, --clear-cheat-flag missing in save, and W3 doctor --repair all --apply)
	// MUST report applied=false & create NO backup!
	noopInvocations := [][]string{
		{"money", "--file", savePath, "--house-stash", "5000", "--apply"},
		{"money", "--file", savePath, "--rainy-day", "10000", "--apply"},
		{"money", "--file", savePath, "--clear-cheat-flag", "--apply"},
		{"doctor", "--file", savePath, "--repair", "all", "--apply"},
	}
	for _, args := range noopInvocations {
		code, out, errStr := runCLI(args...)
		if code != 0 {
			t.Fatalf("unexpected error for %v: %s", args, errStr)
		}
		var rep applyReport
		if err := json.Unmarshal([]byte(out), &rep); err != nil {
			t.Fatalf("decode report for %v: %v (raw=%s)", args, err, out)
		}
		if rep.Applied || rep.BackupPath != "" {
			t.Fatalf("G13 regression: no-op %v reported applied=%v backup=%q", args, rep.Applied, rep.BackupPath)
		}
	}
	entries, _ := os.ReadDir(filepath.Dir(savePath))
	if len(entries) != 1 {
		t.Fatalf("G13 regression: no-op runs created unexpected backup files: %d entries", len(entries))
	}
}

// TestCatalogSyncRemovedSource checks that catalog-sync refuses the taken-down neontide source with exit 1.
func TestCatalogSyncRemovedSource(t *testing.T) {
	code, _, errStr := runCLI("catalog-sync", "--cache", t.TempDir(), "--sources", "neontide")
	if code != 1 || !strings.Contains(errStr, "no longer available") {
		t.Fatalf("expected exit 1 and a 'no longer available' error, got code=%d err=%q", code, errStr)
	}
}

// TestG22_VersionAndHelpUpToDate verifies Bug G22 and v2.0.0 flags.
func TestG22_VersionAndHelpUpToDate(t *testing.T) {
	code, out, errStr := runCLI("--version")
	if code != 0 || !strings.Contains(out, "2.0.0") {
		t.Fatalf("G22 regression: expected version 2.0.0, got code=%d out=%q err=%q", code, out, errStr)
	}
	code, help, errStr := runCLI("--help")
	if code != 0 {
		t.Fatalf("--help failed: %s", errStr)
	}
	for _, fl := range []string{
		"--house-stash", "--rainy-day", "--clear-cheat-flag", "--unlock-phone-apps",
		"--criminal-profile", "--lucia-profile", "--jason-profile",
		"--special-meter", "--skills", "--strength", "--cardio", "--focus", "--levels-max",
		"--allow-before-ending", "--reset-vest", "--strip-outfit-hiders", "--unlock-state15",
		"--list-outfits", "--add-outfit", "--clear-outfit",
		"--list-standout-weapons", "--add-standout-weapon", "--list-teleports",
		"--make-spendable", "--unlock-tracker-removal", "--strip-trackers",
		"--add-big", "--list-stolen", "--keep-stolen", "--police", "--police-marking", "--list-police", "--fix-standout-serials",
		"--upgrade-idx", "--upgrades", "--list-properties", "--list-plate-designs", "--plate-design", "--give-property",
		"--real-stunts", "--real-robberies", "--real-races", "--real-races-full", "--real-collectibles", "--real-drones", "--real-hoops", "--real-all",
		"--real-extras", "--unlock-activities", "--complete-discovery", "--house-repairs",
		"--leave-region", "dupes", "jason-strength", "--if-sha256", "--out-manual", "asav-convert",
	} {
		if !strings.Contains(help, fl) {
			t.Fatalf("G22 regression: --help missing flag %s", fl)
		}
	}
	if !strings.Contains(help, "--leave-region <name|auto> (experimental)") {
		t.Fatalf("W3 regression: --help missing experimental label on --leave-region")
	}
}

// TestU6_MoneyShorthandAndIfSHA256Guard verifies U6 CLI money shorthand parsing
// ("20k", "1.5m", "$20,000") and universal --if-sha256 concurrency guard.
func TestU6_MoneyShorthandAndIfSHA256Guard(t *testing.T) {
	tmp := t.TempDir()
	savePath := filepath.Join(tmp, "SARC0000")
	if err := os.WriteFile(savePath, makeCLISave(), 0o600); err != nil {
		t.Fatal(err)
	}
	// Dry-run with shorthand amounts returns input_sha256
	code, out, errStr := runCLI("money", "--file", savePath, "--lucia-cash", "20k", "--bank", "$1.5m")
	if code != 0 {
		t.Fatalf("money shorthand dry-run failed: code=%d err=%s", code, errStr)
	}
	var rep applyReport
	if err := json.Unmarshal([]byte(out), &rep); err != nil {
		t.Fatalf("parse dry-run report: %v\n%s", err, out)
	}
	if len(rep.InputSHA256) != 64 {
		t.Fatalf("expected 64-hex input_sha256 in dry-run, got %q", rep.InputSHA256)
	}
	if rep.Applied || !rep.Changed {
		t.Fatalf("expected changed=true applied=false in dry-run, got %+v", rep)
	}
	// Wrong --if-sha256 MUST refuse --apply without modifying file
	wrongSHA := strings.Repeat("0", 64)
	code, _, errStr = runCLI("money", "--file", savePath, "--lucia-cash", "$15,000", "--if-sha256", wrongSHA, "--apply")
	if code == 0 || !strings.Contains(errStr, "mismatch") {
		t.Fatalf("expected --if-sha256 mismatch refusal, got code=%d err=%q", code, errStr)
	}
	// Matching --if-sha256 succeeds and commits
	code, out, errStr = runCLI("money", "--file", savePath, "--lucia-cash", "$15,000", "--if-sha256", rep.InputSHA256, "--apply")
	if code != 0 {
		t.Fatalf("expected matching --if-sha256 apply to succeed, got code=%d err=%s", code, errStr)
	}
	var applied applyReport
	if err := json.Unmarshal([]byte(out), &applied); err != nil {
		t.Fatal(err)
	}
	if !applied.Applied || applied.SHA256 == "" || applied.SHA256 == rep.InputSHA256 {
		t.Fatalf("expected applied=true with new sha256, got %+v", applied)
	}
	// Re-using the stale input_sha256 now fails!
	code, _, errStr = runCLI("money", "--file", savePath, "--lucia-cash", "10k", "--if-sha256", rep.InputSHA256, "--apply")
	if code == 0 || !strings.Contains(errStr, "mismatch") {
		t.Fatalf("expected stale --if-sha256 to refuse after file changed, got code=%d err=%q", code, errStr)
	}
}

// TestR6_AutosaveSizeLimitRefused verifies R6: editing an autosave (memory.dat)
// that exceeds jsav.AutosaveMaxJSAVSize (2,080,000 bytes) is refused without writing.
func TestR6_AutosaveSizeLimitRefused(t *testing.T) {
	tmp := t.TempDir()
	memPath := filepath.Join(tmp, "memory.dat")
	// Build a valid JSAV v3 container padded over 2,080,000 bytes.
	base := makeCLISave()
	oversized := make([]byte, jsav.AutosaveMaxJSAVSize+1024)
	copy(oversized, base)
	if err := os.WriteFile(memPath, oversized, 0o600); err != nil {
		t.Fatal(err)
	}
	code, _, errStr := runCLI("money", "--file", memPath, "--lucia-cash", "100", "--apply")
	if code == 0 || !strings.Contains(errStr, "2080000") || !strings.Contains(errStr, "--out-manual") {
		t.Fatalf("R6 regression: expected oversized memory.dat to be refused mentioning 2080000 and --out-manual, got code=%d err=%q", code, errStr)
	}
	// Ensure no backup files were created and original bytes were untouched.
	after, err := os.ReadFile(memPath)
	if err != nil || !bytes.Equal(after, oversized) {
		t.Fatalf("R6 regression: refused edit modified memory.dat on disk")
	}
	entries, _ := os.ReadDir(tmp)
	if len(entries) != 1 {
		t.Fatalf("R6 regression: refused edit created unexpected files: %d", len(entries))
	}

	// Upgrade #5a: Passing --out-manual SARC0000 writes the oversized edit to the manual slot & leaves memory.dat untouched!
	manualOut := filepath.Join(tmp, "SARC0000")
	code, outStr, errStr := runCLI("money", "--file", memPath, "--lucia-cash", "500", "--out-manual", manualOut, "--apply")
	if code != 0 {
		t.Fatalf("Upgrade #5a regression: expected --out-manual to succeed, got code=%d err=%q", code, errStr)
	}
	if !strings.Contains(outStr, "SARC0000") {
		t.Fatalf("Upgrade #5a regression: expected out_manual in output, got %s", outStr)
	}
	after2, _ := os.ReadFile(memPath)
	if !bytes.Equal(after2, oversized) {
		t.Fatalf("Upgrade #5a regression: --out-manual modified original memory.dat")
	}
	manualBytes, err := os.ReadFile(manualOut)
	if err != nil || len(manualBytes) <= jsav.AutosaveMaxJSAVSize {
		t.Fatalf("Upgrade #5a regression: manual save not written cleanly (err=%v len=%d)", err, len(manualBytes))
	}
	if _, err := jsav.Parse(manualBytes); err != nil {
		t.Fatalf("Upgrade #5a regression: manual save failed JSAV parse: %v", err)
	}
}

// TestUpgrade5c_BuiltinHashItems verifies Upgrade #5c: 5,727 named items from MIT gta6-hash-database (3e1f798)
// are embedded and searchable via `gta6lab hash --hash` and `gta6lab hash --find` offline.
func TestUpgrade5c_BuiltinHashItems(t *testing.T) {
	code, out, errStr := runCLI("hash", "--hash", "0xf3452faa")
	if code != 0 || !strings.Contains(out, "garment_s01_fingernailsnatural_fr1_000_short_851_002") {
		t.Fatalf("Upgrade #5c regression: expected embedded 1.48.0 item name for 0xf3452faa, got code=%d out=%q err=%q", code, out, errStr)
	}
	code, findOut, errStr := runCLI("hash", "--find", "boilersuit", "--max", "10")
	if code != 0 || !strings.Contains(findOut, "0x77da5ffb") {
		t.Fatalf("Upgrade #5c regression: expected --find boilersuit to hit 0x77da5ffb offline, got code=%d out=%q err=%q", code, findOut, errStr)
	}
}

// TestR12_DoctorHelpListsAllRepairs verifies R12: both `doctor --help` and top-level `--help`
// list every repair accepted by doctor and explain which repairs `all` runs.
func TestR12_DoctorHelpListsAllRepairs(t *testing.T) {
	allRepairs := []string{
		"uids", "parents", "health", "money-caps", "make-spendable",
		"remove-aircraft", "clear-cheat-flag", "strip-trackers",
		"strip-outfit-hiders", "unlock-state15", "reset-vest", "all",
	}
	code, docHelp, errStr := runCLI("doctor", "--help")
	if code != 0 {
		t.Fatalf("doctor --help failed: code=%d err=%q", code, errStr)
	}
	for _, r := range allRepairs {
		if !strings.Contains(docHelp, r) {
			t.Fatalf("R12 regression: doctor --help missing repair %q; got:\n%s", r, docHelp)
		}
	}
	if !strings.Contains(docHelp, "all runs:") && !strings.Contains(docHelp, "all includes:") {
		t.Fatalf("R12 regression: doctor --help does not explain what 'all' includes; got:\n%s", docHelp)
	}
	code, topHelp, _ := runCLI("--help")
	if code != 0 {
		t.Fatalf("--help failed")
	}
	for _, r := range allRepairs {
		if !strings.Contains(topHelp, r) {
			t.Fatalf("R12 regression: --help missing doctor repair %q", r)
		}
	}
}
