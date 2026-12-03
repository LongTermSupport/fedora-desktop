// Package badword has a helper of the same name outside tmuxccy: only tmuxccy's escape counts.
package badword

import "fix/internal/execx"

func commandWord(w string) string { return w }

// Look is tmux run with a look-alike escape.
func Look(name string) execx.Cmd {
	return execx.Cmd{Name: "env", Args: []string{"A=1", "tmux", "has-session", "-t", commandWord(name)}} // want `tmux's command parser`
}
