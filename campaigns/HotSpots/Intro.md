---
title: Hot Spots Mercenaries Campaign
kind: hot_spots
image: images/banner.jpg   # the 3:1 banner at the top of the campaign page (a crop of the same art)
icon: images/icon.jpg   # the campaign's emblem on the home page (a crop of the BattleTech: Mercenaries cover art)
# A Chaos Campaign mercenary command, by the rules of Hot Spots: Draconis Reach (pp. 13-40), which supersede Hot Spots: Hinterlands'. A command starts as the
# book's standard command (pp. 15-18): Scale 1, 3,000 BV of one or two 'Mechs, a 3,000 SP warchest, Reputation 1 and two named pilots with 150 SP each; or as a
# Veteran Command (p. 19, below). Played by Total Warfare: no Battlefield Support Points, which the book's rules convert to BV instead (20 BV a point).
max_scale: 3   # the highest Scale Advanced Management sets (the Mercenary Command Scale Table, p. 36, goes to 3)
start_date: 3151-04   # the Draconis Reach campaign runs April 3151 to June 3152 (p. 38)
handicap_option: true   # a command may play with the named pilots' handicaps (p. 35), chosen when it starts
# 'Mech Commander (p. 38) is the default: 500 BV a Scale more to start (the bv figures below are its) and 3,500 BV a Scale in a track, in place of the free
# 32 BSP a Scale. bsp_option lets a command opt into the BSP instead, converted to BV (20 BV a point): 500 BV a Scale less to start, 3,640 a Scale in a track.
bsp_option: true
# The Veteran Command (optional rule, p. 19), for going straight to the bigger contracts: 12,000 BV of up to nine units (Scale 3 is 9,000 BV; the rest is a
# buffer; 13,500 under 'Mech Commander, its 10,500 and the same buffer: our reading), two of them any unit and the rest its faction's (the book's Opposing Forces lists, or the Force Manual's availability, which the site's faction
# lists stand for), no more than two of a design; 6,000 SP, Reputation 5, and four named pilots sharing 4,000 SP, 500 to 2,000 each.
veteran:
  scale: 3
  bv: 13500
  max_units: 9
  open_units: 2
  most_of_a_design: 2
  warchest: 6000
  reputation: 5
  named_pilots: 4
  pilot_sp: 4000
  pilot_sp_min: 500
  pilot_sp_max: 2000
# Where a command may start: the regions of the Hot Spots books. A command moves between them by paying for the jumps.
start_regions: [Hinterlands, Draconis Reach]
# The optional Tracking Jumps rule (Hot Spots: Draconis Reach p. 26): a command that tracks jumps starts at one of its region's hiring halls (as the star map
# names them) and pays for each jump to a contract. The Draconis Reach's halls are Tybalt and Proserpina (p. 26); the Hinterlands' is Kandersteg (Hot Spots:
# Hinterlands p. 42), filed by the star map under Matahari (Almotacen, Stonarboi on the map, only becomes a hiring hall at the end of 3151).
start_systems:
  - {system: Tybalt, region: Draconis Reach, note: Federated Suns hiring hall}
  - {system: Proserpina, region: Draconis Reach, note: Draconis Combine hiring hall}
  - {system: Matahari, name: Kandersteg, region: Hinterlands, note: Lyran Commonwealth hiring hall}
# Where Clan Sea Fox carries a command between the regions (Hot Spots: Draconis Reach p. 40), each port in its region; Almotacen is Stonarboi on the star map.
# The book's other Draconis Reach port, Hean, is left out: a jump from Tybalt, it runs the same passage and has no other use in the rules.
sea_fox_ports:
  - {system: Tybalt, region: Draconis Reach}
  - {system: Stonarboi, name: Almotacen, region: Hinterlands}
# Each region's 3:1 banner, shown on a command's pages while it is there.
region_banners:
  Hinterlands: images/hinterlands-banner.jpg
  Draconis Reach: images/draconis-reach-banner.jpg
starting_bv: 3500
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
