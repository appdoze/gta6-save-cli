# gta6lab (`gta6-save-cli`)

A **standalone, zero-dependency, pure-Go CLI save editor** built 100% for **Grand Theft Auto VI** (`JSAV` v3 & `ASAV` Layer-2 saves across PS5, Xbox Series, Victory, and Whiplash).

## Design Principles
- **Zero third-party dependencies:** 100% Go standard library (`go.mod` has zero `require` lines). Single native binary, instant startup.
- **Byte-exact surgical `JSAV` v3 splicing:** Only modified JSON spans are touched; every untouched block stays verbatim, all downstream 20-byte binary index-table offsets are shifted cleanly, 16-byte zero padding is preserved, and the rebuilt file is self-verified before writing.
- **Dry-run by default + atomic undo:** Every mutating command previews changes without touching disk unless `--apply` is passed. On `--apply`, an immutable `.orig.bak` plus a timestamped `.bak` snapshot are created automatically (`gta6lab undo --orig --apply` restores bit-for-bit).
- **ZIP-direct editing:** Read and edit `SARC0000` / `memory.dat` directly inside decoded GarlicSaves ZIPs with `--zip-entry`.
- **Zero embedded keys:** Never bundles copyrighted console or game decryption keys; Layer-2 `asav-decrypt` / `asav-encrypt` accept a user-supplied `--key-file`.

## Build & Test
```powershell
go test -race -count=1 -cover ./...
go build -o .\bin\gta6lab.exe .\cmd\gta6lab
```

## Quick Command Reference

### Phase 1 — Inspect, Doctor, Diff, Hash Lookup & Undo
```powershell
# Full read-only summary (money, completion, clock, coords, vehicles+plates, tools, challenges, doctor)
.\bin\gta6lab.exe inspect --file .\SARC0000 --full
.\bin\gta6lab.exe inspect --file .\PPSA01547_Decrypted.zip --zip-entry sdimg_SAVEDATASARC0000/SARC0000 --full

# Save Doctor diagnostics + surgical repairs (preview by default, add --apply to write)
.\bin\gta6lab.exe doctor --file .\SARC0000
.\bin\gta6lab.exe doctor --file .\SARC0000 --repair parents,health,money-caps,jason-strength --apply
.\bin\gta6lab.exe doctor --file .\SARC0000 --repair dupes --apply              # [Experimental] Drop exact duplicate rows & repeated $0xabb1e011 entries (Save Garage 1.49.0)
.\bin\gta6lab.exe doctor --file .\SARC0000 --repair make-spendable --apply
.\bin\gta6lab.exe doctor --file .\SARC0000 --repair remove-aircraft --apply

# Semantic + block-level diff between two saves
.\bin\gta6lab.exe diff --a .\SARC0006 --b .\SARC0000

# JOAAT-32 hashing & built-in offline lookup (14,561 named hashes from MIT gta6-hash-database@66a512b items/slots/stat_bases/save-garage + tarekmania/gta6-namehash confirmed.json + 53 save-hash names, no --db needed!)
.\bin\gta6lab.exe hash --joaat total_progress
.\bin\gta6lab.exe hash --hash 0x5082e933
.\bin\gta6lab.exe hash --find "rhino"
.\bin\gta6lab.exe hash --db .\hashes.tsv --find "rhino"

# Raw JSAV block listing & surgical JSON path read/edit (use single quotes around $0x... in PowerShell!)
.\bin\gta6lab.exe blocks --file .\SARC0000 --find 0x029bbf82
.\bin\gta6lab.exe raw-edit --file .\SARC0000 --block 0x029bbf82 --path '$0x2e4a1cda'
.\bin\gta6lab.exe raw-edit --file .\SARC0000 --block 0x029bbf82 --path '$0x2e4a1cda' --set 9999 --apply

# Backup snapshots & rollback
.\bin\gta6lab.exe undo --file .\SARC0000 --list
.\bin\gta6lab.exe undo --file .\SARC0000 --orig --apply
```

### Phase 2 — Money, Player, World & Cheats
```powershell
# Note: --bank fills checking boxes/stacks up to their capacity ($2,000,000 across the 4 normal boxes, creating empty checking cash rows when needed)
# Supports shorthand amounts (20k, 1.5m, $20,000) and universal --if-sha256 <digest> write guard on any mutating command!
.\bin\gta6lab.exe money --file .\SARC0000 --lucia-cash 20k --jason-cash '$20,000' --savings 2m --bank 1.5m --house-stash 20k --rainy-day 250k --clear-cheat-flag --apply
.\bin\gta6lab.exe money --file .\SARC0000 --max --apply
# Strip excess/foreign checking stacks (>100 stacks can lock spending in-game) and refill the 4 normal boxes to $2,000,000
.\bin\gta6lab.exe money --file .\SARC0000 --make-spendable --apply
.\bin\gta6lab.exe player --file .\SARC0000 --active jason --health 250 --armour 150 --relationship 100 --rel-locked false --lucia-profile 0.25 --jason-profile 0.25 --unlock-phone-apps --apply
# [Experimental] Character stats: special meter (slot 24, 1..100), skills (7 real slots, 1..99 — slot 14 BodyWeight preserved), strength/cardio/focus (Jason strength hard-capped at stored 3; syncs 0x22a87829 muscle/weight look slots 29 & 14!):
.\bin\gta6lab.exe player --file .\SARC0000 --special-meter 100 --skills 99 --levels-max --apply
.\bin\gta6lab.exe world --file .\SARC0000 --list-teleports                          # All 114 exact ground-level Save Garage v1.57.0 spots (no --file needed)
.\bin\gta6lab.exe world --file .\SARC0000 --time 18:30:00 --date 2026-12-02 --reveal-map --apply
# Leave 1 unvisited named region unrevealed/unvisited for the map-explore trophy (built-in 889 regions + 52 Region visited stats):
.\bin\gta6lab.exe world --file .\SARC0000 --reveal-map --leave-region auto --apply
.\bin\gta6lab.exe cheats --file .\SARC0000 --set cheats --allow-before-ending --apply
```

### Phase 3 — Armory, Consumables, Tools & Wardrobe
```powershell
.\bin\gta6lab.exe armory --list-standout-weapons                                   # All 66 standout/reward weapon kits (incl. Gil's Kalinga .50)
.\bin\gta6lab.exe armory --file .\SARC0000 --safe-ammo --max-consumables --grant-tools --apply
.\bin\gta6lab.exe armory --file .\SARC0000 --add-standout-weapon all --apply       # [Experimental] Add eligible standout weapon kits under owned base guns
.\bin\gta6lab.exe wardrobe --list-outfits                                          # All 37 PS5-tested saved outfits (29 Lucia, 8 Jason)
.\bin\gta6lab.exe wardrobe --file .\SARC0000 --add-outfit "Dirt Bike" --apply      # Places in first free listed slot (never hidden slot 6 / 0xa1205245)
.\bin\gta6lab.exe wardrobe --file .\SARC0000 --reset-vest --strip-outfit-hiders --unlock-state15 --apply
```

### Phase 4 — Garage, Add/Import Vehicle, Custom Plates & Subsystem Transplant
```powershell
.\bin\gta6lab.exe garage --file .\SARC0000 --list
.\bin\gta6lab.exe garage --file .\SARC0000 --list-properties
.\bin\gta6lab.exe garage --file .\SARC0000 --give-property "Mitchel Auto Center" --apply    # Give garages/properties (or 'all-garages'; safehouses/impounds need --allow-experimental)
.\bin\gta6lab.exe garage --file .\SARC0000 --upgrade-idx all --upgrades turbo,transmission,nitrous --apply   # PS5-tested performance upgrades for parked garage cars
.\bin\gta6lab.exe garage --file .\SARC0000 --add-big all --apply              # PS5-tested Rhino Tank, Brigade, '20 Marshall (call via ScooterBrothers)
.\bin\gta6lab.exe garage --file .\SARC0000 --list-stolen
.\bin\gta6lab.exe garage --file .\SARC0000 --keep-stolen all --apply          # [Experimental] Neon Tide v0.6.14 Keep-it for stolen street cars
.\bin\gta6lab.exe garage --file .\SARC0000 --untag all --allow-experimental --apply # [Experimental — not PS5-tested] Clear inferred red-tag bit 0x10 on editor-added parked cars (Save Garage 1.49.0)
.\bin\gta6lab.exe garage --file .\SARC0000 --add-car "dominator7" --apply         # 105 offline Starocean101 real game car templates (+ automatic game-authentic 2/4/6/10-slot trunk row!)
.\bin\gta6lab.exe garage --list-police                                             # All 40 normal-spec police & emergency looks (slicktops, unmarked, Valiant Tempesta, etc.)
.\bin\gta6lab.exe garage --file .\SARC0000 --add-car "Police Tempesta" --apply    # PS5-tested normal-spec police look (fuels & tunes at mod shops!)
.\bin\gta6lab.exe garage --file .\SARC0000 --add-car buffalo6 --police --police-marking "Leonida Highway Patrol" --apply
.\bin\gta6lab.exe garage --file .\SARC0000 --fix-standout-serials --apply          # Fix V_SERIAL == V_PRESET or duplicate serial collisions (PS5-tested Dec 9)
.\bin\gta6lab.exe garage --list-plate-designs                                     # All 94 GTA VI plate designs (38 shop-sold + 56 specialty/states/military/service/dealer)
.\bin\gta6lab.exe garage --file .\SARC0000 --set-plate-idx 30 --plate "GTA  LAB" --apply  # Strips any fixed plate_text override word (923 words) so custom plates stick on PS5!
.\bin\gta6lab.exe garage --file .\SARC0000 --set-plate-idx 30 --plate "GTA  LAB" --plate-design "Leonida Oranges" --apply
# Unlock the in-game Chop Shop / Tracker Removal mechanic (safe Save Garage method)
.\bin\gta6lab.exe garage --file .\SARC0000 --unlock-tracker-removal --apply
# Experimental (not PS5-tested — prefer --unlock-tracker-removal): strip raw tracker flags directly
.\bin\gta6lab.exe garage --file .\SARC0000 --strip-trackers --apply
.\bin\gta6lab.exe garage --file .\SARC0000 --remove-aircraft --apply
.\bin\gta6lab.exe garage --file .\SARC0000 --export-idx 30 --out .\rhino_donor.json
.\bin\gta6lab.exe garage --file .\my_SARC0006 --import-car .\rhino_donor.json --apply

# Transplant 100% map fog, challenges, or tools cleanly from a donor save into your personal save
.\bin\gta6lab.exe transplant --from .\100pct_SARC0000 --to .\my_SARC0006 --subsystems fog,tools --apply
```

### Phase 5 — Built-in Presets (`100pct` & `modded-mega`), Completion, Recipes & Layer-2 `ASAV`
```powershell
# One-command 100% Progression preset (clean 100%, 889 fog regions, achievements, challenges, tools, $2M savings)
.\bin\gta6lab.exe preset --file .\SARC0006 --name 100pct --apply

# One-command 100% + Modded Mega preset (adds all 62 cheats incl. Super Jump, max cash/bank/savings, max ammo, all 8 PS5 consumables, armour 150, strips risky aircraft)
.\bin\gta6lab.exe preset --file .\SARC0006 --name modded-mega --apply

# Real 100% completion edits (persists across saves! Save Garage 1.49.0 sync: 130th stunt jump 0x60b335d5 + all 397 stunts, 149 robberies + 13 vaults, Hit 'n' Run VC 10 ContentIds, proven collectibles, 42 Top Fun drone routes + 14 fee unlocks, 100 basketball hoops + shot floor + Eris challenge + county map discovery)
.\bin\gta6lab.exe complete --file .\SARC0000 --real-all --apply
.\bin\gta6lab.exe complete --file .\SARC0000 --real-stunts --real-robberies --real-races --real-collectibles --real-drones --real-hoops --apply
# PS5-tested full races line (all 41 races + 6 groups + uniqueraceswon/30 + 5 racing series unlocks + VC & Mud Club ContentIds):
.\bin\gta6lab.exe complete --file .\SARC0000 --real-races-full --apply
# Deep completion extras: all 32 verified activity menu unlocks, Hoop/Ahol map discovery, [EXPERIMENTAL] Ahol 112 + 99 gold doubloons + 303 meteorites, [EXPERIMENTAL] Jason's house repairs (0xbb410330):
.\bin\gta6lab.exe complete --file .\SARC0000 --unlock-activities --complete-discovery --apply
.\bin\gta6lab.exe complete --file .\SARC0000 --real-extras --house-repairs --apply
# Redirect an oversized Autosave (memory.dat > 2,080,000 bytes) edit cleanly to a manual save slot [untested on PS5]:
.\bin\gta6lab.exe complete --file .\memory.dat --real-all --out-manual .\SARC0000 --apply

.\bin\gta6lab.exe complete --file .\SARC0000 --overall 100 --story 100 --apply
.\bin\gta6lab.exe recipe --file .\SARC0000 --recipe .\my_preset.json --apply
.\bin\gta6lab.exe asav-inspect --file .\PPSA38500_saves_dec.zip --zip-entry PPSA38500/sdimg_SAVEDATASARC0006/SARC0006
.\bin\gta6lab.exe asav-decrypt --file .\SARC0006.asav --key-file .\my_keys.json --out .\SARC0006.jsav
.\bin\gta6lab.exe asav-encrypt --file .\SARC0006.jsav --template .\SARC0006.asav --key-file .\my_keys.json --out .\SARC0006_new.asav
# PS5 <-> Xbox Series 1-to-1 ASAV conversion + 296-byte Xbox Save Game Header generation:
.\bin\gta6lab.exe asav-convert --file .\SARC0006_ps5.asav --to xbox --key-file .\my_keys.json --out .\SARC0006_xbox.asav --out-header ".\Save Game Header"
```

### Unified Data Catalog & Local REST API
Sync and query **GTA VI community sources** (`six.mics.dev`, `NotHGM/gta6-hash-database`, `Eizovoid/GTA-VI-61-CheatCodes-Unlocker`, `xenoverse2saveeditor.fun`, `spk-c/ViceHex`, `NotHGM/save-garage`, `Starocean101`) locally — and automatically enrich `inspect --full`, `garage --list`, `blocks`, and `hash` with decoded names!

> **v1.9.1:** the `neontide` source is gone. `NeonTideVI/neon-tide` and its site were taken down (HTTP 404 since 2026-12-11), so `--sources neontide` now fails with a clear message. Stock vehicle builds (`--category builds`) still load from a `neontide/builds.rs` already in your cache. `catalog-sync` now exits 1 and lists each file that failed to download on stderr.
```powershell
# Sync core community sources (~12 MB) into ~/.gta6lab/catalog (add --sources full to also pull the 149 MB 2.42M community hash shards)
.\bin\gta6lab.exe catalog-sync --sources all
.\bin\gta6lab.exe catalog-sync --sources full
.\bin\gta6lab.exe catalog-status

# Search across all community sources from the CLI
.\bin\gta6lab.exe catalog-search --category vehicles --q "tempesta"
.\bin\gta6lab.exe catalog-search --category builds --q "carbon"
.\bin\gta6lab.exe catalog-search --category garments --q "jacket"
.\bin\gta6lab.exe catalog-search --category consumables
.\bin\gta6lab.exe catalog-search --category trophies --q "vice"
.\bin\gta6lab.exe catalog-search --category places --q "anchor"
.\bin\gta6lab.exe catalog-search --category cheats --q "parachute"
.\bin\gta6lab.exe catalog-search --hash 0xd3f59a5e

# Launch the localhost-only REST JSON API (http://127.0.0.1:7286)
# Auto-generates a per-session POST auth token (Authorization: Bearer <token> or X-GTA6Lab-Token) and blocks non-loopback browser Origins.
.\bin\gta6lab.exe api-serve --listen 127.0.0.1:7286 --save .\SARC0000
```
REST endpoints: `/api/v1/health`, `/api/v1/sources`, `POST /api/v1/sync`, `/api/v1/hash/{hash}`, `/api/v1/joaat?name=...`, `/api/v1/search?q=&category=`, `/api/v1/sections`, `/api/v1/vehicles`, `/api/v1/vehicle-builds`, `/api/v1/weapons`, `/api/v1/cheats`, `/api/v1/consumables`, `/api/v1/trophies`, `/api/v1/fog-regions`, `/api/v1/garments`, `/api/v1/outfits`, `/api/v1/places`, `/api/v1/explorer`, `/api/v1/save/inspect`, `/api/v1/save/doctor`, `/api/v1/save/blocks`, `/api/v1/save/garage`, `POST /api/v1/save/recipe`, `POST /api/v1/save/preset`, `POST /api/v1/save/reveal-map`, `POST /api/v1/save/consumables`, `POST /api/v1/save/add-car`.

## License & Attribution
- Based on Save Garage by NotHGM (https://github.com/NotHGM/save-garage).
- SPDX-License-Identifier: `GPL-3.0-or-later` (see [NOTICE](NOTICE) for upstream GTA VI community data attributions and licensing).

