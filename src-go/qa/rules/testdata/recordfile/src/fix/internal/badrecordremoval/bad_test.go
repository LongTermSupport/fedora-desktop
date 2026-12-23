package badrecordremoval

import "fix/internal/registry"

// A test plants and clears records as it likes.
func clear(store *registry.Store) error { return store.RemoveSession("a") }
