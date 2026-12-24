package toolrange_test

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/toolrange"
)

// repos is a Source over one world per repository.
type repos map[string]*world

func (r repos) Releases(ctx context.Context, repo string) ([]toolrange.Release, error) {
	return r[repo].Releases(ctx, repo)
}

func (r repos) Asset(ctx context.Context, repo, tag, name string) ([]byte, error) {
	return r[repo].Asset(ctx, repo, tag, name)
}

func (r repos) Tag(ctx context.Context, repo, tag string) (toolrange.Tag, error) {
	return r[repo].Tag(ctx, repo, tag)
}

const pairText = `tools:
  - tool: ccy
    repo: example/ccy
    range: "^0.1.1"
    identity: ccy-manifest.json
    release_keys: ["` + releaseKey + `"]
    tag_keys: ["` + tagKey + `"]
  - tool: teamchat
    repo: example/teamchat
    range: "^0.1.72"
    follows: ccy
    identity: "teamchat-{tag}.version"
    release_keys: ["` + releaseKey + `"]
    tag_keys: ["` + tagKey + `"]
`

// pair is a host with ccy and teamchat, and its two repositories.
type pair struct {
	t             *testing.T
	ccy, teamchat *world
	rows          []toolrange.Row
	u             toolrange.Updater
	did           []string
	fail          string // the step that fails, once
	inApp, held   bool   // the command is running; it holds the play lock
}

func (p *pair) step(what string) error {
	p.did = append(p.did, what)
	if what == p.fail {
		p.fail = ""
		return errPlay
	}
	return nil
}

func (p *pair) Install(_ context.Context, steps []toolrange.Step) error {
	what := "install"
	for _, s := range steps {
		what += " " + s.Tool + " " + s.Entry.Version.String()
	}
	return p.step(what)
}

func (p *pair) WriteLock(_ context.Context, path string, l toolrange.Lock) error {
	if p.inApp && !p.held {
		p.t.Error("the lock file was written without the play lock")
	}
	return writeLock(l, path)
}

func (p *pair) Probe(_ context.Context, tool string, e toolrange.Entry) error {
	return p.step("probe " + tool + " " + e.Version.String())
}

func newPair(t *testing.T) *pair {
	t.Helper()
	rows, err := toolrange.Parse([]byte(pairText))
	if err != nil {
		t.Fatal(err)
	}
	p := &pair{t: t, ccy: newWorld(), teamchat: newWorld(), rows: rows}
	p.u = toolrange.Updater{
		Resolver: toolrange.Resolver{Source: repos{"example/ccy": p.ccy, "example/teamchat": p.teamchat}, Verifier: fakeVerifier{}},
		Host:     p, Path: filepath.Join(t.TempDir(), "lock.json"),
	}
	return p
}

func (p *pair) release(ccy, teamchat string) {
	p.ccy.publish(spec{version: ccy, goesWith: teamchat})
}

func (p *pair) update() (toolrange.Outcome, error) {
	return p.u.Update(context.Background(), p.rows[0], p.rows[1])
}

func (p *pair) mustUpdate() {
	p.t.Helper()
	if _, err := p.update(); err != nil {
		p.t.Fatal(err)
	}
	p.did = nil
}

func (p *pair) want(ccy, teamchat string, steps ...string) {
	p.t.Helper()
	if got, want := strings.Join(p.did, "\n"), strings.Join(steps, "\n"); got != want {
		p.t.Errorf("did:\n%s\nwant:\n%s", got, want)
	}
	p.did = nil
	l, err := toolrange.ReadLock(p.u.Path)
	if err != nil {
		p.t.Fatal(err)
	}
	if got, want := at(l["ccy"])+" | "+at(l["teamchat"]), ccy+" | "+teamchat; got != want {
		p.t.Errorf("the lock is %s, want %s", got, want)
	}
}

// started is a host on ccy 0.1.5 with teamchat 0.1.79, and ccy 0.1.6 with 0.1.80 released.
func started(t *testing.T) *pair {
	t.Helper()
	p := newPair(t)
	p.teamchat.publish(spec{version: "0.1.79"})
	p.release("0.1.5", "0.1.79")
	p.mustUpdate()
	p.teamchat.publish(spec{version: "0.1.80"})
	p.teamchat.publish(spec{version: "0.1.81"}) // newer than any ccy names
	p.release("0.1.6", "0.1.80")
	return p
}

func TestTheFollowerTakesTheVersionTheLeaderNamesInOnePlay(t *testing.T) {
	p := started(t)
	got, err := p.update()
	if err != nil || !got.Changed || len(got.Followers) != 1 || !got.Followers[0].Changed || got.Followers[0].Now.Version.String() != "0.1.80" {
		t.Fatalf("%+v %v", got, err)
	}
	p.want("0.1.6 - 0.1.5", "0.1.80 - 0.1.79", "install ccy 0.1.6 teamchat 0.1.80", "probe ccy 0.1.6", "probe teamchat 0.1.80")
	// The next ccy names the same teamchat, which then stays.
	p.release("0.1.7", "0.1.80")
	if got, err = p.update(); err != nil || !got.Changed || got.Followers[0].Changed {
		t.Fatalf("%+v %v", got, err)
	}
	p.want("0.1.7 - 0.1.6", "0.1.80 - 0.1.79", "install ccy 0.1.7", "probe ccy 0.1.7")
}

func TestAFailureOfEitherPutsBothBack(t *testing.T) {
	for _, fail := range []string{"install ccy 0.1.6 teamchat 0.1.80", "probe ccy 0.1.6", "probe teamchat 0.1.80"} {
		p := started(t)
		p.fail = fail
		if _, err := p.update(); !errors.Is(err, errPlay) || errors.Is(err, toolrange.ErrBroken) {
			t.Fatalf("%s: %v", fail, err)
		}
		n := len(p.did)
		if n < 3 || strings.Join(p.did[n-3:], "; ") != "install ccy 0.1.5 teamchat 0.1.79; probe ccy 0.1.5; probe teamchat 0.1.79" {
			t.Errorf("%s: did %q", fail, p.did)
		}
		p.did = nil
		p.want("0.1.5 - -", "0.1.79 - -")
	}
}

// The leader is not updated without the follower it names.
func TestAFollowerThatIsNotAllowedStopsTheUpdate(t *testing.T) {
	for name, tc := range map[string]struct {
		set  func(*pair)
		want error
		says string
	}{
		"out of its range": {func(p *pair) { p.release("0.1.7", "0.2.0") }, toolrange.ErrNotAllowed, "above the range"},
		"on its except list": {func(p *pair) {
			p.rows[1].Except = append(p.rows[1].Except, entry(p.t, "0.1.80").Version)
		}, toolrange.ErrNotAllowed, "except list"},
		"held here": {func(p *pair) { p.hold("teamchat", "0.1.80") }, toolrange.ErrNotAllowed, "held back"},
		"does not verify": {func(p *pair) {
			p.teamchat.publish(spec{version: "0.1.82", sumsKey: otherKey})
			p.release("0.1.7", "0.1.82")
		}, toolrange.ErrSignature, "0.1.82"},
		"not named": {func(p *pair) { p.release("0.1.7", "") }, toolrange.ErrIdentity, "teamchat"},
		"other sums": {func(p *pair) {
			p.teamchat.publish(spec{version: "0.1.79", content: "else"})
			p.release("0.1.7", "0.1.79")
		}, toolrange.ErrResummed, "0.1.79"},
		"older than the locked one": {func(p *pair) {
			p.teamchat.publish(spec{version: "0.1.78"})
			p.release("0.1.7", "0.1.78")
		}, toolrange.ErrNotAllowed, "older than the locked 0.1.79"},
	} {
		p := started(t)
		tc.set(p)
		if _, err := p.update(); !errors.Is(err, tc.want) || !strings.Contains(err.Error(), tc.says) || !strings.Contains(err.Error(), "ccy 0.1.") {
			t.Errorf("%s: %v", name, err)
		}
		teamchat := "0.1.79 - -"
		if name == "held here" {
			teamchat += " held 0.1.80"
		}
		p.want("0.1.5 - -", teamchat)
	}
}

// The except list is the way down for the follower, on its own row or on the leader's.
func TestAFollowerStepsDownOnlyFromAnExceptedVersion(t *testing.T) {
	p := started(t)
	p.mustUpdate()
	p.release("0.1.7", "0.1.79")
	p.rows[1].Except = append(p.rows[1].Except, entry(t, "0.1.80").Version)
	p.mustUpdate()
	p.want("0.1.7 - 0.1.6", "0.1.79 - -")

	p = started(t)
	p.mustUpdate()
	p.rows[0].Except = append(p.rows[0].Except, entry(t, "0.1.6").Version)
	p.mustUpdate()
	p.want("0.1.5 - -", "0.1.79 - -")
}

func TestAFollowerDoesNotChangeWithoutItsLeader(t *testing.T) {
	p := started(t)
	p.mustUpdate()
	if _, err := p.u.Update(context.Background(), p.rows[1]); !errors.Is(err, toolrange.ErrNotAllowed) || !strings.Contains(err.Error(), "only with ccy") {
		t.Errorf("update: %v", err)
	}
	if err := p.u.RollBack(context.Background(), p.rows[1]); !errors.Is(err, toolrange.ErrNotAllowed) || !strings.Contains(err.Error(), "only with ccy") {
		t.Errorf("rollback: %v", err)
	}
	p.want("0.1.6 - 0.1.5", "0.1.80 - 0.1.79")
}

func TestExactOnAHostWithNoLock(t *testing.T) {
	p := started(t)
	c, err := p.u.Resolver.Exact(context.Background(), p.rows[1], entry(t, "0.1.80").Version, nil)
	if err != nil || c.Version.String() != "0.1.80" {
		t.Fatal(c.Version, err)
	}
}

func (p *pair) hold(tool, version string) {
	p.t.Helper()
	l, err := toolrange.ReadLock(p.u.Path)
	if err != nil {
		p.t.Fatal(err)
	}
	l[tool] = l[tool].Hold(entry(p.t, version).Version)
	if err := writeLock(l, p.u.Path); err != nil {
		p.t.Fatal(err)
	}
}

// Only the leader's version is held: the next ccy may well name the same teamchat again.
func TestARollbackTakesThePairBack(t *testing.T) {
	p := started(t)
	p.mustUpdate()
	if err := p.u.RollBack(context.Background(), p.rows[0], p.rows[1]); err != nil {
		t.Fatal(err)
	}
	p.want("0.1.5 - - held 0.1.6", "0.1.79 - -", "install ccy 0.1.5 teamchat 0.1.79", "probe ccy 0.1.5", "probe teamchat 0.1.79")
	p.release("0.1.7", "0.1.80")
	if _, err := p.update(); err != nil {
		t.Fatal(err)
	}
	p.want("0.1.7 - 0.1.5 held 0.1.6", "0.1.80 - 0.1.79", "install ccy 0.1.7 teamchat 0.1.80", "probe ccy 0.1.7", "probe teamchat 0.1.80")
}

func TestARollbackLeavesAFollowerThatDidNotChange(t *testing.T) {
	p := started(t)
	p.mustUpdate()
	p.release("0.1.7", "0.1.80")
	p.mustUpdate()
	if err := p.u.RollBack(context.Background(), p.rows[0], p.rows[1]); err != nil {
		t.Fatal(err)
	}
	p.want("0.1.6 - - held 0.1.7", "0.1.80 - 0.1.79", "install ccy 0.1.6", "probe ccy 0.1.6")
}

// The lock keeps one version before; when that is not the one the older ccy names, nothing moves.
func TestARollbackWithNoFollowerToGoBackToIsRefused(t *testing.T) {
	p := started(t)
	p.mustUpdate()
	l, err := toolrange.ReadLock(p.u.Path)
	if err != nil {
		t.Fatal(err)
	}
	s := l["teamchat"]
	s.Previous = nil
	l["teamchat"] = s
	if err := writeLock(l, p.u.Path); err != nil {
		t.Fatal(err)
	}
	if err := p.u.RollBack(context.Background(), p.rows[0], p.rows[1]); !errors.Is(err, toolrange.ErrNothing) || !strings.Contains(err.Error(), "teamchat 0.1.79") {
		t.Fatal(err)
	}
	p.want("0.1.6 - 0.1.5", "0.1.80 - -")
}

func TestARollbackToAPairWhoseFollowerIsNoLongerAllowedIsRefused(t *testing.T) {
	p := started(t)
	p.mustUpdate()
	p.rows[1].Except = append(p.rows[1].Except, entry(t, "0.1.79").Version)
	if err := p.u.RollBack(context.Background(), p.rows[0], p.rows[1]); !errors.Is(err, toolrange.ErrNotAllowed) || !strings.Contains(err.Error(), "teamchat 0.1.79") {
		t.Fatal(err)
	}
	p.want("0.1.6 - 0.1.5", "0.1.80 - 0.1.79")
}

// An entry made from the pin may not record the pair.
func TestARollbackToALeaderThatRecordsNoPairIsRefused(t *testing.T) {
	p := started(t)
	p.mustUpdate()
	l, err := toolrange.ReadLock(p.u.Path)
	if err != nil {
		t.Fatal(err)
	}
	l["ccy"].Previous.With = nil
	if err := writeLock(l, p.u.Path); err != nil {
		t.Fatal(err)
	}
	if err := p.u.RollBack(context.Background(), p.rows[0], p.rows[1]); !errors.Is(err, toolrange.ErrNothing) || !strings.Contains(err.Error(), "does not say which teamchat") {
		t.Fatal(err)
	}
	p.want("0.1.6 - 0.1.5", "0.1.80 - 0.1.79")
}

func TestAToolThatFollowsAFollowerIsRefused(t *testing.T) {
	third := strings.NewReplacer("tools:\n", "", "tool: ccy", "tool: third", "ccy-manifest.json", "third.json\n    follows: teamchat")
	first := strings.Split(pairText, "  - tool: teamchat")[0]
	text := strings.Replace(pairText, "\"teamchat-{tag}.version\"", "teamchat.json", 1) + third.Replace(first)
	if _, err := toolrange.Parse([]byte(text)); !errors.Is(err, toolrange.ErrRow) || !strings.Contains(err.Error(), "third") {
		t.Fatal(err)
	}
}

func TestARangeFileWhoseFollowsIsWrongIsRefused(t *testing.T) {
	for name, change := range map[string][2]string{
		"no such tool":          {"follows: ccy", "follows: gone"},
		"itself":                {"follows: ccy", "follows: teamchat"},
		"a follower's follower": {"identity: ccy-manifest.json", "identity: ccy-manifest.json\n    follows: teamchat"},
		"no manifest to read":   {"identity: ccy-manifest.json", "identity: \"ccy-{tag}.version\""},
	} {
		text := strings.Replace(pairText, change[0], change[1], 1)
		if rows, err := toolrange.Parse([]byte(text)); !errors.Is(err, toolrange.ErrRow) {
			t.Errorf("%s: %s", name, fmt.Sprint(rows, err))
		}
	}
}
