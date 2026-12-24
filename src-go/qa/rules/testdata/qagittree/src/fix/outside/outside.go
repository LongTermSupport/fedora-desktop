// Package outside is not in the qa module: internal/gitx and project_git_unhardened own git there.
package outside

import "fix/internal/gitx"

// tip asks a remote: no checkout is named.
func tip(g *gitx.Git, url string) (string, error) { return g.RemoteBranchTip(url) }

// argv is not judged by this rule.
func argv() []string {
	return []string{"git", "status"}
}
