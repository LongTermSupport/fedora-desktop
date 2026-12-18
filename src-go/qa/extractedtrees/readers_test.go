package extractedtrees

import (
	"bytes"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// repoRoot is the repository root from this package's directory.
const repoRoot = "../../.."

// readerRoots are where a file that reads data lives: the plays, their tasks, variables and
// files, the helpers and scripts with their tests, the plan folders' scripts, the CI workflows,
// the hooks, the extensions and this module's Go.
var readerRoots = []string{"playbooks", "tasks", "vars", "files", "helpers", "scripts", "tests", "CLAUDE/Plan", "src-go", ".github", ".claude/hooks", "extensions", "run.bash", "vault.bash"}

// notReaderDirs are trees under readerRoots that hold no run-time reader of this checkout.
var notReaderDirs = []string{"CLAUDE/Plan/Completed", "src-go/vendor", ".git", "node_modules", "untracked", "__pycache__"}

// pathSep is what may stand between two segments of a path a reader spells: a slash, or a
// separator of joined parts ("src-go" / "internal", os.path.join(..., "src-go", "internal")).
const pathSep = `[\s"']*[/,][\s"']*`

// frozenPathPattern matches a repository path however a reader spells its segments.
func frozenPathPattern(rel string) *regexp.Regexp {
	segs := strings.Split(rel, "/")
	for i, s := range segs {
		segs[i] = regexp.QuoteMeta(s)
	}
	return regexp.MustCompile(`(^|[^A-Za-z0-9_.-])` + strings.Join(segs, pathSep) + `($|[^A-Za-z0-9_.-]|\.($|[^A-Za-z0-9_-]))`)
}

func TestAFrozenPathIsFoundHoweverItsSegmentsAreJoined(t *testing.T) {
	p := frozenPathPattern("src-go/internal/lightning/team-defaults.json")
	for _, in := range []string{
		`lookup('ansible.builtin.file', root_dir ~ '/src-go/internal/lightning/team-defaults.json')`,
		`ROOT / "src-go" / "internal" / "lightning" / "team-defaults.json")`,
		`os.path.join(REPO_ROOT, "src-go", "internal", "lightning", "team-defaults.json")`,
		"Path(root)\n    / \"src-go\" / \"internal\"\n    / \"lightning\" / \"team-defaults.json\"",
		`F="${ROOT}/src-go/internal/lightning/team-defaults.json"`,
	} {
		if !p.MatchString(in) {
			t.Errorf("missed %q", in)
		}
	}
	for _, in := range []string{
		`src-go/internal/lightning/team-defaults.json.bak`,
		`src-go/internal/lightning/other.json`,
		`vars/lightning-team-defaults.json`,
		`xsrc-go/internal/lightning/team-defaults.json`,
	} {
		if p.MatchString(in) {
			t.Errorf("took %q for the frozen file", in)
		}
	}
}

// frozenDataFiles are the files under the listed trees, from the root. Go source counts: a
// script that reads a constant out of a .go file breaks with the tree as a data read does.
func frozenDataFiles(t *testing.T, trees []string) []string {
	t.Helper()
	var out []string
	for _, tree := range trees {
		err := filepath.WalkDir(filepath.Join(repoRoot, filepath.FromSlash(tree)), func(p string, d fs.DirEntry, err error) error {
			if os.IsNotExist(err) {
				return filepath.SkipDir
			}
			if err != nil {
				return err
			}
			if d.Type().IsRegular() {
				rel, relErr := filepath.Rel(repoRoot, p)
				if relErr != nil {
					return relErr
				}
				out = append(out, filepath.ToSlash(rel))
			}
			return nil
		})
		if err != nil {
			t.Fatalf("%s: %v", tree, err)
		}
	}
	return out
}

// readerFiles are the files a run-time reader may be in: under readerRoots, outside every listed
// tree and notReaderDirs, not a Go test and not a markdown document (a mention, not a read).
func readerFiles(t *testing.T, trees []string) []string {
	t.Helper()
	skip := append(slices.Clone(notReaderDirs), trees...)
	var out []string
	for _, root := range readerRoots {
		err := filepath.WalkDir(filepath.Join(repoRoot, filepath.FromSlash(root)), func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			rel, relErr := filepath.Rel(repoRoot, p)
			if relErr != nil {
				return relErr
			}
			rel = filepath.ToSlash(rel)
			if d.IsDir() && skipped(skip, rel) {
				return filepath.SkipDir
			}
			// A walked entry is read later, so only a regular file is kept: a named pipe would
			// block the read for ever (project_walk_open).
			if !d.Type().IsRegular() {
				return nil
			}
			if isReader(rel) {
				out = append(out, rel)
			}
			return nil
		})
		if err != nil {
			t.Fatalf("%s: %v", root, err)
		}
	}
	return out
}

// skipped is whether a directory is one of the trees no reader is looked for in, by its path or,
// for a name such as node_modules, wherever it is.
func skipped(skip []string, rel string) bool {
	return slices.ContainsFunc(skip, func(s string) bool { return rel == s || path.Base(rel) == s })
}

// notReaderFiles name paths without reading them: the routing table routes a change to a path to
// the checks that judge it, and this file lists the mentions it excuses.
var notReaderFiles = []string{"scripts/qa-routing.tsv", "src-go/qa/extractedtrees/readers_test.go"}

// mention is a file that names a file under a frozen tree without reading it: a comment, a
// docstring, or a path written into a temporary tree. A mention is not the class (the class is a
// read), so it is excused by its exact pair; a path held in a constant and read later is still a
// read, because the detector matches the path wherever it is spelt. Each was judged by hand and
// reviewed independently (issue #677). A listed pair the detector no longer finds is stale and
// fails, so the list cannot outlive what it excuses.
type mention struct {
	reader, frozen, why string
	// voidIn are files that, by naming the frozen file, would make the reader open it: the
	// mention is then a read.
	voidIn []string
}

// routingTable routes a change to a path to the checks that judge it; a row's content check opens
// the file.
const routingTable = "scripts/qa-routing.tsv"

var mentions = []mention{
	{
		reader: "playbooks/imports/play-podman.yml", frozen: "src-go/internal/containerimages/prune.go",
		why: "a comment naming where the state directory is defined",
	},
	{
		reader: "files/var/local/claude-yolo/lib/network-management.bash", frozen: "src-go/internal/checkoutpin/composeargs.go",
		why: "a comment citing the Go rule this code agrees with",
	},
	{
		reader: "helpers/pingbus/colours.py", frozen: "src-go/internal/pingbus/statusline/colour.go",
		why: "a docstring naming the Go copy; the equality test is in the frozen tree",
	},
	{
		reader: "src-go/internal/matrixclientguards/guards_test.go", frozen: "src-go/internal/matrixclients/clients.json",
		why: "a key in the set of files the hand-named check skips, and error text; the test's real read of the list " +
			"is through the matrixclients import (go:embed), which no path match sees: Plan 00270 Task 4.6",
	},
}

// classifyMentions are the frozen paths qa/changed's classify tests write into a temporary tree
// (newWorld's root is t.TempDir()) to route them; none is opened in this checkout.
var classifyMentions = []string{
	"src-go/qa/internal/proc/proc.go",
	"src-go/qa/discovery/list.go",
	"src-go/qa/discovery/run.go",
	"src-go/qa/discovery/shebang.go",
	"src-go/qa/nokill/rules.go",
	"src-go/qa/cmd/qa-nokill-containerwatch/main.go",
	"src-go/qa/internal/cmdmain/cmdmain.go",
	"src-go/qa/internal/emit/emit.go",
	"src-go/qa/internal/rootargs/rootargs.go",
}

func init() {
	for _, f := range classifyMentions {
		mentions = append(mentions, mention{
			reader: "src-go/qa/changed/classify_test.go", frozen: f,
			why: "a path written into the test's temporary tree and routed; never opened here",
		})
	}
	mentions = append(mentions, mention{
		reader: "src-go/qa/changed/realtree_test.go", frozen: "src-go/qa/discovery/run.go",
		why:    "routed over the real tree, which reads only the routing table while no row of it opens this file",
		voidIn: []string{routingTable},
	})
}

// excused is whether a listed mention excuses reader naming frozen: never when a file in its
// voidIn names the frozen file (text holds each such file's content).
func excused(reader, frozen string, text map[string][]byte) bool {
	for _, m := range mentions {
		if m.reader != reader || m.frozen != frozen {
			continue
		}
		for _, v := range m.voidIn {
			if frozenPathPattern(frozen).Match(text[v]) {
				return false
			}
		}
		return true
	}
	return false
}

// A path held in a named constant and read later is a read: the constant spells the path, so the
// detector matches it, and no mention excuses a pair nobody listed.
func TestAPathHeldInAConstantAndReadLaterIsARead(t *testing.T) {
	src := "LIGHTNING_GO = \"src-go/internal/lightning/lightning.go\"\n\n_GO = (REPO_ROOT / LIGHTNING_GO).read_text()\n"
	if !frozenPathPattern("src-go/internal/lightning/lightning.go").MatchString(src) {
		t.Fatal("the constant's path was not matched")
	}
	if excused("CLAUDE/Plan/x/acceptance.py", "src-go/internal/lightning/lightning.go", nil) {
		t.Fatal("an unlisted reader was excused")
	}
}

// The real tree's routing test is a mention only while the routing table has no row naming the
// frozen file: such a row's content check opens it, and the mention becomes a read.
func TestARoutingRowNamingTheFileMakesTheMentionARead(t *testing.T) {
	reader, frozen := "src-go/qa/changed/realtree_test.go", "src-go/qa/discovery/run.go"
	clean := map[string][]byte{routingTable: []byte("first\tsrc-go/*\tgo\n")}
	if !excused(reader, frozen, clean) {
		t.Fatal("green: the mention was not excused with no routing row naming the file")
	}
	routed := map[string][]byte{routingTable: []byte("first\tsrc-go/qa/discovery/run.go\tcomments\n")}
	if excused(reader, frozen, routed) {
		t.Fatal("red: a routing row naming the file left the mention excused")
	}
}

// isReader is whether a regular file may read data: no markdown document and no file that only
// names paths. A test outside the frozen trees is a reader too: it fails once the
// tree is deleted, so it holds the deletion back as a run-time reader does.
func isReader(rel string) bool {
	switch {
	case slices.Contains(notReaderFiles, rel):
		return false
	case strings.HasSuffix(rel, ".md"):
		return false
	}
	return true
}

// TestNoRunTimeReaderReadsDataUnderAFrozenTree holds issue #677's class: a play, task, helper,
// script or command that reads a data file kept under a tree moved to its own repository breaks
// when the tree is deleted, and cannot be given a change to the data meanwhile (the freeze gate
// refuses it). Such a file moves to a home this repository owns first, with every reader.
//
// A path match cannot see two kinds of read, which Plan 00270 holds instead: a read through an
// import of a frozen package (matrixclients' go:embed list, Task 4.6; the imported qa trees), and
// a walk of a whole directory that names no file under it (qa/changed's realtree test of every
// Go reader of a routed file).
func TestNoRunTimeReaderReadsDataUnderAFrozenTree(t *testing.T) {
	table, err := os.ReadFile(filepath.Join(repoRoot, filepath.FromSlash(TablePath)))
	if err != nil {
		t.Fatal(err)
	}
	rows, err := Parse(string(table))
	if err != nil {
		t.Fatal(err)
	}
	trees := make([]string, 0, len(rows))
	for _, r := range rows {
		trees = append(trees, r.Tree)
	}
	data := frozenDataFiles(t, trees)
	readers := readerFiles(t, trees)
	if len(readers) == 0 {
		t.Fatal("no reader file found: the walk is wrong")
	}
	patterns := make([]*regexp.Regexp, len(data))
	for i, d := range data {
		patterns[i] = frozenPathPattern(d)
	}
	voids := voidTexts(t)
	found := map[[2]string]bool{}
	for _, r := range readers {
		text, readErr := os.ReadFile(filepath.Join(repoRoot, filepath.FromSlash(r)))
		if readErr != nil {
			t.Fatalf("%s: %v", r, readErr)
		}
		for i, d := range data {
			// A path is matched only where its last segment is spelt, so a file without it is
			// passed over before the pattern, which is far slower, is run.
			if !bytes.Contains(text, []byte(path.Base(d))) || !patterns[i].Match(text) {
				continue
			}
			found[[2]string{r, d}] = true
			if !excused(r, d, voids) {
				t.Errorf("%s reads %s, which is under a tree moved to its own repository (%s): move the file to a home this repository owns, with every reader (issue #677)", r, d, TablePath)
			}
		}
	}
	for _, m := range mentions {
		if !found[[2]string{m.reader, m.frozen}] {
			t.Errorf("the mention of %s in %s is listed but no longer found: remove it from mentions", m.frozen, m.reader)
		}
	}
	t.Logf("%d data files under frozen trees, %d reader files searched, %d mentions excused", len(data), len(readers), len(mentions))
}

// voidTexts is the content of every file a mention's voidIn names, read from the checkout.
func voidTexts(t *testing.T) map[string][]byte {
	t.Helper()
	out := map[string][]byte{}
	for _, m := range mentions {
		for _, v := range m.voidIn {
			body, err := os.ReadFile(filepath.Join(repoRoot, filepath.FromSlash(v)))
			if err != nil {
				t.Fatalf("%s: %v", v, err)
			}
			out[v] = body
		}
	}
	return out
}
