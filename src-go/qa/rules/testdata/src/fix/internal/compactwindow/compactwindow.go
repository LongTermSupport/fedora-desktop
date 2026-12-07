// Package compactwindow is the one package that names the auto-compact window variable.
package compactwindow

// Var is the variable.
const Var = "CLAUDE_CODE_AUTO_COMPACT_WINDOW"

// Default is the launchers' default window.
const Default = "600000"

// Entry is the environment entry of a value.
func Entry(value string) string { return Var + "=" + value }

// fixed is allowed here: this package decides.
var fixed = Var + "=" + Default

// Fixed is the default entry.
func Fixed() string { return fixed }
