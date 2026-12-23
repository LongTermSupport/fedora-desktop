package state

import (
	"cmp"
	"slices"

	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// The sent list (Plan 00267 C5): a row per addressee of each item this member sent in main, an
// event id, a user id of A4's 128 bytes, the longest state and reason, and two times.
const (
	capSent  = 1024
	sizeSent = 320
)

// Sent is one addressee To of item ID this member sent at AtMS (Plan 00267 C5): the latest
// receipt its addressee posted, State "" while none was heard, with its reason and time, and
// whether the session has read it (`teamchat status`, or a delivery's status section). WarnedMS
// is when the sender was warned that no receipt came, 0 until it was; a row is warned once, and a
// later receipt leaves the stamp as it was.
type Sent struct {
	ID     string `json:"id"`
	To     string `json:"to"`
	AtMS   int64  `json:"at_ms"`
	State  string `json:"state"`
	Reason string `json:"reason"`
	// Cause is the receipt's cause for an unresolved reason (proto.ForgeCauses), "" for none.
	Cause    string `json:"cause,omitempty"`
	StateMS  int64  `json:"state_ms"`
	Fetched  bool   `json:"fetched"`
	WarnedMS int64  `json:"warned_ms,omitempty"`
	// Restart marks a restart request (Plan 00013) tracked beside the sends: its row is the seat
	// the request names, and what closes it is the host's restart receipt, of the outcomes
	// proto.RestartOutcomes, not a member's.
	Restart bool `json:"restart,omitempty"`
}

// Heard is a receipt this member read in the reports room: item Of's addressee From reached
// State (with Reason) at AtMS. Restart is a host's receipt for a restart request Of: From is the
// host's sender, State the outcome; the engine has judged the sender (D5) before it is heard.
type Heard struct {
	Of     string
	From   string
	State  string
	Reason string
	// Cause is an unresolved reason's cause (proto.ForgeCauses), "" for none.
	Cause   string
	AtMS    int64
	Restart bool
}

// Terminal is whether a receipt state ends an item for its addressee: delivered, bounced or
// recorded; held is the interim.
func Terminal(state string) bool {
	return state == proto.ReceiptDelivered || state == proto.ReceiptBounced || state == proto.ReceiptRecorded ||
		slices.Contains(proto.RestartOutcomes, state)
}

// restartOwed is a restart receipt's outcome with the reason it takes: a refusal names a check,
// the others none.
func restartOwed(outcome, reason string) bool {
	switch outcome {
	case proto.RestartRefused:
		return proto.RestartReasonForm(reason)
	case proto.RestartDone, proto.RestartAlreadyRunning:
		return reason == ""
	}
	return false
}

// rowOwed is a state with its reason, as a row of the kind it is takes it.
func rowOwed(restart bool, state, reason string) bool {
	if restart {
		return restartOwed(state, reason)
	}
	return owedReason(state, reason)
}

// Open is whether the row still waits on a terminal receipt.
func (r Sent) Open() bool { return !Terminal(r.State) }

// AddSent tracks item id, sent at atMS, once per distinct addressee; an item tracked already is
// left as it is. Past the cap whole items go, oldest first, an item every addressee closed
// before any still open; it is the ids of the open items pushed out.
func (s *Store) AddSent(id string, to []string, atMS int64) []string {
	return s.addSent(id, to, atMS, false)
}

// AddRestart tracks restart request id for the seat to, sent at atMS; as AddSent it is the open
// items pushed out past the cap.
func (s *Store) AddRestart(id, to string, atMS int64) []string {
	return s.addSent(id, []string{to}, atMS, true)
}

func (s *Store) addSent(id string, to []string, atMS int64, restart bool) []string {
	if slices.ContainsFunc(s.Sent, func(r Sent) bool { return r.ID == id }) {
		return nil
	}
	for _, t := range to {
		if !slices.ContainsFunc(s.Sent, func(r Sent) bool { return r.ID == id && r.To == t }) {
			s.Sent = append(s.Sent, Sent{ID: id, To: t, AtMS: atMS, Restart: restart})
		}
	}
	var out []string
	for len(s.Sent) > capSent {
		victim, open := s.oldestSent(id)
		if open {
			out = append(out, victim)
		}
		s.Sent = slices.DeleteFunc(s.Sent, func(r Sent) bool { return r.ID == victim })
	}
	return out
}

// oldestSent is the item AddSent pushes out, never keep: the oldest closed item, else the oldest
// item; and whether it is still open.
func (s *Store) oldestSent(keep string) (string, bool) {
	open := map[string]bool{}
	var order []string
	for _, r := range s.Sent {
		if _, seen := open[r.ID]; !seen {
			order = append(order, r.ID)
		}
		open[r.ID] = open[r.ID] || r.Open()
	}
	order = slices.DeleteFunc(order, func(id string) bool { return id == keep })
	for _, id := range order {
		if !open[id] {
			return id, false
		}
	}
	return order[0], true
}

// SentOf is item id's rows, in the order its addressees were named.
func (s *Store) SentOf(id string) []Sent {
	var out []Sent
	for _, r := range s.Sent {
		if r.ID == id {
			out = append(out, r)
		}
	}
	return out
}

// OpenSent is every row still waiting on a terminal receipt, oldest item first.
func (s *Store) OpenSent() []Sent {
	var out []Sent
	for _, r := range s.Sent {
		if r.Open() {
			out = append(out, r)
		}
	}
	return out
}

// Hear moves the row of h's item and addressee to h, when h is later than the receipt it holds
// (on the same time, a terminal state over held); the row is then not yet fetched. A receipt of
// an item or addressee not tracked, or one malformed, changes nothing. It is whether it did.
func (s *Store) Hear(h Heard) bool {
	if !proto.ValidEventID(h.Of) || !validMS(h.AtMS) || !rowOwed(h.Restart, h.State, h.Reason) ||
		h.Cause != "" && (h.Restart || !proto.CauseFits(h.Reason, h.Cause)) {
		return false
	}
	i := slices.IndexFunc(s.Sent, func(r Sent) bool {
		return r.ID == h.Of && r.Restart == h.Restart && (h.Restart || r.To == h.From)
	})
	if i < 0 {
		return false
	}
	r := &s.Sent[i]
	later := r.State == "" || h.AtMS > r.StateMS || h.AtMS == r.StateMS && Terminal(h.State) && !Terminal(r.State)
	if !later || r.State == h.State && r.Reason == h.Reason && r.Cause == h.Cause {
		return false
	}
	r.State, r.Reason, r.Cause, r.StateMS, r.Fetched = h.State, h.Reason, h.Cause, h.AtMS, false
	return true
}

// MarkWarned stamps atMS on the row of item id and addressee to when it is still open and not yet
// warned; whether it did.
func (s *Store) MarkWarned(id, to string, atMS int64) bool {
	i := slices.IndexFunc(s.Sent, func(r Sent) bool { return r.ID == id && r.To == to })
	if i < 0 || !s.Sent[i].Open() || s.Sent[i].WarnedMS != 0 {
		return false
	}
	s.Sent[i].WarnedMS = atMS
	return true
}

// MarkFetched marks every row of item id that holds a receipt fetched; whether any changed.
func (s *Store) MarkFetched(id string) bool {
	changed := false
	for i := range s.Sent {
		if r := &s.Sent[i]; r.ID == id && r.State != "" && !r.Fetched {
			r.Fetched, changed = true, true
		}
	}
	return changed
}

// SentKey is a row exactly as a delivery carried it (Plan 00267 Task 7.2): its item and
// addressee, and the receipt it held then, so a row moved to a later receipt since is not it.
type SentKey struct {
	ID    string `json:"id"`
	To    string `json:"to"`
	State string `json:"state"`
	AtMS  int64  `json:"at_ms"`
}

// KeyOf is r's key as it is now.
func KeyOf(r Sent) SentKey { return SentKey{ID: r.ID, To: r.To, State: r.State, AtMS: r.StateMS} }

// Unfetched is every row holding a receipt the session has not read, oldest receipt first:
// what rides in its next delivery's STATUS section (Plan 00267 Task 7.2).
func (s *Store) Unfetched() []Sent {
	var out []Sent
	for _, r := range s.Sent {
		if r.State != "" && !r.Fetched {
			out = append(out, r)
		}
	}
	slices.SortStableFunc(out, func(a, b Sent) int { return cmp.Compare(a.StateMS, b.StateMS) })
	return out
}

// MarkRowsFetched marks fetched each row whose key is one of keys, as it is now; whether any
// changed.
func (s *Store) MarkRowsFetched(keys []SentKey) bool {
	changed := false
	for i := range s.Sent {
		if r := &s.Sent[i]; !r.Fetched && r.State != "" && slices.Contains(keys, KeyOf(*r)) {
			r.Fetched, changed = true, true
		}
	}
	return changed
}

// checkRows holds an awaiting entry's rows well formed: each a row's key with a receipt, once.
func checkRows(c *rules, rows []SentKey, server string) {
	for i, k := range rows {
		c.need(proto.ValidEventID(k.ID) && validUser(k.To, server) && slices.Contains(proto.ReceiptStates, k.State) && validMS(k.AtMS) &&
			!slices.ContainsFunc(rows[:i], func(x SentKey) bool { return x.ID == k.ID && x.To == k.To }),
			"an awaiting entry's rows are not distinct rows of the sent list with a receipt")
	}
}

// checkSent holds the sent list well formed: each row's item, addressee and time, no receipt
// (no reason, time or fetch) or a receipt with the reason its state takes, each pair once.
func (s *Store) checkSent(c *rules, server string) {
	for i, r := range s.Sent {
		none := r.State == "" && r.Reason == "" && r.Cause == "" && r.StateMS == 0 && !r.Fetched
		heard := r.State != "" && rowOwed(r.Restart, r.State, r.Reason) && validMS(r.StateMS) &&
			(r.Cause == "" || !r.Restart && proto.CauseFits(r.Reason, r.Cause))
		warned := r.WarnedMS == 0 || validMS(r.WarnedMS) && r.WarnedMS >= r.AtMS
		c.need(proto.ValidEventID(r.ID) && validUser(r.To, server) && validMS(r.AtMS) && (none || heard) && warned, "a sent entry is not well formed")
		c.need(!slices.ContainsFunc(s.Sent[:i], func(x Sent) bool { return x.ID == r.ID && x.To == r.To }), "the sent list holds an addressee of an item twice")
	}
}
