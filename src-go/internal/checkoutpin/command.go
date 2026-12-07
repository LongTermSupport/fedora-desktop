package checkoutpin

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// Command is the verbs over the store (Plan 00266 Tasks A.2 and A.3; the Dockerfile's, D1-D3, are
// in dockerfile.go, and V4, the files a compose try is given, in composeargs.go):
//
//   - V1. `ccy-teams internal project-mounts`, the launcher's, run in the checkout before a
//     container exists: no .claude/ccy/mounts prints nothing; CCY_NO_PROJECT_MOUNTS=1 ignores
//     it, saying so on stderr; otherwise every line is validated (ParseMounts, with the
//     launcher's state directory denied wherever it lives), each source must exist and the
//     path it resolves to is judged again (a link cannot reach a denied path), and the file's
//     content must be admitted at the pin level (Store.Admit). Any failure is exit 1 with
//     every finding on stderr and nothing on stdout, attended or not: the launch never half
//     applies the file and never asks. Passed, stdout is `-v` and `<src>:<dst>:<opt>` per
//     mount, one per line, the source resolved, for the launcher's run.
//   - V2. `ccy-teams internal checkout-pin compose <unattended>`, which the launcher asks before
//     a compose up: the compose files' content must be admitted at the pin level. With true (a
//     restore, a restart's relaunch, a launch with nobody to ask) a refusal is exit 1 naming the
//     files and the verb. With false (a person is there and chose to start them) a refusal shows every
//     line of every file the digest covers, says why, and asks [y/N]: only a yes records it and
//     is exit 0; a no, or no terminal, is exit 1 and records nothing, since the container could
//     have written what a person's Enter would otherwise approve. No compose file is exit 0.
//   - V3. `ccy-teams approve mounts|compose|last-launch [CHECKOUT]` (the checkout
//     defaults to the working directory): shown what it approves (each mount resolved, every
//     line of every file the compose digest covers, or each saved launch choice), then
//     recorded with its reach. At pin level max a [y/N] question at a terminal comes first,
//     only a yes records, and no terminal is exit 1, so neither a session nor a pipe can
//     approve. At relaxed and balanced, running the verb is the approval (issue #524): no
//     question and no terminal, so the team's coordinator seat can run it. A mounts file that
//     breaks a rule cannot be approved, nor a saved launch file the launcher would not read.
//   - V5. Every refusal of V1 and V2, and every admitted change Store.Admit says to tell, is
//     also sent to the coordinator of each team holding a seat in the checkout (Tell), with the
//     approve verb; what Tell did is said on stderr. `ccy-teams internal checkout-pin tell
//     CHECKOUT TEXT` is the same for the launcher's front, which judges the saved launch choices
//     itself; it is exit 0 whether or not anyone could be told.
//   - V6. The pin level is CCY_PIN_LEVEL (LevelFrom); a value that is not a level is exit 1
//     naming it, before anything is judged.
//
// Wrong arguments are exit 64.
type Command struct {
	Getenv func(string) string
	Getwd  func() (string, error)
	Stdout io.Writer
	Stderr io.Writer
	Now    func() time.Time
	// Confirm asks a person at a terminal; nil when stdin or stderr is not one.
	Confirm func(ctx context.Context, question string) (bool, error)
	// Tell sends text to the coordinator of each team holding a seat in checkout and returns a
	// line for each team (told, or why not); nil tells nobody.
	Tell func(ctx context.Context, checkout, text string) []string
}

const (
	noMountsEnv  = "CCY_NO_PROJECT_MOUNTS"
	usageApprove = "usage: ccy-teams approve mounts|compose|last-launch [CHECKOUT]"
	usageCompose = "usage: ccy-teams internal checkout-pin compose true|false"
	usageTell    = "usage: ccy-teams internal checkout-pin tell CHECKOUT TEXT"
)

// TellVerb is V5's verb.
func (c Command) TellVerb(ctx context.Context, args []string) term.ExitCode {
	if len(args) != 2 || !filepath.IsAbs(args[0]) || strings.TrimSpace(args[1]) == "" {
		return c.usage(usageTell)
	}
	c.tell(ctx, args[0], args[1])
	return term.ExitOK
}

// tell is V5: text to the checkout's coordinators, and what happened said on stderr.
func (c Command) tell(ctx context.Context, dir, text string) {
	if c.Tell == nil {
		return
	}
	for _, line := range c.Tell(ctx, dir, text) {
		c.say("  " + line)
	}
}

// admitted says and tells what Admit decided, and is whether the content is applied.
func (c Command) admitted(ctx context.Context, dir string, a Admission) bool {
	switch {
	case a.Refused != nil:
		c.say("✗ " + a.Refused.Error())
		c.tell(ctx, dir, "ccy did not start a session in "+dir+": "+a.Refused.Error())
		return false
	case a.Told != "":
		c.say("⚠  " + a.Told)
		c.tell(ctx, dir, a.Told)
	}
	return true
}

// level is V6.
func (c Command) level() (Level, bool) {
	level, err := LevelFrom(c.Getenv)
	if err != nil {
		c.say("✗ " + err.Error())
		return "", false
	}
	return level, true
}

// ProjectMounts is V1.
func (c Command) ProjectMounts(ctx context.Context, args []string) term.ExitCode {
	if len(args) != 0 {
		return c.usage("usage: ccy-teams internal project-mounts")
	}
	if c.Getenv(noMountsEnv) == "1" {
		c.say("⚠  " + noMountsEnv + "=1: ignoring " + Mounts)
		return term.ExitOK
	}
	level, ok := c.level()
	if !ok {
		return term.ExitFailure
	}
	dir, err := c.checkout("")
	if err != nil {
		return c.fail(err)
	}
	content, _, present, err := MountsDigest(dir)
	if err != nil {
		return c.fail(fmt.Errorf("%s/%s cannot be read, so its project mounts cannot be checked: %w", dir, Mounts, err))
	}
	if !present {
		return term.ExitOK
	}
	mounts, _, digest, store, ok := c.validMounts(dir, content, true)
	if !ok {
		c.say("  Fix the lines above, comment them out, or set " + noMountsEnv + "=1 to launch without this project's declared mounts.")
		return term.ExitFailure
	}
	admission, err := store.Admit(level, dir, KindMounts, digest, MountsReach(mounts))
	if err != nil {
		return c.fail(err)
	}
	if !c.admitted(ctx, dir, admission) {
		c.say("  Or launch without them: " + noMountsEnv + "=1.")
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

// validMounts is the file's mounts, their sources resolved and judged again, and the digest an
// approval of them records (K8), or false with every problem said. A launch (mustExist) needs
// every source there; an approval does not, since an rclone mount may not be up while a person
// approves. there says which sources exist.
func (c Command) validMounts(dir string, content []byte, mustExist bool) (mounts []Mount, there []bool, digest string, store Store, ok bool) {
	home := c.Getenv("HOME")
	store, err := Locate(c.Getenv)
	if err != nil || !filepath.IsAbs(home) {
		c.say(fmt.Sprintf("✗ the project mounts cannot be judged: HOME is %q (%v)", home, err))
		return nil, nil, "", Store{}, false
	}
	extra := []string{store.Base()}
	for _, key := range []string{"XDG_RUNTIME_DIR", "TMUX_TMPDIR"} {
		if v := c.Getenv(key); filepath.IsAbs(v) {
			extra = append(extra, filepath.Clean(v))
		}
	}
	realHome, realDenied, err := realDenied(home, extra)
	if err != nil {
		c.say(fmt.Sprintf("✗ the project mounts cannot be judged: %v", err))
		return nil, nil, "", Store{}, false
	}
	mounts, problems := ParseMounts(content, home, dir, extra)
	resolved, there, more := resolveMounts(mounts, realHome, dir, realDenied, mustExist, c.Getenv("CCY_EXTRA_MOUNTS"))
	problems = append(problems, more...)
	for _, p := range problems {
		c.say("✗ " + dir + "/" + Mounts + " line " + strconv.Itoa(p.Line) + ":")
		c.say("  " + p.Why)
	}
	if len(problems) > 0 {
		c.say(fmt.Sprintf("%d problem(s) in %s/%s — not applied.", len(problems), dir, Mounts))
		return nil, nil, "", store, false
	}
	digest = mountsApproval(content, mounts, resolved)
	for i := range mounts {
		mounts[i].Src = resolved[i]
	}
	return mounts, there, digest, store, true
}

// resolveMounts resolves each mount's source and judges where it leads (K8): to a denied path,
// or to a path a container of this launch could write a part of; with mustExist, a source not
// there is a problem too.
func resolveMounts(mounts []Mount, home, dir string, denied []string, mustExist bool, extraMounts string) (resolved []string, there []bool, problems []Problem) {
	resolved, there = make([]string, len(mounts)), make([]bool, len(mounts))
	writable, err := extraWritable(extraMounts)
	if err != nil {
		return resolved, there, []Problem{{Line: 0, Why: err.Error()}}
	}
	for i, m := range mounts {
		realPath, exists, err := resolveSource(m.Src)
		if err != nil {
			problems = append(problems, Problem{Line: m.Line, Why: "host path cannot be resolved: " + m.Src + ": " + err.Error()})
			continue
		}
		if !exists && mustExist {
			problems = append(problems, Problem{Line: m.Line, Why: "host path does not exist: " + m.Src +
				". If it is a mount (an rclone FUSE mount), start it first: an absent mount binds as nothing."})
		}
		for _, why := range HostProblems(realPath, home, dir, denied) {
			problems = append(problems, Problem{Line: m.Line, Why: why + ", which " + m.Src + " leads to"})
		}
		resolved[i], there[i] = realPath, exists
		if m.Opt == "rw" {
			writable = append(writable, writableSource{path: realPath, line: m.Line})
		}
	}
	for i, m := range mounts {
		if why := writableProblem(resolved[i], m.Line, writable); resolved[i] != "" && why != "" {
			problems = append(problems, Problem{Line: m.Line, Why: why})
		}
	}
	return resolved, there, problems
}

// Compose is V2.
func (c Command) Compose(ctx context.Context, args []string) term.ExitCode {
	if len(args) != 1 || (args[0] != "true" && args[0] != "false") {
		return c.usage(usageCompose)
	}
	level, ok := c.level()
	if !ok {
		return term.ExitFailure
	}
	dir, err := c.checkout("")
	if err != nil {
		return c.fail(err)
	}
	files, digest, present, err := ComposeRead(dir)
	if err != nil {
		return c.fail(err)
	}
	if !present {
		return term.ExitOK
	}
	store, err := Locate(c.Getenv)
	if err != nil {
		return c.fail(err)
	}
	reach := ComposeReach(files)
	admission, err := store.Admit(level, dir, KindCompose, digest, reach)
	refused := admission.Refused
	switch {
	case err != nil:
		return c.fail(err)
	case refused == nil:
		c.admitted(ctx, dir, admission)
		return term.ExitOK
	case args[0] == "true" || c.Confirm == nil:
		names := make([]string, 0, len(files))
		for _, f := range files {
			names = append(names, f.Name)
		}
		c.admitted(ctx, dir, admission)
		c.say("  (read: " + strings.Join(names, ", ") + ")")
		return term.ExitFailure
	}
	c.say("The compose files of " + dir + " are not the ones approved: " + refused.Why + ". A container session can write them.")
	c.say("`up -d` would run them as you, on this machine (under --engine docker, as root):")
	c.showFiles(files)
	yes, err := c.Confirm(ctx, "Start these compose files, and approve them for this checkout's launches and restores?")
	if err != nil {
		return c.fail(err)
	}
	if !yes {
		c.say("Not started; nothing recorded. To approve them later: " + ApproveVerb(KindCompose, dir))
		return term.ExitFailure
	}
	if err := store.Record(dir, KindCompose, digest, reach, c.Now()); err != nil {
		return c.fail(err)
	}
	c.say("✓ Approved the compose files shown; a change to them is asked about again.")
	return term.ExitOK
}

// Approve is V3.
func (c Command) Approve(ctx context.Context, args []string) term.ExitCode {
	if len(args) < 1 || len(args) > 2 || !slices.Contains([]Kind{KindMounts, KindCompose, KindLastLaunch}, Kind(args[0])) {
		return c.usage(usageApprove)
	}
	kind, given := Kind(args[0]), ""
	if len(args) == 2 {
		given = args[1]
	}
	level, ok := c.level()
	if !ok {
		return term.ExitFailure
	}
	if level == LevelMax && c.Confirm == nil {
		return c.fail(errors.New("at pin level max, approving asks a person at a terminal; run " + usageApprove[len("usage: "):] + " in a terminal on this machine, not from a session or a pipe"))
	}
	dir, err := c.checkout(given)
	if err != nil {
		return c.fail(err)
	}
	digest, reach, ok := c.shown(dir, kind)
	if !ok {
		return term.ExitFailure
	}
	store, err := Locate(c.Getenv)
	if err != nil {
		return c.fail(err)
	}
	if level == LevelMax {
		yes, err := c.Confirm(ctx, "Approve this content of "+dir+" for its launches and restores?")
		if err != nil {
			return c.fail(err)
		}
		if !yes {
			c.say("Not approved; nothing recorded.")
			return term.ExitFailure
		}
	}
	if err := store.Record(dir, kind, digest, reach, c.Now()); err != nil {
		return c.fail(err)
	}
	c.say("✓ Approved. A change to it needs approving again.")
	return term.ExitOK
}

// shown says what an approval of kind in dir would cover and returns its digest and reach, or
// false when there is nothing to approve or it cannot be.
func (c Command) shown(dir string, kind Kind) (string, []string, bool) {
	if kind == KindLastLaunch {
		return c.shownLastLaunch(dir)
	}
	if kind == KindCompose {
		files, digest, present, err := ComposeRead(dir)
		if err != nil || !present {
			c.say(fmt.Sprintf("✗ no compose file to approve in %s (%v)", dir, err))
			return "", nil, false
		}
		c.say("The compose files " + dir + " starts with `up -d`, as you, on this machine (under --engine docker, as root):")
		c.showFiles(files)
		c.say("Read them: a volume they name is bound from this machine, and a build runs its Dockerfile.")
		return digest, ComposeReach(files), true
	}
	content, _, present, err := MountsDigest(dir)
	if err != nil || !present {
		c.say(fmt.Sprintf("✗ no %s to approve in %s (%v)", Mounts, dir, err))
		return "", nil, false
	}
	mounts, there, digest, _, ok := c.validMounts(dir, content, false)
	if !ok {
		return "", nil, false
	}
	c.say("The host paths " + dir + "/" + Mounts + " binds into its sessions' containers, each where it resolves now (a link on the way retargeted later is refused):")
	for i, m := range mounts {
		absent := ""
		if !there[i] {
			absent = ", not there yet"
		}
		c.say("  " + m.Src + " → " + m.Dst + " (" + m.Opt + ")" + absent)
	}
	return digest, MountsReach(mounts), true
}

// showFiles prints each file under its name, line by line (through say, so escaped: K6).
func (c Command) showFiles(files []PinnedFile) {
	for _, f := range files {
		c.say("── " + f.Name + " ──")
		text := strings.TrimSuffix(string(f.Content), "\n")
		for i, line := range strings.Split(text, "\n") {
			c.say(fmt.Sprintf("%4d  %s", i+1, line))
		}
	}
	c.say("── end ──")
}

// shownLastLaunch says the saved launch choices an approval would let a launch nobody attends
// take, and returns their digest; a file the launcher would not read cannot be approved.
func (c Command) shownLastLaunch(dir string) (string, []string, bool) {
	content, digest, present, err := LastLaunchDigest(dir)
	if err != nil || !present {
		c.say(fmt.Sprintf("✗ no %s to approve in %s (%v)", LastLaunch, dir, err))
		return "", nil, false
	}
	settings, err := ParseLastLaunch(content)
	if err != nil {
		c.say(fmt.Sprintf("✗ %s/%s is not as ccy writes it, so it cannot be approved: %v", dir, LastLaunch, err))
		return "", nil, false
	}
	c.say("The launch choices " + dir + "/" + LastLaunch + " gives a launch with nobody to ask (a restore, a headless launch):")
	for _, s := range settings {
		c.say("  " + s.Key + "=" + strconv.Quote(s.Value))
	}
	c.say("Read them before you approve: LAST_SSH_KEYS are forwarded into the container, LAST_NETWORK is joined.")
	return digest, LastLaunchReach(settings), true
}

// checkout is the real path of the named checkout, or of the working directory.
func (c Command) checkout(given string) (string, error) {
	if given == "" {
		wd, err := c.Getwd()
		if err != nil {
			return "", err
		}
		given = wd
	}
	return RealCheckout(given)
}

// say prints one message line, through Shown: a message may quote checkout text (K6).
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
