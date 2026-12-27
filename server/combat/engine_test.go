package combat

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/ewanpy00/AnswerProtocol/server/game"
	"github.com/ewanpy00/AnswerProtocol/server/world"
)

// dice makes the engine predictable: each roll is the middle of its range, so
// attacks deal exactly their attack value and never crit. The player wins
// initiative unless playerLoses is set.
type dice struct {
	playerLoses bool
	fleeFails   bool
	initiatives int // rolls so far: the player and the enemy take turns
}

func (d *dice) roll(n int) int {
	switch n {
	case 2*spread + 1:
		return spread
	case 100:
		return 99
	case initiativeDie:
		players := d.initiatives%2 == 0
		d.initiatives++
		if players != d.playerLoses {
			return initiativeDie - 1
		}
		return 0
	case 10:
		if d.fleeFails {
			return 9
		}
	}
	return 0
}

type fixture struct {
	*Engine
	w       *world.World
	dice    *dice
	events  []Event
	pending []func()
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	w, err := world.Load("../../world/world.yaml")
	if err != nil {
		t.Fatal(err)
	}
	f := &fixture{w: w, dice: &dice{}}
	f.Engine = New(w, Options{
		Roll:  f.dice.roll,
		After: func(_ time.Duration, fn func()) { f.pending = append(f.pending, fn) },
	})
	f.Listen(func(ev Event) { f.events = append(f.events, ev) })
	return f
}

func (f *fixture) attack(t *testing.T, player, room, ref string) Round {
	t.Helper()
	r, err := f.Attack(player, room, ref)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func (f *fixture) kinds() []EventKind {
	var out []EventKind
	for _, ev := range f.events {
		out = append(out, ev.Kind)
	}
	return out
}

func TestAttackErrors(t *testing.T) {
	f := newFixture(t)
	if _, err := f.Attack("alice", "loc.den", "dragon"); !errors.Is(err, game.ErrNPCNotFound) {
		t.Errorf("unknown npc: %v", err)
	}
	if _, err := f.Attack("alice", "loc.gate", "guard"); !errors.Is(err, ErrNotHostile) {
		t.Errorf("friendly npc: %v", err)
	}
	if f.InCombat("alice") || len(f.events) != 0 {
		t.Error("a refused attack started a fight")
	}
}

func TestFightToVictoryAndRespawn(t *testing.T) {
	f := newFixture(t)
	want := Round{NPC: "npc.wolf", PlayerHP: 94, TargetHP: 20, Damage: 10, Counter: 6, Outcome: Ongoing}
	if got := f.attack(t, "alice", "loc.den", "Grey Wolf"); got != want {
		t.Errorf("round 1 = %+v, want %+v", got, want)
	}
	if s := f.Status("alice"); s != (Status{HP: 94, MaxHP: 100, State: "combat", Target: "npc.wolf"}) {
		t.Errorf("status = %+v", s)
	}
	f.attack(t, "alice", "loc.den", "wolf")
	last := f.attack(t, "alice", "loc.den", "wolf")
	if last.Outcome != Victory || last.TargetHP != 0 || last.Counter != 0 {
		t.Errorf("last round = %+v", last)
	}
	if s := f.Status("alice"); s.State != "wounded" || s.HP != 88 {
		t.Errorf("status = %+v", s)
	}
	if _, err := f.Attack("alice", "loc.den", "wolf"); !errors.Is(err, game.ErrNPCNotFound) {
		t.Errorf("attacking a defeated enemy: %v", err)
	}

	f.pending[0]()
	if got := f.attack(t, "alice", "loc.den", "wolf"); got.TargetHP != 20 {
		t.Errorf("respawned wolf = %+v", got)
	}
	if !slices.Contains(f.kinds(), EventSpawn) {
		t.Errorf("no spawn event: %v", f.kinds())
	}
}

func TestEnemyWithInitiativeStrikesFirst(t *testing.T) {
	f := newFixture(t)
	f.dice.playerLoses = true
	r := f.attack(t, "alice", "loc.den", "wolf")
	if !r.EnemyFirst {
		t.Fatalf("round = %+v", r)
	}
	if got := f.kinds(); !slices.Equal(got, []EventKind{EventCounter, EventAttack}) {
		t.Errorf("events = %v", got)
	}
}

func TestSwordAddsDamage(t *testing.T) {
	f := newFixture(t)
	if _, err := f.w.Give("alice", "sword"); err != nil {
		t.Fatal(err)
	}
	if r := f.attack(t, "alice", "loc.den", "wolf"); r.Damage != BaseAttack+5 {
		t.Errorf("damage = %d", r.Damage)
	}
}

func TestDeathRestoresRespawnHP(t *testing.T) {
	f := newFixture(t)
	f.fighter("alice").hp = 5
	r := f.attack(t, "alice", "loc.crypt", "skeleton")
	if r.Outcome != Defeated || r.PlayerHP != 0 {
		t.Errorf("round = %+v", r)
	}
	if s := f.Status("alice"); s != (Status{HP: RespawnHP, MaxHP: 100, State: "wounded"}) {
		t.Errorf("status = %+v", s)
	}
	// Nobody fights the skeleton any more, so it has recovered.
	if r := f.attack(t, "bob", "loc.crypt", "skeleton"); r.TargetHP != 35 {
		t.Errorf("bob's round = %+v", r)
	}
}

func TestSharedEnemy(t *testing.T) {
	f := newFixture(t)
	f.attack(t, "alice", "loc.crypt", "skeleton")
	if r := f.attack(t, "bob", "loc.crypt", "skeleton"); r.TargetHP != 25 {
		t.Errorf("shared HP = %d", r.TargetHP)
	}
	f.Remove("alice")
	f.attack(t, "bob", "loc.crypt", "skeleton")
	f.attack(t, "carol", "loc.crypt", "skeleton")
	if r := f.attack(t, "carol", "loc.crypt", "skeleton"); r.Outcome != Victory {
		t.Fatalf("round = %+v", r)
	}
	if f.InCombat("bob") || f.InCombat("carol") {
		t.Error("still fighting a defeated enemy")
	}
	last := f.events[len(f.events)-1]
	if !slices.Equal(last.Participants, []string{"bob", "carol"}) || last.NPCType != "skeleton" {
		t.Errorf("victory = %+v", last)
	}
}

func TestOneEnemyAtATime(t *testing.T) {
	f := newFixture(t)
	f.attack(t, "alice", "loc.den", "wolf")
	if _, err := f.Attack("alice", "loc.road", "rat"); !errors.Is(err, ErrInCombat) {
		t.Errorf("second fight: %v", err)
	}
}

func TestDefendHalvesDamageAndStrengthensNextAttack(t *testing.T) {
	f := newFixture(t)
	if _, err := f.Defend("alice"); !errors.Is(err, ErrNotInCombat) {
		t.Errorf("defend outside combat: %v", err)
	}
	f.attack(t, "alice", "loc.crypt", "skeleton")
	r, err := f.Defend("alice")
	if err != nil || r.Counter != 4 || r.Damage != 0 || r.PlayerHP != 87 {
		t.Errorf("defend = %+v, %v", r, err)
	}
	if r := f.attack(t, "alice", "loc.crypt", "skeleton"); r.Damage != 15 {
		t.Errorf("riposte = %+v", r)
	}
	if r := f.attack(t, "alice", "loc.crypt", "skeleton"); r.Damage != 10 {
		t.Errorf("riposte is used up: %+v", r)
	}
}

func TestFlee(t *testing.T) {
	f := newFixture(t)
	f.attack(t, "alice", "loc.den", "wolf")
	f.dice.fleeFails = true
	r, err := f.Flee("alice")
	if err != nil || r.Outcome != Ongoing || r.Counter != 6 || !f.InCombat("alice") {
		t.Errorf("failed flee = %+v, %v", r, err)
	}
	f.dice.fleeFails = false
	r, err = f.Flee("alice")
	if err != nil || r.Outcome != Fled || r.Counter != 0 || f.InCombat("alice") {
		t.Errorf("flee = %+v, %v", r, err)
	}
	if _, err := f.Flee("alice"); !errors.Is(err, ErrNotInCombat) {
		t.Errorf("second flee: %v", err)
	}
}

func TestRest(t *testing.T) {
	f := newFixture(t)
	f.attack(t, "alice", "loc.den", "wolf")
	if _, err := f.Rest("alice", "loc.chapel"); !errors.Is(err, ErrInCombat) {
		t.Errorf("rest in combat: %v", err)
	}
	if _, err := f.Flee("alice"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Rest("alice", "loc.den"); !errors.Is(err, ErrNotSafe) {
		t.Errorf("rest in the den: %v", err)
	}
	if s, err := f.Rest("alice", "loc.chapel"); err != nil || s.HP != MaxHP || s.State != "healthy" {
		t.Errorf("rest = %+v, %v", s, err)
	}
}

func TestUsePotion(t *testing.T) {
	f := newFixture(t)
	if _, _, err := f.Use("alice", "potion"); !errors.Is(err, game.ErrNotInInventory) {
		t.Errorf("use without potion: %v", err)
	}
	for range 2 {
		if _, err := f.w.Give("alice", "potion"); err != nil {
			t.Fatal(err)
		}
	}
	f.fighter("alice").hp = 20
	id, r, err := f.Use("alice", "potion")
	if err != nil || id != "item.potion" || r.PlayerHP != 70 || r.Counter != 0 {
		t.Errorf("use = %q, %+v, %v", id, r, err)
	}
	// In a fight the enemy hits after the healing, which stops at MaxHP.
	f.attack(t, "alice", "loc.den", "wolf")
	_, r, err = f.Use("alice", "potion")
	if err != nil || r.PlayerHP != MaxHP-6 || r.Counter != 6 {
		t.Errorf("use in combat = %+v, %v", r, err)
	}
}
