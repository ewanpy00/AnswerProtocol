package combat

// The actions beyond the ATTACK and STATUS of the RFC.

const (
	// fleeChance is the chance out of 10 that FLEE succeeds.
	fleeChance = 7
	// defendDivisor divides the damage of the hit a player defends against.
	defendDivisor = 2
)

// Fled is the outcome of a successful FLEE.
const Fled Outcome = "fled"

// Defend spends the round blocking: the enemy does half damage, and the next
// attack of the player does half as much again. The error is ErrNotInCombat.
func (e *Engine) Defend(player string) (Round, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	p, f, err := e.current(player)
	if err != nil {
		return Round{}, err
	}
	r := Round{NPC: f.npc.ID, EnemyFirst: p.enemyFirst, Outcome: Ongoing}
	p.riposte = true
	e.emit(f, Event{Kind: EventDefend, Player: p.name})
	e.counter(p, f, &r, defendDivisor)
	return e.finish(p, f, r), nil
}

// Flee tries to leave the fight. If it fails, the enemy gets a free hit. The
// error is ErrNotInCombat.
func (e *Engine) Flee(player string) (Round, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	p, f, err := e.current(player)
	if err != nil {
		return Round{}, err
	}
	r := Round{NPC: f.npc.ID, EnemyFirst: p.enemyFirst, Outcome: Ongoing}
	if e.opts.Roll(10) < fleeChance {
		r.Outcome = Fled
		e.emit(f, Event{Kind: EventFlee, Player: p.name})
		e.disengage(p)
	} else {
		e.counter(p, f, &r, 1)
	}
	return e.finish(p, f, r), nil
}

// Rest restores a player to full HP in the safe room. The errors are
// ErrInCombat and ErrNotSafe.
func (e *Engine) Rest(player, room string) (Status, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	p := e.fighter(player)
	switch {
	case p.target != "":
		return Status{}, ErrInCombat
	case room != e.world.SafeRoom():
		return Status{}, ErrNotSafe
	}
	p.hp = MaxHP
	return p.status(), nil
}

// Use consumes a healing item. In a fight it takes the round, so the enemy hits
// after the healing. It returns the item ID and the round; outside combat the
// outcome is empty. The errors are those of World.UseItem.
func (e *Engine) Use(player, ref string) (string, Round, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	p := e.fighter(player)
	id, kind, err := e.world.UseItem(p.name, ref)
	if err != nil {
		return "", Round{}, err
	}
	p.hp = min(MaxHP, p.hp+kind.Heal)
	if p.target == "" {
		return id, Round{PlayerHP: p.hp}, nil
	}
	f := e.foes[p.target]
	r := Round{NPC: f.npc.ID, EnemyFirst: p.enemyFirst, Outcome: Ongoing}
	e.counter(p, f, &r, 1)
	return id, e.finish(p, f, r), nil
}

// current returns the player and the enemy they are fighting.
func (e *Engine) current(player string) (*fighter, *foe, error) {
	p := e.fighter(player)
	if p.target == "" {
		return nil, nil, ErrNotInCombat
	}
	return p, e.foes[p.target], nil
}

// Restore heals a player completely, for NPCs that heal on TALK.
func (e *Engine) Restore(player string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.fighter(player).hp = MaxHP
}
