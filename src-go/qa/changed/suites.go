package changed

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/gates"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/proc"
)

// pickedSuite is a test suite chosen to run, with why.
type pickedSuite struct {
	name string // scripts/<name>.bash
	why  []string
	// rows are the gate-table rows of the suite's script; its output is judged by each one's
	// readers, as qa-all judges that gate.
	rows []gates.Gate
}

// rowsByScript maps each gate script of scripts/qa-gates.tsv to its rows: a suite picked from the
// table is judged by its row's own readers, exactly as qa-all judges that gate.
func rowsByScript(scripts string) (map[string][]gates.Gate, error) {
	table, err := gates.Load(filepath.Join(scripts, "qa-gates.tsv"))
	if err != nil {
		return nil, err
	}
	rows := map[string][]gates.Gate{}
	for _, g := range table {
		if name, ok := g.Script(); ok {
			rows[name] = append(rows[name], g)
		}
	}
	return rows, nil
}

// loadPopulation is the suites that may run: the scripts of the rows of scripts/qa-gates.tsv,
// the one list of what qa-all runs, minus the per-file gates. A script that is gone would never
// be picked, silently, so it is an error here.
func loadPopulation(scripts string, perFileGates []string) ([]string, error) {
	table, err := gates.Load(filepath.Join(scripts, "qa-gates.tsv"))
	if err != nil {
		return nil, err
	}
	population := gates.Population(table, perFileGates)
	for _, name := range population {
		if regular, err := isRegular(filepath.Join(scripts, name)); err != nil {
			return nil, err
		} else if !regular {
			return nil, fmt.Errorf("qa-gates.tsv runs %s, which is not a file in %s: a suite that is gone would never be picked", name, scripts)
		}
	}
	if len(population) == 0 {
		return nil, errors.New("found no suites in qa-gates.tsv: every row is a per-file gate; fix qa-changed")
	}
	return population, nil
}

// goRow is one command of scripts/go-binary-suites.tsv: the suites that drive the binary, or
// none when its oracle is a Go test the Go gate runs (the word qa-go).
type goRow struct {
	command string
	suites  []string // scripts/<name>.bash
}

// goTestOracle is the suites column of a command whose oracle is a Go test.
const goTestOracle = "qa-go"

// loadGoRows reads the table of deployed Go commands. A suite that is misspelt, deleted or
// not in the population would never be picked, silently, so each is an error here.
func loadGoRows(path string, population []string) ([]goRow, error) {
	rows, err := readRows(path)
	if err != nil {
		return nil, err
	}
	var out []goRow
	for _, rw := range rows {
		if len(rw.fields) != 2 || rw.fields[0] == "" || strings.TrimSpace(rw.fields[1]) == "" {
			return nil, fmt.Errorf("%s:%d: want <command><TAB><suites>", path, rw.line)
		}
		suites := strings.Fields(rw.fields[1])
		if len(suites) == 1 && suites[0] == goTestOracle {
			out = append(out, goRow{command: rw.fields[0]})
			continue
		}
		for _, suite := range suites {
			if name, ok := strings.CutPrefix(suite, "scripts/"); !ok || !slices.Contains(population, name) {
				return nil, fmt.Errorf("%s:%d: suite %q is not one qa-gates.tsv lists (a misspelt or deleted suite would never be picked)", path, rw.line, suite)
			}
		}
		out = append(out, goRow{command: rw.fields[0], suites: suites})
	}
	return out, nil
}

// closureDirs is the directories of a command's build closure, from the go tool, so it cannot
// drift from the imports.
func (s *session) closureDirs(ctx context.Context, command string) ([]string, error) {
	res, err := s.runCmd(ctx, proc.Cmd{
		Argv: []string{"go", "list", "-deps", "-f", "{{if not .Standard}}{{.Dir}}{{end}}", "./cmd/" + command},
		Dir:  filepath.Join(s.root, "src-go"),
	})
	if err != nil {
		return nil, fmt.Errorf("go list -deps ./cmd/%s failed; cannot map src-go/ changes to the %s suites: %w", command, command, err)
	}
	if res.Code != 0 {
		return nil, fmt.Errorf("go list -deps ./cmd/%s failed; cannot map src-go/ changes to the %s suites: %s", command, command, strings.TrimSpace(res.Stderr))
	}
	var dirs []string
	for dir := range strings.SplitSeq(res.Stdout, "\n") {
		if dir != "" {
			dirs = append(dirs, dir)
		}
	}
	return dirs, nil
}

// ownedBy is whether a src-go file is in a build closure: go.mod and go.sum always are; any
// other file when it lies under one of the closure's directories (so a test file, testdata or
// an embedded asset of a closure package is owned too).
func (s *session) ownedBy(rel string, dirs []string) bool {
	if rel == "src-go/go.mod" || rel == "src-go/go.sum" {
		return true
	}
	abs := filepath.Join(s.root, rel)
	return slices.ContainsFunc(dirs, func(dir string) bool { return strings.HasPrefix(abs, dir+"/") })
}

// buildOwners maps each command suite to the changed src-go files in its command's closure.
func (s *session) buildOwners(ctx context.Context, rows []goRow) (map[string][]string, error) {
	owners := map[string][]string{}
	if len(s.plan.goFiles) == 0 {
		return owners, nil
	}
	for _, row := range rows {
		if len(row.suites) == 0 {
			continue
		}
		dirs, err := s.closureDirs(ctx, row.command)
		if err != nil {
			return nil, err
		}
		for _, suite := range row.suites {
			s.suiteDirs[suite] = append(s.suiteDirs[suite], dirs...)
		}
		for _, f := range s.plan.goFiles {
			if s.ownedBy(f, dirs) {
				for _, suite := range row.suites {
					owners[suite] = append(owners[suite], f)
				}
			}
		}
	}
	return owners, nil
}

// selectSuites picks the suites the changed files need, in population order: a suite that
// builds from a changed file, that changed itself, whose text names a changed file by path
// or basename (the path as a substring, the basename as a token: not inside a longer word or
// name), or that reaches it through a glob or a directory under a repository-rooted variable
// (suiteReaches). Naming or reaching covers the file. It then settles which changed files nothing covers.
func (s *session) selectSuites(ctx context.Context) error {
	population, err := loadPopulation(s.scripts, s.routing.perFileGates)
	if err != nil {
		return err
	}
	rows, err := loadGoRows(filepath.Join(s.scripts, "go-binary-suites.tsv"), population)
	if err != nil {
		return err
	}
	owners, err := s.buildOwners(ctx, rows)
	if err != nil {
		return err
	}
	gateRows, err := rowsByScript(s.scripts)
	if err != nil {
		return err
	}
	scans := s.suiteScans
	if scans == nil {
		if scans, err = scanSuites(s.scripts, population); err != nil {
			return err
		}
	}
	changed := slices.Concat(s.plan.existing, s.plan.deleted)
	for _, name := range population {
		suite := "scripts/" + name
		scan, ok := scans[name]
		if !ok {
			return fmt.Errorf("the suite scans given lack %s, which qa-gates.tsv runs: a partial set would leave its changes unpicked", suite)
		}
		var why []string
		for _, f := range owners[suite] {
			why = append(why, buildReason+f)
		}
		if slices.Contains(changed, suite) {
			why = append(why, "the suite itself changed")
			s.plan.covered[suite] = true
		}
		why = append(why, s.namedOrReached(scan, suite, changed)...)
		if len(why) > 0 {
			s.plan.suites = append(s.plan.suites, pickedSuite{name: suite, why: why, rows: gateRows[name]})
		}
	}
	if err := s.selectReaders(); err != nil {
		return err
	}
	s.settleUncovered()
	return nil
}

// namedOrReached is why the suite's text selects it for the changed files it names or reaches,
// each of which it covers. A markdown file is neither: it is read, not run.
func (s *session) namedOrReached(scan suiteScan, suite string, changed []string) []string {
	var why []string
	for _, f := range changed {
		if f == suite || strings.HasSuffix(f, ".md") {
			continue
		}
		if namesFile(scan.text, f) {
			why = append(why, "names "+f)
			s.plan.covered[f] = true
		} else if i := slices.IndexFunc(scan.reaches, func(p string) bool { return reached(p, f) }); i >= 0 {
			why = append(why, "reaches "+f+" through "+scan.reaches[i])
			s.plan.covered[f] = true
		}
	}
	return why
}

// suiteScan is a suite's text and the repository paths it reaches (suiteReaches), which hold
// whatever changed: a caller routing many files through one tree scans each suite once (issue 625).
type suiteScan struct {
	text    string
	reaches []string
}

// loadSuiteScans is the scans of every suite the session's gate table runs.
func (s *session) loadSuiteScans() (map[string]suiteScan, error) {
	population, err := loadPopulation(s.scripts, s.routing.perFileGates)
	if err != nil {
		return nil, err
	}
	return scanSuites(s.scripts, population)
}

// scanSuites reads and scans each suite of the population, keyed by its name in scripts.
func scanSuites(scripts string, population []string) (map[string]suiteScan, error) {
	scans := make(map[string]suiteScan, len(population))
	for _, name := range population {
		suite := "scripts/" + name
		text, err := os.ReadFile(filepath.Join(scripts, name))
		if err != nil {
			return nil, fmt.Errorf("cannot read suite %s: %w", suite, err)
		}
		scans[name] = suiteScan{text: string(text), reaches: suiteReaches(string(text), suite)}
	}
	return scans, nil
}

// settleUncovered names the changed files no rule, suite or exclusion accounts for.
func (s *session) settleUncovered() {
	for _, f := range slices.Concat(s.plan.existing, s.plan.deleted) {
		if !s.plan.covered[f] && !slices.Contains(s.plan.skipped, f) {
			s.plan.uncovered = append(s.plan.uncovered, f)
		}
	}
}

// namesFile is whether the text mentions the file by path or by basename as a token: a basename
// inside a longer word ("cc" in "accept") is not a mention.
func namesFile(text, rel string) bool {
	if strings.Contains(text, rel) {
		return true
	}
	if module := pythonModule(rel); module != "" && namesToken(text, module, isModuleByte) {
		return true
	}
	return namesToken(text, filepath.Base(rel), isNameByte)
}

// isModuleByte is a byte that continues a dotted module path: a longer path ("helpers.x.y" in
// "helpers.x.y.z", or inside "other.helpers.x.y") is a different module.
func isModuleByte(b byte) bool {
	return b == '.' || isNameByte(b)
}

// pythonModule is the dotted module path python3 -m runs for a .py file ("helpers/x/y.py" is
// "helpers.x.y"; a package's __init__.py and __main__.py are the package, "helpers.x"), or ""
// for any other file: a helper run only as a module holds neither its file path nor its
// basename in the text that runs it (issue #557).
func pythonModule(rel string) string {
	trimmed, ok := strings.CutSuffix(rel, ".py")
	if !ok {
		return ""
	}
	if pkg, isPackage := strings.CutSuffix(trimmed, "/__init__"); isPackage {
		trimmed = pkg
	} else if pkg, isMain := strings.CutSuffix(trimmed, "/__main__"); isMain {
		trimmed = pkg
	}
	return strings.ReplaceAll(trimmed, "/", ".")
}

// namesToken is whether the text holds tok as a whole token: no byte that continues a name
// (continues) either side of it.
func namesToken(text, tok string, continues func(byte) bool) bool {
	for from := 0; ; {
		i := strings.Index(text[from:], tok)
		if i < 0 {
			return false
		}
		start, end := from+i, from+i+len(tok)
		if (start == 0 || !continues(text[start-1])) && (end == len(text) || !continues(text[end])) {
			return true
		}
		from = start + 1
	}
}

// isNameByte is a byte that continues a word or a file or command name.
func isNameByte(b byte) bool {
	return b == '_' || b == '-' || b >= '0' && b <= '9' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z'
}
