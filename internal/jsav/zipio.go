package jsav

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// AutosaveMaxJSAVSize is the maximum safe JSAV size for a PS5 Autosave (memory.dat / sdimg_sce_sdmemory)
// before re-packing overflows the fixed 2 MiB slot (Save Garage engine/savedit.py:32).
const AutosaveMaxJSAVSize = 2080000

// IsAutosaveTarget returns true when target points at a PS5 Autosave (memory.dat / sdimg_sce_sdmemory).
func IsAutosaveTarget(t Target) bool {
	if strings.EqualFold(filepath.Base(t.File), "memory.dat") {
		return true
	}
	if t.ZipEntry != "" {
		norm := strings.ToLower(strings.ReplaceAll(t.ZipEntry, "\\", "/"))
		if path.Base(norm) == "memory.dat" || strings.Contains(norm, "sdimg_sce_sdmemory") {
			return true
		}
	}
	return false
}

// Target represents either a direct file path or an entry inside a ZIP archive.
type Target struct {
	File     string
	ZipEntry string
}

// Display returns a human-readable identifier ("file" or "file::entry").
func (t Target) Display() string {
	if t.ZipEntry == "" {
		return t.File
	}
	return t.File + "::" + t.ZipEntry
}

// NormalizeZipEntry normalizes a ZIP path to clean POSIX slashes and rejects zip-slip.
func NormalizeZipEntry(entry string) (string, error) {
	s := strings.ReplaceAll(strings.TrimSpace(entry), "\\", "/")
	s = strings.TrimPrefix(s, "/")
	cleaned := path.Clean(s)
	if cleaned == "." || cleaned == "" || strings.HasPrefix(cleaned, "../") || cleaned == ".." {
		return "", fmt.Errorf("invalid zip entry path %q", entry)
	}
	return cleaned, nil
}

// ReadTarget loads raw bytes from a file or a named ZIP entry.
// Refuses ambiguous duplicate ZIP entries on write or read when duplicate entries differ.
func ReadTarget(t Target) ([]byte, error) {
	if t.ZipEntry == "" {
		return os.ReadFile(t.File)
	}
	want, err := NormalizeZipEntry(t.ZipEntry)
	if err != nil {
		return nil, err
	}
	zr, err := zip.OpenReader(t.File)
	if err != nil {
		return nil, fmt.Errorf("open zip %q: %w", t.File, err)
	}
	defer zr.Close()

	var matched []*zip.File
	for _, f := range zr.File {
		norm := strings.TrimPrefix(strings.ReplaceAll(f.Name, "\\", "/"), "/")
		if norm == want {
			matched = append(matched, f)
		}
	}
	if len(matched) == 0 {
		return nil, fmt.Errorf("zip entry %q not found in %q", want, t.File)
	}
	if len(matched) > 1 {
		return nil, fmt.Errorf("zip %q contains %d duplicate entries named %q; unpack first to avoid ambiguity", t.File, len(matched), want)
	}
	rc, err := matched[0].Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	return io.ReadAll(rc)
}

// WriteTarget backs up the target file (or ZIP archive) and atomically writes newData.
// Refuses writes that would exceed AutosaveMaxJSAVSize (2,080,000 bytes) for memory.dat Autosaves.
// Returns the backup path created.
func WriteTarget(t Target, newData []byte) (string, error) {
	if IsAutosaveTarget(t) && len(newData) > AutosaveMaxJSAVSize {
		return "", fmt.Errorf("refusing to write %s: autosave size %d bytes exceeds safe maximum %d bytes (2 MiB PS5 slot limit)", t.Display(), len(newData), AutosaveMaxJSAVSize)
	}
	origFileBytes, err := os.ReadFile(t.File)
	if err != nil {
		return "", err
	}
	bakPath, err := CreateBackup(t.File, origFileBytes)
	if err != nil {
		return "", err
	}
	if t.ZipEntry == "" {
		if err := AtomicWrite(t.File, newData); err != nil {
			return "", err
		}
		return bakPath, nil
	}

	want, err := NormalizeZipEntry(t.ZipEntry)
	if err != nil {
		return "", err
	}
	zr, err := zip.NewReader(bytes.NewReader(origFileBytes), int64(len(origFileBytes)))
	if err != nil {
		return "", fmt.Errorf("parse zip %q: %w", t.File, err)
	}
	matches := 0
	for _, f := range zr.File {
		norm := strings.TrimPrefix(strings.ReplaceAll(f.Name, "\\", "/"), "/")
		if norm == want {
			matches++
		}
	}
	if matches == 0 {
		return "", fmt.Errorf("zip entry %q not found in %q", want, t.File)
	}
	if matches > 1 {
		return "", fmt.Errorf("zip %q contains %d duplicate entries named %q; refusing ambiguous edit", t.File, matches, want)
	}

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, f := range zr.File {
		norm := strings.TrimPrefix(strings.ReplaceAll(f.Name, "\\", "/"), "/")
		hdr := f.FileHeader
		hdr.Name = norm
		if norm == want {
			hdr.UncompressedSize64 = uint64(len(newData))
			hdr.CompressedSize64 = 0
			w, err := zw.CreateHeader(&hdr)
			if err != nil {
				_ = zw.Close()
				return "", err
			}
			if _, err := w.Write(newData); err != nil {
				_ = zw.Close()
				return "", err
			}
			continue
		}
		if err := zw.Copy(f); err != nil {
			_ = zw.Close()
			return "", err
		}
	}
	if err := zw.Close(); err != nil {
		return "", err
	}
	if err := AtomicWrite(t.File, buf.Bytes()); err != nil {
		return "", err
	}
	return bakPath, nil
}

// ListZipEntries returns all non-directory entry paths inside a ZIP archive.
func ListZipEntries(zipPath string) ([]string, error) {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	var out []string
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		out = append(out, strings.TrimPrefix(strings.ReplaceAll(f.Name, "\\", "/"), "/"))
	}
	return out, nil
}
