// Package other starts git itself, named by a constant of its own.
package other

import "fix/internal/execx"

const vcs = "git"

// Top asks git where the checkout's top is.
func Top() execx.Cmd {
	return execx.Cmd{Name: vcs, Args: []string{"rev-parse", "--show-toplevel"}} // want `git command built outside gitx.command`
}

// command is not gitx's seam, whatever it is called.
func command() execx.Cmd {
	return execx.Cmd{Name: "git"} // want `git command built outside gitx.command`
}
