package gta6

import (
	"encoding/json"
	"fmt"
	"sort"

	"gta6-save-cli/internal/joaat"
	"gta6-save-cli/internal/jsav"
)

// StockVehicleInput carries catalog build metadata for adding a stock vehicle to the garage.
type StockVehicleInput struct {
	ModelHash uint32
	Name      string
	SpecHash  uint32
	Aircraft  bool
	PS5Sure   bool
}

// AddStockVehicle appends a stock catalog vehicle row into inv[0].$0x6ebbccb1 using a safe
// existing garage row as a structural template, enforcing the 40-vehicle cap and aircraft guard.
func AddStockVehicle(raw []byte, spec StockVehicleInput, allowAircraft, allowUnconfirmed bool) ([]byte, string, error) {
	if spec.Aircraft && !allowAircraft {
		return nil, "", fmt.Errorf("refusing to add aircraft %q to garage (unstable on PS5; pass --allow-aircraft to override)", spec.Name)
	}
	if !spec.PS5Sure && !allowUnconfirmed {
		return nil, "", fmt.Errorf("vehicle build %q is not marked ps5_confirmed (pass --allow-experimental to override)", spec.Name)
	}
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
	if len(models) >= MaxGaragePhone {
		return nil, "", fmt.Errorf("garage already has %d vehicles (at/above 40-vehicle phone delivery cap)", len(models))
	}
	for _, m := range models {
		if m == spec.ModelHash {
			return nil, "", fmt.Errorf("garage already contains model %s (0x%08x); phone delivery allows one per model", spec.Name, spec.ModelHash)
		}
	}

	// Pick a clean template row (prefer first non-aircraft row)
	tplIdx := 0
	for i, m := range models {
		if !RiskyAircraftModels[m] {
			tplIdx = i
			break
		}
	}

	newUID := nextFreeInventoryUID(inv)
	slotHash := joaat.Hash("slotid_vehicle_0")

	rowOverrides := map[string]int64{
		"$0xb4bfeab1": newUID,
		"$0xbe8e255c": int64(spec.ModelHash),
		"$0x12ae4287": int64(slotHash),
		"$0xe3fead7a": 1,
		"$0xd65b1f97": 0, // no stale carId pointing to another car's payload
	}

	blkBytes, _ := c.BlockBytes(BlockInventory)
	ent, _ := c.ResolveBlock(fmt.Sprintf("0x%08x", BlockInventory))
	cur, err := appendVehicleRow(ent, blkBytes, containers[0].(map[string]any), vsub, len(models), tplIdx, rowOverrides)
	if err != nil {
		return nil, "", err
	}
	rebuilt, err := c.ReplaceBlocks(map[uint32][]byte{BlockInventory: cur})
	if err != nil {
		return nil, "", err
	}
	msg := fmt.Sprintf("added vehicle %s (0x%08x) at garage index %d (uid=%d)", spec.Name, spec.ModelHash, len(models), newUID)
	return rebuilt, msg, nil
}

// ImportVehicleDonor imports a VehicleDonor JSON (exported via `garage --export-idx`) into target raw JSAV,
// minting a fresh unique 64-bit UID and optionally appending its linked 0x7e56d644 payload.
func ImportVehicleDonor(raw []byte, donor *VehicleDonor, allowAircraft bool) ([]byte, string, error) {
	if donor == nil || len(donor.RowFields) == 0 {
		return nil, "", fmt.Errorf("empty vehicle donor")
	}
	modelH, err := joaat.ParseHash(donor.ModelHash)
	if err != nil {
		return nil, "", fmt.Errorf("invalid donor model_hash %q: %w", donor.ModelHash, err)
	}
	if RiskyAircraftModels[modelH] && !allowAircraft {
		return nil, "", fmt.Errorf("donor vehicle %q is an aircraft (pass --allow-aircraft to override)", donor.Name)
	}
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
	if len(models) >= MaxGaragePhone {
		return nil, "", fmt.Errorf("garage already has %d vehicles (at/above 40-vehicle cap)", len(models))
	}

	newUID := nextFreeInventoryUID(inv)
	overrides := make(map[string]int64, len(donor.RowFields))
	for k, v := range donor.RowFields {
		if i, ok := asInt64(v); ok {
			overrides[k] = i
		}
	}
	overrides["$0xb4bfeab1"] = newUID
	overrides["$0xbe8e255c"] = int64(modelH)

	blkBytes, _ := c.BlockBytes(BlockInventory)
	ent, _ := c.ResolveBlock(fmt.Sprintf("0x%08x", BlockInventory))
	curInv, err := appendVehicleRow(ent, blkBytes, containers[0].(map[string]any), vsub, len(models), 0, overrides)
	if err != nil {
		return nil, "", err
	}
	replacements := map[uint32][]byte{BlockInventory: curInv}

	// Also append linked vehicle payload into 0x7e56d644 if donor carried one
	if donor.PayloadElem != nil {
		if pBody, ok, err := c.DecodeBlock(BlockVehPayloads); err == nil && ok && pBody != nil {
			if list, ok := pBody["$0x74b31be3"].([]any); ok {
				list = append(list, donor.PayloadElem)
				encList, err := json.Marshal(list)
				if err == nil {
					pBytes, _ := c.BlockBytes(BlockVehPayloads)
					pEnt, _ := c.ResolveBlock(fmt.Sprintf("0x%08x", BlockVehPayloads))
					pPath := jsav.ExpandBlockPath(pEnt, pBytes, "$0x74b31be3")
					if newP, _, _, err := jsav.EditJSONPath(pBytes, pPath, string(encList), false); err == nil {
						replacements[BlockVehPayloads] = newP
					}
				}
			}
		}
	}

	rebuilt, err := c.ReplaceBlocks(replacements)
	if err != nil {
		return nil, "", err
	}
	msg := fmt.Sprintf("imported donor vehicle %s (%s) at garage index %d (uid=%d)", donor.Name, donor.ModelHash, len(models), newUID)
	return rebuilt, msg, nil
}

func nextFreeInventoryUID(inv map[string]any) int64 {
	used := make(map[int64]bool)
	var maxU int64 = 3000000000000
	containers, _ := inv["$0x789bdd41"].([]any)
	for _, rawC := range containers {
		cm, ok := rawC.(map[string]any)
		if !ok {
			continue
		}
		for _, sk := range []string{"$0xfc8f2620", "$0x6ebbccb1", "$0xc500ddf4"} {
			if sub, ok := cm[sk].(map[string]any); ok {
				for _, u := range extractInt64Data(sub["$0xb4bfeab1"]) {
					used[u] = true
					if u > maxU {
						maxU = u
					}
				}
			}
		}
	}
	maxU++
	for used[maxU] {
		maxU++
	}
	return maxU
}

func appendVehicleRow(ent jsav.BlockEntry, blkBytes []byte, inv0, vsub map[string]any, rowCount, tplIdx int, overrides map[string]int64) ([]byte, error) {
	keys := make([]string, 0, len(vsub))
	for k := range vsub {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	cur := blkBytes
	for _, k := range keys {
		if rawArr, isRaw := vsub[k].([]any); isRaw && len(rawArr) == rowCount {
			var defElem any
			if tplIdx >= 0 && tplIdx < len(rawArr) {
				defElem = rawArr[tplIdx]
			}
			nextArr := append(append([]any(nil), rawArr...), defElem)
			enc, mErr := json.Marshal(nextArr)
			if mErr != nil {
				return nil, fmt.Errorf("marshal vehicle raw col %s: %w", k, mErr)
			}
			p := jsav.ExpandBlockPath(ent, cur, fmt.Sprintf("$0x789bdd41.0.$0x6ebbccb1.%s", k))
			var err error
			cur, _, _, err = jsav.EditJSONPath(cur, p, string(enc), false)
			if err != nil {
				return nil, fmt.Errorf("append vehicle raw col %s: %w", k, err)
			}
			continue
		}
		colMap, ok := vsub[k].(map[string]any)
		if !ok {
			continue
		}
		arr, ok := colMap["$data"].([]any)
		if !ok || len(arr) != rowCount {
			continue
		}
		content, _ := colMap["$content"].(string)
		var repJSON string
		if content == "float_array" {
			vals := extractFloat64Data(colMap)
			var defVal float64
			if tplIdx >= 0 && tplIdx < len(vals) {
				defVal = vals[tplIdx]
			}
			vals = append(vals, defVal)
			repJSON = formatFloat64ArrayJSON(vals)
		} else {
			vals := extractInt64Data(colMap)
			var nextV int64
			if ov, has := overrides[k]; has {
				nextV = ov
			} else if tplIdx >= 0 && tplIdx < len(vals) {
				nextV = vals[tplIdx]
			}
			vals = append(vals, nextV)
			repJSON = formatInt64ArrayJSON(vals)
		}
		p := jsav.ExpandBlockPath(ent, cur, fmt.Sprintf("$0x789bdd41.0.$0x6ebbccb1.%s.$data", k))
		var err error
		cur, _, _, err = jsav.EditJSONPath(cur, p, repJSON, false)
		if err != nil {
			return nil, fmt.Errorf("append vehicle col %s: %w", k, err)
		}
	}
	if idxNode, hasIdx := inv0["$0xabb1e011"]; hasIdx {
		oldIdx := extractInt64Data(idxNode)
		if len(oldIdx) > 0 {
			newIdx := append(append([]int64(nil), oldIdx...), (int64(rowCount)<<4)|2)
			idxPath := "$0x789bdd41.0.$0xabb1e011.$data"
			if _, isArr := idxNode.([]any); isArr {
				idxPath = "$0x789bdd41.0.$0xabb1e011"
			}
			p := jsav.ExpandBlockPath(ent, cur, idxPath)
			var err error
			cur, _, _, err = jsav.EditJSONPath(cur, p, formatInt64ArrayJSON(newIdx), false)
			if err != nil {
				return nil, fmt.Errorf("append master item index: %w", err)
			}
		}
	}
	return cur, nil
}
