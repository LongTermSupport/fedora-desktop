// Package proc stands in for the qa module's process runner.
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

// Fake answers from a script.
type Fake struct{}

// Run answers c.
func (Fake) Run(c Cmd) string { return c.Dir }
