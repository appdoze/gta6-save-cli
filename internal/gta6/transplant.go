package gta6

import (
	"fmt"
	"strconv"
	"strings"

	"gta6-save-cli/internal/jsav"
)

// Transplant copies verified whole-block subsystems from donorRaw into targetRaw
// while keeping every other block in targetRaw byte-for-byte untouched.
// Supported subsystems: "fog", "challenges", "tools", "looks", "clock", "relationship".
//   - "tools" copies both unlock list blocks 0x7f587594 AND 0x6df5d2cf (when present).
//   - "clock" copies SimpleVariables (0x765fb4e3), Persistence clock mirror (0x5399d3f4),
//     AND syncs ScriptInitialSpawn.LastTimeOfDay ($0x98775f68 in 0xec2a7ce9).
func Transplant(donorRaw, targetRaw []byte, subsystems []string) ([]byte, []string, error) {
	donor, err := jsav.Parse(donorRaw)
	if err != nil {
		return nil, nil, fmt.Errorf("parse donor JSAV: %w", err)
	}
	target, err := jsav.Parse(targetRaw)
	if err != nil {
		return nil, nil, fmt.Errorf("parse target JSAV: %w", err)
	}

	type blkSpec struct {
		hash     uint32
		desc     string
		optional bool
	}
	subMap := map[string][]blkSpec{
		"fog":        {{BlockFogOfWar, "Fog of War (0x6ac593ca)", false}},
		"challenges": {{BlockChallenges, "Challenges / Achievements / Cheats (0x3000010d)", false}},
		"tools": {
			{BlockToolsUnlock, "Unlock list page 1 (0x7f587594)", false},
			{BlockUnlockList0, "Unlock list page 0 (0x6df5d2cf)", true},
		},
		"looks": {{BlockLooks, "Looks / Wardrobe (0x9653b39d)", false}},
		"clock": {
			{BlockWorldClock, "World clock / SimpleVariables (0x765fb4e3)", false},
			{BlockWorldPersist, "World clock / Persistence mirror (0x5399d3f4)", true},
		},
		"relationship": {{BlockPlayer, "Player / Relationship (0x22a87829)", false}},
	}

	replacements := map[uint32][]byte{}
	var actions []string
	wantClockSpawnSync := false

	for _, rawSub := range subsystems {
		for _, part := range strings.Split(rawSub, ",") {
			key := strings.ToLower(strings.TrimSpace(part))
			if key == "" {
				continue
			}
			specs, ok := subMap[key]
			if !ok {
				return nil, nil, fmt.Errorf("unknown transplant subsystem %q (supported: fog, challenges, tools, looks, clock, relationship)", key)
			}
			if key == "clock" {
				wantClockSpawnSync = true
			}
			for _, spec := range specs {
				blk, okD := donor.BlockBytes(spec.hash)
				_, okT := target.BlockBytes(spec.hash)
				if !okD || !okT {
					if spec.optional {
						continue
					}
					if !okD {
						return nil, nil, fmt.Errorf("donor save missing %s", spec.desc)
					}
					return nil, nil, fmt.Errorf("target save missing %s", spec.desc)
				}
				replacements[spec.hash] = blk
				actions = append(actions, fmt.Sprintf("transplanted %s (%d bytes)", spec.desc, len(blk)))
			}
		}
	}

	// G17: For clock transplant, also sync LastTimeOfDay ($0x98775f68) inside ScriptInitialSpawn (0xec2a7ce9)
	if wantClockSpawnSync {
		if dSpawn, okD, _ := donor.DecodeBlock(BlockInitialSpawn); okD && dSpawn != nil {
			if dEpoch, okE := extractInitialSpawnTime(dSpawn); okE {
				if tSpawnBytes, hasT := target.BlockBytes(BlockInitialSpawn); hasT {
					tEnt, _ := target.ResolveBlock(fmt.Sprintf("0x%08x", BlockInitialSpawn))
					sp := jsav.ExpandBlockPath(tEnt, tSpawnBytes, "$0x45a134ec.$0xdee94c27.$0x98775f68")
					if newSpawn, _, _, sErr := jsav.EditJSONPath(tSpawnBytes, sp, strconv.FormatInt(dEpoch, 10), false); sErr == nil {
						replacements[BlockInitialSpawn] = newSpawn
						actions = append(actions, fmt.Sprintf("synced ScriptInitialSpawn.LastTimeOfDay (0xec2a7ce9 -> %d)", dEpoch))
					}
				}
			}
		}
	}

	if len(replacements) == 0 {
		return nil, nil, fmt.Errorf("no subsystems specified for transplant")
	}
	rebuilt, err := target.ReplaceBlocks(replacements)
	if err != nil {
		return nil, nil, err
	}
	return rebuilt, actions, nil
}

func extractInitialSpawnTime(body map[string]any) (int64, bool) {
	inner, ok := body["$0x45a134ec"].(map[string]any)
	if !ok {
		return 0, false
	}
	spawn, ok := inner["$0xdee94c27"].(map[string]any)
	if !ok {
		return 0, false
	}
	return asInt64(spawn["$0x98775f68"])
}
