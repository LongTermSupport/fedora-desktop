// Package engine stands for teamchat's member engine: each way an item leaves pending.
package engine

import (
	"slices"

	"pendingloss/internal/teamchat/member/state"
)

// dropQuestions is the questions room's demotion drop: the ids go to a log line, the items to
// no one.
func dropQuestions(s *state.Store) []string {
	var ids []string
	s.Pending = slices.DeleteFunc(s.Pending, func(p state.Pending) bool { // want `project_pending_loss_unsettled`
		ids = append(ids, p.ID)
		return true
	})
	return ids
}

// remove says only whether it took the item.
func remove(s *state.Store, id string) bool {
	i := slices.IndexFunc(s.Pending, func(p state.Pending) bool { return p.ID == id })
	if i < 0 {
		return false
	}
	s.Pending = slices.Delete(s.Pending, i, i+1) // want `project_pending_loss_unsettled`
	return true
}

// take hands the items it removes to its caller.
func take(s *state.Store, ids []string) []state.Pending {
	var left []state.Pending
	s.Pending = slices.DeleteFunc(s.Pending, func(p state.Pending) bool {
		if slices.Contains(ids, p.ID) {
			left = append(left, p)
			return true
		}
		return false
	})
	return left
}

// forget is take's caller that drops what it is handed.
func forget(s *state.Store, ids []string) int {
	return len(take(s, ids)) // want `project_pending_loss_unsettled`
}

// bounce lists an item in the drop ledger and owes its sender a bounced receipt.
func bounce(s *state.Store, p state.Pending) error {
	added, err := s.AddDropped(p.ID)
	if err != nil || !added {
		return err
	}
	return s.AddOwed(p.ID)
}

// redact removes items and bounces each one.
func redact(s *state.Store, ids []string) error {
	for _, p := range take(s, ids) {
		if err := bounce(s, p); err != nil {
			return err
		}
	}
	return nil
}

// drop bounces the item, then removes it.
func drop(s *state.Store, id string) error {
	i := slices.IndexFunc(s.Pending, func(p state.Pending) bool { return p.ID == id })
	if i < 0 {
		return nil
	}
	if err := bounce(s, s.Pending[i]); err != nil {
		return err
	}
	s.Pending = slices.Delete(s.Pending, i, i+1)
	return nil
}

// settle keeps what its callback does not take, and hands over what it does.
func settle(s *state.Store, deliver func(state.Pending) bool) []state.Pending {
	var left, kept []state.Pending
	for _, p := range s.Pending {
		if deliver(p) {
			left = append(left, p)
			continue
		}
		kept = append(kept, p)
	}
	s.Pending = kept
	return left
}

// ack settles through a function literal that owes each item delivered.
func ack(s *state.Store) (int, error) {
	var owed error
	left := settle(s, func(p state.Pending) bool {
		if err := s.AddOwed(p.ID); err != nil {
			owed = err
			return false
		}
		return true
	})
	return len(left), owed
}
