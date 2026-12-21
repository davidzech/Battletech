---
hot_spots:
  - id: achernar
    name: "Achernar"
    region: Draconis Reach
    pages: "74-77"
    system: "Achernar"
    terrain: "Wooded"
    tracks: "5"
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
  - id: alyina
    name: "Alyina"
    region: Hinterlands
    pages: "74-77"
    system: "Alyina"
    terrain: "Wooded-Jungle"
    tracks: "2"
    complications: {none: true}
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
    contracts:
      - id: "35559812"
        name: "Mogyorod Escort"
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
    contracts:
      - id: "112233321"
        name: "Toland Raid"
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
    contracts:
      - id: "900413N"
        name: "Recovery of Military-Industrial Equipment"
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
- Skipped, not ordinary contract blocks: Game Worlds, Mallory's World, and Act of Piracy in both books.
