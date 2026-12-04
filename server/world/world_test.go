package world

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/ewanpy00/AnswerProtocol/server/game"
)

// small is a valid three-room world used by most tests.
const small = `
world: {name: Test, start: a, respawn: b}
locations:
  a:
    name: Room A
    description: First room.
    exits: {east: b, north: c}
    items: [herb, herb, ale]
    npcs: [giver]
  b:
    name: Room B
    description: Second room.
    exits: {west: a}
    items: [herb]
    npcs: [talker]
  c:
    name: Room C
    description: Third room.
    exits: {south: a}
    npcs: [rat, rat]
items:
  herb: {name: Healing Herb, description: A herb., obtainable: true}
  ale: {name: Frothy Ale, description: A drink., obtainable: true}
  coin: {name: Silver Coin, description: A coin.}
npcs:
  giver: {name: Old Giver, description: Gives quests., role: quest_giver, dialogue: [Hello.]}
  talker: {name: Chatty Bob, description: Talks., role: dialogue, dialogue: [One., Two.]}
  rat: {name: Giant Rat, description: A rat., role: enemy, dialogue: [Squeak!], stats: {hp: 5, attack: 1}}
quests:
  herbs:
    name: Herbs
    giver: giver
    description: Bring 3 herbs
    objective: {type: fetch, item: herb, count: 3}
    reward: coin
`

// mustParse builds the small world.
func mustParse(t *testing.T) *World {
	t.Helper()
	w, err := Parse([]byte(small))
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func TestRealWorldMeetsTheSubject(t *testing.T) {
	w, err := Load("../../world/world.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if err := w.CheckRequirements(); err != nil {
		t.Fatal(err)
	}
	if _, ok := w.Room(w.SpawnRoom()); !ok {
		t.Fatal("no start room")
	}
	for _, q := range w.Quests() {
		if q.Objective.Type == ObjectiveFetch && q.Objective.Count < 1 {
			t.Errorf("quest %s has count %d", q.ID, q.Objective.Count)
		}
	}
}

func TestSmallWorldFailsTheSubject(t *testing.T) {
	err := mustParse(t).CheckRequirements()
	for _, want := range []string{"3 rooms", "no loop", "item types", "quests"} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("missing %q in %v", want, err)
		}
	}
}

func TestRoomView(t *testing.T) {
	w := mustParse(t)
	v, ok := w.Room("loc.a")
	if !ok {
		t.Fatal("loc.a missing")
	}
	if v.Name != "Room A" || v.Exits["east"] != "loc.b" || v.Exits["north"] != "loc.c" {
		t.Errorf("room = %+v", v)
	}
	// Rooms are built in key order, so the second herb in a is item.herb.2
	// and the one in b is item.herb.3.
	if got := strings.Join(v.Items, ","); got != "item.ale,item.herb,item.herb.2" {
		t.Errorf("items = %s", got)
	}
	if got := strings.Join(v.NPCs, ","); got != "npc.giver" {
		t.Errorf("npcs = %s", got)
	}
	c, _ := w.Room("loc.c")
	if got := strings.Join(c.NPCs, ","); got != "npc.rat,npc.rat.2" {
		t.Errorf("npcs in c = %s", got)
	}
	if _, ok := w.Room("loc.nowhere"); ok {
		t.Error("unknown room found")
	}
}

func TestTakeByAnyReference(t *testing.T) {
	for _, ref := range []string{"item.ale", "ITEM.ALE", "ale", "Frothy Ale", "  frothy   ALE "} {
		w := mustParse(t)
		if id, err := w.Take("p", "loc.a", ref); err != nil || id != "item.ale" {
			t.Errorf("Take(%q) = %q, %v", ref, id, err)
		}
	}
	w := mustParse(t)
	for _, ref := range []string{"", "Frothy", "item.", "ale ale", "Healing Herb Extra"} {
		if _, err := w.Take("p", "loc.a", ref); !errors.Is(err, game.ErrItemNotFound) {
			t.Errorf("Take(%q) = %v", ref, err)
		}
	}
}

func TestTakeSeveralInstances(t *testing.T) {
	w := mustParse(t)
	// By type the lowest number goes first; an exact instance ID wins.
	if id, _ := w.Take("p", "loc.a", "item.herb.2"); id != "item.herb.2" {
		t.Errorf("exact ID took %q", id)
	}
	if id, _ := w.Take("p", "loc.a", "healing herb"); id != "item.herb" {
		t.Errorf("by name took %q", id)
	}
	if _, err := w.Take("p", "loc.a", "herb"); !errors.Is(err, game.ErrItemNotFound) {
		t.Errorf("third herb from a: %v", err)
	}
	if id, _ := w.Take("p", "loc.b", "herb"); id != "item.herb.3" {
		t.Errorf("herb in b is %q", id)
	}
	if got := w.Inventory("p"); !slices.Equal(got, []string{"item.herb", "item.herb.2", "item.herb.3"}) {
		t.Errorf("inventory = %v", got)
	}
	if w.Count("p", "herb") != 3 || w.Count("p", "ale") != 0 {
		t.Error("wrong counts")
	}
}

func TestOnlyOnePlayerGetsAnItem(t *testing.T) {
	w := mustParse(t)
	var wg sync.WaitGroup
	var mu sync.Mutex
	winners := 0
	for i := range 50 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := w.Take(fmt.Sprintf("p%d", i), "loc.a", "ale"); err == nil {
				mu.Lock()
				winners++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if winners != 1 {
		t.Fatalf("%d players took the same item", winners)
	}
}

func TestItemLifecycle(t *testing.T) {
	w := mustParse(t)
	if _, err := w.Take("a", "loc.b", "ale"); !errors.Is(err, game.ErrItemNotFound) {
		t.Errorf("took from the wrong room: %v", err)
	}
	if _, err := w.Take("a", "loc.a", "ale"); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Drop("b", "loc.a", "ale"); !errors.Is(err, game.ErrNotInInventory) {
		t.Errorf("another player dropped it: %v", err)
	}
	if id, err := w.Drop("a", "loc.c", "Frothy Ale"); err != nil || id != "item.ale" {
		t.Fatalf("Drop = %q, %v", id, err)
	}
	if id, err := w.Take("b", "loc.c", "ale"); err != nil || id != "item.ale" {
		t.Fatalf("dropped item not available: %q, %v", id, err)
	}
	if got := w.RemovePlayer("b", "loc.b"); !slices.Equal(got, []string{"item.ale"}) {
		t.Errorf("released %v", got)
	}
	if got := w.Inventory("b"); len(got) != 0 {
		t.Errorf("inventory after disconnect = %v", got)
	}
	v, _ := w.Room("loc.b")
	if !slices.Contains(v.Items, "item.ale") {
		t.Errorf("released item not in the room: %v", v.Items)
	}
}

func TestTalkCyclesThroughLines(t *testing.T) {
	w := mustParse(t)
	var got []string
	for range 3 {
		line, err := w.Talk("loc.b", "chatty bob")
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, line)
	}
	if strings.Join(got, "|") != "One.|Two.|One." {
		t.Errorf("lines = %v", got)
	}
	if _, err := w.Talk("loc.a", "bob"); !errors.Is(err, game.ErrNPCNotFound) {
		t.Errorf("talked to an NPC in another room: %v", err)
	}
}

func TestFindNPC(t *testing.T) {
	w := mustParse(t)
	n, err := w.FindNPC("loc.c", "Giant Rat")
	if err != nil {
		t.Fatal(err)
	}
	if n.ID != "npc.rat" || n.Type != "rat" || n.Role != RoleEnemy || n.HP != 5 || n.Attack != 1 {
		t.Errorf("npc = %+v", n)
	}
	if n, _ := w.FindNPC("loc.c", "npc.rat.2"); n.ID != "npc.rat.2" {
		t.Errorf("exact ID found %q", n.ID)
	}
	if _, err := w.FindNPC("loc.a", "rat"); !errors.Is(err, game.ErrNPCNotFound) {
		t.Errorf("found an NPC in another room: %v", err)
	}
}

func TestGiveAndConsume(t *testing.T) {
	w := mustParse(t)
	id, err := w.Give("p", "coin")
	if err != nil || id != "item.coin" {
		t.Fatalf("Give = %q, %v", id, err)
	}
	if id, _ := w.Give("q", "coin"); id != "item.coin.2" {
		t.Errorf("second coin is %q", id)
	}
	if typ, ok := w.ItemType("item.coin.2"); !ok || typ.Name != "Silver Coin" {
		t.Errorf("type = %+v", typ)
	}
	if _, err := w.Give("p", "dragon"); err == nil {
		t.Error("gave an unknown type")
	}

	_, _ = w.Take("p", "loc.a", "herb")
	_, _ = w.Take("p", "loc.a", "herb")
	if _, err := w.Consume("p", "herb", 3); !errors.Is(err, game.ErrNotInInventory) {
		t.Errorf("consumed more than held: %v", err)
	}
	if w.Count("p", "herb") != 2 {
		t.Error("a failed Consume removed items")
	}
	if got, err := w.Consume("p", "herb", 2); err != nil || len(got) != 2 {
		t.Fatalf("Consume = %v, %v", got, err)
	}
	if got := w.Inventory("p"); !slices.Equal(got, []string{"item.coin"}) {
		t.Errorf("inventory = %v", got)
	}
}

func TestQuests(t *testing.T) {
	w := mustParse(t)
	q, ok := w.Quest("herbs")
	if !ok || q.Giver != "giver" || q.Reward != "coin" || q.Objective != (Objective{Type: ObjectiveFetch, Item: "herb", Count: 3}) {
		t.Errorf("quest = %+v", q)
	}
	if got := w.QuestsFrom("giver"); len(got) != 1 {
		t.Errorf("giver has %d quests", len(got))
	}
	if got := w.QuestsFrom("talker"); len(got) != 0 {
		t.Errorf("talker has %d quests", len(got))
	}
}

func TestCompareIDs(t *testing.T) {
	ids := []string{"item.herb.10", "item.ale", "item.herb.2", "item.herb"}
	slices.SortFunc(ids, compareIDs)
	if got := strings.Join(ids, ","); got != "item.ale,item.herb,item.herb.2,item.herb.10" {
		t.Errorf("order = %s", got)
	}
}
