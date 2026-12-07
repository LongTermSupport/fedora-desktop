// Package sessions stands in for internal/sessions: End and forget remove a record; nothing else
// in it does.
package sessions

import "fix/internal/registry"

// App is ccy-sessions.
type App struct {
	Store *registry.Store
}

// confirmEnd is End: named by the table.
func (a *App) confirmEnd(name string) error {
	return a.Store.RemoveSession(name)
}

// forget is the forget verb: named by the table.
func (a *App) forget(file string) error {
	return a.Store.RemoveFile(file)
}

// confirmClose is a close: it must keep the record.
func (a *App) confirmClose(name string) error {
	return a.Store.RemoveSession(name) // want `session record removed outside the seams that end a session for good`
}

// Use keeps the methods used.
func (a *App) Use() error {
	if err := a.confirmEnd("a"); err != nil {
		return err
	}
	if err := a.forget("a"); err != nil {
		return err
	}
	return a.confirmClose("a")
}
