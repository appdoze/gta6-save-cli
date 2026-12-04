package gta6

import (
	"fmt"
	"strings"

	"gta6-save-cli/internal/joaat"
	"gta6-save-cli/internal/jsav"
)

// PS5-tested Save Garage 1.48 tracker-removal mission unlock constants
// (NotHGM/save-garage engine/garagetracker.py:42-51, GPL-3.0).
const (
	trackerMissionTaskHash    uint32 = 0xe3d0f7e5 // "¡Dale Mamba!", Randy's optional mission (cti_show_links)
	trackerUnlockSetHash      uint32 = 0x74113c00 // set to 15 in 0x6df5d2cf
	trackerUnlockOrHash       uint32 = 0x143011d4 // OR with bit 2 in 0x6df5d2cf
	trackerAmbientContactHash uint32 = 0x7915dfdf // showroomcontact entry in 0x86572177 -> $0xf0bdb803
	trackerAmbientBit         int64  = 0x40       // OR into $0x4b621302
)

var trackerSCPBools = []string{"0x1b81b212", "0x247feca8"}

// UnlockTrackerRemoval implements Save Garage 1.48's PS5-tested tracker-removal unlock
// (NotHGM/save-garage engine/garagetracker.py, tested on PS5 4 Dec 2026):
//  1. If Randy's mission "¡Dale Mamba!" (0xe3d0f7e5) is already recorded in ScriptGameCompletion (0x5299e475),
//     leaves the save untouched.
//  2. In CodeSaveBlocks 0x6df5d2cf: sets 0x74113c00 = 15 and ORs 0x143011d4 |= 2.
//  3. In ScriptAmbientObjective (0x86572177 -> $0x45a134ec.$0xf0bdb803): finds entry $0xe30a73b2 == 0x7915dfdf
//     (refusing if the save is too early, before Randy is met) and ORs $0x4b621302 |= 0x40.
//  4. In ScriptContentPersistent (0xc5c89169 -> $0x45a134ec.$0x7e28a2a9): sets 0x1b81b212 and 0x247feca8 to true
//     (updating in place or appending at the end in exact game order).
func UnlockTrackerRemoval(raw []byte) ([]byte, []string, error) {
	c, err := jsav.Parse(raw)
	if err != nil {
		return nil, nil, err
	}

	// 1. Check ScriptGameCompletion (0x5299e475) for task 0xe3d0f7e5
	if gcBody, okGC, _ := c.DecodeBlock(BlockGameCompletion); okGC && gcBody != nil {
		if inner, okI := gcBody["$0x45a134ec"].(map[string]any); okI {
			if recs, okR := inner["$0x7ed0c5af"].([]any); okR {
				for _, rawR := range recs {
					rm, okM := rawR.(map[string]any)
					if !okM {
						continue
					}
					if h, okH := parseTypedHash(rm["$0xea0ddfb4"]); okH && h == trackerMissionTaskHash {
						return raw, []string{"tracker removal already unlocked by the game (mission 0xe3d0f7e5 already completed)"}, nil
					}
				}
			}
		}
	}

	// 2. Validate & prepare BlockUnlockList0 (0x6df5d2cf)
	uBytes, hasU := c.BlockBytes(BlockUnlockList0)
	uBody, okU, uErr := c.DecodeBlock(BlockUnlockList0)
	if !hasU || !okU || uErr != nil || uBody == nil {
		return nil, nil, fmt.Errorf("unlock list block 0x6df5d2cf missing or unreadable (tracker_layout)")
	}
	uHashes := extractUint32Data(uBody["$0xc17a88eb"])
	uStates := extractInt64Data(uBody["$0xd681b464"])
	if len(uHashes) == 0 || len(uHashes) != len(uStates) {
		return nil, nil, fmt.Errorf("unlock list block 0x6df5d2cf array length mismatch (tracker_layout)")
	}
	idxSet, idxOr := -1, -1
	for i, h := range uHashes {
		if h == trackerUnlockSetHash {
			if idxSet >= 0 {
				return nil, nil, fmt.Errorf("duplicate unlock hash 0x%08x in 0x6df5d2cf (tracker_layout)", h)
			}
			idxSet = i
		}
		if h == trackerUnlockOrHash {
			if idxOr >= 0 {
				return nil, nil, fmt.Errorf("duplicate unlock hash 0x%08x in 0x6df5d2cf (tracker_layout)", h)
			}
			idxOr = i
		}
	}
	if idxSet < 0 || idxOr < 0 {
		return nil, nil, fmt.Errorf("required tracker unlock IDs (0x74113c00, 0x143011d4) missing from 0x6df5d2cf (tracker_layout)")
	}

	// 3. Validate & prepare ScriptAmbientObjective (0x86572177)
	aoBytes, hasAO := c.BlockBytes(BlockAmbientObjective)
	aoBody, okAO, aoErr := c.DecodeBlock(BlockAmbientObjective)
	if !hasAO || !okAO || aoErr != nil || aoBody == nil {
		return nil, nil, fmt.Errorf("ScriptAmbientObjective block 0x86572177 missing (tracker_layout)")
	}
	aoWrap, okAOW := aoBody["$0x45a134ec"].(map[string]any)
	if !okAOW {
		return nil, nil, fmt.Errorf("ScriptAmbientObjective 0x86572177 missing $0x45a134ec (tracker_layout)")
	}
	aoList, okAOL := aoWrap["$0xf0bdb803"].([]any)
	if !okAOL {
		return nil, nil, fmt.Errorf("save is too early for tracker removal (showroom contact 0x7915dfdf not in save yet — progress past Chapter 1; tracker_too_early)")
	}
	aoIdx := -1
	var aoOldVal int64
	for i, rawE := range aoList {
		em, okE := rawE.(map[string]any)
		if !okE {
			return nil, nil, fmt.Errorf("malformed showroomcontact entry in 0x86572177 (tracker_layout)")
		}
		h, okH := parseTypedHash(em["$0xe30a73b2"])
		if !okH {
			continue
		}
		if h == trackerAmbientContactHash {
			if aoIdx >= 0 {
				return nil, nil, fmt.Errorf("duplicate showroomcontact 0x7915dfdf in 0x86572177 (tracker_layout)")
			}
			v, okV := asInt64(em["$0x4b621302"])
			if !okV {
				return nil, nil, fmt.Errorf("showroomcontact 0x7915dfdf missing int $0x4b621302 (tracker_layout)")
			}
			aoIdx = i
			aoOldVal = v
		}
	}
	if aoIdx < 0 {
		return nil, nil, fmt.Errorf("save is too early for tracker removal (showroom contact 0x7915dfdf not in save yet — progress past Chapter 1; tracker_too_early)")
	}

	// 4. Validate & prepare ScriptContentPersistent (0xc5c89169)
	scpBytes, hasSCP := c.BlockBytes(BlockContentPersistent)
	scpBody, okSCP, scpErr := c.DecodeBlock(BlockContentPersistent)
	if !hasSCP || !okSCP || scpErr != nil || scpBody == nil {
		return nil, nil, fmt.Errorf("ScriptContentPersistent block 0xc5c89169 missing (tracker_layout)")
	}
	scpWrap, okSW := scpBody["$0x45a134ec"].(map[string]any)
	if !okSW {
		return nil, nil, fmt.Errorf("ScriptContentPersistent 0xc5c89169 missing $0x45a134ec (tracker_layout)")
	}
	scpList, okSL := scpWrap["$0x7e28a2a9"].([]any)
	if !okSL {
		return nil, nil, fmt.Errorf("ScriptContentPersistent 0xc5c89169 missing bool list $0x7e28a2a9 (tracker_layout)")
	}
	scpIdxByHash := map[string]int{}
	scpValByHash := map[string]bool{}
	for i, rawE := range scpList {
		em, okE := rawE.(map[string]any)
		if !okE {
			return nil, nil, fmt.Errorf("malformed bool entry in 0xc5c89169 (tracker_layout)")
		}
		h, okH := parseTypedHash(em["$0x6098a50e"])
		if !okH {
			continue
		}
		hs := joaat.FormatHex(h)
		for _, want := range trackerSCPBools {
			if strings.EqualFold(hs, want) {
				if _, dup := scpIdxByHash[want]; dup {
					return nil, nil, fmt.Errorf("duplicate bool %s in 0xc5c89169 (tracker_layout)", want)
				}
				bv, okB := em["$0xf4e53011"].(bool)
				if !okB {
					return nil, nil, fmt.Errorf("bool %s in 0xc5c89169 is not boolean (tracker_layout)", want)
				}
				scpIdxByHash[want] = i
				scpValByHash[want] = bv
			}
		}
	}

	replacements := map[uint32][]byte{}
	var actions []string

	// Apply (1): 0x6df5d2cf unlock states
	uChanged := false
	if uStates[idxSet] != 15 {
		old := uStates[idxSet]
		uStates[idxSet] = 15
		uChanged = true
		actions = append(actions, fmt.Sprintf("unlock 0x6df5d2cf[0x74113c00]: %d -> 15", old))
	}
	if (uStates[idxOr] & 2) != 2 {
		old := uStates[idxOr]
		uStates[idxOr] = old | 2
		uChanged = true
		actions = append(actions, fmt.Sprintf("unlock 0x6df5d2cf[0x143011d4]: %d -> %d", old, uStates[idxOr]))
	}
	if uChanged {
		uEnt, _ := c.ResolveBlock(fmt.Sprintf("0x%08x", BlockUnlockList0))
		p := jsav.ExpandBlockPath(uEnt, uBytes, "$0xd681b464.$data")
		newU, _, _, eErr := jsav.EditJSONPath(uBytes, p, formatInt64ArrayJSON(uStates), false)
		if eErr != nil {
			return nil, nil, fmt.Errorf("update 0x6df5d2cf: %w", eErr)
		}
		replacements[BlockUnlockList0] = newU
	}

	// Apply (2): 0x86572177 showroomcontact bit 0x40
	if (aoOldVal & trackerAmbientBit) != trackerAmbientBit {
		aoNewVal := aoOldVal | trackerAmbientBit
		aoEnt, _ := c.ResolveBlock(fmt.Sprintf("0x%08x", BlockAmbientObjective))
		p := jsav.ExpandBlockPath(aoEnt, aoBytes, fmt.Sprintf("$0x45a134ec.$0xf0bdb803.%d.$0x4b621302", aoIdx))
		newAO, _, _, eErr := jsav.EditJSONPath(aoBytes, p, fmt.Sprintf("%d", aoNewVal), false)
		if eErr != nil {
			return nil, nil, fmt.Errorf("update 0x86572177 showroomcontact: %w", eErr)
		}
		replacements[BlockAmbientObjective] = newAO
		actions = append(actions, fmt.Sprintf("ScriptAmbientObjective 0x86572177[0x7915dfdf]: %d -> %d", aoOldVal, aoNewVal))
	}

	// Apply (3): 0xc5c89169 bools 0x1b81b212 and 0x247feca8
	curSCP := scpBytes
	scpEnt, _ := c.ResolveBlock(fmt.Sprintf("0x%08x", BlockContentPersistent))
	var toAppend []string
	scpChanged := false
	for _, want := range trackerSCPBools {
		if idx, exists := scpIdxByHash[want]; exists {
			if !scpValByHash[want] {
				p := jsav.ExpandBlockPath(scpEnt, curSCP, fmt.Sprintf("$0x45a134ec.$0x7e28a2a9.%d.$0xf4e53011", idx))
				nextSCP, _, _, eErr := jsav.EditJSONPath(curSCP, p, "true", false)
				if eErr != nil {
					return nil, nil, fmt.Errorf("update 0xc5c89169 bool %s: %w", want, eErr)
				}
				curSCP = nextSCP
				scpChanged = true
				actions = append(actions, fmt.Sprintf("ScriptContentPersistent 0xc5c89169[%s]: false -> true", want))
			}
		} else {
			toAppend = append(toAppend, want)
		}
	}
	if len(toAppend) > 0 {
		// Splice new bool entries directly before the closing ']' of $0x7e28a2a9 (byte-exact, matching garagetracker.py:233-235)
		listPath := jsav.ExpandBlockPath(scpEnt, curSCP, "$0x45a134ec.$0x7e28a2a9")
		listSpan, sErr := jsav.FindJSONValueSpan(curSCP, listPath)
		if sErr != nil || listSpan.End <= listSpan.Start || curSCP[listSpan.End-1] != ']' {
			return nil, nil, fmt.Errorf("locate $0x7e28a2a9 array span in 0xc5c89169: %w", sErr)
		}
		var sb strings.Builder
		for i, want := range toAppend {
			if len(scpList) > 0 || i > 0 {
				sb.WriteByte(',')
			}
			fmt.Fprintf(&sb, `{"$0x6098a50e":{"$data":"%s"},"$0xf4e53011":true}`, want)
			actions = append(actions, fmt.Sprintf("ScriptContentPersistent 0xc5c89169[%s]: appended true", want))
		}
		insertAt := listSpan.End - 1
		nextSCP := make([]byte, 0, len(curSCP)+sb.Len())
		nextSCP = append(nextSCP, curSCP[:insertAt]...)
		nextSCP = append(nextSCP, sb.String()...)
		nextSCP = append(nextSCP, curSCP[insertAt:]...)
		curSCP = nextSCP
		scpChanged = true
	}
	if scpChanged {
		replacements[BlockContentPersistent] = curSCP
	}

	if len(replacements) == 0 {
		return raw, []string{"tracker removal already unlocked (no changes needed)"}, nil
	}
	rebuilt, err := c.ReplaceBlocks(replacements)
	if err != nil {
		return nil, nil, err
	}
	return rebuilt, actions, nil
}
