package gta6

import (
	"fmt"
	"strconv"

	"gta6-save-cli/internal/jsav"
)

// StandoutSerialCollision describes a garage vehicle whose serial ($0x851442d9) equals its
// non-zero V_PRESET hash ($0xcba9e511) or duplicates another garage car's serial.
// PS5-tested Dec 9 (Starocean101 / Save Garage): using a preset hash as V_SERIAL causes the
// game to strip added parts back to stock or keep story trackers on standout cars like the Slamvan.
type StandoutSerialCollision struct {
	VehIndex int
	Model    uint32
	Serial   uint32
	Preset   uint32
	Reason   string
}

// CheckStandoutSerials scans inv[0].$0x6ebbccb1 for vehicles whose serial ($0x851442d9)
// collides with their V_PRESET hash ($0xcba9e511) or duplicates another car's non-zero serial.
func CheckStandoutSerials(inv map[string]any) []StandoutSerialCollision {
	containers, _ := inv["$0x789bdd41"].([]any)
	if len(containers) == 0 {
		return nil
	}
	inv0, ok := containers[0].(map[string]any)
	if !ok {
		return nil
	}
	vsub, ok := inv0["$0x6ebbccb1"].(map[string]any)
	if !ok {
		return nil
	}
	models := extractUint32Data(vsub["$0xbe8e255c"])
	serials := extractUint32Data(vsub["$0x851442d9"])
	presets := extractUint32Data(vsub["$0xcba9e511"])
	if len(serials) == 0 {
		return nil
	}
	seen := make(map[uint32]int, len(serials))
	var out []StandoutSerialCollision
	for i := 0; i < len(serials); i++ {
		s := serials[i]
		if s == 0 {
			continue
		}
		var m, p uint32
		if i < len(models) {
			m = models[i]
		}
		if i < len(presets) {
			p = presets[i]
		}
		if p != 0 && s == p {
			out = append(out, StandoutSerialCollision{
				VehIndex: i,
				Model:    m,
				Serial:   s,
				Preset:   p,
				Reason:   "serial matches V_PRESET hash",
			})
			continue
		}
		if prev, dup := seen[s]; dup {
			out = append(out, StandoutSerialCollision{
				VehIndex: i,
				Model:    m,
				Serial:   s,
				Preset:   p,
				Reason:   fmt.Sprintf("duplicate serial with vehicle #%d", prev),
			})
			continue
		}
		seen[s] = i
	}
	return out
}

// RepairStandoutSerials assigns a fresh unique serial ($0x851442d9) to every garage vehicle
// whose serial collides with its V_PRESET ($0xcba9e511) or duplicates another car's serial,
// and updates any matching $0xfc9de891 tracking reference in ScriptVehicleTracking (0x39f9d084).
func RepairStandoutSerials(raw []byte) ([]byte, []string, error) {
	c, err := jsav.Parse(raw)
	if err != nil {
		return nil, nil, err
	}
	inv, ok, err := c.DecodeBlock(BlockInventory)
	if err != nil || !ok {
		return nil, nil, fmt.Errorf("inventory block 0xd3f59a5e missing")
	}
	cols := CheckStandoutSerials(inv)
	if len(cols) == 0 {
		return raw, nil, nil
	}
	containers, _ := inv["$0x789bdd41"].([]any)
	inv0 := containers[0].(map[string]any)
	vsub := inv0["$0x6ebbccb1"].(map[string]any)
	serials := extractUint32Data(vsub["$0x851442d9"])
	presets := extractUint32Data(vsub["$0xcba9e511"])

	used := make(map[uint32]bool, len(serials)+len(presets))
	for _, s := range serials {
		if s != 0 {
			used[s] = true
		}
	}
	for _, p := range presets {
		if p != 0 {
			used[p] = true
		}
	}

	nextSerial := uint32(0x63000001)
	dirty := make(map[int]string, len(cols))
	remap := make(map[uint32]uint32, len(cols))
	var actions []string
	for _, col := range cols {
		for used[nextSerial] {
			nextSerial++
		}
		used[nextSerial] = true
		dirty[col.VehIndex] = strconv.FormatInt(int64(int32(nextSerial)), 10)
		if col.Preset != 0 && col.Serial == col.Preset {
			remap[col.Serial] = nextSerial
		}
		actions = append(actions, fmt.Sprintf("reassigned standout vehicle #%d (%s) serial 0x%08x -> 0x%08x (%s)",
			col.VehIndex, vehicleDisplayName(col.Model), col.Serial, nextSerial, col.Reason))
		nextSerial++
	}

	invBytes, _ := c.BlockBytes(BlockInventory)
	invEnt, _ := c.ResolveBlock(fmt.Sprintf("0x%08x", BlockInventory))
	rel := "$0x789bdd41.0.$0x6ebbccb1.$0x851442d9"
	if _, isMap := vsub["$0x851442d9"].(map[string]any); isMap {
		rel += ".$data"
	}
	fullPath := jsav.ExpandBlockPath(invEnt, invBytes, rel)
	origArr, err := jsav.GetJSONPath(invBytes, fullPath)
	if err != nil {
		return nil, nil, fmt.Errorf("read vehicle serials: %w", err)
	}
	spliced, err := spliceJSONArrayTokens(origArr, dirty)
	if err != nil {
		return nil, nil, fmt.Errorf("splice vehicle serials: %w", err)
	}
	newInvBytes, _, _, err := jsav.EditJSONPath(invBytes, fullPath, spliced, false)
	if err != nil {
		return nil, nil, err
	}
	repl := map[uint32][]byte{BlockInventory: newInvBytes}

	// Sync ScriptVehicleTracking (0x39f9d084) references for remapped preset-collision serials
	if len(remap) > 0 {
		if tBytes, hasT := c.BlockBytes(BlockVehTracking); hasT {
			if tBody, okT, _ := c.DecodeBlock(BlockVehTracking); okT && tBody != nil {
				if wrap, okW := tBody["$0x45a134ec"].(map[string]any); okW {
					tEnt, _ := c.ResolveBlock(fmt.Sprintf("0x%08x", BlockVehTracking))
					curT := tBytes
					tChanged := false
					for _, lk := range []string{"$0x0e889caa", "$0xe2508dec", "$0x464def97", "$0xdc7073fc"} {
						arr, okA := wrap[lk].([]any)
						if !okA {
							continue
						}
						for i, el := range arr {
							em, okM := el.(map[string]any)
							if !okM {
								continue
							}
							if sv, okS := asUint32(em["$0xfc9de891"]); okS {
								if nv, hit := remap[sv]; hit {
									tp := jsav.ExpandBlockPath(tEnt, curT, fmt.Sprintf("$0x45a134ec.%s.%d.$0xfc9de891", lk, i))
									if nxt, _, _, eErr := jsav.EditJSONPath(curT, tp, strconv.FormatInt(int64(int32(nv)), 10), false); eErr == nil {
										curT = nxt
										tChanged = true
									}
								}
							}
						}
					}
					if tChanged {
						repl[BlockVehTracking] = curT
					}
				}
			}
		}
	}

	rebuilt, err := c.ReplaceBlocks(repl)
	if err != nil {
		return nil, nil, err
	}
	return rebuilt, actions, nil
}
