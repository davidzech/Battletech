# Notices

This is an unofficial fan project. BattleTech, BattleMech, 'Mech, MechWarrior and AeroTech are registered trademarks of
The Topps Company, Inc. MechWarrior Copyright Microsoft Corporation. This project is not endorsed by or affiliated with
The Topps Company, Catalyst Game Labs, Microsoft, Piranha Games, the MegaMek Team or MekBay.

## This project's code

The website's code (the Go server and its generators, templates, stylesheets and scripts) is licensed under the
**GNU General Public License v3.0 or later**; see [LICENSE](LICENSE). Parts of it follow MekBay's own code (the
crippled-unit rules in `internal/mekbay/condition.go` and the firepower and range figures worked out by
`internal/catalog/gen_units.go`), which is also GPL-3.0.

The GPL does not cover the material listed below, which keeps its own license.

## Material under other licenses

| What | Where | Source | License |
|---|---|---|---|
| Unit catalog, factions and eras | `data/units.json`, `data/factions.json`, `data/eras.json` | [MekBay](https://mekbay.com) (`db.mekbay.com`), built from [MegaMek Data](https://github.com/MegaMek/mm-data) | [CC BY-NC-SA 4.0](https://creativecommons.org/licenses/by-nc-sa/4.0/), as MegaMek Data |
| Weighted unit availability (how likely each unit is met, by faction and era) | `data/availability_weighted.json`, `internal/catalog/availability_weights.json` | MegaMek's availability data, as published by [MekBay](https://mekbay.com) (`online-assets/generated/mulized_availability_weighted.json`) | [CC BY-NC-SA 4.0](https://creativecommons.org/licenses/by-nc-sa/4.0/), as MegaMek Data |
| Unit index and availability generated from that catalog | `internal/catalog/units_index.json`, `internal/catalog/availability.json` | derived from the files above | [CC BY-NC-SA 4.0](https://creativecommons.org/licenses/by-nc-sa/4.0/) |
| Mech layouts and equipment catalog derived from MekBay's unit files | `internal/layouts/layouts.json.gz`, `internal/layouts/equipment.json.gz` | built by `internal/layouts/gen_layouts.go` from [MegaMek Data](https://github.com/MegaMek/mm-data) unit files as published by [MekBay](https://mekbay.com) | [CC BY-NC-SA 4.0](https://creativecommons.org/licenses/by-nc-sa/4.0/), as MegaMek Data |
| Mech unit files and equipment catalog used as test fixtures | `internal/mtf/testdata/` (`.mtf` files, `equipment.json` excerpt) | [MegaMek Data](https://github.com/MegaMek/mm-data) `data/mekfiles`, as published by [MekBay](https://mekbay.com) (`online-assets/generated/units`, `online-assets/static/equipment.json`) | [CC BY-NC-SA 4.0](https://creativecommons.org/licenses/by-nc-sa/4.0/), as MegaMek Data |
| Unit icons | `internal/catalog/icons/` | [MegaMek Data](https://github.com/MegaMek/mm-data), `data/images/units` | [CC BY-NC-SA 4.0](https://creativecommons.org/licenses/by-nc-sa/4.0/); see `internal/catalog/icons/NOTICE.md` |
| Weapon type icons | `internal/site/static/weapon-*.svg` | [MekBay](https://github.com/MegaMek/mekbay) | GPL-3.0-or-later; see `internal/site/static/weapon-icons-NOTICE.txt` |
| Group commander icon (chevron) | inline in `internal/site/static/forcelist.js` | [MekBay](https://github.com/MegaMek/mekbay) (`unit-block.component.html`) | GPL-3.0-or-later |
| Pilot portraits | `internal/pilot/portraits/` | MechWarrior 5 (Piranha Games / Microsoft) | used under Microsoft's [Game Content Usage Rules](https://www.xbox.com/en-US/developers/rules); see `internal/pilot/portraits/NOTICE.md` |
| Star systems, coordinates, faction ownership by era and faction colours | `internal/starmap/starmap.json` | built by `internal/starmap/gen_starmap.go` from the [Sarna Unified Cartography Kit](https://github.com/sarna-net/sarna-maps) (SUCKit, `data/`), compiled by the [Sarna.net](https://www.sarna.net) community from official BattleTech maps (contributors in the kit's Credits sheet) | the kit carries no license of its own; used with attribution, non-commercially, as Sarna.net's content is published (CC BY-NC-SA); the BattleTech data in it is The Topps Company / Catalyst Game Labs' |
| Delaunay triangulation | `internal/site/static/delaunator.min.js` | [Delaunator](https://github.com/mapbox/delaunator) 5.0.1, (C) 2021 Mapbox, bundling [robust-predicates](https://github.com/mourner/robust-predicates) (Unlicense) | ISC; see `internal/site/static/delaunator-LICENSE.txt` |
| QR code generator | `internal/site/static/qrcode.js` | qrcode-generator, (C) 2009 Kazuhiko Arase | MIT; see `internal/site/static/qrcode-LICENSE.txt` |
| BattleTech old-style font | `internal/site/static/bt_oldstyle.ttf` | "Battletech" font, version 1.00 (2004); its author is not named in the file | not covered by the GPL; its author's terms |
| Aces campaign icons and banners | `internal/site/static/aces-scouring-sands.jpg`, `internal/site/static/aces-snowblind.jpg`, and their 3:1 crops `aces-scouring-sands-banner.jpg`, `aces-snowblind-banner.jpg` | the BattleTech: Aces Scouring Sands and Snowblind box art (The Topps Company / Catalyst Game Labs), supplied by the campaign author | not covered by the GPL; used as fan, non-commercial material under its owners' terms |
| Era icons | `internal/site/static/era-*.webp` (Clan Invasion), `internal/site/static/era-ilclan.png` (ilClan) | official BattleTech era artwork (The Topps Company / Catalyst Game Labs): Clan Invasion supplied by the campaign author, ilClan from [MekBay](https://mekbay.com)'s web app (`public/images/eras/era07-ilclan.png`) | not covered by the GPL; used as fan, non-commercial material under its owners' terms |
| Faction emblems | `internal/site/static/faction-*.png` | official BattleTech artwork (The Topps Company / Catalyst Game Labs), from [MekBay](https://mekbay.com)'s web app (`public/images/factions/`) | not covered by the GPL; used as fan, non-commercial material under its owners' terms |
| Hot Spots region banners | `campaigns/HotSpots/images/*-banner.jpg` | official BattleTech artwork (The Topps Company / Catalyst Game Labs), 3:1 crops supplied by the campaign author | not covered by the GPL; used as fan, non-commercial material under its owners' terms |
| Campaign emblems | `campaigns/*/images/icon.webp` (Refusal War: the Clan Wolf ilClan emblem), `campaigns/HotSpots/images/icon.jpg` and its 3:1 banner `banner.jpg` (crops of the BattleTech: Mercenaries cover art) | official BattleTech artwork (The Topps Company / Catalyst Game Labs), supplied by the campaign author | not covered by the GPL; used as fan, non-commercial material under its owners' terms |
| Scouring Sands' opposing forces (units, Skill, AI deck, deployment, Command deck) | `internal/aces/books/scouring_sands.yaml` (each sortie's `opfor`) | FolkFirebrand's [aces-companion](https://github.com/FolkFirebrand/aces-companion), `src/lib/campaign-books/scouring-sands.ts`, from the BattleTech: Aces Scouring Sands campaign book (The Topps Company / Catalyst Game Labs) | GPL-3.0 (aces-companion); the book's game data used as fan, non-commercial material under its owners' terms |
| Snowblind's campaign path (sorties' force PV, pilot SP caps, Reconnaissance options, objectives, keywords, branches, opposing and allied forces) | `internal/aces/books/snowblind.yaml` | the BattleTech: Aces Snowblind campaign book (The Topps Company / Catalyst Game Labs), transcribed from the campaign author's copy; the opposing forces checked against FolkFirebrand's [aces-companion](https://github.com/FolkFirebrand/aces-companion), `src/lib/campaign-books/snowblind.ts` (branch `snowblind-opfor`) | the book's game data used as fan, non-commercial material under its owners' terms; GPL-3.0 (aces-companion) |
| Hot Spots campaign rules (starting force, Scale, warchest, Reputation, named pilot and recruit costs) | `campaigns/HotSpots/Intro.md` and the code it drives (`internal/content/hotspots.go`) | Hot Spots: Draconis Reach (The Topps Company / Catalyst Game Labs), from the campaign author's copy | the book's game data used as fan, non-commercial material under its owners' terms |
| Aces Edge Ability card rules (names, categories, type limits, rules text) | `internal/pilot/aces.go` (`AcesAbilityCatalog`) | the BattleTech: Aces Scouring Sands and Snowblind Edge Ability cards (The Topps Company / Catalyst Game Labs), transcribed from the campaign author's cards | the boxes' game text used as fan, non-commercial material under its owners' terms |
| Track rules (the generic tracks, and the hot spots' own tracks Bio-Gen Raid, Oxen Intercept, Duel and Flashpoint, as the books print them, minus the Alpha Strike rules) | `campaigns/HotSpots/Tracks/` | Hot Spots: Draconis Reach and Hot Spots: Hinterlands (The Topps Company / Catalyst Game Labs), which publishes the track rules | the books' text, shown on a track's page as fan, non-commercial material under its owners' terms |
| Campaign content | `campaigns/`, `Pages/` | the campaign author | not licensed under the GPL; all rights reserved by the author |

The non-commercial terms of CC BY-NC-SA 4.0 and of Microsoft's Game Content Usage Rules mean the site, as shipped with
this material, must not be used commercially.

## MekBay's web app (the proxy)

The site's MekBay proxy (`internal/mekbayproxy/proxy.go`) serves MekBay's web app to its visitors, fetched from
mekbay.com and modified in one way: the WebSocket address in its JavaScript (`` `wss://mekbay.com/ws` ``) is replaced
with the proxy's own `/ws`, and its service workers are replaced with stubs that unregister themselves. MekBay is
Copyright (C) The MegaMek Team and licensed under the GNU General Public License v3.0; its source code is at
<https://github.com/MegaMek/mekbay>, and the modification is the code in `internal/mekbayproxy/proxy.go`.
