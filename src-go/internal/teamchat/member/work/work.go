// Package work is `teamchat work <action>`, a seat's work ledger (lts-agentic-teamchat issue 74):
// one row per open item (what it is, the seat that owns it, what it waits on, the next check,
// links and status), kept in the seat's own work.json, never in the conversation, so it outlives
// a compaction, a restart and a restore. The link puts the open rows into the session's context
// at every SessionStart, compaction's included (link/hooks.go).
//
// The verb reads and replaces the file itself, under the seat's work.lock (the seat lock is the
// link's for the session's life), through a homefs root at the state root its session's keeper
// recorded. Its team is --team, or the one team status.json holds. Each action prints work
// records: add and update the row, done each row closed (status done), list each open row.
//
// Exits: 64 an action given ids or flags it does not take; 10 a text that is not one line within
// its cap (size), or an add to a full ledger (open-limit); 23 an id the ledger does not hold, with
// nothing changed; 20 not-ready while another run holds the lock past its tries; 69 no session;
// 78 bundle for a team whose seat is not here, store for a ledger that does not read.
package work

import (
	"context"
	"errors"
	"io/fs"
	"slices"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/clock"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/cli"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/client"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/exits"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/homefs"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/lock"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/records"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/state"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// statusDone is the status of a row a done closed, as its record shows it.
const statusDone = "done"

const (
	msgIDs       exits.Template = "teamchat work {} takes {}; teamchat help work shows its form"
	msgFlags     exits.Template = "teamchat work {} takes none of --what, --owner, --waits-on, --next-check, --link, --status; teamchat help work shows its form"
	msgNoField   exits.Template = "teamchat work update needs a field to set: --what, --owner, --waits-on, --next-check, --link or --status"
	msgEmpty     exits.Template = "--{} cannot be empty here; only update clears, and only --owner, --waits-on, --next-check and --link"
	msgText      exits.Template = "--{} takes one line of at most {} bytes"
	msgCheck     exits.Template = "--{} takes a time: RFC 3339 with its offset, Unix milliseconds, or + and a duration such as +30m"
	msgLinks     exits.Template = "a row takes at most {} links, each one line of at most {} bytes"
	msgFull      exits.Template = "team {}'s ledger holds {} open rows, its cap; close some with teamchat work done first"
	msgNotFound  exits.Template = "team {}'s ledger has no open row {}; teamchat work list --team {} shows them"
	msgBusy      exits.Template = "another teamchat work holds team {}'s ledger; run it again"
	msgNoSeat    exits.Template = "this member holds no seat of team {} here"
	msgBadLedger exits.Template = "team {}'s work ledger cannot be read; tell a human"
	msgNoStatus  exits.Template = "this session's teamchat has no status.json yet, so its team is not known; give --team, or run teamchat status"
)

// deps are what the verb waits on: the wall clock for its times and the lock's tries.
type deps struct {
	clock clock.Clock
}

// Main is the verb; wiring.Verbs passes it as "work".
func Main(e cli.Env, inv cli.Invocation) term.ExitCode {
	return run(e, inv, deps{clock: clock.System()})
}

func run(e cli.Env, inv cli.Invocation, d deps) term.ExitCode {
	nowMS := d.clock.WallMS()
	a, err := parse(inv, nowMS)
	if err != nil {
		return exits.Write(e.Stderr, err)
	}
	team, err := resolveTeam(e.Getenv, inv.Team)
	if err != nil {
		return exits.Write(e.Stderr, err)
	}
	if err := a.checkTexts(team); err != nil {
		return exits.Write(e.Stderr, err)
	}
	recs, err := apply(e.Getenv, team, a, d, nowMS)
	if err != nil {
		return exits.Write(e.Stderr, err)
	}
	for _, r := range recs {
		if err := records.Write(e.Stdout, r); err != nil {
			return exits.Write(e.Stderr, err)
		}
	}
	return term.ExitOK
}

// resolveTeam is --team, or the one team status.json holds (CL6).
func resolveTeam(getenv func(string) string, flag *paths.TeamID) (paths.TeamID, error) {
	if flag != nil {
		return *flag, nil
	}
	r, err := client.Runtime(getenv)
	if err != nil {
		return paths.TeamID{}, err
	}
	root, err := homefs.Open(r.Dir(), homefs.Private)
	if err != nil {
		return paths.TeamID{}, exits.New(exits.CodeNoLink, nil, msgNoStatus)
	}
	st, readErr := state.Read(root, r.Status(), state.MaxStatus, state.DecodeStatus)
	if cerr := root.Close(); cerr != nil && readErr == nil {
		readErr = cerr
	}
	if readErr != nil {
		return paths.TeamID{}, exits.New(exits.CodeNoLink, nil, msgNoStatus)
	}
	active := make([]cli.ActiveTeam, 0, len(st.Teams))
	for _, t := range st.Teams {
		active = append(active, cli.ActiveTeam{ID: t.Team})
	}
	return cli.ResolveTeam(nil, nil, active)
}

// apply runs the action on team's ledger under its work lock, and is the records to print.
func apply(getenv func(string) string, team paths.TeamID, a action, d deps, nowMS int64) ([]records.Record, error) {
	l, err := client.StateLayout(getenv)
	if err != nil {
		return nil, err
	}
	seat := l.Seat(team)
	root, err := homefs.Open(l.State(), homefs.Private)
	if err != nil {
		return nil, exits.New(exits.CodeBundle, &team, msgNoSeat, exits.Team(team))
	}
	defer closeRoot(root)
	if ok, err := root.Exists(seat.Dir()); err != nil || !ok {
		return nil, exits.New(exits.CodeBundle, &team, msgNoSeat, exits.Team(team))
	}
	held, err := lock.TakeWork(context.Background(), d.clock, root, seat)
	if errors.Is(err, lock.ErrBusy) {
		return nil, exits.New(exits.CodeNotReady, &team, msgBusy, exits.Team(team))
	}
	if err != nil {
		return nil, exits.New(exits.CodeBundle, &team, msgNoSeat, exits.Team(team))
	}
	defer releaseLock(held)
	w, err := state.Read(root, seat.Work(), state.MaxWork, state.DecodeWork)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		w = state.Work{Next: 1}
	case err != nil:
		return nil, exits.New(exits.CodeStore, &team, msgBadLedger, exits.Team(team))
	}
	recs, changed, err := a.run(&w, team, nowMS)
	if err != nil || !changed {
		return recs, err
	}
	if err := state.Write(root, seat.Work(), w); err != nil {
		return nil, exits.New(exits.CodeStore, &team, msgBadLedger, exits.Team(team))
	}
	return recs, nil
}

// closeRoot and releaseLock end what apply held; the records are already decided, and a
// failed close leaves nothing to undo (the lock ends with the process).
func closeRoot(r *homefs.Root) {
	if err := r.Close(); err != nil {
		return
	}
}

func releaseLock(l *lock.WorkLock) {
	if err := l.Release(); err != nil {
		return
	}
}

// record is row as its record, overdue when its next check is at or before now.
func record(team paths.TeamID, row state.WorkRow, nowMS int64) records.Work {
	return records.Work{
		Team: team, ID: row.ID, What: row.What, Owner: row.Owner, WaitsOn: row.WaitsOn, NextCheckMS: row.NextCheckMS,
		Links: row.Links, Status: row.Status, OpenedMS: row.OpenedMS, UpdatedMS: row.UpdatedMS,
		Overdue: row.NextCheckMS != nil && *row.NextCheckMS <= nowMS,
	}
}

// action is one parsed run: the action, its ids, and each field flag given, with its value.
type action struct {
	name                       string
	ids                        []string
	what, owner, waits, status *string
	links                      []string
	nextCheck                  *int64
	clearNextCheck, setLinks   bool
}

// fieldFlags are the flags that set a row's field.
var fieldFlags = []string{cli.FlagWhat, cli.FlagOwner, cli.FlagWaitsOn, cli.FlagNextCheck, cli.FlagLink, cli.FlagStatus}

// parse is the action as inv gives it, each action held to the ids and flags it takes (64).
func parse(inv cli.Invocation, nowMS int64) (action, error) {
	a := action{name: inv.Args[0], ids: inv.Args[1:]}
	given := slices.ContainsFunc(fieldFlags, inv.Has)
	switch a.name {
	case cli.WorkAdd, cli.WorkList:
		if len(a.ids) != 0 {
			return a, usage(msgIDs, exits.Words(a.name), exits.Words("no row id"))
		}
		if a.name == cli.WorkList && given {
			return a, usage(msgFlags, exits.Words(a.name))
		}
	case cli.WorkUpdate:
		if len(a.ids) != 1 {
			return a, usage(msgIDs, exits.Words(a.name), exits.Words("exactly one row id"))
		}
		if !given {
			return a, usage(msgNoField)
		}
	case cli.WorkDone:
		if len(a.ids) == 0 {
			return a, usage(msgIDs, exits.Words(a.name), exits.Words("one or more row ids"))
		}
		if given {
			return a, usage(msgFlags, exits.Words(a.name))
		}
	}
	return a, a.fields(inv, nowMS)
}

// fields reads the field flags; an empty value clears a field only in update, and never --what
// or --status.
func (a *action) fields(inv cli.Invocation, nowMS int64) error {
	var check *string
	for _, f := range []struct {
		flag   string
		clears bool
		into   **string
	}{
		{cli.FlagWhat, false, &a.what},
		{cli.FlagOwner, true, &a.owner},
		{cli.FlagWaitsOn, true, &a.waits},
		{cli.FlagStatus, false, &a.status},
		{cli.FlagNextCheck, true, &check},
	} {
		v, ok := inv.Flag(f.flag)
		if !ok {
			continue
		}
		if v == "" && (!f.clears || a.name != cli.WorkUpdate) {
			return usage(msgEmpty, exits.Name(f.flag))
		}
		*f.into = &v
	}
	if err := a.readNextCheck(check, nowMS); err != nil {
		return err
	}
	if inv.Has(cli.FlagLink) {
		a.setLinks = true
		a.links = inv.Values(cli.FlagLink)
		if slices.Equal(a.links, []string{""}) && a.name == cli.WorkUpdate {
			a.links = []string{}
		}
	}
	if a.name == cli.WorkAdd && a.what == nil {
		return usage(msgEmpty, exits.Name(cli.FlagWhat))
	}
	return nil
}

// readNextCheck reads --next-check's value, if given: a time, or "" for update's clear.
func (a *action) readNextCheck(check *string, nowMS int64) error {
	if check == nil {
		return nil
	}
	if *check == "" {
		a.clearNextCheck = true
		return nil
	}
	ms, ok := cli.ParseNextCheck(*check, nowMS)
	if !ok {
		return usage(msgCheck, exits.Name(cli.FlagNextCheck))
	}
	a.nextCheck = &ms
	return nil
}

// checkTexts holds every text given to one line within its cap (10 size).
func (a action) checkTexts(team paths.TeamID) error {
	for _, f := range []struct {
		flag  string
		value *string
		limit int
	}{{cli.FlagWhat, a.what, state.MaxWorkWhat}, {cli.FlagOwner, a.owner, state.MaxWorkOwner}, {cli.FlagWaitsOn, a.waits, state.MaxWorkWaitsOn}} {
		if f.value != nil && *f.value != "" && !state.ValidWorkText(*f.value, f.limit) {
			return exits.New(exits.CodeSize, &team, msgText, exits.Name(f.flag), exits.Count(int64(f.limit)))
		}
	}
	if len(a.links) > state.MaxWorkLinks || slices.ContainsFunc(a.links, func(l string) bool { return !state.ValidWorkText(l, state.MaxWorkLink) }) {
		return exits.New(exits.CodeSize, &team, msgLinks, exits.Count(state.MaxWorkLinks), exits.Count(state.MaxWorkLink))
	}
	return nil
}

// run applies the action to w: the records to print, and whether w changed.
func (a action) run(w *state.Work, team paths.TeamID, nowMS int64) ([]records.Record, bool, error) {
	switch a.name {
	case cli.WorkAdd:
		if len(w.Rows) >= state.MaxWorkRows {
			return nil, false, exits.New(exits.CodeOpenLimit, &team, msgFull, exits.Team(team), exits.Count(state.MaxWorkRows))
		}
		row := state.WorkRow{ID: state.WorkID(w.Next), Status: state.WorkOpen, Links: []string{}, OpenedMS: nowMS, UpdatedMS: nowMS}
		a.set(&row)
		w.Next++
		w.Rows = append(w.Rows, row)
		return []records.Record{record(team, row, nowMS)}, true, nil
	case cli.WorkUpdate:
		i := index(w, a.ids[0])
		if i < 0 {
			return nil, false, notFound(team, a.ids[0])
		}
		a.set(&w.Rows[i])
		w.Rows[i].UpdatedMS = max(nowMS, w.Rows[i].OpenedMS)
		return []records.Record{record(team, w.Rows[i], nowMS)}, true, nil
	case cli.WorkDone:
		return a.done(w, team, nowMS)
	}
	recs := make([]records.Record, 0, len(w.Rows))
	for _, row := range w.Rows {
		recs = append(recs, record(team, row, nowMS))
	}
	return recs, false, nil
}

// done closes each row named, all or none: one the ledger does not hold changes nothing (23).
// A repeated id closes its row once.
func (a action) done(w *state.Work, team paths.TeamID, nowMS int64) ([]records.Record, bool, error) {
	for _, id := range a.ids {
		if index(w, id) < 0 {
			return nil, false, notFound(team, id)
		}
	}
	var recs []records.Record
	for _, id := range slices.Compact(slices.Clone(a.ids)) {
		i := index(w, id)
		if i < 0 {
			continue
		}
		row := w.Rows[i]
		row.Status, row.UpdatedMS = statusDone, max(nowMS, row.OpenedMS)
		recs = append(recs, record(team, row, nowMS))
		w.Rows = slices.Delete(w.Rows, i, i+1)
	}
	return recs, true, nil
}

// set writes each field the action gives into row; an empty value is a clear.
func (a action) set(row *state.WorkRow) {
	orNil := func(v *string) *string {
		if v == nil || *v == "" {
			return nil
		}
		return v
	}
	if a.what != nil {
		row.What = *a.what
	}
	if a.owner != nil {
		row.Owner = orNil(a.owner)
	}
	if a.waits != nil {
		row.WaitsOn = orNil(a.waits)
	}
	if a.status != nil {
		row.Status = *a.status
	}
	if a.nextCheck != nil || a.clearNextCheck {
		row.NextCheckMS = a.nextCheck
	}
	if a.setLinks {
		row.Links = slices.Clone(a.links)
	}
}

func usage(t exits.Template, fills ...exits.Fill) error {
	return exits.New(exits.CodeUsage, nil, t, fills...)
}

func notFound(team paths.TeamID, id string) error {
	return exits.New(exits.CodeNotFound, &team, msgNotFound, exits.Team(team), exits.Name(id), exits.Team(team))
}

// index is the position of the open row id in w, or -1.
func index(w *state.Work, id string) int {
	return slices.IndexFunc(w.Rows, func(r state.WorkRow) bool { return r.ID == id })
}
