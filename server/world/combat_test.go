package world

import (
	"errors"
	"testing"

	"github.com/ewanpy00/AnswerProtocol/server/game"
)

func loadRealWorld(t *testing.T) *World {
	t.Helper()
	w, err := Load("../../world/world.yaml")
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func TestDefeatedNPCLeavesTheRoom(t *testing.T) {
	w := loadRealWorld(t)
	w.SetNPCDefeated("npc.wolf", true)
	if _, err := w.FindNPC("loc.den", "wolf"); !errors.Is(err, game.ErrNPCNotFound) {
		t.Errorf("FindNPC of a defeated NPC: %v", err)
	}
	if v, _ := w.Room("loc.den"); len(v.NPCs) != 0 {
		t.Errorf("npcs = %v", v.NPCs)
	}
	w.SetNPCDefeated("npc.wolf", false)
	n, err := w.FindNPC("loc.den", "Grey Wolf")
	if err != nil || n.HP != 30 || n.Initiative != 3 {
		t.Errorf("wolf = %+v, %v", n, err)
	}
}

func TestItemEffects(t *testing.T) {
	w := loadRealWorld(t)
	if got := w.AttackBonus("alice"); got != 0 {
		t.Errorf("bonus without items = %d", got)
	}
	for _, kind := range []string{"sword", "sword", "potion", "bread"} {
		if _, err := w.Give("alice", kind); err != nil {
			t.Fatal(err)
		}
	}
	if got := w.AttackBonus("alice"); got != 5 {
		t.Errorf("bonus = %d, two swords must not add up", got)
	}

	if _, _, err := w.UseItem("alice", "sword"); !errors.Is(err, game.ErrNotUsable) {
		t.Errorf("using a sword: %v", err)
	}
	id, kind, err := w.UseItem("alice", "healing potion")
	if err != nil || id != "item.potion" || kind.Heal != 50 {
		t.Errorf("UseItem = %q, %+v, %v", id, kind, err)
	}
	if _, _, err := w.UseItem("alice", "potion"); !errors.Is(err, game.ErrNotInInventory) {
		t.Errorf("a used potion is still there: %v", err)
	}
}
