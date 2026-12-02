package demoworld

import (
	"errors"
	"fmt"
	"sync"
	"testing"

	"github.com/ewanpy00/AnswerProtocol/server/game"
)

func TestOnlyOnePlayerGetsAnItem(t *testing.T) {
	w := New()
	var wg sync.WaitGroup
	var mu sync.Mutex
	winners := 0
	for i := range 50 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			player := fmt.Sprintf("p%d", i)
			if _, err := w.Take(player, "loc.garden", "herbs"); err == nil {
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

func TestLifecycle(t *testing.T) {
	w := New()
	if _, err := w.Take("a", "loc.square", "herbs"); !errors.Is(err, game.ErrItemNotFound) {
		t.Errorf("took an item from the wrong room: %v", err)
	}
	if id, err := w.Take("a", "loc.garden", "  healing   HERBS "); err != nil || id != "item.herbs" {
		t.Fatalf("Take = %q, %v", id, err)
	}
	if got := w.Inventory("a"); len(got) != 1 {
		t.Errorf("inventory = %v", got)
	}
	if _, err := w.Drop("b", "loc.garden", "herbs"); !errors.Is(err, game.ErrNotInInventory) {
		t.Errorf("another player dropped it: %v", err)
	}
	if got := w.RemovePlayer("a", "loc.tavern"); len(got) != 1 {
		t.Errorf("released %v", got)
	}
	v, _ := w.Room("loc.tavern")
	if len(v.Items) != 1 || v.Items[0] != "item.herbs" {
		t.Errorf("tavern items = %v", v.Items)
	}
}

func TestMapHasALoop(t *testing.T) {
	w := New()
	room := w.SpawnRoom()
	for _, dir := range []string{"north", "east", "south", "west"} {
		v, ok := w.Room(room)
		if !ok || v.Exits[dir] == "" {
			t.Fatalf("no %s exit from %s", dir, room)
		}
		room = v.Exits[dir]
	}
	if room != w.SpawnRoom() {
		t.Errorf("walk ended in %s", room)
	}
}
