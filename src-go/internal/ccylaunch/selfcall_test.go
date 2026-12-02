package ccylaunch

import (
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// Issue #478, Defence Before Fix: the bash launcher asks the front beside it
// ("$SCRIPT_DIR/claude-yolo" --<flag>). Run by its source path, that sibling is the bash
// launcher itself, and a front flag the bash does not refuse starts the same launch again in
// a child, which asks again: a fork chain with no bound (the 1 Dec container OOM). So the bash
// refuses every flag the front answers, every mention of the front's path is read and every
// flag it asks the front with is one of those.

// frontRefusal is the bash launcher's refusal of a flag the Go front answers.
const frontRefusal = `is answered by the Go front`

var (
	refusedFlag = regexp.MustCompile(`"\$1" = "(--[a-z0-9-]+)"`)
	frontCall   = regexp.MustCompile(`"\$SCRIPT_DIR/claude-yolo" (--[a-z0-9-]+)`)
)

// refusedFrontFlags are the flags of every `if` block of the launcher whose body is a front
// refusal.
func refusedFrontFlags(t *testing.T, launcher string) []string {
	t.Helper()
	var flags []string
	for from := 0; ; {
		at := strings.Index(launcher[from:], frontRefusal)
		if at < 0 {
			break
		}
		at += from
		start := strings.LastIndex(launcher[:at], "\nif ")
		if start < 0 {
			t.Fatal("a front refusal is not inside an if block")
		}
		for _, m := range refusedFlag.FindAllStringSubmatch(launcher[start:at], -1) {
			flags = append(flags, m[1])
		}
		from = at + len(frontRefusal)
	}
	if len(flags) == 0 {
		t.Fatal("the launcher refuses no flag the front answers")
	}
	slices.Sort(flags)
	return slices.Compact(flags)
}

// frontScan is what scanFront read of the mentions of the front's path in one text.
type frontScan struct {
	flags  []string       // the literal flag of each call of the front
	forms  map[string]int // each mention, by its form
	unread []string       // the mentions in no form this scan reads
}

var (
	// frontPath is any spelling of the front's path; scanFront reads each in its form.
	frontPath    = regexp.MustCompile(`\$\{?SCRIPT_DIR\}?/claude-yolo`)
	continuation = regexp.MustCompile(`[ \t]*\\\n[ \t]*`)
	quotedCall   = regexp.MustCompile(`^"\$SCRIPT_DIR/claude-yolo" (--[a-z0-9-]+)(?:[\s)]|$)`)
)

const (
	quotedFront = `"$SCRIPT_DIR/claude-yolo"`
	selfGuard   = `[ "$SCRIPT_DIR/claude-yolo" -ef "${BASH_SOURCE[0]}" ]`
	realpathOf  = `realpath -e -- "$SCRIPT_DIR/claude-yolo")`
)

// scanFront reads every mention of the front's path in text: a call with a literal flag, a
// comment, a print_error message, the self-guard or the realpath comparison. Any other
// mention is unread, so a new way of calling the front cannot pass unseen.
func scanFront(text string) frontScan {
	s := frontScan{forms: map[string]int{}}
	text = strings.ReplaceAll(text, "${SCRIPT_DIR}", "$SCRIPT_DIR")
	text = continuation.ReplaceAllString(text, " ")
	for _, line := range strings.Split(text, "\n") {
		for _, loc := range frontPath.FindAllStringIndex(line, -1) {
			form, flag := frontForm(line, loc[0])
			switch {
			case form == "":
				s.unread = append(s.unread, strings.TrimSpace(line))
			case flag != "":
				s.flags = append(s.flags, flag)
				s.forms[form]++
			default:
				s.forms[form]++
			}
		}
	}
	return s
}

// frontForm is the form of the mention at i in line, and the flag of a call; "" when unread.
// shellQuoting reads the text before a mention as the shell would, as far as this scan needs:
// whether a comment began in it (a # outside quotes, at the start or after a blank), and where
// the double-quoted string the mention sits in opened (-1 when it sits in none).
func shellQuoting(before string) (comment bool, open int) {
	open = -1
	single := false
	for k := 0; k < len(before); k++ {
		c := before[k]
		switch {
		case single:
			single = c != '\''
		case open >= 0 && c == '\\':
			k++
		case open >= 0:
			if c == '"' {
				open = -1
			}
		case c == '\'':
			single = true
		case c == '"':
			open = k
		case c == '#' && (k == 0 || before[k-1] == ' ' || before[k-1] == '\t'):
			return true, -1
		}
	}
	return false, open
}

func frontForm(line string, i int) (form, flag string) {
	before := line[:i]
	comment, open := shellQuoting(before)
	if comment {
		return "comment", ""
	}
	if !strings.HasSuffix(before, `"`) {
		if open >= 0 && strings.HasSuffix(before[:open], "print_error ") {
			return "message", ""
		}
		return "", ""
	}
	at := line[i-1:]
	if m := quotedCall.FindStringSubmatch(at); m != nil {
		return "call", m[1]
	}
	if j := strings.LastIndex(before, "[ "); j >= 0 && strings.HasPrefix(line[j:], selfGuard) {
		return "self-guard", ""
	}
	if j := strings.LastIndex(before, "realpath "); j >= 0 && strings.HasPrefix(line[j:], realpathOf) {
		return "realpath", ""
	}
	return "", ""
}

// frontAnswered is every flag the front answers before or instead of the bash, read from
// front.go's ownFlag.
func frontAnswered(t *testing.T) []string {
	t.Helper()
	return answeredBy(t, checkoutFile(t, "src-go/internal/ccylaunch/front.go"), packageConsts(t))
}

// unrefused are the flags of answered the bash does not refuse.
func unrefused(answered, refused []string) []string {
	var out []string
	for _, flag := range answered {
		if !slices.Contains(refused, flag) {
			out = append(out, flag)
		}
	}
	return out
}

func TestScanFrontReadsEveryForm(t *testing.T) {
	text := `# the sibling front ($SCRIPT_DIR/claude-yolo) answers it
x=$("$SCRIPT_DIR/claude-yolo" --checkout-file "$PWD" read f) || exit 1
"${SCRIPT_DIR}/claude-yolo" --env-local-copy "$PWD" "$tmp"
"$SCRIPT_DIR/claude-yolo" \
    --checkout-files "$PWD" gitignore
print_error "ccy $1 is answered by the Go front, $SCRIPT_DIR/claude-yolo; run it"
if [ "$SCRIPT_DIR/claude-yolo" -ef "${BASH_SOURCE[0]}" ]; then
[ "$(realpath -e -- "$CCY_LAUNCHER_FRONT")" = "$(realpath -e -- "$SCRIPT_DIR/claude-yolo")" ]
`
	s := scanFront(text)
	if want := []string{"--checkout-file", "--env-local-copy", "--checkout-files"}; !slices.Equal(s.flags, want) {
		t.Errorf("flags %v, want %v", s.flags, want)
	}
	want := map[string]int{"call": 3, "comment": 1, "message": 1, "self-guard": 1, "realpath": 1}
	if !maps.Equal(s.forms, want) {
		t.Errorf("forms %v, want %v", s.forms, want)
	}
	if len(s.unread) != 0 {
		t.Errorf("unread %q", s.unread)
	}
}

func TestScanFrontRefusesAFormItCannotRead(t *testing.T) {
	for name, text := range map[string]string{
		"through a variable":                 "front=\"$SCRIPT_DIR/claude-yolo\"\n\"$front\" --checkout-files \"$PWD\" gitignore\n",
		"a flag not a literal":               "\"$SCRIPT_DIR/claude-yolo\" \"$flag\" \"$PWD\"\n",
		"unquoted":                           "$SCRIPT_DIR/claude-yolo --checkout-files \"$PWD\" gitignore\n",
		"braced, in a test":                  "[ -x \"${SCRIPT_DIR}/claude-yolo\" ] || exit 1\n",
		"after a quoted hash":                "echo \" # \" \"$SCRIPT_DIR/claude-yolo\"\n",
		"after a closed print_error message": "print_error \"x\"; $SCRIPT_DIR/claude-yolo --checkout-files .\n",
	} {
		if s := scanFront(text); len(s.unread) != 1 {
			t.Errorf("%s: unread %q, want the one mention", name, s.unread)
		}
	}
}

func TestTheBashRefusesEveryFlagTheFrontAnswers(t *testing.T) {
	refused := refusedFrontFlags(t, checkoutFile(t, launcherRel))
	for _, flag := range unrefused(frontAnswered(t), refused) {
		t.Errorf("the bash launcher does not refuse %s, which the front answers: run by its source path it would ask itself again without end", flag)
	}
}

func TestAFlagTheFrontAddsGoesRed(t *testing.T) {
	src := checkoutFile(t, "src-go/internal/ccylaunch/front.go")
	added := strings.Replace(src, "\tcase stopFlag:\n", "\tcase stopFlag, addedFlag:\n", 1)
	if added == src {
		t.Fatal("front.go's ownFlag has no `case stopFlag:` to add a flag beside")
	}
	consts := packageConsts(t)
	consts["addedFlag"] = "--added-flag"
	answered := answeredBy(t, added, consts)
	got := unrefused(answered, refusedFrontFlags(t, checkoutFile(t, launcherRel)))
	if !slices.Equal(got, []string{"--added-flag"}) {
		t.Fatalf("a flag ownFlag answers and the bash does not refuse: got %v, want [--added-flag]", got)
	}
}

func TestDeletingTheTokenUsageRefusalGoesRed(t *testing.T) {
	launcher := checkoutFile(t, launcherRel)
	start := strings.Index(launcher, "\nif [ \"$1\" = \""+usageFlag+"\" ]; then\n")
	if start < 0 {
		t.Fatal("the launcher has no refusal of " + usageFlag)
	}
	end := strings.Index(launcher[start+1:], "\nfi\n")
	if end < 0 {
		t.Fatal("the refusal of " + usageFlag + " has no closing fi")
	}
	without := launcher[:start] + launcher[start+1+end+len("\nfi"):]
	got := unrefused(frontAnswered(t), refusedFrontFlags(t, without))
	if !slices.Equal(got, []string{usageFlag}) {
		t.Fatalf("with its refusal deleted: got %v, want [%s]", got, usageFlag)
	}
}

func TestEveryFrontCallUsesARefusedFlag(t *testing.T) {
	refused := refusedFrontFlags(t, checkoutFile(t, launcherRel))
	files := []string{launcherRel}
	libs, err := filepath.Glob(filepath.Join(repoRoot(t), "files", "var", "local", "claude-yolo", "lib", "*.bash"))
	if err != nil {
		t.Fatal(err)
	}
	for _, lib := range libs {
		info, statErr := os.Lstat(lib)
		if statErr != nil {
			t.Fatal(statErr)
		}
		if !info.Mode().IsRegular() {
			t.Errorf("%s is not a regular file", lib)
			continue
		}
		rel, relErr := filepath.Rel(repoRoot(t), lib)
		if relErr != nil {
			t.Fatal(relErr)
		}
		files = append(files, filepath.ToSlash(rel))
	}
	calls := 0
	forms := map[string]int{}
	for _, rel := range files {
		s := scanFront(checkoutFile(t, rel))
		for _, u := range s.unread {
			t.Errorf("%s mentions the front's path in a form this test does not read: %s", rel, u)
		}
		for form, n := range s.forms {
			forms[form] += n
		}
		for _, flag := range s.flags {
			calls++
			if !slices.Contains(refused, flag) {
				t.Errorf("%s asks the front with %s, which the bash launcher does not refuse", rel, flag)
			}
		}
	}
	t.Logf("the front's path: %d calls read, %d forms %v, in %d files", calls, len(forms), forms, len(files))
	if calls == 0 {
		t.Fatal("no call of the front was found: the scan no longer matches the launcher")
	}
}

// The belt: whatever the flag, the bash refuses to run when its sibling claude-yolo is itself,
// before its first question to the front.
func TestTheBashRefusesToBeItsOwnFront(t *testing.T) {
	if why := beltProblem(checkoutFile(t, launcherRel)); why != "" {
		t.Fatal(why)
	}
}

// The belt test judges the guard line itself, not the copy of its test inside the flag
// refusal: moved after check_ccy_gitignore_safety, the guard is refused.
func TestABeltMovedPastTheFirstQuestionGoesRed(t *testing.T) {
	launcher := checkoutFile(t, launcherRel)
	start := strings.Index(launcher, beltLine)
	if start < 0 {
		t.Fatal("the launcher has no guard line")
	}
	end := strings.Index(launcher[start:], "\nfi\n")
	if end < 0 {
		t.Fatal("the guard has no closing fi")
	}
	block := launcher[start+1 : start+end+len("\nfi\n")]
	without := launcher[:start+1] + launcher[start+end+len("\nfi\n"):]
	ask := strings.Index(without, gitignoreCheck)
	if ask < 0 {
		t.Fatal("the launcher has no check_ccy_gitignore_safety call")
	}
	moved := without[:ask+len(gitignoreCheck)] + block + without[ask+len(gitignoreCheck):]
	if beltProblem(moved) == "" {
		t.Fatal("a guard moved after check_ccy_gitignore_safety passed the belt test")
	}
}

const (
	beltLine       = "\nif [ \"$SCRIPT_DIR/claude-yolo\" -ef \"${BASH_SOURCE[0]}\" ]; then\n"
	gitignoreCheck = "\ncheck_ccy_gitignore_safety || exit 1\n"
)

// beltProblem is why the launcher's top-level guard (its own line, at column 0) does not come
// before its first question to the front and before check_ccy_gitignore_safety, or "".
func beltProblem(launcher string) string {
	guard := strings.Index(launcher, beltLine)
	if guard < 0 {
		return "the launcher has no top-level refusal to run as its own front"
	}
	first := frontCall.FindStringIndex(launcher)
	if first == nil {
		return "no call of the front was found"
	}
	if guard > first[0] {
		return "the refusal to run as its own front comes after the first call of the front"
	}
	g := strings.Index(launcher, gitignoreCheck)
	if g < 0 {
		return "the launcher has no check_ccy_gitignore_safety call"
	}
	if guard > g {
		return "the refusal to run as its own front comes after check_ccy_gitignore_safety, which asks the front"
	}
	return ""
}

// packageConsts are the string constants of this package's non-test files, by name.
func packageConsts(t *testing.T) map[string]string {
	t.Helper()
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	consts := map[string]string{}
	fset := token.NewFileSet()
	for _, e := range entries {
		if !e.Type().IsRegular() {
			continue
		}
		if !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		file, parseErr := parser.ParseFile(fset, e.Name(), nil, 0)
		if parseErr != nil {
			t.Fatal(parseErr)
		}
		for _, decl := range file.Decls {
			gen, ok := decl.(*ast.GenDecl)
			if !ok || gen.Tok != token.CONST {
				continue
			}
			for _, spec := range gen.Specs {
				addStringConsts(t, consts, spec)
			}
		}
	}
	return consts
}

func addStringConsts(t *testing.T, consts map[string]string, spec ast.Spec) {
	t.Helper()
	value, ok := spec.(*ast.ValueSpec)
	if !ok {
		return
	}
	for i, name := range value.Names {
		if i >= len(value.Values) {
			continue
		}
		lit, isLit := value.Values[i].(*ast.BasicLit)
		if !isLit || lit.Kind != token.STRING {
			continue
		}
		s, err := strconv.Unquote(lit.Value)
		if err != nil {
			t.Fatal(err)
		}
		consts[name.Name] = s
	}
}

// answeredBy is the flags the front answers itself, read from ownFlag in src: the keys of
// bashQuestions and every flag constant ownFlag names.
func answeredBy(t *testing.T, src string, consts map[string]string) []string {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), "front.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	flags := slices.Collect(maps.Keys(bashQuestions))
	named := 0
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Name.Name != "ownFlag" || fn.Body == nil {
			continue
		}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			if id, isIdent := n.(*ast.Ident); isIdent {
				if v, known := consts[id.Name]; known && strings.HasPrefix(v, "--") {
					flags = append(flags, v)
					named++
				}
			}
			return true
		})
	}
	if named == 0 {
		t.Fatal("front.go's ownFlag names no flag constant: the reading no longer matches the front")
	}
	slices.Sort(flags)
	return slices.Compact(flags)
}
