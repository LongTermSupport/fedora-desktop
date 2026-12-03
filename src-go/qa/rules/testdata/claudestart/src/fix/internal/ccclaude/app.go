// Package ccclaude starts claude on the host.
package ccclaude

import (
	"os"

	"fix/internal/checkoutpin"
	"fix/internal/execx"
)

const claude = "claude"

// Unchecked is the defect: claude started in a checkout whose settings nobody approved.
func Unchecked(args []string) execx.Cmd {
	return execx.Cmd{Name: "claude", Args: args} // want `claude started on the host with no approval check`
}

// ByConstant spells the name through a constant.
func ByConstant() execx.Cmd {
	return execx.Cmd{Name: claude} // want `claude started on the host with no approval check`
}

// CheckedLater checks only after building the command.
func CheckedLater() (execx.Cmd, error) {
	cmd := execx.Cmd{Name: "claude"} // want `claude started on the host with no approval check`
	return cmd, checkoutpin.CheckClaudeConfig(os.Getenv, ".", os.Stderr)
}

// Checked asks first.
func Checked(args []string) (execx.Cmd, error) {
	if err := checkoutpin.CheckClaudeConfig(os.Getenv, ".", os.Stderr); err != nil {
		return execx.Cmd{}, err
	}
	return execx.Cmd{Name: "claude", Args: args}, nil
}

// Other programs are not judged.
func Other() execx.Cmd { return execx.Cmd{Name: "tmux"} }
