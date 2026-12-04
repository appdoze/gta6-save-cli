package gta6

import (
	"fmt"
	"strconv"

	"gta6-save-cli/internal/joaat"
	"gta6-save-cli/internal/jsav"
)

// syncAddedVehicleOwnershipAndCompendium applies Save Garage 1.49.0's post-add vehicle
// ownership & compendium updates (garage.py:2546-2551, 2608-2625; vehicles_compendium.py:287-345):
//   - Stats 0x0635cbd9: ownednow.<model>_base_spec = true (if bool row present and false)
//   - Compendium 0xdbf71c51: DiscoverableType 3 (vehicles) NameHashes += CompKey, Flags += 1
//     (if model is in vehicleCompendiumByCode, Offered, and not already listed)
//   - Stats 0x0635cbd9: studied.<page>, studied.vehicles, studied.0x2b12592f (capped at PageCap),
//     totalprogressmade.vehiclesdiscovered = pct32(base, 200), and checklist.refreshOverall().
//
// Silently skips missing blocks so minimal synthetic fixtures keep working.
func syncAddedVehicleOwnershipAndCompendium(c *jsav.Container, replacements map[uint32][]byte, modelHash uint32) error {
	meta, okMeta := vehicleModelsByHash[modelHash]
	if !okMeta || meta.Code == "" {
		return nil
	}
	// If BlockStats is absent (synthetic minimal fixture), nothing to sync.
	if _, hasStats := c.BlockBytes(BlockStats); !hasStats {
		return nil
	}
	st, err := newStatsEditor(c)
	if err != nil {
		return nil
	}

	// 1. ownednow.<model>_base_spec = true (garage.py:2548-2551)
	if curOwned, okOwned := st.getBool("ownednow", meta.Code+"_base_spec", nil); okOwned && !curOwned {
		st.setBool("ownednow", meta.Code+"_base_spec", nil, true)
	}

	// 2. Compendium 0xdbf71c51 (DiscoverableMemoryData, DiscoverableType == 3)
	if compEnt, okComp := vehicleCompendiumByCode[meta.Code]; okComp && compEnt.Offered {
		if compBytes, hasComp := c.BlockBytes(BlockCompendium); hasComp {
			if compBody, okDec, errDec := c.DecodeBlock(BlockCompendium); errDec == nil && okDec && compBody != nil {
				if list, okList := compBody[KeyCompList].([]any); okList {
					vehIdx := -1
					var vehElem map[string]any
					for i, rawEl := range list {
						em, ok := rawEl.(map[string]any)
						if !ok {
							continue
						}
						if typ, okT := asInt64(em[KeyCompType]); okT && typ == CompTypeVehicle {
							vehIdx = i
							vehElem = em
							break
						}
					}
					if vehIdx >= 0 && vehElem != nil {
						names := extractUint32Data(vehElem[KeyCompNames])
						flags := extractInt64Data(vehElem[KeyCompFlags])
						alreadyListed := false
						for _, nh := range names {
							if nh == compEnt.CompKey {
								alreadyListed = true
								break
							}
						}
						if !alreadyListed && len(names) == len(flags) {
							cEnt, errEnt := c.ResolveBlock(fmt.Sprintf("0x%08x", BlockCompendium))
							if errEnt == nil {
								nextComp := compBytes
								appendU32Col := func(colKey string, addVal string) error {
									colNode := vehElem[colKey]
									colMap, isMap := colNode.(map[string]any)
									rel := fmt.Sprintf("%s.%d.%s", KeyCompList, vehIdx, colKey)
									hasData := true
									if isMap {
										_, hasData = colMap["$data"]
										rel += ".$data"
									}
									fullPath := jsav.ExpandBlockPath(cEnt, nextComp, rel)
									if !hasData {
										var e error
										nextComp, _, _, e = jsav.EditJSONPath(nextComp, fullPath, "["+addVal+"]", true)
										return e
									}
									curArr, errGet := jsav.GetJSONPath(nextComp, fullPath)
									if errGet != nil {
										return errGet
									}
									// Append cleanly preserving every existing token
									if len(curArr) < 2 || curArr[len(curArr)-1] != ']' {
										return fmt.Errorf("malformed compendium array %s", rel)
									}
									sep := ","
									if len(names) == 0 {
										sep = ""
									}
									nextArr := curArr[:len(curArr)-1] + sep + addVal + "]"
									var e error
									nextComp, _, _, e = jsav.EditJSONPath(nextComp, fullPath, nextArr, false)
									return e
								}
								if err1 := appendU32Col(KeyCompNames, strconv.FormatUint(uint64(compEnt.CompKey), 10)); err1 == nil {
									if err2 := appendU32Col(KeyCompFlags, "1"); err2 == nil {
										replacements[BlockCompendium] = nextComp
										// Update studied page counter (respecting CAPS), studied.vehicles, studied.0x2b12592f, totalprogressmade.vehiclesdiscovered, overall
										bStudied := joaat.Hash("studied")
										const baseQual uint32 = 0x2b12592f
										oldPage, hasPage := st.getInt(bStudied, compEnt.PageQual, nil)
										_, hasBase := st.getInt(bStudied, baseQual, nil)
										if hasPage && hasBase {
											inc := int64(0)
											if oldPage < compEnt.PageCap {
												inc = 1
											}
											if inc > 0 {
												st.addInt(bStudied, compEnt.PageQual, nil, inc)
												st.addInt(bStudied, "vehicles", nil, inc)
												newBase, _ := st.addInt(bStudied, baseQual, nil, inc)
												st.setFloat("totalprogressmade", "vehiclesdiscovered", nil, pct32(newBase, 200))
												st.refreshOverall()
											}
										}
									}
								}
							}
						}
					}
				}
			}
		}
	}

	if newStats, changed, errW := st.writeBlock(c); errW != nil {
		return errW
	} else if changed {
		replacements[BlockStats] = newStats
	}
	return nil
}
