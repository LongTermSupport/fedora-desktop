package guest

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/unix"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/exits"
	"github.com/LongTermSupport/lts-agentic-teamchat/matrix"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// OpCheck is `guest check`, which changes nothing and so prints nothing.
var OpCheck = register(Op{Verb: "guest check"})

// SystemDirs are the guest session unit's PATH after the home's own ~/.local/bin (GU2).
var SystemDirs = []string{"/usr/local/bin", "/usr/bin", "/bin"}

// UnitPath is the session unit's PATH for home: the only PATH guest check looks a program up
// on, never the attach's own.
func UnitPath(home string, system []string) string {
	return strings.Join(append([]string{filepath.Join(home, ".local", "bin")}, system...), ":")
}

// Kernel is the kernel features a member session needs, a seam so a test can take one away.
type Kernel interface {
	// Pidfd opens and closes a pidfd for the calling process.
	Pidfd() error
	// Inotify makes an inotify instance and watches dir with it.
	Inotify(dir string) error
}

// Checker is `guest check`'s adapters. NewChecker is the real one.
type Checker struct {
	Sys        System
	Run        execx.Runner
	Kernel     Kernel
	SystemDirs []string
	// Shell finds claude as a session start does: through the user's login shell (R77).
	Shell Shell
	// Notice is where a fact that is not a failure is reported: a homeserver that does not
	// answer. It is written once, as a line; a write that fails fails the check.
	Notice io.Writer
	// ReachTimeout bounds the homeserver's versions answer; zero is reachTimeout.
	ReachTimeout time.Duration
}

// NewChecker is the checker of the real guest.
func NewChecker() Checker {
	return Checker{Sys: OS{}, Run: execx.OS{}, Kernel: LinuxKernel{}, SystemDirs: SystemDirs, Shell: NewShell()}
}

const (
	// stdinCap bounds the reach facts on stdin; they are a URL and a few IP literals.
	stdinCap = 16 << 10
	// reachTimeout is B's 3 s for the homeserver's versions answer.
	reachTimeout = 3 * time.Second
	// ghTimeout bounds gh's own call to GitHub, so a guest with no route fails rather than
	// hangs the host's apply.
	ghTimeout = 30 * time.Second
	// reachToken stands in for the token the member client needs: versions is asked without
	// one.
	reachToken = "unused"

	// factsVersion is the stdin's v: 2 replaced plain_http_hosts by tls_ca (Plan 00246 X15), as
	// seat.json's v 2 did.
	factsVersion = 2

	keyV       = "v"
	keyTeam    = "team"
	keyBaseURL = "base_url"
	keyTLSCA   = "tls_ca"

	msgStdin         exits.Template = "guest check reads one object on stdin: v 2, team, base_url and tls_ca, nothing else"
	msgOtherTeam     exits.Template = "guest check's stdin names a team that is not --team {}"
	msgProgramUnseen exits.Template = "{} on the session's PATH for guest user {} could not be looked at ({}), which is a failure to read that path and not the program's absence"
	msgProgram       exits.Template = "{} is not an executable file on the session's PATH (~/.local/bin, /usr/local/bin, /usr/bin, /bin) for guest user {}"
	msgGh            exits.Template = "gh auth status --hostname github.com {} as guest user {}: log gh in, and check the guest reaches GitHub"
	msgKernel        exits.Template = "the guest's kernel gives guest user {} no usable {}; a member session needs pidfd and inotify"
	msgURL           exits.Template = "team {}'s base_url is not a member URL its tls_ca allows"
	msgReach         exits.Template = "the homeserver of team {} did not answer /_matrix/client/versions within 3 s from the guest"
)

// noticeDisconnected is the line guest check writes for a homeserver that did not answer.
const noticeDisconnected = "teamchat: the homeserver of team %s (%s) did not answer; the seat starts disconnected, and a send it cannot make is queued and tried again\n"

// The causes msgGh gives, none quoting gh's output (it names the account).
const (
	causeGhBound  exits.Template = "did not end within 30 s"
	causeGhSignal exits.Template = "was ended by {}"
	causeGhExit   exits.Template = "exited {}"
	causeGhHeld   exits.Template = "ended, but a process it started still held its output"
	causeGhErrno  exits.Template = "could not be run ({})"
	causeGhNotRun exits.Template = "could not be run"
)

// facts are guest check's stdin (n3-D6): how the team's homeserver is reached, its URL and the
// team CA certificate in PEM that an https URL is pinned to (empty for a loopback http one).
type facts struct {
	baseURL string
	caPEM   string
}

// Check is `guest check --user U --team T` (GU2): the caller is U (GU1); the reach facts on
// stdin are T's; gh and tmux are on the unit's PATH; the user's login shell finds claude, as a
// session start finds it (R77); gh is logged in to github.com;
// pidfd and inotify work; the homeserver answers. The first miss is 78 with the check's code.
func (c Checker) Check(ctx context.Context, u paths.GuestUser, team paths.TeamID, in Input) error {
	id, err := Establish(c.Sys, u)
	if err != nil {
		return err
	}
	return errors.Join(c.check(ctx, id, team, in), id.Close())
}

func (c Checker) check(ctx context.Context, id *Identity, team paths.TeamID, in Input) error {
	f, err := readFacts(in, team)
	if err != nil {
		return err
	}
	name := exits.Name(id.User.String())
	unitPath := UnitPath(id.Root.Path(), c.SystemDirs)
	found := map[string]string{}
	for _, p := range []struct{ name, code string }{{"gh", exits.CodeGh}, {"tmux", exits.CodeTmux}} {
		path, ok, err := lookPath(unitPath, p.name)
		if err != nil {
			return exits.New(p.code, &team, msgProgramUnseen, exits.Name(p.name), name, exits.Name(unseenPath(err)))
		}
		if !ok {
			return exits.New(p.code, &team, msgProgram, exits.Name(p.name), name)
		}
		found[p.name] = path
	}
	if _, err := c.Shell.Find(ctx, id); err != nil {
		if e, ok := errors.AsType[*exits.Error](err); ok {
			e.Team = &team
		}
		return err
	}
	if err := c.ghLoggedIn(ctx, found["gh"], unitPath, id.Root.Path()); err != nil {
		return exits.New(exits.CodeGh, &team, msgGh, ghCause(err), name)
	}
	if err := c.Kernel.Pidfd(); err != nil {
		return exits.New(exits.CodeKernel, &team, msgKernel, name, exits.Words("pidfd"))
	}
	if err := c.Kernel.Inotify(id.Root.Path()); err != nil {
		return exits.New(exits.CodeKernel, &team, msgKernel, name, exits.Words("inotify"))
	}
	return c.reach(ctx, f, team)
}

// lookPath is the first executable regular file called name on unitPath, as exec would find
// it: a link is followed (Claude Code's installer links ~/.local/bin/claude), and a match that
// is not executable by the caller is passed over. A directory where nothing can be told, as
// opposed to nothing being there, is an error: it may hold the program.
func lookPath(unitPath, name string) (string, bool, error) {
	for dir := range strings.SplitSeq(unitPath, ":") {
		path := filepath.Join(dir, name)
		ok, err := executableFile(path)
		if err != nil {
			return "", false, err
		}
		if ok {
			return path, true, nil
		}
	}
	return "", false, nil
}

// errGhBound is the cause of a gh auth status that ghTimeout ended.
var errGhBound = errors.New("gh auth status did not end within its bound")

// ghLoggedIn runs gh auth status as the session would: at the path found, with the unit's
// PATH and the home, its output kept off the op's own streams (it names the account). A run
// its bound or ctx ended carries that cause beside the run's own error.
func (c Checker) ghLoggedIn(ctx context.Context, gh, unitPath, home string) error {
	bounded, cancel := context.WithTimeoutCause(ctx, ghTimeout, errGhBound)
	defer cancel()
	_, err := c.Run.Run(bounded, execx.Cmd{
		Name: gh,
		Args: []string{"auth", "status", "--hostname", "github.com"},
		Env:  []string{"PATH=" + unitPath, "HOME=" + home},
	})
	switch {
	case err == nil:
		return nil
	case bounded.Err() != nil:
		return fmt.Errorf("gh auth status: %w: %w", context.Cause(bounded), err)
	}
	return fmt.Errorf("gh auth status: %w", err)
}

// ghCause is why gh auth status failed, for msgGh: its bound, the signal or exit status it
// ended with, or why it could not be run.
func ghCause(err error) exits.Fill {
	if errors.Is(err, errGhBound) {
		return exits.Format(causeGhBound)
	}
	if exit, ok := errors.AsType[*execx.ExitError](err); ok {
		if exit.Signal != 0 {
			return exits.Format(causeGhSignal, exits.Name(unix.SignalName(exit.Signal)))
		}
		return exits.Format(causeGhExit, exits.Count(int64(exit.Code)))
	}
	if errors.Is(err, exec.ErrWaitDelay) {
		return exits.Format(causeGhHeld)
	}
	if errno, ok := errors.AsType[unix.Errno](err); ok {
		return exits.Format(causeGhErrno, exits.Name(unix.ErrnoName(errno)))
	}
	return exits.Format(causeGhNotRun)
}

// reach asks the homeserver for its versions. A server that does not answer (the connection
// lost, or this check's own time bound run out) is a fact about an already-placed seat, not a
// launch failure (issue 122): the check passes and says so on Notice, naming the host it tried.
// This builds no more than that pass; a send the link cannot make stays queued and is tried
// again (engine retryHold). An answer that no retry mends (a handshake the pinned CA does not
// sign, a refusal, a malformed answer) and a URL the member client refuses stay failures. So
// does a caller that ends the check.
//
// Fail Fast trade: a host name that does not resolve and a port that refuses the connection are
// transient to the client, so a mistyped host or port in the team URL passes here too, with the
// notice as its only signal.
func (c Checker) reach(ctx context.Context, f facts, team paths.TeamID) error {
	client, err := matrix.NewMember(matrix.Config{BaseURL: f.baseURL, CAPEM: f.caPEM, Token: reachToken})
	if err != nil {
		return exits.New(exits.CodeReach, &team, msgURL, exits.Team(team))
	}
	defer client.Close()
	bound := c.ReachTimeout
	if bound == 0 {
		bound = reachTimeout
	}
	bounded, cancel := context.WithTimeout(ctx, bound)
	defer cancel()
	_, err = client.Versions(bounded)
	switch {
	case err == nil:
		return nil
	case notAnswering(err) || ownDeadline(ctx, err):
		if _, werr := fmt.Fprintf(c.Notice, noticeDisconnected, team, noticeHost(f.baseURL)); werr != nil {
			return fmt.Errorf("guest check: report that team %s starts disconnected: %w", team, werr)
		}
		return nil
	}
	return exits.New(exits.CodeReach, &team, msgReach, exits.Team(team))
}

// noticeHost is the host and port of base for the notice: never the user info, path or query.
func noticeHost(base string) string {
	u, err := url.Parse(base)
	if err != nil || u.Host == "" {
		return "(unreadable URL)"
	}
	return u.Host
}

// ownDeadline is whether err is the check's own time bound running out on a homeserver that
// said nothing: the client reports that as cancelled, but the caller (ctx) did not end the call.
func ownDeadline(ctx context.Context, err error) bool {
	return ctx.Err() == nil && errors.Is(err, matrix.ErrUnreachable) && errors.Is(err, context.DeadlineExceeded)
}

// notAnswering is whether err is a homeserver that gave no answer for now: one a retry may get.
func notAnswering(err error) bool {
	me, ok := errors.AsType[*matrix.Error](err)
	return ok && errors.Is(me, matrix.ErrUnreachable) && me.Transient()
}

// readFacts decodes stdin strictly: exactly the four keys, v 2, team equal to --team, a string
// base_url and a string tls_ca; a refusal quotes nothing of it. Input that never comes is
// refused naming the bound.
func readFacts(in Input, team paths.TeamID) (facts, error) {
	refused := exits.New(exits.CodeUsage, &team, msgStdin)
	data, err := in.read(OpCheck, &team, stdinCap+1)
	if errors.As(err, new(*exits.Error)) {
		return facts{}, err
	}
	if err != nil || len(data) > stdinCap {
		return facts{}, refused
	}
	v, err := proto.Parse(data)
	if err != nil || v.Kind() != proto.KindObject || len(v.Members()) != 4 {
		return facts{}, refused
	}
	ver, okV := member(v, keyV, proto.KindInt)
	t, okTeam := member(v, keyTeam, proto.KindString)
	base, okBase := member(v, keyBaseURL, proto.KindString)
	ca, okCA := member(v, keyTLSCA, proto.KindString)
	if !okV || ver.Int() != factsVersion || !okTeam || !okBase || !okCA {
		return facts{}, refused
	}
	f := facts{baseURL: base.Str(), caPEM: ca.Str()}
	if named, err := paths.ParseTeamID(t.Str()); err != nil || named != team {
		return facts{}, exits.New(exits.CodeUsage, &team, msgOtherTeam, exits.Team(team))
	}
	return f, nil
}

func member(v proto.Value, key string, kind proto.Kind) (proto.Value, bool) {
	m, ok := v.Get(key)
	return m, ok && m.Kind() == kind
}

// LinuxKernel is the running kernel.
type LinuxKernel struct{}

// Pidfd opens and closes a pidfd for this process.
func (LinuxKernel) Pidfd() error {
	fd, err := unix.PidfdOpen(os.Getpid(), 0)
	if err != nil {
		return fmt.Errorf("pidfd_open: %w", err)
	}
	if err := unix.Close(fd); err != nil {
		return fmt.Errorf("close pidfd: %w", err)
	}
	return nil
}

// Inotify makes an inotify instance, watches dir with it, and closes it.
func (LinuxKernel) Inotify(dir string) error {
	fd, err := unix.InotifyInit1(unix.IN_CLOEXEC)
	if err != nil {
		return fmt.Errorf("inotify_init1: %w", err)
	}
	_, werr := unix.InotifyAddWatch(fd, dir, unix.IN_CREATE|unix.IN_ONLYDIR)
	if werr != nil {
		werr = fmt.Errorf("inotify_add_watch: %w", werr)
	}
	return errors.Join(werr, unix.Close(fd))
}
