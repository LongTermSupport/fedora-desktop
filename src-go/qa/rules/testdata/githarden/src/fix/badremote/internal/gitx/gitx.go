// Package gitx is review 5's B2 rule's own defect: a transport check that never reads the config.
package gitx

// Git runs git.
type Git struct{}

func (g *Git) checked(_ any, _ string) string { return "ssh" }

// checkedRemote skips the config check.
func (g *Git) checkedRemote(_ any, _ string) string { // want `gitx.checkedRemote never calls checked`
	return "ssh"
}

// Fetch uses both.
func (g *Git) Fetch(dir string) string {
	return g.checkedRemote(nil, dir) + g.checked(nil, dir)
}
