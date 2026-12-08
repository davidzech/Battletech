---
title: Hot Spots Mercenaries Campaign
kind: hot_spots
# A Chaos Campaign mercenary command, by the rules of Hot Spots: Draconis Reach (pp. 13-40), which supersede Hot Spots: Hinterlands'. Scale 1 is the
# book's start (pp. 15-18): 3,000 BV of units, one or two 'Mechs, a 3,000 SP warchest and Reputation 1. A command may start at a higher Scale, each of
# those times the Scale.
max_scale: 3   # the Mercenary Command Scale Table (p. 36) goes to 3
# Where a command may start: the regions of the Hot Spots books. A command moves between them by paying for the jumps.
start_regions: [Hinterlands, Draconis Reach]
# Each region's 3:1 banner, shown on a command's pages while it is there.
region_banners:
  Hinterlands: images/hinterlands-banner.jpg
  Draconis Reach: images/draconis-reach-banner.jpg
starting_bv: 3000
starting_min_mechs: 1
starting_max_mechs: 2
starting_warchest: 3000
starting_reputation: 1
starting_named_pilots: 2
starting_pilot_sp: 150
max_named_pilots: 4
recruit_cost: 150      # a new named pilot (SP Activity Cost Table, p. 33)
recruit_pilot_sp: 0    # begins with 0 SP to spend on improvements (p. 32)
mvp_sp: 20             # p. 34
mission_term: Track
min_players: 1
max_players: 4
availability_era: ilClan
# The books' mercenary backgrounds (Becoming a Mercenary): the faction whose units a command buys by default, offered to a command starting in its book's
# region (Mercenary is in both). Custom is always offered too (every unit of the ilClan era). The Republic of the Sphere fell in 3151, so its units are its
# Late Republic list.
factions:
  - Mercenary
  - {name: Lyran Commonwealth, regions: [Hinterlands]}
  - {name: Clan Jade Falcon, regions: [Hinterlands]}
  - {name: Pirates, regions: [Hinterlands]}
  - {name: Draconis Combine, regions: [Draconis Reach]}
  - {name: Federated Suns, regions: [Draconis Reach]}
  - {name: Republic of the Sphere, era: Late Republic, regions: [Draconis Reach]}
---

## Chaos Campaign: Mercenaries

*3151 to 3152*

The Draconis Combine and the Federated Suns are at war over the Draconis Reach. The Hinterlands are a lawless frontier that every warlord, pirate and would-be state is carving up. Both pay well for MechWarriors who don't ask too many questions.

Your mercenary command starts small: a 'Mech or two, a pair of named pilots and a warchest to keep them running. Choose where to start, take a contract at one of the region's hot spots, fight its tracks, collect your pay and salvage, and build a reputation worth hiring. When the work dries up, pay for the jumps and take it somewhere else.
