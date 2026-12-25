// Package rclonecache is the rclone-cache-status command (Plan 00192 SPEC-rclone-cache-status.md,
// E1-E21): each rclone mount's VFS cache use, from findmnt, the mount processes' arguments in
// /proc and one RC call (vfs/stats through rclonerc, the credential in the child's
// environment), and how much of one directory inside a mount its cache mirror holds.
package rclonecache

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/rclonerc"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/fsx"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

//go:embed usage.txt
var usageText string

const tool = "rclone-cache-status"

// Env is everything a run touches outside its own memory and the directories it walks.
type Env struct {
	Runner           execx.Runner
	Getenv           func(string) string
	Getwd            func() (string, error)
	LookPath         func(string) (string, error)
	Proc             fs.FS
	Stdout           io.Writer
	Stderr           io.Writer
	StdoutIsTerminal bool
}

// NewEnv is the production environment.
func NewEnv() Env {
	return Env{
		Runner: execx.OS{}, Getenv: os.Getenv, Getwd: os.Getwd, LookPath: exec.LookPath,
		Proc: os.DirFS("/proc"), Stdout: os.Stdout, Stderr: os.Stderr,
		StdoutIsTerminal: term.FileIsTerminal(os.Stdout),
	}
}

// App is one rclone-cache-status invocation.
type App struct {
	Env Env
}

// mount is one rclone mount and what its process says about it (E8, E9).
type mount struct {
	name, remotePath, target string
	cacheDir                 string
	rc                       rcAddress
}

// rcAddress is a mount's RC address: neither field is set when it has no --rc.
type rcAddress struct {
	addr    string
	problem string // why the address cannot be decided
}

// run holds one invocation's state.
type run struct {
	env    Env
	rc     *rclonerc.Client
	p      term.Printer
	colour bool
	failed bool
}

// Run is the whole command; it returns the exit code.
func (a App) Run(ctx context.Context, args []string) term.ExitCode {
	env := a.Env
	r := &run{
		env:    env,
		rc:     &rclonerc.Client{Runner: env.Runner, Getenv: env.Getenv, Proc: env.Proc},
		colour: env.StdoutIsTerminal && env.Getenv("NO_COLOR") == "",
	}
	opts, err := parseArgs(args)
	if err != nil {
		r.diagf("%s — see '%s --help'.", err, tool)
		return term.ExitUsage
	}
	if opts.help {
		r.p.Print(env.Stdout, usageText)
		return r.finish()
	}
	if _, err := env.LookPath("rclone"); err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			r.diagf("rclone is not installed; it is installed by play-rclone.yml.")
		} else {
			r.diagf("could not look for rclone: %v", err)
		}
		return term.ExitFailure
	}
	if err := r.report(ctx, opts); err != nil {
		r.diagf("%s", err)
		return term.ExitFailure
	}
	return r.finish()
}

func (r *run) finish() term.ExitCode {
	if err := r.p.Err(); err != nil {
		r.diagf("cannot write the report: %v", err)
		return term.ExitFailure
	}
	if r.failed {
		return term.ExitFailure
	}
	return term.ExitOK
}

// diagf writes one diagnostic line on stderr; one that cannot be written fails the run.
func (r *run) diagf(format string, args ...any) {
	if _, err := fmt.Fprintf(r.env.Stderr, tool+": "+format+"\n", args...); err != nil {
		r.failed = true
	}
}

func (r *run) line(s string) { r.p.Print(r.env.Stdout, s+"\n") }

// paint wraps s in an escape code on a colour terminal (E20).
func (r *run) paint(code, s string) string {
	if !r.colour {
		return s
	}
	return code + s + reset
}

const (
	bold   = "\x1b[1m"
	dim    = "\x1b[2m"
	green  = "\x1b[0;32m"
	yellow = "\x1b[1;33m"
	cyan   = "\x1b[0;36m"
	red    = "\x1b[0;31m"
	reset  = "\x1b[0m"
)

// report is E4-E19 in order: what is asked about, the mounts, the summary and the analysis.
func (r *run) report(ctx context.Context, opts options) error {
	queryPath, filter, err := r.subject(opts)
	if err != nil {
		return err
	}
	mounts, err := r.listMounts(ctx)
	if err != nil {
		return err
	}
	var queryMount *mount
	if queryPath != "" {
		queryMount = containing(mounts, queryPath)
		if queryMount == nil {
			if opts.hasTarget {
				return fmt.Errorf("%s is not inside any rclone mount", queryPath)
			}
			queryPath = "" // the working directory is outside every mount: the whole summary (E5)
		}
	}
	heading := "rclone cache status"
	if opts.label != "" {
		heading += " (" + opts.label + ")"
	}
	r.line(r.paint(bold, "=== "+heading+" ==="))

	var shown []mount
	for _, m := range mounts {
		if filter != "" && m.name != filter || queryMount != nil && m.target != queryMount.target {
			continue
		}
		shown = append(shown, m)
	}
	if len(shown) == 0 {
		r.line(r.paint(yellow, noMountText(filter)))
		return nil
	}
	for _, m := range shown {
		r.describe(ctx, m)
		if queryMount != nil {
			r.directory(m, queryPath)
		}
	}
	return nil
}

// noMountText is E10's line. A query path always has its mount, so only a filter or nothing
// can find none.
func noMountText(filter string) string {
	if filter != "" {
		return "  No rclone mount matching '" + filter + "' found."
	}
	return "  No rclone mounts found."
}

// subject is the query path or the mount name filter (E4, E5). With --no-dir there is no query
// path, so a TARGET is a name.
func (r *run) subject(opts options) (string, string, error) {
	if opts.noDir {
		return "", opts.target, nil
	}
	if opts.hasTarget {
		return r.targetSubject(opts.target)
	}
	cwd, err := r.env.Getwd()
	if err != nil {
		return "", "", fmt.Errorf("cannot read the working directory: %w", err)
	}
	// A working directory that cannot be resolved is still the path the person stands in.
	if resolved, err := filepath.EvalSymlinks(cwd); err == nil {
		cwd = resolved
	}
	return filepath.Clean(cwd), "", nil
}

// targetSubject reads a TARGET: an existing directory is a query path, anything else a name.
func (r *run) targetSubject(target string) (string, string, error) {
	path := target
	if !filepath.IsAbs(path) {
		cwd, err := r.env.Getwd()
		if err != nil {
			return "", "", fmt.Errorf("cannot read the working directory: %w", err)
		}
		path = filepath.Join(cwd, path)
	}
	found, err := isDirectory(path)
	if err != nil {
		return "", "", err
	}
	if !found {
		return "", target, nil
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", "", fmt.Errorf("cannot resolve %s: %w", path, err)
	}
	return resolved, "", nil
}

// isDirectory is whether path is a directory: nothing there (or a file above it) is no, and a
// path that cannot be looked at is the error.
func isDirectory(path string) (bool, error) {
	info, err := os.Stat(path)
	if fsx.Absent(err) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("%s cannot be looked at: %w", path, err)
	}
	return info.IsDir(), nil
}

// containing is the deepest mount whose target is path or above it (E6).
func containing(mounts []mount, path string) *mount {
	var best *mount
	for i := range mounts {
		t := mounts[i].target
		if path == t || strings.HasPrefix(path, strings.TrimSuffix(t, "/")+"/") {
			if best == nil || len(t) > len(best.target) {
				best = &mounts[i]
			}
		}
	}
	return best
}

// listMounts is findmnt's rclone mounts, each with its process's RC address and cache
// directory (E7-E9).
func (r *run) listMounts(ctx context.Context) ([]mount, error) {
	found, err := r.rc.Mounts(ctx)
	if err != nil {
		return nil, err
	}
	mounts := make([]mount, 0, len(found))
	for _, f := range found {
		m := mount{name: f.Name, remotePath: f.RemotePath, target: f.Target}
		if m.rc.addr, err = f.RCAddr(); err != nil {
			m.rc.problem = err.Error()
		}
		m.cacheDir = filepath.Join(r.env.Getenv("HOME"), ".cache", "rclone")
		if dirs := rclonerc.FlagValues(f.Args, "--cache-dir"); len(dirs) > 0 {
			m.cacheDir = dirs[0]
		}
		mounts = append(mounts, m)
	}
	return mounts, nil
}

// describe prints a mount's summary line (E12-E14).
func (r *run) describe(ctx context.Context, m mount) {
	name := "  " + r.paint(cyan, m.name) + "  "
	if m.rc.problem == "" && m.rc.addr == "" {
		r.line(name + r.paint(dim, "(no --rc; cannot query)"))
		return
	}
	s, reason := r.query(ctx, m)
	if reason != "" {
		r.line(name + r.paint(red, "error: "+reason))
		return
	}
	usage := IEC(s.used) + " / ∞"
	if s.max > 0 {
		pct := s.used * 100 / s.max
		colour := green
		if pct >= 95 {
			colour = red
		} else if pct >= 80 {
			colour = yellow
		}
		usage = IEC(s.used) + " / " + IEC(s.max) + " " + r.paint(colour, fmt.Sprintf("(%d%%)", pct))
	}
	line := fmt.Sprintf("%scache: %s · %d files · max-age %s", name, usage, s.files, r.paint(dim, Age(s.maxAgeS)))
	if s.queued > 0 {
		line += fmt.Sprintf(" · queued: %d", s.queued)
	}
	if s.inProgress > 0 {
		line += fmt.Sprintf(" · uploading: %d", s.inProgress)
	}
	if s.errored > 0 {
		line += " · " + r.paint(red, fmt.Sprintf("%d errored", s.errored))
	}
	if s.outOfSpace {
		line += " · " + r.paint(red, "OUT OF SPACE")
	}
	r.line(line)
}

// query asks a mount's RC for vfs/stats; a non-empty reason is why it could not (E12).
func (r *run) query(ctx context.Context, m mount) (stats, string) {
	if m.rc.problem != "" {
		return stats{}, m.rc.problem
	}
	out, err := r.rc.Ask(ctx, m.rc.addr, "vfs/stats")
	if err != nil {
		var rcErr *rclonerc.RCError
		if !errors.As(err, &rcErr) {
			rcErr = &rclonerc.RCError{Reason: "rc unreachable", Detail: err.Error()}
		}
		r.diagf("%s: %s", m.name, rcErr.Detail)
		return stats{}, rcErr.Reason
	}
	s, err := parseStats(out)
	if err != nil {
		r.diagf("%s: vfs/stats: %v", m.name, err)
		return stats{}, "parse failed"
	}
	return s, ""
}

// directory prints the analysis of queryPath against its cache mirror (E16-E19).
func (r *run) directory(m mount, queryPath string) {
	mirror := filepath.Join(m.cacheDir, "vfs", m.name)
	if m.remotePath != "" {
		mirror = filepath.Join(mirror, m.remotePath)
	}
	if rel := strings.TrimPrefix(strings.TrimPrefix(queryPath, m.target), "/"); rel != "" {
		mirror = filepath.Join(mirror, rel)
	}
	r.line("    " + r.paint(dim, "└─ scanning "+queryPath+" ..."))
	cov := analyse(queryPath, mirror)
	r.line("    " + r.paint(dim, "└─ in "+queryPath))
	for _, err := range cov.unreadable {
		r.diagf("cannot read %v", err)
	}
	switch {
	case cov.totalFiles > 0:
		r.counts(m, cov)
	case len(cov.unreadable) == 0:
		r.line("       " + r.paint(dim, "(no files)"))
	}
	if n := len(cov.unreadable); n > 0 {
		r.failed = true
		noun := "entries"
		if n == 1 {
			noun = "entry"
		}
		r.line("       " + r.paint(red, fmt.Sprintf("incomplete: %d %s could not be read", n, noun)))
	}
}

// counts is E18's coverage lines.
func (r *run) counts(m mount, cov coverage) {
	filePct := cov.cachedFiles * 100 / cov.totalFiles
	var sizePct int64
	if cov.totalSize > 0 {
		sizePct = cov.cachedSize * 100 / cov.totalSize
	}
	r.line(fmt.Sprintf("       %d files · %s total", cov.totalFiles, IEC(cov.totalSize)))
	r.line(fmt.Sprintf("       %s:   %d files (%d%%)  ·  %s (%d%%)", r.paint(green, "cached"),
		cov.cachedFiles, filePct, IEC(cov.cachedSize), sizePct))
	r.line(fmt.Sprintf("       %s: %d files (%d%%)  ·  %s (%d%%)", r.paint(yellow, "uncached"),
		cov.totalFiles-cov.cachedFiles, 100-filePct, IEC(cov.totalSize-cov.cachedSize), 100-sizePct))
	if len(cov.top) == 0 {
		return
	}
	r.line("       " + r.paint(dim, "top uncached:"))
	for _, f := range cov.top {
		r.line(fmt.Sprintf("         %8s  %s", IEC(f.size), strings.TrimPrefix(f.path, m.target+"/")))
	}
}
