package toolrange_test

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/term"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/toolrange"
)

// ran is what one run of the command printed, and its exit code.
type ran struct {
	out, err string
	code     term.ExitCode
}

func (p *pair) run(args ...string) ran {
	p.t.Helper()
	var out, errs bytes.Buffer
	p.inApp = true
	code := toolrange.App{Out: &out, Err: &errs, Rows: p.rows, Updater: p.u, PlayLock: func(context.Context) (func() error, error) {
		p.held = true
		return func() error { p.held = false; return nil }, nil
	}}.Run(context.Background(), args)
	if p.held {
		p.t.Errorf("%q kept the play lock", args)
	}
	p.inApp = false
	return ran{out: out.String(), err: errs.String(), code: code}
}

func (r ran) want(t *testing.T, code term.ExitCode, says ...string) {
	t.Helper()
	if r.code != code {
		t.Errorf("exit %d, want %d; out %q err %q", r.code, code, r.out, r.err)
	}
	for _, s := range says {
		if !strings.Contains(r.out+r.err, s) {
			t.Errorf("no %q in out %q err %q", s, r.out, r.err)
		}
	}
}

func TestCheckSaysWhatAnUpdateWouldTakeAndChangesNothing(t *testing.T) {
	p := started(t)
	p.run("check").want(t, term.ExitOK, "ccy 0.1.5: 0.1.6 can be installed", "teamchat 0.1.79: 0.1.80 can be installed")
	p.want("0.1.5 - -", "0.1.79 - -")
	p.mustUpdate()
	p.run("check").want(t, term.ExitOK, "ccy 0.1.6: up to date", "teamchat 0.1.80: up to date")
}

func TestUpdateSaysWhatItDid(t *testing.T) {
	p := started(t)
	p.ccy.publish(spec{version: "0.1.7", goesWith: "0.1.80", sumsKey: otherKey})
	got := p.run("update")
	got.want(t, term.ExitOK, "ccy 0.1.6: installed", "teamchat 0.1.80: installed")
	if !strings.Contains(got.err, "ccy 0.1.7 was refused") {
		t.Errorf("the refused release is not on stderr: %q", got.err)
	}
	p.run("update").want(t, term.ExitOK, "ccy 0.1.6: up to date")
}

func TestAFailedUpdateIsAFailure(t *testing.T) {
	p := started(t)
	p.fail = "probe ccy 0.1.6"
	p.run("update").want(t, term.ExitFailure, "ccy 0.1.6", "the play failed")
	p.did = nil
	p.want("0.1.5 - -", "0.1.79 - -")
}

// The plan: a locked release that no longer verifies is named, and the tool is left alone.
func TestALockedReleaseThatNoLongerVerifiesIsAFailure(t *testing.T) {
	for _, verb := range []string{"check", "update"} {
		p := newPair(t)
		p.teamchat.publish(spec{version: "0.1.79"})
		p.release("0.1.4", "0.1.79")
		p.release("0.1.5", "0.1.79")
		p.mustUpdate()
		p.ccy.files["v0.1.5/"+toolrange.SumsName+".sig"] = []byte("no signature")
		p.run(verb).want(t, term.ExitFailure, "ccy 0.1.5 was refused")
		p.want("0.1.5 - -", "0.1.79 - -")
	}
}

func TestStatusIsRedOnlyForAHostThatNeedsSomebody(t *testing.T) {
	p := started(t)
	p.run("status").want(t, term.ExitOK, "ccy: 0.1.5", "teamchat: 0.1.79")
	p.rows[0].Except = append(p.rows[0].Except, entry(t, "0.1.5").Version)
	p.run("status").want(t, term.ExitFailure, "RED", "on the except list")
}

func TestAToolThatIsNotOnThisHostIsLeftOut(t *testing.T) {
	p := newPair(t)
	p.release("0.1.5", "0.1.79")
	if _, err := p.u.Update(context.Background(), p.rows[0]); err != nil {
		t.Fatal(err)
	}
	p.did = nil
	p.release("0.1.6", "0.1.80")
	p.run("status").want(t, term.ExitOK, "teamchat: not on this host")
	p.run("update").want(t, term.ExitOK, "ccy 0.1.6: installed")
	p.want("0.1.6 - 0.1.5", "- - -", "install ccy 0.1.6", "probe ccy 0.1.6")
	// Naming it puts it on.
	p.teamchat.publish(spec{version: "0.1.80"})
	p.run("update", "ccy", "teamchat").want(t, term.ExitOK, "ccy 0.1.6: up to date", "teamchat 0.1.80: installed")
	p.want("0.1.6 - 0.1.5", "0.1.80 - -", "install teamchat 0.1.80", "probe teamchat 0.1.80")
}

// A hold is kept for a tool that is not here; it does not put the tool on.
func TestAHeldToolThatIsNotHereStaysOff(t *testing.T) {
	p := newPair(t)
	p.release("0.1.5", "0.1.79")
	p.run("hold", "ccy", "0.1.5").want(t, term.ExitOK, "ccy: not on this host", "holds back 0.1.5")
	p.run("update").want(t, term.ExitOK)
	p.want("- - - held 0.1.5", "- - -")
}

// check reads a lock a run cut short left, and leaves the going back to update.
func TestCheckAfterARunCutShortWritesNothing(t *testing.T) {
	p := started(t)
	l, err := toolrange.ReadLock(p.u.Path)
	if err != nil {
		t.Fatal(err)
	}
	next := entry(t, "0.1.6")
	s := l["ccy"]
	s.Pending = &next
	l["ccy"] = s
	if err := writeLock(l, p.u.Path); err != nil {
		t.Fatal(err)
	}
	p.run("check").want(t, term.ExitOK, "ccy 0.1.5: 0.1.6 can be installed")
	p.run("status").want(t, term.ExitFailure, "0.1.6 was not finished")
	p.want("0.1.5 0.1.6 -", "0.1.79 - -")
}

func TestAFollowerWithoutItsLeaderIsAToolOfItsOwn(t *testing.T) {
	p := newPair(t)
	p.teamchat.publish(spec{version: "0.1.79"})
	p.run("update", "teamchat").want(t, term.ExitOK, "teamchat 0.1.79: installed")
	p.want("- - -", "0.1.79 - -", "install teamchat 0.1.79", "probe teamchat 0.1.79")
}

func TestRollbackHoldAndRelease(t *testing.T) {
	p := started(t)
	p.mustUpdate()
	p.run("rollback", "ccy").want(t, term.ExitOK, "ccy: 0.1.5", "teamchat: 0.1.79", "holds back 0.1.6")
	p.did = nil
	p.run("release", "ccy", "0.1.6").want(t, term.ExitOK)
	p.want("0.1.5 - -", "0.1.79 - -")
	p.run("hold", "ccy", "0.1.6").want(t, term.ExitOK, "holds back 0.1.6")
	p.want("0.1.5 - - held 0.1.6", "0.1.79 - -")
	p.run("update").want(t, term.ExitOK, "ccy 0.1.5: up to date")
}

func TestTheInstalledVersionIsNotHeldBack(t *testing.T) {
	p := started(t)
	p.run("hold", "ccy", "0.1.5").want(t, term.ExitUsage, "0.1.5 is installed", "rollback")
	p.want("0.1.5 - -", "0.1.79 - -")
}

// One tool that cannot be updated does not keep the others from it.
func TestEveryToolIsTriedAndAnyFailureIsTheExit(t *testing.T) {
	p := newPair(t)
	p.rows[1].Follows = "" // two tools of their own
	p.teamchat.publish(spec{version: "0.1.79"})
	p.release("0.1.5", "0.1.79")
	p.run("update", "ccy", "teamchat").want(t, term.ExitOK)
	p.did = nil
	p.release("0.1.6", "0.1.79")
	p.teamchat.publish(spec{version: "0.1.80"})
	p.fail = "probe ccy 0.1.6"
	p.run("update").want(t, term.ExitFailure, "ccy 0.1.6", "teamchat 0.1.80: installed")
	p.did = nil
	p.want("0.1.5 - -", "0.1.80 - 0.1.79")
}

func TestAPlayLockThatIsNotReleasedIsAFailure(t *testing.T) {
	p := started(t)
	var out, errs bytes.Buffer
	app := toolrange.App{Out: &out, Err: &errs, Rows: p.rows, Updater: p.u, PlayLock: func(context.Context) (func() error, error) {
		return func() error { return errPlay }, nil
	}}
	if code := app.Run(context.Background(), []string{"hold", "ccy", "0.1.9"}); code != term.ExitFailure || !strings.Contains(errs.String(), errPlay.Error()) {
		t.Errorf("exit %d, %q", code, errs.String())
	}
}

// Another play run can hold the lock for long: a command line that cannot work does not wait.
func TestAWrongCommandLineIsRefusedBeforeThePlayLock(t *testing.T) {
	p := started(t)
	for _, args := range [][]string{
		{"update", "gone"},
		{"rollback"},
		{"rollback", "gone"},
		{"hold", "ccy"},
		{"hold", "gone", "0.1.9"},
		{"hold", "ccy", "new"},
		{"release", "ccy", "new"},
	} {
		var out, errs bytes.Buffer
		app := toolrange.App{Out: &out, Err: &errs, Rows: p.rows, Updater: p.u, PlayLock: func(context.Context) (func() error, error) {
			t.Errorf("%q took the play lock", args)
			return nil, errPlay
		}}
		if code := app.Run(context.Background(), args); code != term.ExitUsage {
			t.Errorf("%q: exit %d, %q", args, code, errs.String())
		}
	}
}

func TestAPlayLockThatIsNotTakenChangesNothing(t *testing.T) {
	p := started(t)
	var out, errs bytes.Buffer
	app := toolrange.App{Out: &out, Err: &errs, Rows: p.rows, Updater: p.u, PlayLock: func(context.Context) (func() error, error) {
		return nil, errPlay
	}}
	if code := app.Run(context.Background(), []string{"update"}); code != term.ExitFailure || !strings.Contains(errs.String(), errPlay.Error()) {
		t.Errorf("exit %d, %q", code, errs.String())
	}
	p.want("0.1.5 - -", "0.1.79 - -")
}

func TestAWrongCommandLineIsRefusedAndChangesNothing(t *testing.T) {
	for _, args := range [][]string{
		{},
		{"frob"},
		{"status", "ccy"},
		{"rollback"},
		{"rollback", "ccy", "teamchat"},
		{"rollback", "gone"},
		{"rollback", "teamchat"},
		{"update", "teamchat"},
		{"update", "gone"},
		{"hold", "ccy"},
		{"hold", "ccy", "x"},
		{"release", "ccy", "0.1.6"},
		{"hold", "gone", "0.1.6"},
	} {
		p := started(t)
		got := p.run(args...)
		if got.code != term.ExitUsage || got.err == "" || got.out != "" {
			t.Errorf("%q: %+v", args, got)
		}
		p.want("0.1.5 - -", "0.1.79 - -")
	}
}

func TestHelpIsAnAnswer(t *testing.T) {
	p := newPair(t)
	for _, args := range [][]string{{"--help"}, {"update", "--help"}} {
		if got := p.run(args...); got.code != term.ExitOK || !strings.Contains(got.out, "rollback") || got.err != "" {
			t.Errorf("%q: %+v", args, got)
		}
	}
}
