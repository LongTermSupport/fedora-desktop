// Package badwindow sets the auto-compact window outside package compactwindow.
package badwindow

import (
	"fix/internal/compactwindow"
	"os"
)

// The cc-claude constants as they were: a second home of the name and of the default.
const (
	windowVar     = "CLAUDE_CODE_AUTO_COMPACT_WINDOW" // want `auto-compact window variable named outside package compactwindow`
	defaultWindow = "600000"
)

// CCCArgs is ccc's argv as it was: a fixed entry, whatever the project's settings say.
func CCCArgs() []string {
	return []string{"--env", windowVar + "=" + defaultWindow} // want `auto-compact window variable named outside package compactwindow`
}

// Literal is the same entry written out.
func Literal() []string {
	return []string{"--env", "CLAUDE_CODE_AUTO_COMPACT_WINDOW=600000"} // want `auto-compact window variable named outside package compactwindow`
}

// ViaPackage builds the fixed entry from the package's own constants.
func ViaPackage() string {
	return compactwindow.Var + "=" + compactwindow.Default // want `auto-compact window variable named outside package compactwindow`
}

// Pieces spells the name in pieces.
func Pieces() string {
	return os.Getenv("CLAUDE_CODE_AUTO_" + "COMPACT_WINDOW") // want `auto-compact window variable named outside package compactwindow`
}

// Decided is clean: the entry of a value the decision gave.
func Decided(value string) []string {
	return []string{"--env", compactwindow.Entry(value)}
}

// Asked is clean: the name used through the package.
func Asked() string {
	return os.Getenv(compactwindow.Var)
}

// Unrelated is clean: another variable.
func Unrelated() string {
	return os.Getenv("CLAUDE_CODE_DISABLE_MOUSE_CLICKS")
}
