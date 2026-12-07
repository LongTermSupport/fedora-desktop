// Package chooser is `ccy-teams choose-teams --type=podman|host [LIST]`: every question between
// "the owner typed --teams" and "the seats are known", so the launcher keeps none of it. Given a
// LIST it only resolves each team named alone to a seat; with no list it shows every team on
// this machine with what it is for and how it stands to this checkout, offers creating one, and
// when the team chosen does not cover the checkout offers to add the repository to its scope
// (declare.py add-repo, then one play run) before the seat is chosen. The payload on stdout is
// the canonical SEAT@TEAM[,...] list and nothing else; every other line goes to stderr, and
// leaving any screen prints nothing and succeeds, as the launcher expects. A ccy (podman) launch
// also sees this checkout's teamchat teams, whose seats are its pool seats (teamchat.go).
package chooser

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/boottime"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/declare"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/systemd"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/deactivated"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/flow"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/host"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/teamsystemd"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/ui"
)

// maxRounds is how often the list is shown again after a team could not be taken.
const maxRounds = 3

// Flags and member types.
const (
	flagType = "--type"
	// flagBus is `cc --bus`'s: a host session on no team, so only the consent is asked.
	flagBus = "--bus"
	// flagAttended=false is the launcher saying nobody is at the terminal to be asked.
	flagAttended = "--attended"
	typePodman   = "podman"
	typeHost     = "host"
)

// SeatFunc chooses the seat for a team and offers its role: the SEAT@TEAM ref, or "" with ExitOK
// when the person left a question.
// h is the heading of its questions: which team of the launch this is.
type SeatFunc func(ctx context.Context, h ui.Heading, team, memberType string) (string, term.ExitCode)

// CreateFunc runs the teamchat (v2) create wizard, which writes the declaration and names the
// next step; nothing it declares runs until the play has applied it. name, when not empty, is
// the team the person named, offered as the new team's id.
type CreateFunc func(ctx context.Context, name string) term.ExitCode

// ApplyFunc applies the declared teams (the play), saying why it failed when it does.
type ApplyFunc func(ctx context.Context, teams []string) error

// LockFunc runs fn in one hold of the play lock, waited for first (ops.Locked); a lock not
// taken is an error wrapping playlock.ErrNotTaken, already said.
type LockFunc func(ctx context.Context, purpose string, fn func(context.Context) error) error

// Chooser is the choose-teams flow. Every dependency is a field so a test stands in for each.
type Chooser struct {
	Host    *host.Host
	Declare *declare.Client
	Systemd *teamsystemd.Systemd
	Gum     *ui.Gum
	Picker  *ui.Picker
	// Payload receives the one value the launcher captures.
	Payload io.Writer

	Seat SeatFunc
	// Probe reads a remembered seat for the launch summary.
	Probe  ProbeFunc
	Create CreateFunc
	// V1Deactivated refuses `cc --bus`, which carried the agent-bus (v1) kit on no team, and adding
	// the checkout to an agent-bus team's scope (Plan 00282, the v1 deactivation; teams.Wire sets
	// it). The v1 flows stay, tested with it unset, until v1's code is deleted.
	V1Deactivated bool
	Apply         ApplyFunc
	Locked        LockFunc
	// Teamchat is this checkout's teamchat side (teamchat.go); nil is agent-bus only.
	Teamchat *Teamchat
	// Now stamps the owner's acceptance.
	Now func() time.Time
	// BootMS is when this boot began, Unix milliseconds (boottime.ReadMS): a seat's hold from
	// before it is not starting up (seatchoice S11).
	BootMS func() (int64, error)
	// UID is the user the acceptance record must belong to.
	UID func() int

	// nobody is this run's --attended=false.
	nobody bool
}

// New is the chooser over a host and the flows it hands the work to.
func New(h *host.Host, seat SeatFunc, create CreateFunc, apply ApplyFunc, locked LockFunc) *Chooser {
	return &Chooser{
		Host: h, Declare: h.Declare, Systemd: h.Systemd, Gum: h.Gum, Picker: h.Picker, Payload: h.Payload,
		Seat: seat, Create: create, Apply: apply, Locked: locked, Now: time.Now, UID: os.Getuid,
		BootMS: func() (int64, error) { return boottime.ReadMS(boottime.Kernel) },
	}
}

// Run is choose-teams with the arguments after its name.
func (c *Chooser) Run(ctx context.Context, args []string) term.ExitCode {
	args, ok := c.attendedArg(args)
	if !ok {
		return term.ExitUsage
	}
	if slices.Contains(args, flagSeated) {
		return c.seated(ctx, slices.DeleteFunc(slices.Clone(args), func(a string) bool { return a == flagSeated }))
	}
	bus := slices.Contains(args, flagBus)
	memberType, list, ok := c.parse(slices.DeleteFunc(slices.Clone(args), func(a string) bool { return a == flagBus }))
	if !ok {
		return term.ExitUsage
	}
	if code, refused := c.refuseContainerCheckout(ctx); refused {
		return code
	}
	if bus {
		return c.busOnly(ctx, memberType, list)
	}
	if !c.attended() && !allSeats(list) {
		if list == "" {
			c.say(noTerminal)
			return term.ExitUsage
		}
		return c.unattended(ctx, memberType, list)
	}
	if list != "" {
		return c.resolve(ctx, memberType, list)
	}
	return c.bare(ctx, memberType)
}

// busOnly is `choose-teams --type=host --bus` (Plan 00203 H32): `cc --bus` starts a session on
// no team, which the owner puts in a team later from ccy-teams, so only the owner's Element
// consent is asked; the payload is empty.
func (c *Chooser) busOnly(ctx context.Context, memberType, list string) term.ExitCode {
	if memberType != typeHost || list != "" {
		c.usage("'" + flagBus + "' is a host session on no team: --type=host, and no list.")
		return term.ExitUsage
	}
	if c.V1Deactivated {
		c.say("ccy-teams: " + deactivated.Refusal("cc --bus would start a session carrying the agent-bus kit").Error() +
			". cc with no --teams and no --bus starts a session on no team.")
		return exitConfig
	}
	if code := c.consent(ctx, memberType, nil); code != term.ExitOK {
		return code
	}
	return c.hostReady(ctx)
}

// attended is whether a person is at a terminal to be asked: never when the launcher said
// nobody is (--attended=false: a restore or a restart, whose terminal nobody watches).
func (c *Chooser) attended() bool {
	return !c.nobody && c.Host.IsTerminal(c.Host.Stdin) && c.Host.IsTerminal(c.Host.Stderr)
}

// attendedArg takes the launcher's --attended=true|false out of args and records it.
func (c *Chooser) attendedArg(args []string) ([]string, bool) {
	c.nobody = false
	var rest []string
	for _, a := range args {
		value, is := strings.CutPrefix(a, flagAttended+"=")
		switch {
		case !is:
			rest = append(rest, a)
		case value == "false":
			c.nobody = true
		case value != "true":
			c.usage("'" + flagAttended + "' is true or false, not '" + value + "'.")
			return nil, false
		}
	}
	return rest, true
}

// allSeats is whether list names a seat in every item, so nothing needs choosing; only the
// consent can still need a person.
func allSeats(list string) bool {
	return list != "" && !slices.ContainsFunc(strings.Split(list, ","), func(item string) bool {
		return !strings.Contains(item, "@")
	})
}

// parse reads --type=T (or --type T) and the one optional list.
func (c *Chooser) parse(args []string) (string, string, bool) {
	var memberType string
	var rest []string
	for i := 0; i < len(args); i++ {
		switch value, isValue := strings.CutPrefix(args[i], flagType+"="); {
		case isValue:
			memberType = value
		case args[i] == flagType && i+1 < len(args):
			i++
			memberType = args[i]
		case strings.HasPrefix(args[i], "-"):
			c.usage("unknown option '" + args[i] + "'.")
			return "", "", false
		default:
			rest = append(rest, args[i])
		}
	}
	if memberType != typePodman && memberType != typeHost {
		c.usage("'choose-teams' needs " + flagType + "=podman or " + flagType + "=host.")
		return "", "", false
	}
	if len(rest) > 1 {
		c.usage("'choose-teams' takes at most one list.")
		return "", "", false
	}
	list := ""
	if len(rest) == 1 {
		list = rest[0]
	}
	return memberType, list, true
}

func (c *Chooser) usage(msg string) {
	c.say("ccy-teams: " + msg + " See ccy-teams --help.")
}

func (c *Chooser) say(msg string) { c.Host.Print(c.Host.Stderr, msg+"\n") }

// hasTool is whether tool is on PATH; a lookup that failed for another reason than the tool
// being absent is an error, never a "not installed".
func (c *Chooser) hasTool(tool string) (bool, error) {
	_, err := c.Host.LookPath(tool)
	if err == nil {
		return true, nil
	}
	if errors.Is(err, exec.ErrNotFound) {
		return false, nil
	}
	return false, fmt.Errorf("could not look for %s: %w", tool, err)
}

// printList writes the payload; finish (consent.go) is the way to it.
func (c *Chooser) printList(refs []string) term.ExitCode {
	c.Host.Print(c.Payload, strings.Join(refs, ",")+"\n")
	return term.ExitOK
}

// resolve is a given list: each seat kept, each team named alone replaced by the seat the
// person chooses for it, in order. A team this machine does not have is asked about first
// (unknown.go): made, swapped for one it has, or left out.
func (c *Chooser) resolve(ctx context.Context, memberType, list string) term.ExitCode {
	var refs []string
	items := strings.Split(list, ",")
	for i := range items {
		items[i] = strings.TrimSpace(items[i])
		if items[i] == "" {
			c.usage("the list '" + list + "' has an empty item.")
			return term.ExitUsage
		}
	}
	for i, item := range items {
		if strings.Contains(item, "@") {
			refs = append(refs, item)
			continue
		}
		ref, then, code := c.alone(ctx, memberType, i, items, refs)
		switch {
		case code != term.ExitOK:
			return code
		case then == leaveOut:
			continue
		case then == leaveRun:
			return term.ExitOK
		}
		refs = append(refs, ref)
	}
	if len(refs) == 0 {
		c.say(nothingChosen)
		return term.ExitOK
	}
	return c.finish(ctx, memberType, refs)
}

// alone is the SEAT@TEAM of items[i], a team named alone (refs are the items settled before
// it): a teamchat team's seat from this checkout's pool, or else, once known has asked about
// the team, the seat the person chooses. A question left is leaveRun.
func (c *Chooser) alone(ctx context.Context, memberType string, i int, items, refs []string) (string, then, term.ExitCode) {
	item := items[i]
	v2, code := c.teamchatTeam(ctx, memberType, item)
	if code != term.ExitOK {
		return "", leaveRun, code
	}
	if !v2 && c.V1Deactivated {
		c.say("ccy-teams: " + deactivated.Refusal("team "+item+" is not a teamchat (v2) team here, so its seats are not offered").Error() + ".")
		return "", leaveRun, exitConfig
	}
	var ref string
	if v2 {
		ref, code = c.teamchatSeat(ctx, flow.LaunchTeam(i+1, len(items), item), item, memberType)
	} else {
		team, next, knownCode := c.known(ctx, flow.LaunchTeam(i+1, len(items), item), item, slices.Concat(refs, items[i:]))
		if knownCode != term.ExitOK || next != take {
			return "", next, knownCode
		}
		ref, code = c.Seat(ctx, flow.LaunchTeam(i+1, len(items), team), team, memberType)
	}
	if code != term.ExitOK || ref == "" {
		return "", leaveRun, code
	}
	return ref, take, term.ExitOK
}

// entry is a present team as the list shows it.
type entry struct {
	declare.Choice

	// teamchat is the launch's kind of seat for a teamchat team ("" for agent-bus), and
	// teamchatSeats its count of this checkout's pool seats of that kind, which may be 0.
	teamchat      string
	teamchatSeats int
	// remote is "" for a teamchat team served on this machine, else the words marking its row
	// (Teamchat.Remote).
	remote string
	down   bool
}

// bare is no list: show the teams and settle the one chosen.
func (c *Chooser) bare(ctx context.Context, memberType string) term.ExitCode {
	haveFzf, err := c.hasTool("fzf")
	if err != nil {
		c.say("ccy-teams: " + err.Error())
		return term.ExitFailure
	}
	if !haveFzf {
		c.say("ccy-teams: choosing a team needs fzf, and it is not installed; playbooks/imports/play-claude-yolo.yml installs it.")
		return term.ExitFailure
	}
	repo, err := c.checkoutRepo(ctx)
	if err != nil {
		return c.failed(err)
	}
	entries, err := c.entries(ctx, repo)
	if err == nil {
		entries, err = c.withTeamchat(ctx, memberType, entries)
	}
	if err != nil {
		return c.failed(err)
	}
	if c.V1Deactivated {
		// lts-agentic-ccy#113: an agent-bus team is never a row, nor taken as the only team.
		entries = slices.DeleteFunc(entries, func(e entry) bool { return e.teamchat == "" })
		if len(entries) == 0 {
			c.say("ccy-teams: " + deactivated.Refusal("no teamchat (v2) team is here to choose, and agent-bus teams are not offered").Error() +
				". cc or ccy with no --teams starts a session on no team.")
			return exitConfig
		}
	}
	if team, one := seatedTeam(entries); one {
		c.say("This checkout has seats in " + team + " alone: taking it.")
		return c.resolve(ctx, memberType, team)
	}
	if repo != "" && !slices.ContainsFunc(entries, func(e entry) bool { return e.Standing == declare.StandingCovers }) {
		c.say("No team on this machine works on " + repo + " (this checkout). Choose a team to add it to, or create one.")
	}
	var held []entry
	for round := range maxRounds {
		taken, code, again := c.take(ctx, repo, entries, round == 0, held)
		if again {
			held = taken
			continue
		}
		if len(taken) == 0 {
			return code
		}
		final, code, again := c.settle(ctx, repo, taken)
		if again {
			held = nil // every team was left out: that answer stands, nothing is held
			continue
		}
		if len(final) == 0 {
			return code
		}
		return c.seats(ctx, memberType, final)
	}
	c.say("ccy-teams: no team could be taken in " + strconv.Itoa(maxRounds) + " tries; nothing started.")
	return term.ExitFailure
}

// seatedTeam is the one team of entries this checkout's pool holds seats of, and whether there
// is exactly one (Plan 00265 R90): a bare --teams then needs no list.
func seatedTeam(entries []entry) (string, bool) {
	var seated []string
	for _, e := range entries {
		if e.teamchatSeats > 0 {
			seated = append(seated, e.Team)
		}
	}
	if len(seated) != 1 {
		return "", false
	}
	return seated[0], true
}

// failed says why something could not be read and exits with declare's own code when it gave one.
func (c *Chooser) failed(err error) term.ExitCode {
	c.Host.ReportErr(err)
	if de, ok := errors.AsType[*declare.Error](err); ok && de.Code != 0 {
		return term.FromChild(de.Code)
	}
	return term.ExitFailure
}

// refuseContainerCheckout refuses, saying why, when the session would start in a checkout that
// is an LXC container's (or whose owner could not be told): every choice here is for a host or
// podman session in this folder.
func (c *Chooser) refuseContainerCheckout(ctx context.Context) (term.ExitCode, bool) {
	here, err := c.Host.Checkouts.Find(ctx, "")
	if err != nil {
		return c.failed(err), true
	}
	if here.Top != "" && !here.Host() {
		c.say("ccy-teams: " + here.Refusal(term.AbbrevHome(here.Top, c.Host.Home)))
		return term.ExitFailure, true
	}
	return term.ExitOK, false
}

// checkoutRepo is the lower-case OWNER/REPO of this checkout's origin, or "" when this is not a
// GitHub checkout (which the list then says: nothing is widened).
func (c *Chooser) checkoutRepo(ctx context.Context) (string, error) {
	inTree, err := c.Host.Git.ProjectHere(ctx, "")
	if err != nil || !inTree {
		return "", err
	}
	url, err := c.Host.Git.RemoteURL(ctx, "")
	if err != nil || url == "" {
		return "", err
	}
	return c.Declare.GithubRemote(ctx, url)
}

// entries are the present teams, covering ones first, each in declared order, with whether its
// homeserver is up.
func (c *Chooser) entries(ctx context.Context, repo string) ([]entry, error) {
	choices, err := c.choices(ctx, repo)
	if err != nil {
		return nil, err
	}
	entries := make([]entry, 0, len(choices))
	for _, choice := range choices {
		state, err := c.Systemd.HomeserverState(ctx, choice.Team)
		if err != nil {
			return nil, fmt.Errorf("is %s's homeserver up: %w", choice.Team, err)
		}
		entries = append(entries, entry{Choice: choice, down: state != systemd.HomeserverUp})
	}
	slices.SortStableFunc(entries, func(a, b entry) int {
		return coverRank(a) - coverRank(b)
	})
	return entries, nil
}

// choices are the present teams with their standing to the repository; with no repository
// (not a GitHub checkout) they have none.
func (c *Chooser) choices(ctx context.Context, repo string) ([]declare.Choice, error) {
	if repo != "" {
		return c.Declare.Choices(ctx, repo)
	}
	teams, err := c.Declare.Declared(ctx)
	if err != nil {
		return nil, err
	}
	var choices []declare.Choice
	for _, t := range teams {
		if t.Present {
			choices = append(choices, declare.Choice{Team: t.Name, Description: t.Description, DescriptionState: t.DescriptionState})
		}
	}
	return choices, nil
}

func coverRank(e entry) int {
	if e.Standing == declare.StandingCovers {
		return 0
	}
	return 1
}
