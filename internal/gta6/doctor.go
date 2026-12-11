package gta6

import (
	"fmt"
	"strings"

	"gta6-save-cli/internal/jsav"
)

var inventoryTableKeys = []string{"$0xfc8f2620", "$0x6ebbccb1", "$0xc500ddf4", "$0x9098d12e", "$0x1085013f"}

// DoctorIssue represents one structural or cross-block finding from Save Doctor.
type DoctorIssue struct {
	ID         string `json:"id"`
	Severity   string `json:"severity"` // "error", "warning", "info"
	Message    string `json:"message"`
	Repairable string `json:"repairable,omitempty"` // repair flag name if auto-fixable
}

// DoctorReport summarizes Save Doctor diagnostics on a GTA VI JSAV save.
type DoctorReport struct {
	Editable               bool          `json:"editable"`
	DuplicateInventoryUIDs []int64       `json:"duplicate_inventory_uids,omitempty"`
	Issues                 []DoctorIssue `json:"issues"`
}

// RepairResult summarizes repairs previewed or applied by Save Doctor.
type RepairResult struct {
	File         string       `json:"file"`
	InputSHA256  string       `json:"input_sha256,omitempty"`
	Requested    []string     `json:"requested"`
	Actions      []string     `json:"actions"`
	BeforeIssues int          `json:"before_issues"`
	AfterIssues  int          `json:"after_issues"`
	Applied      bool         `json:"applied"`
	BackupPath   string       `json:"backup_path,omitempty"`
	SHA256       string       `json:"sha256,omitempty"`
	AfterReport  DoctorReport `json:"after_doctor"`
}

// RunDoctor inspects raw JSAV bytes and runs all PS5 structural & invariant checks.
func RunDoctor(raw []byte) (DoctorReport, error) {
	c, err := jsav.Parse(raw)
	if err != nil {
		return DoctorReport{}, err
	}
	return RunDoctorParsed(c), nil
}

// RunDoctorParsed runs Save Doctor on an already-parsed JSAV container.
func RunDoctorParsed(c *jsav.Container) DoctorReport {
	rep := DoctorReport{
		Editable: c.Aligned16,
		Issues:   []DoctorIssue{},
	}
	if !c.Aligned16 {
		rep.Issues = append(rep.Issues, DoctorIssue{
			ID:       "alignment",
			Severity: "error",
			Message:  fmt.Sprintf("JSAV file size %d is not 16-byte aligned", len(c.Raw)),
		})
	}
	if c.Aligned16 && len(c.Raw) == c.JSONEnd {
		rep.Issues = append(rep.Issues, DoctorIssue{
			ID:       "missing_nul_tail",
			Severity: "error",
			Message:  "JSAV file has zero trailing NUL padding bytes after JSON body",
		})
	}
	for _, req := range []struct {
		h    uint32
		name string
	}{
		{BlockInventory, "inventory (0xd3f59a5e)"},
		{BlockStats, "stats (0x0635cbd9)"},
	} {
		if _, ok := c.BlockBytes(req.h); !ok {
			rep.Issues = append(rep.Issues, DoctorIssue{
				ID:       "missing_block",
				Severity: "error",
				Message:  "missing core GTA VI block " + req.name,
			})
			rep.Editable = false
		}
	}

	// Check inventory: duplicate UIDs, garage count > 40, aircraft in garage, over-cap cash, table/index/parent integrity
	if inv, ok, err := c.DecodeBlock(BlockInventory); err == nil && ok && inv != nil {
		dups := findDuplicateInventoryUIDs(inv)
		if len(dups) > 0 {
			rep.DuplicateInventoryUIDs = dups
			rep.Issues = append(rep.Issues, DoctorIssue{
				ID:         "duplicate_uids",
				Severity:   "warning",
				Message:    fmt.Sprintf("%d duplicate 64-bit inventory instance ID(s) shared across inventories", len(dups)),
				Repairable: "uids",
			})
		}
		var mon MoneySummary
		var invInfo InventoryInfo
		parseInventory(inv, nil, false, &mon, &invInfo)
		if mon.LuciaCash > MaxPocketCash || mon.JasonCash > MaxPocketCash {
			rep.Issues = append(rep.Issues, DoctorIssue{
				ID:         "cash_over_cap",
				Severity:   "warning",
				Message:    fmt.Sprintf("pocket cash exceeds safe $%d cap (Lucia=$%d, Jason=$%d)", MaxPocketCash, mon.LuciaCash, mon.JasonCash),
				Repairable: "money-caps",
			})
		}
		if mon.Bank > MaxBankBalance {
			rep.Issues = append(rep.Issues, DoctorIssue{
				ID:         "bank_over_cap",
				Severity:   "warning",
				Message:    fmt.Sprintf("bank balance $%d exceeds $%d ceiling", mon.Bank, MaxBankBalance),
				Repairable: "money-caps",
			})
		}
		if mon.FrozenAccount {
			rep.Issues = append(rep.Issues, DoctorIssue{
				ID:       "frozen_account",
				Severity: "info",
				Message:  "early-story frozen account marker (0xb26ad4a1) present; use caution when editing bank balances",
			})
		}
		if invInfo.GarageVehicles > MaxGaragePhone {
			rep.Issues = append(rep.Issues, DoctorIssue{
				ID:       "garage_over_40",
				Severity: "warning",
				Message:  fmt.Sprintf("garage has %d vehicles (exceeds 40-vehicle phone delivery list cap)", invInfo.GarageVehicles),
			})
		}
		if invInfo.AircraftCount > 0 {
			rep.Issues = append(rep.Issues, DoctorIssue{
				ID:         "garage_aircraft",
				Severity:   "warning",
				Message:    fmt.Sprintf("%d aircraft stored in garage slots (known to be unstable or show as 'Flying Machine' on PS5)", invInfo.AircraftCount),
				Repairable: "remove-aircraft",
			})
		}
		if extraStacks := countExcessBankStacks(inv); extraStacks > MaxSafeBankStacks {
			rep.Issues = append(rep.Issues, DoctorIssue{
				ID:         "bank_excess_stacks",
				Severity:   "warning",
				Message:    fmt.Sprintf("bank checking account has %d extra money stack(s) (>%d safe cap; may be unspendable or freeze purchases — run `money --make-spendable`)", extraStacks, MaxSafeBankStacks),
				Repairable: "make-spendable",
			})
		}
		rep.Issues = append(rep.Issues, checkInventoryTableIntegrity(inv)...)
	}

	// Check Active Ped health bounds (GTA VI allows up to 250.0 while saved max health stays 100.0)
	if ped, ok, err := c.DecodeBlock(BlockActivePed); err == nil && ok && ped != nil {
		hp, okHP := asFloat64(ped["$0x0834e1d0"])
		if okHP && (hp <= 0 || hp > MaxSafeHealth) {
			rep.Issues = append(rep.Issues, DoctorIssue{
				ID:         "health_bounds",
				Severity:   "warning",
				Message:    fmt.Sprintf("active character health %.2f out of safe bounds (1..%.0f)", hp, MaxSafeHealth),
				Repairable: "health",
			})
		}
	}

	// Check Completion bounds
	if st, ok, err := c.DecodeBlock(BlockStats); err == nil && ok && st != nil {
		var comp CompletionInfo
		parseCompletion(st, &comp)
		if comp.OverallPercent != nil && (*comp.OverallPercent < 0 || *comp.OverallPercent > 100.0) {
			rep.Issues = append(rep.Issues, DoctorIssue{
				ID:         "completion_bounds",
				Severity:   "warning",
				Message:    fmt.Sprintf("overall completion %.6f%% outside 0..100", *comp.OverallPercent),
				Repairable: "completion",
			})
		}
	}

	// Check moneyCheated flag ($0xa3808255 in SimpleVariables 0x765fb4e3)
	if sv, ok, err := c.DecodeBlock(BlockWorldClock); err == nil && ok && sv != nil {
		if fl, okF := asInt64(sv["$0xa3808255"]); okF && fl != 0 {
			rep.Issues = append(rep.Issues, DoctorIssue{
				ID:         "money_cheated_flag",
				Severity:   "info",
				Message:    fmt.Sprintf("moneyCheated flag ($0xa3808255) is set to %d", fl),
				Repairable: "clear-cheat-flag",
			})
		}
	}

	// Check Looks block (0x9653b39d) for PS5 outfit-hiding garments
	if looks, ok, err := c.DecodeBlock(BlockLooks); err == nil && ok && looks != nil {
		if hiders := scanOutfitHiders(looks); len(hiders) > 0 {
			rep.Issues = append(rep.Issues, DoctorIssue{
				ID:         "outfit_hiders",
				Severity:   "warning",
				Message:    fmt.Sprintf("%d PS5 outfit-hiding garment(s) detected in saved outfits: %s", len(hiders), strings.Join(hiders, ", ")),
				Repairable: "strip-outfit-hiders",
			})
		}
	}

	// Check ScriptCharacterPhysique (0x46f14889) for Jason strength > 3 (PS5 gym lock bug, Save Garage levels.py)
	if stuck, detail := CheckJasonStrength(c); stuck {
		rep.Issues = append(rep.Issues, DoctorIssue{
			ID:         "jason_strength_over_3",
			Severity:   "error",
			Message:    detail,
			Repairable: "jason-strength",
		})
	}

	// Check garage vehicles for standout V_PRESET == V_SERIAL collisions or duplicate serials (PS5-tested Dec 9)
	if inv, okInv, _ := c.DecodeBlock(BlockInventory); okInv && inv != nil {
		if cols := CheckStandoutSerials(inv); len(cols) > 0 {
			rep.Issues = append(rep.Issues, DoctorIssue{
				ID:         "vehicle_preset_serial_collision",
				Severity:   "warning",
				Message:    fmt.Sprintf("%d garage vehicle(s) have V_SERIAL colliding with V_PRESET or another vehicle (first: #%d %s, %s); run `doctor --repair standout-serials`", len(cols), cols[0].VehIndex, vehicleDisplayName(cols[0].Model), cols[0].Reason),
				Repairable: "standout-serials",
			})
		}
	}

	return rep
}

var validRepairNames = map[string]bool{
	"all":                 true,
	"uids":                true,
	"parents":             true,
	"dupes":               true,
	"health":              true,
	"money-caps":          true,
	"jason-strength":      true,
	"standout-serials":    true,
	"make-spendable":      true,
	"remove-aircraft":     true,
	"clear-cheat-flag":    true,
	"strip-trackers":      true,
	"strip-outfit-hiders": true,
	"unlock-state15":      true,
	"reset-vest":          true,
}

// Repair executes one or more surgical Save Doctor repairs.
func Repair(raw []byte, repairs []string) ([]byte, []string, error) {
	want := make(map[string]bool)
	for _, r := range repairs {
		for _, p := range strings.Split(r, ",") {
			t := strings.ToLower(strings.TrimSpace(p))
			if t == "" {
				continue
			}
			if !validRepairNames[t] {
				return nil, nil, fmt.Errorf("unknown repair %q (valid: uids, parents, dupes, health, money-caps, jason-strength, standout-serials, make-spendable, remove-aircraft, clear-cheat-flag, strip-trackers, strip-outfit-hiders, unlock-state15, reset-vest, all)", t)
			}
			want[t] = true
		}
	}
	if len(want) == 0 {
		return nil, nil, fmt.Errorf("no repair specified (valid: uids, parents, dupes, health, money-caps, jason-strength, standout-serials, make-spendable, remove-aircraft, clear-cheat-flag, strip-trackers, strip-outfit-hiders, unlock-state15, reset-vest, all)")
	}
	if want["all"] {
		want["dupes"] = true
		want["uids"] = true
		want["parents"] = true
		want["health"] = true
		want["money-caps"] = true
		want["jason-strength"] = true
		want["standout-serials"] = true
	}

	cur := raw
	var actions []string

	// 0. W2: Run Save Garage 1.49.0 invrepair (exact duplicate rows & repeated $0xabb1e011 entries)
	// BEFORE "uids" so copied rows are removed cleanly instead of being turned into real extra items!
	if want["dupes"] {
		next, acts, err := RepairInventoryDuplicates(cur)
		if err != nil {
			return nil, nil, err
		}
		cur = next
		actions = append(actions, acts...)
	}

	// 1. Repair duplicate inventory UIDs across all 5 tables of Jason's inventory AND update Jason's parent register ($0xd558e4da).
	// W2: Always skip exact duplicate rows (they belong to `dupes`, never reassigning them into a second real item).
	if want["uids"] {
		c, err := jsav.Parse(cur)
		if err != nil {
			return nil, nil, err
		}
		if inv, ok, err := c.DecodeBlock(BlockInventory); err == nil && ok && inv != nil {
			containers, _ := inv["$0x789bdd41"].([]any)
			if len(containers) >= 2 {
				c0, ok0 := containers[0].(map[string]any)
				c1, ok1 := containers[1].(map[string]any)
				if ok0 && ok1 {
					jasonDupPlan, _ := diagnoseCharInventoryDuplicates(c1, 1, "Jason")
					used := collectAllInventoryUIDs(inv)
					seenLucia := make(map[uint64]bool)
					for _, tkey := range inventoryTableKeys {
						if sub, ok := c0[tkey].(map[string]any); ok {
							uids := extractInt64Data(sub["$0xb4bfeab1"])
							items := extractUint32Data(sub["$0xbe8e255c"])
							for i, u := range uids {
								if u == 0 {
									continue
								}
								// G1: Lucia and Jason normally share the sp_player row (0x48c58e62); never treat it as duplicate
								if i < len(items) && items[i] == ItemSPPlayer {
									continue
								}
								seenLucia[uint64(u)] = true
							}
						}
					}
					var nextUID int64 = 1000000000000
					for u := range used {
						if int64(u) > nextUID {
							nextUID = int64(u)
						}
					}
					allocUID := func() int64 {
						nextUID++
						for used[uint64(nextUID)] {
							nextUID++
						}
						used[uint64(nextUID)] = true
						return nextUID
					}

					blkBytes, _ := c.BlockBytes(BlockInventory)
					ent, _ := c.ResolveBlock(fmt.Sprintf("0x%08x", BlockInventory))
					curBlk := blkBytes
					reassigned := make(map[uint64]int64) // oldUID -> newUID (first occurrence in Jason)
					seenJason := make(map[uint64]bool)
					fixed := 0

					for ti, tkey := range inventoryTableKeys {
						listNum := ti + 1
						sub, ok := c1[tkey].(map[string]any)
						if !ok {
							continue
						}
						uids := extractInt64Data(sub["$0xb4bfeab1"])
						items := extractUint32Data(sub["$0xbe8e255c"])
						if len(uids) == 0 {
							continue
						}
						changed := false
						for i, u := range uids {
							if u == 0 {
								continue
							}
							// G1: Never reassign Jason's sp_player row (item 0x48c58e62)
							if i < len(items) && items[i] == ItemSPPlayer {
								continue
							}
							// W2: Never reassign an exact copied row (leave it for `doctor --repair dupes`)
							if jasonDupPlan != nil && jasonDupPlan.DropByList[listNum][i] {
								continue
							}
							key := uint64(u)
							if seenLucia[key] || seenJason[key] {
								nu := allocUID()
								if _, exists := reassigned[key]; !exists {
									reassigned[key] = nu
								}
								uids[i] = nu
								seenJason[uint64(nu)] = true
								changed = true
								fixed++
							} else {
								seenJason[key] = true
							}
						}
						if changed {
							path := jsav.ExpandBlockPath(ent, curBlk, fmt.Sprintf("$0x789bdd41.1.%s.$0xb4bfeab1.$data", tkey))
							var eErr error
							curBlk, _, _, eErr = jsav.EditJSONPath(curBlk, path, formatInt64ArrayJSON(uids), false)
							if eErr != nil {
								return nil, nil, fmt.Errorf("repair uids %s: %w", tkey, eErr)
							}
						}
					}

					// CRITICAL: Update Jason's parent register ($0xd558e4da) so Jason's child items stay linked to their reassigned parent UIDs!
					regUpdated := 0
					if len(reassigned) > 0 {
						if regNode, hasReg := c1["$0xd558e4da"]; hasReg {
							reg := extractInt64Data(regNode)
							regChanged := false
							for i, rv := range reg {
								if nu, ok := reassigned[uint64(rv)]; ok {
									reg[i] = nu
									regChanged = true
									regUpdated++
								}
							}
							if regChanged {
								regPath := "$0x789bdd41.1.$0xd558e4da.$data"
								if _, isArr := regNode.([]any); isArr {
									regPath = "$0x789bdd41.1.$0xd558e4da"
								}
								path := jsav.ExpandBlockPath(ent, curBlk, regPath)
								var eErr error
								curBlk, _, _, eErr = jsav.EditJSONPath(curBlk, path, formatInt64ArrayJSON(reg), false)
								if eErr != nil {
									return nil, nil, fmt.Errorf("repair uids parent register: %w", eErr)
								}
							}
						}
					}

					if fixed > 0 {
						cur, err = c.ReplaceBlocks(map[uint32][]byte{BlockInventory: curBlk})
						if err != nil {
							return nil, nil, err
						}
						actions = append(actions, fmt.Sprintf("reassigned %d duplicate UID(s) in Jason's inventory (updated %d parent register link(s))", fixed, regUpdated))
					}
				}
			}
		}
	}

	// 1b. R1: Compact unused ParentGuids ($0xd558e4da) entries and renumber $0xc5730137 across all 5 tables
	if want["parents"] {
		next, acts, err := repairUnusedParentEntries(cur)
		if err != nil {
			return nil, nil, err
		}
		cur = next
		actions = append(actions, acts...)
	}

	// 1c. R3: Move excess bank stacks back into normal spendable checking boxes
	if want["make-spendable"] {
		next, acts, err := EditMoney(cur, MoneyEdit{MakeSpendable: true})
		if err != nil {
			return nil, nil, err
		}
		cur = next
		actions = append(actions, acts...)
	}

	// 1d. U7: Repair Jason strength > 3 (PS5 gym lock bug) back to consistent level 3 / progress 12
	if want["jason-strength"] {
		next, acts, err := RepairJasonStrength(cur)
		if err != nil {
			return nil, nil, err
		}
		cur = next
		actions = append(actions, acts...)
	}

	// 1e. Standout vehicle serial collision fix (PS5-tested Dec 9: V_SERIAL == V_PRESET or duplicate serial)
	if want["standout-serials"] {
		next, acts, err := RepairStandoutSerials(cur)
		if err != nil {
			return nil, nil, err
		}
		cur = next
		actions = append(actions, acts...)
	}

	// 2. Repair active ped health bounds (GTA VI allows 1..250.0 even when fMaxHealth is 100.0)
	if want["health"] {
		c, err := jsav.Parse(cur)
		if err != nil {
			return nil, nil, err
		}
		if ped, ok, err := c.DecodeBlock(BlockActivePed); err == nil && ok && ped != nil {
			hp, okHP := asFloat64(ped["$0x0834e1d0"])
			if okHP && (hp <= 0 || hp > MaxSafeHealth) {
				targetHP := MaxSafeHealth
				blkBytes, _ := c.BlockBytes(BlockActivePed)
				ent, _ := c.ResolveBlock(fmt.Sprintf("0x%08x", BlockActivePed))
				path := jsav.ExpandBlockPath(ent, blkBytes, "$0x0834e1d0")
				newBlk, _, _, err := jsav.EditJSONPath(blkBytes, path, formatFloat6(targetHP), false)
				if err != nil {
					return nil, nil, err
				}
				cur, err = c.ReplaceBlocks(map[uint32][]byte{BlockActivePed: newBlk})
				if err != nil {
					return nil, nil, err
				}
				actions = append(actions, fmt.Sprintf("clamped active character health %.2f -> %.2f", hp, targetHP))
			}
		}
	}

	// 3. Clamp over-cap money rows
	if want["money-caps"] {
		c, err := jsav.Parse(cur)
		if err != nil {
			return nil, nil, err
		}
		if inv, ok, err := c.DecodeBlock(BlockInventory); err == nil && ok && inv != nil {
			var mon MoneySummary
			var invInfo InventoryInfo
			parseInventory(inv, nil, false, &mon, &invInfo)
			me := MoneyEdit{}
			need := false
			if mon.LuciaCash > MaxPocketCash {
				v := MaxPocketCash
				me.LuciaCash = &v
				need = true
			}
			if mon.JasonCash > MaxPocketCash {
				v := MaxPocketCash
				me.JasonCash = &v
				need = true
			}
			if mon.Bank > MaxBankBalance {
				v := MaxBankBalance
				me.Bank = &v
				need = true
			}
			if mon.FamilySavings > MaxFamilySavings {
				v := MaxFamilySavings
				me.FamilySavings = &v
				need = true
			}
			if need {
				next, mActions, err := EditMoney(cur, me)
				if err != nil {
					return nil, nil, err
				}
				cur = next
				actions = append(actions, mActions...)
			}
		}
	}

	// 4. Remove unstable aircraft from garage slots (explicit opt-in)
	if want["remove-aircraft"] {
		next, removed, err := RemoveAircraftVehicles(cur)
		if err != nil {
			return nil, nil, err
		}
		if len(removed) > 0 {
			cur = next
			actions = append(actions, fmt.Sprintf("removed %d aircraft from garage: %s", len(removed), strings.Join(removed, ", ")))
		}
	}

	// 5. Clear moneyCheated flag ($0xa3808255)
	if want["clear-cheat-flag"] {
		next, mActs, err := EditMoney(cur, MoneyEdit{ClearCheatFlag: true})
		if err != nil {
			return nil, nil, err
		}
		cur = next
		actions = append(actions, mActs...)
	}

	// 6. Strip advanced_tracker (0xbcd8a25f) from vehicle customisation payloads
	if want["strip-trackers"] {
		next, tActs, err := StripVehicleTrackers(cur)
		if err != nil {
			return nil, nil, err
		}
		cur = next
		actions = append(actions, tActs...)
	}

	// 7. Strip PS5 outfit-hiding garments from saved outfits
	if want["strip-outfit-hiders"] {
		next, hActs, err := StripOutfitHiders(cur)
		if err != nil {
			return nil, nil, err
		}
		cur = next
		actions = append(actions, hActs...)
	}

	// 8. Unlock owned garments & weapon variants from state 0 -> 15
	if want["unlock-state15"] {
		next, uActs, err := UnlockOwnedItemsState15(cur)
		if err != nil {
			return nil, nil, err
		}
		cur = next
		actions = append(actions, uActs...)
	}

	// 9. Reset permanent body armor vest color lock
	if want["reset-vest"] {
		next, vActs, err := ResetBodyArmourVest(cur)
		if err != nil {
			return nil, nil, err
		}
		cur = next
		actions = append(actions, vActs...)
	}

	return cur, actions, nil
}

func collectAllInventoryUIDs(inv map[string]any) map[uint64]bool {
	used := make(map[uint64]bool)
	containers, _ := inv["$0x789bdd41"].([]any)
	for _, rawC := range containers {
		cm, ok := rawC.(map[string]any)
		if !ok {
			continue
		}
		for _, tkey := range inventoryTableKeys {
			if sub, ok := cm[tkey].(map[string]any); ok {
				for _, u := range extractInt64Data(sub["$0xb4bfeab1"]) {
					if u != 0 {
						used[uint64(u)] = true
					}
				}
			}
		}
	}
	return used
}

func checkInventoryTableIntegrity(inv map[string]any) []DoctorIssue {
	var issues []DoctorIssue
	containers, _ := inv["$0x789bdd41"].([]any)
	names := []string{"Lucia", "Jason"}
	globalLive := make(map[uint64]bool)
	spPlayerGUIDs := make(map[uint64]bool)
	for _, rawC := range containers {
		cm, ok := rawC.(map[string]any)
		if !ok {
			continue
		}
		for _, tkey := range inventoryTableKeys {
			if sub, ok := cm[tkey].(map[string]any); ok {
				guids := extractInt64Data(sub["$0xb4bfeab1"])
				items := extractUint32Data(sub["$0xbe8e255c"])
				for r, u := range guids {
					globalLive[uint64(u)] = true
					if r < len(items) && items[r] == ItemSPPlayer && u != 0 {
						spPlayerGUIDs[uint64(u)] = true
					}
				}
			}
		}
	}

	for ci, rawC := range containers {
		cm, ok := rawC.(map[string]any)
		if !ok {
			continue
		}
		who := fmt.Sprintf("Inventory %d", ci)
		if ci < len(names) {
			who = names[ci]
		}
		reg := extractInt64Data(cm["$0xd558e4da"])
		ownLive := make(map[uint64]bool)
		expected := make(map[int64]bool)
		usedParentIdx := make(map[int64]bool)
		// First pass: collect ALL live GUIDs belonging to this character across all 5 tables.
		for _, tkey := range inventoryTableKeys {
			if sub, ok := cm[tkey].(map[string]any); ok {
				for _, u := range extractInt64Data(sub["$0xb4bfeab1"]) {
					ownLive[uint64(u)] = true
				}
			}
		}
		for ti, tkey := range inventoryTableKeys {
			sub, ok := cm[tkey].(map[string]any)
			if !ok {
				continue
			}
			guids := extractInt64Data(sub["$0xb4bfeab1"])
			n := len(guids)
			for colKey, colVal := range sub {
				var colLen int
				switch v := colVal.(type) {
				case []any:
					colLen = len(v)
				case map[string]any:
					if arr, ok := v["$data"].([]any); ok {
						colLen = len(arr)
					} else {
						continue
					}
				default:
					continue
				}
				if colLen != n {
					issues = append(issues, DoctorIssue{
						ID:       "inventory_col_mismatch",
						Severity: "error",
						Message:  fmt.Sprintf("%s %s column %s length %d != GUID count %d", who, tkey, colKey, colLen, n),
					})
				}
			}
			if len(reg) > 0 {
				pidxs := extractInt64Data(sub["$0xc5730137"])
				reportedCross := false
				reportedMissing := false
				reportedOOB := false
				for r, p := range pidxs {
					if p < 0 || int(p) >= len(reg) {
						if !reportedOOB {
							issues = append(issues, DoctorIssue{
								ID:       "inventory_parent_oob",
								Severity: "error",
								Message:  fmt.Sprintf("%s %s row %d parent register index %d out of bounds (len %d)", who, tkey, r, p, len(reg)),
							})
							reportedOOB = true
						}
						continue
					}
					usedParentIdx[p] = true
					pUID := uint64(reg[p])
					// R1: Every parent GUID MUST exist in THIS character's own inventory (Save Garage engine/guns.py:185-189).
					if !ownLive[pUID] {
						if globalLive[pUID] {
							if !reportedCross {
								repFlag := ""
								if spPlayerGUIDs[pUID] {
									repFlag = "parents"
								}
								issues = append(issues, DoctorIssue{
									ID:         "inventory_parent_cross_char",
									Severity:   "error",
									Message:    fmt.Sprintf("%s %s row %d parent UID %d belongs to another character's inventory (broken link)", who, tkey, r, reg[p]),
									Repairable: repFlag,
								})
								reportedCross = true
							}
						} else if !reportedMissing {
							issues = append(issues, DoctorIssue{
								ID:       "inventory_parent_missing",
								Severity: "error",
								Message:  fmt.Sprintf("%s %s row %d parent UID %d does not exist in %s's inventory", who, tkey, r, reg[p], who),
							})
							reportedMissing = true
						}
					}
				}
			}
			for r := 0; r < n; r++ {
				expected[(int64(r)<<4)|int64(ti+1)] = true
			}
		}
		// R1: Report any ParentGuids ($0xd558e4da) entry that NO row in any of the 5 tables references
		// (Save Garage engine/guns.py:191-192 treats unused ParentGuids entries as inventory_damaged).
		if len(reg) > 0 {
			unusedCount := 0
			for i := range reg {
				if !usedParentIdx[int64(i)] {
					unusedCount++
				}
			}
			if unusedCount > 0 {
				issues = append(issues, DoctorIssue{
					ID:         "inventory_parent_unused",
					Severity:   "error",
					Message:    fmt.Sprintf("%s ParentGuids ($0xd558e4da) has %d unused/leftover entry(ies) not referenced by any row", who, unusedCount),
					Repairable: "parents",
				})
			}
		}
		if idxNode, hasIdx := cm["$0xabb1e011"]; hasIdx {
			idx := extractInt64Data(idxNode)
			if len(idx) != len(expected) {
				issues = append(issues, DoctorIssue{
					ID:       "inventory_index_mismatch",
					Severity: "error",
					Message:  fmt.Sprintf("%s master item index has %d entries; tables have %d rows", who, len(idx), len(expected)),
				})
			} else {
				seen := make(map[int64]bool, len(idx))
				for _, v := range idx {
					if seen[v] || !expected[v] {
						issues = append(issues, DoctorIssue{
							ID:       "inventory_index_mismatch",
							Severity: "error",
							Message:  fmt.Sprintf("%s master item index entry %d does not match its tables", who, v),
						})
						break
					}
					seen[v] = true
				}
			}
		}
		// Save Garage 1.49.0 invrepair: detect exact duplicate table rows & repeated $0xabb1e011 entries
		if plan, err := diagnoseCharInventoryDuplicates(cm, ci, who); err == nil && plan != nil {
			if plan.DuplicateRows > 0 {
				issues = append(issues, DoctorIssue{
					ID:         "inventory_duplicate_rows",
					Severity:   "error",
					Message:    fmt.Sprintf("%s inventory has %d exact duplicate row(s) across parallel columns (repairable with `doctor --repair dupes`)", who, plan.DuplicateRows),
					Repairable: "dupes",
				})
			}
			if plan.ItemsListedTwice > 0 {
				issues = append(issues, DoctorIssue{
					ID:         "inventory_items_listed_twice",
					Severity:   "error",
					Message:    fmt.Sprintf("%s master item index ($0xabb1e011) lists %d item(s) more than once (repairable with `doctor --repair dupes`)", who, plan.ItemsListedTwice),
					Repairable: "dupes",
				})
			}
		}
	}
	return issues
}

// countExcessBankStacks counts extra money rows (beyond the first spendable row) under checking boxes in inv[0]
// (Save Garage engine/money.py:73-75, 95).
func countExcessBankStacks(inv map[string]any) int {
	containers, _ := inv["$0x789bdd41"].([]any)
	if len(containers) == 0 {
		return 0
	}
	inv0, ok := containers[0].(map[string]any)
	if !ok {
		return 0
	}
	sub, ok := inv0["$0xfc8f2620"].(map[string]any)
	if !ok {
		return 0
	}
	reg := extractInt64Data(inv0["$0xd558e4da"])
	uids := extractInt64Data(sub["$0xb4bfeab1"])
	parents := extractInt64Data(sub["$0xc5730137"])
	items := extractUint32Data(sub["$0xbe8e255c"])
	n := min3(len(uids), len(parents), len(items))
	if n == 0 || len(reg) == 0 {
		return 0
	}
	boxUIDs := make(map[uint64]bool)
	for _, spec := range KnownCheckingBoxes {
		for i := 0; i < n; i++ {
			if items[i] == spec.BoxItem {
				boxUIDs[uint64(uids[i])] = true
			}
		}
	}
	if len(boxUIDs) == 0 {
		return 0
	}
	perBox := make(map[uint64]int)
	for i := 0; i < n; i++ {
		if items[i] != ItemMoneyCat {
			continue
		}
		p := parents[i]
		if p >= 0 && int(p) < len(reg) && boxUIDs[uint64(reg[p])] {
			perBox[uint64(reg[p])]++
		}
	}
	extra := 0
	for _, cnt := range perBox {
		if cnt > 1 {
			extra += cnt - 1
		}
	}
	return extra
}

// findSPPlayerRow locates the sp_player (ItemSPPlayer = 0x48c58e62) row inside one character's inventory.
func findSPPlayerRow(cm map[string]any) (tableKey string, row int, uid int64, ok bool) {
	for _, tkey := range inventoryTableKeys {
		sub, okS := cm[tkey].(map[string]any)
		if !okS {
			continue
		}
		uids := extractInt64Data(sub["$0xb4bfeab1"])
		items := extractUint32Data(sub["$0xbe8e255c"])
		n := len(uids)
		if len(items) < n {
			n = len(items)
		}
		for r := 0; r < n; r++ {
			if items[r] == ItemSPPlayer && uids[r] != 0 {
				return tkey, r, uids[r], true
			}
		}
	}
	return "", -1, 0, false
}

// repairUnusedParentEntries implements the full R1 "parents" repair:
//  1. Restores split sp_player (0x48c58e62) links when an older uids repair reassigned Jason's (or Lucia's)
//     sp_player row UID while their $0xd558e4da still points at the shared sp_player UID from the other character.
//  2. Removes any unused entry from $0xd558e4da in Lucia & Jason inventories and renumbers $0xc5730137 across all 5 tables.
func repairUnusedParentEntries(raw []byte) ([]byte, []string, error) {
	c, err := jsav.Parse(raw)
	if err != nil {
		return nil, nil, err
	}
	inv, ok, err := c.DecodeBlock(BlockInventory)
	if err != nil || !ok || inv == nil {
		return raw, nil, nil
	}
	containers, _ := inv["$0x789bdd41"].([]any)
	blkBytes, _ := c.BlockBytes(BlockInventory)
	ent, _ := c.ResolveBlock(fmt.Sprintf("0x%08x", BlockInventory))
	cur := blkBytes
	var actions []string
	names := []string{"Lucia", "Jason"}

	// Step A (R1 second half): Restore broken cross-character sp_player (0x48c58e62) root links
	if len(containers) >= 2 {
		c0, ok0 := containers[0].(map[string]any)
		c1, ok1 := containers[1].(map[string]any)
		if ok0 && ok1 {
			t0, r0, u0, f0 := findSPPlayerRow(c0)
			t1, r1, u1, f1 := findSPPlayerRow(c1)
			if f0 && f1 && u0 != u1 {
				reg0 := extractInt64Data(c0["$0xd558e4da"])
				reg1 := extractInt64Data(c1["$0xd558e4da"])
				regHas := func(reg []int64, target int64) int {
					for i, v := range reg {
						if v == target {
							return i
						}
					}
					return -1
				}
				// Determine which character's sp_player row was reassigned away from the shared UID
				fixChar, fixTable, fixRow, oldUID, targetUID := -1, "", -1, int64(0), int64(0)
				if regHas(reg1, u0) >= 0 {
					fixChar, fixTable, fixRow, oldUID, targetUID = 1, t1, r1, u1, u0
				} else if regHas(reg0, u1) >= 0 {
					fixChar, fixTable, fixRow, oldUID, targetUID = 0, t0, r0, u0, u1
				}
				if fixChar >= 0 {
					cm := containers[fixChar].(map[string]any)
					sub := cm[fixTable].(map[string]any)
					uNode := sub["$0xb4bfeab1"]
					uids := extractInt64Data(uNode)
					uids[fixRow] = targetUID
					uPath := fmt.Sprintf("$0x789bdd41.%d.%s.$0xb4bfeab1.$data", fixChar, fixTable)
					if _, isArr := uNode.([]any); isArr {
						uPath = fmt.Sprintf("$0x789bdd41.%d.%s.$0xb4bfeab1", fixChar, fixTable)
					}
					p := jsav.ExpandBlockPath(ent, cur, uPath)
					cur, _, _, err = jsav.EditJSONPath(cur, p, formatInt64ArrayJSON(uids), false)
					if err != nil {
						return nil, nil, fmt.Errorf("repair parents inv[%d] sp_player UID: %w", fixChar, err)
					}
					// If fixChar's $0xd558e4da also had an entry for oldUID, redirect any rows referencing oldUID's index
					// to targetUID's index so oldUID becomes unused and is cleanly pruned in Step B.
					fixReg := extractInt64Data(cm["$0xd558e4da"])
					oldRegIdx := regHas(fixReg, oldUID)
					tgtRegIdx := regHas(fixReg, targetUID)
					if oldRegIdx >= 0 && tgtRegIdx >= 0 && oldRegIdx != tgtRegIdx {
						for _, tkey := range inventoryTableKeys {
							tsub, okT := cm[tkey].(map[string]any)
							if !okT {
								continue
							}
							pNode, hasP := tsub["$0xc5730137"]
							if !hasP {
								continue
							}
							pidxs := extractInt64Data(pNode)
							changed := false
							for ri, pv := range pidxs {
								if pv == int64(oldRegIdx) {
									pidxs[ri] = int64(tgtRegIdx)
									changed = true
								}
							}
							if changed {
								pPath := fmt.Sprintf("$0x789bdd41.%d.%s.$0xc5730137.$data", fixChar, tkey)
								if _, isArr := pNode.([]any); isArr {
									pPath = fmt.Sprintf("$0x789bdd41.%d.%s.$0xc5730137", fixChar, tkey)
								}
								pp := jsav.ExpandBlockPath(ent, cur, pPath)
								cur, _, _, err = jsav.EditJSONPath(cur, pp, formatInt64ArrayJSON(pidxs), false)
								if err != nil {
									return nil, nil, fmt.Errorf("repair parents inv[%d] redirect %s: %w", fixChar, tkey, err)
								}
							}
						}
					}
					who := names[fixChar]
					actions = append(actions, fmt.Sprintf("restored %s sp_player (0x48c58e62) UID %d -> %d to repair broken cross-character parent links", who, oldUID, targetUID))
					// Re-decode inv from updated cur so Step B sees exact parent references
					if dec, dErr := decodeInventoryBlockMap(cur); dErr == nil && dec != nil {
						inv = dec
						containers, _ = inv["$0x789bdd41"].([]any)
					}
				}
			}
		}
	}

	// Step B: Remove any unused $0xd558e4da entry and renumber $0xc5730137 across all 5 tables
	for ci, rawC := range containers {
		cm, ok := rawC.(map[string]any)
		if !ok {
			continue
		}
		regNode, hasReg := cm["$0xd558e4da"]
		if !hasReg {
			continue
		}
		reg := extractInt64Data(regNode)
		if len(reg) == 0 {
			continue
		}
		used := make(map[int64]bool)
		for _, tkey := range inventoryTableKeys {
			sub, ok := cm[tkey].(map[string]any)
			if !ok {
				continue
			}
			for _, p := range extractInt64Data(sub["$0xc5730137"]) {
				used[p] = true
			}
		}
		newReg := make([]int64, 0, len(reg))
		remap := make(map[int64]int64, len(reg))
		dropped := 0
		for i, g := range reg {
			if !used[int64(i)] {
				dropped++
				continue
			}
			remap[int64(i)] = int64(len(newReg))
			newReg = append(newReg, g)
		}
		if dropped == 0 {
			continue
		}
		regPath := fmt.Sprintf("$0x789bdd41.%d.$0xd558e4da.$data", ci)
		if _, isArr := regNode.([]any); isArr {
			regPath = fmt.Sprintf("$0x789bdd41.%d.$0xd558e4da", ci)
		}
		p := jsav.ExpandBlockPath(ent, cur, regPath)
		cur, _, _, err = jsav.EditJSONPath(cur, p, formatInt64ArrayJSON(newReg), false)
		if err != nil {
			return nil, nil, fmt.Errorf("repair parents inv[%d] $0xd558e4da: %w", ci, err)
		}
		for _, tkey := range inventoryTableKeys {
			sub, ok := cm[tkey].(map[string]any)
			if !ok {
				continue
			}
			pNode, hasP := sub["$0xc5730137"]
			if !hasP {
				continue
			}
			pidxs := extractInt64Data(pNode)
			if len(pidxs) == 0 {
				continue
			}
			changed := false
			nextP := make([]int64, len(pidxs))
			for r, oldP := range pidxs {
				if mapped, okM := remap[oldP]; okM {
					nextP[r] = mapped
					if mapped != oldP {
						changed = true
					}
				} else {
					nextP[r] = oldP
				}
			}
			if !changed {
				continue
			}
			pPath := fmt.Sprintf("$0x789bdd41.%d.%s.$0xc5730137.$data", ci, tkey)
			if _, isArr := pNode.([]any); isArr {
				pPath = fmt.Sprintf("$0x789bdd41.%d.%s.$0xc5730137", ci, tkey)
			}
			pp := jsav.ExpandBlockPath(ent, cur, pPath)
			cur, _, _, err = jsav.EditJSONPath(cur, pp, formatInt64ArrayJSON(nextP), false)
			if err != nil {
				return nil, nil, fmt.Errorf("repair parents inv[%d] %s: %w", ci, tkey, err)
			}
		}
		who := fmt.Sprintf("Inventory %d", ci)
		if ci < len(names) {
			who = names[ci]
		}
		actions = append(actions, fmt.Sprintf("removed %d unused ParentGuids entry(ies) from %s and renumbered all 5 tables", dropped, who))
	}

	if len(actions) == 0 {
		return raw, nil, nil
	}
	rebuilt, err := c.ReplaceBlocks(map[uint32][]byte{BlockInventory: cur})
	if err != nil {
		return nil, nil, err
	}
	return rebuilt, actions, nil
}
