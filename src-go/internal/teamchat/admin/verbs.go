package admin

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/apply"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/backup"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/declare"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/host"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/host/lxc"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/proto"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/state"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/teamlock"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/ui"
)

// System is what the verbs reach beyond the process, each a seam (CV3-CV5): the host's
// (host.Deps; Bootstrap and LockWait are the verb's, and Pin, CtlUID and CtlGID team apply's
// from Pin and CtlIDs), the child, the seat side's bundles, the team CA certificate the reach
// facts carry (the bundles are given the same), the owner group, the health tick, the account
// database's homes and the backups' effects, built when a backup verb runs, as it reads the
// teamchat-ctl account (nil while unwired); for the child, its Opener. A seam that reads a host
// file reads it when a verb calls it, so a verb fails only on what it needs (n2f-W1). LXC is the
// `lxc apply`, `lxc restart` and `lxc start` seams; the verbs give it the Roster and Refresh themselves.
type System struct {
	Host    host.Deps
	Child   Child
	Bundles Bundles
	TeamCA  TeamCA
	// LXCURL is the base url the reach facts give an LXC guest (X5); the bundles are given the same.
	LXCURL     LXCURL
	OwnerGroup func() (int, error)
	Open       Opener
	// Place is the child's writer of a carried team's files (SC-C2), which the Opener cannot
	// serve: it needs the admin token the place writes.
	Place  Placer
	Pin    func() (host.Pin, error)
	CtlIDs func() (User, error)
	Health func() (HealthTick, error)
	Home   func(uid int) (string, error)
	LXC    func() (*lxc.Deps, error)
	Backup func() (backup.Deps, error)
	// Restore is the restore engine; production answers restore's refusal until DC8 (RW2).
	Restore func(ctx context.Context) (Restorer, error)
	// Drill is the restore drill, which writes the proof record Restore needs (issue #324).
	Drill func(ctx context.Context) (Driller, error)
	// Carry is the carry verbs' engine (SPEC-carry), built when a carry verb runs.
	Carry func() (Carrier, error)
	// RotateWrite replaces each file `team rotate-ca` replaces: state.WriteFile on a host.
	RotateWrite host.FileWriter
	// HistoryExport is the v1 history export of `migrate export` and `migrate export-verify`.
	HistoryExport func() (HistoryExport, error)
}

// Child asks the teamchat-ctl child one request (CC1); its start is the seam's (n2a-D6).
type Child interface {
	Ask(ctx context.Context, req Request) (Answer, error)
}

// Bundles is the seat side's bundle for a credential the child issued (C 3.7.2), with the
// team's main room the child answered beside it (BU1), and how the seat reaches its team.
type Bundles interface {
	Bundle(ctx context.Context, team declare.Team, handle, mainRoom string, c apply.Credential, reach Reach) (proto.Value, error)
}

// SeatWait is how long a member or role verb waits for the team lock: a launcher's seat take
// (C 3.4). The team verbs are the play's and wait host.PlayWait.
const SeatWait = 60 * time.Second

// The flags beside the args' keys they carry; a bool flag given reads flagTrue.
const (
	flagTeam      = "team"
	flagHumanText = "human-text"
	flagTrue      = "true"
)

// maxTeamFile caps the `team.json` root reads.
const maxTeamFile = 64 << 10

// ChildError is a failure the child answered; its class decides the exit code (CC6). A
// ClassState failure names the handle and its state.
type ChildError struct {
	Class         ErrorClass
	Message       string
	Handle, State string
}

func (e *ChildError) Error() string { return e.Message }

// refusal is a rule of a verb's own that said no (70).
type refusal struct{ problem string }

func (e *refusal) Error() string { return e.problem }

// usageError is a bad flag or argument (64).
type usageError struct{ problem string }

func (e *usageError) Error() string { return e.problem }

func usagef(format string, args ...any) error { return &usageError{fmt.Sprintf(format, args...)} }

// rootRuns are the verbs this slice builds.
func rootRuns() map[string]func(context.Context, Env, []string) term.ExitCode {
	runs := map[string]func(context.Context, Env, []string) term.ExitCode{
		"team apply": teamApply, "team approve": teamApprove, verbTeamRemove: teamRemove, "team rotate-ca": teamRotateCA,
		"team seal": teamSeal, verbTeamExport: teamExport, "team import": teamImport, "team carry-check": teamCarryCheck,
		verbTraffic:  teamTraffic,
		"role apply": memberVerb(apply.OpRoleApply),
		"health":     healthVerb, "element check": elementVerb(false), "element apply": elementVerb(true),
		"lxc apply": lxcApply, "lxc restart": lxcRestart, "lxc start": lxcStart,
		"lxc stop": lxcStop, "lxc reconcile": lxcReconcile,
		"lxc record-running": lxcRecordRunning, "lxc boot": lxcBoot, "lxc record-started": lxcRecordStarted,
		"backup": backupVerb, "backups": backupsVerb, "restore": restoreVerb, "restore-drill": restoreDrill,
		"units list": unitsList, "units print": unitsPrint,
		"human password": humanVerb(apply.OpHumanPassword), "human logout": humanVerb(apply.OpHumanLogout),
		"human devices":   humanVerb(apply.OpHumanDevices),
		verbMigrateExport: migrateExport, verbMigrateExportVerify: migrateExportVerify,
		"member serve": memberServe, "member list": memberList,
	}
	for _, op := range []string{apply.OpMemberAdd, apply.OpMemberReturn, apply.OpMemberReissue, apply.OpMemberPark, apply.OpMemberRetire, apply.OpMemberSet} {
		runs["member "+strings.TrimPrefix(op, "member.")] = memberVerb(op)
	}
	return runs
}

// memberFlags are each member and role verb's flags after --team, every one required (C 3.6.3).
var memberFlags = map[string][]string{
	apply.OpMemberAdd:     {keyPrefix, keySeat, keyKind, flagHumanText, keyCredential},
	apply.OpMemberReturn:  {keyHandle, keyCredential},
	apply.OpMemberReissue: {keyHandle, keyCredential},
	apply.OpMemberPark:    {keyHandle},
	apply.OpMemberRetire:  {keyHandle},
	apply.OpMemberSet:     {keyHandle, flagHumanText},
	apply.OpRoleApply:     {},
}

// system is the verb's System: Sys, else what Wire builds (WR1); a wiring that fails is 78.
func (e Env) system() (*System, term.ExitCode) {
	sys, err := e.wired()
	switch {
	case errors.Is(err, errUnwired):
		return nil, fail(e.Stderr, term.ExitFailure, err.Error())
	case err != nil:
		return nil, fail(e.Stderr, ExitConfig, err.Error())
	}
	return sys, term.ExitOK
}

var errUnwired = errors.New("this build has its verbs but no host seams: they are not wired yet")

func (e Env) wired() (*System, error) {
	switch {
	case e.Sys != nil:
		return e.Sys, nil
	case e.Wire == nil:
		return nil, errUnwired
	}
	sys, err := e.Wire()
	if err != nil {
		return nil, fmt.Errorf("the wiring: %w", err)
	}
	return sys, nil
}

func failWith(e Env, err error) term.ExitCode {
	if u, ok := errors.AsType[*usageError](err); ok {
		return fail(e.Stderr, term.ExitUsage, u.problem)
	}
	return fail(e.Stderr, ExitCodeOf(err), err.Error())
}

// memberVerb is a member or role verb (CV3): its flags, the team lock, `team.json`, the child,
// the status record, and one JSON document on stdout (answerIssued: on the secret screen when
// it carries an issued credential and stdout is a terminal).
func memberVerb(op string) func(context.Context, Env, []string) term.ExitCode {
	return func(ctx context.Context, e Env, args []string) term.ExitCode {
		sys, code := e.system()
		if code != term.ExitOK {
			return code
		}
		team, opArgs, err := memberArgs(op, args)
		if err != nil {
			return failWith(e, err)
		}
		lock, err := teamlock.Take(ctx, sys.Host.LockDir, team, op, SeatWait, sys.Host.Clock, sys.Host.Guard)
		if err != nil {
			return failWith(e, err)
		}
		w, err := memberWork(ctx, sys, op, team, opArgs, ReachURL)
		err = errors.Join(err, lock.Release())
		if w.doc != nil {
			if code = answerIssued(ctx, e, w); code != term.ExitOK {
				return code
			}
		}
		if err != nil {
			return failWith(e, err)
		}
		return term.ExitOK
	}
}

// issuedClearPrompt follows an issued credential on the alternate screen.
const issuedClearPrompt = "\nThis holds the credential's secret: pipe the verb into `teamchat seat place-issued` to place it.\nPress Enter to clear it from the screen.\n"

// answerIssued writes a member verb's document (issue 261). One carrying an issued credential,
// on a terminal, is shown on the alternate screen and cleared on Enter, so the secret stays in
// no scrollback; on a stream that is not a terminal (the pipe into `teamchat seat
// place-issued`), or with no credential, the document is the one plain line it always was.
func answerIssued(ctx context.Context, e Env, w work) term.ExitCode {
	return answerOnScreen(ctx, e, w.doc, w.bundle.Kind() == proto.KindObject, issuedClearPrompt)
}

// answerOnScreen writes a verb's one document: one holding a secret, on a terminal, on the
// alternate screen with prompt and cleared on Enter, so the secret stays in no scrollback;
// otherwise as one plain line. However the read of the Enter ends, the screen is left.
func answerOnScreen(ctx context.Context, e Env, doc []byte, secret bool, prompt string) term.ExitCode {
	screen := &term.SecretScreen{W: e.Stdout, Terminal: secret && e.isTerminal(e.Stdout)}
	screen.Show(string(doc) + "\n")
	var readErr error
	if screen.Showing() {
		screen.Show(prompt)
		if e.Stdin != nil {
			if err := awaitEnter(ctx, e); err != nil {
				readErr = fmt.Errorf("cannot read the Enter that clears the credential: %w", err)
			}
		}
		screen.Close()
	}
	if err := errors.Join(screen.Err(), readErr); err != nil {
		return fail(e.Stderr, term.ExitFailure, "cannot write the answer: "+err.Error())
	}
	return term.ExitOK
}

// clearHeading heads the question of the Enter that clears a secret screen. The screen shows
// its own prompt, so the question's heading and prompt are not written.
var clearHeading = ui.Here("teamchat-admin", "clear the secret from the screen")

// awaitEnter reads the Enter that clears a secret screen through ui.Lines: from a terminal for
// as long as the person needs, from anything else given up on once nothing has arrived for
// stdinread.PipedGiveUp (issue 260). The end of the input clears the screen as an Enter does.
func awaitEnter(ctx context.Context, e Env) error {
	lines := &ui.Lines{In: e.Stdin, Out: io.Discard, Prog: "teamchat-admin", Err: e.Stderr, Clock: e.Clock, IsTerminal: e.IsTerminal}
	if _, err := lines.Ask(ctx, clearHeading, "Enter", nil); err != nil && !errors.Is(err, ui.ErrInputEnded) {
		// The read given up on is still waiting on stdin, so Lines is not closed: the verb ends.
		return err
	}
	return lines.Close()
}

func memberArgs(op string, args []string) (paths.TeamID, []proto.Member, error) {
	names := memberFlags[op]
	values := append([]string{flagTeam}, names...)
	if op == apply.OpMemberAdd {
		values = append(values, keyAvoid)
	}
	flags, err := parseFlags(args, values)
	if err != nil {
		return paths.TeamID{}, nil, err
	}
	team, err := teamFlag(flags)
	if err != nil {
		return paths.TeamID{}, nil, err
	}
	var members []proto.Member
	for _, name := range names {
		v, given := flags[name]
		if !given {
			return paths.TeamID{}, nil, usagef("--%s is required", name)
		}
		arg, err := flagArg(name, v)
		if err != nil {
			return paths.TeamID{}, nil, err
		}
		members = append(members, proto.M(strings.ReplaceAll(name, "-", "_"), arg))
	}
	if v, given := flags[keyAvoid]; given {
		if flags[keySeat] != seatNext {
			return paths.TeamID{}, nil, usagef("--avoid goes with --seat %s only", seatNext)
		}
		avoid, err := avoidFlag(v)
		if err != nil {
			return paths.TeamID{}, nil, err
		}
		members = append(members, proto.M(keyAvoid, avoid))
	}
	return team, members, nil
}

// avoidFlag is --avoid's comma-separated seat parts as the child's array (SPEC-seat-add S20).
func avoidFlag(v string) (proto.Value, error) {
	var items []proto.Value
	var seen []string
	for part := range strings.SplitSeq(v, ",") {
		if !proto.ValidSeat(part) || slices.Contains(seen, part) {
			return proto.Value{}, usagef("--avoid is distinct seat parts joined by commas, not %q", v)
		}
		seen = append(seen, part)
		items = append(items, proto.Str(part))
	}
	if len(items) > apply.MaxAvoid {
		return proto.Value{}, usagef("--avoid names at most %d seats", apply.MaxAvoid)
	}
	return proto.Arr(items...), nil
}

func teamFlag(flags map[string]string) (paths.TeamID, error) {
	v, given := flags[flagTeam]
	if !given {
		return paths.TeamID{}, usagef("--team is required")
	}
	team, err := paths.ParseTeamID(v)
	if err != nil {
		return paths.TeamID{}, usagef("--team: %v", err)
	}
	return team, nil
}

// flagArg is a flag's value as the child's arg: --seat a number from 1 or next,
// --human-text true or false, --credential password or token.
func flagArg(name, v string) (proto.Value, error) {
	switch name {
	case keySeat:
		if v == seatNext {
			return proto.Str(v), nil
		}
		n, err := strconv.Atoi(v)
		if err != nil || !paths.ValidLXCSeat(n) || strconv.Itoa(n) != v {
			return proto.Value{}, usagef("--seat is a number from 1 to %d, or %s", paths.MaxLXCSeat, seatNext)
		}
		return proto.Int(int64(n)), nil
	case flagHumanText:
		if v != flagTrue && v != "false" {
			return proto.Value{}, usagef("--human-text is true or false")
		}
		return proto.Bool(v == flagTrue), nil
	case keyCredential:
		if v != apply.CredPassword && v != apply.CredToken {
			return proto.Value{}, usagef("--credential is password or token")
		}
	case keyHandle:
		return handleArg(v)
	}
	return proto.Str(v), nil
}

// handleArg is --handle, a member's handle. An empty one is what `--handle "$(...)"` gives when
// the command that names the seat failed, so it is refused saying so, before any team is read.
func handleArg(v string) (proto.Value, error) {
	if v == "" {
		return proto.Value{}, usagef("--handle is empty: the command that names the seat (teamchat seat handle) failed or printed nothing; nothing is reissued")
	}
	if h, ok := proto.ParseHandle(v); !ok || h.String() != v {
		return proto.Value{}, usagef("--handle %q is not a member handle", v)
	}
	return proto.Str(v), nil
}

// parseFlags reads `--name value` for values and a bare `--name` for bools, each at most once,
// and nothing else.
func parseFlags(args, values []string, bools ...string) (map[string]string, error) {
	out := map[string]string{}
	for i := 0; i < len(args); i++ {
		name, isFlag := strings.CutPrefix(args[i], "--")
		if !isFlag {
			return nil, usagef("unexpected argument %q", args[i])
		}
		if _, seen := out[name]; seen {
			return nil, usagef("--%s is given twice", name)
		}
		switch {
		case slices.Contains(bools, name):
			out[name] = flagTrue
		case slices.Contains(values, name):
			if i+1 >= len(args) || strings.HasPrefix(args[i+1], "--") {
				return nil, usagef("--%s needs a value", name)
			}
			i++
			out[name] = args[i]
		default:
			return nil, usagef("unknown flag %q", args[i])
		}
	}
	return out, nil
}

// work is what memberWork did: the answer document, the child's answer, and the bundle made (a
// zero Value when none is). Answer is nil when the child gave none or broke the rules.
type work struct {
	doc    []byte
	answer *Answer
	bundle proto.Value
}

// memberWork is a member or role verb's work, which its caller runs under the team lock, and
// every failure (the child's, the status record's, the bundle's) joined. reach is how an issued
// seat reaches the team: ReachURL for a person's verb, ReachBridge for the lxc apply's join.
func memberWork(ctx context.Context, sys *System, op string, team paths.TeamID, args []proto.Member, reach Reach) (work, error) {
	decl, tf, err := readTeamFile(sys.Host.Root, team)
	if err != nil {
		return work{}, err
	}
	a, err := ask(ctx, sys, op, team, proto.Obj(append([]proto.Member{proto.M(keyTeamFile, tf)}, args...)...))
	if a == nil {
		return work{}, err
	}
	if a.OK {
		if lie := asked(op, args, *a); lie != nil {
			return work{}, lie
		}
	}
	var bundle proto.Value
	if serr := sys.Host.Status.Refresh(ctx, team, false, nil); serr != nil {
		err = errors.Join(err, fmt.Errorf("the status record: %w", serr))
	}
	members := []proto.Member{proto.M("v", proto.Int(wireMajor)), proto.M("changed", lineArray(a.Changed))}
	if a.Handle != "" {
		members = append(members, proto.M(keyHandle, proto.Str(a.Handle)))
	}
	if len(a.Notes) > 0 {
		members = append(members, proto.M("notes", lineArray(a.Notes)))
	}
	if a.Error != nil {
		members = append(members, errorMember(a.Error))
	}
	if a.Credential != nil {
		b, berr := sys.Bundles.Bundle(ctx, decl, a.Handle, a.MainRoom, *a.Credential, reach)
		if berr != nil {
			err = errors.Join(err, fmt.Errorf("the bundle of %s: %w; member reissue issues a new credential", a.Handle, berr))
		} else {
			bundle = b
			members = append(members, proto.M("bundle", b))
		}
	}
	return work{doc: proto.Obj(members...).Compact(), answer: a, bundle: bundle}, err
}

// asked checks a child's answer against the request before root acts on it (C 3.3: the answer
// is the one thing root parses that a less-privileged process wrote): the handle asked for (for
// an add, the prefix's, numbered by the seat), and a credential of the kind
// asked for exactly when the verb issues one.
func asked(op string, args []proto.Member, a Answer) error {
	byKey := map[string]proto.Value{}
	for _, m := range args {
		byKey[m.Key] = m.Val
	}
	req, err := memberRequest(op, byKey)
	if err != nil {
		return err
	}
	lie := func(what string) error { return childLie(what, "no bundle is made") }
	if !answeredHandle(req, a.Handle) {
		return lie("handle " + strconv.Quote(a.Handle))
	}
	if err := answerFits(op, a); err != nil {
		return lie("a view or a notice")
	}
	issues := op == apply.OpMemberAdd || op == apply.OpMemberReturn || op == apply.OpMemberReissue
	switch {
	case issues && (a.Credential == nil || a.MainRoom == ""):
		return lie("no credential or no main room")
	case !issues && (a.Credential != nil || a.MainRoom != ""):
		return lie("a credential or a main room")
	case issues && a.Credential.Kind != req.Credential:
		return lie("a " + a.Credential.Kind + " credential")
	}
	return nil
}

// childLie is an answer that is not what the child was asked; then says what root does not do.
func childLie(what, then string) error {
	return fmt.Errorf("the %s child answered %s, not what it was asked: %s", paths.CtlUser, what, then)
}

// teamApplyAnswered refuses a team.apply answer that carries more than changed lines: it
// names no member and issues no credential.
func teamApplyAnswered(a Answer) error {
	if a.Handle != "" || len(a.Notes) > 0 || a.Credential != nil || a.MainRoom != "" {
		return childLie("a handle, notes, a credential or a main room", "its changes are not reported")
	}
	return nil
}

func answeredHandle(req apply.MemberRequest, handle string) bool {
	switch req.Op {
	case apply.OpRoleApply:
		return handle == ""
	case apply.OpMemberAdd:
		h, ok := proto.ParseHandle(handle)
		if !ok || h.Prefix().String() != req.Prefix {
			return false
		}
		n, numbered := h.SeatNumber()
		if req.Next {
			return numbered && !slices.Contains(req.Avoid, h.Seat)
		}
		return numbered && n == req.Seat
	}
	return handle == req.Handle
}

// readTeamFile is the applied `team.json` (DC18): a member verb never takes a declaration.
func readTeamFile(root string, team paths.TeamID) (declare.Team, proto.Value, error) {
	raw, found, err := state.ReadFile(root+paths.TeamDeclaration(team), maxTeamFile)
	if err != nil {
		return declare.Team{}, proto.Value{}, err
	}
	if !found {
		return declare.Team{}, proto.Value{}, &refusal{"team " + team.String() + " is not applied: run team apply first"}
	}
	decl, err := declare.DecodeTeamFile(raw)
	if err != nil {
		return declare.Team{}, proto.Value{}, err
	}
	v, err := proto.Parse(raw)
	return decl, v, err
}

// ask is the child's answer, nil when none came; a failed one is a ChildError beside it.
func ask(ctx context.Context, sys *System, op string, team paths.TeamID, args proto.Value) (*Answer, error) {
	a, err := sys.Child.Ask(ctx, Request{Op: op, Team: team, Args: args})
	if err != nil {
		return nil, fmt.Errorf("the %s child: %w", paths.CtlUser, err)
	}
	if !a.OK {
		return &a, &ChildError{Class: a.Error.Class, Message: a.Error.Message, Handle: a.Error.Handle, State: a.Error.State}
	}
	return &a, nil
}

// errorMember is a failed answer's error object in root's document: the class, and for
// ClassState the handle and its state, never the message, which goes to stderr (SPEC-seat-add
// S24).
func errorMember(e *AnswerError) proto.Member {
	members := []proto.Member{proto.M("class", proto.Str(string(e.Class)))}
	if e.Class == ClassState {
		members = append(members, proto.M(keyHandle, proto.Str(e.Handle)), proto.M("state", proto.Str(e.State)))
	}
	return proto.M("error", proto.Obj(members...))
}

// printChanged prints the play's CHANGED lines, those before a failure included, then the
// failure.
func printChanged(e Env, lines []string, err error) term.ExitCode {
	var b strings.Builder
	for _, line := range lines {
		b.WriteString("CHANGED\t" + line + "\n")
	}
	if code := answer(e, b.String()); code != term.ExitOK {
		return code
	}
	if err != nil {
		return failWith(e, err)
	}
	return term.ExitOK
}

// readInput is the one-team input on e's stdin (DR7), for the verb prog.
func readInput(e Env, prog string) (declare.Input, error) {
	raw, err := e.readStdin(prog, maxRequest)
	if err != nil {
		return declare.Input{}, fmt.Errorf("cannot read the input: %w", err)
	}
	if len(raw) > maxRequest {
		return declare.Input{}, fmt.Errorf("the input is over %d bytes", maxRequest)
	}
	return declare.DecodeInput(raw)
}

// teamApply is C 3.5.2 (CV5): host.Apply with step 10 the child's team.apply.
func teamApply(ctx context.Context, e Env, args []string) term.ExitCode {
	sys, code := e.system()
	if code != term.ExitOK {
		return code
	}
	if len(args) > 0 {
		return fail(e.Stderr, term.ExitUsage, "team apply takes no arguments: its input is the team's declaration on stdin")
	}
	owner, err := rootOwner(sys.Host.Root)
	if err == nil {
		err = checkFedora(sys.Host.Root, owner)
	}
	if err != nil {
		return failWith(e, err)
	}
	d := sys.Host
	if d.Pin, err = sys.Pin(); err != nil {
		return fail(e.Stderr, ExitConfig, "the server pin: "+err.Error())
	}
	ctl, err := sys.CtlIDs()
	if err != nil {
		return fail(e.Stderr, ExitConfig, "the "+paths.CtlUser+" account: "+err.Error())
	}
	d.CtlUID, d.CtlGID = ctl.UID, ctl.GID
	in, err := readInput(e, "team apply")
	if err != nil {
		return failWith(e, err)
	}
	d.LockWait = host.PlayWait
	d.Bootstrap = Bootstrapper(sys)
	lines, err := host.Apply(ctx, d, in)
	return printChanged(e, lines, err)
}

// bootstrap asks the child for team.apply with what only root can read (n2d-D7): the input,
// the approval and the registration key.
func bootstrap(ctx context.Context, sys *System, b host.Bootstrap) ([]string, error) {
	id := b.Input.ID()
	approved, err := sys.Host.Approvals.Load(id)
	if err != nil {
		return nil, err
	}
	if approved == nil {
		return nil, &refusal{"team " + id.String() + " has no approval"}
	}
	in, err := proto.Parse(b.Input.Encode())
	if err != nil {
		return nil, err
	}
	g, err := proto.Parse(declare.EncodeApproved(id, *approved))
	if err != nil {
		return nil, err
	}
	a, err := ask(ctx, sys, apply.OpTeamApply, id, proto.Obj(proto.M("input", in), proto.M("approved", g), proto.M("reg_key", proto.Str(b.RegKey))))
	if a == nil {
		return nil, err
	}
	if a.OK {
		if lie := teamApplyAnswered(*a); lie != nil {
			return nil, lie
		}
	}
	return a.Changed, err
}

// teamRemove is C 3.5.3 (CV5).
func teamRemove(ctx context.Context, e Env, args []string) term.ExitCode {
	sys, code := e.system()
	if code != term.ExitOK {
		return code
	}
	flags, err := parseFlags(args, []string{flagTeam}, "purge")
	if err != nil {
		return failWith(e, err)
	}
	team, err := teamFlag(flags)
	if err != nil {
		return failWith(e, err)
	}
	d := sys.Host
	d.LockWait = host.PlayWait
	lines, err := host.Remove(ctx, d, team, flags["purge"] == flagTrue)
	return printChanged(e, lines, err)
}

// changeOps are `team approve`'s one-field changes (AG6).
var changeOps = map[string]declare.Op{"add": declare.OpAdd, "remove": declare.OpRemove, "set": declare.OpSet}

// teamApprove is CV4: the input on stdin approved, whole or by one field's change, into
// `approved.json` with the owner group's gid.
func teamApprove(_ context.Context, e Env, args []string) term.ExitCode {
	sys, code := e.system()
	if code != term.ExitOK {
		return code
	}
	team, ch, err := approveArgs(args)
	if err != nil {
		return failWith(e, err)
	}
	in, err := readInput(e, "team approve")
	if err != nil {
		return failWith(e, err)
	}
	if in.ID() != team {
		return fail(e.Stderr, term.ExitUsage, "the input is team "+in.ID().String()+", not "+team.String())
	}
	gid, err := sys.OwnerGroup()
	if err != nil {
		return fail(e.Stderr, ExitConfig, "the owner group: "+err.Error())
	}
	lines, err := approve(sys.Host.Root, declare.FileApprovals{Path: func(id paths.TeamID) string { return sys.Host.Root + paths.ApprovedFile(id) }, GID: gid}, in, ch)
	return printChanged(e, lines, err)
}

func approveArgs(args []string) (paths.TeamID, *declare.Change, error) {
	flags, err := parseFlags(args, []string{flagTeam, "only", "add", "remove", "set"})
	if err != nil {
		return paths.TeamID{}, nil, err
	}
	team, err := teamFlag(flags)
	if err != nil {
		return paths.TeamID{}, nil, err
	}
	var ch *declare.Change
	for name, op := range changeOps {
		if v, given := flags[name]; given {
			if ch != nil {
				return paths.TeamID{}, nil, usagef("--add, --remove and --set are one change")
			}
			ch = &declare.Change{Field: flags["only"], Op: op, Value: v}
		}
	}
	if _, only := flags["only"]; only != (ch != nil) {
		return paths.TeamID{}, nil, usagef("--only names the field of one change: --add, --remove or --set")
	}
	return team, ch, nil
}

// approve writes what declare.Approve answers when it differs from the approval, and answers
// one line per field that changed.
func approve(root string, fa declare.FileApprovals, in declare.Input, ch *declare.Change) ([]string, error) {
	approved, err := fa.Load(in.ID())
	if err != nil {
		return nil, err
	}
	g, err := declare.Approve(approved, in, ch)
	if err != nil {
		return nil, err
	}
	diffs := declare.Compare(approved, in)
	if len(diffs) == 0 {
		return nil, nil
	}
	if err = host.MkdirStatus(root, in.ID()); err != nil {
		return nil, err
	}
	if err = fa.Save(in.ID(), g); err != nil {
		return nil, err
	}
	var lines []string
	for _, d := range diffs {
		if line := "approved " + d.Field; !slices.Contains(lines, line) {
			lines = append(lines, line)
		}
	}
	return lines, nil
}
