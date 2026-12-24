// Package outside is not in the qa module: internal/gitx and project_git_unhardened own git there.
package outside

import "fix/internal/gitx"

// dirty asks git about a directory of its own finding.
func dirty(g *gitx.Git, dir string) (bool, error) { return g.Dirty(dir) }

// argv is not judged by this rule.
func argv() []string {
	return []string{"git", "status"}
}
