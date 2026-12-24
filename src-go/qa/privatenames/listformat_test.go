package privatenames

import (
	"errors"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/proc"
)

// The list file is shared by every checkout of a repository, old ones included, so it says which
// format it is in: code that does not know a newer format refuses it rather than rewriting it.

func TestAListWithItsFormatHeaderIsRead(t *testing.T) {
	got, err := Parse(ListHeader + "\n" + SourceTeam + "\tacme-ops\n")
	if err != nil || len(got) != 1 || got[0].Text != "acme-ops" {
		t.Fatalf("the header is not skipped: %v %v", got, err)
	}
}

// The writer lands after the reader, once every live checkout reads the header.
func TestTheListFileStartsWithItsFormatHeader(t *testing.T) {
	text := Format([]Term{{SourceTeam, "acme-ops"}})
	if !strings.HasPrefix(text, ListHeader+"\n") {
		t.Fatalf("no header first: %q", text)
	}
	got, err := Parse(text)
	if err != nil || len(got) != 1 || got[0].Text != "acme-ops" {
		t.Fatalf("the written list is not read back: %v %v", got, err)
	}
}

// A header line anywhere but first is a damaged line, not a second header.
func TestAHeaderLineAfterTheFirstLineIsDamage(t *testing.T) {
	if _, err := Parse(SourceTeam + "\tacme-ops\n" + ListHeader + "\n"); err == nil {
		t.Fatal("a header in the middle of the list was skipped")
	}
}

func TestAListWithNoHeaderIsStillRead(t *testing.T) {
	got, err := Parse(SourceTeam + "\tacme-ops\n")
	if err != nil || len(got) != 1 {
		t.Fatalf("a list from before the header was refused: %v %v", got, err)
	}
}

func TestAListOfANewerFormatIsRefusedByParseAndSalvage(t *testing.T) {
	body := "# private-terms format 99\n" + SourceTeam + "\tacme-ops\n"
	var newer *NewerFormatError
	if _, err := Parse(body); !errors.As(err, &newer) || newer.Version != 99 {
		t.Fatalf("Parse: %v", err)
	}
	if _, _, err := Salvage(body); !errors.As(err, &newer) {
		t.Fatalf("Salvage rebuilt a list it does not understand: %v", err)
	}
}

// A first line that starts the header but names no positive integer is refused as a newer list is:
// the prefix is unambiguous, so it is never salvaged away as a damaged line.
func TestAHeaderWithoutAPlainIntegerVersionIsRefusedByParseAndSalvage(t *testing.T) {
	for _, version := range []string{"2.1", "two", "2 beta", "0", "-1", ""} {
		body := "# private-terms format " + version + "\n" + SourceTeam + "\tacme-ops\n"
		var bad *HeaderError
		if _, err := Parse(body); !errors.As(err, &bad) {
			t.Fatalf("Parse accepted version %q: %v", version, err)
		}
		if _, _, err := Salvage(body); !errors.As(err, &bad) {
			t.Fatalf("Salvage rebuilt a list with version %q: %v", version, err)
		}
	}
}

// A scan and a refresh both stop at a newer list and leave it as it was: neither rewrites it.
func TestAScanAndARefreshLeaveAListOfANewerFormatAlone(t *testing.T) {
	body := "# private-terms format 99\n" + SourceTeam + "\tacme-ops\n"
	answers := map[string]proc.Result{stagedKey: {Stdout: "+++ b/x\n"}, "pingbus status": {Stdout: status}}
	for _, cmd := range []string{"staged", "refresh"} {
		r := newRig(true, answers, files{listFile: body}, "")
		code := r.run(cmd)
		if code != ExitCannotRun || !strings.Contains(r.text(), "newer") {
			t.Fatalf("%s: exit %d: %s", cmd, code, r.text())
		}
		if r.files[listFile] != body {
			t.Fatalf("%s rewrote a list of a newer format", cmd)
		}
	}
}

// byteOrderMark is the UTF-8 mark a Windows editor puts at the start of a file.
const byteOrderMark = "\xef\xbb\xbf"

// A byte-order mark in front of the header does not hide it: the list is read as the header says,
// a newer or malformed one still refused.
func TestAByteOrderMarkBeforeTheHeaderDoesNotHideIt(t *testing.T) {
	const bom = byteOrderMark
	got, err := Parse(bom + ListHeader + "\n" + SourceTeam + "\tacme-ops\n")
	if err != nil || len(got) != 1 {
		t.Fatalf("a headed list with a mark was not read: %v %v", got, err)
	}
	var newer *NewerFormatError
	if _, err := Parse(bom + "# private-terms format 2\n"); !errors.As(err, &newer) {
		t.Fatalf("a newer list behind a mark was not refused as newer: %v", err)
	}
	var bad *HeaderError
	if _, _, err := Salvage(bom + "# private-terms format two\n"); !errors.As(err, &bad) {
		t.Fatalf("a malformed header behind a mark was salvaged: %v", err)
	}
}

// Through the real scan and refresh that write the list, every refused first line leaves the
// file byte for byte as it was, and a scan's advice never names a refresh that would refuse it too.
func TestAScanAndARefreshRefuseEachBadHeaderAndLeaveTheListAlone(t *testing.T) {
	heads := []string{
		"# private-terms format 2.1", "# private-terms format two", "# private-terms format 2 beta",
		"# private-terms format 0", "# private-terms format 02", "# private-terms format ",
		byteOrderMark + "# private-terms format 2", "# private-terms format 99",
	}
	answers := map[string]proc.Result{stagedKey: {Stdout: "+++ b/x\n"}, "pingbus status": {Stdout: status}}
	for _, head := range heads {
		body := head + "\n" + SourceTeam + "\tacme-ops\n"
		for _, cmd := range []string{"staged", "refresh"} {
			r := newRig(true, answers, files{listFile: body}, "")
			if code := r.run(cmd); code != ExitCannotRun {
				t.Fatalf("%s over %q: exit %d: %s", cmd, head, code, r.text())
			}
			if r.files[listFile] != body {
				t.Fatalf("%s rewrote a list headed %q", cmd, head)
			}
			if strings.Contains(r.text(), refreshCommand) {
				t.Fatalf("%s over %q advises a refresh that refuses it: %s", cmd, head, r.text())
			}
		}
	}
}

// With the writer landed, a scan or a refresh over a list that has a header writes the list back
// with it, first, and keeps the terms it held.
func TestAScanAndARefreshOverAHeadedListKeepTheHeader(t *testing.T) {
	answers := map[string]proc.Result{stagedKey: {Stdout: "+++ b/x\n"}, "pingbus status": {Stdout: status}}
	for _, cmd := range []string{"staged", "refresh"} {
		r := newRig(true, answers, files{listFile: ListHeader + "\n" + SourceMember + "\tquillworks-old\n"}, "")
		if code := r.run(cmd); code != ExitOK {
			t.Fatalf("%s: exit %d: %s", cmd, code, r.text())
		}
		got := r.files[listFile]
		if !strings.HasPrefix(got, ListHeader+"\n") || !strings.Contains(got, "quillworks-old") {
			t.Fatalf("%s wrote the list as %q", cmd, got)
		}
	}
}

// The upgrade path: a list written before the header existed is still read, and the first scan or
// refresh over it writes it back with the header, first, keeping every term it held.
func TestAScanAndARefreshOverAHeaderlessListWriteItBackWithTheHeader(t *testing.T) {
	answers := map[string]proc.Result{stagedKey: {Stdout: "+++ b/x\n"}, "pingbus status": {Stdout: status}}
	for _, cmd := range []string{"staged", "refresh"} {
		r := newRig(true, answers, files{listFile: SourceMember + "\tquillworks-old\n"}, "")
		if code := r.run(cmd); code != ExitOK {
			t.Fatalf("%s: exit %d: %s", cmd, code, r.text())
		}
		got := r.files[listFile]
		if !strings.HasPrefix(got, ListHeader+"\n") || !strings.Contains(got, "quillworks-old") {
			t.Fatalf("%s wrote a header-less list back as %q", cmd, got)
		}
		if strings.Count(got, ListHeader) != 1 {
			t.Fatalf("%s wrote the header more than once: %q", cmd, got)
		}
	}
}

// A scan says which list file it read and how many terms it holds, never a term.
func TestAScanNamesTheListFileAndCountsAndNeverATerm(t *testing.T) {
	r := newRig(true, map[string]proc.Result{stagedKey: {Stdout: "+++ b/x\n"}, "pingbus status": {Stdout: status}}, files{}, "")
	if code := r.run("staged"); code != ExitOK {
		t.Fatalf("exit %d: %s", code, r.text())
	}
	if !strings.Contains(r.errOut.String(), "private-names: term list "+listFile+": ") {
		t.Fatalf("the list file is not named: %s", r.text())
	}
	if lower := strings.ToLower(r.text()); strings.Contains(lower, "zebra") || strings.Contains(lower, "acme") {
		t.Fatalf("a term was printed: %s", r.text())
	}
}

// In a linked worktree the toplevel is the worktree and the git directory is its own, but the list
// is the common directory's: the one file every checkout of the repository shares.
func TestALinkedWorktreeReadsAndWritesOnlyTheCommonDirList(t *testing.T) {
	answers := map[string]proc.Result{
		stagedKey:                       {Stdout: "+++ b/x\n"},
		"pingbus status":                {Stdout: status},
		"git rev-parse --show-toplevel": {Stdout: "/work/linked\n"},
	}
	fl := files{listFile: Format([]Term{{SourceMember, "quillworks-old"}})}
	r := newRig(true, answers, fl, "")
	r.env.Cwd = "/work/linked"
	if code := r.run("staged"); code != ExitOK {
		t.Fatalf("exit %d: %s", code, r.text())
	}
	for path := range r.files {
		if strings.HasPrefix(path, "/repo/.git/worktrees/") || strings.HasPrefix(path, "/work/") {
			t.Fatalf("a file was written outside the common dir: %s", path)
		}
	}
	if !strings.Contains(r.files[listFile], "quillworks-old") {
		t.Fatal("the common dir's stored term was not kept")
	}
}
