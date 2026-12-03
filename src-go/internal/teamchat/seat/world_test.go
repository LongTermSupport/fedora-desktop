package seat

import (
	"context"
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/matrix"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/matrix/fakehs"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/testfiles"
)

// testPassword and otherPassword are random for each run (gate B: only random test keys).
var testPassword, otherPassword = rand.Text(), rand.Text()

var testStart = time.UnixMilli(1_800_000_000_000)

func mustSeatName(t *testing.T, s string) paths.SeatName {
	t.Helper()
	n, err := paths.ParseSeatName(s)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func mustKey(t *testing.T, hex string) paths.CheckoutKey {
	t.Helper()
	k, err := paths.ParseCheckoutKey(strings.Repeat(hex, 16))
	if err != nil {
		t.Fatal(err)
	}
	return k
}

// fakeClock is a clock that moves only when the code sleeps.
type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

func newClock() *fakeClock { return &fakeClock{now: testStart} }

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) Sleep(ctx context.Context, d time.Duration) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
	return nil
}

// homeserver is a running fakehs with the seat's account made, its password testPassword.
type homeserver struct {
	t      *testing.T
	hs     *fakehs.Server
	clock  *fakeClock
	userID string
}

func newHomeserver(t *testing.T, clock *fakeClock) *homeserver {
	t.Helper()
	hs := fakehs.New(fakehs.Options{ServerName: paths.ServerName(mustTeam(t)), Now: func() time.Time { return testStart }})
	if err := hs.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := hs.Stop(); err != nil {
			t.Error(err)
		}
	})
	return &homeserver{t: t, hs: hs, clock: clock, userID: hs.AddUser(testHandle, testPassword, false)}
}

// bundle is the seat's pool seat.json on this server.
func (h *homeserver) bundle() Bundle { return bundleAt(h.t, h.hs.URL()) }

// member is a client holding token on the server.
func (h *homeserver) member(token string) *matrix.Client {
	h.t.Helper()
	c, err := matrix.NewMember(matrix.Config{BaseURL: h.hs.URL(), Token: token, Clock: h.clock})
	if err != nil {
		h.t.Fatal(err)
	}
	h.t.Cleanup(c.Close)
	return c
}

// alive is whether token is a live token of the seat's account.
func (h *homeserver) alive(token string) bool {
	h.t.Helper()
	who, err := h.member(token).Whoami(h.t.Context())
	if e, failed := errors.AsType[*matrix.Error](err); failed && e.Errcode == "M_UNKNOWN_TOKEN" {
		return false
	}
	if err != nil {
		h.t.Fatalf("whoami: %v", err)
	}
	return who.UserID == h.userID
}

// stale is a token an earlier holder of the seat's device kept: a login as the device.
func (h *homeserver) stale() string {
	h.t.Helper()
	sess, err := h.member(signedOut).LoginDevice(h.t.Context(), testHandle, testPassword, paths.SeatDevice)
	if err != nil {
		h.t.Fatal(err)
	}
	return sess.AccessToken.Reveal()
}

// sessions is a fake of the session records: a name set true is restorable.
type sessions struct {
	mu   sync.Mutex
	live map[string]bool
	err  error
	// only, when set, is the one session whose record err breaks; empty breaks every record.
	only string
	// renamed is each earlier name's later name (Successors); renameErr breaks that answer.
	renamed   map[string]string
	renameErr error
}

func (s *sessions) Succeeds(later, earlier paths.SessionName, _ Seat) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.renameErr != nil {
		return false, s.renameErr
	}
	return s.renamed[earlier.String()] == later.String(), nil
}

// rename records later as the session earlier was renamed to.
func (s *sessions) rename(earlier, later string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.renamed == nil {
		s.renamed = map[string]string{}
	}
	s.renamed[earlier] = later
}

func (s *sessions) Restorable(n paths.SessionName) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.err != nil && (s.only == "" || s.only == n.String()) {
		return false, s.err
	}
	return s.live[n.String()], nil
}

// failFor breaks the record of session n alone, so a take for another session gets past ST0.
func (s *sessions) failFor(n string, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.only, s.err = n, err
}

func (s *sessions) set(n string, restorable bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.live == nil {
		s.live = map[string]bool{}
	}
	s.live[n] = restorable
}

// during marks n restorable while a take runs, as a launcher's record is (ST0), and returns
// the call that puts back what the test had set, so a session the test made over stays over.
func (s *sessions) during(n string) func() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.live == nil {
		s.live = map[string]bool{}
	}
	was, had := s.live[n]
	s.live[n] = true
	return func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if had {
			s.live[n] = was
		} else {
			delete(s.live, n)
		}
	}
}

func (s *sessions) fail(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.only, s.err = "", err
}

// announcer records each notice it is asked for and answers what the test set.
type announcer struct {
	mu      sync.Mutex
	asked   []Notice
	outcome Outcome
	err     error
}

func (a *announcer) Disconnected(_ context.Context, n Notice) (Outcome, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.asked = append(a.asked, n)
	return a.outcome, a.err
}

func (a *announcer) calls() []Notice {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]Notice(nil), a.asked...)
}

func (a *announcer) answer(o Outcome, err error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.outcome, a.err = o, err
}

// world is one owner's seat store under a temporary home, over a homeserver.
type world struct {
	*homeserver

	home     string
	key      paths.CheckoutKey
	store    *Store
	sessions *sessions
	notices  *announcer
	seat     Seat
	// probe is the creation probe a test put in place of the real one; nil until then.
	probe *reacher
}

func newWorld(t *testing.T) *world {
	t.Helper()
	clock := newClock()
	w := &world{
		homeserver: newHomeserver(t, clock), home: t.TempDir(), key: mustKey(t, "c0"),
		sessions: &sessions{}, notices: &announcer{outcome: Outcome{Posted: true}},
		seat: Seat{Team: mustTeam(t), Name: mustSeatName(t, testHandle)},
	}
	w.store = w.open()
	return w
}

func (w *world) config() Config {
	return Config{
		StateHome: filepath.Join(w.home, "state"), RuntimeDir: filepath.Join(w.home, "run"),
		Checkout: w.key, Clock: w.clock, Credential: Password{Clock: w.clock}, Sessions: w.sessions,
		Announcer: w.notices, Reach: VersionsReach{Clock: w.clock},
	}
}

// reopen replaces the world's store by one opened from the world's config as mod changes it.
func (w *world) reopen(mod func(*Config)) {
	w.t.Helper()
	cfg := w.config()
	mod(&cfg)
	s, err := Open(cfg)
	if err != nil {
		w.t.Fatal(err)
	}
	w.t.Cleanup(func() {
		if err := s.Close(); err != nil {
			w.t.Error(err)
		}
	})
	w.store = s
}

func (w *world) release(session string, leaving bool) error {
	w.t.Helper()
	return w.store.Release(w.t.Context(), Release{Seat: w.seat, Session: mustSession(w.t, session), Leaving: leaving})
}

// pool is the world's pool seat.
func (w *world) pool() paths.PoolSeat {
	return w.store.store.PoolSeat(w.key, w.seat.Team, w.seat.Name)
}

// sessionSeat is the world's seat in a session.
func (w *world) sessionSeat(session string) paths.Seat {
	return w.store.store.SessionSeat(mustSession(w.t, session), w.seat.Team)
}

// seed writes the pool record as a placement would: the password, then seat.json.
func (w *world) seed() {
	w.t.Helper()
	data, err := w.bundle().Encode()
	if err != nil {
		w.t.Fatal(err)
	}
	writeFile(w.t, w.pool().Password(), testPassword)
	writeFile(w.t, w.pool().Bundle(), string(data))
}

func (w *world) take(session string) Taken {
	w.t.Helper()
	got, err := w.tryTake(session, StateActive)
	if err != nil {
		w.t.Fatalf("take for %s: %v", session, err)
	}
	return got
}

func (w *world) tryTake(session string, state HandleState) (Taken, error) {
	w.t.Helper()
	a := w.lock()
	defer w.unlock(a)
	defer w.sessions.during(session)()
	return w.store.Take(w.t.Context(), a, Take{Seat: w.seat, Session: mustSession(w.t, session), State: state})
}

// keep holds a session's seat lock as its keeper would, with content as the lock's record.
func (w *world) keep(session, content string) func() {
	w.t.Helper()
	path := w.sessionSeat(session).Lock()
	f := testfiles.OpenFile(w.t, w.home, path, os.O_RDWR|os.O_CREATE, 0o600)
	if _, err := f.WriteString(content); err != nil {
		w.t.Fatal(err)
	}
	if err := unix.Flock(int(f.Fd()), unix.LOCK_EX); err != nil {
		w.t.Fatal(err)
	}
	var once sync.Once
	end := func() {
		once.Do(func() {
			if err := f.Close(); err != nil {
				w.t.Error(err)
			}
		})
	}
	w.t.Cleanup(end)
	return end
}

// open is a store over the world's config, closed when the test ends.
func (w *world) open() *Store {
	w.t.Helper()
	s, err := Open(w.config())
	if err != nil {
		w.t.Fatal(err)
	}
	w.t.Cleanup(func() {
		if err := s.Close(); err != nil {
			w.t.Error(err)
		}
	})
	return s
}

func (w *world) lock() *Alloc {
	w.t.Helper()
	a, err := w.store.Lock(w.t.Context())
	if err != nil {
		w.t.Fatal(err)
	}
	return a
}

func (w *world) unlock(a *Alloc) {
	w.t.Helper()
	if err := a.Unlock(); err != nil {
		w.t.Fatal(err)
	}
}
