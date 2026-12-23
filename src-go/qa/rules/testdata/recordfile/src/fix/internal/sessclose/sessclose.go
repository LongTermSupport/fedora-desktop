// Package sessclose stands in for internal/sessclose: a close keeps the record, and only its
// retire removes it.
package sessclose

import "fix/internal/registry"

// Closer closes sessions.
type Closer struct {
	Store *registry.Store
}

// hardStop is the defect: a close's fallback kill removing the record, as End does.
func (c *Closer) hardStop(name string) error {
	return c.Store.RemoveSession(name) // want `session record removed outside the seams that end a session for good`
}

// retire is the close asked to retire the session: the table names it.
func (c *Closer) retire(name string) error {
	return c.Store.RemoveSession(name)
}

// Use keeps the functions used.
func (c *Closer) Use() error {
	if err := c.hardStop("a"); err != nil {
		return err
	}
	return c.retire("a")
}
