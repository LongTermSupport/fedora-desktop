package bash

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// modeExecutable is the file mode git records for an executable regular file.
const modeExecutable = "100755"

// modeSymlink is the mode git records for a symbolic link, which has no executable bit to set.
const modeSymlink = "120000"

// execScopes are the trees whose scripts are run by path: a workflow step or another script
// names them, and a file git records without the executable bit dies there with "Permission
// denied" (exit 126), which no local gate saw (issue #690).
var execScopes = []string{"scripts/", ".github/"}

// reported is a problem with one file that the report names beside shellcheck's: a suppression
// directive (dfinding) or a mode (modeFinding).
type reported interface {
	path() string
	text() string
	errorPart() string
}

func (f dfinding) path() string { return f.file }

// modeFinding is a script run by path that git does not record executable (X1).
type modeFinding struct {
	file, mode string
}

func (f modeFinding) path() string { return f.file }

func (f modeFinding) fix() string {
	return fmt.Sprintf("git update-index --chmod=+x %s", f.file)
}

// text is the finding as a line of the run's output.
func (f modeFinding) text() string {
	return fmt.Sprintf("✗ mode: %s: git records mode %s but its first line is a shebang, so it is run by path; it must be %s: %s",
		f.file, f.mode, modeExecutable, f.fix())
}

// errorPart is the finding as a piece of the file's error string.
func (f modeFinding) errorPart() string {
	return fmt.Sprintf("mode %s, not %s: %s", f.mode, modeExecutable, f.fix())
}

func inExecScope(rel string) bool {
	for _, p := range execScopes {
		if strings.HasPrefix(rel, p) {
			return true
		}
	}
	return false
}

// recordedModes is the mode git records for each tracked path under the exec scopes.
func (g *gate) recordedModes(ctx context.Context) (map[string]string, error) {
	out, err := g.git(ctx, "ls-files", "-s", "-z", "--", "scripts", ".github")
	if err != nil {
		return nil, err
	}
	modes := map[string]string{}
	for entry := range strings.SplitSeq(out, "\x00") {
		meta, path, found := strings.Cut(entry, "\t")
		if fields := strings.Fields(meta); found && len(fields) > 0 {
			modes[path] = fields[0]
		}
	}
	return modes, nil
}

// modeFindings is X1: of the gated files under scripts/ and .github/, those whose first line is
// a shebang and whose recorded mode is not 100755. A file with no shebang is a library that is
// sourced, and a file git does not track yet has no recorded mode: neither is judged.
func (g *gate) modeFindings(ctx context.Context, files []string) ([]modeFinding, error) {
	modes, err := g.recordedModes(ctx)
	if err != nil {
		return nil, err
	}
	var out []modeFinding
	for _, rel := range files {
		mode, tracked := modes[rel]
		if !inExecScope(rel) || !tracked || mode == modeExecutable || mode == modeSymlink {
			continue
		}
		data, err := os.ReadFile(filepath.Join(g.root, rel))
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", rel, err)
		}
		if strings.HasPrefix(string(data), "#!") {
			out = append(out, modeFinding{file: rel, mode: mode})
		}
	}
	return out, nil
}
