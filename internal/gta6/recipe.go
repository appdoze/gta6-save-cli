package gta6

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"

	"gta6-save-cli/internal/jsav"
)

// Recipe is a declarative, reproducible JSON bundle of GTA VI save edits.
type Recipe struct {
	Name          string          `json:"name,omitempty"`
	DoctorRepairs []string        `json:"doctor_repairs,omitempty"`
	Money         *MoneyEdit      `json:"money,omitempty"`
	Player        *PlayerEdit     `json:"player,omitempty"`
	World         *WorldRecipe    `json:"world,omitempty"`
	UnlockSets    []string        `json:"unlock_challenge_sets,omitempty"`
	Armory        *ArmoryEdit     `json:"armory,omitempty"`
	RemoveAir     bool            `json:"remove_aircraft,omitempty"`
	Plates        map[int]string  `json:"vehicle_plates,omitempty"`
	Completion    *CompletionEdit `json:"completion,omitempty"`
	RawEdits      []RawBlockEdit  `json:"raw_edits,omitempty"`
}

type WorldRecipe struct {
	Time     string `json:"time,omitempty"`
	Date     string `json:"date,omitempty"`
	Teleport string `json:"teleport,omitempty"`
}

type RawBlockEdit struct {
	Block  string `json:"block"`
	Path   string `json:"path"`
	Value  string `json:"value"`
	Create bool   `json:"create,omitempty"`
}

// LoadRecipe parses a JSON recipe file from disk, rejecting unknown fields to catch typos early.
func LoadRecipe(path string) (*Recipe, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var r Recipe
	if err := dec.Decode(&r); err != nil {
		return nil, fmt.Errorf("parse recipe %q: %w", path, err)
	}
	return &r, nil
}

// ApplyRecipe executes every enabled stage of Recipe against raw JSAV bytes in memory.
func ApplyRecipe(raw []byte, r *Recipe) ([]byte, []string, error) {
	cur := raw
	var allActions []string

	if len(r.DoctorRepairs) > 0 {
		next, acts, err := Repair(cur, r.DoctorRepairs)
		if err != nil {
			return nil, nil, fmt.Errorf("recipe doctor_repairs: %w", err)
		}
		cur = next
		allActions = append(allActions, acts...)
	}
	if r.Money != nil {
		next, acts, err := EditMoney(cur, *r.Money)
		if err != nil {
			return nil, nil, fmt.Errorf("recipe money: %w", err)
		}
		cur = next
		allActions = append(allActions, acts...)
	}
	if r.Player != nil {
		next, acts, err := EditPlayer(cur, *r.Player)
		if err != nil {
			return nil, nil, fmt.Errorf("recipe player: %w", err)
		}
		cur = next
		allActions = append(allActions, acts...)
	}
	if r.World != nil {
		next, acts, err := EditWorld(cur, WorldEdit{
			TimeStr:  r.World.Time,
			DateStr:  r.World.Date,
			Teleport: r.World.Teleport,
		})
		if err != nil {
			return nil, nil, fmt.Errorf("recipe world: %w", err)
		}
		cur = next
		allActions = append(allActions, acts...)
	}
	if len(r.UnlockSets) > 0 {
		next, acts, err := UnlockChallengeSet(cur, r.UnlockSets)
		if err != nil {
			return nil, nil, fmt.Errorf("recipe unlock_challenge_sets: %w", err)
		}
		cur = next
		allActions = append(allActions, acts...)
	}
	if r.Armory != nil {
		next, acts, err := EditArmory(cur, *r.Armory)
		if err != nil {
			return nil, nil, fmt.Errorf("recipe armory: %w", err)
		}
		cur = next
		allActions = append(allActions, acts...)
	}
	if r.RemoveAir {
		next, removed, err := RemoveAircraftVehicles(cur)
		if err != nil {
			return nil, nil, fmt.Errorf("recipe remove_aircraft: %w", err)
		}
		cur = next
		if len(removed) > 0 {
			allActions = append(allActions, fmt.Sprintf("removed %d aircraft", len(removed)))
		}
	}
	for idx, plate := range r.Plates {
		next, msg, err := SetVehiclePlate(cur, idx, plate)
		if err != nil {
			return nil, nil, fmt.Errorf("recipe plate[%d]: %w", idx, err)
		}
		cur = next
		allActions = append(allActions, msg)
	}
	if r.Completion != nil {
		next, acts, err := EditCompletion(cur, *r.Completion)
		if err != nil {
			return nil, nil, fmt.Errorf("recipe completion: %w", err)
		}
		cur = next
		allActions = append(allActions, acts...)
	}
	for _, re := range r.RawEdits {
		c, err := jsav.Parse(cur)
		if err != nil {
			return nil, nil, err
		}
		ent, err := c.ResolveBlock(re.Block)
		if err != nil {
			return nil, nil, err
		}
		blkBytes := cur[ent.Offset : ent.Offset+ent.Length]
		fullPath := jsav.ExpandBlockPath(ent, blkBytes, re.Path)
		newBlk, _, _, err := jsav.EditJSONPath(blkBytes, fullPath, re.Value, re.Create)
		if err != nil {
			return nil, nil, fmt.Errorf("recipe raw_edit %s.%s: %w", re.Block, re.Path, err)
		}
		cur, err = c.ReplaceBlocks(map[uint32][]byte{ent.HashU32: newBlk})
		if err != nil {
			return nil, nil, err
		}
		allActions = append(allActions, fmt.Sprintf("raw %s %s -> %s", ent.Hash, re.Path, re.Value))
	}

	return cur, allActions, nil
}
