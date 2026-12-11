package main

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"

	"gta6-save-cli/internal/api"
	"gta6-save-cli/internal/asav"
	"gta6-save-cli/internal/catalog"
	"gta6-save-cli/internal/gta6"
	"gta6-save-cli/internal/joaat"
	"gta6-save-cli/internal/jsav"
)

const version = "2.0.0"

func usage(w io.Writer) {
	fmt.Fprintf(w, `gta6lab v%s — Zero-dependency GTA VI CLI Save Editor (PS5 / Xbox / Victory / Whiplash JSAV & ASAV)

Safety defaults:
  - Every mutating command previews changes in DRY-RUN mode by default.
  - Pass --apply to commit changes atomically with .orig.bak + timestamped .bak snapshots.
  - Works directly on raw SARC0000/memory.dat files OR inside decoded ZIPs via --zip-entry.
  - Pass --if-sha256 <hex> on any mutating command to refuse --apply if the save changed since preview (input_sha256 is printed on every dry-run).
  - Pass --out-manual <path> on any mutating command [untested on PS5] to redirect an oversized memory.dat Autosave edit into a manual save slot (e.g. SARC0000) without touching memory.dat.

Commands:
  Phase 1 — Diagnostics, Doctor, Semantic Diff, Hash Lookup & Undo:
    gta6lab inspect     --file <save|zip> [--zip-entry <entry>] [--full]
    gta6lab doctor      --file <save|zip> [--zip-entry <entry>] [--repair uids|parents|dupes|health|money-caps|jason-strength|standout-serials|make-spendable|remove-aircraft|clear-cheat-flag|strip-trackers|strip-outfit-hiders|unlock-state15|reset-vest|all] [--apply]
    gta6lab diff        --a <save1> [--a-zip-entry <e>] --b <save2> [--b-zip-entry <e>]
    gta6lab hash        [--joaat <name>] [--hash <0x...>] [--find <text>] [--db <hashes.tsv>] [--max 50]
    gta6lab blocks      --file <save|zip> [--zip-entry <entry>] [--find <hash-or-text>]
    gta6lab raw-edit    --file <save|zip> [--zip-entry <entry>] --block <hash|code:N|script:N> --path <dot.path> [--set <json>] [--create] [--apply]
    gta6lab zip-list    --file <save.zip>
    gta6lab undo        --file <save|zip> [--list | --orig] [--apply]

  Phase 2 — Core Safe Editors (Money, Player, World, Cheats):
    gta6lab money       --file <save|zip> [--zip-entry <entry>] [--lucia-cash 20k] [--jason-cash 20k] [--bank 1.5m] [--savings "$2,000,000"] [--house-stash 20k] [--rainy-day 1m] [--clear-cheat-flag] [--make-spendable] [--max] [--force-frozen] [--apply]
    gta6lab player      --file <save|zip> [--zip-entry <entry>] [--active lucia|jason] [--health N] [--max-health N] [--armour N] [--relationship N] [--rel-level 0..4] [--rel-locked true|false] [--criminal-profile F] [--lucia-profile F] [--jason-profile F] [--special-meter 1..100] [--skills 1..99] [--strength 0..4] [--cardio 0..3] [--focus 0..3] [--levels-char both|lucia|jason] [--levels-max] [--unlock-phone-apps] [--apply]
    gta6lab world       --file <save|zip> [--zip-entry <entry>] [--list-teleports] [--time HH:MM:SS] [--date YYYY-MM-DD] [--teleport x,y,z|spot-id|place] [--reveal-map [--leave-region <name|auto> (experimental)]] [--fog-from <donor>] [--apply]
    gta6lab cheats      --file <save|zip> [--zip-entry <entry>] [--set cheats|achievements|all|0x...] [--allow-before-ending] [--apply]

  Phase 3 — Armory, Consumables, Tools & Wardrobe:
    gta6lab armory      --file <save|zip> [--zip-entry <entry>] [--list-standout-weapons] [--add-standout-weapon <name|hex|all> (experimental)] [--safe-ammo | --ammo-cap N] [--allow-overcap] [--max-consumables] [--grant-tools] [--apply]
    gta6lab wardrobe    --file <save|zip> [--zip-entry <entry>] [--list-outfits [--outfit-char lucia|jason]] [--add-outfit <id|name> [--outfit-char lucia|jason]] [--clear-outfit <0xslot> --outfit-char lucia|jason] [--reset-vest] [--strip-outfit-hiders] [--unlock-state15] [--apply]

  Phase 4 — Garage, Properties, Vehicles & Donor Transplant:
    gta6lab garage      --file <save|zip> [--zip-entry <entry>] [--list | --list-properties | --list-plate-designs | --list-police | --fix-standout-serials | --give-property <name|hash|all-garages> [--allow-experimental] | --upgrade-idx <N|all> [--upgrades turbo,transmission,nitrous] | --list-stolen | --keep-stolen all|idx|0x...|name (experimental) | --untag all|idx|0x... (experimental) | --add-big rhino|brigade|marshall|all | --add-car <name|hash> [--police [--police-marking <dept>]] [--allow-aircraft] [--allow-experimental] | --import-car <car.json> | --set-plate-idx N [--plate "AAA  BBB"] [--plate-design <name|hex>] [--allow-experimental] | --remove N,M | --remove-aircraft | --unlock-tracker-removal | --strip-trackers (experimental) | --export-idx N --out car.json] [--apply]
    gta6lab transplant  --from <donor> [--from-zip-entry <e>] --to <target> [--to-zip-entry <e>] --subsystems fog,challenges,tools,looks,clock,relationship [--apply]

  Phase 5 — Presets (100%% & Modded), Real 100%% Completion, Recipes & Layer-2 ASAV:
    gta6lab preset      --file <save|zip> [--zip-entry <entry>] --name <100pct|modded-mega|clean-doctor> [--keep-aircraft] [--force-frozen] [--apply]
    gta6lab complete    --file <save|zip> [--zip-entry <entry>] [--real-stunts] [--real-robberies] [--real-races] [--real-races-full] [--real-collectibles] [--real-drones] [--real-hoops] [--real-all] [--real-extras] [--unlock-activities] [--complete-discovery] [--house-repairs] [--overall 0..100] [--story 0..100] [--apply]
    gta6lab recipe      --file <save|zip> [--zip-entry <entry>] --recipe <preset.json> [--apply]
    gta6lab asav-inspect --file <asav|zip> [--zip-entry <entry>]
    gta6lab asav-decrypt --file <asav|zip> [--zip-entry <entry>] --key-file <keys.json> --out <SARC.jsav> [--force]
    gta6lab asav-encrypt --file <jsav|zip> [--zip-entry <entry>] --template <orig_asav> [--template-zip-entry <e>] --key-file <keys.json> --out <SARC.asav> [--force]
    gta6lab asav-convert --file <asav|zip> [--zip-entry <entry>] --to <ps5|xbox> --key-file <keys.json> --out <SARC.asav> [--out-header <Save_Game_Header>] [--force]

  Unified Data Catalog & Local REST API (hashdb, cheats61, xenoking, save-garage, ViceHex, starocean101, six.mics.dev):
    gta6lab catalog-sync   [--cache <dir>] [--sources all|full|hashdb,community,cheats61,xenoking,savegarage,vicehex,starocean101,sixmics] (exits 1 if any file fails to download)
    gta6lab catalog-status [--cache <dir>]
    gta6lab catalog-search [--cache <dir>] [--category all|vehicles|weapons|cheats|items|sections|stats|outfits|places|explorer] [--q <text>] [--hash <0x...>] [--limit 50]
    gta6lab api-serve      [--listen 127.0.0.1:7286] [--allow-lan] [--token <secret> | --no-auth] [--allow-any-path] [--cache <dir>] [--save <path>] [--zip-entry <entry>]
`, version)
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

type applyReport struct {
	File        string   `json:"file"`
	OutManual   string   `json:"out_manual,omitempty"`
	InputSHA256 string   `json:"input_sha256,omitempty"`
	Actions     []string `json:"actions"`
	OldSize     int      `json:"old_size"`
	NewSize     int      `json:"new_size"`
	Changed     bool     `json:"changed"`
	Applied     bool     `json:"applied"`
	BackupPath  string   `json:"backup_path,omitempty"`
	SHA256      string   `json:"sha256,omitempty"`
}

func normalizeSHA256Guard(s string) (string, error) {
	v := strings.TrimSpace(s)
	if v == "" {
		return "", nil
	}
	v = strings.TrimPrefix(strings.ToLower(v), "sha256:")
	if len(v) != 64 {
		return "", fmt.Errorf("--if-sha256 must be a 64-character hex SHA-256 digest (got %q)", s)
	}
	if _, err := hex.DecodeString(v); err != nil {
		return "", fmt.Errorf("--if-sha256 invalid hex digest %q: %w", s, err)
	}
	return v, nil
}

func extractGlobalMutationFlags(args []string) (outManual string, ifSHA256 string, rest []string, err error) {
	rest = make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--out-manual" || a == "-out-manual" {
			if i+1 >= len(args) {
				return "", "", nil, fmt.Errorf("--out-manual requires a destination manual save path (e.g. SARC0000)")
			}
			outManual = args[i+1]
			i++
			continue
		}
		if strings.HasPrefix(a, "--out-manual=") {
			outManual = strings.TrimPrefix(a, "--out-manual=")
			continue
		}
		if strings.HasPrefix(a, "-out-manual=") {
			outManual = strings.TrimPrefix(a, "-out-manual=")
			continue
		}
		if a == "--if-sha256" || a == "-if-sha256" {
			if i+1 >= len(args) {
				return "", "", nil, fmt.Errorf("--if-sha256 requires a 64-hex SHA-256 digest")
			}
			ifSHA256 = args[i+1]
			i++
			continue
		}
		if strings.HasPrefix(a, "--if-sha256=") {
			ifSHA256 = strings.TrimPrefix(a, "--if-sha256=")
			continue
		}
		if strings.HasPrefix(a, "-if-sha256=") {
			ifSHA256 = strings.TrimPrefix(a, "-if-sha256=")
			continue
		}
		rest = append(rest, a)
	}
	ifSHA256, err = normalizeSHA256Guard(ifSHA256)
	if err != nil {
		return "", "", nil, err
	}
	return outManual, ifSHA256, rest, nil
}

func checkIfSHA256(targetDisplay string, oldRaw []byte, expectedSHA string) (string, error) {
	inSum := sha256.Sum256(oldRaw)
	actual := hex.EncodeToString(inSum[:])
	if expectedSHA != "" && !strings.EqualFold(actual, expectedSHA) {
		return actual, fmt.Errorf("refusing write to %s: --if-sha256 mismatch (file changed since preview; expected %s, got %s)", targetDisplay, expectedSHA, actual)
	}
	return actual, nil
}

func finishMutationWithManual(t jsav.Target, outManual, ifSHA256 string, oldRaw, newRaw []byte, actions []string, apply bool, stdout, stderr io.Writer) int {
	// U6: Check --if-sha256 optimistic concurrency guard before writing (also validated in dry-run)
	inputSHA, shaErr := checkIfSHA256(t.Display(), oldRaw, ifSHA256)
	if shaErr != nil {
		fmt.Fprintln(stderr, "error:", shaErr)
		return 1
	}
	// R6 + Upgrade #5a: Enforce the PS5 2,080,000-byte Autosave limit (memory.dat / sdimg_sce_sdmemory)
	// unless the user redirected output to a manual save slot via --out-manual <path>.
	if outManual != "" {
		if jsav.IsAutosaveTarget(jsav.Target{File: outManual}) {
			fmt.Fprintf(stderr, "error: --out-manual destination %q cannot itself be an autosave file (use a manual save name such as SARC0000)\n", outManual)
			return 1
		}
	} else if jsav.IsAutosaveTarget(t) && len(newRaw) > jsav.AutosaveMaxJSAVSize {
		fmt.Fprintf(stderr, "error: refusing %s edit: resulting autosave size %d bytes exceeds safe PS5 maximum %d bytes (pass --out-manual SARC0000 to write the edited save into a manual save slot instead)\n", t.Display(), len(newRaw), jsav.AutosaveMaxJSAVSize)
		return 1
	}
	changed := !bytes.Equal(oldRaw, newRaw)
	rep := applyReport{
		File:        t.Display(),
		OutManual:   outManual,
		InputSHA256: inputSHA,
		Actions:     actions,
		OldSize:     len(oldRaw),
		NewSize:     len(newRaw),
		Changed:     changed,
		Applied:     apply && changed,
	}
	if rep.Actions == nil {
		rep.Actions = []string{}
	}
	// G13: If nothing actually changed in the save, never write, never create a backup, and report applied=false!
	if !changed {
		if len(rep.Actions) == 0 {
			rep.Actions = []string{"no changes made to save"}
		}
		printJSON(stdout, rep)
		return 0
	}
	if apply {
		var (
			bak string
			err error
		)
		if outManual != "" {
			if _, statErr := os.Stat(outManual); statErr == nil {
				bak, err = jsav.WriteTarget(jsav.Target{File: outManual}, newRaw)
			} else {
				err = jsav.AtomicWrite(outManual, newRaw)
			}
		} else {
			bak, err = jsav.WriteTarget(t, newRaw)
		}
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
		sum := sha256.Sum256(newRaw)
		rep.BackupPath = bak
		rep.SHA256 = hex.EncodeToString(sum[:])
	}
	printJSON(stdout, rep)
	return 0
}

func visitedFlags(fs *flag.FlagSet) map[string]bool {
	seen := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { seen[f.Name] = true })
	return seen
}

func printJSON(w io.Writer, v any) {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}

func parseFlags(fs *flag.FlagSet, args []string, stdout, stderr io.Writer) (int, bool) {
	fs.SetOutput(io.Discard)
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			fs.SetOutput(stdout)
			fs.Usage()
			return 0, true
		}
		fmt.Fprintln(stderr, "error:", err)
		return 1, true
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "error: unexpected positional argument(s): %v\n", fs.Args())
		return 1, true
	}
	return 0, false
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		usage(stdout)
		return 0
	}
	if args[0] == "-v" || args[0] == "--version" || args[0] == "version" {
		fmt.Fprintf(stdout, "gta6lab v%s\n", version)
		return 0
	}

	sub := args[0]
	outManual, ifSHA256, subArgs, err := extractGlobalMutationFlags(args[1:])
	if err != nil {
		fmt.Fprintln(stderr, "error:", err)
		return 1
	}
	finishMutation := func(t jsav.Target, oldRaw, newRaw []byte, actions []string, apply bool, stdout, stderr io.Writer) int {
		return finishMutationWithManual(t, outManual, ifSHA256, oldRaw, newRaw, actions, apply, stdout, stderr)
	}

	switch sub {
	case "inspect":
		fs := flag.NewFlagSet("inspect", flag.ContinueOnError)
		file := fs.String("file", "", "Path to decoded GTA VI JSAV save or ZIP")
		ze := fs.String("zip-entry", "", "Optional entry inside ZIP")
		full := fs.Bool("full", false, "Include full vehicle list (with plates) and unlockable tools")
		if code, done := parseFlags(fs, subArgs, stdout, stderr); done {
			return code
		}
		if *file == "" {
			fmt.Fprintln(stderr, "error: --file is required")
			return 1
		}
		t := jsav.Target{File: *file, ZipEntry: *ze}
		raw, err := jsav.ReadTarget(t)
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
		rep, err := gta6.Inspect(raw, t.Display(), *full)
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
		if *full {
			if cat, err := catalog.Load(""); err == nil {
				for i := range rep.Inventory.Vehicles {
					if h, err := joaat.ParseHash(rep.Inventory.Vehicles[i].ModelHash); err == nil {
						if spec, ok := cat.VehicleName(h); ok && strings.HasPrefix(rep.Inventory.Vehicles[i].Name, "0x") && spec.Name != "" {
							rep.Inventory.Vehicles[i].Name = spec.Name
						}
					}
				}
			}
		}
		printJSON(stdout, rep)
		return 0

	case "doctor":
		fs := flag.NewFlagSet("doctor", flag.ContinueOnError)
		file := fs.String("file", "", "Path to decoded GTA VI JSAV save or ZIP")
		ze := fs.String("zip-entry", "", "Optional entry inside ZIP")
		repair := fs.String("repair", "", "Comma-separated repairs: dupes, uids, parents, health, money-caps, jason-strength, make-spendable, remove-aircraft, clear-cheat-flag, strip-trackers, strip-outfit-hiders, unlock-state15, reset-vest, all (all runs: dupes, uids, parents, health, money-caps, jason-strength)")
		apply := fs.Bool("apply", false, "Commit repairs (default: dry-run preview)")
		if code, done := parseFlags(fs, subArgs, stdout, stderr); done {
			return code
		}
		if *file == "" {
			fmt.Fprintln(stderr, "error: --file is required")
			return 1
		}
		t := jsav.Target{File: *file, ZipEntry: *ze}
		raw, err := jsav.ReadTarget(t)
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
		before, err := gta6.RunDoctor(raw)
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
		if *repair == "" {
			printJSON(stdout, before)
			return 0
		}
		inputSHA, shaErr := checkIfSHA256(t.Display(), raw, ifSHA256)
		if shaErr != nil {
			fmt.Fprintln(stderr, "error:", shaErr)
			return 1
		}
		fixed, actions, err := gta6.Repair(raw, []string{*repair})
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
		after, err := gta6.RunDoctor(fixed)
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
		changed := !bytes.Equal(raw, fixed)
		res := gta6.RepairResult{
			File:         t.Display(),
			InputSHA256:  inputSHA,
			Requested:    strings.Split(*repair, ","),
			Actions:      actions,
			BeforeIssues: len(before.Issues),
			AfterIssues:  len(after.Issues),
			Applied:      *apply && changed,
			AfterReport:  after,
		}
		if res.Actions == nil {
			res.Actions = []string{}
		}
		// W3: Never write or create backups when nothing changed in the save!
		if !changed {
			if len(res.Actions) == 0 {
				res.Actions = []string{"no changes made to save"}
			}
			printJSON(stdout, res)
			return 0
		}
		if *apply {
			bak, err := jsav.WriteTarget(t, fixed)
			if err != nil {
				fmt.Fprintln(stderr, "error:", err)
				return 1
			}
			sum := sha256.Sum256(fixed)
			res.BackupPath = bak
			res.SHA256 = hex.EncodeToString(sum[:])
		}
		printJSON(stdout, res)
		return 0

	case "diff":
		fs := flag.NewFlagSet("diff", flag.ContinueOnError)
		aFile := fs.String("a", "", "First save file or ZIP")
		aZE := fs.String("a-zip-entry", "", "Optional ZIP entry for --a")
		bFile := fs.String("b", "", "Second save file or ZIP")
		bZE := fs.String("b-zip-entry", "", "Optional ZIP entry for --b")
		if code, done := parseFlags(fs, subArgs, stdout, stderr); done {
			return code
		}
		if *aFile == "" || *bFile == "" {
			fmt.Fprintln(stderr, "error: --a and --b are required")
			return 1
		}
		tA := jsav.Target{File: *aFile, ZipEntry: *aZE}
		tB := jsav.Target{File: *bFile, ZipEntry: *bZE}
		rawA, err := jsav.ReadTarget(tA)
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
		rawB, err := jsav.ReadTarget(tB)
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
		rep, err := gta6.Diff(rawA, rawB, tA.Display(), tB.Display())
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
		printJSON(stdout, rep)
		return 0

	case "hash":
		fs := flag.NewFlagSet("hash", flag.ContinueOnError)
		joaatIn := fs.String("joaat", "", "Compute Rockstar JOAAT-32 hash for a string")
		hashIn := fs.String("hash", "", "Look up a hex/decimal hash in --db or built-in tables")
		findIn := fs.String("find", "", "Substring search inside --db TSV")
		dbPath := fs.String("db", "", "Optional path to TSV hash database (e.g. MIT gta6-hash-database)")
		maxHits := fs.Int("max", 50, "Max matches to return")
		if code, done := parseFlags(fs, subArgs, stdout, stderr); done {
			return code
		}
		if *joaatIn != "" {
			h := joaat.Hash(*joaatIn)
			printJSON(stdout, map[string]any{
				"input":    *joaatIn,
				"hex":      joaat.FormatHex(h),
				"json_key": "$" + joaat.FormatHex(h),
				"u32":      h,
				"i32":      int32(h),
			})
			return 0
		}
		var wantH *uint32
		if *hashIn != "" {
			h, err := joaat.ParseHash(*hashIn)
			if err != nil {
				fmt.Fprintln(stderr, "error:", err)
				return 1
			}
			wantH = &h
		}
		if *dbPath != "" {
			hits, err := joaat.LookupTSV(*dbPath, wantH, *findIn, *maxHits)
			if err != nil {
				fmt.Fprintln(stderr, "error:", err)
				return 1
			}
			printJSON(stdout, hits)
			return 0
		}
		if wantH != nil {
			out := map[string]any{
				"hex": joaat.FormatHex(*wantH),
				"u32": *wantH,
				"i32": int32(*wantH),
			}
			if vName, ok := gta6.KnownVehicleNames[*wantH]; ok {
				out["vehicle_name"] = vName
				out["aircraft_risk"] = gta6.RiskyAircraftModels[*wantH]
			}
			for _, kt := range gta6.KnownTools {
				if kt.Hash == *wantH {
					out["tool_name"] = kt.Name
				}
			}
			if item, ok := joaat.LookupBuiltinItem(*wantH); ok {
				out["builtin_item"] = item
			}
			if cat, err := catalog.Load(""); err == nil {
				if matches := cat.LookupHash(*wantH); len(matches) > 0 {
					out["catalog_matches"] = matches
				}
				if spec, ok := cat.VehicleName(*wantH); ok {
					out["catalog_vehicle"] = spec
				}
			}
			printJSON(stdout, out)
			return 0
		}
		if *findIn != "" {
			hits := joaat.SearchBuiltinItems(*findIn, *maxHits)
			printJSON(stdout, hits)
			return 0
		}
		fmt.Fprintln(stderr, "error: specify --joaat <name>, --hash <0x...>, --find <text>, or --db <tsv> --find <text>")
		return 1

	case "blocks":
		fs := flag.NewFlagSet("blocks", flag.ContinueOnError)
		file := fs.String("file", "", "Path to JSAV save or ZIP")
		ze := fs.String("zip-entry", "", "Optional ZIP entry")
		find := fs.String("find", "", "Optional substring/hash filter")
		if code, done := parseFlags(fs, subArgs, stdout, stderr); done {
			return code
		}
		if *file == "" {
			fmt.Fprintln(stderr, "error: --file is required")
			return 1
		}
		t := jsav.Target{File: *file, ZipEntry: *ze}
		raw, err := jsav.ReadTarget(t)
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
		rep, err := jsav.InspectBytes(raw, t.Display(), *find)
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
		if cat, err := catalog.Load(""); err == nil && len(cat.Sections) > 0 {
			type enrichedBlock struct {
				jsav.BlockEntry
				SectionName string `json:"section_name,omitempty"`
			}
			eb := make([]enrichedBlock, len(rep.Blocks))
			for i, b := range rep.Blocks {
				eb[i] = enrichedBlock{BlockEntry: b, SectionName: cat.SectionName(b.HashU32)}
			}
			printJSON(stdout, map[string]any{
				"file":               rep.File,
				"version":            rep.Version,
				"size_bytes":         rep.SizeBytes,
				"aligned_16":         rep.Aligned16,
				"sha256":             rep.SHA256,
				"json_offset":        rep.JSONOffset,
				"json_length":        rep.JSONLength,
				"code_block_count":   rep.CodeBlockCount,
				"script_block_count": rep.ScriptBlockCount,
				"blocks":             eb,
			})
			return 0
		}
		printJSON(stdout, rep)
		return 0

	case "raw-edit":
		fs := flag.NewFlagSet("raw-edit", flag.ContinueOnError)
		file := fs.String("file", "", "Path to JSAV save or ZIP")
		ze := fs.String("zip-entry", "", "Optional ZIP entry")
		blk := fs.String("block", "", "Block hash (0x...), code:N, script:N, or index")
		dotPath := fs.String("path", "", "Dot-separated JSON path inside block")
		setVal := fs.String("set", "", "Optional JSON literal to write (omit to read)")
		create := fs.Bool("create", false, "Allow creating missing leaf key")
		apply := fs.Bool("apply", false, "Commit changes (default: dry-run)")
		if code, done := parseFlags(fs, subArgs, stdout, stderr); done {
			return code
		}
		if *file == "" || *blk == "" {
			fmt.Fprintln(stderr, "error: --file and --block are required")
			return 1
		}
		setGiven := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "set" {
				setGiven = true
			}
		})
		t := jsav.Target{File: *file, ZipEntry: *ze}
		if !setGiven {
			val, err := jsav.GetBlock(t, *blk, *dotPath)
			if err != nil {
				fmt.Fprintln(stderr, "error:", err)
				return 1
			}
			fmt.Fprintln(stdout, val)
			return 0
		}
		if ifSHA256 != "" {
			rawCheck, rErr := jsav.ReadTarget(t)
			if rErr != nil {
				fmt.Fprintln(stderr, "error:", rErr)
				return 1
			}
			if _, shaErr := checkIfSHA256(t.Display(), rawCheck, ifSHA256); shaErr != nil {
				fmt.Fprintln(stderr, "error:", shaErr)
				return 1
			}
		}
		res, err := jsav.EditBlock(t, *blk, *dotPath, *setVal, *create, *apply)
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
		printJSON(stdout, res)
		return 0

	case "zip-list":
		fs := flag.NewFlagSet("zip-list", flag.ContinueOnError)
		file := fs.String("file", "", "Path to ZIP archive")
		if code, done := parseFlags(fs, subArgs, stdout, stderr); done {
			return code
		}
		if *file == "" {
			fmt.Fprintln(stderr, "error: --file is required")
			return 1
		}
		entries, err := jsav.ListZipEntries(*file)
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
		printJSON(stdout, entries)
		return 0

	case "undo":
		fs := flag.NewFlagSet("undo", flag.ContinueOnError)
		file := fs.String("file", "", "Path to save file or ZIP")
		listOnly := fs.Bool("list", false, "List .bak snapshots")
		orig := fs.Bool("orig", false, "Restore .orig.bak instead of newest .bak")
		apply := fs.Bool("apply", false, "Commit rollback (default: dry-run)")
		if code, done := parseFlags(fs, subArgs, stdout, stderr); done {
			return code
		}
		if *file == "" {
			fmt.Fprintln(stderr, "error: --file is required")
			return 1
		}
		if *listOnly {
			baks, err := jsav.ListBackups(*file)
			if err != nil {
				fmt.Fprintln(stderr, "error:", err)
				return 1
			}
			printJSON(stdout, baks)
			return 0
		}
		chosen, safetyBak, err := jsav.RestoreBackup(*file, *orig, *apply)
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
		printJSON(stdout, map[string]any{
			"file":          *file,
			"restore_from":  chosen.Path,
			"restore_orig":  chosen.IsOrig,
			"applied":       *apply,
			"safety_backup": safetyBak,
		})
		return 0

	case "money":
		fs := flag.NewFlagSet("money", flag.ContinueOnError)
		file := fs.String("file", "", "Path to JSAV save or ZIP")
		ze := fs.String("zip-entry", "", "Optional ZIP entry")
		luciaStr := fs.String("lucia-cash", "", "Set Lucia pocket cash (0..20000; accepts 20k, $20,000, etc.)")
		jasonStr := fs.String("jason-cash", "", "Set Jason pocket cash (0..20000; accepts 20k, $20,000, etc.)")
		bankStr := fs.String("bank", "", "Set checking/bank balance (0..2000000; accepts 20k, 1.5m, $20,000, etc.)")
		savingsStr := fs.String("savings", "", "Set Family Savings (0..2000000; accepts 2m, $2,000,000, etc.)")
		houseStashStr := fs.String("house-stash", "", "Set house stash cash box 0xf03af3b9 (0..20000; accepts 20k, etc.)")
		rainyDayStr := fs.String("rainy-day", "", "Set Jason's Rainy Day Fund 0x809f0363 (0..1000000; accepts 1m, etc.)")
		clearCheat := fs.Bool("clear-cheat-flag", false, "Clear moneyCheated flag ($0xa3808255 in SimpleVariables) to 0")
		makeSpendable := fs.Bool("make-spendable", false, "Remove excess extra bank stacks & foreign boxes and fill normal spendable checking boxes (up to $2,000,000)")
		maxAll := fs.Bool("max", false, "Fill all existing money boxes (including empty checking boxes) to safe caps")
		forceFrozen := fs.Bool("force-frozen", false, "Override early-story frozen bank account guard")
		apply := fs.Bool("apply", false, "Commit edits (default: dry-run)")
		if code, done := parseFlags(fs, subArgs, stdout, stderr); done {
			return code
		}
		if *file == "" {
			fmt.Fprintln(stderr, "error: --file is required")
			return 1
		}
		passed := visitedFlags(fs)
		req := gta6.MoneyEdit{MaxAll: *maxAll, ForceFrozen: *forceFrozen, ClearCheatFlag: *clearCheat, MakeSpendable: *makeSpendable}
		parseAmtFlag := func(name, val string) (*int64, error) {
			v, err := gta6.ParseMoneyAmount(val)
			if err != nil {
				return nil, fmt.Errorf("--%s: %w", name, err)
			}
			return &v, nil
		}
		if passed["lucia-cash"] {
			v, err := parseAmtFlag("lucia-cash", *luciaStr)
			if err != nil {
				fmt.Fprintln(stderr, "error:", err)
				return 1
			}
			req.LuciaCash = v
		}
		if passed["jason-cash"] {
			v, err := parseAmtFlag("jason-cash", *jasonStr)
			if err != nil {
				fmt.Fprintln(stderr, "error:", err)
				return 1
			}
			req.JasonCash = v
		}
		if passed["bank"] {
			v, err := parseAmtFlag("bank", *bankStr)
			if err != nil {
				fmt.Fprintln(stderr, "error:", err)
				return 1
			}
			req.Bank = v
		}
		if passed["savings"] {
			v, err := parseAmtFlag("savings", *savingsStr)
			if err != nil {
				fmt.Fprintln(stderr, "error:", err)
				return 1
			}
			req.FamilySavings = v
		}
		if passed["house-stash"] {
			v, err := parseAmtFlag("house-stash", *houseStashStr)
			if err != nil {
				fmt.Fprintln(stderr, "error:", err)
				return 1
			}
			req.HouseStash = v
		}
		if passed["rainy-day"] {
			v, err := parseAmtFlag("rainy-day", *rainyDayStr)
			if err != nil {
				fmt.Fprintln(stderr, "error:", err)
				return 1
			}
			req.RainyDayFund = v
		}
		t := jsav.Target{File: *file, ZipEntry: *ze}
		raw, err := jsav.ReadTarget(t)
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
		next, actions, err := gta6.EditMoney(raw, req)
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
		return finishMutation(t, raw, next, actions, *apply, stdout, stderr)

	case "player":
		fs := flag.NewFlagSet("player", flag.ContinueOnError)
		file := fs.String("file", "", "Path to JSAV save or ZIP")
		ze := fs.String("zip-entry", "", "Optional ZIP entry")
		active := fs.String("active", "", "Set active character: lucia or jason")
		hp := fs.Float64("health", -1, "Set current health (1..250)")
		maxHP := fs.Float64("max-health", -1, "Set max health (50..250)")
		arm := fs.Float64("armour", -1, "Set worn vest armour (0..150)")
		rel := fs.Int64("relationship", -1, "Set relationship score (0..100; note: relationship & criminal profile affect the story ending)")
		relLvl := fs.Int64("rel-level", -1, "Set relationship level (0..4)")
		relLock := fs.String("rel-locked", "", "Set relationship locked: true or false (false also clears disabled $0xa166f47a)")
		crimProf := fs.Float64("criminal-profile", 0, "Set both Lucia & Jason criminal profile (-100..+10; new game = -25; respects $0x5a5b3473==3 Irredeemable lock; affects story ending)")
		luProf := fs.Float64("lucia-profile", 0, "Set Lucia criminal profile (-100..+10; respects Irredeemable lock; affects story ending)")
		jaProf := fs.Float64("jason-profile", 0, "Set Jason criminal profile (-100..+10; respects Irredeemable lock; affects story ending)")
		specialMeter := fs.Int("special-meter", 0, "[EXPERIMENTAL] Raise Lucia & Jason special meter (slot 24 in $0x749dbb9e, 1..100, raise-only)")
		skills := fs.Int("skills", 0, "[EXPERIMENTAL] Raise Lucia & Jason skills (slots 9,10,13,14,15,19,20,35 in $0x749dbb9e, 1..99, raise-only)")
		strength := fs.Int("strength", -1, "[EXPERIMENTAL] Set Strength level in 0x46f14889 + stats (Lucia 0..4, Jason hard-capped 0..3)")
		cardio := fs.Int("cardio", -1, "[EXPERIMENTAL] Set Cardio level in 0x46f14889 + stats (0..3)")
		focus := fs.Int("focus", -1, "[EXPERIMENTAL] Set Focus level in 0x46f14889 + stats (0..3)")
		levelsChar := fs.String("levels-char", "both", "Character(s) for --strength/--cardio/--focus/--levels-max: both, lucia, or jason")
		levelsMax := fs.Bool("levels-max", false, "[EXPERIMENTAL] Max Strength/Cardio/Focus (Lucia=4/3/3, Jason=3/3/3 hard-capped)")
		unlockPhone := fs.Bool("unlock-phone-apps", false, "OR phone apps bitfield ($0x13964c2c) with 8111 (unlocks Scooter Bros early)")
		apply := fs.Bool("apply", false, "Commit edits (default: dry-run)")
		if code, done := parseFlags(fs, subArgs, stdout, stderr); done {
			return code
		}
		if *file == "" {
			fmt.Fprintln(stderr, "error: --file is required")
			return 1
		}
		passed := visitedFlags(fs)
		req := gta6.PlayerEdit{ActiveCharacter: *active, UnlockPhoneApps: *unlockPhone}
		if passed["health"] {
			req.Health = hp
		}
		if passed["max-health"] {
			req.MaxHealth = maxHP
		}
		if passed["armour"] {
			req.VestArmour = arm
		}
		if passed["relationship"] {
			req.Relationship = rel
		}
		if passed["rel-level"] {
			req.RelLevel = relLvl
		}
		if passed["criminal-profile"] {
			v1, v2 := *crimProf, *crimProf
			req.LuciaProfile = &v1
			req.JasonProfile = &v2
		}
		if passed["lucia-profile"] {
			req.LuciaProfile = luProf
		}
		if passed["jason-profile"] {
			req.JasonProfile = jaProf
		}
		if passed["special-meter"] {
			req.SpecialMeter = specialMeter
		}
		if passed["skills"] {
			req.Skills = skills
		}
		if *relLock != "" {
			b, err := strconv.ParseBool(*relLock)
			if err != nil {
				fmt.Fprintln(stderr, "error: --rel-locked must be true or false")
				return 1
			}
			req.RelLocked = &b
		}
		lvlReq := gta6.CharacterLevelsEdit{Character: *levelsChar, MaxAll: *levelsMax}
		if passed["strength"] {
			lvlReq.Strength = strength
		}
		if passed["cardio"] {
			lvlReq.Cardio = cardio
		}
		if passed["focus"] {
			lvlReq.Focus = focus
		}
		t := jsav.Target{File: *file, ZipEntry: *ze}
		raw, err := jsav.ReadTarget(t)
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
		next, actions, err := gta6.EditPlayer(raw, req)
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
		if lvlReq.MaxAll || lvlReq.Strength != nil || lvlReq.Cardio != nil || lvlReq.Focus != nil {
			var lvlActs []string
			next, lvlActs, err = gta6.EditCharacterLevels(next, lvlReq)
			if err != nil {
				fmt.Fprintln(stderr, "error:", err)
				return 1
			}
			actions = append(actions, lvlActs...)
		}
		return finishMutation(t, raw, next, actions, *apply, stdout, stderr)

	case "world":
		fs := flag.NewFlagSet("world", flag.ContinueOnError)
		file := fs.String("file", "", "Path to JSAV save or ZIP")
		ze := fs.String("zip-entry", "", "Optional ZIP entry")
		timeStr := fs.String("time", "", "Set world clock HH:MM[:SS]")
		dateStr := fs.String("date", "", "Set world date YYYY-MM-DD")
		listTP := fs.Bool("list-teleports", false, "List all 114 exact ground-level Save Garage v1.57.0 teleport spots (no --file needed)")
		tp := fs.String("teleport", "", "[EXPERIMENTAL — moves active character only; street-level tested on PS5] Teleport to 'x,y,z', spot ID/name (114 exact ground spots), preset, or Leonida POI")
		revealMap := fs.Bool("reveal-map", false, "Reveal all 889 Fog of War regions (52 named + 837 cells, built-in offline) & set Region visited (0x0f4a0603) stats")
		leaveRegion := fs.String("leave-region", "", "[EXPERIMENTAL] With --reveal-map: leave 1 unvisited named region unrevealed/unvisited (e.g. 'auto' or 'Maroon Key') so you can trigger the map-explore trophy yourself")
		fogFrom := fs.String("fog-from", "", "Optional donor save/ZIP whose Fog of War block will be copied")
		fogFromZE := fs.String("fog-from-zip-entry", "", "Optional ZIP entry for --fog-from")
		apply := fs.Bool("apply", false, "Commit edits (default: dry-run)")
		if code, done := parseFlags(fs, subArgs, stdout, stderr); done {
			return code
		}
		if *listTP {
			spots := gta6.ListTeleportSpots()
			printJSON(stdout, map[string]any{"count": len(spots), "spots": spots})
			return 0
		}
		if *file == "" {
			fmt.Fprintln(stderr, "error: --file is required")
			return 1
		}
		if *leaveRegion != "" && !*revealMap {
			fmt.Fprintln(stderr, "error: --leave-region must be used together with --reveal-map")
			return 1
		}
		var fogDonor []byte
		if *fogFrom != "" {
			var err error
			fogDonor, err = jsav.ReadTarget(jsav.Target{File: *fogFrom, ZipEntry: *fogFromZE})
			if err != nil {
				fmt.Fprintln(stderr, "error:", err)
				return 1
			}
		}
		t := jsav.Target{File: *file, ZipEntry: *ze}
		raw, err := jsav.ReadTarget(t)
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
		tpVal := *tp
		if tpVal != "" && !strings.Contains(tpVal, ",") {
			tpLower := strings.ToLower(strings.TrimSpace(tpVal))
			isBuiltinTP := false
			if _, ok := gta6.TeleportPresets[tpLower]; ok {
				isBuiltinTP = true
			}
			for _, sp := range gta6.ExactTeleportSpots {
				if strings.ToLower(sp.ID) == tpLower || strings.ToLower(sp.Label) == tpLower || strings.Contains(strings.ToLower(sp.Area+" "+sp.Label), tpLower) {
					isBuiltinTP = true
					break
				}
			}
			if !isBuiltinTP {
				// Fallback: look up any Leonida POI from the synced catalog
				if cat, err := catalog.Load(""); err == nil {
					res := cat.Search("places", tpVal, 5)
					for _, pl := range res.Places {
						if pl.X != nil && pl.Y != nil {
							z := 25.0
							if pl.Z != nil {
								z = *pl.Z
							}
							tpVal = fmt.Sprintf("%.3f,%.3f,%.3f", *pl.X, *pl.Y, z)
							break
						}
					}
				}
			}
		}
		next, actions, err := gta6.EditWorld(raw, gta6.WorldEdit{
			TimeStr:  *timeStr,
			DateStr:  *dateStr,
			Teleport: tpVal,
			FogDonor: fogDonor,
		})
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
		if *revealMap {
			fogIn := loadCatalogFogRegions("")
			var fogActs []string
			next, fogActs, err = gta6.RevealAllFogWithOptions(next, fogIn, *leaveRegion)
			if err != nil {
				fmt.Fprintln(stderr, "error:", err)
				return 1
			}
			actions = append(actions, fogActs...)
		}
		return finishMutation(t, raw, next, actions, *apply, stdout, stderr)

	case "cheats":
		fs := flag.NewFlagSet("cheats", flag.ContinueOnError)
		file := fs.String("file", "", "Path to JSAV save or ZIP")
		ze := fs.String("zip-entry", "", "Optional ZIP entry")
		setID := fs.String("set", "cheats", "Challenge set(s) to unlock: cheats (all 62 incl. Super Jump), achievements, all, or 0x...")
		allowBeforeEnding := fs.Bool("allow-before-ending", false, "Also set StoryCheatMarker (0xca39875f) so cheats work before finishing the story")
		apply := fs.Bool("apply", false, "Commit edits (default: dry-run)")
		if code, done := parseFlags(fs, subArgs, stdout, stderr); done {
			return code
		}
		if *file == "" {
			fmt.Fprintln(stderr, "error: --file is required")
			return 1
		}
		t := jsav.Target{File: *file, ZipEntry: *ze}
		raw, err := jsav.ReadTarget(t)
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
		next, actions, err := gta6.UnlockChallengeSet(raw, strings.Split(*setID, ","))
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
		if *allowBeforeEnding {
			var bActs []string
			next, bActs, err = gta6.EnableCheatsBeforeEnding(next)
			if err != nil {
				fmt.Fprintln(stderr, "error:", err)
				return 1
			}
			actions = append(actions, bActs...)
		}
		return finishMutation(t, raw, next, actions, *apply, stdout, stderr)

	case "armory":
		fs := flag.NewFlagSet("armory", flag.ContinueOnError)
		file := fs.String("file", "", "Path to JSAV save or ZIP")
		ze := fs.String("zip-entry", "", "Optional ZIP entry")
		listStandout := fs.Bool("list-standout-weapons", false, "List all 66 Save Garage v1.57.0 standout/reward weapon kits (no --file needed)")
		addStandout := fs.String("add-standout-weapon", "", "[EXPERIMENTAL] Add standout/reward weapon kit(s) under owned base guns (name, 0x hash, or 'all')")
		ammoCap := fs.Int64("ammo-cap", 0, "Refill existing ammo rows up to min(cap, per-ammo PS5-safe cap)")
		safeAmmo := fs.Bool("safe-ammo", false, "Refill every existing ammo row to its exact PS5-safe per-ammo cap")
		allowOvercap := fs.Bool("allow-overcap", false, "Allow --ammo-cap above per-ammo PS5-safe caps (up to 999)")
		maxCons := fs.Bool("max-consumables", false, "Fill/insert all 8 PS5-confirmed pocket consumables to safe game caps for Lucia & Jason")
		grantTools := fs.Bool("grant-tools", false, "Grant all 11 known unlockable tools across 0x6df5d2cf / 0x7f587594")
		apply := fs.Bool("apply", false, "Commit edits (default: dry-run)")
		if code, done := parseFlags(fs, subArgs, stdout, stderr); done {
			return code
		}
		if *listStandout {
			ws := gta6.ListStandoutWeapons()
			printJSON(stdout, map[string]any{"count": len(ws), "standout_weapons": ws})
			return 0
		}
		if *file == "" {
			fmt.Fprintln(stderr, "error: --file is required")
			return 1
		}
		t := jsav.Target{File: *file, ZipEntry: *ze}
		raw, err := jsav.ReadTarget(t)
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
		next, actions, err := gta6.EditArmory(raw, gta6.ArmoryEdit{
			RefillAmmoCap:  *ammoCap,
			RefillSafeAmmo: *safeAmmo,
			AllowOvercap:   *allowOvercap,
			GrantAllTools:  *grantTools,
		})
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
		if *maxCons {
			var cActs []string
			next, cActs, err = gta6.MaxConsumables(next, loadCatalogConsumables(""))
			if err != nil {
				fmt.Fprintln(stderr, "error:", err)
				return 1
			}
			actions = append(actions, cActs...)
		}
		if *addStandout != "" {
			var swActs []string
			next, swActs, err = gta6.AddStandoutWeapons(next, *addStandout)
			if err != nil {
				fmt.Fprintln(stderr, "error:", err)
				return 1
			}
			actions = append(actions, swActs...)
		}
		return finishMutation(t, raw, next, actions, *apply, stdout, stderr)

	case "wardrobe":
		fs := flag.NewFlagSet("wardrobe", flag.ContinueOnError)
		file := fs.String("file", "", "Path to JSAV save or ZIP")
		ze := fs.String("zip-entry", "", "Optional ZIP entry")
		listOutfits := fs.Bool("list-outfits", false, "List all 37 PS5-tested saved outfits from Save Garage v1.57.0 (no --file needed)")
		addOutfit := fs.String("add-outfit", "", "Add a PS5-tested saved outfit by ID or name into the first free listed slot (never slot 6 / 0xa1205245)")
		clearOutfit := fs.String("clear-outfit", "", "Clear a saved-outfit slot hash (e.g. 0x563e915a or hidden slot 0xa1205245; requires --outfit-char)")
		outfitChar := fs.String("outfit-char", "", "Character filter for --list-outfits / --add-outfit / --clear-outfit: lucia or jason")
		resetVest := fs.Bool("reset-vest", false, "PS5 vest-color fix: remove permanent vest slots and zero ArmourParts so a new vest color can be bought")
		stripHiders := fs.Bool("strip-outfit-hiders", false, "Remove known PS5 outfit-hiding garment hashes from saved outfits")
		unlockState15 := fs.Bool("unlock-state15", false, "Raise owned garments/weapon variants at unlock state 0 up to state 15 so they show/equip on PS5")
		apply := fs.Bool("apply", false, "Commit edits (default: dry-run)")
		if code, done := parseFlags(fs, subArgs, stdout, stderr); done {
			return code
		}
		if *listOutfits {
			osList := gta6.ListPS5TestedOutfits(*outfitChar)
			printJSON(stdout, map[string]any{"count": len(osList), "outfits": osList})
			return 0
		}
		if *file == "" {
			fmt.Fprintln(stderr, "error: --file is required")
			return 1
		}
		t := jsav.Target{File: *file, ZipEntry: *ze}
		raw, err := jsav.ReadTarget(t)
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
		if *resetVest || *stripHiders || *unlockState15 || *addOutfit != "" || *clearOutfit != "" {
			cur := raw
			var actions []string
			if *clearOutfit != "" {
				slotH, pErr := joaat.ParseHash(*clearOutfit)
				if pErr != nil {
					fmt.Fprintln(stderr, "error: invalid --clear-outfit slot hash:", pErr)
					return 1
				}
				var acts []string
				cur, acts, err = gta6.ClearSavedOutfit(cur, *outfitChar, slotH)
				if err != nil {
					fmt.Fprintln(stderr, "error:", err)
					return 1
				}
				actions = append(actions, acts...)
			}
			if *addOutfit != "" {
				var acts []string
				cur, acts, err = gta6.AddSavedOutfit(cur, *addOutfit, *outfitChar)
				if err != nil {
					fmt.Fprintln(stderr, "error:", err)
					return 1
				}
				actions = append(actions, acts...)
			}
			if *resetVest {
				var acts []string
				cur, acts, err = gta6.ResetBodyArmourVest(cur)
				if err != nil {
					fmt.Fprintln(stderr, "error:", err)
					return 1
				}
				actions = append(actions, acts...)
			}
			if *stripHiders {
				var acts []string
				cur, acts, err = gta6.StripOutfitHiders(cur)
				if err != nil {
					fmt.Fprintln(stderr, "error:", err)
					return 1
				}
				actions = append(actions, acts...)
			}
			if *unlockState15 {
				var acts []string
				cur, acts, err = gta6.UnlockOwnedItemsState15(cur)
				if err != nil {
					fmt.Fprintln(stderr, "error:", err)
					return 1
				}
				actions = append(actions, acts...)
			}
			return finishMutation(t, raw, cur, actions, *apply, stdout, stderr)
		}
		rep, err := gta6.InspectWardrobe(raw, t.Display())
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
		printJSON(stdout, rep)
		return 0

	case "garage":
		fs := flag.NewFlagSet("garage", flag.ContinueOnError)
		file := fs.String("file", "", "Path to JSAV save or ZIP")
		ze := fs.String("zip-entry", "", "Optional ZIP entry")
		list := fs.Bool("list", false, "List all garage vehicles with plates & risk flags")
		listProps := fs.Bool("list-properties", false, "List all 39 known garages & properties with ownership status")
		listPlateDesigns := fs.Bool("list-plate-designs", false, "List all 94 GTA VI license plate background designs (38 shop-sold + 56 specialty/states/military/service/dealer)")
		listPolice := fs.Bool("list-police", false, "List all 40 Save Garage v1.57.0 normal-spec police & emergency vehicle looks (no --file needed)")
		fixStandoutSerials := fs.Bool("fix-standout-serials", false, "Reassign fresh unique serials to garage vehicles whose V_SERIAL collides with V_PRESET or another vehicle (PS5-tested Dec 9)")
		giveProp := fs.String("give-property", "", "Give garage(s)/property by name, 0x hash, or 'all-garages' (safehouses/story/impounds require --allow-experimental)")
		upgradeIdx := fs.String("upgrade-idx", "", "Install PS5-tested performance upgrades on garage vehicle index(es) (e.g. '0', '0,2', or 'all')")
		upgradesList := fs.String("upgrades", "turbo,transmission,nitrous", "Comma-separated upgrades for --upgrade-idx: turbo, transmission, nitrous (or all)")
		listStolen := fs.Bool("list-stolen", false, "List unlisted stolen street vehicles found in block 0x7e56d644 with Keep-it eligibility")
		keepStolen := fs.String("keep-stolen", "", "[EXPERIMENTAL — Neon Tide v0.6.14 trial] Convert stolen street car(s) into owned garage cars (all, index, 0x record ID, or name; strips trackers, keeps fuel/damage/plate, converts stolen police cars to normal spec keeping police parts)")
		untagSel := fs.String("untag", "", "[EXPERIMENTAL — Save Garage 1.49.0, not PS5-tested; requires --allow-experimental] Clear inferred red-tag bit 0x10 on editor-added parked garage car(s) (all, index, or 0x record ID)")
		addCar := fs.String("add-car", "", "Add a vehicle by name, model, or 0x hash (105 offline Starocean101 game templates, PS5-tested normal-spec Police Tempesta/'19 Buffalo, built-in big vehicles, or synced catalog)")
		policeLook := fs.Bool("police", false, "Use PS5-tested normal-spec police look (Tempesta or '19 Buffalo; takes fuel & mod-shop tuning)")
		policeMarking := fs.String("police-marking", "", "Department livery for Police '19 Buffalo (0..8 or name, e.g. 'Leonida Highway Patrol', 'Vice City', 'Capri', 'Vice-Dale', 'Waning Sands', 'Belville')")
		addBig := fs.String("add-big", "", "Add PS5-tested big vehicle(s) callable from ScooterBrothers app: rhino, brigade, marshall, or all")
		importCar := fs.String("import-car", "", "Import a VehicleDonor JSON file (exported via --export-idx)")
		allowAir := fs.Bool("allow-aircraft", false, "Allow adding/importing aircraft models (unsafe on PS5)")
		allowExp := fs.Bool("allow-experimental", false, "Allow adding vehicle builds not yet marked ps5_confirmed")
		plateIdx := fs.Int("set-plate-idx", -1, "Vehicle index whose custom plate text and/or design to edit")
		plateText := fs.String("plate", "", "New 6-char ('GTALAB') or 8-char ('GTA  LAB') ASCII license plate (strips any fixed plate_text override word from Tag 1)")
		plateDesign := fs.String("plate-design", "", "[EXPERIMENTAL] Set vehicle plate background design by name or hex (non-shop designs require --allow-experimental; see --list-plate-designs)")
		removeStr := fs.String("remove", "", "Comma-separated vehicle indices to remove from garage")
		removeAir := fs.Bool("remove-aircraft", false, "Remove risky aircraft models from garage slots")
		unlockTracker := fs.Bool("unlock-tracker-removal", false, "PS5-tested Save Garage 1.48 fix: unlock tracker removal early (Randy's mission flags) so mod shops accept added cars")
		stripTrackers := fs.Bool("strip-trackers", false, "[EXPERIMENTAL — not PS5-tested; prefer --unlock-tracker-removal] Strip advanced_tracker (0xbcd8a25f) from vehicle payloads")
		exportIdx := fs.Int("export-idx", -1, "Export one vehicle donor JSON by index")
		outPath := fs.String("out", "", "Output JSON path for --export-idx (omit to print to stdout)")
		apply := fs.Bool("apply", false, "Commit edits (default: dry-run)")
		if code, done := parseFlags(fs, subArgs, stdout, stderr); done {
			return code
		}
		if *listPlateDesigns {
			designs := gta6.ListPlateDesigns()
			printJSON(stdout, map[string]any{"count": len(designs), "designs": designs})
			return 0
		}
		if *listPolice {
			variants := gta6.ListPoliceVariants()
			printJSON(stdout, map[string]any{"count": len(variants), "police_variants": variants})
			return 0
		}
		if *file == "" {
			fmt.Fprintln(stderr, "error: --file is required")
			return 1
		}
		t := jsav.Target{File: *file, ZipEntry: *ze}
		raw, err := jsav.ReadTarget(t)
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
		if *fixStandoutSerials {
			next, acts, err := gta6.RepairStandoutSerials(raw)
			if err != nil {
				fmt.Fprintln(stderr, "error:", err)
				return 1
			}
			return finishMutation(t, raw, next, acts, *apply, stdout, stderr)
		}
		if *listProps {
			props, err := gta6.ListProperties(raw)
			if err != nil {
				fmt.Fprintln(stderr, "error:", err)
				return 1
			}
			printJSON(stdout, map[string]any{"file": t.Display(), "count": len(props), "properties": props})
			return 0
		}
		if *giveProp != "" {
			next, acts, err := gta6.GiveProperties(raw, *giveProp, *allowExp)
			if err != nil {
				fmt.Fprintln(stderr, "error:", err)
				return 1
			}
			return finishMutation(t, raw, next, acts, *apply, stdout, stderr)
		}
		if *upgradeIdx != "" {
			next, acts, err := gta6.UpgradeGarageVehicles(raw, *upgradeIdx, []string{*upgradesList})
			if err != nil {
				fmt.Fprintln(stderr, "error:", err)
				return 1
			}
			return finishMutation(t, raw, next, acts, *apply, stdout, stderr)
		}
		if *listStolen {
			stolen, err := gta6.ListStolenVehicles(raw)
			if err != nil {
				fmt.Fprintln(stderr, "error:", err)
				return 1
			}
			printJSON(stdout, map[string]any{"file": t.Display(), "count": len(stolen), "stolen_vehicles": stolen})
			return 0
		}
		if *keepStolen != "" {
			next, acts, err := gta6.KeepStolenVehicles(raw, *keepStolen, *allowExp)
			if err != nil {
				fmt.Fprintln(stderr, "error:", err)
				return 1
			}
			return finishMutation(t, raw, next, acts, *apply, stdout, stderr)
		}
		if *untagSel != "" {
			next, acts, err := gta6.UntagVehicles(raw, *untagSel, *allowExp)
			if err != nil {
				fmt.Fprintln(stderr, "error:", err)
				return 1
			}
			return finishMutation(t, raw, next, acts, *apply, stdout, stderr)
		}
		if *addBig != "" {
			var specs []gta6.StockVehicleInput
			q := strings.ToLower(strings.TrimSpace(*addBig))
			if q == "all" {
				specs = append(specs, gta6.BuiltinBigVehicles...)
			} else {
				for _, part := range strings.Split(*addBig, ",") {
					part = strings.TrimSpace(part)
					if part == "" {
						continue
					}
					spec, ok := gta6.LookupBigVehicle(part)
					if !ok {
						fmt.Fprintf(stderr, "error: unknown big vehicle %q (expected rhino, brigade, marshall, or all)\n", part)
						return 1
					}
					specs = append(specs, spec)
				}
			}
			if len(specs) == 0 {
				fmt.Fprintln(stderr, "error: --add-big requires rhino, brigade, marshall, or all")
				return 1
			}
			cur := raw
			var actions []string
			skipExisting := (q == "all")
			var skipped []string
			for _, spec := range specs {
				if *plateText != "" {
					spec.Plate = *plateText
				}
				nextCur, msg, addErr := gta6.AddStockVehicle(cur, spec, *allowAir, *allowExp)
				if addErr != nil {
					if skipExisting && strings.Contains(addErr.Error(), "already contains") {
						skipped = append(skipped, spec.Name)
						continue
					}
					fmt.Fprintln(stderr, "error:", addErr)
					return 1
				}
				cur = nextCur
				actions = append(actions, msg+" [PS5-tested: call via ScooterBrothers app; too large to drive out of garage door]")
			}
			if len(actions) == 0 && len(skipped) > 0 {
				fmt.Fprintf(stderr, "error: garage already contains all big vehicles (%s)\n", strings.Join(skipped, ", "))
				return 1
			}
			for _, sk := range skipped {
				actions = append(actions, fmt.Sprintf("skipped %s (already in garage)", sk))
			}
			return finishMutation(t, raw, cur, actions, *apply, stdout, stderr)
		}
		if *addCar != "" {
			var spec gta6.StockVehicleInput
			wantPolice := *policeLook || *policeMarking != "" || strings.HasPrefix(strings.ToLower(strings.TrimSpace(*addCar)), "police ")
			if wantPolice {
				pSpec, okP, pErr := gta6.LookupNormalSpecPoliceBuild(*addCar, *policeMarking)
				if pErr != nil {
					fmt.Fprintln(stderr, "error:", pErr)
					return 1
				}
				if !okP {
					fmt.Fprintf(stderr, "error: no normal-spec police build for %q (PS5-tested normal-spec police looks are available for Tempesta and '19 Buffalo)\n", *addCar)
					return 1
				}
				spec = pSpec
			} else if bigSpec, ok := gta6.LookupBigVehicle(*addCar); ok {
				spec = bigSpec
			} else if tplSpec, ok := gta6.LookupEmbeddedCarTemplate(*addCar); ok {
				spec = tplSpec
			} else {
				spec, err = resolveCatalogVehicleBuild("", *addCar)
				if err != nil {
					fmt.Fprintln(stderr, "error:", err)
					return 1
				}
			}
			if *plateText != "" {
				spec.Plate = *plateText
			}
			next, msg, err := gta6.AddStockVehicle(raw, spec, *allowAir, *allowExp)
			if err != nil {
				fmt.Fprintln(stderr, "error:", err)
				return 1
			}
			return finishMutation(t, raw, next, []string{msg}, *apply, stdout, stderr)
		}
		if *importCar != "" {
			b, err := os.ReadFile(*importCar)
			if err != nil {
				fmt.Fprintln(stderr, "error:", err)
				return 1
			}
			var donor gta6.VehicleDonor
			if err := json.Unmarshal(b, &donor); err != nil {
				fmt.Fprintln(stderr, "error: parse donor JSON:", err)
				return 1
			}
			next, msg, err := gta6.ImportVehicleDonor(raw, &donor, *allowAir)
			if err != nil {
				fmt.Fprintln(stderr, "error:", err)
				return 1
			}
			return finishMutation(t, raw, next, []string{msg}, *apply, stdout, stderr)
		}
		if *exportIdx >= 0 {
			donor, err := gta6.ExportVehicleDonor(raw, *exportIdx)
			if err != nil {
				fmt.Fprintln(stderr, "error:", err)
				return 1
			}
			b, _ := json.MarshalIndent(donor, "", "  ")
			if *outPath != "" {
				if err := jsav.AtomicWrite(*outPath, append(b, '\n')); err != nil {
					fmt.Fprintln(stderr, "error:", err)
					return 1
				}
				fmt.Fprintf(stdout, "exported vehicle #%d (%s) to %s\n", *exportIdx, donor.Name, *outPath)
				return 0
			}
			fmt.Fprintln(stdout, string(b))
			return 0
		}
		if *plateIdx >= 0 {
			if *plateText == "" && *plateDesign == "" {
				fmt.Fprintln(stderr, "error: --set-plate-idx requires --plate and/or --plate-design")
				return 1
			}
			cur := raw
			var acts []string
			if *plateText != "" {
				next, msg, err := gta6.SetVehiclePlate(cur, *plateIdx, *plateText)
				if err != nil {
					fmt.Fprintln(stderr, "error:", err)
					return 1
				}
				cur = next
				acts = append(acts, msg)
			}
			if *plateDesign != "" {
				next, msg, err := gta6.SetVehiclePlateDesign(cur, *plateIdx, *plateDesign, *allowExp)
				if err != nil {
					fmt.Fprintln(stderr, "error:", err)
					return 1
				}
				cur = next
				acts = append(acts, msg)
			}
			return finishMutation(t, raw, cur, acts, *apply, stdout, stderr)
		}
		if *unlockTracker {
			next, acts, err := gta6.UnlockTrackerRemoval(raw)
			if err != nil {
				fmt.Fprintln(stderr, "error:", err)
				return 1
			}
			return finishMutation(t, raw, next, acts, *apply, stdout, stderr)
		}
		if *stripTrackers {
			next, acts, err := gta6.StripVehicleTrackers(raw)
			if err != nil {
				fmt.Fprintln(stderr, "error:", err)
				return 1
			}
			return finishMutation(t, raw, next, acts, *apply, stdout, stderr)
		}
		if *removeAir {
			next, removed, err := gta6.RemoveAircraftVehicles(raw)
			if err != nil {
				fmt.Fprintln(stderr, "error:", err)
				return 1
			}
			return finishMutation(t, raw, next, removed, *apply, stdout, stderr)
		}
		if *removeStr != "" {
			var idxs []int
			for _, p := range strings.Split(*removeStr, ",") {
				n, err := strconv.Atoi(strings.TrimSpace(p))
				if err != nil {
					fmt.Fprintf(stderr, "error: invalid index %q\n", p)
					return 1
				}
				idxs = append(idxs, n)
			}
			next, removed, err := gta6.RemoveVehicles(raw, idxs)
			if err != nil {
				fmt.Fprintln(stderr, "error:", err)
				return 1
			}
			return finishMutation(t, raw, next, removed, *apply, stdout, stderr)
		}
		_ = list
		vehs, err := gta6.ListGarage(raw)
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
		for i := range vehs {
			if big, ok := gta6.LookupBigVehicle(vehs[i].ModelHash); ok && strings.HasPrefix(vehs[i].Name, "0x") {
				vehs[i].Name = big.Name
			}
		}
		if cat, err := catalog.Load(""); err == nil {
			for i := range vehs {
				if h, err := joaat.ParseHash(vehs[i].ModelHash); err == nil {
					if spec, ok := cat.VehicleName(h); ok && strings.HasPrefix(vehs[i].Name, "0x") && spec.Name != "" {
						vehs[i].Name = spec.Name
					}
				}
			}
		}
		printJSON(stdout, vehs)
		return 0

	case "transplant":
		fs := flag.NewFlagSet("transplant", flag.ContinueOnError)
		fromFile := fs.String("from", "", "Donor JSAV save or ZIP")
		fromZE := fs.String("from-zip-entry", "", "Optional ZIP entry for --from")
		toFile := fs.String("to", "", "Target JSAV save or ZIP")
		toZE := fs.String("to-zip-entry", "", "Optional ZIP entry for --to")
		subs := fs.String("subsystems", "", "Comma-separated: fog,challenges,tools,looks,clock,relationship")
		apply := fs.Bool("apply", false, "Commit transplant (default: dry-run)")
		if code, done := parseFlags(fs, subArgs, stdout, stderr); done {
			return code
		}
		if *fromFile == "" || *toFile == "" || *subs == "" {
			fmt.Fprintln(stderr, "error: --from, --to, and --subsystems are required")
			return 1
		}
		donorRaw, err := jsav.ReadTarget(jsav.Target{File: *fromFile, ZipEntry: *fromZE})
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
		tTo := jsav.Target{File: *toFile, ZipEntry: *toZE}
		targetRaw, err := jsav.ReadTarget(tTo)
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
		next, actions, err := gta6.Transplant(donorRaw, targetRaw, []string{*subs})
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
		return finishMutation(tTo, targetRaw, next, actions, *apply, stdout, stderr)

	case "preset":
		fs := flag.NewFlagSet("preset", flag.ContinueOnError)
		file := fs.String("file", "", "Path to JSAV save or ZIP")
		ze := fs.String("zip-entry", "", "Optional ZIP entry")
		name := fs.String("name", "", "Built-in preset: 100pct, modded-mega, or clean-doctor")
		keepAir := fs.Bool("keep-aircraft", false, "Do not strip risky garage aircraft")
		forceFrozen := fs.Bool("force-frozen", false, "Override early-story frozen bank account guard")
		apply := fs.Bool("apply", false, "Commit preset edits (default: dry-run)")
		if code, done := parseFlags(fs, subArgs, stdout, stderr); done {
			return code
		}
		if *file == "" || *name == "" {
			fmt.Fprintln(stderr, "error: --file and --name (100pct | modded-mega | clean-doctor) are required")
			return 1
		}
		t := jsav.Target{File: *file, ZipEntry: *ze}
		raw, err := jsav.ReadTarget(t)
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
		next, actions, err := gta6.ApplyPreset(raw, *name, gta6.PresetOptions{
			FogRegions:   loadCatalogFogRegions(""),
			Consumables:  loadCatalogConsumables(""),
			KeepAircraft: *keepAir,
			ForceFrozen:  *forceFrozen,
		})
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
		return finishMutation(t, raw, next, actions, *apply, stdout, stderr)

	case "complete":
		fs := flag.NewFlagSet("complete", flag.ContinueOnError)
		file := fs.String("file", "", "Path to JSAV save or ZIP")
		ze := fs.String("zip-entry", "", "Optional ZIP entry")
		overall := fs.Float64("overall", -1, "Set cached 100% COMPLETION float (0..100; note: game recalculates on next save — prefer --real-*)")
		story := fs.Float64("story", -1, "Set cached STORY COMPLETION float (0..100)")
		realStunts := fs.Bool("real-stunts", false, "Complete all 397 stunts (130 stunt jumps incl. 130th 0x60b335d5, 25 base jumps, 242 bridges/knife flights) + county counters")
		realRobberies := fs.Bool("real-robberies", false, "Complete all 149 writable robberies + 13 likely vaults in Discovery (0x940e954d) + all robbery counters")
		realRaces := fs.Bool("real-races", false, "[EXPERIMENTAL — requires game-created VC pool 0x84f50707] Complete Hit 'n' Run VC races (10 VC ContentIds) + ScriptContentPersistent (0xc5c89169)")
		realRacesFull := fs.Bool("real-races-full", false, "Complete the full races line (Save Garage 1.49.0, PS5-tested 4 Dec): all 41 races + 6 groups + uniqueraceswon/30 + 5 racing series unlocks + VC & Mud Club ContentIds")
		realCollectibles := fs.Bool("real-collectibles", false, "Mark proven collectibles in 0xe4fcc5fa (12 magazines, 480 cards, 34 luxury watches) + counters")
		realDrones := fs.Bool("real-drones", false, "Complete all 14 Top Fun Drone venues x 3 routes (42 time trials) + 14 venue fee unlocks (Save Garage 1.49.0, PS5-tested)")
		realHoops := fs.Bool("real-hoops", false, "Score all 100 basketball hoops + 5 county counters + 0xe4fcc5fa (1,5) + shot-stat floor + Eris challenge + county map discovery (Save Garage 1.49.0, PS5-tested)")
		realAll := fs.Bool("real-all", false, "Apply all six real completion modules (skips --real-races with a note if VC pool 0x84f50707 is not yet created)")
		realExtras := fs.Bool("real-extras", false, "[EXPERIMENTAL — Save Garage 1.49.0] Mark 112 Ahol street art (+ streetartahol map discovery), 99 gold doubloons, and 303 meteorites in 0xe4fcc5fa")
		unlockActivities := fs.Bool("unlock-activities", false, "Unlock all 32 verified activity menus (4 arcade + 5 racing series + 9 race challenges + 14 drone fees) in 0x6df5d2cf / 0x7f587594")
		completeDiscovery := fs.Bool("complete-discovery", false, "Complete eligible Hoop & Ahol map discovery categories in Discovery 0x940e954d (Save Garage 1.49.0 move mode)")
		houseRepairs := fs.Bool("house-repairs", false, "[EXPERIMENTAL — Vice Editor v0.68] Complete Jason's 5 house repair tasks (0xbb410330) + 5 companion script blocks")
		apply := fs.Bool("apply", false, "Commit edits (default: dry-run)")
		if code, done := parseFlags(fs, subArgs, stdout, stderr); done {
			return code
		}
		if *file == "" {
			fmt.Fprintln(stderr, "error: --file is required")
			return 1
		}
		passed := visitedFlags(fs)
		t := jsav.Target{File: *file, ZipEntry: *ze}
		raw, err := jsav.ReadTarget(t)
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
		cur := raw
		var actions []string
		realOpts := gta6.RealCompletionOptions{
			Stunts:            *realStunts || *realAll,
			Robberies:         *realRobberies || *realAll,
			Races:             (*realRaces || *realAll) && !*realRacesFull,
			RacesFull:         *realRacesFull,
			SkipMissingVCPool: *realAll && !*realRaces,
			Collectibles:      *realCollectibles || *realAll,
			Drones:            *realDrones || *realAll,
			Hoops:             *realHoops || *realAll,
			Extras:            *realExtras,
		}
		if realOpts.Stunts || realOpts.Robberies || realOpts.Races || realOpts.RacesFull || realOpts.Collectibles || realOpts.Drones || realOpts.Hoops || realOpts.Extras {
			var rActs []string
			cur, rActs, err = gta6.EditRealCompletion(cur, realOpts)
			if err != nil {
				fmt.Fprintln(stderr, "error:", err)
				return 1
			}
			actions = append(actions, rActs...)
		}
		if *unlockActivities {
			var uActs []string
			cur, uActs, err = gta6.UnlockAllActivityMenus(cur)
			if err != nil {
				fmt.Fprintln(stderr, "error:", err)
				return 1
			}
			actions = append(actions, uActs...)
		}
		if *completeDiscovery {
			var dActs []string
			cur, dActs, err = gta6.CompleteCollectibleDiscovery(cur)
			if err != nil {
				fmt.Fprintln(stderr, "error:", err)
				return 1
			}
			actions = append(actions, dActs...)
		}
		if *houseRepairs {
			var hActs []string
			cur, hActs, err = gta6.CompleteHouseRepairs(cur)
			if err != nil {
				fmt.Fprintln(stderr, "error:", err)
				return 1
			}
			actions = append(actions, hActs...)
		}
		if passed["overall"] || passed["story"] {
			req := gta6.CompletionEdit{}
			if passed["overall"] {
				req.OverallPercent = overall
			}
			if passed["story"] {
				req.StoryPercent = story
			}
			var cActs []string
			cur, cActs, err = gta6.EditCompletion(cur, req)
			if err != nil {
				fmt.Fprintln(stderr, "error:", err)
				return 1
			}
			actions = append(actions, cActs...)
		}
		if len(actions) == 0 && !realOpts.Stunts && !realOpts.Robberies && !realOpts.Races && !realOpts.Collectibles && !realOpts.Drones && !realOpts.Hoops && !realOpts.Extras && !*unlockActivities && !*completeDiscovery && !*houseRepairs {
			fmt.Fprintln(stderr, "error: pass at least one of --real-stunts, --real-robberies, --real-races, --real-collectibles, --real-drones, --real-hoops, --real-all, --real-extras, --unlock-activities, --complete-discovery, --house-repairs, --overall, or --story")
			return 1
		}
		return finishMutation(t, raw, cur, actions, *apply, stdout, stderr)

	case "recipe":
		fs := flag.NewFlagSet("recipe", flag.ContinueOnError)
		file := fs.String("file", "", "Path to JSAV save or ZIP")
		ze := fs.String("zip-entry", "", "Optional ZIP entry")
		recipePath := fs.String("recipe", "", "Path to JSON edit recipe")
		apply := fs.Bool("apply", false, "Commit recipe edits (default: dry-run)")
		if code, done := parseFlags(fs, subArgs, stdout, stderr); done {
			return code
		}
		if *file == "" || *recipePath == "" {
			fmt.Fprintln(stderr, "error: --file and --recipe are required")
			return 1
		}
		rec, err := gta6.LoadRecipe(*recipePath)
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
		t := jsav.Target{File: *file, ZipEntry: *ze}
		raw, err := jsav.ReadTarget(t)
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
		next, actions, err := gta6.ApplyRecipe(raw, rec)
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
		return finishMutation(t, raw, next, actions, *apply, stdout, stderr)

	case "asav-inspect":
		fs := flag.NewFlagSet("asav-inspect", flag.ContinueOnError)
		file := fs.String("file", "", "Path to ASAV save or ZIP")
		ze := fs.String("zip-entry", "", "Optional ZIP entry")
		if code, done := parseFlags(fs, subArgs, stdout, stderr); done {
			return code
		}
		if *file == "" {
			fmt.Fprintln(stderr, "error: --file is required")
			return 1
		}
		t := jsav.Target{File: *file, ZipEntry: *ze}
		raw, err := jsav.ReadTarget(t)
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
		info, err := asav.Inspect(raw)
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
		info.File = t.Display()
		printJSON(stdout, info)
		return 0

	case "asav-decrypt":
		fs := flag.NewFlagSet("asav-decrypt", flag.ContinueOnError)
		file := fs.String("file", "", "Path to ASAV save or ZIP")
		ze := fs.String("zip-entry", "", "Optional ZIP entry")
		keyFile := fs.String("key-file", "", "Path to user-supplied Layer-2 keys.json or key file")
		outPath := fs.String("out", "", "Destination path for decoded JSAV file")
		force := fs.Bool("force", false, "Overwrite --out if it already exists")
		if code, done := parseFlags(fs, subArgs, stdout, stderr); done {
			return code
		}
		if *file == "" || *keyFile == "" || *outPath == "" {
			fmt.Fprintln(stderr, "error: --file, --key-file, and --out are required")
			return 1
		}
		if !*force {
			if _, err := os.Stat(*outPath); err == nil {
				fmt.Fprintf(stderr, "error: %q already exists (pass --force to overwrite)\n", *outPath)
				return 1
			}
		}
		keys, err := asav.LoadKeyFile(*keyFile)
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
		raw, err := jsav.ReadTarget(jsav.Target{File: *file, ZipEntry: *ze})
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
		plain, info, err := asav.Decrypt(raw, keys)
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
		if err := jsav.AtomicWrite(*outPath, plain); err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
		printJSON(stdout, map[string]any{
			"out":        *outPath,
			"size_bytes": len(plain),
			"title":      info.Title,
			"slot":       info.Slot,
		})
		return 0

	case "asav-encrypt":
		fs := flag.NewFlagSet("asav-encrypt", flag.ContinueOnError)
		file := fs.String("file", "", "Path to edited JSAV save or ZIP")
		ze := fs.String("zip-entry", "", "Optional ZIP entry")
		tpl := fs.String("template", "", "Original ASAV file (or ZIP) supplying the header template")
		tplZE := fs.String("template-zip-entry", "", "Optional ZIP entry for --template")
		keyFile := fs.String("key-file", "", "Path to user-supplied Layer-2 keys.json or key file")
		outPath := fs.String("out", "", "Destination path for re-encrypted ASAV file")
		force := fs.Bool("force", false, "Overwrite --out if it already exists")
		if code, done := parseFlags(fs, subArgs, stdout, stderr); done {
			return code
		}
		if *file == "" || *tpl == "" || *keyFile == "" || *outPath == "" {
			fmt.Fprintln(stderr, "error: --file, --template, --key-file, and --out are required")
			return 1
		}
		if !*force {
			if _, err := os.Stat(*outPath); err == nil {
				fmt.Fprintf(stderr, "error: %q already exists (pass --force to overwrite)\n", *outPath)
				return 1
			}
		}
		keys, err := asav.LoadKeyFile(*keyFile)
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
		jsavRaw, err := jsav.ReadTarget(jsav.Target{File: *file, ZipEntry: *ze})
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
		tplRaw, err := jsav.ReadTarget(jsav.Target{File: *tpl, ZipEntry: *tplZE})
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
		enc, err := asav.Encrypt(jsavRaw, tplRaw, keys)
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
		if err := jsav.AtomicWrite(*outPath, enc); err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
		printJSON(stdout, map[string]any{
			"out":        *outPath,
			"size_bytes": len(enc),
		})
		return 0

	case "asav-convert":
		fs := flag.NewFlagSet("asav-convert", flag.ContinueOnError)
		file := fs.String("file", "", "Path to source PS5 or Xbox ASAV save (or ZIP)")
		ze := fs.String("zip-entry", "", "Optional ZIP entry")
		toPlat := fs.String("to", "", "Target platform: ps5 or xbox")
		keyFile := fs.String("key-file", "", "Path to user-supplied Layer-2 keys.json or key file")
		outPath := fs.String("out", "", "Destination path for converted ASAV file")
		outHdr := fs.String("out-header", "", "Optional path to write the 296-byte Xbox 'Save Game Header' blob (when --to xbox)")
		force := fs.Bool("force", false, "Overwrite output file(s) if they already exist")
		if code, done := parseFlags(fs, subArgs, stdout, stderr); done {
			return code
		}
		if *file == "" || *toPlat == "" || *keyFile == "" || *outPath == "" {
			fmt.Fprintln(stderr, "error: --file, --to (ps5|xbox), --key-file, and --out are required")
			return 1
		}
		var targetVer uint32
		switch strings.ToLower(strings.TrimSpace(*toPlat)) {
		case "ps5":
			targetVer = asav.PlatformPS5
		case "xbox":
			targetVer = asav.PlatformXbox
		default:
			fmt.Fprintf(stderr, "error: --to must be 'ps5' or 'xbox' (got %q)\n", *toPlat)
			return 1
		}
		if !*force {
			if _, err := os.Stat(*outPath); err == nil {
				fmt.Fprintf(stderr, "error: %q already exists (pass --force to overwrite)\n", *outPath)
				return 1
			}
			if *outHdr != "" {
				if _, err := os.Stat(*outHdr); err == nil {
					fmt.Fprintf(stderr, "error: %q already exists (pass --force to overwrite)\n", *outHdr)
					return 1
				}
			}
		}
		keys, err := asav.LoadKeyFile(*keyFile)
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
		raw, err := jsav.ReadTarget(jsav.Target{File: *file, ZipEntry: *ze})
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
		converted, info, err := asav.Convert(raw, keys, targetVer)
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
		if err := jsav.AtomicWrite(*outPath, converted); err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
		res := map[string]any{
			"out":        *outPath,
			"size_bytes": len(converted),
			"platform":   strings.ToLower(strings.TrimSpace(*toPlat)),
			"version":    info.Version,
			"slot":       info.Slot,
			"title":      info.Title,
		}
		if *outHdr != "" {
			if targetVer != asav.PlatformXbox {
				fmt.Fprintln(stderr, "error: --out-header is only valid when converting --to xbox")
				return 1
			}
			sgh, err := asav.BuildXboxSaveGameHeader(converted)
			if err != nil {
				fmt.Fprintln(stderr, "error:", err)
				return 1
			}
			if err := jsav.AtomicWrite(*outHdr, sgh); err != nil {
				fmt.Fprintln(stderr, "error:", err)
				return 1
			}
			res["out_header"] = *outHdr
			res["header_size_bytes"] = len(sgh)
		}
		printJSON(stdout, res)
		return 0

	case "catalog-sync":
		fs := flag.NewFlagSet("catalog-sync", flag.ContinueOnError)
		cacheDir := fs.String("cache", catalog.DefaultCacheDir(), "Local cache directory for synced catalog files")
		sources := fs.String("sources", "all", "Comma-separated: all (core community sources ~10MB), full (adds 149MB 2.4M community shards), or specific IDs: hashdb,community,cheats61,xenoking,savegarage,vicehex,starocean101,sixmics")
		if code, done := parseFlags(fs, subArgs, stdout, stderr); done {
			return code
		}
		man, err := catalog.Sync(*cacheDir, catalog.DefaultSources(), strings.Split(*sources, ","), nil)
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
		cat, _ := catalog.Load(*cacheDir)
		out := map[string]any{"manifest": man}
		if cat != nil {
			out["stats"] = cat.Stats()
		}
		printJSON(stdout, out)
		if man.TotalErr > 0 {
			// A failed download used to show up only inside the JSON, with exit code 0.
			for _, f := range man.Files {
				if f.Error == "" {
					continue
				}
				if strings.Contains(f.Error, f.URL) {
					fmt.Fprintf(stderr, "warning: %s %s: %s\n", f.SourceID, f.LocalPath, f.Error)
				} else {
					fmt.Fprintf(stderr, "warning: %s %s: %s (%s)\n", f.SourceID, f.LocalPath, f.Error, f.URL)
				}
			}
			fmt.Fprintf(stderr, "error: %d of %d catalog files failed to download (the cache keeps any earlier copy of them)\n", man.TotalErr, man.TotalOK+man.TotalErr)
			return 1
		}
		return 0

	case "catalog-status":
		fs := flag.NewFlagSet("catalog-status", flag.ContinueOnError)
		cacheDir := fs.String("cache", catalog.DefaultCacheDir(), "Local cache directory")
		if code, done := parseFlags(fs, subArgs, stdout, stderr); done {
			return code
		}
		cat, err := catalog.Load(*cacheDir)
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
		printJSON(stdout, map[string]any{
			"stats":   cat.Stats(),
			"sources": catalog.DefaultSources(),
		})
		return 0

	case "catalog-search":
		fs := flag.NewFlagSet("catalog-search", flag.ContinueOnError)
		cacheDir := fs.String("cache", catalog.DefaultCacheDir(), "Local cache directory")
		catFilter := fs.String("category", "all", "Category: all, vehicles, builds, weapons, cheats, consumables, trophies, fog-regions, garments, outfits, places, explorer, sections, items, slots, stats, json_keys, missions, collectibles, robberies, radio, natives, traffic")
		q := fs.String("q", "", "Substring query")
		hashStr := fs.String("hash", "", "Exact hex/decimal hash to look up")
		limit := fs.Int("limit", 50, "Maximum results per category")
		if code, done := parseFlags(fs, subArgs, stdout, stderr); done {
			return code
		}
		cat, err := catalog.Load(*cacheDir)
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
		if *hashStr != "" {
			h, err := joaat.ParseHash(*hashStr)
			if err != nil {
				fmt.Fprintln(stderr, "error:", err)
				return 1
			}
			out := map[string]any{
				"hash":    joaat.FormatHex(h),
				"matches": cat.LookupHash(h),
			}
			if v, ok := cat.VehicleName(h); ok {
				out["vehicle"] = v
			}
			printJSON(stdout, out)
			return 0
		}
		printJSON(stdout, cat.Search(*catFilter, *q, *limit))
		return 0

	case "api-serve":
		fs := flag.NewFlagSet("api-serve", flag.ContinueOnError)
		listen := fs.String("listen", "127.0.0.1:7286", "Listen address (loopback only unless --allow-lan)")
		allowLAN := fs.Bool("allow-lan", false, "Allow binding to non-loopback LAN addresses")
		allowAnyPath := fs.Bool("allow-any-path", false, "Allow ?file= to override --save to arbitrary paths")
		token := fs.String("token", "", "Bearer/X-GTA6Lab-Token required for POST requests (auto-generated if empty)")
		noAuth := fs.Bool("no-auth", false, "Disable POST bearer token authentication (not recommended)")
		cacheDir := fs.String("cache", catalog.DefaultCacheDir(), "Local catalog cache directory")
		saveFile := fs.String("save", "", "Optional default GTA VI JSAV save or ZIP for /api/v1/save/*")
		saveZE := fs.String("zip-entry", "", "Optional ZIP entry for --save")
		if code, done := parseFlags(fs, subArgs, stdout, stderr); done {
			return code
		}
		if err := api.ValidateListenAddr(*listen, *allowLAN); err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
		authTok := strings.TrimSpace(*token)
		if !*noAuth && authTok == "" {
			buf := make([]byte, 16)
			_, _ = rand.Read(buf)
			authTok = hex.EncodeToString(buf)
		}
		srv, err := api.NewServer(api.Config{
			CacheDir:     *cacheDir,
			DefaultSave:  jsav.Target{File: *saveFile, ZipEntry: *saveZE},
			AuthToken:    authTok,
			AllowAnyPath: *allowAnyPath,
			AllowLAN:     *allowLAN,
		})
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
		if authTok != "" {
			fmt.Fprintf(stdout, "gta6lab API listening on http://%s (cache=%s, POST auth token=%s)\n", *listen, *cacheDir, authTok)
		} else {
			fmt.Fprintf(stdout, "gta6lab API listening on http://%s (cache=%s, WARNING: POST auth disabled)\n", *listen, *cacheDir)
		}
		if err := http.ListenAndServe(*listen, srv.Handler()); err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
		return 0

	default:
		fmt.Fprintf(stderr, "error: unknown command %q\n\n", sub)
		usage(stderr)
		return 1
	}
}

func loadCatalogFogRegions(cacheDir string) []gta6.FogRegionInput {
	cat, err := catalog.Load(cacheDir)
	if err != nil || len(cat.FogRegions) == 0 {
		return nil
	}
	out := make([]gta6.FogRegionInput, 0, len(cat.FogRegions))
	for _, r := range cat.FogRegions {
		if h, err := joaat.ParseHash(r.Hash); err == nil {
			out = append(out, gta6.FogRegionInput{Hash: h, Kind: r.Kind})
		}
	}
	return out
}

func loadCatalogConsumables(cacheDir string) []gta6.ConsumableItem {
	cat, err := catalog.Load(cacheDir)
	if err != nil || len(cat.Consumables) == 0 {
		return gta6.DefaultConsumables
	}
	out := make([]gta6.ConsumableItem, 0, len(cat.Consumables))
	for _, c := range cat.Consumables {
		if h, err := joaat.ParseHash(c.Hash); err == nil {
			out = append(out, gta6.ConsumableItem{Key: c.Key, Hash: h, MaxCap: int64(c.MaxCap)})
		}
	}
	if len(out) == 0 {
		return gta6.DefaultConsumables
	}
	return out
}

func resolveCatalogVehicleBuild(cacheDir, query string) (gta6.StockVehicleInput, error) {
	cat, err := catalog.Load(cacheDir)
	if err != nil || len(cat.VehicleBuilds) == 0 {
		return gta6.StockVehicleInput{}, fmt.Errorf("no synced vehicle builds found (run `gta6lab catalog-sync --sources all` first)")
	}
	qLow := strings.ToLower(strings.TrimSpace(query))
	wantHash, hasHash := uint32(0), false
	if h, err := joaat.ParseHash(query); err == nil {
		wantHash, hasHash = h, true
	}
	buildInput := func(b catalog.VehicleBuildSpec) gta6.StockVehicleInput {
		name := b.Label
		if name == "" {
			name = b.ModelName
		}
		specH, _ := joaat.ParseHash(b.SpecHash)
		itemH, _ := joaat.ParseHash(b.ItemHash)
		var parts []uint32
		for _, ps := range b.Parts {
			if ph, pErr := joaat.ParseHash(ps); pErr == nil {
				parts = append(parts, ph)
			}
		}
		return gta6.StockVehicleInput{
			ModelHash: b.ModelU32,
			ItemHash:  itemH,
			Name:      name,
			SpecHash:  specH,
			Parts:     parts,
			Aircraft:  b.Aircraft,
			PS5Sure:   b.PS5Sure,
		}
	}
	// Exact match pass first
	for _, b := range cat.VehicleBuilds {
		if (hasHash && b.ModelU32 == wantHash) ||
			strings.EqualFold(b.ModelName, qLow) ||
			strings.EqualFold(b.Label, qLow) {
			return buildInput(b), nil
		}
	}
	// Substring fallback
	for _, b := range cat.VehicleBuilds {
		if strings.Contains(strings.ToLower(b.Label), qLow) || strings.Contains(strings.ToLower(b.ModelName), qLow) {
			return buildInput(b), nil
		}
	}
	return gta6.StockVehicleInput{}, fmt.Errorf("no stock vehicle build matching %q in catalog (%d builds available)", query, len(cat.VehicleBuilds))
}
