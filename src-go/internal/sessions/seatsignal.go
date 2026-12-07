package sessions

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/fsx"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/state"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/tmuxccy"
)

// Plan 00265 R87: a host `cc --teams` session may have no ccy supervisor to show the operator's
// signal (cc runs one only where the checkout ships it and it is not opted out), but it is a
// team seat, and its teamchat keeper watches its control directory in the
// owner's seat store. notify writes the signal there (operator-signal.json, beside desired.json)
// and the seat's link delivers it into the session as teamchat's own delivery.

// isCCSession is a live cc session the listing names in full.
func isCCSession(s tmuxccy.Session) bool {
	return s.Name != "" && s.Path != "" && strings.HasPrefix(s.Name, "cc-")
}

// seatSignalFile is where the operator's signal reaches the host cc session name: its
// operator-signal.json, when its desired membership in the owner's seat store names a seat;
// "" when it names none, or the session has no desired membership (a cc session that is no
// team seat). A name no seat store can hold, or a desired file that cannot be read, is an error.
func (a *App) seatSignalFile(name string) (string, error) {
	session, err := paths.ParseSessionName(name)
	if err != nil {
		return "", err
	}
	stateHome, err := paths.StateHome(a.Getenv("HOME"), a.Getenv("XDG_STATE_HOME"))
	if err != nil {
		return "", fmt.Errorf("the state home: %w", err)
	}
	store, err := paths.SeatStore(stateHome)
	if err != nil {
		return "", err
	}
	data, err := readBounded(store.DesiredFile(session), state.MaxDesired)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	d, err := state.DecodeDesired(data)
	if err != nil {
		return "", err
	}
	if len(d.Seats) == 0 {
		return "", nil
	}
	return store.OperatorSignalFile(session), nil
}

// readBounded reads a regular file of at most limit bytes.
func readBounded(path string, limit int64) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file", path)
	}
	f, err := os.Open(filepath.Clean(path))
	if err != nil {
		return nil, err
	}
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err = errors.Join(err, f.Close()); err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("%s is over %d bytes", path, limit)
	}
	return data, nil
}

// ccSessions sorts the live cc sessions: one that is a team seat is an entry to tell by
// teamchat and a line naming it so; every other is named not shown, since only the supervisor
// reads the daemon's signal and shows the warning, and from here a cc session cannot be told
// to have one (cc-claude runs it where the checkout ships it, unless CCY_NO_SUPERVISOR=1).
func (a *App) ccSessions(sessions []tmuxccy.Session) (entries []projectInfo, seats, unshown []string) {
	for _, s := range sessions {
		if !isCCSession(s) {
			continue
		}
		file, err := a.seatSignalFile(s.Name)
		switch {
		case err != nil:
			unshown = append(unshown, "  not shown: "+s.Name+"  in "+s.Path+"  (its team seat membership could not be read: "+err.Error()+")")
		case file != "":
			entries = append(entries, projectInfo{Dir: s.Path, Sessions: []string{s.Name}, SeatSignal: file})
			seats = append(seats, "  told by teamchat: "+s.Name+"  in "+s.Path)
		default:
			unshown = append(unshown, "  not shown: "+s.Name+"  in "+s.Path)
		}
	}
	return entries, seats, unshown
}

// tellHostSeats writes the signal for each host seat entry, a fresh id each time, so its link
// delivers each once; a dry run says what it would write. A warning stops at the first seat it
// cannot tell, as deliverSignal stops at a project; a withdrawal carries on.
func (a *App) tellHostSeats(seats []projectInfo, kind string, minutes int, dryRun bool) error {
	sent := ""
	if minutes > 0 {
		sent = " (" + strconv.Itoa(minutes) + " min)"
	}
	failed := false
	for _, s := range seats {
		name := strings.Join(s.Sessions, ",")
		if dryRun {
			a.sayf("would tell %s %s%s by teamchat\n", name, kind, sent)
			continue
		}
		if err := a.writeSeatSignal(s.SeatSignal, kind, minutes); err != nil {
			a.fail("telling " + name + " " + kind + " by teamchat failed (" + err.Error() + ").")
			if kind != kindCancelled {
				return errReported
			}
			failed = true
			continue
		}
		a.sayf("told %s %s%s by teamchat\n", name, kind, sent)
	}
	if failed {
		return errReported
	}
	return nil
}

// writeSeatSignal writes one signal, with a fresh id, atomically into file.
func (a *App) writeSeatSignal(file, kind string, minutes int) error {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Errorf("draw a signal id: %w", err)
	}
	if kind == kindCancelled {
		minutes = 0
	}
	data, err := state.OperatorSignal{Kind: kind, Minutes: minutes, AtMS: a.Now().UnixMilli(), ID: hex.EncodeToString(b[:])}.Encode()
	if err != nil {
		return err
	}
	return fsx.WriteAtomic(file, "operator signal", data, 0o600)
}
