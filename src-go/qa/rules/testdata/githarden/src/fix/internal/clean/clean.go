// Package clean has a Cmd of its own type named git: not execx's, so not judged.
package clean

// Cmd is a type of its own.
type Cmd struct{ Name string }

// Git names the program in a type of its own.
func Git() Cmd { return Cmd{Name: "git"} }
