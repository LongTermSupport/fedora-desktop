// Command go-import-rewrite rewrites import paths across one Go module over go/ast, for a tree
// moved to another module (Plan 00270 Tasks 2.3 and 2.5). It is a development tool, not deployed:
// run it from src-go with `go run ./cmd/go-import-rewrite --root DIR --map OLD=NEW [--dry-run]`.
package main

import (
	"io"
	"os"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/importrewrite"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

func main() {
	os.Exit(int(run(os.Args[1:], os.Stdout, os.Stderr)))
}

func run(args []string, stdout, stderr io.Writer) term.ExitCode {
	return importrewrite.App{Stdout: stdout, Stderr: stderr}.Run(args)
}
