package gta6

import (
	"fmt"
	"strings"

	"gta6-save-cli/internal/jsav"
)

// Transplant copies verified whole-block subsystems from donorRaw into targetRaw
// while keeping every other block in targetRaw byte-for-byte untouched.
// Supported subsystems: "fog", "challenges", "tools", "looks", "clock", "relationship".
func Transplant(donorRaw, targetRaw []byte, subsystems []string) ([]byte, []string, error) {
	donor, err := jsav.Parse(donorRaw)
	if err != nil {
		return nil, nil, fmt.Errorf("parse donor JSAV: %w", err)
	}
	target, err := jsav.Parse(targetRaw)
	if err != nil {
		return nil, nil, fmt.Errorf("parse target JSAV: %w", err)
	}

	subMap := map[string]struct {
		hash uint32
		desc string
	}{
		"fog":          {BlockFogOfWar, "Fog of War (0x6ac593ca)"},
		"challenges":   {BlockChallenges, "Challenges / Achievements / Cheats (0x3000010d)"},
		"tools":        {BlockToolsUnlock, "Tools unlock table (0x7f587594)"},
		"looks":        {BlockLooks, "Looks / Wardrobe (0x9653b39d)"},
		"clock":        {BlockWorldClock, "World clock / weather (0x765fb4e3)"},
		"relationship": {BlockPlayer, "Player / Relationship (0x22a87829)"},
	}

	replacements := map[uint32][]byte{}
	var actions []string
	for _, rawSub := range subsystems {
		for _, part := range strings.Split(rawSub, ",") {
			key := strings.ToLower(strings.TrimSpace(part))
			if key == "" {
				continue
			}
			spec, ok := subMap[key]
			if !ok {
				return nil, nil, fmt.Errorf("unknown transplant subsystem %q (supported: fog, challenges, tools, looks, clock, relationship)", key)
			}
			blk, ok := donor.BlockBytes(spec.hash)
			if !ok {
				return nil, nil, fmt.Errorf("donor save missing %s", spec.desc)
			}
			if _, ok := target.BlockBytes(spec.hash); !ok {
				return nil, nil, fmt.Errorf("target save missing %s", spec.desc)
			}
			replacements[spec.hash] = blk
			actions = append(actions, fmt.Sprintf("transplanted %s (%d bytes)", spec.desc, len(blk)))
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
