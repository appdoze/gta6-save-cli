package asav

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"strings"
	"unicode/utf16"
)

const (
	HeaderSize     = 0x170 // 368 bytes
	FlagEncrypted  = 1 << 0
	FlagCompressed = 1 << 1
	TrailerSize    = 32 // 32-byte HMAC-SHA256 integrity tag
)

// Info describes a Layer-2 Rockstar ASAV save container header.
type Info struct {
	File            string `json:"file,omitempty"`
	Magic           string `json:"magic"`
	Version         uint32 `json:"version"`
	Flags           uint32 `json:"flags"`
	Encrypted       bool   `json:"encrypted"`
	Compressed      bool   `json:"compressed"`
	HeaderSize      uint32 `json:"header_size"`
	StoredLength    uint32 `json:"stored_length"`
	TotalFileSize   int    `json:"total_file_size"`
	JSAVSize        uint32 `json:"uncompressed_jsav_size"`
	Timestamp       uint32 `json:"timestamp"`
	Title           string `json:"title"`
	Slot            string `json:"slot"`
	HeaderChecksum  string `json:"header_checksum"`
	HeaderSizeField uint32 `json:"header_size_field"`
	SHA256          string `json:"sha256"`
}

// Keys holds user-supplied Layer-2 cryptographic keys (NEVER embedded in this repo).
type Keys struct {
	AESKey  []byte
	AESIV   []byte
	HMACKey []byte
}

// Inspect parses an ASAV header without requiring any decryption keys.
func Inspect(raw []byte) (*Info, error) {
	if len(raw) < HeaderSize {
		return nil, fmt.Errorf("file too small to be an ASAV container (%d < %d bytes)", len(raw), HeaderSize)
	}
	if !bytes.Equal(raw[0:4], []byte("ASAV")) {
		return nil, fmt.Errorf("invalid ASAV magic %q (expected \"ASAV\")", string(raw[0:4]))
	}
	ver := binary.LittleEndian.Uint32(raw[4:8])
	flags := binary.LittleEndian.Uint32(raw[12:16])
	hdrSize := binary.LittleEndian.Uint32(raw[20:24])
	storedLen := binary.LittleEndian.Uint32(raw[24:28])
	uncompPlusHdr := binary.LittleEndian.Uint32(raw[28:32])
	ts := binary.LittleEndian.Uint32(raw[32:36])
	hdrCsum := binary.LittleEndian.Uint32(raw[0x160:0x164])
	totalField := binary.LittleEndian.Uint32(raw[0x168:0x16C])

	var jsavSz uint32
	if uncompPlusHdr > hdrSize {
		jsavSz = uncompPlusHdr - hdrSize
	}

	sum := sha256.Sum256(raw)
	return &Info{
		Magic:           "ASAV",
		Version:         ver,
		Flags:           flags,
		Encrypted:       (flags & FlagEncrypted) != 0,
		Compressed:      (flags & FlagCompressed) != 0,
		HeaderSize:      hdrSize,
		StoredLength:    storedLen,
		TotalFileSize:   len(raw),
		JSAVSize:        jsavSz,
		Timestamp:       ts,
		Title:           decodeUTF16LEZ(raw[40:296]),
		Slot:            decodeASCIIZ(raw[296:352]),
		HeaderChecksum:  fmt.Sprintf("0x%08x", hdrCsum),
		HeaderSizeField: totalField,
		SHA256:          hex.EncodeToString(sum[:]),
	}, nil
}

// LoadKeyFile reads user-supplied Layer-2 AES/IV/HMAC keys from either:
//  1. A JSON file: {"aes_key":"<hex>", "aes_iv":"<hex>", "hmac_key":"<hex>"}
//  2. A text/Python key file containing hex literals (never executed).
func LoadKeyFile(path string) (Keys, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Keys{}, err
	}
	trimmed := bytes.TrimSpace(data)
	var k Keys
	if len(trimmed) > 0 && trimmed[0] == '{' {
		var raw struct {
			AESKey  string `json:"aes_key"`
			AESIV   string `json:"aes_iv"`
			HMACKey string `json:"hmac_key"`
		}
		if err := json.Unmarshal(trimmed, &raw); err != nil {
			return Keys{}, fmt.Errorf("parse key JSON: %w", err)
		}
		var err1, err2, err3 error
		k.AESKey, err1 = hex.DecodeString(strings.TrimSpace(raw.AESKey))
		k.AESIV, err2 = hex.DecodeString(strings.TrimSpace(raw.AESIV))
		if strings.TrimSpace(raw.HMACKey) != "" {
			k.HMACKey, err3 = hex.DecodeString(strings.TrimSpace(raw.HMACKey))
		}
		if err1 != nil || err2 != nil || err3 != nil {
			return Keys{}, fmt.Errorf("invalid hex in key file")
		}
	} else {
		txt := string(data)
		findHex := func(pat string) []byte {
			re := regexp.MustCompile(pat)
			m := re.FindStringSubmatch(txt)
			if len(m) < 2 {
				return nil
			}
			b, err := hex.DecodeString(strings.ReplaceAll(m[1], " ", ""))
			if err != nil {
				return nil
			}
			return b
		}
		k.AESKey = findHex(`(?i)(?:AES_KEY|KEY)\s*=\s*(?:bytes\.fromhex\()?["']([0-9a-fA-F ]{32,64})["']`)
		k.AESIV = findHex(`(?i)(?:AES_IV|IV)\s*=\s*(?:bytes\.fromhex\()?["']([0-9a-fA-F ]{32})["']`)
		k.HMACKey = findHex(`(?i)(?:HMAC_KEY|TAG_KEY)\s*=\s*(?:bytes\.fromhex\()?["']([0-9a-fA-F ]{32,128})["']`)
	}
	if len(k.AESKey) != 16 && len(k.AESKey) != 24 && len(k.AESKey) != 32 {
		return Keys{}, fmt.Errorf("key file must supply a 16/24/32-byte aes_key (got %d bytes)", len(k.AESKey))
	}
	if len(k.AESIV) != 16 {
		return Keys{}, fmt.Errorf("key file must supply a 16-byte aes_iv (got %d bytes)", len(k.AESIV))
	}
	return k, nil
}

// Decrypt decrypts and decompresses an ASAV container into raw JSAV bytes using user-supplied keys.
func Decrypt(raw []byte, keys Keys) ([]byte, *Info, error) {
	info, err := Inspect(raw)
	if err != nil {
		return nil, nil, err
	}
	if info.HeaderSize != HeaderSize {
		return nil, info, fmt.Errorf("unsupported ASAV header size %d (expected %d)", info.HeaderSize, HeaderSize)
	}
	end := int(info.HeaderSizeField)
	if end == 0 || end > len(raw) {
		end = len(raw)
	}
	trailer := 0
	if info.Encrypted || info.Compressed {
		trailer = TrailerSize
	}
	if end < HeaderSize+trailer {
		return nil, info, fmt.Errorf("ASAV payload truncated")
	}
	payload := raw[HeaderSize : end-trailer]
	if len(keys.HMACKey) > 0 && trailer == TrailerSize {
		mac := hmac.New(sha256.New, keys.HMACKey)
		mac.Write(raw[:end-trailer])
		expected := mac.Sum(nil)
		if !hmac.Equal(expected, raw[end-trailer:end]) {
			return nil, info, fmt.Errorf("ASAV HMAC-SHA256 verification failed (wrong key or corrupt file)")
		}
	}

	plain := make([]byte, len(payload))
	copy(plain, payload)
	if info.Encrypted {
		if len(plain) == 0 || len(plain)%aes.BlockSize != 0 {
			return nil, info, fmt.Errorf("encrypted ASAV payload length %d is not a multiple of 16", len(plain))
		}
		blk, err := aes.NewCipher(keys.AESKey)
		if err != nil {
			return nil, info, err
		}
		cipher.NewCBCDecrypter(blk, keys.AESIV).CryptBlocks(plain, plain)
		unpadded, err := unpadPKCS7(plain)
		if err == nil {
			plain = unpadded
		}
	}
	if info.Compressed {
		decomp, err := DecompressLZ4Block(plain, int(info.JSAVSize))
		if err != nil {
			return nil, info, fmt.Errorf("ASAV LZ4 decompress: %w", err)
		}
		plain = decomp
	}
	return plain, info, nil
}

// Encrypt re-compresses and re-encrypts edited JSAV bytes using an original ASAV template header and user-supplied keys.
func Encrypt(jsavBytes, templateASAV []byte, keys Keys) ([]byte, error) {
	info, err := Inspect(templateASAV)
	if err != nil {
		return nil, fmt.Errorf("template ASAV: %w", err)
	}
	if info.HeaderSize != HeaderSize {
		return nil, fmt.Errorf("unsupported template ASAV header size %d", info.HeaderSize)
	}
	payload := jsavBytes
	if info.Compressed {
		payload = CompressLZ4Block(jsavBytes)
	}
	if info.Encrypted {
		padded := padPKCS7(payload, aes.BlockSize)
		blk, err := aes.NewCipher(keys.AESKey)
		if err != nil {
			return nil, err
		}
		enc := make([]byte, len(padded))
		cipher.NewCBCEncrypter(blk, keys.AESIV).CryptBlocks(enc, padded)
		payload = enc
	}

	trailer := 0
	if info.Encrypted || info.Compressed {
		trailer = TrailerSize
	}
	totalLen := HeaderSize + len(payload) + trailer
	out := make([]byte, totalLen)
	copy(out[:HeaderSize], templateASAV[:HeaderSize])
	binary.LittleEndian.PutUint32(out[24:28], uint32(HeaderSize+len(payload)))
	binary.LittleEndian.PutUint32(out[28:32], uint32(HeaderSize+len(jsavBytes)))
	binary.LittleEndian.PutUint32(out[0x168:0x16C], uint32(totalLen))
	copy(out[HeaderSize:HeaderSize+len(payload)], payload)

	if trailer == TrailerSize {
		if len(keys.HMACKey) > 0 {
			mac := hmac.New(sha256.New, keys.HMACKey)
			mac.Write(out[:HeaderSize+len(payload)])
			copy(out[HeaderSize+len(payload):], mac.Sum(nil))
		} else {
			sum := sha256.Sum256(out[:HeaderSize+len(payload)])
			copy(out[HeaderSize+len(payload):], sum[:])
		}
	}
	return out, nil
}

func padPKCS7(b []byte, blockSize int) []byte {
	pad := blockSize - (len(b) % blockSize)
	out := make([]byte, len(b)+pad)
	copy(out, b)
	for i := len(b); i < len(out); i++ {
		out[i] = byte(pad)
	}
	return out
}

func unpadPKCS7(b []byte) ([]byte, error) {
	if len(b) == 0 {
		return nil, fmt.Errorf("empty buffer")
	}
	pad := int(b[len(b)-1])
	if pad == 0 || pad > aes.BlockSize || pad > len(b) {
		return nil, fmt.Errorf("invalid PKCS7 pad %d", pad)
	}
	for i := len(b) - pad; i < len(b); i++ {
		if int(b[i]) != pad {
			return nil, fmt.Errorf("inconsistent PKCS7 padding")
		}
	}
	return b[:len(b)-pad], nil
}

func decodeUTF16LEZ(b []byte) string {
	var u16 []uint16
	for i := 0; i+1 < len(b); i += 2 {
		v := binary.LittleEndian.Uint16(b[i : i+2])
		if v == 0 {
			break
		}
		u16 = append(u16, v)
	}
	return string(utf16.Decode(u16))
}

func decodeASCIIZ(b []byte) string {
	idx := bytes.IndexByte(b, 0)
	if idx >= 0 {
		b = b[:idx]
	}
	return strings.TrimSpace(string(b))
}
