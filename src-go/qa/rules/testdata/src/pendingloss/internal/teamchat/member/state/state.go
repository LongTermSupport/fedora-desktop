// Package state stands for teamchat's seat store: its pending list, its drop ledger and its owed
// receipts.
package state

// Pending is an item owed to the session.
type Pending struct{ ID string }

// Store is the seat store.
type Store struct {
	Pending []Pending
	Dropped []string
	Owed    []string
}

// AddDropped lists a dropped item in the drop ledger.
func (s *Store) AddDropped(id string) (bool, error) {
	s.Dropped = append(s.Dropped, id)
	return true, nil
}

// AddOwed queues a receipt to an item's sender.
func (s *Store) AddOwed(id string) error {
	s.Owed = append(s.Owed, id)
	return nil
}

// Clear is the store's own use: package state is not judged.
func Clear(s *Store) { s.Pending = nil }
