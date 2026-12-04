package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/leakcheck"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/clock"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/matrix"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/homefs"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/lock"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/records"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/state"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/team"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/wire"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/proto"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/seat"
)

const (
	startWall = int64(1_700_000_000_000)
	mainRoom  = "!mmmmmmmmmmmmmmmmmmmmmmmmmmmmmmmmmmmmmmmmmmm"
	qRoom     = "!qqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqq"
)

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func tid(t *testing.T, s string) paths.TeamID {
	t.Helper()
	id, err := paths.ParseTeamID(s)
	check(t, err)
	return id
}

func agent(tm paths.TeamID, n int) string {
	return fmt.Sprintf("@repo.%d+site.podman:%s", n, paths.ServerName(tm))
}

func alice(tm paths.TeamID) string { return "@alice:" + paths.ServerName(tm) }

func evID(n int) string { return fmt.Sprintf("$%043d", n) }

type noSleep struct{}

func (noSleep) Sleep(context.Context, time.Duration) error { return nil }

// logBuf is link.log; fail makes every write fail.
type logBuf struct {
	mu   sync.Mutex
	buf  bytes.Buffer
	fail bool
}

func (l *logBuf) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.fail {
		return 0, errors.New("log full")
	}
	return l.buf.Write(p)
}

func (l *logBuf) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.String()
}

func (l *logBuf) setFail(f bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.fail = f
}

// fakeNotices is a team's client as the ends, status and the sender see it: with hs set, its
// sends and reads go to fakehs; without, a send succeeds with a new event id.
type fakeNotices struct {
	mu       sync.Mutex
	roster   proto.Roster
	verified bool

	hs      *matrix.Client
	token   string
	sendErr error
	// sendErrs answer the next sends in turn, a nil one going through, before sendErr.
	sendErrs    []error
	messagesErr error
	txns        []string
	contents    [][]byte
	// rooms are the rooms the sends went to, in the order of txns.
	rooms []string
	own   map[string]proto.Related
	// gate, when set, holds every Send once it has recorded its txn, until it is closed: the
	// PUT has reached the server and its answer is not yet read.
	gate chan struct{}
	// presence is each account's presence as the homeserver answers it, none for a 404;
	// presenceErr fails every read; asked is the accounts read, in order.
	presence    map[string]string
	presenceErr error
	asked       []string
}

func (n *fakeNotices) Presence(_ context.Context, userID string) (string, bool, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.asked = append(n.asked, userID)
	if n.presenceErr != nil {
		return "", false, n.presenceErr
	}
	p, found := n.presence[userID]
	return p, found, nil
}

func (n *fakeNotices) setPresence(p map[string]string, err error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.presence, n.presenceErr = p, err
}

func (*fakeNotices) RoomState(context.Context, string) ([]json.RawMessage, error) { return nil, nil }

func (n *fakeNotices) Messages(ctx context.Context, room string, req matrix.MessagesRequest) (matrix.MessagesPage, error) {
	n.mu.Lock()
	hs, err := n.hs, n.messagesErr
	n.mu.Unlock()
	if err != nil || hs == nil {
		return matrix.MessagesPage{}, err
	}
	return hs.Messages(ctx, room, req)
}

func (n *fakeNotices) Send(ctx context.Context, room, eventType, txn string, content json.RawMessage) (string, error) {
	n.mu.Lock()
	hs, err, gate := n.hs, n.sendErr, n.gate
	if len(n.sendErrs) > 0 {
		err, n.sendErrs = n.sendErrs[0], n.sendErrs[1:]
	}
	n.txns = append(n.txns, txn)
	n.contents = append(n.contents, content)
	n.rooms = append(n.rooms, room)
	count := len(n.txns)
	n.mu.Unlock()
	if gate != nil {
		select {
		case <-gate:
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}
	switch {
	case err != nil:
		return "", err
	case hs == nil:
		return evID(9000 + count), nil
	}
	return hs.Send(ctx, room, eventType, txn, content)
}

func (*fakeNotices) SetPresence(context.Context, string, string) error { return nil }
func (*fakeNotices) Anchors() proto.Anchors                            { return proto.Anchors{} }

func (n *fakeNotices) RecordOwnSend(id string, r proto.Related) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.own == nil {
		n.own = map[string]proto.Related{}
	}
	n.own[id] = r
}

func (n *fakeNotices) Token() string {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.token
}

func (n *fakeNotices) Roster() (proto.Roster, bool) {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.roster, n.verified
}

func (n *fakeNotices) set(r proto.Roster) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.roster, n.verified = r, true
}

// fakeTeam is a team goroutine: it runs until cancelled (or, with ignore set, until ignore is
// closed), and answers the engine's calls from what the test set.
type fakeTeam struct {
	mu      sync.Mutex
	cfg     TeamConfig
	notices *fakeNotices
	running chan struct{}
	ignore  chan struct{}

	verdicts   map[string]proto.Verdict
	refetchErr error
	// refetchErrs answers one id's re-fetch with its error, over refetchErr.
	refetchErrs map[string]error
	// heldIn is the one room an id is in: a re-fetch of it from any other room is a 404, as the
	// homeserver answers. An id it does not name is in every room.
	heldIn    map[string]string
	refetched []string
	// refetchedFrom is the room of each re-fetch, in the order of refetched.
	refetchedFrom []string
	verified      records.Verified
	verifyErr     error
	history       []records.Record
	historyErr    error
	historyQuery  team.HistoryQuery
	flushes       int
	flushErr      error
	// flushedOwed are the receipts FlushOwed was given, in order; flushOwedErr its answer.
	flushedOwed  []state.Owed
	flushOwedErr error
	// raised are the floors FloorRaised was told, in order.
	raised []state.Floor
	// ended (below) is set once Run returns; flushedLive counts the flushes made while it ran.
	flushedLive int
	// reportsAnswers are VerifyReports's answers in order (the last one repeats; none is nil),
	// reportsVerifies counts its calls, reports is the room's state for status.
	reportsAnswers  []error
	reportsVerifies int
	reports         team.ReportsRoom
	meta            team.ReportsRoom
	// reportsHold, when set, is called for each verification before its answer, off the lock:
	// it may wait for the caller's context.
	reportsHold func(context.Context) error
	// q is the questions room as the verbs and the sender see it (questions_test.go).
	q fakeQuestions
	// receipts are the receipts to this member the reports room holds, readErr ReadReceipts's
	// error, readSince each read's bound; kits is Kits's answer.
	receipts  []state.Heard
	readErr   error
	readSince []int64
	kits      map[string]int64

	ran   bool
	block bool
	ended bool
}

// VerifyReports answers from reportsAnswers.
func (f *fakeTeam) VerifyReports(ctx context.Context) error {
	f.mu.Lock()
	hold := f.reportsHold
	f.mu.Unlock()
	if hold != nil {
		if err := hold(ctx); err != nil {
			return err
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reportsVerifies++
	switch n := len(f.reportsAnswers); {
	case n == 0:
		return nil
	case f.reportsVerifies <= n:
		return f.reportsAnswers[f.reportsVerifies-1]
	default:
		return f.reportsAnswers[n-1]
	}
}

func (f *fakeTeam) MetaRoom() team.ReportsRoom {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.meta.State == "" {
		return team.ReportsRoom{State: team.ReportsJoined}
	}
	return f.meta
}

func (f *fakeTeam) ReportsRoom() team.ReportsRoom {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.reports.State == "" {
		return team.ReportsRoom{State: team.ReportsJoined}
	}
	return f.reports
}

// ReadReceipts is the receipts at or after sinceMS.
func (f *fakeTeam) ReadReceipts(_ context.Context, sinceMS int64) ([]state.Heard, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.readSince = append(f.readSince, sinceMS)
	if f.readErr != nil {
		return nil, f.readErr
	}
	var out []state.Heard
	for _, h := range f.receipts {
		if h.AtMS >= sinceMS {
			out = append(out, h)
		}
	}
	return out, nil
}

func (f *fakeTeam) Kits() map[string]int64 {
	f.mu.Lock()
	defer f.mu.Unlock()
	return maps.Clone(f.kits)
}

func (f *fakeTeam) Run(ctx context.Context) error {
	f.mu.Lock()
	f.ran = true
	close(f.running)
	ignore := f.ignore
	f.mu.Unlock()
	if ignore != nil {
		<-ignore
		return errors.New("the team ended on its own")
	}
	<-ctx.Done()
	f.mu.Lock()
	f.ended = true
	f.mu.Unlock()
	return ctx.Err()
}

func (f *fakeTeam) Refetch(ctx context.Context, room, id string) (proto.Verdict, error) {
	f.mu.Lock()
	f.refetched = append(f.refetched, id)
	f.refetchedFrom = append(f.refetchedFrom, room)
	block, v, err := f.block, f.verdicts[id], f.refetchErr
	if e, ok := f.refetchErrs[id]; ok {
		err = e
	}
	if in, ok := f.heldIn[id]; ok && in != room {
		v, err = proto.Verdict{}, fmt.Errorf("%w: %w", team.ErrItemGone, matrix.ErrNotFound)
	}
	f.mu.Unlock()
	if block {
		<-ctx.Done()
		return proto.Verdict{}, ctx.Err()
	}
	return v, err
}

func (f *fakeTeam) Verify(context.Context, string, *string) (records.Verified, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.verified, f.verifyErr
}

func (f *fakeTeam) History(_ context.Context, q team.HistoryQuery) ([]records.Record, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.historyQuery = q
	return f.history, f.historyErr
}

func (f *fakeTeam) Notices() team.Notices { return f.notices }
func (*fakeTeam) Wake()                   {}

func (f *fakeTeam) FlushFloor(context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.flushes++
	if !f.ended {
		f.flushedLive++
	}
	return f.flushErr
}

func (f *fakeTeam) FlushOwed(_ context.Context, owed []state.Owed) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.flushedOwed = append(f.flushedOwed, owed...)
	return f.flushOwedErr
}

func (f *fakeTeam) FloorRaised(floor state.Floor) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.raised = append(f.raised, floor)
}

func (f *fakeTeam) setVerdict(id string, v proto.Verdict) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.verdicts[id] = v
}

type fakeEnds struct{}

func (fakeEnds) Close(context.Context, paths.TeamID, team.Notices, state.StoreRun) error { return nil }

func (fakeEnds) Back(context.Context, paths.TeamID, team.Notices, state.StoreRun) error { return nil }

func (fakeEnds) End(context.Context, team.End, []team.EndTeam) []error { return nil }

func (fakeEnds) Leave(context.Context, paths.TeamID, team.Notices, string) error { return nil }

// recorder is a request's record writer.
type recorder struct {
	recs     []records.Record
	flushes  int
	err      error
	flushErr error
}

func (r *recorder) Record(rec records.Record) error {
	if r.err != nil {
		return r.err
	}
	r.recs = append(r.recs, rec)
	return nil
}

func (r *recorder) Flush() error {
	r.flushes++
	return r.flushErr
}

func (r *recorder) kinds() string {
	k := make([]string, 0, len(r.recs))
	for _, rec := range r.recs {
		k = append(k, rec.Kind())
	}
	return strings.Join(k, ",")
}

// world is a member home, a keeper holding its run, and an engine running over them.
type world struct {
	t      *testing.T
	root   *homefs.Root
	layout paths.Layout
	run    paths.RunID
	keeper *lock.KeeperLock
	clk    *clock.Fake
	log    *logBuf
	e      *Engine

	mu         sync.Mutex
	fakes      map[paths.TeamID]*fakeTeam
	states     []wire.State
	newTeamErr error
	runtimeErr error
	// mains are the main rooms of the teams on fakehs; any other team's is mainRoom.
	mains map[paths.TeamID]string
	forge *fakeForge
}

func newWorld(t *testing.T, delivery string) *world {
	t.Helper()
	return newWorldWith(t, delivery, func(*Config) {}, func(*Engine) {})
}

// newWorldWith is newWorld with prep run on the engine's config, and ready on the engine before
// it runs. It registers the test's leak check first, so the check judges once every cleanup has
// stopped what it owns; a second world of the same test is built by buildWorld, which does not
// register it again (project_leakcheck_once).
func newWorldWith(t *testing.T, delivery string, prep func(*Config), ready func(*Engine)) *world {
	t.Helper()
	leakcheck.Check(t)
	return buildWorld(t, delivery, prep, ready)
}

// buildWorld is newWorldWith without the leak check, for a world beside one that registered it.
func buildWorld(t *testing.T, delivery string, prep func(*Config), ready func(*Engine)) *world {
	t.Helper()
	home := filepath.Join(t.TempDir(), "home")
	check(t, os.Mkdir(home, 0o700))
	root, err := homefs.Open(home, homefs.Private)
	check(t, err)
	t.Cleanup(func() { check(t, root.Close()) })
	layout, err := paths.HomeLayout(home, home+"/runtime")
	check(t, err)
	run, err := paths.ParseRunID("0123456789abcdef")
	check(t, err)
	check(t, root.MkdirAll(layout.Run(run).Dir()))
	check(t, root.MkdirAll(layout.State()))
	k, err := lock.TakeKeeper(t.Context(), noSleep{}, root, layout.Run(run))
	check(t, err)
	t.Cleanup(func() { check(t, k.Release()) })
	w := &world{
		t: t, root: root, layout: layout, run: run, keeper: k, clk: clock.NewFake(time.Hour, startWall),
		log: &logBuf{}, fakes: map[paths.TeamID]*fakeTeam{}, mains: map[paths.TeamID]string{},
		forge: &fakeForge{result: team.ForgeResult{Outcome: team.ForgeProven}},
	}
	cfg := w.config(delivery)
	prep(&cfg)
	w.e, err = New(cfg)
	check(t, err)
	// The windows (Plan 00267 Phase 7) are held off here so a test's timeline is its own; the
	// window tests (coalesce_test.go) turn them back on in ready.
	w.e.coalescing = window{}
	ready(w.e)
	ctx, cancel := context.WithCancel(context.Background())
	ran := make(chan error, 1)
	go func() { ran <- w.e.Run(ctx) }()
	t.Cleanup(func() {
		check(t, w.e.Shutdown(context.Background()))
		cancel()
		check(t, <-ran)
	})
	return w
}

func (w *world) config(delivery string) Config {
	return Config{
		Root: w.root, RunRoot: w.root, Layout: w.layout, Run: w.run, Clock: w.clk, Log: w.log,
		NewTeam: w.newTeam, NewEnds: func(EndsConfig) team.Ends { return fakeEnds{} },
		Delivery: delivery, OnState: w.onState, Runtime: w.readRuntime, Forge: w.forge,
	}
}

func (w *world) newTeam(cfg TeamConfig) (team.Team, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.newTeamErr != nil {
		return nil, w.newTeamErr
	}
	f := w.fakeLocked(cfg.Team)
	f.cfg = cfg
	return f, nil
}

func (w *world) fake(id paths.TeamID) *fakeTeam {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.fakeLocked(id)
}

func (w *world) fakeLocked(id paths.TeamID) *fakeTeam {
	f, ok := w.fakes[id]
	if !ok {
		f = &fakeTeam{notices: &fakeNotices{}, running: make(chan struct{}), verdicts: map[string]proto.Verdict{}}
		w.fakes[id] = f
	}
	return f
}

func (w *world) onState(s wire.State) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.states = append(w.states, s)
}

func (w *world) sentStates() []wire.State {
	w.mu.Lock()
	defer w.mu.Unlock()
	return append([]wire.State(nil), w.states...)
}

func (w *world) readRuntime() (records.Runtime, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return records.Runtime{Keeper: records.KeeperCost{RSSKiB: 10}}, w.runtimeErr
}

func (w *world) bundle(id paths.TeamID) []byte {
	w.t.Helper()
	issuer, err := paths.ParseDigest("0123456789abcdef")
	check(w.t, err)
	server := paths.ServerName(id)
	main := mainRoom
	w.mu.Lock()
	if m, ok := w.mains[id]; ok {
		main = m
	}
	w.mu.Unlock()
	b := seat.Bundle{
		V: seat.BundleVersion, Team: id, ServerName: server, UserID: agent(id, 1), AdminID: "@admin:" + server,
		MainRoom: main, BaseURL: "http://127.0.0.1:8448",
		DeviceID: paths.SeatDevice, IssuedMS: startWall, Issuer: issuer,
	}
	data, err := b.Encode()
	check(w.t, err)
	return data
}

func (w *world) newStore(id paths.TeamID) state.Store {
	return state.NewStore(id, agent(id, 1), state.StoreRun{ID: w.run, StartedMS: startWall}, state.Gate{})
}

// seat makes id's seat directory with its seat.json (unless bare) and store.json (when given),
// and takes its lock.
func (w *world) seat(id paths.TeamID, bare bool, store []byte) *lock.SeatLock {
	w.t.Helper()
	s := w.layout.Seat(id)
	check(w.t, w.root.MkdirAll(s.Dir()))
	exists, err := w.root.Exists(s.Bundle())
	check(w.t, err)
	if !bare && !exists {
		check(w.t, w.root.Create(s.Bundle(), w.bundle(id), 0o600))
	}
	if store != nil {
		check(w.t, w.root.Create(s.Store(), store, 0o600))
	}
	l, err := w.keeper.TakeSeat(w.t.Context(), w.root, s)
	check(w.t, err)
	return l
}

func encodeStore(t *testing.T, s state.Store) []byte {
	t.Helper()
	data, err := json.Marshal(s)
	check(t, err)
	if _, err := state.DecodeStore(data); err != nil {
		t.Fatalf("the test's store does not decode: %v", err)
	}
	return data
}

// add holds id with its bundle and the given store.json (nil: none yet).
func (w *world) add(id paths.TeamID, store []byte) *fakeTeam {
	w.t.Helper()
	f := w.fake(id)
	check(w.t, w.e.Add(w.t.Context(), id, w.seat(id, false, store), nil, ""))
	return f
}

// held is id held with a fresh store, its team running.
func (w *world) held(id paths.TeamID) *fakeTeam {
	w.t.Helper()
	f := w.add(id, encodeStore(w.t, w.newStore(id)))
	<-f.running
	return f
}

func (w *world) store(id paths.TeamID) state.Store {
	w.t.Helper()
	f, err := w.root.Read(w.layout.Seat(id).Store(), 1<<22)
	check(w.t, err)
	s, err := state.DecodeStore(f.Data)
	check(w.t, err)
	return s
}

func (w *world) storeExists(id paths.TeamID) bool {
	w.t.Helper()
	ok, err := w.root.Exists(w.layout.Seat(id).Store())
	check(w.t, err)
	return ok
}

// status is status.json once a paced write still owed has been made, so a test reads the newest
// status at once; statusFile reads it as the pacing left it.
func (w *world) status() state.Status {
	w.t.Helper()
	w.local(w.e.flushStatus)
	f, err := w.root.Read(w.layout.Run(w.run).Status(), 1<<20)
	check(w.t, err)
	s, err := state.DecodeStatus(f.Data)
	check(w.t, err)
	return s
}

func (w *world) persist(id paths.TeamID, items ...team.Item) {
	w.t.Helper()
	w.persistBatch(team.Batch{Team: id, NextBatch: "s1", Items: items})
}

// persistBatch is b persisted (at s1 when it names no position), and the main floor the store
// then keeps.
func (w *world) persistBatch(b team.Batch) state.Floor {
	w.t.Helper()
	if b.NextBatch == "" {
		b.NextBatch = "s1"
	}
	floor, err := w.e.Persist(w.t.Context(), b)
	check(w.t, err)
	return floor
}

func (w *world) serve(ctx context.Context, op string, args any) (wire.Done, *recorder) {
	w.t.Helper()
	raw, err := json.Marshal(args)
	check(w.t, err)
	out := &recorder{}
	return w.e.Serve(ctx, wire.Request{V: 1, Op: op, Args: raw}, out), out
}

// done is a request's answer alone.
func (w *world) done(op string, args any) wire.Done {
	w.t.Helper()
	d, out := w.serve(w.t.Context(), op, args)
	if out == nil {
		w.t.Fatal("no record writer")
	}
	return d
}

// local runs f on the state goroutine, for a look at the engine's memory.
func (w *world) local(f func()) {
	w.t.Helper()
	check(w.t, w.e.do(w.t.Context(), f))
}

// failWrites closes team id's store writer, so each store write after it fails until
// mendWrites opens it again.
func (w *world) failWrites(id paths.TeamID) {
	w.t.Helper()
	w.local(func() { check(w.t, w.e.teams[id].writer.Close()) })
}

func (w *world) mendWrites(id paths.TeamID) {
	w.t.Helper()
	w.local(func() {
		h := w.e.teams[id]
		var err error
		h.writer, err = state.NewStoreWriter(w.root, h.lock)
		check(w.t, err)
	})
}

// awaitDue waits until a timer due d from now is armed: the one the test means, whatever else
// (status.json's timer, SL1) is armed or re-armed meanwhile.
func (w *world) awaitDue(d time.Duration) {
	w.t.Helper()
	check(w.t, w.clk.AwaitDue(w.t.Context(), d))
}

// until polls the state goroutine until cond holds, and fails the test once every other
// goroutine is blocked and it still does not (leakcheck.Poll): nothing can change it then.
func (w *world) until(cond func() bool) {
	w.t.Helper()
	leakcheck.Poll(w.t, func() bool {
		var ok bool
		w.local(func() { ok = cond() })
		return ok
	})
}

func humanItem(id paths.TeamID, n int, sent int64, text string) team.Item {
	return team.Item{
		Pending: state.Pending{ID: evID(n), Room: proto.PurposeMain, Item: records.KindHuman, SentMS: sent, From: alice(id)},
		Verdict: proto.Verdict{Outcome: proto.Deliver, Event: proto.Event{ID: evID(n), OriginTs: sent}, Human: proto.Human{Body: text}},
	}
}

func TestNewRefusesAnIncompleteConfig(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	good := w.config(state.DeliverySocket)
	for name, mutate := range map[string]func(*Config){
		"no root":     func(c *Config) { c.Root = nil },
		"no run root": func(c *Config) { c.RunRoot = nil },
		"no clock":    func(c *Config) { c.Clock = nil },
		"no log":      func(c *Config) { c.Log = nil },
		"no team":     func(c *Config) { c.NewTeam = nil },
		"no ends":     func(c *Config) { c.NewEnds = nil },
		"no state":    func(c *Config) { c.OnState = nil },
		"no runtime":  func(c *Config) { c.Runtime = nil },
		"a delivery":  func(c *Config) { c.Delivery = "post" },
		"no run":      func(c *Config) { c.Run = paths.RunID{} },
		// n3d-D33: a missing forge checker is a wiring error, not a forge that did not answer.
		"no forge": func(c *Config) { c.Forge = nil },
	} {
		cfg := good
		mutate(&cfg)
		if _, err := New(cfg); err == nil {
			t.Errorf("%s: New succeeded", name)
		}
	}
	if w.e.Ends() == nil {
		t.Fatal("the engine has no ends")
	}
}

// The ends record into the engine for this link's run (EN1, 8a P6), and a team is told the run
// so a store of this run is not closed again (8a P5).
func TestTheEndsAndEachTeamAreMadeForThisRun(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	cfg := w.config(state.DeliverySocket)
	var got EndsConfig
	cfg.NewEnds = func(c EndsConfig) team.Ends {
		got = c
		return fakeEnds{}
	}
	e, err := New(cfg)
	check(t, err)
	if got.Engine != e || got.Run != w.run || got.Clock != w.clk || got.Log != w.log {
		t.Fatalf("the ends were made with %+v", got)
	}
	ops := tid(t, "ops")
	w.add(ops, encodeStore(t, w.newStore(ops)))
	if r := w.fake(ops).cfg.Run; r != w.run {
		t.Fatalf("the team was made for run %v, not %v", r, w.run)
	}
}

func TestACallAfterTheGoroutineEndedIsStopped(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	e, err := New(w.config(state.DeliverySocket))
	check(t, err)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	check(t, e.Run(ctx))
	if _, err := e.Load(tid(t, "ops"), agent(tid(t, "ops"), 1)); !errors.Is(err, ErrStopped) {
		t.Fatalf("Load after the end = %v, want ErrStopped", err)
	}
	if err := e.do(ctx, func() {}); !errors.Is(err, context.Canceled) && !errors.Is(err, ErrStopped) {
		t.Fatalf("do on an ended context = %v", err)
	}
	e.SetHealth(tid(t, "ops"), team.Health{})
	if d := e.Serve(t.Context(), wire.Request{Op: wire.OpRecv, Args: json.RawMessage(`{"team":null}`)}, &recorder{}); d.Exit != 1 {
		t.Fatalf("recv after the end = %+v, want internal", d)
	}
}

func TestALostLogLineIsCountedInTheNext(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	w.log.setFail(true)
	w.e.logf("one")
	w.e.logf("two")
	w.log.setFail(false)
	w.e.logf("three")
	if got := w.log.String(); got != "engine: 2 log lines were lost\nengine: three\n" {
		t.Fatalf("link.log = %q", got)
	}
}

// n3d-D4: the recovery is team.Engine's seam; for a team not held it is ErrRemoved, as every
// other team call is, so the team goroutine ends.
func TestN3dTheRecoveryOfATeamNotHeldIsRemoved(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	var eng team.Engine = w.e
	if err := eng.RecoverSends(t.Context(), tid(t, "ops"), &fakeNotices{}); !errors.Is(err, team.ErrRemoved) {
		t.Fatalf("RecoverSends = %v, want ErrRemoved", err)
	}
}
