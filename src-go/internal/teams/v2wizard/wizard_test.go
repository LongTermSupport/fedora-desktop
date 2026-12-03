package v2wizard

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/status"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/declwrite"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/ui"
)

// fixture is a host_vars file of one team with an LXC member and keys the wizards never touch.
const fixture = `---
user_login: someone
some_secret: !vault |
  $ANSIBLE_VAULT;1.1;AES256
  6162636465
teamchat_address: 192.0.2.10
teamchat_teams:
  - team: alpha
    state: present
    port: 8448
    description: "The team that builds the thing."
    networks: ["192.0.2.0/24"]
    humans: [alice, bob]
    coordinator: thing.1+desk.podman
    trust:
      kind: github
      org: example-org
      repos:
        - repo: example-org/thing
          branches: [main]
teamchat_lxc_members:
  - team: alpha
    container: box-1
    user: agent
    checkout: /srv/checkouts/thing
    seat: 1
tail_key: kept
`

const (
	cancel = "\x00cancel"
	leave  = "\x00leave"
)

// script is the person's answers, in order, and what they were asked.
type script struct {
	t          *testing.T
	inputs     []string
	confirms   []bool
	picks      []string
	labels     []string
	defaults   []string
	options    [][]string
	questions  []string
	confirmErr error
}

func (s *script) Input(_ context.Context, _ ui.Heading, _, label, value string) (string, error) {
	s.t.Helper()
	s.labels, s.defaults = append(s.labels, label), append(s.defaults, value)
	if len(s.inputs) == 0 {
		s.t.Fatalf("asked %q with no answer left", label)
	}
	a := s.inputs[0]
	s.inputs = s.inputs[1:]
	if a == cancel {
		return "", ui.ErrCancelled
	}
	return a, nil
}

func (s *script) Confirm(_ context.Context, _ ui.Heading, question string, _ bool) (bool, error) {
	s.t.Helper()
	s.questions = append(s.questions, question)
	if s.confirmErr != nil {
		return false, s.confirmErr
	}
	if len(s.confirms) == 0 {
		s.t.Fatalf("asked %q with no answer left", question)
	}
	a := s.confirms[0]
	s.confirms = s.confirms[1:]
	return a, nil
}

func (s *script) Pick(_ context.Context, _ ui.Heading, _ string, options []string) (int, error) {
	s.t.Helper()
	s.options = append(s.options, options)
	if len(s.picks) == 0 {
		s.t.Fatalf("a pick of %v with no answer left", options)
	}
	want := s.picks[0]
	s.picks = s.picks[1:]
	if want == leave {
		return 0, ui.ErrLeave
	}
	for i, o := range options {
		if strings.Contains(o, want) {
			return i, nil
		}
	}
	s.t.Fatalf("no option of %v holds %q", options, want)
	return 0, nil
}

type lister struct {
	running, stopped []string
	users            map[string][]string
}

func (l lister) Containers(context.Context) (running, stopped []string, err error) {
	return l.running, l.stopped, nil
}

func (l lister) Users(_ context.Context, c string) ([]string, error) {
	if u, ok := l.users[c]; ok {
		return u, nil
	}
	return nil, errors.New("no container " + c)
}

type rig struct {
	w    *Wizard
	s    *script
	out  *bytes.Buffer
	path string
	// drained counts the destructive flows begun, undrained those ended; locked the writes
	// made in a hold of the play lock.
	drained, undrained, locked int
}

func newRig(t *testing.T, text string) *rig {
	t.Helper()
	path := filepath.Join(t.TempDir(), "host.yml")
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	s := &script{t: t}
	out := &bytes.Buffer{}
	w := &Wizard{
		Writer:  declwrite.Writer{Path: path, Hostname: func() (string, error) { return "machine", nil }},
		Prompts: s, Stderr: out,
		Lister: lister{running: []string{"box-1", "box-2"}, stopped: []string{"box-3"}, users: map[string][]string{"box-1": {"agent"}, "box-2": {"agent", "dev"}}},
	}
	r := &rig{w: w, s: s, out: out, path: path}
	w.Destructive = func() func() { r.drained++; return func() { r.undrained++ } }
	w.Locked = func(ctx context.Context, _ string, fn func(context.Context) error) error {
		r.locked++
		return fn(ctx)
	}
	w.Status = func(paths.TeamID) (status.Record, bool, error) { return status.Record{}, false, nil }
	w.Now = func() time.Time { return time.UnixMilli(1000) }
	return r
}

func (r *rig) file(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(r.path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func has(t *testing.T, text string, parts ...string) {
	t.Helper()
	for _, p := range parts {
		if !strings.Contains(text, p) {
			t.Errorf("missing %q in:\n%s", p, text)
		}
	}
}

func lacks(t *testing.T, text string, parts ...string) {
	t.Helper()
	for _, p := range parts {
		if strings.Contains(text, p) {
			t.Errorf("unexpected %q in:\n%s", p, text)
		}
	}
}

func anyOption(options [][]string, part string) bool {
	return slices.ContainsFunc(options, func(o []string) bool {
		return slices.ContainsFunc(o, func(x string) bool { return strings.Contains(x, part) })
	})
}
