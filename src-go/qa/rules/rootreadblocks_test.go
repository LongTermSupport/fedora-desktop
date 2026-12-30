package rules

import (
	"path/filepath"
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

// A read-only open through an os.Root waits for a FIFO's other end, so a container that puts a
// FIFO at a checkout name hangs an unattended restore (Plan 00266 security review 2, N1). The
// fixtures are the defect (Lstat then ReadFile), Open, a write-only OpenFile and flags held in a
// local; and the clean forms (O_NONBLOCK, O_RDWR, an exclusive create, Open("."), flags the body
// does not spell, a test).
func TestRootReadBlocks(t *testing.T) {
	t.Parallel()
	root := filepath.Join(analysistest.TestData(), "rootreadblocks")
	analysistest.Run(t, root, RootReadBlocks, "fix/internal/badread", "fix/internal/goodread")
}

// A file opened in an untrusted directory read with no bound lets a container plant a sparse
// file of any size and push the host into an out-of-memory kill, and a file of the directory
// read by name past the function's own os.Root follows a link the container put there (Plan
// 00266 security review 3: readUpTo's io.ReadAll). The fixture is the defect (io.ReadAll of
// the file fsx.OpenRegularIn opened), the other unbounded readers (a helper of the package,
// io.Copy, WriteTo, a bufio.Scanner, os.OpenInRoot), the by-name reads, and the bounded forms.
func TestRootReadUnbounded(t *testing.T) {
	t.Parallel()
	root := filepath.Join(analysistest.TestData(), "rootreadblocks")
	analysistest.Run(t, root, RootReadBlocks, "fix/internal/unbounded")
}

// A file of a checkout's git directory read by name follows a link and waits on a FIFO, and is
// read whole (Plan 00266 review 4, item 3: the prompt's git-fetch-age). The fixture is the defect
// (a joined path, a local, one result of a package function, a concatenation) and the clean
// forms (.gitignore, a host file, a result that is no git path).
func TestGitReadByName(t *testing.T) {
	t.Parallel()
	root := filepath.Join(analysistest.TestData(), "rootreadblocks")
	analysistest.Run(t, root, RootReadBlocks, "fix/internal/gitread")
}
