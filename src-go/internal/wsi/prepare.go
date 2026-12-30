package wsi

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

// The session types the clipboard tools serve, and the programs more than one file names.
const (
	sessionWayland = "wayland"
	sessionX11     = "x11"
	soxBin         = "sox"
	soxiBin        = "soxi"
	curlBin        = "curl"
	recorderBin    = "pw-record"
	xselBin        = "xsel"
	wlCopyBin      = "wl-copy"
)

const (
	transcriber = "faster-whisper-transcribe"
	minFreeKB   = 10240
	resolverTag = "_wsi-resolve-model: "
)

var wholeSeconds = regexp.MustCompile(`^[0-9]+$`)

// maxStopGrace is the largest stop-grace-seconds the extension's schema allows (its range is
// 0 to 30); a larger answer is not the setting.
const maxStopGrace = 30

const banner = `┌─────────────────────────────────────────────────────────────────┐
│  WSI - Whisper Speech Input v2.0 (Enhanced)                    │
│  Speech-to-text orchestrator for GNOME extension               │
└─────────────────────────────────────────────────────────────────┘`

// probeServer is W4.
func (r *run) probeServer(ctx context.Context) error {
	if r.o.server == "" {
		return nil
	}
	var stdout bytes.Buffer
	_, err := r.env.Runner.Run(ctx, execx.Cmd{
		Name: curlBin, Args: []string{"-s", "-o", "/dev/null", "-w", "%{http_code}", r.o.server}, Stdout: &stdout,
	})
	code := strings.TrimSpace(stdout.String())
	if !strings.HasPrefix(code, "2") {
		if code == "" {
			code = "connection failed"
		}
		return r.fail(ctx, "Can't connect to whisper.cpp server at "+r.o.server+" (HTTP: "+code+")"+errSuffix(err))
	}
	if err != nil {
		r.log.say("[WSI] The whisper.cpp server answered HTTP " + code + ", but its check failed: " + err.Error())
	}
	r.log.debug("Using whisper.cpp server: " + r.o.server + " (HTTP " + code + ")")
	return nil
}

func errSuffix(err error) string {
	if err == nil {
		return ""
	}
	return "; " + err.Error()
}

// onPath says whether name is installed: false with no error only when the lookup found it
// absent; a lookup that could not be made (a PATH entry that cannot be looked at) is an error,
// never "not installed".
func (r *run) onPath(name string) (bool, error) {
	_, err := r.env.LookPath(name)
	switch {
	case err == nil:
		return true, nil
	case errors.Is(err, exec.ErrNotFound):
		return false, nil
	}
	return false, fmt.Errorf("could not look for %s: %w", name, err)
}

// missing is the preflight's one question: is name absent? A failed look fails the step.
func (r *run) missing(ctx context.Context, name string) (bool, error) {
	found, err := r.onPath(name)
	if err != nil {
		return false, r.fail(ctx, err.Error())
	}
	return !found, nil
}

// dep is one tool the debug check looks for.
type dep struct{ cmd, pkg, purpose string }

// debugChecks is W11.
func (r *run) debugChecks(ctx context.Context) error {
	if !r.o.debug {
		return nil
	}
	r.log.say(banner)
	r.printConfig()
	r.log.say("")
	r.log.debug("Checking dependencies...")
	deps := []dep{
		{recorderBin, "pipewire", "Audio recording (PipeWire)"},
		{soxBin, soxBin, "Audio resampling"},
		{soxiBin, soxBin, "Audio file info"},
		{curlBin, curlBin, "HTTP requests to whisper.cpp server"},
	}
	paste := dep{ydotoolBin, ydotoolBin, "Auto-paste (Wayland/X11)"}
	failed := 0
	switch r.session {
	case sessionWayland:
		deps = append(deps, dep{wlCopyBin, "wl-clipboard", "Clipboard management (Wayland)"},
			dep{wlPasteBin, "wl-clipboard", "Clipboard read-back before a paste (Wayland)"}, paste)
	case sessionX11:
		deps = append(deps, dep{xselBin, xselBin, "Clipboard management (X11)"}, paste)
	default:
		r.log.errorLine("Unknown window manager: " + r.session)
		failed++
	}
	deps = append(deps, dep{transcriber, "faster-whisper", "Speech transcription"})
	failed += r.missingDeps(deps)
	if !r.env.Writable(r.env.TempDir) {
		r.log.errorLine("  Temp directory: " + r.env.TempDir + " (not writable)")
		failed++
	}
	if failed > 0 {
		return r.fail(ctx, fmt.Sprintf("Dependency check failed: %d errors found", failed))
	}
	r.log.debug("All dependencies satisfied")
	r.log.say("")
	r.log.info("Starting speech recording with full debugging...")
	return nil
}

// missingDeps names each missing tool with its purpose and package, and counts them.
func (r *run) missingDeps(deps []dep) int {
	missing := 0
	for _, d := range deps {
		path, err := r.env.LookPath(d.cmd)
		if err == nil {
			r.log.debug("  " + d.cmd + ": " + path)
			continue
		}
		if errors.Is(err, exec.ErrNotFound) {
			r.log.errorLine("  " + d.cmd + ": NOT FOUND")
		} else {
			r.log.errorLine("  " + d.cmd + ": could not look: " + err.Error())
		}
		r.log.errorLine("    Purpose: " + d.purpose)
		hint := "sudo dnf install " + d.pkg
		if d.cmd == transcriber {
			hint = "pip install --user faster-whisper"
		}
		r.log.errorLine("    Install: " + hint)
		missing++
	}
	return missing
}

func (r *run) printConfig() {
	mode := "PRIMARY"
	if r.o.clipboard {
		mode = "CLIPBOARD"
	}
	if r.o.autoPaste {
		mode = "AUTO-PASTE"
	}
	path, err := r.env.LookPath(transcriber)
	if err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			path = "NOT FOUND"
		} else {
			path = "could not look: " + err.Error()
		}
	}
	r.log.say("Configuration:\n" +
		"  Temp directory:     " + r.env.TempDir + "\n" +
		"  Temp audio file:    " + r.wav + "\n" +
		"  Whisperfile:        " + transcriber + " (" + path + ")\n" +
		"  Paste mode:         " + mode + "\n" +
		"  Window manager:     " + r.session + "\n" +
		"  Log file:           " + r.log.file)
}

// preflight is W12 and W13.
func (r *run) preflight(ctx context.Context) error {
	r.log.debug("Running preflight sanity checks...")
	for _, c := range [][2]string{{recorderBin, "pipewire"}, {soxBin, soxBin}, {soxiBin, soxBin}} {
		absent, err := r.missing(ctx, c[0])
		if err != nil {
			return err
		}
		if absent {
			return r.failWithHint(ctx, "Required command not found: "+c[0], "Install with: sudo dnf install "+c[1])
		}
	}
	if r.o.server == "" {
		absent, err := r.missing(ctx, transcriber)
		if err != nil {
			return err
		}
		if absent {
			return r.failWithHint(ctx, "Whisper not found: "+transcriber, "Install with: pip install --user faster-whisper")
		}
	}
	if err := r.pasteTools(ctx); err != nil {
		return err
	}
	if r.o.autoPaste {
		if err := r.loadRules(ctx); err != nil {
			return err
		}
	}
	if !r.env.Writable(r.env.TempDir) {
		return r.fail(ctx, "Temp directory not writable: "+r.env.TempDir)
	}
	free, err := r.env.FreeKB(r.env.TempDir)
	if err != nil {
		return r.fail(ctx, "Cannot read the free space in "+r.env.TempDir+": "+err.Error())
	}
	if free < minFreeKB {
		r.logError(ctx, fmt.Sprintf("Insufficient space in %s (%dKB available, need 10MB)", r.env.TempDir, free))
		r.panel.notifyState(ctx, stateError, "Disk space low - cannot record", "")
		return errFailed
	}
	r.log.debug(fmt.Sprintf("Available space: %dKB", free))
	return r.readGrace(ctx)
}

func (r *run) failWithHint(ctx context.Context, msg, hint string) error {
	err := r.fail(ctx, msg)
	r.log.toFile(hint)
	return err
}

// pasteTools is the half of W12 that depends on how the text is delivered.
func (r *run) pasteTools(ctx context.Context) error {
	if r.o.autoPaste {
		noYdotool, err := r.missing(ctx, ydotoolBin)
		if err != nil {
			return err
		}
		isSocket, lookErr := r.env.IsSocket(r.socket)
		switch {
		case noYdotool:
			return r.failWithHint(ctx, "ydotool not found (required for auto-paste)", "Install with: sudo dnf install ydotool")
		case lookErr != nil:
			return r.failWithHint(ctx, "ydotool socket cannot be looked at: "+r.socket+": "+lookErr.Error(), "ydotool service not running?")
		case !isSocket:
			err := r.failWithHint(ctx, "ydotool socket not found: "+r.socket, "ydotool service not running")
			r.log.toFile("Fix: sudo systemctl restart ydotool")
			return err
		case !r.env.Writable(r.socket):
			return r.failWithHint(ctx, "ydotool socket not writable", "Fix: sudo systemctl restart ydotool")
		}
		return nil
	}
	switch r.session {
	case sessionWayland:
		absent, err := r.missing(ctx, wlCopyBin)
		if err != nil {
			return err
		}
		if absent {
			return r.failWithHint(ctx, "wl-copy not found (required for Wayland clipboard)", "Install with: sudo dnf install wl-clipboard")
		}
	case sessionX11:
		absent, err := r.missing(ctx, xselBin)
		if err != nil {
			return err
		}
		if absent {
			return r.failWithHint(ctx, "xsel not found (required for X11 clipboard)", "Install with: sudo dnf install xsel")
		}
	}
	return nil
}

// sibling runs a helper that lives beside this binary, as the bash ran its siblings; it
// returns the helper's stdout less its trailing newlines and the path it ran.
func (r *run) sibling(ctx context.Context, name string, stderr io.Writer, args ...string) (string, string, error) {
	path := filepath.Join(r.env.BinDir, name)
	var stdout bytes.Buffer
	_, err := r.env.Runner.Run(ctx, execx.Cmd{Name: path, Args: args, Stdout: &stdout, Stderr: stderr})
	return strings.TrimRight(stdout.String(), "\n"), path, err
}

// readGrace is W13.
func (r *run) readGrace(ctx context.Context) error {
	out, path, err := r.sibling(ctx, "_wsi-stop-grace", r.env.Stderr)
	if err == nil && wholeSeconds.MatchString(out) {
		r.grace, err = strconv.Atoi(out)
	}
	why := ""
	switch {
	case err != nil:
		why = err.Error()
	case !wholeSeconds.MatchString(out):
		why = fmt.Sprintf("%s printed %q", path, out)
	}
	if why != "" {
		return r.fail(ctx, "Cannot read the stop grace ("+why+"; re-run play-speech-to-text.yml)")
	}
	if r.grace > maxStopGrace {
		return r.fail(ctx, fmt.Sprintf("The stop grace is %ds, more than the %ds the setting allows (%s; re-run play-speech-to-text.yml)", r.grace, maxStopGrace, path))
	}
	r.log.debug(fmt.Sprintf("Stop grace: %ds", r.grace))
	return nil
}

// systemLanguage is the language of the locale lang names, as the panel computes it.
func systemLanguage(lang string) string {
	if lang == "" {
		lang = "en_GB.UTF-8"
	}
	return strings.SplitN(lang, "_", 2)[0]
}

// chooseModel is W14: the language, then the model, before the microphone opens.
func (r *run) chooseModel(ctx context.Context) error {
	if r.o.server != "" {
		r.log.debug("All preflight checks passed")
		return nil
	}
	if err := r.chooseLanguage(ctx); err != nil {
		return err
	}
	wanted := r.env.Getenv("WHISPER_MODEL")
	if wanted == "" {
		wanted = "auto"
	}
	var said bytes.Buffer
	model, _, err := r.sibling(ctx, "_wsi-resolve-model", &said, "--mode", "batch", "--language", r.language, wanted)
	reason := strings.TrimRight(said.String(), "\n")
	if reason != "" {
		r.log.debug(reason)
	}
	code, ok := exited(err)
	switch {
	case ok && code == 3:
		if i := strings.LastIndex(reason, resolverTag); i >= 0 {
			reason = reason[i+len(resolverTag):]
		}
		return r.fail(ctx, reason)
	case err != nil:
		why := err.Error()
		if !strings.Contains(why, reason) {
			why += ": " + reason
		}
		return r.fail(ctx, "Cannot choose the Whisper model ("+why+")")
	}
	r.model = model
	r.log.debug("Whisper model: " + model)
	r.log.debug("All preflight checks passed")
	return nil
}

// chooseLanguage is --language, else $WHISPER_LANGUAGE (even empty), else the panel's setting.
func (r *run) chooseLanguage(ctx context.Context) error {
	r.language = r.o.language
	if r.language != "" {
		return nil
	}
	if lang, ok := r.env.LookupEnv("WHISPER_LANGUAGE"); ok {
		r.language = lang
		return nil
	}
	setting, _, err := r.sibling(ctx, "_wsi-setting", r.env.Stderr, "language")
	if err != nil {
		return r.fail(ctx, "Cannot read the language setting ("+err.Error()+"; reason above)")
	}
	r.language = setting
	if setting == "system" {
		r.language = systemLanguage(r.env.Getenv("LANG"))
	}
	return nil
}
