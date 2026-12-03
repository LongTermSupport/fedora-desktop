// Package projectmounts is `ccy-teams internal project-mounts`: the host binds a checkout's
// .claude/ccy/mounts declares, validated before a container exists. A ccy container writes its
// checkout, so every line is judged on the host by where it leads (ParseMounts, the deny lists,
// each source resolved and judged again, no source a container of the launch could write a part
// of). It asks nobody and records nothing: a file that breaks a rule stops the launch with every
// finding listed, and CCY_NO_PROJECT_MOUNTS=1 launches without it.
package projectmounts

import (
	"fmt"
	"io"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/checkoutfile"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/registry"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// Mounts is a project's mounts file, in its checkout.
const Mounts = ".claude/ccy/mounts"

// Command is the launcher's verb, run in the checkout before a container exists:
//
//   - V1. No .claude/ccy/mounts prints nothing; CCY_NO_PROJECT_MOUNTS=1 ignores it, saying so on
//     stderr; otherwise every line is validated (ParseMounts, with the launcher's state
//     directory denied wherever it lives), each source must exist and the path it resolves to is
//     judged again (a link cannot reach a denied path). Any failure is exit 1 with every finding
//     on stderr and nothing on stdout: the launch never half applies the file and never asks.
//     Passed, stdout is `-v` and `<src>:<dst>:<opt>` per mount, one per line, the source
//     resolved, for the launcher's run.
//
// Wrong arguments are exit 64.
type Command struct {
	Getenv func(string) string
	Getwd  func() (string, error)
	Stdout io.Writer
	Stderr io.Writer
}

const noMountsEnv = "CCY_NO_PROJECT_MOUNTS"

// ProjectMounts is V1.
func (c Command) ProjectMounts(args []string) term.ExitCode {
	if len(args) != 0 {
		return c.usage("usage: ccy-teams internal project-mounts")
	}
	if c.Getenv(noMountsEnv) == "1" {
		c.say("⚠  " + noMountsEnv + "=1: ignoring " + Mounts)
		return term.ExitOK
	}
	dir, err := c.checkout()
	if err != nil {
		return c.fail(err)
	}
	content, present, err := checkoutfile.ReadFile(dir, Mounts)
	if err != nil {
		return c.fail(fmt.Errorf("%s/%s cannot be read, so its project mounts cannot be checked: %w", dir, Mounts, err))
	}
	if !present {
		return term.ExitOK
	}
	mounts, ok := c.validMounts(dir, content)
	if !ok {
		c.say("  Fix the lines above, comment them out, or set " + noMountsEnv + "=1 to launch without this project's declared mounts.")
		return term.ExitFailure
	}
	var out strings.Builder
	for _, m := range mounts {
		out.WriteString("-v\n" + m.Src + ":" + m.Dst + ":" + m.Opt + "\n")
		c.say("✓ Project mount: " + m.Src + " → " + m.Dst + " (" + m.Opt + ")")
	}
	if _, err := io.WriteString(c.Stdout, out.String()); err != nil {
		return term.ExitFailure
	}
	return term.ExitOK
}

// validMounts is the file's mounts, their sources resolved and judged again, or false with every
// problem said.
func (c Command) validMounts(dir string, content []byte) (mounts []Mount, ok bool) {
	home := c.Getenv("HOME")
	sessions, err := registry.Dir(c.Getenv)
	if err != nil || !filepath.IsAbs(home) {
		c.say(fmt.Sprintf("✗ the project mounts cannot be judged: HOME is %q (%v)", home, err))
		return nil, false
	}
	extra := []string{filepath.Dir(sessions)}
	for _, key := range []string{"XDG_RUNTIME_DIR", "TMUX_TMPDIR"} {
		if v := c.Getenv(key); filepath.IsAbs(v) {
			extra = append(extra, filepath.Clean(v))
		}
	}
	realHome, realDenied, err := realDenied(home, extra)
	if err != nil {
		c.say(fmt.Sprintf("✗ the project mounts cannot be judged: %v", err))
		return nil, false
	}
	mounts, problems := ParseMounts(content, home, dir, extra)
	resolved, more := resolveMounts(mounts, realHome, dir, realDenied, c.Getenv("CCY_EXTRA_MOUNTS"))
	problems = append(problems, more...)
	for _, p := range problems {
		c.say("✗ " + dir + "/" + Mounts + " line " + strconv.Itoa(p.Line) + ":")
		c.say("  " + p.Why)
	}
	if len(problems) > 0 {
		c.say(fmt.Sprintf("%d problem(s) in %s/%s — not applied.", len(problems), dir, Mounts))
		return nil, false
	}
	for i := range mounts {
		mounts[i].Src = resolved[i]
	}
	return mounts, true
}

// resolveMounts resolves each mount's source and judges where it leads: to a denied path, to a
// path a container of this launch could write a part of, or to nothing there.
func resolveMounts(mounts []Mount, home, dir string, denied []string, extraMounts string) (resolved []string, problems []Problem) {
	resolved = make([]string, len(mounts))
	writable, err := extraWritable(extraMounts)
	if err != nil {
		return resolved, []Problem{{Line: 0, Why: err.Error()}}
	}
	for i, m := range mounts {
		realPath, exists, err := resolveSource(m.Src)
		if err != nil {
			problems = append(problems, Problem{Line: m.Line, Why: "host path cannot be resolved: " + m.Src + ": " + err.Error()})
			continue
		}
		if !exists {
			problems = append(problems, Problem{Line: m.Line, Why: "host path does not exist: " + m.Src +
				". If it is a mount (an rclone FUSE mount), start it first: an absent mount binds as nothing."})
		}
		for _, why := range HostProblems(realPath, home, dir, denied) {
			problems = append(problems, Problem{Line: m.Line, Why: why + ", which " + m.Src + " leads to"})
		}
		resolved[i] = realPath
		if m.Opt == "rw" {
			writable = append(writable, writableSource{path: realPath, line: m.Line})
		}
	}
	for i, m := range mounts {
		if why := writableProblem(resolved[i], m.Line, writable); resolved[i] != "" && why != "" {
			problems = append(problems, Problem{Line: m.Line, Why: why})
		}
	}
	return resolved, problems
}

// checkout is the real path of the working directory.
func (c Command) checkout() (string, error) {
	wd, err := c.Getwd()
	if err != nil {
		return "", err
	}
	return checkoutfile.RealCheckout(wd)
}

// say prints one message line, through Shown: a message may quote checkout text.
func (c Command) say(s string) {
	if _, err := io.WriteString(c.Stderr, Shown(s)+"\n"); err != nil {
		return
	}
}

func (c Command) fail(err error) term.ExitCode {
	c.say("✗ " + err.Error())
	return term.ExitFailure
}

func (c Command) usage(text string) term.ExitCode {
	c.say(text)
	return term.ExitUsage
}
