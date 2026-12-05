package joaat

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"
)

// Hash computes Rockstar's case-insensitive Jenkins one-at-a-time (JOAAT) 32-bit hash.
func Hash(s string) uint32 {
	var h uint32
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		h += uint32(c)
		h += h << 10
		h ^= h >> 6
	}
	h += h << 3
	h ^= h >> 11
	h += h << 15
	return h
}

// HashExact computes case-sensitive JOAAT-32 (used for camelCase RAGE struct field keys).
func HashExact(s string) uint32 {
	var h uint32
	for i := 0; i < len(s); i++ {
		h += uint32(s[i])
		h += h << 10
		h ^= h >> 6
	}
	h += h << 3
	h ^= h >> 11
	h += h << 15
	return h
}

// FormatHex formats a uint32 hash as lowercase 0x-prefixed 8-hex-digit string.
func FormatHex(h uint32) string {
	return fmt.Sprintf("0x%08x", h)
}

// ParseHash parses a hex ("0x1234abcd", "$0x1234abcd", "1234abcd") or signed/unsigned decimal hash.
func ParseHash(s string) (uint32, error) {
	t := strings.TrimSpace(s)
	t = strings.TrimPrefix(t, "$")
	if strings.HasPrefix(t, "0x") || strings.HasPrefix(t, "0X") {
		v, err := strconv.ParseUint(t[2:], 16, 32)
		if err != nil {
			return 0, fmt.Errorf("invalid hex hash %q: %w", s, err)
		}
		return uint32(v), nil
	}
	if len(t) == 8 {
		if v, err := strconv.ParseUint(t, 16, 32); err == nil {
			return uint32(v), nil
		}
	}
	if v, err := strconv.ParseInt(t, 10, 64); err == nil {
		return uint32(v), nil
	}
	if v, err := strconv.ParseUint(t, 10, 32); err == nil {
		return uint32(v), nil
	}
	return 0, fmt.Errorf("invalid hash %q", s)
}

// Match represents one entry found in a TSV/CSV hash database (such as MIT gta6-hash-database).
type Match struct {
	Hash    string `json:"hash"`
	Name    string `json:"name"`
	Extra   string `json:"extra,omitempty"`
	LineNum int    `json:"line"`
}

// LookupTSV streams a TSV/CSV/whitespace hash database file without loading the entire
// multi-million-row file into RAM.
//   - If wantHash is non-nil, returns all rows matching that uint32 hash.
//   - If substring != "", returns rows whose name/line contains substring (case-insensitive).
//   - Stops after maxHits matches (default 50 if <= 0).
func LookupTSV(dbPath string, wantHash *uint32, substring string, maxHits int) ([]Match, error) {
	if maxHits <= 0 {
		maxHits = 50
	}
	f, err := os.Open(dbPath)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	subLower := strings.ToLower(strings.TrimSpace(substring))
	var out []Match
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
	lineNum := 0
	for sc.Scan() {
		lineNum++
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		var fields []string
		if strings.Contains(line, "\t") {
			fields = strings.Split(line, "\t")
		} else if strings.Contains(line, ",") {
			fields = strings.Split(line, ",")
		} else {
			fields = strings.Fields(line)
		}
		if len(fields) < 2 {
			continue
		}
		h, err := ParseHash(fields[0])
		if err != nil {
			continue // skip header row
		}
		name := strings.TrimSpace(fields[1])
		extra := ""
		if len(fields) > 2 {
			extra = strings.TrimSpace(strings.Join(fields[2:], " | "))
		}
		if wantHash != nil && h != *wantHash {
			continue
		}
		if subLower != "" && !strings.Contains(strings.ToLower(name), subLower) && !strings.Contains(strings.ToLower(extra), subLower) {
			continue
		}
		out = append(out, Match{
			Hash:    FormatHex(h),
			Name:    name,
			Extra:   extra,
			LineNum: lineNum,
		})
		if len(out) >= maxHits {
			break
		}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return out, nil
}
