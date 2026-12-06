package pilot

import (
	"strings"
	"testing"
)

// Each Aces box has its Edge Ability cards: Scouring Sands' pilots learn its twelve, Snowblind's (and a Custom force's) those and Snowblind's twelve.
// Classic pilots never see Snowblind's.
func TestAcesAbilities(t *testing.T) {
	if len(AcesAbilities("scouring_sands")) != 12 || len(AcesAbilities("snowblind")) != 24 || len(AcesAbilities("custom")) != 24 {
		t.Fatalf("lists: %d, %d, %d", len(AcesAbilities("scouring_sands")), len(AcesAbilities("snowblind")), len(AcesAbilities("custom")))
	}
	if ValidAcesAbility("scouring_sands", "BM", "finisher") || !ValidAcesAbility("snowblind", "BM", "finisher") || !ValidAcesAbility("snowblind", "BA", "nimble") || ValidAcesAbility("snowblind", "BM", "nope") {
		t.Error("who may learn Finisher and Nimble")
	}
	if a, ok := AcesAbilityByID("low_profile"); !ok || a.Name != "Low-Profile" {
		t.Errorf("Low-Profile: %+v", a)
	}
	// A card's type limit: Coolant Flush is for BattleMech pilots, Cautious for BattleMech and combat vehicle pilots.
	if ValidAcesAbility("snowblind", "CV", "coolant_flush") || !ValidAcesAbility("snowblind", "BM", "coolant_flush") || !ValidAcesAbility("scouring_sands", "CV", "cautious") || ValidAcesAbility("scouring_sands", "BA", "cautious") {
		t.Error("type limits")
	}
	// Aces cards carry their own rules: Patient rerolls dice in Aces, attacks in Hot Spots (whose Classic text stays).
	aces, _ := AcesAbilityByID("patient")
	classic, _ := AbilityByID("patient")
	if !strings.Contains(aces.Text, "reroll all of your dice") || !strings.Contains(classic.Text, "reroll all of your attacks") {
		t.Errorf("Patient: Aces %q, Classic %q", aces.Text, classic.Text)
	}
	if a, _ := AcesAbilityByID("inspiring"); a.Category != "Defense" || a.Text == "" {
		t.Errorf("Inspiring: %+v", a)
	}
	for _, a := range AcesAbilityCatalog {
		if a.Text == "" || a.Category == "" {
			t.Errorf("%s has no rule or category", a.ID)
		}
	}
	if _, ok := AbilityByID("finisher"); ok {
		t.Error("a Classic pilot can learn Snowblind's Finisher")
	}
	p := AcesPilot{Abilities: []string{"finisher", "nimble"}, SP: AcesSP{EdgeAbilities: 400}}
	if v := p.View(); len(v.Learned) != 2 || v.Learned[0].Name != "Finisher" {
		t.Errorf("a pilot's learned Snowblind ability: %+v", v.Learned)
	}
}
