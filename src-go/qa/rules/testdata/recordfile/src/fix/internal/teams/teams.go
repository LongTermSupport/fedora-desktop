// Package teams stands in for internal/teams: the bus's end of a session whose launcher returned
// removes its record, in a closure inside newLaunch.
package teams

import "fix/internal/registry"

// Verbs are the bus verbs.
type Verbs struct {
	Forget func(session string) error
}

// newLaunch wires the bus's end: named by the table, its closure included.
func newLaunch(store *registry.Store) *Verbs {
	return &Verbs{Forget: func(session string) error { return store.RemoveSession(session) }}
}

// shutdown is a team's close: a closure in it is judged by its function.
func shutdown(store *registry.Store) func(string) error {
	return func(session string) error { return store.RemoveSession(session) } // want `session record removed outside the seams that end a session for good`
}

// Use keeps the functions used.
func Use(store *registry.Store) (*Verbs, func(string) error) {
	return newLaunch(store), shutdown(store)
}
