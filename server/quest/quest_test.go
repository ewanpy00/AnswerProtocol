package quest

import (
	"errors"
	"testing"

	"github.com/ewanpy00/AnswerProtocol/server/world"
)

func load(t *testing.T) *world.World {
	t.Helper()
	w, err := world.Load("../../world/world.yaml")
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func take(t *testing.T, w *world.World, room, ref string) {
	t.Helper()
	if _, err := w.Take("a", room, ref); err != nil {
		t.Fatal(err)
	}
}

func request(t *testing.T, s *System, room, npc, status string) Info {
	t.Helper()
	info, err := s.Request("a", room, npc)
	if err != nil {
		t.Fatal(err)
	}
	if info.Status != status {
		t.Fatalf("status = %q, want %q (%+v)", info.Status, status, info)
	}
	return info
}

func TestFetchQuest(t *testing.T) {
	w := load(t)
	s := New(w)
	request(t, s, "loc.tavern", "innkeeper", StatusAvailable)
	take(t, w, "loc.garden", "herb")
	if u := s.Refresh("a"); len(u) != 1 || u[0].Progress != "1/3" {
		t.Fatalf("updates = %+v", u)
	}
	request(t, s, "loc.tavern", "innkeeper", StatusActive)
	take(t, w, "loc.garden", "herb")
	take(t, w, "loc.clearing", "herb")
	info := request(t, s, "loc.tavern", "innkeeper", StatusCompleted)
	if got := w.Inventory("a"); len(got) != 1 || got[0] != info.RewardItem {
		t.Errorf("inventory = %v, reward %s", got, info.RewardItem)
	}
	if _, err := s.Request("a", "loc.tavern", "innkeeper"); !errors.Is(err, ErrNoQuest) {
		t.Errorf("after completion: %v", err)
	}
	if l := s.List("a"); len(l) != 1 || l[0].Status != StatusCompleted {
		t.Errorf("list = %+v", l)
	}
}

func TestDefeatQuest(t *testing.T) {
	s := New(load(t))
	s.Defeated("a", "wolf") // before accepting: does not count
	request(t, s, "loc.smithy", "smith", StatusAvailable)
	request(t, s, "loc.smithy", "smith", StatusActive)
	s.Defeated("a", "wolf")
	request(t, s, "loc.smithy", "smith", StatusCompleted)
}

func TestDeliverQuestIsHandedToTheRecipient(t *testing.T) {
	w := load(t)
	s := New(w)
	if _, err := s.Request("a", "loc.chapel", "priest"); !errors.Is(err, ErrNoQuest) {
		t.Fatalf("priest gives no quest: %v", err)
	}
	request(t, s, "loc.market", "merchant", StatusAvailable)
	take(t, w, "loc.market", "letter")
	request(t, s, "loc.market", "merchant", StatusActive) // not the recipient
	request(t, s, "loc.chapel", "priest", StatusCompleted)
}
