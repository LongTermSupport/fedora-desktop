// Package outside is not in the qa module: internal/gitx and project_git_unhardened own git there.
package outside

// argv is not judged by this rule.
func argv() []string {
	return []string{"git", "status"}
}
