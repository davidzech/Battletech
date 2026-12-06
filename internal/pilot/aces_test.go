package pilot

import "testing"

// Each Aces box has its Edge Ability cards: Scouring Sands' pilots learn its twelve, Snowblind's (and a Custom force's) those and Snowblind's twelve.
// Classic pilots never see Snowblind's.
func TestAcesAbilities(t *testing.T) {
	if len(AcesAbilities("scouring_sands")) != 12 || len(AcesAbilities("snowblind")) != 24 || len(AcesAbilities("custom")) != 24 {
		t.Fatalf("lists: %d, %d, %d", len(AcesAbilities("scouring_sands")), len(AcesAbilities("snowblind")), len(AcesAbilities("custom")))
	}
	if ValidAcesAbility("scouring_sands", "finisher") || !ValidAcesAbility("snowblind", "finisher") || !ValidAcesAbility("snowblind", "nimble") || ValidAcesAbility("snowblind", "nope") {
		t.Error("who may learn Finisher and Nimble")
	}
	if a, ok := AcesAbilityByID("low_profile"); !ok || a.Name != "Low-Profile" {
		t.Errorf("Low-Profile: %+v", a)
	}
	if _, ok := AbilityByID("finisher"); ok {
		t.Error("a Classic pilot can learn Snowblind's Finisher")
	}
	p := AcesPilot{Abilities: []string{"finisher", "nimble"}, SP: AcesSP{EdgeAbilities: 400}}
	if v := p.View(); len(v.Learned) != 2 || v.Learned[0].Name != "Finisher" {
		t.Errorf("a pilot's learned Snowblind ability: %+v", v.Learned)
	}
}
