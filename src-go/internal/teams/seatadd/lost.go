package seatadd

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/proto"
)

// Listed is one enrolled handle `member list` answers (SPEC-seat-add S29), with its enrolment
// time and last sign-in in ms since the epoch; nil is not known, never "never".
type Listed struct {
	Handle      proto.Handle
	EnrolledMs  *int64
	LastLoginMs *int64
}

// listVersion is the version of member list's document this reader knows.
const listVersion = 1

// enrolledState is the roster state of a seat that can sign in.
const enrolledState = "enrolled"

// errNotThisList is a member list answer that is not for the team and prefix asked.
var errNotThisList = errors.New("the serving host's member list is not this checkout's")

// enrolledListed reads member list's document for team and pre (S29) and answers its enrolled
// handles in the document's order. An answer for another version, team or prefix, or naming a
// handle outside pre, is refused whole: a seat is never classified from a list it was not in.
func enrolledListed(doc []byte, team paths.TeamID, pre proto.Prefix) ([]Listed, error) {
	var answer struct {
		V       int    `json:"v"`
		Team    string `json:"team"`
		Prefix  string `json:"prefix"`
		Members []struct {
			Handle      string `json:"handle"`
			State       string `json:"state"`
			EnrolledMs  *int64 `json:"enrolled_ms"`
			LastLoginMs *int64 `json:"last_login_ms"`
		} `json:"members"`
	}
	if err := json.Unmarshal(doc, &answer); err != nil {
		return nil, fmt.Errorf("%w: its answer is not a document", errNotThisList)
	}
	if answer.V != listVersion || answer.Team != team.String() || answer.Prefix != pre.String() {
		return nil, fmt.Errorf("%w: it answered version %d, team %q, prefix %q", errNotThisList, answer.V, answer.Team, answer.Prefix)
	}
	var listed []Listed
	for _, m := range answer.Members {
		h, ok := proto.ParseHandle(m.Handle)
		if !ok || h.Prefix() != pre {
			return nil, fmt.Errorf("%w: it names %q under %s", errNotThisList, m.Handle, pre)
		}
		if m.State == enrolledState {
			listed = append(listed, Listed{Handle: h, EnrolledMs: m.EnrolledMs, LastLoginMs: m.LastLoginMs})
		}
	}
	return listed, nil
}

// lostHere is the listed handles no checkout's pool on this machine holds (S30): neither this
// checkout's nor another's. A seat a session holds keeps its pool record (PoolSeat.Held), so the
// pools alone say what this machine holds. A pool that cannot be read, or holds a name that is no
// checkout or seat, is an error, never "none held", which would offer a seat another checkout uses.
func lostHere(listed []Listed, store paths.Store, team paths.TeamID) ([]Listed, error) {
	held, err := machineSeats(store, team)
	if err != nil {
		return nil, err
	}
	var lost []Listed
	for _, l := range listed {
		if !held[l.Handle.String()] {
			lost = append(lost, l)
		}
	}
	return lost, nil
}

// machineSeats is the seat names of team in every checkout's pool in store.
func machineSeats(store paths.Store, team paths.TeamID) (map[string]bool, error) {
	entries, err := os.ReadDir(store.Pool())
	if errors.Is(err, os.ErrNotExist) {
		return map[string]bool{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read the pools on this machine: %w", err)
	}
	held := map[string]bool{}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		key, err := paths.ParseCheckoutKey(e.Name())
		if err != nil {
			return nil, fmt.Errorf("read the pools on this machine: %s is not a checkout's pool: %w", e.Name(), err)
		}
		if err := teamSeats(store.PoolTeam(key, team), held); err != nil {
			return nil, fmt.Errorf("read the pool of checkout %s: %w", key, err)
		}
	}
	return held, nil
}

// placingSuffix joins a seat name to the claim of a placement in progress (paths.PoolClaim).
const placingSuffix = ".new-"

// teamSeats adds to held the seat of every directory in one checkout's team pool, a seat being
// placed (its claim) included: reissuing it would sign out a credential mid-placement. Unlike
// system.PoolSeats, a name that is no seat is an error, not skipped, since skipping would offer
// that seat as lost.
func teamSeats(dir string, held map[string]bool) error {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		name := e.Name()
		if i := strings.Index(name, placingSuffix); i >= 0 {
			name = name[:i]
		}
		seat, err := paths.ParseSeatName(name)
		if err != nil {
			return fmt.Errorf("%s is not a seat: %w", e.Name(), err)
		}
		held[seat.String()] = true
	}
	return nil
}
