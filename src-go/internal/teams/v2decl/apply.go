package v2decl

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/declare"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/status"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// PlayFile is the play that applies a declaration: the person runs it, ccy-teams never does.
const PlayFile = "playbooks/imports/play-teamchat.yml"

// Apply is `ccy-teams apply <team>` over a v2 team: the declaration read against the status
// record, and what a play run would change. It reads and writes nothing.
type Apply struct {
	Stdout, Stderr io.Writer
	// Declaration is the host_vars' v2 declarations.
	Declaration func() (declare.Declaration, error)
	// Status is the team's status record (found false: none).
	Status func(paths.TeamID) (status.Record, bool, error)
	// V1Declared is whether the team is also a declared v1 team.
	V1Declared func(ctx context.Context, team string) (bool, error)
	Now        func() time.Time
}

// Run answers a v2 team's apply; handled is false for any other argument (--all, an unknown team, a
// v1 team, or no host_vars file), which the caller refuses as v1 (Plan 00282). A team is v2 when its declaration names it or its status record says
// origin v2.
func (a *Apply) Run(ctx context.Context, args []string) (term.ExitCode, bool) {
	if len(args) != 1 {
		return term.ExitOK, false
	}
	d, err := a.Declaration()
	if errors.Is(err, os.ErrNotExist) {
		return term.ExitOK, false // no host_vars: no v2 team can be declared, so the caller refuses as v1
	}
	if err != nil {
		return a.fail(term.ExitFailure, "read the declaration: "+err.Error()), true
	}
	if args[0] == flagAll {
		return a.leaveOut(d), false
	}
	id, err := paths.ParseTeamID(args[0])
	if err != nil || !declared(d, id) {
		return term.ExitOK, false // not a declared v2 team: refused as v1, the v2 record untouched
	}
	rec, found, err := a.Status(id)
	if err != nil {
		return a.fail(term.ExitFailure, "read the status record of team "+args[0]+": "+err.Error()), true
	}
	v1, err := a.V1Declared(ctx, args[0])
	if err != nil {
		return a.fail(term.ExitFailure, "read the declared v1 teams: "+err.Error()), true
	}
	if v1 {
		return a.fail(term.ExitUsage, "team "+args[0]+" is both a declared v1 team and a teamchat team; remove one declaration."), true
	}
	v, err := Judge(d, id, rec, found, a.Now())
	if err != nil {
		return a.fail(term.ExitFailure, err.Error()), true
	}
	if _, err := io.WriteString(a.Stdout, v.Report()); err != nil {
		return term.ExitFailure, true
	}
	return term.ExitOK, true
}

const flagAll = "--all"

// leaveOut names the declared-present v2 teams apply --all never covers: --all is the v1 apply's,
// which the deactivation refuses (the caller's refusal follows), so each v2 team is read by its own
// `apply <team>`.
func (a *Apply) leaveOut(d declare.Declaration) term.ExitCode {
	var names []string
	for _, t := range d.Teams {
		if t.State == declare.StatePresent {
			names = append(names, t.ID.String())
		}
	}
	if len(names) == 0 {
		return term.ExitOK
	}
	return a.say("--all is not for teamchat team(s) " + strings.Join(names, ", ") +
		": ccy-teams apply <team> reads each one's verdict.")
}

func declared(d declare.Declaration, id paths.TeamID) bool {
	for _, t := range d.Teams {
		if t.ID == id {
			return true
		}
	}
	return false
}

func (a *Apply) fail(code term.ExitCode, msg string) term.ExitCode {
	if a.say(msg) != term.ExitOK {
		return term.ExitFailure
	}
	return code
}

func (a *Apply) say(msg string) term.ExitCode {
	if _, err := fmt.Fprintf(a.Stderr, "ccy-teams: %s\n", msg); err != nil {
		return term.ExitFailure
	}
	return term.ExitOK
}

// Report is the verdict as the person reads it.
func (v Verdict) Report() string {
	var b strings.Builder
	switch {
	case v.Absent && !v.Built:
		fmt.Fprintf(&b, "Team %s is declared absent and is not built: a play run changes nothing.\n", v.Team)
	case v.Current():
		fmt.Fprintf(&b, "Team %s: no difference the record can show; a play run may still change what it cannot (below).\n", v.Team)
	default:
		fmt.Fprintf(&b, "Team %s differs from its declaration; a play run would:\n", v.Team)
		for _, c := range v.Changes {
			fmt.Fprintf(&b, "  - %s\n", c)
		}
	}
	for _, n := range v.Notes {
		fmt.Fprintf(&b, "Note: %s.\n", n)
	}
	if v.Stale {
		b.WriteString("The status record is past its expiry: it shows the team as of the last health check, not now.\n")
	}
	if len(v.NotCompared) > 0 {
		fmt.Fprintf(&b, "Not compared, the record does not hold them: %s.\n", strings.Join(v.NotCompared, ", "))
	}
	fmt.Fprintf(&b, "To apply, run the teamchat play (%s) as you run this repository's plays; ccy-teams does not run it.\n", PlayFile)
	b.WriteString("Who approves a declaration change (teamchat_approve_teams) is a separate step: this does not write it.\n")
	return b.String()
}
