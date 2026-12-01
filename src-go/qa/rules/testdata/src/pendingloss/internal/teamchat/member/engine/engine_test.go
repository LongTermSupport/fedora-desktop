package engine

import "pendingloss/internal/teamchat/member/state"

// A test empties pending on purpose: not judged.
func emptied(s *state.Store) { s.Pending = nil }
