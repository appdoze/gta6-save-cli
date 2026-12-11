package gta6

import (
	"fmt"
	"math"
	"strings"

	"gta6-save-cli/internal/joaat"
	"gta6-save-cli/internal/jsav"
)

// Criminal profile bounds (Save Garage engine/player.py:125 uses -100..0.25; real PS5 saves such as
// SARC0006 and Astra XO's 263-save survey observe -100..+10.0, with new game = -25.0).
const (
	CriminalProfileMin     = -100.0
	CriminalProfileMax     = 10.0
	CriminalProfileNewGame = -25.0
)

// PlayerEdit specifies optional player/character edits. Nil fields are untouched.
type PlayerEdit struct {
	ActiveCharacter string   // "lucia" or "jason"
	Health          *float64 // 1..250
	MaxHealth       *float64 // 50..250
	VestArmour      *float64 // 0..150
	Relationship    *int64   // 0..100
	RelLevel        *int64   // 0..4
	RelLocked       *bool
	LuciaProfile    *float64 // -100..+10 (real saves & Astra XO; Save Garage uses -100..0.25; $0x22a87829.$0xdad204f6 -> $0x177caa16)
	JasonProfile    *float64 // -100..+10 (real saves & Astra XO; Save Garage uses -100..0.25; $0x22a87829.$0xdad204f6 -> $0x177caa16)
	SpecialMeter    *int     // [EXPERIMENTAL] 1..100, raise-only: slot 24 in $0x749dbb9e for Lucia & Jason (Save Garage player.py)
	Skills          *int     // [EXPERIMENTAL] 1..99, raise-only: slots 9,10,13,15,19,20,35 in $0x749dbb9e for Lucia & Jason (Save Garage v1.54+ player.py; slot 14 is BodyWeight)
	UnlockPhoneApps bool     // ORs phone apps bitfield ($0x13964c2c in 0x96f1a1c3) with 8111 (unlocks Scooter Bros early)
}

// EditPlayer surgically edits character, health, vest armour, and relationship fields.
func EditPlayer(raw []byte, req PlayerEdit) ([]byte, []string, error) {
	c, err := jsav.Parse(raw)
	if err != nil {
		return nil, nil, err
	}
	replacements := map[uint32][]byte{}
	var actions []string

	// 1. Active Ped block (0xe528fe31): active character, health, max health
	if req.ActiveCharacter != "" || req.Health != nil || req.MaxHealth != nil {
		blkBytes, ok := c.BlockBytes(BlockActivePed)
		if !ok {
			return nil, nil, fmt.Errorf("active ped block 0xe528fe31 missing")
		}
		ent, _ := c.ResolveBlock(fmt.Sprintf("0x%08x", BlockActivePed))
		cur := blkBytes

		if req.ActiveCharacter != "" {
			var h uint32
			var label string
			switch strings.ToLower(strings.TrimSpace(req.ActiveCharacter)) {
			case "lucia":
				h = CharHashLucia
				label = "Lucia"
			case "jason":
				h = CharHashJason
				label = "Jason"
			default:
				return nil, nil, fmt.Errorf("active character must be 'lucia' or 'jason' (got %q)", req.ActiveCharacter)
			}
			p := jsav.ExpandBlockPath(ent, cur, "$0x4e97df33")
			cur, _, _, err = jsav.EditJSONPath(cur, p, fmt.Sprintf("%d", h), false)
			if err != nil {
				return nil, nil, err
			}
			// Sync ScriptInitialSpawn mirror (0xec2a7ce9.$0x45a134ec.$0xdee94c27.$0x72f469e2) if present
			if spawnBytes, hasSpawn := c.BlockBytes(BlockInitialSpawn); hasSpawn {
				spawnEnt, _ := c.ResolveBlock(fmt.Sprintf("0x%08x", BlockInitialSpawn))
				sp := jsav.ExpandBlockPath(spawnEnt, spawnBytes, "$0x45a134ec.$0xdee94c27.$0x72f469e2")
				if newSpawn, _, _, sErr := jsav.EditJSONPath(spawnBytes, sp, fmt.Sprintf("%d", int32(h)), false); sErr == nil {
					replacements[BlockInitialSpawn] = newSpawn
				}
			}
			actions = append(actions, fmt.Sprintf("active character -> %s (0x%08x)", label, h))
		}
		if req.MaxHealth != nil {
			if math.IsNaN(*req.MaxHealth) || math.IsInf(*req.MaxHealth, 0) || *req.MaxHealth < 50 || *req.MaxHealth > MaxSafeHealth {
				return nil, nil, fmt.Errorf("max health %v out of safe range 50..%.0f", *req.MaxHealth, MaxSafeHealth)
			}
			p := jsav.ExpandBlockPath(ent, cur, "$0x4802abf7")
			cur, _, _, err = jsav.EditJSONPath(cur, p, formatFloat6(*req.MaxHealth), false)
			if err != nil {
				return nil, nil, err
			}
			actions = append(actions, fmt.Sprintf("max health -> %.2f", *req.MaxHealth))
		}
		if req.Health != nil {
			if math.IsNaN(*req.Health) || math.IsInf(*req.Health, 0) || *req.Health < 1 || *req.Health > MaxSafeHealth {
				return nil, nil, fmt.Errorf("health %v out of safe range 1..%.0f", *req.Health, MaxSafeHealth)
			}
			p := jsav.ExpandBlockPath(ent, cur, "$0x0834e1d0")
			cur, _, _, err = jsav.EditJSONPath(cur, p, formatFloat6(*req.Health), false)
			if err != nil {
				return nil, nil, err
			}
			actions = append(actions, fmt.Sprintf("health -> %.2f", *req.Health))
		}
		replacements[BlockActivePed] = cur
	}

	// 2. PlayerCharacter block (0x22a87829): relationship, criminal profile, special meter & skills
	if req.Relationship != nil || req.RelLevel != nil || req.RelLocked != nil || req.LuciaProfile != nil || req.JasonProfile != nil || req.SpecialMeter != nil || req.Skills != nil {
		blkBytes, ok := c.BlockBytes(BlockPlayer)
		if !ok {
			return nil, nil, fmt.Errorf("player/relationship block 0x22a87829 missing")
		}
		ent, _ := c.ResolveBlock(fmt.Sprintf("0x%08x", BlockPlayer))
		cur := blkBytes
		if req.Relationship != nil {
			if *req.Relationship < 0 || *req.Relationship > 100 {
				return nil, nil, fmt.Errorf("relationship %d out of range 0..100", *req.Relationship)
			}
			p := jsav.ExpandBlockPath(ent, cur, "$0xab1347a3")
			cur, _, _, err = jsav.EditJSONPath(cur, p, fmt.Sprintf("%d", *req.Relationship), false)
			if err != nil {
				return nil, nil, err
			}
			actions = append(actions, fmt.Sprintf("relationship -> %d", *req.Relationship))
		}
		if req.RelLevel != nil {
			if *req.RelLevel < 0 || *req.RelLevel > 4 {
				return nil, nil, fmt.Errorf("relationship level %d out of range 0..4", *req.RelLevel)
			}
			p := jsav.ExpandBlockPath(ent, cur, "$0x650b110b")
			cur, _, _, err = jsav.EditJSONPath(cur, p, fmt.Sprintf("%d", *req.RelLevel), false)
			if err != nil {
				return nil, nil, err
			}
			actions = append(actions, fmt.Sprintf("relationship level -> %d", *req.RelLevel))
		}
		if req.RelLocked != nil {
			p := jsav.ExpandBlockPath(ent, cur, "$0x5a51aa09")
			cur, _, _, err = jsav.EditJSONPath(cur, p, fmt.Sprintf("%t", *req.RelLocked), false)
			if err != nil {
				return nil, nil, err
			}
			// Save Garage v1.43.7+ PS5-confirmed relationship override: when unlocking, also clear disabled ($0xa166f47a)
			if !*req.RelLocked {
				if pBody, okP, _ := c.DecodeBlock(BlockPlayer); okP && pBody != nil {
					if _, hasDis := pBody["$0xa166f47a"]; hasDis {
						dp := jsav.ExpandBlockPath(ent, cur, "$0xa166f47a")
						if nextC, _, _, dErr := jsav.EditJSONPath(cur, dp, "false", false); dErr == nil {
							cur = nextC
						}
					}
				}
			}
			actions = append(actions, fmt.Sprintf("relationship locked -> %t", *req.RelLocked))
		}
		// Criminal profile, special meter (slot 24), and skills (slots 9,10,13,14,15,19,20,35)
		// (Save Garage 1.49.0 engine/player.py:6-19, 116-125, 681-712)
		if req.LuciaProfile != nil || req.JasonProfile != nil || req.SpecialMeter != nil || req.Skills != nil {
			if req.SpecialMeter != nil && (*req.SpecialMeter < 1 || *req.SpecialMeter > 100) {
				return nil, nil, fmt.Errorf("special meter %d out of range 1..100", *req.SpecialMeter)
			}
			if req.Skills != nil && (*req.Skills < 1 || *req.Skills > 99) {
				return nil, nil, fmt.Errorf("skills %d out of range 1..99", *req.Skills)
			}
			pBody, okP, pErr := c.DecodeBlock(BlockPlayer)
			if pErr != nil || !okP || pBody == nil {
				return nil, nil, fmt.Errorf("player block 0x22a87829 unreadable")
			}
			attrSets, okS := pBody["$0xdad204f6"].([]any)
			if !okS {
				return nil, nil, fmt.Errorf("player block 0x22a87829 missing attributeSet $0xdad204f6 (attributes_layout)")
			}
			idxByChar := map[string]int{}
			luHash, jaHash := joaat.Hash("lucia"), joaat.Hash("jason")
			for idx, rawSet := range attrSets {
				sm, okM := rawSet.(map[string]any)
				if !okM {
					return nil, nil, fmt.Errorf("malformed attributeSet entry %d in 0x22a87829 (attributes_layout)", idx)
				}
				h, okH := parseTypedHash(sm["$0xacec22be"])
				if !okH {
					continue
				}
				var who string
				switch h {
				case luHash:
					who = "lucia"
				case jaHash:
					who = "jason"
				default:
					continue
				}
				if _, dup := idxByChar[who]; dup {
					return nil, nil, fmt.Errorf("duplicate attributeSet entry for %s in 0x22a87829 (attributes_layout)", who)
				}
				idxByChar[who] = idx
			}
			// Raise-only special meter (slot 24) & skills (slots 9,10,13,15,19,20,35; slot 14 is BodyWeight per Save Garage v1.54+)
			if req.SpecialMeter != nil || req.Skills != nil {
				skillSlots := []int{9, 10, 13, 15, 19, 20, 35}
				for _, ch := range []struct{ key, label string }{{"lucia", "Lucia"}, {"jason", "Jason"}} {
					idx, found := idxByChar[ch.key]
					if !found {
						return nil, nil, fmt.Errorf("attributeSet entry for %s missing from 0x22a87829 (attributes_layout)", ch.label)
					}
					sm := attrSets[idx].(map[string]any)
					attrsNode := sm["$0x749dbb9e"]
					vals := extractInt64Data(attrsNode)
					if len(vals) != 37 {
						return nil, nil, fmt.Errorf("%s attributes $0x749dbb9e length %d != 37 (attributes_layout)", ch.label, len(vals))
					}
					dirty := make(map[int]string)
					meterRaised := false
					oldMeter := vals[24]
					if req.SpecialMeter != nil && int64(*req.SpecialMeter) > vals[24] {
						dirty[24] = fmt.Sprintf("%d", *req.SpecialMeter)
						meterRaised = true
					}
					skillsRaised := 0
					if req.Skills != nil {
						for _, slot := range skillSlots {
							if int64(*req.Skills) > vals[slot] {
								dirty[slot] = fmt.Sprintf("%d", *req.Skills)
								skillsRaised++
							}
						}
					}
					if len(dirty) > 0 {
						rel := fmt.Sprintf("$0xdad204f6.%d.$0x749dbb9e", idx)
						if _, isMap := attrsNode.(map[string]any); isMap {
							rel += ".$data"
						}
						ap := jsav.ExpandBlockPath(ent, cur, rel)
						origArr, err := jsav.GetJSONPath(cur, ap)
						if err != nil {
							return nil, nil, fmt.Errorf("read %s attributes: %w", ch.label, err)
						}
						spliced, err := spliceJSONArrayTokens(origArr, dirty)
						if err != nil {
							return nil, nil, fmt.Errorf("splice %s attributes: %w", ch.label, err)
						}
						cur, _, _, err = jsav.EditJSONPath(cur, ap, spliced, false)
						if err != nil {
							return nil, nil, fmt.Errorf("edit %s attributes: %w", ch.label, err)
						}
						if meterRaised {
							actions = append(actions, fmt.Sprintf("%s special meter (slot 24): %d -> %d [experimental]", ch.label, oldMeter, *req.SpecialMeter))
						}
						if skillsRaised > 0 {
							actions = append(actions, fmt.Sprintf("%s skills (%d/7 slots raised -> %d) [experimental]", ch.label, skillsRaised, *req.Skills))
						}
					}
				}
			}
			type profReq struct {
				key   string
				label string
				val   *float64
			}
			for _, pr := range []profReq{
				{"lucia", "Lucia", req.LuciaProfile},
				{"jason", "Jason", req.JasonProfile},
			} {
				if pr.val == nil {
					continue
				}
				v := *pr.val
				if math.IsNaN(v) || math.IsInf(v, 0) || v < CriminalProfileMin || v > CriminalProfileMax {
					return nil, nil, fmt.Errorf("%s criminal profile %v out of safe range %.0f..%.2f (out_of_range)", pr.label, v, CriminalProfileMin, CriminalProfileMax)
				}
				idx, found := idxByChar[pr.key]
				if !found {
					return nil, nil, fmt.Errorf("attributeSet entry for %s missing from 0x22a87829 (attributes_layout)", pr.label)
				}
				sm := attrSets[idx].(map[string]any)
				if lockVal, okLock := asInt64(sm["$0x5a5b3473"]); okLock && lockVal == 3 {
					return nil, nil, fmt.Errorf("%s criminal profile is permanently locked Irredeemable ($0x5a5b3473 == 3); refusing to overwrite", pr.label)
				}
				if _, okF := asFloat64(sm["$0x177caa16"]); !okF {
					return nil, nil, fmt.Errorf("%s criminal profile $0x177caa16 missing or non-numeric (layout_changed)", pr.label)
				}
				// Exact Save Garage profile_token: float32 formatted with 6 decimals, normalizing -0.0 to 0.000000
				f32 := float32(v)
				if f32 == 0 {
					f32 = 0
				}
				tok := fmt.Sprintf("%.6f", float64(f32))
				p := jsav.ExpandBlockPath(ent, cur, fmt.Sprintf("$0xdad204f6.%d.$0x177caa16", idx))
				oldTok, _ := jsav.GetJSONPath(cur, p)
				if oldTok != tok {
					cur, _, _, err = jsav.EditJSONPath(cur, p, tok, false)
					if err != nil {
						return nil, nil, fmt.Errorf("edit %s criminal profile: %w", pr.label, err)
					}
					actions = append(actions, fmt.Sprintf("%s criminal profile: %s -> %s", pr.label, oldTok, tok))
				}
			}
		}
		replacements[BlockPlayer] = cur
	}

	// 2b. Phone apps bitfield unlock (block 0x96f1a1c3 -> $0x13964c2c |= 8111, unlocks Scooter Bros in Ch. 1)
	if req.UnlockPhoneApps {
		if pBytes, hasPhone := c.BlockBytes(BlockPhone); hasPhone {
			root, pErr := decodeRawJSONMap(pBytes)
			if pErr == nil {
				type bitPatch struct {
					path string
					val  int64
				}
				var patches []bitPatch
				var walkPhone func(node any, prefix string)
				walkPhone = func(node any, prefix string) {
					switch t := node.(type) {
					case map[string]any:
						for k, v := range t {
							next := k
							if prefix != "" {
								next = prefix + "." + k
							}
							if k == "$0x13964c2c" {
								if curBits, okB := asInt64(v); okB {
									newBits := curBits | PhoneAppsUnlockMask
									if newBits != curBits {
										patches = append(patches, bitPatch{path: next, val: newBits})
									}
								}
								continue
							}
							walkPhone(v, next)
						}
					case []any:
						for i, elem := range t {
							walkPhone(elem, fmt.Sprintf("%s.%d", prefix, i))
						}
					}
				}
				walkPhone(root, "")
				if len(patches) > 0 {
					curP := pBytes
					for _, bp := range patches {
						curP, _, _, err = jsav.EditJSONPath(curP, bp.path, fmt.Sprintf("%d", bp.val), false)
						if err != nil {
							return nil, nil, err
						}
					}
					replacements[BlockPhone] = curP
					actions = append(actions, fmt.Sprintf("unlocked phone apps bitfield ($0x13964c2c |= %d) on %d phone(s)", PhoneAppsUnlockMask, len(patches)))
				} else {
					actions = append(actions, "phone apps bitfield ($0x13964c2c) already unlocked")
				}
			}
		} else {
			return nil, nil, fmt.Errorf("phone block 0x96f1a1c3 missing")
		}
	}

	// 3. Vest armour in Looks block (0x9653b39d): update every slot whose max_armour > 0
	if req.VestArmour != nil {
		if math.IsNaN(*req.VestArmour) || math.IsInf(*req.VestArmour, 0) || *req.VestArmour < 0 || *req.VestArmour > 150 {
			return nil, nil, fmt.Errorf("vest armour %v out of safe range 0..150", *req.VestArmour)
		}
		blkBytes, ok := c.BlockBytes(BlockLooks)
		if !ok {
			return nil, nil, fmt.Errorf("looks block 0x9653b39d missing")
		}
		root, err := decodeRawJSONMap(blkBytes)
		if err != nil {
			return nil, nil, err
		}
		paths := findActiveArmourPaths(root)
		if len(paths) == 0 {
			actions = append(actions, "no worn vest armour slot found in 0x9653b39d (skipped)")
		} else {
			cur := blkBytes
			for _, ap := range paths {
				cur, _, _, err = jsav.EditJSONPath(cur, ap, formatFloat6(*req.VestArmour), false)
				if err != nil {
					return nil, nil, err
				}
			}
			replacements[BlockLooks] = cur
			actions = append(actions, fmt.Sprintf("worn vest armour -> %.2f (%d slot(s))", *req.VestArmour, len(paths)))
		}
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

func findActiveArmourPaths(root map[string]any) []string {
	var paths []string
	var walk func(node any, prefix string)
	walk = func(node any, prefix string) {
		switch t := node.(type) {
		case map[string]any:
			for k, v := range t {
				next := k
				if prefix != "" {
					next = prefix + "." + k
				}
				if k == "$0x5e8a4ee1" {
					if arr, ok := v.([]any); ok {
						for i, elem := range arr {
							if em, ok := elem.(map[string]any); ok {
								if m, okM := asFloat64(em["$0x9f8e2fa0"]); okM && m > 0 {
									paths = append(paths, fmt.Sprintf("%s.%d.$0x45b925e3", next, i))
								}
							}
						}
					}
					continue
				}
				walk(v, next)
			}
		case []any:
			for i, v := range t {
				walk(v, fmt.Sprintf("%s.%d", prefix, i))
			}
		}
	}
	walk(root, "")
	return paths
}
