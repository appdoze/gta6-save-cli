package asav

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func TestLZ4AndASAVRoundTrip(t *testing.T) {
	payload := bytes.Repeat([]byte(`{"CodeSaveBlocks":[{"$0x7a47cb05":{"cash":999999}}],"ScriptSaveBlocks":[]}`), 20)
	comp := CompressLZ4Block(payload)
	if len(comp) >= len(payload) {
		t.Fatalf("expected compression: comp=%d orig=%d", len(comp), len(payload))
	}
	decomp, err := DecompressLZ4Block(comp, len(payload))
	if err != nil || !bytes.Equal(decomp, payload) {
		t.Fatalf("LZ4 round-trip mismatch: err=%v len=%d/%d", err, len(decomp), len(payload))
	}

	// Build a synthetic ASAV template header + round-trip Encrypt/Decrypt with test keys
	tpl := make([]byte, HeaderSize)
	copy(tpl[0:4], "ASAV")
	binary.LittleEndian.PutUint32(tpl[4:8], 1)
	binary.LittleEndian.PutUint32(tpl[12:16], FlagEncrypted|FlagCompressed)
	binary.LittleEndian.PutUint32(tpl[20:24], HeaderSize)
	// UTF-16LE title "Watch It" at offset 40
	for i, r := range "Watch It" {
		binary.LittleEndian.PutUint16(tpl[40+i*2:], uint16(r))
	}
	copy(tpl[296:], "SARC0006")

	tmp := t.TempDir()
	kf := filepath.Join(tmp, "keys.json")
	if err := os.WriteFile(kf, []byte(`{
		"aes_key":"00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff",
		"aes_iv":"0102030405060708090a0b0c0d0e0f10",
		"hmac_key":"ffeeddccbbaa99887766554433221100ffeeddccbbaa99887766554433221100"
	}`), 0o600); err != nil {
		t.Fatal(err)
	}
	keys, err := LoadKeyFile(kf)
	if err != nil {
		t.Fatalf("LoadKeyFile failed: %v", err)
	}
	enc, err := Encrypt(payload, tpl, keys)
	if err != nil {
		t.Fatalf("Encrypt failed: %v", err)
	}
	dec, info, err := Decrypt(enc, keys)
	if err != nil {
		t.Fatalf("Decrypt failed: %v", err)
	}
	if info.Title != "Watch It" || info.Slot != "SARC0006" || !bytes.Equal(dec, payload) {
		t.Fatalf("ASAV round-trip mismatch: info=%+v", info)
	}

	// Verify AES-CTR handles non-block-aligned uncompressed payloads cleanly (no PKCS7 padding)
	tplRaw := make([]byte, HeaderSize)
	copy(tplRaw[0:4], "ASAV")
	binary.LittleEndian.PutUint32(tplRaw[4:8], 1)
	binary.LittleEndian.PutUint32(tplRaw[12:16], FlagEncrypted) // encrypted only, uncompressed
	binary.LittleEndian.PutUint32(tplRaw[20:24], HeaderSize)
	oddPlain := []byte("JSAV-odd-length-19!")
	encOdd, err := Encrypt(oddPlain, tplRaw, keys)
	if err != nil {
		t.Fatalf("CTR Encrypt odd length failed: %v", err)
	}
	if len(encOdd) != HeaderSize+len(oddPlain)+TrailerSize {
		t.Fatalf("expected unpadded AES-CTR output length %d, got %d", HeaderSize+len(oddPlain)+TrailerSize, len(encOdd))
	}
	decOdd, _, err := Decrypt(encOdd, keys)
	if err != nil || !bytes.Equal(decOdd, oddPlain) {
		t.Fatalf("CTR Decrypt odd length failed: err=%v got=%q", err, string(decOdd))
	}
}
