package goodgit

import (
	"testing"

	"fix/qa/internal/proc"
)

// A repository the test makes, a fake's answer, a tree the seam opened, and a program that is not
// git.
func TestItsOwnRepository(t *testing.T) {
	dir := t.TempDir()
	for _, got := range []string{
		(proc.OS{}).Run(proc.Cmd{Argv: []string{"git", "init", "-q"}, Dir: dir}),
		(proc.OS{}).Run(proc.Cmd{Argv: []string{"git", "-C", dir, "-c", "user.name=t", "commit", "-q"}}),
		(proc.OS{}).Run(proc.Cmd{Argv: []string{"git", "config", "user.name", "t"}, Dir: dir}),
		(proc.OS{}).Run(proc.Cmd{Argv: []string{"git", "tag", "v1"}, Dir: dir}),
		(proc.OS{}).Run(proc.Cmd{Argv: []string{"git", "remote", "add", "origin", dir}, Dir: dir}),
		(proc.Fake{}).Run(proc.Cmd{Argv: []string{"git", "ls-files"}, Dir: dir}),
		(proc.OS{}).Run(proc.Cmd{Argv: []string{"ls", "status"}, Dir: dir}),
	} {
		if got == "" {
			t.Log("no answer")
		}
	}
}
