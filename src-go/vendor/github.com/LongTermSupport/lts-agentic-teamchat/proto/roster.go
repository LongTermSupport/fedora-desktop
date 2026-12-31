package proto

import (
	"errors"
	"fmt"
	"maps"
	"slices"
)

// The roster's state event (A 5.1).
const (
	RosterType = "teamchat.roster"
	// WireMajor is the one major of this design (A 3.1).
	WireMajor = 1
)

// The member roles of A 5.1. v2 writes and reads `coordinator` only: no `orchestrator` alias.
const (
	RoleCoordinator = "coordinator"
	RoleWorker      = "worker"
	RoleProbe       = "probe"
	// RoleLiaison is the one seat that carries the coordinator's questions to a human who talks to
	// it, and the human's answers back. It is a role, not a duty, because the questions room's
	// power levels and the wake filter read the roster. A reader that does not know it refuses the
	// roster, so a kit that knows it is released before any team declares one.
	RoleLiaison = "liaison"
)

// The bounds of A 5.1 and 11.2.
const (
	maxHumans    = 16
	maxMembers   = 64
	maxRepos     = 32
	maxBranches  = 8
	maxExclude   = 32
	maxPrefixes  = 32
	maxEpoch     = 999_999_999
	maxRosterRev = maxSafeInt
)

// RosterError is a roster the protocol refuses, which makes the team untrusted. Rule names the
// key at fault and never echoes a value (A 2.2).
type RosterError struct {
	Rule string
}

func (e *RosterError) Error() string { return "teamchat roster invalid: " + e.Rule }

// Roster is the decoded `teamchat.roster` content (A 5.1). Its `v` is WireMajor.
type Roster struct {
	Team          string
	Name          string
	Rev           int64
	RestoreEpoch  int64
	QuestionFloor int64
	Humans        []string
	Members       map[string]RosterMember
	Rooms         SideRooms
	Forge         Forge
	Limits        Limits
	Failover      Failover
	Comms         Comms
	Policy        Policy
}

// Comms is the roster's optional `comms` key (Plan 00024): the two accounts of a team's comms
// adapter, the reader that posts checked summaries in mail-in and the sender that acts in
// mail-out. Both are ordinary workers in the members list, so a reader from before the key sees
// plain workers with authority none and ignores the key. The zero value is a team that declares
// none, written as no key; the key and the two comms rooms go together.
type Comms struct {
	Reader, Sender string
	// RoomSeat is the one seat that reads the proxy's short strings in mail-in. It is a member of
	// mail-in and of no other room the coordinator reads but main, and never of mail-out.
	RoomSeat string
}

func (c Comms) set() bool { return c.Reader != "" || c.Sender != "" || c.RoomSeat != "" }

// Encode is the comms key's object.
func (c Comms) Encode() Value {
	return Obj(M("reader", Str(c.Reader)), M("sender", Str(c.Sender)), M("room_seat", Str(c.RoomSeat)))
}

func decodeComms(f *fields) Comms {
	obj, ok := f.object("comms", true, "comms")
	if !ok {
		return Comms{}
	}
	cf := readFields(obj, "comms")
	c := Comms{Reader: cf.str("reader", true, "comms"), Sender: cf.str("sender", true, "comms"), RoomSeat: cf.str("room_seat", true, "comms")}
	f.fail(cf.rule)
	return c
}

// validComms is whether the key is absent with no mail room, or names three distinct member
// workers (reader, sender, room seat), not parked and not a failover seat, with both mail rooms
// present.
func (r Roster) validComms() bool {
	c := r.Comms
	if !c.set() {
		return r.Rooms.MailIn == "" && r.Rooms.MailOut == ""
	}
	seats := []string{c.Reader, c.Sender, c.RoomSeat}
	if slices.Contains(seats, "") || r.Rooms.MailIn == "" || r.Rooms.MailOut == "" || len(sortedUnion(seats, nil)) != len(seats) {
		return false
	}
	fo := append([]string{r.Failover.Primary}, r.Failover.Standbys...)
	for _, id := range seats {
		m, ok := r.Members[id]
		if !ok || m.Role != RoleWorker || m.Parked || slices.Contains(fo, id) {
			return false
		}
	}
	return true
}

// Failover is the roster's optional `failover` key (Plan 00002): the declared primary coordinator,
// the standbys in the order they stand in, and the returning marker. The zero value is a team that
// declares no standby, and is written as no key at all, so a decoder that does not know the key reads
// an ordinary team whose coordinator changed.
type Failover struct {
	Primary   string
	Standbys  []string
	Returning bool
}

func (fo Failover) set() bool {
	return fo.Primary != "" || len(fo.Standbys) > 0 || fo.Returning
}

// MaxStandbys bounds the standbys a roster names.
const MaxStandbys = 4

// RosterMember is one agent's entry: its role, whether it reads human text (default true) and
// whether it is parked (default false). ReceiptSender is, for a seat on a host that restarts
// seats (Plan 00013 D5), the one user ID whose restart receipt for the seat counts: it is no
// member of the team, and "" when the seat's host declares none.
type RosterMember struct {
	Role          string
	HumanText     bool
	Parked        bool
	ReceiptSender string
	// Nickname is the label a person reads in place of the seat's handle, empty for none
	// (Plan 00023). It decides no role and no routing.
	Nickname string
}

// RestartReceiptFrom is whether a restart receipt for target posted by sender counts: sender is
// the receipt sender the team record names for target's host, and not empty.
func (r Roster) RestartReceiptFrom(target, sender string) bool {
	m, ok := r.Members[target]
	return ok && sender != "" && m.ReceiptSender == sender
}

// SideRooms are the room IDs of the reports, questions and meta rooms. Meta is optional: a
// team record written before meta existed has none, and Encode writes it only when set.
type SideRooms struct {
	Reports, Questions, Meta string
	// MailIn and MailOut are the two comms rooms (Plan 00024): both set or neither, each its own
	// room. A reader from before them ignores their keys.
	MailIn, MailOut string
}

// Forge is the roster's `forge` section: the allow-list of A 9.2. C decodes a declaration's
// `trust` with DecodeForge (seam row 16).
type Forge struct {
	Kind         string
	Org          string
	Repos        []ForgeRepo
	Exclude      []string
	PathPrefixes []string
}

// ForgeRepo is a listed repository; nil Branches means any branch proves it.
type ForgeRepo struct {
	Repo     string
	Branches []string
}

// DecodeRoster decodes and validates a roster for this server, team and main room. Unknown keys
// are ignored; `features` present at all is refused (A 3.1): v2 defines none.
func DecodeRoster(v Value, server, team, mainRoom string) (Roster, error) {
	f := readFields(v, "shape")
	if f.rule == "" && f.integer("v", true, 0, "version") != WireMajor {
		f.fail("version")
	}
	if f.has("features") {
		f.fail("features")
	}
	r := Roster{
		Team:          f.str("team", true, "shape"),
		Name:          f.str("name", true, "shape"),
		Rev:           f.integer("rev", true, 0, "shape"),
		RestoreEpoch:  f.integer("restore_epoch", false, 0, "shape"),
		QuestionFloor: f.integer("question_floor", false, 0, "shape"),
		Humans:        f.strs("humans", true, "shape"),
		Members:       decodeMembers(f, f.need("members", "shape")),
		Rooms:         decodeRooms(f, f.need("rooms", "shape")),
		Limits:        DefaultLimits(),
	}
	forge, err := decodeForgeShape(f.need("forge", "shape"))
	if f.rule != "" {
		return Roster{}, &RosterError{Rule: f.rule}
	}
	if err != nil {
		return Roster{}, err
	}
	r.Forge = forge
	if limits, ok := f.object("limits", false, "shape"); ok {
		if r.Limits, err = DecodeLimits(limits); err != nil {
			return Roster{}, err
		}
	}
	if f.has("failover") {
		r.Failover = decodeFailover(f)
	}
	if f.has("comms") {
		r.Comms = decodeComms(f)
	}
	if f.has("policy") {
		r.Policy = decodePolicy(f)
	}
	if f.rule != "" {
		return Roster{}, &RosterError{Rule: f.rule}
	}
	return r, r.Validate(server, team, mainRoom)
}

// decodeFailover is the `failover` key: an object naming a primary and its standbys, with an
// optional returning marker. A key that is present and names neither is refused, not read as none.
func decodeFailover(f *fields) Failover {
	obj, ok := f.object("failover", true, "failover")
	if !ok {
		return Failover{}
	}
	ff := readFields(obj, "failover")
	fo := Failover{
		Primary:   ff.str("primary", true, "failover"),
		Standbys:  ff.strs("standbys", true, "failover"),
		Returning: ff.boolean("returning", false, "failover"),
	}
	f.fail(ff.rule)
	return fo
}

// DeclaresStandby is whether the roster names a standby for the coordinator.
func (r Roster) DeclaresStandby() bool { return r.Failover.set() }

// validFailover is whether the key is absent, or names a primary and one to MaxStandbys distinct
// other seats, each a member that is a coordinator or worker and reads human text.
func (r Roster) validFailover() bool {
	fo := r.Failover
	if !fo.set() {
		return true
	}
	if fo.Primary == "" || len(fo.Standbys) < 1 || len(fo.Standbys) > MaxStandbys {
		return false
	}
	seats := append([]string{fo.Primary}, fo.Standbys...)
	for i, id := range seats {
		m, ok := r.Members[id]
		if !ok || !m.HumanText || (m.Role != RoleCoordinator && m.Role != RoleWorker) || slices.Contains(seats[:i], id) {
			return false
		}
	}
	return true
}

func decodeMembers(f *fields, obj Value) map[string]RosterMember {
	members := make(map[string]RosterMember, len(obj.members))
	for _, m := range obj.members {
		mf := readFields(m.Val, "shape")
		members[m.Key] = RosterMember{
			Role:          mf.str("role", true, "shape"),
			HumanText:     mf.boolean("human_text", true, "shape"),
			Parked:        mf.boolean("parked", false, "shape"),
			ReceiptSender: mf.str("receipt_sender", false, "shape"),
			Nickname:      mf.str("nickname", false, "shape"),
		}
		f.fail(mf.rule)
	}
	keepNicknames(members)
	return members
}

func decodeRooms(f *fields, obj Value) SideRooms {
	if obj.kind != KindObject {
		return SideRooms{}
	}
	rf := readFields(obj, "shape")
	rooms := SideRooms{
		Reports: rf.str("reports", true, "shape"), Questions: rf.str("questions", true, "shape"), Meta: rf.str("meta", false, "shape"),
		MailIn: rf.str("mail_in", false, "shape"), MailOut: rf.str("mail_out", false, "shape"),
	}
	f.fail(rf.rule)
	return rooms
}

// What a GitHub name may be, in any case: the refusals of DecodeForgeInput.
const (
	ownerAllowed     = "is not a GitHub owner: 1-39 ASCII letters, digits and hyphens, starting and ending with a letter or digit, in any case"
	ownerRepoAllowed = "is not a GitHub OWNER/REPO: the owner as for org, then the repository, 1-100 ASCII letters, digits, '.', '_' and '-', not '.' or '..' and not ending '.git', in any case"
)

// DecodeForgeInput decodes a `forge` section a person or a play wrote: its GitHub names (`org`,
// each `repos[].repo`, each `exclude`) are folded to ASCII lower case, the canonical form (A 9.1,
// A 2.3), then the section is validated as DecodeForge validates it. A name that is not a GitHub
// name in any case is refused naming what one may be, never echoing it.
func DecodeForgeInput(v Value) (Forge, error) {
	f, err := decodeForgeShape(v)
	if err != nil {
		return Forge{}, err
	}
	f.Org = asciiLower(f.Org)
	if f.Org != "" && !ValidOwner(f.Org) {
		return Forge{}, errors.New("org " + ownerAllowed)
	}
	for i := range f.Repos {
		f.Repos[i].Repo = asciiLower(f.Repos[i].Repo)
		if !ValidOwnerRepo(f.Repos[i].Repo) {
			return Forge{}, fmt.Errorf("repos[%d].repo %s", i, ownerRepoAllowed)
		}
	}
	for i := range f.Exclude {
		f.Exclude[i] = asciiLower(f.Exclude[i])
		if !ValidOwnerRepo(f.Exclude[i]) {
			return Forge{}, fmt.Errorf("exclude[%d] %s", i, ownerRepoAllowed)
		}
	}
	return f, f.Validate()
}

// DecodeForge decodes and validates a `forge` section on its own, in its canonical form: a read
// of a section a person wrote is DecodeForgeInput's.
func DecodeForge(v Value) (Forge, error) {
	f, err := decodeForgeShape(v)
	if err != nil {
		return Forge{}, err
	}
	return f, f.Validate()
}

func decodeForgeShape(v Value) (Forge, error) {
	f := readFields(v, "shape")
	forge := Forge{
		Kind:         f.str("kind", true, "shape"),
		Org:          f.str("org", false, "shape"),
		Exclude:      f.strs("exclude", false, "shape"),
		PathPrefixes: f.strs("path_prefixes", false, "shape"),
	}
	if repos, ok := f.get("repos", KindArray, false, "shape"); ok {
		forge.Repos = make([]ForgeRepo, 0, len(repos.items))
		for _, item := range repos.items {
			forge.Repos = append(forge.Repos, decodeForgeRepo(f, item))
		}
	}
	if f.rule != "" {
		return Forge{}, &RosterError{Rule: f.rule}
	}
	// An empty list is written as none (A 5.1's example writes `"path_prefixes": []`).
	if len(forge.Exclude) == 0 {
		forge.Exclude = nil
	}
	if len(forge.PathPrefixes) == 0 {
		forge.PathPrefixes = nil
	}
	return forge, nil
}

// decodeForgeRepo is one `repos` entry: `repo` and optional `branches`, nothing else (v1's
// exact entry shape).
func decodeForgeRepo(f *fields, item Value) ForgeRepo {
	rf := readFields(item, "shape")
	repo := ForgeRepo{Repo: rf.str("repo", true, "shape"), Branches: rf.strs("branches", false, "shape")}
	for _, m := range item.members {
		if m.Key != "repo" && m.Key != "branches" {
			rf.fail("shape")
		}
	}
	f.fail(rf.rule)
	return repo
}

// Validate holds the roster to every rule of A 5.1 and the list counts of 11.2.
func (r Roster) Validate(server, team, mainRoom string) error {
	checks := []struct {
		ok   bool
		rule string
	}{
		{ValidTeamID(team) && r.Team == team, "team"},
		{ValidDisplayName(r.Name), "name"},
		{r.Rev >= 1 && r.Rev <= maxRosterRev, "rev"},
		{r.RestoreEpoch >= 0 && r.RestoreEpoch <= maxEpoch, "restore_epoch"},
		{r.QuestionFloor >= 0 && r.QuestionFloor <= maxEpoch, "question_floor"},
		{r.validHumans(server), "humans"},
		{r.validMembers(server), "members"},
		{r.validNicknames(), "nickname"},
		{r.validFailover(), "failover"},
		{r.validPolicy(), rulePolicy},
		{validSideRooms(r.Rooms, mainRoom), "rooms"},
		{r.validComms(), "comms"},
	}
	for _, c := range checks {
		if !c.ok {
			return &RosterError{Rule: c.rule}
		}
	}
	if err := r.Forge.Validate(); err != nil {
		return err
	}
	return r.Limits.Validate()
}

func validSideRooms(rooms SideRooms, mainRoom string) bool {
	ok := ValidRoomID(rooms.Reports) && ValidRoomID(rooms.Questions) && rooms.Reports != rooms.Questions &&
		rooms.Reports != mainRoom && rooms.Questions != mainRoom
	if rooms.Meta != "" {
		ok = ok && ValidRoomID(rooms.Meta) && !slices.Contains([]string{mainRoom, rooms.Reports, rooms.Questions}, rooms.Meta)
	}
	return ok && validMailRooms(rooms, mainRoom)
}

// validMailRooms holds the two comms rooms to both or neither, each a room ID of its own: not main,
// not another side room, not each other.
func validMailRooms(rooms SideRooms, mainRoom string) bool {
	if rooms.MailIn == "" && rooms.MailOut == "" {
		return true
	}
	if !ValidRoomID(rooms.MailIn) || !ValidRoomID(rooms.MailOut) || rooms.MailIn == rooms.MailOut {
		return false
	}
	taken := []string{mainRoom, rooms.Reports, rooms.Questions, rooms.Meta}
	return !slices.Contains(taken, rooms.MailIn) && !slices.Contains(taken, rooms.MailOut)
}

// ID is the side room of purpose's ID, "" for main or a purpose that is not a room's.
func (rooms SideRooms) ID(purpose string) string {
	switch purpose {
	case PurposeReports:
		return rooms.Reports
	case PurposeQuestions:
		return rooms.Questions
	case PurposeMeta:
		return rooms.Meta
	case PurposeMailIn:
		return rooms.MailIn
	case PurposeMailOut:
		return rooms.MailOut
	}
	return ""
}

// Encode is the roster's `rooms` section, `meta` and the two comms rooms only when set.
func (rooms SideRooms) Encode() Value {
	members := []Member{M("reports", Str(rooms.Reports)), M("questions", Str(rooms.Questions))}
	if rooms.Meta != "" {
		members = append(members, M("meta", Str(rooms.Meta)))
	}
	if rooms.MailIn != "" {
		members = append(members, M("mail_in", Str(rooms.MailIn)), M("mail_out", Str(rooms.MailOut)))
	}
	return Obj(members...)
}

// distinctList is a list of low to high distinct values, each valid.
func distinctList(list []string, low, high int, valid func(string) bool) bool {
	if len(list) < low || len(list) > high {
		return false
	}
	seen := make(map[string]bool, len(list))
	for _, s := range list {
		if seen[s] || !valid(s) {
			return false
		}
		seen[s] = true
	}
	return true
}

// Validate holds the forge section to A 5.1: kind github, at least one of org or a repo, the
// list counts of 11.2, and no excluded repository also listed.
func (f Forge) Validate() error {
	ok := f.Kind == ForgeGitHub &&
		(f.Org == "" || ValidOwner(f.Org)) &&
		(f.Org != "" || len(f.Repos) > 0) &&
		(f.Exclude == nil || distinctList(f.Exclude, 1, maxExclude, ValidOwnerRepo)) &&
		(f.PathPrefixes == nil || distinctList(f.PathPrefixes, 1, maxPrefixes, ValidPathPrefix))
	names := make([]string, 0, len(f.Repos))
	for _, repo := range f.Repos {
		ok = ok && (repo.Branches == nil || distinctList(repo.Branches, 1, maxBranches, ValidBranch)) &&
			!slices.Contains(f.Exclude, repo.Repo)
		names = append(names, repo.Repo)
	}
	if !ok || !distinctList(names, 0, maxRepos, ValidOwnerRepo) {
		return &RosterError{Rule: "forge"}
	}
	return nil
}

// Encode is the roster's content: every key in A 5.1's order, members sorted by user ID,
// `human_text` written only when false and `parked` only when true.
func (r Roster) Encode() Value {
	ids := slices.Sorted(maps.Keys(r.Members))
	members := make([]Member, 0, len(ids))
	for _, id := range ids {
		m := r.Members[id]
		entry := []Member{M("role", Str(m.Role))}
		if !m.HumanText {
			entry = append(entry, M("human_text", Bool(false)))
		}
		if m.Parked {
			entry = append(entry, M("parked", Bool(true)))
		}
		if m.ReceiptSender != "" {
			entry = append(entry, M("receipt_sender", Str(m.ReceiptSender)))
		}
		if m.Nickname != "" {
			entry = append(entry, M("nickname", Str(m.Nickname)))
		}
		members = append(members, M(id, Obj(entry...)))
	}
	out := []Member{
		M("v", Int(WireMajor)), M("team", Str(r.Team)), M("name", Str(r.Name)), M("rev", Int(r.Rev)),
		M("restore_epoch", Int(r.RestoreEpoch)), M("question_floor", Int(r.QuestionFloor)),
		M("humans", strArray(r.Humans)), M("members", Obj(members...)),
		M("rooms", r.Rooms.Encode()),
		M("forge", r.Forge.Encode()), M("limits", r.Limits.Encode()),
	}
	if r.Failover.set() {
		out = append(out, M("failover", r.Failover.Encode()))
	}
	if r.Comms.set() {
		out = append(out, M("comms", r.Comms.Encode()))
	}
	if !r.Policy.IsZero() {
		out = append(out, M("policy", r.Policy.Encode()))
	}
	return Obj(out...)
}

// Encode is the failover key's object; `returning` only when set.
func (fo Failover) Encode() Value {
	out := []Member{M("primary", Str(fo.Primary)), M("standbys", strArray(fo.Standbys))}
	if fo.Returning {
		out = append(out, M("returning", Bool(true)))
	}
	return Obj(out...)
}

// Encode is the forge section; `org`, `exclude` and `path_prefixes` only when set.
func (f Forge) Encode() Value {
	repos := make([]Value, 0, len(f.Repos))
	for _, repo := range f.Repos {
		entry := []Member{M("repo", Str(repo.Repo))}
		if repo.Branches != nil {
			entry = append(entry, M("branches", strArray(repo.Branches)))
		}
		repos = append(repos, Obj(entry...))
	}
	members := []Member{M("kind", Str(f.Kind))}
	if f.Org != "" {
		members = append(members, M("org", Str(f.Org)))
	}
	members = append(members, M("repos", Arr(repos...)))
	if f.Exclude != nil {
		members = append(members, M("exclude", strArray(f.Exclude)))
	}
	if f.PathPrefixes != nil {
		members = append(members, M("path_prefixes", strArray(f.PathPrefixes)))
	}
	return Obj(members...)
}

func strArray(list []string) Value {
	items := make([]Value, 0, len(list))
	for _, s := range list {
		items = append(items, Str(s))
	}
	return Arr(items...)
}

// SameExceptRev is whether two rosters differ in nothing but `rev`, the comparison C makes
// before it writes (C 3.6.1).
func (r Roster) SameExceptRev(o Roster) bool {
	o.Rev = r.Rev
	return r.Encode().Equal(o.Encode())
}

// NextRev is the `rev` of the next write: one above the larger of the event's and C's file's
// (seam row 17).
func NextRev(eventRev, fileRev int64) int64 { return max(eventRev, fileRev) + 1 }

// SenderClass is a sender's class (A 6.7).
type SenderClass int

// The sender classes of A 6.7.
const (
	SenderNone SenderClass = iota
	SenderAdmin
	SenderHuman
	SenderCoordinator
	SenderWorker
	SenderProbe
	SenderLiaison
)

// Sender is the class of a sender: the admin, a listed human, or a non-parked member by its
// role; anyone else, parked members included, is none.
func (r Roster) Sender(id, server string) SenderClass {
	switch {
	case id == AdminID(server):
		return SenderAdmin
	case r.IsHuman(id):
		return SenderHuman
	}
	m, ok := r.Members[id]
	if !ok || m.Parked {
		return SenderNone
	}
	switch m.Role {
	case RoleCoordinator:
		return SenderCoordinator
	case RoleWorker:
		return SenderWorker
	case RoleProbe:
		return SenderProbe
	case RoleLiaison:
		return SenderLiaison
	}
	return SenderNone
}

// IsHuman is whether id is a listed human.
func (r Roster) IsHuman(id string) bool { return slices.Contains(r.Humans, id) }

// AddressableAgent is a non-parked coordinator or worker (A 8.1).
func (r Roster) AddressableAgent(id string) bool {
	m, ok := r.Members[id]
	return ok && !m.Parked && (m.Role == RoleCoordinator || m.Role == RoleWorker)
}

// HumanText is whether a member reads human text: false for anyone not a member.
func (r Roster) HumanText(id string) bool {
	m, ok := r.Members[id]
	return ok && m.HumanText
}

// Coordinator is the non-parked coordinator, if any.
func (r Roster) Coordinator() (string, bool) {
	for id, m := range r.Members {
		if m.Role == RoleCoordinator && !m.Parked {
			return id, true
		}
	}
	return "", false
}

// Liaison is the non-parked liaison, if any.
func (r Roster) Liaison() (string, bool) {
	for id, m := range r.Members {
		if m.Role == RoleLiaison && !m.Parked {
			return id, true
		}
	}
	return "", false
}

func (r Roster) validHumans(server string) bool {
	return distinctList(r.Humans, 1, maxHumans, func(id string) bool { return ClassifyUserID(id, server) == IDHuman })
}

// liveCount is 1 for a member that is not parked, else 0.
func liveCount(m RosterMember) int {
	if m.Parked {
		return 0
	}
	return 1
}

// validReceiptSender is whether a member's receipt sender is none, or a user ID that is neither
// a member of the team nor a human of it.
func (r Roster) validReceiptSender(s string) bool {
	if s == "" {
		return true
	}
	_, member := r.Members[s]
	return !member && !slices.Contains(r.Humans, s) && userIDForm(s)
}

// validMembers: every key an agent of this server; the probe role exactly on the probe handle,
// at most one; at most one non-parked coordinator and at most one non-parked liaison, neither
// without human text.
func (r Roster) validMembers(server string) bool {
	if len(r.Members) > maxMembers {
		return false
	}
	coordinators, probes, liaisons := 0, 0, 0
	for id, m := range r.Members {
		h, ok := AgentHandle(id, server)
		if !ok || h.IsProbe() != (m.Role == RoleProbe) {
			return false
		}
		if !r.validReceiptSender(m.ReceiptSender) {
			return false
		}
		switch m.Role {
		case RoleCoordinator:
			if !m.HumanText {
				return false
			}
			coordinators += liveCount(m)
		case RoleLiaison:
			if !m.HumanText {
				return false
			}
			liaisons += liveCount(m)
		case RoleProbe:
			probes++
		case RoleWorker, RoleReviewer, RoleCollaborator, RoleDeployer, RoleSuspended:
		default:
			return false
		}
	}
	return coordinators <= 1 && probes <= 1 && liaisons <= 1
}
