package rules

import (
	"path/filepath"
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

// statfs counts a filesystem's blocks in fragments (f_frsize); f_bsize is only the preferred I/O
// size, so a byte count sized by it is wrong wherever the two differ (issue #657: the recorder's
// freeKB multiplied Bavail by Bsize). The fixtures are the defect, its other spellings (the size
// or the count held in a variable, the operands reversed, a constant block size, a count divided
// as if it were bytes, a shift, a compound assignment, a size passed in, x/sys/unix's struct) and
// the clean forms (Frsize in place or through a variable, a ratio of two counts, a scale that is
// not a size, Bsize read for an I/O buffer, a file's own Stat_t blocks).
func TestStatfsBlockSize(t *testing.T) {
	t.Parallel()
	root := filepath.Join(analysistest.TestData(), "statfssize")
	analysistest.Run(t, root, StatfsBlockSize, "fix/internal/badsize", "fix/internal/goodsize")
}
