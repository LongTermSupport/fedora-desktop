package apply

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/LongTermSupport/lts-agentic-teamchat/declare"
	teamroles "github.com/LongTermSupport/lts-agentic-teamchat/internal/roles"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
	"github.com/LongTermSupport/lts-agentic-teamchat/state"
)

// The operations a `pending` record names (SPEC-n2d MO1).
const (
	OpMemberAdd     = "member.add"
	OpMemberReturn  = "member.return"
	OpMemberReissue = "member.reissue"
	OpMemberPark    = "member.park"
	OpMemberRetire  = "member.retire"
	OpMemberSet     = "member.set"
	OpRoleApply     = "role.apply"
)

// The member operations' steps (MO2); a role change is the step `role <change> <handle>`
// (MO6).
const (
	StepClaim      = "claim"
	StepAccount    = "account"
	StepCredential = "credential"
	StepRevoke     = "revoke"
	StepDeactivate = "deactivate"
	StepNotice     = "notice"
	StepRole       = "role"
)

// The credential kinds a member verb asks for (DC16).
const (
	CredPassword = credPassword
	CredToken    = credToken
)

// opSteps are each member operation's steps in order (MO2); `add` claims before its first.
var opSteps = map[string][]string{
	OpMemberAdd:     {StepAccount, StepCredential, StepRooms, StepNotice, StepRole},
	OpMemberReturn:  {StepAccount, StepCredential, StepRooms, StepNotice, StepRole},
	OpMemberReissue: {StepCredential},
	OpMemberPark:    {StepRevoke, StepRooms, StepNotice},
	OpMemberRetire:  {StepRooms, StepDeactivate, StepNotice},
	OpMemberSet:     {StepRooms},
	OpRoleApply:     {StepRoles},
}

// fromStates are the states each verb takes a member in (MO2).
var fromStates = map[string][]string{
	OpMemberReturn:  {MemberParked, MemberLost},
	OpMemberReissue: {MemberEnrolled},
	OpMemberPark:    {MemberEnrolled},
	OpMemberRetire:  {MemberEnrolled, MemberParked},
	OpMemberSet:     {MemberEnrolled, MemberParked},
}

// MemberRequest is one member verb: the handle, or for `add` the prefix, the seat (a number
// from 1, MO4, or Next with the seat parts to Avoid, SPEC-seat-add S20) and the kind;
// human_text for `add` and `set`; the credential kind for `add`, `return` and `reissue`.
type MemberRequest struct {
	Op, Handle, Prefix string
	Seat               int
	Next               bool
	Avoid              []string
	Kind               string
	HumanText          bool
	Credential         string
	// Until and Note are what an add records of a temporary seat (ValidUntil, ValidNote).
	Until, Note string
}

// MaxNote is the longest note an add records, in bytes.
const MaxNote = 200

// untilLayout is an end date's one form.
const untilLayout = "2006-01-02"

// ValidUntil is whether s is an end date: a day of the calendar as 2026-01-31.
func ValidUntil(s string) bool {
	_, err := time.Parse(untilLayout, s)
	return err == nil
}

// ValidNote is whether s is a note: one line of printable text, at most MaxNote bytes.
func ValidNote(s string) bool {
	return s != "" && len(s) <= MaxNote && utf8.ValidString(s) &&
		strings.IndexFunc(s, func(r rune) bool { return !unicode.IsPrint(r) }) < 0
}

// Past is whether the member's end date is over at now: the day itself still counts, in UTC.
// A member with no end date is never past.
func (m Member) Past(now time.Time) bool {
	return m.Until != "" && now.UTC().Format(untilLayout) > m.Until
}

// MaxAvoid is the most seat parts one `add --seat next` avoids (SPEC-seat-add S15).
const MaxAvoid = 64

// Credential is an issued credential (C 3.6.3); no format of it shows the secret.
type Credential struct {
	Kind, Secret string
}

func (c Credential) String() string { return c.Kind + " credential" }

// Format writes String for every verb, so the secret never reaches a log by a format.
func (c Credential) Format(f fmt.State, _ rune) {
	if _, err := io.WriteString(f, c.String()); err != nil {
		return
	}
}

// RunMember runs one member verb over the applied team (`team.json`), first completing any
// operation `pending` names (MO5).
func RunMember(ctx context.Context, d Deps, team declare.Team, req MemberRequest) (Result, error) {
	r := newRun(d, team, req.Op)
	err := r.member(ctx, req)
	r.res.Rooms = r.files.rooms
	return r.res, withOp(err, req.Op)
}

// RoleApply converges the coordinator to the applied team's (C 3.6.4, MO6).
func RoleApply(ctx context.Context, d Deps, team declare.Team) (Result, error) {
	r := newRun(d, team, OpRoleApply)
	err := r.roleApply(ctx)
	r.res.Rooms = r.files.rooms
	return r.res, withOp(err, OpRoleApply)
}

// withOp names op in a failure that names none yet: a roll-forward's names the pending one.
func withOp(err error, op string) error {
	if e, ok := errors.AsType[*Error](err); ok && e.Op == "" {
		e.Op = op
	}
	return err
}

func refusedf(format string, args ...any) error {
	return refused(StepFiles, fmt.Errorf(format, args...))
}

// loadApplied reads the files of a team `team apply` has made.
func (r *run) loadApplied() error {
	if err := r.files.load(); err != nil {
		return &Error{Step: StepFiles, Err: err}
	}
	if r.files.rooms.Main == "" {
		return refusedf("the team has no main room: run team apply first")
	}
	return nil
}

func (r *run) member(ctx context.Context, req MemberRequest) error {
	if err := r.loadApplied(); err != nil {
		return err
	}
	if _, err := r.target(req); err != nil {
		return err
	}
	done, err := r.settle(ctx, req)
	if err != nil || done {
		return err
	}
	handle, err := r.admit(ctx, req)
	if err != nil {
		return err
	}
	return r.start(ctx, req, handle)
}

// settle completes the pending operation first (MO5): as the caller's own when req asks for it
// again, which is then done unless a set asks for the other value; else as another verb's.
func (r *run) settle(ctx context.Context, req MemberRequest) (bool, error) {
	p := r.files.roster.Pending
	if p == nil {
		return false, nil
	}
	handle, err := r.target(req)
	if err != nil {
		return false, err
	}
	if pendingNext(req, p) {
		handle = p.Handle
	}
	retry, err := r.retryOf(req, handle, p)
	switch {
	case err != nil:
		return false, err
	case !retry:
		return false, r.rollForward(ctx)
	}
	r.res.Handle = p.Handle
	err = r.resume(ctx, p, req.Credential)
	return err != nil || req.Op != OpMemberSet, err
}

// pendingNext is whether req, an add of the next seat, asks again for the pending add p (n2d-D15):
// p's handle is numbered under req's prefix and its seat part is not one req avoids. Treating it
// as another verb's would leave the seat enrolled with its credential revoked and no holder.
func pendingNext(req MemberRequest, p *Pending) bool {
	if !req.Next || p.Op != OpMemberAdd {
		return false
	}
	h := mustHandle(p.Handle)
	_, numbered := h.SeatNumber()
	return numbered && h.Prefix().String() == req.Prefix && !slices.Contains(req.Avoid, h.Seat)
}

// admit is the handle req takes once MO3's refusals pass. An add or a return whose account is
// there deactivated records the handle retired, one write, and answers ErrRetired (MO4,
// n2d-D21), so lxc apply can tell it from every other refusal.
func (r *run) admit(ctx context.Context, req MemberRequest) (string, error) {
	handle, err := r.target(req)
	if err != nil {
		return "", err
	}
	r.res.Handle = handle
	err = r.refuse(ctx, req, handle)
	if !errors.Is(err, ErrRetired) {
		return handle, err
	}
	m := r.files.roster.Members[handle]
	if req.Op == OpMemberAdd {
		m = Member{Kind: req.Kind}
	}
	m.State, m.SinceMS = MemberRetired, r.now()
	r.files.roster.Members[handle] = m
	r.note("member " + handle + " retired")
	if serr := r.save(StepAccount); serr != nil {
		return "", serr
	}
	return "", err
}

// ErrRetired is a member's account found deactivated, so its handle is recorded retired: only
// `retire` deactivates, so the handle can never come back. The child answers it as the class
// `retired` (SPEC-n2a CC5), which no other refusal answers.
var ErrRetired = errors.New("is deactivated, so the handle is retired")

func deactivated(h string) error {
	return refused(StepAccount, fmt.Errorf("member %s's account %w", h, ErrRetired))
}

// retryOf is whether req asks again for the pending operation p (MO5): the same verb on its
// handle. An add asked again with another human_text, end date or note is refused, before any
// change.
func (r *run) retryOf(req MemberRequest, handle string, p *Pending) (bool, error) {
	if p.Op != req.Op {
		return false, nil
	}
	if p.Handle != handle {
		return false, nil
	}
	if req.Op != OpMemberAdd {
		return true, nil
	}
	if m := r.files.roster.Members[p.Handle]; m.HumanText != req.HumanText || m.Until != req.Until || m.Note != req.Note {
		return false, refusedf("member.add of %s is pending with human_text %t, end date %q and note %q: ask again with the same arguments, or any other verb finishes it", p.Handle, m.HumanText, m.Until, m.Note)
	}
	return true, nil
}

// target checks what a request says on its own and answers its handle (MO3, MO4).
func (r *run) target(req MemberRequest) (string, error) {
	if _, ok := opSteps[req.Op]; !ok || req.Op == OpRoleApply {
		return "", refusedf("operation %q is not a member operation", req.Op)
	}
	if issues(req.Op) && req.Credential != CredPassword && req.Credential != CredToken {
		return "", refusedf("the credential is password or token")
	}
	if req.Op == OpMemberAdd {
		return r.addTarget(req)
	}
	h, ok := proto.ParseHandle(req.Handle)
	switch {
	case !ok || h.String() != req.Handle:
		return "", refusedf("%q is not a member handle", req.Handle)
	case h.IsProbe():
		return "", refusedf("the probe handle is the migrate verbs' only")
	}
	return req.Handle, nil
}

// addTarget is the handle an `add` claims: the prefix numbered by the seat (MO4), or with Next
// the one nextFree chooses from the roster this run holds under the team lock (SPEC-seat-add
// S20), so two adders never choose one number.
func (r *run) addTarget(req MemberRequest) (string, error) {
	p, ok := proto.ParsePrefix(req.Prefix)
	switch {
	case !ok || p.String() != req.Prefix:
		return "", refusedf("%q is not a handle prefix", req.Prefix)
	case req.Kind != p.Type:
		return "", refusedf("the kind %q is not the prefix's type %q", req.Kind, p.Type)
	case req.Next && req.Seat != 0:
		return "", refusedf("the seat is a number or next, not both")
	case req.Next:
		h, err := nextFree(p, func(h string) bool { _, known := r.files.roster.Members[h]; return known }, req.Avoid)
		return h.String(), err
	case len(req.Avoid) > 0:
		return "", refusedf("avoid goes with the seat next only")
	case req.Seat < 1:
		return "", refusedf("the seat is a number from 1")
	}
	h, ok := p.Numbered(req.Seat)
	if !ok || h.IsProbe() {
		return "", refusedf("seat %d of %s is not a member handle", req.Seat, p)
	}
	return h.String(), nil
}

// nextFree is the lowest numbered handle under p that the roster keeps for no handle (known), in
// any state, and whose seat part avoid does not name (SPEC-seat-add S20, S21).
func nextFree(p proto.Prefix, known func(string) bool, avoid []string) (proto.Handle, error) {
	if len(avoid) > MaxAvoid {
		return proto.Handle{}, refusedf("avoid names %d seats, over %d", len(avoid), MaxAvoid)
	}
	for _, seat := range avoid {
		if _, ok := p.Named(seat); !ok {
			return proto.Handle{}, refusedf("avoid %q is not a seat part", seat)
		}
	}
	for n := 1; ; n++ {
		h, ok := p.Numbered(n)
		if !ok {
			return proto.Handle{}, refusedf("there is no free seat under %s", p)
		}
		if !h.IsProbe() && !known(h.String()) && !slices.Contains(avoid, h.Seat) {
			return h, nil
		}
	}
}

func issues(op string) bool {
	return op == OpMemberAdd || op == OpMemberReturn || op == OpMemberReissue
}

// refuse is MO3's refusals of the handle's state, and of an account that is there deactivated
// for the verbs that bring a member in, before any change.
func (r *run) refuse(ctx context.Context, req MemberRequest, h string) error {
	if err := r.refuseState(req, h); err != nil {
		return err
	}
	if req.Op != OpMemberAdd && req.Op != OpMemberReturn {
		return nil
	}
	acct, found, err := r.d.Admin.Account(ctx, r.userID(h))
	switch {
	case err != nil:
		return failed(StepAccount, err)
	case found && acct.Deactivated:
		return deactivated(h)
	}
	return nil
}

func (r *run) refuseState(req MemberRequest, h string) error {
	f := &r.files.roster
	m, known := f.Members[h]
	coordinator := h == r.team.Coordinator || h == f.Coordinator
	switch {
	case req.Op == OpMemberAdd && known:
		return refusedAdd(h, m.State)
	case req.Op == OpMemberAdd:
		return nil
	case !known:
		return stateRefused(req.Op, h, "", h+" is not a member of the team")
	case !slices.Contains(fromStates[req.Op], m.State):
		return stateRefused(req.Op, h, m.State, fmt.Sprintf("member %s is %s; %s takes a member that is %s", h, m.State, req.Op, strings.Join(fromStates[req.Op], " or ")))
	case req.Op == OpMemberRetire && coordinator:
		return refusedf("member %s is the coordinator: change the declaration and run team apply first", h)
	case req.Op == OpMemberSet && !req.HumanText && coordinator:
		return refusedf("member %s is the coordinator, which must read human text", h)
	}
	return nil
}

func refusedAdd(h, state string) error {
	why := "member " + h + " is " + state + " by an add that did not finish"
	switch state {
	case MemberEnrolled:
		why = "member " + h + " is enrolled: the seat number is taken, perhaps just now by another checkout of the same repository; choose again (member reissue only for a bundle this checkout lost)"
	case MemberParked, MemberLost:
		why = "member " + h + " is " + state + ": bring it back with member return"
	case MemberRetired:
		why = "member " + h + " is retired and can never return"
	}
	return stateRefused(OpMemberAdd, h, state, why)
}

// StateRefusal is an MO3 refusal of a verb by the roster state of its handle (State "" when the
// handle is no member), so a caller that recovers (an adder choosing again, a reissue offered)
// branches on Op, Handle and State and never on the words, which are Why (SPEC-seat-add S23).
type StateRefusal struct {
	Op, Handle, State string
}

// Error is the refusal's words, which stateRefused carries beside it.
func (e *StateRefusal) Error() string {
	state := e.State
	if state == "" {
		state = "no member"
	}
	return e.Op + " refused: " + e.Handle + " is " + state
}

// stateRefused is the refusal (70) whose message is why and whose cause is the StateRefusal.
func stateRefused(op, h, state, why string) error {
	return refused(StepFiles, &stateWords{why: why, cause: &StateRefusal{Op: op, Handle: h, State: state}})
}

// stateWords keeps MO3's words as the message while errors.AsType finds the StateRefusal.
type stateWords struct {
	why   string
	cause *StateRefusal
}

func (e *stateWords) Error() string { return e.why }
func (e *stateWords) Unwrap() error { return e.cause }

// start makes the operation's first write, its pending record with it (MO1), and runs it.
func (r *run) start(ctx context.Context, req MemberRequest, h string) error {
	f := &r.files.roster
	m := f.Members[h]
	switch req.Op {
	case OpMemberAdd:
		if seat, numbered := mustHandle(h).SeatNumber(); numbered {
			f.Counters[req.Prefix] = max(f.Counters[req.Prefix], int64(seat))
		}
		m = Member{State: MemberClaimed, Kind: req.Kind, HumanText: req.HumanText, SinceMS: r.now(), Until: req.Until, Note: req.Note}
		r.note("member " + h + " claimed")
	case OpMemberRetire:
		m.State, m.SinceMS = MemberRetired, r.now()
		r.note("member " + h + " retired")
	case OpMemberSet:
		if m.HumanText == req.HumanText {
			return nil
		}
		m.HumanText = req.HumanText
		r.note("member " + h + " human_text " + strconv.FormatBool(req.HumanText))
	}
	f.Members[h] = m
	f.Pending = &Pending{Op: req.Op, Handle: h, Step: opSteps[req.Op][0], SinceMS: r.now()}
	if err := r.save(StepClaim); err != nil {
		return err
	}
	return r.resume(ctx, f.Pending, req.Credential)
}

func mustHandle(s string) proto.Handle {
	h, ok := proto.ParseHandle(s)
	if !ok {
		panic("apply: a handle the roster file holds does not parse: " + strconv.Quote(s))
	}
	return h
}

// rollForward completes the pending operation another verb started (MO5): a credential it
// issued is revoked and never answered. A failure names the pending operation.
func (r *run) rollForward(ctx context.Context) error {
	p := r.files.roster.Pending
	if p == nil {
		return nil
	}
	err := r.finishPending(ctx, p)
	if errors.Is(err, ErrRetired) && r.files.roster.Pending == nil {
		r.res.Notes = append(r.res.Notes, "the pending "+p.Op+" of "+p.Handle+" ended: its account is deactivated, so the handle is retired")
		return nil
	}
	return withOp(err, p.Op)
}

func (r *run) finishPending(ctx context.Context, p *Pending) error {
	switch {
	case p.Op == OpTeamApply && !isRoleStep(p.Step):
		if err := r.converge(ctx, StepRooms); err != nil {
			return err
		}
		return r.clear(StepRooms)
	case p.Op == OpTeamApply:
		if err := r.finishRole(ctx, p); err != nil {
			return err
		}
		if err := r.assignActing(ctx); err != nil {
			return err
		}
		return r.clear(StepRoles)
	case p.Op == OpFailoverSwitch:
		return r.finishSwitch(ctx, p)
	}
	return r.resume(ctx, p, "")
}

// finishSwitch completes a recorded coordinator switch with no new reading: a role step the crash
// left is finished first, then the one function that assigns the acting seat makes the rest of the
// recorded change, and the record is cleared.
func (r *run) finishSwitch(ctx context.Context, p *Pending) error {
	switch {
	case isRoleStep(p.Step):
		if err := r.finishRole(ctx, p); err != nil {
			return err
		}
	case p.Step != StepRecord:
		return refusedf("the pending failover.switch has a step %q this build did not write", p.Step)
	}
	if r.recordedTarget() == "" {
		r.res.Notes = append(r.res.Notes, "the recorded switch to "+p.Switch.Promote+" was not made: it is not an enrolled seat that reads human text and that the declaration names")
	}
	if err := r.assignActing(ctx); err != nil {
		return err
	}
	return r.clear(StepRoles)
}

func (r *run) clear(step string) error {
	r.files.roster.Pending = nil
	return r.save(step)
}

func isRoleStep(step string) bool { return strings.HasPrefix(step, StepRole+" ") }

// resume runs p's operation from its step. cred is the credential kind of the caller who asked
// for this handle, "" when another verb completes it, which revokes instead of issuing.
func (r *run) resume(ctx context.Context, p *Pending, cred string) error {
	steps := opSteps[p.Op]
	i := slices.Index(steps, p.Step)
	role := isRoleStep(p.Step)
	if role {
		i = slices.IndexFunc(steps, func(s string) bool { return s == StepRole || s == StepRoles })
	}
	if i < 0 {
		return refusedf("the pending operation %q has no step %q", p.Op, p.Step)
	}
	if c := slices.Index(steps, StepCredential); c >= 0 && i > c {
		if err := r.credential(ctx, p, cred); err != nil {
			return err
		}
		if err := r.save(p.Step); err != nil {
			return err
		}
	}
	if role {
		if err := r.finishRole(ctx, p); err != nil {
			return err
		}
	}
	for ; i < len(steps); i++ {
		p.Step = steps[i]
		if err := r.step(ctx, p, cred); err != nil {
			return err
		}
		if i+1 < len(steps) {
			p.Step = steps[i+1]
			if err := r.save(p.Step); err != nil {
				return err
			}
		}
	}
	return r.clear(p.Step)
}

// step runs one step of p's operation.
func (r *run) step(ctx context.Context, p *Pending, cred string) error {
	switch p.Step {
	case StepAccount:
		return r.account(ctx, p)
	case StepCredential:
		return r.credential(ctx, p, cred)
	case StepRevoke:
		return r.park(ctx, p)
	case StepRooms:
		return r.converge(ctx, StepRooms)
	case StepDeactivate:
		return r.deactivate(ctx, p)
	case StepNotice:
		return r.memberNotice(ctx, p)
	case StepRole:
		return r.promoteWanted(ctx, p)
	case StepRoles:
		if err := r.checkRoles(ctx); err != nil {
			return err
		}
		return r.assignActing(ctx)
	}
	return refusedf("the pending operation %q has no step %q", p.Op, p.Step)
}

func (r *run) userID(h string) string { return proto.UserID(h, r.team.ServerName) }

// account makes the member's account when there is none. One deactivated since the verb's
// refusals ends the operation with the handle retired, so no later verb is blocked (n2d-D17).
func (r *run) account(ctx context.Context, p *Pending) error {
	id := r.userID(p.Handle)
	acct, found, err := r.d.Admin.Account(ctx, id)
	switch {
	case err != nil:
		return failed(StepAccount, err)
	case found && acct.Deactivated:
		m := r.files.roster.Members[p.Handle]
		m.State, m.SinceMS = MemberRetired, r.now()
		r.files.roster.Members[p.Handle] = r.revoked(m)
		r.note("member " + p.Handle + " retired")
		if err := r.guestCopy(StepAccount, p.Handle, ""); err != nil {
			return err
		}
		if err := r.clear(StepAccount); err != nil {
			return err
		}
		return deactivated(p.Handle)
	case found && r.files.roster.Members[p.Handle].State == MemberClaimed:
		r.note("member " + p.Handle + " account adopted")
	case !found:
		if _, err := r.d.Admin.CreateAccount(ctx, id, rand.Text(), r.team.Nicknames[p.Handle]); err != nil {
			return failed(StepAccount, err)
		}
		r.note("member " + p.Handle + " account created")
	}
	return nil
}

// credential issues the asked credential (a password reset with device logout, and for a token
// one login as the seat device), or with no caller for it revokes and marks a reissue (MO5).
func (r *run) credential(ctx context.Context, p *Pending, kind string) error {
	f := &r.files.roster
	m := f.Members[p.Handle]
	password := rand.Text()
	if err := r.d.Admin.ResetPassword(ctx, r.userID(p.Handle), password); err != nil {
		return failed(StepCredential, err)
	}
	m.State = MemberEnrolled
	if kind == "" {
		m.Needs = needsReissue
		f.Members[p.Handle] = r.revoked(m)
		r.res.Credential = nil
		r.note("member " + p.Handle + " revoked")
		return r.guestCopy(StepCredential, p.Handle, "")
	}
	c := &Credential{Kind: kind, Secret: password}
	token := ""
	if kind == CredToken {
		s, err := r.d.Admin.LoginDevice(ctx, p.Handle, password, paths.SeatDevice)
		if err != nil {
			return failed(StepCredential, err)
		}
		c.Secret = s.AccessToken.Reveal()
		token = c.Secret
	}
	if err := r.guestCopy(StepCredential, p.Handle, token); err != nil {
		return err
	}
	m.Cred, m.CredSeq, m.CredMS, m.Needs = kind, f.Seq+1, r.now(), ""
	f.Members[p.Handle] = m
	r.res.Credential = c
	r.note("member " + p.Handle + " issued")
	return nil
}

// park revokes the member's credential and marks it parked.
func (r *run) park(ctx context.Context, p *Pending) error {
	if err := r.d.Admin.ResetPassword(ctx, r.userID(p.Handle), rand.Text()); err != nil {
		return failed(StepRevoke, err)
	}
	m := r.files.roster.Members[p.Handle]
	m.State, m.SinceMS = MemberParked, r.now()
	r.files.roster.Members[p.Handle] = r.revoked(m)
	r.note("member " + p.Handle + " parked")
	return r.guestCopy(StepRevoke, p.Handle, "")
}

// guestCopy keeps the child's copy of a guest seat's token, which the health tick posts the
// member's `disconnected` notice with (C 3.6.3), or removes it ("" token) with the credential.
func (r *run) guestCopy(step, handle, token string) error {
	if r.d.GuestDir == "" {
		return failed(step, errors.New("no directory for the guest seats' token copies"))
	}
	file := filepath.Join(r.d.GuestDir, handle+".token")
	if token == "" {
		if err := os.Remove(file); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return failed(step, err)
		}
		return nil
	}
	if err := os.Mkdir(r.d.GuestDir, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
		return failed(step, err)
	}
	if err := state.WriteFile(file, []byte(token), 0o600, -1); err != nil {
		return failed(step, err)
	}
	return nil
}

// revoked is m with no credential recorded, at the next write's seq (C 3.6.1).
func (r *run) revoked(m Member) Member {
	m.Cred, m.CredSeq, m.CredMS = "", r.files.roster.Seq+1, r.now()
	return m
}

func (r *run) deactivate(ctx context.Context, p *Pending) error {
	id := r.userID(p.Handle)
	acct, found, err := r.d.Admin.Account(ctx, id)
	if err != nil {
		return failed(StepDeactivate, err)
	}
	if !found || acct.Deactivated {
		return r.guestCopy(StepDeactivate, p.Handle, "")
	}
	if err := r.d.Admin.SetDeactivated(ctx, id, true); err != nil {
		return failed(StepDeactivate, err)
	}
	r.note("member " + p.Handle + " deactivated")
	return r.guestCopy(StepDeactivate, p.Handle, "")
}

// memberNotice posts the notice of the change p made (MO7).
func (r *run) memberNotice(ctx context.Context, p *Pending) error {
	switch p.Op {
	case OpMemberAdd, OpMemberReturn:
		role := teamroles.ForDuty(p.Handle == r.files.roster.Coordinator, r.team.DutyOf(p.Handle))
		return r.notice(ctx, p, proto.EventAdded, p.Handle, role)
	case OpMemberPark:
		return r.notice(ctx, p, proto.EventParked, p.Handle, "")
	}
	return r.notice(ctx, p, proto.EventRemoved, p.Handle, "")
}

// promoteWanted promotes an added or returned member the declaration names as coordinator; one
// that does not read human text stays wanted, and the answer says so (MO6).
func (r *run) promoteWanted(ctx context.Context, p *Pending) error {
	if p.Handle != r.team.Coordinator {
		return nil
	}
	if !r.files.roster.Members[p.Handle].HumanText {
		r.res.Notes = append(r.res.Notes, "coordinator "+p.Handle+" is declared but does not read human text, which a coordinator must: change the declaration or the member's human_text")
		return nil
	}
	return r.assignActing(ctx)
}

func (r *run) roleApply(ctx context.Context) error {
	if err := r.loadApplied(); err != nil {
		return err
	}
	if p := r.files.roster.Pending; p != nil && p.Op == OpRoleApply {
		return r.resume(ctx, p, "")
	}
	if err := r.rollForward(ctx); err != nil {
		return err
	}
	if err := r.checkRoles(ctx); err != nil {
		return err
	}
	if err := r.assignActing(ctx); err != nil {
		return err
	}
	if r.files.roster.Pending == nil {
		return nil
	}
	return r.clear(StepRoles)
}

// notice composes the admin's notice as A 7.4's composer judges it, over the roster just
// written, and posts it to main under a transaction ID derived from p, so a re-post is stored
// once (MO7).
func (r *run) notice(ctx context.Context, p *Pending, event, handle, role string) error {
	armed, err := r.d.Armed()
	if err != nil {
		return refused(p.Step, err)
	}
	roster, err := DeriveRoster(r.files.roster, r.team, armed)
	if err != nil {
		return refusedRoster(p.Step, r.team, err)
	}
	subject := r.userID(handle)
	to := slices.Clone(roster.Humans)
	if c, ok := roster.Coordinator(); ok && c != subject {
		to = append(to, c)
	}
	c := proto.Composer{Server: r.team.ServerName, Self: proto.AdminID(r.team.ServerName), Roster: roster}
	out, err := c.Notice(proto.Notice{Event: event, Subject: subject, Role: role, To: to}, noticeBody(event, handle, role))
	if err != nil {
		return refused(p.Step, err)
	}
	txn := noticeTxn(p, event, handle)
	if _, err := r.d.Admin.Send(ctx, r.files.rooms.Main, "m.room.message", txn, json.RawMessage(out.Content.Compact())); err != nil {
		return failed(p.Step, err)
	}
	r.note("notice " + event + " " + handle)
	return nil
}

// noticeBody is n2d-D5's one sentence per event.
func noticeBody(event, handle, role string) string {
	switch event {
	case proto.EventAdded:
		return handle + " was added to the team as " + role
	case proto.EventParked:
		return handle + " was parked by the owner"
	case proto.EventRemoved:
		return handle + " was removed from the team by the owner"
	}
	return handle + " is now the " + role
}

// noticeTxn is `tc` and 32 hex digits of SHA-256 over the operation, its start, its step and
// the notice.
func noticeTxn(p *Pending, event, handle string) string {
	sum := sha256.Sum256([]byte(strings.Join([]string{p.Op, p.Handle, strconv.FormatInt(p.SinceMS, 10), p.Step, event, handle}, "\x00")))
	return "tc" + hex.EncodeToString(sum[:16])
}

// finishRole completes a role step p records: the rooms converged and the `role` notice.
func (r *run) finishRole(ctx context.Context, p *Pending) error {
	parts := strings.Fields(p.Step)
	if len(parts) != 3 || (parts[1] != RoleDemoted && parts[1] != RolePromoted) || !validHandle(parts[2]) {
		return refusedf("the pending role step %q is not one this build wrote", p.Step)
	}
	if err := r.converge(ctx, p.Step); err != nil {
		return err
	}
	role := teamroles.ForSeat(parts[1] == RolePromoted)
	return r.notice(ctx, p, proto.EventRole, parts[2], role)
}
