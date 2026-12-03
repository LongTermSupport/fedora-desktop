package v2decl_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/declare"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/status"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/v2decl"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

type applyWorld struct {
	cmd      *v2decl.Apply
	out, err bytes.Buffer
}

func newApply(t *testing.T, d declare.Declaration, rec status.Record, found bool) *applyWorld {
	t.Helper()
	w := &applyWorld{}
	w.cmd = &v2decl.Apply{
		Stdout:      &w.out,
		Stderr:      &w.err,
		Declaration: func() (declare.Declaration, error) { return d, nil },
		Status:      func(paths.TeamID) (status.Record, bool, error) { return rec, found, nil },
		V1Declared:  func(context.Context, string) (bool, error) { return false, nil },
		Now:         func() time.Time { return time.UnixMilli(1000) },
	}
	return w
}

func TestApplyPrintsTheVerdictAndNamesThePlay(t *testing.T) {
	w := newApply(t, declare.Declaration{Teams: []declare.Team{present(t)}}, status.Record{}, false)
	code, handled := w.cmd.Run(context.Background(), []string{"alpha"})
	if !handled || code != term.ExitOK {
		t.Fatalf("handled %v code %v", handled, code)
	}
	for _, want := range []string{"alpha", "build the team", "play-teamchat.yml", "teamchat_approve_teams"} {
		if !strings.Contains(w.out.String(), want) {
			t.Errorf("output lacks %q:\n%s", want, w.out.String())
		}
	}
}

func TestApplyOfACurrentTeamSaysSo(t *testing.T) {
	w := newApply(t, declare.Declaration{Teams: []declare.Team{present(t)}}, record(t), true)
	_, _ = w.cmd.Run(context.Background(), []string{"alpha"})
	if strings.Contains(w.out.String(), "as declared") || !strings.Contains(w.out.String(), "no difference") {
		t.Fatalf("output:\n%s", w.out.String())
	}
}

func TestApplyLeavesV1AndAllAlone(t *testing.T) {
	w := newApply(t, declare.Declaration{}, status.Record{}, false)
	for _, args := range [][]string{{"--all"}, {"other"}, {}, {"Not A Team"}} {
		if _, handled := w.cmd.Run(context.Background(), args); handled {
			t.Errorf("%v was taken", args)
		}
	}
}

func TestApplyNeverReadsTheV2RecordOfATeamTheDeclarationDoesNotName(t *testing.T) {
	w := newApply(t, declare.Declaration{}, status.Record{}, false)
	w.cmd.Status = func(paths.TeamID) (status.Record, bool, error) {
		t.Fatal("the status record of a v1 team was read")
		return status.Record{}, false, nil
	}
	if _, handled := w.cmd.Run(context.Background(), []string{"alpha"}); handled {
		t.Fatal("a team the declaration does not name was taken")
	}
}

func TestApplyRefusesByNameWhenTheRecordOfADeclaredTeamCannotBeRead(t *testing.T) {
	w := newApply(t, declare.Declaration{Teams: []declare.Team{present(t)}}, status.Record{}, false)
	w.cmd.Status = func(paths.TeamID) (status.Record, bool, error) {
		return status.Record{}, false, errors.New("permission denied")
	}
	code, handled := w.cmd.Run(context.Background(), []string{"alpha"})
	if !handled || code != term.ExitFailure || !strings.Contains(w.err.String(), "status record of team alpha") {
		t.Fatalf("handled %v code %v err %q", handled, code, w.err.String())
	}
}

func TestApplyAllSaysItLeavesTheV2TeamsOut(t *testing.T) {
	other := present(t)
	other.ID = team(t, "beta")
	absent := present(t)
	absent.ID = team(t, "gamma")
	absent.State = declare.StateAbsent
	w := newApply(t, declare.Declaration{Teams: []declare.Team{present(t), other, absent}}, status.Record{}, false)
	if _, handled := w.cmd.Run(context.Background(), []string{"--all"}); handled {
		t.Fatal("--all was taken")
	}
	for _, want := range []string{"--all", "alpha", "beta", "ccy-teams apply <team>"} {
		if !strings.Contains(w.err.String(), want) {
			t.Errorf("stderr lacks %q: %q", want, w.err.String())
		}
	}
	if strings.Contains(w.err.String(), "gamma") {
		t.Errorf("an absent team was named: %q", w.err.String())
	}
}

func TestApplyAllSaysNothingWhenNoV2TeamIsDeclared(t *testing.T) {
	w := newApply(t, declare.Declaration{}, status.Record{}, false)
	_, _ = w.cmd.Run(context.Background(), []string{"--all"})
	if w.err.Len() != 0 {
		t.Fatalf("stderr %q", w.err.String())
	}
}

func TestApplyRefusesATeamOnBothSystems(t *testing.T) {
	w := newApply(t, declare.Declaration{Teams: []declare.Team{present(t)}}, record(t), true)
	w.cmd.V1Declared = func(context.Context, string) (bool, error) { return true, nil }
	code, handled := w.cmd.Run(context.Background(), []string{"alpha"})
	if !handled || code != term.ExitUsage || !strings.Contains(w.err.String(), "both") {
		t.Fatalf("handled %v code %v err %q", handled, code, w.err.String())
	}
}

func TestApplyLeavesAMissingHostVarsToTheV1Apply(t *testing.T) {
	w := newApply(t, declare.Declaration{}, status.Record{}, false)
	w.cmd.Declaration = func() (declare.Declaration, error) {
		return declare.Declaration{}, fmt.Errorf("read the host_vars: %w", os.ErrNotExist)
	}
	if _, handled := w.cmd.Run(context.Background(), []string{"alpha"}); handled {
		t.Fatal("taken")
	}
}

func TestApplyFailsOnAnUnreadableDeclaration(t *testing.T) {
	w := newApply(t, declare.Declaration{}, status.Record{}, false)
	w.cmd.Declaration = func() (declare.Declaration, error) { return declare.Declaration{}, errors.New("bad yaml") }
	code, handled := w.cmd.Run(context.Background(), []string{"alpha"})
	if !handled || code != term.ExitFailure || !strings.Contains(w.err.String(), "bad yaml") {
		t.Fatalf("handled %v code %v err %q", handled, code, w.err.String())
	}
}
