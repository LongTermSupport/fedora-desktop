package seatadd

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/execx"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/proto"
)

// SudoersRule is the one sudoers line the serving host's own IaC declares so that SSHIssuer can
// issue (Plan 00269 D1, SPEC-seat-add S18): exactly the command ServeArgv runs under sudo -n.
// With no wildcard sudo matches the arguments whole, so `member serve` and nothing more is
// allowed; `""` is not added, as it means "no arguments" only as the whole argument list. This
// repository installs no sudoers rule.
const SudoersRule = `<owner-login> ALL=(root) NOPASSWD: ` + paths.AdminBinaryPath + ` member serve`

// ErrNoSudoRule is a serving host whose sudo would ask a password for member serve (78).
var ErrNoSudoRule = errors.New("the serving host has no rule that lets your login issue seats without a password")

// sshExitOwn is the exit ssh itself answers when it fails (it cannot reach or log in), as opposed
// to the remote command's exit, which ssh passes on.
const sshExitOwn = 255

// SSHIssuer issues on the team's serving host over an ssh host alias (served_by, D2): the route
// is checked (S12), the sudoers rule probed (S14), once for the issuer's life, then each request
// runs `member serve` under `sudo -n` with the request on stdin (S13, S15). No password is asked,
// fed or held, and no terminal is asked for (`-T`, never `-t`), so the answer reaches no pty.
type SSHIssuer struct {
	Runner execx.Runner
	Route  string

	ready bool
}

// ServeArgv is S13's argv for route; the docs quote it, and a test of the repository holds them to it.
func ServeArgv(route string) []string {
	return []string{"ssh", "-T", route, "sudo", "-n", paths.AdminBinaryPath, "member", "serve"}
}

// serveRequest is member serve's add request (S15); it holds no secret.
type serveRequest struct {
	V         int      `json:"v"`
	Op        string   `json:"op"`
	Team      string   `json:"team"`
	Prefix    string   `json:"prefix"`
	Avoid     []string `json:"avoid"`
	HumanText bool     `json:"human_text"`
}

// serveList and serveReissue are member serve's list and reissue requests (S15, S29, S32).
type serveList struct {
	V      int    `json:"v"`
	Op     string `json:"op"`
	Team   string `json:"team"`
	Prefix string `json:"prefix"`
}

type serveReissue struct {
	V      int    `json:"v"`
	Op     string `json:"op"`
	Team   string `json:"team"`
	Handle string `json:"handle"`
}

// check checks the route and probes the rule, once for the issuer's life.
func (s *SSHIssuer) check(ctx context.Context, team paths.TeamID) error {
	if s.ready {
		return nil
	}
	unreachable := func(err error) error {
		return fmt.Errorf("the serving host of team %s could not be reached over ssh (%s): %s. Nothing was issued", team, s.Route, lastLine(err))
	}
	if _, err := s.ssh(ctx, nil, "-T", s.Route, paths.AdminBinaryPath, "version"); err != nil {
		return unreachable(err)
	}
	if _, err := s.ssh(ctx, nil, "-T", s.Route, "sudo", "-n", "-l", paths.AdminBinaryPath, "member", "serve"); err != nil {
		if exit, ok := errors.AsType[*execx.ExitError](err); ok && exit.Signal == 0 && exit.Code != sshExitOwn {
			return fmt.Errorf("%w (%s). Its own IaC adds this sudoers rule: %s", ErrNoSudoRule, s.Route, SudoersRule)
		}
		return unreachable(err)
	}
	s.ready = true
	return nil
}

// serve runs one member serve request, answering its stdout. A failure carries ssh's exit and its
// last stderr line, never stdout, which is cleared (S19), except a state refusal read from it; an
// answer that holds a bundle is an issue (S28).
func (s *SSHIssuer) serve(ctx context.Context, of seatsOf, request any, what string, o op) ([]byte, error) {
	if err := s.check(ctx, of.team); err != nil {
		return nil, err
	}
	req, err := json.Marshal(request)
	if err != nil {
		return nil, fmt.Errorf("the request: %w", err)
	}
	argv := ServeArgv(s.Route)
	res, err := s.ssh(ctx, req, argv[1:]...)
	if err != nil {
		cause := fmt.Sprintf("member serve's %s on %s failed (%s): %s", what, s.Route, exitOf(err), lastLine(err))
		return nil, failed(of, res.Stdout, o, cause)
	}
	return res.Stdout, nil
}

// Issue runs member serve's add, answering its stdout.
func (s *SSHIssuer) Issue(ctx context.Context, is Issue) ([]byte, error) {
	avoid := is.Avoid
	if avoid == nil {
		avoid = []string{}
	}
	return s.serve(ctx, seatsOf{is.Team, is.Prefix.Type}, serveRequest{V: 1, Op: "add", Team: is.Team.String(), Prefix: is.Prefix.String(), Avoid: avoid, HumanText: is.HumanText}, "add", opIssue)
}

// Reissue runs member serve's reissue of handle, answering its stdout.
func (s *SSHIssuer) Reissue(ctx context.Context, team paths.TeamID, handle proto.Handle) ([]byte, error) {
	return s.serve(ctx, seatsOf{team, handle.Type}, serveReissue{V: 1, Op: "reissue", Team: team.String(), Handle: handle.String()}, "reissue", opReissue)
}

// List runs member serve's list of pre, answering its document.
func (s *SSHIssuer) List(ctx context.Context, team paths.TeamID, pre proto.Prefix) ([]byte, error) {
	return s.serve(ctx, seatsOf{team, pre.Type}, serveList{V: 1, Op: "list", Team: team.String(), Prefix: pre.String()}, "list", opList)
}

// ssh runs ssh with args, stdin given when not nil.
func (s *SSHIssuer) ssh(ctx context.Context, stdin []byte, args ...string) (execx.Result, error) {
	c := execx.Cmd{Name: "ssh", Args: args}
	if stdin != nil {
		c.Stdin = bytes.NewReader(stdin)
	}
	res, err := s.Runner.Run(ctx, c)
	if err != nil {
		return res, fmt.Errorf("%s: %w", c.Line(), err)
	}
	return res, nil
}

// lastLine is the last non-blank line of a failed command's stderr, else its error.
func lastLine(err error) string {
	if exit, ok := errors.AsType[*execx.ExitError](err); ok {
		lines := strings.Split(strings.TrimSpace(exit.Stderr), "\n")
		if last := strings.TrimSpace(lines[len(lines)-1]); last != "" {
			return last
		}
	}
	return err.Error()
}

// exitOf is ssh's exit, or "ssh did not run to an exit" for a command that could not start or was
// ended by a signal.
func exitOf(err error) string {
	if exit, ok := errors.AsType[*execx.ExitError](err); ok && exit.Signal == 0 {
		return fmt.Sprintf("ssh exited %d", exit.Code)
	}
	return "ssh did not run to an exit"
}
