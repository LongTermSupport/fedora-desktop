package seatadd

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/placeissued"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/proto"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/flow"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/ui"
)

// Listed is one enrolled handle `member list` answers (SPEC-seat-add S29), with its enrolment
// time and last activity in ms since the epoch; nil is no record yet, never "never".
type Listed struct {
	Handle       proto.Handle
	EnrolledMs   *int64
	LastActiveMs *int64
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
			Handle       string `json:"handle"`
			State        string `json:"state"`
			EnrolledMs   *int64 `json:"enrolled_ms"`
			LastActiveMs *int64 `json:"last_active_ms"`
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
			listed = append(listed, Listed{Handle: h, EnrolledMs: m.EnrolledMs, LastActiveMs: m.LastActiveMs})
		}
	}
	return listed, nil
}

// LostHeadless is a lost seat with no terminal to choose at (S33, 78); it says S33's words.
type LostHeadless struct{ Team paths.TeamID }

func (e *LostHeadless) Error() string {
	return "a seat of team " + e.Team.String() + " this checkout used before is enrolled but not on this machine. " +
		"Run ccy-teams seats add " + e.Team.String() + " at a terminal to choose: recover it, or add a new one"
}

// ErrCancelled is a person leaving the question (130).
var ErrCancelled = errors.New("cancelled at the question")

// The rows of S31's question; recoverOne names the one lost seat, each of several is told apart
// by recoverRow.
const (
	rowRecoverOne = "Recover that seat"
	rowAddNew     = "Add a new seat"
	tagAddNew     = "new"
	consequence   = "It keeps its history; anything still signed in with the old credential is signed out."
)

// lost lists pre's seats of team through issuer (S29) and answers the enrolled ones no pool on
// this machine holds (S30).
func (a *Adder) lost(ctx context.Context, issuer Issuer, store paths.Store, team paths.TeamID, pre proto.Prefix) ([]Listed, error) {
	doc, err := issuer.List(ctx, team, pre)
	var listed []Listed
	if err == nil {
		listed, err = enrolledListed(doc, team, pre)
	}
	if err != nil {
		return nil, fmt.Errorf("the seats of team %s this checkout used before could not be listed: %w", team, err)
	}
	return lostHere(listed, store, team)
}

// chooseLost is the lost seat to recover (recovering true), or a new seat to add: with none lost,
// a new seat unasked; at a terminal, S31's question; headless, LostHeadless.
func (a *Adder) chooseLost(ctx context.Context, team paths.TeamID, lost []Listed) (handle proto.Handle, recovering bool, err error) {
	if len(lost) == 0 {
		return proto.Handle{}, false, nil
	}
	if a.Interactive == nil || a.Pick == nil || !a.Interactive() {
		return proto.Handle{}, false, &LostHeadless{Team: team}
	}
	spec := ui.PickSpec{Title: flow.TeamsCrumb, Rows: []string{rowRecoverOne}, Tags: []string{lost[0].Handle.String()}}
	question := "A seat of team " + team.String() + " for this repository on this machine " + enrolledWords(lost[0]) +
		", but its credential is not on this machine. Give it a new credential? " + consequence
	if len(lost) > 1 {
		spec.Rows, spec.Tags = nil, nil
		for _, l := range lost {
			spec.Rows, spec.Tags = append(spec.Rows, "Recover the seat "+toldApart(l)), append(spec.Tags, l.Handle.String())
		}
		question = strconv.Itoa(len(lost)) + " seats of team " + team.String() + " for this repository on this machine are enrolled, " +
			"but their credentials are not on this machine. Give one a new credential? " + consequence
	}
	spec.Rows, spec.Tags = append(spec.Rows, rowAddNew), append(spec.Tags, tagAddNew)
	spec.Header = ui.Header("Enter choose   Esc or q exit", question)
	heading := flow.Here(team.String(), "Add a seat")
	if a.launch {
		spec.Title, heading = flow.LaunchCrumb, flow.LaunchTeam(1, 1, team.String())
	}
	picked, err := a.Pick(ctx, heading, spec)
	switch {
	case errors.Is(err, ui.ErrLeave):
		return proto.Handle{}, false, ErrCancelled
	case err != nil:
		return proto.Handle{}, false, fmt.Errorf("the question about a seat this checkout used before: %w", err)
	case picked.Tag == tagAddNew:
		return proto.Handle{}, false, nil
	}
	for _, l := range lost {
		if l.Handle.String() == picked.Tag {
			return l.Handle, true, nil
		}
	}
	return proto.Handle{}, false, fmt.Errorf("the question answered %q, which is no row it asked", picked.Row)
}

// enrolledWords is S31's "was enrolled on <date> and was last active on <when>"; a last activity
// with no record yet is said as such, never as "never" (decision 3.1-a).
func enrolledWords(l Listed) string {
	words := "was enrolled (when is not known)"
	if l.EnrolledMs != nil {
		words = "was enrolled on " + when(*l.EnrolledMs)
	}
	if l.LastActiveMs == nil {
		return words + " and has no record yet of when it was last active"
	}
	return words + " and was last active on " + when(*l.LastActiveMs)
}

// toldApart is one of several lost seats told apart by enrolment and last activity.
func toldApart(l Listed) string {
	words := "enrolled at a time not known"
	if l.EnrolledMs != nil {
		words = "enrolled on " + when(*l.EnrolledMs)
	}
	if l.LastActiveMs == nil {
		return words + ", last active: no record yet"
	}
	return words + ", last active on " + when(*l.LastActiveMs)
}

// when is ms since the epoch as a person reads it, in UTC (named, so no zone is assumed).
func when(ms int64) string {
	return time.UnixMilli(ms).UTC().Format("2 January 2006 at 15:04 UTC")
}

// reissue gives handle a new credential through issuer and places it (S32); a placement that
// fails is unplaced's refusal (S28's words), since the old credential is already signed out.
func (a *Adder) reissue(ctx context.Context, issuer Issuer, team paths.TeamID, handle proto.Handle, deps placeissued.Deps, unplaced func(error) error) error {
	doc, err := issuer.Reissue(ctx, team, handle)
	if err != nil {
		return err
	}
	defer clear(doc)
	var answer struct {
		Handle string `json:"handle"`
	}
	if err := json.Unmarshal(doc, &answer); err != nil {
		return fmt.Errorf("%w: its answer is not a document", errNotThisCheckouts)
	}
	if answer.Handle != handle.String() {
		return fmt.Errorf("%w: it gave another seat a new credential than the one asked", errNotThisCheckouts)
	}
	if err := a.place(ctx, deps, doc, handle); err != nil {
		return unplaced(err)
	}
	return nil
}

// place places doc, member add's or member reissue's answer for handle, in the checkout's pool.
func (a *Adder) place(ctx context.Context, deps placeissued.Deps, doc []byte, handle proto.Handle) error {
	a.note("Placing it in this checkout...")
	placed, err := a.Place(ctx, deps, bytes.NewReader(doc))
	if err == nil && placed.Seat.String() != handle.String() {
		err = errors.New("the placement answered another seat than the one issued")
	}
	return err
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
