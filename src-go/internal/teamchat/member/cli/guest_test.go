package cli

import (
	"errors"
	"os"
	"slices"
	"strings"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/exits"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/guest"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/homefs"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/state"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/reissue"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/seat"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// guestWorld is a guest home the identity seam opens, and the member layout set-aside
// defaults to.
type guestWorld struct {
	world

	home string
}

func newGuestWorld(t *testing.T) *guestWorld {
	t.Helper()
	g := &guestWorld{home: t.TempDir() + "/home"}
	if err := os.Mkdir(g.home, 0o700); err != nil {
		t.Fatal(err)
	}
	identifyWas, offHostWas, layoutWas := identify, identifyOffHost, memberLayout
	t.Cleanup(func() { identify, identifyOffHost, memberLayout = identifyWas, offHostWas, layoutWas })
	identify, identifyOffHost = g.identifyHome, g.identifyHome
	memberLayout = func() (paths.Layout, error) { return paths.HomeLayout(g.home, g.home+"/run") }
	return g
}

// identifyHome is the identity seam over the world's home.
func (g *guestWorld) identifyHome(inv Invocation) (*guest.Identity, error) {
	user, err := paths.ParseGuestUser(inv.flags.value("user"))
	if err != nil {
		return nil, err
	}
	root, err := homefs.Open(g.home, homefs.Owned)
	return &guest.Identity{Root: root, User: user}, err
}

func (g *guestWorld) runIn(stdin string, args ...string) term.ExitCode {
	return Run(Env{Args: args, Stdin: strings.NewReader(stdin), Stdout: &g.out, Stderr: &g.err, Digest: digest})
}

// testKey is the seat key the guest verbs' tests name.
const testKey = "0123456789abcdef"

func desiredFor(t *testing.T, session string) string {
	t.Helper()
	name, err := paths.ParseSessionName(session)
	if err != nil {
		t.Fatal(err)
	}
	data, err := state.Desired{Session: name, WrittenMS: 1, Seats: []state.DesiredSeat{}, Farewell: []state.Farewell{}, Inbound: "accept"}.Encode()
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// GU1, GU4: an op prints only its CHANGED lines on stdout, and nothing when nothing changed.
func TestGuestMembershipPrintsItsChanges(t *testing.T) {
	g := newGuestWorld(t)
	desired := desiredFor(t, "lxc-"+testKey)
	if g.runIn(desired, "guest", "membership", "--user", "dev", "--key", testKey) != term.ExitOK || g.out.String() != "CHANGED\tdesired.json\n" {
		t.Fatalf("stdout %q stderr %q", g.out.String(), g.err.String())
	}
	g.out.Reset()
	if g.runIn(desired, "guest", "membership", "--user", "dev", "--key", testKey) != term.ExitOK || g.out.Len() != 0 || g.err.Len() != 0 {
		t.Fatalf("again: stdout %q stderr %q", g.out.String(), g.err.String())
	}
}

// GU3, GU5, SA1: each verb runs its op, and a refusal is the error object on stderr.
func TestGuestVerbsRunTheirOps(t *testing.T) {
	g := newGuestWorld(t)
	for _, c := range []struct {
		stdin string
		args  []string
		exit  term.ExitCode
	}{
		{"{", []string{"guest", "place-bundle", "--user", "dev", "--key", testKey}, exits.ExitConfig},
		{"", []string{"guest", "remove", "--user", "dev", "--key", testKey, "--team", "alpha"}, term.ExitOK},
		{"", []string{"seat", "set-aside", "--team", "alpha"}, term.ExitOK},
		{"", []string{"seat", "set-aside", "--team", "alpha", "--state", g.home}, term.ExitOK},
	} {
		g.out.Reset()
		g.err.Reset()
		if got := g.runIn(c.stdin, c.args...); got != c.exit || g.out.Len() != 0 {
			t.Errorf("%q: exit %d stdout %q stderr %q", c.args, got, g.out.String(), g.err.String())
		}
		if c.exit != term.ExitOK {
			if e := g.lastError(t); e.Code != exits.CodeBundle {
				t.Errorf("%q: %+v", c.args, e)
			}
		}
	}
}

// Issue 425 A1: `seat place-lxc` places an issued LXC token seat as the caller and prints its
// key, the launcher's --key; a document that is not one is refused 78 bundle with no stdout.
func TestSeatPlaceLXC(t *testing.T) {
	g := newGuestWorld(t)
	team := mustTeam(t, "alpha")
	issuer, err := paths.ParseDigest("0123456789abcdef")
	if err != nil {
		t.Fatal(err)
	}
	secret, err := seat.ParseSecret("syt_tok~1")
	if err != nil {
		t.Fatal(err)
	}
	server := paths.ServerName(team)
	data, err := seat.Issued{Seat: seat.Bundle{
		V: seat.BundleVersion, Team: team, ServerName: server, UserID: "@thing.2+site.lxc:" + server, AdminID: "@admin:" + server,
		MainRoom: "!" + "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQ", BaseURL: "http://127.0.0.1:8448", DeviceID: paths.SeatDevice, IssuedMS: 1, Issuer: issuer,
	}, Kind: seat.KindToken, Secret: secret}.Encode()
	if err != nil {
		t.Fatal(err)
	}
	args := []string{"seat", "place-lxc", "--user", "dev", "--checkout", "/srv/thing"}
	if got := g.runIn(string(data), args...); got != term.ExitOK || g.out.String() != paths.LXCSeatKey(team, "/srv/thing", 2).String()+"\n" {
		t.Fatalf("exit %d stdout %q stderr %q", got, g.out.String(), g.err.String())
	}
	g.out.Reset()
	if got := g.runIn("{", args...); got != exits.ExitConfig || g.out.Len() != 0 || g.lastError(t).Code != exits.CodeBundle {
		t.Fatalf("refused: exit %d stdout %q stderr %q", got, g.out.String(), g.err.String())
	}
	// F22: place-lxc identifies its caller off-host (other groups allowed), never by GU1's check.
	identify = func(Invocation) (*guest.Identity, error) { return nil, errors.New("GU1's check") }
	g.out.Reset()
	if got := g.runIn(string(data), args...); got != term.ExitOK {
		t.Fatalf("place-lxc used GU1's check: exit %d stderr %q", got, g.err.String())
	}
	// Plan 00269 decision 4.1-a (c): seat handle prints the placed seat's handle alone, the reissue
	// pipe's --handle, so no person types it; none placed for a checkout is refused with no stdout.
	g.out.Reset()
	if got := g.runIn("", "seat", "handle", "--user", "dev", "--team", "alpha", "--checkout", "/srv/thing"); got != term.ExitOK || g.out.String() != "thing.2+site.lxc\n" {
		t.Fatalf("seat handle: exit %d stdout %q stderr %q", got, g.out.String(), g.err.String())
	}
	// Part (d): --role chooses in words; a role the seat's roster does not give it is not-found,
	// and a word that is no role is a usage refusal.
	g.out.Reset()
	if got := g.runIn("", "seat", "handle", "--user", "dev", "--team", "alpha", "--checkout", "/srv/thing", "--role", "coordinator"); got == term.ExitOK || g.out.Len() != 0 || g.lastError(t).Code != exits.CodeNotFound {
		t.Fatalf("seat handle --role, no roster: exit %d stdout %q stderr %q", got, g.out.String(), g.err.String())
	}
	if got := g.runIn("", "seat", "handle", "--user", "dev", "--team", "alpha", "--checkout", "/srv/thing", "--role", "chef"); got != term.ExitUsage || g.out.Len() != 0 {
		t.Fatalf("seat handle --role chef: exit %d stdout %q stderr %q", got, g.out.String(), g.err.String())
	}
	g.out.Reset()
	if got := g.runIn("", "seat", "handle", "--user", "dev", "--team", "alpha", "--checkout", "/srv/other"); got == term.ExitOK || g.out.Len() != 0 || g.lastError(t).Code != exits.CodeNotFound {
		t.Fatalf("seat handle, none placed: exit %d stdout %q stderr %q", got, g.out.String(), g.err.String())
	}
	identifyOffHost = func(Invocation) (*guest.Identity, error) { return nil, errors.New("not this user") }
	if got := g.runIn(string(data), args...); got == term.ExitOK {
		t.Fatal("placed with no identity")
	}
	if got := g.runIn("", "seat", "handle", "--user", "dev", "--team", "alpha", "--checkout", "/srv/thing"); got == term.ExitOK {
		t.Fatal("a handle named with no identity")
	}
}

// Every teamchat step of the LXC renewal pipe the fix texts print (reissue.LXCPipe) parses as
// this binary's verb with every flag it requires, so the pipe a person runs is never refused.
func TestTheLXCPipesTeamchatStepsParse(t *testing.T) {
	pipe := reissue.LXCPipe("alpha")
	steps := 0
	for _, part := range strings.Split(pipe, "teamchat ")[1:] {
		end := strings.IndexAny(part, ")|")
		if end < 0 {
			end = len(part)
		}
		args := strings.Fields(strings.ReplaceAll(part[:end], "<agent-user>", "dev"))
		for i, a := range args {
			if a == "<checkout>" {
				args[i] = "/srv/thing"
			}
		}
		if _, err := Parse(args); err != nil {
			t.Errorf("the pipe's step teamchat %q does not parse: %v", args, err)
		}
		steps++
	}
	if steps != 2 {
		t.Fatalf("found %d teamchat steps in %q, want seat handle and seat place-lxc", steps, pipe)
	}
}

// A refused identity or member layout is reported, and no op runs.
func TestGuestSeamsRefuse(t *testing.T) {
	g := newGuestWorld(t)
	identify = func(Invocation) (*guest.Identity, error) { return nil, errors.New("not this user") }
	memberLayout = func() (paths.Layout, error) { return paths.Layout{}, errors.New("no home") }
	for _, args := range [][]string{
		{"guest", "place-bundle", "--user", "dev", "--key", testKey},
		{"guest", "membership", "--user", "dev", "--key", testKey},
		{"guest", "remove", "--user", "dev", "--key", testKey, "--team", "alpha"},
		{"seat", "set-aside", "--team", "alpha"},
	} {
		g.err.Reset()
		if g.runIn("", args...) != exits.ExitInternal || g.out.Len() != 0 {
			t.Errorf("%q: stderr %q", args, g.err.String())
		}
	}
}

// The default seams are the process's own: GU1's check of this process, and its home layout.
func TestDefaultGuestSeams(t *testing.T) {
	old := unix.Umask(0o022)
	t.Cleanup(func() { unix.Umask(old) })
	if id, err := identifyCaller(Invocation{}); id != nil || !isCode(err, exits.CodeUsage) {
		t.Fatalf("no --user: %v, %v", id, err)
	}
	inv, err := Parse([]string{"guest", "membership", "--user", "agent", "--key", testKey})
	if err != nil {
		t.Fatal(err)
	}
	// The test's own caller is root or is not `agent`.
	if id, refused := identifyCaller(inv); id != nil || !isCode(refused, exits.CodeIdentity) {
		t.Fatalf("this process as agent: %v, %v", id, refused)
	}
	if id, err := identifyOffHostCaller(Invocation{}); id != nil || !isCode(err, exits.CodeUsage) {
		t.Fatalf("off-host, no --user: %v, %v", id, err)
	}
	if id, refused := identifyOffHostCaller(inv); id != nil || !isCode(refused, exits.CodeIdentity) {
		t.Fatalf("this process as agent, off-host: %v, %v", id, refused)
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_RUNTIME_DIR", "/run/user/1000")
	l, err := processLayout()
	if err != nil || l.State() != home+"/.config/teamchat/seats" {
		t.Fatalf("%v, %v", l, err)
	}
	t.Setenv("XDG_RUNTIME_DIR", "")
	if _, err := processLayout(); err == nil {
		t.Fatal("no runtime directory made a layout")
	}
}

func isCode(err error, code string) bool {
	e, ok := errors.AsType[*exits.Error](err)
	return ok && e.Code == code
}

// guest check is built and reaches the real guest seam: the test's own caller is root or is
// not `agent`, so it is refused as the caller (GU1), 78 identity, with nothing on stdout.
func TestGuestCheckIsBuilt(t *testing.T) {
	old := unix.Umask(0o022)
	t.Cleanup(func() { unix.Umask(old) })
	var w world
	if w.run(digest, "guest", "check", "--user", "agent", "--team", "alpha") != exits.ExitConfig || w.out.Len() != 0 {
		t.Fatalf("stdout %q stderr %q", w.out.String(), w.err.String())
	}
	if e := w.lastError(t); e.Code != exits.CodeIdentity {
		t.Errorf("%+v", e)
	}
}

// The three seat ops take --key K; none, or one that is not a seat key, is 64 before any op
// runs; guest check takes none.
func TestGuestSeatOpsNeedTheirKey(t *testing.T) {
	g := newGuestWorld(t)
	identify = func(Invocation) (*guest.Identity, error) {
		t.Error("an op ran")
		return nil, errors.New("an op ran")
	}
	for _, op := range [][]string{
		{"guest", "place-bundle", "--user", "dev"},
		{"guest", "membership", "--user", "dev"},
		{"guest", "remove", "--user", "dev", "--team", "alpha"},
	} {
		for _, key := range [][]string{nil, {"--key", ""}, {"--key", "0123456789ABCDEF"}, {"--key", testKey + "0"}} {
			g.err.Reset()
			args := append(slices.Clone(op), key...)
			if got := g.runIn("", args...); got != exits.ExitUsage || g.out.Len() != 0 {
				t.Errorf("%q: exit %d stderr %q", args, got, g.err.String())
			}
		}
	}
	g.err.Reset()
	if got := g.runIn("", "guest", "check", "--user", "dev", "--team", "alpha", "--key", testKey); got != exits.ExitUsage {
		t.Errorf("guest check with --key: exit %d stderr %q", got, g.err.String())
	}
	inv, err := Parse([]string{"guest", "remove", "--user", "dev", "--key", testKey, "--team", "alpha"})
	if err != nil {
		t.Fatal(err)
	}
	inv.Team = nil
	identify = newGuestWorld(t).identifyHome
	if got := runGuestRemove(Env{Stdout: &g.out, Stderr: &g.err}, inv); got != exits.ExitUsage {
		t.Errorf("an Invocation with no --team: exit %d", got)
	}
	for _, run := range []func(Env, Invocation) term.ExitCode{runPlaceBundle, runMembership, runGuestRemove} {
		if got := run(Env{Stderr: &g.err}, Invocation{}); got != exits.ExitUsage {
			t.Errorf("an Invocation with no --key: exit %d", got)
		}
	}
}

func TestGuestCheckRefusesAnInvocationWithoutItsFlags(t *testing.T) {
	var w world
	if runGuestCheck(Env{Stderr: &w.err}, Invocation{}) != exits.ExitUsage {
		t.Fatalf("stderr %q", w.err.String())
	}
}

// lxcIssued is an issued LXC token seat of team alpha with seat number n, issued at ms.
func lxcIssued(t *testing.T, n string, ms int64) string {
	t.Helper()
	team := mustTeam(t, "alpha")
	issuer, err := paths.ParseDigest("0123456789abcdef")
	if err != nil {
		t.Fatal(err)
	}
	secret, err := seat.ParseSecret("syt_tok~1")
	if err != nil {
		t.Fatal(err)
	}
	server := paths.ServerName(team)
	data, err := seat.Issued{Seat: seat.Bundle{
		V: seat.BundleVersion, Team: team, ServerName: server, UserID: "@thing." + n + "+site.lxc:" + server, AdminID: "@admin:" + server,
		MainRoom: "!" + "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQ", BaseURL: "http://127.0.0.1:8448", DeviceID: paths.SeatDevice, IssuedMS: ms, Issuer: issuer,
	}, Kind: seat.KindToken, Secret: secret}.Encode()
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// placeTwo places seats 3 (issued first) and 2 (issued last) of alpha for /srv/thing.
func (g *guestWorld) placeTwo(t *testing.T) {
	t.Helper()
	for _, s := range []struct {
		n  string
		ms int64
	}{{"3", 1_000}, {"2", 2_000}} {
		if got := g.runIn(lxcIssued(t, s.n, s.ms), "seat", "place-lxc", "--user", "dev", "--checkout", "/srv/thing"); got != term.ExitOK {
			t.Fatalf("place %s: exit %d stderr %q", s.n, got, g.err.String())
		}
	}
	g.out.Reset()
	g.err.Reset()
}

// Plan 00269 Task 4.1: two LXC seats of the team in one checkout. In a pipe (no terminal)
// --newest or --oldest takes the one placed last or first; with neither the refusal names both
// ways in words; at a terminal the seats are a numbered menu on stderr in the chooser's words,
// and stdout is the handle alone.
func TestSeatHandleChoosesAmongSeveral(t *testing.T) {
	g := newGuestWorld(t)
	g.placeTwo(t)
	base := []string{"seat", "handle", "--user", "dev", "--team", "alpha", "--checkout", "/srv/thing"}
	for flag, want := range map[string]string{"--newest": "thing.2+site.lxc\n", "--oldest": "thing.3+site.lxc\n"} {
		g.out.Reset()
		if got := g.runIn("", append(slices.Clone(base), flag)...); got != term.ExitOK || g.out.String() != want {
			t.Errorf("%s: exit %d stdout %q stderr %q", flag, got, g.out.String(), g.err.String())
		}
	}
	g.out.Reset()
	if got := g.runIn("", append(slices.Clone(base), "--newest", "--oldest")...); got != exits.ExitUsage || g.out.Len() != 0 {
		t.Errorf("both: exit %d stdout %q stderr %q", got, g.out.String(), g.err.String())
	}
	g.err.Reset()
	if got := g.runIn("", base...); got == term.ExitOK || g.out.Len() != 0 || g.lastError(t).Code != exits.CodeAmbiguousMember {
		t.Fatalf("neither: exit %d stdout %q stderr %q", got, g.out.String(), g.err.String())
	}
	if msg := g.lastError(t).Message; !strings.Contains(msg, "at a terminal") || !strings.Contains(msg, "--newest") || strings.Contains(msg, "thing.") {
		t.Errorf("the refusal: %s", msg)
	}
	g.err.Reset()
	got := Run(Env{Args: base, Stdin: strings.NewReader("2\n"), Stdout: &g.out, Stderr: &g.err, Digest: digest, IsTerminal: func(any) bool { return true }})
	if got != term.ExitOK || g.out.String() != "thing.2+site.lxc\n" {
		t.Fatalf("at a terminal: exit %d stdout %q stderr %q", got, g.out.String(), g.err.String())
	}
	if menu := g.err.String(); !strings.Contains(menu, "1) A free seat of alpha (placed ") || !strings.Contains(menu, ", the oldest)") || !strings.Contains(menu, "2) A free seat of alpha (placed ") || !strings.Contains(menu, ", the newest)") || strings.Contains(menu, "thing.") {
		t.Errorf("the menu: %q", menu)
	}
}

// guest remove takes the seat as seat handle does, by --checkout and the same choosing (Plan 00269
// Task 4.1), as well as by the --key the host's play gives; never both, and the choosing words go
// with --checkout only.
func TestGuestRemoveByCheckout(t *testing.T) {
	g := newGuestWorld(t)
	g.placeTwo(t)
	team := mustTeam(t, "alpha")
	placed := func(n int) bool {
		k := paths.LXCSeatKey(team, "/srv/thing", n)
		l, err := paths.LXCLayout(g.home, paths.GuestRuntimeDir(k), k)
		if err != nil {
			t.Fatal(err)
		}
		_, err = os.Stat(l.Seat(team).Bundle())
		return err == nil
	}
	for _, args := range [][]string{
		{"guest", "remove", "--user", "dev", "--team", "alpha"},
		{"guest", "remove", "--user", "dev", "--team", "alpha", "--key", testKey, "--checkout", "/srv/thing"},
		{"guest", "remove", "--user", "dev", "--team", "alpha", "--key", testKey, "--newest"},
		{"guest", "remove", "--user", "dev", "--team", "alpha", "--key", testKey, "--role", "worker"},
		{"guest", "remove", "--user", "dev", "--team", "alpha", "--checkout", "/srv/thing", "--newest", "--oldest"},
	} {
		if got := g.runIn("", args...); got != exits.ExitUsage {
			t.Errorf("%q: exit %d stderr %q", args, got, g.err.String())
		}
	}
	g.err.Reset()
	if got := g.runIn("", "guest", "remove", "--user", "dev", "--team", "alpha", "--checkout", "/srv/thing"); got == term.ExitOK || g.lastError(t).Code != exits.CodeAmbiguousMember {
		t.Fatalf("neither: exit %d stderr %q", got, g.err.String())
	}
	if !placed(2) || !placed(3) {
		t.Fatal("a refused remove removed a seat")
	}
	if got := g.runIn("", "guest", "remove", "--user", "dev", "--team", "alpha", "--checkout", "/srv/thing", "--oldest"); got != term.ExitOK {
		t.Fatalf("--oldest: exit %d stderr %q", got, g.err.String())
	}
	if !placed(2) || placed(3) {
		t.Fatalf("--oldest removed the wrong seat: 2 %v, 3 %v", placed(2), placed(3))
	}
}
