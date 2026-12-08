// Package gate is in the nested qa module, which the rule does not judge.
package gate

import (
	"fix/internal/bus"
	"fix/internal/desktop"
)

// Name uses them.
func Name() int { return bus.Name() + desktop.Name() }
