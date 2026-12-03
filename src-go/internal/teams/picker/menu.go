package picker

import (
	"slices"
	"strings"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/agentbus"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/systemd"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/board"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/coordinator"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/flow"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/login"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/ops"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/seats"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/ui"
)

// The actions on a row, by ID. Every one is a line of the row's menu, which Enter on the row
// opens, and that is the only way to it: the list takes no shortcut keys.
const (
	actNew         = "new"
	actRestore     = "restore"
	actRemove      = "remove"
	actPark        = "park"
	actElement     = "element"
	actPassword    = "password"
	actUpdate      = "update"
	actHelp        = "help"
	actAttach      = "attach"
	actCoordinator = "coordinator"
	// actDemote is the role action that makes a coordinator a worker: the member's own, or the
	// takeover that replaces the team's coordinator. It is destructive, so it is listed last.
	actDemote     = "demote"
	actLxc        = "lxc-add"
	actStartLxc   = "start-lxc"
	actElementAll = "element-all"
	actShutdown   = "shutdown"
	actRestart    = "restart"
	actWindDown   = "wind-down"
	actSettings   = "settings"
	// actDevices lists the sessions a v2 team's person has signed in.
	actDevices = "devices"
	// actAskDescription and actAskLimit undo a never answer to an offer: menu lines of a team
	// marked never.
	actAskDescription = "ask-description"
	actAskLimit       = "ask-limit"
)

// closeLabel and compactLabel are a team row's two lines that act on every session of the team,
// each named by what it does (Plan 00257 SPEC-team-close.md D1): the close (`ccy-teams shutdown`,
// Plan 00201 SPEC-shutdown.md SD2) and the wind-down (`ccy-teams wind-down`, Plan 00203
// SPEC-team-wind-down.md W12).
func closeLabel(team string) string {
	return "Close every session of " + team + " (compact, then exit)"
}

func compactLabel(team string) string { return "Compact every session of " + team + " (stays open)" }

// backToList is the last line of every question: leaving it does nothing and shows the list.
const backToList = "Back to the list"

// action is one thing that can be done to a row: its ID, what it is called in the menu, and the
// few words the footer gives it.
type action struct {
	id string
	// label is the menu line; short is the footer's wording.
	label, short string
}

// ui is the action as the picker lists it: a menu line, with no key.
func (a action) ui() ui.Action { return ui.Action{ID: a.id, Label: a.label} }

// actionsFor is everything that can be done to row, the likeliest first and every destructive
// action last (lastDestructive). Every row offers adding an LXC container's agent to its team,
// just after starting a ccy session in it, and a team's row and a running seat's then offer
// adding a running session (addActions): the add lines stay together.
func (r *run) actionsFor(row board.Row) []action {
	if row.V2 {
		return lastDestructive(r.v2Actions(row))
	}
	acts := r.kindActions(row)
	lxc := action{actLxc, "Add an LXC container's agent to " + row.Team, "add an LXC container to " + row.Team}
	adds := append([]action{lxc}, r.addActions(row)...)
	return lastDestructive(slices.Insert(acts, slices.IndexFunc(acts, func(a action) bool { return a.id == actNew })+1, adds...))
}

// v2Actions are what reaches a row of a v2 (teamchat) team (SPEC-team-close TC1, TC16, TC17):
// its team's Compact (wind-down), Restart and Close, an LXC seat's start where it can work, a host
// seat's own lines while a session holds it (v2SeatActions), a team's own Edit settings, Add an
// LXC agent and Take down (the v2 wizards, which write the declaration), and help. No v1 flow
// (apply, remove, Element, adding a member) is offered on one: each acts on agent-bus.
func (r *run) v2Actions(row board.Row) []action {
	help := action{actHelp, helpLabel, "help"}
	switch {
	case row.Kind == board.KindTeam:
		return []action{
			r.v2OpenAction(row.Team),
			{actWindDown, compactLabel(row.Team), "compact " + row.Team + "'s sessions"},
			{actRestart, "Restart the team's desktop sessions", "restart " + row.Team + "'s desktop sessions"},
			{actAddRunning, "Add a running session to " + row.Team, "add a running session to " + row.Team},
			{actSettings, "Edit settings", "edit " + row.Team + "'s settings"},
			{actLxc, "Add an LXC container's agent to " + row.Team, "add an LXC container to " + row.Team},
			{actShutdown, closeLabel(row.Team), "close " + row.Team + "'s sessions"},
			help,
			{actRemove, "Take " + row.Team + " down", "take " + row.Team + " down"},
		}
	case row.Kind == board.KindHuman:
		return r.v2HumanActions(row, help)
	case row.Kind == board.KindLxc && r.lxcStarts[lxcStartKey(row)]:
		return []action{{actStartLxc, "Start its session in its LXC container", "start its session"}, help}
	case row.Kind.IsSession() && row.Record != "":
		return r.v2SeatActions(row, help)
	}
	return []action{help}
}

// v2SeatActions are a v2 host seat's, held by the session in row.Record (the seat store's holder):
// attaching it, whether it is started again after a reboot (when its record says), and taking
// the seat out of the team, with or without parking its member. Removal is `session remove`,
// which changes a running session only, so while the session is not running each line stays and
// says so.
func (r *run) v2SeatActions(row board.Row, help action) []action {
	acts := []action{{actAttach, unavailable("Attach this terminal to the seat's session", r.v2AttachRefusal(row)), "attach its session"}}
	switch current, recorded := r.snap.SessionRestore[row.Record]; {
	case !recorded:
	case current:
		acts = append(acts, action{actRestore, "Stop starting its session again after a reboot", "turn restore off"})
	default:
		acts = append(acts, action{actRestore, "Start its session again after a reboot", "turn restore on"})
	}
	why := r.v2RemoveRefusal(row)
	remove := "Remove its seat from " + row.Team
	return append(acts, help,
		action{actRemove, unavailable(remove, why), "remove its seat"},
		action{actPark, unavailable(remove+" and park its member", why), "remove its seat and park its member"})
}

// v2RemoveRefusal is why the seat's session cannot have a seat taken out of a team, "" when it
// can: `session remove` changes a running session, and only the holder whose seat lock is held
// (row.HolderRuns) is the seat's session, never a later session of the same name.
func (r *run) v2RemoveRefusal(row board.Row) string {
	if _, live := r.snap.Live[row.Record]; !live || !row.HolderRuns {
		return "it is not running in ccy's tmux"
	}
	return ""
}

// v2AttachRefusal is why the seat's session cannot be attached from here, "" when it can.
func (r *run) v2AttachRefusal(row board.Row) string {
	if why := r.v2RemoveRefusal(row); why != "" {
		return why
	}
	return r.sessionRefusal(row.Record)
}

// destructive is whether choosing a parks, removes, takes down, closes or restarts sessions or makes a
// coordinator a worker. Each still asks first, but none may be where the cursor starts.
func (a action) destructive() bool {
	return a.id == actRemove || a.id == actPark || a.id == actShutdown || a.id == actDemote || a.id == actRestart
}

// lastDestructive is acts with every destructive action moved to the end, each group in its
// order: a menu never starts on one, and Park, Remove or Take down is just above Back.
func lastDestructive(acts []action) []action {
	ordered := slices.DeleteFunc(slices.Clone(acts), action.destructive)
	for _, a := range acts {
		if a.destructive() {
			ordered = append(ordered, a)
		}
	}
	return ordered
}

// kindActions is what can be done to row because of what it is.
func (r *run) kindActions(row board.Row) []action {
	team := row.Team
	client := r.clientName(team)
	open := action{actElement, "Open " + team + " in " + client, "open " + team + " in " + client}
	start := r.startAction(team)
	help := action{actHelp, helpLabel, "help"}
	switch row.Kind {
	case board.KindTeam:
		every := r.everyClient()
		return append(append([]action{
			open,
			{actElementAll, "Open every team " + every + ", a window each", "open every team " + every},
			start,
			{actSettings, "Edit settings", "edit " + team + "'s settings"},
			{actUpdate, "Update every team that is out of date or not built", "update out-of-date teams"},
			{actRestart, "Restart the team's desktop sessions", "restart " + team + "'s desktop sessions"},
			{actWindDown, compactLabel(team), "compact " + team + "'s sessions"},
			{actShutdown, closeLabel(team), "close " + team + "'s sessions"},
			{actRemove, "Take " + team + " down", "take " + team + " down"},
		}, r.askAgainActions(team)...), help)
	case board.KindHuman:
		return r.humanActions(row, open, start, help)
	case board.KindCcy, board.KindCC:
	}
	return r.memberActions(row, open, start, help)
}

// clientName is the Matrix client team opens in, as the pass read it (Plan 00254 Task 6.2).
func (r *run) clientName(team string) string {
	if r.snap.Clients.Of(team) == ops.Lightning.Key {
		return ops.Lightning.Name
	}
	return ops.Element.Name
}

// everyClient is where Open every team opens them: "in Element" when every team opens in one
// client, else "in its own client".
func (r *run) everyClient() string {
	names := map[string]bool{}
	for _, team := range r.snap.Teams {
		names[r.clientName(team)] = true
	}
	if len(names) > 1 {
		return "in its own client"
	}
	for name := range names {
		return "in " + name
	}
	return "in " + ops.Element.Name
}

// startAction is starting a ccy session in team, in this folder. Where the header says a new
// session is unavailable the line stays, saying why, as ccy-sessions' new-session row does:
// choosing it shows the refusal (seats.NewSession), and the menu never offers what the header
// calls unavailable as if it ran.
func (r *run) startAction(team string) action {
	why := r.frame.newRefusal
	if why == "" && r.snap.StateOf(team) != systemd.HomeserverUp {
		why = team + "'s homeserver is not up"
	}
	if why != "" {
		return action{actNew, unavailable("Start a ccy session in "+team, why), "start a session: unavailable"}
	}
	return action{actNew, "Start a ccy session in " + team + ", in this folder", "start a session in " + team}
}

// unavailable is label when the action cannot be done, saying why, so the line stays where it
// is and choosing it shows the refusal; label itself when why is "".
func unavailable(label, why string) string {
	if why == "" {
		return label
	}
	return label + ": unavailable, " + why
}

// askAgainActions undo a never answer to the description or limit offer of team.
func (r *run) askAgainActions(team string) []action {
	var acts []action
	if r.snap.Description[team] == "" && saidNever(r.p.descriptionMarker(team)) {
		acts = append(acts, action{actAskDescription, askDescriptionLabel(team), "be asked to describe " + team + " again"})
	}
	if saidNever(r.p.pathLimitMarker(team)) {
		acts = append(acts, action{actAskLimit, askLimitLabel(team), "be asked about " + team + "'s limit again"})
	}
	return acts
}

// humanActions are a person's: signing in when they never have, else Element first, and a new
// password named for the sessions it signs out.
func (r *run) humanActions(row board.Row, open, start, help action) []action {
	count, known := r.snap.SessionsOf(row.Team, row.Member)
	if known && count == 0 {
		signIn := action{actPassword, "Sign in: set a password (shown once)", "set a password"}
		return []action{signIn, open, start, help}
	}
	password := action{actPassword, "New password — " + login.SignOutPhrase(r.snap, row.Team, row.Member), "new password"}
	return []action{open, password, start, help}
}

// memberActions are an agent member's, whatever its kind (ccy, cc, LXC, docker, vm): a
// ccy seat's own first (attaching its session, restore), then its role, Element, a session of
// the team, help, and taking it away. Every kind gets the same role action in the same words
// (Plan 00203 Task 3.8), and one path changes it (seats.ToggleCoordinator). A member with no
// handle yet (a deferred LXC member, a seat ccy has not joined) has no role to change and
// nothing to park: only a ccy seat's own actions and its Remove seat, which go by its folder.
func (r *run) memberActions(row board.Row, open, start, help action) []action {
	handleless := row.Handle == "" || row.Handle == "-"
	seat := row.Kind.IsSession() && row.Dir != "-"
	acts := r.seatOwnActions(row)
	if row.Kind == board.KindLxc && !handleless && r.lxcStarts[lxcStartKey(row)] {
		// The one start of its session, which never starts with its container (Plan 00257),
		// offered only where it can work (lxcsession.Starter.Offers).
		acts = append(acts, action{actStartLxc, "Start its session in its LXC container", "start its session"})
	}
	if !handleless {
		acts = append(acts, r.roleAction(row))
	}
	acts = append(acts, open, start, help)
	switch {
	case seat:
		return append(acts, action{actRemove, "Remove seat " + row.Label() + " from " + row.Team, "remove seat " + row.Label()})
	case handleless:
		return acts
	}
	return append(acts, action{actRemove, "Park " + row.Handle, "park it"})
}

// seatOwnActions are what only a ccy seat has, first in its menu: attaching its session, and
// whether it is started again after a reboot.
func (r *run) seatOwnActions(row board.Row) []action {
	if !row.Kind.IsSession() {
		return nil
	}
	acts := []action{{actAttach, unavailable("Attach this terminal to the seat's session", r.attachRefusal(row)), "attach its session"}}
	current, recorded := r.snap.SeatRestore[row.Dir+"|"+row.Member+"@"+row.Team]
	switch {
	case !recorded:
	case current:
		acts = append(acts, action{actRestore, "Stop starting its session again after a reboot", "turn restore off"})
	default:
		acts = append(acts, action{actRestore, "Start its session again after a reboot", "turn restore on"})
	}
	return acts
}

// attachRefusal is why the seat's session cannot be attached from here, "" when it can: the
// cases seats.AttachSeat and seats.AttachSession refuse, read from the same pass.
func (r *run) attachRefusal(row board.Row) string {
	if row.Dir == "-" {
		return "its checkout is not known here"
	}
	if _, live := r.snap.Live[row.Session]; !live {
		return "it has no running session"
	}
	return r.sessionRefusal(row.Session)
}

// sessionRefusal is why session cannot be attached, "" when it can (seats.AttachSession).
func (r *run) sessionRefusal(session string) string {
	clients, live := r.snap.Live[session]
	switch {
	case !live:
		return "it is not running in ccy's tmux"
	case clients != 0:
		return "it is open in another terminal (ccy-sessions takes it over)"
	}
	return ""
}

// roleAction is making the member the team's coordinator, or, when it is, a worker: the role is
// read from the pass the list was drawn from. The two paths are worded apart (package
// coordinator): a team with no coordinator is offered one plainly; a team that has another is a
// takeover, which, like making the coordinator a worker, demotes someone and so is destructive.
func (r *run) roleAction(row board.Row) action {
	if r.snap.RoleOf(row.Team, row.Handle) == agentbus.RoleCoordinator {
		return action{actDemote, coordinator.WorkerChoice(row.Handle, row.Team), "make it a worker"}
	}
	holder := coordinator.Holding(r.snap.Members[row.Team], row.Handle, seats.SnapshotRunning(r.snap))
	if holder.Handle != "" {
		return action{actDemote, coordinator.TakeoverChoice(holder), "replace the coordinator"}
	}
	return action{actCoordinator, coordinator.MakeChoice(row.Handle, row.Team), "make it the coordinator"}
}

// menuFor is Enter on a row: everything that can be done to it, in words. Leaving the menu does
// nothing.
func (r *run) menuFor(row board.Row) ui.Menu {
	acts := r.actionsFor(row)
	items := make([]ui.Action, len(acts))
	for i, a := range acts {
		items[i] = a.ui()
	}
	subject := row.Label() + " in " + row.Team
	if row.Kind == board.KindTeam {
		subject = "team " + row.Team
	}
	return ui.Menu{
		Title:   subject,
		Header:  ui.Header("Enter choose   Esc or q back to the list", "What to do with "+subject+":", aboutLine(row)),
		Actions: items,
		Heading: rowHeading(row),
	}
}

// rowHeading is the heading of a row's menu: Teams › team, and the member for a member's row,
// with what the row is as its context.
func rowHeading(row board.Row) ui.Heading {
	if row.Kind == board.KindTeam {
		return flow.Here(row.Team).About("team " + row.Team + " · " + row.State)
	}
	return flow.Here(row.Team, row.Crumb()).About(string(row.Kind) + " " + row.Member + " in team " + row.Team + " · " + row.State)
}

// aboutLine is a team row's description, whole, for the header of its menu; "" for any other row.
func aboutLine(row board.Row) string {
	if row.Kind != board.KindTeam {
		return ""
	}
	return row.Member
}

// footerFor is the line of the header that says what Enter on row offers, in words.
func (r *run) footerFor(row board.Row) string {
	acts := r.actionsFor(row)
	parts := make([]string, len(acts))
	for i, a := range acts {
		parts[i] = a.short
	}
	return "This row, Enter to: " + strings.Join(parts, ", ")
}
