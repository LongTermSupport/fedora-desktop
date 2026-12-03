// Package unrelated is outside teamchat: a Trust field there is another program's, not judged.
package unrelated

// Config has a Trust field of its own.
type Config struct{ Trust string }

// External is not a teamchat reference's class: not flagged.
func External() Config {
	return Config{Trust: "external"}
}
