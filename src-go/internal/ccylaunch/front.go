// Package ccylaunch is the Go front of the ccy launcher (Plan 00191 Task 4.5, phase 2 of
// ASSESS-ccy-launcher.md; decisions D1 to D3). The play installs it as
// /var/local/claude-yolo/claude-yolo and the bash launcher beside it as claude-yolo.bash, with
// lib/ as before. The front answers a few flags itself and hands every other run to the bash
// launcher, which is the strangler: the bash keeps working and is one exec away for the whole
// port.
//
// Intended behaviour, each held by a test:
//
//   - F1. `--version` or `-v` as the first argument prints `ccy version <V>` and
//     `Hash: <H>`: V is the version the build was given (-X main.Version, from the bash
//     launcher's CCY_VERSION), H the bash launcher's integrity hash (IntegrityHash), so a Quick
//     Launch file the bash wrote holds the hash the front prints. Further arguments are ignored,
//     as the bash ignored them.
//   - F2. Every other run is the bash launcher's: claude-yolo.bash in the front's own directory
//     is exec'd (no shell) with the arguments and the environment as given, plus
//     CCY_LAUNCHER_FRONT naming the front's own path (Self, os.Executable). The bash launcher
//     re-runs and records that path (a tmux pane, a restart, a session record), so a restore
//     runs the front; it unsets the variable before it starts anything, and run directly it
//     names itself.
//   - F3. CCY_LEGACY set to anything but empty or 0 sends every run to the bash launcher,
//     the handled flags too: the way back while the port runs (assessment section 10).
//   - F4. The front answers a flag only where the bash launcher would reach its own answer the
//     way the front models it; anywhere else it hands over, and the bash prints what it prints
//     (an error, as a rule). So it hands over when: CCY_GH_TOKEN_HANDOFF is set (the bash takes
//     that file before anything); BASH_ENV, ENV, SHELLOPTS, BASHOPTS, POSIXLY_CORRECT or
//     GREP_OPTIONS is set, or a function is exported (BASH_FUNC_*), any of which changes what
//     the bash runs; CCY_CONTAINER_ENGINE names neither podman nor docker, or the engine or a
//     tool the bash runs first is not on PATH; the bash launcher or a library it loads
//     (CCY_LIBS, read from the launcher, common-pure and launcher-path) is missing or unreadable, its text
//     holds a NUL or is not UTF-8, or it has no CCY_VERSION or CCY_LIBS line; lib/ holds no
//     .bash file; an override of lib/host-paths.bash is one ccy_host_dir refuses; or
//     lib/container-limits.bash refuses the limits (limits.go: CCY_PIDS_LIMIT or CCY_MEMORY_MAX
//     refused, a slice with no MemoryMax, the agents slice not installed), which the bash
//     refuses before it answers any flag, or warns of (a memory cap under the floor or over the
//     RAM, Limits.Warning), which the bash prints before it answers.
//   - F5. Where the bash would answer, the front does: either engine, an empty variable, an
//     override the library accepts.
//   - F6. A front whose version is not the bash launcher's CCY_VERSION is half of two
//     checkouts: the handled flags refuse (exit 1), naming both versions, the launcher's path and
//     the play that installs both; so does a front built without its version.
//   - F7. A hand-over that cannot exec (the bash launcher missing, not executable) fails with
//     exit 1, naming the path, the error and CCY_LEGACY; it never does nothing.
//   - F8. `--help` or `-h` prints the bash launcher's help text (help.txt, held to the
//     launcher's by a test), then asks the engine for the image (engine E10): an engine that
//     ran and said no, how to build it; one that could not run, that and its error; present,
//     claude --help from the image (its container under the limit set the library settles:
//     ccylimits.Limits.Run), or the engine's own words when that fails ("no
//     output" and the run's failure when it said none). Exit 0, as the bash.
//   - F9. Output that could not be written is exit 1.
//   - F10. `--list-tokens` as the only argument prints the token pool as the bash's list_tokens
//     does (tokens.List), but in the front's own order and colour (D1 to D5); exit 1 for an
//     empty pool. It hands over only where a file could mean something else to the bash
//     (poolWhy: an entry that is not a regular file, a name the bash dates otherwise, T1), and,
//     for this flag and every later one, to a bash of another version (F6 refuses only
//     --version and --help).
//   - F11. `--token-usage` first, with nothing after it but `--json`, prints every token's usage
//     (tokenusage.go): the token menu's coloured bars, or one JSON document (the one
//     _wsi-claude-token parses); exit 0 when any token's usage was read, 1 when none was, 64 for
//     another option. It is the front's own flag, as F14 is: only CCY_LEGACY hands it over (and
//     the bash refuses it). A token a launch could use is asked of the API once, by curl with the
//     token fed on its stdin (execx.Feed), unless the cache holds a fresh answer from that very
//     file; the answer is cached in the format and with the TTL the token menu uses, so either
//     reads the other's. What it cannot read as it should is refused with exit 1 and one stderr
//     line naming it, before anything is printed or written: poolWhy's reasons, an undated file,
//     a setting outside printable ASCII, a TTL that is not a whole number, an unreadable token or
//     one holding a NUL, a token curl's argv would hold (a setting holds it, or it is junk such
//     as `on` that a fixed argument or the start of a temporary name holds: execx refuses to
//     send it), a cache that is not a directory or an entry that is not a regular file or not
//     printable ASCII. The bars are colour only on a terminal without NO_COLOR (D10's rule).
//   - F12. `--prevent` alone, and `--export-token NAME`, run first what the bash runs in the
//     checkout before them (inrepo.go): the .gitignore of .claude/ccy written when it lacks its
//     ignore-everything line, its two exceptions appended, the tracked ccy.env.local.dist
//     template kept at this version's text (a newer ccy's left as it is), a ccy.env.local whose
//     based-on line is missing or older warned of, and the token directories made 0700, with the
//     bash's words, files and texts (the texts held to the library by a test). It hands over
//     wherever the bash's prelude would ask, refuse or read otherwise: not at a repository's
//     root, a restart's mark, CCY_MAX_AGE or a carried deadline set, HOME not a clean absolute
//     path, an entry of .claude/ccy, the checkout or the token store that is not the kind of file
//     the bash expects, holds a NUL or a version number too long for its arithmetic, old session
//     directories, an allowed-hostnames file (a hostname check, or --prevent's "already
//     disabled"), a custom Dockerfile, or git unable to list, or listing a tracked file under
//     .claude/ccy that the bash refuses. --prevent then appends never to allowed-hostnames.
//   - F13. `--export-token NAME` (the interactive export, with no name, stays the bash's: it is a
//     read loop) prints the import script of the name's latest file, the token in it because
//     printing it is the flag's purpose (exportBody, held to the library by a test); the token
//     reaches no argv, environment or log. On a terminal the script is shown on the alternate
//     screen (term.SecretScreen) and cleared on Enter, so the token stays in no scrollback
//     (issue 255); redirected or piped it is written plainly. Not found, expired, empty or holding a quote is the
//     bash's error and exit 1, the pool listed after "not found". It hands over for a name outside
//     the token grammar, a file the bash's glob of the name matches that is not one of the name's
//     dated files, or a chosen token unreadable or holding a NUL.
//   - F14. `--build-lock` alone (buildlock.go, Plan 00216) reports the image builds in progress
//     from the locks lib/image-build-lock.bash takes, and offers to stop each live one. It is
//     the front's own flag: the bash has none, so only CCY_LEGACY hands it over (and the bash
//     refuses it), and another argument is exit 64. A record in a lock nothing holds is stale,
//     said so and ignored; a held lock is offered only when its record's pid is a running
//     process that started before the build began (else stale, or not written yet: nothing
//     to stop). On yes ([y/N] on stderr, through ui.Lines) the holder and every process under
//     it get SIGTERM, holder first; still held after 10 s, SIGKILL; still held after 5 s more,
//     exit 1 naming it. No live build, or a no, is exit 0; the input ending, exit 130.
//   - F15. _ccy-token-usable (usable.go; its own command, which the bash launcher runs for the
//     token it is about to launch on and for each row of its token chooser) answers whether a
//     session may start on a token: TokenUsability, the one function a launch screen asks.
//     `_ccy-token-usable [--] FILE` reads the token's usage with --token-usage's reader (the
//     cache when it holds a fresh answer from that very file, else one small API call, the cost
//     F11 states), and a 5-hour or 7-day utilisation at or past 100% whose reset is still ahead
//     is used up: exit 3, one stderr line naming the token by its name (never its value), each
//     used-up window, the clock time it clears and the time to go ("7-day limit used up; clears
//     Fri 20:53, in 3d 8h"); on a terminal without NO_COLOR (D10's rule) that line is a
//     banner, bold bright white on red (`ESC[1;97;41m`), with a red line above and below,
//     each filled to its end with `ESC[K`. Usage left is exit 0 and silent. Usage that cannot be read (turned
//     off, offline, a refused or limitless answer, a file that is not a name's launch file in
//     the pool: a later file of a name, or a path outside it) is exit 0 with one stderr line saying it could not be checked and why: it
//     fails open on unknown because the reading is only a forecast of a refusal the API makes
//     itself at the first request, and blocking every launch while offline or while the API
//     withholds its headers would stop work that the API would allow; it is explicit on known
//     exhaustion because then the API's refusal is certain until the reset. A fault of this machine
//     (a CCY_USAGE_* setting the reader refuses, a cache it cannot write, no curl) is exit 1
//     naming it; a pool file or cache entry the reader refuses is unknown usage (one odd file
//     must not block every token): fail fast, not a forecast. `--mark` reads the
//     cache only, however old (no API call: the chooser lists every token and must not spend
//     quota on each), and prints the used-up mark on stdout ("   ✗ no usage left: ...", led
//     by three spaces because the chooser prints it straight after the token's row), nothing
//     otherwise; exit 0. Anything but `[--mark] [--] FILE` is exit 64.
//   - F16. `--read-launch-config CHECKOUT attended|unattended`, `--write-launch-config CHECKOUT`
//     and `--launch-network CHECKOUT [--forget NETWORK]` (launchconfig.go) are the bash
//     launcher's only way to its saved launch configuration, through internal/checkoutpin: read
//     strictly and handed back one KEY<TAB>value line per key, a launch nobody attends taking
//     only content the launcher wrote or a person approved; a file that cannot be read or is
//     malformed is exit 1, its path and cause on stderr, and is never changed. Answered under
//     CCY_LEGACY too: the bash asks them.
//   - F17. `--check-token ENGINE IMAGE` (checktoken.go) asks the API, from inside the image,
//     whether it accepts the token in CLAUDE_CODE_OAUTH_TOKEN: exit 0 accepted, 3 refused (the
//     one case for token recovery), 1 a check that could not be made, its cause on stderr and
//     never read as an invalid token. Answered under CCY_LEGACY too: the bash asks it.
//   - F18. `--check-network ENGINE NETWORK` (netcheck.go) runs the launcher's network probe:
//     exit 0 the internet reached, 4 the probe ran and reached nothing (wget's words on
//     stderr), 1 the probe could not be run (the engine's or the pull's cause), never read as
//     the network's fault. Answered under CCY_LEGACY too: the bash asks it.
//   - F19. `--claude-versions ENGINE IMAGE` (netcheck.go) prints "INSTALLED LATEST", the
//     Claude Code version in the image and the npm registry's latest; exit 1 with the cause
//     (the image's run, the registry's reach or answer) when either could not be read. Answered
//     under CCY_LEGACY too: the bash asks it.
//   - F17-F19 run their container under the limit set the library settles (limits.go,
//     internal/ccylimits, engine E14); limits it refuses run nothing and are exit 1, saying why
//     (the variable refused, the machine too small, the slice and the play that installs it).
//   - F20-F22. `--list-containers ENGINE [--all] [FILTER...]`, `--stop-containers ENGINE
//     NAME...` and `--remove-network ENGINE NETWORK` (containers.go): a listing that failed is
//     exit 1 with its cause, never "no containers"; a stop or removal that failed is "already
//     gone" (F22: exit 5) only when the engine's store no longer has the object, else exit 1
//     with the engine's words. Answered under CCY_LEGACY too: the bash asks them.
//   - F23. `--stop SESSION... [--no-compact] [--retire]` (stop.go, Plan 00191 Task 4.12) closes each named
//     session on ccy's tmux server as a person would, through sessclose: /compact, its
//     completion waited for, then /exit (only /exit with --no-compact). A turn is never
//     interrupted: one seen running is given up to sessclose's turn bound (300 s) from the start
//     of the wait, a prompt never seen busy its prompt bound (30 s); a session still not ready at
//     its bound, or still running 60 s after /exit, is stopped (its tmux session killed), a
//     compaction past 600 s left running. Every name is checked
//     against the server first, so one that is not there closes nothing (exit 1); no name or
//     another option is exit 64. One line per session on stderr; exit 0 only when every one
//     exited or was stopped, 1 when any failed (a compaction that did not complete leaves its
//     session running). It is the front's own flag: only CCY_LEGACY hands it over (and the
//     bash refuses it).
//   - F24. `--secret-screen` (secretscreen.go, issue #261) copies stdin, which holds a secret,
//     to stdout through term.SecretScreen: on a terminal the alternate screen, entered at once
//     so a child's live output stays usable, and left once Enter is read from the terminal
//     (exit 1 when none can be read, the screen left all the same); not a terminal, the text
//     byte for byte. Any argument is exit 64. Answered under CCY_LEGACY too: the bash's token
//     flows pipe a token through it.
//   - F25 and F26 (checkoutfiles.go, checkoutop.go): the checkout files the bash reads, writes,
//     binds and removes, each through an os.Root of the checkout.
//   - F27 (compactwindow.go): `--compact-window CHECKOUT`, the auto-compact window entry the
//     bash passes into the container, or none when the project's own setting is to apply.
//   - F28 (networkpolicyfile.go): `--network-policy-file` alone prints this checkout's network
//     policy file on the host (netpolicy.HostFile of HOME and the directory the run starts
//     in), exit 0; another argument is exit 64, no HOME exit 1. It is the front's own flag:
//     only CCY_LEGACY hands it over (and the bash refuses it).
//
// Intended divergences from the bash, where it only replicated incidental behaviour that the
// goldens (C locale, UTC, a pinned clock) do not exercise; each goes when the bash retires:
//
//   - D1. The pool is listed in byte order whatever the locale; the bash's glob sorts by the
//     collation, so under en_GB.UTF-8 `Work` and `work-2` can come in another order. Display
//     only: two files of one name differ only in their date digits, which every collation
//     orders alike, so the file a name launches with is the same.
//   - D2. The expiry is coloured only when stdout is a terminal and NO_COLOR is unset (T3); the
//     bash colours whatever stdout is. The harness allows exactly this, by name, in the
//     list-tokens scenarios (colourAllowance in difftest).
//   - D3. The expiry colour counts calendar days (tokens.DaysLeft); the bash counts the seconds
//     between two local midnights and truncates, so on a day the clocks change a date on a
//     colour boundary (15 days, 1 day) can be coloured one band otherwise.
//   - D4. The local zone is Go's reading of TZ (an unknown zone is UTC; ZONEINFO, not TZDIR);
//     the bash's date is glibc's. It changes only the printed zone of a reset, an export's
//     `Generated:` time and D3's count.
//   - D5. The listing's `File:` lines are printed as filepath.Join makes them (a doubled or
//     trailing slash in HOME cleaned), where the bash prints them as built; its `Token
//     storage:` line, and every other path, is printed as built, as the bash prints it.
//   - D6. curl dumps its headers and body into os.CreateTemp files, tmp.<digits> in TMPDIR
//     (else /tmp), not mktemp's tmp.<ten letters>; a TMPDIR that cannot hold one fails the run
//     (exit 1, naming the error) where mktemp complains and curl writes nowhere.
//   - D7. A fraction is printed as x*100 to two places, trailing noughts dropped; the bash
//     rounds to four places in awk first, so a value on a rounding boundary can differ in its
//     last digit.
//   - D8. Reset times and CCY_USAGE_TTL are read as decimal; the bash's arithmetic reads a
//     leading nought as octal (and 08 as an error), and its date prints a reset past the year
//     9999 otherwise or not at all.
//   - D9. A rate-limit header holding a byte outside printable ASCII is not read (no figure);
//     the bash lower-cases and prints it by the locale.
//   - D10. The prelude's yellow warnings and an error's red `ERROR:` are coloured only when
//     their stream is a terminal and NO_COLOR is unset, as D2 colours the listing; the bash
//     colours whatever the stream. The harness allows exactly this in export-token-missing.
//   - D11. A write the prelude or a flag cannot make (a read-only checkout, a full disk) ends the
//     run with exit 1, naming it; the bash prints its own error, and whether it goes on depends
//     on the step.
//
// The front tells the time by its Clock: the machine's (SystemClock) in the installed program;
// the differential harness's pinned clock only in a build with the difftest tag.
package ccylaunch

import (
	"bytes"
	"context"
	_ "embed" // the help text
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/ccylimits"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/engine"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/sessclose"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/stdinread"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// BashName is the bash launcher's name beside the front.
const BashName = "claude-yolo.bash"

// LegacyEnv is the variable that sends every run to the bash launcher (F3).
const LegacyEnv = "CCY_LEGACY"

// FrontEnv is the variable a hand-over names the front in (F2): the bash launcher re-runs and
// records that path, and unsets the variable before it starts anything.
const FrontEnv = "CCY_LAUNCHER_FRONT"

const (
	imageName    = "claude-yolo:latest"
	handoffEnv   = "CCY_GH_TOKEN_HANDOFF"
	funcEnvStart = "BASH_FUNC_"
)

//go:embed help.txt
var helpText string

// shellEnv are the variables that change what bash or the tools it runs first do. GLOBSORT
// (bash 5.3, which Fedora 44 ships) reorders a glob, and so which file of a name is first.
var shellEnv = []string{"BASH_ENV", "ENV", "SHELLOPTS", "BASHOPTS", "POSIXLY_CORRECT", "GREP_OPTIONS", "GLOBSORT"}

// bashTools are the programs the bash launcher runs before it answers --version or --help:
// dirname for its own directory, and the hash and library count. realpath is added when an
// override is set.
var bashTools = []string{"dirname", "find", "grep", "sort", "xargs", "cat", "md5sum", "cut", "wc"}

var (
	versionLine = regexp.MustCompile(`(?m)^CCY_VERSION="([^"]+)"`)
	libsLine    = regexp.MustCompile(`(?m)^CCY_LIBS=\(([a-z0-9 -]+)\)$`)
)

// extraLibs are loaded by a library rather than by the launcher: common.bash sources
// common-pure.bash, and token-handoff.bash sources launcher-path.bash.
var extraLibs = []string{"common-pure", "launcher-path"}

// Front is one run of the claude-yolo program.
type Front struct {
	Version  string   // the version the build was given, -X main.Version
	Self     string   // this program's path: the bash launcher is beside it
	Args     []string // the arguments after the program's name
	Environ  []string // the environment, KEY=VALUE, handed to the bash as it is
	LookPath func(string) (string, error)
	Runner   execx.Runner
	Execer   execx.Execer
	Stdout   io.Writer
	Stderr   io.Writer
	Clock    Clock  // the time it answers by; the system's when nil
	Dir      string // the directory the run starts in, the checkout's root; the process's own when ""
	// IsTerminal reports whether a stream is a terminal (the listing's colour, T3);
	// term.FileIsTerminal when nil.
	IsTerminal func(any) bool
	// CreateTemp makes a temporary file (curl's dumped headers and body, D6); os.CreateTemp
	// when nil.
	CreateTemp func(dir, pattern string) (*os.File, error)
	// Stdin is where --build-lock reads its answer (F14), --export-token the Enter that clears
	// the token (F13) and --secret-screen its text (F24); no input when nil.
	Stdin io.Reader
	// InputClock times the wait for an answer piped on Stdin, given up on once nothing has
	// arrived for stdinread.PipedGiveUp (issue 260); the real clock when nil.
	InputClock stdinread.Clock
	// OpenTTY opens the terminal --secret-screen reads its Enter from (F24); /dev/tty when nil.
	OpenTTY func() (io.ReadCloser, error)
	// ProcRoot is where processes are looked up (F14); /proc when "".
	ProcRoot string
	// Signal sends a signal to a process (F14); syscall.Kill when nil.
	Signal func(pid int, sig syscall.Signal) error
	// Pause waits between looks at a lock being let go (F14) and at a session being closed
	// (F23); time.Sleep when nil.
	Pause func(time.Duration)
	// Closer closes the sessions --stop names (F23); sessclose over Runner when nil.
	Closer sessclose.Closing
	// Foreground runs the person's editor on a checkout file's copy (F26 edit); execx.OS when
	// nil.
	Foreground execx.Foregrounder
}

// launcher is what the front read of the bash launcher beside it.
type launcher struct {
	version string
	hash    string
	limits  ccylimits.Limits // the limit set of every container it runs, as the library settles it
}

// Run answers the run or hands it to the bash launcher.
func (f Front) Run(ctx context.Context) term.ExitCode {
	bash := filepath.Join(filepath.Dir(f.Self), BashName)
	if code, own := f.ownFlag(ctx); own {
		return code
	}
	kind, l, flag, why := f.plan(bash)
	if why != "" {
		return f.handOver(bash)
	}
	if flag != flagVersion && flag != flagHelp {
		// F6 for the other flags: the bash beside a front of another version is the one that
		// knows its own answer.
		if f.Version == "" || l.version != f.Version {
			return f.handOver(bash)
		}
		code, why := f.answer(ctx, flag)
		if why != "" {
			return f.handOver(bash)
		}
		return code
	}
	if f.Version == "" {
		return f.fail("ccy: this claude-yolo was built without its version (-X main.Version); re-run play-claude-yolo.yml, or set " + LegacyEnv + "=1 to run the bash launcher")
	}
	if l.version != f.Version {
		return f.fail(fmt.Sprintf("ccy: this claude-yolo is version %s but the bash launcher beside it, %s, is %s: they come from different checkouts. Re-run play-claude-yolo.yml, or set %s=1 to run the bash launcher.",
			f.Version, bash, l.version, LegacyEnv))
	}
	var p term.Printer
	if f.Args[0] == "--version" || f.Args[0] == "-v" {
		p.Print(f.Stdout, "ccy version "+f.Version+"\nHash: "+l.hash+"\n")
	} else {
		f.help(ctx, &p, kind, l.limits)
	}
	if err := p.Err(); err != nil {
		return f.fail("ccy: could not write the answer: " + err.Error())
	}
	return term.ExitOK
}

// ownFlag answers the front's own flags, F11 and F14, which nothing about the bash launcher
// decides: only CCY_LEGACY hands them over. F16 is the bash launcher's own question, answered
// under CCY_LEGACY too, as are the others of bashQuestions. Its exit code, and false for every
// other run.
func (f Front) ownFlag(ctx context.Context) (term.ExitCode, bool) {
	if len(f.Args) > 0 && f.Args[0] == launchConfigFlag {
		return f.launchConfig(ctx), true
	}
	if len(f.Args) > 0 {
		if answer, ok := bashQuestions[f.Args[0]]; ok {
			return answer(f, ctx), true
		}
	}
	if len(f.Args) == 0 || f.legacy() {
		return term.ExitOK, false
	}
	switch f.Args[0] {
	case buildLockFlag:
		return f.buildLock(ctx), true
	case usageFlag:
		return f.tokenUsage(ctx), true
	case stopFlag:
		return f.stopSessions(ctx), true
	case networkPolicyFileFlag:
		return f.networkPolicyFile(), true
	}
	return term.ExitOK, false
}

// bashQuestions are the questions the bash launcher asks the front (F17-F22, F24), answered
// under CCY_LEGACY too.
var bashQuestions = map[string]func(Front, context.Context) term.ExitCode{
	altScreenFlag:      Front.secretScreen,
	checkTokenFlag:     Front.checkToken,
	checkNetworkFlag:   Front.checkNetwork,
	claudeVersionsFlag: Front.claudeVersions,
	listContainersFlag: Front.listContainers,
	stopContainersFlag: Front.stopContainers,
	removeNetworkFlag:  Front.removeNetwork,
	writeConfigFlag:    func(f Front, _ context.Context) term.ExitCode { return f.writeLaunchConfig() },
	launchNetworkFlag:  func(f Front, _ context.Context) term.ExitCode { return f.launchNetwork() },
	envLocalCopyFlag:   func(f Front, _ context.Context) term.ExitCode { return f.envLocalCopy() },
	checkoutFilesFlag:  func(f Front, _ context.Context) term.ExitCode { return f.checkoutFiles() },
	checkoutFileFlag:   func(f Front, _ context.Context) term.ExitCode { return f.checkoutFile() },
	compactWindowFlag:  func(f Front, _ context.Context) term.ExitCode { return f.compactWindow() },
}

// flagKind is the run the front answers itself, or flagNone.
type flagKind int

const (
	flagNone flagKind = iota
	flagVersion
	flagHelp
	flagListTokens
	flagPrevent
	flagExportToken
)

// flagOf is the run the arguments ask for, among those the front answers.
func flagOf(args []string) flagKind {
	if len(args) == 0 {
		return flagNone
	}
	switch args[0] {
	case "--version", "-v":
		return flagVersion
	case "--help", "-h":
		return flagHelp
	case "--list-tokens":
		if len(args) == 1 {
			return flagListTokens
		}
	case "--prevent":
		if len(args) == 1 {
			return flagPrevent
		}
	case "--export-token":
		if len(args) == 2 && args[1] != "--" {
			return flagExportToken
		}
	}
	return flagNone
}

// listTools are the programs the bash's list_tokens runs.
var listTools = []string{"date", "ls", "basename"}

// inRepoTools are the programs the bash's in-repo prelude runs (F12), beyond bashTools.
var inRepoTools = []string{"git", "mkdir", "chmod", "tr", "sed", "awk", "basename"}

// flagTools are the programs the bash launcher runs to answer the flag, beyond bashTools.
var flagTools = map[flagKind][]string{
	flagListTokens:  listTools,
	flagPrevent:     inRepoTools,
	flagExportToken: slices.Concat(inRepoTools, listTools),
}

// answer runs a flag the front answers past --version and --help: its exit code, or why the
// bash should answer it instead. Every hand-over is decided before anything is written or
// printed: once a flag has begun its answer, the front finishes it.
func (f Front) answer(ctx context.Context, flag flagKind) (term.ExitCode, string) {
	switch flag {
	case flagListTokens:
		return f.listTokens()
	case flagPrevent:
		return f.prevent(ctx)
	case flagExportToken:
		return f.exportToken(ctx)
	case flagNone, flagVersion, flagHelp:
	}
	return term.ExitFailure, "not a flag the front answers"
}

// plan is the engine and the launcher the front answers with, or why it hands over instead.
func (f Front) plan(bash string) (engine.Kind, launcher, flagKind, string) {
	if f.legacy() {
		return "", launcher{}, flagNone, LegacyEnv
	}
	flag := flagOf(f.Args)
	if flag == flagNone {
		return "", launcher{}, flagNone, "not a flag the front answers"
	}
	if why := f.shellChanged(); why != "" {
		return "", launcher{}, flag, why
	}
	kind, why := f.engine()
	if why == "" {
		why = f.toolsMissing(flag)
	}
	if why != "" {
		return "", launcher{}, flag, why
	}
	for _, d := range hostDirs {
		ok, err := hostDirOK(f.getenv(d.env), d.def, d.absentOK)
		if err != nil {
			return "", launcher{}, flag, d.env + " could not be checked: " + err.Error()
		}
		if !ok {
			return "", launcher{}, flag, d.env + " is refused by the library"
		}
	}
	limits, why := f.limits()
	if why != "" {
		return "", launcher{}, flag, "the library refuses the limits: " + why
	}
	if limits.Warning != "" {
		return "", launcher{}, flag, "the library warns of the limits, which the bash prints: " + limits.Warning
	}
	l, why := readLauncher(bash)
	l.limits = limits
	return kind, l, flag, why
}

// shellChanged names what would make the bash run other than as modelled.
func (f Front) shellChanged() string {
	if f.getenv(handoffEnv) != "" {
		return handoffEnv
	}
	for _, name := range shellEnv {
		if f.getenv(name) != "" {
			return name
		}
	}
	for _, kv := range f.Environ {
		if strings.HasPrefix(kv, funcEnvStart) {
			return "an exported function"
		}
	}
	return ""
}

// engine is the engine common.bash would choose and find.
func (f Front) engine() (engine.Kind, string) {
	kind := engine.Podman
	if v := f.getenv(engine.EnvName); v != "" {
		kind = engine.Kind(v)
	}
	if kind != engine.Podman && kind != engine.Docker {
		return "", engine.EnvName + " names no engine ccy drives"
	}
	if _, err := f.LookPath(string(kind)); err != nil {
		return "", string(kind) + " is not on PATH"
	}
	return kind, ""
}

func (f Front) toolsMissing(flag flagKind) string {
	tools := slices.Concat(bashTools, flagTools[flag])
	if slices.ContainsFunc(hostDirs, func(d hostDir) bool { return f.getenv(d.env) != "" }) {
		tools = append(slices.Clone(tools), "realpath")
	}
	for _, tool := range tools {
		if _, err := f.LookPath(tool); err != nil {
			return tool + " is not on PATH"
		}
	}
	return ""
}

// readLauncher reads the bash launcher's version and hash, or why it cannot be modelled.
func readLauncher(bash string) (launcher, string) {
	text, err := os.ReadFile(bash)
	if err != nil {
		return launcher{}, err.Error()
	}
	if !utf8.Valid(text) || bytes.IndexByte(text, 0) >= 0 {
		return launcher{}, "the launcher's text is not plain UTF-8"
	}
	version := versionLine.FindSubmatch(text)
	libs := libsLine.FindSubmatch(text)
	if version == nil || libs == nil {
		return launcher{}, "the launcher has no CCY_VERSION or CCY_LIBS line"
	}
	libDir := filepath.Join(filepath.Dir(bash), "lib")
	for _, lib := range slices.Concat(strings.Fields(string(libs[1])), extraLibs) {
		info, statErr := os.Stat(filepath.Join(libDir, lib+".bash"))
		if statErr != nil && !errors.Is(statErr, fs.ErrNotExist) {
			return launcher{}, "library " + lib + " cannot be looked at: " + statErr.Error()
		}
		if statErr != nil || !info.Mode().IsRegular() {
			return launcher{}, "library " + lib + " is missing"
		}
	}
	hash, count, err := IntegrityHash(text, libDir)
	if err != nil {
		return launcher{}, err.Error()
	}
	if count == 0 {
		return launcher{}, "lib/ holds no library"
	}
	return launcher{version: string(version[1]), hash: hash}, ""
}

// help is F8.
func (f Front) help(ctx context.Context, p *term.Printer, kind engine.Kind, lim ccylimits.Limits) {
	p.Print(f.Stdout, helpText)
	eng, err := engine.New(kind, f.Runner)
	if err == nil {
		err = eng.Inspect(ctx, imageName)
	}
	if err != nil {
		p.Print(f.Stdout, helpRule+"Claude Code Help:\n"+helpRule+"\n")
		if !execx.ExitedNonZero(err) {
			p.Print(f.Stdout, "Could not ask "+string(kind)+" whether the image is built: "+err.Error()+"\n")
			return
		}
		p.Print(f.Stdout, "Container image not built yet. Run 'ccy --rebuild' first to build the container,\n"+
			"then run 'ccy --help' again to see Claude Code options.\n")
		return
	}
	p.Print(f.Stdout, helpRule+"Claude Code Help (from container):\n"+helpRule+"\n")
	out, err := eng.ClaudeHelp(ctx, imageName, lim)
	// As a shell's $(...) gives it: NUL bytes dropped, trailing newlines removed.
	out = strings.TrimRight(strings.ReplaceAll(out, "\x00", ""), "\n")
	if err == nil {
		p.Print(f.Stdout, out+"\n")
		return
	}
	if out == "" {
		out = "no output (" + err.Error() + ")"
	}
	p.Print(f.Stdout, "Note: the image exists, but 'claude --help' would not run inside it.\n  "+string(kind)+" said: "+out+"\n")
}

const helpRule = "════════════════════════════════════════════════════════════════════════════════\n"

// handOver is F2 and F7: the bash launcher, in place of this process.
func (f Front) handOver(bash string) term.ExitCode {
	err := f.Execer.Exec(execx.Cmd{Name: bash, Args: f.Args, Env: []string{FrontEnv + "=" + f.Self}})
	if err == nil {
		// Only a test's Execer returns from a successful exec.
		return term.ExitOK
	}
	return f.fail(fmt.Sprintf("ccy: cannot run the bash launcher %s: %v. Re-run play-claude-yolo.yml to install it (%s=1 runs it too, once it is there).", bash, err, LegacyEnv))
}

func (f Front) fail(msg string) term.ExitCode {
	var p term.Printer
	p.Print(f.Stderr, msg+"\n")
	return term.ExitFailure
}

// legacy is F3: CCY_LEGACY set to anything but empty or 0.
func (f Front) legacy() bool {
	v := f.getenv(LegacyEnv)
	return v != "" && v != "0"
}

// getenv is the first value of name in the environment, as getenv(3) reads it.
func (f Front) getenv(name string) string {
	for _, kv := range f.Environ {
		if value, ok := strings.CutPrefix(kv, name+"="); ok {
			return value
		}
	}
	return ""
}
