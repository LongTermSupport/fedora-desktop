// Package badgit asks git about a root it never checked: every shape here is red.
package badgit

// Cmd stands for qa/internal/proc's Cmd.
type Cmd struct {
	Argv []string
	Dir  string
}

const gitProgram = "git"

// listing is the originating shape (cmd/qa-ansible, issue #752): git asked in the root as given.
func listing(root string) Cmd {
	return Cmd{Argv: []string{"git", "ls-files", "-z"}, Dir: root} // want `git command built outside qa/internal/gittree`
}

// appended builds the same argv by append.
func appended(root string, paths []string) Cmd {
	argv := append([]string{"git", "ls-files", "--"}, paths...) // want `git command built outside qa/internal/gittree`
	return Cmd{Argv: argv, Dir: root}
}

// named spells the program through a constant.
func named(root string) Cmd {
	return Cmd{Argv: []string{gitProgram, "rev-parse", "HEAD"}, Dir: root} // want `git command built outside qa/internal/gittree`
}

// runTool takes the program and then its arguments, as ghscopes' and patterns' runners do.
func runTool(dir, program string, args ...string) Cmd {
	return Cmd{Argv: append([]string{program}, args...), Dir: dir}
}

// handed gives git to such a runner.
func handed(root string) Cmd {
	return runTool(root, "git", "ls-files", "-z") // want `git command built outside qa/internal/gittree`
}

// runArgv takes the whole argv as its variadic tail, as ghscopes' runTool does.
func runArgv(dir string, argv ...string) Cmd {
	return Cmd{Argv: argv, Dir: dir}
}

// variadicHead gives git as the first word of such a tail (ghscopes/scan.go, found by the
// independent search and missed by the rule's first draw).
func variadicHead(root string) Cmd {
	return runArgv(root, "git", "ls-files", "-z") // want `git command built outside qa/internal/gittree`
}

// dashC names the root with -C, which asks git from the root just the same.
func dashC(root string) Cmd {
	return Cmd{Argv: []string{"git", "-C", root, "rev-parse", "--git-common-dir"}} // want `git command built outside qa/internal/gittree`
}
