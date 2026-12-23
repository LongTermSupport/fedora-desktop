// Package execx is the fixture's process seam.
package execx

// Cmd is one command.
type Cmd struct {
	Name  string
	Args  []string
	Dir   string
	Env   []string
	Unset []string
}
