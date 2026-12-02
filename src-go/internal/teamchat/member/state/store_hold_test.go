package state

import (
	"errors"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/proto"
)

// heldPing is the sample store's agent ping (its third pending entry), held for why until at.
func heldPing(s *Store, why string, at int64) {
	s.Pending[2].NotBefore, s.Pending[2].HeldWhy = at, why
}

// TestAHeldItemRoundTrips is Plan 00267 C3: an agent item held for rate or budget keeps the
// time it may be delivered and why, and an item not held writes neither key, so a store an
// older link wrote reads.
func TestAHeldItemRoundTrips(t *testing.T) {
	s := sampleStore(t)
	data, err := s.encode()
	check(t, err)
	if strings.Contains(string(data), `"not_before"`) || strings.Contains(string(data), `"held_why"`) {
		t.Fatalf("a store with no held item wrote the keys: %s", data)
	}
	// Task 3.2: an item delivered late on replay keeps the mark until it is delivered.
	s.Pending[0].Late = true
	data, err = s.encode()
	check(t, err)
	got, err := DecodeStore(data)
	check(t, err)
	if !got.Pending[0].Late || got.Pending[2].Late {
		t.Fatalf("late read back %v %v", got.Pending[0].Late, got.Pending[2].Late)
	}
	// Task 3.2: a transient forge answer holds the item for a recheck, as a limit does.
	for _, why := range []string{proto.ReasonRate, proto.ReasonBudget, proto.ReasonUnresolved, proto.ReasonForgeRate} {
		heldPing(&s, why, 99)
		data, err = s.encode()
		check(t, err)
		got, err := DecodeStore(data)
		check(t, err)
		if p := got.Pending[2]; p.NotBefore != 99 || p.HeldWhy != why {
			t.Fatalf("read back %+v", p)
		}
	}
}

func TestAHeldItemsRules(t *testing.T) {
	for name, mutate := range map[string]func(*Store){
		"a time, no reason":    func(s *Store) { heldPing(s, "", 99) },
		"a reason, no time":    func(s *Store) { heldPing(s, proto.ReasonRate, 0) },
		"a reason not a limit": func(s *Store) { heldPing(s, proto.ReasonAbsent, 99) },
		"a forge drop held":    func(s *Store) { heldPing(s, proto.ReasonProvenance, 99) },
		"a bad time":           func(s *Store) { heldPing(s, proto.ReasonRate, -1) },
		"a HUMAN item held":    func(s *Store) { s.Pending[0].NotBefore, s.Pending[0].HeldWhy = 99, proto.ReasonRate },
		"a TIMEOUT held":       func(s *Store) { s.Pending[1].NotBefore, s.Pending[1].HeldWhy = 99, proto.ReasonBudget },
		"a TIMEOUT late":       func(s *Store) { s.Pending[1].Late = true },
	} {
		s := sampleStore(t)
		mutate(&s)
		if _, err := s.encode(); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: encode = %v, want a refusal", name, err)
		}
	}
}
