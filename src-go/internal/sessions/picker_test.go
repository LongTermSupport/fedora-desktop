package sessions

import (
	"cmp"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/execx"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/registry"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/sessclose"
)

// pickerRig scripts fzf from a queue of "<key>|<choice>" answers, as the bash suite's fake does:
// <choice> is a session name (the row starting with it), YES, EXIT or ABORT. Every call's argv
// and rows are kept.
type pickerRig struct {
	h       *harness
	answers []string
	argv    []string
	args    [][]string
	shown   []string
	drains  []bool // whether each screen discarded the keys typed before it drew
	n       int
}

func newPickerRig(h *harness, answers ...string) *pickerRig {
	r := &pickerRig{h: h, answers: answers}
	h.fake.OnFunc([]string{"fzf"}, r.answer)
	h.tty = true
	return r
}

func (r *pickerRig) answer(c execx.Cmd) (execx.Result, error) {
	rows, err := io.ReadAll(c.Stdin)
	if err != nil {
		return execx.Result{}, err
	}
	r.argv = append(r.argv, strings.Join(c.Args, " "))
	r.args = append(r.args, c.Args)
	r.shown = append(r.shown, string(rows))
	r.drains = append(r.drains, c.DrainInput)
	if r.n >= len(r.answers) {
		return execx.Result{ExitCode: 2, Stderr: []byte("no answer queued")}, nil
	}
	key, choice, found := strings.Cut(r.answers[r.n], "|")
	if !found {
		key, choice = "", key
	}
	r.n++
	items := strings.Split(string(rows), "\n")
	if slices.Contains(c.Args, "--read0") {
		items = strings.Split(string(rows), "\x00")
	}
	var row string
	switch choice {
	case "ABORT":
		return execx.Result{ExitCode: 130}, nil
	case "EXIT":
		row = "Exit"
	case "YES":
		row = firstWithPrefix(items, "Yes, ")
	default:
		// A session's card starts with its name and then a space or its next line; a name wider
		// than the window is carried onto the card's next lines.
		row = cmp.Or(firstWithPrefix(items, choice+" "), firstWithPrefix(items, choice+"\n"), firstUnwrapped(items, choice))
	}
	out := row + "\n"
	if strings.Contains(strings.Join(c.Args, " "), "--expect") {
		out = key + "\n" + out
	}
	return execx.Result{Stdout: []byte(out)}, nil
}

// firstUnwrapped is the first item that starts with name once its wrapping is taken out.
func firstUnwrapped(items []string, name string) string {
	for _, item := range items {
		if strings.HasPrefix(strings.Join(strings.Fields(item), ""), name) {
			return item
		}
	}
	return ""
}

// firstWithPrefix is the first of the items fed to fzf (lines, or cards) that starts with prefix.
func firstWithPrefix(items []string, prefix string) string {
	for _, item := range items {
		if strings.HasPrefix(item, prefix) {
			return item
		}
	}
	return ""
}

// server is a scripted tmux server: sessions with clients, the single-attach hook, and what the
// last attach did.
type server struct {
	h       *harness
	clients map[string][]string // session -> "tty activity" lines
	// onAttach lets a test change the world as attach-session runs.
	onAttach func(name string)
	attached []string
}

// target is the session a tmux command names: "=name" is its fifth word, after -L ccy <sub> -t.
func target(c execx.Cmd) string { return strings.TrimPrefix(c.Args[4], "=") }

func newServer(h *harness) *server {
	s := &server{h: h, clients: map[string][]string{}}
	tmux := func(sub string, fn func(execx.Cmd) execx.Result) {
		h.fake.OnFunc([]string{"tmux", "-L", "ccy", sub}, func(c execx.Cmd) (execx.Result, error) { return fn(c), nil })
	}
	tmux("list-clients", func(c execx.Cmd) execx.Result {
		lines, ok := s.clients[target(c)]
		if !ok {
			return execx.Result{ExitCode: 1, Stderr: []byte("can't find session: " + target(c))}
		}
		return execx.Result{Stdout: []byte(strings.Join(lines, "\n") + "\n")}
	})
	tmux("detach-client", func(c execx.Cmd) execx.Result {
		s.clients[target(c)] = nil
		return execx.Result{}
	})
	tmux("set-hook", func(execx.Cmd) execx.Result { return execx.Result{} })
	tmux("attach-session", func(c execx.Cmd) execx.Result {
		s.attached = append(s.attached, target(c))
		if s.onAttach != nil {
			s.onAttach(target(c))
		}
		return execx.Result{}
	})
	tmux("kill-session", func(c execx.Cmd) execx.Result {
		if _, ok := s.clients[target(c)]; !ok {
			return execx.Result{ExitCode: 1, Stderr: []byte("can't find session: " + target(c))}
		}
		delete(s.clients, target(c))
		return execx.Result{}
	})
	h.tmuxOut("list-panes", "")
	return s
}

// listSessions publishes the sessions: "name:tty" is attached to tty, idle three hours.
func (s *server) listSessions(dir string, specs ...string) {
	lines := make([]string, 0, len(specs))
	s.clients = map[string][]string{}
	for _, spec := range specs {
		name, tty, attached := strings.Cut(spec, ":")
		count := 0
		s.clients[name] = nil
		if attached {
			count = 1
			s.clients[name] = []string{tty + " " + strconv.FormatInt(s.h.clock.Unix()-3*3600-120, 10)}
		}
		lines = append(lines, fmt.Sprintf("%s %d %s", name, count, dir))
	}
	s.h.sessions(lines...)
}

func (s *server) did(prefix string) int { return s.h.count("tmux -L ccy " + prefix) }

// inProject makes git say the working directory is a work tree.
func inProject(h *harness) {
	h.fake.On([]string{"git", "rev-parse"}, execx.Result{Stdout: []byte("true\n")})
}

func notInProject(h *harness) {
	h.fake.On([]string{"git", "rev-parse"}, execx.Result{ExitCode: 128, Stderr: []byte("fatal: not a git repository")})
}

func TestThePickerNeedsATerminalAndSaysWhyOnStderr(t *testing.T) {
	h := newHarness(t)
	exitCodeIs(t, h.run(), 1, h)
	if h.stderr() != "ccy-sessions needs a terminal: it attaches sessions to the one you are in. ccy-sessions --list prints the table instead.\n" || h.stdout() != "" {
		t.Fatalf("stdout %q stderr %q", h.stdout(), h.stderr())
	}
	if len(h.ran()) != 0 {
		t.Fatalf("nothing runs: %v", h.ran())
	}
	exitCodeIs(t, h.run(""), 1, h) // an empty first word is the picker too
}

// Every action is a visible line (CLAUDE/InteractiveScripts.md rule 14): the list's own row starts
// ccy here, each session's menu attaches, takes over or ends it, and fzf takes no key but theirs.
func TestThePickerListsEveryActionAndTakesOnlyTheirKeys(t *testing.T) {
	h := newHarness(t)
	s := newServer(h)
	s.listSessions("/srv/a", "ccy-a:/dev/pts/3")
	notInProject(h)
	rig := newPickerRig(h, "|ABORT")
	exitCodeIs(t, h.run(), 0, h)
	if len(rig.argv) != 1 {
		t.Fatalf("%v", rig.argv)
	}
	contains(t, "argv", rig.argv[0], "--expect=ctrl-n,ctrl-t,ctrl-x", "--border-label= CCY sessions ",
		"--header=Sessions\n1 running · ~/proj is not a project folder\n───")
	// The header is wrapped to the window, so it is read with its line breaks as spaces.
	contains(t, "header", flat(rig.argv[0]),
		"Enter lists what can be done to the session Ctrl-T take it over Ctrl-X end it Ctrl-N start a new one Esc or q quit",
		`"open elsewhere" is attached in another terminal: taking it over detaches that terminal and attaches this one; the session keeps running`,
		`CPU: since the list last redrew ("-" until it has), 100% is one core`,
		`"team-x: coordinator": a team the session is in, and its role there: coordinator, worker or host, or "role not recorded" where its membership names none`,
		`network, token, SSH key: what its container is on and was started with — "no container" and "-" mean nothing to ask`)
	contains(t, "rows", flat(rig.shown[0]),
		"Start a new ccy session here: unavailable, ~/proj is not a project folder (no git repository) (Ctrl-N)")
}

// flat is text with every run of white space one space: wrapped text read as it was written.
func flat(text string) string { return strings.Join(strings.Fields(text), " ") }

// A redraw must not wait out a CPU sampling interval, so the picker measures against its last draw.
func TestThePickerKeepsItsCPUSamplesBetweenRedraws(t *testing.T) {
	h := newHarness(t)
	s := newServer(h)
	s.listSessions("/srv/a", "ccy-a")
	notInProject(h)
	newPickerRig(h, "|ABORT")
	if h.app.Probe.KeepSamples {
		t.Fatal("a one-off listing takes two samples")
	}
	exitCodeIs(t, h.run(), 0, h)
	if !h.app.Probe.KeepSamples {
		t.Fatal("the picker redraws, so it must not sample twice per redraw")
	}
}

func TestThePickerOffersANewSessionRowInAProject(t *testing.T) {
	h := newHarness(t)
	s := newServer(h)
	s.listSessions("/srv/a", "ccy-a")
	inProject(h)
	rig := newPickerRig(h, "|ABORT")
	exitCodeIs(t, h.run(), 0, h)
	contains(t, "rows", rig.shown[0], "Start a new ccy session in ~/proj   (Ctrl-N)")
}

func TestEnterAttachesADetachedSessionAndExitsWhenTheUserLeavesIt(t *testing.T) {
	h := newHarness(t)
	s := newServer(h)
	s.listSessions("/srv/a", "ccy-a", "ccy-b")
	notInProject(h)
	rig := newPickerRig(h, "|ccy-b", "|Attach")
	exitCodeIs(t, h.run(), 0, h)
	contains(t, "menu", rig.shown[1], "Attach it here", "Take it over here", "(Ctrl-T)", "End it, and everything running in it   (Ctrl-X)")
	if len(s.attached) != 1 || s.attached[0] != "ccy-b" || s.did("set-hook") != 1 {
		t.Fatalf("attached %v, ran %v", s.attached, h.ran())
	}
	contains(t, "attach", h.stderr(), "Attaching to 'ccy-b'.", "Detached. 'ccy-b' keeps running")
}

func TestEnterOnASessionThatEndedWhileAttachedExitsZero(t *testing.T) {
	h := newHarness(t)
	s := newServer(h)
	s.listSessions("/srv/a", "ccy-a")
	notInProject(h)
	newPickerRig(h, "|ccy-a", "|Attach")
	s.onAttach = func(name string) { delete(s.clients, name) }
	exitCodeIs(t, h.run(), 0, h)
	contains(t, "ended", h.stderr(), "'ccy-a' has ended.")
}

func TestAnOpenElsewhereRowsMenuOffersTakingItOverNotAttaching(t *testing.T) {
	h := newHarness(t)
	s := newServer(h)
	s.listSessions("/srv/a", "ccy-a:/dev/pts/3")
	notInProject(h)
	rig := newPickerRig(h, "|ccy-a", "|Back", "|ABORT")
	exitCodeIs(t, h.run(), 0, h)
	contains(t, "menu", rig.shown[1], "Take it over here", "End it", "Back to the list")
	lacks(t, "menu", rig.shown[1], "Attach it here")
	if len(s.attached) != 0 || rig.n != 3 {
		t.Fatalf("attached %v after %d picks", s.attached, rig.n)
	}
}

func TestARowIsOpenElsewhereByItsDataNotByItsText(t *testing.T) {
	// Spec bug 9.9: a session in a directory named for the phrase is still detached.
	h := newHarness(t)
	s := newServer(h)
	s.listSessions("/srv/open elsewhere", "ccy-open")
	notInProject(h)
	newPickerRig(h, "|ccy-open", "|Attach")
	exitCodeIs(t, h.run(), 0, h)
	if len(s.attached) != 1 {
		t.Fatalf("attached %v", s.attached)
	}
}

func TestCtrlTTakesOverAnOpenSessionAfterAYes(t *testing.T) {
	h := newHarness(t)
	s := newServer(h)
	s.listSessions("/srv/a", "ccy-a:/dev/pts/3", "ccy-b")
	notInProject(h)
	rig := newPickerRig(h, "ctrl-t|ccy-a", "|YES")
	exitCodeIs(t, h.run(), 0, h)
	if h.count("tmux -L ccy detach-client -s =ccy-a") != 1 || len(s.attached) != 1 || s.attached[0] != "ccy-a" {
		t.Fatalf("%v", h.ran())
	}
	contains(t, "question", rig.argv[1], "--border-label= Sessions ", "--bind=start:last",
		"--header=Sessions › ccy-a › Take over\nsession ccy-a · open on /dev/pts/3 (idle 3 h)\n───")
	// The question is wrapped to the window, so it is read with its line breaks as spaces.
	contains(t, "question", flat(rig.argv[1]),
		"Take over ccy-a? It is open on /dev/pts/3 (idle 3 h). That terminal is detached, not closed, and the session keeps running.")
	contains(t, "yes row", rig.shown[1], "Yes, take over 'ccy-a'")
	if h.count("tmux -L ccy kill") != 0 {
		t.Fatal("no session is killed")
	}
}

func TestCtrlTDeclinedChangesNothingAndCostsNoTry(t *testing.T) {
	h := newHarness(t)
	s := newServer(h)
	s.listSessions("/srv/a", "ccy-a:/dev/pts/3")
	notInProject(h)
	rig := newPickerRig(h, "ctrl-t|ccy-a", "|EXIT", "ctrl-t|ccy-a", "|EXIT", "ctrl-t|ccy-a", "|EXIT", "ctrl-t|ccy-a", "|EXIT", "|ABORT")
	exitCodeIs(t, h.run(), 0, h)
	if rig.n != 9 || s.did("detach-client") != 0 || len(s.attached) != 0 {
		t.Fatalf("picks %d, ran %v", rig.n, h.ran())
	}
	contains(t, "declined", h.stderr(), "Left 'ccy-a' where it is.")
}

func TestCtrlTOnADetachedSessionJustAttachesIt(t *testing.T) {
	h := newHarness(t)
	s := newServer(h)
	s.listSessions("/srv/a", "ccy-b")
	notInProject(h)
	rig := newPickerRig(h, "ctrl-t|ccy-b")
	exitCodeIs(t, h.run(), 0, h)
	if rig.n != 1 || s.did("detach-client") != 0 || len(s.attached) != 1 {
		t.Fatalf("picks %d ran %v", rig.n, h.ran())
	}
}

func TestCtrlTOnAClientTheRowDoesNotCountStillTakesItOver(t *testing.T) {
	h := newHarness(t)
	s := newServer(h)
	s.listSessions("/srv/a", "ccy-c")
	s.clients["ccy-c"] = []string{fmt.Sprintf("/dev/pts/4 %d", h.clock.Unix()-600)}
	notInProject(h)
	rig := newPickerRig(h, "ctrl-t|ccy-c", "|YES")
	exitCodeIs(t, h.run(), 0, h)
	contains(t, "question", rig.argv[1], "/dev/pts/4 (idle 10 min)")
	if s.did("detach-client") != 1 || len(s.attached) != 1 {
		t.Fatalf("%v", h.ran())
	}
}

func TestCtrlTOnASessionThatEndedMeanwhileRefreshesTheList(t *testing.T) {
	h := newHarness(t)
	s := newServer(h)
	s.listSessions("/srv/a", "ccy-a:/dev/pts/3")
	notInProject(h)
	newPickerRig(h, "ctrl-t|ccy-a", "|ABORT")
	h.fake.OnFunc([]string{"tmux", "-L", "ccy", "list-clients"}, func(execx.Cmd) (execx.Result, error) {
		return execx.Result{ExitCode: 1, Stderr: []byte("can't find session: ccy-a")}, nil
	})
	exitCodeIs(t, h.run(), 0, h)
	contains(t, "gone", h.stderr(), "'ccy-a' has ended — the list has been refreshed.")
}

func TestCtrlTStopsOnAnyOtherFailureReadingTheTerminals(t *testing.T) {
	h := newHarness(t)
	s := newServer(h)
	s.listSessions("/srv/a", "ccy-a:/dev/pts/3")
	notInProject(h)
	newPickerRig(h, "ctrl-t|ccy-a")
	h.fake.On([]string{"tmux", "-L", "ccy", "list-clients"}, execx.Result{ExitCode: 1, Stderr: []byte("protocol version mismatch")})
	exitCodeIs(t, h.run(), 1, h)
	contains(t, "error", h.stderr(), "could not list the terminals on 'ccy-a'")
}

func TestThreeTakeOversThatDidNotAttachNameThemInTheLastWord(t *testing.T) {
	h := newHarness(t)
	s := newServer(h)
	s.listSessions("/srv/a", "ccy-a:/dev/pts/3", "ccy-b:/dev/pts/4", "ccy-c:/dev/pts/5", "ccy-d:/dev/pts/6")
	notInProject(h)
	// The session ends as it is detached: its other terminal was told to leave, and nothing was attached.
	h.fake.OnFunc([]string{"tmux", "-L", "ccy", "detach-client"}, func(c execx.Cmd) (execx.Result, error) {
		delete(s.clients, target(c))
		return execx.Result{}, nil
	})
	newPickerRig(h, "ctrl-t|ccy-a", "|YES", "ctrl-t|ccy-b", "|YES", "ctrl-t|ccy-c", "|YES")
	exitCodeIs(t, h.run(), 1, h)
	contains(t, "last word", h.stderr(), "Nothing attached after 3 tries. A take-over was tried on ccy-a ccy-b ccy-c; what each one did is above.",
		"The list has been refreshed.")
	lacks(t, "last word", h.stderr(), "Nothing changed")
	if s.did("detach-client") != 3 {
		t.Fatalf("three terminals were detached: %v", h.ran())
	}
}

func TestACtrlTWhoseAttachWasKickedBackEndsThePicker(t *testing.T) {
	h := newHarness(t)
	s := newServer(h)
	s.listSessions("/srv/a", "ccy-a:/dev/pts/3")
	notInProject(h)
	s.onAttach = func(name string) { s.clients[name] = []string{"/dev/pts/9 1"} }
	newPickerRig(h, "ctrl-t|ccy-a", "|YES")
	exitCodeIs(t, h.run(), 1, h)
	contains(t, "kicked", h.stderr(), "was not attached")
}

func TestACtrlTWhoseDetachIsRefusedAndTheOtherTerminalStaysEndsThePicker(t *testing.T) {
	h := newHarness(t)
	s := newServer(h)
	s.listSessions("/srv/a", "ccy-a:/dev/pts/3")
	notInProject(h)
	h.fake.OnFunc([]string{"tmux", "-L", "ccy", "detach-client"}, func(execx.Cmd) (execx.Result, error) {
		return execx.Result{ExitCode: 1, Stderr: []byte("server exited unexpectedly")}, nil
	})
	newPickerRig(h, "ctrl-t|ccy-a", "|YES")
	exitCodeIs(t, h.run(), 1, h)
	contains(t, "refused", h.stderr(), "could not detach 'ccy-a' from /dev/pts/3 (idle 3 h): server exited unexpectedly")
	if len(s.attached) != 0 {
		t.Fatal("nothing attached")
	}
}

func TestACtrlTWhoseSessionIsTakenAgainBeforeTheAttachRefreshesTheList(t *testing.T) {
	h := newHarness(t)
	s := newServer(h)
	s.listSessions("/srv/a", "ccy-a:/dev/pts/3")
	notInProject(h)
	calls := 0
	h.fake.OnFunc([]string{"tmux", "-L", "ccy", "list-clients"}, func(execx.Cmd) (execx.Result, error) {
		calls++
		// Two looks find the old terminal (the question's, the take-over's); once detached it is
		// gone; the attach's own look finds a third terminal that got there first.
		switch calls {
		case 1, 2:
			return execx.Result{Stdout: []byte("/dev/pts/3 1\n")}, nil
		case 3:
			return execx.Result{}, nil
		}
		return execx.Result{Stdout: []byte("/dev/pts/9 1\n")}, nil
	})
	newPickerRig(h, "ctrl-t|ccy-a", "|YES", "|ABORT")
	exitCodeIs(t, h.run(), 0, h)
	contains(t, "taken again", h.stderr(), "is open in another terminal, or gone", "The list has been refreshed.")
}

func TestCtrlXEndsASessionAndItsRecordAfterAYesAndCostsNoTry(t *testing.T) {
	h := newHarness(t)
	s := newServer(h)
	s.listSessions("/srv/a", "ccy-a", "ccy-b")
	notInProject(h)
	a := realDir(t, h, "a")
	file := record(t, h, registry.Record{Name: "ccy-a", Dir: a, Launcher: "/l", Prefix: "ccy", Restore: true})
	// Three declined Ctrl-X, one confirmed, and then Esc: none of them used a try.
	rig := newPickerRig(h, "ctrl-x|ccy-b", "|EXIT", "ctrl-x|ccy-b", "|EXIT", "ctrl-x|ccy-b", "|EXIT", "ctrl-x|ccy-a", "|YES", "|ABORT")
	exitCodeIs(t, h.run(), 0, h)
	if rig.n != 9 || h.count("tmux -L ccy kill-session -t =ccy-a") != 1 || h.count("tmux -L ccy kill-session -t =ccy-b") != 0 {
		t.Fatalf("picks %d ran %v", rig.n, h.ran())
	}
	if _, err := os.Stat(file); err == nil {
		t.Fatal("the record goes with the session")
	}
	contains(t, "ended", h.stderr(), "Ended 'ccy-a'.", "Kept 'ccy-b'.")
	contains(t, "question", rig.argv[7], "End ccy-a? Everything running in it will be killed.", "--border-label= Sessions ",
		"--header=Sessions › ccy-a › End\nsession ccy-a\n───")
}

// Plan 00177 Task 12.3: ending a session kills everything in it, so its question starts on no key
// typed before it drew; the list after a No (a leave) drains too, and the list after a yes keeps
// the keys typed ahead.
func TestTheEndQuestionAndTheListAfterALeaveDiscardKeysTypedBeforeThem(t *testing.T) {
	h := newHarness(t)
	s := newServer(h)
	s.listSessions("/srv/a", "ccy-a", "ccy-b")
	notInProject(h)
	realDir(t, h, "a")
	rig := newPickerRig(h, "ctrl-x|ccy-b", "|EXIT", "ctrl-x|ccy-a", "|YES", "|ABORT")
	exitCodeIs(t, h.run(), 0, h)
	if want := []bool{false, true, true, true, false}; !slices.Equal(rig.drains, want) {
		t.Fatalf("drains %v, want %v", rig.drains, want)
	}
}

func TestCtrlXOnASessionThatAlreadyEndedRemovesItsRecordAndGoesOn(t *testing.T) {
	// Spec bug 9.5: a session gone since the list was drawn is not a reason to abort the picker.
	h := newHarness(t)
	s := newServer(h)
	s.listSessions("/srv/a", "ccy-a")
	notInProject(h)
	a := realDir(t, h, "a")
	file := record(t, h, registry.Record{Name: "ccy-a", Dir: a, Launcher: "/l", Prefix: "ccy", Restore: true})
	delete(s.clients, "ccy-a") // gone for kill-session, still listed
	newPickerRig(h, "ctrl-x|ccy-a", "|YES", "|ABORT")
	exitCodeIs(t, h.run(), 0, h)
	contains(t, "gone", h.stderr(), "'ccy-a' had already ended.")
	if _, err := os.Stat(file); err == nil {
		t.Fatal("its record is removed")
	}
}

func TestCtrlXStopsWhenTheSessionCannotBeEndedOrItsRecordRemoved(t *testing.T) {
	h := newHarness(t)
	s := newServer(h)
	s.listSessions("/srv/a", "ccy-a")
	notInProject(h)
	h.fake.On([]string{"tmux", "-L", "ccy", "kill-session"}, execx.Result{ExitCode: 1, Stderr: []byte("protocol error")})
	newPickerRig(h, "ctrl-x|ccy-a", "|YES")
	exitCodeIs(t, h.run(), 1, h)
	contains(t, "kill", h.stderr(), "could not end 'ccy-a'")

	h = newHarness(t)
	s = newServer(h)
	s.listSessions("/srv/a", "ccy-a")
	notInProject(h)
	newPickerRig(h, "ctrl-x|ccy-a", "|YES")
	regdir, err := registry.Dir(h.app.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	// A directory with something in it where the record should be makes the removal fail.
	if err = os.MkdirAll(filepath.Join(regdir, "ccy-a", "x"), 0o700); err != nil {
		t.Fatal(err)
	}
	exitCodeIs(t, h.run(), 1, h)
}

// closingFake stands in for sessclose: it records what it was asked to close and answers.
type closingFake struct {
	asked  []sessclose.Target
	answer sessclose.Result
}

func (c *closingFake) Close(_ context.Context, targets []sessclose.Target) []sessclose.Result {
	c.asked = append(c.asked, targets...)
	out := make([]sessclose.Result, len(targets))
	for i, t := range targets {
		out[i] = c.answer
		out[i].Name = t.Name
	}
	return out
}

func (c *closingFake) Limits() sessclose.Waits { return sessclose.DefaultWaits }

// hostTurnWait is what a close of a session on this host says of its waits and their bound
// (sessclose C4, C8): ccy-sessions lists only this host's sessions.
const hostTurnWait = "A session in the middle of a turn is given up to 300 s from the start of the wait to finish it, " +
	"and is never interrupted while it runs; one never seen busy whose prompt is not ready within 30 s is not waited on " +
	"longer. A session still not ready at its bound is stopped (its tmux session killed)."

// Plan 00191 Task 4.12: a session's menu closes it through sessclose, compacting first or not,
// after a yes/no; nothing is killed here, and the list comes back.
func TestCloseOnASessionClosesItThroughSessclose(t *testing.T) {
	for _, tc := range []struct {
		choice, question string
		noCompact        bool
		answer           sessclose.Result
		said             string
	}{
		{
			"Close it:", "Close ccy-a? It is compacted (/compact), then sent /exit. " + hostTurnWait, false,
			sessclose.Result{Outcome: sessclose.Exited, Note: "compacted first"},
			"Closed 'ccy-a': exited cleanly; compacted first.",
		},
		{
			"Close it without", "Close ccy-a? It is sent /exit, without compacting. " + hostTurnWait, true,
			sessclose.Result{Outcome: sessclose.Failed, Note: "its input box holds unsent text"},
			"'ccy-a' was not closed: its input box holds unsent text.",
		},
	} {
		h := newHarness(t)
		s := newServer(h)
		s.listSessions("/srv/a", "ccy-a")
		notInProject(h)
		fake := &closingFake{answer: tc.answer}
		h.app.Closer = fake
		rig := newPickerRig(h, "|ccy-a", "|"+tc.choice, "|YES", "|ABORT")
		exitCodeIs(t, h.run(), 0, h)
		contains(t, "menu", flat(rig.shown[1]), "Close it: /compact, then /exit (it ends cleanly, and its next resume starts small)",
			"Close it without compacting: /exit only")
		contains(t, "question", flat(rig.argv[2]), tc.question)
		if want := []sessclose.Target{{Name: "ccy-a", NoCompact: tc.noCompact}}; !slices.Equal(fake.asked, want) {
			t.Fatalf("%s: asked %+v", tc.choice, fake.asked)
		}
		if h.count("tmux -L ccy kill-session") != 0 || rig.n != 4 {
			t.Fatalf("%s: picks %d ran %v", tc.choice, rig.n, h.ran())
		}
		contains(t, "said", h.stderr(), tc.said, hostTurnWait)
	}
}

// A No closes nothing.
func TestCloseDeclinedClosesNothing(t *testing.T) {
	h := newHarness(t)
	s := newServer(h)
	s.listSessions("/srv/a", "ccy-a")
	notInProject(h)
	fake := &closingFake{}
	h.app.Closer = fake
	newPickerRig(h, "|ccy-a", "|Close it:", "|EXIT", "|ABORT")
	exitCodeIs(t, h.run(), 0, h)
	if len(fake.asked) != 0 {
		t.Fatalf("asked %+v", fake.asked)
	}
	contains(t, "kept", h.stderr(), "Kept 'ccy-a'.")
}

func TestCtrlNInAProjectStartsCcyHereByReplacingTheProcess(t *testing.T) {
	h := newHarness(t)
	s := newServer(h)
	s.listSessions("/srv/a", "ccy-a")
	inProject(h)
	newPickerRig(h, "ctrl-n|ccy-a")
	exitCodeIs(t, h.run(), 0, h)
	execs := h.fake.Execs()
	if len(execs) != 1 || execs[0].Name != "/var/local/claude-yolo/claude-yolo" || len(execs[0].Args) != 0 {
		t.Fatalf("execs %+v", execs)
	}
	contains(t, "starting", h.stderr(), "Starting ccy in ~/proj.")
}

func TestCtrlNThatCannotStartTheLauncherFails(t *testing.T) {
	h := newHarness(t)
	s := newServer(h)
	s.listSessions("/srv/a", "ccy-a")
	inProject(h)
	newPickerRig(h, "ctrl-n|ccy-a")
	h.fake.ExecError(&execx.NotInstalledError{Name: "claude-yolo"})
	exitCodeIs(t, h.run(), 1, h)
	contains(t, "exec", h.stderr(), "claude-yolo is not installed")
}

func TestCtrlNOutsideAProjectSaysSoAndCountsATry(t *testing.T) {
	h := newHarness(t)
	s := newServer(h)
	s.listSessions("/srv/a", "ccy-a")
	notInProject(h)
	newPickerRig(h, "ctrl-n|ccy-a", "ctrl-n|ccy-a", "ctrl-n|ccy-a")
	exitCodeIs(t, h.run(), 1, h)
	contains(t, "outside", h.stderr(), "~/proj is not a project folder (no git repository), so ccy cannot be started here.",
		"Nothing attached after 3 tries. Nothing changed.")
	if len(h.fake.Execs()) != 0 {
		t.Fatal("nothing started")
	}
}

func TestWithNoSessionsInAProjectItOffersToStartCcy(t *testing.T) {
	h := newHarness(t)
	s := newServer(h)
	s.listSessions("/srv/a")
	inProject(h)
	rig := newPickerRig(h, "|YES")
	exitCodeIs(t, h.run(), 0, h)
	contains(t, "offer", rig.argv[0], "No sessions are running. Start ccy in ~/proj?", "--border-label= Sessions ",
		"--header=Sessions › Start ccy\n0 running · in ~/proj\n───")
	contains(t, "yes row", rig.shown[0], "Yes, start ccy here")
	if len(h.fake.Execs()) != 1 {
		t.Fatalf("execs %v", h.fake.Execs())
	}

	h = newHarness(t)
	s = newServer(h)
	s.listSessions("/srv/a")
	inProject(h)
	newPickerRig(h, "|EXIT")
	exitCodeIs(t, h.run(), 0, h)
	if len(h.fake.Execs()) != 0 {
		t.Fatal("declined")
	}
}

// inLxcCheckout makes the working directory a checkout inside LXC container box's root
// filesystem (under the default LXC path), seen from the host; it returns the top as shown.
func inLxcCheckout(h *harness) string {
	top := "/var/lib/lxc/box/rootfs/srv/proj"
	h.fake.On([]string{"git", "rev-parse", "--is-inside-work-tree"}, execx.Result{Stdout: []byte("true\n")})
	h.fake.On([]string{"git", "rev-parse", "--show-toplevel"}, execx.Result{Stdout: []byte(top + "\n")})
	return top
}

func TestThePickerNeverStartsASessionInAContainersCheckout(t *testing.T) {
	h := newHarness(t)
	s := newServer(h)
	s.listSessions("/srv/a", "ccy-a")
	top := inLxcCheckout(h)
	rig := newPickerRig(h, "ctrl-n|ccy-a", "ctrl-n|ccy-a", "ctrl-n|ccy-a")
	exitCodeIs(t, h.run(), 1, h)
	contains(t, "rows", flat(rig.shown[0]), "Start a new ccy session here: unavailable, "+top+" is LXC container box's checkout")
	contains(t, "argv", rig.argv[0], "--header=Sessions\n1 running · no new session can start in ~/proj\n───")
	contains(t, "stderr", h.stderr(), top+" is LXC container box's checkout", "ccy-teams lxc-add", "Nothing attached after 3 tries.")
	if len(h.fake.Execs()) != 0 {
		t.Fatalf("started %v", h.fake.Execs())
	}
}

func TestWithNoSessionsInAContainersCheckoutItOffersNothingThere(t *testing.T) {
	h := newHarness(t)
	s := newServer(h)
	s.listSessions("/srv/a")
	top := inLxcCheckout(h)
	rig := newPickerRig(h, "|YES")
	exitCodeIs(t, h.run(), 0, h)
	if len(rig.argv) != 0 || len(h.fake.Execs()) != 0 {
		t.Fatalf("offered %v started %v", rig.argv, h.fake.Execs())
	}
	contains(t, "stderr", h.stderr(), "No CCY or cc sessions are running.", top+" is LXC container box's checkout")
}

func TestWithNoSessionsOutsideAProjectItSaysHowToStartOne(t *testing.T) {
	h := newHarness(t)
	s := newServer(h)
	s.listSessions("/srv/a")
	notInProject(h)
	h.tty = true
	exitCodeIs(t, h.run(), 0, h)
	contains(t, "none", h.stderr(), "No CCY or cc sessions are running. Start one with ccy or cc in a project directory.")
}

func TestThePickerStopsWhenTheListCannotBeRead(t *testing.T) {
	h := newHarness(t)
	h.tmuxFail("list-sessions", "lost server")
	h.tmuxOut("list-panes", "")
	h.tty = true
	exitCodeIs(t, h.run(), 1, h)
}

func TestAnFzfThatFailsOrIsMissingIsAFailureNotAnEsc(t *testing.T) {
	// Spec bugs 9.1 and 9.2.
	h := newHarness(t)
	s := newServer(h)
	s.listSessions("/srv/a", "ccy-a")
	notInProject(h)
	newPickerRig(h)
	exitCodeIs(t, h.run(), 1, h)
	contains(t, "crash", h.stderr(), "fzf")

	h = newHarness(t)
	s = newServer(h)
	s.listSessions("/srv/a", "ccy-a")
	notInProject(h)
	h.tty = true
	h.fake.OnError([]string{"fzf"}, &execx.NotInstalledError{Name: "fzf"})
	exitCodeIs(t, h.run(), 1, h)
	contains(t, "missing", h.stderr(), "ERROR: fzf is not installed; playbooks/imports/play-claude-yolo.yml installs it.")
}

func TestAConfirmThatFailsStopsThePicker(t *testing.T) {
	h := newHarness(t)
	s := newServer(h)
	s.listSessions("/srv/a", "ccy-a")
	notInProject(h)
	newPickerRig(h, "ctrl-x|ccy-a") // no answer queued for the confirm: fzf exits 2
	exitCodeIs(t, h.run(), 1, h)
}

func TestAnAttachThatFailsToStartIsReportedAsThatNotAsATakenSession(t *testing.T) {
	// Spec bugs 9.4 and 9.6: a tmux failure is reported as itself.
	h := newHarness(t)
	s := newServer(h)
	s.listSessions("/srv/a", "ccy-a")
	notInProject(h)
	h.fake.On([]string{"tmux", "-L", "ccy", "set-hook"}, execx.Result{ExitCode: 1, Stderr: []byte("no server running")})
	newPickerRig(h, "|ccy-a", "|Attach", "|ABORT")
	exitCodeIs(t, h.run(), 0, h)
	contains(t, "hook", h.stderr(), "no server running", "The list has been refreshed.")
	lacks(t, "hook", h.stderr(), "was taken or ended just now")
}

func TestAnAttachRefusedBecauseSomeoneGotThereFirstSaysSo(t *testing.T) {
	h := newHarness(t)
	s := newServer(h)
	s.listSessions("/srv/a", "ccy-a")
	notInProject(h)
	calls := 0
	h.fake.OnFunc([]string{"tmux", "-L", "ccy", "list-clients"}, func(execx.Cmd) (execx.Result, error) {
		calls++
		if calls == 1 {
			return execx.Result{Stdout: []byte("/dev/pts/9 1\n")}, nil
		}
		return execx.Result{}, nil
	})
	newPickerRig(h, "|ccy-a", "|Attach", "|ABORT")
	exitCodeIs(t, h.run(), 0, h)
	contains(t, "refused", h.stderr(), "ERROR: 'ccy-a' is open in another terminal, or gone. It can be attached from one terminal only.",
		"'ccy-a' was taken or ended just now — the list has been refreshed.")
}

func TestAnAttachKickedByTheHookIsATry(t *testing.T) {
	h := newHarness(t)
	s := newServer(h)
	s.listSessions("/srv/a", "ccy-a")
	notInProject(h)
	s.onAttach = func(name string) { s.clients[name] = []string{"/dev/pts/9 1"} }
	newPickerRig(h, "|ccy-a", "|Attach", "|ABORT")
	exitCodeIs(t, h.run(), 0, h)
	contains(t, "kicked", h.stderr(), "ERROR: 'ccy-a' is open in another terminal, so this terminal was not attached to it.")
	lacks(t, "kicked", h.stderr(), "was taken or ended just now")
}
