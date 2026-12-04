package gta6

import (
	"fmt"
	"math"

	"gta6-save-cli/internal/jsav"
)

// CompletionEdit specifies optional overall and story completion percentage updates (0..100).
type CompletionEdit struct {
	OverallPercent *float64
	StoryPercent   *float64
}

// EditCompletion surgically updates overall and/or story completion floats inside Stats 0x0635cbd9.
func EditCompletion(raw []byte, req CompletionEdit) ([]byte, []string, error) {
	c, err := jsav.Parse(raw)
	if err != nil {
		return nil, nil, err
	}
	st, ok, err := c.DecodeBlock(BlockStats)
	if err != nil || !ok || st == nil {
		return nil, nil, fmt.Errorf("stats block 0x0635cbd9 missing")
	}
	baseTbl := extractUint32Data(st["$0x50983a95"])
	qualTbl := extractUint32Data(st["$0x592f1d24"])
	fg, ok := st["$0x0d49085d"].(map[string]any)
	if !ok {
		return nil, nil, fmt.Errorf("stats float group $0x0d49085d missing")
	}
	bIdx := extractInt64Data(fg["$0x92f37a48"])
	qIdx := extractInt64Data(fg["$0x4d20ff5b"])
	vals := extractFloat64Data(fg["$0x450ce2f0"])
	n := min3(len(vals), len(bIdx), len(qIdx))

	if req.OverallPercent != nil {
		v := *req.OverallPercent
		if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || v > 100 {
			return nil, nil, fmt.Errorf("overall completion %v out of bounds 0..100", v)
		}
	}
	if req.StoryPercent != nil {
		v := *req.StoryPercent
		if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || v > 100 {
			return nil, nil, fmt.Errorf("story completion %v out of bounds 0..100", v)
		}
	}

	// G15: Support both {"$content":"float_array","$data":[...]} AND plain JSON arrays for $0x450ce2f0.
	_, isPlainArr := fg["$0x450ce2f0"].([]any)
	valPathPrefix := "$0x0d49085d.$0x450ce2f0.$data"
	if isPlainArr {
		valPathPrefix = "$0x0d49085d.$0x450ce2f0"
	}

	blkBytes, _ := c.BlockBytes(BlockStats)
	ent, _ := c.ResolveBlock(fmt.Sprintf("0x%08x", BlockStats))
	cur := blkBytes
	var actions []string

	for i := 0; i < n; i++ {
		bi, qi := bIdx[i], qIdx[i]
		if bi < 0 || int(bi) >= len(baseTbl) || qi < 0 || int(qi) >= len(qualTbl) {
			continue
		}
		if baseTbl[bi] != StatTotalProgress {
			continue
		}
		if qualTbl[qi] == QualOverall && req.OverallPercent != nil {
			v := *req.OverallPercent
			p := jsav.ExpandBlockPath(ent, cur, fmt.Sprintf("%s.%d", valPathPrefix, i))
			cur, _, _, err = jsav.EditJSONPath(cur, p, formatFloat6(v), false)
			if err != nil {
				return nil, nil, err
			}
			actions = append(actions, fmt.Sprintf("100%% COMPLETION %.2f%% -> %.2f%%", vals[i], v))
		}
		if qualTbl[qi] == QualStory && req.StoryPercent != nil {
			v := *req.StoryPercent
			p := jsav.ExpandBlockPath(ent, cur, fmt.Sprintf("%s.%d", valPathPrefix, i))
			cur, _, _, err = jsav.EditJSONPath(cur, p, formatFloat6(v), false)
			if err != nil {
				return nil, nil, err
			}
			actions = append(actions, fmt.Sprintf("STORY COMPLETION %.2f%% -> %.2f%%", vals[i], v))
		}
	}

	if len(actions) == 0 {
		return raw, actions, nil
	}
	rebuilt, err := c.ReplaceBlocks(map[uint32][]byte{BlockStats: cur})
	if err != nil {
		return nil, nil, err
	}
	return rebuilt, actions, nil
}
