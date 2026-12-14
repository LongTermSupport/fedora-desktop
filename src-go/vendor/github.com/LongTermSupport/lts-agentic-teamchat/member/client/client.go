// Package client is the member CLI's side of link.sock (Plan 00209 B 2.4.4, SPEC-n3 LN3) and
// the verbs that run outside a link: recv, wait, inbox, status, verify, history and the sends
// reply, say, ping and report frame one request each, copy the link's record lines to stdout and its
// error to stderr, and exit with its done; `seat disconnected` (EN5) and `reach` (n3c-D16) talk to the homeserver themselves.
//
// When no link answers (ENOENT, ECONNREFUSED, or a close before done) the client reads
// keeper.json and probes keeper.lock and exits 69 at once: no-link while the link is restarting
// or not yet ready, link-failed when it failed or the keeper has gone, with the member kind's
// recovery (B 2.4.2). Only wait retries, under its one deadline; a send never reconnects.
//
// say and a reply without --verb take their text on stdin (n3d-D15, n3d-D28): a terminal is 64
// usage before any read; one trailing newline is removed; then over 4096 bytes is 10 size,
// none 10 empty, not UTF-8 10 schema. ping and reply --verb send stdin null without reading it.
// report reads its text by n3f-D1's rule with the cap 1500 (at most 1502 bytes; one trailing
// newline removed unless 1502 were read), a terminal 64, not UTF-8 10 schema; it refuses no size
// and no empty text, as the link's role check comes first (SPEC-n3f RP3).
//
// This package is teamchat's published API (Plan 00270 Task 1.3): another repository's code
// imports it, so a change to its exported names is a change to teamchat's API, made with its
// callers.
package client

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"github.com/LongTermSupport/lts-agentic-go-kit/clock"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/exits"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/wire"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/cli"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
)

const (
	// waitDefaultS and waitMaxS are wait's --timeout in seconds (n3c-D7).
	waitDefaultS = 110
	waitMaxS     = 3600
	// historyDefault and historyMax are history's --limit (n3c-D8).
	historyDefault = 20
	historyMax     = 100
	historyRoom    = "main"
	// windowDefault and windowMax are history's --limit with --since (Plan 00265 R81).
	windowDefault = 100
	windowMax     = 1000
	// grace is how long past its deadline the client waits for a done before it takes the
	// link for gone: the link answers within the deadline, so only a hung link meets it.
	grace = 5 * time.Second
	// maxLine bounds one record line from the link.
	maxLine = 1 << 20
	// retryFirst and retryMax are wait's reconnect backoff.
	retryFirst = time.Second
	retryMax   = 5 * time.Second
)

const (
	msgNoSession   exits.Template = "this is not a teamchat session: TEAMCHAT_RUNTIME is not set; tell a human"
	msgTimeout     exits.Template = "wait --timeout is 1 to 3600 seconds"
	msgLimit       exits.Template = "history --limit is 1 to 100"
	msgWindow      exits.Template = "history --since and --until are a window: --until needs --since, and ends at or after it"
	msgWindowLimit exits.Template = "history --limit is 1 to 1000 with --since"
	msgLink        exits.Template = "the link answered with a line that is not a record or a done; tell a human"
	msgInternal    exits.Template = "the client could not {}; tell a human"
	// msgWaitTimedOut is the engine's wording for the same end, reached with no link up.
	msgWaitTimedOut exits.Template = "nothing arrived before wait's deadline"
	msgStatusBoth   exits.Template = "status takes a send's <event-id> or --all-open, not both; teamchat help status shows its forms"
	msgSendCut      exits.Template = "the link stopped after it took this send, which may already be made, and is then posted when the link is back; run status (outbox and queued) before sending again"
	msgSendBusy     exits.Template = "the link took this send but did not answer in time (busy, or the machine is loaded); it may already be posted: run status (outbox and queued), or history, before sending again"
)

// deps are what a request waits on and connects through.
type deps struct {
	clock clock.Clock
	dial  func(path string) (*net.UnixConn, error)
}

func dialUnix(path string) (*net.UnixConn, error) {
	return net.DialUnix("unix", nil, &net.UnixAddr{Name: path, Net: "unix"})
}

// Main is one of recv, wait, inbox, status, verify, history, reply, say and ping; cmd/teamchat puts it in
// cli.Env.Verbs under the verb's name.
func Main(verb string) cli.RunFunc {
	return func(e cli.Env, inv cli.Invocation) term.ExitCode {
		return run(e, inv, verb, deps{clock: clock.System(), dial: dialUnix})
	}
}

func run(e cli.Env, inv cli.Invocation, op string, d deps) term.ExitCode {
	if op == wire.OpAskHuman && inv.Has(flagSkeleton) {
		return skeleton(e, inv)
	}
	req, wait, err := request(e, inv, op, d.clock)
	if err != nil {
		return exits.Write(e.Stderr, err)
	}
	r, err := Runtime(e.Getenv)
	if err != nil {
		return exits.Write(e.Stderr, err)
	}
	c := conn{deps: d, run: r, team: inv.Team, stdout: e.Stdout, stderr: e.Stderr}
	return c.serve(req, wait)
}

// request is op's request, its deadline from now on the boot clock (after a send's stdin is
// read), and wait's timeout.
func request(e cli.Env, inv cli.Invocation, op string, clk clock.Clock) (wire.Request, time.Duration, error) {
	var (
		args    any = wire.TeamsArgs{Team: inv.Team}
		stdin   readStdinText
		timeout time.Duration
	)
	switch op {
	case wire.OpReply, wire.OpSay, wire.OpPing, wire.OpRestart, wire.OpReport, wire.OpAskHuman, wire.OpThread, wire.OpClose, wire.OpReopen, wire.OpRetitle, wire.OpBump, wire.OpBatch:
		var err error
		if args, stdin, err = sendArgs(e, inv, op, clk); err != nil {
			return wire.Request{}, 0, err
		}
	case wire.OpWait:
		s, ok := count(inv, "timeout", waitDefaultS)
		if !ok || s > waitMaxS {
			return wire.Request{}, 0, exits.New(exits.CodeUsage, inv.Team, msgTimeout)
		}
		timeout, args = time.Duration(s)*time.Second, wire.WaitArgs{Team: inv.Team, TimeoutS: s}
	case wire.OpVerify:
		args = wire.VerifyArgs{Team: inv.Team, ID: inv.Args[0], Room: optionalFlag(inv, "room")}
	case wire.OpPermalink:
		args = wire.PermalinkArgs{Team: inv.Team, ID: inv.Args[0]}
	case wire.OpMedia:
		out, err := mediaOut(inv)
		if err != nil {
			return wire.Request{}, 0, err
		}
		args = wire.MediaArgs{Team: inv.Team, ID: inv.Args[0], Room: optionalFlag(inv, "room"), Out: out}
	case wire.OpHistory:
		var err error
		if args, err = historyArgs(inv, clk); err != nil {
			return wire.Request{}, 0, err
		}
	case wire.OpQuestions:
		args = wire.QuestionsArgs{Team: inv.Team, All: inv.Has("all"), Waiting: inv.Has("waiting"), For: optionalFlag(inv, "for"), Digest: inv.Has("digest")}
	case wire.OpDropped:
		var err error
		if args, err = droppedArgs(inv); err != nil {
			return wire.Request{}, 0, err
		}
	case wire.OpStatus:
		var err error
		if op, args, err = statusArgs(inv); err != nil {
			return wire.Request{}, 0, err
		}
	}
	raw, err := json.Marshal(args)
	if err != nil {
		return wire.Request{}, 0, exits.New(exits.CodeInternal, inv.Team, msgInternal, exits.Words("frame its request"))
	}
	deadline := clk.Boot() + wire.Deadline(op, timeout)
	req := wire.Request{V: wire.Version, Op: op, Kit: e.Digest, DeadlineMS: deadline.Milliseconds(), Args: raw, Stdin: stdin.text, StdinBytes: stdin.whole}
	if _, err := req.Encode(); err != nil {
		return wire.Request{}, 0, exits.New(exits.CodeInternal, inv.Team, msgInternal, exits.Words("frame its request"))
	}
	return req, timeout, nil
}

const msgOut exits.Template = "media --out is the path of a file that does not exist yet, in a directory that does"

// mediaOut is media's --out as an absolute, clean path, nil when it is not given: the link runs in
// another directory than the caller's, so a relative path is made absolute here.
func mediaOut(inv cli.Invocation) (*string, error) {
	out := optionalFlag(inv, "out")
	if out == nil {
		return out, nil
	}
	abs, err := filepath.Abs(*out)
	if *out == "" || err != nil {
		return nil, exits.New(exits.CodeUsage, inv.Team, msgOut)
	}
	return &abs, nil
}

// historyArgs are history's: the latest --limit (20, at most 100), or with --since the window
// to --until (now when not given), --limit 100 and at most 1000 (Plan 00265 R81).
func historyArgs(inv cli.Invocation, clk clock.Clock) (wire.HistoryArgs, error) {
	room, given := inv.Flag("room")
	if !given {
		room = historyRoom
	}
	a := wire.HistoryArgs{Team: inv.Team, Room: room, Shape: inv.Has("shape")}
	since, windowed, sinceOK := timeFlag(inv, "since")
	until, untilGiven, untilOK := timeFlag(inv, "until")
	if !sinceOK || !untilOK || untilGiven && !windowed {
		return wire.HistoryArgs{}, exits.New(exits.CodeUsage, inv.Team, msgWindow)
	}
	def, most, msg := int64(historyDefault), int64(historyMax), msgLimit
	if windowed {
		def, most, msg = windowDefault, windowMax, msgWindowLimit
		a.SinceMS, a.UntilMS = since, clk.WallMS()
		if untilGiven {
			a.UntilMS = until
		}
		if a.UntilMS < a.SinceMS {
			return wire.HistoryArgs{}, exits.New(exits.CodeUsage, inv.Team, msgWindow)
		}
	}
	limit, ok := count(inv, "limit", def)
	if !ok || limit > most {
		return wire.HistoryArgs{}, exits.New(exits.CodeUsage, inv.Team, msg)
	}
	a.Limit = int(limit)
	return a, nil
}

// timeFlag is a time flag in Unix milliseconds, whether it was given, and whether it reads as a
// time (true when it was not given).
func timeFlag(inv cli.Invocation, flag string) (int64, bool, bool) {
	s, given := inv.Flag(flag)
	if !given {
		return 0, false, true
	}
	ms, ok := cli.ParseTime(s)
	return ms, true, ok
}

// count is a whole-number flag of 1 or more, def when it is not given; false when it is given
// and is not one. Each caller refuses it above its own most, beside the use that needs the bound.
func count(inv cli.Invocation, flag string, def int64) (int64, bool) {
	s, given := inv.Flag(flag)
	if !given {
		return def, true
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil || n < 1 {
		return 0, false
	}
	return n, true
}

// Runtime is the run directory TEAMCHAT_RUNTIME names: a ccy session's, or the home member's
// under $HOME and $XDG_RUNTIME_DIR; anything else is 69 no-session.
func Runtime(getenv func(string) string) (paths.Run, error) {
	r, _, err := sessionOf(getenv(paths.EnvRuntime), getenv)
	return r, err
}

// sessionOf is Runtime's run directory for dir and the layout it is in.
func sessionOf(dir string, getenv func(string) string) (paths.Run, paths.Layout, error) {
	none := exits.New(exits.CodeNoSession, nil, msgNoSession)
	if dir == "" || !filepath.IsAbs(dir) || filepath.Clean(dir) != dir {
		return paths.Run{}, paths.Layout{}, none
	}
	id, err := paths.ParseRunID(filepath.Base(dir))
	if err != nil {
		return paths.Run{}, paths.Layout{}, none
	}
	layouts := []paths.Layout{paths.CCYLayout()}
	if home, err := paths.HomeLayout(getenv("HOME"), getenv("XDG_RUNTIME_DIR")); err == nil {
		layouts = append(layouts, home)
	}
	for _, l := range layouts {
		if r := l.Run(id); r.Dir() == dir {
			return r, l, nil
		}
	}
	return paths.Run{}, paths.Layout{}, none
}

// conn is one verb's talk with the link.
type conn struct {
	deps

	run    paths.Run
	team   *paths.TeamID
	stdout io.Writer
	stderr io.Writer
}

// outcome is one connection's end: the exit, or gone when no link answered (refused, missing,
// or closed before its done); copied is whether a record reached stdout first, sent whether
// the request was written.
type outcome struct {
	code   term.ExitCode
	copied bool
	gone   bool
	sent   bool
}

// serve sends req until a link answers it; wait retries a missing link until its deadline, and
// is timed-out there (n3c-D7): a request sent past it would be discarded unanswered.
func (c conn) serve(req wire.Request, wait time.Duration) term.ExitCode {
	deadline := req.DeadlineAt()
	delay := retryFirst
	for {
		o := c.once(req, deadline)
		if !o.gone {
			return o.code
		}
		down := ReadDown(c.run)
		answer := down.Error(c.team, c.clock.Boot())
		if o.sent && isSend(req.Op) {
			switch {
			case down.State == DownBusy:
				// The link is up and took the send but did not answer it in time: a wait, never the
				// exit that tells an agent to stop using teamchat (issue 107).
				answer = exits.New(exits.CodeUnreachable, c.team, msgSendBusy)
			case answer.Code == exits.CodeNoLink:
				answer = exits.New(exits.CodeNoLink, c.team, msgSendCut)
			}
		}
		if wait == 0 || o.copied || answer.Code == exits.CodeLinkFailed {
			return exits.Write(c.stderr, answer)
		}
		left := deadline - c.clock.Boot()
		if left > 0 {
			if err := c.clock.Sleep(context.Background(), min(delay, left)); err != nil {
				return exits.Write(c.stderr, err)
			}
			left = deadline - c.clock.Boot()
		}
		if left <= 0 {
			return exits.Write(c.stderr, exits.New(exits.CodeTimedOut, c.team, msgWaitTimedOut))
		}
		delay = min(2*delay, retryMax)
	}
}

// once is one connection: the request, the records copied, the done.
func (c conn) once(req wire.Request, deadline time.Duration) outcome {
	sock, err := c.dial(c.run.LinkSock())
	// EAGAIN is a link whose backlog is full: as good as gone for this try.
	if errors.Is(err, syscall.ENOENT) || errors.Is(err, syscall.ECONNREFUSED) || errors.Is(err, syscall.EAGAIN) {
		return outcome{gone: true}
	}
	if err != nil {
		return outcome{code: c.internal("connect to the link")}
	}
	stop := c.clock.AfterFunc(deadline-c.clock.Boot()+grace, func() { closeSock(sock) })
	defer stop()
	defer closeSock(sock)
	line, err := req.Encode()
	if err == nil {
		_, err = sock.Write(append(line, '\n'))
	}
	if err != nil {
		return outcome{gone: true}
	}
	o := c.copy(sock)
	o.sent = true
	return o
}

// isSend is a verb whose request, once taken, may be charged and posted whatever the client
// hears afterwards (B-m3).
func isSend(op string) bool {
	switch op {
	case wire.OpReply, wire.OpSay, wire.OpPing, wire.OpRestart, wire.OpReport, wire.OpAskHuman, wire.OpThread, wire.OpClose, wire.OpReopen, wire.OpRetitle, wire.OpBump, wire.OpBatch:
		return true
	}
	return false
}

// copy copies record lines to stdout until the done; then flushes stdout and, for a hand-out,
// sends the ack, which a failed stdout never does.
func (c conn) copy(sock *net.UnixConn) outcome {
	r := bufio.NewReaderSize(sock, maxLine)
	through := &counter{w: c.stdout}
	out := bufio.NewWriterSize(through, maxLine)
	for {
		line, readErr := r.ReadSlice('\n')
		switch {
		case errors.Is(readErr, bufio.ErrBufferFull):
			return outcome{code: exits.Write(c.stderr, exits.New(exits.CodeInternal, c.team, msgLink)), copied: through.n > 0}
		case readErr != nil:
			// What is still buffered never reaches stdout: unacknowledged, the link returns it.
			return outcome{copied: through.n > 0, gone: true}
		case !bytes.HasPrefix(line, []byte(`{"done":`)):
			if _, err := out.Write(line); err != nil {
				return outcome{code: exits.Write(c.stderr, err), copied: true}
			}
			if err := notRetitled(c.stderr, line); err != nil {
				return outcome{code: exits.Write(c.stderr, err), copied: true}
			}
			continue
		}
		done, err := wire.DecodeDone(line[:len(line)-1])
		if err != nil {
			return outcome{code: exits.Write(c.stderr, exits.New(exits.CodeInternal, c.team, msgLink)), copied: through.n > 0}
		}
		return outcome{code: c.finish(sock, out, done), copied: true}
	}
}

func (c conn) finish(sock *net.UnixConn, out *bufio.Writer, done wire.Done) term.ExitCode {
	if err := out.Flush(); err != nil {
		return exits.Write(c.stderr, err)
	}
	if done.Ack != "" {
		if _, err := sock.Write(append(wire.Ack{Ack: done.Ack}.Encode(), '\n')); err != nil {
			return c.internal("acknowledge the records")
		}
	}
	if done.Error != nil {
		return exits.Write(c.stderr, done.Error)
	}
	return term.ExitCode(done.Exit)
}

func (c conn) internal(what string) term.ExitCode {
	return exits.Write(c.stderr, exits.New(exits.CodeInternal, c.team, msgInternal, exits.Words(what)))
}

// closeSock closes the connection, which the deadline's timer may have closed already; a
// close's own failure leaves nothing to undo.
func closeSock(sock *net.UnixConn) {
	if err := sock.Close(); err != nil {
		return
	}
}

// counter counts what reaches the writer.
type counter struct {
	w io.Writer
	n int64
}

func (c *counter) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	c.n += int64(n)
	return n, err
}

// statusArgs are status's op and args: plain status, or with a send's event id or --all-open
// (not both) the sent-status op, which reads the reports room on a send's deadline.
func statusArgs(inv cli.Invocation) (string, any, error) {
	allOpen := inv.Has(flagAllOpen)
	id := optional(inv.Args, 0)
	switch {
	case id != nil && allOpen:
		return "", nil, exits.New(exits.CodeUsage, inv.Team, msgStatusBoth)
	case id != nil || allOpen:
		return wire.OpSentStatus, wire.SentArgs{Team: inv.Team, ID: id, AllOpen: allOpen}, nil
	}
	return wire.OpStatus, wire.TeamsArgs{Team: inv.Team}, nil
}
