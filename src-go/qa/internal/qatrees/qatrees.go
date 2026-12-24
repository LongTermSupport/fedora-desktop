// Package qatrees binds this repository's table of the trees no QA gate opens
// (scripts/qa-trees.tsv: the daemon-deployed files, vendored and generated trees, the semgrep
// fixtures) to the kit's reader of it. The parser, the two lists and the judgement of a file by
// its language are the kit's qakit/qatrees; this package holds only where the table lives, so a
// gate that chooses its own files reads the table through here and no second parser can drift
// from it (issue #217).
package qatrees

import (
	"io"
	"io/fs"

	kit "github.com/LongTermSupport/lts-agentic-go-kit/qakit/qatrees"
)

// File is the table, relative to the repository root.
const File = "scripts/qa-trees.tsv"

// Table is the kit's table: Shell serves shell, YAML, JavaScript and Markdown, Python serves
// Python.
type Table = kit.Table

// Load reads the table from the repository tree fsys.
func Load(fsys fs.FS) (Table, error) {
	return kit.Load(fsys, File)
}

// Parse reads a table from r, naming it in an error as name.
func Parse(r io.Reader, name string) (Table, error) {
	return kit.Parse(r, name)
}
