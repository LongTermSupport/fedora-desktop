package kit

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"time"
)

// Entry is one kit directory of a kit root: its digest name and when it was last modified, which
// orders the kits for "the one step back". Mod is the kit directory's own mtime, which only
// entries added or removed directly inside it change: it is not a reliable time the kit was
// placed, and the ordering by it is only as good as that.
type Entry struct {
	Name string
	Mod  time.Time
}

// Use is a running process that names a kit, by the kit environment variable or by a command line.
type Use struct {
	PID int
	Kit string
}

// Keep is why a kit stays, or that it does not.
type Keep int

// The verdicts, in the order they outrank each other.
const (
	// Removable is a kit that is none of the others.
	Removable Keep = iota
	// Current is the kit the root's current link names.
	Current
	// InUse is a kit a running process names.
	InUse
	// Previous is the most recently modified kit other than the current one, kept as a rollback.
	Previous
)

func (k Keep) String() string {
	switch k {
	case Removable:
		return "removable"
	case Current:
		return "current"
	case InUse:
		return "in use"
	case Previous:
		return "previous"
	}
	return fmt.Sprintf("keep(%d)", int(k))
}

// Verdict is the judgement of one kit: whether it stays and why, and the processes that hold it.
type Verdict struct {
	Kit  string
	Keep Keep
	Why  string
	PIDs []int
}

// ErrUnjudgeable is a root the kits cannot be judged for: a verdict that could not be reached is
// an error and removes nothing.
var ErrUnjudgeable = errors.New("the kit root cannot be judged")

// Judge is the verdict of every kit of a root, in name order. "The most recently modified" below is
// by Entry.Mod, the kit directory's own mtime, which is not a reliable placement time. current is the kit the root's
// current link names. A kit stays if it is current, if a running process names it (listing the
// pids), or if it is the most recently modified of the others (ties by name, so the choice is the
// same on every run); every other kit is Removable. A current that names no listed kit, or none at
// all, is ErrUnjudgeable with no verdicts. A process naming a kit the root does not hold adds none.
func Judge(kits []Entry, current string, uses []Use) ([]Verdict, error) {
	if current == "" {
		return nil, fmt.Errorf("%w: the root has no current kit", ErrUnjudgeable)
	}
	if !slices.ContainsFunc(kits, func(e Entry) bool { return e.Name == current }) {
		return nil, fmt.Errorf("%w: the current kit %q is not a kit of the root", ErrUnjudgeable, current)
	}
	pids := map[string][]int{}
	for _, u := range uses {
		pids[u.Kit] = append(pids[u.Kit], u.PID)
	}
	previous := previousOf(kits, current)
	out := make([]Verdict, 0, len(kits))
	for _, e := range kits {
		v := Verdict{Kit: e.Name, PIDs: pids[e.Name]}
		slices.Sort(v.PIDs)
		switch {
		case e.Name == current:
			v.Keep, v.Why = Current, "the root's current link names it"
		case len(v.PIDs) > 0:
			v.Keep, v.Why = InUse, fmt.Sprintf("%d running process(es) name it", len(v.PIDs))
		case e.Name == previous:
			v.Keep, v.Why = Previous, "the most recent kit before the current one, kept to roll back to"
		}
		out = append(out, v)
	}
	slices.SortFunc(out, func(a, b Verdict) int { return cmp.Compare(a.Kit, b.Kit) })
	return out, nil
}

// previousOf is the most recently modified kit that is not current, "" if there is none; the later
// name wins a tie, so the choice does not depend on the order kits are given in.
func previousOf(kits []Entry, current string) string {
	best, found := Entry{}, false
	for _, e := range kits {
		if e.Name == current {
			continue
		}
		if !found || e.Mod.After(best.Mod) || e.Mod.Equal(best.Mod) && e.Name > best.Name {
			best, found = e, true
		}
	}
	if !found {
		return ""
	}
	return best.Name
}
