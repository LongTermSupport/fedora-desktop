package seat

import (
	"errors"
	"path/filepath"
	"testing"
)

func (w *world) forget(seat Seat) (bool, error) {
	w.t.Helper()
	return w.store.Forget(w.t.Context(), seat)
}

// Plan 00265 R75: a free pool seat of a retired team is forgotten on the owner's word: its
// directory goes to the pool quarantine whole, its credential unlinked there, so no chooser
// offers the team again; no server is contacted.
func TestForgetQuarantinesAFreePoolSeat(t *testing.T) {
	w := newWorld(t)
	w.seed()
	spy := w.spy()
	credential := filepath.Base(w.store.credentialPath(w.pool()))
	forgotten, err := w.forget(w.seat)
	if err != nil || !forgotten {
		t.Fatalf("forget: %v, %v", forgotten, err)
	}
	if exists(t, w.pool().Dir()) {
		t.Errorf("the pool seat is still there")
	}
	q := quarantined(t, w)
	if len(q) != 1 || !exists(t, q[0]+"/seat.json") || exists(t, q[0]+"/"+credential) {
		t.Errorf("quarantine %v: want the seat with its seat.json and without its %s", q, credential)
	}
	if spy.calls() != 0 || len(w.notices.calls()) != 0 {
		t.Errorf("the forget contacted the server: %d retires, %d notices", spy.calls(), len(w.notices.calls()))
	}
}

// A seat that is not in the pool is nothing to do, and no error.
func TestForgetMissingSeat(t *testing.T) {
	w := newWorld(t)
	if forgotten, err := w.forget(w.seat); err != nil || forgotten {
		t.Fatalf("forget: %v, %v", forgotten, err)
	}
}

// A held seat is refused and left as it is: a session holds it, and only a release (or an
// abandon) ends a holding.
func TestForgetRefusesAHeldSeat(t *testing.T) {
	w := newWorld(t)
	w.seed()
	w.take("s1")
	forgotten, err := w.forget(w.seat)
	if !errors.Is(err, ErrHeld) || forgotten {
		t.Fatalf("forget: %v, %v; want ErrHeld", forgotten, err)
	}
	if !exists(t, w.pool().Held()) || len(quarantined(t, w)) != 0 {
		t.Errorf("a held seat was touched")
	}
}
