package tests

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/ewanpy00/AnswerProtocol/internal/testserver"
	"github.com/ewanpy00/AnswerProtocol/server/dispatch"
	"github.com/ewanpy00/AnswerProtocol/server/world"
)

// gameServer runs the real world with predictable dice: every roll is highest.
func gameServer(t *testing.T) *testserver.Server {
	t.Helper()
	w, err := world.Load("../world/world.yaml")
	if err != nil {
		t.Fatal(err)
	}
	return testserver.Start(t, testserver.Config{
		World:  w,
		Router: dispatch.Options{Roll: func(n int) int { return n - 1 }},
	})
}

// ask sends a command and returns its response, skipping events.
func (c *client) ask(command string) string {
	c.t.Helper()
	c.write(command + "\n")
	for {
		if line := c.line(); !strings.HasPrefix(line, "EVT ") {
			return line
		}
	}
}

// object sends a command and decodes its JSON object.
func (c *client) object(command string) map[string]any {
	c.t.Helper()
	line := c.ask(command)
	var out map[string]any
	if err := json.Unmarshal([]byte(strings.TrimPrefix(line, "OK ")), &out); err != nil {
		c.t.Fatalf("%s: %q: %v", command, line, err)
	}
	return out
}

func (c *client) walk(directions ...string) {
	c.t.Helper()
	for _, d := range directions {
		if got := c.ask("MOVE " + d); !strings.HasPrefix(got, "OK room=") {
			c.t.Fatalf("MOVE %s: %q", d, got)
		}
	}
}

// until reads events until one starts with prefix.
func (c *client) until(prefix string) {
	c.t.Helper()
	for {
		if strings.HasPrefix(c.line(), prefix) {
			return
		}
	}
}

func TestDefeatQuestWithBroadcasts(t *testing.T) {
	s := gameServer(t)
	alice := login(t, s, "alice")
	bob := login(t, s, "bob")

	alice.walk("east", "south") // smithy
	if got := alice.object("QUEST smith"); got["status"] != "available" {
		t.Fatalf("quest = %v", got)
	}
	bob.walk("east", "south", "south", "east") // den
	alice.walk("south", "east")

	got := alice.object("ATTACK Grey Wolf")
	if got["status"] != "combat" || got["target_hp"] != 18.0 || got["attacker_hp"] != 92.0 {
		t.Fatalf("attack = %v", got)
	}
	// The wolf won initiative, so it strikes first.
	bob.until("EVT ROOM COMBAT COUNTER npc.wolf alice 8 92")
	bob.until("EVT ROOM COMBAT ATTACK alice npc.wolf 12 18")
	if got := alice.ask("MOVE west"); got != "ERR 409 IN_COMBAT" {
		t.Fatalf("move in combat: %q", got)
	}
	if st := alice.object("STATUS"); st["status"] != "combat" || st["hp"] != 92.0 {
		t.Fatalf("status = %v", st)
	}
	alice.object("ATTACK wolf")
	if got := alice.object("ATTACK wolf"); got["status"] != "victory" {
		t.Fatalf("last attack = %v", got)
	}
	alice.until("EVT QUEST PROGRESS defeat_wolf 1/1")
	bob.until("EVT ROOM COMBAT VICTORY alice npc.wolf")

	alice.walk("west", "north") // clearing, smithy
	done := alice.object("QUEST smith")
	if done["status"] != "completed" || done["reward_item"] != "item.sword" {
		t.Fatalf("hand-in = %v", done)
	}
	alice.until("EVT QUEST COMPLETE defeat_wolf reward=item.sword")
	if got := alice.ask("QUEST smith"); got != "ERR 406 NO_QUEST_AVAILABLE" {
		t.Fatalf("again: %q", got)
	}
}

// dieToSkeleton attacks once and then only defends, until the skeleton wins. It
// returns the reply of the fatal round.
func (c *client) dieToSkeleton() map[string]any {
	c.t.Helper()
	c.object("ATTACK skeleton")
	for range 50 {
		if r := c.object("DEFEND"); r["status"] == "defeated" {
			return r
		}
	}
	c.t.Fatal("never died")
	return nil
}

func TestDeathMovesToSafeRoom(t *testing.T) {
	s := gameServer(t)
	alice := login(t, s, "alice")
	alice.walk("west", "down") // crypt
	if r := alice.dieToSkeleton(); r["room"] != "loc.chapel" {
		t.Fatalf("respawn = %v", r)
	}
	if st := alice.object("STATUS"); st["hp"] != 50.0 {
		t.Fatalf("status after death = %v", st)
	}
	if look := alice.ask("LOOK"); !strings.Contains(look, `"id":"loc.chapel"`) {
		t.Fatalf("look = %s", look)
	}
	alice.ask("TALK priest")
	if st := alice.object("STATUS"); st["hp"] != 100.0 {
		t.Fatalf("priest did not heal: %v", st)
	}
}

func TestFetchQuestProgressAndErrors(t *testing.T) {
	s := gameServer(t)
	alice := login(t, s, "alice")
	for command, want := range map[string]string{
		"ATTACK nobody": "ERR 404 NPC_NOT_FOUND",
		"DEFEND":        "ERR 409 NOT_IN_COMBAT",
		"FLEE":          "ERR 409 NOT_IN_COMBAT",
		"REST":          "ERR 409 NOT_SAFE_ROOM",
		"USE herb":      "ERR 404 ITEM_NOT_IN_INVENTORY",
		"QUESTS":        "OK []",
	} {
		if got := alice.ask(command); got != want {
			t.Errorf("%s: %q, want %q", command, got, want)
		}
	}
	alice.walk("north") // tavern
	alice.object("QUEST innkeeper")
	alice.walk("east") // garden
	alice.ask("TAKE Healing Herb")
	alice.until("EVT QUEST PROGRESS fetch_herbs 1/3")
	if got := alice.ask("USE herb"); got != "ERR 409 ITEM_NOT_USABLE" {
		t.Errorf("use herb: %q", got)
	}
	alice.ask("DROP herb")
	alice.until("EVT QUEST PROGRESS fetch_herbs 0/3")
	if got := alice.ask("QUESTS"); got != `OK [{"quest_id":"fetch_herbs","status":"active","progress":"0/3"}]` {
		t.Errorf("quests = %s", got)
	}
}

// TestDeathEventOrder checks that the others in the room hear why a player
// left before they see the player leave.
func TestDeathEventOrder(t *testing.T) {
	s := gameServer(t)
	alice := login(t, s, "alice")
	bob := login(t, s, "bob")
	bob.walk("west", "down") // crypt
	alice.walk("west", "down")
	alice.dieToSkeleton()
	bob.until("EVT ROOM COMBAT DEATH alice npc.skeleton")
	bob.expect("EVT ROOM PRESENCE LEAVE alice")
}

// TestFleeEndsTheFight checks that FLEE is announced and frees the player to
// move.
func TestFleeEndsTheFight(t *testing.T) {
	w, err := world.Load("../world/world.yaml")
	if err != nil {
		t.Fatal(err)
	}
	// Every roll is lowest: the escape always succeeds.
	s := testserver.Start(t, testserver.Config{
		World:  w,
		Router: dispatch.Options{Roll: func(int) int { return 0 }},
	})
	alice := login(t, s, "alice")
	bob := login(t, s, "bob")
	bob.walk("east", "south", "south", "east") // den
	alice.walk("east", "south", "south", "east")
	alice.object("ATTACK wolf")
	if r := alice.object("FLEE"); r["status"] != "fled" {
		t.Fatalf("flee = %v", r)
	}
	bob.until("EVT ROOM COMBAT FLEE alice npc.wolf")
	alice.walk("west")
}

// TestVictoryCreditsEveryoneWhoFought checks that a quest holder gets the
// credit when somebody else deals the last blow.
func TestVictoryCreditsEveryoneWhoFought(t *testing.T) {
	s := gameServer(t)
	alice := login(t, s, "alice")
	bob := login(t, s, "bob")
	bob.walk("east", "south") // smithy
	bob.object("QUEST smith")
	bob.walk("south", "east") // den
	alice.walk("east", "south", "south", "east")
	bob.object("ATTACK wolf")
	alice.object("ATTACK wolf")
	if got := alice.object("ATTACK wolf"); got["status"] != "victory" {
		t.Fatalf("last attack = %v", got)
	}
	bob.until("EVT QUEST PROGRESS defeat_wolf 1/1")
}
