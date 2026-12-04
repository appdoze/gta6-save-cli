package gta6

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"sort"
	"strings"

	"gta6-save-cli/internal/joaat"
	"gta6-save-cli/internal/jsav"
)

// Summary is a rich read-only inspection report for a decoded GTA VI JSAV save.
type Summary struct {
	File            string            `json:"file"`
	Version         uint32            `json:"version"`
	SizeBytes       int               `json:"size_bytes"`
	Aligned16       bool              `json:"aligned_16"`
	SHA256          string            `json:"sha256"`
	CodeBlocks      int               `json:"code_blocks"`
	ScriptBlocks    int               `json:"script_blocks"`
	ActiveCharacter string            `json:"active_character,omitempty"`
	WorldClock      string            `json:"world_clock,omitempty"`
	Coords          *[3]float64       `json:"coords,omitempty"`
	HealthStat      *HealthMeters     `json:"health_meters,omitempty"`
	Money           MoneySummary      `json:"money"`
	Completion      CompletionInfo    `json:"completion"`
	Relationship    *Relationship     `json:"relationship,omitempty"`
	CriminalProfile *CriminalProfiles `json:"criminal_profile,omitempty"`
	FogOfWar        *FogSummary       `json:"fog_of_war,omitempty"`
	Inventory       InventoryInfo     `json:"inventory"`
	Tools           []ToolStatus      `json:"tools,omitempty"`
	Challenges      []ChallengeSet    `json:"challenges,omitempty"`
	Doctor          DoctorReport      `json:"doctor"`
}

type HealthMeters struct {
	Health    float64 `json:"health"`
	MaxHealth float64 `json:"max_health"`
	Armour    float64 `json:"vest_armour"`
	MaxArmour float64 `json:"vest_max_armour"`
}

type MoneySummary struct {
	LuciaCash     int64 `json:"lucia_cash"`
	JasonCash     int64 `json:"jason_cash"`
	Bank          int64 `json:"bank"`
	FamilySavings int64 `json:"family_savings"`
	Total         int64 `json:"total"`
	FrozenAccount bool  `json:"frozen_account"`
}

type CompletionInfo struct {
	OverallPercent *float64 `json:"overall_percent,omitempty"`
	StoryPercent   *float64 `json:"story_percent,omitempty"`
}

type Relationship struct {
	Value  int64 `json:"value"`
	Level  int64 `json:"level"`
	Locked bool  `json:"locked"`
}

type CriminalProfiles struct {
	Lucia *float64 `json:"lucia,omitempty"`
	Jason *float64 `json:"jason,omitempty"`
}

type FogSummary struct {
	Version           int64 `json:"version"`
	DiscoveredRegions int   `json:"discovered_regions"`
	KnownMapTotal     int   `json:"known_map_total"`
}

type VehicleEntry struct {
	Index     int    `json:"index"`
	UID       int64  `json:"uid"`
	ModelHash string `json:"model_hash"`
	Name      string `json:"name"`
	SlotHash  string `json:"slot_hash"`
	ParentRow int64  `json:"parent_row"`
	Plate     string `json:"plate,omitempty"`
	Aircraft  bool   `json:"aircraft_risk,omitempty"`
}

type InventoryInfo struct {
	GarageVehicles  int            `json:"garage_vehicles"`
	AircraftCount   int            `json:"aircraft_in_garage"`
	Vehicles        []VehicleEntry `json:"vehicles,omitempty"`
	LuciaWeaponRows int            `json:"lucia_weapon_rows"`
	JasonWeaponRows int            `json:"jason_weapon_rows"`
	TotalWeaponRows int            `json:"total_weapon_rows"`
}

type ToolStatus struct {
	Hash    string `json:"hash"`
	Name    string `json:"name"`
	State   int64  `json:"state"`
	Granted bool   `json:"granted"`
}

type ChallengeSet struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Done  int    `json:"done"`
	Total int    `json:"total"`
}

// Inspect builds a full read-only Summary from raw JSAV bytes.
func Inspect(raw []byte, label string, full bool) (*Summary, error) {
	c, err := jsav.Parse(raw)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(raw)
	rep := &Summary{
		File:         label,
		Version:      c.Version,
		SizeBytes:    len(raw),
		Aligned16:    c.Aligned16,
		SHA256:       hex.EncodeToString(sum[:]),
		CodeBlocks:   c.CodeCount,
		ScriptBlocks: c.ScriptCount,
	}

	// 1. World Clock
	if body, ok, err := c.DecodeBlock(BlockWorldClock); err == nil && ok && body != nil {
		yr, okY := asInt64(body["$0x9ebbbabf"])
		mo, okM := asInt64(body["$0xbb64a995"])
		dy, okD := asInt64(body["$0xdbcb068b"])
		hr, okH := asInt64(body["$0xc8893d05"])
		mn, okMin := asInt64(body["$0xfb8c5018"])
		sc, okS := asInt64(body["$0xae65d6cb"])
		if okY && okM && okD && okH && okMin && okS {
			rep.WorldClock = fmt.Sprintf("%04d-%02d-%02d %02d:%02d:%02d", yr, mo+1, dy, hr, mn, sc)
		}
	}

	// 2. Active Ped (character, coords, health)
	if body, ok, err := c.DecodeBlock(BlockActivePed); err == nil && ok && body != nil {
		if v, okV := asUint32(body["$0x4e97df33"]); okV {
			switch v {
			case CharHashLucia:
				rep.ActiveCharacter = "Lucia"
			case CharHashJason:
				rep.ActiveCharacter = "Jason"
			default:
				rep.ActiveCharacter = fmt.Sprintf("0x%08x", v)
			}
		}
		if cm, okC := body["$0x0c928991"].(map[string]any); okC {
			x, okX := asFloat64(cm["$x"])
			y, okY := asFloat64(cm["$y"])
			z, okZ := asFloat64(cm["$z"])
			if okX && okY && okZ {
				coords := [3]float64{x, y, z}
				rep.Coords = &coords
			}
		}
		hp, okHP := asFloat64(body["$0x0834e1d0"])
		maxHP, okMHP := asFloat64(body["$0x4802abf7"])
		if okHP || okMHP {
			rep.HealthStat = &HealthMeters{Health: hp, MaxHealth: maxHP}
		}
	}

	// 2b. Looks block (vest armour)
	if body, ok, err := c.DecodeBlock(BlockLooks); err == nil && ok && body != nil {
		arm, maxArm := scanMaxVestArmour(body)
		if maxArm > 0 || arm > 0 {
			if rep.HealthStat == nil {
				rep.HealthStat = &HealthMeters{}
			}
			rep.HealthStat.Armour = arm
			rep.HealthStat.MaxArmour = maxArm
		}
	}

	// 3. Relationship & Criminal Profiles (0x22a87829)
	if body, ok, err := c.DecodeBlock(BlockPlayer); err == nil && ok && body != nil {
		val, okVal := asInt64(body["$0xab1347a3"])
		lvl, okLvl := asInt64(body["$0x650b110b"])
		locked, _ := body["$0x5a51aa09"].(bool)
		if okVal || okLvl {
			rep.Relationship = &Relationship{Value: val, Level: lvl, Locked: locked}
		}
		if attrSets, okS := body["$0xdad204f6"].([]any); okS {
			luHash, jaHash := joaat.Hash("lucia"), joaat.Hash("jason")
			var cp CriminalProfiles
			for _, rawSet := range attrSets {
				sm, okM := rawSet.(map[string]any)
				if !okM {
					continue
				}
				h, okH := parseTypedHash(sm["$0xacec22be"])
				if !okH {
					continue
				}
				if pv, okP := asFloat64(sm["$0x177caa16"]); okP {
					v := pv
					if h == luHash {
						cp.Lucia = &v
					} else if h == jaHash {
						cp.Jason = &v
					}
				}
			}
			if cp.Lucia != nil || cp.Jason != nil {
				rep.CriminalProfile = &cp
			}
		}
	}

	// 4. Fog of War
	if body, ok, err := c.DecodeBlock(BlockFogOfWar); err == nil && ok && body != nil {
		ver, _ := asInt64(body["$0x3521b964"])
		if list, okL := body["$0x31bfd061"].([]any); okL {
			rep.FogOfWar = &FogSummary{
				Version:           ver,
				DiscoveredRegions: len(list),
				KnownMapTotal:     KnownFogTotal,
			}
		}
	}

	// 5. Stats -> Completion
	if body, ok, err := c.DecodeBlock(BlockStats); err == nil && ok && body != nil {
		parseCompletion(body, &rep.Completion)
	}

	// 6. Inventory -> Money, Vehicles (+ plates from 0x7e56d644), Weapons
	platesByKey := readVehiclePlates(c)
	if body, ok, err := c.DecodeBlock(BlockInventory); err == nil && ok && body != nil {
		parseInventory(body, platesByKey, full, &rep.Money, &rep.Inventory)
	}

	// 7. Tools (scan both unlock pages 0x6df5d2cf and 0x7f587594)
	if full {
		var unlockBodies []map[string]any
		for _, blkH := range []uint32{BlockUnlockList0, BlockToolsUnlock} {
			if body, ok, err := c.DecodeBlock(blkH); err == nil && ok && body != nil {
				unlockBodies = append(unlockBodies, body)
			}
		}
		if len(unlockBodies) > 0 {
			rep.Tools = parseTools(unlockBodies...)
		}
	}

	// 8. Challenges
	if body, ok, err := c.DecodeBlock(BlockChallenges); err == nil && ok && body != nil {
		rep.Challenges = parseChallenges(body)
	}

	// 9. Doctor diagnostics
	rep.Doctor = RunDoctorParsed(c)
	return rep, nil
}

func scanMaxVestArmour(v any) (float64, float64) {
	var bestArm, bestMax float64
	var walk func(any)
	walk = func(node any) {
		switch t := node.(type) {
		case map[string]any:
			if arr, ok := t["$0x5e8a4ee1"].([]any); ok {
				for _, elem := range arr {
					if em, ok := elem.(map[string]any); ok {
						a, _ := asFloat64(em["$0x45b925e3"])
						m, _ := asFloat64(em["$0x9f8e2fa0"])
						if m > bestMax || (m == bestMax && a > bestArm) {
							bestArm = a
							bestMax = m
						}
					}
				}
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
	return bestArm, bestMax
}

func parseCompletion(st map[string]any, out *CompletionInfo) {
	baseTbl := extractUint32Data(st["$0x50983a95"])
	qualTbl := extractUint32Data(st["$0x592f1d24"])
	fg, ok := st["$0x0d49085d"].(map[string]any)
	if !ok || len(baseTbl) == 0 || len(qualTbl) == 0 {
		return
	}
	bIdx := extractInt64Data(fg["$0x92f37a48"])
	qIdx := extractInt64Data(fg["$0x4d20ff5b"])
	vals := extractFloat64Data(fg["$0x450ce2f0"])
	n := min3(len(vals), len(bIdx), len(qIdx))
	for i := 0; i < n; i++ {
		bi, qi := bIdx[i], qIdx[i]
		if bi < 0 || int(bi) >= len(baseTbl) || qi < 0 || int(qi) >= len(qualTbl) {
			continue
		}
		if baseTbl[bi] != StatTotalProgress {
			continue
		}
		r := math.Round(vals[i]*1e6) / 1e6
		switch qualTbl[qi] {
		case QualOverall:
			v := r
			out.OverallPercent = &v
		case QualStory:
			v := r
			out.StoryPercent = &v
		}
	}
}

func parseInventory(inv map[string]any, plates map[uint32]string, full bool, money *MoneySummary, invOut *InventoryInfo) {
	containers, ok := inv["$0x789bdd41"].([]any)
	if !ok {
		return
	}
	for idx, rawC := range containers {
		if idx > 1 {
			break
		}
		c, ok := rawC.(map[string]any)
		if !ok {
			continue
		}
		if sub, ok := c["$0xfc8f2620"].(map[string]any); ok {
			uids := extractInt64Data(sub["$0xb4bfeab1"])
			items := extractUint32Data(sub["$0xbe8e255c"])
			slots := extractUint32Data(sub["$0x12ae4287"])
			amts := extractInt64Data(sub["$0xe3fead7a"])
			parents := extractInt64Data(sub["$0xc5730137"])
			reg := extractInt64Data(c["$0xd558e4da"])

			// Resolve parentUID -> itemHash and parentUID -> parentRegisterIdx for accurate frozen-account detection
			itemByUID := make(map[uint64]uint32, len(uids))
			parentOfUID := make(map[uint64]int64, len(uids))
			for i := 0; i < len(uids) && i < len(items); i++ {
				itemByUID[uint64(uids[i])] = items[i]
				if i < len(parents) {
					parentOfUID[uint64(uids[i])] = parents[i]
				}
			}
			isUnderFrozen := func(row int) bool {
				if row >= len(parents) || len(reg) == 0 {
					return false
				}
				p := parents[row]
				for depth := 0; depth < 6; depth++ {
					if p < 0 || int(p) >= len(reg) {
						return false
					}
					pUID := uint64(reg[p])
					if itemByUID[pUID] == FrozenParent {
						return true
					}
					nextP, exists := parentOfUID[pUID]
					if !exists || nextP == p {
						return false
					}
					p = nextP
				}
				return false
			}

			n := min3(len(items), len(slots), len(amts))
			for i := 0; i < n; i++ {
				if items[i] != ItemMoneyCat {
					continue
				}
				if amts[i] > 0 && isUnderFrozen(i) {
					money.FrozenAccount = true
					continue
				}
				switch {
				case slots[i] == SlotCash && idx == 0:
					money.LuciaCash += amts[i]
				case slots[i] == SlotCash && idx == 1:
					money.JasonCash += amts[i]
				case idx == 0 && bankSlotCaps[slots[i]] > 0:
					money.Bank += amts[i]
				case idx == 0 && savingsSlotCaps[slots[i]] > 0:
					money.FamilySavings += amts[i]
				}
			}
		}

		if idx == 0 {
			if vsub, ok := c["$0x6ebbccb1"].(map[string]any); ok {
				uids := extractInt64Data(vsub["$0xb4bfeab1"])
				models := extractUint32Data(vsub["$0xbe8e255c"])
				slots := extractUint32Data(vsub["$0x12ae4287"])
				parents := extractInt64Data(vsub["$0xc5730137"])
				carIDs := extractUint32Data(vsub["$0xd65b1f97"])
				altIDs := extractUint32Data(vsub["$0x6a775761"])
				invOut.GarageVehicles = len(models)
				for i, m := range models {
					isAir := RiskyAircraftModels[m]
					if isAir {
						invOut.AircraftCount++
					}
					if !full {
						continue
					}
					var uid int64
					if i < len(uids) {
						uid = uids[i]
					}
					var sl uint32
					if i < len(slots) {
						sl = slots[i]
					}
					var pr int64
					if i < len(parents) {
						pr = parents[i]
					}
					plate := ""
					if i < len(carIDs) && plates[carIDs[i]] != "" {
						plate = plates[carIDs[i]]
					} else if i < len(altIDs) && plates[altIDs[i]] != "" {
						plate = plates[altIDs[i]]
					}
					invOut.Vehicles = append(invOut.Vehicles, VehicleEntry{
						Index:     i,
						UID:       uid,
						ModelHash: fmt.Sprintf("0x%08x", m),
						Name:      vehicleDisplayName(m),
						SlotHash:  fmt.Sprintf("0x%08x", sl),
						ParentRow: pr,
						Plate:     plate,
						Aircraft:  isAir,
					})
				}
			}
		}

		if wsub, ok := c["$0xc500ddf4"].(map[string]any); ok {
			wCount := len(extractInt64Data(wsub["$0xb4bfeab1"]))
			if idx == 0 {
				invOut.LuciaWeaponRows = wCount
			} else if idx == 1 {
				invOut.JasonWeaponRows = wCount
			}
		}
	}
	money.Total = money.LuciaCash + money.JasonCash + money.Bank + money.FamilySavings
	invOut.TotalWeaponRows = invOut.LuciaWeaponRows + invOut.JasonWeaponRows
}

func readVehiclePlates(c *jsav.Container) map[uint32]string {
	out := make(map[uint32]string)
	body, ok, err := c.DecodeBlock(BlockVehPayloads)
	if err != nil || !ok || body == nil {
		return out
	}
	list, ok := body["$0x74b31be3"].([]any)
	if !ok {
		return out
	}
	for _, rawElem := range list {
		em, ok := rawElem.(map[string]any)
		if !ok {
			continue
		}
		blobInts := extractInt64Data(em["$0x08ccb621"])
		if len(blobInts) < 54 {
			continue
		}
		blob := make([]byte, len(blobInts))
		for i, v := range blobInts {
			blob[i] = byte(v & 0xff)
		}
		plate, okPlate := extractVehicleBlobPlate(blob)
		if !okPlate {
			continue
		}
		if k2, ok := asUint32(em["$0x1b60404d"]); ok {
			out[k2] = plate
		}
	}
	return out
}

func parseTools(bodies ...map[string]any) []ToolStatus {
	stateByHash := make(map[uint32]int64)
	for _, body := range bodies {
		hashes := extractUint32Data(body["$0xc17a88eb"])
		states := extractInt64Data(body["$0xd681b464"])
		n := len(hashes)
		if len(states) < n {
			n = len(states)
		}
		for i := 0; i < n; i++ {
			stateByHash[hashes[i]] = states[i]
		}
	}
	out := make([]ToolStatus, 0, len(KnownTools))
	for _, kt := range KnownTools {
		st := stateByHash[kt.Hash]
		out = append(out, ToolStatus{
			Hash:    fmt.Sprintf("0x%08x", kt.Hash),
			Name:    kt.Name,
			State:   st,
			Granted: (st & 2) != 0,
		})
	}
	return out
}

func parseChallenges(body map[string]any) []ChallengeSet {
	list, ok := body["$0x0d01aa6b"].([]any)
	if !ok {
		return nil
	}
	out := make([]ChallengeSet, 0, len(list))
	for _, rawSet := range list {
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
		items, _ := sm["$0x272d68ad"].([]any)
		done := 0
		for _, it := range items {
			if im, ok := it.(map[string]any); ok {
				if b, ok := im["$0x5b6d61b8"].(bool); ok && b {
					done++
				}
			}
		}
		lbl := challengeSetLabels[id]
		if lbl == "" {
			lbl = id
		}
		out = append(out, ChallengeSet{ID: id, Label: lbl, Done: done, Total: len(items)})
	}
	return out
}

func findDuplicateInventoryUIDs(inv map[string]any) []int64 {
	containers, ok := inv["$0x789bdd41"].([]any)
	if !ok || len(containers) == 0 {
		return nil
	}
	seen := make(map[uint64]bool)
	seenDup := make(map[uint64]bool)
	var dups []int64
	for _, rawC := range containers {
		cm, ok := rawC.(map[string]any)
		if !ok {
			continue
		}
		for _, tkey := range inventoryTableKeys {
			sub, ok := cm[tkey].(map[string]any)
			if !ok {
				continue
			}
			uids := extractInt64Data(sub["$0xb4bfeab1"])
			items := extractUint32Data(sub["$0xbe8e255c"])
			for i, u := range uids {
				if u == 0 {
					continue
				}
				// G1: Never report the normal shared sp_player root row (item 0x48c58e62) as a duplicate!
				if i < len(items) && items[i] == ItemSPPlayer {
					continue
				}
				k := uint64(u)
				if seen[k] && !seenDup[k] {
					seenDup[k] = true
					dups = append(dups, u)
				}
				seen[k] = true
			}
		}
	}
	sort.Slice(dups, func(i, j int) bool { return dups[i] < dups[j] })
	return dups
}

func min3(a, b, c int) int {
	m := a
	if b < m {
		m = b
	}
	if c < m {
		m = c
	}
	return m
}
