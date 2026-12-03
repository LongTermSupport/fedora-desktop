package seat

import (
	"errors"
	"io/fs"
	"net/http"
	"os"
	"strings"
	"syscall"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/matrix/fakehs"
)

// ST2, ST4, ST5: a take writes held/ and the session's copy; the pool record is untouched.
func TestTakeWritesHeldAndTheSessionCopy(t *testing.T) {
	w := newWorld(t)
	w.seed()
	poolBefore := w.readFile(w.pool().Bundle())
	got := w.take("s1")
	held, err := decodeHeldRecord([]byte(w.readFile(w.pool().HeldRecord())))
	if err != nil || held.Session.String() != "s1" || held.Claim != got.Claim || held.SinceMS != testStart.UnixMilli() {
		t.Errorf("held.json %+v, %v (claim %s)", held, err, got.Claim)
	}
	token := w.readFile(w.pool().HeldToken())
	if !w.alive(token) {
		t.Errorf("the held token is dead")
	}
	bundle, err := DecodeHeldBundle([]byte(w.readFile(w.pool().HeldBundle())))
	if err != nil || bundle.Claim != got.Claim || bundle.ReleasedMS != nil || encode(t, bundle.Bundle) != encode(t, w.bundle()) {
		t.Errorf("held seat.json %+v, %v", bundle, err)
	}
	seat := w.sessionSeat("s1")
	if got.Dir != seat.Dir() || w.readFile(seat.Token()) != token || w.readFile(seat.Bundle()) != w.readFile(w.pool().HeldBundle()) {
		t.Errorf("the session copy differs from held/")
	}
	if w.readFile(w.pool().Bundle()) != poolBefore {
		t.Errorf("the take changed the pool's seat.json")
	}
}

// SW1: every directory a take makes is 0700, every file 0600.
func TestTakeModes(t *testing.T) {
	w := newWorld(t)
	w.seed()
	w.take("s1")
	seat := w.sessionSeat("s1")
	for _, path := range []string{seat.Dir(), w.pool().Held(), w.store.store.Session(mustSession(t, "s1"))} {
		if mode(t, path).Perm() != 0o700 {
			t.Errorf("%s is %v", path, mode(t, path))
		}
	}
	for _, path := range []string{seat.Token(), seat.Bundle(), w.pool().HeldRecord(), w.pool().HeldToken(), w.pool().HeldBundle()} {
		if mode(t, path).Perm() != 0o600 {
			t.Errorf("%s is %v", path, mode(t, path))
		}
	}
}

// ST6: after a take every token the seat's device had is dead, its release run or not.
func TestTakeEndsEveryEarlierToken(t *testing.T) {
	w := newWorld(t)
	w.seed()
	stale := w.stale()
	first := w.take("s1")
	firstToken := w.readFile(first.Dir + "/token")
	if err := os.RemoveAll(w.pool().Held()); err != nil {
		t.Fatal(err)
	}
	second := w.take("s2")
	if w.alive(stale) || w.alive(firstToken) {
		t.Errorf("a token minted before the take is live")
	}
	if !w.alive(w.readFile(second.Dir + "/token")) {
		t.Errorf("the take's own token is dead")
	}
}

// ST4: the session copy carries the seat's last release time.
func TestTakeCarriesReleasedMS(t *testing.T) {
	w := newWorld(t)
	w.seed()
	writeFile(t, w.pool().ReleasedRecord(), `{"v":1,"claim":"00112233aabbccdd","released_ms":77}`)
	got := w.take("s1")
	bundle, err := DecodeHeldBundle([]byte(w.readFile(got.Dir + "/seat.json")))
	if err != nil || bundle.ReleasedMS == nil || *bundle.ReleasedMS != 77 {
		t.Errorf("released_ms %+v, %v", bundle, err)
	}
	if err := os.WriteFile(w.pool().ReleasedRecord(), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(w.pool().Held()); err != nil {
		t.Fatal(err)
	}
	if _, err := w.tryTake("s2", StateActive); !errors.Is(err, ErrInvalid) {
		t.Errorf("an undecodable released.json: %v", err)
	}
	if err := os.Remove(w.pool().ReleasedRecord()); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(w.pool().ReleasedRecord(), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(w.pool().Held()); err != nil {
		t.Fatal(err)
	}
	if _, err := w.tryTake("s2", StateActive); err == nil {
		t.Errorf("a released.json that is a directory was taken as none")
	}
}

// ST1: the handle's state decides; a retired seat's pool directory goes to quarantine.
func TestTakeByHandleState(t *testing.T) {
	w := newWorld(t)
	w.seed()
	for state, want := range map[HandleState]error{
		StateParked: ErrReturn, StateLost: ErrReturn, StateNeedsReissue: ErrReissue,
	} {
		if _, err := w.tryTake("s1", state); !errors.Is(err, want) {
			t.Errorf("state %d: %v, want %v", state, err, want)
		}
	}
	if exists(t, w.pool().Held()) {
		t.Errorf("a refused take made held/")
	}
	if _, err := w.tryTake("s1", HandleState(99)); err == nil {
		t.Errorf("an unknown state was taken")
	}
	if _, err := w.tryTake("s1", StateRetired); !errors.Is(err, ErrRetired) {
		t.Fatalf("retired: %v", err)
	}
	if exists(t, w.pool().Dir()) {
		t.Errorf("the retired seat's pool directory is still in the pool")
	}
	moved := quarantined(t, w)
	if len(moved) != 1 || !exists(t, moved[0]+"/seat.json") || exists(t, moved[0]+"/password") {
		t.Errorf("quarantine %v", moved)
	}
}

// ST1: a retired seat that a live session still holds is ErrHeld and stays in the pool; once
// that session is over, its holding is released (its token ended) before the pool record goes.
func TestTakeOfARetiredSeatThatIsHeld(t *testing.T) {
	w := newWorld(t)
	w.seed()
	w.take("s1")
	token := w.readFile(w.pool().HeldToken())
	end := w.keep("s1", lockRecord)
	if _, err := w.tryTake("s2", StateRetired); !errors.Is(err, ErrHeld) {
		t.Errorf("a retired seat a live session holds: %v", err)
	}
	if !exists(t, w.pool().HeldToken()) || !w.alive(token) {
		t.Errorf("the live holding was moved or ended")
	}
	end()
	if _, err := w.tryTake("s2", StateRetired); !errors.Is(err, ErrRetired) {
		t.Fatalf("retired: %v", err)
	}
	if w.alive(token) || exists(t, w.pool().Dir()) {
		t.Errorf("the ended holding's token survived, or the pool record stayed")
	}
	for _, dir := range quarantined(t, w) {
		if exists(t, dir+"/token") || exists(t, dir+"/held/token") {
			t.Errorf("a token left in quarantine at %s", dir)
		}
	}
}

// quarantined are the directories in the world's pool quarantine for its seat's team.
func quarantined(t *testing.T, w *world) []string {
	t.Helper()
	base := w.store.store.Released() + "/pool/" + w.key.String() + "/" + w.seat.Team.String()
	entries, err := os.ReadDir(base)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	out := make([]string, 0, len(entries))
	for _, e := range entries {
		if !strings.HasPrefix(e.Name(), w.seat.Name.String()+"-") {
			t.Errorf("quarantine entry %s", e.Name())
		}
		out = append(out, base+"/"+e.Name())
	}
	return out
}

// ST1: a record without its credential or seat.json, or with a leftover claim, is refused.
func TestTakeRefusesAnIncompleteRecordOrALeftover(t *testing.T) {
	w := newWorld(t)
	if _, err := w.tryTake("s1", StateActive); !errors.Is(err, ErrIncomplete) {
		t.Errorf("no pool record: %v", err)
	}
	w.seed()
	if err := os.Remove(w.pool().Password()); err != nil {
		t.Fatal(err)
	}
	if _, err := w.tryTake("s1", StateActive); !errors.Is(err, ErrIncomplete) {
		t.Errorf("no password: %v", err)
	}
	w.seed()
	other := mustSeatName(t, "repo.2+site.podman")
	other1 := w.store.store.PoolSeat(w.key, w.seat.Team, other)
	writeFile(t, other1.Bundle(), w.readFile(w.pool().Bundle()))
	writeFile(t, other1.Password(), testPassword)
	a := w.lock()
	defer w.sessions.during("s1")()
	if _, err := w.store.Take(t.Context(), a, Take{Seat: Seat{Team: w.seat.Team, Name: other}, Session: mustSession(t, "s1"), State: StateActive}); !errors.Is(err, ErrInvalid) {
		t.Errorf("a record naming another handle: %v", err)
	}
	w.unlock(a)
	leftover := w.pool().Dir() + ".new-00112233aabbccdd"
	if err := os.Mkdir(leftover, 0o700); err != nil {
		t.Fatal(err)
	}
	_, err := w.tryTake("s2", StateActive)
	if !errors.Is(err, ErrLeftover) || !strings.Contains(err.Error(), leftover) || !strings.Contains(err.Error(), "member reissue") {
		t.Errorf("a leftover claim: %v", err)
	}
}

// ST1: a held/ whose held.json is missing or broken is a take that died; it goes to quarantine,
// any token in it unlinked.
func TestTakeQuarantinesABrokenHeld(t *testing.T) {
	w := newWorld(t)
	w.seed()
	writeFile(t, w.pool().HeldToken(), "dead")
	writeFile(t, w.pool().HeldRecord(), "{")
	w.take("s1")
	moved := quarantined(t, w)
	if len(moved) != 1 || w.readFile(moved[0]+"/held.json") != "{" || exists(t, moved[0]+"/token") {
		t.Errorf("quarantine %v", moved)
	}
}

// ST0: a take for a session with no session record is ErrNoRecord, before anything is read or
// made: the sweep releases a holding whose session is not restorable, so the seat would be
// moved out from under the session a minute later (fedora-desktop#393). An unreadable record
// refuses the take too.
func TestTakeRefusesASessionWithNoRecord(t *testing.T) {
	w := newWorld(t)
	w.seed()
	a := w.lock()
	_, err := w.store.Take(t.Context(), a, Take{Seat: w.seat, Session: mustSession(t, "s1"), State: StateActive})
	w.unlock(a)
	if !errors.Is(err, ErrNoRecord) || !strings.Contains(err.Error(), "s1") {
		t.Fatalf("a session with no record: %v", err)
	}
	for _, path := range []string{w.pool().Held(), w.store.store.Session(mustSession(t, "s1"))} {
		if _, err := os.Lstat(path); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s after a refused take: %v", path, err)
		}
	}
	w.sessions.fail(errors.New("unreadable record"))
	a = w.lock()
	_, err = w.store.Take(t.Context(), a, Take{Seat: w.seat, Session: mustSession(t, "s1"), State: StateActive})
	w.unlock(a)
	if err == nil || errors.Is(err, ErrNoRecord) || !strings.Contains(err.Error(), "unreadable record") {
		t.Errorf("an unreadable session record: %v", err)
	}
	w.sessions.fail(nil)
	w.sessions.set("s1", true)
	if _, err := w.tryTake("s1", StateActive); err != nil {
		t.Errorf("a session with its record: %v", err)
	}
}

// ST1: a seat held by a live or restorable session is ErrHeld; an unreadable record of the
// holding session refuses the take without calling the seat held.
func TestTakeRefusesAHeldSeat(t *testing.T) {
	w := newWorld(t)
	w.seed()
	w.take("s1")
	end := w.keep("s1", `{"v":1,"run":"0123456789abcdef","started_ms":1}`)
	if _, err := w.tryTake("s2", StateActive); !errors.Is(err, ErrHeld) {
		t.Errorf("a seat with its lock held: %v", err)
	}
	end()
	w.sessions.set("s1", true)
	if _, err := w.tryTake("s2", StateActive); !errors.Is(err, ErrHeld) {
		t.Errorf("a seat held by a restorable session: %v", err)
	}
	w.sessions.failFor("s1", errors.New("unreadable record"))
	if _, err := w.tryTake("s2", StateActive); err == nil || errors.Is(err, ErrHeld) ||
		!strings.Contains(err.Error(), "the record of session s1") {
		t.Errorf("an unreadable record of the holding session: %v", err)
	}
}

// Plan 00266 Task B.5 (#448 defect 2): a seat held by the session's own earlier name (a rename,
// as ccy 3.124.55's session-name change made) is the renamed session's to take once the earlier
// name is proven dead (its keeper does not hold the seat lock): the earlier holding is released
// and the take goes on. A live earlier name, a session that is no earlier name of the taker, and
// a rename that cannot be told keep the seat held.
func TestTakeReleasesTheHoldOfTheSessionsEarlierName(t *testing.T) {
	w := newWorld(t)
	w.seed()
	w.take("old")
	w.sessions.set("old", true)
	end := w.keep("old", `{"v":1,"run":"0123456789abcdef","started_ms":1}`)
	w.sessions.rename("old", "new")
	if _, err := w.tryTake("new", StateActive); !errors.Is(err, ErrHeld) {
		t.Errorf("an earlier name that is live: %v", err)
	}
	end()
	if _, err := w.tryTake("other", StateActive); !errors.Is(err, ErrHeld) {
		t.Errorf("a session that is no later name of the holder: %v", err)
	}
	w.sessions.renameErr = errors.New("registry unreadable")
	// Held, so the launchers still give the ways on, with the cause beside it.
	if _, err := w.tryTake("new", StateActive); !errors.Is(err, ErrHeld) || !strings.Contains(err.Error(), "registry unreadable") ||
		!strings.Contains(err.Error(), "by session old") {
		t.Errorf("a rename that cannot be told: %v", err)
	}
	w.sessions.renameErr = nil
	if _, err := w.tryTake("new", StateActive); err != nil {
		t.Fatalf("the renamed session's take: %v", err)
	}
	rec, err := decodeHeldRecord([]byte(w.readFile(w.pool().HeldRecord())))
	if err != nil {
		t.Fatal(err)
	}
	if rec.Session.String() != "new" {
		t.Errorf("held/ names %s, want new", rec.Session)
	}
}

// ST3: a refused first login removes held/; any other failure leaves it.
func TestTakeMintFailures(t *testing.T) {
	w := newWorld(t)
	w.seed()
	if err := os.WriteFile(w.pool().Password(), []byte(otherPassword), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := w.tryTake("s1", StateActive); !errors.Is(err, ErrReissue) {
		t.Fatalf("a reset password: %v", err)
	}
	if exists(t, w.pool().Held()) {
		t.Errorf("held/ kept after a refused login")
	}
	if err := os.WriteFile(w.pool().Password(), []byte(testPassword), 0o600); err != nil {
		t.Fatal(err)
	}
	w.hs.Inject(fakehs.Fault{Method: http.MethodPost, Path: "/logout", Status: http.StatusBadGateway})
	if _, err := w.tryTake("s1", StateActive); err == nil || errors.Is(err, ErrReissue) {
		t.Fatalf("a failed logout: %v", err)
	}
	if !exists(t, w.pool().HeldRecord()) || exists(t, w.pool().HeldToken()) {
		t.Errorf("held/ after a failed mint")
	}
	if err := os.WriteFile(w.pool().Password(), []byte("two words"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(w.pool().Held()); err != nil {
		t.Fatal(err)
	}
	if _, err := w.tryTake("s1", StateActive); !errors.Is(err, ErrInvalid) {
		t.Errorf("a password that is not a credential: %v", err)
	}
}

// ST1, ST5, n2c-D12: anything already at the session's seat directory is ErrHeld, naming the
// path, before held/ is made; it is looked at, never opened, so a FIFO cannot hold the take.
func TestTakeRefusesAPlantedSessionSeat(t *testing.T) {
	for name, plant := range map[string]func(path string) error{
		"directory": func(p string) error { return os.Mkdir(p, 0o700) },
		"link":      func(p string) error { return os.Symlink(os.TempDir(), p) },
		"fifo":      func(p string) error { return syscall.Mkfifo(p, 0o600) },
	} {
		w := newWorld(t)
		w.seed()
		path := w.sessionSeat("s1").Dir()
		writeFile(t, path+".x", "")
		if err := plant(path); err != nil {
			t.Fatal(err)
		}
		_, err := w.tryTake("s1", StateActive)
		if !errors.Is(err, ErrHeld) || !strings.Contains(err.Error(), path) {
			t.Errorf("%s: %v", name, err)
		}
		if exists(t, w.pool().Held()) {
			t.Errorf("%s: held/ was made for a take refused at step 1", name)
		}
	}
}

// SL1: a take needs its own store's allocation lock, held.
func TestATakeNeedsItsOwnStoresLock(t *testing.T) {
	w := newWorld(t)
	w.seed()
	other := w.open()
	a, err := other.Lock(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer w.unlock(a)
	take := Take{Seat: w.seat, Session: mustSession(t, "s1"), State: StateActive}
	if _, err := w.store.Take(t.Context(), a, take); !errors.Is(err, ErrNotLocked) {
		t.Errorf("a take under another store's lock: %v", err)
	}
	if _, err := w.store.Take(t.Context(), nil, take); !errors.Is(err, ErrNotLocked) {
		t.Errorf("a take with no lock: %v", err)
	}
}
