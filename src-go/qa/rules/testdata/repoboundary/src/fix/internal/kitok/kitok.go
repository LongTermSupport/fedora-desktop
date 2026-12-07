// Package kitok imports inside its group and the standard library: clean.
package kitok

import (
	"strings"

	"fix/internal/kitleaf"
)

// Name is clean.
func Name() string { return strings.Repeat("x", kitleaf.Name()) }
