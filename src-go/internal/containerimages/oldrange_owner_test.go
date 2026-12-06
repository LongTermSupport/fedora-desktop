package containerimages

import (
	"io/fs"
	"slices"
	"strings"
	"testing"
)

// ownerCase is one owner of a store path: whether the rootless user's namespace fails to map it
// (uid or gid, either one) and, if so, whether root's shift can place it.
type ownerCase struct {
	name      string
	uid, gid  int64
	foreign   bool
	shiftable bool
}

// ownerCases are the owners every judge of the old-range code must agree on (issue 563). The
// class: an owner judged by its uid alone, so a path whose uid is mapped and whose gid is not
// is passed over, though `podman system check` fails on it and rootless podman cannot override
// its permissions (a capability in a user namespace needs the uid and the gid mapped).
var ownerCases = []ownerCase{
	{"root", 0, 0, false, false},
	{"the user", 1000, 1000, false, false},
	{"current range", 524288, 524300, false, false},
	{"old uid and gid", 100099, 100103, true, true},
	{"old uid, the user's gid", 100005, 1000, true, true},
	{"old gid, the user's uid", 1000, 100005, true, true},
	{"old gid, root's uid", 0, 100005, true, true},
	{"old gid, a current-range uid", 524288, 100050, true, true},
	{"unmapped uid outside the old range", 65534, 1000, true, false},
	{"unmapped gid outside the old range", 1000, 65534, true, false},
	{"old gid past the current range's size", 1000, 100000 + 70000, true, false},
}

// nestedRel is a path deep inside a layer: the judges read every path, not a directory's top.
const nestedRel = "diff/usr/share/doc/pkg/examples/deep/file"

// TestEveryOwnerJudgeAgreesOnTheUidAndTheGid is the detector for issue 563: the scan, root's
// re-own and the triage's unshiftable mark each judge every owner case the same way.
func TestEveryOwnerJudgeAgreesOnTheUidAndTheGid(t *testing.T) {
	old := Range{Start: 100000, Count: 80000}
	for _, c := range ownerCases {
		t.Run(c.name, func(t *testing.T) {
			e := scanEntry{rel: "overlay/BASE/" + nestedRel, regular: true, uid: c.uid, gid: c.gid, size: 10, mode: 0o644}
			a := newAggregator(owners())
			a.add(e)
			dirs := a.result()
			if found := len(dirs) == 1; found != c.foreign {
				t.Fatalf("scan found it: %v, want %v (%+v)", found, c.foreign, dirs)
			}
			p := samplePlan()
			p.Old = old
			walk := reownWorld(map[string][]scanEntry{p.Store + "/overlay/L1": {{rel: nestedRel, regular: true, uid: c.uid, gid: c.gid, mode: 0o644}}})
			n, err := App{Env: Env{Walk: walk}}.reownDir((&fakeFiles{}).ops(), p, "overlay/L1", false)
			if wantErr := c.foreign && !c.shiftable; (err != nil) != wantErr {
				t.Errorf("reown error = %v, want an error: %v", err, wantErr)
			}
			if want := map[bool]int{true: 1}[c.foreign && c.shiftable]; err == nil && n != want {
				t.Errorf("reown counted %d paths, want %d", n, want)
			}
			if !c.foreign {
				return
			}
			tr := &triager{scan: Scan{Owners: owners()}, old: old}
			if got := tr.unshiftable(dirs[0]); got != !c.shiftable {
				t.Errorf("unshiftable = %v, want %v (%+v)", got, !c.shiftable, dirs[0])
			}
		})
	}
}

// A shift moves each unmapped id and keeps each mapped one.
func TestMoveShiftsOnlyTheUnmappedIDs(t *testing.T) {
	o := owners()
	for _, c := range [][4]int64{{1000, 100005, 1000, 524293}, {0, 100005, 0, 524293}, {100005, 0, 524293, 0}, {524300, 100050, 524300, 524338}} {
		uid, gid, err := o.move(c[0], c[1], oldRange)
		if err != nil || uid != c[2] || gid != c[3] {
			t.Errorf("move(%d, %d) = %d, %d, %v; want %d, %d", c[0], c[1], uid, gid, err, c[2], c[3])
		}
	}
}

// Issue 563: a base layer two images share, one of them a running container's, holding only
// old-range gids, some deep inside it, is reported; the running container's image is HELD and
// may only be left, and the report names the gids.
func TestASharedInUseBaseLayerWithOldGidsIsHeld(t *testing.T) {
	a := newAggregator(owners())
	for _, e := range []scanEntry{
		{rel: "overlay/BASE", uid: 1000, gid: 1000, mode: fs.ModeDir | 0o755},
		{rel: "overlay/BASE/diff/var/log", uid: 1000, gid: 100004, mode: fs.ModeDir | 0o775},
		{rel: "overlay/BASE/diff/usr/share/x/y/z", regular: true, uid: 524288, gid: 100050, size: 3, mode: 0o644},
		{rel: "overlay/TOP1/diff/app", regular: true, uid: 1000, gid: 1000, size: 5, mode: 0o644},
	} {
		a.add(e)
	}
	w := newStore().layers("BASE", "TOP1").image("SERVICE", "TOP1").layers("BASE", "TOP2").image("OTHER", "TOP2")
	w.container("C", "service", "SERVICE", "CL", "running")
	w.scan.Dirs = a.result()
	if len(w.scan.Dirs) != 1 || w.scan.Dirs[0].Key != "overlay/BASE" || w.scan.Dirs[0].Paths != 2 ||
		len(w.scan.Dirs[0].UIDs) != 0 || !slices.Equal(w.scan.Dirs[0].GIDs, []int64{100004, 100050}) {
		t.Fatalf("scan = %+v", w.scan.Dirs)
	}
	items := w.items()
	svc := find(t, items, kindImage, "SERVICE")
	if svc.proposal != proposeHeld || !slices.Equal(svc.allowed, []string{actLeave}) || !strings.Contains(svc.why, "service") ||
		!slices.Equal(svc.held, []string{"overlay/BASE (under running container service)"}) {
		t.Errorf("SERVICE = %+v", svc)
	}
	if other := find(t, items, kindImage, "OTHER"); !slices.Equal(other.held, svc.held) {
		t.Errorf("OTHER's share of the base layer is not held: %+v", other)
	}
	if report := triageReport(w.scan, oldRange, items); !strings.Contains(report, "uids none, gids 100004-100050") {
		t.Errorf("the report does not name the gids:\n%s", report)
	}
}
