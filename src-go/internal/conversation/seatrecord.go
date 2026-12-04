package conversation

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/ccyenv"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/fsx"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/registry"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/transcript"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/membership"
)

// The seat record (issue 417, the owner's ruling: the record is indexed per seat). A session's
// own record (Locate) lives only as long as the session's state, and a teamchat session's end
// removes that; the seat record is the checkout's, one file per seat, so a seat's conversation is
// known after its session has gone. It is written by the host only: the launch that resumes or
// starts the seats' conversation (`ccy-teams internal seat-resume`), the session's end, which
// carries the conversation it ended in (SyncSeats), and the owner's repair
// (`ccy-teams seats conversation <seats> --set <id>`).

// seatRecordDir is where the checkout keeps its seat records, under ccy's own ignored directory.
const seatRecordDir = ".claude/ccy/seat-conversations"

// The sources of a seat record: who wrote it.
const (
	// SourceLaunch is a plain seated launch that resumed the seats' conversation, or one named
	// with --resume <id> that agreed with it.
	SourceLaunch = "launch"
	// SourceFresh is a launch with --fresh: a new conversation with an id ccy chose.
	SourceFresh = "fresh"
	// SourceRebind is --resume <id> --rebind: the seats moved onto another conversation.
	SourceRebind = "rebind"
	// SourceRelaunch is a restore, a team restart or a supervisor's relaunch resuming the
	// session's own conversation.
	SourceRelaunch = "relaunch"
	// SourceSet is the owner's repair, ccy-teams seats conversation --set.
	SourceSet = "set"
	// SourceExit is the conversation the session ended in.
	SourceExit = "exit"
)

var seatSources = []string{SourceLaunch, SourceFresh, SourceRebind, SourceRelaunch, SourceSet, SourceExit}

// seatRecordsLocked, when set (tests only), is called with the lock file's path once a writer
// holds the checkout's seat-record lock, before it reads or writes any record.
var seatRecordsLocked func(lockPath string)

// seatRecord is one seat's record, field for field.
type seatRecord struct {
	V         int    `json:"v"`
	Seat      string `json:"seat"`
	Team      string `json:"team"`
	SessionID string `json:"session_id"`
	Source    string `json:"source"`
	WrittenMS int64  `json:"written_ms"`
	// Launcher is the launcher that ran the seat: "cc" for a host cc seat, absent for ccy, as
	// every record before the field was (issue #448), so an older reader still reads a ccy one.
	Launcher string `json:"launcher,omitempty"`
	// Dir is the directory a host cc seat's conversation ran in, with its links resolved: a
	// directory of the checkout, by which host Claude Code keeps the transcript under its own home
	// (issue 444). Absent for ccy, whose transcripts are in the checkout.
	Dir string `json:"dir,omitempty"`
	// Kind is read only: the name the first host records (ccy 3.124.515 to 3.124.517) gave
	// Launcher; readSeatRecord moves it there.
	Kind string `json:"kind,omitempty"`
}

// launcher is the launcher the record names: ccy when it names none.
func (r seatRecord) launcher() string {
	if r.Launcher == "" {
		return membership.KindCcy
	}
	return r.Launcher
}

// transcriptDir is where the record's conversation transcript is: a ccy seat's in the checkout, a
// host cc seat's under claudeHome for the directory it ran in.
func (r seatRecord) transcriptDir(checkout, claudeHome string) (string, error) {
	dir := checkout
	if r.launcher() == membership.KindCC {
		dir = r.Dir
	}
	return transcript.Dir(r.launcher(), dir, claudeHome)
}

// newSeatRecord is the record pointing a seat at conversation id that launcher (ccy or cc) ran
// in dir, written by source at nowMS, before the seat's own names are put in. It is the one maker
// of a record, for a launch, a repair and a session's end alike.
func newSeatRecord(launcher, dir, id, source string, nowMS int64) (seatRecord, error) {
	r := seatRecord{V: 1, SessionID: id, Source: source, WrittenMS: nowMS}
	switch launcher {
	case membership.KindCcy:
	case membership.KindCC:
		r.Launcher, r.Dir = launcher, filepath.Clean(dir)
	default:
		return seatRecord{}, fmt.Errorf("%q is not a seat's launcher (ccy or cc)", launcher)
	}
	return r, nil
}

// within is whether dir is checkout or under it, checkout taken with its links resolved as a host
// cc record's directory is written; a checkout that cannot be resolved holds nothing.
func within(checkout, dir string) bool {
	resolved, err := filepath.EvalSymlinks(checkout)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(resolved, dir)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, "../")
}

// hostDir is dir with its links resolved, as Claude Code names its transcript folder, refused
// when it is not in checkout.
func hostDir(checkout, dir string) (string, error) {
	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return "", fmt.Errorf("the directory cc runs in: %w", err)
	}
	if !within(checkout, resolved) {
		return "", fmt.Errorf("cc ran in %s, which is not in its checkout %s", resolved, checkout)
	}
	return resolved, nil
}

// SeatRecordPath is where checkout keeps the record of s.
func SeatRecordPath(checkout string, s membership.Seat) string {
	return filepath.Join(checkout, seatRecordRel(s))
}

// seatRecordRel is the record of s from the checkout's top.
func seatRecordRel(s membership.Seat) string {
	return filepath.Join(seatRecordDir, s.Team, s.Seat+".json")
}

// parseList is a --teams list of seats (spaces dropped, as agent-bus drops them), at least one.
func parseList(list string) ([]membership.Seat, error) {
	seats, err := membership.ParseSeats(strings.Join(strings.Fields(list), ""))
	if err != nil {
		return nil, fmt.Errorf("the seats %q: %w", list, err)
	}
	if len(seats) == 0 {
		return nil, errors.New("no seat is named: give the teams (ccy --teams <team>)")
	}
	return seats, nil
}

// RecordSeatsOf points every seat of list at the conversation id that launcher (ccy or cc) ran,
// written by source at nowMS; a cc one as run in the checkout's top.
func RecordSeatsOf(launcher, checkout, list, id, source string, nowMS int64) error {
	dir := checkout
	if launcher == membership.KindCC {
		resolved, err := hostDir(checkout, checkout)
		if err != nil {
			return err
		}
		dir = resolved
	}
	rec, err := newSeatRecord(launcher, dir, id, source, nowMS)
	if err != nil {
		return err
	}
	seats, err := parseList(list)
	if err != nil {
		return err
	}
	if !registry.SessionID(id) {
		return fmt.Errorf("%q is not a Claude session id", id)
	}
	if !slices.Contains(seatSources, source) {
		return fmt.Errorf("%q is not a seat record's source", source)
	}
	// Everything is reached through the checkout as an os.Root: a container can write the
	// checkout, and a link it planted would otherwise steer the host's writes out of it.
	root, err := os.OpenRoot(checkout)
	if err != nil {
		return fmt.Errorf("the seat records of %s: %w", checkout, err)
	}
	return errors.Join(recordSeatsIn(root, checkout, seats, rec), root.Close())
}

// recordSeatsIn writes each seat's record under the checkout's seat-record lock, every path
// resolved inside root.
func recordSeatsIn(root *os.Root, checkout string, seats []membership.Seat, base seatRecord) error {
	if err := root.MkdirAll(seatRecordDir, 0o700); err != nil {
		return fmt.Errorf("the seat records of %s: %w", checkout, err)
	}
	lock, err := openSeatRecordLock(root, checkout)
	if err != nil {
		return err
	}
	return withSeatRecordLock(lock, func() error {
		for _, s := range seats {
			r := base
			r.Seat, r.Team = s.Seat, s.Team
			data, err := json.Marshal(r)
			if err != nil {
				return fmt.Errorf("the record of seat %s@%s: %w", s.Seat, s.Team, err)
			}
			rel := seatRecordRel(s)
			if err := root.MkdirAll(filepath.Dir(rel), 0o700); err != nil {
				return fmt.Errorf("the seat records of %s: %w", checkout, err)
			}
			if err := writeInRoot(root, rel, append(data, '\n')); err != nil {
				return fmt.Errorf("could not write the record of seat %s@%s in %s: %w", s.Seat, s.Team, checkout, err)
			}
		}
		return nil
	})
}

// writeInRoot writes rel whole inside root: an exclusively created temporary beside it under a
// random name, renamed into place, so no reader sees half of it and a planted name is never
// opened.
func writeInRoot(root *os.Root, rel string, data []byte) error {
	tmp := rel + ".tmp." + rand.Text()
	f, err := root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL|syscall.O_NOFOLLOW, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err = errors.Join(err, f.Close()); err == nil {
		err = root.Rename(tmp, rel)
	}
	if err != nil {
		if rmErr := removeTemp(root, tmp); rmErr != nil {
			err = errors.Join(err, rmErr)
		}
	}
	return err
}

// removeTemp removes the temporary writeInRoot made; one already gone is not an error.
func removeTemp(root *os.Root, tmp string) error {
	if err := root.Remove(tmp); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// seatRecordLock is the checkout's seat-record lock file, in its seat-record directory.
const seatRecordLock = ".lock"

// seatRecordLockWait is how long a writer waits for the seat-record lock before it fails naming
// it: a launch and a remove hold it only while they write a few small files, so a lock held this
// long is held by something stuck (or by a container), and waiting on would hang the command.
const seatRecordLockWait = 30 * time.Second

// seatRecordLockPoll is how often a waiting writer tries the lock again.
const seatRecordLockPoll = 100 * time.Millisecond

// lockClock is the clock the wait for the seat-record lock reads; a test gives a fake one.
var lockClock interface {
	Now() time.Time
	Sleep(d time.Duration)
} = realLockClock{}

// realLockClock is the wall clock.
type realLockClock struct{}

func (realLockClock) Now() time.Time { return time.Now() }

func (realLockClock) Sleep(d time.Duration) { time.Sleep(d) }

// withSeatRecordLock runs fn holding flock(2) on lock, the checkout's seat-record lock (the old
// #417 branch's lock, 4001e4789): every writer of seat records takes it, so a launch's seats are
// written together and a team's removal never lands between them. lock is closed, which releases
// it.
func withSeatRecordLock(lock *os.File, fn func() error) error {
	if err := takeSeatRecordLock(lock); err != nil {
		return errors.Join(err, lock.Close())
	}
	if seatRecordsLocked != nil {
		seatRecordsLocked(lock.Name())
	}
	return errors.Join(fn(), lock.Close())
}

// openSeatRecordLock opens the checkout's seat-record lock inside root, refusing a lock that is
// not a plain file. An os.Root follows a link at the last name that stays inside it (O_NOFOLLOW
// is not honoured there), so the file opened is compared with what the name itself is.
func openSeatRecordLock(root *os.Root, checkout string) (*os.File, error) {
	rel := filepath.Join(seatRecordDir, seatRecordLock)
	// An os.Root follows a link at the last name, so the lock is created exclusively (which
	// refuses any link there) and one already there is opened without O_CREATE (a dangling link
	// is then an error, never a file made where it points).
	f, err := root.OpenFile(rel, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, fs.ErrExist) {
		f, err = root.OpenFile(rel, os.O_RDWR, 0)
	}
	if err != nil {
		return nil, fmt.Errorf("could not open the seat-record lock of %s: %w", checkout, err)
	}
	named, lerr := root.Lstat(rel)
	opened, serr := f.Stat()
	if err := errors.Join(lerr, serr); err != nil {
		return nil, errors.Join(fmt.Errorf("could not open the seat-record lock of %s: %w", checkout, err), f.Close())
	}
	if !named.Mode().IsRegular() || !os.SameFile(named, opened) {
		return nil, errors.Join(fmt.Errorf("could not open the seat-record lock of %s: %s is not a plain file (a link is never followed)",
			checkout, filepath.Join(checkout, rel)), f.Close())
	}
	return f, nil
}

// takeSeatRecordLock takes flock(2) on lock without blocking, trying again every
// seatRecordLockPoll; a lock still held after seatRecordLockWait is an error naming it.
func takeSeatRecordLock(lock *os.File) error {
	deadline := lockClock.Now().Add(seatRecordLockWait)
	for {
		err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		switch {
		case err == nil:
			return nil
		case !errors.Is(err, syscall.EWOULDBLOCK) && !errors.Is(err, syscall.EINTR):
			return fmt.Errorf("could not lock %s: %w", lock.Name(), err)
		case !lockClock.Now().Before(deadline):
			return fmt.Errorf("the seat-record lock %s is still held after %s, so nothing was written: another launch or ccy-teams remove "+
				"in this checkout is stuck holding it; end it, then try again", lock.Name(), seatRecordLockWait)
		}
		lockClock.Sleep(seatRecordLockPoll)
	}
}

// readSeatRecord is the record of s in checkout; found is false when there is none.
func readSeatRecord(checkout string, s membership.Seat) (seatRecord, bool, error) {
	path := SeatRecordPath(checkout, s)
	data, err := readFile(path)
	if errors.Is(err, errNotRecorded) {
		return seatRecord{}, false, nil
	}
	if err != nil {
		return seatRecord{}, false, err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var r seatRecord
	if err := dec.Decode(&r); err != nil || dec.More() {
		return seatRecord{}, false, fmt.Errorf("%s is not a seat record: %w", path, errors.Join(err, errNotARecord))
	}
	switch {
	case r.Kind != "" && r.Launcher != "":
		return seatRecord{}, false, fmt.Errorf("%s names both a kind and a launcher", path)
	case r.Kind != "" && r.Kind != membership.KindCC:
		return seatRecord{}, false, fmt.Errorf("%s names kind %q; a seat record's kind is %s or none", path, r.Kind, membership.KindCC)
	case r.Kind != "":
		r.Launcher, r.Kind = r.Kind, ""
	}
	switch {
	case r.V != 1 || r.WrittenMS < 0 || !slices.Contains(seatSources, r.Source) || (r.Launcher != "" && r.Launcher != membership.KindCC):
		return seatRecord{}, false, fmt.Errorf("%s is not a version 1 seat record", path)
	case r.Seat != s.Seat || r.Team != s.Team:
		return seatRecord{}, false, fmt.Errorf("%s names seat %s@%s", path, r.Seat, r.Team)
	case !registry.SessionID(r.SessionID):
		return seatRecord{}, false, fmt.Errorf("%s holds %q, which is not a Claude session id", path, r.SessionID)
	case r.Launcher == "" && r.Dir != "":
		return seatRecord{}, false, fmt.Errorf("%s names a directory with no host launcher", path)
	case r.Launcher == membership.KindCC && (!filepath.IsAbs(r.Dir) || filepath.Clean(r.Dir) != r.Dir):
		return seatRecord{}, false, fmt.Errorf("%s names directory %q, which is not an absolute, clean path", path, r.Dir)
	case r.Launcher == membership.KindCC && !within(checkout, r.Dir):
		return seatRecord{}, false, fmt.Errorf("%s names directory %q, which is not in the checkout %s", path, r.Dir, checkout)
	}
	return r, true, nil
}

// Case is which of the four ways a seat list's conversation cannot be named.
type Case string

// The four cases of issue 417, and the seats' conversation being another launcher's (#448).
const (
	CaseNoSession      Case = "no-session"
	CaseNoConversation Case = "no-conversation"
	CaseAmbiguous      Case = "ambiguous"
	CaseNoTranscript   Case = "no-transcript"
	// CaseOtherLauncher is seats whose records name a conversation the other launcher ran: a
	// ccy start never resumes a cc transcript, nor a cc start a ccy one.
	CaseOtherLauncher Case = "other-launcher"
)

// SeatError is ForSeatsOf's refusal in one of the four cases; Err says it.
type SeatError struct {
	Case Case
	Err  error
}

func (e *SeatError) Error() string { return e.Err.Error() }

func (e *SeatError) Unwrap() error { return e.Err }

// WaysOn is the two ways on from a refusal for list, launched by launcher (ccy or cc): repair the
// record, or start fresh on purpose. Both name the list's teams, never its seats (Plan 00265
// R90): the launch finds the seat.
func WaysOn(launcher, list string) string {
	launch := membership.Launch(launcher, list)
	return "  Repair: resume the conversation and point the seats at it: " + launch + " --resume <id> --rebind\n" +
		"  Fresh:  start a new conversation on purpose:              " + launch + " --fresh"
}

// SeatsOfTeams is list with each item that is a team alone replaced by the one seat of it whose
// conversation checkout records (Plan 00265 R90: a person names the team, never the seat). A team
// with no record here, or with several, is refused in words.
func SeatsOfTeams(checkout, list string) (string, error) {
	var items []string
	for item := range strings.SplitSeq(list, ",") {
		item = strings.Join(strings.Fields(item), "")
		if item == "" || strings.Contains(item, "@") {
			items = append(items, item)
			continue
		}
		seat, err := recordedSeatOf(checkout, item)
		if err != nil {
			return "", err
		}
		items = append(items, seat+"@"+item)
	}
	return strings.Join(items, ","), nil
}

// recordedSeatOf is the one seat of team with a seat record in checkout.
func recordedSeatOf(checkout, team string) (string, error) {
	entries, err := teamRecordEntries(checkout, team)
	if err != nil {
		return "", fmt.Errorf("the seat records of team %s: %w", team, err)
	}
	var seats []string
	for _, e := range entries {
		if name, ok := strings.CutSuffix(e.Name(), ".json"); ok && e.Type().IsRegular() {
			seats = append(seats, name)
		}
	}
	switch len(seats) {
	case 0:
		return "", fmt.Errorf("no seat of team %s has a conversation recorded in this checkout; start it with ccy --teams %s", team, team)
	case 1:
		return seats[0], nil
	}
	return "", fmt.Errorf("team %s has %d seats with a conversation recorded in this checkout; resume the one you mean with ccy --teams %s --resume <id> --rebind, which asks which seat", team, len(seats), team)
}

// teamRecordEntries is the entries of team's seat-record directory in checkout, by name, none
// when it is not there, read through an os.Root of the checkout so a link a container planted on the way
// cannot list a directory outside it.
func teamRecordEntries(checkout, team string) (entries []fs.DirEntry, err error) {
	root, err := os.OpenRoot(checkout)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	dir, err := fsx.OpenDirIn(root, filepath.Join(seatRecordDir, team))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, dir.Close()) }()
	entries, err = dir.ReadDir(-1)
	slices.SortFunc(entries, func(a, b fs.DirEntry) int { return strings.Compare(a.Name(), b.Name()) })
	return entries, err
}

// NeverUsed is whether the seats of list were never used in checkout: no named seat has a record
// and no session held them all (CaseNoSession), so a plain launch naming them is refused and a
// first launch of launcher (ccy or cc) says --fresh. Any other refusal of ForSeatsOf means they
// were used, and is the launch's to say; a record or state that cannot be read is an error.
func NeverUsed(launcher, checkout, list string, where Where) (bool, error) {
	_, err := ForSeatsOf(launcher, checkout, list, where)
	var seatErr *SeatError
	switch {
	case errors.As(err, &seatErr):
		return seatErr.Case == CaseNoSession, nil
	case err != nil:
		return false, err
	}
	return false, nil
}

// SeatLastRan is when s last ran in checkout, in Unix milliseconds: its seat record's time, while
// that conversation's transcript is here. 0 is a seat with no conversation to resume: no record,
// or one whose transcript is gone. A record that cannot be read is an error.
func SeatLastRan(checkout string, s membership.Seat, where Where) (int64, error) {
	ran, err := SeatRan(checkout, s, where)
	return ran.MS, err
}

// Ran is what a seat ran in a checkout, read from its seat record.
type Ran struct {
	// Recorded is whether the seat has a record here at all.
	Recorded bool
	// MS is when its conversation last ran, Unix milliseconds, while the transcript is here; 0 is
	// no conversation to resume (no record, or its transcript is gone).
	MS int64
	// Prompt is that conversation's first prompt, cut to one line (transcript.FirstPrompt); ""
	// when MS is 0 or it has none.
	Prompt string
	// Launcher is the launcher that ran the seat (ccy or cc), "" when it has no record.
	Launcher string
}

// SeatRan is what s ran in checkout (Plan 00265 R89, R90): its record, when its conversation last
// ran while the transcript is here, and that conversation's first prompt. A ccy seat's transcript
// is in the checkout, a host cc seat's under where's Claude home (issue 444). A record or
// transcript that cannot be read is an error.
func SeatRan(checkout string, s membership.Seat, where Where) (Ran, error) {
	r, found, err := readSeatRecord(checkout, s)
	if err != nil || !found {
		return Ran{}, err
	}
	dir, err := r.transcriptDir(checkout, where.ClaudeHome)
	if err != nil {
		return Ran{}, err
	}
	path := filepath.Join(dir, r.SessionID+".jsonl")
	fi, err := os.Stat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return Ran{Recorded: true, Launcher: r.launcher()}, nil
	case err != nil:
		return Ran{}, fmt.Errorf("the transcript of seat %s@%s's conversation: %w", s.Seat, s.Team, err)
	case !fi.Mode().IsRegular():
		return Ran{Recorded: true, Launcher: r.launcher()}, nil
	}
	prompt, err := transcript.FirstPrompt(path)
	if err != nil {
		return Ran{}, fmt.Errorf("the first prompt of seat %s@%s's conversation: %w", s.Seat, s.Team, err)
	}
	return Ran{Recorded: true, MS: r.WrittenMS, Prompt: prompt, Launcher: r.launcher()}, nil
}

// launchers is the two launchers a seat runs under, in the order a lookup that knows neither
// asks them.
var launchers = []string{membership.KindCcy, membership.KindCC}

// RepairLauncher is the launcher a repair (seats conversation --set) points the seats of list at
// conversation id with, and its transcript: the launcher their records name, else the one launcher
// whose transcript of id is on this host. Under both launchers, or neither, it is refused: which
// one ran it cannot be told, and a seat is never pointed at a conversation with no transcript.
func RepairLauncher(checkout, list, id string, where Where) (launcher, path string, err error) {
	launcher, err = SeatsLauncher(checkout, list)
	if err != nil {
		return "", "", err
	}
	if launcher != "" {
		path, err = TranscriptOf(launcher, checkout, id, where)
		return launcher, path, err
	}
	var found, paths []string
	var missing []error
	for _, l := range launchers {
		p, err := TranscriptOf(l, checkout, id, where)
		if err != nil && !errors.Is(err, transcript.ErrAbsent) {
			return "", "", fmt.Errorf("no seat of %s has a record yet, and under %s: %w", list, l, err)
		}
		if err != nil {
			missing = append(missing, fmt.Errorf("under %s: %w", l, err))
			continue
		}
		found, paths = append(found, l), append(paths, p)
	}
	switch len(found) {
	case 0:
		return "", "", fmt.Errorf("no seat of %s has a record yet, and %w", list, errors.Join(missing...))
	case 1:
		return found[0], paths[0], nil
	}
	return "", "", fmt.Errorf("no seat of %s has a record yet, and the conversation %s has a transcript under both launchers (%s), so which one ran it cannot be told",
		list, id, strings.Join(paths, ", "))
}

// ForSeats is ForSeatsOf on the launcher the seats' records name, or, with no record naming one
// (a session killed before its end wrote them), on each launcher in turn: the one whose session
// records give the conversation, refused when both do (which ran it cannot be told) or neither
// does (ErrNoSeatConversation, naming both answers). On a refusal, refusedFor is the launchers it
// applies to, for the ways on; nil when the conversation is named.
func ForSeats(checkout, list string, where Where) (got Seated, refusedFor []string, err error) {
	launcher, err := SeatsLauncher(checkout, list)
	if err != nil {
		return Seated{}, slices.Clone(launchers), err
	}
	if launcher != "" {
		got, err = ForSeatsOf(launcher, checkout, list, where)
		if err != nil {
			return Seated{}, []string{launcher}, err
		}
		return got, nil, nil
	}
	var found []Seated
	var none []error
	for _, l := range launchers {
		s, err := ForSeatsOf(l, checkout, list, where)
		switch {
		case err == nil:
			found = append(found, s)
		case errors.Is(err, ErrNoSeatConversation):
			none = append(none, fmt.Errorf("under %s: %w", l, err))
		default:
			return Seated{}, []string{l}, err
		}
	}
	switch len(found) {
	case 0:
		return Seated{}, slices.Clone(launchers), &SeatError{Case: CaseNoSession, Err: fmt.Errorf(
			"%w: no seat of %s has a record, and the session records under neither launcher name one:\n%w", ErrNoSeatConversation, list, errors.Join(none...))}
	case 1:
		return found[0], nil, nil
	}
	return Seated{}, slices.Clone(launchers), &SeatError{Case: CaseAmbiguous, Err: fmt.Errorf(
		"no seat of %s has a record, and the session records under both launchers name a conversation (%s %s, %s %s), so which one ran it cannot be told",
		list, found[0].Launcher, found[0].ID, found[1].Launcher, found[1].ID)}
}

// SeatsLauncher is the launcher the records of the seats of list name: "" when none has a
// record, and an error when they name both.
func SeatsLauncher(checkout, list string) (string, error) {
	seats, err := parseList(list)
	if err != nil {
		return "", err
	}
	named := map[string]bool{}
	for _, s := range seats {
		r, found, err := readSeatRecord(checkout, s)
		if err != nil {
			return "", err
		}
		if found {
			named[r.launcher()] = true
		}
	}
	switch len(named) {
	case 0:
		return "", nil
	case 1:
		for l := range named {
			return l, nil
		}
	}
	return "", fmt.Errorf("the records of the seats %s in %s name both a ccy and a cc conversation, so which launcher they resume with cannot be told", list, checkout)
}

// TranscriptOf is the transcript of the conversation id that launcher ran in checkout, refused
// when it is not there, naming the path Claude Code reads it from. A host checkout is taken with
// its links resolved, as Claude Code names its transcript folder.
func TranscriptOf(launcher, checkout, id string, where Where) (string, error) {
	if launcher == membership.KindCC {
		top, err := hostDir(checkout, checkout)
		if err != nil {
			return "", err
		}
		checkout = top
	}
	dir, err := transcript.Dir(launcher, checkout, where.ClaudeHome)
	if err != nil {
		return "", err
	}
	path, err := transcript.For(dir, id)
	if err != nil {
		if !errors.Is(err, transcript.ErrAbsent) {
			return "", fmt.Errorf("the conversation %s: %w", id, err)
		}
		return "", &absentError{msg: fmt.Sprintf("the conversation %s has no transcript on this host: %s is not there", id, filepath.Join(dir, id+".jsonl"))}
	}
	return path, nil
}

// absentError is a transcript's absence told in the caller's words; it still is transcript.ErrAbsent.
type absentError struct{ msg string }

func (e *absentError) Error() string        { return e.msg }
func (e *absentError) Is(target error) bool { return target == transcript.ErrAbsent }

// fromSeatRecords is ForSeatsOf from the seats' own records for a start of launcher run in dir
// (the checkout for ccy; for cc, the directory of the checkout it runs in, links resolved); ok is
// false when no named seat has one. A host record is resumed only from the directory it ran in.
func fromSeatRecords(launcher, checkout, dir, canonical string, seats []membership.Seat, where Where) (Seated, bool, error) {
	var (
		got        Seated
		rec        seatRecord
		recorded   []string
		unrecorded []string
	)
	ids, launchers, dirs := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, s := range seats {
		r, found, err := readSeatRecord(checkout, s)
		if err != nil {
			return Seated{}, true, err
		}
		item := s.Seat + "@" + s.Team
		if !found {
			unrecorded = append(unrecorded, item)
			continue
		}
		ids[r.SessionID], launchers[r.launcher()] = true, true
		got.ID, got.Launcher, rec = r.SessionID, r.launcher(), r
		recorded = append(recorded, fmt.Sprintf("  %s: %s conversation %s (%s)", item, r.launcher(), r.SessionID, r.Source))
		dirs[r.Dir] = true
	}
	switch {
	case len(recorded) == 0:
		return Seated{}, false, nil
	case len(ids) > 1 || len(launchers) > 1 || len(dirs) > 1:
		return Seated{}, true, &SeatError{Case: CaseAmbiguous, Err: fmt.Errorf(
			"the records of the seats %s in %s disagree on their conversation, so which is theirs cannot be told:\n%s",
			canonical, checkout, strings.Join(recorded, "\n"))}
	case got.Launcher != launcher:
		return Seated{}, true, &SeatError{Case: CaseOtherLauncher, Err: fmt.Errorf(
			"the seats %s last ran under %s, in conversation %s, and a %s start does not resume a %s conversation: start them with %s in %s, or start %s fresh on purpose with %s --fresh",
			canonical, got.Launcher, got.ID, launcher, got.Launcher, membership.Launch(got.Launcher, canonical), checkout, launcher, membership.Launch(launcher, canonical))}
	case launcher == membership.KindCC && rec.Dir != dir:
		return Seated{}, true, &SeatError{Case: CaseNoTranscript, Err: fmt.Errorf(
			"the seats %s recorded a host conversation (%s) run in %s, and Claude Code resumes it only there: run %s in %s",
			canonical, got.ID, rec.Dir, membership.Launch(launcher, canonical), rec.Dir)}
	}
	tdir, err := rec.transcriptDir(checkout, where.ClaudeHome)
	if err != nil {
		return Seated{}, true, err
	}
	if _, err := transcript.For(tdir, got.ID); err != nil {
		if !errors.Is(err, transcript.ErrAbsent) {
			// Not a SeatError: a transcript that could not be looked at is no case of a conversation that cannot be named.
			return Seated{}, true, fmt.Errorf("the seats %s recorded the conversation %s, whose transcript could not be looked at: %w", canonical, got.ID, err)
		}
		return Seated{}, true, &SeatError{Case: CaseNoTranscript, Err: fmt.Errorf(
			"the seats %s recorded a conversation that cannot be resumed: the conversation %s has no transcript on this host: %s is not there",
			canonical, got.ID, filepath.Join(tdir, got.ID+".jsonl"))}
	}
	got.Unrecorded = unrecorded
	return got, true, nil
}

// Synced is what SyncSession carried: the conversation and the seats it now names, or why nothing
// was carried (Nothing, with ID empty), which is an answer and not a failure.
type Synced struct {
	ID, List string
	Nothing  string
}

// SyncSession is SyncSeats for the seats session holds by its own state, read before the session's
// end removes it: its teamchat desired membership, else its v1 keeper's report. A session that
// holds no seat, or recorded no conversation it can resume, carries nothing and says why in
// Synced.Nothing; an error is only a state or record that could not be read or written. A host
// cc session is taken as run in the checkout's top (SyncSessionIn names another directory).
func SyncSession(launcher, checkout, session string, where Where, nowMS int64) (Synced, error) {
	return SyncSessionIn(launcher, checkout, checkout, session, where, nowMS)
}

// SyncSessionIn is SyncSession for a session of launcher run in dir: a ccy session's is its
// checkout, a host cc session's a directory of the checkout (issue 444), whose seats' records then
// name the conversation as a cc one run there, read from the host's Claude home.
func SyncSessionIn(launcher, checkout, dir, session string, where Where, nowMS int64) (Synced, error) {
	rec, err := sessionRecord(launcher, checkout, dir, session)
	if err != nil {
		return Synced{}, err
	}
	return syncSession(rec, checkout, where, nowMS)
}

// sessionRecord is the registry record a session's end reads its conversation through: a ccy
// session's in its checkout, a host cc one's in the directory it ran in, links resolved.
func sessionRecord(launcher, checkout, dir, session string) (registry.Record, error) {
	switch launcher {
	case membership.KindCcy:
		if dir != checkout {
			return registry.Record{}, fmt.Errorf("session %s: a ccy session runs in its checkout %s, not %s", session, checkout, dir)
		}
		return registry.Record{Name: session, Dir: checkout, Prefix: launcher}, nil
	case membership.KindCC:
		resolved, err := hostDir(checkout, dir)
		if err != nil {
			return registry.Record{}, fmt.Errorf("session %s: %w", session, err)
		}
		return registry.Record{Name: session, Dir: resolved, Prefix: launcher}, nil
	}
	return registry.Record{}, fmt.Errorf("%q is not a seat's launcher (ccy or cc)", launcher)
}

// syncSession is SyncSession for the session of rec (its name, launcher and directory).
func syncSession(rec registry.Record, checkout string, where Where, nowMS int64) (Synced, error) {
	session := rec.Name
	list, err := sessionSeats(checkout, session, where.Getenv)
	if err != nil {
		return Synced{}, err
	}
	if list == "" {
		return Synced{Nothing: fmt.Sprintf("session %s holds no seat", session)}, nil
	}
	id, err := syncSeats(rec, checkout, list, where, nowMS)
	if errors.Is(err, errNothingToSync) {
		return Synced{List: list, Nothing: err.Error()}, nil
	}
	return Synced{ID: id, List: list}, err
}

// sessionSeats is the seat list session's own state names, "" for none.
func sessionSeats(checkout, session string, getenv func(string) string) (string, error) {
	var items []string
	if name, err := paths.ParseSessionName(session); err == nil {
		store, storeErr := seatStore(getenv)
		if storeErr != nil {
			return "", storeErr
		}
		d, found, readErr := readDesired(store.DesiredFile(name), name)
		if readErr != nil {
			return "", readErr
		}
		for _, s := range d.Seats {
			items = append(items, s.Seat+"@"+s.Team.String())
		}
		if found && len(items) > 0 {
			return strings.Join(items, ","), nil
		}
	}
	report, err := membership.ReadReport(checkout, session)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	for _, held := range report.Seats {
		items = append(items, held.Seat+"@"+held.Team)
	}
	return strings.Join(items, ","), nil
}

// errNothingToSync is SyncSeats' answer when the session recorded no conversation it can resume.
// It stays in this package: a caller reads SyncSession's Synced.Nothing.
var errNothingToSync = errors.New("the session recorded no conversation to carry into its seats")

// SyncSeats carries the conversation session ended in (its own record, read as a restore reads it,
// the transcript where launcher keeps it) into the records of the seats of list it held, as
// launcher's, and is that id. A session with no conversation (none recorded, or one that never
// took a turn) is errNothingToSync, and the seats' records stay as they were.
func SyncSeats(launcher, checkout, session, list string, where Where, nowMS int64) (string, error) {
	rec, err := sessionRecord(launcher, checkout, checkout, session)
	if err != nil {
		return "", err
	}
	return syncSeats(rec, checkout, list, where, nowMS)
}

// syncSeats is SyncSeats for the session of rec, a ccy or a host cc one: the one writer of a
// session's end into its seats' records.
func syncSeats(rec registry.Record, checkout, list string, where Where, nowMS int64) (string, error) {
	seats, err := parseList(list)
	if err != nil {
		return "", err
	}
	canonical := membership.Canonical(seats)
	rec.Args = []string{ccyenv.FlagTeams, canonical}
	r, err := readRecorded(rec, where)
	if errors.Is(err, errNotRecorded) || errors.Is(err, errNoTranscript) {
		return "", fmt.Errorf("%w (%w)", errNothingToSync, err)
	}
	if err != nil {
		return "", fmt.Errorf("the conversation of session %s: %w", rec.Name, err)
	}
	written, err := newSeatRecord(rec.Prefix, rec.Dir, r.id, SourceExit, nowMS)
	if err != nil {
		return "", err
	}
	root, err := os.OpenRoot(checkout)
	if err != nil {
		return "", fmt.Errorf("the seat records of %s: %w", checkout, err)
	}
	if err := errors.Join(recordSeatsIn(root, checkout, seats, written), root.Close()); err != nil {
		return "", err
	}
	return r.id, nil
}
