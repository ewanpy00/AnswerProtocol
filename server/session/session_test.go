package session

import (
	"errors"
	"strings"
	"testing"
)

func TestValidName(t *testing.T) {
	for _, name := range []string{"alice", "Алиса", "bob_2", "x-y", strings.Repeat("a", MaxNameLength)} {
		if !ValidName(name) {
			t.Errorf("ValidName(%q) = false", name)
		}
	}
	for _, name := range []string{"", "a b", "a\"b", "a=b", "́a", strings.Repeat("a", MaxNameLength+1)} {
		if ValidName(name) {
			t.Errorf("ValidName(%q) = true", name)
		}
	}
}

func TestStateMachine(t *testing.T) {
	r := NewRegistry()
	alice, other := New(r), New(r)

	if err := alice.Authenticate("alice"); err != nil {
		t.Fatal(err)
	}
	if err := alice.Authenticate("alice2"); !errors.Is(err, ErrAlreadyAuthenticated) {
		t.Errorf("second CONNECT: %v", err)
	}
	if err := other.Authenticate("ALICE"); !errors.Is(err, ErrNameInUse) {
		t.Errorf("same name in another case: %v", err)
	}

	// Terminating a session that never authenticated must not free a name.
	New(r).Terminate()
	alice.Terminate()
	alice.Terminate()
	if got := r.Count(); got != 0 {
		t.Fatalf("count = %d after terminate", got)
	}
	if err := other.Authenticate("alice"); err != nil {
		t.Errorf("name not freed: %v", err)
	}
	if err := alice.Authenticate("carol"); !errors.Is(err, ErrTerminated) {
		t.Errorf("authenticate after terminate: %v", err)
	}
}
