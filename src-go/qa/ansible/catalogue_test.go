package ansible

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// The defence of issue #659 (Plan 00292, Defence Before Fix). The class: a list of the gate's
// checks written apart from the checks the scan can report, which can leave one out or keep one
// that is gone, so a reader of the gate's pass line, help or report cannot tell a check ran.
// These tests read the package's own source for every check the scan can report and hold each
// list a reader sees to name every one of them.

// errorLabel is a stdout violation label written as a literal, "  ERROR (<label>): ".
var errorLabel = regexp.MustCompile(`^  ERROR \(([^)]+)\): $`)

// countedList is a comment that counts the checks or rules it says the code runs.
var countedList = regexp.MustCompile(`(?i)\b(one|two|three|four|five|six|seven|eight|nine|ten|eleven|twelve|[0-9]+) (play-ux )?(checks|rules)\b`)

// packageSource is every non-test Go file of this package, parsed with its comments.
func packageSource(t *testing.T) (*token.FileSet, []*ast.File) {
	t.Helper()
	names, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	var files []*ast.File
	for _, name := range names {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		info, err := os.Lstat(name)
		if err != nil {
			t.Fatal(err)
		}
		if !info.Mode().IsRegular() {
			t.Fatalf("%s is not a regular file", name)
		}
		src, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		file, err := parser.ParseFile(fset, name, src, parser.ParseComments)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, file)
	}
	if len(files) == 0 {
		t.Fatal("no source file of the package was found")
	}
	return fset, files
}

// sourceCheckIDs is every check the source can report: the value of each string constant whose
// name starts with "rule", and the label of each stdout violation line written as a literal.
func sourceCheckIDs(t *testing.T) []string {
	t.Helper()
	_, files := packageSource(t)
	var ids []string
	for _, file := range files {
		ast.Inspect(file, func(n ast.Node) bool {
			for _, id := range checkIDsOf(n) {
				if !slices.Contains(ids, id) {
					ids = append(ids, id)
				}
			}
			return true
		})
	}
	if len(ids) < 20 {
		t.Fatalf("found only %d checks in the source, %q; the reading of the source is broken", len(ids), ids)
	}
	return ids
}

// checkIDsOf is the checks one node declares: a rule constant's value, or a literal violation
// line's label.
func checkIDsOf(n ast.Node) []string {
	switch n := n.(type) {
	case *ast.ValueSpec:
		var ids []string
		for i, name := range n.Names {
			if value, ok := stringValue(valueAt(n, i)); ok && strings.HasPrefix(name.Name, "rule") {
				ids = append(ids, value)
			}
		}
		return ids
	case *ast.BasicLit:
		if value, ok := stringValue(n); ok {
			if m := errorLabel.FindStringSubmatch(value); m != nil {
				return []string{m[1]}
			}
		}
	}
	return nil
}

// stringValue is the value of a string literal.
func stringValue(n ast.Node) (string, bool) {
	lit, ok := n.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return "", false
	}
	value, err := strconv.Unquote(lit.Value)
	return value, err == nil
}

func valueAt(spec *ast.ValueSpec, i int) ast.Expr {
	if i < len(spec.Values) {
		return spec.Values[i]
	}
	return nil
}

// namesCheck is whether text names the check as a whole word: "scope" is not named by
// "scoped", nor "root-umask" by "root-umask-x".
func namesCheck(text, id string) bool {
	for at := 0; ; {
		i := strings.Index(text[at:], id)
		if i < 0 {
			return false
		}
		start, end := at+i, at+i+len(id)
		if (start == 0 || !checkWordByte(text[start-1])) && (end == len(text) || !checkWordByte(text[end])) {
			return true
		}
		at = start + 1
	}
}

func checkWordByte(b byte) bool {
	return b == '-' || b == '_' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9'
}

func TestThePassLineNamesEveryCheckTheScanCanReport(t *testing.T) {
	pass := Findings{Playbooks: 1}.Summary("/tmp/x.json")[0]
	for _, id := range sourceCheckIDs(t) {
		if !namesCheck(pass, id) {
			t.Errorf("the pass line does not name %q:\n%s", id, pass)
		}
	}
}

func TestTheHelpNamesEveryCheckTheScanCanReport(t *testing.T) {
	for _, id := range sourceCheckIDs(t) {
		if !namesCheck(usageText, id) {
			t.Errorf("--help does not name %q", id)
		}
	}
}

// TestEveryViolationLineIsBuiltFromARuleConstant holds the reading above complete: a label
// written as a literal can be built in a way the reading does not see (a concatenation, a field),
// so every stdout violation line is built by errorLine from a rule constant (or a group constant,
// such as play-ux, whose findings carry their rule in their text), and no other code writes the
// "ERROR (" prefix.
func TestEveryViolationLineIsBuiltFromARuleConstant(t *testing.T) {
	fset, files := packageSource(t)
	for _, file := range files {
		for _, decl := range file.Decls {
			fn, isFunc := decl.(*ast.FuncDecl)
			inErrorLine := isFunc && fn.Name.Name == "errorLine"
			ast.Inspect(decl, func(n ast.Node) bool {
				if fault := violationLineFault(n, inErrorLine); fault != "" {
					t.Errorf("%s: %s", fset.Position(n.Pos()), fault)
				}
				return true
			})
		}
	}
}

// violationLineFault is what is wrong with one node's part in building a violation line: the
// prefix written outside errorLine, or errorLine given something other than a rule constant.
func violationLineFault(n ast.Node, inErrorLine bool) string {
	if value, ok := stringValue(n); ok && strings.Contains(value, "ERROR (") && !inErrorLine {
		return "a violation line's prefix written outside errorLine"
	}
	call, ok := n.(*ast.CallExpr)
	if !ok {
		return ""
	}
	if ident, ok := call.Fun.(*ast.Ident); !ok || ident.Name != "errorLine" {
		return ""
	}
	if len(call.Args) == 0 {
		return "errorLine called with no rule"
	}
	if arg, ok := call.Args[0].(*ast.Ident); !ok || !strings.HasPrefix(arg.Name, "rule") && !strings.HasPrefix(arg.Name, "group") {
		return "errorLine's label is not a rule constant, nor a group constant whose findings name their rule"
	}
	return ""
}

// reportFailures is the error of each failure in a machine report, in order.
func reportFailures(t *testing.T, report string) []string {
	t.Helper()
	var got struct {
		Failures []struct {
			Error string `json:"error"`
		} `json:"failures"`
	}
	if err := json.Unmarshal([]byte(report), &got); err != nil {
		t.Fatalf("the report is not JSON: %v\n%s", err, report)
	}
	errs := make([]string, 0, len(got.Failures))
	for _, f := range got.Failures {
		errs = append(errs, f.Error)
	}
	return errs
}

func TestNoCommentCountsTheChecks(t *testing.T) {
	fset, files := packageSource(t)
	for _, file := range files {
		for _, group := range file.Comments {
			if m := countedList.FindString(group.Text()); m != "" {
				t.Errorf("%s: a comment counts the checks (%q); name the catalogue instead, which no count can fall behind", fset.Position(group.Pos()), m)
			}
		}
	}
}

// gateRow is the qa-ansible row of CLAUDE/QA.md's gate table.
var gateRow = regexp.MustCompile("(?m)^\\| `qa-ansible\\.bash` .*$")

// TestTheQADocNamesEveryCheckTheScanCanReport holds the gate's row in CLAUDE/QA.md, the list a
// reader goes to for what the gate checks, to name every check by the ID it reports under.
func TestTheQADocNamesEveryCheckTheScanCanReport(t *testing.T) {
	doc, err := os.ReadFile(filepath.Join("..", "..", "..", "CLAUDE", "QA.md"))
	if err != nil {
		t.Fatal(err)
	}
	row := gateRow.FindString(string(doc))
	if row == "" {
		t.Fatal("CLAUDE/QA.md has no qa-ansible.bash gate row")
	}
	for _, id := range sourceCheckIDs(t) {
		if !namesCheck(row, id) {
			t.Errorf("CLAUDE/QA.md's qa-ansible.bash row does not name %q", id)
		}
	}
}

// moduleDocParagraph is src-go/CLAUDE.md's paragraph on this gate.
var moduleDocParagraph = regexp.MustCompile("(?m)^`qa/ansible` \\+ `qa/cmd/qa-ansible`[^\n]*(\n[^\n]+)*")

// gateDoc is the text of one place that describes the gate: a file, or src-go/CLAUDE.md's
// paragraph on it.
func gateDoc(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(path) != "CLAUDE.md" {
		return string(data)
	}
	paragraph := moduleDocParagraph.FindString(string(data))
	if paragraph == "" {
		t.Fatalf("%s has no paragraph on qa/ansible", path)
	}
	return paragraph
}

// TestNoGateDocListsSomeOfTheChecks holds the command's source, the wrapper and src-go/CLAUDE.md's
// paragraph, the other places that describe the gate, to name every check or none (pointing at
// --help), never a part list, and never to count them.
func TestNoGateDocListsSomeOfTheChecks(t *testing.T) {
	ids := sourceCheckIDs(t)
	for _, path := range []string{
		filepath.Join("..", "cmd", "qa-ansible", "main.go"),
		filepath.Join("..", "..", "..", "scripts", "qa-ansible.bash"),
		filepath.Join("..", "..", "CLAUDE.md"),
	} {
		text := gateDoc(t, path)
		var named []string
		for _, id := range ids {
			if namesCheck(text, id) {
				named = append(named, id)
			}
		}
		if len(named) > 0 && len(named) < len(ids) {
			t.Errorf("%s names %d of the %d checks (%s); name none and point at qa-ansible --help", path, len(named), len(ids), strings.Join(named, ", "))
		}
		if m := countedList.FindString(text); m != "" {
			t.Errorf("%s counts the checks (%q); point at qa-ansible --help instead", path, m)
		}
	}
}

// numberedCheck is a check named by the word check and a number, with an optional letter: a name
// the gate does not have, since its checks are named by the IDs of the catalogue.
var numberedCheck = regexp.MustCompile(`\b[Cc]heck [0-9]+[a-z]?\b`)

// TestNoDocNamesACheckByNumber holds the docs a reader consults for the gate today (the top-level
// CLAUDE/ topic files, docs/, src-go/CLAUDE.md) and this package's own source, tests included,
// never to name one of the gate's checks by a number: the gate keeps no numbered list, so the
// reader cannot find the check a number means. A doc's line counts when it
// names the gate; the package's every line does.
func TestNoDocNamesACheckByNumber(t *testing.T) {
	repo := filepath.Join("..", "..", "..")
	var docs []string
	for _, pattern := range []string{
		filepath.Join(repo, "CLAUDE", "*.md"),
		filepath.Join(repo, "docs", "*.md"),
		filepath.Join(repo, "docs", "*", "*.md"),
		filepath.Join(repo, "src-go", "CLAUDE.md"),
	} {
		names, err := filepath.Glob(pattern)
		if err != nil {
			t.Fatal(err)
		}
		docs = append(docs, names...)
	}
	own, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	if len(docs) < 10 || len(own) < 10 {
		t.Fatalf("found %d docs and %d package files; the reading of the tree is broken", len(docs), len(own))
	}
	for _, path := range append(docs, own...) {
		gateOnly := !slices.Contains(own, path)
		for i, line := range strings.Split(readRegular(t, path), "\n") {
			if gateOnly && !strings.Contains(line, "qa-ansible") {
				continue
			}
			if m := numberedCheck.FindString(line); m != "" {
				t.Errorf("%s:%d names a check by number (%q); name it by its catalogue ID", path, i+1, m)
			}
		}
	}
}

// readRegular is the text of a regular file.
func readRegular(t *testing.T, path string) string {
	t.Helper()
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	if !info.Mode().IsRegular() {
		t.Fatalf("%s is not a regular file", path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// TestEachFailureInTheReportNamesItsOwnCheck runs every check over one tree and holds each
// failure of the machine report to start with the check its stdout line names: a play-UX
// finding's rule, any other finding's label.
func TestEachFailureInTheReportNamesItsOwnCheck(t *testing.T) {
	files := cleanTree()
	files["tasks/ff.yml"] = "  failed_when: false\n"
	files["vars/sr.yml"] = "foo: \"{{ foo | default(1) }}\"\n"
	files["environment/e.yml"] = "x: ansible_env\n"
	files["roles/r/rd.yml"] = "p: /run/user/1000\n"
	files["tasks/rb.yml"] = "v: >-\n  {{ s | regex_search('a(b)', '\\\\1') }}\n"
	files["tasks/re.yml"] = "v: >-\n  {{ s | regex_search('\\\\d') }}\n"
	files["tasks/rc.yml"] = "- command: fc-cache -f\n  changed_when: false\n"
	files["tasks/ac.yml"] = "- ansible.builtin.command:\n    cmd: systemd-tmpfiles --create\n  changed_when: true\n"
	files["playbooks/b.yml"] = playbookShebang + "\n- hosts: all\n"
	root := writeTree(t, files)
	chmodX(t, root, "playbooks/a.yml")
	res := runIn(t, root)
	var want []string
	for line := range strings.SplitSeq(res.out, "\n") {
		label, rest, ok := strings.Cut(strings.TrimPrefix(line, "  ERROR ("), "): ")
		if !ok || !strings.HasPrefix(line, "  ERROR (") {
			continue
		}
		if m := findingRule.FindStringSubmatch(rest); label == "play-ux" && m != nil {
			label = m[1]
		}
		want = append(want, label)
	}
	failures := reportFailures(t, res.report)
	if len(failures) != len(want) || !slices.Contains(want, "command-always-changed") || !slices.Contains(want, "guessed uid in a runtime path") || !slices.Contains(want, "audience") {
		t.Fatalf("stdout checks %q, %d report failures\n%s", want, len(failures), res.out)
	}
	for i, failure := range failures {
		if !strings.HasPrefix(failure, want[i]+": ") {
			t.Errorf("failure %d of the report is %q, not named %q as its stdout line is", i, failure, want[i])
		}
	}
}
