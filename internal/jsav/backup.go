package jsav

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync/atomic"
	"time"
)

var backupSeq uint64

// BackupInfo describes one .orig.bak or timestamped .bak snapshot next to a save file.
type BackupInfo struct {
	Name   string `json:"name"`
	Path   string `json:"path"`
	IsOrig bool   `json:"is_orig"`
	Size   int64  `json:"size_bytes"`
	SHA256 string `json:"sha256"`
}

// CreateBackup writes an .orig.bak (once, if absent) and a unique monotonic .bak snapshot
// next to filePath before modifying filePath. Returns the newest backup path.
func CreateBackup(filePath string, original []byte) (string, error) {
	origBak := filePath + ".orig.bak"
	if _, err := os.Stat(origBak); os.IsNotExist(err) {
		if err := AtomicWrite(origBak, original); err != nil {
			return "", fmt.Errorf("create orig backup: %w", err)
		}
	}
	seq := atomic.AddUint64(&backupSeq, 1)
	ts := time.Now().UTC().Format("20060102T150405.000000000Z")
	bakPath := fmt.Sprintf("%s.%s_%04d.bak", filePath, ts, seq)
	if err := AtomicWrite(bakPath, original); err != nil {
		return "", fmt.Errorf("create backup: %w", err)
	}
	return bakPath, nil
}

// AtomicWrite writes data to a temporary sibling file and atomically renames it into place.
func AtomicWrite(dst string, data []byte) error {
	dir := filepath.Dir(dst)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".gta6lab-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, dst); err != nil {
		// On Windows os.Rename may fail if dst exists; remove and retry cleanly.
		if removeErr := os.Remove(dst); removeErr == nil {
			if err2 := os.Rename(tmpName, dst); err2 == nil {
				cleanup = false
				return nil
			}
		}
		return err
	}
	cleanup = false
	return nil
}

// ListBackups lists .orig.bak and timestamped .bak snapshots for filePath, newest first.
func ListBackups(filePath string) ([]BackupInfo, error) {
	dir := filepath.Dir(filePath)
	base := filepath.Base(filePath)
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	prefix := base + "."
	var out []BackupInfo
	for _, e := range ents {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if !strings.HasPrefix(name, prefix) || !strings.HasSuffix(name, ".bak") {
			continue
		}
		full := filepath.Join(dir, name)
		data, err := os.ReadFile(full)
		if err != nil {
			continue
		}
		sum := sha256.Sum256(data)
		out = append(out, BackupInfo{
			Name:   name,
			Path:   full,
			IsOrig: name == base+".orig.bak",
			Size:   int64(len(data)),
			SHA256: hex.EncodeToString(sum[:]),
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].IsOrig != out[j].IsOrig {
			return !out[i].IsOrig // timestamped newest first, .orig.bak last
		}
		return out[i].Name > out[j].Name
	})
	return out, nil
}

// RestoreBackup restores the newest .bak (or .orig.bak when restoreOrig is true) to filePath.
func RestoreBackup(filePath string, restoreOrig, apply bool) (BackupInfo, string, error) {
	baks, err := ListBackups(filePath)
	if err != nil {
		return BackupInfo{}, "", err
	}
	if len(baks) == 0 {
		return BackupInfo{}, "", fmt.Errorf("no .bak snapshots found for %q", filePath)
	}
	var chosen *BackupInfo
	if restoreOrig {
		for i := range baks {
			if baks[i].IsOrig {
				chosen = &baks[i]
				break
			}
		}
		if chosen == nil {
			return BackupInfo{}, "", fmt.Errorf("no .orig.bak found for %q", filePath)
		}
	} else {
		chosen = &baks[0]
	}
	if !apply {
		return *chosen, "", nil
	}
	cur, err := os.ReadFile(filePath)
	if err != nil {
		return BackupInfo{}, "", err
	}
	safetyBak, err := CreateBackup(filePath, cur)
	if err != nil {
		return BackupInfo{}, "", err
	}
	restored, err := os.ReadFile(chosen.Path)
	if err != nil {
		return BackupInfo{}, "", err
	}
	if err := AtomicWrite(filePath, restored); err != nil {
		return BackupInfo{}, "", err
	}
	return *chosen, safetyBak, nil
}
