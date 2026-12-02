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
)

// SudoersRule is the one sudoers line the serving host's own IaC declares so that SSHIssuer can
// issue (Plan 00269 D1, SPEC-seat-add S18): exactly the command sshServeArgv runs under sudo -n,
// with no argument allowed (`""`) and no wildcard. This repository installs no sudoers rule.
const SudoersRule = `<owner-login> ALL=(root) NOPASSWD: ` + paths.AdminBinaryPath + ` member serve ""`

// ErrNoSudoRule is a serving host whose sudo would ask a password for member serve (78).
var ErrNoSudoRule = errors.New("the serving host has no rule that lets your login issue seats without a password")

// sshExitOwn is the exit ssh itself answers when it fails (it cannot reach or log in), as opposed
// to the remote command's exit, which ssh passes on.
const sshExitOwn = 255

// SSHIssuer issues on the team's serving host over an ssh host alias (served_by, D2): the route
// is checked (S12), the sudoers rule probed (S14), then `member serve` runs under `sudo -n` with
// the request on stdin (S13, S15). No password is asked, fed or held, and no terminal is asked
// for (`-T`, never `-t`), so the answer reaches no pty.
type SSHIssuer struct {
	Runner execx.Runner
	Route  string
}

// sshServeArgv is S13's argv for route.
func sshServeArgv(route string) []string {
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

// Issue checks the route, probes the rule, and runs member serve's add, answering its stdout.
// A failure carries ssh's exit and its last stderr line, never stdout, which is cleared (S19).
func (s SSHIssuer) Issue(ctx context.Context, is Issue) ([]byte, error) {
	unreachable := func(err error) error {
		return fmt.Errorf("the serving host of team %s could not be reached over ssh (%s): %s. Nothing was issued", is.Team, s.Route, lastLine(err))
	}
	if _, err := s.run(ctx, nil, "ssh", "-T", s.Route, paths.AdminBinaryPath, "version"); err != nil {
		return nil, unreachable(err)
	}
	if _, err := s.run(ctx, nil, "ssh", "-T", s.Route, "sudo", "-n", "-l", paths.AdminBinaryPath, "member", "serve"); err != nil {
		if exit, ok := errors.AsType[*execx.ExitError](err); ok && exit.Signal == 0 && exit.Code != sshExitOwn {
			return nil, fmt.Errorf("%w (%s). Its own IaC adds this sudoers rule: %s", ErrNoSudoRule, s.Route, SudoersRule)
		}
		return nil, unreachable(err)
	}
	avoid := is.Avoid
	if avoid == nil {
		avoid = []string{}
	}
	req, err := json.Marshal(serveRequest{V: 1, Op: "add", Team: is.Team.String(), Prefix: is.Prefix.String(), Avoid: avoid, HumanText: is.HumanText})
	if err != nil {
		return nil, fmt.Errorf("nothing was issued: the request: %w", err)
	}
	argv := sshServeArgv(s.Route)
	res, err := s.run(ctx, req, argv[0], argv[1:]...)
	if err != nil {
		refusal := RefusalOf(res.Stdout)
		clear(res.Stdout)
		err = fmt.Errorf("nothing was issued: member serve on %s failed (%s): %s", s.Route, exitOf(err), lastLine(err))
		if refusal != nil {
			refusal.err = err
			return nil, refusal
		}
		return nil, err
	}
	return res.Stdout, nil
}

func (s SSHIssuer) run(ctx context.Context, stdin []byte, name string, args ...string) (execx.Result, error) {
	c := execx.Cmd{Name: name, Args: args}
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
