package paths

import (
	"fmt"
	"strconv"
	"strings"
)

// FloorAccountData is the room account data type of a seat's resume marker (B 2.3.2).
const FloorAccountData = MatrixPrefix + "floor"

// storeAsidePrefix starts the name a set-aside store is renamed to, followed by the time in
// milliseconds (B 2.3.2, SPEC-n3 SA1).
const storeAsidePrefix = storeFile + ".aside-"

const storeFile = "store.json"

const passwordFile = "password"

// Failures is the seat's failed delivery record (Plan 00018): one JSON record per line, beside
// the store and never inside it. It is read only through the failures package.
func (s Seat) Failures() string { return s.Dir() + "/failures.jsonl" }

// FailuresAside is the name the seat's failures file is set aside as at ms, a positive time, when
// it does not read cleanly. No reader opens it.
func (s Seat) FailuresAside(ms int64) string {
	if ms <= 0 {
		panic("paths: a failures file set aside at a time that is not positive")
	}
	return s.Failures() + ".aside-" + strconv.FormatInt(ms, 10)
}

// Sessions is the directory of the ccy sessions' seats in the seat store.
func (s Store) Sessions() string { return s.Root() + "/sessions" }

// StoreAside is the name the seat's store is set aside as at ms, a positive time.
func (s Seat) StoreAside(ms int64) string {
	if ms <= 0 {
		panic("paths: a store set aside at a time that is not positive")
	}
	return s.Dir() + "/" + storeAsidePrefix + strconv.FormatInt(ms, 10)
}

// StateSeat is team t's seat under the state root state, given whole: the directory a
// `seat set-aside --state` acts on, such as a ccy session's seats on the host (SPEC-n3 SA1).
func StateSeat(state string, t TeamID) (Seat, error) {
	if err := checkBase("state", state); err != nil {
		return Seat{}, err
	}
	return Seat{dir: state + "/" + t.text()}, nil
}

// Password is where a password credential would sit in a member's seat directory, beside
// seat.json, as it sits in a pool seat. No member file is ever written there: a password
// bundle in a member's seat directory is refused (SPEC-n3 MS3).
func (s Seat) Password() string { return s.Dir() + "/" + passwordFile }

// GuestUnitFile is a seat's session unit file in the guest, which the host writes (n3-D3,
// C 3.9.4).
func GuestUnitFile(team TeamID, checkout string, seat int) string {
	return systemdDir + "/" + SessionUnit(team, checkout, seat)
}

// GuestUnitWantsLink is the unit's link in multi-user.target.wants that an earlier apply made
// (n3-D3); apply removes it, since the session starts only on demand (Plan 00257).
func GuestUnitWantsLink(team TeamID, checkout string, seat int) string {
	return systemdDir + "/multi-user.target.wants/" + SessionUnit(team, checkout, seat)
}

// GuestTmuxSession is the tmux session a seat's unit starts: the unit's name less `.service`.
func GuestTmuxSession(team TeamID, checkout string, seat int) string {
	return strings.TrimSuffix(SessionUnit(team, checkout, seat), ".service")
}

// GuestTmuxSocket is the seat's own tmux server (`tmux -S`), so each unit's pane is in its own
// cgroup (C 3.9.1).
func GuestTmuxSocket(k SeatKey) string { return GuestRuntimeDir(k) + "/tmux.sock" }

// GuestUnitRunRoot is the run root of a seat's unit sessions: LXCLayout's under the unit's
// XDG_RUNTIME_DIR (n3-D8, C 3.9.2 step 4).
func GuestUnitRunRoot(k SeatKey) string { return runRootUnder(GuestRuntimeDir(k)) }

// GuestLoginRunRoot is the run root under a guest user's login runtime directory, where a
// hand-run `service: false` seat's sessions are (n3-D8, LX5).
func GuestLoginRunRoot(uid int) (string, error) {
	if uid <= 0 {
		return "", fmt.Errorf("%w uid: must be positive", ErrInvalid)
	}
	return runRootUnder("/run/user/" + strconv.Itoa(uid)), nil
}

// ParseGuestRuntimeDirName reads the seat key of a unit's runtime directory, a name in the
// guest's /run, so the kit scan lists the units' run roots by this grammar alone.
func ParseGuestRuntimeDirName(name string) (SeatKey, error) {
	text, ok := strings.CutPrefix(name, guestSessionPrefix)
	if !ok {
		return SeatKey{}, fmt.Errorf("%w runtime directory name: not %s<key>", ErrInvalid, guestSessionPrefix)
	}
	return ParseSeatKey(text)
}
