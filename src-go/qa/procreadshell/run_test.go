package procreadshell

import (
	"errors"
	"io/fs"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

const (
	bad  = `cat "/proc/$pid/stat"`
	good = `cat "/proc/$pid/stat" || exit 1`
)

// world is a fake tree, with what the shared discovery would list of it, and the streams.
type world struct {
	files    map[string]string
	listErr  error
	out, err strings.Builder
}

func newWorld(files map[string]string) *world {
	all := map[string]string{
		flaggedPath:            "#!/usr/bin/env bash\n" + bad + " # finding\n",
		cleanPath:              "#!/usr/bin/env bash\n" + good + "\n",
		"scripts/qa-trees.tsv": "shell\t.claude/skills\npython\t.venv\n",
		"scripts/tool.bash":    "#!/usr/bin/env bash\n" + good + "\n",
	}
	for rel, text := range files {
		if text == "" {
			delete(all, rel)
			continue
		}
		all[rel] = text
	}
	return &world{files: all}
}

// list answers as the discovery does: by name, and only the tracked list holds excluded trees.
func (w *world) list(_, name string) ([]string, error) {
	kinds := map[string][]string{"shell": {".bash", ".sh"}, "yaml": {".yml"}, "tracked-files": {""}}
	var rels []string
	for rel := range w.files {
		listed := slices.ContainsFunc(kinds[name], func(ext string) bool { return strings.HasSuffix(rel, ext) })
		if listed && (name == "tracked-files" || !strings.HasPrefix(rel, ".claude/skills/")) {
			rels = append(rels, rel)
		}
	}
	slices.Sort(rels)
	return rels, w.listErr
}

func (w *world) run(args ...string) ExitCode {
	mem := fstest.MapFS{}
	for rel, text := range w.files {
		mem[rel] = &fstest.MapFile{Data: []byte(text)}
	}
	return Main(args, Env{
		Stdout: &w.out, Stderr: &w.err, Cwd: "/repo",
		Resolve: func(p string) (string, error) { return p, nil },
		Open:    func(string) fs.FS { return mem },
		List:    w.list,
	})
}

func (w *world) want(t *testing.T, code, got ExitCode, parts ...string) {
	t.Helper()
	all := w.out.String() + w.err.String()
	if got != code {
		t.Fatalf("exit %d, want %d:\n%s", got, code, all)
	}
	for _, part := range parts {
		if !strings.Contains(all, part) {
			t.Errorf("output lacks %q:\n%s", part, all)
		}
	}
}

func TestHelpAndUsageErrors(t *testing.T) {
	t.Parallel()
	w := newWorld(nil)
	w.want(t, ExitOK, w.run("--help"), "usage: qa-proc-read-shell")
	w = newWorld(nil)
	w.want(t, ExitCannotRun, w.run("--nope"), "ERROR: unknown argument '--nope'", "usage:")
	w = newWorld(nil)
	w.want(t, ExitCannotRun, w.run("--root"), "ERROR: ")
}

func TestACleanTreePasses(t *testing.T) {
	t.Parallel()
	w := newWorld(map[string]string{"playbooks/a.yml": "- shell: " + good + "\n"})
	w.want(t, ExitOK, w.run(), "passed: 2 failed: 0\n")
}

func TestEveryKindOfFileIsJudgedAtItsOwnLine(t *testing.T) {
	t.Parallel()
	w := newWorld(map[string]string{
		"scripts/bad.bash":   "#!/usr/bin/env bash\n" + bad + "\n" + bad + "\n",
		"files/run.sh.j2":    "#!/usr/bin/env bash\necho {{ v }}\n" + bad + "\n",
		"files/note.conf.j2": bad + "\n",
		"playbooks/a.yml":    "- hosts: all\n  tasks:\n    - shell: |\n        set -e\n        " + bad + "\n",
		"vars/a.yml":         "- shell: " + bad + "\n",
	})
	w.want(t, ExitFailed, w.run(), strings.Join([]string{
		"files/run.sh.j2:3: proc-read-ends-with-process",
		"playbooks/a.yml:5: proc-read-ends-with-process",
		"scripts/bad.bash:2: proc-read-ends-with-process",
		"scripts/bad.bash:3: proc-read-ends-with-process",
		"",
	}, "\n"), "4 finding(s) in 3 file(s)", "failed: 3\n")
	if strings.Contains(w.err.String(), "note.conf.j2") || strings.Contains(w.err.String(), "vars/a.yml") {
		t.Errorf("a text that is no script was judged:\n%s", w.err.String())
	}
}

func TestAnExcludedTreeIsNotJudged(t *testing.T) {
	t.Parallel()
	w := newWorld(map[string]string{".claude/skills/a.sh.j2": bad + "\n", ".claude/skills/a.bash": bad + "\n"})
	w.want(t, ExitOK, w.run(), "passed: 1 failed: 0\n")
}

func TestAScriptThatDoesNotParseStopsTheRun(t *testing.T) {
	t.Parallel()
	for rel, text := range map[string]string{
		"scripts/broken.bash": "if then\n", "files/broken.sh.j2": "if then\n",
		"playbooks/broken.yml": "- a: [\n", "tasks/broken.yml": "- shell: if then\n",
	} {
		w := newWorld(map[string]string{rel: text})
		w.want(t, ExitCannotRun, w.run(), "ERROR: "+rel)
	}
}

func TestARuleThatFailsItsFixtureIsExitOne(t *testing.T) {
	t.Parallel()
	for rel, text := range map[string]string{flaggedPath: good + " # finding\n", cleanPath: bad + "\n"} {
		w := newWorld(map[string]string{rel: text})
		w.want(t, ExitFailed, w.run(), "the rule failed its fixture "+rel)
	}
	w := newWorld(map[string]string{flaggedPath: good + "\n"})
	w.want(t, ExitFailed, w.run(), "the rule failed its fixture "+flaggedPath)
	w = newWorld(map[string]string{flaggedPath: ""})
	w.want(t, ExitCannotRun, w.run(), "ERROR: ")
	w = newWorld(map[string]string{cleanPath: "if then\n"})
	w.want(t, ExitCannotRun, w.run(), "ERROR: "+cleanPath)
}

func TestARunThatCouldNotLookIsExitTwo(t *testing.T) {
	t.Parallel()
	w := newWorld(nil)
	w.listErr = errors.New("no git")
	w.want(t, ExitCannotRun, w.run(), "ERROR: no git")
	w = newWorld(map[string]string{"scripts/tool.bash": ""})
	w.want(t, ExitCannotRun, w.run(), "nothing was checked")
}
