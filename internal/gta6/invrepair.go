package gta6

import (
	"encoding/json"
	"fmt"
	"sort"

	"gta6-save-cli/internal/jsav"
)

// invRepairPlan summarizes Save Garage 1.49.0 engine/invrepair.py diagnostics for one character:
//   - DuplicateRows: exact copies of a row across every parallel column in the same list (later copies dropped)
//   - ItemsListedTwice: repeated (pos << 4) | list entries in $0xabb1e011 (later copies dropped)
type invRepairPlan struct {
	CharIdx          int
	CharName         string
	DuplicateRows    int
	ItemsListedTwice int
	DropByList       map[int]map[int]bool // 1-based list index (1..5) -> set of 0-based row positions to drop
	NewItems         []int64              // rebuilt $0xabb1e011 with duplicates removed & positions shifted down
	ItemsChanged     bool
}

func diagnoseCharInventoryDuplicates(cm map[string]any, charIdx int, charName string) (*invRepairPlan, error) {
	plan := &invRepairPlan{
		CharIdx:    charIdx,
		CharName:   charName,
		DropByList: make(map[int]map[int]bool),
	}

	type rowEntry struct {
		list int
		pos  int
		key  string
	}
	var allRows []rowEntry
	exists := make(map[int64]bool)

	for ti, tkey := range inventoryTableKeys {
		listNum := ti + 1
		sub, ok := cm[tkey].(map[string]any)
		if !ok {
			continue
		}
		guids := extractInt64Data(sub["$0xb4bfeab1"])
		n := len(guids)
		if n == 0 {
			continue
		}
		colKeys := make([]string, 0, len(sub))
		colVals := make(map[string][]any, len(sub))
		for ck, cv := range sub {
			var arr []any
			switch v := cv.(type) {
			case []any:
				arr = v
			case map[string]any:
				arr, _ = v["$data"].([]any)
			}
			if len(arr) != n {
				continue
			}
			colKeys = append(colKeys, ck)
			colVals[ck] = arr
		}
		sort.Strings(colKeys)
		for pos := 0; pos < n; pos++ {
			rowObj := make([]any, len(colKeys))
			for j, ck := range colKeys {
				rowObj[j] = colVals[ck][pos]
			}
			kb, _ := json.Marshal(rowObj)
			allRows = append(allRows, rowEntry{list: listNum, pos: pos, key: string(kb)})
			exists[(int64(pos)<<4)|int64(listNum)] = true
		}
	}

	firstSeen := make(map[string]bool, len(allRows))
	want := make(map[int64]int, len(allRows))
	for _, r := range allRows {
		sig := fmt.Sprintf("%d:%s", r.list, r.key)
		if firstSeen[sig] {
			if plan.DropByList[r.list] == nil {
				plan.DropByList[r.list] = make(map[int]bool)
			}
			plan.DropByList[r.list][r.pos] = true
			plan.DuplicateRows++
		} else {
			firstSeen[sig] = true
			want[(int64(r.pos)<<4)|int64(r.list)]++
		}
	}

	items := extractInt64Data(cm["$0xabb1e011"])
	if len(items) == 0 {
		return plan, nil
	}

	newPos := func(listNum, pos int) int {
		dropped := plan.DropByList[listNum]
		shift := 0
		for dp := range dropped {
			if dp < pos {
				shift++
			}
		}
		return pos - shift
	}

	seen := make(map[int64]int, len(items))
	rebuilt := make([]int64, 0, len(items))
	for _, it := range items {
		listNum := int(it & 0xf)
		pos := int(it >> 4)
		if !exists[it] {
			rebuilt = append(rebuilt, it)
			continue
		}
		if plan.DropByList[listNum][pos] {
			continue
		}
		seen[it]++
		if seen[it] > want[it] {
			plan.ItemsListedTwice++
			continue
		}
		rebuilt = append(rebuilt, (int64(newPos(listNum, pos))<<4)|int64(listNum))
	}

	if len(rebuilt) != len(items) {
		plan.ItemsChanged = true
	} else {
		for i := range rebuilt {
			if rebuilt[i] != items[i] {
				plan.ItemsChanged = true
				break
			}
		}
	}
	plan.NewItems = rebuilt
	return plan, nil
}

// RepairInventoryDuplicates removes exact duplicate rows across all 5 parallel inventory lists
// and repeated $0xabb1e011 master index entries for both Lucia and Jason, shifting downstream
// positions down cleanly (Save Garage 1.49.0 engine/invrepair.py, experimental).
func RepairInventoryDuplicates(raw []byte) ([]byte, []string, error) {
	c, err := jsav.Parse(raw)
	if err != nil {
		return nil, nil, err
	}
	inv, ok, err := c.DecodeBlock(BlockInventory)
	if err != nil || !ok || inv == nil {
		return nil, nil, fmt.Errorf("inventory block 0xd3f59a5e missing")
	}
	containers, _ := inv["$0x789bdd41"].([]any)
	blkBytes, _ := c.BlockBytes(BlockInventory)
	ent, _ := c.ResolveBlock(fmt.Sprintf("0x%08x", BlockInventory))
	names := []string{"Lucia", "Jason"}

	cur := blkBytes
	var actions []string
	anyChanged := false

	for ci, rawC := range containers {
		cm, ok := rawC.(map[string]any)
		if !ok {
			continue
		}
		who := fmt.Sprintf("Inventory %d", ci)
		if ci < len(names) {
			who = names[ci]
		}
		plan, err := diagnoseCharInventoryDuplicates(cm, ci, who)
		if err != nil {
			return nil, nil, err
		}
		if plan.DuplicateRows == 0 && plan.ItemsListedTwice == 0 {
			continue
		}
		for ti, tkey := range inventoryTableKeys {
			dropped := plan.DropByList[ti+1]
			if len(dropped) == 0 {
				continue
			}
			sub, ok := cm[tkey].(map[string]any)
			if !ok {
				continue
			}
			colKeys := make([]string, 0, len(sub))
			for ck := range sub {
				colKeys = append(colKeys, ck)
			}
			sort.Strings(colKeys)
			for _, ck := range colKeys {
				cv := sub[ck]
				switch v := cv.(type) {
				case []any:
					kept := make([]any, 0, len(v)-len(dropped))
					for i, el := range v {
						if !dropped[i] {
							kept = append(kept, el)
						}
					}
					enc, err := json.Marshal(kept)
					if err != nil {
						return nil, nil, err
					}
					p := jsav.ExpandBlockPath(ent, cur, fmt.Sprintf("$0x789bdd41.%d.%s.%s", ci, tkey, ck))
					cur, _, _, err = jsav.EditJSONPath(cur, p, string(enc), false)
					if err != nil {
						return nil, nil, err
					}
				case map[string]any:
					arr, okA := v["$data"].([]any)
					if !okA {
						continue
					}
					content, _ := v["$content"].(string)
					var repJSON string
					if content == "float_array" {
						vals := extractFloat64Data(v)
						kept := make([]float64, 0, len(vals)-len(dropped))
						for i, el := range vals {
							if !dropped[i] {
								kept = append(kept, el)
							}
						}
						repJSON = formatFloat64ArrayJSON(kept)
					} else {
						vals := extractInt64Data(v)
						kept := make([]int64, 0, len(vals)-len(dropped))
						for i, el := range vals {
							if !dropped[i] {
								kept = append(kept, el)
							}
						}
						repJSON = formatInt64ArrayJSON(kept)
					}
					_ = arr
					p := jsav.ExpandBlockPath(ent, cur, fmt.Sprintf("$0x789bdd41.%d.%s.%s.$data", ci, tkey, ck))
					cur, _, _, err = jsav.EditJSONPath(cur, p, repJSON, false)
					if err != nil {
						return nil, nil, err
					}
				}
			}
		}
		if plan.ItemsChanged {
			idxNode := cm["$0xabb1e011"]
			idxPath := fmt.Sprintf("$0x789bdd41.%d.$0xabb1e011.$data", ci)
			if _, isArr := idxNode.([]any); isArr {
				idxPath = fmt.Sprintf("$0x789bdd41.%d.$0xabb1e011", ci)
			}
			p := jsav.ExpandBlockPath(ent, cur, idxPath)
			cur, _, _, err = jsav.EditJSONPath(cur, p, formatInt64ArrayJSON(plan.NewItems), false)
			if err != nil {
				return nil, nil, err
			}
		}
		anyChanged = true
		actions = append(actions, fmt.Sprintf("[EXPERIMENTAL — Save Garage 1.49.0 invrepair] %s: removed %d exact duplicate row(s) and %d repeated $0xabb1e011 Items entry/entries", who, plan.DuplicateRows, plan.ItemsListedTwice))
	}

	if !anyChanged {
		return raw, nil, nil
	}
	rebuilt, err := c.ReplaceBlocks(map[uint32][]byte{BlockInventory: cur})
	if err != nil {
		return nil, nil, err
	}
	return rebuilt, actions, nil
}
