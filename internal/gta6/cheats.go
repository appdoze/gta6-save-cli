package gta6

import (
	"fmt"
	"strings"

	"gta6-save-cli/internal/joaat"
	"gta6-save-cli/internal/jsav"
)

// UnlockChallengeSet sets completion flags in block 0x3000010d (and replaces pSaveParam with the
// empty parameter {"$type":"0x209f39e2"}). When "cheats" / "0xd6d53427" / "all" is requested,
// it ALSO sets bit 2 (state |= 2) for all 62 cheat unlock IDs (61 PS5-verified cheats plus Super Jump
// 0x5469bc9c from Save Garage cheatdata.py) in unlock list blocks 0x6df5d2cf and 0x7f587594 so cheats
// are actually unlocked in-game.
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
	wantCheats := false
	want := map[string]bool{}
	for _, s := range targetSetIDs {
		for _, tok := range strings.Split(s, ",") {
			t := strings.ToLower(strings.TrimSpace(tok))
			if t == "" {
				continue
			}
			switch t {
			case "all":
				wantAll = true
				wantCheats = true
			case "cheats":
				want["0xd6d53427"] = true
				wantCheats = true
			case "achievements":
				want["0x348d4be2"] = true
			default:
				if !strings.HasPrefix(t, "0x") {
					t = "0x" + t
				}
				if _, known := challengeSetLabels[t]; !known {
					return nil, nil, fmt.Errorf("unknown challenge set %q (use cheats, achievements, all, or a known 0x... set hash)", tok)
				}
				want[t] = true
				if t == "0xd6d53427" {
					wantCheats = true
				}
			}
		}
	}
	if !wantAll && len(want) == 0 {
		return nil, nil, fmt.Errorf("no challenge set specified")
	}

	blkBytes, _ := c.BlockBytes(BlockChallenges)
	ent, _ := c.ResolveBlock(fmt.Sprintf("0x%08x", BlockChallenges))
	cur := blkBytes
	replacements := map[uint32][]byte{}
	var actions []string
	paramKey := "$" + joaat.FormatHex(joaat.Hash("pSaveParam"))
	matchedSets := 0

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
		matchedSets++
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
				if _, hasParam := im[paramKey]; hasParam {
					pp := jsav.ExpandBlockPath(ent, cur, fmt.Sprintf("$0x0d01aa6b.%d.$0x272d68ad.%d.%s", setIdx, itemIdx, paramKey))
					cur, _, _, err = jsav.EditJSONPath(cur, pp, `{"$type":"0x209f39e2"}`, false)
					if err != nil {
						return nil, nil, err
					}
				}
				flipped++
			}
		}
		lbl := challengeSetLabels[id]
		if lbl == "" {
			lbl = id
		}
		actions = append(actions, fmt.Sprintf("%s (%s): completed %d new tracker(s) (total %d)", lbl, id, flipped, len(items)))
	}
	if matchedSets == 0 {
		return nil, nil, fmt.Errorf("none of the requested challenge sets were found in block 0x3000010d")
	}
	if string(cur) != string(blkBytes) {
		replacements[BlockChallenges] = cur
	}

	// Real in-game cheat unlock: set bit 2 (state |= 2) for all 61 cheat unlock IDs across 0x6df5d2cf and 0x7f587594
	if wantCheats {
		cheatIDSet := make(map[uint32]bool, len(KnownCheatUnlockIDs))
		for _, cid := range KnownCheatUnlockIDs {
			cheatIDSet[cid] = true
		}
		unlockedBits := 0
		for _, blkH := range []uint32{BlockUnlockList0, BlockToolsUnlock} {
			ubody, okU, uErr := c.DecodeBlock(blkH)
			if uErr != nil || !okU || ubody == nil {
				continue
			}
			hashes := extractUint32Data(ubody["$0xc17a88eb"])
			states := extractInt64Data(ubody["$0xd681b464"])
			n := len(hashes)
			if len(states) < n {
				n = len(states)
			}
			changed := false
			for i := 0; i < n; i++ {
				if cheatIDSet[hashes[i]] && (states[i]&2) == 0 {
					states[i] |= 2
					changed = true
					unlockedBits++
				}
			}
			if changed {
				uBytes, _ := c.BlockBytes(blkH)
				uEnt, _ := c.ResolveBlock(fmt.Sprintf("0x%08x", blkH))
				p := jsav.ExpandBlockPath(uEnt, uBytes, "$0xd681b464.$data")
				newU, _, _, eErr := jsav.EditJSONPath(uBytes, p, formatInt64ArrayJSON(states), false)
				if eErr != nil {
					return nil, nil, fmt.Errorf("unlock cheats in 0x%08x: %w", blkH, eErr)
				}
				replacements[blkH] = newU
			}
		}
		actions = append(actions, fmt.Sprintf("cheat unlock lists (0x6df5d2cf / 0x7f587594): set bit 2 on %d cheat(s)", unlockedBits))
	}

	if len(replacements) == 0 {
		return raw, actions, nil
	}
	rebuilt, err := c.ReplaceBlocks(replacements)
	if err != nil {
		return nil, nil, err
	}
	return rebuilt, actions, nil
}

// SetUnlockListStateMask ORs `stateMask` into every matching hash's packed state across unlock list
// blocks 0x6df5d2cf and 0x7f587594 (e.g. mask=2 for cheats/tools/activities/StoryCheatMarker,
// mask=15 for weapon variants and owned garments so they become equippable/visible on PS5).
// If onlyFromZero is true, only entries currently at state == 0 are raised to stateMask.
func SetUnlockListStateMask(raw []byte, targetHashes []uint32, stateMask int64, onlyFromZero bool, label string) ([]byte, []string, error) {
	if len(targetHashes) == 0 {
		return raw, nil, nil
	}
	c, err := jsav.Parse(raw)
	if err != nil {
		return nil, nil, err
	}
	want := make(map[uint32]bool, len(targetHashes))
	for _, h := range targetHashes {
		want[h] = true
	}
	replacements := map[uint32][]byte{}
	updated := 0
	for _, blkH := range []uint32{BlockUnlockList0, BlockToolsUnlock} {
		ubody, okU, uErr := c.DecodeBlock(blkH)
		if uErr != nil || !okU || ubody == nil {
			continue
		}
		hashes := extractUint32Data(ubody["$0xc17a88eb"])
		states := extractInt64Data(ubody["$0xd681b464"])
		n := len(hashes)
		if len(states) < n {
			n = len(states)
		}
		changed := false
		for i := 0; i < n; i++ {
			if !want[hashes[i]] {
				continue
			}
			if onlyFromZero && states[i] != 0 {
				continue
			}
			next := states[i] | stateMask
			if next != states[i] {
				states[i] = next
				changed = true
				updated++
			}
		}
		if changed {
			uBytes, _ := c.BlockBytes(blkH)
			uEnt, _ := c.ResolveBlock(fmt.Sprintf("0x%08x", blkH))
			p := jsav.ExpandBlockPath(uEnt, uBytes, "$0xd681b464.$data")
			newU, _, _, eErr := jsav.EditJSONPath(uBytes, p, formatInt64ArrayJSON(states), false)
			if eErr != nil {
				return nil, nil, fmt.Errorf("update unlock list 0x%08x: %w", blkH, eErr)
			}
			replacements[blkH] = newU
		}
	}
	if label == "" {
		label = "unlock items"
	}
	action := fmt.Sprintf("%s (0x6df5d2cf / 0x7f587594): updated %d entry(s) with mask 0x%x", label, updated, stateMask)
	if len(replacements) == 0 {
		return raw, []string{action}, nil
	}
	rebuilt, err := c.ReplaceBlocks(replacements)
	if err != nil {
		return nil, nil, err
	}
	return rebuilt, []string{action}, nil
}

// EnableCheatsBeforeEnding sets StoryCheatMarker (0xca39875f) bit 2 so cheats are usable before finishing the story.
func EnableCheatsBeforeEnding(raw []byte) ([]byte, []string, error) {
	return SetUnlockListStateMask(raw, []uint32{StoryCheatMarker}, 2, false, "cheats-before-ending marker (0xca39875f)")
}
