package combat

import (
	"errors"

	"github.com/ewanpy00/AnswerProtocol/server/world"
)

// Balance numbers, documented in README "Combat System".
const (
	MaxHP          = 100
	RespawnHP      = MaxHP / 2
	baseDamage     = 8
	damageSpread   = 5  // player adds 0..4
	enemySpread    = 3  // enemy adds 0..2
	critPercent    = 10 // chance of double damage
	bracedBonus    = 3  // next attack after DEFEND
	fleePercent    = 60
	percentOutcome = 100
)

// Errors returned by the combat system.
var (
	ErrNotHostile  = errors.New("npc is not hostile")
	ErrNotInCombat = errors.New("not in combat")
)

// Status words of STATUS and ATTACK replies.
const (
	StatusHealthy = "healthy"
	StatusWounded = "wounded"
	StatusCombat  = "combat"
	StatusVictory = "victory"
	StatusDefeat  = "defeat"
)

type fighter struct {
	hp     int
	target string // NPC instance being fought
	braced bool
}

// System holds the combat state of every player. It is not safe for concurrent
// use: the router runs one command at a time.
type System struct {
	world   *world.World
	roll    func(n int) int
	players map[string]*fighter
}

// New returns a system. roll returns a number in [0,n).
func New(w *world.World, roll func(n int) int) *System {
	return &System{world: w, roll: roll, players: map[string]*fighter{}}
}

func (s *System) fighter(player string) *fighter {
	f, ok := s.players[player]
	if !ok {
		f = &fighter{hp: MaxHP}
		s.players[player] = f
	}
	return f
}

// Remove forgets a player who leaves.
func (s *System) Remove(player string) { delete(s.players, player) }

// HP returns the player's health.
func (s *System) HP(player string) int { return s.fighter(player).hp }

// Restore heals the player completely.
func (s *System) Restore(player string) { s.fighter(player).hp = MaxHP }

// Heal adds up to amount HP and returns how much was restored.
func (s *System) Heal(player string, amount int) int {
	f := s.fighter(player)
	gained := min(amount, MaxHP-f.hp)
	f.hp += gained
	return gained
}

// Opponent returns the enemy the player is fighting in room, if it is still
// there.
func (s *System) Opponent(player, room string) (world.NPC, bool) {
	f := s.fighter(player)
	if f.target == "" {
		return world.NPC{}, false
	}
	npc, ok := s.world.NPCAt(room, f.target)
	if !ok {
		f.target = ""
	}
	return npc, ok
}

// InCombat reports whether the player is fighting somebody in room.
func (s *System) InCombat(player, room string) bool {
	_, ok := s.Opponent(player, room)
	return ok
}

// Status returns the word STATUS reports.
func (s *System) Status(player, room string) string {
	switch {
	case s.InCombat(player, room):
		return StatusCombat
	case s.HP(player) < MaxHP:
		return StatusWounded
	}
	return StatusHealthy
}

// Round is the outcome of one turn: the player acts, then the enemy answers.
type Round struct {
	Enemy         world.NPC // as it was before the turn
	Damage        int       // dealt by the player
	Critical      bool
	EnemyHP       int
	CounterDamage int
	PlayerHP      int // after the counter-attack, before a respawn
	Killed        bool
	Died          bool
}

// Status returns the word the ATTACK reply reports.
func (r Round) Status() string {
	switch {
	case r.Killed:
		return StatusVictory
	case r.Died:
		return StatusDefeat
	}
	return StatusCombat
}

// Attack plays one round against the NPC that ref names. The player always
// strikes first.
func (s *System) Attack(player, room, ref string) (Round, error) {
	npc, err := s.world.FindNPC(room, ref)
	if err != nil {
		return Round{}, err
	}
	if npc.Role != world.RoleEnemy {
		return Round{}, ErrNotHostile
	}
	f := s.fighter(player)
	f.target = npc.ID

	damage := baseDamage + s.world.AttackBonus(player) + s.roll(damageSpread)
	critical := s.roll(percentOutcome) < critPercent
	if critical {
		damage *= 2
	}
	if f.braced {
		damage += bracedBonus
		f.braced = false
	}
	r := Round{Enemy: npc, Damage: damage, Critical: critical}
	r.EnemyHP, r.Killed = s.world.Damage(npc.ID, damage)
	if r.Killed {
		f.target = ""
		r.PlayerHP = f.hp
		return r, nil
	}
	s.counter(f, npc, false, &r)
	return r, nil
}

// Defend gives up the attack to halve the enemy's hit and prepare the next one.
func (s *System) Defend(player, room string) (Round, error) {
	npc, ok := s.Opponent(player, room)
	if !ok {
		return Round{}, ErrNotInCombat
	}
	f := s.fighter(player)
	f.braced = true
	r := Round{Enemy: npc, EnemyHP: npc.HP}
	s.counter(f, npc, true, &r)
	return r, nil
}

// Flee tries to leave the fight. On failure the enemy gets a free hit.
func (s *System) Flee(player, room string) (escaped bool, r Round, err error) {
	npc, ok := s.Opponent(player, room)
	if !ok {
		return false, Round{}, ErrNotInCombat
	}
	f := s.fighter(player)
	r = Round{Enemy: npc, EnemyHP: npc.HP, PlayerHP: f.hp}
	if s.roll(percentOutcome) < fleePercent {
		f.target, f.braced = "", false
		return true, r, nil
	}
	s.counter(f, npc, false, &r)
	return false, r, nil
}

// EnemyTurn lets the current opponent hit a player who spent the turn on
// something else, such as using an item.
func (s *System) EnemyTurn(player, room string) (Round, bool) {
	npc, ok := s.Opponent(player, room)
	if !ok {
		return Round{}, false
	}
	r := Round{Enemy: npc, EnemyHP: npc.HP}
	s.counter(s.fighter(player), npc, false, &r)
	return r, true
}

// counter applies the enemy's hit. A player who drops to 0 HP is left with
// RespawnHP and out of combat; the caller moves them to the safe room.
func (s *System) counter(f *fighter, npc world.NPC, defending bool, r *Round) {
	damage := npc.Attack + s.roll(enemySpread)
	if defending {
		damage /= 2
	}
	r.CounterDamage = damage
	f.hp = max(0, f.hp-damage)
	r.PlayerHP = f.hp
	if f.hp == 0 {
		r.Died = true
		f.hp, f.target, f.braced = RespawnHP, "", false
	}
}
