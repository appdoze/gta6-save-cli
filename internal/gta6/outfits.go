package gta6

import (
	"fmt"
	"strings"

	"gta6-save-cli/internal/joaat"
	"gta6-save-cli/internal/jsav"
)

// ListPS5TestedOutfits returns the 37 PS5-tested saved outfits from Save Garage v1.57.0
// (29 Lucia, 8 Jason), optionally filtered by character ("lucia" or "jason").
func ListPS5TestedOutfits(charFilter string) []SavedOutfitPreset {
	cf := strings.ToLower(strings.TrimSpace(charFilter))
	var out []SavedOutfitPreset
	for _, o := range ps5TestedOutfits {
		if cf != "" && cf != "both" && o.Character != cf {
			continue
		}
		out = append(out, o)
	}
	return out
}

func resolveSavedOutfitPreset(query, charFilter string) (SavedOutfitPreset, error) {
	q := strings.ToLower(strings.TrimSpace(query))
	cf := strings.ToLower(strings.TrimSpace(charFilter))
	if q == "" {
		return SavedOutfitPreset{}, fmt.Errorf("outfit query is empty")
	}
	var exact, partial []SavedOutfitPreset
	for _, o := range ps5TestedOutfits {
		if cf != "" && cf != "both" && o.Character != cf {
			continue
		}
		if strings.ToLower(o.ID) == q || strings.ToLower(o.Name) == q {
			exact = append(exact, o)
		} else if strings.Contains(strings.ToLower(o.Name), q) || strings.Contains(strings.ToLower(o.ID), q) {
			partial = append(partial, o)
		}
	}
	pick := exact
	if len(pick) == 0 {
		pick = partial
	}
	if len(pick) == 1 {
		return pick[0], nil
	}
	if len(pick) > 1 {
		names := make([]string, 0, 5)
		for i, p := range pick {
			if i >= 5 {
				names = append(names, fmt.Sprintf("... (%d total)", len(pick)))
				break
			}
			names = append(names, fmt.Sprintf("%s (%s, %s)", p.Name, p.Character, p.ID))
		}
		return SavedOutfitPreset{}, fmt.Errorf("ambiguous outfit %q matched %d outfits: %s (specify --outfit-char lucia|jason or exact ID)", query, len(pick), strings.Join(names, ", "))
	}
	return SavedOutfitPreset{}, fmt.Errorf("unknown PS5-tested outfit %q (run `wardrobe --list-outfits`)", query)
}

func formatSavedOutfitRecordJSON(slot uint32, label uint32, flag int, kits []OutfitKitPair) string {
	var b strings.Builder
	fmt.Fprintf(&b, `{"$key":"0x%08x","$0xfb5bb20d":[`, slot)
	for i, k := range kits {
		if i > 0 {
			b.WriteByte(',')
		}
		fmt.Fprintf(&b, `{"$0x65121749":{"$data":"0x%08x"},"$0x3eaddcd7":{"$data":"0x%08x"}}`, k.Garment, k.State)
	}
	fmt.Fprintf(&b, `],"$0x890aca98":[],"$0xce95106e":{"$data":"0x%08x"},"$0xd690d968":%d}`, label, flag)
	return b.String()
}

func isSavedOutfitVacant(rec map[string]any) bool {
	if rec == nil {
		return true
	}
	kits, _ := rec["$0xfb5bb20d"].([]any)
	if len(kits) > 0 {
		return false
	}
	// Empty or game leftover (no kits) is vacant
	return true
}

func savedOutfitMatchesPreset(rec map[string]any, preset SavedOutfitPreset) bool {
	if rec == nil {
		return false
	}
	lbl, okL := parseTypedHash(rec["$0xce95106e"])
	if !okL || lbl != preset.Label {
		return false
	}
	kits, _ := rec["$0xfb5bb20d"].([]any)
	if len(kits) != len(preset.Kits) {
		return false
	}
	for i, rawK := range kits {
		km, ok := rawK.(map[string]any)
		if !ok {
			return false
		}
		g, okG := parseTypedHash(km["$0x65121749"])
		st, okS := parseTypedHash(km["$0x3eaddcd7"])
		if !okG || !okS || g != preset.Kits[i].Garment || st != preset.Kits[i].State {
			return false
		}
	}
	return true
}

// AddSavedOutfit writes one of the 37 PS5-tested saved outfits from Save Garage v1.57.0
// into the character's first vacant listed outfit slot in BlockLooks (0x9653b39d -> $0x32fe6867 -> $0x05d6ce7c),
// NEVER writing into hidden slot 0xa1205245 (slot 6), enforcing the PS5 10-outfit limit,
// and never touching the currently worn ActiveOutfitSlot ($0x6a7e136d).
func AddSavedOutfit(raw []byte, query, charFilter string) ([]byte, []string, error) {
	preset, err := resolveSavedOutfitPreset(query, charFilter)
	if err != nil {
		return nil, nil, err
	}
	c, err := jsav.Parse(raw)
	if err != nil {
		return nil, nil, err
	}
	blkBytes, ok := c.BlockBytes(BlockLooks)
	if !ok {
		return nil, nil, fmt.Errorf("looks/outfits block 0x9653b39d missing")
	}
	body, okDec, err := c.DecodeBlock(BlockLooks)
	if err != nil || !okDec || body == nil {
		return nil, nil, fmt.Errorf("looks/outfits block 0x9653b39d unreadable")
	}
	players, okP := body["$0x32fe6867"].([]any)
	if !okP {
		return nil, nil, fmt.Errorf("PlayerSavedOutfits ($0x32fe6867) missing in 0x9653b39d")
	}

	wantCharHash := CharHashLucia
	charLabel := "Lucia"
	if preset.Character == "jason" {
		wantCharHash = CharHashJason
		charLabel = "Jason"
	}
	wantKey := fmt.Sprintf("0x%08x", wantCharHash)

	playerIdx := -1
	var playerEntry map[string]any
	for i, rawE := range players {
		em, okM := rawE.(map[string]any)
		if !okM {
			continue
		}
		if k, _ := em["$key"].(string); strings.EqualFold(k, wantKey) {
			playerIdx = i
			playerEntry = em
			break
		}
	}
	if playerIdx < 0 {
		return nil, nil, fmt.Errorf("%s entry (%s) missing from PlayerSavedOutfits in 0x9653b39d", charLabel, wantKey)
	}
	savedArr, okA := playerEntry["$0x05d6ce7c"].([]any)
	if !okA || len(savedArr) == 0 {
		return nil, nil, fmt.Errorf("%s SavedOutfits ($0x05d6ce7c) missing or empty", charLabel)
	}
	wornSlot, _ := parseTypedHash(playerEntry["$0x6a7e136d"])

	outfitSlotSet := make(map[uint32]bool, len(savedOutfitSlotOrder))
	for _, s := range savedOutfitSlotOrder {
		outfitSlotSet[s] = true
	}

	inUse := 0
	freeIdx := -1
	var freeSlot uint32
	for i, rawR := range savedArr {
		rm, okM := rawR.(map[string]any)
		if !okM {
			continue
		}
		skStr, _ := rm["$key"].(string)
		sk, errP := joaat.ParseHash(skStr)
		if errP != nil || !outfitSlotSet[sk] {
			continue
		}
		if savedOutfitMatchesPreset(rm, preset) {
			return raw, []string{fmt.Sprintf("%s already has saved outfit %q (%s) in slot 0x%08x", charLabel, preset.Name, preset.ID, sk)}, nil
		}
		if !isSavedOutfitVacant(rm) {
			inUse++
			continue
		}
		// Never write into hidden slot 6 (0xa1205245) or active worn slot!
		if sk == OutfitHiddenSlot || sk == wornSlot {
			continue
		}
		if freeIdx < 0 {
			freeIdx = i
			freeSlot = sk
		}
	}
	if inUse >= OutfitMaxListed || freeIdx < 0 {
		return nil, nil, fmt.Errorf("%s has no free listed saved-outfit slot (%d/%d in use; clear a slot first with `wardrobe --clear-outfit <slot>`)", charLabel, inUse, OutfitMaxListed)
	}

	newRecJSON := formatSavedOutfitRecordJSON(freeSlot, preset.Label, preset.Flag, preset.Kits)
	ent, _ := c.ResolveBlock(fmt.Sprintf("0x%08x", BlockLooks))
	recPath := jsav.ExpandBlockPath(ent, blkBytes, fmt.Sprintf("$0x32fe6867.%d.$0x05d6ce7c.%d", playerIdx, freeIdx))
	nextBlk, _, _, err := jsav.EditJSONPath(blkBytes, recPath, newRecJSON, false)
	if err != nil {
		return nil, nil, fmt.Errorf("write saved outfit record: %w", err)
	}
	rebuilt, err := c.ReplaceBlocks(map[uint32][]byte{BlockLooks: nextBlk})
	if err != nil {
		return nil, nil, err
	}
	return rebuilt, []string{fmt.Sprintf("added PS5-tested saved outfit %q (%s, %d pieces) for %s into slot 0x%08x (skipped hidden slot 0xa1205245)", preset.Name, preset.ID, len(preset.Kits), charLabel, freeSlot)}, nil
}

// ClearSavedOutfit empties a saved-outfit slot in BlockLooks (0x9653b39d), refusing to clear
// the character's currently worn ActiveOutfitSlot ($0x6a7e136d). Allows clearing hidden slot 0xa1205245.
func ClearSavedOutfit(raw []byte, charName string, slotHash uint32) ([]byte, []string, error) {
	cn := strings.ToLower(strings.TrimSpace(charName))
	var wantCharHash uint32
	var charLabel string
	switch cn {
	case "lucia":
		wantCharHash = CharHashLucia
		charLabel = "Lucia"
	case "jason":
		wantCharHash = CharHashJason
		charLabel = "Jason"
	default:
		return nil, nil, fmt.Errorf("invalid --outfit-char %q (expected lucia or jason)", charName)
	}
	validSlot := false
	for _, s := range savedOutfitSlotOrder {
		if s == slotHash {
			validSlot = true
			break
		}
	}
	if !validSlot {
		return nil, nil, fmt.Errorf("slot 0x%08x is not one of the 11 saved-outfit slots", slotHash)
	}
	c, err := jsav.Parse(raw)
	if err != nil {
		return nil, nil, err
	}
	blkBytes, ok := c.BlockBytes(BlockLooks)
	if !ok {
		return nil, nil, fmt.Errorf("looks/outfits block 0x9653b39d missing")
	}
	body, okDec, err := c.DecodeBlock(BlockLooks)
	if err != nil || !okDec || body == nil {
		return nil, nil, fmt.Errorf("looks/outfits block 0x9653b39d unreadable")
	}
	players, okP := body["$0x32fe6867"].([]any)
	if !okP {
		return nil, nil, fmt.Errorf("PlayerSavedOutfits ($0x32fe6867) missing in 0x9653b39d")
	}
	wantKey := fmt.Sprintf("0x%08x", wantCharHash)
	for i, rawE := range players {
		em, okM := rawE.(map[string]any)
		if !okM {
			continue
		}
		if k, _ := em["$key"].(string); !strings.EqualFold(k, wantKey) {
			continue
		}
		if wornSlot, okW := parseTypedHash(em["$0x6a7e136d"]); okW && wornSlot == slotHash {
			return nil, nil, fmt.Errorf("refusing to clear slot 0x%08x: %s is currently wearing that outfit", slotHash, charLabel)
		}
		savedArr, _ := em["$0x05d6ce7c"].([]any)
		for j, rawR := range savedArr {
			rm, okR := rawR.(map[string]any)
			if !okR {
				continue
			}
			skStr, _ := rm["$key"].(string)
			if sk, errP := joaat.ParseHash(skStr); errP == nil && sk == slotHash {
				if isSavedOutfitVacant(rm) {
					return raw, []string{fmt.Sprintf("%s outfit slot 0x%08x is already empty", charLabel, slotHash)}, nil
				}
				emptyJSON := formatSavedOutfitRecordJSON(slotHash, 0, 0, nil)
				ent, _ := c.ResolveBlock(fmt.Sprintf("0x%08x", BlockLooks))
				recPath := jsav.ExpandBlockPath(ent, blkBytes, fmt.Sprintf("$0x32fe6867.%d.$0x05d6ce7c.%d", i, j))
				nextBlk, _, _, err := jsav.EditJSONPath(blkBytes, recPath, emptyJSON, false)
				if err != nil {
					return nil, nil, err
				}
				rebuilt, err := c.ReplaceBlocks(map[uint32][]byte{BlockLooks: nextBlk})
				if err != nil {
					return nil, nil, err
				}
				return rebuilt, []string{fmt.Sprintf("cleared %s saved-outfit slot 0x%08x", charLabel, slotHash)}, nil
			}
		}
	}
	return nil, nil, fmt.Errorf("%s slot 0x%08x not found in 0x9653b39d", charLabel, slotHash)
}
