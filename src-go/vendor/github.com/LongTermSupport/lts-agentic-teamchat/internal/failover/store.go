package failover

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/LongTermSupport/lts-agentic-teamchat/state"
)

// Stamp is where the boot clock stood when the runs were last saved: the boot, the boot clock
// (which counts a suspended host's time too) and when the homeserver's unit last started. Two
// stamps tell whether the runs continue; the wall clock is never compared.
type Stamp struct {
	BootID            string
	BootMS            int64
	HomeserverSinceMS int64
}

// Saved is what the tick keeps between its runs.
type Saved struct {
	State State
	Stamp Stamp
}

// fileVersion is the version of the runs file.
const fileVersion = 1

// fileMax caps the runs file as it is read.
const fileMax = 1 << 12

// periodsOfGap is how many tick periods may pass between two ticks before the runs do not
// continue.
const periodsOfGap = 3

// file is the runs file as it is written.
type file struct {
	V         int     `json:"v"`
	Primary   runFile `json:"primary"`
	Standby   runFile `json:"standby"`
	Handbacks int     `json:"handbacks"`
	Quiet     int     `json:"quiet"`
	BootID    string  `json:"boot_id"`
	BootMS    int64   `json:"boot_ms"`
	HSSinceMS int64   `json:"hs_since_ms"`
}

type runFile struct {
	Presence string `json:"presence"`
	Count    int    `json:"count"`
}

// Load reads the saved runs at path; found is false when there is no file. A file that is not the
// tick's own, in a version it knows, with values it could have written, is an error.
func Load(path string) (Saved, bool, error) {
	raw, found, err := state.ReadFile(path, fileMax)
	if err != nil || !found {
		return Saved{}, false, err
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var f file
	if err := dec.Decode(&f); err != nil {
		return Saved{}, false, fmt.Errorf("failover: %s: %w", path, err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return Saved{}, false, fmt.Errorf("failover: %s: data after the record", path)
	}
	saved, err := f.saved()
	if err != nil {
		return Saved{}, false, fmt.Errorf("failover: %s: %w", path, err)
	}
	return saved, true, nil
}

// saved is f as the tick's state, refused when a value is one the tick never writes.
func (f file) saved() (Saved, error) {
	if f.V != fileVersion {
		return Saved{}, fmt.Errorf("version %d, which this tick does not know", f.V)
	}
	primary, err := f.Primary.run("primary")
	if err != nil {
		return Saved{}, err
	}
	standby, err := f.Standby.run("standby")
	if err != nil {
		return Saved{}, err
	}
	if f.Handbacks < 0 || f.Quiet < 0 {
		return Saved{}, errors.New("a negative hand-back or quiet count")
	}
	if f.BootID == "" || f.BootMS < 0 || f.HSSinceMS < 0 {
		return Saved{}, errors.New("a stamp with no boot, or a negative time")
	}
	return Saved{
		State: State{Primary: primary, Standby: standby, Handbacks: f.Handbacks, Quiet: f.Quiet},
		Stamp: Stamp{BootID: f.BootID, BootMS: f.BootMS, HomeserverSinceMS: f.HSSinceMS},
	}, nil
}

// run is r as a seat's run: online or not online with a count from 1 to RunCap, or no run.
func (r runFile) run(seat string) (Run, error) {
	p := Presence(r.Presence)
	switch {
	case p == "" && r.Count == 0:
		return Run{}, nil
	case (p == Online || p == NotOnline) && r.Count >= 1 && r.Count <= RunCap:
		return Run{Presence: p, Count: r.Count}, nil
	}
	return Run{}, fmt.Errorf("the %s run is %q for %d readings", seat, r.Presence, r.Count)
}

// Save writes the saved runs to path, mode 0640 and group gid (-1 for none), refusing what Load
// would refuse.
func Save(path string, s Saved, gid int) error {
	f := file{
		V:       fileVersion,
		Primary: runFile{Presence: string(s.State.Primary.Presence), Count: s.State.Primary.Count},
		Standby: runFile{Presence: string(s.State.Standby.Presence), Count: s.State.Standby.Count},

		Handbacks: s.State.Handbacks, Quiet: s.State.Quiet,
		BootID: s.Stamp.BootID, BootMS: s.Stamp.BootMS, HSSinceMS: s.Stamp.HomeserverSinceMS,
	}
	if _, err := f.saved(); err != nil {
		return fmt.Errorf("failover: not saved: %w", err)
	}
	raw, err := json.Marshal(f)
	if err != nil {
		return fmt.Errorf("failover: %w", err)
	}
	return state.WriteFile(path, append(raw, '\n'), 0o640, gid)
}

// Broken is whether the runs do not continue from prev to now: no earlier stamp, another boot, a
// homeserver that restarted, a boot clock that went back, or more than three tick periods since
// prev.
func Broken(prev, now Stamp, period time.Duration) bool {
	if prev == (Stamp{}) || prev.BootID != now.BootID || prev.HomeserverSinceMS != now.HomeserverSinceMS {
		return true
	}
	gap := now.BootMS - prev.BootMS
	return gap < 0 || gap > periodsOfGap*period.Milliseconds()
}
