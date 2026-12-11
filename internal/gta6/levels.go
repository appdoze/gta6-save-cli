package gta6

import (
	"fmt"
	"strconv"
	"strings"

	"gta6-save-cli/internal/joaat"
	"gta6-save-cli/internal/jsav"
)

// Character strength/cardio/focus level editing & Jason strength <= 3 repair
// (Save Garage 1.49.0 engine/levels.py, experimental — not yet PS5-tested).
//
// IMPORTANT PS5 SAFETY RULE (Save Garage levels.py:43-56):
// Setting Jason's strength above stored 3 (level 4 in-game) caused Jason to get stuck at
// level 5 with low muscle and gym bugs. This editor hard-caps Jason's strength at stored 3
// and provides `doctor --repair jason-strength` to fix saves already stuck > 3.
const (
	BlockCharPhysique uint32 = 0x46f14889 // ScriptCharacterPhysique

	physiqueWrapKey  = "$0x45a134ec"
	physiqueLuciaKey = "$0x149f1b42"
	physiqueJasonKey = "$0x6e3c5198"

	physiqueMuscleLevel    = "$0x2c4379f2"
	physiqueMusclePoints   = "$0x6d5fdcac"
	physiqueMuscleProgress = "$0x98a91935" // body value: 4 * strength + weight (Save Garage levels.py)
	physiqueMuscleMeter    = "$0x9e5680ec" // sessions toward next strength level

	physiqueWeightLevel  = "$0x1f03ac22"
	physiqueWeightPoints = "$0x08afad69"

	physiqueCardioLevel  = "$0x381bd0ae"
	physiqueCardioPoints = "$0xbbacaf36"
	physiqueCardioMeter  = "$0x62d12a89" // sessions toward next cardio level

	physiqueFocusLevel  = "$0xd3de8c6b"
	physiqueFocusPoints = "$0x168792d9"

	// Save Garage v1.54.0 (levels.py THE LOOK): PlayerCharacter (0x22a87829) attribute slots
	// that the game derives from the body value (must stay synced with strength/weight).
	playerAttrSlotMuscle = 29
	playerAttrSlotWeight = 14

	LuciaMaxStrength = 4
	JasonMaxStrength = 3 // HARD CAP: stored 4 breaks Jason's gym progression on PS5
	MaxCardioLevel   = 3
	MaxFocusLevel    = 3
	MaxWeightLevel   = 3
)

var (
	muscleLookTable = map[string][]int{
		"lucia": {40, 60, 80, 90, 100},
		"jason": {40, 60, 80, 100},
	}
	weightLookTable = []int{40, 60, 80, 100}
)

// CharacterLevelsEdit specifies optional experimental strength/cardio/focus edits.
type CharacterLevelsEdit struct {
	Character string // "both" (default/empty), "lucia", or "jason"
	Strength  *int   // 0..4 for Lucia, 0..3 HARD CAP for Jason
	Cardio    *int   // 0..3
	Focus     *int   // 0..3
	MaxAll    bool   // Sets Lucia=(4,3,3) and Jason=(3,3,3)
}

type physiqueAttrSpec struct {
	name       string
	label      string
	levelKey   string
	pointsKey  string
	keepCounts bool
	isMuscle   bool
}

var physiqueAttrs = []physiqueAttrSpec{
	{name: "muscle", label: "Strength", levelKey: physiqueMuscleLevel, pointsKey: physiqueMusclePoints, isMuscle: true},
	{name: "cardio", label: "Cardio", levelKey: physiqueCardioLevel, pointsKey: physiqueCardioPoints, keepCounts: true},
	{name: "focus", label: "Focus", levelKey: physiqueFocusLevel, pointsKey: physiqueFocusPoints, keepCounts: true},
}

func charMaxLevel(who, attr string) int {
	switch attr {
	case "muscle":
		if who == "jason" {
			return JasonMaxStrength
		}
		return LuciaMaxStrength
	case "cardio":
		return MaxCardioLevel
	case "focus":
		return MaxFocusLevel
	default:
		return 0
	}
}

// EditCharacterLevels edits Lucia's and/or Jason's strength, cardio, and focus levels
// in BOTH ScriptCharacterPhysique (0x46f14889) and Stats (0x0635cbd9), enforcing Jason's
// stored strength <= 3 cap (Save Garage 1.49.0 engine/levels.py).
func EditCharacterLevels(raw []byte, req CharacterLevelsEdit) ([]byte, []string, error) {
	if !req.MaxAll && req.Strength == nil && req.Cardio == nil && req.Focus == nil {
		return raw, nil, nil
	}
	whoSel := strings.ToLower(strings.TrimSpace(req.Character))
	if whoSel == "" {
		whoSel = "both"
	}
	var targets []string
	switch whoSel {
	case "both":
		targets = []string{"lucia", "jason"}
	case "lucia":
		targets = []string{"lucia"}
	case "jason":
		targets = []string{"jason"}
	default:
		return nil, nil, fmt.Errorf("invalid --levels-char %q (expected both, lucia, or jason)", req.Character)
	}

	// Build desired per-character map and enforce Jason strength <= 3 cap
	want := make(map[string]map[string]int, len(targets))
	var capNotes []string
	for _, who := range targets {
		m := make(map[string]int)
		if req.MaxAll {
			m["muscle"] = charMaxLevel(who, "muscle")
			m["cardio"] = MaxCardioLevel
			m["focus"] = MaxFocusLevel
		}
		if req.Strength != nil {
			v := *req.Strength
			if v < 0 || v > LuciaMaxStrength {
				return nil, nil, fmt.Errorf("strength %d out of range 0..%d", v, LuciaMaxStrength)
			}
			if who == "jason" && v > JasonMaxStrength {
				if whoSel == "jason" {
					return nil, nil, fmt.Errorf("refusing Jason strength %d: Jason's stored strength is hard-capped at %d (level 4 gets stuck at the gym on PS5)", v, JasonMaxStrength)
				}
				v = JasonMaxStrength
				capNotes = append(capNotes, fmt.Sprintf("capped Jason strength at stored %d (level 4 gets stuck on PS5)", JasonMaxStrength))
			}
			m["muscle"] = v
		}
		if req.Cardio != nil {
			v := *req.Cardio
			if v < 0 || v > MaxCardioLevel {
				return nil, nil, fmt.Errorf("cardio %d out of range 0..%d", v, MaxCardioLevel)
			}
			m["cardio"] = v
		}
		if req.Focus != nil {
			v := *req.Focus
			if v < 0 || v > MaxFocusLevel {
				return nil, nil, fmt.Errorf("focus %d out of range 0..%d", v, MaxFocusLevel)
			}
			m["focus"] = v
		}
		if len(m) > 0 {
			want[who] = m
		}
	}

	return applyCharacterLevelsMap(raw, want, capNotes, true)
}

func applyCharacterLevelsMap(raw []byte, want map[string]map[string]int, extraNotes []string, experimentalTag bool) ([]byte, []string, error) {
	if len(want) == 0 {
		return raw, nil, nil
	}
	c, err := jsav.Parse(raw)
	if err != nil {
		return nil, nil, err
	}
	physBytes, ok := c.BlockBytes(BlockCharPhysique)
	if !ok {
		return nil, nil, fmt.Errorf("ScriptCharacterPhysique block 0x46f14889 missing")
	}
	physBody, okDec, err := c.DecodeBlock(BlockCharPhysique)
	if err != nil || !okDec || physBody == nil {
		return nil, nil, fmt.Errorf("ScriptCharacterPhysique block 0x46f14889 unreadable")
	}
	wrap, okW := physBody[physiqueWrapKey].(map[string]any)
	if !okW {
		return nil, nil, fmt.Errorf("ScriptCharacterPhysique $0x45a134ec missing (levels_layout)")
	}
	st, err := newStatsEditor(c)
	if err != nil {
		return nil, nil, err
	}

	physEnt, _ := c.ResolveBlock(fmt.Sprintf("0x%08x", BlockCharPhysique))
	curPhys := physBytes
	physChanged := false
	var actions []string
	bodyLookUpdates := make(map[string][2]int) // who -> {strength, weight} for 0x22a87829 slots 29 & 14

	recordKey := map[string]string{"lucia": physiqueLuciaKey, "jason": physiqueJasonKey}
	statOwner := map[string]string{"lucia": "charlucia", "jason": "charjason"}
	charLabel := map[string]string{"lucia": "Lucia", "jason": "Jason"}
	meterKey := map[string]string{"muscle": physiqueMuscleMeter, "cardio": physiqueCardioMeter}

	for _, who := range []string{"lucia", "jason"} {
		attrMap, ok := want[who]
		if !ok {
			continue
		}
		recKey := recordKey[who]
		rec, okR := wrap[recKey].(map[string]any)
		if !okR {
			return nil, nil, fmt.Errorf("ScriptCharacterPhysique missing %s record %s (levels_layout)", charLabel[who], recKey)
		}
		owner := statOwner[who]
		for _, a := range physiqueAttrs {
			target, okA := attrMap[a.name]
			if !okA {
				continue
			}
			if target < 0 || target > charMaxLevel(who, a.name) {
				return nil, nil, fmt.Errorf("%s %s %d out of range 0..%d", charLabel[who], a.label, target, charMaxLevel(who, a.name))
			}
			curLvl, okL := asInt64(rec[a.levelKey])
			curPts, okP := asInt64(rec[a.pointsKey])
			if !okL || !okP {
				return nil, nil, fmt.Errorf("%s %s fields missing in 0x46f14889 (levels_layout)", charLabel[who], a.label)
			}
			statNow, hasStat := st.getInt("currentlevel", a.name, owner)
			if !hasStat {
				return nil, nil, fmt.Errorf("stats currentlevel.%s for %s missing (levels_layout)", a.name, owner)
			}

			movedPhys := false
			if curLvl != int64(target) {
				lp := jsav.ExpandBlockPath(physEnt, curPhys, fmt.Sprintf("%s.%s.%s", physiqueWrapKey, recKey, a.levelKey))
				curPhys, _, _, err = jsav.EditJSONPath(curPhys, lp, strconv.Itoa(target), false)
				if err != nil {
					return nil, nil, fmt.Errorf("edit %s %s level: %w", charLabel[who], a.label, err)
				}
				physChanged = true
				movedPhys = true
				if curPts != 0 {
					pp := jsav.ExpandBlockPath(physEnt, curPhys, fmt.Sprintf("%s.%s.%s", physiqueWrapKey, recKey, a.pointsKey))
					curPhys, _, _, err = jsav.EditJSONPath(curPhys, pp, "0", false)
					if err != nil {
						return nil, nil, fmt.Errorf("reset %s %s points: %w", charLabel[who], a.label, err)
					}
				}
				if mk, hasMK := meterKey[a.name]; hasMK {
					if mv, okM := asInt64(rec[mk]); okM && mv != 0 {
						mp := jsav.ExpandBlockPath(physEnt, curPhys, fmt.Sprintf("%s.%s.%s", physiqueWrapKey, recKey, mk))
						if nxt, _, _, mErr := jsav.EditJSONPath(curPhys, mp, "0", false); mErr == nil {
							curPhys = nxt
						}
					}
				}
			}

			movedProg := false
			if a.isMuscle {
				curProg, okPr := asInt64(rec[physiqueMuscleProgress])
				if !okPr {
					return nil, nil, fmt.Errorf("%s strength progress $0x98a91935 missing (levels_layout)", charLabel[who])
				}
				// Determine target weight level: 0 at top strength (Save Garage TOP OF THE SCALE),
				// else preserve current valid weight level (0..3) when weight fields exist.
				weightVal := 0
				curWeightLvl, hasWeightLvl := asInt64(rec[physiqueWeightLevel])
				curWeightPts, hasWeightPts := asInt64(rec[physiqueWeightPoints])
				if hasWeightLvl {
					if target < charMaxLevel(who, "muscle") {
						if curWeightLvl >= 0 && curWeightLvl <= MaxWeightLevel {
							weightVal = int(curWeightLvl)
						}
					}
					if curWeightLvl != int64(weightVal) {
						wp := jsav.ExpandBlockPath(physEnt, curPhys, fmt.Sprintf("%s.%s.%s", physiqueWrapKey, recKey, physiqueWeightLevel))
						if nxt, _, _, wErr := jsav.EditJSONPath(curPhys, wp, strconv.Itoa(weightVal), false); wErr == nil {
							curPhys = nxt
							physChanged = true
						}
					}
					if hasWeightPts && curWeightPts != 0 {
						wpp := jsav.ExpandBlockPath(physEnt, curPhys, fmt.Sprintf("%s.%s.%s", physiqueWrapKey, recKey, physiqueWeightPoints))
						if nxt, _, _, wErr := jsav.EditJSONPath(curPhys, wpp, "0", false); wErr == nil {
							curPhys = nxt
							physChanged = true
						}
					}
					st.setInt("currentlevel", "weight", owner, int64(weightVal))
					if ups, okU := st.getInt("numlevelups", "weight", owner); okU {
						if downs, okD := st.getInt("numleveldowns", "weight", owner); okD && ups-downs != int64(weightVal) {
							if ups-downs < int64(weightVal) {
								st.setInt("numlevelups", "weight", owner, int64(weightVal)+downs)
							} else {
								st.setInt("numleveldowns", "weight", owner, ups-int64(weightVal))
							}
						}
					}
				}
				wantProg := int64(4*target + weightVal)
				if curProg != wantProg {
					prPath := jsav.ExpandBlockPath(physEnt, curPhys, fmt.Sprintf("%s.%s.%s", physiqueWrapKey, recKey, physiqueMuscleProgress))
					curPhys, _, _, err = jsav.EditJSONPath(curPhys, prPath, strconv.FormatInt(wantProg, 10), false)
					if err != nil {
						return nil, nil, fmt.Errorf("edit %s strength progress: %w", charLabel[who], err)
					}
					physChanged = true
					movedProg = true
				}
				bodyLookUpdates[who] = [2]int{target, weightVal}
			}

			st.setInt("currentlevel", a.name, owner, int64(target))
			if a.keepCounts {
				ups, okU := st.getInt("numlevelups", a.name, owner)
				downs, okD := st.getInt("numleveldowns", a.name, owner)
				if okU && okD && ups-downs != int64(target) {
					if ups-downs < int64(target) {
						st.setInt("numlevelups", a.name, owner, int64(target)+downs)
					} else {
						st.setInt("numleveldowns", a.name, owner, ups-int64(target))
					}
				}
			}

			if movedPhys || statNow != int64(target) || movedProg {
				suffix := ""
				if experimentalTag {
					suffix = " [experimental]"
				}
				actions = append(actions, fmt.Sprintf("%s %s level: %d -> %d%s", charLabel[who], a.label, curLvl, target, suffix))
			}
		}
	}

	// Sync PlayerCharacter (0x22a87829) muscle (slot 29) and BodyWeight (slot 14) look slots
	// so the visual physique stays in step with ScriptCharacterPhysique (Save Garage v1.54.0).
	var playerBlkOut []byte
	playerChanged := false
	if len(bodyLookUpdates) > 0 {
		if nb, changed, lookActs := syncPlayerBodyLooks(c, bodyLookUpdates); changed {
			playerBlkOut = nb
			playerChanged = true
			actions = append(actions, lookActs...)
		}
	}

	actions = append(actions, extraNotes...)
	if !physChanged && st.changed == 0 && !playerChanged {
		return raw, actions, nil
	}
	repl := make(map[uint32][]byte)
	if physChanged {
		repl[BlockCharPhysique] = curPhys
	}
	if playerChanged {
		repl[BlockPlayer] = playerBlkOut
	}
	if stBlk, changed, err := st.writeBlock(c); err != nil {
		return nil, nil, err
	} else if changed {
		repl[BlockStats] = stBlk
	}
	rebuilt, err := c.ReplaceBlocks(repl)
	if err != nil {
		return nil, nil, err
	}
	return rebuilt, actions, nil
}

// syncPlayerBodyLooks updates PlayerCharacter (0x22a87829) attribute slots 29 (SLOT_MUSCLE) and
// 14 (SLOT_WEIGHT / BodyWeight) to match the character's strength and weight levels (Save Garage v1.54.0).
// Gracefully skips if block 0x22a87829 or the expected 37-element attribute array is absent.
func syncPlayerBodyLooks(c *jsav.Container, updates map[string][2]int) ([]byte, bool, []string) {
	blkBytes, ok := c.BlockBytes(BlockPlayer)
	if !ok {
		return nil, false, nil
	}
	pBody, okDec, err := c.DecodeBlock(BlockPlayer)
	if err != nil || !okDec || pBody == nil {
		return nil, false, nil
	}
	attrSets, okS := pBody["$0xdad204f6"].([]any)
	if !okS {
		return nil, false, nil
	}
	ent, err := c.ResolveBlock(fmt.Sprintf("0x%08x", BlockPlayer))
	if err != nil {
		return nil, false, nil
	}
	luHash, jaHash := joaat.Hash("lucia"), joaat.Hash("jason")
	charLabel := map[string]string{"lucia": "Lucia", "jason": "Jason"}
	cur := blkBytes
	changed := false
	var acts []string

	for idx, rawSet := range attrSets {
		sm, okM := rawSet.(map[string]any)
		if !okM {
			continue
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
		pair, wantIt := updates[who]
		if !wantIt {
			continue
		}
		strLvl, wLvl := pair[0], pair[1]
		mTab := muscleLookTable[who]
		if strLvl < 0 || strLvl >= len(mTab) || wLvl < 0 || wLvl >= len(weightLookTable) {
			continue
		}
		attrsNode := sm["$0x749dbb9e"]
		vals := extractInt64Data(attrsNode)
		if len(vals) <= playerAttrSlotMuscle {
			continue
		}
		wantMuscle := int64(mTab[strLvl])
		wantWeight := int64(weightLookTable[wLvl])
		dirty := make(map[int]string)
		if vals[playerAttrSlotMuscle] != wantMuscle {
			dirty[playerAttrSlotMuscle] = strconv.FormatInt(wantMuscle, 10)
		}
		if vals[playerAttrSlotWeight] != wantWeight {
			dirty[playerAttrSlotWeight] = strconv.FormatInt(wantWeight, 10)
		}
		if len(dirty) == 0 {
			continue
		}
		rel := fmt.Sprintf("$0xdad204f6.%d.$0x749dbb9e", idx)
		if _, isMap := attrsNode.(map[string]any); isMap {
			rel += ".$data"
		}
		ap := jsav.ExpandBlockPath(ent, cur, rel)
		origArr, gErr := jsav.GetJSONPath(cur, ap)
		if gErr != nil {
			continue
		}
		spliced, sErr := spliceJSONArrayTokens(origArr, dirty)
		if sErr != nil {
			continue
		}
		nxt, _, _, eErr := jsav.EditJSONPath(cur, ap, spliced, false)
		if eErr != nil {
			continue
		}
		cur = nxt
		changed = true
		acts = append(acts, fmt.Sprintf("%s body look synced in 0x22a87829 (slot 29 muscle=%d, slot 14 weight=%d)", charLabel[who], wantMuscle, wantWeight))
	}
	return cur, changed, acts
}

// CheckJasonStrength inspects whether Jason's stored strength exceeds 3 in either
// ScriptCharacterPhysique (0x46f14889), strength progress ($0x98a91935 // 4 > 3),
// or Stats (currentlevel.muscle for charjason > 3).
func CheckJasonStrength(c *jsav.Container) (stuck bool, detail string) {
	physBody, okDec, err := c.DecodeBlock(BlockCharPhysique)
	if err != nil || !okDec || physBody == nil {
		return false, ""
	}
	wrap, okW := physBody[physiqueWrapKey].(map[string]any)
	if !okW {
		return false, ""
	}
	rec, okR := wrap[physiqueJasonKey].(map[string]any)
	if !okR {
		return false, ""
	}
	physLvl, okL := asInt64(rec[physiqueMuscleLevel])
	prog, okP := asInt64(rec[physiqueMuscleProgress])
	var statLvl int64
	if st, err := newStatsEditor(c); err == nil {
		statLvl, _ = st.getInt("currentlevel", "muscle", "charjason")
	}
	progLvl := prog / 4
	if (okL && physLvl > JasonMaxStrength) || statLvl > JasonMaxStrength || (okP && progLvl > JasonMaxStrength) {
		return true, fmt.Sprintf("Jason strength exceeds safe stored cap 3 (physique=%d, stats=%d, progress=%d) — level 4 gets stuck at the gym on PS5; run `doctor --repair jason-strength`", physLvl, statLvl, prog)
	}
	return false, ""
}

// RepairJasonStrength resets Jason's strength back to the consistent level-3 state
// (level=3 in both 0x46f14889 and stats, points=0 if level moved, progress=12)
// matching Save Garage 1.49.0 engine/levels.py:repair().
func RepairJasonStrength(raw []byte) ([]byte, []string, error) {
	c, err := jsav.Parse(raw)
	if err != nil {
		return nil, nil, err
	}
	stuck, _ := CheckJasonStrength(c)
	if !stuck {
		return raw, nil, nil
	}
	want := map[string]map[string]int{
		"jason": {"muscle": JasonMaxStrength},
	}
	return applyCharacterLevelsMap(raw, want, nil, false)
}
