package hotspots

import "math/rand/v2"

// The Scrapyard (Hot Spots: Draconis Reach p. 32, its table p. 177): every month, anywhere, besides any other market, a command may buy the one wreck the
// scrapyards turn up: 2D6 for its weight class, 2D6 on that class's table, 2D6 for its condition. It costs its salvage price, half its BV (the book gives a
// price only for a Nearly Impossible wreck; the site charges every one the same, the natural reading). A Destroyed or Crippled wreck arrives at once, in that
// state; a Nearly Impossible one arrives the next month, if its 1D6 then is 4 or more, destroyed; on 1 to 3 it is beyond saving and the money is lost.

// ScrapCondition is a scrapyard wreck's condition.
type ScrapCondition string

const (
	ScrapNearlyImpossible ScrapCondition = "nearly" // 2-4
	ScrapDestroyed        ScrapCondition = "destroyed"
	ScrapCrippled         ScrapCondition = "crippled"
)

// ScrapClasses are the weight classes, as the 2D6 picks them: 2-6 Light, 7-8 Medium, 9-10 Heavy, 11-12 Assault.
var ScrapClasses = []string{"Light", "Medium", "Heavy", "Assault"}

// ScrapTables are the Scrapyard Sales tables by class, rows 2 to 12, as MekBay unit IDs (MekBay's BV, which differs from the book's for the Valkyrie
// VLK-QD1, the Archer ARC-5R and the Charger CGR-3Kr; the book's Victor VTR-9K/D is the VTR-9K, the two the same BV).
var ScrapTables = [4][11]string{
	{"BMLocust_LCT3M", "BMWasp_WSP3S", "BMTarantula_ZPH4A", "BMHitman_HM1", "BMOsiris_OSR3D", "BMSpider_SDR7K", "BMValkyrie_VLKQD1", "BMGarm_GRM01A",
		"BMPanther_PNT10K2", "BMWolfhound_WLF2", "BMVenom_SDR9K"},
	{"BMVindicator_VND3L", "BMAssassin_ASN30", "BMHunchback_HBK5N", "BMBushwacker_BSWX1", "BMBlackjack_BJ2", "BMDervish_DV9D", "BMPhoenixHawk_PXH3K",
		"BMShadowHawk_SHD5D", "BMCenturion_CN9Da", "BMStealth_STH1D", "BMHuronWarrior_HURWOR4L"},
	{"BMCatapult_CPLTC5", "BMJagerMech_JM6DDa", "BMArcher_ARC5R", "BMGallowglas_GAL1GLS", "BMRifleman_RFL5D", "BMGrandDragon_DRG5K", "BMMarauder_MAD5D",
		"BMFalconer_FLC8R", "BMWarDog_WRDG02FC", "BMRakshasa_MDG1A", "BMMaelstrom_MTR5K"},
	{"BMCharger_CGR3Kr", "BMGoliath_GOL3M2", "BMAwesome_AWS9M", "BMVictor_VTR9K", "BMBattleMaster_BLR3M", "BMAtlas_AS7K", "BMStalker_STK5M",
		"BMGunslinger_GUN1ERD", "BMLongbow_LGB7V", "BMCyclops_CP11B", "BMCerberus_MRV2"},
}

// ScrapSource is where the Scrapyard's tables are printed.
const ScrapSource = "Hot Spots: Draconis Reach, pp. 32 and 177"

// Scrap is a month's scrapyard wreck: the three rolls and what they give.
type Scrap struct {
	ClassRoll     int            `json:"classRoll"`
	Class         string         `json:"class"`
	UnitRoll      int            `json:"unitRoll"`
	Unit          string         `json:"unit"`
	ConditionRoll int            `json:"conditionRoll"`
	Condition     ScrapCondition `json:"condition"`
}

// RollScrapyard rolls a month's wreck from a seed.
func RollScrapyard(seed uint64) Scrap {
	d := dice6{rand.New(rand.NewPCG(seed, seed^0x3c6ef372fe94f82b))}
	var s Scrap
	s.ClassRoll = d.d6() + d.d6()
	class := 3
	switch {
	case s.ClassRoll <= 6:
		class = 0
	case s.ClassRoll <= 8:
		class = 1
	case s.ClassRoll <= 10:
		class = 2
	}
	s.Class = ScrapClasses[class]
	s.UnitRoll = d.d6() + d.d6()
	s.Unit = ScrapTables[class][s.UnitRoll-2]
	s.ConditionRoll = d.d6() + d.d6()
	switch {
	case s.ConditionRoll <= 4:
		s.Condition = ScrapNearlyImpossible
	case s.ConditionRoll <= 9:
		s.Condition = ScrapDestroyed
	default:
		s.Condition = ScrapCrippled
	}
	return s
}

// ScrapRecovery is a Nearly Impossible wreck's 1D6 the month after it was bought, from a seed: 4 to 6 saves it (destroyed but repairable).
func ScrapRecovery(seed uint64) (roll int, saved bool) {
	d := dice6{rand.New(rand.NewPCG(seed, seed^0x510e527fade682d1))}
	roll = d.d6()
	return roll, roll >= 4
}

// ScrapPrice is a wreck's price: its salvage price, half its BV.
func ScrapPrice(bv int) int { return SalvageValue(bv) }
