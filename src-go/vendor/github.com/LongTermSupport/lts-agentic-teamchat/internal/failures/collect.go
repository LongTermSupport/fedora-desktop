package failures

import (
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/homefs"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
)

// Root is a directory to look for member stores under. Optional is a root that may be absent: the
// default places, where a host may simply have no such members.
type Root struct {
	Path     string
	Optional bool
}

// Source is where member stores are looked for, by their grammar. A state root holds a team
// directory each (a host member's seats, or a session's, as `seat set-aside --state` names). A
// seat store root is the owner's seat store (paths.SeatStore): its sessions' seats and its pool's
// seats are read, never its released directory.
type Source struct {
	States     []Root
	SeatStores []Root
}

// Query is what a collection asks. Team, when set, limits it to one team. Members, when set,
// limits it to the stores of those seat IDs, which Identify tells (it reads a member's own
// identity from its store; "" with no error is a seat dir that has none yet).
type Query struct {
	SinceMS, NowMS int64
	Team           string
	Members        []string
	Identify       func(*homefs.Root, paths.Seat) (string, error)
}

// Result is the records of every readable store, merged and oldest first; how many stores were
// reached and read; and a line for every thing that could not be read or trusted. A result with
// Problems is partial data.
type Result struct {
	Records  []Record
	Reached  int
	Problems []string
	// Notes are facts about the records that leave them whole: they never make the result partial.
	Notes []string
}

// clampedIn is how many of rs were read as now for being dated far ahead of it.
func clampedIn(rs []Record) int {
	n := 0
	for _, r := range rs {
		if r.Clamped {
			n++
		}
	}
	return n
}

// ReachedNone is the problem a collection names when it reached no member store at all: that is
// not the same as a host with no failures, so the result is partial data.
const ReachedNone = "no member store was reached"

// Collect reads every member store Source names. A directory that disappears between its listing
// and its opening is a race and passes quietly; any other failure is a problem named in the
// result, and the other stores are still read.
func Collect(src Source, q Query) Result {
	c := &collector{q: q, matched: map[string]bool{}}
	for _, r := range src.States {
		c.state(r)
	}
	for _, r := range src.SeatStores {
		c.seatStore(r)
	}
	for _, m := range q.Members {
		if !c.matched[m] {
			c.problem("no member store found for seat %s", m)
		}
	}
	if c.reached == 0 && len(c.problems) == 0 {
		c.problem("%s: a host that reaches none cannot say it has no failures", ReachedNone)
	}
	res := Result{Records: Since(Merge(c.lists...), q.SinceMS), Reached: c.reached, Problems: c.problems}
	if n := clampedIn(res.Records); n > 0 {
		res.Notes = append(res.Notes, fmt.Sprintf("%d records dated more than two minutes ahead were read as now (did the clock step back?)", n))
	}
	if c.extra > 0 {
		res.Problems = append(res.Problems, fmt.Sprintf("and %d more problems not named", c.extra))
	}
	return res
}

type collector struct {
	q        Query
	lists    [][]Record
	reached  int
	problems []string
	extra    int
	matched  map[string]bool
}

func (c *collector) problem(format string, args ...any) {
	if len(c.problems) >= MaxNamed {
		c.extra++
		return
	}
	c.problems = append(c.problems, fmt.Sprintf(format, args...))
}

// open opens dir as a root, or says why it could not; gone is a directory that is not there.
func (c *collector) open(path string, need homefs.Need) (root *homefs.Root, gone bool) {
	r, err := homefs.Open(path, need)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, true
	}
	if err != nil {
		c.problem("%s: not read: %v", path, err)
		return nil, false
	}
	return r, false
}

func (c *collector) closeRoot(r *homefs.Root) {
	if err := r.Close(); err != nil {
		c.problem("%s: not closed: %v", r.Path(), err)
	}
}

// state reads a root of team directories.
func (c *collector) state(r Root) {
	root, gone := c.open(r.Path, homefs.Owned)
	if gone {
		if !r.Optional {
			c.problem("%s: no such directory", r.Path)
		}
		return
	}
	if root == nil {
		return
	}
	defer c.closeRoot(root)
	c.teams(root, r.Path)
}

// seatStore reads the sessions and the pool of a seat store root.
func (c *collector) seatStore(r Root) {
	store, err := paths.SeatStore(r.Path)
	if err != nil {
		c.problem("%s: %v", r.Path, err)
		return
	}
	root, gone := c.open(store.Root(), homefs.Owned)
	if gone {
		if !r.Optional {
			c.problem("%s: no such directory", store.Root())
		}
		return
	}
	if root == nil {
		return
	}
	defer c.closeRoot(root)
	c.sessions(root, store.Sessions())
	c.pool(root, store.Pool())
}

// children lists dir's directories whose names the grammar takes, naming those it does not. A
// claim or set-aside entry is no seat and is passed over.
func (c *collector) children(root *homefs.Root, dir string, ok func(string) bool) []string {
	entries, err := root.Entries(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		c.problem("%s: not listed: %v", dir, err)
		return nil
	}
	var out []string
	for _, e := range entries {
		full := dir + "/" + e.Name
		switch {
		case isLeftover(e.Name):
		case e.Type&fs.ModeSymlink != 0:
			c.problem("%s: a link, not read", full)
		case !e.Type.IsDir():
		case !ok(e.Name):
			c.problem("%s: not a name this directory holds, not read", full)
		default:
			out = append(out, e.Name)
		}
	}
	return out
}

// isLeftover is a claim being placed or a store set aside, which is no seat.
func isLeftover(name string) bool {
	return paths.IsClaimName(name) || strings.Contains(name, ".aside-")
}

func okTeam(s string) bool    { _, err := paths.ParseTeamID(s); return err == nil }
func okSession(s string) bool { _, err := paths.ParseSessionName(s); return err == nil }
func okCheckout(s string) bool {
	_, err := paths.ParseCheckoutKey(s)
	return err == nil
}
func okSeat(s string) bool { _, err := paths.ParseSeatName(s); return err == nil }

// teams visits each team directory of dir.
func (c *collector) teams(root *homefs.Root, dir string) {
	for _, name := range c.children(root, dir, okTeam) {
		if c.q.Team != "" && c.q.Team != name {
			continue
		}
		c.visit(root, dir+"/"+name, name)
	}
}

func (c *collector) sessions(root *homefs.Root, dir string) {
	for _, s := range c.children(root, dir, okSession) {
		c.teams(root, dir+"/"+s)
	}
}

func (c *collector) pool(root *homefs.Root, dir string) {
	for _, k := range c.children(root, dir, okCheckout) {
		for _, team := range c.children(root, dir+"/"+k, okTeam) {
			if c.q.Team != "" && c.q.Team != team {
				continue
			}
			for _, seat := range c.children(root, dir+"/"+k+"/"+team, okSeat) {
				c.visit(root, dir+"/"+k+"/"+team+"/"+seat, team)
			}
		}
	}
}

// visit reads one seat directory's failures.
func (c *collector) visit(parent *homefs.Root, dir, teamName string) {
	team, err := paths.ParseTeamID(teamName)
	if err != nil {
		c.problem("%s: %v", dir, err)
		return
	}
	seat, err := paths.SeatAt(dir)
	if err != nil {
		c.problem("%s: %v", dir, err)
		return
	}
	sub, err := parent.Sub(dir, homefs.Private)
	if errors.Is(err, fs.ErrNotExist) {
		return
	}
	if err != nil {
		c.problem("%s: not read: %v", dir, err)
		return
	}
	defer c.closeRoot(sub)
	if !c.member(sub, seat) {
		return
	}
	recs, dropped, err := Load(sub, seat, team, c.q.NowMS)
	if err != nil {
		c.problem("%v", err)
		return
	}
	c.reached++
	for _, d := range dropped {
		c.problem("%s", d)
	}
	c.lists = append(c.lists, recs)
}

// member is whether the store is one the query wants: any, or one of the named seats'.
func (c *collector) member(sub *homefs.Root, seat paths.Seat) bool {
	if len(c.q.Members) == 0 {
		return true
	}
	if c.q.Identify == nil {
		c.problem("%s: no way to tell whose store it is", seat.Dir())
		return false
	}
	id, err := c.q.Identify(sub, seat)
	if err != nil {
		c.problem("%s: whose store it is was not read: %v", seat.Dir(), err)
		return false
	}
	if !slices.Contains(c.q.Members, id) {
		return false
	}
	c.matched[id] = true
	return true
}
