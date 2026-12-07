package checkoutpin

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/fsx"
)

// Admission is what a level makes of a pinned file's content (fedora-desktop issue #524):
//
//   - Q1. An approval records the content's digest and its reach: one line for each way the
//     content reaches past the container (a mount's option and resolved source, a saved SSH key,
//     network, team seat or role, a compose service and each of its host-reaching settings).
//     The reach is kept beside the record (<record>.reach, 0600), with the digest it belongs to,
//     so a reach of other content is never used.
//   - Q2. Admit admits the approved content at every level, and tells nobody.
//   - Q3. Other content: max refuses it; balanced refuses it only when its reach widens the
//     approved reach (Widening), and with no approval everything it reaches widens; relaxed
//     admits it.
//   - Q4. Admitted content that is not the approved one is told to the team's coordinator once
//     per content: the digest last admitted is kept (<record>.seen), and only content that
//     differs from it, and from the approval, is told. The first content of a checkout with
//     neither is the baseline, and is not told.
type Admission struct {
	// Refused is the refusal when the level does not admit the content; nil admits it.
	Refused *RefusalError
	// Told is the note for the coordinator about admitted content, "" for nothing to tell.
	Told string
	// Widens is the content's reach no approval covers.
	Widens []string
}

const (
	reachSuffix = ".reach"
	seenSuffix  = ".seen"
	reachHeader = "ccy-checkout-reach 1"
	seenHeader  = "ccy-checkout-seen 1"
)

// Admit is Q2-Q4.
func (s Store) Admit(level Level, checkout string, kind Kind, digest string, reach []string) (Admission, error) {
	recorded, at, found, err := s.read(checkout, kind)
	if err != nil || (found && recorded == digest) {
		return Admission{}, err
	}
	approved, err := s.reach(checkout, kind, recorded, found)
	if err != nil {
		return Admission{}, err
	}
	widens := Widening(kind, reach, approved)
	refusal := s.refusal(checkout, kind, found, at)
	refusal.Level, refusal.Widens = level, widens
	if level == LevelMax || (level == LevelBalanced && len(widens) > 0) {
		return Admission{Refused: refusal, Widens: widens}, nil
	}
	seen, seenFound, err := s.seen(checkout, kind)
	if err != nil {
		return Admission{}, err
	}
	if !seenFound || seen != digest {
		if err := s.writeLines(s.path(checkout, kind)+seenSuffix, "the last admitted "+string(kind)+" of "+checkout, seenHeader, []string{"sha256=" + digest}); err != nil {
			return Admission{}, err
		}
	}
	a := Admission{Widens: widens}
	if (found || seenFound) && seen != digest {
		a.Told = changeNote(level, refusal)
	}
	return a, nil
}

// Admitted is the re-check of content Admit has judged already (V4, before each `up -d`): the
// approved content passes at every level, and below max so does the content Admit last
// admitted (<record>.seen); anything else is Verify's refusal, so a change made after the
// judgement is refused. It writes and tells nothing.
func (s Store) Admitted(level Level, checkout string, kind Kind, digest string) error {
	err := s.Verify(checkout, kind, digest)
	var refusal *RefusalError
	if !errors.As(err, &refusal) || level == LevelMax {
		return err
	}
	seen, found, seenErr := s.seen(checkout, kind)
	switch {
	case seenErr != nil:
		return seenErr
	case found && seen == digest:
		return nil
	}
	return err
}

// refusal is the refusal of content other than the approved (or with no approval at all).
func (s Store) refusal(checkout string, kind Kind, found bool, at string) *RefusalError {
	switch {
	case !found:
		return &RefusalError{Kind: kind, Checkout: checkout, Why: "no approval is recorded for its content"}
	case kind == KindMounts:
		return &RefusalError{Kind: kind, Checkout: checkout, Why: "it, or where one of its sources resolves, has changed since it was approved (" + at + ")"}
	}
	return &RefusalError{Kind: kind, Checkout: checkout, Why: "it has changed since it was approved (" + at + ")"}
}

// maxShownReach is how many reach lines a message lists before it says how many more there are.
const maxShownReach = 12

// reachList is lines for a message, at most maxShownReach of them.
func reachList(lines []string) string {
	if len(lines) <= maxShownReach {
		return strings.Join(lines, "; ")
	}
	return strings.Join(lines[:maxShownReach], "; ") + fmt.Sprintf("; and %d more", len(lines)-maxShownReach)
}

// changeNote is Q4's note: what changed, that it was applied, and what reaches past the approval.
func changeNote(level Level, r *RefusalError) string {
	note := "ccy applied " + r.file() + " at pin level " + string(level) + ", though " + r.Why + "."
	if len(r.Widens) > 0 {
		note += " It reaches past the approved content: " + reachList(r.Widens) + "."
	}
	return note + " If the change is not wanted, fix the file; if it is, approve it: " + ApproveVerb(r.Kind, r.Checkout)
}

// Widening is the lines of now no line of approved covers, sorted. A mounts line ("ro PATH" or
// "rw PATH") is covered by an approved line of the same path or a directory above it, rw
// covering ro; any other kind's line only by itself.
func Widening(kind Kind, now, approved []string) []string {
	var out []string
	for _, line := range now {
		covered := slices.Contains(approved, line)
		if kind == KindMounts {
			covered = slices.ContainsFunc(approved, func(a string) bool { return mountCovers(a, line) })
		}
		if !covered && !slices.Contains(out, line) {
			out = append(out, line)
		}
	}
	slices.Sort(out)
	return out
}

func mountCovers(approved, line string) bool {
	aOpt, aPath, okA := strings.Cut(approved, " ")
	opt, p, ok := strings.Cut(line, " ")
	if !okA || !ok || (aOpt != "rw" && opt != aOpt) {
		return false
	}
	return p == aPath || under(p, aPath)
}

// MountsReach is the reach of mounts whose sources are resolved: "<opt> <source>" each.
func MountsReach(mounts []Mount) []string {
	out := make([]string, 0, len(mounts))
	for _, m := range mounts {
		out = append(out, m.Opt+" "+m.Src)
	}
	return out
}

// LastLaunchReach is the reach of saved launch choices: each SSH key forwarded, the network
// joined, each team seat taken and each role. The token chooses the account, not what the
// container reaches on this machine, so it is not reach.
func LastLaunchReach(settings []Setting) []string {
	var out []string
	for _, s := range settings {
		var label string
		switch s.Key {
		case "LAST_SSH_KEYS":
			label = "SSH key "
		case "LAST_NETWORK":
			label = "network "
		case "LAST_TEAMS":
			label = "team seat "
		case "LAST_TEAM_ROLES":
			label = "team role "
		default:
			continue
		}
		for item := range strings.FieldsFuncSeq(s.Value, func(r rune) bool { return r == ',' || r == ' ' || r == '\t' }) {
			out = append(out, label+item)
		}
	}
	return out
}

// composeReachKeys are a service's keys that reach past its container: onto this machine's
// files, ports, devices, privileges or namespaces, or into other networks and containers.
var composeReachKeys = []string{
	"cap_add", "cgroup", "cgroup_parent", "device_cgroup_rules", "devices", "gpus", "group_add", "ipc",
	"network_mode", "networks", "pid", "ports", "privileged", "runtime", "security_opt", "sysctls",
	"use_api_socket", "userns_mode", "uts", "volumes", "volumes_from",
}

// composeBuildReachKeys are a build's keys that reach past it: the host's network, SSH agent,
// secrets, privileges and contexts.
var composeBuildReachKeys = []string{"additional_contexts", "context", "entitlements", "network", "privileged", "secrets", "ssh"}

// ComposeReach is the reach of the compose files a digest covers: "service NAME" for each
// service, a line for each item of each composeReachKeys setting and of each
// composeBuildReachKeys setting of its build, and one for each top-level volume and network.
// A file that cannot be judged is one line saying so, which no approval of other content covers.
func ComposeReach(files []PinnedFile) []string {
	var out []string
	for _, f := range files {
		if !f.Compose {
			continue
		}
		lines, err := composeFileReach(f.Content)
		if err != nil {
			return []string{f.Name + " cannot be judged: " + err.Error()}
		}
		out = append(out, lines...)
	}
	slices.Sort(out)
	return slices.Compact(out)
}

func composeFileReach(content []byte) ([]string, error) {
	var doc struct {
		Services map[string]map[string]any `yaml:"services"`
		Volumes  map[string]any            `yaml:"volumes"`
		Networks map[string]any            `yaml:"networks"`
	}
	if err := yaml.Unmarshal(content, &doc); err != nil {
		return nil, err
	}
	var r reachLines
	for _, name := range slices.Sorted(maps.Keys(doc.Services)) {
		r.service(name, doc.Services[name])
	}
	for _, kind := range []string{"volume", "network"} {
		m := map[string]map[string]any{"volume": doc.Volumes, "network": doc.Networks}[kind]
		for _, name := range slices.Sorted(maps.Keys(m)) {
			def := m[name]
			if def == nil {
				def = map[string]any{}
			}
			r.one(kind+" "+name, def)
		}
	}
	return r.lines, r.err
}

// reachLines gathers a compose file's reach, keeping the first value it cannot write as JSON.
type reachLines struct {
	lines []string
	err   error
}

// service adds one service's lines.
func (r *reachLines) service(name string, svc map[string]any) {
	r.lines = append(r.lines, "service "+name)
	for _, key := range composeReachKeys {
		if v, ok := svc[key]; ok {
			r.items("service "+name+" "+key, v)
		}
	}
	build, ok := svc["build"].(map[string]any)
	if !ok && svc["build"] != nil {
		build = map[string]any{"context": svc["build"]}
	}
	for _, key := range composeBuildReachKeys {
		if v, ok := build[key]; ok {
			r.items("service "+name+" build."+key, v)
		}
	}
}

// items adds a line for each item of v: each element of a list, each key of a map, or v.
func (r *reachLines) items(prefix string, v any) {
	switch x := v.(type) {
	case []any:
		for _, item := range x {
			r.one(prefix, item)
		}
	case map[string]any:
		for _, k := range slices.Sorted(maps.Keys(x)) {
			r.one(prefix, map[string]any{k: x[k]})
		}
	default:
		r.one(prefix, v)
	}
}

func (r *reachLines) one(prefix string, v any) {
	text, err := json.Marshal(v)
	if err != nil {
		r.err = errors.Join(r.err, err)
		return
	}
	r.lines = append(r.lines, prefix+" "+string(text))
}

// reach is the reach recorded with the approval of digest (Q1); none when nothing is approved or
// the reach on file belongs to other content.
func (s Store) reach(checkout string, kind Kind, digest string, found bool) ([]string, error) {
	if !found {
		return nil, nil
	}
	lines, there, err := s.readLines(s.path(checkout, kind)+reachSuffix, reachHeader)
	if err != nil || !there || len(lines) == 0 || lines[0] != "sha256="+digest {
		return nil, err
	}
	return lines[1:], nil
}

// seen is the digest Admit last admitted that was not the approved one (Q4).
func (s Store) seen(checkout string, kind Kind) (string, bool, error) {
	lines, there, err := s.readLines(s.path(checkout, kind)+seenSuffix, seenHeader)
	if err != nil || !there {
		return "", false, err
	}
	if len(lines) != 1 || !strings.HasPrefix(lines[0], "sha256=") {
		return "", false, fmt.Errorf("%s is not a record of the last admitted content; remove it", s.path(checkout, kind)+seenSuffix)
	}
	return strings.TrimPrefix(lines[0], "sha256="), true, nil
}

// writeLines writes a file of the store: header, then each line, private.
func (s Store) writeLines(file, what, header string, lines []string) error {
	for _, l := range lines {
		if strings.ContainsAny(l, "\n\r") {
			return fmt.Errorf("refusing to write the %s: a line holds a line break", what)
		}
	}
	if err := s.mkdirs(file); err != nil {
		return err
	}
	return fsx.WriteAtomic(file, what, []byte(strings.Join(append([]string{header}, lines...), "\n")+"\n"), 0o600)
}

// readLines reads a file of the store written by writeLines, without its header.
func (s Store) readLines(file, header string) ([]string, bool, error) {
	data, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	text, ok := strings.CutSuffix(string(data), "\n")
	lines := strings.Split(text, "\n")
	if !ok || lines[0] != header {
		return nil, false, fmt.Errorf("%s is not a file ccy wrote; remove it", file)
	}
	return lines[1:], true, nil
}
