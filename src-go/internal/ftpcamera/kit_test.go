package ftpcamera

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/stdinread"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
	"github.com/LongTermSupport/lts-agentic-go-kit/ttyecho"
)

// kit is one ftp-camera run on a fake machine: a recording runner that answers every program
// it runs, an upload tree under a temporary directory, a config file path, an environment, a
// PATH, and a clock that moves only when the tool sleeps.
type kit struct {
	t *testing.T
	// echo is the hold on the terminal's echo, nil for none.
	echo     *ttyecho.Hold
	fake     *execx.Fake
	out, err bytes.Buffer
	env      map[string]string
	onPath   map[string]bool
	// lookFail are the programs whose PATH lookup fails for a reason other than "not installed".
	lookFail map[string]error
	base     string
	upload   string
	config   string
	stdin    string
	// pipe, when set, is the run's stdin in place of stdin's text; clock times a wait on it.
	pipe       io.Reader
	stdinClock stdinread.Clock
	proc       fstest.MapFS
	// random is the source of the hotspot password's words.
	random io.Reader

	mu    sync.Mutex
	now   time.Time
	slept []time.Duration
	// onSleep, when set, runs at each sleep (a test's interrupt arrives there).
	onSleep func(time.Duration)
	// feeds are the long-running programs (tail -F, inotifywait): what they print, and whether
	// they then run until they are stopped.
	feeds []feed
	// held counts the feeds that run until stopped; live receives one value as each of them
	// has had every line it printed read by its consumer.
	held int
	live chan struct{}

	stdinTTY bool
	colour   bool
}

// feed is a long-running program's script.
type feed struct {
	prefix []string
	lines  []string
	hold   bool
	live   *liveFeed
}

// liveFeed lets a test print more lines from a held feed while the run is going, such as from
// inside a sleep: send returns once the reader has taken the line.
type liveFeed struct {
	in   chan string
	ack  chan struct{}
	done chan struct{}
	once sync.Once
}

// end makes the held program finish, as a watch does when its tree goes.
func (f *liveFeed) end() { f.once.Do(func() { close(f.done) }) }

func (f *liveFeed) send(line string) {
	select {
	case f.in <- line:
		select {
		case <-f.ack:
		case <-f.done:
		}
	case <-f.done:
	}
}

// feedLive is feedOn with hold, and returns the handle to print more lines later.
func (k *kit) feedLive(prefix []string, lines ...string) *liveFeed {
	k.feedOn(true, prefix, lines...)
	lf := &liveFeed{in: make(chan string), ack: make(chan struct{}), done: make(chan struct{})}
	k.feeds[len(k.feeds)-1].live = lf
	return lf
}

// feedOn scripts a long-running program: it prints lines, then ends, or with hold runs until
// its context ends. The fake records the call.
func (k *kit) feedOn(hold bool, prefix []string, lines ...string) {
	k.fake.On(prefix, execx.Result{})
	k.feeds = append(k.feeds, feed{prefix: prefix, lines: lines, hold: hold})
	if hold {
		k.held++
	}
}

// awaitFeeds blocks until every held feed is running and its lines have been read.
func (k *kit) awaitFeeds() {
	for range k.held {
		<-k.live
	}
}

// kitRunner is the fake runner with the feeds in front of it: a feed blocks without holding
// the fake's lock, so the other goroutines' commands still run. Like execx.OS, it refuses to
// start a command under a finished context, so an interrupt reaches the code under test.
type kitRunner struct{ k *kit }

func (r kitRunner) Run(ctx context.Context, c execx.Cmd) (execx.Result, error) {
	if err := ctx.Err(); err != nil {
		return execx.Result{}, err
	}
	argv := append([]string{c.Name}, c.Args...)
	for _, f := range r.k.feeds {
		if len(argv) < len(f.prefix) || !slicesEqual(argv[:len(f.prefix)], f.prefix) {
			continue
		}
		res, err := r.k.fake.Run(ctx, c)
		if err != nil {
			return res, err
		}
		for _, l := range f.lines {
			if _, err := io.WriteString(c.Stdout, l+"\n"); err != nil {
				return res, err
			}
		}
		if f.hold {
			// An empty write returns only once the reader asks for more, which a line reader
			// does only after it has handled every line before it.
			if _, err := io.WriteString(c.Stdout, ""); err != nil {
				return res, err
			}
			r.k.live <- struct{}{}
			if f.live != nil {
				return res, serveLive(ctx, c.Stdout, f.live)
			}
			<-ctx.Done()
			return res, ctx.Err()
		}
		return res, nil
	}
	return r.k.fake.Run(ctx, c)
}

// serveLive prints each line a test sends, and acknowledges it once the reader has handled it,
// until the run's context ends.
func serveLive(ctx context.Context, w io.Writer, lf *liveFeed) error {
	for {
		select {
		case l := <-lf.in:
			if _, err := io.WriteString(w, l+"\n"); err != nil {
				return err
			}
			if _, err := io.WriteString(w, ""); err != nil {
				return err
			}
			lf.ack <- struct{}{}
		case <-lf.done:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

func slicesEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// testStart is the fixed moment every run starts at.
var testStart = time.Date(2026, 10, 15, 9, 30, 0, 0, time.UTC)

func newKit(t *testing.T) *kit {
	t.Helper()
	base := t.TempDir()
	k := &kit{
		t:      t,
		base:   base,
		fake:   &execx.Fake{},
		env:    map[string]string{"HOME": filepath.Join(base, "home")},
		onPath: map[string]bool{},
		upload: filepath.Join(base, "srv", "ftp-camera"),
		config: filepath.Join(base, "etc", "config"),
		now:    testStart,
		proc:   fstest.MapFS{},
		live:   make(chan struct{}, 8),
	}
	k.fake.On([]string{"tput", "cols"}, execx.Result{ExitCode: 1}) // no terminal: the common width
	if err := os.MkdirAll(k.upload, 0o755); err != nil {
		t.Fatal(err)
	}
	k.fake.On([]string{"getent", "passwd", "camera"}, execx.Result{Stdout: []byte("camera:x:1001:1001:Camera:" + k.upload + ":/sbin/nologin\n")})
	k.fake.On([]string{"sudo", "-n", "-v"}, execx.Result{})
	return k
}

func (k *kit) path(names ...string) {
	for _, n := range names {
		k.onPath[n] = true
	}
}

// lookFails makes the PATH lookup of each name fail as an unreadable PATH entry does.
func (k *kit) lookFails(names ...string) {
	if k.lookFail == nil {
		k.lookFail = map[string]error{}
	}
	for _, n := range names {
		k.lookFail[n] = &fs.PathError{Op: "stat", Path: "/opt/bin/" + n, Err: fs.ErrPermission}
	}
}

func (k *kit) writeConfig(text string) { writeFile(k.t, k.config, text) }

func (k *kit) app() *App {
	var stdin io.Reader = strings.NewReader(k.stdin)
	if k.pipe != nil {
		stdin = k.pipe
	}
	return &App{Env: Env{
		Runner: kitRunner{k: k},
		Execer: k.fake,
		Stdin:  stdin,
		Stdout: &k.out,
		Stderr: &k.err,
		Getenv: func(key string) string { return k.env[key] },
		LookPath: func(name string) (string, error) {
			if err, bad := k.lookFail[name]; bad {
				return "", err
			}
			if k.onPath[name] {
				return "/usr/bin/" + name, nil
			}
			return "", exec.ErrNotFound
		},
		Now:        k.clock,
		Sleep:      k.sleep,
		Self:       "/home/u/.local/bin/ftp-camera",
		PID:        4242,
		Proc:       k.proc,
		IsTerminal: func(v any) bool { return (v == stdin && k.stdinTTY) || (k.colour && v != stdin) },
		OpenTTY:    func() (io.ReadCloser, error) { return io.NopCloser(strings.NewReader("")), nil },
		ConfigPath: k.config,
		Echo:       k.echo,
		Random:     k.random,
		Clock:      k.stdinClock,
	}}
}

func (k *kit) clock() time.Time {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.now
}

func (k *kit) sleep(ctx context.Context, d time.Duration) error {
	k.mu.Lock()
	k.slept = append(k.slept, d)
	k.now = k.now.Add(d)
	hook := k.onSleep
	k.mu.Unlock()
	if hook != nil {
		hook(d)
	}
	return ctx.Err()
}

func (k *kit) run(args ...string) term.ExitCode {
	k.t.Helper()
	return k.runCtx(context.Background(), args...)
}

func (k *kit) runCtx(ctx context.Context, args ...string) term.ExitCode {
	k.t.Helper()
	k.out.Reset()
	k.err.Reset()
	return k.app().Run(ctx, args)
}

// lines is every command run, as space-joined argv.
func (k *kit) lines() []string {
	calls := k.fake.Calls()
	out := make([]string, 0, len(calls))
	for _, c := range calls {
		out = append(out, c.Line())
	}
	return out
}

func (k *kit) ran(line string) bool { return slices.Contains(k.lines(), line) }

func (k *kit) wantRan(lines ...string) {
	k.t.Helper()
	for _, l := range lines {
		if !k.ran(l) {
			k.t.Errorf("did not run %q; ran:\n%s", l, strings.Join(k.lines(), "\n"))
		}
	}
}

func (k *kit) wantNotRan(prefix string) {
	k.t.Helper()
	for _, l := range k.lines() {
		if strings.HasPrefix(l, prefix) {
			k.t.Errorf("ran %q", l)
		}
	}
}

func (k *kit) wantOut(parts ...string) {
	k.t.Helper()
	for _, p := range parts {
		if !strings.Contains(k.out.String(), p) {
			k.t.Errorf("stdout lacks %q:\n%s", p, k.out.String())
		}
	}
}

func (k *kit) wantErr(parts ...string) {
	k.t.Helper()
	for _, p := range parts {
		if !strings.Contains(k.err.String(), p) {
			k.t.Errorf("stderr lacks %q:\n%s", p, k.err.String())
		}
	}
}

func (k *kit) wantCode(got, want term.ExitCode) {
	k.t.Helper()
	if got != want {
		k.t.Fatalf("exit %d, want %d\nstdout:\n%s\nstderr:\n%s", got, want, k.out.String(), k.err.String())
	}
}

// put writes a file under the upload directory and gives it a modification time.
func (k *kit) put(rel string, data []byte, mtime time.Time) {
	k.t.Helper()
	path := filepath.Join(k.upload, rel)
	writeFile(k.t, path, string(data))
	if err := os.Chtimes(path, mtime, mtime); err != nil {
		k.t.Fatal(err)
	}
}

// systemDirs are the host directories the vsftpd session creates as root. On the fake machine
// they are recorded, never made: the test must not write the real /run.
var systemDirs = map[string]bool{"/run/vsftpd/empty": true, overrideDir: true}

// realRoot makes the root mkdir, mv, rm and find do what they say on the temporary tree, so a
// test sees the files land where the tool put them. A path outside the temporary tree fails the
// test, except a mkdir of one of systemDirs, which is recorded only.
func (k *kit) realRoot() {
	k.fake.OnFunc([]string{"sudo", "-n", "mkdir", "-p"}, func(c execx.Cmd) (execx.Result, error) {
		dir := c.Args[len(c.Args)-1]
		if systemDirs[dir] {
			return execx.Result{}, nil
		}
		if err := k.inTree(dir); err != nil {
			return execx.Result{}, err
		}
		return execx.Result{}, os.MkdirAll(dir, 0o755)
	})
	k.fake.OnFunc([]string{"sudo", "-n", "mv"}, func(c execx.Cmd) (execx.Result, error) {
		src, dir := c.Args[2], c.Args[3]
		if err := k.inTree(src, dir); err != nil {
			return execx.Result{}, err
		}
		return execx.Result{}, os.Rename(src, filepath.Join(dir, filepath.Base(src)))
	})
	k.fake.OnFunc([]string{"sudo", "-n", "rm", "-f"}, func(c execx.Cmd) (execx.Result, error) {
		if err := k.inTree(c.Args[3]); err != nil {
			return execx.Result{}, err
		}
		return execx.Result{}, os.Remove(c.Args[3])
	})
	k.fake.On([]string{"sudo", "-n", "find"}, execx.Result{})
}

// inTree fails the test, and returns an error, for any path outside the kit's temporary tree.
func (k *kit) inTree(paths ...string) error {
	for _, p := range paths {
		rel, err := filepath.Rel(k.base, p)
		if err != nil || rel == ".." || strings.HasPrefix(rel, "../") || filepath.IsAbs(rel) {
			k.t.Errorf("root command on %q, outside the test tree %q", p, k.base)
			return fmt.Errorf("outside the test tree: %s", p)
		}
	}
	return nil
}

// exifDates answers the capture-date question from a map of base name to date.
func (k *kit) exifDates(dates map[string]string) {
	k.fake.OnFunc([]string{"exiftool", "-s3", "-d"}, func(c execx.Cmd) (execx.Result, error) {
		return execx.Result{Stdout: []byte(dates[filepath.Base(c.Args[len(c.Args)-1])]), ExitCode: 0}, nil
	})
}

// jpegBytes is a complete JPEG as far as the completeness check is concerned.
func jpegBytes() []byte { return []byte{0xFF, 0xD8, 0x01, 0x02, 0xFF, 0xD9} }
