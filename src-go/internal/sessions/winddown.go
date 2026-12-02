package sessions

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/registry"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/sessclose"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/discover"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// cmdWindDown names the subcommand that compacts every live session before a planned reboot.
const cmdWindDown = "wind-down"

// defaultWindDownWait is the wind-down's deadline when --wait is not given: as long as a close
// gives one compaction (sessclose.DefaultWaits.Compact).
const defaultWindDownWait = 600 * time.Second

// maxWindDownWait is the longest --wait taken, a day.
const maxWindDownWait = 86400

// windDownArgs are what `wind-down [--wait SECONDS] [--team TEAM]` was given.
type windDownArgs struct {
	wait time.Duration
	team string
}

// parseWindDown reads the wind-down's arguments; a mistake is returned as its sentence.
func parseWindDown(args []string) (windDownArgs, string) {
	got := windDownArgs{wait: defaultWindDownWait}
	for i := 0; i < len(args); i++ {
		value := ""
		if i+1 < len(args) {
			value = args[i+1]
		}
		switch args[i] {
		case "--wait":
			secs, err := strconv.Atoi(value)
			if !wholeSeconds.MatchString(value) || err != nil || secs < 1 {
				return got, fmt.Sprintf("--wait needs a whole number of seconds, at least 1; got '%s'.", value)
			}
			if secs > maxWindDownWait {
				return got, fmt.Sprintf("--wait takes at most %d seconds; got '%s'.", maxWindDownWait, value)
			}
			got.wait = time.Duration(secs) * time.Second
		case "--team":
			if _, err := paths.ParseTeamID(value); err != nil {
				return got, fmt.Sprintf("--team needs a team name; got '%s'.", value)
			}
			if got.team != "" {
				return got, "--team is given once."
			}
			got.team = value
		default:
			return got, fmt.Sprintf("unknown wind-down option '%s'.", args[i])
		}
		i++
	}
	return got, ""
}

// joinsTeam is whether a record's launch joins a seat of the team: its --teams value names
// "seat@team".
func joinsTeam(rec registry.Record, team string) bool {
	for ref := range strings.SplitSeq(discover.RecordTeams(rec), ",") {
		if seat, t, ok := strings.Cut(ref, "@"); ok && seat != "" && t == team {
			return true
		}
	}
	return false
}

// windDownSessions compacts every live recorded session before a planned reboot (fedora-desktop#290):
// each lets a running turn finish, is sent /compact and has its end waited for, all against one
// deadline, and is left running with its record kept, so the restore brings it back on a small
// context. One line each on stdout: "<name> COMPACTED", "<name> COMPACTED-AFTER-TURN",
// "<name> NOT-FINISHED <why>", "<name> SKIPPED <why>" or "<name> FAILED <why>"; exit 0 unless a
// session is NOT-FINISHED or FAILED.
func (a *App) windDownSessions(ctx context.Context, args []string) term.ExitCode {
	given, problem := parseWindDown(args)
	if problem != "" {
		return a.usageError(problem)
	}
	live, err := a.Tmux.List(ctx)
	if err != nil {
		return a.failed(err)
	}
	if len(live) == 0 {
		a.sayf("No live session to wind down.\n")
		return term.ExitOK
	}
	store, err := registry.Locate(a.Getenv)
	if err != nil {
		return a.failed(err)
	}
	lines := make(map[string]string, len(live))
	var names, listed []string
	own := ""
	if given.team != "" {
		var ownErr error
		if own, ownErr = a.ownSession(ctx); ownErr != nil {
			a.sayf("Warning: could not tell which session runs this command (%s); every session of the team is wound down.\n", ownErr)
		}
	}
	for _, s := range live {
		rec, getErr := store.Get(s.Name)
		switch {
		case given.team != "" && s.Name == own:
			a.sayf("Leaving out %s: it runs this command, so its turn cannot end before the command does.\n", own)
			continue
		case given.team != "" && getErr == nil && !joinsTeam(rec, given.team):
			continue
		case given.team != "" && errors.Is(getErr, registry.ErrNoRecord):
			continue
		case errors.Is(getErr, registry.ErrNoRecord):
			lines[s.Name] = "SKIPPED no session record, so no restore brings it back"
		case getErr != nil:
			lines[s.Name] = "FAILED its session record could not be read: " + getErr.Error()
		default:
			names = append(names, s.Name)
		}
		listed = append(listed, s.Name)
	}
	if given.team != "" && len(listed) == 0 {
		a.sayf("No live session of team %s to wind down.\n", given.team)
		return term.ExitOK
	}
	if len(names) > 0 {
		of := ""
		if given.team != "" {
			of = " of team " + given.team
		}
		a.sayf("Winding down %d session(s)%s: each finishes its turn, then compacts, within %s.\n", len(names), of, sessclose.Seconds(given.wait))
		for _, r := range a.WindDown.CompactAll(ctx, names, a.Now().Add(given.wait)) {
			lines[r.Name] = windDownLine(r)
		}
	}
	return a.reportWindDown(listed, lines)
}

// ownSession is the name of the ccy session this command runs in, from its tmux pane; "" when it
// runs in no pane. An error is tmux not naming the pane: the caller says so and leaves no
// session out.
func (a *App) ownSession(ctx context.Context) (string, error) {
	pane := a.Getenv("TMUX_PANE")
	if pane == "" {
		return "", nil
	}
	res, err := a.Tmux.Run(ctx, "display-message", "-p", "-t", pane, "#{session_name}")
	if err != nil {
		return "", err
	}
	if res.ExitCode != 0 {
		return "", fmt.Errorf("tmux exit %d: %s", res.ExitCode, strings.TrimSpace(string(res.Stderr)))
	}
	return strings.TrimSpace(string(res.Stdout)), nil
}

// reportWindDown prints one line per listed session, in the server's order, and is the exit.
func (a *App) reportWindDown(listed []string, lines map[string]string) term.ExitCode {
	short := 0
	for _, name := range listed {
		line := lines[name]
		a.out(name + " " + line + "\n")
		if windDownShort(line) {
			short++
		}
	}
	if short > 0 {
		a.sayf("%d session(s) were not compacted; the reasons are above.\n", short)
		return term.ExitFailure
	}
	return term.ExitOK
}

// windDownShort is whether a line is a session the wind-down fell short on.
func windDownShort(line string) bool {
	return strings.HasPrefix(line, "NOT-FINISHED") || strings.HasPrefix(line, "FAILED")
}

// windDownLine is a session's result as its report line, without the name.
func windDownLine(r sessclose.Result) string {
	word := "FAILED"
	switch r.Outcome {
	case sessclose.Compacted:
		word = "COMPACTED"
		if r.Busy {
			word = "COMPACTED-AFTER-TURN"
		}
	case sessclose.Unfinished:
		word = "NOT-FINISHED"
	case sessclose.Skipped:
		word = "SKIPPED"
	case sessclose.Failed:
	case sessclose.Pending, sessclose.Exited, sessclose.Stopped:
		return word + " the wind-down ended it as a close would, which it never should"
	}
	if r.Note == "" {
		return word
	}
	return word + " " + r.Note
}
