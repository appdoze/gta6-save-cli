package gta6

import (
	"fmt"
	"strings"

	"gta6-save-cli/internal/jsav"
)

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
	Requested    []string     `json:"requested"`
	Actions      []string     `json:"actions"`
	BeforeIssues int          `json:"before_issues"`
	AfterIssues  int          `json:"after_issues"`
	Applied      bool         `json:"applied"`
	BackupPath   string       `json:"backup_path,omitempty"`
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

	// Check inventory: duplicate UIDs, garage count > 40, aircraft in garage, over-cap cash
	if inv, ok, err := c.DecodeBlock(BlockInventory); err == nil && ok && inv != nil {
		dups := findDuplicateInventoryUIDs(inv)
		if len(dups) > 0 {
			rep.DuplicateInventoryUIDs = dups
			rep.Issues = append(rep.Issues, DoctorIssue{
				ID:         "duplicate_uids",
				Severity:   "warning",
				Message:    fmt.Sprintf("%d duplicate 64-bit inventory instance ID(s) shared between Lucia and Jason", len(dups)),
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
		// Verify parallel column lengths and master item index ($0xabb1e011) across all 5 tables
		rep.Issues = append(rep.Issues, checkInventoryTableIntegrity(inv)...)
	}

	// Check Active Ped health bounds (in GTA VI, base health is 100..250 while capacity field is 0..100)
	if ped, ok, err := c.DecodeBlock(BlockActivePed); err == nil && ok && ped != nil {
		hp, okHP := asFloat64(ped["$0x0834e1d0"])
		if okHP && (hp <= 0 || hp > 1000) {
			rep.Issues = append(rep.Issues, DoctorIssue{
				ID:         "health_bounds",
				Severity:   "warning",
				Message:    fmt.Sprintf("active character health %.2f out of sane bounds (1..1000)", hp),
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

	return rep
}

// Repair executes one or more surgical Save Doctor repairs ("uids", "health", "money-caps", "remove-aircraft", "all").
func Repair(raw []byte, repairs []string) ([]byte, []string, error) {
	want := make(map[string]bool)
	for _, r := range repairs {
		for _, p := range strings.Split(r, ",") {
			t := strings.ToLower(strings.TrimSpace(p))
			if t != "" {
				want[t] = true
			}
		}
	}
	if want["all"] {
		want["uids"] = true
		want["health"] = true
		want["money-caps"] = true
	}

	cur := raw
	var actions []string

	// 1. Repair duplicate inventory UIDs between Lucia (inv[0]) and Jason (inv[1])
	if want["uids"] {
		c, err := jsav.Parse(cur)
		if err != nil {
			return nil, nil, err
		}
		if inv, ok, err := c.DecodeBlock(BlockInventory); err == nil && ok && inv != nil {
			dups := findDuplicateInventoryUIDs(inv)
			if len(dups) > 0 {
				containers := inv["$0x789bdd41"].([]any)
				sub0 := containers[0].(map[string]any)["$0xfc8f2620"].(map[string]any)
				sub1 := containers[1].(map[string]any)["$0xfc8f2620"].(map[string]any)
				u0 := extractInt64Data(sub0["$0xb4bfeab1"])
				u1 := extractInt64Data(sub1["$0xb4bfeab1"])
				used := make(map[int64]bool, len(u0)+len(u1))
				var nextUID int64 = 1000000000000
				for _, u := range u0 {
					used[u] = true
					if u > nextUID {
						nextUID = u
					}
				}
				for _, u := range u1 {
					used[u] = true
					if u > nextUID {
						nextUID = u
					}
				}
				dupSet := make(map[int64]bool, len(dups))
				for _, d := range dups {
					dupSet[d] = true
				}
				fixed := 0
				for i, u := range u1 {
					if dupSet[u] {
						nextUID++
						for used[nextUID] {
							nextUID++
						}
						u1[i] = nextUID
						used[nextUID] = true
						fixed++
					}
				}
				if fixed > 0 {
					blkBytes, _ := c.BlockBytes(BlockInventory)
					ent, _ := c.ResolveBlock(fmt.Sprintf("0x%08x", BlockInventory))
					path := jsav.ExpandBlockPath(ent, blkBytes, "$0x789bdd41.1.$0xfc8f2620.$0xb4bfeab1.$data")
					newBlk, _, _, err := jsav.EditJSONPath(blkBytes, path, formatInt64ArrayJSON(u1), false)
					if err != nil {
						return nil, nil, fmt.Errorf("repair uids: %w", err)
					}
					cur, err = c.ReplaceBlocks(map[uint32][]byte{BlockInventory: newBlk})
					if err != nil {
						return nil, nil, err
					}
					actions = append(actions, fmt.Sprintf("reassigned %d duplicate UID(s) in Jason's inventory", fixed))
				}
			}
		}
	}

	// 2. Repair active ped health bounds
	if want["health"] {
		c, err := jsav.Parse(cur)
		if err != nil {
			return nil, nil, err
		}
		if ped, ok, err := c.DecodeBlock(BlockActivePed); err == nil && ok && ped != nil {
			hp, okHP := asFloat64(ped["$0x0834e1d0"])
			maxHP, okMHP := asFloat64(ped["$0x4802abf7"])
			if okHP && okMHP && maxHP > 0 && (hp <= 0 || hp > maxHP) {
				blkBytes, _ := c.BlockBytes(BlockActivePed)
				ent, _ := c.ResolveBlock(fmt.Sprintf("0x%08x", BlockActivePed))
				path := jsav.ExpandBlockPath(ent, blkBytes, "$0x0834e1d0")
				newBlk, _, _, err := jsav.EditJSONPath(blkBytes, path, formatFloat6(maxHP), false)
				if err != nil {
					return nil, nil, err
				}
				cur, err = c.ReplaceBlocks(map[uint32][]byte{BlockActivePed: newBlk})
				if err != nil {
					return nil, nil, err
				}
				actions = append(actions, fmt.Sprintf("clamped active character health %.2f -> %.2f", hp, maxHP))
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

	return cur, actions, nil
}

func checkInventoryTableIntegrity(inv map[string]any) []DoctorIssue {
	var issues []DoctorIssue
	containers, _ := inv["$0x789bdd41"].([]any)
	tables := []string{"$0xfc8f2620", "$0x6ebbccb1", "$0xc500ddf4", "$0x9098d12e", "$0x1085013f"}
	names := []string{"Lucia", "Jason"}
	for ci, rawC := range containers {
		cm, ok := rawC.(map[string]any)
		if !ok {
			continue
		}
		who := fmt.Sprintf("Inventory %d", ci)
		if ci < len(names) {
			who = names[ci]
		}
		expected := make(map[int64]bool)
		for ti, tkey := range tables {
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
			for r := 0; r < n; r++ {
				expected[(int64(r)<<4)|int64(ti+1)] = true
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
	}
	return issues
}
