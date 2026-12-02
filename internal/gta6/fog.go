package gta6

import (
	"encoding/json"
	"fmt"

	"gta6-save-cli/internal/jsav"
)

// FogRegionInput describes one Fog of War entry to ensure is revealed.
type FogRegionInput struct {
	Hash uint32
	Kind string // "named" -> type 2, "cell" -> type 1
}

// RevealAllFog adds every missing named region (type 2) and grid cell (type 1) from regions
// into block 0x6ac593ca.$0x31bfd061 without disturbing existing entries.
func RevealAllFog(raw []byte, regions []FogRegionInput) ([]byte, []string, error) {
	if len(regions) == 0 {
		return nil, nil, fmt.Errorf("no fog regions provided (run `gta6lab catalog-sync` first)")
	}
	c, err := jsav.Parse(raw)
	if err != nil {
		return nil, nil, err
	}
	body, ok, err := c.DecodeBlock(BlockFogOfWar)
	if err != nil || !ok || body == nil {
		return nil, nil, fmt.Errorf("FogOfWar block 0x6ac593ca missing")
	}
	list, ok := body["$0x31bfd061"].([]any)
	if !ok {
		return nil, nil, fmt.Errorf("FogOfWar region list $0x31bfd061 missing")
	}

	existing := make(map[uint32]bool, len(list))
	outList := make([]map[string]any, 0, len(list)+len(regions))
	for _, rawElem := range list {
		em, ok := rawElem.(map[string]any)
		if !ok {
			continue
		}
		if h, okH := asUint32(em["$0xbf2c8a79"]); okH {
			existing[h] = true
		}
		outList = append(outList, em)
	}

	addedNamed, addedCells := 0, 0
	for _, r := range regions {
		if existing[r.Hash] {
			continue
		}
		existing[r.Hash] = true
		flag := 1
		if r.Kind == "named" {
			flag = 2
			addedNamed++
		} else {
			addedCells++
		}
		outList = append(outList, map[string]any{
			"$0xbf2c8a79": uint64(r.Hash),
			"$0x9e96c714": flag,
		})
	}

	if addedNamed == 0 && addedCells == 0 {
		return raw, []string{fmt.Sprintf("FogOfWar already has all %d regions revealed", len(existing))}, nil
	}

	encoded, err := json.Marshal(outList)
	if err != nil {
		return nil, nil, err
	}
	blkBytes, _ := c.BlockBytes(BlockFogOfWar)
	ent, _ := c.ResolveBlock(fmt.Sprintf("0x%08x", BlockFogOfWar))
	path := jsav.ExpandBlockPath(ent, blkBytes, "$0x31bfd061")
	newBlk, _, _, err := jsav.EditJSONPath(blkBytes, path, string(encoded), false)
	if err != nil {
		return nil, nil, err
	}
	rebuilt, err := c.ReplaceBlocks(map[uint32][]byte{BlockFogOfWar: newBlk})
	if err != nil {
		return nil, nil, err
	}
	msg := fmt.Sprintf("FogOfWar revealed +%d named & +%d cell regions (total %d)", addedNamed, addedCells, len(outList))
	return rebuilt, []string{msg}, nil
}
