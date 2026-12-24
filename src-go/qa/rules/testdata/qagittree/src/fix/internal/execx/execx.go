// Package execx stands in for the kit's runner.
package execx

// Cmd is a command.
type Cmd struct {
	Name string
	Args []string
}

// OS starts the program.
type OS struct{}

// Run starts c.
func (OS) Run(c Cmd) string { return c.Name }
