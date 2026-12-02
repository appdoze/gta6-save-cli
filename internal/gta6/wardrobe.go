package gta6

import (
	"fmt"

	"gta6-save-cli/internal/jsav"
)

// WardrobeSummary inspects outfit / appearance slots inside Looks block 0x9653b39d.
type WardrobeSummary struct {
	File            string `json:"file"`
	LooksBlockBytes int    `json:"looks_block_bytes"`
	OutfitSlots     int    `json:"outfit_slots"`
	ArmourSlots     int    `json:"armour_slots"`
	ActiveArmour    float64 `json:"active_armour"`
	ActiveMaxArmour float64 `json:"active_max_armour"`
	SafetyNote      string `json:"safety_note"`
}

// InspectWardrobe returns a read-only summary of wardrobe/looks data in 0x9653b39d.
func InspectWardrobe(raw []byte, label string) (*WardrobeSummary, error) {
	c, err := jsav.Parse(raw)
	if err != nil {
		return nil, err
	}
	blkBytes, ok := c.BlockBytes(BlockLooks)
	if !ok {
		return nil, fmt.Errorf("looks/wardrobe block 0x9653b39d missing")
	}
	body, _, err := c.DecodeBlock(BlockLooks)
	if err != nil {
		return nil, err
	}
	arm, maxArm := scanMaxVestArmour(body)
	outfits, armSlots := countWardrobeNodes(body)
	return &WardrobeSummary{
		File:            label,
		LooksBlockBytes: len(blkBytes),
		OutfitSlots:     outfits,
		ArmourSlots:     armSlots,
		ActiveArmour:    arm,
		ActiveMaxArmour: maxArm,
		SafetyNote:      "PS5 shop-safety rule: never bulk-unlock hair, makeup, or tattoos; use Save Garage / donor presets for safe clothing only.",
	}, nil
}

func countWardrobeNodes(v any) (outfits int, armourSlots int) {
	var walk func(any)
	walk = func(node any) {
		switch t := node.(type) {
		case map[string]any:
			if arr, ok := t["$0x32fe6867"].([]any); ok {
				outfits += len(arr)
			}
			if arr, ok := t["$0x5e8a4ee1"].([]any); ok {
				armourSlots += len(arr)
			}
			for _, child := range t {
				walk(child)
			}
		case []any:
			for _, child := range t {
				walk(child)
			}
		}
	}
	walk(v)
	return outfits, armourSlots
}
