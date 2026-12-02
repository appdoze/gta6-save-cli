package gta6

import (
	"fmt"
	"strings"

	"gta6-save-cli/internal/jsav"
)

// UnlockChallengeSet sets every "$0x5b6d61b8" completion boolean in the named challenge set(s)
// inside block 0x3000010d to true (e.g. "0xd6d53427" for Cheat unlocks, "0x348d4be2" for Achievements,
// or "all" for every challenge category).
func UnlockChallengeSet(raw []byte, targetSetIDs []string) ([]byte, []string, error) {
	c, err := jsav.Parse(raw)
	if err != nil {
		return nil, nil, err
	}
	body, ok, err := c.DecodeBlock(BlockChallenges)
	if err != nil || !ok || body == nil {
		return nil, nil, fmt.Errorf("challenges block 0x3000010d missing or unreadable")
	}
	list, ok := body["$0x0d01aa6b"].([]any)
	if !ok {
		return nil, nil, fmt.Errorf("challenges set list missing")
	}

	wantAll := false
	want := map[string]bool{}
	for _, s := range targetSetIDs {
		t := strings.ToLower(strings.TrimSpace(s))
		if t == "all" {
			wantAll = true
		} else if t == "cheats" {
			want["0xd6d53427"] = true
		} else if t == "achievements" {
			want["0x348d4be2"] = true
		} else if t != "" {
			if !strings.HasPrefix(t, "0x") {
				t = "0x" + t
			}
			want[t] = true
		}
	}

	blkBytes, _ := c.BlockBytes(BlockChallenges)
	ent, _ := c.ResolveBlock(fmt.Sprintf("0x%08x", BlockChallenges))
	cur := blkBytes
	var actions []string

	for setIdx, rawSet := range list {
		sm, ok := rawSet.(map[string]any)
		if !ok {
			continue
		}
		id := ""
		if idm, ok := sm["$0xe3232852"].(map[string]any); ok {
			if s, ok := idm["$data"].(string); ok {
				id = strings.ToLower(s)
			}
		}
		if !wantAll && !want[id] {
			continue
		}
		items, _ := sm["$0x272d68ad"].([]any)
		flipped := 0
		for itemIdx, rawItem := range items {
			im, ok := rawItem.(map[string]any)
			if !ok {
				continue
			}
			if b, ok := im["$0x5b6d61b8"].(bool); ok && !b {
				p := jsav.ExpandBlockPath(ent, cur, fmt.Sprintf("$0x0d01aa6b.%d.$0x272d68ad.%d.$0x5b6d61b8", setIdx, itemIdx))
				cur, _, _, err = jsav.EditJSONPath(cur, p, "true", false)
				if err != nil {
					return nil, nil, err
				}
				flipped++
			}
		}
		lbl := challengeSetLabels[id]
		if lbl == "" {
			lbl = id
		}
		actions = append(actions, fmt.Sprintf("%s (%s): unlocked %d new flag(s) (total %d)", lbl, id, flipped, len(items)))
	}

	if len(actions) == 0 {
		return raw, actions, nil
	}
	rebuilt, err := c.ReplaceBlocks(map[uint32][]byte{BlockChallenges: cur})
	if err != nil {
		return nil, nil, err
	}
	return rebuilt, actions, nil
}
