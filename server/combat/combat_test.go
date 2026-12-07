package combat

import (
	"errors"
	"testing"
	"time"

	"github.com/ewanpy00/AnswerProtocol/server/game"
	"github.com/ewanpy00/AnswerProtocol/server/world"
)

func load(t *testing.T) *world.World {
	t.Helper()
	w, err := world.Load("../../world/world.yaml")
	if err != nil {
		t.Fatal(err)
	}
	return w
}

// lowest makes every roll 0: minimum spread, a critical hit and a successful
// flight. highest does the opposite.
func lowest(int) int    { return 0 }
func highest(n int) int { return n - 1 }

func TestAttackErrors(t *testing.T) {
	s := New(load(t), highest)
	if _, err := s.Attack("a", "loc.den", "dragon"); !errors.Is(err, game.ErrNPCNotFound) {
		t.Errorf("missing npc: %v", err)
	}
	if _, err := s.Attack("a", "loc.gate", "guard"); !errors.Is(err, ErrNotHostile) {
		t.Errorf("friendly npc: %v", err)
	}
	if _, err := s.Defend("a", "loc.den"); !errors.Is(err, ErrNotInCombat) {
		t.Errorf("defend without a fight: %v", err)
	}
}

func TestFightToVictoryAndRespawn(t *testing.T) {
	w := load(t)
	now := time.Now()
	w.SetClock(func() time.Time { return now })
	s := New(w, highest)

	r, err := s.Attack("a", "loc.den", "wolf")
	if err != nil {
		t.Fatal(err)
	}
	// 8 + 4 damage against 30 HP; the wolf answers with 6 + 2.
	if r.Damage != 12 || r.EnemyHP != 18 || r.CounterDamage != 8 || s.HP("a") != 92 {
		t.Fatalf("round = %+v", r)
	}
	if s.Status("a", "loc.den") != StatusCombat {
		t.Error("expected to be in combat")
	}
	for !r.Killed {
		if r, err = s.Attack("a", "loc.den", "wolf"); err != nil {
			t.Fatal(err)
		}
	}
	if s.InCombat("a", "loc.den") {
		t.Error("still in combat after the kill")
	}
	if _, err := s.Attack("a", "loc.den", "wolf"); !errors.Is(err, game.ErrNPCNotFound) {
		t.Errorf("dead wolf still there: %v", err)
	}
	now = now.Add(time.Hour)
	back, err := w.FindNPC("loc.den", "wolf")
	if err != nil || back.HP != back.MaxHP {
		t.Errorf("respawn: %+v %v", back, err)
	}
}

func TestDeathRespawnsWithReducedHP(t *testing.T) {
	s := New(load(t), highest)
	s.fighter("a").hp = 1
	r, err := s.Attack("a", "loc.crypt", "skeleton")
	if err != nil {
		t.Fatal(err)
	}
	if !r.Died || r.PlayerHP != 0 || s.HP("a") != RespawnHP || r.Status() != StatusDefeat {
		t.Fatalf("round = %+v, hp = %d", r, s.HP("a"))
	}
}

func TestDefendHalvesAndFlee(t *testing.T) {
	s := New(load(t), highest)
	if _, err := s.Attack("a", "loc.crypt", "skeleton"); err != nil {
		t.Fatal(err)
	}
	r, err := s.Defend("a", "loc.crypt")
	if err != nil || r.CounterDamage != 5 { // (9 + 2) / 2
		t.Fatalf("defend = %+v %v", r, err)
	}
	escaped, r, err := s.Flee("a", "loc.crypt")
	if err != nil || escaped || r.CounterDamage != 11 {
		t.Fatalf("failed flight = %v %+v %v", escaped, r, err)
	}
	s.roll = lowest
	if escaped, _, err = s.Flee("a", "loc.crypt"); err != nil || !escaped {
		t.Fatalf("flight = %v %v", escaped, err)
	}
	if s.InCombat("a", "loc.crypt") {
		t.Error("still in combat after fleeing")
	}
}
