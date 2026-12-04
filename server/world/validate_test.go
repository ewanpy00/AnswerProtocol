package world

import (
	"strings"
	"testing"
)

// base is a valid world; each case below breaks one thing in it.
const base = `
world: {name: Test, start: a, respawn: b}
locations:
  a:
    name: Room A
    description: First room.
    exits: {east: b}
    items: [herb]
    npcs: [giver, wolf]
  b:
    name: Room B
    description: Second room.
    exits: {west: a}
    npcs: [talker]
items:
  herb: {name: Healing Herb, description: A herb., obtainable: true}
  coin: {name: Silver Coin, description: A coin.}
npcs:
  giver: {name: Old Giver, description: Gives quests., role: quest_giver, dialogue: [Hello.]}
  talker: {name: Chatty Bob, description: Talks., role: dialogue, dialogue: [Hi.]}
  wolf: {name: Grey Wolf, description: A wolf., role: enemy, dialogue: [Grr.], stats: {hp: 10, attack: 2}}
quests:
  fetch:
    name: Fetch
    giver: giver
    description: Bring a herb
    objective: {type: fetch, item: herb}
    reward: coin
  hunt:
    name: Hunt
    giver: giver
    description: Defeat the wolf
    objective: {type: defeat, npc: wolf}
    reward: coin
  post:
    name: Post
    giver: giver
    description: Take the herb to Bob
    objective: {type: deliver, item: herb, to: talker}
    reward: coin
`

func TestBaseIsValid(t *testing.T) {
	if _, err := Parse([]byte(base)); err != nil {
		t.Fatal(err)
	}
}

func TestValidationErrors(t *testing.T) {
	cases := []struct {
		name, from, to, want string
	}{
		{"unknown field", "obtainable: true}", "obtainable: true, weight: 3}", "field weight not found"},
		{"missing start", "start: a,", "", "world.start: missing"},
		{"unknown start", "start: a,", "start: z,", `world.start: unknown location "z"`},
		{"enemy in safe room", "respawn: b", "respawn: a", `safe room "a" holds the enemy "wolf"`},
		{"exit to nowhere", "exits: {east: b}", "exits: {east: b, north: z}", `exits.north: unknown location "z"`},
		{"bad direction", "exits: {east: b}", "exits: {east: b, northeast: b}", `unknown direction "northeast"`},
		{"exit to itself", "exits: {east: b}", "exits: {east: b, up: a}", "leads back into the same room"},
		{"no exits", "exits: {east: b}", "exits: {}", "a room needs at least one exit"},
		{"missing name", "name: Room A", "name: ''", "locations.a.name: missing"},
		{"bad key", "  b:\n    name: Room B", "  B:\n    name: Room B", "locations.B: key must match"},
		{"unknown item in room", "items: [herb]", "items: [herb, gem]", `unknown item "gem"`},
		{"reward placed in room", "items: [herb]", "items: [herb, coin]", `"coin" is not obtainable`},
		{"unknown npc in room", "npcs: [talker]", "npcs: [talker, ghost]", `unknown npc "ghost"`},
		{"bad role", "role: dialogue", "role: shopkeeper", `"shopkeeper" is not one of`},
		{"enemy without hp", "stats: {hp: 10, attack: 2}", "stats: {attack: 2}", "an enemy needs hp > 0"},
		{"no dialogue", "dialogue: [Hi.]", "dialogue: []", "at least one line is needed"},
		{"same display name", "name: Chatty Bob", "name: '  old   GIVER '", "same display name as npcs.giver"},
		{"giver gives nothing", "giver: giver\n    description: Bring", "giver: talker\n    description: Bring", "has role dialogue, not quest_giver"},
		{"unknown reward", "reward: coin\n  hunt:", "reward: gold\n  hunt:", `reward: unknown item "gold"`},
		{"fetch too many", "objective: {type: fetch, item: herb}", "objective: {type: fetch, item: herb, count: 2}", "only 1 spawn in the world"},
		{"defeat a friend", "objective: {type: defeat, npc: wolf}", "objective: {type: defeat, npc: talker}", `"talker" is not an enemy`},
		{"deliver to nobody", "to: talker}", "to: ghost}", `to: unknown npc "ghost"`},
		{"wrong objective field", "objective: {type: defeat, npc: wolf}", "objective: {type: defeat, npc: wolf, item: herb}", "item: not used by this objective type"},
		{"unknown objective", "type: defeat", "type: escort", `"escort" is not one of fetch, defeat, deliver`},
		{"unused item", "  coin: {name: Silver Coin, description: A coin.}", "  coin: {name: Silver Coin, description: A coin.}\n  gem: {name: Gem, description: Shiny.}", "items.gem: never spawns"},
		{"unreachable room", "    npcs: [talker]\n", "    npcs: [talker]\n  c:\n    name: Room C\n    description: Lost.\n    exits: {north: a}\n", "locations.c: cannot be reached"},
		{"one-way trap", "exits: {west: a}", "exits: {down: c}\n  c:\n    name: Room C\n    description: Trap.\n    exits: {up: b}", "locations.b: there is no way back"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if !strings.Contains(base, c.from) {
				t.Fatalf("base does not contain %q", c.from)
			}
			src := strings.Replace(base, c.from, c.to, 1)
			_, err := Parse([]byte(src))
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("got %v, want an error containing %q", err, c.want)
			}
		})
	}
}

func TestEmptyFile(t *testing.T) {
	if _, err := Parse(nil); err == nil || !strings.Contains(err.Error(), "empty") {
		t.Errorf("got %v", err)
	}
}

func TestAllErrorsAreReported(t *testing.T) {
	src := strings.Replace(base, "start: a,", "start: z,", 1)
	src = strings.Replace(src, "role: dialogue", "role: bard", 1)
	_, err := Parse([]byte(src))
	if err == nil || !strings.Contains(err.Error(), "world.start") || !strings.Contains(err.Error(), "bard") {
		t.Errorf("got %v", err)
	}
}

func TestLoadMissingFile(t *testing.T) {
	if _, err := Load("does-not-exist.yaml"); err == nil {
		t.Error("no error")
	}
}
