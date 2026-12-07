// Package app is a fixture: grouped imports, an alias, a blank import, a sub-package of a
// mapped prefix, a path that only shares a prefix's text, and a trailing comment.
package app

import (
	"fmt"
	"strings"

	"example.com/app/internal/clockwork"
	"example.com/app/internal/zeta"
	"github.com/LongTermSupport/lts-agentic-go-kit/clock" // the clock
	_ "github.com/LongTermSupport/lts-agentic-go-kit/ui"
	kitframe "github.com/LongTermSupport/lts-agentic-go-kit/ui/frame"
)

// Use keeps every import used.
func Use() string {
	return fmt.Sprint(strings.ToUpper("x"), clock.Now, clockwork.Tick, kitframe.Draw, zeta.Z)
}
