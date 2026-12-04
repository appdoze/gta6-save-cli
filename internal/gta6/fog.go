package gta6

import (
	"encoding/json"
	"fmt"
	"strings"

	"gta6-save-cli/internal/jsav"
)

// FogRegionInput describes one Fog of War entry to ensure is revealed.
type FogRegionInput struct {
	Hash uint32
	Kind string // "named" -> type 2, "cell" -> type 1
}

// BuiltinFogRegions returns all 889 GTA VI Fog of War regions (52 named + 837 cells)
// from Save Garage 1.49.0 engine/fogdata.py so --reveal-map works offline too.
func BuiltinFogRegions() []FogRegionInput {
	out := make([]FogRegionInput, 0, len(builtinNamedRegions)+len(builtinFogCells))
	for _, nr := range builtinNamedRegions {
		out = append(out, FogRegionInput{Hash: nr.RegionID, Kind: "named"})
	}
	for _, cell := range builtinFogCells {
		out = append(out, FogRegionInput{Hash: cell, Kind: "cell"})
	}
	return out
}

// RevealAllFog adds every missing named region (type 2) and grid cell (type 1) from regions
// (falling back to the built-in 889 Save Garage 1.49.0 regions when regions is empty) into
// block 0x6ac593ca.$0x31bfd061 and sets all 52 'Region visited' (0x0f4a0603) bool stats to true.
func RevealAllFog(raw []byte, regions []FogRegionInput) ([]byte, []string, error) {
	return RevealAllFogWithOptions(raw, regions, "")
}

// RevealAllFogWithOptions implements Save Garage 1.49.0 engine/fog.py:
//   - Appends every missing known region to FogOfWar 0x6ac593ca.$0x31bfd061 without disturbing existing entries
//   - Sets all 52 'Region visited' (0x0f4a0603) bool stats to true (when stats block 0x0635cbd9 exists)
//   - Optional leaveRegion ("auto" or a named region key/label such as "maroonkey" / "Maroon Key"):
//     leaves that single unvisited & unrevealed named region out of BOTH FogOfWar and 0x0f4a0603
//     so the player can enter it in-game to pop "The Goodtime State" trophy. Refuses if already
//     visited (fog_leave_visited) or already on the map list (fog_leave_revealed).
func RevealAllFogWithOptions(raw []byte, regions []FogRegionInput, leaveRegion string) ([]byte, []string, error) {
	if len(regions) == 0 {
		regions = BuiltinFogRegions()
	}
	c, err := jsav.Parse(raw)
	if err != nil {
		return nil, nil, err
	}
	body, ok, err := c.DecodeBlock(BlockFogOfWar)
	if err != nil || !ok || body == nil {
		return nil, nil, fmt.Errorf("FogOfWar block 0x6ac593ca missing")
	}
	list, ok := body["$0x31bfd061"].([]any)
	if !ok {
		return nil, nil, fmt.Errorf("FogOfWar region list $0x31bfd061 missing")
	}

	existing := make(map[uint32]bool, len(list))
	outList := make([]map[string]any, 0, len(list)+len(regions))
	for _, rawElem := range list {
		em, ok := rawElem.(map[string]any)
		if !ok {
			continue
		}
		if h, okH := asUint32(em["$0xbf2c8a79"]); okH {
			existing[h] = true
		}
		outList = append(outList, em)
	}

	// Open stats editor (optional on synthetic minimal fixtures without BlockStats)
	var st *statsEditor
	if _, hasStats := c.BlockBytes(BlockStats); hasStats {
		st, _ = newStatsEditor(c)
	}

	// Resolve optional leaveRegion (Save Garage 1.49.0 engine/fog.py:173-225)
	var skipKey string
	var skipID uint32
	var skipDisplay string
	if lr := strings.TrimSpace(leaveRegion); lr != "" {
		byKey := make(map[string]namedMapRegion, len(builtinNamedRegions))
		for _, nr := range builtinNamedRegions {
			byKey[nr.Key] = nr
		}
		isOpen := func(nr namedMapRegion) bool {
			if existing[nr.RegionID] {
				return false
			}
			if st != nil {
				v, okV := st.getBool(StatRegionVisited, nr.RegionID, nil)
				if !okV || v {
					return false
				}
			}
			return true
		}
		if strings.EqualFold(lr, "auto") {
			found := false
			for _, pk := range leaveRegionPreferOrder {
				if nr, ok := byKey[pk]; ok && isOpen(nr) {
					skipKey, skipID, skipDisplay = nr.Key, nr.RegionID, nr.Display
					found = true
					break
				}
			}
			if !found {
				for _, nr := range builtinNamedRegions {
					if isOpen(nr) {
						skipKey, skipID, skipDisplay = nr.Key, nr.RegionID, nr.Display
						found = true
						break
					}
				}
			}
			if !found {
				return nil, nil, fmt.Errorf("no unvisited & unrevealed named region available to leave (all 52 named regions already on map or visited)")
			}
		} else {
			q := strings.ToLower(strings.TrimPrefix(lr, "region_"))
			var matched *namedMapRegion
			for i := range builtinNamedRegions {
				nr := &builtinNamedRegions[i]
				if strings.EqualFold(nr.Key, q) || strings.EqualFold(nr.Display, lr) || strings.EqualFold(nr.StatQual, lr) {
					matched = nr
					break
				}
			}
			if matched == nil {
				return nil, nil, fmt.Errorf("unknown map region %q for --leave-region (use 'auto' or a region name like 'maroonkey' / 'Maroon Key')", leaveRegion)
			}
			if st != nil {
				v, okV := st.getBool(StatRegionVisited, matched.RegionID, nil)
				if !okV || v {
					return nil, nil, fmt.Errorf("cannot leave region %s: already visited (fog_leave_visited)", matched.Display)
				}
			}
			if existing[matched.RegionID] {
				return nil, nil, fmt.Errorf("cannot leave region %s: already revealed on map (fog_leave_revealed)", matched.Display)
			}
			skipKey, skipID, skipDisplay = matched.Key, matched.RegionID, matched.Display
		}
	}

	addedNamed, addedCells := 0, 0
	for _, r := range regions {
		if existing[r.Hash] || (skipID != 0 && r.Hash == skipID) {
			continue
		}
		existing[r.Hash] = true
		flag := 1
		if r.Kind == "named" {
			flag = 2
			addedNamed++
		} else {
			addedCells++
		}
		outList = append(outList, map[string]any{
			"$0xbf2c8a79": uint64(r.Hash),
			"$0x9e96c714": flag,
		})
	}

	// Set 'Region visited' (0x0f4a0603) bool stats for every revealed named region except skipKey
	visitedSet := 0
	if st != nil {
		for _, nr := range builtinNamedRegions {
			if skipKey != "" && nr.Key == skipKey {
				continue
			}
			if v, okV := st.getBool(StatRegionVisited, nr.RegionID, nil); okV && !v {
				if st.setBool(StatRegionVisited, nr.RegionID, nil, true) {
					visitedSet++
				}
			}
		}
	}

	if addedNamed == 0 && addedCells == 0 && visitedSet == 0 {
		return raw, []string{fmt.Sprintf("FogOfWar already has all %d regions revealed and Region visited flags set", len(existing))}, nil
	}

	replacements := make(map[uint32][]byte)
	var actions []string

	if addedNamed > 0 || addedCells > 0 {
		encoded, err := json.Marshal(outList)
		if err != nil {
			return nil, nil, err
		}
		blkBytes, _ := c.BlockBytes(BlockFogOfWar)
		ent, _ := c.ResolveBlock(fmt.Sprintf("0x%08x", BlockFogOfWar))
		path := jsav.ExpandBlockPath(ent, blkBytes, "$0x31bfd061")
		newBlk, _, _, err := jsav.EditJSONPath(blkBytes, path, string(encoded), false)
		if err != nil {
			return nil, nil, err
		}
		replacements[BlockFogOfWar] = newBlk
		msg := fmt.Sprintf("FogOfWar revealed +%d named & +%d cell regions (total %d)", addedNamed, addedCells, len(outList))
		if skipDisplay != "" {
			msg += fmt.Sprintf(" [EXPERIMENTAL: left %s (%s) unrevealed/unvisited for map trophy]", skipDisplay, skipKey)
		}
		actions = append(actions, msg)
	}
	if visitedSet > 0 && st != nil {
		if newStats, changed, errW := st.writeBlock(c); errW != nil {
			return nil, nil, errW
		} else if changed {
			replacements[BlockStats] = newStats
			actions = append(actions, fmt.Sprintf("Region visited (0x0f4a0603): marked +%d named regions visited [Save Garage 1.49.0]", visitedSet))
		}
	}

	rebuilt, err := c.ReplaceBlocks(replacements)
	if err != nil {
		return nil, nil, err
	}
	return rebuilt, actions, nil
}
