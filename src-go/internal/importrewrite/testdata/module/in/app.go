// Package app is a fixture: grouped imports, an alias, a blank import, a sub-package of a
// mapped prefix, a path that only shares a prefix's text, and a trailing comment.
package app

import (
	"fmt"
	"strings"

	"example.com/app/internal/clock" // the clock
	"example.com/app/internal/clockwork"
	_ "example.com/app/internal/ui"
	kitframe "example.com/app/internal/ui/frame"
	"example.com/app/internal/zeta"
)

// Use keeps every import used.
func Use() string {
	return fmt.Sprint(strings.ToUpper("x"), clock.Now, clockwork.Tick, kitframe.Draw, zeta.Z)
}
