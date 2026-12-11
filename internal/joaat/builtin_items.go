package joaat

import (
	"bufio"
	"bytes"
	"compress/gzip"
	_ "embed"
	"strings"
	"sync"
)

//go:embed save_items.tsv.gz
var embeddedSaveItemsGZ []byte

// ItemEntry describes a decoded GTA VI hash from MIT NotHGM/gta6-hash-database
// (data/save/items.tsv, slots.tsv, stat_bases.tsv, contributions/save-garage-engine.tsv at commit 66a512b),
// merged with confirmed-only hashes from MIT tarekmania/gta6-namehash (confirmed.json: +7,807
// verified lowercase/case-sensitive RAGE names) plus +53 verified RPF9/save-hash
// names (14,561 total named entries offline).
type ItemEntry struct {
	Hash       string `json:"hash"`
	Name       string `json:"name,omitempty"`
	Confidence string `json:"confidence,omitempty"`
	GameLabel  string `json:"game_label,omitempty"`
	Meaning    string `json:"meaning,omitempty"`
	Source     string `json:"source,omitempty"`
}

var (
	builtinItemsOnce sync.Once
	builtinItemsMap  map[uint32]ItemEntry
	builtinItemsList []ItemEntry
	builtinNamedCnt  int
)

func loadBuiltinItems() {
	builtinItemsOnce.Do(func() {
		builtinItemsMap = make(map[uint32]ItemEntry, 6200)
		gz, err := gzip.NewReader(bytes.NewReader(embeddedSaveItemsGZ))
		if err != nil {
			return
		}
		defer gz.Close()
		sc := bufio.NewScanner(gz)
		sc.Buffer(make([]byte, 64*1024), 2*1024*1024)
		for sc.Scan() {
			line := sc.Text()
			if line == "" || strings.HasPrefix(line, "hash\t") {
				continue
			}
			fields := strings.Split(line, "\t")
			if len(fields) < 2 {
				continue
			}
			h, err := ParseHash(fields[0])
			if err != nil {
				continue
			}
			ent := ItemEntry{Hash: FormatHex(h), Name: strings.TrimSpace(fields[1])}
			if len(fields) > 2 {
				ent.Confidence = strings.TrimSpace(fields[2])
			}
			if len(fields) > 3 {
				ent.GameLabel = strings.TrimSpace(fields[3])
			}
			if len(fields) > 4 {
				ent.Meaning = strings.TrimSpace(fields[4])
			}
			if len(fields) > 7 {
				ent.Source = strings.TrimSpace(fields[7])
			}
			if ent.Name == "" && ent.GameLabel == "" && ent.Meaning == "" {
				continue
			}
			if ent.Name != "" {
				builtinNamedCnt++
			}
			builtinItemsMap[h] = ent
			builtinItemsList = append(builtinItemsList, ent)
		}
	})
}

// BuiltinNamedItemCount returns the number of named items embedded from MIT gta6-hash-database.
func BuiltinNamedItemCount() int {
	loadBuiltinItems()
	return builtinNamedCnt
}

// LookupBuiltinItem looks up a uint32 hash in the embedded MIT gta6-hash-database items.tsv table.
func LookupBuiltinItem(h uint32) (ItemEntry, bool) {
	loadBuiltinItems()
	ent, ok := builtinItemsMap[h]
	return ent, ok
}

// SearchBuiltinItems searches embedded MIT gta6-hash-database items by substring across name, game_label, and meaning.
func SearchBuiltinItems(query string, maxHits int) []ItemEntry {
	loadBuiltinItems()
	if maxHits <= 0 {
		maxHits = 50
	}
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return nil
	}
	var out []ItemEntry
	for _, ent := range builtinItemsList {
		if strings.Contains(strings.ToLower(ent.Name), q) ||
			strings.Contains(strings.ToLower(ent.GameLabel), q) ||
			strings.Contains(strings.ToLower(ent.Meaning), q) {
			out = append(out, ent)
			if len(out) >= maxHits {
				break
			}
		}
	}
	return out
}
