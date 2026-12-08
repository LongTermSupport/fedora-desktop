// Package badrecordremoval removes session records where no session is ended for good, in every
// spelling, beside another store's removal, which is clean.
package badrecordremoval

import (
	"fix/internal/otherstore"
	"fix/internal/registry"
)

// confirmEnd has End's name in a package the table does not name.
func confirmEnd(store *registry.Store, name string) error {
	return store.RemoveSession(name) // want `session record removed outside the seams that end a session for good`
}

// stop removes by file.
func stop(store *registry.Store, file string) error {
	return store.RemoveFile(file) // want `session record removed outside the seams that end a session for good`
}

// value hands the removal on as a method value.
func value(store *registry.Store) func(string) error {
	return store.RemoveSession // want `session record removed outside the seams that end a session for good`
}

// expression hands it on as a method expression.
func expression() func(*registry.Store, string) error {
	return (*registry.Store).RemoveFile // want `session record removed outside the seams that end a session for good`
}

// elsewhere is another store's removal.
func elsewhere(s otherstore.Store) error { return s.Remove("a") }

// Use keeps the functions used.
func Use(store *registry.Store) error {
	if err := confirmEnd(store, "a"); err != nil {
		return err
	}
	if err := stop(store, "a"); err != nil {
		return err
	}
	if err := value(store)("a"); err != nil {
		return err
	}
	if err := expression()(store, "a"); err != nil {
		return err
	}
	return elsewhere(otherstore.Store{})
}
