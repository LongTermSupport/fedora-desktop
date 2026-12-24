package ftpcamera

import (
	"context"
	"errors"
	"io/fs"
	"strings"

	"github.com/LongTermSupport/lts-agentic-go-kit/term"
	"github.com/LongTermSupport/lts-agentic-go-kit/ui"
)

// The viewer classes (E54).
const (
	viewRAW = "RAW"
	viewJPG = "JPG"
)

// options is the command line: at most one primary mode and the modifiers.
type options struct {
	sort, pass, push, copy, preflight, prune bool
	async, asyncCopy                         bool
	viewer                                   string
	hotspot, debugFTP                        bool
	// newPassword is --new-hotspot-password, the mode play-ftp-camera.yml runs (E67).
	newPassword bool
}

// server is whether the mode runs the FTP server: default, --async, --async-copy.
func (o options) server() bool {
	return !o.sort && !o.pass && !o.push && !o.copy && !o.preflight && !o.prune && !o.newPassword
}

var flagSetters = map[string]func(*options){
	"--sort":                 func(o *options) { o.sort = true },
	"--pass":                 func(o *options) { o.pass = true },
	"--push":                 func(o *options) { o.push = true },
	"--copy":                 func(o *options) { o.copy = true },
	"--copy-preflight":       func(o *options) { o.preflight = true },
	"--prune":                func(o *options) { o.prune = true },
	"--async":                func(o *options) { o.async = true },
	"--async-copy":           func(o *options) { o.async, o.asyncCopy = true, true },
	"--hotspot":              func(o *options) { o.hotspot = true },
	"--debug-ftp":            func(o *options) { o.debugFTP = true },
	"--no-tui":               func(*options) {},
	"--new-hotspot-password": func(o *options) { o.newPassword = true },
}

var viewerFlags = map[string]string{"--view": viewRAW, "--view-jpg": viewJPG}

// parse reads args left to right (E1-E5): the options, whether help was asked for, and the
// lines of a usage error.
func parse(args []string) (options, bool, []string) {
	var o options
	for _, a := range args {
		if set, ok := flagSetters[a]; ok {
			set(&o)
			continue
		}
		if class, ok := viewerFlags[a]; ok {
			if o.viewer != "" {
				return o, false, []string{"ERROR: --view and --view-jpg are mutually exclusive"}
			}
			o.viewer = class
			continue
		}
		if a == "-h" || a == "--help" {
			return o, true, nil
		}
		return o, false, []string{"ERROR: unknown argument: " + a, "Run 'ftp-camera --help' for usage"}
	}
	return o, false, o.check()
}

// check refuses two primary modes and a server modifier without a server mode (E4, E5).
func (o options) check() []string {
	modes := 0
	for _, on := range []bool{o.sort, o.pass, o.push, o.copy, o.prune, o.preflight, o.async, o.newPassword} {
		if on {
			modes++
		}
	}
	if modes > 1 {
		return []string{
			"ERROR: only one primary mode at a time",
			"  Pick one of: --sort --pass --push --copy --copy-preflight --prune --async --async-copy --new-hotspot-password",
		}
	}
	if o.server() {
		return nil
	}
	refusals := []struct {
		on   bool
		what string
		why  string
	}{
		{o.viewer != "", "--view / --view-jpg", "exits before any uploads arrive, so there's nothing to view."},
		{o.hotspot, "--hotspot", "exits without running the FTP server."},
		{o.debugFTP, "--debug-ftp", "never starts vsftpd, so there is no protocol to trace."},
	}
	for _, r := range refusals {
		if r.on {
			return []string{
				"ERROR: " + r.what + " requires an FTP-server mode",
				"  (default, --async, or --async-copy). The mode you picked",
				"  " + r.why,
			}
		}
	}
	return nil
}

// launch is what a bare `ftp-camera` starts (issue 720): the server mode, the viewer and whether
// the hotspot comes up. The config's LAUNCH_* keys choose it; nothing set is the async copy with no
// viewer and no hotspot.
type launch struct {
	mode    string
	viewer  string
	hotspot bool
}

// The words of the three launch keys.
var (
	launchModes   = []string{"default", "async", "async-copy"}
	launchViewers = map[string]string{"none": "", viewRAW: viewRAW, viewJPG: viewJPG}
	launchHotspot = map[string]bool{"no": false, "yes": true}
)

const (
	launchModeKey    = "LAUNCH_MODE"
	launchViewerKey  = "LAUNCH_VIEWER"
	launchHotspotKey = "LAUNCH_HOTSPOT"
	launchDefault    = "async-copy"
	// launchCancelRow is the confirm's other answer.
	launchCancelRow = "Cancel"
)

// readLaunch reads the three keys; the second result is the ERROR line for a value outside its
// words, never a fall back to the default.
func readLaunch(cfg map[string]string) (launch, string) {
	l := launch{mode: launchDefault}
	if v, ok := cfg[launchModeKey]; ok && v != "" {
		l.mode = v
	}
	if !contains(launchModes, l.mode) {
		return launch{}, badLaunchWord(launchModeKey, l.mode, launchModes)
	}
	if v := cfg[launchViewerKey]; v != "" {
		class, ok := launchViewers[v]
		if !ok {
			return launch{}, badLaunchWord(launchViewerKey, v, []string{"none", viewRAW, viewJPG})
		}
		l.viewer = class
	}
	if v := cfg[launchHotspotKey]; v != "" {
		on, ok := launchHotspot[v]
		if !ok {
			return launch{}, badLaunchWord(launchHotspotKey, v, []string{"no", "yes"})
		}
		l.hotspot = on
	}
	return l, ""
}

func contains(words []string, w string) bool {
	for _, x := range words {
		if x == w {
			return true
		}
	}
	return false
}

func badLaunchWord(key, value string, words []string) string {
	return "ERROR: " + key + "=" + value + " is not one of: " + strings.Join(words, " ")
}

// flags is the launch as command line flags; the default mode has none.
func (l launch) flags() []string {
	var flags []string
	if l.mode != "default" {
		flags = append(flags, "--"+l.mode)
	}
	switch l.viewer {
	case viewRAW:
		flags = append(flags, "--view")
	case viewJPG:
		flags = append(flags, "--view-jpg")
	}
	if l.hotspot {
		flags = append(flags, "--hotspot")
	}
	return flags
}

func (l launch) hotspotWord() string {
	if l.hotspot {
		return "use hotspot"
	}
	return "no hotspot"
}

func (l launch) viewerWord() string {
	if l.viewer == "" {
		return "no viewer"
	}
	return "view " + l.viewer
}

// summary is the launch in words, for the confirm and the note.
func (l launch) summary() string {
	return l.mode + ", " + l.hotspotWord() + ", " + l.viewerWord()
}

// launchStartRow is the confirm's row that starts the launch.
func launchStartRow(mode, hotspot, viewer string) string {
	return "Start: " + mode + ", " + hotspot + ", " + viewer
}

// ask is one launcher question under a heading: a header, the row to start on, the rows, the fzf
// height.
type ask func(ctx context.Context, h ui.Heading, header, selected string, rows []string, height string) (string, error)

// launchCrumb is the crumb of the launcher's one question.
const launchCrumb = "ftp-camera"

const launchHeader = "Start this?  (change it with LAUNCH_MODE, LAUNCH_VIEWER, LAUNCH_HOTSPOT in the config; see --help)"

// launchConfig reads the configured launch. A missing config is the default launch; one that
// exists and cannot be read, or holds a word outside the keys', is a failure.
func (c *cli) launchConfig() (launch, bool) {
	cfg, err := readConfig(c.env.ConfigPath)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		cfg = nil
	case err != nil:
		c.fail("%v", err)
		return launch{}, false
	}
	l, problem := readLaunch(cfg)
	if problem != "" {
		c.err.f("%s\n", problem)
		return launch{}, false
	}
	return l, true
}

// launch confirms the configured launch once (E8, issue 720). ok false ends the run with code.
func (c *cli) launch(ctx context.Context) ([]string, term.ExitCode, bool) {
	l, ok := c.launchConfig()
	if !ok {
		return nil, term.ExitFailure, false
	}
	q, lookErr := c.chooser()
	if lookErr != nil && !errors.Is(lookErr, errNoPicker) {
		return nil, c.fail("%v", lookErr), false
	}
	if q == nil {
		c.err.f("Note: neither 'gum' nor 'fzf' is installed — TUI unavailable.\n")
		c.err.f("  Starting default FTP-server mode (no copy): the configured launch (%s)\n", l.summary())
		c.err.f("  starts only after a confirm. Run 'ftp-camera --help' for the full flag list, or install gum/fzf.\n")
		return nil, term.ExitOK, true
	}
	start := launchStartRow(l.mode, l.hotspotWord(), l.viewerWord())
	got, err := q(ctx, ui.Here(launchCrumb), launchHeader, start, []string{start, launchCancelRow}, "20%")
	if err == nil && got == launchCancelRow {
		err = ui.ErrCancelled
	}
	switch {
	case errors.Is(err, ui.ErrCancelled), errors.Is(err, ui.ErrLeave):
		c.err.f("Cancelled.\n")
		return nil, term.ExitCancelled, false
	case err != nil:
		return nil, c.fail("the launcher could not ask: %v", err), false
	}
	return l.flags(), term.ExitOK, true
}

// chooser is gum when installed, else fzf, else errNoPicker (E8, D4). A picker that could not be
// looked for is its own error, never an absent one.
func (c *cli) chooser() (ask, error) {
	haveGum, err := c.onPath("gum")
	if err != nil {
		return nil, err
	}
	if haveGum {
		g := &ui.Gum{Runner: c.env.Runner, Stdin: c.env.Stdin, Stderr: c.env.Stderr, Plain: !c.t.ColourOn(c.env.Stderr)}
		return func(ctx context.Context, h ui.Heading, header, selected string, rows []string, _ string) (string, error) {
			return g.Choose(ctx, h, header, selected, rows)
		}, nil
	}
	haveFzf, err := c.onPath("fzf")
	if err != nil {
		return nil, err
	}
	if haveFzf {
		p := &ui.Picker{Runner: c.env.Runner, Stderr: c.env.Stderr}
		return func(ctx context.Context, h ui.Heading, header, _ string, rows []string, height string) (string, error) {
			got, err := p.Choose(ctx, h, ui.ChooseSpec{Prompt: "> ", Header: header, Height: height, Rows: rows})
			if err != nil {
				return "", err
			}
			if len(got) == 0 || strings.TrimSpace(got[0]) == "" {
				return "", ui.ErrLeave
			}
			return got[0], nil
		}, nil
	}
	return nil, errNoPicker
}

// errNoPicker is a launcher with neither gum nor fzf installed (both looked for and absent).
var errNoPicker = errors.New("neither gum nor fzf is installed")
