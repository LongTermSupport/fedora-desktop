// Package gitx is the fixture's git seam: command is the one builder of a git command, and the
// defect is a verb that builds its own.
package gitx

import "fix/internal/execx"

const gitProgram = "git"

// command is the seam: every git runs under the hardening.
func command(dir string, args ...string) execx.Cmd {
	return execx.Cmd{Name: gitProgram, Args: args, Dir: dir, Env: []string{"GIT_CONFIG_COUNT=1"}}
}

// ProjectHere is the defect: its git reads the checkout's own config unhardened.
func ProjectHere(dir string) execx.Cmd {
	return execx.Cmd{Name: gitProgram, Args: []string{"rev-parse"}, Dir: dir} // want `git command built outside gitx.command`
}

// Fetch spells the program out.
func Fetch(dir string) *execx.Cmd {
	return &execx.Cmd{Dir: dir, Name: "git"} // want `git command built outside gitx.command`
}

// Status goes through the seam.
func Status(dir string) execx.Cmd {
	return command(dir, "status")
}

// List runs another program.
func List(dir string) execx.Cmd {
	return execx.Cmd{Name: "ls", Dir: dir}
}
