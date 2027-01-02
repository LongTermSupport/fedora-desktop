// Package apply is `team apply`'s convergence of one team after its homeserver is ready
// (Plan 00209, DESIGN-v2-C-host.md 3.5.2 step 10, 3.6.1, 3.6.2 steps 2-5, 3.6.4, 3.6.5;
// SPEC-n2b.md AP1-AP12): the approval gate first, then one server admin, the humans' accounts,
// the rooms through the rooms engine from the roster derived from the roster file and the
// approved team, and the coordinator role, demotion before promotion. It keeps the roster file
// and the rooms record, and hands the approved team back as `team.json` for the caller to write.
package apply

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/LongTermSupport/lts-agentic-teamchat/declare"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/failover"
	teamroles "github.com/LongTermSupport/lts-agentic-teamchat/internal/roles"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/rooms"
	"github.com/LongTermSupport/lts-agentic-teamchat/matrix"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// Admin is the part of the matrix admin client apply calls.
type Admin interface {
	rooms.Client
	matrix.Pager
	ServerAdmins(ctx context.Context) ([]string, error)
	Account(ctx context.Context, userID string) (matrix.Account, bool, error)
	CreateAccount(ctx context.Context, userID, password, displayName string) (matrix.Account, error)
	SetLocked(ctx context.Context, userID string, locked bool) error
	SetDisplayName(ctx context.Context, userID, displayName string) error
	ResetPassword(ctx context.Context, userID, password string) error
	Devices(ctx context.Context, userID string) ([]matrix.Device, error)
	Activity(ctx context.Context, userID string) (matrix.Activity, bool, error)
	Presence(ctx context.Context, userID string) (string, bool, error)
	SetDeactivated(ctx context.Context, userID string, deactivated bool) error
	LoginDevice(ctx context.Context, userName, password, deviceID string) (matrix.Session, error)
	Send(ctx context.Context, roomID, eventType, txnID string, content json.RawMessage) (string, error)
}

// Deps is what a run uses: the admin client, the approvals, the team's two files
// (paths.RosterFile and paths.RoomsFile in production) and the clock of `since_ms`.
type Deps struct {
	Admin                 Admin
	Approvals             declare.Approvals
	RosterPath, RoomsPath string
	GuestDir              string // the guest seats' token copies (C 3.6.3), the child's own
	// ArmedPath is the host's failover switch as the admin parent recorded it (Plan 00002 Task 4.9);
	// empty is a Deps that was given none, which reads as off.
	ArmedPath string
	Now       func() time.Time
}

// Armed is whether the host's failover switch is on, read from the marker the admin parent keeps.
func (d Deps) Armed() (bool, error) {
	if d.ArmedPath == "" {
		return false, nil
	}
	return failover.Armed(d.ArmedPath)
}

// The steps a failure names (AP11); StepFiles is reading the roster file and rooms record.
const (
	StepGate   = "gate"
	StepAdmins = "admins"
	StepFiles  = "files"
	StepHumans = "humans"
	StepNames  = "nicknames"
	StepRooms  = "rooms"
	StepRoles  = "roles"
)

// Error is a failed run: the operation ("" for `team apply`), the step, and whether it is
// drift a rule refuses (exit 70).
type Error struct {
	Op, Step string
	Drift    bool
	Err      error
}

func (e *Error) Error() string {
	op := e.Op
	if op == "" || op == OpTeamApply {
		op = "team apply"
	}
	return op + ", step " + e.Step + ": " + e.Err.Error()
}

func (e *Error) Unwrap() error { return e.Err }

func refused(step string, err error) error { return &Error{Step: step, Drift: true, Err: err} }

// refusedRoster is a roster that cannot be derived. A team that declared the mail channel (Plan
// 00024) is told that its approved declaration is not applied and why, so a refusal is never read
// as the channel being live: the owner's approval was valid, and the account is what must change.
func refusedRoster(step string, team declare.Team, err error) error {
	if team.Comms != (proto.Comms{}) {
		err = fmt.Errorf("comms is approved, not applied: refused at apply, %w", err)
	}
	return refused(step, err)
}

// failed is a step that could not finish; the rooms engine's drift stays drift.
func failed(step string, err error) error {
	re, ok := errors.AsType[*rooms.Error](err)
	return &Error{Step: step, Drift: ok && re.Drift, Err: err}
}

// The role changes a run answers; each is posted as the admin's `role` notice (MO6).
const (
	RoleDemoted  = "demoted"
	RolePromoted = "promoted"
)

// RoleChange is one coordinator demotion or promotion.
type RoleChange struct {
	Handle, Change string
}

// Result is what a run changed: `team.json` of the approved team (`team apply`), the CHANGED
// lines, the role changes and the rooms; for a member verb its handle, the credential when the
// caller asked for one, and notes for the status record (MO8). On a failure it is what changed
// before it.
type Result struct {
	TeamFile   []byte
	Changed    []string
	Roles      []RoleChange
	Rooms      proto.RoomIDs
	Handle     string
	Credential *Credential
	Notes      []string
	// Password is `human password`'s new password, and Devices `human devices`' answer (HU2,
	// HU5); both are empty for every other operation.
	Password Password
	Devices  []matrix.Device
}

// run is one operation over a team's files; op is the operation a role change records as
// pending when none is (MO6).
type run struct {
	d     Deps
	op    string
	team  declare.Team
	files *store
	res   Result
}

func newRun(d Deps, team declare.Team, op string) *run {
	return &run{d: d, op: op, team: team, files: &store{team: team.ID, rosterPath: d.RosterPath, roomsPath: d.RoomsPath}}
}

// Run converges the team of the input, which must be approved (AP5).
func Run(ctx context.Context, d Deps, in declare.Input) (Result, error) {
	approved, err := d.Approvals.Load(in.ID())
	if err != nil {
		return Result{}, &Error{Step: StepGate, Err: err}
	}
	if err = declare.Hold(approved, in); err != nil {
		return Result{}, refused(StepGate, err)
	}
	r := newRun(d, asApproved(in.Team, *approved), OpTeamApply)
	r.res.TeamFile = r.team.Canonical()
	for _, step := range []func(context.Context) error{r.admins, r.load, r.checkRoles, r.checkStandIn, r.humans, r.nicknames, r.rooms, r.lockRemoved, r.assignActing, r.finish} {
		if err = step(ctx); err != nil {
			break
		}
	}
	r.res.Rooms = r.files.rooms
	return r.res, err
}

// asApproved is the team with its gated scalars from the approval; the gate has already held
// the lists equal as sets, and their declared order is kept.
func asApproved(t declare.Team, g declare.Gated) declare.Team {
	t.Coordinator, t.URL, t.Trust = g.Coordinator, g.URL, g.Trust
	return t
}

func (r *run) now() int64 { return r.d.Now().UnixMilli() }

func (r *run) note(line string) { r.res.Changed = append(r.res.Changed, line) }

func (r *run) save(step string) error {
	if err := r.files.saveRoster(); err != nil {
		return failed(step, err)
	}
	return nil
}

// admins holds the server to one admin account, `@admin` (AP6).
func (r *run) admins(ctx context.Context) error {
	got, err := r.d.Admin.ServerAdmins(ctx)
	if err != nil {
		return failed(StepAdmins, err)
	}
	want := proto.AdminID(r.team.ServerName)
	if !slices.Equal(got, []string{want}) {
		others := slices.DeleteFunc(slices.Clone(got), func(id string) bool { return id == want })
		return refused(StepAdmins, fmt.Errorf("the server's admins must be %s alone; the others: %s", want, strings.Join(others, ", ")))
	}
	return nil
}

// load reads the two files and completes a pending record (MO5): another operation's is rolled
// forward, and a role step of this verb's own is finished; this verb's other steps are what it
// runs anyway.
func (r *run) load(ctx context.Context) error {
	if err := r.files.load(); err != nil {
		return &Error{Step: StepFiles, Err: err}
	}
	switch p := r.files.roster.Pending; {
	case p == nil:
		return nil
	case p.Op != OpTeamApply:
		return r.rollForward(ctx)
	case isRoleStep(p.Step):
		return r.finishRole(ctx, p)
	}
	return nil
}

// checkRoles refuses a coordinator that can never hold the role (n2b-D6), and a declared duty
// for a handle the roster does not hold (PROPOSAL-seat-kinds.md), before any change.
func (r *run) checkRoles(context.Context) error {
	for _, d := range slices.Sorted(maps.Keys(r.team.Duties)) {
		if _, ok := r.files.roster.Members[d]; !ok {
			return refused(StepRoles, fmt.Errorf("the declared duties name %s, which is not a member of the team; add it first, or remove its entry", d))
		}
	}
	h := r.team.Coordinator
	m, ok := r.files.roster.Members[h]
	switch {
	case !ok:
		return nil
	case m.State == MemberRetired:
		return refused(StepRoles, fmt.Errorf("the declared coordinator %s is retired and can never be a member again", h))
	case !m.HumanText:
		return refused(StepRoles, fmt.Errorf("the declared coordinator %s does not read human text, which a coordinator must", h))
	}
	return nil
}

// humans gives each declared human an enrolled account (AP7), every account read and judged
// before the first change, and marks each human no longer declared removed.
func (r *run) humans(ctx context.Context) error {
	accounts := map[string]*matrix.Account{}
	for _, name := range r.team.Humans {
		acct, found, err := r.d.Admin.Account(ctx, proto.UserID(name, r.team.ServerName))
		switch {
		case err != nil:
			return failed(StepHumans, err)
		case found && (acct.Admin || acct.Deactivated):
			return refused(StepHumans, fmt.Errorf("human %s's account is an admin or deactivated", name))
		case found:
			accounts[name] = &acct
		}
	}
	for _, name := range r.team.Humans {
		if err := r.human(ctx, name, accounts[name]); err != nil {
			return err
		}
	}
	f := &r.files.roster
	for _, name := range slices.Sorted(maps.Keys(f.Humans)) {
		if h := f.Humans[name]; h.State == HumanEnrolled && !slices.Contains(r.team.Humans, name) {
			h.State, h.SinceMS = HumanRemoved, r.now()
			f.Humans[name] = h
			if err := r.save(StepHumans); err != nil {
				return err
			}
		}
	}
	return nil
}

// human creates the account (acct nil), unlocks and re-activates one locked or removed, or
// records one it did not make (adopted).
func (r *run) human(ctx context.Context, name string, acct *matrix.Account) error {
	f := &r.files.roster
	id := proto.UserID(name, r.team.ServerName)
	h, known := f.Humans[name]
	switch {
	case acct == nil:
		if _, err := r.d.Admin.CreateAccount(ctx, id, rand.Text(), ""); err != nil {
			return failed(StepHumans, err)
		}
		f.Humans[name] = Human{State: HumanEnrolled, SinceMS: r.now(), RevokedSeq: f.Seq + 1}
		r.note("human " + name + " created")
	case acct.Locked || (known && h.State == HumanRemoved):
		if acct.Locked {
			if err := r.d.Admin.SetLocked(ctx, id, false); err != nil {
				return failed(StepHumans, err)
			}
		}
		h.State, h.SinceMS = HumanEnrolled, r.now()
		f.Humans[name] = h
		r.note("human " + name + " unlocked")
	case !known:
		f.Humans[name] = Human{State: HumanEnrolled, SinceMS: r.now()}
		r.note("human " + name + " adopted")
	default:
		return nil
	}
	return r.save(StepHumans)
}

// nicknames sets the display name of each enrolled or parked member's account to the nickname the
// team declares for it (Plan 00023). A seat with none keeps the name it has, and a label for a
// seat with no member or no live account waits for it. The roster file is not touched: the
// account is the state.
func (r *run) nicknames(ctx context.Context) error {
	for _, handle := range slices.Sorted(maps.Keys(r.team.Nicknames)) {
		if m, ok := r.files.roster.Members[handle]; !ok || m.State != MemberEnrolled && m.State != MemberParked {
			continue
		}
		id := proto.UserID(handle, r.team.ServerName)
		acct, found, err := r.d.Admin.Account(ctx, id)
		if err != nil {
			return failed(StepNames, err)
		}
		want := r.team.Nicknames[handle]
		if !found || acct.Deactivated || acct.DisplayName == want {
			continue
		}
		if err := r.d.Admin.SetDisplayName(ctx, id, want); err != nil {
			return failed(StepNames, err)
		}
		r.note("member " + handle + " nickname set")
	}
	return nil
}

// rooms is bootstrap step 4 (AP8).
func (r *run) rooms(ctx context.Context) error { return r.converge(ctx, StepRooms) }

// converge runs the rooms engine over the roster derived now, and stores the roster rev the
// engine wrote, a failure's included.
func (r *run) converge(ctx context.Context, step string) error {
	armed, err := r.d.Armed()
	if err != nil {
		return refused(step, err)
	}
	team := r.channelTeam()
	roster, err := DeriveRoster(r.files.roster, team, armed)
	if err != nil {
		return refusedRoster(step, team, err)
	}
	// A new channel needs every member that reads main on a kit that drops the room seat's text
	// (Plan 00024 Task 1.11).
	if r.newChannel() && r.op == OpTeamApply {
		if err = r.checkMailKits(ctx, step); err != nil {
			return err
		}
	}
	t := rooms.Team{Server: r.team.ServerName, Team: r.team.ID.String(), Description: r.team.Description, Colour: r.team.Colour, Roster: roster}
	res, err := rooms.Converge(ctx, r.d.Admin, recorder{r}, t, r.files.rooms)
	r.res.Changed = append(r.res.Changed, res.Changed...)
	if res.RosterRev != 0 {
		r.files.roster.Rev = res.RosterRev
		err = errors.Join(err, r.files.saveRoster())
	}
	if err != nil {
		return failed(step, err)
	}
	// The mail rooms' copy of the roster (Plan 00024), written in the same run that wrote the
	// roster, and only after a converge that finished: a mirror of a roster that was not written
	// would be a copy of nothing.
	t.Roster.Rev = max(t.Roster.Rev, r.files.roster.Rev)
	if err = rooms.WriteMirror(ctx, r.d.Admin, t, res.Rooms, r.now()); err != nil {
		return failed(step, err)
	}
	return nil
}

// lockRemoved locks every removed human's account after the rooms step kicked it (AP7).
func (r *run) lockRemoved(ctx context.Context) error {
	f := &r.files.roster
	for _, name := range slices.Sorted(maps.Keys(f.Humans)) {
		if f.Humans[name].State != HumanRemoved {
			continue
		}
		id := proto.UserID(name, r.team.ServerName)
		acct, found, err := r.d.Admin.Account(ctx, id)
		if err != nil {
			return failed(StepHumans, err)
		}
		if !found || acct.Locked {
			continue
		}
		if err := r.d.Admin.SetLocked(ctx, id, true); err != nil {
			return failed(StepHumans, err)
		}
		r.note("human " + name + " locked")
	}
	return nil
}

// actingTarget is the seat that should act as coordinator with no new reading: the declared
// coordinator, except that a declared standby already acting stays so while it is a member.
// Only the health tick starts or ends a stand-in's time as coordinator; a run that has no reading
// keeps what the roster names.
func (r *run) actingTarget(eligible func(string) bool) string {
	if to := r.recordedTarget(); to != "" && eligible(to) {
		return to
	}
	cur := r.files.roster.Coordinator
	if cur != "" && cur != r.team.Coordinator && slices.Contains(r.team.Standbys, cur) && eligible(cur) {
		return cur
	}
	return r.team.Coordinator
}

// recordedTarget is the seat a recorded failover.switch promotes, "" when none is recorded or the
// seat is not one allowTarget accepts now (the declaration names it the coordinator or a standby,
// and it is an enrolled seat that reads human text): a switch is finished only to a seat a new one
// could be made to.
func (r *run) recordedTarget() string {
	p := r.files.roster.Pending
	if p == nil || p.Op != OpFailoverSwitch || p.Switch == nil || r.allowTarget(p.Switch.Promote) != nil {
		return ""
	}
	return p.Switch.Promote
}

// assignActing is the one function that assigns the roster's acting coordinator (AP9): the old one
// demoted and the rooms converged before the new one is promoted; a declared one not yet a member
// is wanted.
func (r *run) assignActing(ctx context.Context) error {
	f := &r.files.roster
	eligible := func(h string) bool {
		m, ok := f.Members[h]
		return ok && (m.State == MemberEnrolled || m.State == MemberParked)
	}
	want := r.actingTarget(eligible)
	if cur := f.Coordinator; cur != "" && (cur != want || !eligible(cur)) {
		f.Coordinator = ""
		r.setReturning(false)
		if err := r.role(ctx, cur, RoleDemoted); err != nil {
			return err
		}
	}
	wanted := ""
	switch {
	case want == "" || f.Coordinator == want:
	case eligible(want):
		f.Coordinator, f.CoordinatorWanted = want, ""
		f.StandingFor = r.standingFor()
		if err := r.role(ctx, want, RolePromoted); err != nil {
			return err
		}
	default:
		wanted = want
	}
	// The mark follows the declaration: a stand-in made the declared coordinator stands in for none,
	// and one that stays acts for the coordinator now declared.
	if standing := r.standingFor(); f.StandingFor != "" && f.StandingFor != standing {
		f.StandingFor = standing
	} else if f.CoordinatorWanted == wanted {
		return nil
	}
	f.CoordinatorWanted = wanted
	return r.save(StepRoles)
}

// role records the change as a step of the pending operation (one this run's op starts when
// none is), written with the coordinator change, then finishes it: the rooms and the `role`
// notice (MO6, n2d-D2). The step the operation was at is kept for its next write.
func (r *run) role(ctx context.Context, handle, change string) error {
	r.note("role " + handle + " " + change)
	r.res.Roles = append(r.res.Roles, RoleChange{Handle: handle, Change: change})
	f := &r.files.roster
	if f.Pending == nil {
		f.Pending = &Pending{Op: r.op, Step: StepRoles, SinceMS: r.now()}
	}
	p := f.Pending
	at := p.Step
	p.Step = StepRole + " " + change + " " + handle
	if err := r.save(p.Step); err != nil {
		return err
	}
	if err := r.finishRole(ctx, p); err != nil {
		return err
	}
	p.Step = at
	return nil
}

// finish clears the pending record a room create or a role change left (n2b-D8).
func (r *run) finish(context.Context) error {
	if r.files.roster.Pending == nil {
		return nil
	}
	return r.clear(StepRooms)
}

// recorder is the rooms engine's Recorder over the two files (AP3). A create during another
// operation leaves that operation's record: a room created and not recorded is adopted by the
// next run (RE9).
type recorder struct{ r *run }

func (rec recorder) Intent(purpose string) error {
	if p := rec.r.files.roster.Pending; p != nil && p.Op != OpTeamApply {
		return nil
	}
	rec.r.files.roster.Pending = &Pending{Op: OpTeamApply, Step: "create " + purpose, SinceMS: rec.r.now()}
	return rec.r.files.saveRoster()
}

func (rec recorder) Record(purpose, roomID string) error {
	slot := rec.r.files.rooms.Slot(purpose)
	if slot == nil {
		return fmt.Errorf("the rooms record has no %q room", purpose)
	}
	*slot = roomID
	if err := rec.r.files.saveRooms(); err != nil {
		return err
	}
	if p := rec.r.files.roster.Pending; p != nil && p.Op == OpTeamApply {
		p.Step = StepRooms
		return rec.r.files.saveRoster()
	}
	return nil
}

// placeholderRoom is a room ID of A's grammar, for validating a roster before its rooms exist.
func placeholderRoom(c string) string { return "!" + strings.Repeat(c, 43) }

// deriveFailover is the roster's optional `failover` key (Plan 00002): the declared coordinator and
// the declared standbys, in declaration order, that are members reading human text. A team with no
// standby, or whose coordinator or every standby is not such a member, names none.
func deriveFailover(team declare.Team, members map[string]proto.RosterMember) proto.Failover {
	server := team.ServerName
	eligible := func(handle string) (string, bool) {
		id := proto.UserID(handle, server)
		m, ok := members[id]
		return id, ok && m.HumanText
	}
	primary, ok := eligible(team.Coordinator)
	if !ok {
		return proto.Failover{}
	}
	var standbys []string
	for _, handle := range team.Standbys {
		if id, ok := eligible(handle); ok && id != primary && !slices.Contains(standbys, id) && len(standbys) < proto.MaxStandbys {
			standbys = append(standbys, id)
		}
	}
	if len(standbys) == 0 {
		return proto.Failover{}
	}
	return proto.Failover{Primary: primary, Standbys: standbys}
}

// receiptSender is the account the team declares for the handle's restart receipts, "" for none.
func receiptSender(team declare.Team, handle string) string {
	if local := team.ReceiptSenders[handle]; local != "" {
		return proto.UserID(local, team.ServerName)
	}
	return ""
}

// DeriveRoster is A's roster from the roster file and the applied team (AP4): the enrolled
// declared humans, every enrolled or parked member, A's default limits. It is validated by A's
// rules, with placeholder rooms, before the rooms step uses it. The roster names the failover only
// while the host's switch is armed (Plan 00002 Task 4.9): a member sees only the roster, so a
// declared standby with the switch off arms neither the fence nor the replay of unanswered posts.
func DeriveRoster(f RosterFile, team declare.Team, armed bool) (proto.Roster, error) {
	server := team.ServerName
	r := proto.Roster{
		Team: team.ID.String(), Name: team.Name, Rev: f.Rev, RestoreEpoch: f.RestoreEpoch,
		Members: map[string]proto.RosterMember{}, Forge: team.Trust, Limits: proto.DefaultLimits(),
	}
	for _, name := range team.Humans {
		if h, ok := f.Humans[name]; ok && h.State == HumanEnrolled {
			r.Humans = append(r.Humans, proto.UserID(name, server))
		}
	}
	for handle, m := range f.Members {
		if m.State != MemberEnrolled && m.State != MemberParked {
			continue
		}
		role := teamroles.ForDuty(handle == f.Coordinator, team.DutyOf(handle))
		r.Members[proto.UserID(handle, server)] = proto.RosterMember{
			Role: role, HumanText: m.HumanText, Parked: m.State == MemberParked, Nickname: team.Nicknames[handle],
			ReceiptSender: receiptSender(team, handle),
		}
	}
	if armed {
		r.Failover = deriveFailover(team, r.Members)
	}
	r.Failover.Returning = r.Failover.Returning || (f.Returning && r.Failover.Primary != "")
	// The declared mail channel (Plan 00024): the three accounts by user id. The roster's own rule
	// holds them to enrolled workers, not parked and not failover seats.
	if team.Comms != (proto.Comms{}) {
		r.Comms = proto.Comms{
			Reader: proto.UserID(team.Comms.Reader, server), Sender: proto.UserID(team.Comms.Sender, server),
			RoomSeat: proto.UserID(team.Comms.RoomSeat, server),
		}
	}
	check := r
	check.Rev = max(r.Rev, 1)
	check.Rooms = proto.SideRooms{Reports: placeholderRoom("r"), Questions: placeholderRoom("q"), Meta: placeholderRoom("a")}
	if r.Comms != (proto.Comms{}) {
		check.Rooms.MailIn, check.Rooms.MailOut = placeholderRoom("i"), placeholderRoom("o")
	}
	if err := check.Validate(server, r.Team, placeholderRoom("m")); err != nil {
		return proto.Roster{}, err
	}
	return r, nil
}
