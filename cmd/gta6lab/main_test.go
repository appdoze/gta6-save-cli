package main

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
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
		{0xd3f59a5e, `{"$0x7a47cb05":{"$0xd3f59a5e":{"$0x789bdd41":[{"$0xfc8f2620":{"$0xb4bfeab1":{"$content":"int64_array","$data":[1,2]},"$0xc5730137":{"$content":"int_array","$data":[0,0]},"$0xbe8e255c":{"$content":"int_array","$data":[2084597891,2084597891]},"$0x12ae4287":{"$content":"int_array","$data":[4163145158,867169743]},"$0xe3fead7a":{"$content":"int64_array","$data":[100,1000]}},"$0x6ebbccb1":{"$0xb4bfeab1":{"$content":"int64_array","$data":[10]},"$0xc5730137":{"$content":"int_array","$data":[1]},"$0xbe8e255c":{"$content":"int_array","$data":[1350756659]},"$0x12ae4287":{"$content":"int_array","$data":[1]}},"$0xc500ddf4":{"$0xb4bfeab1":{"$content":"int64_array","$data":[1]}}}]}}}`},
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
	var out bytes.Buffer
	out.WriteString("JSAV")
	_ = binary.Write(&out, binary.LittleEndian, uint32(3))
	_ = binary.Write(&out, binary.LittleEndian, uint32(len(blks)))
	_ = binary.Write(&out, binary.LittleEndian, uint32(0))
	for i, b := range blks {
		_ = binary.Write(&out, binary.LittleEndian, b.h)
		_ = binary.Write(&out, binary.LittleEndian, uint32(1))
		_ = binary.Write(&out, binary.LittleEndian, uint32(0))
		_ = binary.Write(&out, binary.LittleEndian, offs[i])
		_ = binary.Write(&out, binary.LittleEndian, lens[i])
	}
	out.Write(make([]byte, padHdr))
	out.Write(jb.Bytes())
	if rem := out.Len() % 16; rem != 0 {
		out.Write(make([]byte, 16-rem))
	}
	return out.Bytes()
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
