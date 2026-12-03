package teams

import (
	"context"
	"slices"
	"strings"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/checkoutpin"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/hot"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/seatadd"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/seatmodel"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/seatsweep"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/sessionname"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// topVerbs is every subcommand run accepts besides the picker, --list, --graph and --help: the
// gate an unknown one is refused at, and the first word of every verb HelpVerbs lists.
var topVerbs = []string{
	"create", "lxc-add", subApprove, "apply", "remove", subSettings, subRename, "backup", "restore",
	"shutdown", subRestart, subWindDown, "for-checkout", "record-seats", subChooseSeat, subDescribeSeats,
	subChooseTeams, subLaunchSummary, subInternal, subSession, subSystem, subSeats,
}

// route is one verb of a group and what runs it.
type route struct {
	name string
	run  func(ctx context.Context, rest []string) term.ExitCode
}

// routeNamed is the route named name, if any.
func routeNamed(routes []route, name string) (route, bool) {
	i := slices.IndexFunc(routes, func(r route) bool { return r.name == name })
	if i < 0 {
		return route{}, false
	}
	return routes[i], true
}

// seatRoutes is the `seats` verbs this package runs; any other goes to the sweep command.
func (a *App) seatRoutes() []route {
	return []route{
		{verbSeatConversation, func(_ context.Context, rest []string) term.ExitCode { return a.SeatConversation.Run(rest) }},
		{seatadd.Verb, func(ctx context.Context, rest []string) term.ExitCode { return a.SeatAdd.Run(ctx, rest) }},
		{seatadd.RenewVerb, func(ctx context.Context, rest []string) term.ExitCode { return a.SeatRenew.Run(ctx, rest) }},
		{seatmodel.Verb, func(_ context.Context, rest []string) term.ExitCode { return a.SeatModel.Run(rest) }},
		{verbSeatRecent, func(ctx context.Context, rest []string) term.ExitCode { return a.SeatRecent.Run(ctx, rest) }},
	}
}

// internalRoutes is the `internal` verbs, the launcher's.
func (a *App) internalRoutes() []route {
	launch := func(verb string) route {
		return route{verb, func(ctx context.Context, rest []string) term.ExitCode {
			return a.Launch.Run(ctx, append([]string{verb}, rest...))
		}}
	}
	return []route{
		{"membership-init", func(ctx context.Context, rest []string) term.ExitCode { return a.Membership.Run(ctx, rest) }},
		{"restart-args", func(ctx context.Context, rest []string) term.ExitCode {
			return a.Find.RestartArgs(ctx, rest, a.Stdin, a.Payload)
		}},
		{"claim-container-name", func(ctx context.Context, rest []string) term.ExitCode { return a.ContainerName.Run(ctx, rest) }},
		{"go-cache", func(ctx context.Context, rest []string) term.ExitCode { return a.GoCache.Run(ctx, rest) }},
		{"project-mounts", func(_ context.Context, rest []string) term.ExitCode { return a.Pin.ProjectMounts(rest) }},
		{verbCheckoutPin, a.checkoutPin},
		{"session-name", func(ctx context.Context, rest []string) term.ExitCode {
			return sessionname.Command{
				Server: a.Host.Tmux, Records: a.readRegistry, Roles: a.System.SeatRoles, Stdout: a.Payload, Stderr: a.Stderr,
			}.Run(ctx, rest)
		}},
		{verbSeatResume, func(_ context.Context, rest []string) term.ExitCode { return a.SeatResume.Run(rest) }},
		launch(verbLaunchArgs), launch(verbSeatCheck), launch("seat-take"), launch("bus-disconnected"), launch("cc-run"),
	}
}

// verbCheckoutPin is `internal checkout-pin`, the launcher's checks of approved checkout files.
const verbCheckoutPin = "checkout-pin"

// checkoutPinRoutes is the `internal checkout-pin` verbs.
func (a *App) checkoutPinRoutes() []route {
	return []route{
		{string(checkoutpin.KindCompose), func(ctx context.Context, rest []string) term.ExitCode { return a.Pin.Compose(ctx, rest) }},
		{string(checkoutpin.KindDockerfile), func(ctx context.Context, rest []string) term.ExitCode { return a.Pin.Dockerfile(ctx, rest) }},
		{"compose-files", func(_ context.Context, rest []string) term.ExitCode { return a.Pin.ComposeFiles(rest) }},
	}
}

// checkoutPin runs one `internal checkout-pin` verb, or is internal's usage error.
func (a *App) checkoutPin(ctx context.Context, rest []string) term.ExitCode {
	if len(rest) > 0 {
		if r, ok := routeNamed(a.checkoutPinRoutes(), rest[0]); ok {
			return r.run(ctx, rest[1:])
		}
	}
	return a.internalUsage()
}

// HelpVerbs is every verb path ccy-teams routes, nested verbs included, each answering --help
// with its usage: the list the help detector (internal/helpcheck) runs. It is read from the
// tables the dispatch itself routes by, so a verb added there is listed here.
func HelpVerbs() [][]string {
	a := &App{}
	var out [][]string
	add := func(prefix []string, words ...string) {
		out = append(out, append(slices.Clone(prefix), words...))
	}
	for _, v := range topVerbs {
		add(nil, v)
	}
	for _, r := range a.seatRoutes() {
		add([]string{subSeats}, r.name)
	}
	for _, v := range seatsweep.Verbs() {
		add([]string{subSeats}, v...)
	}
	for _, r := range a.internalRoutes() {
		add([]string{subInternal}, r.name)
	}
	for _, r := range a.checkoutPinRoutes() {
		add([]string{subInternal, verbCheckoutPin}, r.name)
	}
	for _, v := range hot.Verbs() {
		add([]string{subSession}, v)
	}
	return out
}

// help answers a verb's --help, before its parser or any precondition runs (asking for help is
// never refused and never acts): the verb's own help where it has one, else its entries of the
// usage list, on the payload stream, exit 0.
func (a *App) help(ctx context.Context, args []string) term.ExitCode {
	path := helpPath(args)
	if own, ok := a.ownHelp()[strings.Join(path, " ")]; ok {
		return own(ctx, []string{"--help"})
	}
	a.Print(a.Payload, "Usage:\n"+usageOf(path)+"Every command: ccy-teams --help.\n")
	return term.ExitOK
}

// ownHelp is the verbs whose command prints a fuller help of its own, by verb path, each given
// only "--help" so it prints that and returns.
func (a *App) ownHelp() map[string]func(context.Context, []string) term.ExitCode {
	return map[string]func(context.Context, []string) term.ExitCode{
		"shutdown":  a.Shutdown.Run,
		subRestart:  a.Restart.Run,
		subWindDown: a.WindDown.Run,
		subSession:  a.Session.Run,
	}
}

// helpPath is the longest verb path args start with, or nil.
func helpPath(args []string) []string {
	var best []string
	for _, v := range HelpVerbs() {
		if len(v) > len(best) && len(v) <= len(args) && slices.Equal(v, args[:len(v)]) {
			best = v
		}
	}
	return best
}

// usageOf is the usage text's lines for path: each entry of the usage list (its command lines
// and their description) with a command line that starts with path's words.
func usageOf(path []string) string {
	var b strings.Builder
	for _, entry := range usageEntries() {
		if slices.ContainsFunc(entry.commands, func(words []string) bool {
			return len(words) >= len(path) && slices.Equal(words[:len(path)], path)
		}) {
			b.WriteString(entry.text)
		}
	}
	return b.String()
}

// usageEntry is one entry of the usage list: its command lines' words after "ccy-teams", and
// its text, command lines and description.
type usageEntry struct {
	commands [][]string
	text     string
}

// The usage list: the lines after its heading up to the first blank line, each command line
// starting with usageCommand.
const (
	usageHeading = "\nUsage:\n"
	usageCommand = "  ccy-teams"
)

// usageList is the usage text's list of commands.
func usageList() string {
	start := strings.Index(usage, usageHeading)
	if start < 0 {
		return ""
	}
	list := usage[start+len(usageHeading):]
	if end := strings.Index(list, "\n\n"); end >= 0 {
		list = list[:end]
	}
	return list
}

// usageEntries splits the usage list into its entries. An entry is a run of command lines with
// the same first word (the session verbs, seat-check and seat-take), then the lines indented
// under them.
func usageEntries() []usageEntry {
	var entries []usageEntry
	described := true
	for line := range strings.SplitSeq(usageList(), "\n") {
		words, command := commandWords(line)
		last := len(entries) - 1
		joins := command && last >= 0 && !described && len(words) > 0 &&
			len(entries[last].commands[0]) > 0 && entries[last].commands[0][0] == words[0]
		switch {
		case command && !joins:
			entries = append(entries, usageEntry{commands: [][]string{words}})
			last++
			described = false
		case command:
			entries[last].commands = append(entries[last].commands, words)
		case last >= 0:
			described = true
		default:
			continue
		}
		entries[last].text += line + "\n"
	}
	return entries
}

// commandWords is a usage list line's words after "ccy-teams", and whether it is a command line.
func commandWords(line string) ([]string, bool) {
	rest, ok := strings.CutPrefix(line, usageCommand)
	if !ok || (rest != "" && rest[0] != ' ') {
		return nil, false
	}
	return strings.Fields(rest), true
}
