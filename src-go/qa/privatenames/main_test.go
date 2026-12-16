package privatenames

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/prepush"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/proc"
)

// Every name below is invented: this file is committed to a public repository.
const status = "TEAM\tacme-ops\tshop-front.1+local.podman\ttrust=trusted\n" +
	"ABOUT\t1\tacme-ops\t\"free text that names nobody\"\n" +
	"MEMBER\tacme-ops\tjoseph\thuman\t-\n" +
	"MEMBER\tacme-ops\tzebra-billing.2+local.host\tworker\tstale\n" +
	"MEMBER\tacme-ops\tfedora-desktop.1+local.podman\tcoordinator\tlistening\n" +
	"MEMBER\tacme-ops\tpump.1+local.podman\tworker\tstale\n" +
	"ROOM\tacme-ops\treports\tjoin\t-\n" +
	"TEAM\tdesktop\tfedora-desktop.1+local.podman\ttrust=trusted\n"

func termTexts(terms []Term) string {
	parts := make([]string, 0, len(terms))
	for _, t := range terms {
		parts = append(parts, t.Text)
	}
	return "|" + strings.Join(parts, "|") + "|"
}

func TestDeriveKeepsSpecificNamesAndDropsGenericOnes(t *testing.T) {
	got := termTexts(Derive(Inputs{Status: status, Hostnames: []string{"abc123def456", "x"}, Public: []string{"joseph", "fedora-desktop"}}))
	for _, want := range []string{"acme-ops", "shop-front.1+local.podman", "shop-front.1", "shop-front", "zebra-billing", "abc123def456", "pump.1"} {
		if !strings.Contains(got, "|"+want+"|") {
			t.Errorf("%q is missing from %s", want, got)
		}
	}
	for _, unwanted := range []string{"desktop", "joseph", "x", "acme", "shop", "fedora", "reports", "human", "local", "pump"} {
		if strings.Contains(got, "|"+unwanted+"|") {
			t.Errorf("%q must not be a term: %s", unwanted, got)
		}
	}
}

func TestSpecificRejectsShortAndGenericTerms(t *testing.T) {
	for text, want := range map[string]bool{
		"dev": false, "infra": false, "desktop": false, "dev-infra": false, "test-server": false,
		"workspace": false, "ab.1": false, "zebra-billing": true, "billing": true, "abc123def456": true,
		"dev-zebra": true,
	} {
		if got := Specific(text); got != want {
			t.Errorf("Specific(%q) = %t, want %t", text, got, want)
		}
	}
}

func TestPublicTokensAreNeverTerms(t *testing.T) {
	got := termTexts(Derive(Inputs{Status: status, Public: []string{"ZEBRA-BILLING", "zebra-billing.2+local.host"}}))
	if strings.Contains(got, "|zebra-billing|") || strings.Contains(got, "|zebra-billing.2+local.host|") {
		t.Fatalf("a public token became a term: %s", got)
	}
}

// A seat handle built on a public name (the repository's own) names nothing of an install in its
// project.seat form; the whole handle of a live seat is that seat's real name whatever its site
// is, so it stays a term (issue 645, the owner's rule that seat names never go public).
func TestAWholeHandleOfAPublicNameStaysATermButItsSeatFormDoesNot(t *testing.T) {
	st := "MEMBER\tacme-ops\tfedora-desktop.1+local.podman\tcoordinator\tlistening\n" +
		"MEMBER\tacme-ops\tfedora-desktop.2+local.host\tworker\tstale\n" +
		"MEMBER\tacme-ops\tfedora-desktop.3+zebrahost.podman\tworker\tstale\n"
	got := termTexts(Derive(Inputs{Status: st, Public: []string{"fedora-desktop"}}))
	for _, unwanted := range []string{"fedora-desktop.1", "fedora-desktop.2", "fedora-desktop.3"} {
		if strings.Contains(got, "|"+unwanted+"|") {
			t.Errorf("%q must not be a term: %s", unwanted, got)
		}
	}
	for _, want := range []string{"fedora-desktop.1+local.podman", "fedora-desktop.2+local.host", "fedora-desktop.3+zebrahost.podman"} {
		if !strings.Contains(got, "|"+want+"|") {
			t.Errorf("the whole live handle %q was dropped: %s", want, got)
		}
	}
	stored := []Term{{SourceMember, "fedora-desktop.1"}, {SourceMember, "fedora-desktop.2+local.host"}, {SourceMember, "zebra-billing.2"}}
	if kept := termTexts(withoutPublic(stored, []string{"fedora-desktop"})); kept != "|fedora-desktop.2+local.host|zebra-billing.2|" {
		t.Errorf("the stored seat form of a public name was kept, or a whole handle dropped: %s", kept)
	}
}

func TestListRoundTripsAndRefusesADamagedLine(t *testing.T) {
	in := []Term{{SourceTeam, "acme-ops"}, {SourceMember, "zebra-billing.2"}}
	out, err := Parse(Format(in))
	if err != nil || len(out) != 2 || out[1].Text != "zebra-billing.2" {
		t.Fatalf("%v %v", out, err)
	}
	_, err = Parse("agent-bus team\tacme-ops\nno tab here\n")
	var perr *ParseError
	if !errors.As(err, &perr) || perr.Line != 2 || strings.Contains(err.Error(), "no tab") {
		t.Fatalf("%v", err)
	}
}

func mustMatcher(t *testing.T, texts ...string) *Matcher {
	t.Helper()
	terms := make([]Term, 0, len(texts))
	for _, x := range texts {
		terms = append(terms, Term{Source: SourceMember, Text: x})
	}
	m, err := NewMatcher(terms)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestMatcherIsCaseInsensitiveAndWordBounded(t *testing.T) {
	m := mustMatcher(t, "zebra-billing", "shop-front.1")
	for line, want := range map[string]bool{
		"the ZEBRA-Billing team": true, "(zebra-billing)": true, "zebra-billing": true,
		"path/shop-front.1/x": true, "shop-front.12": false, "myzebra-billing": false,
		"zebra-billings": false, "zebra billing": false, "": false,
	} {
		if _, got := m.Find(line); got != want {
			t.Errorf("Find(%q) = %t, want %t", line, got, want)
		}
	}
	if _, err := NewMatcher(nil); err == nil {
		t.Fatal("an empty term list must not make a matcher")
	}
}

// TestATermMatchesOnlyAsAWholeWord is issue #519: a term found inside a longer word or identifier
// is a false leak. Letters, digits and `_` are word characters, so a term inside a camelCase or
// snake_case identifier is no match; any other character (space, punctuation, hyphen, dot,
// slash) is a boundary, and a term with a space or punctuation in it matches as a whole phrase.
func TestATermMatchesOnlyAsAWholeWord(t *testing.T) {
	m := mustMatcher(t, "tilm", "kel pa", "ro.vex")
	for line, want := range map[string]bool{
		"tilm": true, "tilm at the start": true, "at the end tilm": true, "a TILM here": true,
		"(tilm)": true, "tilm.": true, "'tilm'": true, "x/tilm/y": true, "tilm-seat": true,
		"untilMS": false, "untilm": false, "tilms": false, "tilmFoo": false, "fooTilm": false,
		"un_tilm_ms": false, "a_tilm": false, "tilm_b": false, "tilm2": false, "2tilm": false,
		"kel pa": true, "the KEL PA team": true, "kel pad": false, "kelpa": false,
		"ro.vex": true, "x ro.vex y": true, "roxvex": false, "ro.vexes": false,
	} {
		if _, got := m.Find(line); got != want {
			t.Errorf("Find(%q) = %t, want %t", line, got, want)
		}
	}
}

const diff = `diff --git a/docs/a.md b/docs/a.md
--- a/docs/a.md
+++ b/docs/a.md
@@ -3,0 +4,2 @@
+clean line
+the Zebra-Billing seat
@@ -9 +11 @@
-removed zebra-billing line
+++ not a header zebra-billing
diff --git a/zebra-billing/new.txt b/zebra-billing/new.txt
--- /dev/null
+++ b/zebra-billing/new.txt
@@ -0,0 +1 @@
+nothing
`

func TestScanDiffReportsAddedLinesAndPathsOnly(t *testing.T) {
	hits := ScanDiff(mustMatcher(t, "zebra-billing"), "", diff)
	got := make([]string, 0, len(hits))
	for _, h := range hits {
		got = append(got, h.Where+":"+strconv.Itoa(h.Line))
	}
	want := "docs/a.md:5 docs/a.md:11 zebra-billing/new.txt:0"
	if strings.Join(got, " ") != want {
		t.Fatalf("got %v want %s", got, want)
	}
}

// fake answers by argv; an argv it was not given is an error, so an unplanned call fails loudly.
// fake answers the planned calls; a call it fails returns that error, and any other program is
// not installed (exec.ErrNotFound, as proc.OS reports one).
type fake struct {
	answers map[string]proc.Result
	fails   map[string]error
	stdins  map[string]string
	// first holds, per call, answers given before the planned one: each call takes the next.
	first map[string][]proc.Result
	calls map[string]int
}

func (f *fake) Run(_ context.Context, c proc.Cmd) (proc.Result, error) {
	key := strings.Join(c.Argv, " ")
	if f.calls == nil {
		f.calls = map[string]int{}
	}
	f.calls[key]++
	if early := f.first[key]; len(early) >= f.calls[key] {
		return early[f.calls[key]-1], nil
	}
	if c.Stdin != nil {
		buf := new(bytes.Buffer)
		if _, err := buf.ReadFrom(c.Stdin); err != nil {
			return proc.Result{}, err
		}
		f.stdins[key] = buf.String()
	}
	if err, ok := f.fails[key]; ok {
		return proc.Result{}, err
	}
	res, ok := f.answers[key]
	if !ok {
		return proc.Result{}, fmt.Errorf("unplanned call %s: %w", key, exec.ErrNotFound)
	}
	return res, nil
}

type files map[string]string

func (f files) read(path string) ([]byte, error) {
	v, ok := f[path]
	if !ok {
		return nil, fs.ErrNotExist
	}
	if v == "UNREADABLE" {
		return nil, errors.New("permission denied")
	}
	return []byte(v), nil
}

func (f files) write(path string, data []byte) error {
	f[path] = string(data)
	return nil
}

const listFile = "/repo/.git/private-terms"

// rig is one run's world: the fake machine and what the command wrote.
type rig struct {
	env    Env
	out    *bytes.Buffer
	errOut *bytes.Buffer
	fake   *fake
	files  files
}

func newRig(container bool, answers map[string]proc.Result, fl files, stdin string) rig {
	base := map[string]proc.Result{
		"git rev-parse --show-toplevel":                         {Stdout: "/repo\n"},
		"git rev-parse --path-format=absolute --git-common-dir": {Stdout: "/repo/.git\n"},
	}
	maps.Copy(base, answers)
	f := &fake{answers: base, stdins: map[string]string{}}
	r := rig{out: new(bytes.Buffer), errOut: new(bytes.Buffer), fake: f, files: fl}
	r.env = Env{
		Stdout: r.out, Stderr: r.errOut, Cwd: "/repo", Run: f, Container: container,
		ReadFile: fl.read, ReplaceFile: fl.write, Hostnames: []string{"abc123def456"},
	}
	if stdin != "" {
		r.env.Stdin = strings.NewReader(stdin)
	}
	return r
}

func (r rig) run(args ...string) ExitCode { return Main(args, r.env) }

func (r rig) text() string { return r.out.String() + r.errOut.String() }

const stagedKey = "git diff --cached -U0 --no-color --no-ext-diff"

func TestStagedFindsANameAndNeverPrintsIt(t *testing.T) {
	r := newRig(true, map[string]proc.Result{stagedKey: {Stdout: diff}, "pingbus status": {Stdout: status}}, files{}, "")
	if code := r.run("staged"); code != ExitFindings {
		t.Fatalf("exit %d: %s", code, r.text())
	}
	if !strings.Contains(r.text(), "PRIVATE-NAME docs/a.md:5 (agent-bus member #") || !strings.Contains(r.text(), "PRIVATE-NAME <private>/new.txt (") {
		t.Fatalf("the finding is missing: %s", r.text())
	}
	if lower := strings.ToLower(r.text()); strings.Contains(lower, "zebra") || strings.Contains(lower, "acme") {
		t.Fatalf("a term was printed: %s", r.text())
	}
	if !strings.Contains(r.files[listFile], "zebra-billing") {
		t.Fatal("the list was not written")
	}
}

// The commit-msg hook judges the message before the commit exists: the pre-push scan of the
// same message comes only once the commit is buried under others (issue #309).
func TestMessageFindsANameAndNeverPrintsIt(t *testing.T) {
	msgFile := "/repo/.git/COMMIT_EDITMSG"
	fl := files{msgFile: "subject line\n\nthe zebra-billing work is done\n"}
	r := newRig(true, map[string]proc.Result{"pingbus status": {Stdout: status}}, fl, "")
	if code := r.run("message", msgFile); code != ExitFindings {
		t.Fatalf("exit %d: %s", code, r.text())
	}
	if !strings.Contains(r.text(), "PRIVATE-NAME (commit message):3 (agent-bus member #") {
		t.Fatalf("the finding is missing: %s", r.text())
	}
	if strings.Contains(strings.ToLower(r.text()), "zebra") {
		t.Fatalf("a term was printed: %s", r.text())
	}
}

func TestMessageSkipsGitsCommentLinesAndPassesClean(t *testing.T) {
	msgFile := "/repo/.git/COMMIT_EDITMSG"
	fl := files{msgFile: "subject line\n# On branch zebra-billing\n"}
	r := newRig(true, map[string]proc.Result{"pingbus status": {Stdout: status}}, fl, "")
	if code := r.run("message", msgFile); code != ExitOK || !strings.Contains(r.text(), "0 finding(s)") {
		t.Fatalf("exit %d: %s", code, r.text())
	}
}

func TestMessageWithNoReadableFileCannotJudge(t *testing.T) {
	r := newRig(true, map[string]proc.Result{"pingbus status": {Stdout: status}}, files{}, "")
	for _, args := range [][]string{{"message"}, {"message", "/repo/.git/absent"}} {
		if code := r.run(args...); code != ExitCannotRun {
			t.Fatalf("%v: exit %d: %s", args, code, r.text())
		}
	}
}

func TestStagedCleanPasses(t *testing.T) {
	r := newRig(true, map[string]proc.Result{stagedKey: {Stdout: "+++ b/x\n"}, "pingbus status": {Stdout: status}}, files{}, "")
	if code := r.run("staged"); code != ExitOK || !strings.Contains(r.text(), "0 finding(s)") {
		t.Fatalf("exit %d: %s", code, r.text())
	}
}

func TestContainerWithNoBusIsAHardFailure(t *testing.T) {
	r := newRig(true, nil, files{}, "") // pingbus is not planned: it cannot start
	r.env.Hostnames = nil
	if code := r.run("staged"); code != ExitCannotRun || !strings.Contains(r.text(), "has not run") {
		t.Fatalf("exit %d: %s", code, r.text())
	}
}

// R79 review: a bus client that is installed but cannot be started (a permission error, a
// timeout) is not an absent one. Treating it as absent judged a v2 session against its host
// names alone, and passed. In a container and outside one, it is exit 2.
func TestABusClientThatCannotStartIsAHardFailure(t *testing.T) {
	startErr := errors.New("proc teamchat: fork/exec: permission denied")
	for _, container := range []bool{true, false} {
		for _, client := range []string{tcKey, "pingbus status"} {
			r := newRig(container, map[string]proc.Result{stagedKey: {Stdout: "+++ b/x\n"}, "pingbus status": {Code: noTeam}, tcKey: {Code: teamchatNoRuntimeExit}}, files{}, "")
			r.fake.fails = map[string]error{client: startErr}
			if code := r.run("staged"); code != ExitCannotRun || !strings.Contains(r.text(), client+" could not be started") {
				t.Errorf("container %t, %s: exit %d: %s", container, client, code, r.text())
			}
		}
	}
}

// R79 review: in a container where no bus client is installed, the host names (always present)
// made the "learned no names" check unreachable. With no client to ask, the guard must know a bus
// name already (learned by an earlier run) or a pinned one, or it has not run.
func TestAContainerWithNoBusClientNeedsABusNameOrAPin(t *testing.T) {
	r := newRig(true, map[string]proc.Result{stagedKey: {Stdout: "+++ b/x\n"}}, files{}, "")
	if code := r.run("staged"); code != ExitCannotRun || !strings.Contains(r.text(), PinnedName) {
		t.Fatalf("no client, nothing known: exit %d: %s", code, r.text())
	}
	pinned := newRig(true, map[string]proc.Result{stagedKey: {Stdout: "+++ b/x\n"}}, files{pinnedFile: "quillworks\n"}, "")
	if code := pinned.run("staged"); code != ExitOK {
		t.Fatalf("a pinned name: exit %d: %s", code, pinned.text())
	}
	stored := newRig(true, map[string]proc.Result{stagedKey: {Stdout: "+++ b/x\n"}}, files{listFile: SourceTeam + "\tquillworks\n"}, "")
	if code := stored.run("staged"); code != ExitOK {
		t.Fatalf("a stored bus name: exit %d: %s", code, stored.text())
	}
	outside := newRig(false, map[string]proc.Result{stagedKey: {Stdout: "+++ b/x\n"}}, files{}, "")
	if code := outside.run("staged"); code != ExitOK {
		t.Fatalf("outside a container: exit %d: %s", code, outside.text())
	}
}

// A container whose checkout has no pinned list scans against the session's own bus names alone,
// so it says so on every run, naming the file and the play that writes it; nothing else changes
// (exit status, findings). A pinned list, a run outside a container and refresh stay quiet.
func TestAContainerWithNoPinnedListWarnsNamingThePlay(t *testing.T) {
	stagedAnswer := map[string]proc.Result{stagedKey: {Stdout: "+++ b/x\n"}}
	stored := files{listFile: SourceTeam + "\tquillworks\n"}
	r := newRig(true, stagedAnswer, stored, "")
	if code := r.run("staged"); code != ExitOK {
		t.Fatalf("a warning must not change the verdict: exit %d: %s", code, r.text())
	}
	for _, want := range []string{"WARNING", PinnedName, "play-git-hooks-security.yml"} {
		if !strings.Contains(r.errOut.String(), want) {
			t.Fatalf("the warning lacks %q: %s", want, r.errOut.String())
		}
	}
	quiet := map[string]*rig{}
	pinned := newRig(true, stagedAnswer, files{listFile: stored[listFile], pinnedFile: "quillworks\n"}, "")
	quiet["a pinned list"] = &pinned
	outside := newRig(false, stagedAnswer, stored, "")
	quiet["outside a container"] = &outside
	for name, q := range quiet {
		q.run("staged")
		if strings.Contains(q.errOut.String(), "WARNING") {
			t.Fatalf("%s must not warn: %s", name, q.errOut.String())
		}
	}
	refresh := newRig(true, stagedAnswer, stored, "")
	refresh.run("refresh")
	if strings.Contains(refresh.errOut.String(), "WARNING") {
		t.Fatalf("refresh must not warn: %s", refresh.errOut.String())
	}
}

func TestContainerWithAFailingBusIsAHardFailure(t *testing.T) {
	r := newRig(true, map[string]proc.Result{"pingbus status": {Code: 1}}, files{}, "")
	if code := r.run("staged"); code != ExitCannotRun || !strings.Contains(r.text(), "pingbus status exited 1") {
		t.Fatalf("exit %d: %s", code, r.text())
	}
}

// noTeam is pingbus's answer for a session that is on no team: a documented empty state, not a
// bus that crashed. This repository's own agents launch that way and must still be able to commit.
const noTeam = 78

func TestContainerOnNoTeamPassesOnItsHostNames(t *testing.T) {
	r := newRig(true, map[string]proc.Result{stagedKey: {Stdout: "+++ b/x\n"}, "pingbus status": {Code: noTeam}}, files{}, "")
	if code := r.run("staged"); code != ExitOK || !strings.Contains(r.text(), "0 finding(s)") {
		t.Fatalf("exit %d: %s", code, r.text())
	}
	if !strings.Contains(r.files[listFile], "abc123def456") {
		t.Fatalf("the host name was not learned: %q", r.files[listFile])
	}
}

func TestContainerOnNoTeamStillGuardsItsHostNames(t *testing.T) {
	added := "--- a/x\n+++ b/x\n@@ -0,0 +1 @@\n+runs on abc123def456\n"
	r := newRig(true, map[string]proc.Result{stagedKey: {Stdout: added}, "pingbus status": {Code: noTeam}}, files{}, "")
	if code := r.run("staged"); code != ExitFindings || strings.Contains(r.text(), "abc123def456") {
		t.Fatalf("exit %d: %s", code, r.text())
	}
}

func TestContainerOnNoTeamWithNoHostNamesIsAHardFailure(t *testing.T) {
	r := newRig(true, map[string]proc.Result{"pingbus status": {Code: noTeam}}, files{}, "")
	r.env.Hostnames = nil
	if code := r.run("staged"); code != ExitCannotRun || !strings.Contains(r.text(), "has not run") {
		t.Fatalf("exit %d: %s", code, r.text())
	}
}

// Only "no team" is an empty answer. Any other status is a bus that failed, and a list built
// without it could read as a pass.
func TestContainerWithAnyOtherFailingStatusIsAHardFailure(t *testing.T) {
	for _, code := range []int{1, 2, 64, 77, 79, 126, 127} {
		r := newRig(true, map[string]proc.Result{"pingbus status": {Code: code}}, files{}, "")
		want := "pingbus status exited " + strconv.Itoa(code)
		if got := r.run("staged"); got != ExitCannotRun || !strings.Contains(r.text(), want) {
			t.Errorf("status %d: exit %d: %s", code, got, r.text())
		}
	}
}

func TestContainerWithAnUnreadableOrDamagedListIsAHardFailure(t *testing.T) {
	for _, body := range []string{"UNREADABLE", "no tab here\n"} {
		r := newRig(true, map[string]proc.Result{"pingbus status": {Stdout: status}}, files{listFile: body}, "")
		if code := r.run("staged"); code != ExitCannotRun || !strings.Contains(r.text(), "private-term list") {
			t.Fatalf("%q: exit %d: %s", body, code, r.text())
		}
	}
}

// Issue #554: two runs that truncate and write the shared list at once leave the shorter list
// followed by the tail of the longer, which starts mid-line. Parse must refuse every such tail:
// a fragment with no tab, one whose source is not a source, one with a control character.
func TestATornListIsRefused(t *testing.T) {
	longer := Format([]Term{{SourceTeam, "acme-ops"}, {SourceMember, "quillworks.1+zebrahost.podman"}, {SourceMember, "zebra-billing.2"}, {SourceHostname, "abc123def456"}})
	shorter := Format([]Term{{SourceTeam, "acme-ops"}, {SourceHostname, "abc123def456"}})
	for cut := len(shorter); cut < len(longer); cut++ {
		torn := shorter + longer[cut:]
		atLineEnd := longer[cut-1] == '\n' || longer[cut] == '\n'
		if _, err := Parse(torn); err == nil && !atLineEnd {
			t.Errorf("a list torn mid-line at %d parsed", cut)
		}
	}
	for _, body := range []string{
		"no tab here\n",
		"ling.2\tzebra-billing\n",
		SourceTeam + "\tacme\tops\n",
		SourceTeam + "\tacme\rops\n",
		SourceTeam + "\t\n",
	} {
		var perr *ParseError
		if _, err := Parse(body); !errors.As(err, &perr) || perr.Line != 1 {
			t.Errorf("%q: %v", body, err)
		}
	}
}

// Issue #554: a term with a control character (a newline in a host name from the environment, a
// tab or newline in a teamchat field) is never a term, so Format never writes a line Parse refuses.
func TestDeriveDropsATermWithAControlCharacter(t *testing.T) {
	st := "TEAM\tacme-ops\tquill\nworks.1+local.podman\n"
	tc, err := teamchatLines(`{"kind":"member","team":"acme-ops","handle":"zebra\tbilling.2+local.host"}` + "\n" +
		`{"kind":"team","team":"acme\nother","name":"acme\nother","handle":"zebra\u0007billing.3"}` + "\n")
	if err != nil {
		t.Fatal(err)
	}
	terms := Derive(Inputs{Status: st + tc, Hostnames: []string{"abc123def456\nzebrahost99", "def456abc123\r"}})
	for _, term := range terms {
		if strings.ContainsFunc(term.Text, unicode.IsControl) {
			t.Errorf("a term holds a control character: %q", term.Text)
		}
	}
	if _, err := Parse(Format(terms)); err != nil {
		t.Fatalf("Derive's terms do not survive the list: %v", err)
	}
}

// Issue #554: a damaged list is never a state an agent cannot clear without reading it. A scan
// fails closed and names refresh; refresh rebuilds the list from the lines that still parse and
// the fresh names, and says only how many lines it dropped.
func TestADamagedListFailsClosedNamingRefreshWhichRebuildsIt(t *testing.T) {
	damaged := SourceMember + "\tquillworks-old\nrks.1+zebrahost.podman\n" + SourceMember + "\tzebra\n"
	answers := map[string]proc.Result{stagedKey: {Stdout: "+++ b/x\n"}, "pingbus status": {Stdout: status}}
	scan := newRig(true, answers, files{listFile: damaged}, "")
	if code := scan.run("staged"); code != ExitCannotRun || !strings.Contains(scan.text(), "qa-private-names.bash refresh") {
		t.Fatalf("a scan over a damaged list: exit %d: %s", code, scan.text())
	}
	if scan.files[listFile] != damaged {
		t.Fatal("a scan rewrote a damaged list")
	}
	fl := files{listFile: damaged}
	refresh := newRig(true, answers, fl, "")
	if code := refresh.run("refresh"); code != ExitOK || !strings.Contains(refresh.text(), "1 damaged line(s) dropped") {
		t.Fatalf("refresh over a damaged list: exit %d: %s", code, refresh.text())
	}
	if strings.Contains(strings.ToLower(refresh.text()), "quill") {
		t.Fatalf("a term was printed: %s", refresh.text())
	}
	rebuilt, err := Parse(fl[listFile])
	if err != nil {
		t.Fatalf("the rebuilt list is damaged: %v", err)
	}
	if got := termTexts(rebuilt); !strings.Contains(got, "|quillworks-old|") || !strings.Contains(got, "|zebra-billing|") {
		t.Fatalf("the rebuilt list lost a kept or a fresh term: %s", got)
	}
	again := newRig(true, answers, fl, "")
	if code := again.run("staged"); code != ExitOK {
		t.Fatalf("a scan after refresh: exit %d: %s", code, again.text())
	}
}

// Issue #554: every file the command keeps in the git directory is replaced whole (a sibling
// renamed over it), never truncated and written in place, so a concurrent run reads the old list
// or the new one.
func TestTheListsAreReplacedWhole(t *testing.T) {
	r := newRig(true, map[string]proc.Result{stagedKey: {Stdout: "+++ b/x\n"}, "pingbus status": {Stdout: status}}, files{}, "")
	var replaced []string
	r.env.ReplaceFile = func(path string, data []byte) error {
		replaced = append(replaced, path)
		return r.files.write(path, data)
	}
	if code := r.run("staged"); code != ExitOK {
		t.Fatalf("exit %d: %s", code, r.text())
	}
	if !slices.Contains(replaced, listFile) {
		t.Fatalf("the term list was not replaced whole: %v", replaced)
	}
}

func TestOutsideAContainerWithNothingSaysSkippedAndPasses(t *testing.T) {
	r := newRig(false, nil, files{}, "")
	r.env.Hostnames = nil
	if code := r.run("staged"); code != ExitOK || !strings.Contains(r.text(), "SKIPPED") {
		t.Fatalf("exit %d: %s", code, r.text())
	}
}

func TestAStoredListStillGuardsAfterTheTeamLeavesTheBus(t *testing.T) {
	r := newRig(false, map[string]proc.Result{stagedKey: {Stdout: diff}}, files{listFile: "agent-bus member\tzebra-billing\n"}, "")
	r.env.Hostnames = nil
	if code := r.run("staged"); code != ExitFindings {
		t.Fatalf("exit %d: %s", code, r.text())
	}
}

const firstWordDiff = `diff --git a/docs/b.md b/docs/b.md
--- a/docs/b.md
+++ b/docs/b.md
@@ -1,0 +2 @@
+an ordinary zebrafish line about zebras and one zebra
`

// A list written before #310 holds a name's first word as a term of its own. Option 1 says a part
// of a name is never a term alone, so it no longer blocks; the whole name still does.
func TestAStoredFirstWordOfAnotherStoredNameNoLongerBlocks(t *testing.T) {
	stored := "agent-bus member\tzebra\nagent-bus member\tzebra-billing\n"
	clean := newRig(false, map[string]proc.Result{stagedKey: {Stdout: firstWordDiff}}, files{listFile: stored}, "")
	clean.env.Hostnames = nil
	if code := clean.run("staged"); code != ExitOK {
		t.Fatalf("the first word alone still blocks: exit %d: %s", code, clean.text())
	}
	whole := newRig(false, map[string]proc.Result{stagedKey: {Stdout: diff}}, files{listFile: stored}, "")
	whole.env.Hostnames = nil
	if code := whole.run("staged"); code != ExitFindings {
		t.Fatalf("the whole name stopped blocking: exit %d: %s", code, whole.text())
	}
}

// A stored term that is still learned as a whole name stays, even when it is also the first word
// of another stored name: only a part of a name is dropped, never a name.
func TestAStoredFirstWordThatIsStillAWholeNameKeepsBlocking(t *testing.T) {
	stored := "agent-bus team\tzebras\nagent-bus member\tzebras-billing\n"
	r := newRig(false, map[string]proc.Result{stagedKey: {Stdout: firstWordDiff}, "pingbus status": {Stdout: "TEAM\tzebras\tpump.1+local.podman\ttrust=trusted\n"}}, files{listFile: stored}, "")
	r.env.Hostnames = nil
	if code := r.run("staged"); code != ExitFindings {
		t.Fatalf("a live whole name was dropped: exit %d: %s", code, r.text())
	}
}

const wholeHandleDiff = `diff --git a/docs/d.md b/docs/d.md
--- a/docs/d.md
+++ b/docs/d.md
@@ -1,0 +2 @@
+the seat fedora-desktop.9+local.podman ran it
`

// The whole handle of a live seat is a term even when its project is a public name and its site an
// everyday word; the list written from the bus keeps it, and a scan of a document naming it finds it.
func TestAWholeLiveHandleOfAPublicNameBlocksAfterTheListIsWritten(t *testing.T) {
	r := newRig(false, map[string]proc.Result{stagedKey: {Stdout: wholeHandleDiff}, "pingbus status": {Stdout: "MEMBER\tacme-ops\tfedora-desktop.9+local.podman\tworker\tlistening\n"}}, files{}, "")
	r.env.Hostnames = nil
	if code := r.run("staged"); code != ExitFindings {
		t.Fatalf("a whole live handle of a public name passed: exit %d: %s", code, r.text())
	}
}

const genericWordDiff = `diff --git a/docs/c.md b/docs/c.md
--- a/docs/c.md
+++ b/docs/c.md
@@ -1,0 +2 @@
+a plain line about one workstation
`

// A list written before a word became generic still holds it as a term; the rule that judges a
// new term judges a stored one too, or an everyday word keeps blocking commits until someone
// deletes the list (issue 645: the site term learned a machine kind's name).
func TestAStoredTermThatIsNowGenericNoLongerBlocks(t *testing.T) {
	r := newRig(false, map[string]proc.Result{stagedKey: {Stdout: genericWordDiff}}, files{listFile: "agent-bus member\tworkstation\n"}, "")
	r.env.Hostnames = nil
	if code := r.run("staged"); code != ExitOK {
		t.Fatalf("a stored generic word still blocks: exit %d: %s", code, r.text())
	}
}

func TestThePublicAllowlistRemovesAStoredTerm(t *testing.T) {
	fl := files{listFile: "agent-bus member\tzebra-billing\n", "/repo/" + AllowlistPath: "public_tokens:\n  - Zebra-Billing\n"}
	r := newRig(false, map[string]proc.Result{stagedKey: {Stdout: diff}}, fl, "")
	r.env.Hostnames = nil
	if code := r.run("staged"); code != ExitOK || !strings.Contains(r.text(), "SKIPPED") {
		t.Fatalf("exit %d: %s", code, r.text())
	}
}

const logOut = "\x01aaaaaaaaaaaaaaaa\x1fsubject\n\nbody mentions zebra-billing\n\x02\n" + diff

// A pushed commit is scanned only if the remote being pushed to does not already hold it: a
// branch's old remote tip is not enough, since a commit F44 published since then is public
// through F44, and a ref under refs/remotes/ that is not this remote's (a local archive) is no
// proof of publication.
func TestPushScansEachNewCommitRange(t *testing.T) {
	logKey := "git log -p -U0 --no-color --no-ext-diff --format=" + LogFormat + " "
	answers := map[string]proc.Result{
		"pingbus status": {Stdout: status},
		logKey + "cccc --not --remotes=origin bbbb": {Stdout: logOut},
		logKey + "dddd --not --remotes=origin":      {Stdout: ""},
	}
	stdin := "refs/heads/a cccc refs/heads/a bbbb\nrefs/heads/n dddd refs/heads/n " + prepush.ZeroID + "\nrefs/heads/gone " + prepush.ZeroID + " refs/heads/gone eeee\n"
	r := newRig(true, answers, files{}, stdin)
	if code := r.run("push", "origin", "url"); code != ExitFindings {
		t.Fatalf("exit %d: %s", code, r.text())
	}
	for _, want := range []string{"aaaaaaaaaaaa:(commit message):3", "aaaaaaaaaaaa:docs/a.md:5"} {
		if !strings.Contains(r.text(), want) {
			t.Errorf("%q missing from %s", want, r.text())
		}
	}
}

// Pushed to a URL rather than a named remote, there are no remote-tracking refs of its own: an
// existing branch is scanned from its remote tip, and a new one against every remote-tracking ref.
func TestPushToAURLScansFromTheRemoteTip(t *testing.T) {
	logKey := "git log -p -U0 --no-color --no-ext-diff --format=" + LogFormat + " "
	answers := map[string]proc.Result{
		"pingbus status":                {Stdout: status},
		logKey + "cccc --not bbbb":      {Stdout: logOut},
		logKey + "dddd --not --remotes": {Stdout: ""},
	}
	stdin := "refs/heads/a cccc refs/heads/a bbbb\nrefs/heads/n dddd refs/heads/n " + prepush.ZeroID + "\n"
	r := newRig(true, answers, files{}, stdin)
	if code := r.run("push", "git@example.com:org/repo.git", "git@example.com:org/repo.git"); code != ExitFindings {
		t.Fatalf("exit %d: %s", code, r.text())
	}
}

func TestPushRefusesAMalformedRefLine(t *testing.T) {
	r := newRig(true, map[string]proc.Result{"pingbus status": {Stdout: status}}, files{}, "only three fields\n")
	if code := r.run("push"); code != ExitCannotRun || !strings.Contains(r.text(), "four fields") {
		t.Fatalf("exit %d: %s", code, r.text())
	}
}

func TestTreeScansEveryBlobAndSkipsSubmodulesAndBinaries(t *testing.T) {
	list := "100644 a.txt\x00100644 zebra-billing/b.txt\x00160000 sub\x00100644 bin.dat\x00"
	batch := "o1 blob 5\nhello\no2 blob 23\nplain\nthe zebra-billing\no3 blob 4\n\x00zeb\n"
	answers := map[string]proc.Result{
		"pingbus status": {Stdout: status},
		"git ls-tree -r -z --format=%(objectmode) %(path) HEAD": {Stdout: list},
		"git cat-file --batch": {Stdout: batch},
	}
	r := newRig(true, answers, files{}, "")
	if code := r.run("tree", "HEAD"); code != ExitFindings {
		t.Fatalf("exit %d: %s", code, r.text())
	}
	if got := r.fake.stdins["git cat-file --batch"]; got != "HEAD:a.txt\nHEAD:zebra-billing/b.txt\nHEAD:bin.dat\n" {
		t.Fatalf("asked for %q", got)
	}
	for _, want := range []string{"<private>/b.txt (", "<private>/b.txt:2 ("} {
		if !strings.Contains(r.text(), want) {
			t.Errorf("%q missing from %s", want, r.text())
		}
	}
	if strings.Contains(r.text(), "bin.dat:") {
		t.Fatal("a binary was scanned")
	}
}

func TestUsageAndUnknownCommand(t *testing.T) {
	bus := map[string]proc.Result{"pingbus status": {Stdout: status}}
	r := newRig(true, bus, files{}, "")
	if code := r.run("--help"); code != ExitOK || !strings.Contains(r.text(), "usage:") {
		t.Fatalf("exit %d", code)
	}
	if code := r.run(); code != ExitCannotRun {
		t.Fatalf("exit %d", code)
	}
	r2 := newRig(true, bus, files{}, "")
	if code := r2.run("bogus"); code != ExitCannotRun || !strings.Contains(r2.text(), "unknown command") {
		t.Fatalf("exit %d: %s", code, r2.text())
	}
}

func TestRefreshPrintsOnlyACount(t *testing.T) {
	r := newRig(true, map[string]proc.Result{"pingbus status": {Stdout: status}}, files{}, "")
	if code := r.run("refresh"); code != ExitOK || !strings.Contains(r.text(), " terms learned") || strings.Contains(r.text(), "zebra") {
		t.Fatalf("exit %d: %s", code, r.text())
	}
}

func TestMaskHidesEveryTermInAPlace(t *testing.T) {
	m := mustMatcher(t, "zebra-billing", "shop-front")
	if got := m.Mask("a/Zebra-Billing/shop-front/x.md"); got != "a/<private>/<private>/x.md" {
		t.Fatalf("%s", got)
	}
}

// A compound name whose first word is an everyday word: harbour and lantern are long enough to
// pass MinSpecificLength and are not generic, yet they are ordinary English (issue #310).
const everydayStatus = "TEAM\tlantern-crew\tharbour-tools.1+local.podman\ttrust=trusted\n" +
	"MEMBER\tlantern-crew\tharbour-tools.2+local.host\tworker\tstale\n"

// everydayForms are every form a document might write a member's or team's name in.
var everydayForms = []string{
	"lantern-crew", "harbour-tools", "harbour-tools.1", "harbour-tools.2",
	"harbour-tools.1+local.podman", "harbour-tools.2+local.host",
}

// A name's first word is never a term on its own: a dictionary word would block ordinary prose.
// The whole name, project.seat and the whole handle stay terms (issue #310 option 1).
func TestDeriveNeverIndexesAFirstWordAlone(t *testing.T) {
	got := termTexts(Derive(Inputs{Status: everydayStatus}))
	for _, want := range everydayForms {
		if !strings.Contains(got, "|"+want+"|") {
			t.Errorf("%q is missing from %s", want, got)
		}
	}
	for _, unwanted := range []string{"harbour", "lantern", "tools", "crew"} {
		if strings.Contains(got, "|"+unwanted+"|") {
			t.Errorf("the bare word %q must not be a term: %s", unwanted, got)
		}
	}
}

// scanContexts runs one line of text through each way the gate judges text, the staged diff
// (pre-commit), the commit message (commit-msg), a pushed commit (pre-push) and a whole tree
// (the QA gate), and returns each context's exit code.
func scanContexts(t *testing.T, line string) map[string]ExitCode {
	t.Helper()
	bus := func(extra map[string]proc.Result) map[string]proc.Result {
		m := map[string]proc.Result{"pingbus status": {Stdout: everydayStatus}}
		maps.Copy(m, extra)
		return m
	}
	added := "diff --git a/docs/a.md b/docs/a.md\n--- a/docs/a.md\n+++ b/docs/a.md\n@@ -1,0 +2 @@\n+" + line + "\n"
	codes := map[string]ExitCode{}
	codes["staged"] = newRig(true, bus(map[string]proc.Result{stagedKey: {Stdout: added}}), files{}, "").run("staged")
	msgFile := "/repo/.git/COMMIT_EDITMSG"
	codes["message"] = newRig(true, bus(nil), files{msgFile: "subject\n\n" + line + "\n"}, "").run("message", msgFile)
	logKey := "git log -p -U0 --no-color --no-ext-diff --format=" + LogFormat + " "
	log := "\x01aaaaaaaaaaaaaaaa\x1fsubject\n\nclean body\n\x02\n" + added
	codes["push"] = newRig(true, bus(map[string]proc.Result{logKey + "cccc --not --remotes=origin bbbb": {Stdout: log}}),
		files{}, "refs/heads/a cccc refs/heads/a bbbb\n").run("push", "origin", "url")
	blob := line + "\n"
	codes["tree"] = newRig(true, bus(map[string]proc.Result{
		"git ls-tree -r -z --format=%(objectmode) %(path) HEAD": {Stdout: "100644 a.txt\x00"},
		"git cat-file --batch": {Stdout: "o1 blob " + strconv.Itoa(len(blob)) + "\n" + blob + "\n"},
	}), files{}, "").run("tree", "HEAD")
	return codes
}

func TestEveryFormOfANameIsCaughtInEveryContext(t *testing.T) {
	for _, form := range everydayForms {
		for _, line := range []string{form, "see " + strings.ToUpper(form) + " here", "path/" + form + "/x"} {
			for ctx, code := range scanContexts(t, line) {
				if code != ExitFindings {
					t.Errorf("%s: %q was not caught (exit %d)", ctx, line, code)
				}
			}
		}
	}
}

func TestABareFirstWordPassesInEveryContext(t *testing.T) {
	for _, line := range []string{"the harbour is calm", "a lantern lit the way"} {
		for ctx, code := range scanContexts(t, line) {
			if code != ExitOK {
				t.Errorf("%s: %q was refused (exit %d)", ctx, line, code)
			}
		}
	}
}
