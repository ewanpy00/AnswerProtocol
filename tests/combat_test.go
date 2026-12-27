package tests

import (
	"testing"
	"time"

	"github.com/ewanpy00/AnswerProtocol/internal/testserver"
	"github.com/ewanpy00/AnswerProtocol/server/combat"
	"github.com/ewanpy00/AnswerProtocol/server/dispatch"
	"github.com/ewanpy00/AnswerProtocol/server/world"
)

// arena has a weak and a deadly enemy next to the start room.
const arena = `
world: {name: Arena, start: hall, respawn: hall}
locations:
  hall:
    name: Hall
    description: A safe hall.
    exits: {north: pit}
    npcs: [bard]
  pit:
    name: Pit
    description: A dark pit.
    exits: {south: hall}
    npcs: [rat, dragon]
npcs:
  bard: {name: Bard, description: Sings., role: dialogue, dialogue: ["La."]}
  rat:
    name: Rat
    description: Small.
    role: enemy
    dialogue: ["Squeak."]
    stats: {hp: 15, attack: 3}
  dragon:
    name: Dragon
    description: Large.
    role: enemy
    dialogue: ["Roar."]
    stats: {hp: 1000, attack: 200}
`

// fixedRoll makes every hit deal exactly the attack value, without criticals,
// and gives the player the initiative.
func fixedRoll(n int) int {
	switch n {
	case 5:
		return 2
	case 100:
		return 99
	}
	return n - 1
}

// arenaPair logs in alice and bob and moves both into the pit.
func arenaPair(t *testing.T) (alice, bob *client) {
	t.Helper()
	w, err := world.Parse([]byte(arena))
	if err != nil {
		t.Fatal(err)
	}
	engine := combat.New(w, combat.Options{Roll: fixedRoll, After: func(time.Duration, func()) {}})
	s := testserver.Start(t, testserver.Config{World: w, Router: dispatch.Options{Combat: engine}})
	alice = login(t, s, "alice")
	bob = login(t, s, "bob")
	alice.expect("EVT ROOM PRESENCE ENTER bob")
	alice.expect("EVT STATS players=2")
	alice.do("MOVE north", "OK room=loc.pit")
	bob.expect("EVT ROOM PRESENCE LEAVE alice")
	bob.do("MOVE north", "OK room=loc.pit")
	alice.expect("EVT ROOM PRESENCE ENTER bob")
	return alice, bob
}

func TestAttackAndStatus(t *testing.T) {
	alice, bob := arenaPair(t)
	alice.do("STATUS", `OK {"hp":100,"max_hp":100,"status":"healthy"}`)
	alice.do("ATTACK", "ERR 400 BAD_SYNTAX")
	alice.do("ATTACK unicorn", "ERR 404 NPC_NOT_FOUND")

	alice.do("ATTACK rat", `OK {"attacker_hp":97,"target_hp":5,"damage":10,"status":"combat",`+
		`"target":"npc.rat","counter_damage":3,"critical":false,"first":"player"}`)
	bob.expect("EVT ROOM COMBAT ATTACK alice npc.rat 10 5")
	bob.expect("EVT ROOM COMBAT COUNTER npc.rat alice 3 97")

	alice.do("STATUS", `OK {"hp":97,"max_hp":100,"status":"combat","target":"npc.rat"}`)
	alice.do("MOVE south", "ERR 409 IN_COMBAT")
	alice.do("ATTACK dragon", "ERR 409 IN_COMBAT")

	alice.do("ATTACK rat", `OK {"attacker_hp":97,"target_hp":0,"damage":10,"status":"victory",`+
		`"target":"npc.rat","counter_damage":0,"critical":false,"first":"player"}`)
	bob.expect("EVT ROOM COMBAT ATTACK alice npc.rat 10 0")
	bob.expect("EVT ROOM COMBAT VICTORY alice npc.rat")
	bob.do("ATTACK rat", "ERR 404 NPC_NOT_FOUND")
	alice.do("MOVE south", "OK room=loc.hall")
	alice.do("ATTACK bard", "ERR 405 NPC_NOT_HOSTILE")
}

func TestDeathAndRespawn(t *testing.T) {
	alice, bob := arenaPair(t)
	alice.do("ATTACK dragon", `OK {"attacker_hp":0,"target_hp":990,"damage":10,"status":"defeated",`+
		`"target":"npc.dragon","counter_damage":200,"critical":false,"first":"player","room":"loc.hall"}`)
	bob.expect("EVT ROOM COMBAT ATTACK alice npc.dragon 10 990")
	bob.expect("EVT ROOM COMBAT COUNTER npc.dragon alice 200 0")
	bob.expect("EVT ROOM COMBAT DEATH alice npc.dragon")
	bob.expect("EVT ROOM PRESENCE LEAVE alice")

	alice.do("STATUS", `OK {"hp":50,"max_hp":100,"status":"wounded"}`)
	alice.do("TALK bard", "OK La.")
}

func TestExtraCombatCommands(t *testing.T) {
	alice, bob := arenaPair(t)
	alice.do("DEFEND", "ERR 409 NOT_IN_COMBAT")
	alice.do("FLEE", "ERR 409 NOT_IN_COMBAT")
	alice.do("REST", "ERR 409 NOT_SAFE_ROOM")
	alice.do("USE potion", "ERR 404 ITEM_NOT_IN_INVENTORY")
	alice.do("USE", "ERR 400 BAD_SYNTAX")

	alice.do("ATTACK dragon", `OK {"attacker_hp":0,"target_hp":990,"damage":10,"status":"defeated",`+
		`"target":"npc.dragon","counter_damage":200,"critical":false,"first":"player","room":"loc.hall"}`)
	alice.do("REST", `OK {"hp":100,"max_hp":100,"status":"healthy"}`)

	for range 4 {
		bob.expectPrefix("EVT ROOM ")
	}
	bob.do("ATTACK rat", `OK {"attacker_hp":97,"target_hp":5,"damage":10,"status":"combat",`+
		`"target":"npc.rat","counter_damage":3,"critical":false,"first":"player"}`)
	bob.do("REST", "ERR 409 IN_COMBAT")
	bob.do("DEFEND", `OK {"attacker_hp":96,"target_hp":5,"damage":0,"status":"combat",`+
		`"target":"npc.rat","counter_damage":1,"critical":false,"first":"player"}`)
	// The fixed roll of this test makes FLEE fail.
	bob.do("FLEE", `OK {"attacker_hp":93,"target_hp":5,"damage":0,"status":"combat",`+
		`"target":"npc.rat","counter_damage":3,"critical":false,"first":"player"}`)
}
