---
# The monthly markets: what a command may buy where it is (Hot Spots: Draconis Reach pp. 31-33 and each place's Purchase Options; Hot Spots: Hinterlands
# pp. 69-70 and its hot spots). Each month, at a hiring hall between contracts or on a hot spot's contract, a 2D6 roll against `rolls` sets how many 'Mechs
# are for sale (one at the first threshold, two at the second, three at the third), or `count` are; each is rolled on the `table`. A command buys only those,
# each once, at its base BV (MekBay's: the Federated Suns table's Hatchetman HCT-6D is printed at 585 BV, the Sea Fox Mad Cat Mk IV Prime at 2,781).
#
# Tables list MekBay unit IDs by row: `subtables` (1D6 for subtable A, B or C, then 1D6: A's six, B's, C's), `1d6`, `2d6` (rows 2 to 12) or `3d6` (3 to 18);
# or `list`, a list to choose from, all of it for sale, `count` saying how many may be bought (`per_scale`: so many per Contract Scale).
#
# A contract's market may be open only `when` it is `signed` (the month it is signed in) or `ended` (the month it is completed with End contract, not broken,
# the command still on its system) instead of every month.
#
# `when: track` markets are rolled as each track of the contract is completed: one 2D6 for the track, shared by its markets (Xhosa VII's 9+ bug 'Mech and 11+
# employer's 'Mech), plus `mod` (an expression over the hot spot's brief: New Ivaarsen's buildings); their offers stay for sale until the contract ends, or
# with `until: next` until the next track's roll (Chahar). A list after a track opens on its one threshold (`rolls: [9]`) with a count to choose. `price` is
# the share of the BV paid (rounded down), `free` nothing; `if` opens a market only when its condition over the brief holds (Alyina, Evciler).
#
# Left out for now: those that aren't a roll (Alta Vista's Ravens' limited list, Alyina's Sea Fox merchant with no table, Mkuranga's vehicles, Summit, Wotan's
# scrappers, Chahar's garrison's ClanTech refit), Melcher's
# Cattle Rustling replacements (one roll per 'Mech lost, after the contract) and vehicles and battle armor (not yet units of a force). A random contract has no market of its own in the books. The Scrapyard's tables are in Go (internal/hotspots/scrapyard.go).
tables:
  - id: sea_fox
    name: Clan Sea Fox Purchase Options
    source: "Hot Spots: Draconis Reach, p. 176"
    dice: subtables
    units: [BMDasherII, BMLocust_LCT7V, BMSpider_SDR8M, BMJennerIIC, BMPiranha_5, BMHavoc_HVCP6,
      BMCrab_CRB27b, BMShadowHawk_SHD7H, BMGriffinIIC, BMGravedigger_GDR1D, BMCoyotl_Prime, BMLament_LMT2R,
      BMVultureMkIV_Prime, BMCyclops_CP11B, BMJadeHawk_JHK03, BMOstsol_C, BMPhoenixHawkIIC_10, BMMadCatMkIV_Prime]
  - id: draconis_combine
    name: Draconis Combine Purchase Options
    source: "Hot Spots: Draconis Reach, p. 178"
    dice: subtables
    units: [BMVenom_SDR9KA, BMPanther_PNT12A, BMJenner_JR7C3, BMCricket_RWN01, BMChimera_CMA1S, BMAvatar_AV1O,
      BMJennerIIC_5, BMGriffinIIC, BMMauler_MAL1K, BMBlackHawkKU_BHKUO, BMArcher_ARC9M, BMShadowCatIII_Prime,
      BMWarhammer_WHM10K, BMLancelot_LNC2509, BMMarauderII_MAD6C, BMKatanaCrockett_CRK50061, BMAtlas_AS8KE, BMGunslinger_GUN3ERD]
  - id: federated_suns
    name: Federated Suns Purchase Options
    source: "Hot Spots: Draconis Reach, p. 179"
    dice: subtables
    units: [BMJavelin_JVN12N, BMHatchetman_HCT6D, BMOstscout_OTT8J, BMLegionnaire_LGN2D, BMEnforcer_ENF5R, BMWatchman_WTC4DM,
      BMGunsmith_CH11NG, BMOstsol_OTL8E3, BMArgus_AGS4D, BMThanatos_TNS4T, BMVictor_VTR12D, BMCaesar_CES5R,
      BMFalconer_FLC8R, BMMarauder_MAD11D, BMBlackKnight_BLKNT5H, BMAtlasIII_AS7D3, BMSagittaire_SGT14R, BMDevastator_DVS11]
  - id: lucerne
    name: Lucerne Random Allocation Table
    source: "Hot Spots: Draconis Reach, Lucerne"
    dice: 1d6
    units: [BMPanther_PNT13K, BMOstscout_OTT9S, BMShadowHawkIIC, BMHatchetman_HCT6D, BMGrandDragon_DRG12K, BMPenetrator_PTR8D]
  - id: laurels_legion
    name: Laurel's Legion Random Allocation Table
    source: "Hot Spots: Draconis Reach, Tigress"
    dice: 1d6
    units: [BMBlade_BLDXR, BMRook_NH2, BMRook_NH3X, BMKoschei_KSC6L, BMThunderbolt_TDR10SE, BMCataphract_CTF5LL]
  - id: sea_fox_rat
    name: Clan Sea Fox Random Allocation Table
    source: "Hot Spots: Hinterlands, p. 70"
    dice: 3d6
    units: [BMFirestarter_FS9M2, BMSpider_SDR8M, BMEris_ERS2H, BMCrusader_CRD8R, BMWolverine_WVR9R, BMVictor_VTR12D, BMJennerIIC, BMLocust_LCT7V,
      BMPhoenixHawk_PXH9, BMShadowHawk_SHD7H, BMGriffinIIC, BMWarhammer_C3, BMOstsol_C, BMVultureMkIV_Prime, BMPhoenixHawkIIC_10, BMSupernova_5]
  - id: lyran
    name: Lyran Commonwealth Random Allocation Table
    source: "Hot Spots: Hinterlands, p. 70"
    dice: 3d6
    units: [BMClint_CLNT6S, BMStinger_STG7S, BMVulcan_VT7T, BMFirestarter_FS9NMirageII, BMWasp_WSP3S, BMCommando_COM8S, BMPhoenixHawk_PXH7S, BMStarslayer_STY4C,
      BMNightsky_NGS7S, BMChameleon_CLN9V, BMGriffin_GRF6S, BMThunderbolt_TDR11S, BMWarhammer_WHM9S, BMLongbow_LGB14C2, BMStalker_STK8S, BMAtlas_AS7S4]
  - id: esteros
    name: Esteros Faction Random Allocation Table
    source: "Hot Spots: Hinterlands, Esteros"
    dice: 1d6
    units: [BMCommando_COM7S, BMFirestarter_FS9S3, BMChameleon_CLN8V, BMStarslayer_STY3C, BMGriffin_GRF3N, BMCrusader_CRD8R]
  - id: mississauga
    name: Mississauga Spaceport Random Allocation Table
    source: "Hot Spots: Hinterlands, Mississauga"
    dice: 1d6
    units: [BMWolfhound_WLF6S, BMHatchetman_HCT8S, BMBushwacker_BSWX4, BMAxman_AXM3S, BMFlashman_FLS10E, BMZeus_ZEU11S]
  - id: tamar_pact
    name: Tamar Pact Purchase Table
    source: "Hot Spots: Hinterlands, p. 86"
    dice: list
    # The book's BattleMaster C is printed at 2,532 BV: the C 3's (MekBay's C is 3,025).
    units: [BMRiflemanIIC_5, BMRifleman_C2, BMOnager, BMOnager_2, BMHunchbackIIC_5, BMCrossbow_Prime, BMCrossbow_T, BMCrossbow_B, BMCrossbow_J, BMCrossbow_A,
      BMBattleMaster_C3]
  - id: new_oberon
    name: New Oberon Confederation Purchase Table
    source: "Hot Spots: Hinterlands, Toland"
    dice: list
    units: [BMFlea_FLE21, BMBrigand_LDTX4, BMHermitCrab_HMC13, BMPanther_PNT10K, BMMerlin_MLN1A, BMArcher_ARC2R]
  - id: achernar_recovery
    name: Achernar BattleMech Recovery Table
    source: "Hot Spots: Draconis Reach, Achernar"
    dice: 1d6
    units: [BMCrimsonHawk, BMGravedigger_GDR1C, BMNightStalker_NSRK3, BMKoshiStandard, BMHollanderIII_BZKD1, BMGhost_GST50]
  - id: achernar_harvester
    name: Achernar Harvester
    source: "Hot Spots: Draconis Reach, Achernar"
    dice: list
    units: [IMHarvester_HVR199MAAgroMechMOD]
  - id: melcher_black_market
    name: Melcher Black Market Options
    source: "Hot Spots: Draconis Reach, Melcher"
    dice: 2d6
    # The Demeter is printed at 327 BV and the Grommet at 836; MekBay's are 332 and 839.
    units: [IMCattleMaster_CTL3R2HunterIndustrialMech, IMCattleMaster_CTL3R3SecurityMech, IMDemeter_WLD1MAgroMechMOD, IMCrosscut_EDX4MLoggerMechMOD,
      IMBurrower_DTM1MMiningMechMOD, IMGroundPounder_DVM2MMiningMechMOD, IMDigLord_RCL4MMiningMechMOD, IMDigLord_RCL4MBMiningMechMOD, IMGrommet_D90MilitiaMech,
      IMMuckRaker_GMMM2MMiningMechMOD, IMMuckRaker_GMMM2MBMiningMechMOD]
  - id: ryuken_ni
    name: Ryuken-ni Support Table
    source: "Hot Spots: Draconis Reach, New Ivaarsen"
    dice: 1d6
    units: [BMWight_WGT1LAWSC, BMPanther_PNT14R, BMRokurokubi_RK4K, BMPhoenixHawk_PXH7K, BMWolfTrapTora_WFT2B, BMCenturion_CN11O]
  - id: xhosa_bugs
    name: Bug 'Mech Options
    source: "Hot Spots: Draconis Reach, Xhosa VII"
    dice: list
    units: [BMStinger_STG4G, BMStinger_STG5G, BMStinger_STG6G, BMStinger_STG6R, BMWasp_WSP1S, BMWasp_WSP3M, BMWasp_WSP4W, BMWasp_WSP5A]
  - id: apostica
    name: Apostica Random Allocation Table
    source: "Hot Spots: Hinterlands, Apostica"
    dice: 1d6
    units: [BMLocust_LCT3V, BMWolfhound_WLF2, BMPhoenixHawk_PXH1, BMHatchetman_HCT6S, BMPackHunter, BMCrusader_CRD3R]
  - id: chahar
    name: Chahar Random Allocation Table
    source: "Hot Spots: Hinterlands, Chahar"
    dice: 1d6
    units: [BMBaboon, BMGriffinIIC, BMHoplite_HOP5C, BMNightsky_NGS7S, BMRifleman_C3, BMPhoenixHawkIIC]
  - id: alyina_factory
    name: Alyina Factory Options
    source: "Hot Spots: Hinterlands, p. 77"
    dice: list
    units: [BMButcherbird_Prime, BMButcherbird_A, BMButcherbird_B, BMButcherbird_C, BMButcherbird_D, BMHierofalcon_Prime, BMHierofalcon_A, BMHierofalcon_B,
      BMHierofalcon_C, BMHierofalcon_D, BMJadePhoenix_Prime, BMJadePhoenix_A, BMJadePhoenix_B, BMJadePhoenix_C, BMJadePhoenix_D, BMJadePhoenix_E,
      BMNightGyr_Prime, BMNightGyr_A, BMNightGyr_B, BMNightGyr_G, BMNightGyr_T]
  - id: evciler_gift
    name: The Employer's Gift
    source: "Hot Spots: Hinterlands, p. 100"
    dice: list
    units: [BMPhoenixHawk_PXH9]
markets:
  # The hiring halls, between contracts.
  - {at: Tybalt, table: sea_fox, rolls: [2, 7, 10]}
  - {at: Proserpina, table: draconis_combine, rolls: [2, 6, 9]}
  - {at: Matahari, table: lyran, rolls: [2, 6, 9]} # Kandersteg
  - {at: Stonarboi, from: "3152-01", table: sea_fox_rat, rolls: [2, 7, 10]} # Almotacen, from when its hall opens
  # Draconis Reach's hot spots.
  - {hot_spot: dahar, table: federated_suns, rolls: [7, 11]}
  - {hot_spot: le_blanc, table: federated_suns, rolls: [7, 11]}
  - {hot_spot: lucerne, table: lucerne, rolls: [6, 10]}
  - {hot_spot: melcher, table: sea_fox, rolls: [9, 12]} # the Sea Fox merchant
  - {hot_spot: protection, table: sea_fox, rolls: [7, 11]}
  - {hot_spot: sun_prairie, table: federated_suns, rolls: [7, 11]}
  - {contract: "565634A", table: sea_fox, count: 1} # Alta Vista, Escobar's side
  - {contract: "145202A", table: draconis_combine, count: 1} # Pascagoula, the Jewel Thieves
  - {contract: "145202B", table: federated_suns, count: 1} # Pascagoula, the Ranger Raiders
  - {contract: "312332A", table: laurels_legion, count: 1} # Tigress, the Legion Trainers
  - {contract: "312332B", table: sea_fox, count: 1} # Tigress, the Roughriders Recon
  - {contract: "0000015A", table: sea_fox, rolls: [7, 11]} # Act of Piracy, the pirates
  - {hot_spot: game_world_carcassonne, table: federated_suns, rolls: [5, 11]}
  - {hot_spot: game_world_xhosa, table: federated_suns, rolls: [5, 11]}
  - {hot_spot: game_world_tybalt, table: sea_fox, rolls: [2, 7, 10]} # the Tybalt hiring hall's
  # The Hinterlands' hot spots.
  - {hot_spot: esteros, table: esteros, rolls: [6, 10]}
  - {contract: "H0000015A", table: sea_fox_rat, rolls: [7, 11]} # Act of Piracy, the pirates
  - {hot_spot: evciler, table: sea_fox_rat, rolls: [7, 11]}
  - {hot_spot: krievci, table: lyran, count: 1}
  - {hot_spot: mississauga, table: mississauga, rolls: [7, 11]}
  - {hot_spot: mogyorod, table: lyran, rolls: [9, 12]}
  - {hot_spot: benfled, when: ended, table: tamar_pact, count: 1, per_scale: true} # one unit per Scale, after completing it
  - {hot_spot: toland, when: signed, table: new_oberon, count: 1} # one on accepting it
  - {hot_spot: toland, when: ended, table: new_oberon, count: 1} # and one on completing it
  # After each track (when: track): one 2D6 for the track, its markets' offers for sale until the contract ends.
  - {hot_spot: achernar, when: track, table: achernar_recovery, rolls: [7, 10]}
  - {hot_spot: achernar, when: track, table: achernar_harvester, count: 1} # one Harvester at the end of any track
  - {hot_spot: melcher, when: track, table: melcher_black_market, rolls: [9, 12]} # the black market, both sides
  - {contract: "421145A", when: track, table: ryuken_ni, rolls: [9, 12], mod: "buildings_b - buildings_a"} # New Ivaarsen, the Stephensons
  - {contract: "421145B", when: track, table: ryuken_ni, rolls: [9, 12], mod: "buildings_a - buildings_b - 2"} # New Ivaarsen, the ISF
  - {contract: "200818A", when: track, table: xhosa_bugs, rolls: [9], count: 1} # Xhosa VII, a bug 'Mech to choose on 9+
  - {contract: "200818A", when: track, table: federated_suns, rolls: [11]} # and on 11+ one of the employer's
  - {contract: "200818B", when: track, table: xhosa_bugs, rolls: [9], count: 1}
  - {contract: "200818B", when: track, table: draconis_combine, rolls: [11]}
  - {hot_spot: apostica, when: track, table: apostica, rolls: [9, 12]}
  - {contract: "105837A", when: track, table: chahar, rolls: [5, 9], until: next} # Chahar, the garrison: until the next roll
  - {contract: "105837B", when: track, table: chahar, rolls: [5, 9], until: next, price: 0.666667} # the raiders buy at two-thirds, rounded down
  # Rewards taken from a table on completing the contract.
  - {contract: "454987A", when: ended, table: alyina_factory, count: 1, free: true, if: 'won("A") > 0 && played >= 2'} # Alyina: a free factory 'Mech
  - {contract: "454987B", when: ended, table: alyina_factory, count: 1, free: true, if: 'won("B") > 0 && played >= 2'}
  - {contract: "950014A", when: ended, table: evciler_gift, count: 1, free: true, if: 'wonOf("A", "Objective Raid") > 0 && wonOf("A", "Pursuit") + wonOf("A", "Defend") > 0'} # Evciler's gift for a victory
---

The tables are the books' purchase tables, unit for unit; the markets are each place's Purchase Options. Neither holds the books' text.
