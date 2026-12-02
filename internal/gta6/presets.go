package gta6

import (
	"fmt"
	"strings"
)

// PresetOptions supplies synced catalog tables and safety toggles to built-in presets.
type PresetOptions struct {
	FogRegions   []FogRegionInput
	Consumables  []ConsumableItem
	KeepAircraft bool
	ForceFrozen  bool
}

// ApplyPreset runs one of the built-in high-level GTA VI save presets:
//   - "100pct"       : 100% story & overall progression, all 889 fog regions, all challenges & achievements, all tools, max Family Savings, UID doctor repair.
//   - "modded-mega"  : everything in 100pct + all 61 cheats, max cash/bank/savings, max ammo (999), all 8 PS5-confirmed consumables, full health/vest armour, and risky aircraft cleanup.
//   - "clean-doctor" : repairs duplicate UIDs, clamps money/health bounds, and removes risky garage aircraft.
func ApplyPreset(raw []byte, presetName string, opts PresetOptions) ([]byte, []string, error) {
	name := strings.ToLower(strings.TrimSpace(presetName))
	cur := raw
	var allActions []string

	switch name {
	case "clean-doctor", "doctor":
		repairs := []string{"uids", "health", "money-caps"}
		if !opts.KeepAircraft {
			repairs = append(repairs, "remove-aircraft")
		}
		return Repair(cur, repairs)

	case "100pct", "100", "completion":
		// 1. Repair UIDs
		next, acts, err := Repair(cur, []string{"uids"})
		if err != nil {
			return nil, nil, err
		}
		cur = next
		allActions = append(allActions, acts...)

		// 2. 100% Overall + 100% Story completion
		v100 := 100.0
		next, acts, err = EditCompletion(cur, CompletionEdit{OverallPercent: &v100, StoryPercent: &v100})
		if err != nil {
			return nil, nil, err
		}
		cur = next
		allActions = append(allActions, acts...)

		// 3. Unlock Achievements + all 8 challenge categories (excluding cheats so save stays clean 100%)
		cleanSets := []string{
			"0x348d4be2", // Achievements
			"0xe7c89bfd", // Action awards
			"0xf5d004cf", // Combat
			"0x073d2400", // Criminal
			"0x8d42de3f", // Exploration
			"0xb246908b", // Fitness
			"0x10ee1f26", // Highroller
			"0xc7cd04f0", // Shopping
			"0xafab26e8", // Sports
			"0xfa3d2fd7", // Survivalist
		}
		next, acts, err = UnlockChallengeSet(cur, cleanSets)
		if err != nil {
			return nil, nil, err
		}
		cur = next
		allActions = append(allActions, acts...)

		// 4. Reveal all 889 Fog of War regions (if catalog regions provided)
		if len(opts.FogRegions) > 0 {
			next, acts, err = RevealAllFog(cur, opts.FogRegions)
			if err != nil {
				return nil, nil, err
			}
			cur = next
			allActions = append(allActions, acts...)
		}

		// 5. Grant all 11 unlockable tools
		next, acts, err = EditArmory(cur, ArmoryEdit{GrantAllTools: true})
		if err != nil {
			return nil, nil, err
		}
		cur = next
		allActions = append(allActions, acts...)

		// 6. Max Family Savings ($2,000,000) & Relationship 100 (Level 3)
		sav := MaxFamilySavings
		next, acts, err = EditMoney(cur, MoneyEdit{FamilySavings: &sav})
		if err != nil {
			return nil, nil, err
		}
		cur = next
		allActions = append(allActions, acts...)

		rel, lvl := int64(100), int64(3)
		next, acts, err = EditPlayer(cur, PlayerEdit{Relationship: &rel, RelLevel: &lvl})
		if err != nil {
			return nil, nil, err
		}
		cur = next
		allActions = append(allActions, acts...)
		return cur, allActions, nil

	case "modded-mega", "modded", "mega":
		// Start with everything in 100pct
		next, acts, err := ApplyPreset(cur, "100pct", opts)
		if err != nil {
			return nil, nil, err
		}
		cur = next
		allActions = append(allActions, acts...)

		// Unlock all 61 story cheats too
		next, acts, err = UnlockChallengeSet(cur, []string{"cheats"})
		if err != nil {
			return nil, nil, err
		}
		cur = next
		allActions = append(allActions, acts...)

		// Max cash, Family Savings, and Bank (within safe caps)
		next, acts, err = EditMoney(cur, MoneyEdit{MaxAll: true, ForceFrozen: opts.ForceFrozen})
		if err != nil {
			return nil, nil, err
		}
		cur = next
		allActions = append(allActions, acts...)

		// Max ammo (999) + all 8 PS5-confirmed consumables on both Lucia & Jason
		next, acts, err = EditArmory(cur, ArmoryEdit{RefillAmmoCap: 999})
		if err != nil {
			return nil, nil, err
		}
		cur = next
		allActions = append(allActions, acts...)

		next, acts, err = MaxConsumables(cur, opts.Consumables)
		if err != nil {
			return nil, nil, err
		}
		cur = next
		allActions = append(allActions, acts...)

		// Full health + vest armour
		hp, arm := 100.0, 150.0
		next, acts, err = EditPlayer(cur, PlayerEdit{Health: &hp, VestArmour: &arm})
		if err != nil {
			return nil, nil, err
		}
		cur = next
		allActions = append(allActions, acts...)

		// Remove risky aircraft from garage unless explicitly kept
		if !opts.KeepAircraft {
			next, removed, err := RemoveAircraftVehicles(cur)
			if err != nil {
				return nil, nil, err
			}
			if len(removed) > 0 {
				cur = next
				allActions = append(allActions, fmt.Sprintf("removed %d risky garage aircraft: %s", len(removed), strings.Join(removed, ", ")))
			}
		}
		return cur, allActions, nil

	default:
		return nil, nil, fmt.Errorf("unknown preset %q (available: 100pct, modded-mega, clean-doctor)", presetName)
	}
}
