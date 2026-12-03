package gta6

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"gta6-save-cli/internal/jsav"
)

// VehicleDonor is a portable JSON export of one garage vehicle row and its optional binary payload.
type VehicleDonor struct {
	ModelHash   string         `json:"model_hash"`
	Name        string         `json:"name"`
	Plate       string         `json:"plate,omitempty"`
	RowFields   map[string]any `json:"row_fields"`
	PayloadElem map[string]any `json:"payload_elem,omitempty"`
}

// ListGarage returns all garage vehicles (with resolved names, plates, and aircraft risk flags).
func ListGarage(raw []byte) ([]VehicleEntry, error) {
	rep, err := Inspect(raw, "", true)
	if err != nil {
		return nil, err
	}
	return rep.Inventory.Vehicles, nil
}

// SetVehiclePlate updates the 8-byte ASCII license plate for garage vehicle vehIdx inside block 0x7e56d644.
func SetVehiclePlate(raw []byte, vehIdx int, plateText string) ([]byte, string, error) {
	plateText = strings.ToUpper(strings.TrimSpace(plateText))
	if len(plateText) == 0 || len(plateText) > 8 {
		return nil, "", fmt.Errorf("license plate must be 1..8 ASCII characters (got %q)", plateText)
	}
	for i := 0; i < len(plateText); i++ {
		if plateText[i] < 32 || plateText[i] > 126 {
			return nil, "", fmt.Errorf("license plate must be printable ASCII (got %q)", plateText)
		}
	}
	padded := fmt.Sprintf("%-8s", plateText)

	c, err := jsav.Parse(raw)
	if err != nil {
		return nil, "", err
	}
	inv, ok, err := c.DecodeBlock(BlockInventory)
	if err != nil || !ok {
		return nil, "", fmt.Errorf("inventory block 0xd3f59a5e missing")
	}
	containers, _ := inv["$0x789bdd41"].([]any)
	if len(containers) == 0 {
		return nil, "", fmt.Errorf("primary inventory missing")
	}
	vsub, ok := containers[0].(map[string]any)["$0x6ebbccb1"].(map[string]any)
	if !ok {
		return nil, "", fmt.Errorf("vehicle sub-table $0x6ebbccb1 missing")
	}
	models := extractUint32Data(vsub["$0xbe8e255c"])
	carIDs := extractUint32Data(vsub["$0xd65b1f97"])
	altIDs := extractUint32Data(vsub["$0x6a775761"])
	if vehIdx < 0 || vehIdx >= len(models) {
		return nil, "", fmt.Errorf("vehicle index %d out of range (0..%d)", vehIdx, len(models)-1)
	}
	var wantID1, wantID2 uint32
	if vehIdx < len(carIDs) {
		wantID1 = carIDs[vehIdx]
	}
	if vehIdx < len(altIDs) {
		wantID2 = altIDs[vehIdx]
	}

	pBody, ok, err := c.DecodeBlock(BlockVehPayloads)
	if err != nil || !ok {
		return nil, "", fmt.Errorf("vehicle payload block 0x7e56d644 missing")
	}
	list, _ := pBody["$0x74b31be3"].([]any)
	matchIdx := -1
	var blobInts []int64
	for i, rawElem := range list {
		em, ok := rawElem.(map[string]any)
		if !ok {
			continue
		}
		k1, _ := asUint32(em["$0x5405a4f4"])
		k2, _ := asUint32(em["$0x1b60404d"])
		if (wantID1 != 0 && (k1 == wantID1 || k2 == wantID1)) || (wantID2 != 0 && (k1 == wantID2 || k2 == wantID2)) {
			b := extractInt64Data(em["$0x08ccb621"])
			if len(b) >= 20 {
				matchIdx = i
				blobInts = b
				break
			}
		}
	}
	if matchIdx < 0 {
		return nil, "", fmt.Errorf("vehicle #%d (%s) has no linked custom plate payload in 0x7e56d644", vehIdx, vehicleDisplayName(models[vehIdx]))
	}

	start := len(blobInts) - 20
	for i := 0; i < 8; i++ {
		blobInts[start+i] = int64(padded[i])
	}

	blkBytes, _ := c.BlockBytes(BlockVehPayloads)
	ent, _ := c.ResolveBlock(fmt.Sprintf("0x%08x", BlockVehPayloads))
	path := jsav.ExpandBlockPath(ent, blkBytes, fmt.Sprintf("$0x74b31be3.%d.$0x08ccb621.$data", matchIdx))
	newBlk, _, _, err := jsav.EditJSONPath(blkBytes, path, formatInt64ArrayJSON(blobInts), false)
	if err != nil {
		return nil, "", err
	}
	rebuilt, err := c.ReplaceBlocks(map[uint32][]byte{BlockVehPayloads: newBlk})
	if err != nil {
		return nil, "", err
	}
	msg := fmt.Sprintf("vehicle #%d (%s) plate -> %q", vehIdx, vehicleDisplayName(models[vehIdx]), strings.TrimSpace(padded))
	return rebuilt, msg, nil
}

// RemoveVehicles deletes one or more garage vehicle rows from every parallel column of inv[0].$0x6ebbccb1.
func RemoveVehicles(raw []byte, indices []int) ([]byte, []string, error) {
	c, err := jsav.Parse(raw)
	if err != nil {
		return nil, nil, err
	}
	inv, ok, err := c.DecodeBlock(BlockInventory)
	if err != nil || !ok {
		return nil, nil, fmt.Errorf("inventory block 0xd3f59a5e missing")
	}
	containers, _ := inv["$0x789bdd41"].([]any)
	if len(containers) == 0 {
		return nil, nil, fmt.Errorf("primary inventory missing")
	}
	vsub, ok := containers[0].(map[string]any)["$0x6ebbccb1"].(map[string]any)
	if !ok {
		return nil, nil, fmt.Errorf("vehicle sub-table $0x6ebbccb1 missing")
	}
	models := extractUint32Data(vsub["$0xbe8e255c"])
	delSet := make(map[int]bool, len(indices))
	var removedNames []string
	for _, idx := range indices {
		if idx < 0 || idx >= len(models) {
			return nil, nil, fmt.Errorf("vehicle index %d out of range (0..%d)", idx, len(models)-1)
		}
		if !delSet[idx] {
			delSet[idx] = true
			removedNames = append(removedNames, fmt.Sprintf("#%d %s", idx, vehicleDisplayName(models[idx])))
		}
	}
	if len(delSet) == 0 {
		return raw, nil, nil
	}

	// Edit every parallel column inside $0x6ebbccb1 (both wrapped $data dicts and raw JSON arrays) in deterministic key order
	keys := make([]string, 0, len(vsub))
	for k := range vsub {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	blkBytes, _ := c.BlockBytes(BlockInventory)
	ent, _ := c.ResolveBlock(fmt.Sprintf("0x%08x", BlockInventory))
	cur := blkBytes
	for _, k := range keys {
		if rawArr, isRaw := vsub[k].([]any); isRaw && len(rawArr) == len(models) {
			kept := make([]any, 0, len(models)-len(delSet))
			for i, elem := range rawArr {
				if !delSet[i] {
					kept = append(kept, elem)
				}
			}
			enc, mErr := json.Marshal(kept)
			if mErr != nil {
				return nil, nil, fmt.Errorf("marshal vehicle raw col %s: %w", k, mErr)
			}
			p := jsav.ExpandBlockPath(ent, cur, fmt.Sprintf("$0x789bdd41.0.$0x6ebbccb1.%s", k))
			cur, _, _, err = jsav.EditJSONPath(cur, p, string(enc), false)
			if err != nil {
				return nil, nil, fmt.Errorf("remove vehicle raw col %s: %w", k, err)
			}
			continue
		}
		colMap, ok := vsub[k].(map[string]any)
		if !ok {
			continue
		}
		arr, ok := colMap["$data"].([]any)
		if !ok || len(arr) != len(models) {
			continue
		}
		content, _ := colMap["$content"].(string)
		var keptInts []int64
		var keptFloats []float64
		isFloat := content == "float_array"
		for i, elem := range arr {
			if delSet[i] {
				continue
			}
			if isFloat {
				f, _ := asFloat64(elem)
				keptFloats = append(keptFloats, f)
			} else {
				v, _ := asInt64(elem)
				keptInts = append(keptInts, v)
			}
		}
		var repJSON string
		if isFloat {
			repJSON = formatFloat64ArrayJSON(keptFloats)
		} else {
			repJSON = formatInt64ArrayJSON(keptInts)
		}
		p := jsav.ExpandBlockPath(ent, cur, fmt.Sprintf("$0x789bdd41.0.$0x6ebbccb1.%s.$data", k))
		cur, _, _, err = jsav.EditJSONPath(cur, p, repJSON, false)
		if err != nil {
			return nil, nil, fmt.Errorf("remove vehicle col %s: %w", k, err)
		}
	}

	// Update Lucia's master item index ($0xabb1e011): drop removed table-2 rows and compact remaining table-2 row indices
	if inv0Map, ok := containers[0].(map[string]any); ok {
		if idxNode, hasIdx := inv0Map["$0xabb1e011"]; hasIdx {
			oldIdx := extractInt64Data(idxNode)
			if len(oldIdx) > 0 {
				newRowOf := make(map[int64]int64, len(models)-len(delSet))
				var nr int64
				for i := 0; i < len(models); i++ {
					if !delSet[i] {
						newRowOf[int64(i)] = nr
						nr++
					}
				}
				newIdx := make([]int64, 0, len(oldIdx)-len(delSet))
				for _, entry := range oldIdx {
					if (entry & 15) == 2 {
						oldRow := entry >> 4
						if delSet[int(oldRow)] {
							continue
						}
						if mapped, exists := newRowOf[oldRow]; exists {
							newIdx = append(newIdx, (mapped<<4)|2)
							continue
						}
					}
					newIdx = append(newIdx, entry)
				}
				idxPath := "$0x789bdd41.0.$0xabb1e011.$data"
				if _, isArr := idxNode.([]any); isArr {
					idxPath = "$0x789bdd41.0.$0xabb1e011"
				}
				p := jsav.ExpandBlockPath(ent, cur, idxPath)
				cur, _, _, err = jsav.EditJSONPath(cur, p, formatInt64ArrayJSON(newIdx), false)
				if err != nil {
					return nil, nil, fmt.Errorf("update master item index: %w", err)
				}
			}
		}
	}

	rebuilt, err := c.ReplaceBlocks(map[uint32][]byte{BlockInventory: cur})
	if err != nil {
		return nil, nil, err
	}
	return rebuilt, removedNames, nil
}

// RemoveAircraftVehicles removes all RiskyAircraftModels from garage slots.
func RemoveAircraftVehicles(raw []byte) ([]byte, []string, error) {
	vehs, err := ListGarage(raw)
	if err != nil {
		return nil, nil, err
	}
	var idxs []int
	for _, v := range vehs {
		if v.Aircraft {
			idxs = append(idxs, v.Index)
		}
	}
	if len(idxs) == 0 {
		return raw, nil, nil
	}
	return RemoveVehicles(raw, idxs)
}

// ExportVehicleDonor exports one vehicle's full column values and optional linked payload.
func ExportVehicleDonor(raw []byte, vehIdx int) (*VehicleDonor, error) {
	c, err := jsav.Parse(raw)
	if err != nil {
		return nil, err
	}
	inv, ok, err := c.DecodeBlock(BlockInventory)
	if err != nil || !ok {
		return nil, fmt.Errorf("inventory block missing")
	}
	containers, _ := inv["$0x789bdd41"].([]any)
	if len(containers) == 0 {
		return nil, fmt.Errorf("primary inventory missing")
	}
	vsub, ok := containers[0].(map[string]any)["$0x6ebbccb1"].(map[string]any)
	if !ok {
		return nil, fmt.Errorf("vehicle sub-table missing")
	}
	models := extractUint32Data(vsub["$0xbe8e255c"])
	if vehIdx < 0 || vehIdx >= len(models) {
		return nil, fmt.Errorf("vehicle index %d out of range (0..%d)", vehIdx, len(models)-1)
	}
	row := make(map[string]any)
	for k, v := range vsub {
		if cm, ok := v.(map[string]any); ok {
			if arr, ok := cm["$data"].([]any); ok && vehIdx < len(arr) {
				row[k] = arr[vehIdx]
			}
		}
	}
	plates := readVehiclePlates(c)
	carIDs := extractUint32Data(vsub["$0xd65b1f97"])
	altIDs := extractUint32Data(vsub["$0x6a775761"])
	var k1, k2 uint32
	if vehIdx < len(carIDs) {
		k1 = carIDs[vehIdx]
	}
	if vehIdx < len(altIDs) {
		k2 = altIDs[vehIdx]
	}
	plate := plates[k1]
	if plate == "" {
		plate = plates[k2]
	}
	var payloadElem map[string]any
	if pBody, ok, err := c.DecodeBlock(BlockVehPayloads); err == nil && ok {
		if list, ok := pBody["$0x74b31be3"].([]any); ok {
			for _, rawElem := range list {
				em, ok := rawElem.(map[string]any)
				if !ok {
					continue
				}
				e1, _ := asUint32(em["$0x5405a4f4"])
				e2, _ := asUint32(em["$0x1b60404d"])
				if (k1 != 0 && (e1 == k1 || e2 == k1)) || (k2 != 0 && (e1 == k2 || e2 == k2)) {
					payloadElem = em
					break
				}
			}
		}
	}
	return &VehicleDonor{
		ModelHash:   fmt.Sprintf("0x%08x", models[vehIdx]),
		Name:        vehicleDisplayName(models[vehIdx]),
		Plate:       plate,
		RowFields:   row,
		PayloadElem: payloadElem,
	}, nil
}
