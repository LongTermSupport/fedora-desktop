// Package proc stands in for the kit's process runner.
package proc

// Cmd is a command.
type Cmd struct {
	Argv []string
	Dir  string
}

// OS starts the program.
type OS struct{}

// Run starts c.
func (OS) Run(c Cmd) string { return c.Dir }
