package rules

import (
	"strconv"
	"strings"

	"golang.org/x/tools/go/analysis"
)

// repoGroup is where a src-go package goes when the module is split (Plan 00270, INVENTORY.md).
type repoGroup int

const (
	// groupKit is the shared leaves, bound for lts-agentic-go-kit.
	groupKit repoGroup = iota
	// groupTeamchat is the v2 agent-team bus, bound for lts-agentic-teamchat.
	groupTeamchat
	// groupCcy is the launcher, its sessions and teams, bound for lts-agentic-ccy.
	groupCcy
	// groupStays is the desktop tools, which stay in fedora-desktop.
	groupStays
	// groupStaysV1 is the v1 bus, which stays in fedora-desktop and no moving package may import.
	groupStaysV1
)

// String is the group's name as INVENTORY.md writes it.
func (g repoGroup) String() string {
	switch g {
	case groupKit:
		return "kit"
	case groupTeamchat:
		return "teamchat"
	case groupCcy:
		return "ccy"
	case groupStays:
		return "stays"
	case groupStaysV1:
		return "stays-v1"
	}
	return "group " + strconv.Itoa(int(g))
}

// rank is the group's place in the order kit <- teamchat <- ccy <- stays: a package may import
// its own rank or a lower one. Both groups that stay share the top rank.
func (g repoGroup) rank() int {
	if g == groupStaysV1 {
		return int(groupStays)
	}
	return int(g)
}

// moves is whether the group leaves fedora-desktop.
func (g repoGroup) moves() bool { return g < groupStays }

// repoUnit gives a package directory, and every package under it without a longer row of its
// own, its group. unit is the path from the module root ("internal/teams", "cmd/ccy-teams").
type repoUnit struct {
	unit  string
	group repoGroup
}

// repoEdge is a known import against the order, kept by the ratchet until the task named cuts
// it. from and to are package paths from the module root.
type repoEdge struct {
	from, to, task string
}

// srcGoModule is the module the rule judges; its nested qa module is not judged.
const srcGoModule = "github.com/LongTermSupport/fedora-desktop/src-go"

// RepoBoundary holds src-go's imports to the order its repositories will have.
var RepoBoundary = newRepoBoundary(srcGoModule, repoGroups, repoBoundaryEdges)

const repoBoundaryDoc = `project_repo_boundary flags an import that crosses a planned repository boundary
(Plan 00270): src-go is to be split into lts-agentic-go-kit (group kit), lts-agentic-teamchat
(teamchat) and lts-agentic-ccy (ccy), with the desktop tools (stays) and the v1 bus (stays-v1)
left in fedora-desktop. Each package's group is a row of repoGroups in qa/rules/table.go, the
longest row that is the package's path or a directory above it.

Flagged, in every file of every package of the src-go module (test files and external test
packages included, the nested qa module not judged):

- an import against the order kit <- teamchat <- ccy <- stays: a package may import its own
  group or one to its left, so a kit package importing teamchat, or teamchat importing ccy, is
  flagged; after the split that import would be a cycle between repositories, or a leaf that
  cannot be extracted first;
- an import of a stays-v1 package from a package that moves: the new repositories carry the v2
  bus only (Plan 00270 Q4);
- a package with no group row, so a new package is placed before it can couple.

A known edge is excused only by its row in repoBoundaryEdges, naming the task that cuts it; the
rule's test fails a row whose edge is gone, so the ratchet only shrinks.

Not caught: a coupling that is not an import (a path into this repository's tree, a play run
from the checkout, a value a play owns: INVENTORY.md lists them), and a dependency through a
build flag (-X main.RootDir).

How to fix: invert the edge (move the shared part down into the lower group, or hand it in
through a seam the lower package defines), move the package to the group it belongs to (its
row), or keep the code that needs v1 in a package that stays.`

// newRepoBoundary is the rule over module, with the groups and the known edges given.
func newRepoBoundary(module string, groups []repoUnit, known []repoEdge) *analysis.Analyzer {
	return &analysis.Analyzer{
		Name: "project_repo_boundary",
		Doc:  repoBoundaryDoc,
		Run: perPass(func(pass *analysis.Pass) {
			runRepoBoundary(pass, module, groups, known)
		}),
		ResultType: noResultType,
	}
}

func runRepoBoundary(pass *analysis.Pass, module string, groups []repoUnit, known []repoEdge) {
	from, ok := repoRel(module, pass.Pkg.Path())
	if !ok || len(pass.Files) == 0 {
		return
	}
	fromGroup, ok := groupOf(groups, from)
	if !ok {
		pass.Reportf(pass.Files[0].Name.Pos(), "package %s has no group in the repository table (project_repo_boundary): add its row to repoGroups in qa/rules/table.go (kit, teamchat, ccy, stays or stays-v1; Plan 00270 INVENTORY.md)", from)
		return
	}
	for _, f := range pass.Files {
		for _, spec := range f.Imports {
			path, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				continue
			}
			to, inModule := repoRel(module, path)
			if !inModule || to == from {
				continue
			}
			toGroup, grouped := groupOf(groups, to)
			if !grouped || repoImportAllowed(fromGroup, toGroup) || knownEdge(known, from, to) {
				continue
			}
			if toGroup == groupStaysV1 {
				pass.Reportf(spec.Pos(), "%s (%s) imports %s, a v1 bus package (stays-v1), which never leaves fedora-desktop (project_repo_boundary): a package bound for a new repository carries the v2 bus only (Plan 00270 Q4); read the v2 equivalent, or keep the code that needs v1 in a package that stays", from, fromGroup, to)
				continue
			}
			pass.Reportf(spec.Pos(), "%s (%s) imports %s (%s), against the repository order kit <- teamchat <- ccy <- stays (project_repo_boundary): once split (Plan 00270) %s cannot reach %s; move the shared part down into %s, hand it in through a seam %s defines, or move the package to its right group", from, fromGroup, to, toGroup, fromGroup, toGroup, fromGroup, from)
		}
	}
}

// repoImportAllowed is whether a package of group from may import one of group to.
func repoImportAllowed(from, to repoGroup) bool {
	if to == groupStaysV1 && from.moves() {
		return false
	}
	return to.rank() <= from.rank()
}

// knownEdge is whether from importing to is a ratchet row.
func knownEdge(known []repoEdge, from, to string) bool {
	for _, e := range known {
		if e.from == from && e.to == to {
			return true
		}
	}
	return false
}

// groupOf is the group of the longest row that is rel or a directory above it.
func groupOf(groups []repoUnit, rel string) (repoGroup, bool) {
	best := -1
	for i, u := range groups {
		if (rel == u.unit || strings.HasPrefix(rel, u.unit+"/")) && (best < 0 || len(u.unit) > len(groups[best].unit)) {
			best = i
		}
	}
	if best < 0 {
		return 0, false
	}
	return groups[best].group, true
}

// repoRel is a package's path from module's root, with a test variant's suffixes taken off, and
// whether the package is in module, outside its nested qa module, and not a test binary's
// generated main ("<package>.test").
func repoRel(module, pkgPath string) (string, bool) {
	path := strings.TrimSuffix(strings.Fields(pkgPath + " ")[0], "_test")
	rel, ok := strings.CutPrefix(path, module+"/")
	if !ok || rel == "qa" || strings.HasPrefix(rel, "qa/") || strings.HasSuffix(rel, ".test") {
		return "", false
	}
	return rel, true
}
