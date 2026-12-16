package failures

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/homefs"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
)

// fileMode is the failures file's mode.
const fileMode = 0o600

// Load reads seat's failures file through root, the seat's directory. A missing file is no
// records. Each line is validated against team and nowMS: a line that fails is dropped and named
// in dropped, and only the newest MaxRecords are kept. A file over MaxFile, a link or another
// user's file is an error: the store is unreadable.
func Load(root *homefs.Root, seat paths.Seat, team paths.TeamID, nowMS int64) (recs []Record, dropped []string, err error) {
	path := seat.Failures()
	f, err := root.Read(path, MaxFile)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, fmt.Errorf("failures: read %s: %w", path, err)
	}
	recs, dropped = parse(f.Data, team, nowMS, path)
	return recs, dropped, nil
}

// parse is data's valid records, newest MaxRecords, and a name for each line it dropped.
func parse(data []byte, team paths.TeamID, nowMS int64, path string) ([]Record, []string) {
	var (
		recs    []Record
		dropped []string
	)
	for i, line := range bytes.Split(data, []byte("\n")) {
		if len(line) == 0 {
			continue
		}
		bad := func(why error) { dropped = append(dropped, fmt.Sprintf("%s: line %d dropped: %v", path, i+1, why)) }
		if len(line) > MaxLine {
			bad(fmt.Errorf("longer than %d bytes", MaxLine))
			continue
		}
		var r Record
		if err := json.Unmarshal(line, &r); err != nil {
			bad(errors.New("not a record"))
			continue
		}
		if err := Validate(r, team); err != nil {
			bad(err)
			continue
		}
		recs = append(recs, Clamp(r, nowMS))
	}
	slices.SortStableFunc(recs, cmpRecords)
	if over := len(recs) - MaxRecords; over > 0 {
		recs = recs[over:]
	}
	return recs, dropped
}

// loader is Load, as Append reads the file through it.
type loader func(*homefs.Root, paths.Seat, paths.TeamID, int64) ([]Record, []string, error)

// MaxAsides bounds the set-aside files a seat keeps: the newest, the older removed.
const MaxAsides = 5

// asideTries bounds the names tried for one set-aside, for several in one millisecond.
const asideTries = 16

// SkippedError is a failures file that could not be set aside, or an old set-aside that could not
// be removed. It is the caller's to name once: the record is an add-on and never fails the store.
type SkippedError struct {
	Path string
	Err  error
}

func (e *SkippedError) Error() string { return fmt.Sprintf("failures: %s: %v", e.Path, e.Err) }

// Unwrap is the cause.
func (e *SkippedError) Unwrap() error { return e.Err }

// Path is seat's failures file, for the one place besides this package that must name it: a test
// that plants one.
func Path(seat paths.Seat) string { return seat.Failures() }

// Append adds add to seat's failures file through root, the seat's directory, each once per item
// and seat, and replaces the file whole (a temp file renamed over it). The record is an add-on
// and must not stop the store it sits beside, so a file of the member's own that does not read
// cleanly (a line dropped, or a read refused for its ownership or type) is moved aside whole to
// Seat.FailuresAside(nowMS) (a counter after it when that name is taken), and the records go to
// a fresh file; aside is that name, "" when nothing was set aside, for the caller to report. Only
// the newest MaxAsides set-aside files are kept. A file that cannot be set aside is left as it is,
// nothing is written and the error is a *SkippedError; so is any other read error, which leaves
// the file in place too; so is a record that could not be written,
// and an old aside that could not be removed after the records were. The only other error is a
// record that is itself invalid, a fault of the caller. It is whether any record was added.
func Append(root *homefs.Root, seat paths.Seat, team paths.TeamID, nowMS int64, add ...Record) (added bool, aside string, err error) {
	return appendWith(Load, root, seat, team, nowMS, add...)
}

// appendWith is Append reading the file through load.
func appendWith(load loader, root *homefs.Root, seat paths.Seat, team paths.TeamID, nowMS int64, add ...Record) (added bool, aside string, err error) {
	for _, r := range add {
		if err := Validate(r, team); err != nil {
			return false, "", fmt.Errorf("failures: refusing to write a record: %w", err)
		}
	}
	list, dropped, err := load(root, seat, team, nowMS)
	if err != nil && !errors.Is(err, homefs.ErrConfig) {
		// Not the file's fault: it stays in place, so what a consumer deduped against survives.
		return false, "", &SkippedError{Path: seat.Failures(), Err: fmt.Errorf("not read: %w", err)}
	}
	if err != nil || len(dropped) > 0 {
		if aside, err = setAside(root, seat, nowMS); err != nil {
			return false, "", err
		}
		list = nil
	}
	for _, r := range add {
		var one bool
		if list, one = Add(list, r); one {
			added = true
		}
	}
	if !added {
		return false, aside, pruneAsides(root, seat, aside)
	}
	var b bytes.Buffer
	if err := Encode(&b, list); err != nil {
		return false, aside, &SkippedError{Path: seat.Failures(), Err: err}
	}
	if err := root.Replace(seat.Failures(), b.Bytes(), fileMode); err != nil {
		return false, aside, &SkippedError{Path: seat.Failures(), Err: fmt.Errorf("not written: %w", err)}
	}
	return true, aside, pruneAsides(root, seat, aside)
}

// setAside moves the failures file to a name that is free, never replacing one.
func setAside(root *homefs.Root, seat paths.Seat, nowMS int64) (string, error) {
	var last error
	for n := 0; n <= asideTries; n++ {
		name := seat.FailuresAside(nowMS)
		if n > 0 {
			name += "-" + strconv.Itoa(n)
		}
		err := root.Rename(seat.Failures(), name)
		if err == nil {
			return name, nil
		}
		if !errors.Is(err, fs.ErrExist) {
			return "", &SkippedError{Path: seat.Failures(), Err: fmt.Errorf("not set aside: %w", err)}
		}
		last = err
	}
	return "", &SkippedError{Path: seat.Failures(), Err: fmt.Errorf("not set aside, every name taken: %w", last)}
}

// asideKey orders a set-aside name by its time, then its counter.
func asideKey(name string) (ms, n int64, ok bool) {
	_, rest, found := strings.Cut(name, ".aside-")
	if !found {
		return 0, 0, false
	}
	msText, nText, _ := strings.Cut(rest, "-")
	ms, err := strconv.ParseInt(msText, 10, 64)
	if err != nil {
		return 0, 0, false
	}
	if nText != "" {
		if n, err = strconv.ParseInt(nText, 10, 64); err != nil {
			return 0, 0, false
		}
	}
	return ms, n, true
}

// pruneAsides removes the oldest set-aside files beyond MaxAsides, never the one just made.
func pruneAsides(root *homefs.Root, seat paths.Seat, keep string) error {
	entries, err := root.Entries(seat.Dir())
	if err != nil {
		return &SkippedError{Path: seat.Dir(), Err: err}
	}
	prefix := path.Base(seat.Failures()) + ".aside-"
	var names []string
	for _, e := range entries {
		if strings.HasPrefix(e.Name, prefix) {
			if _, _, ok := asideKey(e.Name); ok {
				names = append(names, e.Name)
			}
		}
	}
	slices.SortFunc(names, func(a, b string) int {
		am, an, _ := asideKey(a)
		bm, bn, _ := asideKey(b)
		return cmp.Or(cmp.Compare(am, bm), cmp.Compare(an, bn))
	})
	var errs []error
	for i := 0; i < len(names)-MaxAsides; i++ {
		full := seat.Dir() + "/" + names[i]
		if full == keep {
			continue
		}
		if err := root.Unlink(full); err != nil && !errors.Is(err, fs.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	if len(errs) > 0 {
		return &SkippedError{Path: seat.Dir(), Err: errors.Join(errs...)}
	}
	return nil
}
