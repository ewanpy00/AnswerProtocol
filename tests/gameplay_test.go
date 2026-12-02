package tests

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/ewanpy00/AnswerProtocol/internal/testserver"
)

// pair logs in alice, then bob in the same room, and drains the join events.
func pair(t *testing.T) (alice, bob *client, s *testserver.Server) {
	t.Helper()
	s = testserver.Start(t, testserver.Config{})
	alice = login(t, s, "alice")
	bob = login(t, s, "bob")
	alice.expect("EVT ROOM PRESENCE ENTER bob")
	alice.expect("EVT STATS players=2")
	return alice, bob, s
}

func TestLook(t *testing.T) {
	alice, _, _ := pair(t)
	alice.write("LOOK\n")
	line := alice.expectPrefix("OK {")
	var got struct {
		Room struct {
			ID    string
			Exits map[string]string
		}
		Players, Items, NPCs []string
	}
	if err := json.Unmarshal([]byte(strings.TrimPrefix(line, "OK ")), &got); err != nil {
		t.Fatal(err)
	}
	if got.Room.ID != "loc.square" || got.Room.Exits["north"] != "loc.tavern" {
		t.Errorf("room = %+v", got.Room)
	}
	if strings.Join(got.Players, ",") != "alice,bob" || strings.Join(got.NPCs, ",") != "npc.guard" || got.Items == nil {
		t.Errorf("players=%v npcs=%v items=%v", got.Players, got.NPCs, got.Items)
	}
}

func TestMoveAndPresence(t *testing.T) {
	alice, bob, _ := pair(t)
	alice.do("MOVE north", "OK room=loc.tavern")
	bob.expect("EVT ROOM PRESENCE LEAVE alice")
	bob.do("MOVE sideways", "ERR 301 NO_EXIT")
	bob.do("move NORTH", "OK room=loc.tavern")
	alice.expect("EVT ROOM PRESENCE ENTER bob")
	alice.do("MOVE", "ERR 400 BAD_SYNTAX")
}

func TestChatScopes(t *testing.T) {
	alice, bob, s := pair(t)
	carol := login(t, s, "carol")
	alice.expect("EVT ROOM PRESENCE ENTER carol")
	alice.expect("EVT STATS players=3")
	bob.expect("EVT ROOM PRESENCE ENTER carol")
	bob.expect("EVT STATS players=3")

	// carol leaves for another room: she hears GLOBAL but not ROOM.
	carol.do("MOVE north", "OK room=loc.tavern")
	alice.expect("EVT ROOM PRESENCE LEAVE carol")
	bob.expect("EVT ROOM PRESENCE LEAVE carol")

	alice.do("CHAT ROOM hello  room", "OK")
	alice.expect("EVT ROOM CHAT alice hello  room")
	bob.expect("EVT ROOM CHAT alice hello  room")
	carol.expectSilence()

	alice.do("chat global hi all", "OK")
	for _, c := range []*client{alice, bob, carol} {
		c.expect("EVT GLOBAL CHAT alice hi all")
	}

	alice.do("CHAT GROUP anyone?", "ERR 401 NOT_IN_GROUP")
	alice.do("CHAT ROOM", "ERR 400 BAD_SYNTAX")
	alice.do("CHAT SHOUT hi", "ERR 400 BAD_SYNTAX")
}

func TestItemsAreUnique(t *testing.T) {
	alice, bob, _ := pair(t)
	alice.do("MOVE north", "OK room=loc.tavern")
	bob.expect("EVT ROOM PRESENCE LEAVE alice")
	alice.do("MOVE east", "OK room=loc.garden")
	alice.do("TAKE healing herbs", "OK taken=item.herbs")
	alice.do("TAKE herbs", "ERR 404 ITEM_NOT_FOUND")
	alice.do("INVENTORY", `OK ["item.herbs"]`)

	// bob follows; the garden is empty for him while alice holds the herbs.
	bob.do("MOVE north", "OK room=loc.tavern")
	bob.do("MOVE east", "OK room=loc.garden")
	alice.expect("EVT ROOM PRESENCE ENTER bob")
	bob.do("TAKE item.herbs", "ERR 404 ITEM_NOT_FOUND")
	bob.do("DROP herbs", "ERR 404 ITEM_NOT_IN_INVENTORY")

	// After a drop the item is available to the other player, and only to one.
	alice.do("DROP ITEM.HERBS", "OK dropped=item.herbs")
	bob.do("TAKE Healing Herbs", "OK taken=item.herbs")
	alice.do("TAKE herbs", "ERR 404 ITEM_NOT_FOUND")
	alice.do("TAKE", "ERR 400 BAD_SYNTAX")
	alice.do("INVENTORY", "OK []")
}

func TestHeldItemsReturnWhenPlayerDisconnects(t *testing.T) {
	alice, bob, s := pair(t)
	alice.do("MOVE east", "OK room=loc.market")
	bob.expect("EVT ROOM PRESENCE LEAVE alice")
	alice.do("TAKE bread", "OK taken=item.bread")
	if err := alice.conn.Close(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "alice gone", func() bool { return s.Hub.Count() == 1 })

	bob.expect("EVT STATS players=1")
	bob.do("MOVE east", "OK room=loc.market")
	bob.do("TAKE bread", "OK taken=item.bread")
}

func TestTalk(t *testing.T) {
	alice, _, _ := pair(t)
	alice.do("TALK guard", "OK Stay safe, traveler.")
	alice.do("TALK Village Guard", "OK Stay safe, traveler.")
	alice.do("TALK dragon", "ERR 404 NPC_NOT_FOUND")
}

func TestWhoAndStats(t *testing.T) {
	alice, bob, s := pair(t)
	alice.do("WHO", "OK players=2")
	if err := bob.conn.Close(); err != nil {
		t.Fatal(err)
	}
	alice.expect("EVT ROOM PRESENCE LEAVE bob")
	alice.expect("EVT STATS players=1")
	alice.do("WHO", "OK players=1")
	_ = s
}

func TestGroupLifecycle(t *testing.T) {
	alice, bob, s := pair(t)
	carol := login(t, s, "carol")
	for _, c := range []*client{alice, bob} {
		c.expect("EVT ROOM PRESENCE ENTER carol")
		c.expect("EVT STATS players=3")
	}

	bob.do("GROUP INVITE alice", "ERR 401 NOT_IN_GROUP")
	alice.do("GROUP CREATE", "OK group=g1")
	alice.do("GROUP CREATE", "ERR 402 ALREADY_IN_GROUP")
	bob.do("GROUP JOIN alice", "ERR 403 NOT_INVITED")
	bob.do("GROUP INVITE alice", "ERR 401 NOT_IN_GROUP")
	alice.do("GROUP INVITE nobody", "ERR 404 PLAYER_NOT_FOUND")
	alice.do("GROUP INVITE alice", "ERR 400 BAD_SYNTAX")

	alice.do("GROUP INVITE bob", "OK")
	bob.expect("EVT GROUP INVITE alice")
	bob.do("GROUP JOIN alice", "OK group=g1")
	bob.expect("EVT GROUP JOIN bob")
	alice.expect("EVT GROUP JOIN bob")

	// Only the leader invites; carol cannot join uninvited.
	bob.do("GROUP INVITE carol", "ERR 403 NOT_GROUP_LEADER")
	carol.do("GROUP JOIN alice", "ERR 403 NOT_INVITED")

	alice.do("CHAT GROUP team talk", "OK")
	alice.expect("EVT GROUP CHAT alice team talk")
	bob.expect("EVT GROUP CHAT alice team talk")
	carol.expectSilence()

	// The leader leaves: bob takes over and can invite.
	alice.do("GROUP LEAVE", "OK")
	bob.expect("EVT GROUP LEAVE alice")
	alice.do("GROUP LEAVE", "ERR 401 NOT_IN_GROUP")
	bob.do("GROUP INVITE carol", "OK")
	carol.expect("EVT GROUP INVITE bob")

	// A disconnect removes the member and, with nobody left, the group.
	if err := bob.conn.Close(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "bob gone", func() bool { return s.Hub.Count() == 2 })
	carol.expect("EVT ROOM PRESENCE LEAVE bob")
	carol.expect("EVT STATS players=2")
	carol.do("GROUP JOIN bob", "ERR 404 PLAYER_NOT_FOUND")
}

func TestPresenceLeaveComesAfterStateRemoval(t *testing.T) {
	alice, bob, s := pair(t)
	if err := bob.conn.Close(); err != nil {
		t.Fatal(err)
	}
	alice.expect("EVT ROOM PRESENCE LEAVE bob")
	// By the time the event is out, bob's state is already gone.
	if n := s.Hub.Count(); n != 1 {
		t.Errorf("count = %d after leave event", n)
	}
	if s.Players.Count() != 1 {
		t.Errorf("name still reserved")
	}
}
