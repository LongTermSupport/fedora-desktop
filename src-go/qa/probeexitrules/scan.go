package probeexitrules

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/discovery"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/probeexit"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/proc"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/qatrees"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/semgrepreport"
)

// playDirs hold the YAML whose scripts the rule judges: plays, task files and roles.
var playDirs = []string{"playbooks/", "tasks/", "roles/"}

// vendoredRoles are roles another project wrote.
const vendoredRoles = "roles/vendor/"

// requireSemgrep is that semgrep runs at all.
func (g *gate) requireSemgrep(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, versionTimeout)
	defer cancel()
	res, err := g.runTool(ctx, versionTimeout, "semgrep", "--version")
	switch {
	case errors.Is(err, exec.ErrNotFound):
		return errors.New("semgrep not found: run ./playbooks/imports/play-python.yml (it installs the pinned semgrep; do not install it by hand)")
	case err != nil:
		return fmt.Errorf("semgrep --version could not run: %w", err)
	case res.Code != 0:
		return fmt.Errorf("semgrep --version exited %d: %s", res.Code, strings.TrimSpace(res.Stderr))
	}
	return nil
}

// proveRules runs each half of the rule against its fixtures: the semgrep rule against its
// annotated Python, the shell rule against the lines its flagged fixture marks and its clean
// fixture, which it must pass whole. A rule that silently stops matching fails the run.
func (g *gate) proveRules(ctx context.Context) error {
	if _, err := g.readFile(rulesPath); err != nil {
		return err
	}
	if _, err := g.readFile(pyFixturePath); err != nil {
		return err
	}
	test := semgrepreport.SelfTest{Rules: g.path(rulesPath), Fixture: g.path(pyFixturePath), Name: pyFixturePath}
	err := test.Prove(func(argv []string) (proc.Result, error) {
		ctx, cancel := context.WithTimeout(ctx, semgrepTimeout)
		defer cancel()
		return g.runTool(ctx, semgrepTimeout, argv...)
	})
	if fe, ok := errors.AsType[*semgrepreport.FixtureError](err); ok {
		return failed("%s failed its fixture %s:\n    %s", rulesPath, pyFixturePath, strings.Join(fe.Problems, "\n    "))
	}
	if err != nil {
		return err
	}
	for _, fixture := range []string{flaggedPath, cleanPath} {
		data, err := g.readFile(fixture)
		if err != nil {
			return err
		}
		found, err := probeexit.Findings(string(data))
		if err != nil {
			return fmt.Errorf("the shell rule cannot read its fixture %s: %w", fixture, err)
		}
		got := make([]int, 0, len(found))
		for _, f := range found {
			got = append(got, f.Line)
		}
		marks := probeexit.FixtureMarks(string(data))
		if (fixture == flaggedPath && len(marks) == 0) || !slices.Equal(marks, got) {
			return failed("the shell rule failed its fixture %s: the fixture marks lines %v, the rule reports %v", fixture, marks, got)
		}
	}
	return nil
}

// fileSets is the files to judge, by how each is read.
type fileSets struct{ py, sh, tmpl, yaml []string }

func (s fileSets) count() int { return len(s.py) + len(s.sh) + len(s.tmpl) + len(s.yaml) }

// files is the files to judge: those named, else every tracked one of each kind.
func (g *gate) files(paths []string) (fileSets, error) {
	trees, err := qatrees.Load(os.DirFS(g.root))
	if err != nil {
		return fileSets{}, err
	}
	if len(paths) > 0 {
		return g.classify(paths, trees)
	}
	var sets fileSets
	if sets.py, err = g.discover("tracked-python"); err != nil {
		return fileSets{}, err
	}
	sets.py = slices.DeleteFunc(sets.py, func(rel string) bool { return strings.HasPrefix(rel, semgrepTree) })
	if sets.sh, err = g.discover("tracked-shell"); err != nil {
		return fileSets{}, err
	}
	sets.sh = slices.DeleteFunc(sets.sh, func(rel string) bool { return strings.HasPrefix(rel, shFixtureTree) })
	tracked, err := g.discover("tracked-files")
	if err != nil {
		return fileSets{}, err
	}
	for _, rel := range tracked {
		if err := g.addTracked(&sets, rel, trees); err != nil {
			return fileSets{}, err
		}
	}
	sets = sets.without(isOwnedElsewhere)
	if len(sets.py) == 0 || len(sets.sh) == 0 {
		return fileSets{}, fmt.Errorf("discovery found %d Python and %d shell files; nothing would be checked", len(sets.py), len(sets.sh))
	}
	return sets, nil
}

// addTracked adds a tracked file that is a shell template or a play's YAML.
func (g *gate) addTracked(sets *fileSets, rel string, trees qatrees.Table) error {
	isTemplate, isPlay := path.Ext(rel) == ".j2", isPlayYAML(rel)
	if !isTemplate && !isPlay {
		return nil
	}
	if out, err := trees.ExcludesFile(os.DirFS(g.root), rel); err != nil || out {
		return err
	}
	if isPlay {
		sets.yaml = append(sets.yaml, rel)
		return nil
	}
	shell, err := g.isShellTemplate(rel)
	if shell {
		sets.tmpl = append(sets.tmpl, rel)
	}
	return err
}

func isPlayYAML(rel string) bool {
	ext := path.Ext(rel)
	if ext != ".yml" && ext != ".yaml" || strings.HasPrefix(rel, vendoredRoles) {
		return false
	}
	return slices.ContainsFunc(playDirs, func(dir string) bool { return strings.HasPrefix(rel, dir) })
}

func isOwnedElsewhere(rel string) bool {
	under := func(dir string) bool { return strings.HasPrefix(rel, dir) }
	return slices.ContainsFunc(ownedElsewhere, under) && !slices.ContainsFunc(ownedHere, under)
}

func (s fileSets) without(drop func(string) bool) fileSets {
	return fileSets{
		py: slices.DeleteFunc(s.py, drop), sh: slices.DeleteFunc(s.sh, drop),
		tmpl: slices.DeleteFunc(s.tmpl, drop), yaml: slices.DeleteFunc(s.yaml, drop),
	}
}

// isShellTemplate is a .j2 file that renders a shell script: by name, else by its shebang.
func (g *gate) isShellTemplate(rel string) (bool, error) {
	base := strings.TrimSuffix(rel, ".j2")
	if ext := path.Ext(base); ext == ".bash" || ext == ".sh" {
		return true, nil
	}
	data, err := g.readFile(rel)
	if err != nil {
		return false, err
	}
	return discovery.ShellShebang(string(bytes.SplitN(data, []byte("\n"), 2)[0])), nil
}

// discover asks the shared discovery for one list.
func (g *gate) discover(list string) ([]string, error) {
	var out, errs bytes.Buffer
	env := discovery.Env{Stdout: &out, Stderr: &errs, Cwd: g.root, Runner: g.env.Runner}
	if code := discovery.Main([]string{flagRoot, g.root, flagScripts, g.scripts, list}, env); code != discovery.ExitOK {
		return nil, errors.New(strings.TrimPrefix(strings.TrimSpace(errs.String()), "ERROR: "))
	}
	var files []string
	for rel := range strings.SplitSeq(out.String(), "\x00") {
		if rel != "" {
			files = append(files, rel)
		}
	}
	return files, nil
}

// classify sorts named files by how each is read: Python by name or shebang, YAML by name, a
// template only when it renders shell, anything else as shell. A file under an excluded tree,
// or in a tree another repository owns, is not judged.
func (g *gate) classify(paths []string, trees qatrees.Table) (fileSets, error) {
	var sets fileSets
	seen := map[string]bool{}
	for _, named := range paths {
		rel, err := g.relative(named)
		if err != nil {
			return fileSets{}, err
		}
		if seen[rel] || isOwnedElsewhere(rel) {
			continue
		}
		seen[rel] = true
		data, err := g.readFile(rel)
		if err != nil {
			return fileSets{}, err
		}
		if out, err := trees.ExcludesFile(os.DirFS(g.root), rel); err != nil || out {
			if err != nil {
				return fileSets{}, err
			}
			continue
		}
		if err := g.place(&sets, rel, data); err != nil {
			return fileSets{}, err
		}
	}
	return sets, nil
}

func (g *gate) place(sets *fileSets, rel string, data []byte) error {
	first := string(bytes.SplitN(data, []byte("\n"), 2)[0])
	switch ext := path.Ext(rel); {
	case ext == ".py" || discovery.PythonShebang(first):
		sets.py = append(sets.py, rel)
	case ext == ".yml" || ext == ".yaml":
		sets.yaml = append(sets.yaml, rel)
	case ext == ".j2":
		shell, err := g.isShellTemplate(rel)
		if shell {
			sets.tmpl = append(sets.tmpl, rel)
		}
		return err
	default:
		sets.sh = append(sets.sh, rel)
	}
	return nil
}

// relative is a named file as the repository names it; one outside the root is refused.
func (g *gate) relative(p string) (string, error) {
	rel := p
	if filepath.IsAbs(p) {
		var err error
		if rel, err = filepath.Rel(g.root, p); err != nil {
			return "", fmt.Errorf("%s is outside the repository root", p)
		}
	}
	rel = filepath.ToSlash(filepath.Clean(rel))
	if rel == ".." || strings.HasPrefix(rel, "../") {
		return "", fmt.Errorf("%s is outside the repository root", p)
	}
	return rel, nil
}

// finding is one site the rule reports.
type finding struct {
	path, rule, detail string
	line               int
}

func (f finding) String() string {
	s := fmt.Sprintf("%s:%d: %s", f.path, f.line, f.rule)
	if f.detail != "" {
		s += " (" + f.detail + ")"
	}
	return s
}

// scan judges every set.
func (g *gate) scan(ctx context.Context, sets fileSets) ([]finding, error) {
	var found []finding
	if len(sets.py) > 0 {
		pyFound, err := g.scanPython(ctx, sets.py)
		if err != nil {
			return nil, err
		}
		found = append(found, pyFound...)
	}
	judges := []struct {
		files []string
		judge func(rel string, data []byte) ([]probeexit.Finding, error)
	}{
		{sets.sh, func(_ string, data []byte) ([]probeexit.Finding, error) { return probeexit.Findings(string(data)) }},
		{sets.tmpl, func(_ string, data []byte) ([]probeexit.Finding, error) {
			return probeexit.FindingsInTemplate(string(data))
		}},
		{sets.yaml, playFindings},
	}
	for _, j := range judges {
		for _, rel := range j.files {
			data, err := g.readFile(rel)
			if err != nil {
				return nil, err
			}
			sites, err := j.judge(rel, data)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", rel, err)
			}
			for _, s := range sites {
				found = append(found, finding{path: rel, line: s.Line, rule: ShellRuleID, detail: s.Form + " " + s.Probe})
			}
		}
	}
	return found, nil
}

// scanPython hands the files to semgrep and refuses a pass over any it did not read.
func (g *gate) scanPython(ctx context.Context, py []string) ([]finding, error) {
	argv := slices.Concat([]string{
		"semgrep", "--metrics=off", "--disable-version-check", "--config", g.path(rulesPath),
		"--no-rewrite-rule-ids", "--scan-unknown-extensions", "--json", semgrepreport.TimeoutFlag, "--quiet",
	}, py)
	ctx, cancel := context.WithTimeout(ctx, semgrepTimeout)
	defer cancel()
	res, err := g.runTool(ctx, semgrepTimeout, argv...)
	if err != nil {
		return nil, err
	}
	if exitErr := semgrepreport.ExitError(res.Code, res.Stdout, res.Stderr); exitErr != nil {
		return nil, fmt.Errorf("semgrep failed on the Python files:\n%s", g.scrub(exitErr.Error()))
	}
	if strings.TrimSpace(res.Stdout) == "" {
		return nil, fmt.Errorf("semgrep wrote no report on the Python files (exit %d):\n%s", res.Code, g.scrub(strings.TrimSpace(res.Stderr)))
	}
	report, err := semgrepreport.Decode(res.Stdout)
	if err != nil {
		return nil, err
	}
	if err := report.Judge("Python", py); err != nil {
		return nil, err
	}
	found := make([]finding, 0, len(report.Results))
	for _, r := range report.Results {
		found = append(found, finding{path: semgrepreport.Tidy(r.Path), line: r.Start.Line, rule: r.Rule()})
	}
	return found, nil
}

// finish prints the verdict: the coverage line, the findings sorted without duplicates, and the
// counts the qa-all reader matches.
func (g *gate) finish(sets fileSets, found []finding) ExitCode {
	g.out.Line(fmt.Sprintf("scanned: %d Python file(s) with semgrep, %d shell file(s), %d shell template(s) and %d YAML file(s) with the shell rule",
		len(sets.py), len(sets.sh), len(sets.tmpl), len(sets.yaml)))
	lines := make([]string, 0, len(found))
	files := map[string]bool{}
	for _, f := range found {
		lines = append(lines, f.String())
		files[f.path] = true
	}
	slices.Sort(lines)
	lines = slices.Compact(lines)
	scanned := sets.count()
	if len(lines) == 0 {
		g.out.Line(fmt.Sprintf("passed: %d failed: 0", scanned))
		return ExitOK
	}
	g.out.Line(strings.Join(lines, "\n"))
	g.out.Line(fmt.Sprintf("probe-exit rule: %d finding(s) in %d file(s). See CLAUDE/QA.md \"%s\".", len(lines), len(files), ShellRuleID))
	g.out.Line(fmt.Sprintf("passed: %d failed: %d", scanned-len(files), len(files)))
	return ExitFailed
}
