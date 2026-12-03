package state

import (
	"strings"
	"testing"
)

// Plan 00267 finding F3: an answer whose recorded receipt was owed is kept by its event, once,
// so a second distinct answer from the same addressee is not taken for it.
func TestAnAnswerRecordedIsKeptByItsEvent(t *testing.T) {
	s := sampleStore(t)
	if s.WasRecorded(eventID(30)) {
		t.Fatal("an answer never recorded is recorded")
	}
	s.AddRecorded(eventID(30), eventID(7))
	s.AddRecorded(eventID(30), eventID(7))
	if !s.WasRecorded(eventID(30)) || s.WasRecorded(eventID(31)) || len(s.Recorded) != 1 {
		t.Fatalf("recorded = %+v, want the one answer once", s.Recorded)
	}
	if _, err := s.encode(); err != nil {
		t.Fatalf("a store with a recorded answer does not encode: %v", err)
	}
}

// The list never refuses a write: past its cap its oldest answer goes, which at worst owes that
// answer's receipt again if it is read again (a duplicate, never a loss).
func TestTheRecordedListDropsItsOldestPastItsCap(t *testing.T) {
	s := sampleStore(t)
	for i := range capRecorded + 1 {
		s.AddRecorded(eventID(100+i), eventID(7))
	}
	if len(s.Recorded) != capRecorded || s.WasRecorded(eventID(100)) || !s.WasRecorded(eventID(100+capRecorded)) {
		t.Fatalf("past its cap the list holds %d, the oldest %v, the newest %v", len(s.Recorded),
			s.WasRecorded(eventID(100)), s.WasRecorded(eventID(100+capRecorded)))
	}
}

// An answer is kept only while its ping is in the outbox: once the ping leaves, nothing owes a
// recorded receipt for it (oweRecorded finds no ping), so its answers go with it.
func TestPruneRecordedKeepsTheAnswersOfPingsInTheOutbox(t *testing.T) {
	s := sampleStore(t)
	s.AddRecorded(eventID(30), eventID(7))
	s.AddRecorded(eventID(31), eventID(40))
	s.PruneRecorded()
	if !s.WasRecorded(eventID(30)) || s.WasRecorded(eventID(31)) {
		t.Fatalf("pruned to %+v, want only the answer to the outbox's ping", s.Recorded)
	}
}

// The list is absent when empty, so a store written before it and one with none read alike; a
// malformed or repeated entry is refused on read.
func TestTheRecordedListIsAbsentWhenEmptyAndCheckedOnRead(t *testing.T) {
	s := sampleStore(t)
	data, err := s.encode()
	check(t, err)
	if strings.Contains(string(data), `"recorded"`) {
		t.Fatalf("an empty recorded list is written: %s", data)
	}
	s.AddRecorded(eventID(30), eventID(7))
	data, err = s.encode()
	check(t, err)
	got, err := DecodeStore(data)
	check(t, err)
	if !got.WasRecorded(eventID(30)) {
		t.Fatalf("the recorded answer did not survive a read: %+v", got.Recorded)
	}
	for name, bad := range map[string][]Recorded{
		"not an event": {{Of: "x", Ping: eventID(7)}},
		"twice":        {{Of: eventID(30), Ping: eventID(7)}, {Of: eventID(30), Ping: eventID(7)}},
	} {
		s.Recorded = bad
		if _, err := s.encode(); err == nil {
			t.Errorf("%s: a malformed recorded list was written", name)
		}
	}
}
