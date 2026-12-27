package combat

import (
	"errors"
	"math/rand/v2"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ewanpy00/AnswerProtocol/server/world"
)

// Rules of combat, see docs/combat.md.
const (
	// MaxHP is the HP of a new player.
	MaxHP = 100
	// RespawnHP is the HP of a player who was defeated.
	RespawnHP = 50

	// BaseAttack is the damage of an unarmed player before the roll.
	BaseAttack = 10
	// spread is the largest amount a roll adds to or takes from the attack.
	spread = 2
	// critChance is the chance in percent of a hit doing double damage.
	critChance = 10
	// initiativeDie and playerInitiative: each side rolls 1..initiativeDie and
	// adds its bonus. The player wins ties.
	initiativeDie    = 20
	playerInitiative = 2

	// DefaultRespawnDelay is how long a defeated enemy stays away.
	DefaultRespawnDelay = time.Minute
)

// Errors of combat actions. The dispatcher maps them to protocol errors.
var (
	ErrNotHostile  = errors.New("npc is not an enemy")
	ErrInCombat    = errors.New("already in combat")
	ErrNotInCombat = errors.New("not in combat")
	ErrNotSafe     = errors.New("not the safe room")
)

// Outcome is the state of a fight after a round.
type Outcome string

// Outcomes of a round. The values are sent as "status" in the response.
const (
	Ongoing  Outcome = "combat"
	Victory  Outcome = "victory"
	Defeated Outcome = "defeated"
)

// World is what combat needs from the game world. *world.World implements it.
type World interface {
	FindNPC(room, ref string) (world.NPC, error)
	SetNPCDefeated(id string, defeated bool)
	AttackBonus(player string) int
	UseItem(player, ref string) (string, world.ItemType, error)
	SafeRoom() string
}

// EventKind says what happened in a fight.
type EventKind string

// Event kinds. The comments list the fields that are set besides Kind and Room.
const (
	EventAttack  EventKind = "ATTACK"  // Player, NPC, Damage, HP of the NPC
	EventCounter EventKind = "COUNTER" // NPC, Player, Damage, HP of the player
	EventVictory EventKind = "VICTORY" // Player, NPC, Participants
	EventDeath   EventKind = "DEATH"   // Player, NPC
	EventSpawn   EventKind = "SPAWN"   // NPC
	EventDefend  EventKind = "DEFEND"  // Player, NPC
	EventFlee    EventKind = "FLEE"    // Player, NPC
)

// Event is something the other players, the log and the quest system learn.
type Event struct {
	Kind   EventKind
	Room   string
	Player string // empty for EventSpawn
	NPC    string // instance ID
	// NPCType is the type key, as used by quest objectives.
	NPCType string
	Damage  int
	HP      int
	// Participants are all players who were fighting a defeated enemy, the one
	// who dealt the last blow included.
	Participants []string
}

// Options tunes an Engine. The zero value is what the server uses.
type Options struct {
	// Roll returns a number in [0,n). Random if nil.
	Roll func(n int) int
	// After runs f once d has passed. time.AfterFunc if nil.
	After func(d time.Duration, f func())
	// RespawnDelay is how long a defeated enemy stays away.
	RespawnDelay time.Duration
}

type fighter struct {
	name string
	hp   int
	// target is the ID of the engaged enemy; empty outside combat.
	target     string
	enemyFirst bool
	// riposte strengthens the next attack, after DEFEND.
	riposte bool
}

type foe struct {
	npc world.NPC
	hp  int
}

// Engine holds the HP of players and engaged enemies. All methods are safe for
// concurrent use.
type Engine struct {
	world World
	opts  Options

	mu       sync.Mutex
	fighters map[string]*fighter // by lower-case player name
	foes     map[string]*foe     // by NPC ID; only enemies somebody fights
	listen   func(Event)
}

// New returns an engine for the world.
func New(w World, opts Options) *Engine {
	if opts.Roll == nil {
		opts.Roll = rand.IntN
	}
	if opts.After == nil {
		opts.After = func(d time.Duration, f func()) { time.AfterFunc(d, f) }
	}
	if opts.RespawnDelay == 0 {
		opts.RespawnDelay = DefaultRespawnDelay
	}
	return &Engine{
		world: w, opts: opts,
		fighters: map[string]*fighter{}, foes: map[string]*foe{},
		listen: func(Event) {},
	}
}

// Listen sets the function that receives every event. It is called with the
// engine locked, so events arrive in the order they happened; it must not block
// or call the engine.
func (e *Engine) Listen(f func(Event)) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.listen = f
}

// Round is the result of one round, as seen by the player who acted.
type Round struct {
	NPC      string
	PlayerHP int
	TargetHP int
	Damage   int // dealt by the player
	Counter  int // received from the enemy
	Critical bool
	// EnemyFirst reports who won initiative.
	EnemyFirst bool
	Outcome    Outcome
}

// Attack fights one round against the NPC in the room that ref names, starting
// the fight if the player is not in one. The errors are game.ErrNPCNotFound,
// ErrNotHostile and ErrInCombat (engaged with another enemy).
func (e *Engine) Attack(player, room, ref string) (Round, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	npc, err := e.world.FindNPC(room, ref)
	if err != nil {
		return Round{}, err
	}
	if npc.Role != world.RoleEnemy {
		return Round{}, ErrNotHostile
	}
	p := e.fighter(player)
	if p.target != "" && p.target != npc.ID {
		return Round{}, ErrInCombat
	}
	f := e.engage(p, npc)

	r := Round{NPC: npc.ID, EnemyFirst: p.enemyFirst, Outcome: Ongoing}
	if p.enemyFirst {
		e.counter(p, f, &r, 1)
	}
	if r.Outcome == Ongoing {
		e.strike(p, f, &r)
	}
	if r.Outcome == Ongoing && !p.enemyFirst {
		e.counter(p, f, &r, 1)
	}
	return e.finish(p, f, r), nil
}

// finish adds the HP to a round. A defeated player is shown with 0 HP, although
// they already have their respawn HP.
func (e *Engine) finish(p *fighter, f *foe, r Round) Round {
	if r.Outcome != Defeated {
		r.PlayerHP = p.hp
	}
	r.TargetHP = f.hp
	return r
}

// fighter returns the state of the player, creating it at full HP.
func (e *Engine) fighter(name string) *fighter {
	k := strings.ToLower(name)
	p, ok := e.fighters[k]
	if !ok {
		p = &fighter{name: name, hp: MaxHP}
		e.fighters[k] = p
	}
	return p
}

// engage starts the fight between p and npc unless it is already running.
func (e *Engine) engage(p *fighter, npc world.NPC) *foe {
	f, ok := e.foes[npc.ID]
	if !ok {
		f = &foe{npc: npc, hp: npc.HP}
		e.foes[npc.ID] = f
	}
	if p.target == "" {
		p.target = npc.ID
		mine := e.opts.Roll(initiativeDie) + 1 + playerInitiative
		theirs := e.opts.Roll(initiativeDie) + 1 + npc.Initiative
		p.enemyFirst = theirs > mine
	}
	return f
}

// damage rolls a hit: attack ± spread, at least 1, doubled on a critical hit.
func (e *Engine) damage(attack int) (damage int, critical bool) {
	damage = max(1, attack-spread+e.opts.Roll(2*spread+1))
	if e.opts.Roll(100) < critChance {
		return 2 * damage, true
	}
	return damage, false
}

// strike is the player's hit.
func (e *Engine) strike(p *fighter, f *foe, r *Round) {
	attack := BaseAttack + e.world.AttackBonus(p.name)
	if p.riposte {
		attack += attack / 2
		p.riposte = false
	}
	r.Damage, r.Critical = e.damage(attack)
	f.hp = max(0, f.hp-r.Damage)
	e.emit(f, Event{Kind: EventAttack, Player: p.name, Damage: r.Damage, HP: f.hp})
	if f.hp == 0 {
		r.Outcome = Victory
		e.defeat(p, f)
	}
}

// counter is the enemy's hit, divided by divisor.
func (e *Engine) counter(p *fighter, f *foe, r *Round, divisor int) {
	damage, _ := e.damage(f.npc.Attack)
	r.Counter = max(1, damage/divisor)
	p.hp = max(0, p.hp-r.Counter)
	e.emit(f, Event{Kind: EventCounter, Player: p.name, Damage: r.Counter, HP: p.hp})
	if p.hp == 0 {
		r.Outcome = Defeated
		e.emit(f, Event{Kind: EventDeath, Player: p.name})
		p.hp = RespawnHP
		e.disengage(p)
	}
}

// defeat ends every fight against the enemy and takes it out of the world until
// it respawns.
func (e *Engine) defeat(killer *fighter, f *foe) {
	var participants []string
	for _, p := range e.fighters {
		if p.target == f.npc.ID {
			participants = append(participants, p.name)
			p.target, p.riposte = "", false
		}
	}
	slices.Sort(participants)
	delete(e.foes, f.npc.ID)
	e.world.SetNPCDefeated(f.npc.ID, true)
	e.emit(f, Event{Kind: EventVictory, Player: killer.name, Participants: participants})

	e.opts.After(e.opts.RespawnDelay, func() {
		e.mu.Lock()
		defer e.mu.Unlock()
		e.world.SetNPCDefeated(f.npc.ID, false)
		e.emit(f, Event{Kind: EventSpawn})
	})
}

// disengage takes p out of its fight. An enemy nobody fights recovers.
func (e *Engine) disengage(p *fighter) {
	id := p.target
	p.target, p.riposte = "", false
	if id == "" {
		return
	}
	for _, other := range e.fighters {
		if other.target == id {
			return
		}
	}
	delete(e.foes, id)
}

func (e *Engine) emit(f *foe, ev Event) {
	ev.Room, ev.NPC, ev.NPCType = f.npc.Room, f.npc.ID, f.npc.Type
	e.listen(ev)
}

// Status is the health of a player.
type Status struct {
	HP    int
	MaxHP int
	// State is "healthy", "wounded" or "combat".
	State string
	// Target is the engaged enemy, empty outside combat.
	Target string
}

// Status returns the health and combat state of the player.
func (e *Engine) Status(player string) Status {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.fighter(player).status()
}

func (p *fighter) status() Status {
	s := Status{HP: p.hp, MaxHP: MaxHP, State: "healthy", Target: p.target}
	switch {
	case p.target != "":
		s.State = string(Ongoing)
	case p.hp < MaxHP:
		s.State = "wounded"
	}
	return s
}

// InCombat reports whether the player is engaged with an enemy.
func (e *Engine) InCombat(player string) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.fighter(player).target != ""
}

// Remove forgets a player who disconnects.
func (e *Engine) Remove(player string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	k := strings.ToLower(player)
	if p, ok := e.fighters[k]; ok {
		e.disengage(p)
		delete(e.fighters, k)
	}
}

// SafeRoom is where defeated players go.
func (e *Engine) SafeRoom() string { return e.world.SafeRoom() }
