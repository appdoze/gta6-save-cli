package gta6

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"gta6-save-cli/internal/joaat"
	"gta6-save-cli/internal/jsav"
)

// Save Garage 1.49.0 verified 32 activity menu unlocks (engine/activities2.py:376-389):
// 4 arcade games + 5 racing series + 9 race challenges + 14 drone racing venue payments.
var AllActivityUnlockNames = []string{
	// 4 Arcade games
	"unlock_arcade_bang_for_your_buck_unlocked",
	"unlock_arcade_survivor_unlocked",
	"unlock_arcade_tenebrae_unlocked",
	"unlock_arcade_time_jackers_rewind_unlocked",
	// 5 Racing series
	"unlock_racing_boone_speedway",
	"unlock_racing_gellhorn_raceyway",
	"unlock_racing_illegal_offroad_racing",
	"unlock_racing_illegal_street_racing",
	"unlock_racing_thrillbilly",
	// 9 Race challenges
	"unlock_race_challenge_gir_drag_strip",
	"unlock_race_challenge_gir_time_trial",
	"unlock_race_challenge_kalaga_cycling_trial",
	"unlock_race_challenge_tmc_air_time",
	"unlock_race_challenge_tmc_drag_strip",
	"unlock_race_challenge_tmc_hillclimb_trial",
	"unlock_race_challenge_tmc_mx_time_trials",
	"unlock_race_challenge_tmc_oval_trials",
	"unlock_race_challenge_tmc_swamp_run",
	// 14 Top Fun Drone venue payments
	"unlock_story000_drone_racing_payment_ambrosia_paid",
	"unlock_story000_drone_racing_payment_balsero_paid",
	"unlock_story000_drone_racing_payment_buckskin_swamp_paid",
	"unlock_story000_drone_racing_payment_capri_paid",
	"unlock_story000_drone_racing_payment_dalton_island_paid",
	"unlock_story000_drone_racing_payment_downtown_paid",
	"unlock_story000_drone_racing_payment_draper_island_paid",
	"unlock_story000_drone_racing_payment_hamlet_paid",
	"unlock_story000_drone_racing_payment_millport_paid",
	"unlock_story000_drone_racing_payment_moreau_paid",
	"unlock_story000_drone_racing_payment_port_gellhorn_paid",
	"unlock_story000_drone_racing_payment_vice_beach_paid",
	"unlock_story000_drone_racing_payment_waning_sands_paid",
	"unlock_story000_drone_racing_payment_watson_bay_paid",
}

// UnlockAllActivityMenus sets bit 2 (state |= 2) on all 32 verified activity menu unlock entries
// in blocks 0x6df5d2cf / 0x7f587594 (Save Garage 1.49.0 engine/activities2.py:218-252).
func UnlockAllActivityMenus(raw []byte) ([]byte, []string, error) {
	hashes := make([]uint32, len(AllActivityUnlockNames))
	for i, name := range AllActivityUnlockNames {
		hashes[i] = joaat.Hash(name)
	}
	return SetUnlockListStateMask(raw, hashes, 2, false, "all 32 activity menu unlocks (4 arcade + 5 racing + 9 race challenges + 14 drone fees)")
}

// Save Garage 1.49.0 Discovery collectible map categories (engine/discovery.py:82-153).
const (
	KeyDiscDiscovered = "$0x78807d00" // joaat("Discovered")
	KeyDiscRecords    = "$0x713b0597" // partial bitset records array
	KeyDiscRecName    = "$0xacec22be" // joaat("Name")

	DiscCatAhol          uint32 = 0x570bff9c // streetartahol (112 bits, confirmed)
	DiscCatHoopsViceDale uint32 = 0x7cb6fc16 // basketball_vicedalecounty (49 bits, confirmed)
	DiscCatHoopsMariana  uint32 = 0x3b81b871 // basketball_marianacounty (18 bits, confirmed)
	DiscCatHoopsKelly    uint32 = 0x007b0d05 // basketball_kellycounty (14 bits, UNCONFIRMED — record-only)
	DiscCatHoopsLeonard  uint32 = 0xd6327067 // basketball_leonardcounty (14 bits, UNCONFIRMED — record-only)
	DiscCatHoopsLummox   uint32 = 0x08957af2 // basketball_lummoxcounty (5 bits, UNCONFIRMED — record-only)
)

var (
	allHoopDiscoveryCats = []uint32{
		DiscCatHoopsViceDale,
		DiscCatHoopsMariana,
		DiscCatHoopsKelly,
		DiscCatHoopsLeonard,
		DiscCatHoopsLummox,
	}
	unconfirmedDiscoveryCats = map[uint32]bool{
		DiscCatHoopsKelly:   true,
		DiscCatHoopsLeonard: true,
		DiscCatHoopsLummox:  true,
	}
	collectibleDiscoveryLabels = map[uint32]string{
		DiscCatAhol:          "streetartahol (Ahol street art)",
		DiscCatHoopsViceDale: "basketball_vicedalecounty",
		DiscCatHoopsMariana:  "basketball_marianacounty",
		DiscCatHoopsKelly:    "basketball_kellycounty",
		DiscCatHoopsLeonard:  "basketball_leonardcounty",
		DiscCatHoopsLummox:   "basketball_lummoxcounty",
	}
)

// completeDiscoveryCategoriesInBlock completes the requested collectible categories inside Discovery
// block 0x940e954d using Save Garage's 'move' mode (engine/discovery.py:295-346): removes any partial
// record from $0x713b0597 and appends {"$data":"0x%08x"} to Discovered ($0x78807d00).
// Unconfirmed categories (Kelly/Leonard/Lummox) are ONLY completed if the game has already created
// their partial record in $0x713b0597 (matching discovery.writable_collectible).
func completeDiscoveryCategoriesInBlock(c *jsav.Container, discOverride []byte, cats []uint32) ([]byte, bool, []string, error) {
	discBytes := discOverride
	if discBytes == nil {
		var ok bool
		discBytes, ok = c.BlockBytes(BlockDiscovery)
		if !ok {
			return nil, false, nil, nil
		}
	}
	ent, err := c.ResolveBlock(fmt.Sprintf("0x%08x", BlockDiscovery))
	if err != nil {
		return nil, false, nil, fmt.Errorf("resolve Discovery block 0x940e954d: %w", err)
	}
	discPath := jsav.ExpandBlockPath(ent, discBytes, KeyDiscDiscovered)
	recPath := jsav.ExpandBlockPath(ent, discBytes, KeyDiscRecords)

	discRaw, err := jsav.GetJSONPath(discBytes, discPath)
	if err != nil {
		return nil, false, nil, fmt.Errorf("read Discovery Discovered (%s): %w", KeyDiscDiscovered, err)
	}
	recRaw, err := jsav.GetJSONPath(discBytes, recPath)
	if err != nil {
		return nil, false, nil, fmt.Errorf("read Discovery records (%s): %w", KeyDiscRecords, err)
	}

	var discArr []map[string]any
	if err := json.Unmarshal([]byte(discRaw), &discArr); err != nil {
		return nil, false, nil, fmt.Errorf("parse Discovery Discovered: %w", err)
	}
	var recArr []map[string]any
	if err := json.Unmarshal([]byte(recRaw), &recArr); err != nil {
		return nil, false, nil, fmt.Errorf("parse Discovery records: %w", err)
	}

	done := make(map[uint32]bool, len(discArr))
	for _, el := range discArr {
		if ds, ok := el["$data"].(string); ok {
			if h, err := joaat.ParseHash(ds); err == nil {
				done[h] = true
			}
		}
	}
	recIdxByHash := make(map[uint32]int, len(recArr))
	for i, el := range recArr {
		if nm, ok := el[KeyDiscRecName].(map[string]any); ok {
			if ds, ok := nm["$data"].(string); ok {
				if h, err := joaat.ParseHash(ds); err == nil {
					recIdxByHash[h] = i
				}
			}
		}
	}

	var toMove []uint32
	var toAdd []uint32
	seen := make(map[uint32]bool, len(cats))
	for _, hh := range cats {
		if seen[hh] || done[hh] {
			continue
		}
		seen[hh] = true
		if _, hasRec := recIdxByHash[hh]; hasRec {
			toMove = append(toMove, hh)
		} else if !unconfirmedDiscoveryCats[hh] {
			toAdd = append(toAdd, hh)
		}
	}
	if len(toMove) == 0 && len(toAdd) == 0 {
		return discBytes, false, nil, nil
	}

	next := discBytes
	// 1. Remove moved records from $0x713b0597 preserving verbatim JSON of every remaining element
	if len(toMove) > 0 {
		dropIdx := make(map[int]bool, len(toMove))
		for _, hh := range toMove {
			dropIdx[recIdxByHash[hh]] = true
		}
		elems, err := splitTopLevelJSONArrayElements(recRaw)
		if err != nil || len(elems) != len(recArr) {
			return nil, false, nil, fmt.Errorf("split Discovery records array: %w", err)
		}
		kept := make([]string, 0, len(elems)-len(dropIdx))
		for i, el := range elems {
			if !dropIdx[i] {
				kept = append(kept, el)
			}
		}
		newRecs := "[" + strings.Join(kept, ",") + "]"
		next, _, _, err = jsav.EditJSONPath(next, recPath, newRecs, false)
		if err != nil {
			return nil, false, nil, fmt.Errorf("update Discovery records: %w", err)
		}
	}

	// 2. Append completed category hashes to Discovered ($0x78807d00)
	allAppend := append(append([]uint32{}, toMove...), toAdd...)
	curDiscRaw, err := jsav.GetJSONPath(next, discPath)
	if err != nil {
		return nil, false, nil, fmt.Errorf("re-read Discovery Discovered: %w", err)
	}
	trimmed := strings.TrimSpace(curDiscRaw)
	if len(trimmed) < 2 || trimmed[len(trimmed)-1] != ']' {
		return nil, false, nil, fmt.Errorf("malformed Discovery Discovered array")
	}
	toks := make([]string, len(allAppend))
	names := make([]string, len(allAppend))
	for i, hh := range allAppend {
		toks[i] = fmt.Sprintf(`{"$data":"0x%08x"}`, hh)
		if lbl := collectibleDiscoveryLabels[hh]; lbl != "" {
			names[i] = lbl
		} else {
			names[i] = fmt.Sprintf("0x%08x", hh)
		}
	}
	sep := ","
	if strings.TrimSpace(trimmed[1:len(trimmed)-1]) == "" {
		sep = ""
	}
	joined := trimmed[:len(trimmed)-1] + sep + strings.Join(toks, ",") + "]"
	next, _, _, err = jsav.EditJSONPath(next, discPath, joined, false)
	if err != nil {
		return nil, false, nil, fmt.Errorf("append Discovery Discovered: %w", err)
	}
	return next, true, []string{fmt.Sprintf("Discovery map categories completed (%d moved, %d added): %s", len(toMove), len(toAdd), strings.Join(names, ", "))}, nil
}

// splitTopLevelJSONArrayElements splits a JSON array string `[e0,e1,...]` into exact verbatim
// raw element strings, respecting nested braces/brackets and JSON strings.
func splitTopLevelJSONArrayElements(arrJSON string) ([]string, error) {
	s := strings.TrimSpace(arrJSON)
	if len(s) < 2 || s[0] != '[' || s[len(s)-1] != ']' {
		return nil, fmt.Errorf("expected JSON array")
	}
	inner := strings.TrimSpace(s[1 : len(s)-1])
	if inner == "" {
		return nil, nil
	}
	var out []string
	depth := 0
	inStr := false
	esc := false
	start := 0
	for i := 0; i < len(inner); i++ {
		ch := inner[i]
		if inStr {
			if esc {
				esc = false
			} else if ch == '\\' {
				esc = true
			} else if ch == '"' {
				inStr = false
			}
			continue
		}
		switch ch {
		case '"':
			inStr = true
		case '{', '[':
			depth++
		case '}', ']':
			depth--
		case ',':
			if depth == 0 {
				out = append(out, strings.TrimSpace(inner[start:i]))
				start = i + 1
			}
		}
	}
	out = append(out, strings.TrimSpace(inner[start:]))
	return out, nil
}

// CompleteCollectibleDiscovery completes Hoop & Ahol map discovery categories in block 0x940e954d
// (Save Garage 1.49.0 engine/discovery.py:complete_collectible).
func CompleteCollectibleDiscovery(raw []byte) ([]byte, []string, error) {
	c, err := jsav.Parse(raw)
	if err != nil {
		return nil, nil, err
	}
	cats := append(append([]uint32{}, allHoopDiscoveryCats...), DiscCatAhol)
	nextDisc, changed, acts, err := completeDiscoveryCategoriesInBlock(c, nil, cats)
	if err != nil {
		return nil, nil, err
	}
	if !changed {
		return raw, []string{"Discovery map categories: all eligible Hoop & Ahol categories already complete"}, nil
	}
	rebuilt, err := c.ReplaceBlocks(map[uint32][]byte{BlockDiscovery: nextDisc})
	if err != nil {
		return nil, nil, err
	}
	return rebuilt, acts, nil
}

// joaatFromState continues a JOAAT-32 hash from an unfinalized internal state
// (Save Garage engine/collectibles2.py:158-179, used for numbered collectible families).
func joaatFromState(state uint32, suffix string) uint32 {
	h := state
	for i := 0; i < len(suffix); i++ {
		h += uint32(suffix[i])
		h += h << 10
		h ^= h >> 6
	}
	h += h << 3
	h ^= h >> 11
	h += h << 15
	return h
}

// applyRealExtras marks Save Garage 1.49.0 experimental collectible extras in 0xe4fcc5fa:
//   - 112 Ahol Street Art (streetartaholtrashloc001..112) in UniqueCollectibles -> (saveTime, 5)
//   - completes streetartahol (0x570bff9c) map category in Discovery 0x940e954d
//   - 99 Gold Doubloons (golddoubloonlocation001..099) in InfiniteCollectibles -> (saveTime, 5, 1, 0)
//   - 303 Meteorites (family state 0xd693c97f + "%03d" 001..303; keeping 2nd duplicate of 0xbb37d528 empty)
//     in InfiniteCollectibles -> (saveTime, 5, 1, 0)
//   - Bumps numcollected.collectibles by newly marked doubloons + meteorites (never invents 0x09544ec5 or pocket stacks).
func applyRealExtras(c *jsav.Container, st *statsEditor, colOverride, discOverride []byte) (colOut []byte, colChanged bool, discOut []byte, discChanged bool, actions []string, err error) {
	colBytes := colOverride
	if colBytes == nil {
		var ok bool
		colBytes, ok = c.BlockBytes(BlockCollectibles)
		if !ok {
			return nil, false, nil, false, nil, fmt.Errorf("collectibles block 0xe4fcc5fa missing")
		}
	}
	ent, err := c.ResolveBlock(fmt.Sprintf("0x%08x", BlockCollectibles))
	if err != nil {
		return nil, false, nil, false, nil, fmt.Errorf("resolve collectibles block 0xe4fcc5fa: %w", err)
	}
	readTab := func(tabKey string) (map[string]any, error) {
		rawTab, err := jsav.GetJSONPath(colBytes, jsav.ExpandBlockPath(ent, colBytes, tabKey))
		if err != nil {
			return nil, err
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(rawTab), &m); err != nil {
			return nil, err
		}
		return m, nil
	}
	uTab, err := readTab(KeyCollUnique)
	if err != nil {
		return nil, false, nil, false, nil, fmt.Errorf("read UniqueCollectibles: %w", err)
	}
	iTab, err := readTab(KeyCollInfinite)
	if err != nil {
		return nil, false, nil, false, nil, fmt.Errorf("read InfiniteCollectibles: %w", err)
	}

	uKeys := extractUint32Data(uTab[KeyCollKeys])
	uTime := extractInt64Data(uTab[KeyCollTime])
	uFlags := extractInt64Data(uTab[KeyCollFlags])
	if len(uKeys) == 0 || len(uKeys) != len(uTime) || len(uKeys) != len(uFlags) {
		return nil, false, nil, false, nil, fmt.Errorf("malformed UniqueCollectibles table")
	}
	iKeys := extractUint32Data(iTab[KeyCollKeys])
	iTime := extractInt64Data(iTab[KeyCollTime])
	iFlags := extractInt64Data(iTab[KeyCollFlags])
	iCount := extractInt64Data(iTab[KeyCollCount])
	iTurned := extractInt64Data(iTab[KeyCollTurnedIn])
	if len(iKeys) == 0 || len(iKeys) != len(iTime) || len(iKeys) != len(iFlags) || len(iKeys) != len(iCount) || len(iKeys) != len(iTurned) {
		return nil, false, nil, false, nil, fmt.Errorf("malformed InfiniteCollectibles table")
	}

	uPos := make(map[uint32]int, len(uKeys))
	for i, k := range uKeys {
		if _, exists := uPos[k]; !exists {
			uPos[k] = i
		}
	}
	// First listing wins — automatically keeps the 2nd listing of meteorite #269 (0xbb37d528) empty!
	iPos := make(map[uint32]int, len(iKeys))
	for i, k := range iKeys {
		if _, exists := iPos[k]; !exists {
			iPos[k] = i
		}
	}

	nowSec := readSaveTimestampSec(c)
	nowTok := strconv.FormatInt(nowSec, 10)
	uDirtyTime := make(map[int]string)
	uDirtyFlags := make(map[int]string)
	iDirtyTime := make(map[int]string)
	iDirtyFlags := make(map[int]string)
	iDirtyCount := make(map[int]string)

	var markedAhol, markedDoubloons, markedMeteorites int64
	aholFound := 0
	for n := 1; n <= 112; n++ {
		h := joaat.Hash(fmt.Sprintf("streetartaholtrashloc%03d", n))
		idx, ok := uPos[h]
		if !ok {
			continue
		}
		if uFlags[idx] == 5 || uFlags[idx] == 7 {
			aholFound++
			continue
		}
		if uTime[idx] != 0 || uFlags[idx] != 0 {
			continue
		}
		uDirtyTime[idx] = nowTok
		uDirtyFlags[idx] = "5"
		markedAhol++
		aholFound++
	}
	for n := 1; n <= 99; n++ {
		h := joaat.Hash(fmt.Sprintf("golddoubloonlocation%03d", n))
		idx, ok := iPos[h]
		if !ok {
			continue
		}
		if iFlags[idx] == 5 || iFlags[idx] == 7 {
			continue
		}
		if iTime[idx] != 0 || iFlags[idx] != 0 || iCount[idx] != 0 || iTurned[idx] != 0 {
			continue
		}
		iDirtyTime[idx] = nowTok
		iDirtyFlags[idx] = "5"
		iDirtyCount[idx] = "1"
		markedDoubloons++
	}
	for n := 1; n <= 303; n++ {
		h := joaatFromState(0xd693c97f, fmt.Sprintf("%03d", n))
		idx, ok := iPos[h]
		if !ok {
			continue
		}
		if iFlags[idx] == 5 || iFlags[idx] == 7 {
			continue
		}
		if iTime[idx] != 0 || iFlags[idx] != 0 || iCount[idx] != 0 || iTurned[idx] != 0 {
			continue
		}
		iDirtyTime[idx] = nowTok
		iDirtyFlags[idx] = "5"
		iDirtyCount[idx] = "1"
		markedMeteorites++
	}

	if pickDelta := markedDoubloons + markedMeteorites; pickDelta > 0 {
		st.addInt("numcollected", "collectibles", nil, pickDelta)
	}

	nextCol := colBytes
	if len(uDirtyFlags) > 0 || len(iDirtyFlags) > 0 {
		spliceCol := func(tabKey string, tabMap map[string]any, colKey string, dirty map[int]string) error {
			if len(dirty) == 0 {
				return nil
			}
			rel := tabKey + "." + colKey
			if _, isMap := tabMap[colKey].(map[string]any); isMap {
				rel += ".$data"
			}
			fullPath := jsav.ExpandBlockPath(ent, nextCol, rel)
			origArr, err := jsav.GetJSONPath(nextCol, fullPath)
			if err != nil {
				return fmt.Errorf("read %s: %w", rel, err)
			}
			spliced, err := spliceJSONArrayTokens(origArr, dirty)
			if err != nil {
				return fmt.Errorf("splice %s: %w", rel, err)
			}
			nextCol, _, _, err = jsav.EditJSONPath(nextCol, fullPath, spliced, false)
			return err
		}
		for _, job := range []struct {
			tabKey string
			tabMap map[string]any
			colKey string
			dirty  map[int]string
		}{
			{KeyCollUnique, uTab, KeyCollTime, uDirtyTime},
			{KeyCollUnique, uTab, KeyCollFlags, uDirtyFlags},
			{KeyCollInfinite, iTab, KeyCollTime, iDirtyTime},
			{KeyCollInfinite, iTab, KeyCollFlags, iDirtyFlags},
			{KeyCollInfinite, iTab, KeyCollCount, iDirtyCount},
		} {
			if err := spliceCol(job.tabKey, job.tabMap, job.colKey, job.dirty); err != nil {
				return nil, false, nil, false, nil, err
			}
		}
		colChanged = true
		colOut = nextCol
	}

	actions = append(actions, fmt.Sprintf("real extras [EXPERIMENTAL]: +%d Ahol street art, +%d gold doubloons, +%d meteorites in 0xe4fcc5fa", markedAhol, markedDoubloons, markedMeteorites))

	if aholFound == 112 {
		dOut, dChg, dActs, dErr := completeDiscoveryCategoriesInBlock(c, discOverride, []uint32{DiscCatAhol})
		if dErr != nil {
			return nil, false, nil, false, nil, dErr
		}
		if dChg {
			discOut = dOut
			discChanged = true
			actions = append(actions, dActs...)
		}
	}
	return colOut, colChanged, discOut, discChanged, actions, nil
}

// CompleteHouseRepairs completes Jason's 5 house repair tasks and all 6 companion script blocks
// exactly as the game writes them (Vice Editor v0.68 house_repairs.py; [EXPERIMENTAL — not PS5-tested
// in Save Garage]). Refuses partial repair states or missing blocks so nothing is half-written.
func CompleteHouseRepairs(raw []byte) ([]byte, []string, error) {
	const (
		bTasks   uint32 = 0xbb410330 // house repair tasks ($0x17c865dc)
		bSEI     uint32 = 0xd7bab5ff // ScriptEntityInteraction
		bAmb     uint32 = 0xa59a2a6d // ScriptAmbientInteraction
		bComp    uint32 = 0x5299e475 // ScriptGameCompletion
		bNews    uint32 = 0x94038a79 // ScriptNewsApp
		bGlobals uint32 = 0xc5c89169 // ScriptContentPersistent globals
		bTimer   uint32 = 0x46f14889 // game clock timer

		unblockID  uint32 = 0xbc48fc28
		paintWall  uint32 = 0x3c7fa243
		taskRecord uint32 = 0x449725be
		newsArtID  uint32 = 0x00f84f36
		globalID   uint32 = 0x1067fb72
	)
	expectedTasks := []uint32{0x1b57da67, 0x61b2e512, 0x916b2443, 0xe763b972, 0xf2d17858}
	doneInteractions := []uint32{0x812bb28b, 0x9587ded7, 0xa801dac4, 0xbc48fc28, 0x38cb73b3, 0x4bf09d9e}

	c, err := jsav.Parse(raw)
	if err != nil {
		return nil, nil, err
	}
	for _, bh := range []uint32{bTasks, bSEI, bAmb, bComp, bNews, bGlobals, bTimer} {
		if _, ok := c.BlockBytes(bh); !ok {
			return nil, nil, fmt.Errorf("house repairs require block 0x%08x (missing from this save)", bh)
		}
	}

	readInner := func(bh uint32) (map[string]any, error) {
		body, ok, err := c.DecodeBlock(bh)
		if err != nil || !ok || body == nil {
			return nil, fmt.Errorf("block 0x%08x unreadable", bh)
		}
		inner, ok := body["$0x45a134ec"].(map[string]any)
		if !ok {
			return nil, fmt.Errorf("block 0x%08x missing $0x45a134ec", bh)
		}
		return inner, nil
	}
	extractHashList := func(rawArr any, key string) ([]uint32, error) {
		arr, ok := rawArr.([]any)
		if !ok {
			return nil, fmt.Errorf("expected array")
		}
		out := make([]uint32, 0, len(arr))
		for _, el := range arr {
			m, ok := el.(map[string]any)
			if !ok {
				return nil, fmt.Errorf("malformed element")
			}
			hm, ok := m[key].(map[string]any)
			if !ok {
				return nil, fmt.Errorf("missing %s", key)
			}
			ds, _ := hm["$data"].(string)
			h, err := joaat.ParseHash(ds)
			if err != nil {
				return nil, err
			}
			out = append(out, h)
		}
		return out, nil
	}

	// 1. Validate 0xBB410330 tasks
	tasksInner, err := readInner(bTasks)
	if err != nil {
		return nil, nil, err
	}
	taskRows, ok := tasksInner["$0x17c865dc"].([]any)
	if !ok {
		return nil, nil, fmt.Errorf("house repair task list $0x17c865dc missing")
	}
	gotTaskIDs, err := extractHashList(taskRows, "$0x4fadc447")
	if err != nil || len(gotTaskIDs) != len(expectedTasks) {
		return nil, nil, fmt.Errorf("unexpected house repair task list in 0xbb410330")
	}
	sortedGot := append([]uint32{}, gotTaskIDs...)
	sort.Slice(sortedGot, func(i, j int) bool { return sortedGot[i] < sortedGot[j] })
	for i := range expectedTasks {
		if sortedGot[i] != expectedTasks[i] {
			return nil, nil, fmt.Errorf("unexpected house repair task IDs in 0xbb410330")
		}
	}
	todoCount := 0
	for _, rawRow := range taskRows {
		rm := rawRow.(map[string]any)
		if done, _ := rm["$0x6b5e08c1"].(bool); !done {
			todoCount++
		}
	}
	if todoCount == 0 {
		return raw, []string{"house repairs (0xbb410330): all 5 repair tasks already completed"}, nil
	}
	if todoCount != len(taskRows) {
		return nil, nil, fmt.Errorf("some house repairs are done and some are not (%d/%d pending); game never saves partial state — refusing", todoCount, len(taskRows))
	}

	// Validate timer from 0x46F14889 before editing anything
	timerInner, err := readInner(bTimer)
	if err != nil {
		return nil, nil, err
	}
	tWrap, _ := timerInner["$0x6e3c5198"].(map[string]any)
	timerVal, okTimer := asInt64(tWrap["$0x119dc4e7"])
	if !okTimer {
		return nil, nil, fmt.Errorf("unexpected game clock timer in 0x46f14889")
	}

	repl := make(map[uint32][]byte)
	editBlock := func(bh uint32, relPath, valJSON string) error {
		cur, ok := repl[bh]
		if !ok {
			cur, _ = c.BlockBytes(bh)
		}
		ent, err := c.ResolveBlock(fmt.Sprintf("0x%08x", bh))
		if err != nil {
			return err
		}
		fullPath := jsav.ExpandBlockPath(ent, cur, relPath)
		next, _, _, err := jsav.EditJSONPath(cur, fullPath, valJSON, false)
		if err != nil {
			return fmt.Errorf("edit 0x%08x %s: %w", bh, relPath, err)
		}
		repl[bh] = next
		return nil
	}

	// 1. 0xBB410330: set all 5 tasks Completed = true
	for i := range taskRows {
		if err := editBlock(bTasks, fmt.Sprintf("$0x45a134ec.$0x17c865dc.%d.$0x6b5e08c1", i), "true"); err != nil {
			return nil, nil, err
		}
	}

	// 2. 0xD7BAB5FF: add 6 DONE_INTERACTIONS to $0x047f70c2 & remove UNBLOCK from $0x8bd0696d
	seiInner, err := readInner(bSEI)
	if err != nil {
		return nil, nil, err
	}
	doneIDs, err := extractHashList(seiInner["$0x047f70c2"], "$0xe30a73b2")
	if err != nil {
		return nil, nil, fmt.Errorf("0xd7bab5ff $0x047f70c2: %w", err)
	}
	seiEnt, _ := c.ResolveBlock(fmt.Sprintf("0x%08x", bSEI))
	seiOrig, _ := c.BlockBytes(bSEI)
	doneRaw, err := jsav.GetJSONPath(seiOrig, jsav.ExpandBlockPath(seiEnt, seiOrig, "$0x45a134ec.$0x047f70c2"))
	if err != nil {
		return nil, nil, err
	}
	var doneElems []string
	if !(len(doneIDs) == 1 && doneIDs[0] == 0) {
		doneElems, err = splitTopLevelJSONArrayElements(doneRaw)
		if err != nil {
			return nil, nil, err
		}
	}
	haveDone := make(map[uint32]bool, len(doneIDs))
	for _, h := range doneIDs {
		if h != 0 {
			haveDone[h] = true
		}
	}
	for _, h := range doneInteractions {
		if !haveDone[h] {
			doneElems = append(doneElems, fmt.Sprintf(`{"$0xe30a73b2":{"$data":"0x%08x"}}`, h))
		}
	}
	if err := editBlock(bSEI, "$0x45a134ec.$0x047f70c2", "["+strings.Join(doneElems, ",")+"]"); err != nil {
		return nil, nil, err
	}

	blkIDs, err := extractHashList(seiInner["$0x8bd0696d"], "$0xe30a73b2")
	if err != nil {
		return nil, nil, fmt.Errorf("0xd7bab5ff $0x8bd0696d: %w", err)
	}
	blkRaw, err := jsav.GetJSONPath(repl[bSEI], jsav.ExpandBlockPath(seiEnt, repl[bSEI], "$0x45a134ec.$0x8bd0696d"))
	if err != nil {
		return nil, nil, err
	}
	blkElems, err := splitTopLevelJSONArrayElements(blkRaw)
	if err != nil || len(blkElems) != len(blkIDs) {
		return nil, nil, fmt.Errorf("split 0xd7bab5ff $0x8bd0696d failed")
	}
	var keptBlk []string
	for i, h := range blkIDs {
		if h != unblockID {
			keptBlk = append(keptBlk, blkElems[i])
		}
	}
	if len(keptBlk) == 0 {
		return nil, nil, fmt.Errorf("blocked-interaction list in 0xd7bab5ff would become empty (never seen in game saves) — refusing")
	}
	if len(keptBlk) != len(blkElems) {
		if err := editBlock(bSEI, "$0x45a134ec.$0x8bd0696d", "["+strings.Join(keptBlk, ",")+"]"); err != nil {
			return nil, nil, err
		}
	}

	// 3. 0xA59A2A6D: append PAINT_WALL (0x3c7fa243) to $0x5e202b2a
	ambInner, err := readInner(bAmb)
	if err != nil {
		return nil, nil, err
	}
	ambIDs, err := extractHashList(ambInner["$0x5e202b2a"], "$0xe30a73b2")
	if err != nil {
		return nil, nil, fmt.Errorf("0xa59a2a6d $0x5e202b2a: %w", err)
	}
	hasPaint := false
	for _, h := range ambIDs {
		if h == paintWall {
			hasPaint = true
			break
		}
	}
	if !hasPaint {
		ambEnt, _ := c.ResolveBlock(fmt.Sprintf("0x%08x", bAmb))
		ambOrig, _ := c.BlockBytes(bAmb)
		ambRaw, err := jsav.GetJSONPath(ambOrig, jsav.ExpandBlockPath(ambEnt, ambOrig, "$0x45a134ec.$0x5e202b2a"))
		if err != nil {
			return nil, nil, err
		}
		var ambElems []string
		if !(len(ambIDs) == 1 && ambIDs[0] == 0) {
			ambElems, err = splitTopLevelJSONArrayElements(ambRaw)
			if err != nil {
				return nil, nil, err
			}
		}
		ambElems = append(ambElems, fmt.Sprintf(`{"$0xe30a73b2":{"$data":"0x%08x"}}`, paintWall))
		if err := editBlock(bAmb, "$0x45a134ec.$0x5e202b2a", "["+strings.Join(ambElems, ",")+"]"); err != nil {
			return nil, nil, err
		}
	}

	// 4. 0x5299E475: insert TASK_RECORD (0x449725be, state 2) in signed int32 sorted order in $0x7ed0c5af
	compInner, err := readInner(bComp)
	if err != nil {
		return nil, nil, err
	}
	compIDs, err := extractHashList(compInner["$0x7ed0c5af"], "$0xea0ddfb4")
	if err != nil {
		return nil, nil, fmt.Errorf("0x5299e475 $0x7ed0c5af: %w", err)
	}
	hasComp := false
	for _, h := range compIDs {
		if h == taskRecord {
			hasComp = true
			break
		}
	}
	if !hasComp {
		compEnt, _ := c.ResolveBlock(fmt.Sprintf("0x%08x", bComp))
		compOrig, _ := c.BlockBytes(bComp)
		compRaw, err := jsav.GetJSONPath(compOrig, jsav.ExpandBlockPath(compEnt, compOrig, "$0x45a134ec.$0x7ed0c5af"))
		if err != nil {
			return nil, nil, err
		}
		compElems, err := splitTopLevelJSONArrayElements(compRaw)
		if err != nil || len(compElems) != len(compIDs) {
			return nil, nil, fmt.Errorf("split 0x5299e475 $0x7ed0c5af failed")
		}
		insertAt := 0
		targetS32 := int32(taskRecord)
		for _, h := range compIDs {
			if int32(h) < targetS32 {
				insertAt++
			}
		}
		newEntry := fmt.Sprintf(`{"$0xea0ddfb4":{"$data":"0x%08x"},"$0x56a4ee91":2}`, taskRecord)
		outElems := make([]string, 0, len(compElems)+1)
		outElems = append(outElems, compElems[:insertAt]...)
		outElems = append(outElems, newEntry)
		outElems = append(outElems, compElems[insertAt:]...)
		if err := editBlock(bComp, "$0x45a134ec.$0x7ed0c5af", "["+strings.Join(outElems, ",")+"]"); err != nil {
			return nil, nil, err
		}
	}

	// 5. 0x94038A79: append news article 0x00f84f36 (state 0) to $0xfd98f03c
	newsInner, err := readInner(bNews)
	if err != nil {
		return nil, nil, err
	}
	newsIDs, err := extractHashList(newsInner["$0xfd98f03c"], "$0x4e58752b")
	if err != nil {
		return nil, nil, fmt.Errorf("0x94038a79 $0xfd98f03c: %w", err)
	}
	hasNews := false
	for _, h := range newsIDs {
		if h == newsArtID {
			hasNews = true
			break
		}
	}
	if !hasNews {
		newsEnt, _ := c.ResolveBlock(fmt.Sprintf("0x%08x", bNews))
		newsOrig, _ := c.BlockBytes(bNews)
		newsRaw, err := jsav.GetJSONPath(newsOrig, jsav.ExpandBlockPath(newsEnt, newsOrig, "$0x45a134ec.$0xfd98f03c"))
		if err != nil {
			return nil, nil, err
		}
		newsElems, err := splitTopLevelJSONArrayElements(newsRaw)
		if err != nil {
			return nil, nil, err
		}
		newsElems = append(newsElems, fmt.Sprintf(`{"$0x4e58752b":{"$data":"0x%08x"},"$0x6fe7bcc4":0}`, newsArtID))
		if err := editBlock(bNews, "$0x45a134ec.$0xfd98f03c", "["+strings.Join(newsElems, ",")+"]"); err != nil {
			return nil, nil, err
		}
	}

	// 6. 0xC5C89169: append {0x1067fb72, timer} to $0x0924889d
	globInner, err := readInner(bGlobals)
	if err != nil {
		return nil, nil, err
	}
	globIDs, err := extractHashList(globInner["$0x0924889d"], "$0x6098a50e")
	if err != nil {
		return nil, nil, fmt.Errorf("0xc5c89169 $0x0924889d: %w", err)
	}
	hasGlob := false
	for _, h := range globIDs {
		if h == globalID {
			hasGlob = true
			break
		}
	}
	if !hasGlob {
		globEnt, _ := c.ResolveBlock(fmt.Sprintf("0x%08x", bGlobals))
		globOrig, _ := c.BlockBytes(bGlobals)
		globRaw, err := jsav.GetJSONPath(globOrig, jsav.ExpandBlockPath(globEnt, globOrig, "$0x45a134ec.$0x0924889d"))
		if err != nil {
			return nil, nil, err
		}
		globElems, err := splitTopLevelJSONArrayElements(globRaw)
		if err != nil {
			return nil, nil, err
		}
		globElems = append(globElems, fmt.Sprintf(`{"$0x6098a50e":{"$data":"0x%08x"},"$0xf4e53011":%d}`, globalID, timerVal))
		if err := editBlock(bGlobals, "$0x45a134ec.$0x0924889d", "["+strings.Join(globElems, ",")+"]"); err != nil {
			return nil, nil, err
		}
	}

	rebuilt, err := c.ReplaceBlocks(repl)
	if err != nil {
		return nil, nil, err
	}
	if bytes.Equal(rebuilt, raw) {
		return raw, []string{"house repairs (0xbb410330): no changes made"}, nil
	}
	return rebuilt, []string{fmt.Sprintf("house repairs [EXPERIMENTAL — Vice Editor v0.68]: completed all 5 tasks in 0xbb410330 + synced 5 companion blocks (0xd7bab5ff, 0xa59a2a6d, 0x5299e475, 0x94038a79, 0xc5c89169 timer=%d)", timerVal)}, nil
}
