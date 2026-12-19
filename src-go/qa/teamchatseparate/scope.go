package teamchatseparate

import (
	"path"
	"regexp"
	"strings"
)

// v2Prefix is how every v2 name begins (D 3.1).
const v2Prefix = "teamchat"

// v2Packages holds every v2 Go package.
const v2Packages = "src-go/internal/teamchat/"

// homes are the two named homes of deliberate v1 references inside v2Packages (D 4.1): the v1
// constants v2 needs to stay away from v1, and the migration's v1 adapter.
var homes = []string{
	v2Packages + "v1names/",
	v2Packages + "migrate/v1/",
}

// ScanPaths are the paths the git listing is asked for: every scoped file lies below one.
func ScanPaths() []string {
	return []string{"src-go/internal/teamchat", "src-go/cmd", "files", "playbooks/imports", "tasks", "vars"}
}

// InScope is whether v2 owns the file (D 4.1 part 1): the v2 Go packages bar the two homes, a
// command under src-go/cmd/teamchat*, anything under files/, tasks/ or vars/ below a component
// named teamchat*, and a play play-teamchat*.yml or .yaml anywhere under playbooks/imports/
// (most plays live in a category under optional/).
func InScope(p string) bool {
	switch {
	case strings.HasPrefix(p, v2Packages):
		for _, home := range homes {
			if strings.HasPrefix(p, home) {
				return false
			}
		}
		return true
	case strings.HasPrefix(p, "src-go/cmd/"):
		return strings.HasPrefix(strings.TrimPrefix(p, "src-go/cmd/"), v2Prefix)
	case strings.HasPrefix(p, "files/"), strings.HasPrefix(p, "tasks/"), strings.HasPrefix(p, "vars/"):
		parts := strings.Split(p, "/")
		for _, part := range parts[1:] {
			if strings.HasPrefix(part, v2Prefix) {
				return true
			}
		}
		return false
	case strings.HasPrefix(p, "playbooks/imports/"):
		name := path.Base(p)
		return strings.HasPrefix(name, "play-"+v2Prefix) && (path.Ext(name) == ".yml" || path.Ext(name) == ".yaml")
	}
	return false
}

// SharedFiles are the files outside the scope that a v2 play or task file may name, each with
// why it is shared rather than v2's own.
var SharedFiles = map[string]string{
	"tasks/build-go-command.yml": "the one build of every Go command in this repository (src-go/CLAUDE.md)",
	"vars/golang.yml":            "the oldest Go every Go build in this repository accepts; v2's controller build checks it like play-golang.yml",
	"tasks/element-desktop.yml":  "Element's one install, which every play that opens a team in Element imports",
	"tasks/element-team-ca.yml": "the team CA placed where Element reads it: client-neutral, reads v2's roots, and " +
		"the v1 Element play imports it too until v1 goes (Plan 00282 Task 1.2)",
	"tasks/https-team-ca.yml": "the https teams and their CAs, read the same for every client from v2's roots",
	"tasks/lightning-team-ca.yml": "the team CA placed where Lightning reads it: client-neutral, reads v2's roots, " +
		"and the v1 Element play imports it too until v1 goes (Plan 00282 Task 1.2)",
	"tasks/lightning-team-preset.yml": "the lightning-lts team settings preset every Lightning launcher names: client-neutral, " +
		"and the v1 Element play imports it too until v1 goes (Plan 00254 Task 5.6)",
	"vars/lightning-team-defaults.json": "the Lightning team defaults' one home: client-neutral data the v2 and v1 " +
		"Element plays and the Go tests read alike, kept out of any tree that moves to its own repository (issue #677)",
	"vars/matrix-clients.json": "the Matrix client list's neutral copy, outside both v1's helpers and the Go tree bound " +
		"for ccy; matrixclientguards holds every copy the same until Plan 00270 Task 4.6 leaves one",
}

// reference is a tasks/, files/ or vars/ path from the repository root, at the start of a value,
// after a quote, backtick, bracket or separator, or after ../, ./, a {{ }} directory, a quoted /
// (a path joined to root_dir with ~ or +) or a shell variable's /.
var reference = regexp.MustCompile("(?:^|[\\s\"'`=:,;\\[(]|\\./|\\}\\}/|['\"]/|\\$\\{?\\w+\\}?/)((?:tasks|files|vars)/[^\\s\"'`,;)\\]]+)")

// References is every tasks/, files/ or vars/ path the line names. A path built by a template is
// named up to its first {{, so it is judged, never skipped. One full stop ending a sentence is
// dropped; a path ending in /. or .. keeps it, so it is judged where it leads.
func References(line string) []string {
	matches := reference.FindAllStringSubmatch(line, -1)
	refs := make([]string, 0, len(matches))
	for _, m := range matches {
		ref := m[1]
		if strings.HasSuffix(ref, ".") && !strings.HasSuffix(ref, "/.") && !strings.HasSuffix(ref, "..") {
			ref = ref[:len(ref)-1]
		}
		refs = append(refs, ref)
	}
	return refs
}
