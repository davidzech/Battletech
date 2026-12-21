---
hot_spots:
  - id: achernar
    name: "Achernar"
    region: Draconis Reach
    pages: "74-77"
    system: "Achernar"
    terrain: "Wooded"
    tracks: "5"
    brief:
      tracks:
        - {n: 1, month: 2, track: Meeting Engagement, attacker: A}
        - {n: 2, month: 3, track: Pursuit, attacker: A, when: 'winner[1] == "A"'}
        - {n: 2, month: 3, track: Recon, attacker: B, when: 'winner[1] != "A"'}
        - {n: 3, month: 4, track: Strike, attacker: A, when: 'winner[1] == "A" and winner[2] == "A"'}
        - {n: 3, month: 4, track: Meeting Engagement, attacker: B, when: 'winner[1] == "A" and winner[2] != "A"'}
        - {n: 3, month: 4, track: Breakthrough, attacker: A, when: 'winner[1] != "A" and winner[2] == "A"'}
        - {n: 3, month: 4, track: Defend, attacker: A, when: 'winner[1] != "A" and winner[2] != "A"'}
        - {n: 4, month: 5, track: Breakthrough, attacker: A}
        - {n: 5, month: 6, track: Retreat, attacker: B}
      counters:
        - {id: defectors_lost, name: "Defector hover tanks destroyed", from: 3}
        - {id: support_lost, name: "Tybalt's complication support units destroyed"}
      units:
        - {name: Defectors, side: A, from: 3, per_scale: [CVJEdgarLightHoverTank, CVJEdgarLightHoverTank], gunnery: 4, piloting: 5, less: defectors_lost}
      victory:
        rule: expr
        sides:
          A: 'defectors_lost < 2 * scale or (wonOf("A", "Strike") > 0 and wonOf("A", "Retreat") > 0)'
          B: 'not (defectors_lost < 2 * scale or (wonOf("A", "Strike") > 0 and wonOf("A", "Retreat") > 0)) or support_lost >= 5'
        note: "Tybalt wins while a defector tank survives, or by winning both the Strike and the Retreat; the Home Guard otherwise, or by destroying 5 of the support units Tybalt's complications gave it."
    contracts:
      - id: "181999A"
        name: "Objective Raid"
        employer: "Duke Loren Hansen of Tybalt"
        side: "Tybalt"
        type: "Expedition"
        months: 6
        terms:
          base_pay: 8
          support: 6
          transport: 9
          salvage: 7
          command: 11
      - id: "181999B"
        name: "Planetary Defense"
        employer: "Achernar Home Guard"
        side: "Home Guard"
        type: "Retainer"
        months: 6
        terms:
          base_pay: 7
          support: 10
          transport: 5
          salvage: 8
          command: 8
  - id: alta_vista
    name: "Alta Vista"
    region: Draconis Reach
    pages: "78-81"
    system: "Alta Vista"
    terrain: "Urban"
    tracks: "1-4"
    complications: {liaison: 0, house: 0, integrated: 0, note: "Meeting Engagements only, and only the Escobar side rolls: once with Liaison command, twice with House, three times with Integrated."}
    brief:
      tracks:
        - {n: 1, month: 2, track: Meeting Engagement, attacker: B}
        - {n: 2, month: 2, track: Extraction, attacker: B, optional: true, when: 'winner[1] == "B"', note: "The Ravens may leave with their victory instead, ending the tracks. They fight with what they ended the last track with."}
        - {n: 2, month: 2, track: Meeting Engagement, attacker: B, when: 'winner[1] != "B"'}
        - {n: 3, month: 2, track: Extraction, attacker: B, optional: true, when: 'track[2] == "Meeting Engagement" and winner[2] == "B"', note: "The Ravens may leave with their victory instead, ending the tracks. They fight with what they ended the last track with."}
        - {n: 3, month: 3, track: Meeting Engagement, attacker: B, when: 'track[2] == "Meeting Engagement" and winner[2] != "B"'}
        - {n: 4, month: 3, track: Extraction, attacker: B, optional: true, when: 'track[3] == "Meeting Engagement" and winner[3] == "B"', note: "The Ravens may leave with their victory instead, ending the tracks. They fight with what they ended the last track with."}
      victory:
        rule: expr
        sides:
          A: 'playedOf("Meeting Engagement") > 0 and wonOf("A", "Meeting Engagement") * 2 >= playedOf("Meeting Engagement")'
          B: 'wonOf("B", "Extraction") > 0'
        note: "Escobar wins by completing half or more of the Meeting Engagements; the Ravens by winning the Extraction."
    contracts:
      - id: "565634A"
        name: "Holding Down the Fort"
        employer: "Merchant Colonel Escobar, Clan Sea Fox"
        side: "Escobar"
        type: "Garrison"
        months: 3
        terms:
          base_pay: 7
          support: 1
          transport: 9
          salvage: 8
          command: 8
        floor: {command: 8}
      - id: "565634B"
        name: "Militant Archaeology"
        employer: "Alliance Industries Diversified"
        side: "Ravens"
        type: "Raid"
        months: 3
        terms:
          base_pay: 7
          support: 1
          transport: 9
          salvage: 13
          command: 8
        fixed: [command]
  - id: dahar
    name: "Dahar"
    region: Draconis Reach
    pages: "82-85"
    system: "Dahar"
    planet: "Dahar IV"
    terrain: "Desert"
    tracks: "1-6"
    complications: {integrated: 2}
    brief:
      roll:
        months: [1, 2, 3]
        per_month: 2
        unique: true
        rows:
          - {track: Recon, attacker: B}
          - {track: Flank, attacker: B}
          - {track: Strike, attacker: B}
          - {track: Meeting Engagement, attacker: A}
          - {track: Assault, attacker: A}
          - {track: Retreat, attacker: A}
      victory: {rule: most, streak: 2, note: "Two tracks completed in a row win at once; otherwise the side with more tracks completed."}
    contracts:
      - id: "105112A"
        name: "Dahar Garrison"
        employer: "Duke Romy Sandoval-Dobson"
        side: "Garrison"
        type: "Garrison"
        months: 3
        terms:
          base_pay: 7
          support: 11
          transport: 7
          salvage: 5
          command: 8
        fixed: [command]
      - id: "105112B"
        name: "Dahar Raid"
        employer: "Felix Kurita, Metals of the Earth"
        side: "Raid"
        type: "Raid"
        months: 3
        terms:
          base_pay: 5
          support: 10
          transport: 9
          salvage: 8
          command: 8
  - id: le_blanc
    name: "Le Blanc"
    region: Draconis Reach
    pages: "86-89"
    system: "Le Blanc"
    terrain: "Desert"
    tracks: "2"
    brief:
      tracks:
        - {n: 1, month: 3, track: Objective Raid, attacker: A, note: "Modified: the Attacker wrecks medium buildings rather than grabbing the stuff."}
        - {n: 2, month: 3, track: Strike, attacker: A, when: 'winner[1] == "A"'}
        - {n: 2, month: 3, track: Retreat, attacker: B, when: 'winner[1] != "A"'}
      victory: {rule: final, note: "The side completing the final track wins."}
    contracts:
      - id: "124704A"
        name: "Operation Sundown"
        employer: "Draconis Combine Mustered Soldiery"
        side: "Draconis Combine"
        type: "Raid"
        months: 3
        terms:
          base_pay: 7
          support: 9
          transport: 7
          salvage: 3
          command: 8
      - id: "124704B"
        name: "Le Blanc Garrison"
        employer: "Armed Forces of the Federated Suns"
        side: "Federated Suns"
        type: "Garrison"
        months: 3
        terms:
          base_pay: 7
          support: 8
          transport: 7
          salvage: 7
          command: 3
  - id: lucerne
    name: "Lucerne"
    region: Draconis Reach
    pages: "90-93"
    system: "Lucerne"
    planet: "PZH2"
    terrain: "Wooded"
    tracks: "2-6"
    brief:
      roll:
        months: [1, 2, 3, 4, 5, 6]
        per_month: 2
        unique: true
        max: 6
        rows:
          - {track: Recon, attacker: B}
          - {track: Breakthrough, attacker: B}
          - {track: Objective Raid, attacker: B}
          - {track: Pushback, attacker: A}
          - {track: Pursuit, attacker: A, counts: 2}
          - {track: Assault, attacker: B, counts: 2}
        last: {track: Bio-Gen Raid, attacker: B, note: "A custom track, without complications."}
      victory: {rule: most, note: "The side with more tracks completed; a tie has no victor."}
    contracts:
      - id: "906245A"
        name: "Bio-Gen Retainer"
        employer: "Bio-Gen Industries"
        side: "Bio-Gen"
        type: "Garrison/Retainer/Defense"
        months: 6
        terms:
          base_pay: 8
          support: 11
          transport: 9
          salvage: 5
          command: 3
      - id: "906245B"
        name: "Eclipse Expeditions Special Operations"
        employer: "Eclipse Expeditions LLC"
        side: "Eclipse Expeditions"
        type: "Expedition/Raid"
        months: 6
        terms:
          base_pay: 7
          support: 1
          transport: 5
          salvage: 12
          command: 11
  - id: melcher
    name: "Melcher"
    region: Draconis Reach
    pages: "94-98"
    system: "Melcher"
    terrain: "Grasslands"
    tracks: "2"
    brief:
      tracks:
        - {n: 1, month: 2, track: Oxen Intercept, attacker: A, scale: 1, note: "A custom track, fought at the same time as the other: each side splits into two Scale 1 forces, a unit in only one."}
        - {n: 2, month: 2, track: Objective Raid, attacker: A, scale: 1, note: "Modified, fought at the same time as Oxen Intercept."}
      victory: {rule: any, note: "Completing either track wins."}
    contracts:
      - id: "867530A"
        name: "Cattle Rustling"
        employer: "Melcher Food Corporation"
        side: "Earwigs"
        type: "Retainer"
        months: 3
        terms:
          base_pay: 9
          support: 1
          transport: 9
          salvage: 1
          command: 11
        scale: 2
        min_bv: 6000
      - id: "867530B"
        name: "Thousand Oaks Garrison"
        employer: "Surinami Processing"
        side: "Border Collies"
        type: "Retainer"
        months: 3
        terms:
          base_pay: 7
          support: 1
          transport: 5
          salvage: 13
          command: 8
        scale: 2
  - id: new_ivaarsen
    name: "New Ivaarsen"
    region: Draconis Reach
    pages: "99-102"
    system: "New Ivaarsen"
    terrain: "Light Urban"
    tracks: "3"
    complications: {note: "Each side rolls on its own table."}
    brief:
      tracks:
        - {n: 1, month: 1, track: Strike, attacker: A}
        - {n: 2, month: 2, track: Meeting Engagement, attacker: A}
        - {n: 3, month: 3, track: Assault, attacker: B}
      counters:
        - {id: siona_survived, name: "Siona Stephenson survived the track (1 yes, 0 no)", from: 3, max: 1}
        - {id: nobles_operational, name: "Siona or Sir Duncan still has an operational 'Mech (1 yes, 0 no)", from: 3, max: 1}
        - {id: buildings_a, name: "Building hexes the Stephensons destroyed"}
        - {id: buildings_b, name: "Building hexes the ISF destroyed"}
      victory:
        rule: expr
        sides:
          A: 'siona_survived > 0 and nobles_operational > 0'
          B: 'won("B") > 0'
        note: "The Stephensons win if Siona survives the third track and she or Sir Duncan keeps an operational 'Mech; the ISF by winning a track. Both can win."
    contracts:
      - id: "421145A"
        name: "Asset Recovery"
        employer: "House Stephenson"
        side: "Stephensons"
        type: "Raid"
        months: 3
        terms:
          base_pay: 9
          support: 9
          transport: 9
          salvage: 3
          command: 8
      - id: "421145B"
        name: "Guerrilla Suppression"
        employer: "Draconis Combine Internal Security Force"
        side: "ISF"
        type: "Retainer"
        months: 3
        terms:
          base_pay: 7
          support: 6
          transport: 7
          salvage: 13
          command: 7
  - id: pascagoula
    name: "Pascagoula"
    region: Draconis Reach
    pages: "103-106"
    system: "Pascagoula"
    terrain: "Mountains"
    tracks: "2"
    complications: {liaison: 0, house: 0, integrated: 0}
    brief:
      tracks:
        - {n: 1, month: 2, track: Objective Raid, attacker: B, note: "Modified: the Jewel Thieves field the Fifth Ghost escorts, not their own units, guarding the four Ryu transports."}
        - {n: 2, month: 2, track: Pursuit, attacker: A, carry: true, when: 'winner[1] == "A"', note: "No repairs or reloading since track 1. The Thieves bring their own force and the surviving escorts."}
        - {n: 2, month: 2, track: Pursuit, attacker: B, carry: true, when: 'winner[1] != "A"', note: "No repairs or reloading since track 1. The Raiders load the captured Ryus onto their Mule DropShip."}
      counters:
        - {id: escorts_lost, name: "Fifth Ghost escorts destroyed", from: 1}
      units:
        - {name: Fifth Ghost escorts, side: A, tracks: [1], provided: true, gunnery: 3, piloting: 4, by_scale: [[BMChimera_CMA2K], [BMChimera_CMA2K, BMJenner_JR7C2], [BMChimera_CMA2K, BMDaimyo_DMO5K, BMJenner_JR7C2]]}
        - {name: Fifth Ghost escorts, side: A, tracks: [2], when: 'winner[1] == "A"', gunnery: 3, piloting: 4, less: escorts_lost, by_scale: [[BMChimera_CMA2K], [BMChimera_CMA2K, BMJenner_JR7C2], [BMChimera_CMA2K, BMDaimyo_DMO5K, BMJenner_JR7C2]]}
      victory: {rule: all, note: "Completing both tracks wins."}
    contracts:
      - id: "145202A"
        name: "Family Jewels"
        employer: "Oyabun Jamal Matsumoto"
        side: "Jewel Thieves"
        type: "Security Duty"
        months: 3
        terms:
          base_pay: 7
          support: 1
          transport: 5
          salvage: 13
          command: 11
        fixed: [command]
      - id: "145202B"
        name: "The Great Ruby Robbery"
        employer: "Twenty-First Rangers"
        side: "Ranger Raiders"
        type: "Objective Raid"
        months: 3
        terms:
          base_pay: 7
          support: 9
          transport: 6
          salvage: 4
          command: 11
        fixed: [command]
  - id: protection
    name: "Protection"
    region: Draconis Reach
    pages: "108-112"
    system: "Protection"
    terrain: "Wetlands"
    tracks: "4"
    brief:
      tracks:
        - {n: 1, month: 2, track: Recon, attacker: A}
        - {n: 2, month: 3, track: Meeting Engagement, attacker: "winner:1"}
        - {n: 3, month: 4, track: Assault, attacker: A, when: 'winner[1] == "A" and winner[2] == "A"'}
        - {n: 3, month: 4, track: Pushback, attacker: B, when: 'winner[1] == "B" and winner[2] == "B"'}
        - {n: 3, month: 4, track: Flank, attacker: choice, when: 'not (winner[1] == "A" and winner[2] == "A") and not (winner[1] == "B" and winner[2] == "B")', note: "Each side rolls 2D6; the higher chooses to attack or defend."}
        - {n: 4, month: 5, track: Pursuit, attacker: A, note: "Governor Hale flees in a hover Mobile HQ: Platinum Sands must capture it, not destroy it."}
      victory: {rule: most, note: "The side with more tracks completed; a tie is a draw."}
    contracts:
      - id: "138910A"
        name: "Platinum Sands Supplemental Security Agreement"
        employer: "Platinum Sands Holdings"
        side: "Platinum Sands"
        type: "Retainer"
        months: 6
        terms:
          base_pay: 8
          support: 2
          transport: 9
          salvage: 9
          command: 7
      - id: "138910B"
        name: "Protection Garrison"
        employer: "Kanagawa Group"
        side: "Kanagawa Group"
        type: "Retainer"
        months: 6
        terms:
          base_pay: 7
          support: 3
          transport: 9
          salvage: 7
          command: 8
  - id: sun_prairie
    name: "Sun Prairie"
    region: Draconis Reach
    pages: "113-115"
    system: "Sun Prairie"
    terrain: "Grasslands"
    tracks: "0-5"
    brief:
      roll:
        months: [1, 2, 3]
        per_month: 2
        unique: true
        rows:
          - {track: Breakthrough, attacker: B}
          - {track: Objective Raid, attacker: B}
          - {track: Strike, attacker: B}
          - {track: Recon, attacker: A}
          - {track: Meeting Engagement, attacker: A}
          - {}
      victory: {rule: most, streak: 2, tie: both, note: "Two tracks completed in a row win at once; otherwise more tracks completed; a tie with a track each is both's victory."}
    contracts:
      - id: "105070A"
        name: "Sun Prairie Garrison"
        employer: "Baron Elias Navarro"
        side: "Garrison"
        type: "Garrison"
        months: 6
        terms:
          base_pay: 7
          support: 11
          transport: 7
          salvage: 5
          command: 8
      - id: "105070B"
        name: "Sun Prairie Raid"
        employer: "Tai-sa Roland Samuels"
        side: "Raid"
        type: "Raid"
        months: 3
        combat_pay: 2
        terms:
          base_pay: 4
          support: 2
          transport: 5
          salvage: 8
          command: 11
  - id: tigress
    name: "Tigress"
    region: Draconis Reach
    pages: "116-119"
    system: "Tigress"
    terrain: "Grasslands"
    tracks: "2"
    complications: {liaison: 0, house: 0, integrated: 0}
    brief:
      tracks:
        - {n: 1, month: 2, track: Recon, attacker: B, note: "A training exercise: a Meeting Engagement of the Trainers against their trainees until the Roughriders arrive, then a Recon."}
        - {n: 2, month: 2, track: Meeting Engagement, attacker: choice, note: "Armor repaired and ammunition reloaded, but internal damage and critical hits from track 1 remain."}
      counters:
        - {id: trainees_lost, name: "Legion trainees destroyed", from: 1}
      units:
        - {name: Legion trainees, side: B, tracks: [1], gunnery: 4, piloting: 6, by_scale: [[BMVindicator_VND7L], [BMVindicator_VND7L, BMCicada_CDA4A], [BMVindicator_VND7L, BMCicada_CDA4A, BMCicada_CDA4A]]}
        - {name: Legion trainees, side: A, tracks: [2], gunnery: 4, piloting: 6, less: trainees_lost, by_scale: [[BMVindicator_VND7L], [BMVindicator_VND7L, BMCicada_CDA4A], [BMVindicator_VND7L, BMCicada_CDA4A, BMCicada_CDA4A]]}
        - {name: Roughriders liaison, side: B, tracks: [2], gunnery: 3, piloting: 3, by_scale: [[BMCaesar_CES5D]]}
      victory: {rule: any, note: "Completing a track wins; both sides can."}
    contracts:
      - id: "312332A"
        name: "Tigress Trainers"
        employer: "Mandrissa Estrella Laurel"
        side: "Legion Trainers"
        type: "Cadre Duty"
        months: 3
        terms:
          base_pay: 8
          support: 8
          transport: 9
          salvage: 3
          command: 3
      - id: "312332B"
        name: "Roughriders Reconnaissance"
        employer: "Duke Loren Hansen"
        side: "Roughriders Recon"
        type: "Recon Raid"
        months: 3
        terms:
          base_pay: 5
          support: 9
          transport: 7
          salvage: 13
          command: 8
  - id: xhosa_vii
    name: "Xhosa VII"
    region: Draconis Reach
    pages: "120-123"
    system: "Xhosa"
    planet: "Xhosa VII"
    terrain: "Woods"
    tracks: "3"
    brief:
      tracks:
        - {n: 1, month: 1, track: Recon, attacker: A}
        - {n: 2, month: 2, track: Breakthrough, attacker: A, note: "A supply run: four trucks; the Federated Suns win the track if half or more get through."}
        - {n: 3, month: 3, track: Assault, attacker: A, when: 'winner[2] == "A"'}
        - {n: 3, month: 3, track: Strike, attacker: B, when: 'winner[2] != "A"'}
      victory: {rule: final, note: "The side completing the final track wins."}
    contracts:
      - id: "200818A"
        name: "Operation Cold Relief"
        employer: "Armed Forces of the Federated Suns"
        side: "Federated Suns"
        type: "Relief Duty"
        months: 3
        terms:
          base_pay: 7
          support: 8
          transport: 7
          salvage: 3
          command: 7
      - id: "200818B"
        name: "Reforged Honor"
        employer: "Draconis Combine Mustered Soldiery"
        side: "Draconis Combine"
        type: "Invasion"
        months: 3
        terms:
          base_pay: 9
          support: 3
          transport: 5
          salvage: 10
          command: 3
  - id: act_of_piracy
    name: "Act of Piracy"
    region: Draconis Reach
    pages: "124-126"
    system: ""
    terrain: "Random"
    tracks: "1"
    repeat: true
    complications: {liaison: 0, house: 0, integrated: 0, note: "One roll for the track, not one per player."}
    brief:
      special: piracy
      systems:
        - {system: "Beaumont", loot: "Agricultural machinery", opfor: "Federated Suns"}
        - {system: "De Berry", loot: "Mining machinery", opfor: "Mercenary", note: "Ice on water and high ground."}
        - {system: "Tancredi", loot: "Laser weapons", opfor: "Draconis Combine", bonus: 1, note: "Tancredi IV. Part of the payment may be taken doubled, for repairs only."}
        - {system: "Mirach", loot: "Ores", opfor: "Mercenary", bonus: 1, note: "Low gravity."}
        - {system: "Johnsondale", loot: "Combat vehicles", opfor: "Federated Suns", note: "The loot may be Striker tanks instead of components."}
        - {system: "Hazelhurst", loot: "Casks of wine", opfor: "Raven Alliance", note: "Units carrying the loot move slowly or lose it."}
      tracks:
        - {n: 1, month: 2, track: Objective Raid, attacker: A}
      counters:
        - {id: components, name: "Components pirated", from: 1}
      victory: {rule: any, note: "The side completing the track wins."}
    contracts:
      - id: "0000015A"
        name: "Act of Piracy"
        employer: ""
        side: "Pirates"
        type: "Piracy"
        months: 3
        fixed: [base_pay, command, salvage, support, transport]
        terms:
          base_pay: 0
          support: 1
          transport: 5
          salvage: 13
          command: 11
      - id: "0000015B"
        name: "Garrison"
        employer: "A local government"
        side: "The Law"
        type: "Garrison"
        months: 3
        fixed: [command]
        terms:
          base_pay: 7
          support: 1
          transport: 9
          salvage: 9
          command: 11
  - id: game_world_carcassonne
    name: "Game World: Carcassonne"
    region: Draconis Reach
    pages: "128-131"
    system: "Carcassonne"
    terrain: "Fungal"
    tracks: "1-3"
    repeat: true
    complications: {none: true}
    brief:
      special: duels
      max_reputation: 5
      tracks:
        - {n: 1, month: 1, track: Duel, attacker: choice, note: "No open (class six) duels."}
        - {n: 2, month: 2, track: Duel, attacker: choice, note: "No open (class six) duels."}
        - {n: 3, month: 3, track: Duel, attacker: choice, note: "No open (class six) duels."}
      counters:
        - {id: vp, name: "Duel VP scored (the objectives' VP, paid as combat pay)"}
        - {id: class, name: "The duel's class (2 light, 3 medium, 4 heavy, 5 assault, 6 open)", max: 6}
      victory: {rule: wins, wins: 2, note: "Two duels won make the three months a victory, with a tournament trophy."}
    contracts:
      - id: "GW-CarcassonneA"
        name: "Duels: Carcassonne"
        employer: ""
        side: "Gladiators"
        type: "Duels"
        months: 3
        fixed: [base_pay, command, salvage, support, transport]
        terms:
          base_pay: 0
          support: 1
          transport: 5
          salvage: 1
          command: 11
  - id: game_world_xhosa
    name: "Game World: Xhosa VII"
    region: Draconis Reach
    pages: "128-131"
    system: "Xhosa"
    terrain: "Woods"
    tracks: "1-3"
    repeat: true
    complications: {none: true}
    brief:
      special: duels
      max_reputation: 10
      duel_bonus: 0.5
      tracks:
        - {n: 1, month: 1, track: Duel, attacker: choice, note: "The Easter Ice Fights: once a year, one duel a command, in a Freezing Blizzard."}
        - {n: 2, month: 2, track: Duel, attacker: choice, note: "The Easter Ice Fights: once a year, one duel a command, in a Freezing Blizzard."}
        - {n: 3, month: 3, track: Duel, attacker: choice, note: "The Easter Ice Fights: once a year, one duel a command, in a Freezing Blizzard."}
      counters:
        - {id: vp, name: "Duel VP scored (the objectives' VP, paid as combat pay)"}
        - {id: class, name: "The duel's class (2 light, 3 medium, 4 heavy, 5 assault, 6 open)", max: 6}
      victory: {rule: wins, wins: 2, note: "Two duels won make the three months a victory, with a tournament trophy."}
    contracts:
      - id: "GW-XhosaA"
        name: "Duels: Xhosa VII"
        employer: ""
        side: "Gladiators"
        type: "Duels"
        months: 3
        fixed: [base_pay, command, salvage, support, transport]
        terms:
          base_pay: 0
          support: 1
          transport: 5
          salvage: 1
          command: 11
  - id: game_world_tybalt
    name: "Game World: Tybalt"
    region: Draconis Reach
    pages: "128-131"
    system: "Tybalt"
    terrain: "Urban"
    tracks: "1-3"
    repeat: true
    complications: {none: true}
    brief:
      special: duels
      max_reputation: 3
      tracks:
        - {n: 1, month: 1, track: Duel, attacker: choice, note: "The Festival Grounds: no assault (class five) duels; every building a ruin."}
        - {n: 2, month: 2, track: Duel, attacker: choice, note: "The Festival Grounds: no assault (class five) duels; every building a ruin."}
        - {n: 3, month: 3, track: Duel, attacker: choice, note: "The Festival Grounds: no assault (class five) duels; every building a ruin."}
      counters:
        - {id: vp, name: "Duel VP scored (the objectives' VP, paid as combat pay)"}
        - {id: class, name: "The duel's class (2 light, 3 medium, 4 heavy, 5 assault, 6 open)", max: 6}
      victory: {rule: wins, wins: 2, note: "Two duels won make the three months a victory, with a tournament trophy."}
    contracts:
      - id: "GW-TybaltA"
        name: "Duels: Tybalt"
        employer: ""
        side: "Gladiators"
        type: "Duels"
        months: 3
        fixed: [base_pay, command, salvage, support, transport]
        terms:
          base_pay: 0
          support: 1
          transport: 5
          salvage: 1
          command: 11
  - id: alyina
    name: "Alyina"
    region: Hinterlands
    pages: "74-77"
    system: "Alyina"
    terrain: "Wooded-Jungle"
    tracks: "2"
    complications: {none: true}
    brief:
      tracks:
        - {n: 1, month: 3, track: Objective Raid, attacker: B, rolls: [1, 2], note: "Alyina Raid Table 1-2: the Factory Zone's parts supplier, urban terrain."}
        - {n: 1, month: 3, track: Defend, attacker: A, rolls: [3, 4], note: "Alyina Raid Table 3-4: the Night Owls hold a road crossing for 8 turns."}
        - {n: 1, month: 3, track: Strike, attacker: B, rolls: [5, 6], note: "Alyina Raid Table 5-6: the Night Owls strike, then withdraw."}
        - {n: 2, month: 3, track: Breakthrough, attacker: B, when: 'winner[1] == "B"', note: "Only rearming and armor repair since track 1."}
        - {n: 2, month: 3, track: Objective Raid, attacker: B, when: 'winner[1] != "B"', note: "Urban terrain. Only rearming and armor repair since track 1."}
      victory: {rule: any, note: "Each side completing a track may claim victory; both can."}
    contracts:
      - id: "454987A"
        name: "Lone Wolf Retainer"
        employer: "Lone Wolves"
        side: "Lone Wolves"
        type: "Retainer"
        months: 3
        terms:
          base_pay: 7
          support: 1
          transport: 5
          salvage: 13
          command: 8
        fixed: [base_pay, support, transport, salvage, command]
      - id: "454987B"
        name: "Daring Heist"
        employer: "Night Owls"
        side: "Night Owls"
        type: "Diversionary Raid"
        months: 3
        terms:
          base_pay: 7
          support: 1
          transport: 9
          salvage: 13
          command: 7
        fixed: [command]
  - id: apostica
    name: "Apostica"
    region: Hinterlands
    pages: "80-83"
    system: "Apostica"
    terrain: "Desert"
    tracks: "5"
    brief:
      tracks:
        - {n: 1, month: 1, track: Recon, attacker: A}
        - {n: 2, month: 1, track: Meeting Engagement, attacker: A}
        - {n: 3, month: 2, track: Objective Raid, attacker: B, note: "Oasis must be one of the mapsheets."}
        - {n: 4, month: 2, track: Pursuit, attacker: "loser:3"}
        - {n: 5, month: 3, track: Defend, attacker: "loser:2", note: "AeroBase #1 must be one of the mapsheets; each side guards three unarmed civilian groups."}
      victory: {rule: most, note: "The side completing more of the five tracks wins."}
    contracts:
      - id: "103490A"
        name: "Ganshoren—Apostica Raid"
        employer: "Antje Kopper, Duchess of Ganshoren"
        side: "Ganshoren"
        type: "Raid"
        months: 3
        terms:
          base_pay: 8
          support: 12
          transport: 7
          salvage: 5
          command: 7
      - id: "103490B"
        name: "Leganes—Apostica Raid"
        employer: "Edward Urbanick, Duke of Leganes"
        side: "Leganes"
        type: "Raid"
        months: 3
        terms:
          base_pay: 5
          support: 11
          transport: 7
          salvage: 6
          command: 8
  - id: benfled
    name: "Benfled"
    region: Hinterlands
    pages: "84-86"
    system: "Benfled"
    terrain: "Grasslands"
    tracks: "6"
    brief:
      tracks:
        - {n: 1, month: 2, track: Meeting Engagement, attacker: B, note: "The Hell's Horses field Star Captain Vasilii in place of one 'Mech."}
        - {n: 2, month: 2, track: Recon, attacker: B, when: 'winner[1] != "B"'}
        - {n: 2, month: 2, track: Pursuit, attacker: A, when: 'winner[1] == "B"'}
        - {n: 3, month: 3, track: Meeting Engagement, attacker: B, when: 'track[2] == "Recon" && winner[2] == "B"', note: "Track 1 again, Vasilii with it."}
        - {n: 3, month: 3, track: Pursuit, attacker: A, when: 'track[2] == "Recon" && winner[2] != "B"'}
        - {n: 4, month: 3, track: Pursuit, attacker: A, when: 'track[3] == "Meeting Engagement" && winner[3] != "B"'}
      units:
        - {name: "Star Captain Vasilii", side: A, tracks: [1], by_scale: [[BMThor_Q]], gunnery: 1, piloting: 3}
        - {name: "Star Captain Vasilii", side: A, tracks: [3], when: 'track[2] == "Recon"', by_scale: [[BMThor_Q]], gunnery: 1, piloting: 3}
      victory:
        rule: expr
        sides:
          B: 'wonOf("B", "Meeting Engagement") > 0'
          A: 'wonOf("B", "Meeting Engagement") == 0 && wonOf("A", "Pursuit") > 0'
        note: "Tamar wins by completing a Meeting Engagement; failing them all while the Hell's Horses complete a Pursuit, the Hell's Horses win."
    contracts:
      - id: "204055B"
        name: "Eliminate Koniz Falcons"
        employer: "Armed Forces of Tamar"
        side: "Tamar"
        type: "Strike"
        months: 3
        terms:
          base_pay: 6
          support: 9
          transport: 9
          salvage: 10
          command: 8
  - id: chahar
    name: "Chahar"
    region: Hinterlands
    pages: "88-92"
    system: "Chahar"
    terrain: "Urban"
    tracks: "6"
    brief:
      roll:
        months: [1, 2, 3, 4, 5, 6]
        per_month: 2
        unique: true
        max: 6
        rows:
          - {track: Recon, attacker: B}
          - {track: Breakthrough, attacker: B}
          - {track: Objective Raid, attacker: B, counts: 2}
          - {track: Pushback, attacker: A, counts: 2}
          - {track: Pursuit, attacker: A, counts: 2}
          - {track: Strike, attacker: B, counts: 3}
        last: {track: Flashpoint, attacker: choice, note: "The book's own track: both sides race for an abandoned vehicle of primed nuclear warheads. Stealing it breaches the contract."}
      victory: {rule: most, note: "The side completing more tracks wins; the contract's tracks end with Flashpoint, the sixth."}
    contracts:
      - id: "105837A"
        name: "Chahar Garrison"
        employer: "Council of Eight Gurus"
        side: "Chahar"
        type: "Garrison/Defense"
        months: 6
        terms:
          base_pay: 4
          support: 9
          transport: 5
          salvage: 13
          command: 7
      - id: "105837B"
        name: "Chahar Raid"
        employer: "Trellshire Industries"
        side: "Trellshire"
        type: "Raid"
        months: 6
        terms:
          base_pay: 7
          support: 11
          transport: 6
          salvage: 5
          command: 8
  - id: esteros
    name: "Esteros"
    region: Hinterlands
    pages: "92-96"
    system: "Esteros"
    terrain: "Desert"
    tracks: "1-6"
    complications: {house: 0, integrated: 0}
    brief:
      roll:
        months: [1, 2, 3]
        per_month: 2
        unique: true
        rows:
          - {track: Breakthrough, attacker: B, note: "Both sides may also capture a crippled or destroyed enemy unit with its cockpit for intelligence."}
          - {track: Objective Raid, attacker: B, note: "A crate may hold degraded parts (2D6 10+): each cuts repair costs 10%."}
          - {track: Strike, attacker: B, note: "The Defender may hide a Dig King MiningMech per full lance the Attacker fields, beyond its BV."}
          - {track: Recon, attacker: A, note: "The Defender may hide up to six sinkholes."}
          - {track: Meeting Engagement, attacker: A}
          - {track: Pushback, attacker: A}
      victory: {rule: most, streak: 2, note: "Two tracks completed in a row win at once; otherwise the side with more tracks completed after month 3."}
    contracts:
      - id: "104691A"
        name: "Esteros Reclamation"
        employer: "Esteros Planetary Assembly"
        side: "Assembly"
        type: "Pirate Hunt"
        months: 3
        terms:
          base_pay: 7
          support: 11
          transport: 8
          salvage: 5
          command: 8
      - id: "104691B"
        name: "Esteros Disruption"
        employer: "Warlord Ruhi Panja"
        side: "Warlord"
        type: "Raid"
        months: 3
        terms:
          base_pay: 4
          support: 2
          transport: 5
          salvage: 10
          command: 11
  - id: evciler
    name: "Evciler"
    region: Hinterlands
    pages: "96-100"
    system: "Evciler"
    terrain: "Mountains"
    tracks: "2-3"
    brief:
      tracks:
        - {n: 1, month: 2, track: Objective Raid, attacker: A, note: "Horse Pen: capture the Third Horde's mascot in a 6-hex pen."}
        - {n: 2, month: 2, track: Pursuit, attacker: B}
        - {n: 3, month: 3, track: Defend, attacker: B, when: 'winner[2] != "A"'}
      victory:
        rule: expr
        sides:
          A: 'wonOf("A", "Objective Raid") > 0 && wonOf("A", "Pursuit") + wonOf("A", "Defend") > 0'
          B: 'played >= 2 && !(wonOf("A", "Objective Raid") > 0 && wonOf("A", "Pursuit") + wonOf("A", "Defend") > 0)'
        note: "The mercenaries win by completing the Objective Raid and the Pursuit or the Defend; otherwise the Hell's Horses win."
    contracts:
      - id: "950014A"
        name: "Rodeo Raid"
        employer: "Spatial Pursuits, Ltd."
        side: "Mercenaries"
        type: "Recon/Raid/Retainer"
        months: 6
        terms:
          base_pay: 12
          support: 1
          transport: 6
          salvage: 10
          command: 8
  - id: krievci
    name: "Krievci"
    region: Hinterlands
    pages: "101-104"
    system: "Krievci"
    terrain: "Desert"
    tracks: "2"
    brief:
      tracks:
        - {n: 1, month: 3, track: Assault, attacker: B}
        - {n: 2, month: 3, track: Assault, attacker: B, when: 'winner[1] == "A"', note: "Only armor repair and rearming since track 1."}
        - {n: 2, month: 3, track: Objective Raid, attacker: A, when: 'winner[1] != "A"', note: "A week later. The Attacker may add four medium buildings, the supply depot, on the Defender's half."}
        - {n: 3, month: 4, track: Recon, attacker: B, optional: true, when: 'winner[1] != "" && winner[1] == winner[2]', note: "Urban terrain. The side that lost both month-3 tracks may withdraw instead, ending the tracks; it pays double SP costs from now on."}
        - {n: 3, month: 4, track: Recon, attacker: B, when: '!(winner[1] != "" && winner[1] == winner[2])', note: "Urban terrain."}
        - {n: 4, month: 5, track: Recon, attacker: B, note: "Wooded terrain."}
        - {n: 5, month: 6, track: Defend, attacker: B, when: 'wonOf("B", "Recon") > 0', note: "Urban terrain."}
        - {n: 5, month: 6, track: Assault, attacker: A, when: 'wonOf("B", "Recon") == 0', note: "Urban terrain."}
      victory:
        rule: expr
        sides:
          A: '(winner[1] == "A" && winner[2] == "A") || (played >= 5 && winner[5] == "A")'
          B: '(winner[1] == "B" && winner[2] == "B") || (played >= 5 && winner[5] == "B")'
        note: "A side wins by completing both month-3 tracks, or else the final track."
    contracts:
      - id: "11001156A"
        name: "Blue Martens Covert Operations"
        employer: "Lyran Commonwealth Intelligence Corps"
        side: "Blue Martens"
        type: "Covert Operations"
        months: 6
        terms:
          base_pay: 7
          support: 1
          transport: 5
          salvage: 13
          command: 8
      - id: "11001156B"
        name: "Krievci Ducal Retainer"
        employer: "Duke Stephen Sabor"
        side: "Duke's Own"
        type: "Retainer"
        months: 6
        terms:
          base_pay: 7
          support: 1
          transport: 5
          salvage: 13
          command: 8
  - id: mississauga
    name: "Mississauga"
    region: Hinterlands
    pages: "105-108"
    system: "Mississauga"
    terrain: "Grasslands"
    tracks: "6"
    brief:
      tracks:
        - {n: 1, month: 2, track: Breakthrough, attacker: A, note: "Landing Zone: no buildings."}
        - {n: 2, month: 3, track: Defend, attacker: B, note: "Combat Depot."}
        - {n: 3, month: 4, track: Objective Raid, attacker: A, optional: true, when: 'winner[2] == "A"', note: "Rail Hub, open once the Rattler held the Combat Depot."}
        - {n: 4, month: 4, track: Meeting Engagement, attacker: A, optional: true, note: "Aeroplex: whoever completes it keeps 40 BSP (800 BV) of aerospace support for a later track."}
        - {n: 5, month: 5, track: Pushback, attacker: A, note: "Palace Gardens."}
        - {n: 6, month: 5, track: Assault, attacker: A, note: "Palace Gates: completing it wins the contract."}
      victory: {rule: final, note: "The side completing the Palace Gates wins."}
    contracts:
      - id: "12099834A"
        name: "Massasauga Rattler"
        employer: "Duchess Cybil Bandyopadhyay"
        side: "Rattler"
        type: "Raid"
        months: 6
        terms:
          base_pay: 7
          support: 8
          transport: 8
          salvage: 5
          command: 8
      - id: "12099834B"
        name: "Home Guard"
        employer: "Graf Archibald Perez"
        side: "Guard"
        type: "Raid"
        months: 6
        terms:
          base_pay: 8
          support: 10
          transport: 7
          salvage: 7
          command: 3
  - id: mkuranga
    name: "Mkuranga"
    region: Hinterlands
    pages: "109-112"
    system: "Mkuranga"
    terrain: "Wooded"
    tracks: "4-12"
    brief:
      roll:
        months: [1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12]
        per_month: 1
        rows:
          - {track: Strike, attacker: choice, note: "Each player rolls 2D6: the higher chooses to attack or defend. The last track's victor may move the die 1 up or down."}
          - {track: Objective Raid, attacker: choice, note: "Each player rolls 2D6: the higher chooses to attack or defend. The last track's victor may move the die 1 up or down."}
          - {track: Objective Raid, attacker: choice, note: "Each player rolls 2D6: the higher chooses to attack or defend. The last track's victor may move the die 1 up or down."}
          - {track: Assault, attacker: choice, note: "Each player rolls 2D6: the higher chooses to attack or defend. The last track's victor may move the die 1 up or down."}
          - {track: Assault, attacker: choice, note: "Each player rolls 2D6: the higher chooses to attack or defend. The last track's victor may move the die 1 up or down."}
          - {track: Defend, attacker: choice, note: "Each player rolls 2D6: the higher chooses to attack or defend. The last track's victor may move the die 1 up or down."}
      victory: {rule: wins, wins: 4, ends: true, note: "The first side to complete four tracks wins; no more tracks, the pay runs on."}
    contracts:
      - id: "5681123A"
        name: "Mbeki Alliance Invasion"
        employer: "Watch Commander Nkrumah Mbeki"
        side: "Mbeki"
        type: "Invasion"
        months: 12
        terms:
          base_pay: 1
          support: 12
          transport: 5
          salvage: 11
          command: 11
      - id: "5681123B"
        name: "Jengo Collective Invasion"
        employer: "Analyst Commander Tafari Jengo"
        side: "Jengo"
        type: "Invasion"
        months: 12
        terms:
          base_pay: 10
          support: 4
          transport: 6
          salvage: 5
          command: 3
  - id: mogyorod
    name: "Mogyorod"
    region: Hinterlands
    pages: "114-116"
    system: "Mogyorod"
    terrain: "Alien"
    tracks: "3"
    complications: {liaison: 0, house: 0, integrated: 0}
    brief:
      tracks:
        - {n: 1, month: 2, track: Breakthrough, attacker: B, note: "Crystalline Canyon. All three tracks fall in one month, in any order. Night fight."}
        - {n: 2, month: 2, track: Pursuit, attacker: A, note: "Four mapsheets end to end. Night fight."}
        - {n: 3, month: 2, track: Meeting Engagement, attacker: A, note: "Fungal Crevasse; the Hell's Horses are veterans. Night fight."}
      victory: {rule: wins, wins: 2, bonus: 'won("A") == 3 ? 300 : 0', note: "Completing two tracks wins; all three pays a 300 SP bonus."}
    contracts:
      - id: "35559812"
        name: "Mogyorod Escort"
        brief_side: A
        employer: "Master Technician Gilgamesh"
        side: "Mercs"
        type: "Retainer"
        months: 3
        terms:
          base_pay: 5
          support: 15
          transport: 9
          salvage: 3
          command: 8
  - id: summit
    name: "Summit"
    region: Hinterlands
    pages: "116-119"
    system: "Summit"
    terrain: "Mountains"
    tracks: "2"
    brief:
      tracks:
        - {n: 1, month: 2, track: Objective Raid, attacker: A, note: "Once, the Gold Thieves may make the Summit Guards lose Initiative."}
        - {n: 2, month: 2, track: Pursuit, attacker: A}
      victory: {rule: any, note: "Each side completing a track may claim victory; both can."}
    contracts:
      - id: "404495321A"
        name: "Gold Heist"
        employer: "Golden Snapdragon Free Guild"
        side: "Gold Thieves"
        type: "Raid"
        months: 3
        terms:
          base_pay: 4
          support: 9
          transport: 8
          salvage: 10
          command: 8
      - id: "404495321B"
        name: "Summit Defense"
        employer: "Lyran Commonwealth"
        side: "Summit Guards"
        type: "Garrison"
        months: 3
        terms:
          base_pay: 7
          support: 8
          transport: 5
          salvage: 12
          command: 7
  - id: toland
    name: "Toland"
    region: Hinterlands
    pages: "120-122"
    system: "Toland"
    terrain: "Mountains"
    tracks: "3"
    brief:
      roll:
        months: [1, 2, 3]
        per_month: 1
        first: {track: Objective Raid, attacker: A, note: "Box Canyon: the low ground is tunnels. The Defender rolls the site raided; sites 2 and 6 are empty."}
        mods:
          - {when: 'track[played] == "Objective Raid" || (track[played] == "Pursuit" && winner[played] == "B")', add: 1}
          - {when: 'track[played] == "Breakthrough" && winner[played] == "A"', add: -1}
        rows:
          - {track: Objective Raid, attacker: A, note: "Box Canyon: the low ground is tunnels. The Defender rolls the site raided; sites 2 and 6 are empty."}
          - {track: Objective Raid, attacker: A, note: "Box Canyon: the low ground is tunnels. The Defender rolls the site raided; sites 2 and 6 are empty."}
          - {track: Objective Raid, attacker: A, note: "Box Canyon: the low ground is tunnels. The Defender rolls the site raided; sites 2 and 6 are empty."}
          - {track: Objective Raid, attacker: A, note: "Box Canyon: the low ground is tunnels. The Defender rolls the site raided; sites 2 and 6 are empty."}
          - {track: Pursuit, attacker: B}
          - {track: Pursuit, attacker: B}
          - {track: Breakthrough, attacker: A}
          - {track: Breakthrough, attacker: A}
      counters:
        - {id: components, name: "Components looted (not from empty sites)"}
      victory:
        rule: expr
        sides:
          A: 'components >= 8'
          B: 'played >= 3 && components < 8'
        bonus: 'max(components - 8, 0) * 100'
        note: "The mercenaries win by looting 8 components, with 100 SP for each beyond; fewer, and the Hell's Horses win."
    contracts:
      - id: "112233321"
        name: "Toland Raid"
        brief_side: A
        employer: "New Oberon Confederation"
        side: "Mercenaries"
        type: "Raid"
        months: 3
        terms:
          base_pay: 1
          support: 4
          transport: 7
          salvage: 11
          command: 11
  - id: wotan
    name: "Wotan"
    region: Hinterlands
    pages: "124-127"
    system: "Wotan"
    terrain: "Savannah"
    tracks: "4"
    brief:
      roll:
        months: [1, 2, 3, 4, 5, 6]
        per_month: 1
        max: 4
        mods:
          - {when: 'played > 0 && winner[played] == "B"', add: -1}
          - {when: 'played > 0 && winner[played] == "A"', add: 1}
        rows:
          - {track: Objective Raid, attacker: B}
          - {track: Objective Raid, attacker: B}
          - {track: Breakthrough, attacker: B}
          - {track: Breakthrough, attacker: B}
          - {track: Pursuit, attacker: A}
          - {track: Pursuit, attacker: A}
          - {track: Retreat, attacker: A}
          - {track: Retreat, attacker: A}
      victory: {rule: most, streak: 2, note: "Two tracks completed in a row win at once; otherwise the side with more tracks completed."}
    contracts:
      - id: "900413N"
        name: "Recovery of Military-Industrial Equipment"
        brief_side: A
        employer: "GrummanCRI"
        side: "Vesper Marches"
        type: "Expedition"
        months: 6
        terms:
          base_pay: 9
          support: 8
          transport: 9
          salvage: 3
          command: 8
      - id: "7176473M"
        name: "Raid on Mining Equipment Storage Site"
        brief_side: B
        employer: "New Oberon Confederation"
        side: "Oberon"
        type: "Raid"
        months: 6
        terms:
          base_pay: 4
          support: 8
          transport: 5
          salvage: 13
          command: 11
  - id: act_of_piracy_hinterlands
    name: "Act of Piracy"
    region: Hinterlands
    pages: "128-130"
    system: ""
    terrain: "Random"
    tracks: "1"
    repeat: true
    complications: {liaison: 0, house: 0, integrated: 0, note: "One roll for the track, not one per player."}
    brief:
      special: piracy
      no_goods: true
      systems:
        - {system: "Graus", loot: "Holovids", opfor: "Clan Jade Falcon"}
        - {system: "Graceland", loot: "A pay train", opfor: "Lyran Commonwealth", bonus: 1, note: "The loot is a train on a rail line across the map, entering on turn 2."}
        - {system: "Dell", loot: "A bank vault", opfor: "Clan Hell's Horses", bonus: 1, note: "The vault door (CF 30) must fall before the loot can be hauled off."}
        - {system: "Denizli", loot: "Gemstones", opfor: "Clan Jade Falcon", note: "Small cargo: 7+ on 2D6 to find components each turn; each unit carries twice as many."}
        - {system: "Apollo", loot: "Machinery", opfor: "Clan Hell's Horses"}
        - {system: "Yeguas", loot: "Horses", opfor: "Lyran Commonwealth", note: "Units carrying the loot move slowly or lose it."}
      tracks:
        - {n: 1, month: 2, track: Objective Raid, attacker: A}
      counters:
        - {id: components, name: "Components pirated", from: 1}
      victory: {rule: any, note: "The side completing the track wins."}
    contracts:
      - id: "H0000015A"
        name: "Act of Piracy"
        employer: ""
        side: "Pirates"
        type: "Piracy"
        months: 3
        fixed: [base_pay, command, salvage, support, transport]
        terms:
          base_pay: 0
          support: 1
          transport: 5
          salvage: 13
          command: 11
      - id: "H0000015B"
        name: "Garrison"
        employer: "A local government"
        side: "The Law"
        type: "Garrison"
        months: 3
        terms:
          base_pay: 7
          support: 1
          transport: 9
          salvage: 6
          command: 11
---

# Hot Spots contracts

The ready-made hot spot contracts of Hot Spots: Draconis Reach and Hot Spots: Hinterlands, as data: names, employers, places, lengths and terms only. Play them from the books. Every term is a step on Draconis Reach's 17-step Contract Steps Table (for Hinterlands, the book's Draconis Reach column, not its own step).

Judgement calls:

- 565634A: Transportation is printed 100% at step 5; taken as step 9, where 100% sits. "Cannot drop to 7 or less" is a floor of 8.
- 105112A, 104691A: a 25% Salvage is on no row; kept at the printed step 5 (tied between 20% and 30%).
- 104691A: a 70% Transportation is on no row; step 8 (75%) is nearest.
- 421145B: Salvage 100% printed at step 9; taken as step 13.
- 312332A: Support Straight/100% printed at step 6, taken as 8; Integrated Command printed at 8, taken as 3.
- 105070B, 104691B: Independent printed at step 10; taken as 11.
- 454987B, 103490A, 105837A: House Command printed at 8, 5 and 6; taken as 7.
- 454987A: the whole contract is nonnegotiable, so every term is fixed.
- 112233321: Support printed only as "60%"; taken as Straight/60%, step 4.
- 12099834A: length printed 4-6 months; recorded as 6, the length its brief runs.
- 5681123A/B: intensity printed "up to 12"; recorded as 4-12, since the contract runs until someone wins four tracks.
- Benfled (6) and Krievci (2): intensities kept as printed though their timelines allow a different number.
- Sun Prairie: intensity kept as printed, 0-5.
- 181999A: typed Expedition as printed, though the contract is called Objective Raid.
- Contracts against Clan Hell's Horses (Benfled, Evciler, Mogyorod, Toland) have one contract each, under the number the book prints (Benfled's carries a B, Mogyorod's and Toland's no letter); Wotan's numbers end in N and M as printed.
- Dahar and Xhosa VII are the map's Dahar and Xhosa systems; the book's planet is kept in `planet`, as is Lucerne's continent PZH2.
- Act of Piracy (Draconis Reach) and the Game Worlds are taken again and again (`repeat`); Act of Piracy's system is rolled from its table when it is signed. The Game Worlds are one hot spot a world, its contract the three months of duels.
- Hinterlands' Act of Piracy is printed with no contract number for the pirates and 0000015 for the Law; here H0000015A and H0000015B, apart from Draconis Reach's. It is paid for components only (no Piracy Goods roll), and the book offers it at the Almotacen hall; here, anywhere in the Hinterlands.
- Hinterlands contracts whose ids end in no A or B take a side in their brief with `brief_side` (Toland, Mogyorod: A; Wotan's N: A, M: B). A one-contract hot spot's other side is the OpFor.
- Skipped, not an ordinary contract block: Mallory's World.
