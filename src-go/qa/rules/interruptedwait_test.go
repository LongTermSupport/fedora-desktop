package rules

import (
	"path/filepath"
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

// A wait the kernel ends early for a signal (poll, ppoll, select, pselect, epoll_wait) answers
// EINTR, and a Go process takes signals all the time (the runtime preempts goroutines with
// SIGURG), so a caller that reads that error as its answer answers wrongly at random, more often
// on a loaded host: the link's pidfd watch read an interrupted poll as its keeper's end and quit
// before the launch (lts-agentic-teamchat#55). The fixtures are the defect (the error read as
// "ready"), its other spellings (a blocking select whose error fails the caller, epoll_wait, ppoll,
// the syscall package's select, a literal whose enclosing function retries but which does not) and
// the clean forms (a retry by errors.Is, by ==, by the syscall package's EINTR, a method of the
// same name on another type).
func TestInterruptedWait(t *testing.T) {
	t.Parallel()
	root := filepath.Join(analysistest.TestData(), "interruptedwait")
	analysistest.Run(t, root, InterruptedWait, "fix/internal/badwait")
}
