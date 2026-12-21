---
# The books' Command Complications tables, distilled to what changes play (our own wording: the fluff and the book's text are left out). A table is a hot spot's id
# (or `random` for a random contract's) and rows of `roll` (`5`, `4-5`, `7+`) with the effect `text`; a row with `side` is for that contract side only. A roll below the
# first row takes the first, one above the last the last. AS: is the Alpha Strike version.
tables:
  - hot_spot: achernar
    rows:
      - {roll: "1", text: "An SDR-8R Spider (3/4; AS Skill 3), a holdout, enters from a random edge perpendicular to the Defender's. The player who lost Initiative on turn 1 controls it first; each later turn the other player does if only one damaged it, else the Initiative loser. If both roll this it is 2/3 (AS Skill 2)."}
      - {roll: "2-3", text: "No complication."}
      - {roll: "4", text: "The opponent places 6 heavy-density minefields just before deployment."}
      - {roll: "5", text: "Before deployment the opponent turns 6 hexes into rubble (AS: three 2\" AOE counters), replacing buildings or on clear terrain."}
      - {roll: "6", text: "Partisans join the opponent for this track: Combined Arms support, numbers × track Scale, by 1D6: 1-2 two Mechanized Infantry Platoons; 3-4 two Fox Armored Cars; 5-6 one Vedette Medium Tank. Tybalt's roll gives them to the Home Guard, the Home Guard's to Tybalt."}
      - {roll: "7+", text: "Roll twice and apply both; ignore duplicates."}
  - hot_spot: alta_vista
    rows:
      - {roll: "1-2", text: "No complication."}
      - {roll: "3", text: "The Raven player may place up to 20 BSP (400 BV) of minefields per track Scale, within or adjacent to any building. They are not hidden. A minefield set off in or next to a building also damages that building (automatic hit)."}
      - {roll: "4", text: "Each player delays half their units (rounded up) one turn: they enter from their home edge on turn 2."}
      - {roll: "5", text: "Glare: ranged attacks whose line of sight passes within 1 hex (AS: 2\") of a building, or whose target is within 1 hex of one, are +1 to hit."}
      - {roll: "6", text: "The trial may be called off. From the End Phase of turn 3 (AS: turn 2), and every End Phase after, roll 2D6: on 4 or less Escobar ends it and all must leave (the target rises by 1 each turn after). Leaving at once pays combat pay as for a successful track and counts as a Raven win, without triggering Extraction. If both stay, Escobar has broken the contract and pays nothing for this or later terms. If only the Ravens stay, they fight on until Escobar has no units left."}
  - hot_spot: dahar
    rows:
      - {roll: "1-3", text: "No complication."}
      - {roll: "4", text: "Sandstorm: all attacks +1 to hit at medium range, +2 at long."}
      - {roll: "5", text: "Heatwave: 'Mechs build +1 heat a turn; ground vehicles −1 Flank MP (support assets −1 movement). No infantry in this track."}
      - {roll: "6", text: "Abandoned mine: the opponent places 1D6 sinkholes (AS: 2\" AOE markers), depth 6 (AS: 12\"). A unit entering one falls to the bottom and, if it survives, counts as crippled."}
      - {roll: "7", text: "Garbled orders: −20 VP per objective for the roller (once per objective, not per unit or component)."}
      - {roll: "8+", text: "Roll twice and apply both; ignore duplicates, don't reroll."}
  - hot_spot: le_blanc
    rows:
      - {roll: "1-3", text: "No complication."}
      - {roll: "4", text: "Sandstorm unprepared: pay 25 SP per unit deployed in this track, or that unit has −1 Run/Flank MP (AS: −2\" MV; assets lose 1 MP)."}
      - {roll: "5", text: "Undersupplied: every ammo crit starts at half ammo. AS: after turn 3, −1 damage on each unit without ENE."}
      - {roll: "6", text: "The opponent gets free support for this track, per Scale. As Attacker: 2 Motorized Conventional Infantry (Rifle, Gunnery 5) and 2 Galleon GAL-100 (5/6). As Defender: 2 MG Nest emplacements (CF 10, Armor 5, five light machine guns, Gunnery 5; AS: CF 3, Armor 1, 1/1/0), 1 Foot Conventional Infantry (Rifle, Gunnery 5) and 2 Galleon GAL-100."}
      - {roll: "7", text: "Sandstorm: all attacks +1 to hit at medium range, +2 at long (AS: +1 at medium or long)."}
      - {roll: "8+", text: "Roll twice and apply both; ignore duplicates, don't reroll."}
  - hot_spot: lucerne
    rows:
      - {roll: "1-3", text: "No complication."}
      - {roll: "4", text: "Conflicting orders: the mercenaries (the roller) have −2 Initiative for the first two turns."}
      - {roll: "5-6", text: "Reptile swarms: place 1D3 per mapsheet at random, each covering a centre hex and its neighbours, 1 level high (AS: 6\" AOE, 1\" high), no two sharing a centre. After each Movement Phase every swarm moves 2 hexes (AS: 4\") in a random direction, through anything but level 3+ hills and depth 2+ water. Ranged attacks into or through a swarm hex: non-energy +1 to hit, energy +2. An asset in a swarm hex in the Weapon Attack Phase takes 1D6 damage (AS: 0*). Swarms can't be damaged; a hit on their hex by an AI weapon stops their damage that turn."}
      - {roll: "7", text: "Heavy rain from round 3: all weapon attacks and Piloting checks +1 to hit (AS: weapon attacks and bog-down checks +1)."}
      - {roll: "8+", text: "Roll twice and apply both. Don't reroll No Complication; reroll other duplicates."}
  - hot_spot: melcher
    rows:
      - {roll: "1-3", text: "No complication."}
      - {roll: "4", text: "Battles are fought under Moonless Night."}
      - {roll: "5", text: "The opponent gets one extra Locust LCT-3V or UrbanMech UM-R80 per Scale (their choice), Piloting 6, Gunnery 5 (AS Skill 5)."}
      - {roll: "6", text: "At least 25% of your force by number of units must be AgroMechs: your own, or temporary employer-provided ones (this track only) from the Melcher Black Market table."}
      - {roll: "7+", text: "Roll twice and apply both. Don't reroll No Complication; reroll other duplicates."}
  - hot_spot: new_ivaarsen
    rows:
      - {roll: "1-3", side: Stephensons, text: "No complication."}
      - {roll: "4", side: Stephensons, text: "Sir Duncan is distracted: +1 to the target number of all his Skill rolls this track."}
      - {roll: "5", side: Stephensons, text: "One random BattleMech in your force takes falling damage before the track; add +2 to your running total of building hexes destroyed."}
      - {roll: "6", side: Stephensons, text: "Civilians shelter in buildings: all Stephensons units get +1 to hit with ranged attacks against ISF BattleMechs that have an adjacent building hex behind them in line of sight."}
      - {roll: "7", side: Stephensons, text: "The ISF player rolls 1D6 and records it; on that turn Sir Duncan takes a call from Siona and must perform Forced Withdrawal."}
      - {roll: "8+", side: Stephensons, text: "Roll twice and apply both. Don't reroll no complication; reroll other duplicates."}
      - {roll: "1-3", side: ISF, text: "No complication."}
      - {roll: "4", side: ISF, text: "+1 to your running total of destroyed building hexes."}
      - {roll: "5", side: ISF, text: "Your opponent gets 2 Long Tom Artillery Support Attacks per Scale this track."}
      - {roll: "6", side: ISF, text: "After initial deployment the Stephensons get 2 Mechanized Infantry Platoons per Scale, placed on any building hexes."}
      - {roll: "7", side: ISF, text: "The Stephensons get a Striker Light Tank per Scale."}
      - {roll: "8+", side: ISF, text: "Roll twice and apply both; ignore and don't reroll duplicates."}
  - hot_spot: pascagoula
    rows:
      - {roll: "1", text: "No complication."}
      - {roll: "2", text: "Shifting sand on all clear terrain: units of 40+ tons (AS: Size 2+) pay +1 MP per hex (AS: +1\" per inch) and +1 to PSRs (BT only). Hover and VTOL unaffected."}
      - {roll: "3", text: "Ash fall: direct and pulse energy weapon attacks +1 to hit (AS: all TAG and standard weapon attacks +1)."}
      - {roll: "4", text: "Your half of the map (centre line to your home edge) is a geyser field: each unit ending the Movement Phase there rolls 2D6; on 6 or less it adds 4 heat (AS: 1) and all weapon attacks from or against it this turn are +1 to hit."}
      - {roll: "5", text: "Crevasse: only your jump and airborne units deploy normally; the others are delayed a turn and enter from your home edge."}
      - {roll: "6", text: "Sand in everything: all repairs to units that took part in this track cost 50% more SP, whenever made."}
  - hot_spot: protection
    rows:
      - {roll: "1-3", text: "No complication."}
      - {roll: "4", text: "−2 Initiative for the first 2 turns."}
      - {roll: "5", text: "Battlefield Support reduced by 10 BSP (AS: 2) per Scale (200 BV a Scale)."}
      - {roll: "6", text: "The opponent gets two Vedette Medium Tanks as extra assets. On standard maps they are patrol boats: naval, may enter Depth 0+ water, level 0 for shooting."}
      - {roll: "7", text: "Monsoon: standard maps lower every hex level by 1; on Atlantis City maps every level 0 hex is depth 0 water. All attacks +1 to hit at medium range, +2 at long (AS: +1 at medium or long)."}
      - {roll: "8+", text: "Roll twice and apply both. Don't reroll No Complication; reroll other duplicates. If 6 and 7 both apply, the Vedettes sail the flooded streets."}
  - hot_spot: sun_prairie
    rows:
      - {roll: "1", text: "Lostech cache: +100 SP if you complete this track successfully."}
      - {roll: "2-3", text: "No complication."}
      - {roll: "4-5", text: "−2 Initiative for the first two turns."}
      - {roll: "6", text: "The opponent places 6 rubble hexes (AS: 2\" AOE terrain templates)."}
      - {roll: "7", text: "The opponent places 6 fire markers, each setting its hex and neighbours on fire (AS: six 6\" AOE fire templates), with light smoke. A unit ending the Movement Phase in fire gains 5 heat, +2 per burning hex moved through (AS: +1 heat in the End Phase). Units that don't track heat take it as damage. Smoke: +1 to hit if the line of sight passes through it or the target is in it."}
      - {roll: "8+", text: "Roll twice and apply both; ignore duplicates, don't reroll."}
  - hot_spot: tigress
    rows:
      - {roll: "1-2", text: "No complication."}
      - {roll: "3", text: "Tigress Home Guard: once both players are on the map, the Legion Trainers may spend up to 4 BSP per Scale (4/8/12; 80 BV a Scale each step) on Defensive Aerospace or Artillery Support."}
      - {roll: "4", text: "Rabid Foxes air support: once both players are on the map, the Roughriders Recon may spend up to 4 BSP per Scale on Offensive Aerospace Support."}
      - {roll: "5-6", text: "Fatigue: a to-hit roll of 12 is a near miss and does no damage."}
  - hot_spot: xhosa_vii
    rows:
      - {roll: "1-3", text: "No complication."}
      - {roll: "4", text: "Heavy snowfall: −1 running MP (AS: −2\" movement and −1 TMM); support units have MP halved."}
      - {roll: "5", text: "Geothermal steam: your pulse and direct-fire energy weapons are +1 to hit (AS: units with ENE +1). The opponent is unaffected unless they roll it too."}
      - {roll: "6", text: "Equipment malfunctions: all support Strikes do half damage, rounded down."}
      - {roll: "7", text: "Freezing blizzard: units dissipate 4 extra heat a turn (AS: 1) on both sides; for your attacks, range counts as doubled for range modifiers only (damage uses true range). If both roll it, both double; the heat is not doubled."}
      - {roll: "8+", text: "Roll twice and apply both. Don't reroll No Complication; reroll other duplicates."}
  - hot_spot: act_of_piracy
    rows:
      - {roll: "1-3", text: "No complication."}
      - {roll: "4", text: "Minefields: each player places two Minefield Supports within 3 hexes (AS: 5\") of the centre line."}
      - {roll: "5", text: "Each player deploys only half their units (rounded up) on turn 1; the rest enter on turn 2."}
      - {roll: "6", text: "Downpour: clear depth 0 water hexes become mud; if fewer than six, each player picks three more so there are at least six (AS: the opponent places two 6\" AOE mud templates). Mud: +1 MP per hex, a PSR on entering, and +1 to all PSRs in it. AS: units moving through mud may bog down."}
  - hot_spot: act_of_piracy_hinterlands
    rows:
      - {roll: "1-3", text: "No complication."}
      - {roll: "4", text: "Minefields: each player may place two Minefield Supports within 3 hexes (AS: 5\") of the centre line."}
      - {roll: "5", text: "Each player deploys only half their units (rounded up) on turn 1; the rest may enter on turn 2."}
      - {roll: "6", text: "Downpour: clear depth 0 water hexes become mud; if fewer than six, each player picks three more so there are at least six (AS: the opponent places two 6\" AOE mud templates). Mud: +1 MP per hex, a PSR on entering, and +1 to all PSRs in it. AS: units moving through mud may bog down."}
  - hot_spot: apostica
    rows:
      - {roll: "1-3", text: "No complication."}
      - {roll: "4", text: "Ill-prepared for dust and sand: the Threshold of all your support assets is 1 lower and their MP are halved, rounded up."}
      - {roll: "5", text: "Civilian chaos: the opponent gains four unarmed Foot Infantry assets. No unit may move through a hex holding one. A player who destroys one loses 1 Reputation at once."}
      - {roll: "6", text: "Equipment malfunctions: all your support assets do half damage, rounded down."}
      - {roll: "7", text: "Sandstorm: missile, pulse and direct-fire energy attacks +1 to hit (AS: all weapon attacks +1)."}
      - {roll: "8+", text: "Roll twice and apply both. Don't reroll No Complication; reroll other duplicates."}
  - hot_spot: benfled
    rows:
      - {roll: "1-3", text: "No complication."}
      - {roll: "4", text: "Locals light fires: mark 1D6 hexes anywhere as burning (AS: 1D6 2\" AOE fires). A unit ending its move in fire adds 5 heat, 2 per hex moved through (AS: 1 heat for moving through or ending in fire)."}
      - {roll: "5-6", text: "Pressure to finish: subtract 2 from the track's turn limit."}
      - {roll: "7", text: "Rail reinforcements: each Hell's Horses battle armor unit destroyed may redeploy once, 6 hexes (AS: 12\") back toward their home edge."}
      - {roll: "8+", text: "Roll twice and apply both. Don't reroll No Complication; reroll other duplicates."}
  - hot_spot: chahar
    rows:
      - {roll: "1-3", text: "No complication."}
      - {roll: "4", text: "Fatigue: Run/Flank MP −1 for all your units for three turns (AS: −2\" MV)."}
      - {roll: "5", text: "Warehouse raided: the opponent gains a Demolisher support asset on top of their force."}
      - {roll: "6", text: "Betrayal: a third of your support (rounded down, at least one), chosen at random, goes to the opponent."}
      - {roll: "7", text: "Booby traps: in setup the opponent picks eight booby-trapped building hexes. In each End Phase, for each with an enemy unit within 1 hex, roll 2D6, +1 per unit beyond two in range: on 9+ it explodes for 20 damage to units in its hex and 10 to adjacent ones, in 5-point groups (AS: as a HE Bomb)."}
      - {roll: "8+", text: "Roll twice and apply both. Don't reroll No Complication; reroll other duplicates."}
  - hot_spot: esteros
    rows:
      - {roll: "1-3", text: "No complication."}
      - {roll: "4", text: "Conflicting orders: the mercenaries have −2 Initiative for the first two turns."}
      - {roll: "5", text: "Two more Vedette Medium Tanks join the opposing force."}
      - {roll: "6", text: "Heatwave: all 'Mechs build 1 extra heat a turn; ground vehicles −1 Flank MP (AS: −2\" MV for all ground units)."}
      - {roll: "7+", text: "Sandstorm: +1 to hit at medium range, +2 at long (AS: +1 at medium or long)."}
  - hot_spot: evciler
    rows:
      - {roll: "1-3", text: "No complication."}
      - {roll: "4", text: "Magnetic interference: all weapon fire +1 to hit, lasers +2 (AS: +1, and +2 for units with ENE)."}
      - {roll: "5", text: "Snow storm: every attack counts as the next range band up; if that would be long range, no attack can be made. Minimum range is unaffected; short range is only for adjacent targets (AS: short range is 2\")."}
      - {roll: "6", text: "Interference wrecks comms: the mercenary force has −1 Initiative."}
      - {roll: "7", text: "Interference sharpens sensors: each side chooses +1 Initiative or −1 to hit for laser attacks (AS: or −1 for units with ENE, or half damage from a weapon that misses by one)."}
      - {roll: "8+", text: "Phantom 'Mechs: when one side beats the other's Initiative by 5 or more, half of the loser's units (random) can't fire that round; they still move. It repeats each round the margin is 5 or more."}
  - hot_spot: krievci
    rows:
      - {roll: "1-3", text: "No complication."}
      - {roll: "4", text: "Partisan sabotage: one 'Mech of your choice with at least a ton of ammo (or without ENE) has sabotaged bins. Roll 2D6 the first time each bin is used; on 5 or less it is worthless after one shot. AS: the unit takes a weapon hit after its first weapon attack."}
      - {roll: "5", text: "Partisan sabotage: one 'Mech of your choice loses half its armor (rounded down per location; AS: halve its Armor, rounded up, at least 1 lost)."}
      - {roll: "6", text: "Scrambled priorities: accept half your usual support (16 BSP a Scale, 320 BV) this track, or pay twice the BSP you want to keep in SP (up to 32 SP a Scale to keep the 16 BSP)."}
      - {roll: "7", text: "Rushed maintenance: each time one of your units is about to move, roll 2D6; on 9+ it has −1 Run/Flank MP (AS: −2\" MV)."}
      - {roll: "8+", text: "Roll again, and 100 SP of this track's combat bonus is held back, paid at the end of the contract with 10% extra."}
  - hot_spot: mississauga
    rows:
      - {roll: "1", text: "Advanced scanning: after deployment zones are chosen you may place 3 terrain chits on the map (AS: move 3 terrain pieces up to 3\"). Always applies on a natural 1, whatever the modifier."}
      - {roll: "2", text: "Extra vehicle support: you may select an additional 16 BSP (320 BV) of vehicles this mission (AS: add 40 PV of vehicles)."}
      - {roll: "3", text: "No complication."}
      - {roll: "4", text: "Conflicting commands: after deployment the opponent may change the facing of half your force to any hexsides (AS: move half your models 3\" in any direction)."}
      - {roll: "5", text: "Intense humidity: before Running/Flanking (AS: Sprinting) a unit must pass a PSR at +1 (AS: a Skill check at +1)."}
      - {roll: "6", text: "Pressure for results: only half your units (rounded up) deploy on turn 1; the rest enter on turn 2."}
      - {roll: "7+", text: "Experimental vehicles: each turn before moving each support vehicle in your force, subtract 1D6 from its MP."}
  - hot_spot: mkuranga
    rows:
      - {roll: "1-2", text: "No complication."}
      - {roll: "3", text: "High heat and humidity: +1 heat a turn for all units that track heat. AS: no complication."}
      - {roll: "4", text: "Illness: one of your units, chosen at random after units are assigned (no swapping it out), has +1 to all Gunnery and Piloting rolls (AS: attacks, control rolls and bog-down checks)."}
      - {roll: "5", side: Mbeki, text: "AML advisers aid Jengo: Jengo has +2 Initiative this track."}
      - {roll: "5", side: Jengo, text: "One of Mbeki's allies supports you with three sniper artillery strikes."}
      - {roll: "6", text: "Titanodon stampede: on turn 3 a herd crosses the battlefield along a path 3 hexes wide (AS: 6\"), from a random side through a random middle hex, in a straight line through everything but level 2+ hills and level 2 deep water. Speed 6 (AS: 12\"), moving last in the Movement Phase. Units in its path are charged in the Physical Attack Phase as a 40-ton 'Mech with Piloting 3 (AS: Size 2, +1 TMM, Skill 3)."}
      - {roll: "7+", text: "Roll twice and apply both. Don't reroll No Complication; reroll other duplicates."}
  - hot_spot: mogyorod
    rows:
      - {roll: "1-3", text: "No complication."}
      - {roll: "4-5", text: "Demon duck mobs: place 1D6−2 at random. Each fills a hex and counts as a 'Mech for stacking. You control them on odd turns, the opponent on even turns; they move after all other units, up to two hexes in any direction. They block line of sight as level 1 terrain and can't be destroyed."}
      - {roll: "6+", text: "Demon ducks are an extra objective for both players. A unit adjacent to a mob may pick one up as an Objective Raid component. No other objective may be claimed unless one of your units carries a duck; objectives met meanwhile count only once it has one."}
  - hot_spot: summit
    rows:
      - {roll: "1-3", text: "No complication."}
      - {roll: "4", text: "Extreme cold: no conventional infantry this track. Heat-tracking units subtract 2 from heat buildup each turn (AS: every unit's heat level −1 in the End Phase)."}
      - {roll: "5", text: "Rockslides: a unit next to a hex at least one level higher that fires a weapon able to do 15+ damage may trigger one. In the End Phase roll 2D6: on 9+ it does 10 damage (AS: 1) per level of difference, in 5-point groups to the front."}
      - {roll: "6", text: "Windstorm: −1 jump, VTOL and WiGE MP (AS: −2\" and −1 TMM while using them). Indirect fire +1 to hit."}
      - {roll: "7", text: "Conflicting orders from the liaison: −1 to Initiative rolls."}
      - {roll: "8+", text: "Roll twice and apply both. Don't reroll No Complication; reroll other duplicates."}
  - hot_spot: toland
    rows:
      - {roll: "1-3", text: "No complication."}
      - {roll: "4", text: "Insect swarm: for the first 3 turns each of your 'Mechs has −1 MP and dissipates 2 fewer heat (AS: −2\" MV and −1 TMM)."}
      - {roll: "5", text: "HQ alerted: subtract 1D6 from this track's turn limit."}
      - {roll: "6", text: "Heavy rain from round 3: all weapon attacks and Piloting checks +1 to hit (AS: weapon attacks +1)."}
      - {roll: "7+", text: "Roll twice and apply both. Don't reroll No Complication; reroll other duplicates."}
  - hot_spot: wotan
    rows:
      - {roll: "1-3", text: "No complication."}
      - {roll: "4", text: "Support assets in the line of fire: add a pair of cargo trucks to your force (not counted toward Scale limits). If the opponent destroys both they score a bonus 100 VP this track."}
      - {roll: "5", text: "Blowing sand: pulse and direct-fire energy attacks +1 to hit (AS: all weapon attacks +1). No VTOL or WiGE movement."}
      - {roll: "6", text: "Miners delay your deployment: after setup, before play, the opposing force makes one move with each unit at Walking or Cruising MP (AS: one ground move each)."}
      - {roll: "7", text: "Paramilitaries waylay part of your force: after setup one random unit of yours is delayed two turns and deploys on turn 3."}
      - {roll: "8+", text: "Roll twice and apply both."}
  - hot_spot: random
    rows:
      - {roll: "1", text: "You choose this track's mapsheet from the same map pack as the one rolled (both players: agree). AS: move 1D6 terrain pieces up to 1D6\" before deployment."}
      - {roll: "2", text: "No Rearm between this track and the contract's next."}
      - {roll: "3", text: "+250 SP per Scale bonus pay at the end of the track."}
      - {roll: "4", text: "No complication."}
      - {roll: "5", text: "For this track the Woods to-hit modifier is 1 lower when your units are targeted."}
      - {roll: "6", text: "After edge selection, before deployment, you may shift your Home Edge to an adjacent edge (if both do, the Attacker first)."}
      - {roll: "7", text: "Once this track the opponent may reroll one result on the Determining Critical Hits table."}
      - {roll: "8", text: "Once during the next track the opponent may reroll their Initiative."}
      - {roll: "9", text: "The opponent gains 2 Foot Conventional Infantry platoons per Scale, deploying anywhere on turn 2."}
      - {roll: "10", text: "The opponent gains 12 BSP (240 BV) per Scale for this track (AS: 20 PV of vehicles or infantry per Scale)."}
      - {roll: "11", text: "Your support rights for SP activities until the next track are 4 steps lower (not below step 1)."}
      - {roll: "12", text: "The opponent may empty one of your ammo bins before deployment (AS: one of your units takes a weapon hit)."}
      - {roll: "13", text: "You get 1 extra Strike support selection per Scale for this track."}
      - {roll: "14", text: "The opponent has +2 to Initiative rolls this track."}
      - {roll: "15", text: "After the track, roll the Purchase table three times instead of once, in front of your opponent."}
---

Author notes: Command Complications for each hot spot, and the random contracts', as tables the Prepare track wizard looks the roll up in.
