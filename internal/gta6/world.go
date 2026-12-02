package gta6

import (
	"fmt"
	"strconv"
	"strings"

	"gta6-save-cli/internal/jsav"
)

// WorldEdit specifies optional world clock, date, teleport coordinates, and Fog of War edits.
type WorldEdit struct {
	TimeStr   string // "HH:MM:SS"
	DateStr   string // "YYYY-MM-DD"
	Teleport  string // "x,y,z" or preset name
	FogDonor  []byte // optional donor JSAV bytes whose 0x6ac593ca FogOfWar block will be transplanted
}

// EditWorld surgically modifies world clock/date, coordinates, and optional Fog of War donor block.
func EditWorld(raw []byte, req WorldEdit) ([]byte, []string, error) {
	c, err := jsav.Parse(raw)
	if err != nil {
		return nil, nil, err
	}
	replacements := map[uint32][]byte{}
	var actions []string

	// 1. Clock / Date (block 0x765fb4e3)
	if req.TimeStr != "" || req.DateStr != "" {
		blkBytes, ok := c.BlockBytes(BlockWorldClock)
		if !ok {
			return nil, nil, fmt.Errorf("world clock block 0x765fb4e3 missing")
		}
		ent, _ := c.ResolveBlock(fmt.Sprintf("0x%08x", BlockWorldClock))
		cur := blkBytes
		if req.TimeStr != "" {
			parts := strings.Split(strings.TrimSpace(req.TimeStr), ":")
			if len(parts) < 2 || len(parts) > 3 {
				return nil, nil, fmt.Errorf("time must be HH:MM or HH:MM:SS (got %q)", req.TimeStr)
			}
			hh, err1 := strconv.Atoi(parts[0])
			mm, err2 := strconv.Atoi(parts[1])
			ss := 0
			var err3 error
			if len(parts) == 3 {
				ss, err3 = strconv.Atoi(parts[2])
			}
			if err1 != nil || err2 != nil || err3 != nil || hh < 0 || hh > 23 || mm < 0 || mm > 59 || ss < 0 || ss > 59 {
				return nil, nil, fmt.Errorf("invalid time %q", req.TimeStr)
			}
			for _, kv := range []struct {
				k string
				v int
			}{
				{"$0xc8893d05", hh},
				{"$0xfb8c5018", mm},
				{"$0xae65d6cb", ss},
			} {
				p := jsav.ExpandBlockPath(ent, cur, kv.k)
				cur, _, _, err = jsav.EditJSONPath(cur, p, strconv.Itoa(kv.v), false)
				if err != nil {
					return nil, nil, err
				}
			}
			actions = append(actions, fmt.Sprintf("world time -> %02d:%02d:%02d", hh, mm, ss))
		}
		if req.DateStr != "" {
			parts := strings.Split(strings.TrimSpace(req.DateStr), "-")
			if len(parts) != 3 {
				return nil, nil, fmt.Errorf("date must be YYYY-MM-DD (got %q)", req.DateStr)
			}
			yr, err1 := strconv.Atoi(parts[0])
			mo, err2 := strconv.Atoi(parts[1])
			dy, err3 := strconv.Atoi(parts[2])
			if err1 != nil || err2 != nil || err3 != nil || yr < 1990 || yr > 2100 || mo < 1 || mo > 12 || dy < 1 || dy > 31 {
				return nil, nil, fmt.Errorf("invalid date %q", req.DateStr)
			}
			for _, kv := range []struct {
				k string
				v int
			}{
				{"$0x9ebbbabf", yr},
				{"$0xbb64a995", mo - 1}, // 0-based month in GTA VI
				{"$0xdbcb068b", dy},
			} {
				p := jsav.ExpandBlockPath(ent, cur, kv.k)
				cur, _, _, err = jsav.EditJSONPath(cur, p, strconv.Itoa(kv.v), false)
				if err != nil {
					return nil, nil, err
				}
			}
			actions = append(actions, fmt.Sprintf("world date -> %04d-%02d-%02d", yr, mo, dy))
		}
		replacements[BlockWorldClock] = cur
	}

	// 2. Teleport coords (block 0xe528fe31.$0x0c928991)
	if req.Teleport != "" {
		coords, err := parseCoordsOrPreset(req.Teleport)
		if err != nil {
			return nil, nil, err
		}
		blkBytes, ok := c.BlockBytes(BlockActivePed)
		if !ok {
			return nil, nil, fmt.Errorf("active ped block 0xe528fe31 missing")
		}
		ent, _ := c.ResolveBlock(fmt.Sprintf("0x%08x", BlockActivePed))
		cur := blkBytes
		for _, kv := range []struct {
			k string
			v float64
		}{
			{"$0x0c928991.$x", coords[0]},
			{"$0x0c928991.$y", coords[1]},
			{"$0x0c928991.$z", coords[2]},
		} {
			p := jsav.ExpandBlockPath(ent, cur, kv.k)
			cur, _, _, err = jsav.EditJSONPath(cur, p, formatFloat6(kv.v), false)
			if err != nil {
				return nil, nil, err
			}
		}
		replacements[BlockActivePed] = cur
		actions = append(actions, fmt.Sprintf("teleport coords -> (%.3f, %.3f, %.3f)", coords[0], coords[1], coords[2]))
	}

	// 3. Fog of War transplant from donor save
	if len(req.FogDonor) > 0 {
		donorC, err := jsav.Parse(req.FogDonor)
		if err != nil {
			return nil, nil, fmt.Errorf("parse fog donor: %w", err)
		}
		donorFog, ok := donorC.BlockBytes(BlockFogOfWar)
		if !ok {
			return nil, nil, fmt.Errorf("fog donor missing block 0x6ac593ca")
		}
		replacements[BlockFogOfWar] = donorFog
		actions = append(actions, fmt.Sprintf("transplanted FogOfWar block 0x6ac593ca (%d bytes)", len(donorFog)))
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

func parseCoordsOrPreset(s string) ([3]float64, error) {
	key := strings.ToLower(strings.TrimSpace(s))
	if preset, ok := TeleportPresets[key]; ok {
		return preset, nil
	}
	parts := strings.Split(strings.TrimSpace(s), ",")
	if len(parts) != 3 {
		return [3]float64{}, fmt.Errorf("teleport must be 'x,y,z' or preset (vice-beach, ocean-drive, leonida-key, downtown); got %q", s)
	}
	var out [3]float64
	for i := 0; i < 3; i++ {
		v, err := strconv.ParseFloat(strings.TrimSpace(parts[i]), 64)
		if err != nil {
			return [3]float64{}, fmt.Errorf("invalid coordinate %q: %w", parts[i], err)
		}
		out[i] = v
	}
	return out, nil
}
