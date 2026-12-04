package asav

import (
	"bytes"
	"crypto/aes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"

	"gta6-save-cli/internal/jsav"
)

func buildMinimalValidJSAV(t *testing.T) []byte {
	t.Helper()
	blk := []byte(`{"$0x7a47cb05":{"$0x029bbf82":{"$0x2e4a1cda":12345}}}`)
	// Build a valid JSAV v3 container with 1 code block and 0 script blocks
	bodyPrefix := []byte(`{"CodeSaveBlocks":[`)
	bodySuffix := []byte(`],"ScriptSaveBlocks":[]}`)
	headerSize := (16 + 20*1 + 15) &^ 15 // 16-byte aligned start of JSON body (48)
	off := headerSize + len(bodyPrefix)
	bodyEnd := off + len(blk) + len(bodySuffix)
	// Save Garage jsav_padding(bodyEnd): 2 + (-(bodyEnd + 2)) % 16
	pad := 2 + ((16 - ((bodyEnd + 2) % 16)) % 16)
	raw := make([]byte, bodyEnd+pad)
	copy(raw[0:4], "JSAV")
	binary.LittleEndian.PutUint32(raw[4:8], 3)
	binary.LittleEndian.PutUint32(raw[8:12], 1)
	binary.LittleEndian.PutUint32(raw[12:16], 0)
	binary.LittleEndian.PutUint32(raw[16:20], 0x029bbf82)
	binary.LittleEndian.PutUint32(raw[20:24], 1)
	binary.LittleEndian.PutUint32(raw[28:32], uint32(off))
	binary.LittleEndian.PutUint32(raw[32:36], uint32(len(blk)))
	copy(raw[headerSize:], bodyPrefix)
	copy(raw[off:], blk)
	copy(raw[off+len(blk):], bodySuffix)
	if _, err := jsav.Parse(raw); err != nil {
		t.Fatalf("synthetic JSAV failed parse: %v", err)
	}
	return raw
}

func makeStoryTemplate() []byte {
	tpl := make([]byte, HeaderSize)
	copy(tpl[0:4], "ASAV")
	binary.LittleEndian.PutUint32(tpl[offVersion:offVersion+4], 1) // PS5
	binary.LittleEndian.PutUint32(tpl[offKind:offKind+4], StoryKind)
	binary.LittleEndian.PutUint32(tpl[offMode:offMode+4], StoryMode)
	binary.LittleEndian.PutUint32(tpl[offFlags:offFlags+4], StoryFlags) // 0x180
	binary.LittleEndian.PutUint32(tpl[offHdrSize:offHdrSize+4], HeaderSize)
	for i, r := range "Watch It" {
		binary.LittleEndian.PutUint16(tpl[offTitle+i*2:], uint16(r))
	}
	copy(tpl[offSlot:], "SARC0006")
	binary.LittleEndian.PutUint32(tpl[offChecksum:offChecksum+4], HeaderChecksum(tpl))
	return tpl
}

// TestASAVStoryFormatSaveGarageCompatibility verifies G5:
//   - Flags at 0x10 (0x180 = FlagEncrypted|FlagIntegrity), mode=3 at 0x0C
//   - Raw LZ4 compress + PKCS#7 padding + AES-256-CTR
//   - Header[0x18] = 0x170 + len(raw_lz4) BEFORE padding
//   - Header[0x160] recomputed via signed-byte JOAAT (seed 0x4BF672ED) BEFORE trailer
//   - Integrity trailer supports both Save Garage InnerState/OuterState AND standard HMACKey
//   - Non-JSAV input is refused by Encrypt
func TestASAVStoryFormatSaveGarageCompatibility(t *testing.T) {
	jsavData := buildMinimalValidJSAV(t)
	comp := CompressLZ4Block(jsavData)
	decomp, err := DecompressLZ4Block(comp, len(jsavData))
	if err != nil || !bytes.Equal(decomp, jsavData) {
		t.Fatalf("LZ4 round-trip mismatch: err=%v len=%d/%d", err, len(decomp), len(jsavData))
	}

	tpl := makeStoryTemplate()

	// 1. Test Save Garage JSON key format with InnerState/OuterState (matching engine/xboxsave.py)
	tmp := t.TempDir()
	kf := filepath.Join(tmp, "xbox_keys.json")
	if err := os.WriteFile(kf, []byte(`{
		"key": "00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff",
		"counter": "0102030405060708090a0b0c0d0e0f10",
		"inner": ["6a09e667","bb67ae85","3c6ef372","a54ff53a","510e527f","9b05688c","1f83d9ab","5be0cd19"],
		"outer": ["11111111","22222222","33333333","44444444","55555555","66666666","77777777","88888888"]
	}`), 0o600); err != nil {
		t.Fatal(err)
	}
	keys, err := LoadKeyFile(kf)
	if err != nil {
		t.Fatalf("LoadKeyFile Save Garage JSON failed: %v", err)
	}

	enc, err := Encrypt(jsavData, tpl, keys)
	if err != nil {
		t.Fatalf("Encrypt failed: %v", err)
	}

	// Verify ciphertext length is a multiple of 16 (PKCS#7 padded!)
	ctLen := len(enc) - HeaderSize - TrailerSize
	if ctLen <= 0 || ctLen%aes.BlockSize != 0 {
		t.Fatalf("expected PKCS#7 padded ciphertext multiple of 16, got %d", ctLen)
	}
	// Verify header[0x18] is BEFORE padding and header[0x160] checksum matches
	clearField := binary.LittleEndian.Uint32(enc[offClear : offClear+4])
	if int(clearField) != HeaderSize+len(comp) {
		t.Fatalf("header 0x18 clear field = %d, want %d (HeaderSize + len(raw_lz4))", clearField, HeaderSize+len(comp))
	}
	hdrCsum := binary.LittleEndian.Uint32(enc[offChecksum : offChecksum+4])
	if hdrCsum != HeaderChecksum(enc) {
		t.Fatalf("header 0x160 checksum mismatch: got 0x%08x want 0x%08x", hdrCsum, HeaderChecksum(enc))
	}

	dec, info, err := Decrypt(enc, keys)
	if err != nil {
		t.Fatalf("Decrypt failed: %v", err)
	}
	if !info.ChecksumOK || !info.Encrypted || !info.Integrity || info.Flags != StoryFlags {
		t.Fatalf("unexpected ASAV info: %+v", info)
	}
	if info.Title != "Watch It" || info.Slot != "SARC0006" || !bytes.Equal(dec, jsavData) {
		t.Fatalf("ASAV round-trip mismatch: info=%+v", info)
	}

	// 2. Corrupt header checksum at 0x160 -> Decrypt must refuse
	badHdr := append([]byte(nil), enc...)
	badHdr[offChecksum] ^= 0xff
	if _, _, err := Decrypt(badHdr, keys); err == nil {
		t.Fatalf("expected Decrypt to reject corrupted header checksum")
	}

	// 3. Corrupt integrity trailer -> Decrypt must refuse
	badTag := append([]byte(nil), enc...)
	badTag[len(badTag)-1] ^= 0x01
	if _, _, err := Decrypt(badTag, keys); err == nil {
		t.Fatalf("expected Decrypt to reject corrupted trailer")
	}

	// 4. Non-JSAV input -> Encrypt must refuse
	if _, err := Encrypt([]byte("not a valid jsav file at all"), tpl, keys); err == nil {
		t.Fatalf("expected Encrypt to refuse non-JSAV input")
	}

	// 5. Also verify legacy HMACKey JSON format round-trip
	kfHmac := filepath.Join(tmp, "hmac_keys.json")
	if err := os.WriteFile(kfHmac, []byte(`{
		"aes_key":"00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff",
		"aes_iv":"0102030405060708090a0b0c0d0e0f10",
		"hmac_key":"ffeeddccbbaa99887766554433221100ffeeddccbbaa99887766554433221100"
	}`), 0o600); err != nil {
		t.Fatal(err)
	}
	hKeys, err := LoadKeyFile(kfHmac)
	if err != nil {
		t.Fatalf("LoadKeyFile HMAC JSON failed: %v", err)
	}
	encH, err := Encrypt(jsavData, tpl, hKeys)
	if err != nil {
		t.Fatalf("Encrypt HMAC failed: %v", err)
	}
	decH, _, err := Decrypt(encH, hKeys)
	if err != nil || !bytes.Equal(decH, jsavData) {
		t.Fatalf("Decrypt HMAC failed: err=%v", err)
	}
}

// TestR5_R6_R7_ASAVTimestampAutosaveSizeAndPadding verifies R5, R6, and R7:
//   - R5: Encrypt refreshes Unix timestamp at 0x20 (and never moves backward) before HeaderChecksum & trailer
//   - R6: Encrypt refuses PS5 Autosave (SARC0015) whose JSAV exceeds AutosaveMaxJSAVSize (2,080,000)
//   - R7: Encrypt pads PS5 Autosave (SARC0015, version 1) to exactly PS5AutosaveSize (2,097,152) preserving template tail
func TestR5_R6_R7_ASAVTimestampAutosaveSizeAndPadding(t *testing.T) {
	jsavData := buildMinimalValidJSAV(t)
	tmp := t.TempDir()
	kf := filepath.Join(tmp, "keys.json")
	if err := os.WriteFile(kf, []byte(`{
		"key": "00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff",
		"counter": "0102030405060708090a0b0c0d0e0f10",
		"inner": ["6a09e667","bb67ae85","3c6ef372","a54ff53a","510e527f","9b05688c","1f83d9ab","5be0cd19"],
		"outer": ["11111111","22222222","33333333","44444444","55555555","66666666","77777777","88888888"]
	}`), 0o600); err != nil {
		t.Fatal(err)
	}
	keys, err := LoadKeyFile(kf)
	if err != nil {
		t.Fatal(err)
	}

	// R5a: Old timestamp (1000) gets updated to current Unix time (> 1700000000)
	tplOld := makeStoryTemplate()
	binary.LittleEndian.PutUint64(tplOld[offTime:offTime+8], 1000)
	binary.LittleEndian.PutUint32(tplOld[offChecksum:offChecksum+4], HeaderChecksum(tplOld))
	encOld, err := Encrypt(jsavData, tplOld, keys)
	if err != nil {
		t.Fatalf("R5 Encrypt(oldTS) failed: %v", err)
	}
	gotTS := binary.LittleEndian.Uint64(encOld[offTime : offTime+8])
	if gotTS < 1700000000 {
		t.Fatalf("R5 regression: expected updated timestamp >= 1700000000, got %d", gotTS)
	}
	if _, info, err := Decrypt(encOld, keys); err != nil || !info.ChecksumOK {
		t.Fatalf("R5 regression: Decrypt failed after timestamp update: err=%v info=%+v", err, info)
	}

	// R5b: Future timestamp must NOT move backward
	const futureTS uint64 = 4102444800 // 2100-01-01
	tplFut := makeStoryTemplate()
	binary.LittleEndian.PutUint64(tplFut[offTime:offTime+8], futureTS)
	binary.LittleEndian.PutUint32(tplFut[offChecksum:offChecksum+4], HeaderChecksum(tplFut))
	encFut, err := Encrypt(jsavData, tplFut, keys)
	if err != nil {
		t.Fatalf("R5 Encrypt(futureTS) failed: %v", err)
	}
	if got := binary.LittleEndian.Uint64(encFut[offTime : offTime+8]); got != futureTS {
		t.Fatalf("R5 regression: future timestamp moved backward: got %d want %d", got, futureTS)
	}

	// R7: PS5 Autosave (SARC0015, version 1) pads to exactly 2,097,152 bytes & preserves template tail
	tplAuto := make([]byte, PS5AutosaveSize)
	copy(tplAuto, makeStoryTemplate())
	copy(tplAuto[offSlot:], "SARC0015\x00\x00\x00\x00")
	// Put distinctive tail marker near the end of the 2 MiB template
	copy(tplAuto[PS5AutosaveSize-16:], []byte("TAIL_PRESERVED!!"))
	binary.LittleEndian.PutUint32(tplAuto[offChecksum:offChecksum+4], HeaderChecksum(tplAuto))

	encAuto, err := Encrypt(jsavData, tplAuto, keys)
	if err != nil {
		t.Fatalf("R7 Encrypt(SARC0015) failed: %v", err)
	}
	if len(encAuto) != PS5AutosaveSize {
		t.Fatalf("R7 regression: expected SARC0015 PS5 autosave size %d, got %d", PS5AutosaveSize, len(encAuto))
	}
	if string(encAuto[PS5AutosaveSize-16:]) != "TAIL_PRESERVED!!" {
		t.Fatalf("R7 regression: template trailing bytes were not preserved")
	}
	decAuto, infoAuto, err := Decrypt(encAuto, keys)
	if err != nil || !infoAuto.ChecksumOK || infoAuto.Slot != "SARC0015" || !bytes.Equal(decAuto, jsavData) {
		t.Fatalf("R7 regression: SARC0015 Decrypt round-trip failed: err=%v info=%+v", err, infoAuto)
	}

	// R6: Oversized JSAV (> 2,080,000 bytes) into SARC0015 must be refused
	bigJSAV := make([]byte, jsav.AutosaveMaxJSAVSize+64)
	copy(bigJSAV, jsavData)
	if _, err := Encrypt(bigJSAV, tplAuto, keys); err == nil {
		t.Fatalf("R6 regression: expected Encrypt to refuse oversized JSAV for SARC0015")
	}
}

// TestUpgrade4_PS5XboxConvertAndSaveGameHeader verifies PS5 <-> Xbox 1-to-1 conversion and the 296-byte
// Xbox "Save Game Header" blob (matching Save Garage engine/xboxsave.py:524-596).
func TestUpgrade4_PS5XboxConvertAndSaveGameHeader(t *testing.T) {
	jsavData := buildMinimalValidJSAV(t)
	tmp := t.TempDir()
	kf := filepath.Join(tmp, "keys.json")
	if err := os.WriteFile(kf, []byte(`{
		"key": "00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff",
		"counter": "0102030405060708090a0b0c0d0e0f10",
		"inner": ["6a09e667","bb67ae85","3c6ef372","a54ff53a","510e527f","9b05688c","1f83d9ab","5be0cd19"],
		"outer": ["11111111","22222222","33333333","44444444","55555555","66666666","77777777","88888888"]
	}`), 0o600); err != nil {
		t.Fatal(err)
	}
	keys, err := LoadKeyFile(kf)
	if err != nil {
		t.Fatal(err)
	}

	// 1. Manual save PS5 -> Xbox -> PS5 round-trip keeps identical ciphertext & JSAV
	ps5Manual, err := Encrypt(jsavData, makeStoryTemplate(), keys)
	if err != nil {
		t.Fatal(err)
	}
	xboxManual, xInfo, err := Convert(ps5Manual, keys, PlatformXbox)
	if err != nil {
		t.Fatalf("PS5->Xbox Convert failed: %v", err)
	}
	if xInfo.Version != PlatformXbox || !xInfo.ChecksumOK {
		t.Fatalf("unexpected Xbox info: %+v", xInfo)
	}
	// Ciphertext bytes [0x170 : end-32] MUST be identical 1-to-1
	if !bytes.Equal(ps5Manual[HeaderSize:len(ps5Manual)-TrailerSize], xboxManual[HeaderSize:len(xboxManual)-TrailerSize]) {
		t.Fatalf("PS5->Xbox altered ciphertext")
	}
	// Build & verify 296-byte Xbox Save Game Header
	sgh, err := BuildXboxSaveGameHeader(xboxManual)
	if err != nil {
		t.Fatalf("BuildXboxSaveGameHeader failed: %v", err)
	}
	if len(sgh) != XboxSaveGameHeaderSize || !VerifyXboxSaveGameHeader(sgh, xboxManual) {
		t.Fatalf("Xbox Save Game Header verification failed (len=%d)", len(sgh))
	}
	// Convert back Xbox -> PS5 must match original PS5 bytes!
	ps5Back, pInfo, err := Convert(xboxManual, keys, PlatformPS5)
	if err != nil {
		t.Fatalf("Xbox->PS5 Convert failed: %v", err)
	}
	if pInfo.Version != PlatformPS5 || !bytes.Equal(ps5Back, ps5Manual) {
		t.Fatalf("Xbox->PS5 round-trip did not match original PS5 ASAV")
	}

	// 2. Autosave (SARC0015): 2 MiB PS5 -> trimmed Xbox -> 2 MiB PS5
	tplAuto := make([]byte, PS5AutosaveSize)
	copy(tplAuto, makeStoryTemplate())
	copy(tplAuto[offSlot:], "SARC0015\x00\x00\x00\x00")
	binary.LittleEndian.PutUint32(tplAuto[offChecksum:offChecksum+4], HeaderChecksum(tplAuto))
	ps5Auto, err := Encrypt(jsavData, tplAuto, keys)
	if err != nil {
		t.Fatal(err)
	}
	xboxAuto, xaInfo, err := Convert(ps5Auto, keys, PlatformXbox)
	if err != nil {
		t.Fatalf("PS5 Autosave -> Xbox Convert failed: %v", err)
	}
	if len(xboxAuto) != int(xaInfo.HeaderSizeField) || len(xboxAuto) >= PS5AutosaveSize {
		t.Fatalf("expected Xbox autosave trimmed to logical end %d, got %d", xaInfo.HeaderSizeField, len(xboxAuto))
	}
	ps5AutoBack, paInfo, err := Convert(xboxAuto, keys, PlatformPS5)
	if err != nil {
		t.Fatalf("Xbox Autosave -> PS5 Convert failed: %v", err)
	}
	if paInfo.Version != PlatformPS5 || len(ps5AutoBack) != PS5AutosaveSize {
		t.Fatalf("expected PS5 autosave padded to %d, got %d", PS5AutosaveSize, len(ps5AutoBack))
	}
}
