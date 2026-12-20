// Package statusline is `pingbus status-line` (Plan 00213, SPEC-status-line.md): the session's
// Claude Code status line, with the agent-bus teams the session is on, this member's short name
// and role in each, each team in its own colour (Plan 00217, SPEC-team-colours.md). It is the Go port of helpers/pingbus/statusline.py, which stays the reference for
// every behaviour the spec states.
//
// Run never turns a failure into an exit status (S3). Its only non-zero status is a cancel
// (S12): 128 plus the signal, with nothing on stdout.
package statusline

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/user"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/pingbus/pyjson"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/fsx"
)

const (
	innerVar       = "PINGBUS_STATUS_LINE_INNER"
	sessionsDirVar = "PINGBUS_SESSIONS_DIR"
	inputMaxBytes  = 1 << 20
	maxRecord      = 4096
	innerTimeout   = 10 * time.Second
	label          = "👥"
	roleUnknown    = "role?"
	memberUnknown  = "member?"
	noRecord       = "no record of this session's teams (pingbus status)"
	notRun         = "(status line could not be run)"
	// noProjectNote is shown instead of running a command that spells the project variable when
	// no project can be found to give it (S9a).
	noProjectNote = "status line: the command uses $CLAUDE_PROJECT_DIR, but CLAUDE_PROJECT_DIR is unset or not an absolute path, " +
		"and the payload has no absolute workspace.project_dir or cwd, so it was not run"
	projectVar = "CLAUDE_PROJECT_DIR"
	red        = "\x1b[31m"
	reset      = "\x1b[0m"
)

// roleLetters is the role's letter on the status line (C15).
var roleLetters = map[string]string{roleCoordinator: "c", roleWorker: "w"}

// sessionIDPattern is what a session id must match to name a record (S18).
var sessionIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

// Input is one render: the environment the status line sees, its working directory, the
// session JSON Claude Code wrote on stdin, the clock, and the passwd home of a uid. A nil Now
// is time.Now and a nil UserHome is the passwd database.
type Input struct {
	Env      map[string]string
	Cwd      string
	Stdin    []byte
	Now      func() time.Time
	UserHome func(uid int) (string, error)
}

// passwdHome is the passwd database's home of uid.
func passwdHome(uid int) (string, error) {
	u, err := user.LookupId(strconv.Itoa(uid))
	if err != nil {
		return "", err
	}
	return u.HomeDir, nil
}

// cancelled is the error a render ends with when a signal cancelled it.
type cancelled syscall.Signal

func (c cancelled) Error() string { return "cancelled by " + syscall.Signal(c).String() }

// errInnerTimeout is the cause of the inner command's own deadline, so it is told apart from a
// cancel of the whole render.
var errInnerTimeout = errors.New("the inner status line timed out")

// Run renders the status line. It returns the stdout bytes (the line and one final newline)
// and the exit status. A status other than 0 means the render was cancelled: the bytes are nil,
// and the caller prints nothing. Diagnostics go to stderr; the inner command's own stderr is
// written there too.
func Run(ctx context.Context, in Input, stderr io.Writer) ([]byte, int) {
	if in.Now == nil {
		in.Now = time.Now
	}
	if in.UserHome == nil {
		in.UserHome = passwdHome
	}
	text, err := render(ctx, in, stderr)
	if c, ok := errors.AsType[cancelled](err); ok {
		return nil, 128 + int(c)
	}
	return []byte(text + "\n"), 0
}

// render is the status line text without its final newline. It fails only when cancelled.
func render(ctx context.Context, in Input, stderr io.Writer) (string, error) {
	payload := parsePayload(in.Stdin)
	inner := ""
	if in.Env[innerVar] == "" {
		var err error
		inner, err = innerText(ctx, in, payload, stderr)
		if err != nil {
			return "", err
		}
	}
	seg, err := segmentText(ctx, in, payload, stderr)
	if err != nil {
		return "", err
	}
	switch {
	case seg == "":
		return inner, nil
	case inner == "":
		return seg, nil
	}
	return inner + "\n" + seg, nil
}

// Cancel is the cause a caller cancels the render's context with when a signal arrives, so
// that Run ends with 128 plus that signal.
func Cancel(sig syscall.Signal) error { return cancelled(sig) }

// CancelStatus is the exit status of a render whose context was cancelled with Cancel: 128 plus
// the signal. It is 0 when the context carries no such cancel.
func CancelStatus(ctx context.Context) int {
	if c, ok := errors.AsType[cancelled](cancelOf(ctx)); ok {
		return 128 + int(c)
	}
	return 0
}

// cancelOf reports the cancel a context carries, if any.
func cancelOf(ctx context.Context) error {
	if ctx.Err() == nil {
		return nil
	}
	if c, ok := errors.AsType[cancelled](context.Cause(ctx)); ok {
		return c
	}
	return ctx.Err()
}

// parsePayload is the session JSON as an object. Anything else reads as an empty object (S18).
func parsePayload(raw []byte) pyjson.Object {
	if len(raw) > inputMaxBytes {
		return pyjson.Object{}
	}
	data, err := pyjson.DecodeUTF8(raw, pyjson.Options{})
	if err != nil {
		return pyjson.Object{}
	}
	if object, ok := data.(pyjson.Object); ok {
		return object
	}
	return pyjson.Object{}
}

// projectDir is the first absolute path among the payload's workspace.project_dir, the
// CLAUDE_PROJECT_DIR variable and the payload's cwd (S6).
func projectDir(payload pyjson.Object, env map[string]string) (string, bool) {
	var candidates []any
	if workspace, ok := payload["workspace"].(pyjson.Object); ok {
		candidates = append(candidates, workspace["project_dir"])
	}
	if value, ok := env["CLAUDE_PROJECT_DIR"]; ok {
		candidates = append(candidates, value)
	}
	candidates = append(candidates, payload["cwd"])
	for _, value := range candidates {
		if s, ok := value.(string); ok && strings.HasPrefix(s, "/") {
			return s, true
		}
	}
	return "", false
}

// innerText is the inner status line's text, with a red note when it could not be had cleanly.
func innerText(ctx context.Context, in Input, payload pyjson.Object, stderr io.Writer) (string, error) {
	project, hasProject := projectDir(payload, in.Env)
	line, err := innerCommand(project, hasProject, in.Env, in.Cwd)
	if err != nil {
		if se, ok := errors.AsType[*settingsError](err); ok {
			return red + "status line: " + se.Error() + reset, nil
		}
		return "", err
	}
	if line == "" {
		return "", nil
	}
	if !hasProject && strings.Contains(line, projectVar) {
		return red + noProjectNote + reset, nil
	}
	if hasProject {
		env := make(map[string]string, len(in.Env)+1)
		maps.Copy(env, in.Env)
		if !strings.HasPrefix(env[projectVar], "/") {
			env[projectVar] = project
		}
		in.Env = env
	}
	dir, err := innerDir(project, hasProject, in.Cwd, stderr)
	if err != nil {
		return "", err
	}
	text, end, err := runInner(ctx, line, in, dir, stderr)
	if err != nil {
		return "", err
	}
	text = strings.TrimRight(text, "\n")
	var note string
	switch end.verdict {
	case innerTimedOut:
		note = "(status line timed out after 10 s)"
	case innerNotStarted:
		note = notRun
	case innerEnded:
		if end.status == 0 {
			return text, nil
		}
		note = "(status line exit " + strconv.Itoa(end.status) + ")"
	}
	if text == "" {
		return red + note + reset, nil
	}
	return text + " " + red + note + reset, nil
}

// innerDir is where the inner command runs: the project when it is a directory, else the working
// directory. A project that cannot be looked at is the working directory too, as the Python's
// isdir answers, and stderr says why.
func innerDir(project string, hasProject bool, cwd string, stderr io.Writer) (string, error) {
	if !hasProject {
		return cwd, nil
	}
	inProject, err := isDir(project)
	if err != nil {
		if _, werr := io.WriteString(stderr, "status line: "+err.Error()+", so the inner command runs in the working directory\n"); werr != nil {
			return "", fmt.Errorf("write the status line's diagnostic: %w", werr)
		}
	}
	if inProject {
		return project, nil
	}
	return cwd, nil
}

// innerVerdict is how an inner command's run ended, judged before its status: the runner's
// verdict (Python's TIMED_OUT, never an int there either), or an end of the command's own.
type innerVerdict int

const (
	// innerEnded is an exit or a kill by a signal: the status is the child's (-n for signal n).
	innerEnded innerVerdict = iota
	// innerTimedOut is the command killed at its timeout, with no status of its own.
	innerTimedOut
	// innerNotStarted is a command that could not be started at all.
	innerNotStarted
)

// innerEnd is an inner command's verdict, and its status for an end of its own.
type innerEnd struct {
	verdict innerVerdict
	status  int
}

// runInner runs the inner command as `/bin/sh -c`, in its own session, with the payload on
// stdin and this process's environment plus the loop guard (S9 to S14). Its stdout is decoded
// as UTF-8 with replacement; its stderr goes to stderr as it is written. A command that could
// not be started, or was killed at its timeout, says so in the verdict; only a cancel is an error.
func runInner(ctx context.Context, line string, in Input, dir string, stderr io.Writer) (string, innerEnd, error) {
	if err := cancelOf(ctx); err != nil {
		return "", innerEnd{}, err
	}
	env := make(map[string]string, len(in.Env)+1)
	maps.Copy(env, in.Env)
	env[innerVar] = "1"
	inner, stop := context.WithTimeoutCause(ctx, innerTimeout, errInnerTimeout)
	defer stop()
	cmd := execx.Cmd{
		Name:       "/bin/sh",
		Args:       []string{"-c", line},
		Env:        envPairs(env),
		Unset:      unsetFor(env),
		Dir:        dir,
		Stdin:      bytes.NewReader(in.Stdin),
		Stderr:     stderr,
		NewSession: true,
	}
	res, err := (execx.OS{}).Run(inner, cmd)
	if cancelErr := cancelOf(ctx); cancelErr != nil {
		return "", innerEnd{}, cancelErr
	}
	if errors.Is(context.Cause(inner), errInnerTimeout) {
		return "", innerEnd{verdict: innerTimedOut}, nil
	}
	exitErr, isExit := errors.AsType[*execx.ExitError](err)
	switch {
	case err == nil:
		return decodeLossy(res.Stdout), innerEnd{}, nil
	case !isExit:
		return "", innerEnd{verdict: innerNotStarted}, nil
	case exitErr.Signal != 0:
		return decodeLossy(res.Stdout), innerEnd{status: -int(exitErr.Signal)}, nil
	}
	return decodeLossy(res.Stdout), innerEnd{status: exitErr.Code}, nil
}

// envPairs is env as NAME=value pairs, sorted by name so a run is the same every time.
func envPairs(env map[string]string) []string {
	pairs := make([]string, 0, len(env))
	for _, k := range slices.Sorted(maps.Keys(env)) {
		pairs = append(pairs, k+"="+env[k])
	}
	return pairs
}

// unsetFor names every variable of this process that the child must not inherit, so the
// child's environment is exactly env.
func unsetFor(env map[string]string) []string {
	var names []string
	for _, kv := range os.Environ() {
		name, _, found := strings.Cut(kv, "=")
		if _, ok := env[name]; found && !ok {
			names = append(names, name)
		}
	}
	return names
}

// decodeLossy is Python's decode with errors="replace": each invalid byte becomes U+FFFD.
func decodeLossy(b []byte) string {
	var out strings.Builder
	out.Grow(len(b))
	for len(b) > 0 {
		r, size := utf8.DecodeRune(b)
		out.WriteRune(r)
		b = b[size:]
	}
	return out.String()
}

// isDir is whether path is a directory: nothing there (or a file above it) is no, and a path
// that cannot be looked at is the error.
func isDir(path string) (bool, error) {
	info, err := os.Stat(path)
	if fsx.Absent(err) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("%s cannot be looked at: %w", path, err)
	}
	return info.IsDir(), nil
}

// segmentText is the bus segment, from the cache when it holds a good entry (S32 to S36). Its
// role diagnostic goes to stderr on both paths, before the segment (S24, S35).
func segmentText(ctx context.Context, in Input, payload pyjson.Object, stderr io.Writer) (string, error) {
	if err := cancelOf(ctx); err != nil {
		return "", err
	}
	w := newWorld(in.Cwd, in.Now(), in.UserHome)
	id := sessionID(payload)
	seg, err := cachedSegment(ctx, w, in.Env, id, in.Cwd, func(w *world) (segment, error) {
		return w.segment(ctx, in.Env, id)
	})
	if err != nil {
		return "", err
	}
	if seg.problem != "" {
		if _, err := io.WriteString(stderr, seg.problem+"\n"); err != nil {
			return "", err
		}
	}
	return seg.text, nil
}

// segment is the teams the session is on, with the roles, or a red note.
func (w *world) segment(ctx context.Context, env map[string]string, id string) (segment, error) {
	marker, has := env[membershipVar]
	if has && marker != membershipOff && strings.HasPrefix(marker, "/") {
		found, ok := w.membershipTeams(env)
		if !ok {
			return segment{text: note(env, noMembership)}, nil
		}
		if len(found) == 0 {
			return segment{}, nil
		}
		return w.teamsText(ctx, env, found)
	}
	if teams, ok := w.sessionTeams(env, id); ok {
		return w.teamsText(ctx, env, teams)
	}
	if env["PINGBUS_TEAMS"] != "" {
		return segment{text: note(env, noRecord)}, nil
	}
	return segment{}, nil
}

// sessionID is the payload's session_id when it is a name a record can be filed under.
func sessionID(payload pyjson.Object) string {
	id, ok := payload["session_id"].(string)
	if !ok || !sessionIDPattern.MatchString(id) {
		return ""
	}
	return id
}

// teamsText is the teams, each with this member, its role and marks, in its colour, wrapped to
// COLUMNS (S26 to S29, C10, C15 to C17), and the role and colour diagnostics (S24, C12).
func (w *world) teamsText(ctx context.Context, env map[string]string, teams []string) (segment, error) {
	roles, problem := w.readRoles(env, teams)
	shown, colourUnread, colourProblem := w.readColours(env, teams)
	if colourProblem != "" {
		problem = strings.TrimPrefix(problem+"\n"+colourProblem, "\n")
	}
	seg := segment{problem: problem, teamsRead: true}
	pieces := make([]string, 0, len(teams))
	colours := make([]string, 0, len(teams))
	for i, team := range teams {
		found := roles[team]
		member, letter := found.short, roleLetters[found.role]
		if member == "" {
			member = memberUnknown
		}
		if letter == "" {
			letter = roleUnknown
		}
		piece := team + ": " + member + " (" + letter + ")"
		if until := w.downUntil(env, team); !until.IsZero() {
			piece += " (down)"
			if seg.expires.IsZero() || until.Before(seg.expires) {
				seg.expires = until
			}
		}
		if colourUnread[team] {
			piece += " (" + colourUnknown + ")"
		}
		if i < len(teams)-1 {
			piece += ","
		}
		pieces = append(pieces, piece)
		colours = append(colours, shown[team])
	}
	if err := cancelOf(ctx); err != nil {
		return segment{}, err
	}
	seg.text = teamRows(pieces, colours, terminalColumns(env))
	return seg, nil
}

func note(env map[string]string, text string) string {
	return wrapped(red, strings.Split(text, " "), terminalColumns(env))
}

// rowsOf is the pieces' indices on each row of `label pieces`, no row wider than columns
// (unbroken when columns is 0), measured on the plain pieces. A row breaks only between pieces,
// joined by one space, and a later row is indented under the first, as wide as `label `.
func rowsOf(pieces []string, columns int) [][]int {
	rows := [][]int{{0}}
	width := displayWidth(label + " " + pieces[0])
	for i, piece := range pieces[1:] {
		candidate := width + 1 + displayWidth(piece)
		if columns == 0 || candidate <= columns {
			rows[len(rows)-1] = append(rows[len(rows)-1], i+1)
			width = candidate
			continue
		}
		rows = append(rows, []int{i + 1})
		width = displayWidth(label + " " + piece)
	}
	return rows
}

// lead is the label before the first row and an indent as wide before each later one.
func lead(row int) string {
	if row == 0 {
		return label + " "
	}
	return strings.Repeat(" ", displayWidth(label+" "))
}

// wrapped is the pieces in rows (rowsOf), each row one colour span, its lead included.
func wrapped(colour string, pieces []string, columns int) string {
	rows := rowsOf(pieces, columns)
	out := make([]string, len(rows))
	for n, row := range rows {
		texts := make([]string, len(row))
		for j, i := range row {
			texts[j] = pieces[i]
		}
		out[n] = colour + lead(n) + strings.Join(texts, " ") + reset
	}
	return strings.Join(out, "\n")
}

// teamRows is the team pieces in rows (rowsOf), the lead and the joining spaces plain and each
// piece its own span of its colour (C10).
func teamRows(pieces, colours []string, columns int) string {
	rows := rowsOf(pieces, columns)
	out := make([]string, len(rows))
	for n, row := range rows {
		spans := make([]string, len(row))
		for j, i := range row {
			spans[j] = sgr(colours[i]) + pieces[i] + reset
		}
		out[n] = lead(n) + strings.Join(spans, " ")
	}
	return strings.Join(out, "\n")
}
