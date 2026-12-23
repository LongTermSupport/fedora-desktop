package gitx

import "fix/internal/execx"

// A test builds the command it expects: not judged.
var want = execx.Cmd{Name: "git", Args: []string{"status"}}
