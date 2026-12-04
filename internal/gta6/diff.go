package gta6

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"

	"gta6-save-cli/internal/jsav"
)

// BlockDiff describes a byte-size or content change in one JSAV block.
type BlockDiff struct {
	Hash    string `json:"hash"`
	Kind    string `json:"kind"`
	SizeA   uint32 `json:"size_a"`
	SizeB   uint32 `json:"size_b"`
	Delta   int64  `json:"delta"`
	Changed bool   `json:"changed"`
}

// DiffReport is a semantic + block-level comparison of two decoded GTA VI JSAV saves.
type DiffReport struct {
	FileA           string            `json:"file_a"`
	FileB           string            `json:"file_b"`
	Identical       bool              `json:"identical"`
	SizeA           int               `json:"size_a"`
	SizeB           int               `json:"size_b"`
	MoneyDelta      map[string]int64  `json:"money_delta,omitempty"`
	CompletionDiff  map[string]string `json:"completion_diff,omitempty"`
	WorldDiff       map[string]string `json:"world_diff,omitempty"`
	FogDelta        int               `json:"fog_regions_delta,omitempty"`
	VehiclesAdded   []string          `json:"vehicles_added,omitempty"`
	VehiclesRemoved []string          `json:"vehicles_removed,omitempty"`
	ChallengeDiffs  []string          `json:"challenge_diffs,omitempty"`
	ChangedBlocks   []BlockDiff       `json:"changed_blocks"`
}

// Diff compares two GTA VI JSAV saves semantically and block-by-block.
func Diff(rawA, rawB []byte, labelA, labelB string) (*DiffReport, error) {
	cA, err := jsav.Parse(rawA)
	if err != nil {
		return nil, fmt.Errorf("parse save A: %w", err)
	}
	cB, err := jsav.Parse(rawB)
	if err != nil {
		return nil, fmt.Errorf("parse save B: %w", err)
	}
	sumA, err := Inspect(rawA, labelA, true)
	if err != nil {
		return nil, err
	}
	sumB, err := Inspect(rawB, labelB, true)
	if err != nil {
		return nil, err
	}

	rep := &DiffReport{
		FileA:         labelA,
		FileB:         labelB,
		Identical:     bytes.Equal(rawA, rawB),
		SizeA:         len(rawA),
		SizeB:         len(rawB),
		ChangedBlocks: []BlockDiff{},
	}

	// Money delta
	md := map[string]int64{}
	if d := sumB.Money.LuciaCash - sumA.Money.LuciaCash; d != 0 {
		md["lucia_cash"] = d
	}
	if d := sumB.Money.JasonCash - sumA.Money.JasonCash; d != 0 {
		md["jason_cash"] = d
	}
	if d := sumB.Money.Bank - sumA.Money.Bank; d != 0 {
		md["bank"] = d
	}
	if d := sumB.Money.FamilySavings - sumA.Money.FamilySavings; d != 0 {
		md["family_savings"] = d
	}
	if d := sumB.Money.Total - sumA.Money.Total; d != 0 {
		md["total"] = d
	}
	if len(md) > 0 {
		rep.MoneyDelta = md
	}

	// Completion diff
	cd := map[string]string{}
	if fmtPct(sumA.Completion.OverallPercent) != fmtPct(sumB.Completion.OverallPercent) {
		cd["overall_percent"] = fmtPct(sumA.Completion.OverallPercent) + " -> " + fmtPct(sumB.Completion.OverallPercent)
	}
	if fmtPct(sumA.Completion.StoryPercent) != fmtPct(sumB.Completion.StoryPercent) {
		cd["story_percent"] = fmtPct(sumA.Completion.StoryPercent) + " -> " + fmtPct(sumB.Completion.StoryPercent)
	}
	if len(cd) > 0 {
		rep.CompletionDiff = cd
	}

	// World diff
	wd := map[string]string{}
	if sumA.ActiveCharacter != sumB.ActiveCharacter {
		wd["active_character"] = sumA.ActiveCharacter + " -> " + sumB.ActiveCharacter
	}
	if sumA.WorldClock != sumB.WorldClock {
		wd["world_clock"] = sumA.WorldClock + " -> " + sumB.WorldClock
	}
	if len(wd) > 0 {
		rep.WorldDiff = wd
	}

	if sumA.FogOfWar != nil && sumB.FogOfWar != nil {
		rep.FogDelta = sumB.FogOfWar.DiscoveredRegions - sumA.FogOfWar.DiscoveredRegions
	}

	// Garage vehicles diff (by model name multiset)
	countA := map[string]int{}
	for _, v := range sumA.Inventory.Vehicles {
		countA[v.Name]++
	}
	countB := map[string]int{}
	for _, v := range sumB.Inventory.Vehicles {
		countB[v.Name]++
	}
	for name, nB := range countB {
		for k := countA[name]; k < nB; k++ {
			rep.VehiclesAdded = append(rep.VehiclesAdded, name)
		}
	}
	for name, nA := range countA {
		for k := countB[name]; k < nA; k++ {
			rep.VehiclesRemoved = append(rep.VehiclesRemoved, name)
		}
	}

	// Challenges diff
	chA := map[string]ChallengeSet{}
	for _, cs := range sumA.Challenges {
		chA[cs.ID] = cs
	}
	for _, csB := range sumB.Challenges {
		csA := chA[csB.ID]
		if csA.Done != csB.Done || csA.Total != csB.Total {
			rep.ChallengeDiffs = append(rep.ChallengeDiffs, fmt.Sprintf("%s: %d/%d -> %d/%d", csB.Label, csA.Done, csA.Total, csB.Done, csB.Total))
		}
	}

	// Block-by-block byte hash comparison
	mapB := make(map[uint32]jsav.BlockEntry, len(cB.Entries))
	for _, e := range cB.Entries {
		mapB[e.HashU32] = e
	}
	for _, eA := range cA.Entries {
		bA := rawA[eA.Offset : eA.Offset+eA.Length]
		eB, ok := mapB[eA.HashU32]
		if !ok {
			rep.ChangedBlocks = append(rep.ChangedBlocks, BlockDiff{
				Hash: eA.Hash, Kind: eA.Kind, SizeA: eA.Length, SizeB: 0, Delta: -int64(eA.Length), Changed: true,
			})
			continue
		}
		bB := rawB[eB.Offset : eB.Offset+eB.Length]
		hA := sha256.Sum256(bA)
		hB := sha256.Sum256(bB)
		if hex.EncodeToString(hA[:]) != hex.EncodeToString(hB[:]) {
			rep.ChangedBlocks = append(rep.ChangedBlocks, BlockDiff{
				Hash: eA.Hash, Kind: eA.Kind, SizeA: eA.Length, SizeB: eB.Length,
				Delta: int64(eB.Length) - int64(eA.Length), Changed: true,
			})
		}
	}

	return rep, nil
}

func fmtPct(p *float64) string {
	if p == nil {
		return "n/a"
	}
	return fmt.Sprintf("%.2f%%", *p)
}
