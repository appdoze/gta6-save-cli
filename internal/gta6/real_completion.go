package gta6

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"gta6-save-cli/internal/joaat"
	"gta6-save-cli/internal/jsav"
)

// RealCompletionOptions selects which real game completion edits to apply.
// Unlike legacy `complete --overall 100` (which only edits the cached overall float
// recalculated by the game on next save), these write the real underlying completion
// records, flags, pools, and counters (Save Garage v1.48.0 logic) so the game keeps
// them across saves and recalculates the 100% checklist faithfully.
type RealCompletionOptions struct {
	Stunts            bool // All 130 stunt jumps (incl. 130th 0x60b335d5), 25 base jumps, 242 bridges/knife flights + county counters
	Robberies         bool // All 149 writable robbery locations + 13 likely vault banks in Discovery 0x940e954d + all robbery counters
	Races             bool // All 9 Hit 'n' Run VC races + ContentPools 0xba7a26ca (10 VC ContentIds) + ScriptContentPersistent 0xc5c89169
	RacesFull         bool // Full races line (Save Garage 1.49.0, PS5-tested 4 Dec): all 41 races + 6 race groups + uniqueraceswon/30 + 5 racing series unlocks + VC & Mud Club ContentIds
	SkipMissingVCPool bool // When true (used by --real-all without explicit --real-races), skip races with a note if VC pool 0x84f50707 is absent
	Collectibles      bool // Proven collectibles in 0xe4fcc5fa: 12 magazines, 480 collectible cards, 34 luxury watches + counters
	Drones            bool // All 14 Top Fun Drone venues x 3 routes = 42 routes + 14 venue fee unlock bits (Save Garage 1.49.0, PS5-tested)
	Hoops             bool // All 100 basketball hoops + 5 county counters + 0xe4fcc5fa (1,5) + shot-stat floor + Eris challenge + county map discovery (Save Garage 1.49.0, PS5-tested)
	Extras            bool // [EXPERIMENTAL] 112 Ahol street art (+ streetartahol map discovery), 99 gold doubloons, 303 meteorites (Save Garage 1.49.0 collectibles2.py)
}

var statGroupTypes = map[string]string{
	"$0x085ee24c": "int",
	"$0x0d49085d": "float",
	"$0x77096582": "bool",
	"$0x21b27639": "bool",
	"$0x456ae73c": "int",
	"$0xa17a2c2b": "int",
	"$0x40ee3695": "int",
	"$0x97232209": "int",
	"$0x35e4daa8": "int",
}

type statKey struct {
	base  uint32
	qual  uint32
	owner uint32
}

type statLoc struct {
	group string
	typ   string
	row   int
}

type statGroupState struct {
	typ      string
	wrapped  bool
	intVals  []int64
	fltVals  []float64
	boolVals []bool
	dirty    map[int]string // row -> formatted JSON token
}

type statsEditor struct {
	ownerStory uint32
	groups     map[string]*statGroupState
	index      map[statKey]statLoc
	origInt    map[statKey]int64 // initial int values before edits (for challenge tracker mirroring)
	changed    int
}

func newStatsEditor(c *jsav.Container) (*statsEditor, error) {
	blk, ok, err := c.DecodeBlock(BlockStats)
	if err != nil || !ok || blk == nil {
		return nil, fmt.Errorf("stats block 0x0635cbd9 missing")
	}
	baseTable := extractUint32Data(blk["$0x50983a95"])
	qualTable := extractUint32Data(blk["$0x592f1d24"])
	ownerTable := extractUint32Data(blk["$0xe93457ea"])
	if len(baseTable) == 0 || len(ownerTable) == 0 {
		return nil, fmt.Errorf("stats block 0x0635cbd9 name tables missing")
	}
	ed := &statsEditor{
		ownerStory: ownerTable[0],
		groups:     make(map[string]*statGroupState, len(statGroupTypes)),
		index:      make(map[statKey]statLoc, 4096),
		origInt:    make(map[statKey]int64, 64),
	}
	for gk, typ := range statGroupTypes {
		gm, ok := blk[gk].(map[string]any)
		if !ok {
			continue
		}
		bIdxs := extractInt64Data(gm["$0x92f37a48"])
		qIdxs := extractInt64Data(gm["$0x4d20ff5b"])
		oIdxs := extractInt64Data(gm["$0x46be9d78"])
		vNode := gm["$0x450ce2f0"]
		_, wrapped := vNode.(map[string]any)
		gs := &statGroupState{
			typ:     typ,
			wrapped: wrapped,
			dirty:   make(map[int]string),
		}
		var n int
		switch typ {
		case "int":
			gs.intVals = extractInt64Data(vNode)
			n = len(gs.intVals)
		case "float":
			gs.fltVals = extractFloat64Data(vNode)
			n = len(gs.fltVals)
		case "bool":
			gs.boolVals = extractBoolData(vNode)
			n = len(gs.boolVals)
		}
		if len(bIdxs) != n || len(qIdxs) != n || len(oIdxs) != n {
			continue
		}
		ed.groups[gk] = gs
		for r := 0; r < n; r++ {
			bi, qi, oi := int(bIdxs[r]), int(qIdxs[r]), int(oIdxs[r])
			if bi < 0 || bi >= len(baseTable) || qi < 0 || qi >= len(qualTable) || oi < 0 || oi >= len(ownerTable) {
				continue
			}
			k := statKey{baseTable[bi], qualTable[qi], ownerTable[oi]}
			ed.index[k] = statLoc{group: gk, typ: typ, row: r}
		}
	}
	return ed, nil
}

func extractBoolData(node any) []bool {
	var raw []any
	switch v := node.(type) {
	case []any:
		raw = v
	case map[string]any:
		raw, _ = v["$data"].([]any)
	default:
		return nil
	}
	out := make([]bool, len(raw))
	for i, e := range raw {
		b, _ := e.(bool)
		out[i] = b
	}
	return out
}

func statHash(nameOrHash any) uint32 {
	switch v := nameOrHash.(type) {
	case uint32:
		return v
	case int:
		return uint32(v)
	case string:
		if v == "" {
			return 0
		}
		return joaat.Hash(v)
	default:
		return 0
	}
}

func (e *statsEditor) has(base, qual, owner any) bool {
	o := e.ownerStory
	if owner != nil {
		o = statHash(owner)
	}
	_, ok := e.index[statKey{statHash(base), statHash(qual), o}]
	return ok
}

func (e *statsEditor) getInt(base, qual, owner any) (int64, bool) {
	o := e.ownerStory
	if owner != nil {
		o = statHash(owner)
	}
	loc, ok := e.index[statKey{statHash(base), statHash(qual), o}]
	if !ok || loc.typ != "int" {
		return 0, false
	}
	return e.groups[loc.group].intVals[loc.row], true
}

func (e *statsEditor) getFloat(base, qual, owner any) (float64, bool) {
	o := e.ownerStory
	if owner != nil {
		o = statHash(owner)
	}
	loc, ok := e.index[statKey{statHash(base), statHash(qual), o}]
	if !ok || loc.typ != "float" {
		return 0, false
	}
	return e.groups[loc.group].fltVals[loc.row], true
}

func (e *statsEditor) getBool(base, qual, owner any) (bool, bool) {
	o := e.ownerStory
	if owner != nil {
		o = statHash(owner)
	}
	loc, ok := e.index[statKey{statHash(base), statHash(qual), o}]
	if !ok || loc.typ != "bool" {
		return false, false
	}
	return e.groups[loc.group].boolVals[loc.row], true
}

func (e *statsEditor) setInt(base, qual, owner any, val int64) bool {
	o := e.ownerStory
	if owner != nil {
		o = statHash(owner)
	}
	k := statKey{statHash(base), statHash(qual), o}
	loc, ok := e.index[k]
	if !ok || loc.typ != "int" {
		return false
	}
	gs := e.groups[loc.group]
	if gs.intVals[loc.row] == val {
		return false
	}
	if _, seen := e.origInt[k]; !seen {
		e.origInt[k] = gs.intVals[loc.row]
	}
	gs.intVals[loc.row] = val
	gs.dirty[loc.row] = strconv.FormatInt(val, 10)
	e.changed++
	return true
}

func (e *statsEditor) movedIntStats() map[statKey][2]int64 {
	if len(e.origInt) == 0 {
		return nil
	}
	out := make(map[statKey][2]int64, len(e.origInt))
	for k, orig := range e.origInt {
		loc, ok := e.index[k]
		if !ok || loc.typ != "int" {
			continue
		}
		cur := e.groups[loc.group].intVals[loc.row]
		if cur != orig {
			out[k] = [2]int64{orig, cur}
		}
	}
	return out
}

func (e *statsEditor) addInt(base, qual, owner any, delta int64) (int64, bool) {
	cur, ok := e.getInt(base, qual, owner)
	if !ok {
		return 0, false
	}
	nv := cur + delta
	if delta != 0 {
		e.setInt(base, qual, owner, nv)
	}
	return nv, true
}

func (e *statsEditor) raiseToInt(base, qual, owner any, target int64) bool {
	cur, ok := e.getInt(base, qual, owner)
	if !ok || cur >= target {
		return false
	}
	return e.setInt(base, qual, owner, target)
}

func (e *statsEditor) setBool(base, qual, owner any, val bool) bool {
	o := e.ownerStory
	if owner != nil {
		o = statHash(owner)
	}
	loc, ok := e.index[statKey{statHash(base), statHash(qual), o}]
	if !ok || loc.typ != "bool" {
		return false
	}
	gs := e.groups[loc.group]
	if gs.boolVals[loc.row] == val {
		return false
	}
	gs.boolVals[loc.row] = val
	if val {
		gs.dirty[loc.row] = "true"
	} else {
		gs.dirty[loc.row] = "false"
	}
	e.changed++
	return true
}

func (e *statsEditor) setFloat(base, qual, owner any, val float32) bool {
	o := e.ownerStory
	if owner != nil {
		o = statHash(owner)
	}
	loc, ok := e.index[statKey{statHash(base), statHash(qual), o}]
	if !ok || loc.typ != "float" {
		return false
	}
	gs := e.groups[loc.group]
	if math.Abs(gs.fltVals[loc.row]-float64(val)) <= math.Max(1e-6, math.Abs(float64(val))*1e-6) {
		return false
	}
	if val == 0 {
		val = 0 // normalize -0.0
	}
	gs.fltVals[loc.row] = float64(val)
	gs.dirty[loc.row] = fmt.Sprintf("%.6f", val)
	e.changed++
	return true
}

// pct32 matches Save Garage featurelib.py:59-64 exactly:
// float32(min(count, total) / total) * 100 in float32.
func pct32(count, total int64) float32 {
	if total <= 0 {
		return 0
	}
	c := count
	if c > total {
		c = total
	}
	if c < 0 {
		c = 0
	}
	return float32(float64(c)/float64(total)) * float32(100.0)
}

// refreshOverall recomputes totalprogressmade/story000 (overall 100% completion)
// in float32 screen order over all 35 lines (Save Garage engine/checklist.py:117-141).
func (e *statsEditor) refreshOverall() (float32, float32, bool) {
	tpBase := joaat.Hash("totalprogressmade")
	oldF, ok := e.getFloat(tpBase, uint32(0), nil)
	if !ok {
		return 0, 0, false
	}
	var acc float32
	for _, lw := range checklistWeights {
		p, _ := e.getFloat(tpBase, lw.QualHash, nil)
		w := float32(float64(lw.Weight) / 100.0)
		acc = float32(acc + float32(w*float32(p)))
	}
	e.setFloat(tpBase, uint32(0), nil, acc)
	return float32(oldF), acc, true
}

// spliceJSONArrayTokens updates only the dirty indices of a flat JSON array `[a,b,c]`,
// leaving every untouched token byte-for-byte identical to the original save.
func spliceJSONArrayTokens(arrJSON string, dirty map[int]string) (string, error) {
	s := strings.TrimSpace(arrJSON)
	if len(s) < 2 || s[0] != '[' || s[len(s)-1] != ']' {
		return "", fmt.Errorf("expected JSON array")
	}
	inner := s[1 : len(s)-1]
	if len(inner) == 0 {
		return "", fmt.Errorf("empty JSON array cannot splice %d updates", len(dirty))
	}
	toks := strings.Split(inner, ",")
	for idx, nv := range dirty {
		if idx < 0 || idx >= len(toks) {
			return "", fmt.Errorf("index %d out of bounds (len=%d)", idx, len(toks))
		}
		toks[idx] = nv
	}
	return "[" + strings.Join(toks, ",") + "]", nil
}

func (e *statsEditor) writeBlock(c *jsav.Container) ([]byte, bool, error) {
	if e.changed == 0 {
		return nil, false, nil
	}
	blkBytes, ok := c.BlockBytes(BlockStats)
	if !ok {
		return nil, false, fmt.Errorf("stats block 0x0635cbd9 missing")
	}
	ent, err := c.ResolveBlock(fmt.Sprintf("0x%08x", BlockStats))
	if err != nil {
		return nil, false, fmt.Errorf("stats block entry missing: %w", err)
	}
	keys := make([]string, 0, len(e.groups))
	for k, gs := range e.groups {
		if len(gs.dirty) > 0 {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	cur := blkBytes
	for _, gk := range keys {
		gs := e.groups[gk]
		rel := gk + ".$0x450ce2f0"
		if gs.wrapped {
			rel += ".$data"
		}
		fullPath := jsav.ExpandBlockPath(ent, cur, rel)
		origArr, err := jsav.GetJSONPath(cur, fullPath)
		if err != nil {
			return nil, false, fmt.Errorf("read stats array %s: %w", rel, err)
		}
		nextArr, err := spliceJSONArrayTokens(origArr, gs.dirty)
		if err != nil {
			return nil, false, fmt.Errorf("splice stats array %s: %w", rel, err)
		}
		cur, _, _, err = jsav.EditJSONPath(cur, fullPath, nextArr, false)
		if err != nil {
			return nil, false, fmt.Errorf("write stats array %s: %w", rel, err)
		}
	}
	return cur, true, nil
}

// applyRealStunts marks all 130 stunt jumps (including the 130th jump 0x60b335d5),
// 25 base jumps, and 242 under-the-bridge & knife flights completed, updates every
// unique/discovered/repeat counter, sets all 10 county totals, and updates
// totalprogressmade.totalstunts = 100.0 (Save Garage engine/savedit.py:783-955).
func applyRealStunts(st *statsEditor) ([]string, error) {
	type stuntGroup struct {
		label    string
		hashes   []uint32
		counters []struct {
			qual  string
			total int64
		}
	}
	groups := []stuntGroup{
		{"stunt jumps", stuntJumpHashes, []struct {
			qual  string
			total int64
		}{{"stuntjumps", 130}}},
		{"base jumps", baseJumpHashes, []struct {
			qual  string
			total int64
		}{{"basejumps", 25}}},
		{"bridges/knife flights", bridgeAndKnifeHashes, []struct {
			qual  string
			total int64
		}{{"underthebridge", 202}, {"knifeflights", 40}}},
	}
	countyTotals := map[string]struct {
		prefix string
		counts map[string]int64
	}{
		"stuntjumps":     {"stuntjump", map[string]int64{"vicedale": 55, "mariana": 17, "leonard": 13, "lummox": 16, "kelly": 29}},
		"underthebridge": {"underthebridge", map[string]int64{"vicedale": 67, "mariana": 35, "leonard": 32, "lummox": 17, "kelly": 51}},
	}

	bFound := joaat.Hash("found")
	bState := joaat.Hash("completionstate")
	bTimes := joaat.Hash("numtimescompleted")
	bUnique := joaat.Hash("uniquestuntscompleted")
	bNumFound := joaat.Hash("numfound")
	bCompleted := joaat.Hash("stuntscompleted")
	bTP := joaat.Hash("totalprogressmade")

	newlyMarked := 0
	var totalUnique int64
	for _, g := range groups {
		present := int64(0)
		for _, h := range g.hashes {
			if !st.has(bState, h, nil) {
				continue
			}
			present++
			st.setBool(bFound, h, nil, true)
			if cur, ok := st.getInt(bState, h, nil); ok && cur == 0 {
				st.setInt(bState, h, nil, 1)
				newlyMarked++
			}
			if cur, ok := st.getInt(bTimes, h, nil); ok && cur == 0 {
				st.setInt(bTimes, h, nil, 1)
			}
		}
		// Split present count proportionally across group counters (Save Garage _split)
		whole := int64(0)
		for _, c := range g.counters {
			whole += c.total
		}
		shares := make([]int64, len(g.counters))
		if len(g.counters) == 1 {
			shares[0] = present
		} else if present == whole {
			for i, c := range g.counters {
				shares[i] = c.total
			}
		} else {
			sum := int64(0)
			for i, c := range g.counters {
				shares[i] = present * c.total / whole
				sum += shares[i]
			}
			shares[0] += present - sum
		}
		for i, c := range g.counters {
			n := shares[i]
			totalUnique += n
			st.setInt(bUnique, c.qual, nil, n)
			st.setInt(bNumFound, c.qual, nil, n)
			st.raiseToInt(bCompleted, c.qual, nil, n)
			if ct, ok := countyTotals[c.qual]; ok && n == c.total {
				for county, cn := range ct.counts {
					st.setInt(bUnique, ct.prefix+county+"countylocations", nil, cn)
				}
			}
		}
	}
	if totalUnique == 0 {
		return nil, fmt.Errorf("no stunt completionstate rows found in stats block")
	}
	st.setInt(bUnique, "totalstunts", nil, totalUnique)
	st.raiseToInt(bCompleted, "totalstunts", nil, totalUnique)
	st.setFloat(bTP, "totalstunts", nil, pct32(totalUnique, 300))
	return []string{fmt.Sprintf("real stunts: marked %d uncompleted stunts (unique total=%d/397, 130 stunt jumps incl. 0x60b335d5 + county totals, stunts=%.2f%%)", newlyMarked, totalUnique, pct32(totalUnique, 300))}, nil
}

// applyRealRobberies marks all 149 writable robbery locations + 13 likely vault banks
// in Discovery block 0x940e954d FlagState and moves every per-type, checklist, till,
// safe, and vault counter by the exact delta of newly flagged locations
// (Save Garage engine/robberies.py:661-786).
func applyRealRobberies(c *jsav.Container, st *statsEditor) ([]byte, bool, []string, error) {
	discBytes, ok := c.BlockBytes(BlockDiscovery)
	if !ok {
		return nil, false, nil, fmt.Errorf("discovery block 0x940e954d missing")
	}
	discEnt, _ := c.ResolveBlock(fmt.Sprintf("0x%08x", BlockDiscovery))
	fsPath := jsav.ExpandBlockPath(discEnt, discBytes, KeyDiscFlagState)
	fsRaw, err := jsav.GetJSONPath(discBytes, fsPath)
	if err != nil {
		return nil, false, nil, fmt.Errorf("discovery FlagState (%s) missing: %w", KeyDiscFlagState, err)
	}
	var fsList []map[string]any
	if err := json.Unmarshal([]byte(fsRaw), &fsList); err != nil {
		return nil, false, nil, fmt.Errorf("parse discovery FlagState: %w", err)
	}

	const (
		flagHit   int64  = 0x80000
		flagFull  int64  = 0x00080
		flagTills int64  = 0x00200
		flagSafe  int64  = 0x00400
		flagVault int64  = 0x00800
		newFlags         = flagHit | flagFull
		jobFlags         = flagHit | flagFull | flagTills | flagSafe
		fullyHit  uint32 = 0x85209c63
		dutchHash uint32 = 0xcbcf59dd
	)

	typeQual := map[string]string{
		"fleeca":      "fleecabanklocations",
		"lombank":     "lombankbankrobberylocations",
		"shorefront":  "shorefrontbankrobberylocations",
		"otherbank":   "otherbankrobberylocations",
		"payday":      "paydayloanrobberylocations",
		"jewelry":     "jewelrystorerobberylocations",
		"pawn":        "pawnstorerobberylocations",
		"convenience": "conveniencestorerobberylocations",
		"liquor":      "liquorstorerobberylocations",
	}
	typeLine := map[string]string{
		"fleeca":      "bankrobbery",
		"lombank":     "bankrobbery",
		"shorefront":  "bankrobbery",
		"otherbank":   "bankrobbery",
		"payday":      "paydayloanrobbery",
		"jewelry":     "smashngrabsrobbery",
		"pawn":        "smashngrabsrobbery",
		"convenience": "holdupsrobbery",
		"liquor":      "holdupsrobbery",
	}
	jobTypes := map[string]bool{
		"fleeca": true, "lombank": true, "shorefront": true, "otherbank": true, "payday": true,
	}

	// Index existing FlagState entries by location hash
	existingIdx := make(map[uint32]int, len(fsList))
	existingVal := make(map[uint32]int64, len(fsList))
	for i, elem := range fsList {
		nm, ok := elem[KeyDiscName].(map[string]any)
		if !ok {
			continue
		}
		ds, _ := nm["$data"].(string)
		h, err := joaat.ParseHash(ds)
		if err != nil {
			continue
		}
		flVal, _ := asInt64(elem[KeyDiscFlags])
		existingIdx[h] = i
		existingVal[h] = flVal
	}

	// Build desired bitmask per location
	want := make(map[uint32]int64, len(writableRobberyLocs))
	for _, loc := range writableRobberyLocs {
		if jobTypes[loc.Type] {
			want[loc.Hash] |= jobFlags
		} else {
			want[loc.Hash] |= newFlags
		}
	}
	for _, vh := range likelyVaultBanks {
		want[vh] |= flagHit | flagVault
	}

	// Check Dutch Courage miscount fix (Save Garage robberies.py:475-485)
	dcFix := false
	if dcVal, hasDC := existingVal[dutchHash]; hasDC && (dcVal&flagFull) != 0 {
		liqCnt, okL := st.getInt(fullyHit, typeQual["liquor"], nil)
		convCnt, okC := st.getInt(fullyHit, typeQual["convenience"], nil)
		fullLiq := int64(0)
		for _, loc := range writableRobberyLocs {
			if loc.Type == "liquor" {
				if v, ok := existingVal[loc.Hash]; ok && (v&flagFull) != 0 {
					fullLiq++
				}
			}
		}
		if okL && okC && convCnt >= 1 && liqCnt == fullLiq-1 {
			dcFix = true
		}
	}

	var newHit int64
	newFull := make(map[string]int64)
	newVault := make(map[string]int64)
	newTills := make(map[string]int64)
	newSafes := make(map[string]int64)
	var updatedLocs, appendedLocs int

	var appendSnippets []string
	// Track FlagState in-place updates by element index
	elemUpdates := make(map[int]int64)

	for _, loc := range writableRobberyLocs {
		w := want[loc.Hash]
		if w == 0 {
			continue
		}
		idx, exists := existingIdx[loc.Hash]
		var cur int64
		if exists {
			cur = existingVal[loc.Hash]
		}
		nv := cur | w
		if exists && nv == cur {
			continue
		}
		if (cur & flagHit) == 0 {
			newHit++
		}
		if (nv&flagFull) != 0 && (cur&flagFull) == 0 {
			newFull[loc.Type]++
		}
		if (nv&flagVault) != 0 && (cur&flagVault) == 0 {
			newVault[loc.Type]++
		}
		if (nv&flagTills) != 0 && (cur&flagTills) == 0 {
			newTills[loc.Type]++
		}
		if (nv&flagSafe) != 0 && (cur&flagSafe) == 0 {
			newSafes[loc.Type]++
		}
		if !exists {
			appendSnippets = append(appendSnippets, fmt.Sprintf(`{"%s":{"$data":"0x%08x"},"%s":%d}`, KeyDiscName, loc.Hash, KeyDiscFlags, nv))
			appendedLocs++
		} else {
			elemUpdates[idx] = nv
			updatedLocs++
		}
	}

	if updatedLocs == 0 && appendedLocs == 0 && !dcFix {
		return nil, false, []string{"real robberies: all 149 locations & 13 likely vaults already completed"}, nil
	}

	// Update stats counters
	if newHit > 0 {
		st.addInt(fullyHit, uint32(0), nil, newHit)
	}
	lineDelta := make(map[string]int64)
	for typ, n := range newFull {
		st.addInt(fullyHit, typeQual[typ], nil, n)
		lineDelta[typeLine[typ]] += n
	}
	for lq, n := range lineDelta {
		st.addInt(fullyHit, lq, nil, n)
	}
	if dcFix {
		st.addInt(fullyHit, typeQual["convenience"], nil, -1)
		st.addInt(fullyHit, typeQual["liquor"], nil, 1)
	}
	if len(newVault) > 0 {
		var tot int64
		for typ, n := range newVault {
			q := typeQual[typ]
			st.addInt("robbedvaultsunique", q, nil, n)
			st.addInt("robbedvaults", q, nil, n)
			tot += n
		}
		st.addInt("robbedvaultsunique", uint32(0), nil, tot)
		st.addInt("robbedvaults", uint32(0), nil, tot)
	}
	for _, pair := range []struct {
		added map[string]int64
		uniq  string
		plain string
	}{
		{newTills, "robbedtillsunique", "robbedtills"},
		{newSafes, "robbedsafesunique", "robbedsafes"},
	} {
		if len(pair.added) == 0 {
			continue
		}
		var raised, sumAdded int64
		for typ, n := range pair.added {
			q := typeQual[typ]
			u, _ := st.addInt(pair.uniq, q, nil, n)
			sumAdded += n
			if p, ok := st.getInt(pair.plain, q, nil); ok && p < u {
				st.setInt(pair.plain, q, nil, u)
				raised += u - p
			}
		}
		st.addInt(pair.uniq, uint32(0), nil, sumAdded)
		if raised > 0 {
			st.addInt(pair.plain, uint32(0), nil, raised)
		}
	}

	// Recompute all 5 robbery checklist line percentages
	robberyLines := []struct {
		base any
		qual any
		pq   string
		of   int64
	}{
		{fullyHit, "bankrobbery", "bankrobbery", 22},
		{fullyHit, "paydayloanrobbery", "paydayloanrobbery", 7},
		{fullyHit, "smashngrabsrobbery", "smashngrabsrobbery", 34},
		{fullyHit, "holdupsrobbery", "holdupsrobbery", 50},
		{"robbedvaultsunique", uint32(0), "bankvaultrobbed", 8},
	}
	bTP := joaat.Hash("totalprogressmade")
	for _, rl := range robberyLines {
		if cnt, ok := st.getInt(rl.base, rl.qual, nil); ok {
			st.setFloat(bTP, rl.pq, nil, pct32(cnt, rl.of))
		}
	}

	// Rebuild Discovery FlagState cleanly: update modified entries in place, append new entries
	newDisc := discBytes
	if updatedLocs > 0 {
		idxs := make([]int, 0, len(elemUpdates))
		for i := range elemUpdates {
			idxs = append(idxs, i)
		}
		sort.Ints(idxs)
		for _, idx := range idxs {
			p := fmt.Sprintf("%s.%d.%s", fsPath, idx, KeyDiscFlags)
			newDisc, _, _, err = jsav.EditJSONPath(newDisc, p, strconv.FormatInt(elemUpdates[idx], 10), false)
			if err != nil {
				return nil, false, nil, fmt.Errorf("update discovery FlagState[%d]: %w", idx, err)
			}
		}
	}
	if len(appendSnippets) > 0 {
		curArr, err := jsav.GetJSONPath(newDisc, fsPath)
		if err != nil {
			return nil, false, nil, fmt.Errorf("re-read FlagState for append: %w", err)
		}
		trimmed := strings.TrimSpace(curArr)
		if len(trimmed) < 2 || trimmed[len(trimmed)-1] != ']' {
			return nil, false, nil, fmt.Errorf("malformed FlagState array")
		}
		sep := ","
		if strings.TrimSpace(trimmed[1:len(trimmed)-1]) == "" {
			sep = ""
		}
		joined := trimmed[:len(trimmed)-1] + sep + strings.Join(appendSnippets, ",") + "]"
		newDisc, _, _, err = jsav.EditJSONPath(newDisc, fsPath, joined, false)
		if err != nil {
			return nil, false, nil, fmt.Errorf("append %d discovery FlagState entries: %w", len(appendSnippets), err)
		}
	}

	return newDisc, true, []string{fmt.Sprintf("real robberies: updated %d + appended %d Discovery FlagState entries (149 locations + 13 likely vaults)", updatedLocs, appendedLocs)}, nil
}

// applyRealRaces completes Hit 'n' Run VC races in stats, ContentPools (0xba7a26ca,
// pool 0x84f50707 — 10 VC ContentIds only, matching Save Garage 1.49.0 'vc' pick so
// Mud Club is never marked won without full race stats; W1), and ScriptContentPersistent (0xc5c89169).
// V1: Refuses cleanly BEFORE modifying any stats if ContentPools or VC pool 0x84f50707 is missing
// (unless skipMissingPool is true for --real-all, in which case it skips races with a note; W3).
func applyRealRaces(c *jsav.Container, st *statsEditor, skipMissingPool bool) (map[uint32][]byte, []string, error) {
	const (
		vcFinished uint32 = 0x5bf7f75e
		vcFirst    uint32 = 0x6d65fff1
		vcSecond   uint32 = 0x7437b693
		vcThird    uint32 = 0xafe8c284
	)

	// V1: Validate ContentPools (0xba7a26ca) and game-created VC pool (0x84f50707) BEFORE mutating any stats!
	poolBytes, hasPools := c.BlockBytes(BlockContentPools)
	if !hasPools {
		if skipMissingPool {
			return nil, []string{"real races: skipped (ContentPools block 0xba7a26ca not yet created by the game)"}, nil
		}
		return nil, nil, fmt.Errorf("ContentPools block 0xba7a26ca missing: the game must create the Hit 'n' Run VC pool (0x84f50707) before --real-races can run")
	}
	poolBody, okDec, pErr := c.DecodeBlock(BlockContentPools)
	if pErr != nil || !okDec || poolBody == nil {
		return nil, nil, fmt.Errorf("ContentPools block 0xba7a26ca unreadable (layout_changed)")
	}
	states, okStates := poolBody["$0x86ed7191"].([]any)
	if !okStates {
		return nil, nil, fmt.Errorf("ContentPools contentPoolStates ($0x86ed7191) missing (layout_changed)")
	}
	vcIdx := -1
	for i, rawSt := range states {
		sm, ok := rawSt.(map[string]any)
		if !ok {
			continue
		}
		k, _ := sm["$key"].(string)
		if strings.EqualFold(k, "0x84f50707") {
			vcIdx = i
			break
		}
	}
	if vcIdx < 0 {
		if skipMissingPool {
			return nil, []string{"real races: skipped (Hit 'n' Run VC pool 0x84f50707 not yet created by the game)"}, nil
		}
		return nil, nil, fmt.Errorf("Hit 'n' Run VC pool (0x84f50707) not found in ContentPools (0xba7a26ca): the game must create the VC pool first before --real-races can run")
	}
	if vcMap, ok := states[vcIdx].(map[string]any); !ok {
		return nil, nil, fmt.Errorf("Hit 'n' Run VC pool (0x84f50707) malformed (layout_changed)")
	} else if _, okArr := vcMap["$0xee18971a"].([]any); !okArr {
		return nil, nil, fmt.Errorf("Hit 'n' Run VC pool (0x84f50707) missing contentUnlocks ($0xee18971a) (layout_changed)")
	}

	// Update ContentPools (W1: 10 VC ContentIds in 0x84f50707 only — never write Mud Club without full race stats)
	repl := make(map[uint32][]byte)
	var poolAdded, bestUpdated, bestAdded int
	type pair struct {
		cid int64
		u   uint32
	}
	pEnt, _ := c.ResolveBlock(fmt.Sprintf("0x%08x", BlockContentPools))
	nextPool := poolBytes
	poolChanged := false

	appendPoolEntries := func(poolIdx int, contentIDs []int64) (int, error) {
		sm, ok := states[poolIdx].(map[string]any)
		if !ok {
			return 0, nil
		}
		arr, okArr := sm["$0xee18971a"].([]any)
		if !okArr {
			return 0, nil
		}
		have := make(map[pair]bool, len(arr))
		for _, el := range arr {
			em, ok := el.(map[string]any)
			if !ok {
				continue
			}
			cid, okC := asInt64(em["$0x7ba4461c"])
			um, _ := em["$0x98bab591"].(map[string]any)
			ds, _ := um["$data"].(string)
			uh, errH := joaat.ParseHash(ds)
			if okC && errH == nil {
				have[pair{cid, uh}] = true
			}
		}
		var newElems []string
		for _, cid := range contentIDs {
			for _, u := range []uint32{vcFinished, vcFirst, vcSecond, vcThird} {
				if !have[pair{cid, u}] {
					newElems = append(newElems, fmt.Sprintf(`{"$0x7ba4461c":%d,"$0x98bab591":{"$data":"0x%08x"}}`, cid, u))
				}
			}
		}
		if len(newElems) == 0 {
			return 0, nil
		}
		arrPath := jsav.ExpandBlockPath(pEnt, nextPool, fmt.Sprintf("$0x86ed7191.%d.$0xee18971a", poolIdx))
		curArr, err := jsav.GetJSONPath(nextPool, arrPath)
		if err != nil {
			return 0, fmt.Errorf("read ContentPools array[%d]: %w", poolIdx, err)
		}
		trimmed := strings.TrimSpace(curArr)
		sep := ","
		if strings.TrimSpace(trimmed[1:len(trimmed)-1]) == "" {
			sep = ""
		}
		joined := trimmed[:len(trimmed)-1] + sep + strings.Join(newElems, ",") + "]"
		var errEdit error
		nextPool, _, _, errEdit = jsav.EditJSONPath(nextPool, arrPath, joined, false)
		if errEdit != nil {
			return 0, fmt.Errorf("update ContentPools 0xba7a26ca[%d]: %w", poolIdx, errEdit)
		}
		poolChanged = true
		return len(newElems), nil
	}

	var errPool error
	poolAdded, errPool = appendPoolEntries(vcIdx, hitNRunVCContentIDs)
	if errPool != nil {
		return nil, nil, errPool
	}
	if poolChanged {
		repl[BlockContentPools] = nextPool
	}

	// Now mutate stats (safe because ContentPools VC pool check passed!)
	newWon := int64(0)
	for _, r := range hitNRunVCRaces {
		if cur, ok := st.getInt("raceswon", r, nil); ok && cur == 0 {
			st.setInt("raceswon", r, nil, 1)
			st.addInt("racesplayed", r, nil, 1)
			newWon++
		}
	}
	totalVC := int64(len(hitNRunVCRaces))
	groupCur, _ := st.getInt("uniqueraceswon", "vcgroup", nil)
	groupNew := totalVC - groupCur
	if groupNew < 0 {
		groupNew = 0
	}
	st.raiseToInt("uniqueracesplayed", "vcgroup", nil, totalVC)
	if groupNew > 0 {
		for _, base := range []string{"uniqueraceswon", "raceswon", "racesplayed", "racescompleted", "firstplacereached"} {
			st.addInt(base, "vcgroup", nil, groupNew)
		}
	}
	if newWon > 0 {
		if totalStory, ok := st.addInt("uniqueraceswon", uint32(0), nil, newWon); ok {
			st.setFloat("totalprogressmade", "uniqueraceswon", nil, pct32(totalStory, 30))
		}
	}

	// 2. ScriptContentPersistent (0xc5c89169): $0x45a134ec.$0x0924889d
	if spBytes, ok := c.BlockBytes(BlockScriptPersistent); ok {
		spBody, okDec, _ := c.DecodeBlock(BlockScriptPersistent)
		if okDec && spBody != nil {
			wrap, _ := spBody["$0x45a134ec"].(map[string]any)
			arr, _ := wrap["$0x0924889d"].([]any)
			bestSet := make(map[uint32]bool, len(hitNRunVCBestKeys))
			for _, k := range hitNRunVCBestKeys {
				bestSet[k] = true
			}
			found := make(map[uint32]bool)
			var lowerIdxs []int
			for i, el := range arr {
				em, ok := el.(map[string]any)
				if !ok {
					continue
				}
				km, _ := em["$0x6098a50e"].(map[string]any)
				ds, _ := km["$data"].(string)
				kh, errH := joaat.ParseHash(ds)
				if errH != nil || !bestSet[kh] {
					continue
				}
				found[kh] = true
				if v, okV := asUint32(em["$0xf4e53011"]); okV && (v == vcFinished || v == vcSecond || v == vcThird) {
					lowerIdxs = append(lowerIdxs, i)
				}
			}
			var newBest []string
			for _, k := range hitNRunVCBestKeys {
				if !found[k] {
					newBest = append(newBest, fmt.Sprintf(`{"$0x6098a50e":{"$data":"0x%08x"},"$0xf4e53011":%d}`, k, vcFirst))
				}
			}
			if len(lowerIdxs) > 0 || len(newBest) > 0 {
				spEnt, _ := c.ResolveBlock(fmt.Sprintf("0x%08x", BlockScriptPersistent))
				arrPath := jsav.ExpandBlockPath(spEnt, spBytes, "$0x45a134ec.$0x0924889d")
				nextSP := spBytes
				for _, idx := range lowerIdxs {
					p := fmt.Sprintf("%s.%d.$0xf4e53011", arrPath, idx)
					var err error
					nextSP, _, _, err = jsav.EditJSONPath(nextSP, p, strconv.FormatUint(uint64(vcFirst), 10), false)
					if err != nil {
						return nil, nil, fmt.Errorf("raise ScriptContentPersistent[%d] to FIRST: %w", idx, err)
					}
					bestUpdated++
				}
				if len(newBest) > 0 {
					curArr, err := jsav.GetJSONPath(nextSP, arrPath)
					if err != nil {
						return nil, nil, fmt.Errorf("read ScriptContentPersistent array: %w", err)
					}
					trimmed := strings.TrimSpace(curArr)
					sep := ","
					if strings.TrimSpace(trimmed[1:len(trimmed)-1]) == "" {
						sep = ""
					}
					joined := trimmed[:len(trimmed)-1] + sep + strings.Join(newBest, ",") + "]"
					nextSP, _, _, err = jsav.EditJSONPath(nextSP, arrPath, joined, false)
					if err != nil {
						return nil, nil, fmt.Errorf("append ScriptContentPersistent VC entries: %w", err)
					}
					bestAdded = len(newBest)
				}
				repl[BlockScriptPersistent] = nextSP
			}
		}
	}

	return repl, []string{fmt.Sprintf("real races (Hit 'n' Run VC): newly won %d/9 VC races, ContentPools +%d VC entries (10 ContentIds), ScriptContentPersistent +%d/%d updated (Front & Rear Underglow)", newWon, poolAdded, bestAdded, bestUpdated)}, nil
}

// applyRealRacesFull writes the complete PS5-tested Save Garage 1.49.0 races 'full' line
// (engine/activities2.py:675-706, 976-995):
//   - All 41 individual race stats (raceswon=1, racesplayed+=1)
//   - All 6 race groups (vcgroup, thrillbillymudclubgroup, gellhornracewaygroup,
//     hamletboonespeedwaygroup, ambrosiagroup, lcgroup)
//   - Recounts uniqueraceswon/story000 and sets totalprogressmade.uniqueraceswon (x/30)
//   - Writes BOTH 10 VC ContentIds (0x84f50707) AND 1 Mud Club ContentId (0x9ec1083f)
//     into ContentPools 0xba7a26ca (for each pool present in the save) + ScriptContentPersistent
//   - Sets the 5 unlock_racing_* bits (state |= 2) in 0x6df5d2cf / 0x7f587594.
func applyRealRacesFull(c *jsav.Container, st *statsEditor, existingRepl map[uint32][]byte) ([]string, error) {
	// 1. All 41 individual races
	newRows := int64(0)
	for _, r := range allRaceHashes {
		if cur, ok := st.getInt("raceswon", r, nil); ok && cur == 0 {
			st.setInt("raceswon", r, nil, 1)
			st.addInt("racesplayed", r, nil, 1)
			newRows++
		}
	}
	// 2. All 6 race groups
	groupsUpdated := 0
	for _, g := range allRaceGroups {
		curWon, ok := st.getInt("uniqueraceswon", g.Key, nil)
		if !ok {
			continue
		}
		k := g.Size - curWon
		if k <= 0 {
			continue
		}
		st.setInt("uniqueraceswon", g.Key, nil, g.Size)
		st.raiseToInt("uniqueracesplayed", g.Key, nil, g.Size)
		for _, base := range []string{"raceswon", "racesplayed", "racescompleted", "firstplacereached"} {
			st.addInt(base, g.Key, nil, k)
		}
		groupsUpdated++
	}
	// 3. Recount uniqueraceswon/story000 and percent (total=30)
	wonTotal := int64(0)
	for _, r := range allRaceHashes {
		if cur, ok := st.getInt("raceswon", r, nil); ok && cur > 0 {
			wonTotal++
		}
	}
	st.raiseToInt("uniqueraceswon", uint32(0), nil, wonTotal)
	cnt, _ := st.getInt("uniqueraceswon", uint32(0), nil)
	st.setFloat("totalprogressmade", "uniqueraceswon", nil, pct32(cnt, 30))

	// 4. ContentPools (0xba7a26ca): VC pool (0x84f50707) + Mud Club pool (0x9ec1083f) when present
	vcFinished := joaat.Hash("finished")
	vcFirst := joaat.Hash("first")
	vcSecond := joaat.Hash("second")
	vcThird := joaat.Hash("third")
	poolAdded := 0
	if poolBytes, hasPool := c.BlockBytes(BlockContentPools); hasPool {
		if override, ok := existingRepl[BlockContentPools]; ok {
			poolBytes = override
		}
		poolBody, errDec := decodeRawJSONMap(poolBytes)
		if errDec == nil && poolBody != nil {
			// Unwrap Code/Script wrapper if present
			pEnt, _ := c.ResolveBlock(fmt.Sprintf("0x%08x", BlockContentPools))
			inner := jsav.UnwrapBlock(poolBody)
			states, _ := inner["$0x86ed7191"].([]any)
			type pair struct {
				cid int64
				u   uint32
			}
			nextPool := poolBytes
			poolChanged := false
			appendPool := func(poolIdx int, contentIDs []int64) error {
				sm, ok := states[poolIdx].(map[string]any)
				if !ok {
					return nil
				}
				arr, okArr := sm["$0xee18971a"].([]any)
				if !okArr {
					return nil
				}
				have := make(map[pair]bool, len(arr))
				for _, el := range arr {
					em, ok := el.(map[string]any)
					if !ok {
						continue
					}
					cid, okC := asInt64(em["$0x7ba4461c"])
					um, _ := em["$0x98bab591"].(map[string]any)
					ds, _ := um["$data"].(string)
					uh, errH := joaat.ParseHash(ds)
					if okC && errH == nil {
						have[pair{cid, uh}] = true
					}
				}
				var newElems []string
				for _, cid := range contentIDs {
					for _, u := range []uint32{vcFinished, vcFirst, vcSecond, vcThird} {
						if !have[pair{cid, u}] {
							newElems = append(newElems, fmt.Sprintf(`{"$0x7ba4461c":%d,"$0x98bab591":{"$data":"0x%08x"}}`, cid, u))
						}
					}
				}
				if len(newElems) == 0 {
					return nil
				}
				arrPath := jsav.ExpandBlockPath(pEnt, nextPool, fmt.Sprintf("$0x86ed7191.%d.$0xee18971a", poolIdx))
				curArr, err := jsav.GetJSONPath(nextPool, arrPath)
				if err != nil {
					return fmt.Errorf("read ContentPools[%d]: %w", poolIdx, err)
				}
				trimmed := strings.TrimSpace(curArr)
				sep := ","
				if strings.TrimSpace(trimmed[1:len(trimmed)-1]) == "" {
					sep = ""
				}
				joined := trimmed[:len(trimmed)-1] + sep + strings.Join(newElems, ",") + "]"
				var errEd error
				nextPool, _, _, errEd = jsav.EditJSONPath(nextPool, arrPath, joined, false)
				if errEd != nil {
					return fmt.Errorf("update ContentPools[%d]: %w", poolIdx, errEd)
				}
				poolAdded += len(newElems)
				poolChanged = true
				return nil
			}
			for i, rawSt := range states {
				sm, ok := rawSt.(map[string]any)
				if !ok {
					continue
				}
				k, _ := sm["$key"].(string)
				if strings.EqualFold(k, "0x84f50707") {
					if err := appendPool(i, hitNRunVCContentIDs); err != nil {
						return nil, err
					}
				} else if strings.EqualFold(k, fmt.Sprintf("0x%08x", mudClubPoolID)) {
					if err := appendPool(i, mudClubContentIDs); err != nil {
						return nil, err
					}
				}
			}
			if poolChanged {
				existingRepl[BlockContentPools] = nextPool
			}
		}
	}

	// 5. ScriptContentPersistent (0xc5c89169) VC best entries
	bestAdded, bestUpdated := 0, 0
	if spBytes, ok := c.BlockBytes(BlockScriptPersistent); ok {
		if override, okO := existingRepl[BlockScriptPersistent]; okO {
			spBytes = override
		}
		spEnt, _ := c.ResolveBlock(fmt.Sprintf("0x%08x", BlockScriptPersistent))
		if spRawMap, errDec := decodeRawJSONMap(spBytes); errDec == nil && spRawMap != nil {
			spBody := jsav.UnwrapBlock(spRawMap)
			wrap, _ := spBody["$0x45a134ec"].(map[string]any)
			arr, _ := wrap["$0x0924889d"].([]any)
			bestSet := make(map[uint32]bool, len(hitNRunVCBestKeys))
			for _, k := range hitNRunVCBestKeys {
				bestSet[k] = true
			}
			found := make(map[uint32]bool)
			var lowerIdxs []int
			for i, el := range arr {
				em, ok := el.(map[string]any)
				if !ok {
					continue
				}
				km, _ := em["$0x6098a50e"].(map[string]any)
				ds, _ := km["$data"].(string)
				kh, errH := joaat.ParseHash(ds)
				if errH != nil || !bestSet[kh] {
					continue
				}
				found[kh] = true
				if v, okV := asUint32(em["$0xf4e53011"]); okV && (v == vcFinished || v == vcSecond || v == vcThird) {
					lowerIdxs = append(lowerIdxs, i)
				}
			}
			var newBest []string
			for _, k := range hitNRunVCBestKeys {
				if !found[k] {
					newBest = append(newBest, fmt.Sprintf(`{"$0x6098a50e":{"$data":"0x%08x"},"$0xf4e53011":%d}`, k, vcFirst))
				}
			}
			if len(lowerIdxs) > 0 || len(newBest) > 0 {
				arrPath := jsav.ExpandBlockPath(spEnt, spBytes, "$0x45a134ec.$0x0924889d")
				nextSP := spBytes
				for _, idx := range lowerIdxs {
					p := fmt.Sprintf("%s.%d.$0xf4e53011", arrPath, idx)
					var err error
					nextSP, _, _, err = jsav.EditJSONPath(nextSP, p, strconv.FormatUint(uint64(vcFirst), 10), false)
					if err != nil {
						return nil, fmt.Errorf("raise ScriptContentPersistent[%d]: %w", idx, err)
					}
					bestUpdated++
				}
				if len(newBest) > 0 {
					curArr, err := jsav.GetJSONPath(nextSP, arrPath)
					if err != nil {
						return nil, fmt.Errorf("read ScriptContentPersistent array: %w", err)
					}
					trimmed := strings.TrimSpace(curArr)
					sep := ","
					if strings.TrimSpace(trimmed[1:len(trimmed)-1]) == "" {
						sep = ""
					}
					joined := trimmed[:len(trimmed)-1] + sep + strings.Join(newBest, ",") + "]"
					nextSP, _, _, err = jsav.EditJSONPath(nextSP, arrPath, joined, false)
					if err != nil {
						return nil, fmt.Errorf("append ScriptContentPersistent entries: %w", err)
					}
					bestAdded = len(newBest)
				}
				existingRepl[BlockScriptPersistent] = nextSP
			}
		}
	}

	// 6. Raise the 5 unlock_racing_* bits (state |= 2) in 0x6df5d2cf / 0x7f587594
	seriesUnlocked, err := raiseUnlockListBitsInRepl(c, existingRepl, raceSeriesUnlockNames, 2)
	if err != nil {
		return nil, err
	}

	return []string{fmt.Sprintf("real races (full line, PS5-tested): +%d/41 races won, %d/6 groups raised, uniqueraceswon=%d (%.2f%% of 30), ContentPools +%d entries (VC+MudClub), ScriptContentPersistent +%d/%d, +%d racing series unlock(s)", newRows, groupsUpdated, cnt, pct32(cnt, 30), poolAdded, bestAdded, bestUpdated, seriesUnlocked)}, nil
}

func raiseUnlockListBitsInRepl(c *jsav.Container, repl map[uint32][]byte, names []string, mask int64) (int, error) {
	want := make(map[uint32]bool, len(names))
	for _, name := range names {
		want[joaat.Hash(name)] = true
	}
	raised := 0
	for _, blkH := range []uint32{BlockUnlockList0, BlockToolsUnlock} {
		uBytes, okB := repl[blkH]
		if !okB {
			uBytes, okB = c.BlockBytes(blkH)
			if !okB {
				continue
			}
		}
		uEnt, _ := c.ResolveBlock(fmt.Sprintf("0x%08x", blkH))
		rawMap, err := decodeRawJSONMap(uBytes)
		if err != nil || rawMap == nil {
			continue
		}
		ubody := jsav.UnwrapBlock(rawMap)
		hashes := extractUint32Data(ubody["$0xc17a88eb"])
		states := extractInt64Data(ubody["$0xd681b464"])
		n := len(hashes)
		if len(states) < n {
			n = len(states)
		}
		changed := false
		for i := 0; i < n; i++ {
			if want[hashes[i]] && (states[i]&mask) != mask {
				states[i] |= mask
				changed = true
				raised++
			}
		}
		if changed {
			p := jsav.ExpandBlockPath(uEnt, uBytes, "$0xd681b464.$data")
			newU, _, _, eErr := jsav.EditJSONPath(uBytes, p, formatInt64ArrayJSON(states), false)
			if eErr != nil {
				return 0, fmt.Errorf("update unlock list 0x%08x: %w", blkH, eErr)
			}
			repl[blkH] = newU
		}
	}
	return raised, nil
}

// readSaveTimestampSec reads the save's real Unix timestamp from ScriptInitialSpawn
// (0xec2a7ce9 -> $0x45a134ec.$0xdee94c27.$0xebeb1c7f), falling back to 1 if absent.
func readSaveTimestampSec(c *jsav.Container) int64 {
	b, ok := c.BlockBytes(BlockInitialSpawn)
	if !ok {
		return 1
	}
	ent, err := c.ResolveBlock(fmt.Sprintf("0x%08x", BlockInitialSpawn))
	if err != nil {
		return 1
	}
	p := jsav.ExpandBlockPath(ent, b, "$0x45a134ec.$0xdee94c27.$0xebeb1c7f")
	raw, err := jsav.GetJSONPath(b, p)
	if err != nil {
		return 1
	}
	v, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || v <= 0 {
		return 1
	}
	return v
}

// Save Garage v1.55.0 (engine/collectibles2.py + engine/gangs.py):
// Eight gang hideouts hold one of the 34 luxury watches; marking a hideout's watch before
// its hideout watch slot (0x0e3a164e under a 0x6112a557 watch label) is taken can soft-lock
// that hideout on PS5. Always leave uncleared hideout watches out of --real-collectibles.
var hideoutWatchPairs = []struct {
	Owner     string
	WatchName string
}{
	{"compoundkoltbowlingalley", "crowex013"},
	{"compoundlapolillanegrafishwarehouse", "crowex009"},
	{"compoundcriminalweaponsexport", "crowex011"},
	{"compoundguardiabrothersdistributioncenter", "blancgiroux011"},
	{"compoundguardiabrothersstagingpoint", "crowex005"},
	{"compoundpttyabandonedcommunitycenter", "novak006"},
	{"compoundpttyhouselockup", "blancgiroux010"},
	{"compoundlapolillanegrasafehouse", "blancgiroux012"},
}

var gangHideoutSlots = [4]uint32{0x1a4b1e08, 0x28c1baf5, 0x76fb5767, 0x8544f3fa}

var gangWatchLabelHashes = map[uint32]bool{
	0x6a3946ae: true, 0x0368ccbe: true, 0xb0f0574a: true, 0x9654ebf3: true, 0xf68c21a0: true, // Crowex Watch
	0xcf04c5b9: true, 0x415c4713: true, 0xee789964: true, // Blanc & Giroux Watch
	0xb92fdddb: true, 0x7966aa6a: true, // Novak Watch
}

// Save Garage v1.55.0: Wyman's Classic Car Collection shell keys (15 unnamed keys in 0xe4fcc5fa).
// Never mark these in collectibles sweeps — doing so breaks Wyman's classic car restoration.
var wymanShellsAll = map[uint32]bool{
	0x19bdda73: true, 0x572e80f9: true, 0x0860b7b9: true, 0x6c6cab75: true, 0xe821aa64: true,
	0x459290fb: true, 0xf6181328: true, 0xd2637ee8: true, 0xa0159a4d: true, 0x50c8c888: true,
	0x33c441b0: true, 0xcefaf090: true, 0x53c7ad65: true, 0xb02ce62e: true, 0xabd9fea9: true,
}

func hideoutWatchTaken(st *statsEditor, owner string) bool {
	o := joaat.Hash(owner)
	const (
		bSlotTaken uint32 = 0x0e3a164e
		bSlotItem  uint32 = 0x6112a557
	)
	for _, q := range gangHideoutSlots {
		item, okI := st.getInt(bSlotItem, q, o)
		if !okI || item == 0 || !gangWatchLabelHashes[uint32(item)] {
			continue
		}
		if taken, okT := st.getBool(bSlotTaken, q, o); okT && taken {
			return true
		}
		if takenI, okTI := st.getInt(bSlotTaken, q, o); okTI && takenI != 0 {
			return true
		}
	}
	return false
}

func heldOutHideoutWatchHashes(st *statsEditor) map[uint32]bool {
	out := make(map[uint32]bool)
	for _, hw := range hideoutWatchPairs {
		if !hideoutWatchTaken(st, hw.Owner) {
			out[joaat.Hash("watch"+hw.WatchName)] = true
		}
	}
	return out
}

// applyRealCollectibles marks the three proven Save Garage collectible categories in
// block 0xe4fcc5fa (12 magazines, 480 collectible cards, 34 luxury watches — holding out
// any uncleared gang hideout watches per Save Garage v1.55.0 so hideouts never soft-lock),
// leaving turnedInCounts and non-zero entries untouched, and updates numcollected + checklist
// percentages (Save Garage engine/collectibles2.py:661-789).
func applyRealCollectibles(c *jsav.Container, st *statsEditor) ([]byte, bool, []string, error) {
	colBytes, ok := c.BlockBytes(BlockCollectibles)
	if !ok {
		return nil, false, nil, fmt.Errorf("collectibles block 0xe4fcc5fa missing")
	}
	colBody, okDec, err := c.DecodeBlock(BlockCollectibles)
	if err != nil || !okDec || colBody == nil {
		return nil, false, nil, fmt.Errorf("decode collectibles block 0xe4fcc5fa: %w", err)
	}
	uTab, okU := colBody[KeyCollUnique].(map[string]any)
	iTab, okI := colBody[KeyCollInfinite].(map[string]any)
	if !okU || !okI {
		return nil, false, nil, fmt.Errorf("collectibles tables missing in 0xe4fcc5fa")
	}

	uKeys := extractUint32Data(uTab[KeyCollKeys])
	uTime := extractInt64Data(uTab[KeyCollTime])
	uFlags := extractInt64Data(uTab[KeyCollFlags])
	if len(uKeys) == 0 || len(uKeys) != len(uTime) || len(uKeys) != len(uFlags) {
		return nil, false, nil, fmt.Errorf("malformed UniqueCollectibles table")
	}

	iKeys := extractUint32Data(iTab[KeyCollKeys])
	iTime := extractInt64Data(iTab[KeyCollTime])
	iFlags := extractInt64Data(iTab[KeyCollFlags])
	iCount := extractInt64Data(iTab[KeyCollCount])
	iTurned := extractInt64Data(iTab[KeyCollTurnedIn])
	if len(iKeys) == 0 || len(iKeys) != len(iTime) || len(iKeys) != len(iFlags) || len(iKeys) != len(iCount) || len(iKeys) != len(iTurned) {
		return nil, false, nil, fmt.Errorf("malformed InfiniteCollectibles table")
	}

	uPos := make(map[uint32]int, len(uKeys))
	for i, k := range uKeys {
		if _, exists := uPos[k]; !exists {
			uPos[k] = i
		}
	}
	iPos := make(map[uint32]int, len(iKeys))
	for i, k := range iKeys {
		if _, exists := iPos[k]; !exists {
			iPos[k] = i
		}
	}

	nowSec := readSaveTimestampSec(c)
	uDirtyTime := make(map[int]string)
	uDirtyFlags := make(map[int]string)
	iDirtyTime := make(map[int]string)
	iDirtyFlags := make(map[int]string)
	iDirtyCount := make(map[int]string)

	const (
		stateDone     int64 = 5
		stateReturned int64 = 7
	)

	heldWatches := heldOutHideoutWatchHashes(st)
	var markedMags, markedWatches, markedCards, heldOutCount int64
	// 1. Proven magazines (11 named + 0xbddb04f2): (timestamp=1, stateFlags=5)
	for _, h := range provenMagazineHashes {
		if wymanShellsAll[h] {
			continue
		}
		idx, ok := uPos[h]
		if !ok {
			continue
		}
		if uFlags[idx] == stateDone || uFlags[idx] == stateReturned {
			continue
		}
		if uTime[idx] != 0 || uFlags[idx] != 0 {
			continue
		}
		uDirtyTime[idx] = "1"
		uDirtyFlags[idx] = "5"
		uTime[idx], uFlags[idx] = 1, stateDone
		markedMags++
	}
	// 2. Proven luxury watches (34, minus any uncleared gang hideout watches): (timestamp=nowSec, stateFlags=5)
	for _, h := range provenWatchHashes {
		if wymanShellsAll[h] {
			continue
		}
		idx, ok := uPos[h]
		if !ok {
			continue
		}
		if uFlags[idx] == stateDone || uFlags[idx] == stateReturned {
			continue
		}
		if heldWatches[h] {
			heldOutCount++
			continue
		}
		if uTime[idx] != 0 || uFlags[idx] != 0 {
			continue
		}
		uDirtyTime[idx] = strconv.FormatInt(nowSec, 10)
		uDirtyFlags[idx] = "5"
		uTime[idx], uFlags[idx] = nowSec, stateDone
		markedWatches++
	}
	// 3. Proven collectible cards (480): (timestamp=nowSec, stateFlags=5, foundCounts=1, turnedInCounts unchanged)
	for _, h := range provenCardHashes {
		if wymanShellsAll[h] {
			continue
		}
		idx, ok := iPos[h]
		if !ok {
			continue
		}
		if iFlags[idx] == stateDone || iFlags[idx] == stateReturned {
			continue
		}
		if iTime[idx] != 0 || iFlags[idx] != 0 || iCount[idx] != 0 || iTurned[idx] != 0 {
			continue
		}
		iDirtyTime[idx] = strconv.FormatInt(nowSec, 10)
		iDirtyFlags[idx] = "5"
		iDirtyCount[idx] = "1"
		iTime[idx], iFlags[idx], iCount[idx] = nowSec, stateDone, 1
		markedCards++
	}

	bTP := joaat.Hash("totalprogressmade")
	if markedMags > 0 {
		if pct, ok := st.getFloat(bTP, "booksandmagazines", nil); ok {
			curVal := int64(math.Round(pct * 30.0 / 100.0))
			st.setFloat(bTP, "booksandmagazines", nil, pct32(curVal+markedMags, 30))
		}
	}
	if markedWatches > 0 {
		if pct, ok := st.getFloat(bTP, "styles", nil); ok {
			curVal := int64(math.Round(pct * 70.0 / 100.0))
			st.setFloat(bTP, "styles", nil, pct32(curVal+markedWatches, 70))
		}
	}
	if nColl := markedCards + markedWatches; nColl > 0 {
		st.addInt("numcollected", "collectibles", nil, nColl)
	}
	if markedCards > 0 {
		st.addInt("numcollected", "collectiblecards", nil, markedCards)
	}
	allCardsFound := true
	for _, h := range provenCardHashes {
		if idx, ok := iPos[h]; !ok || (iFlags[idx] != stateDone && iFlags[idx] != stateReturned) {
			allCardsFound = false
			break
		}
	}
	if allCardsFound {
		st.setFloat(bTP, "soldsportscards", nil, pct32(15, 15))
	}

	heldNote := ""
	if heldOutCount > 0 {
		heldNote = fmt.Sprintf(", held out %d uncleared gang hideout watch(es) for PS5 safety", heldOutCount)
	}
	if len(uDirtyFlags) == 0 && len(iDirtyFlags) == 0 {
		return nil, false, []string{fmt.Sprintf("real collectibles: all safe proven magazines (12), cards (480), and eligible watches already marked%s", heldNote)}, nil
	}

	ent, _ := c.ResolveBlock(fmt.Sprintf("0x%08x", BlockCollectibles))
	nextCol := colBytes
	spliceCol := func(tabKey, colKey string, dirty map[int]string) error {
		if len(dirty) == 0 {
			return nil
		}
		tabMap, _ := colBody[tabKey].(map[string]any)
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
		tab, col string
		dirty    map[int]string
	}{
		{KeyCollUnique, KeyCollTime, uDirtyTime},
		{KeyCollUnique, KeyCollFlags, uDirtyFlags},
		{KeyCollInfinite, KeyCollTime, iDirtyTime},
		{KeyCollInfinite, KeyCollFlags, iDirtyFlags},
		{KeyCollInfinite, KeyCollCount, iDirtyCount},
	} {
		if err := spliceCol(job.tab, job.col, job.dirty); err != nil {
			return nil, false, nil, err
		}
	}

	return nextCol, true, []string{fmt.Sprintf("real collectibles: marked +%d magazines, +%d cards, +%d watches in 0xe4fcc5fa (turnedInCounts preserved%s)", markedMags, markedCards, markedWatches, heldNote)}, nil
}

// applyRealDrones completes all 14 Top Fun Drone venues x 3 routes (42 time trials),
// updates per-venue routescompleted + droneracesfound + droneracesroutescompleted +
// totalprogressmade.droneracesroutescompleted, and sets bit 2 (state |= 2) on all 14
// drone venue fee unlock entries in 0x6df5d2cf / 0x7f587594 (Save Garage 1.49.0
// engine/activities2.py:1025-1045, 1064-1100; PS5-tested).
func applyRealDrones(c *jsav.Container, st *statsEditor, existingRepl map[uint32][]byte) ([]string, error) {
	routes := []string{"routea", "routeb", "routec"}
	newVenues := 0
	newRoutes := 0
	for _, v := range droneVenues {
		if f, ok := st.getBool("found", uint32(0), v); ok && !f {
			st.setBool("found", uint32(0), v, true)
			newVenues++
		}
		var vDone int64
		for _, r := range routes {
			if cs, ok := st.getInt("completionstate", r, v); ok {
				if cs == 0 {
					st.setInt("completionstate", r, v, 1)
					newRoutes++
					vDone++
				} else {
					vDone++
				}
			}
			st.raiseToInt("attempts", r, v, 1)
		}
		st.raiseToInt("routescompleted", uint32(0), v, vDone)
	}
	var venuesFound, totalDone int64
	for _, v := range droneVenues {
		if f, ok := st.getBool("found", uint32(0), v); ok && f {
			venuesFound++
		}
		for _, r := range routes {
			if cs, ok := st.getInt("completionstate", r, v); ok && cs != 0 {
				totalDone++
			}
		}
	}
	if totalDone == 0 {
		return nil, fmt.Errorf("no Top Fun Drone completionstate rows found in stats block")
	}
	st.raiseToInt("droneracesfound", uint32(0), nil, venuesFound)
	st.raiseToInt("droneracesroutescompleted", uint32(0), nil, totalDone)
	cnt, _ := st.getInt("droneracesroutescompleted", uint32(0), nil)
	st.setFloat("totalprogressmade", "droneracesroutescompleted", nil, pct32(cnt, 42))

	// Raise all 14 venue fee unlock entries (state |= 2) in 0x6df5d2cf / 0x7f587594
	feesUnlocked, err := raiseUnlockListBitsInRepl(c, existingRepl, droneFeeUnlockNames, 2)
	if err != nil {
		return nil, err
	}

	return []string{fmt.Sprintf("real drones (Top Fun): +%d routes (+%d venues), total=%d/42 (%.2f%%), +%d venue fee unlock(s) set", newRoutes, newVenues, cnt, pct32(cnt, 42), feesUnlocked)}, nil
}

// applyRealHoops completes all 100 basketball hoops (hoopfound/hoopscored + all-locations &
// 5 county counters 49/18/14/14/5), writes (1, 5) in 0xe4fcc5fa UniqueCollectibles for
// newly scored (0, 0) rows, raises the PS5-tested shot-stat floor (timesscored.basketball,
// timesscored.basketballshot, streakbest.basketballscore >= 1), and ticks the Eris challenge
// (challengescompleted.basketball = true) when all 100 hoops are scored
// (Save Garage 1.49.0 engine/hoops.py:215-336; PS5-tested).
func applyRealHoops(c *jsav.Container, st *statsEditor, colBytesOverride []byte) ([]byte, bool, []string, error) {
	const (
		nHoops  = 100
		for100  = 90
		allQual = "basketballhoopalllocations"
	)
	var newFound, newScored []int
	present := 0
	for n := 0; n < nHoops; n++ {
		name := fmt.Sprintf("basketballhoop%d", n)
		if v, ok := st.getBool("hoopfound", name, nil); ok {
			present++
			if !v {
				newFound = append(newFound, n)
			}
		}
		if v, ok := st.getBool("hoopscored", name, nil); ok && !v {
			newScored = append(newScored, n)
		}
	}
	if present == 0 {
		return nil, false, nil, fmt.Errorf("no basketball hoop stats found in stats block")
	}

	applyKind := func(kind string, nums []int) {
		if len(nums) == 0 {
			return
		}
		byCounty := make(map[string]int64)
		for _, n := range nums {
			st.setBool(kind, fmt.Sprintf("basketballhoop%d", n), nil, true)
			if cq := hoopCountyByNum[n]; cq != "" {
				byCounty[cq]++
			}
		}
		st.addInt(kind, allQual, nil, int64(len(nums)))
		counties := make([]string, 0, len(byCounty))
		for cq := range byCounty {
			counties = append(counties, cq)
		}
		sort.Strings(counties)
		for _, cq := range counties {
			st.addInt(kind, cq, nil, byCounty[cq])
		}
	}
	applyKind("hoopfound", newFound)
	applyKind("hoopscored", newScored)

	if len(newScored) > 0 {
		if scoredAll, ok := st.getInt("hoopscored", allQual, nil); ok {
			st.setFloat("totalprogressmade", allQual, nil, pct32(scoredAll, for100))
		}
	}

	var totalScored int64
	for n := 0; n < nHoops; n++ {
		if v, ok := st.getBool("hoopscored", fmt.Sprintf("basketballhoop%d", n), nil); ok && v {
			totalScored++
		}
	}

	// Save Garage 1.49.0 scoring floor & Eris challenge (runs even on Apply-again when hoops were already marked)
	shotsRaised := int64(0)
	if totalScored > 0 {
		shots, okS := st.getInt("timesscored", "basketball", nil)
		jump, okJ := st.getInt("timesscored", "basketballshot", nil)
		if okS && okJ && shots < totalScored {
			add := totalScored - shots
			st.setInt("timesscored", "basketball", nil, shots+add)
			st.setInt("timesscored", "basketballshot", nil, jump+add)
			shotsRaised = add
		}
		st.raiseToInt("streakbest", "basketballscore", nil, 1)
	}
	erisTicked := false
	if totalScored >= nHoops {
		if cur, ok := st.getBool("challengescompleted", "basketball", nil); ok && !cur {
			st.setBool("challengescompleted", "basketball", nil, true)
			erisTicked = true
		}
	}

	// Update 0xe4fcc5fa UniqueCollectibles (1, 5) for newly scored hoops currently at (0, 0)
	colBytes := colBytesOverride
	if colBytes == nil {
		var ok bool
		colBytes, ok = c.BlockBytes(BlockCollectibles)
		if !ok {
			return nil, false, nil, fmt.Errorf("collectibles block 0xe4fcc5fa missing")
		}
	}
	ent, err := c.ResolveBlock(fmt.Sprintf("0x%08x", BlockCollectibles))
	if err != nil {
		return nil, false, nil, fmt.Errorf("resolve collectibles block 0xe4fcc5fa: %w", err)
	}
	uPath := jsav.ExpandBlockPath(ent, colBytes, KeyCollUnique)
	uRaw, err := jsav.GetJSONPath(colBytes, uPath)
	if err != nil {
		return nil, false, nil, fmt.Errorf("read UniqueCollectibles in 0xe4fcc5fa: %w", err)
	}
	var uTab map[string]any
	if err := json.Unmarshal([]byte(uRaw), &uTab); err != nil {
		return nil, false, nil, fmt.Errorf("parse UniqueCollectibles: %w", err)
	}
	uKeys := extractUint32Data(uTab[KeyCollKeys])
	uTime := extractInt64Data(uTab[KeyCollTime])
	uFlags := extractInt64Data(uTab[KeyCollFlags])
	if len(uKeys) == 0 || len(uKeys) != len(uTime) || len(uKeys) != len(uFlags) {
		return nil, false, nil, fmt.Errorf("malformed UniqueCollectibles table in 0xe4fcc5fa")
	}
	uPos := make(map[uint32]int, len(uKeys))
	for i, k := range uKeys {
		if _, exists := uPos[k]; !exists {
			uPos[k] = i
		}
	}

	uDirtyTime := make(map[int]string)
	uDirtyFlags := make(map[int]string)
	for _, n := range newScored {
		h := joaat.Hash(fmt.Sprintf("basketballhoop%d", n))
		idx, ok := uPos[h]
		if !ok {
			continue
		}
		if uTime[idx] == 1 && uFlags[idx] == 5 {
			continue
		}
		if uTime[idx] != 0 || uFlags[idx] != 0 {
			continue
		}
		uDirtyTime[idx] = "1"
		uDirtyFlags[idx] = "5"
	}

	nextCol := colBytes
	colChanged := false
	if len(uDirtyFlags) > 0 {
		spliceCol := func(colKey string, dirty map[int]string) error {
			rel := KeyCollUnique + "." + colKey
			if _, isMap := uTab[colKey].(map[string]any); isMap {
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
		if err := spliceCol(KeyCollTime, uDirtyTime); err != nil {
			return nil, false, nil, err
		}
		if err := spliceCol(KeyCollFlags, uDirtyFlags); err != nil {
			return nil, false, nil, err
		}
		colChanged = true
	}

	erisNote := "already complete"
	if erisTicked {
		erisNote = "ticked true"
	}
	return nextCol, colChanged, []string{fmt.Sprintf("real hoops (basketball): +%d found, +%d scored (%d/100 across 5 counties, 0xe4fcc5fa +%d, shots floor +%d, Eris challenge %s)", len(newFound), len(newScored), totalScored, len(uDirtyFlags), shotsRaised, erisNote)}, nil
}

// EditRealCompletion applies one or more real game completion modules (stunts, robberies,
// Hit 'n' Run VC races, proven collectibles, Top Fun drones, basketball hoops) and recomputes
// the overall 100% completion float in exact game float32 screen order so the game persists
// the progress on next save.
func EditRealCompletion(raw []byte, opts RealCompletionOptions) ([]byte, []string, error) {
	if !opts.Stunts && !opts.Robberies && !opts.Races && !opts.RacesFull && !opts.Collectibles && !opts.Drones && !opts.Hoops && !opts.Extras {
		return nil, nil, fmt.Errorf("no real completion option selected")
	}
	c, err := jsav.Parse(raw)
	if err != nil {
		return nil, nil, err
	}
	st, err := newStatsEditor(c)
	if err != nil {
		return nil, nil, err
	}
	replacements := make(map[uint32][]byte)
	var actions []string

	if opts.Stunts {
		acts, err := applyRealStunts(st)
		if err != nil {
			return nil, nil, err
		}
		actions = append(actions, acts...)
	}
	if opts.Robberies {
		b, changed, acts, err := applyRealRobberies(c, st)
		if err != nil {
			return nil, nil, err
		}
		if changed {
			replacements[BlockDiscovery] = b
		}
		actions = append(actions, acts...)
	}
	if opts.RacesFull {
		acts, err := applyRealRacesFull(c, st, replacements)
		if err != nil {
			return nil, nil, err
		}
		actions = append(actions, acts...)
	} else if opts.Races {
		raceRepl, acts, err := applyRealRaces(c, st, opts.SkipMissingVCPool)
		if err != nil {
			return nil, nil, err
		}
		for k, v := range raceRepl {
			replacements[k] = v
		}
		actions = append(actions, acts...)
	}
	if opts.Collectibles {
		b, changed, acts, err := applyRealCollectibles(c, st)
		if err != nil {
			return nil, nil, err
		}
		if changed {
			replacements[BlockCollectibles] = b
		}
		actions = append(actions, acts...)
	}
	if opts.Drones {
		acts, err := applyRealDrones(c, st, replacements)
		if err != nil {
			return nil, nil, err
		}
		actions = append(actions, acts...)
	}
	if opts.Hoops {
		b, changed, acts, err := applyRealHoops(c, st, replacements[BlockCollectibles])
		if err != nil {
			return nil, nil, err
		}
		if changed {
			replacements[BlockCollectibles] = b
		}
		actions = append(actions, acts...)
		// Complete confirmed Hoop county map categories in Discovery 0x940e954d (Save Garage 1.49.0 hoops.py:_complete_map)
		if dOut, dChg, dActs, dErr := completeDiscoveryCategoriesInBlock(c, replacements[BlockDiscovery], allHoopDiscoveryCats); dErr == nil && dChg {
			replacements[BlockDiscovery] = dOut
			actions = append(actions, dActs...)
		}
	}
	if opts.Extras {
		cOut, cChg, dOut, dChg, acts, err := applyRealExtras(c, st, replacements[BlockCollectibles], replacements[BlockDiscovery])
		if err != nil {
			return nil, nil, err
		}
		if cChg {
			replacements[BlockCollectibles] = cOut
		}
		if dChg {
			replacements[BlockDiscovery] = dOut
		}
		actions = append(actions, acts...)
	}

	if oldOv, newOv, ok := st.refreshOverall(); ok && oldOv != newOv {
		actions = append(actions, fmt.Sprintf("recomputed 100%% overall completion: %.6f -> %.6f", oldOv, newOv))
	}

	// X3: Mirror moved integer stats into incomplete challenge trackers in 0x3000010d
	// (Save Garage 1.49.0 engine/activities2.py:1104-1125 `mirror_trackers`).
	if moved := st.movedIntStats(); len(moved) > 0 {
		if chBytes, chChanged, chActs, chErr := mirrorChallengeTrackers(c, moved); chErr != nil {
			return nil, nil, chErr
		} else if chChanged {
			replacements[BlockChallenges] = chBytes
			actions = append(actions, chActs...)
		}
	}

	if stBytes, changed, err := st.writeBlock(c); err != nil {
		return nil, nil, err
	} else if changed {
		replacements[BlockStats] = stBytes
	}

	if len(replacements) == 0 {
		return raw, actions, nil
	}
	rebuilt, err := c.ReplaceBlocks(replacements)
	if err != nil {
		return nil, nil, err
	}
	if bytes.Equal(rebuilt, raw) {
		return raw, actions, nil
	}
	return rebuilt, actions, nil
}

// Case-sensitive RAGE struct field JOAAT keys in Challenges block 0x3000010d
// (verified against Save Garage 1.49.0 engine/challenges.py:102-105 & real PS5 SARC0006).
const (
	keyChallengeSets   = "$0x0d01aa6b" // savedChallengeSets
	keyChallengeSetID  = "$0xe3232852" // challengeSetId
	keyChallengeList   = "$0x272d68ad" // savedChallenges
	keyChallengeParam  = "$0xb7440b46" // pSaveParam
	keyChallengeID     = "$0xb96168ee" // challengeId
	keyChallengeDone   = "$0x5b6d61b8" // isComplete
	keyChallengeScore  = "$0x7f35e4f5" // score
	keyChallengeSource = "$0x371c022c" // sourceId
	keyChallengeSub    = "$0xa0f018c6" // saveParams
	keyChallengeBase   = "$0xf489d8ba" // BaseId
	keyChallengeItem   = "$0xf50c1b43" // ItemId
	keyChallengeScope  = "$0x24d122e8" // Scope
)

func parseChallengeHexField(v any) (uint32, bool) {
	switch x := v.(type) {
	case map[string]any:
		if ds, ok := x["$data"].(string); ok {
			if h, err := joaat.ParseHash(ds); err == nil {
				return h, true
			}
		}
	case string:
		if h, err := joaat.ParseHash(x); err == nil {
			return h, true
		}
	default:
		if u, ok := asUint32(v); ok {
			return u, true
		}
	}
	return 0, false
}

// mirrorChallengeTrackers updates incomplete challenge trackers in Challenges block 0x3000010d
// whose pSaveParam (or saveParams sub-parameter) references a moved integer stat row
// {BaseId, ItemId, Scope} and whose current score equals the stat's old value.
// Matches Save Garage 1.49.0 engine/activities2.py:1104-1125 `mirror_trackers`.
func mirrorChallengeTrackers(c *jsav.Container, moved map[statKey][2]int64) ([]byte, bool, []string, error) {
	if len(moved) == 0 {
		return nil, false, nil, nil
	}
	blkBytes, ok := c.BlockBytes(BlockChallenges)
	if !ok {
		return nil, false, nil, nil
	}
	body, okDec, err := c.DecodeBlock(BlockChallenges)
	if err != nil || !okDec || body == nil {
		return nil, false, nil, nil
	}
	ent, err := c.ResolveBlock(fmt.Sprintf("0x%08x", BlockChallenges))
	if err != nil {
		return nil, false, nil, nil
	}

	kSets := keyChallengeSets
	kSetID := keyChallengeSetID
	kList := keyChallengeList
	kParam := keyChallengeParam
	kID := keyChallengeID
	kDone := keyChallengeDone
	kScore := keyChallengeScore
	kSrc := keyChallengeSource
	kSub := keyChallengeSub
	kBase := keyChallengeBase
	kItem := keyChallengeItem
	kScope := keyChallengeScope

	sets, ok := body[kSets].([]any)
	if !ok || len(sets) == 0 {
		return nil, false, nil, nil
	}

	type scorePatch struct {
		relPath string
		chalID  uint32
		setID   uint32
		oldVal  int64
		newVal  int64
	}
	var patches []scorePatch

	var walkParam func(node any, relPath string, chalID, setID uint32)
	walkParam = func(node any, relPath string, chalID, setID uint32) {
		m, ok := node.(map[string]any)
		if !ok {
			return
		}
		if subs, okS := m[kSub].([]any); okS {
			for j, sub := range subs {
				walkParam(sub, fmt.Sprintf("%s.%s.%d", relPath, kSub, j), chalID, setID)
			}
		}
		scoreVal, hasScore := m[kScore]
		srcMap, hasSrc := m[kSrc].(map[string]any)
		if !hasScore || !hasSrc {
			return
		}
		// Skip bool sub-conditions and non-integer float scores (matches Save Garage)
		if _, isBool := scoreVal.(bool); isBool {
			return
		}
		baseH, okB := parseChallengeHexField(srcMap[kBase])
		itemH, okI := parseChallengeHexField(srcMap[kItem])
		scopeH, okO := parseChallengeHexField(srcMap[kScope])
		if !okB || !okI || !okO {
			return
		}
		delta, okM := moved[statKey{base: baseH, qual: itemH, owner: scopeH}]
		if !okM {
			return
		}
		patches = append(patches, scorePatch{
			relPath: relPath + "." + kScore,
			chalID:  chalID,
			setID:   setID,
			oldVal:  delta[0],
			newVal:  delta[1],
		})
	}

	for si, rawSet := range sets {
		sm, ok := rawSet.(map[string]any)
		if !ok {
			continue
		}
		setID, _ := parseChallengeHexField(sm[kSetID])
		chals, ok := sm[kList].([]any)
		if !ok {
			continue
		}
		for ri, rawRec := range chals {
			rm, ok := rawRec.(map[string]any)
			if !ok {
				continue
			}
			if done, okD := rm[kDone].(bool); okD && done {
				continue
			}
			chalID, _ := parseChallengeHexField(rm[kID])
			walkParam(rm[kParam], fmt.Sprintf("%s.%d.%s.%d.%s", kSets, si, kList, ri, kParam), chalID, setID)
		}
	}

	if len(patches) == 0 {
		return nil, false, nil, nil
	}

	cur := blkBytes
	changed := false
	var actions []string
	for _, p := range patches {
		fullPath := jsav.ExpandBlockPath(ent, cur, p.relPath)
		rawTok, err := jsav.GetJSONPath(cur, fullPath)
		if err != nil {
			continue
		}
		trimmed := strings.TrimSpace(rawTok)
		// Require exact integer token equal to the stat's old value
		if trimmed != strconv.FormatInt(p.oldVal, 10) {
			continue
		}
		next, _, _, err := jsav.EditJSONPath(cur, fullPath, strconv.FormatInt(p.newVal, 10), false)
		if err != nil {
			return nil, false, nil, fmt.Errorf("mirror challenge tracker 0x%08x score: %w", p.chalID, err)
		}
		cur = next
		changed = true
		actions = append(actions, fmt.Sprintf("mirrored challenge tracker 0x%08x (set 0x%08x) score: %d -> %d", p.chalID, p.setID, p.oldVal, p.newVal))
	}
	return cur, changed, actions, nil
}
