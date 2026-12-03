package ccclaude

import "fix/internal/execx"

// A test builds the command it expects a fake to see.
func expected() execx.Cmd { return execx.Cmd{Name: "claude"} }
