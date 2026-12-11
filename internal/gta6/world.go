package gta6

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"gta6-save-cli/internal/jsav"
)

// Safe Leonida world coordinate bounds (Starocean101/Grand-theft-auto-6-game-save-editor- src/engine.js:2305).
const (
	maxTeleportXY = 20000.0
	minTeleportZ  = -2000.0
	maxTeleportZ  = 20000.0
)

// WorldEdit specifies optional world clock, date, teleport coordinates, and Fog of War edits.
type WorldEdit struct {
	TimeStr  string // "HH:MM[:SS]"
	DateStr  string // "YYYY-MM-DD"
	Teleport string // "x,y,z" or preset name
	FogDonor []byte // optional donor JSAV bytes whose 0x6ac593ca FogOfWar block will be transplanted
}

// EditWorld surgically modifies all 3 world clock/date copies (SimpleVariables 0x765fb4e3,
// Persistence 0x5399d3f4, and ScriptInitialSpawn 0xec2a7ce9 LastTimeOfDay), teleport coordinates,
// and optional Fog of War donor block.
func EditWorld(raw []byte, req WorldEdit) ([]byte, []string, error) {
	c, err := jsav.Parse(raw)
	if err != nil {
		return nil, nil, err
	}
	replacements := map[uint32][]byte{}
	var actions []string

	// 1. Clock / Date (sync SimpleVariables 0x765fb4e3 + Persistence 0x5399d3f4 + ScriptInitialSpawn 0xec2a7ce9)
	if req.TimeStr != "" || req.DateStr != "" {
		if _, ok := c.BlockBytes(BlockWorldClock); !ok {
			return nil, nil, fmt.Errorf("world clock block 0x765fb4e3 missing")
		}
		clockBody, _, _ := c.DecodeBlock(BlockWorldClock)
		curYr, _ := asInt64(clockBody["$0x9ebbbabf"])
		curMo0, _ := asInt64(clockBody["$0xbb64a995"])
		curDy, _ := asInt64(clockBody["$0xdbcb068b"])
		curHr, _ := asInt64(clockBody["$0xc8893d05"])
		curMn, _ := asInt64(clockBody["$0xfb8c5018"])
		curSc, _ := asInt64(clockBody["$0xae65d6cb"])

		yr, mo, dy := int(curYr), int(curMo0)+1, int(curDy)
		hh, mm, ss := int(curHr), int(curMn), int(curSc)

		var timeEdits, dateEdits []struct {
			k string
			v int
		}
		if req.TimeStr != "" {
			parts := strings.Split(strings.TrimSpace(req.TimeStr), ":")
			if len(parts) < 2 || len(parts) > 3 {
				return nil, nil, fmt.Errorf("time must be HH:MM or HH:MM:SS (got %q)", req.TimeStr)
			}
			var err1, err2, err3 error
			hh, err1 = strconv.Atoi(parts[0])
			mm, err2 = strconv.Atoi(parts[1])
			ss = 0
			if len(parts) == 3 {
				ss, err3 = strconv.Atoi(parts[2])
			}
			if err1 != nil || err2 != nil || err3 != nil || hh < 0 || hh > 23 || mm < 0 || mm > 59 || ss < 0 || ss > 59 {
				return nil, nil, fmt.Errorf("invalid time %q", req.TimeStr)
			}
			timeEdits = []struct {
				k string
				v int
			}{
				{"$0xc8893d05", hh},
				{"$0xfb8c5018", mm},
				{"$0xae65d6cb", ss},
			}
		}
		if req.DateStr != "" {
			parts := strings.Split(strings.TrimSpace(req.DateStr), "-")
			if len(parts) != 3 {
				return nil, nil, fmt.Errorf("date must be YYYY-MM-DD (got %q)", req.DateStr)
			}
			var err1, err2, err3 error
			yr, err1 = strconv.Atoi(parts[0])
			mo, err2 = strconv.Atoi(parts[1])
			dy, err3 = strconv.Atoi(parts[2])
			if err1 != nil || err2 != nil || err3 != nil || yr < 1900 || yr > 2100 || mo < 1 || mo > 12 || dy < 1 || dy > 31 {
				return nil, nil, fmt.Errorf("invalid date %q", req.DateStr)
			}
			checkDate := time.Date(yr, time.Month(mo), dy, 0, 0, 0, 0, time.UTC)
			if checkDate.Year() != yr || int(checkDate.Month()) != mo || checkDate.Day() != dy {
				return nil, nil, fmt.Errorf("non-existent calendar date %q", req.DateStr)
			}
			dateEdits = []struct {
				k string
				v int
			}{
				{"$0x9ebbbabf", yr},
				{"$0xbb64a995", mo - 1}, // 0-based month in GTA VI
				{"$0xdbcb068b", dy},
			}
		}

		allClockEdits := append(timeEdits, dateEdits...)
		// Apply to SimpleVariables (0x765fb4e3) and Persistence mirror (0x5399d3f4)
		for _, blkHash := range []uint32{BlockWorldClock, BlockWorldPersist} {
			bb, has := c.BlockBytes(blkHash)
			if !has {
				if blkHash == BlockWorldClock {
					return nil, nil, fmt.Errorf("world clock block 0x%08x missing", blkHash)
				}
				continue
			}
			ent, _ := c.ResolveBlock(fmt.Sprintf("0x%08x", blkHash))
			cur := bb
			for _, kv := range allClockEdits {
				p := jsav.ExpandBlockPath(ent, cur, kv.k)
				nextCur, _, _, eErr := jsav.EditJSONPath(cur, p, strconv.Itoa(kv.v), false)
				if eErr != nil {
					if blkHash == BlockWorldClock {
						return nil, nil, eErr
					}
					cur = nil
					break
				}
				cur = nextCur
			}
			if cur != nil {
				replacements[blkHash] = cur
			}
		}

		// Sync ScriptInitialSpawn.LastTimeOfDay (0xec2a7ce9.$0x45a134ec.$0xdee94c27.$0x98775f68) as Unix epoch UTC
		if yr >= 1970 && mo >= 1 && mo <= 12 && dy >= 1 && dy <= 31 {
			if spawnBytes, hasSpawn := c.BlockBytes(BlockInitialSpawn); hasSpawn {
				epoch := time.Date(yr, time.Month(mo), dy, hh, mm, ss, 0, time.UTC).Unix()
				spawnEnt, _ := c.ResolveBlock(fmt.Sprintf("0x%08x", BlockInitialSpawn))
				sp := jsav.ExpandBlockPath(spawnEnt, spawnBytes, "$0x45a134ec.$0xdee94c27.$0x98775f68")
				if newSpawn, _, _, sErr := jsav.EditJSONPath(spawnBytes, sp, strconv.FormatInt(epoch, 10), false); sErr == nil {
					replacements[BlockInitialSpawn] = newSpawn
				}
			}
		}

		if req.TimeStr != "" {
			actions = append(actions, fmt.Sprintf("world time -> %02d:%02d:%02d (synced clock mirrors)", hh, mm, ss))
		}
		if req.DateStr != "" {
			actions = append(actions, fmt.Sprintf("world date -> %04d-%02d-%02d (synced clock mirrors)", yr, mo, dy))
		}
	}

	// 2. Teleport coords (sync BOTH ActivePed 0xe528fe31.$0x0c928991 AND ScriptInitialSpawn 0xec2a7ce9.$0x45a134ec.$0xdee94c27.$0x2118c848)
	if req.Teleport != "" {
		coords, isApprox, err := parseCoordsOrPreset(req.Teleport)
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

		// Sync ScriptInitialSpawn spawn point mirror so both position copies match
		syncedSpawn := false
		spawnBytes, hasSpawn := replacements[BlockInitialSpawn]
		if !hasSpawn {
			spawnBytes, hasSpawn = c.BlockBytes(BlockInitialSpawn)
		}
		if hasSpawn {
			spawnEnt, _ := c.ResolveBlock(fmt.Sprintf("0x%08x", BlockInitialSpawn))
			curSpawn := spawnBytes
			spawnOK := true
			for _, kv := range []struct {
				k string
				v float64
			}{
				{"$0x45a134ec.$0xdee94c27.$0x2118c848.$x", coords[0]},
				{"$0x45a134ec.$0xdee94c27.$0x2118c848.$y", coords[1]},
				{"$0x45a134ec.$0xdee94c27.$0x2118c848.$z", coords[2]},
			} {
				sp := jsav.ExpandBlockPath(spawnEnt, curSpawn, kv.k)
				nextSpawn, _, _, sErr := jsav.EditJSONPath(curSpawn, sp, formatFloat6(kv.v), false)
				if sErr != nil {
					spawnOK = false
					break
				}
				curSpawn = nextSpawn
			}
			if spawnOK {
				replacements[BlockInitialSpawn] = curSpawn
				syncedSpawn = true
			}
		}

		note := " [EXPERIMENTAL — Save Garage 1.57.0 ground/save spot; moves active character only; street-level tested on PS5, elevated bridges untested]"
		if syncedSpawn {
			note = " (synced ActivePed + ScriptInitialSpawn)" + note
		}
		if isApprox {
			note += " (warning: reference Z height is approximate; verify in-game)"
		}
		actions = append(actions, fmt.Sprintf("teleport coords -> (%.3f, %.3f, %.3f)%s", coords[0], coords[1], coords[2], note))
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

// ListTeleportSpots returns all 114 exact game-written save & Robbery LocationRecords ground spots
// from Save Garage v1.57.0 (engine/teleportdata.py).
func ListTeleportSpots() []TeleportSpot {
	out := make([]TeleportSpot, len(ExactTeleportSpots))
	copy(out, ExactTeleportSpots)
	return out
}

// legacyTeleportAlias maps the original 4 friendly names to exact game-written coordinates
// (vice-beach from real PS5 save, ocean-drive / leonida-key / downtown to exact Save Garage 1.57.0 ground spots).
var legacyTeleportAlias = map[string]string{
	"ocean-drive": "s1756_-159",   // Vice City beachfront exact save spot
	"leonida-key": "s-3173_-6659", // Leonida Keys exact save spot
	"downtown":    "s-1365_373",   // Vice City exact save spot
}

func parseCoordsOrPreset(s string) ([3]float64, bool, error) {
	key := strings.ToLower(strings.TrimSpace(s))
	if mapped, ok := legacyTeleportAlias[key]; ok {
		key = mapped
	}
	if key == "vice-beach" {
		if preset, ok := TeleportPresets[key]; ok {
			return preset, false, nil
		}
	}
	// Exact ID match across all 114 Save Garage v1.57.0 spots
	for _, sp := range ExactTeleportSpots {
		if strings.ToLower(sp.ID) == key || strings.ToLower(sp.Label) == key {
			return [3]float64{sp.X, sp.Y, sp.Z}, false, nil
		}
	}
	// Unique substring match across spot label or area+label
	var matches []TeleportSpot
	for _, sp := range ExactTeleportSpots {
		full := strings.ToLower(sp.Area + " " + sp.Label)
		if strings.Contains(full, key) {
			matches = append(matches, sp)
		}
	}
	if len(matches) == 1 {
		return [3]float64{matches[0].X, matches[0].Y, matches[0].Z}, false, nil
	}
	if len(matches) > 1 {
		sample := make([]string, 0, 5)
		for i, m := range matches {
			if i >= 5 {
				sample = append(sample, fmt.Sprintf("... (%d total)", len(matches)))
				break
			}
			sample = append(sample, fmt.Sprintf("%s (%s — %s)", m.ID, m.Area, m.Label))
		}
		return [3]float64{}, false, fmt.Errorf("ambiguous teleport spot %q matched %d spots: %s (run `world --list-teleports`)", s, len(matches), strings.Join(sample, ", "))
	}
	parts := strings.Split(strings.TrimSpace(s), ",")
	if len(parts) != 3 {
		return [3]float64{}, false, fmt.Errorf("teleport must be 'x,y,z', a preset (vice-beach, ocean-drive, leonida-key, downtown), or one of 114 exact spot IDs (run `world --list-teleports`); got %q", s)
	}
	var out [3]float64
	for i := 0; i < 3; i++ {
		v, err := strconv.ParseFloat(strings.TrimSpace(parts[i]), 64)
		if err != nil {
			return [3]float64{}, false, fmt.Errorf("invalid coordinate %q: %w", parts[i], err)
		}
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return [3]float64{}, false, fmt.Errorf("teleport coordinate %q must be a finite number", parts[i])
		}
		out[i] = v
	}
	if math.Abs(out[0]) > maxTeleportXY || math.Abs(out[1]) > maxTeleportXY || out[2] < minTeleportZ || out[2] > maxTeleportZ {
		return [3]float64{}, false, fmt.Errorf("teleport coordinates (%.3f, %.3f, %.3f) outside safe Leonida world bounds (X/Y in [%.0f, %.0f], Z in [%.0f, %.0f])",
			out[0], out[1], out[2], -maxTeleportXY, maxTeleportXY, minTeleportZ, maxTeleportZ)
	}
	return out, false, nil
}
