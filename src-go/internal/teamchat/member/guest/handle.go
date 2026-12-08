package guest

import (
	"cmp"
	"errors"
	"io/fs"
	"os"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/exits"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/state"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/proto"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/seat"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/seatchoice"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/status"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/transcript"
)

// roleUnknown is a placed seat whose role its roster cache does not name: one whose session has
// not run since it was placed.
const roleUnknown = ""

// placedSeat is a seat found placed for the checkout: its handle, its seat.json, key, seat number,
// layout and directory, and its role once withRoles has read the cached rosters.
type placedSeat struct {
	handle proto.Handle
	bundle seat.Bundle
	key    paths.SeatKey
	number int
	layout paths.Layout
	dir    paths.Seat
	role   string
}

const (
	msgHandleCheckout exits.Template = "teamchat {} takes --checkout DIR, an absolute, clean path"
	msgHandleNone     exits.Template = "no LXC seat of team {} is placed for this checkout: place one with member add --kind lxc piped into teamchat seat place-lxc"
	msgHandleSeveral  exits.Template = "{} LXC seats of team {} are placed for this checkout ({}): {}; run this at a terminal to choose one by what it last did, or add --newest or --oldest to take the one placed last or first (with --role coordinator or --role worker, among that role's seats)"
	msgHandleNoRole   exits.Template = "no LXC seat of team {} placed for this checkout is the {} ({}); a seat's role is known once its session has run"
	msgHandleSameRole exits.Template = "{} LXC seats of team {} placed for this checkout are a {} ({}): {}; run this at a terminal to choose one by what it last did, or add --newest or --oldest to take the one placed last or first"
	msgHandleRole     exits.Template = "teamchat {} takes --role coordinator or --role worker"
	msgHandleOrder    exits.Template = "teamchat {} takes --newest or --oldest, not both"
	msgHandleBundle   exits.Template = "the seat of team {} placed for this checkout holds a seat.json that is not its own: place it again with teamchat seat place-lxc"
	msgHandleNotChose exits.Template = "no LXC seat of team {} was chosen; nothing is changed"
)

// The orders a pipe chooses a seat by (Plan 00269 Task 4.1 (B)): the one placed last or first.
const (
	OrderNewest = "newest"
	OrderOldest = "oldest"
)

// Pick is how one LXC seat is chosen among several of a team placed for one checkout (Plan 00269
// Task 4.1), never by its seat number or handle (Plan 00265 R90): Role narrows them to one role;
// Order (OrderNewest, OrderOldest) takes the one placed last or first, as a pipe does with no
// terminal; else Choose, at a terminal, is offered each seat as the launch chooser shows one
// (seatchoice.Row: its role, when it last ran and its conversation's first prompt) with when it
// was placed, and answers the index of the row chosen. With neither, several are refused, the
// refusal listing the same rows. Verb names the command in a usage refusal; NowMS is the time
// the rows are said against; ClaudeHome is where the user's Claude Code keeps its transcripts
// ("" is ~/.claude).
type Pick struct {
	Verb       string
	Role       string
	Order      string
	Choose     func(rows []string) (int, error)
	NowMS      int64
	ClaudeHome string
}

// HandleOffHost is `seat handle` (Plan 00269 decision 4.1-a parts (c) and (d), Task 4.1): the
// handle of the LXC seat of team placed for checkout in this user's home by `seat place-lxc`, so
// the reissue pipe that gives it a new credential takes its handle from the container, never from
// a person (Plan 00265 R90). The seat is chosen as KeyOffHost chooses it.
func HandleOffHost(h *Identity, team paths.TeamID, checkout string, p Pick) (proto.Handle, error) {
	s, err := pickOffHost(h, team, checkout, p)
	return s.handle, err
}

// KeyOffHost is the key of the LXC seat of team placed for checkout that p chooses, for `guest
// remove --checkout`. The seat is found as place-lxc keyed it (team, checkout, seat number):
// every key a seat number can make is matched against the keyed seats here, and the one found
// must hold a seat.json of team whose handle has that seat number. One seat is taken as it is;
// among several, p chooses (Pick), each seat's role read from the roster caches the running
// seats keep. None is not-found, a role naming none not-found, several with no way to choose
// ambiguous; nothing is changed.
func KeyOffHost(h *Identity, team paths.TeamID, checkout string, p Pick) (paths.SeatKey, error) {
	s, err := pickOffHost(h, team, checkout, p)
	return s.key, err
}

func pickOffHost(h *Identity, team paths.TeamID, checkout string, p Pick) (placedSeat, error) {
	if err := p.check(checkout); err != nil {
		return placedSeat{}, err
	}
	found, err := placedOffHost(h, team, checkout)
	if err != nil {
		return placedSeat{}, err
	}
	if len(found) == 0 {
		return placedSeat{}, exits.New(exits.CodeNotFound, &team, msgHandleNone, exits.Name(team.String()))
	}
	if p.Role == "" && len(found) == 1 {
		return found[0], nil
	}
	withRoles(h, found)
	candidates := ofRole(found, p.Role)
	switch {
	case len(candidates) == 0:
		return placedSeat{}, exits.New(exits.CodeNotFound, &team, msgHandleNoRole, exits.Team(team), exits.Words(p.Role), rolesInWords(found))
	case len(candidates) == 1:
		return candidates[0], nil
	}
	candidates = byPlacement(candidates)
	switch p.Order {
	case OrderNewest:
		return candidates[len(candidates)-1], nil
	case OrderOldest:
		return candidates[0], nil
	}
	rows, err := seatRows(h, team, checkout, candidates, p)
	if err != nil {
		return placedSeat{}, err
	}
	if p.Choose == nil {
		return placedSeat{}, noWayToChoose(team, p.Role, found, candidates, rows)
	}
	i, err := p.Choose(rows)
	if err != nil || i < 0 || i >= len(candidates) {
		return placedSeat{}, errors.Join(exits.New(exits.CodeUsage, &team, msgHandleNotChose, exits.Team(team)), err)
	}
	return candidates[i], nil
}

// check refuses a checkout the key cannot take, a role that is not one, or an order that is not
// one, as usage naming p's verb.
func (p Pick) check(checkout string) error {
	verb := p.Verb
	if verb == "" {
		verb = "seat handle"
	}
	switch {
	case !paths.ValidGuestPath(checkout):
		return exits.New(exits.CodeUsage, nil, msgHandleCheckout, exits.Words(verb))
	case p.Role != "" && p.Role != proto.RoleCoordinator && p.Role != proto.RoleWorker:
		return exits.New(exits.CodeUsage, nil, msgHandleRole, exits.Words(verb))
	case p.Order != "" && p.Order != OrderNewest && p.Order != OrderOldest:
		return exits.New(exits.CodeUsage, nil, msgHandleOrder, exits.Words(verb))
	}
	return nil
}

// ofRole is the seats of role, every seat for no role.
func ofRole(found []placedSeat, role string) []placedSeat {
	if role == "" {
		return found
	}
	var out []placedSeat
	for _, s := range found {
		if s.role == role {
			out = append(out, s)
		}
	}
	return out
}

// noWayToChoose is the refusal of several seats with no order and no terminal: the seats' roles,
// each candidate's row, and both ways to choose, in words.
func noWayToChoose(team paths.TeamID, role string, found, candidates []placedSeat, rows []string) error {
	listed := make([]exits.Fill, len(rows))
	for i, r := range rows {
		listed[i] = exits.Said(r)
	}
	if role == "" {
		return exits.New(exits.CodeAmbiguousMember, &team, msgHandleSeveral,
			exits.Count(int64(len(found))), exits.Team(team), rolesInWords(found), exits.Join("; ", listed...))
	}
	return exits.New(exits.CodeAmbiguousMember, &team, msgHandleSameRole,
		exits.Count(int64(len(candidates))), exits.Team(team), exits.Words(role), rolesInWords(found), exits.Join("; ", listed...))
}

// byPlacement is the seats oldest first by when each was placed: its seat.json's issue time,
// which a renewal moves on; of two placed at one time, the lower seat number counts first.
func byPlacement(seats []placedSeat) []placedSeat {
	sorted := slices.Clone(seats)
	slices.SortStableFunc(sorted, func(a, b placedSeat) int {
		if c := cmp.Compare(a.bundle.IssuedMS, b.bundle.IssuedMS); c != 0 {
			return c
		}
		return cmp.Compare(a.number, b.number)
	})
	return sorted
}

// seatRows are the seats as the chooser offers them, oldest placed first: the launch chooser's row
// (seatchoice.Row) from the seat's conversation record and that conversation's transcript, then
// when the seat was placed, the first and last said to be the oldest and the newest (what
// --oldest and --newest take). No row names a seat number or handle.
func seatRows(h *Identity, team paths.TeamID, checkout string, seats []placedSeat, p Pick) ([]string, error) {
	home := p.ClaudeHome
	if home == "" {
		home = h.Root.Path() + "/.claude"
	}
	dir := transcript.ClaudeDir(checkout, home)
	rows := make([]string, len(seats))
	for i, s := range seats {
		ran, prompt, err := lastRan(h, s, dir)
		if err != nil {
			return nil, err
		}
		// No boot time: an LXC seat is offered here only as placed, never as held by a session.
		row := seatchoice.Row(seatchoice.Seat{Role: s.role, LastRanMS: ran, Prompt: prompt}, team.String(), p.NowMS, 0)
		placed := "placed " + seatchoice.Ago(p.NowMS, s.bundle.IssuedMS)
		switch i {
		case 0:
			placed += ", the oldest"
		case len(seats) - 1:
			placed += ", the newest"
		}
		rows[i] = shown(row + " (" + placed + ")")
	}
	return rows, nil
}

// shown is a row as a terminal may be sent it: each control character (an escape a transcript's
// prompt may hold) a space.
func shown(row string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, row)
}

// lastRan is when s's session last ran (its conversation record) and that conversation's first
// prompt, read from its transcript in dir; 0 for a seat whose session never ran, "" for a
// transcript that is not there. A record or transcript that cannot be read is an error.
func lastRan(h *Identity, s placedSeat, dir string) (int64, string, error) {
	conv, err := state.Read(h.Root, s.layout.ConversationFile(), state.MaxConversation, state.DecodeConversation)
	if errors.Is(err, fs.ErrNotExist) {
		return 0, "", nil
	}
	if err != nil {
		return 0, "", err
	}
	path := dir + "/" + conv.SessionID + ".jsonl"
	fi, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) || err == nil && !fi.Mode().IsRegular() {
		return conv.WrittenMS, "", nil
	}
	if err != nil {
		return 0, "", err
	}
	prompt, err := transcript.FirstPrompt(path)
	return conv.WrittenMS, prompt, err
}

// rolesInWords is the placed seats counted by role, such as "a coordinator, 2 workers"; no seat
// is named, by number or handle.
func rolesInWords(found []placedSeat) exits.Fill {
	var fills []exits.Fill
	for _, part := range roleCounts(found) {
		fills = append(fills, exits.Words(part))
	}
	return exits.Join(", ", fills...)
}

// roleCounts is each role's count among the placed seats, in words.
func roleCounts(found []placedSeat) []string {
	count := map[string]int{}
	for _, s := range found {
		count[s.role]++
	}
	var parts []string
	for _, role := range []string{proto.RoleCoordinator, proto.RoleWorker, proto.RoleProbe, roleUnknown} {
		n := count[role]
		switch {
		case n == 0:
			continue
		case role == roleUnknown && n == 1:
			parts = append(parts, "a seat whose role is not known yet")
		case role == roleUnknown:
			parts = append(parts, strconv.Itoa(n)+" seats whose role is not known yet")
		case n == 1:
			parts = append(parts, "a "+role)
		default:
			parts = append(parts, strconv.Itoa(n)+" "+role+"s")
		}
	}
	return parts
}

// placedOffHost is every LXC seat of team placed for checkout, with its role.
func placedOffHost(h *Identity, team paths.TeamID, checkout string) ([]placedSeat, error) {
	numbers := make(map[string]int, paths.MaxLXCSeat)
	for n := 1; n <= paths.MaxLXCSeat; n++ {
		numbers[paths.LXCSeatKey(team, checkout, n).String()] = n
	}
	entries, err := h.Root.Entries(h.Root.Path() + "/.config/" + paths.Product + "/lxc")
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	var found []placedSeat
	for _, e := range entries {
		n, ok := numbers[e.Name]
		if !ok {
			continue
		}
		s, placed, err := placedHandle(h, team, paths.LXCSeatKey(team, checkout, n), n)
		if err != nil {
			return nil, err
		}
		if placed {
			found = append(found, s)
		}
	}
	return found, nil
}

// placedHandle is team's seat under key k with its role, placed is false when it has no
// seat.json; one whose handle is not of seat number n and type lxc is refused.
func placedHandle(h *Identity, team paths.TeamID, k paths.SeatKey, n int) (placedSeat, bool, error) {
	l, err := h.layout(k)
	if err != nil {
		return placedSeat{}, false, err
	}
	f, err := h.Root.Read(l.Seat(team).Bundle(), seat.MaxBundle)
	if errors.Is(err, fs.ErrNotExist) {
		return placedSeat{}, false, nil
	}
	if err != nil {
		return placedSeat{}, false, err
	}
	b, err := seat.DecodeBundle(f.Data)
	if err != nil || b.Team != team {
		return placedSeat{}, false, exits.New(exits.CodeBundle, &team, msgHandleBundle, exits.Name(team.String()))
	}
	handle := b.Handle()
	if handle.Type != status.KindLXC || handle.Seat != strconv.Itoa(n) {
		return placedSeat{}, false, exits.New(exits.CodeBundle, &team, msgHandleBundle, exits.Name(team.String()))
	}
	return placedSeat{handle: handle, bundle: b, key: k, number: n, layout: l, dir: l.Seat(team)}, true, nil
}

// withRoles gives each placed seat its role in the newest roster any of them caches (the roster
// a running member keeps in its seat's directory, verified before it is written), so a seat whose
// own cache predates a coordinator's handover is judged by the later roster. A cache that is
// missing, unreadable, or not this team's roster at its rev is no cache, as the member's engine
// treats it; a seat no cached roster names keeps roleUnknown and is never chosen by a role.
func withRoles(h *Identity, found []placedSeat) {
	var newest *proto.Roster
	for _, s := range found {
		if r, ok := cachedRoster(h, s); ok && (newest == nil || r.Rev > newest.Rev) {
			newest = &r
		}
	}
	if newest == nil {
		return
	}
	for i := range found {
		found[i].role = newest.Members[found[i].bundle.UserID].Role
	}
}

// cachedRoster is s's roster cache, ok only when it reads and is s's team's roster at its rev.
func cachedRoster(h *Identity, s placedSeat) (proto.Roster, bool) {
	c, rerr := state.Read(h.Root, s.dir.RosterCache(), state.MaxRosterCache, state.DecodeRosterCache)
	if rerr != nil {
		return proto.Roster{}, false
	}
	v, perr := proto.Parse(c.Content)
	if perr != nil {
		return proto.Roster{}, false
	}
	r, derr := proto.DecodeRoster(v, s.bundle.ServerName, s.bundle.Team.String(), s.bundle.MainRoom)
	return r, derr == nil && r.Rev == c.Rev
}
