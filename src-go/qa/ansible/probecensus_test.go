package ansible

import (
	"bufio"
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// The register census of probe-exit-read-as-answer (CLAUDE/QA.md, issue #719): every
// registered result in playbooks/, tasks/, vars/ and environment/, and every read of it, must
// be classified in testdata/probe-census.tsv, in the class and fixed or out of it with a
// reason. A register or a read the listing does not hold fails the test, so a new probe cannot
// enter the tree unread by a person, whatever form the rule can see. The rule decides by what a
// condition says; this census asks only that every read was judged.
//
// environment/*/host_vars/ is never opened: it holds the vault-encrypted host variables.
// Templates (*.j2 under files/) are searched for reads, as a play's register is read there too.

// censusDirs is where registered results are looked for.
var censusDirs = []string{"playbooks", tasksKey, "vars", "environment"}

// censusRepoFS is the repository the census is taken of.
var censusRepoFS = os.DirFS(filepath.Join("..", "..", ".."))

// censusListing is the classification of the repository's census.
var censusListing = filepath.Join("testdata", "probe-census.tsv")

// censusFixtureDir is a small tree and its listing, the census's proof that it fails on a
// register or a read the listing does not hold.
var censusFixtureDir = filepath.Join("..", "..", "..", "tests", "fixtures", "ansible-probe-census")

var updateCensus = flag.Bool("update-census", false,
	"rewrite testdata/probe-census.tsv: classified rows kept, new ones written with the verdict ?")

// censusRead is what follows a register's name, read as what the read takes from the result.
var censusRead = regexp.MustCompile(`^(?:\.(rc|stdout_lines|stdout|stderr_lines|stderr|failed|results|changed|skipped|` +
	`status|stat|json|content|msg|exists|matched|files|ansible_facts|cmd|end|start|delta|item)\b` +
	`|\s+is\s+(?:not\s+)?(failed|failure|succeeded|success|successful|changed|skipped)\b` +
	`|\[\s*['"](\w+)['"]\s*\])`)

// censusRegister is one task with a register.
type censusRegister struct {
	key, name, module, policy, file string
	node                            *yaml.Node
}

// censusScalar is one YAML scalar or template line, and the register task it is in (nil when
// in none).
type censusScalar struct {
	file, text string
	owner      *yaml.Node
}

// takeCensus is every register of the tree and every read of each, as listing keys
// (register, module, policy, reader file, kind) and the number of reads of each.
func takeCensus(fsys fs.FS) (map[string]int, error) {
	var all censusFound
	for _, dir := range censusDirs {
		if err := censusDir(fsys, dir, &all); err != nil {
			return nil, err
		}
	}
	templates, err := censusTemplates(fsys)
	if err != nil {
		return nil, err
	}
	all.scalars = append(all.scalars, templates...)
	census := map[string]int{}
	for _, r := range all.regs {
		reads := censusReads(r, all.scalars)
		if len(reads) == 0 {
			census[censusKey(r, "-", "-")] = 0
		}
		for k, n := range reads {
			census[k] = n
		}
	}
	return census, nil
}

// censusDir adds the registers and scalars of every YAML file under dir, environment/*/host_vars/
// left unopened.
func censusDir(fsys fs.FS, dir string, all *censusFound) error {
	ok, err := dirExists(fsys, dir)
	if err != nil || !ok {
		return fmt.Errorf("census: %s: not a directory (%w)", dir, err)
	}
	files, err := yamlFiles(fsys, dir, false)
	if err != nil {
		return err
	}
	for _, rel := range files {
		if strings.HasPrefix(rel, "environment/") && strings.Contains(rel, "/host_vars/") {
			continue
		}
		found, err := censusFile(fsys, rel)
		if err != nil {
			return err
		}
		all.regs = append(all.regs, found.regs...)
		all.scalars = append(all.scalars, found.scalars...)
	}
	return nil
}

// censusKey is a listing row's identity.
func censusKey(r censusRegister, reader, kind string) string {
	return strings.Join([]string{r.key, r.module, r.policy, reader, kind}, "\t")
}

// censusReads is every read of r outside its own task, by reader file and kind.
func censusReads(r censusRegister, scalars []censusScalar) map[string]int {
	reads := map[string]int{}
	for _, s := range scalars {
		if s.owner == r.node {
			continue
		}
		for from := 0; ; {
			i := strings.Index(s.text[from:], r.name)
			if i < 0 {
				break
			}
			start, end := from+i, from+i+len(r.name)
			from = end
			if start > 0 && censusNameByte(s.text[start-1], true) {
				continue
			}
			if end < len(s.text) && censusNameByte(s.text[end], false) {
				continue
			}
			reads[censusKey(r, s.file, censusKind(s.text[end:]))]++
		}
	}
	return reads
}

// censusNameByte is whether b continues a name: before it, a dot makes it an attribute.
func censusNameByte(b byte, before bool) bool {
	return b == '_' || b >= '0' && b <= '9' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || before && b == '.'
}

// censusKind is what a read takes from the result: an attribute, a test, or bare.
func censusKind(after string) string {
	m := censusRead.FindStringSubmatch(after)
	switch {
	case m == nil:
		return "bare"
	case m[1] != "":
		return m[1]
	case m[2] != "":
		return "is " + m[2]
	default:
		return m[3]
	}
}

type censusFound struct {
	regs    []censusRegister
	scalars []censusScalar
}

// censusFile is one YAML file's registers and scalars. A file that does not parse fails.
func censusFile(fsys fs.FS, rel string) (censusFound, error) {
	data, err := fs.ReadFile(fsys, rel)
	if err != nil {
		return censusFound{}, err
	}
	var found censusFound
	seen := map[string]int{}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	for {
		var doc yaml.Node
		err := dec.Decode(&doc)
		if errors.Is(err, io.EOF) {
			return found, nil
		}
		if err != nil {
			return censusFound{}, fmt.Errorf("census: %s: %w", rel, err)
		}
		censusNode(&doc, nil, rel, seen, &found)
	}
}

// censusNode walks n; owner is the innermost task with a register around it.
func censusNode(n, owner *yaml.Node, rel string, seen map[string]int, found *censusFound) {
	switch n.Kind {
	case yaml.ScalarNode:
		found.scalars = append(found.scalars, censusScalar{file: rel, text: n.Value, owner: owner})
	case yaml.MappingNode:
		if name := scalarValue(n, "register"); name != "" {
			owner = n
			seen[name]++
			key := rel + ":" + name
			if seen[name] > 1 {
				key += "#" + strconv.Itoa(seen[name])
			}
			policy := censusPolicy(n)
			if censusUnsetPipe(n) {
				policy += "+pipe"
			}
			found.regs = append(found.regs, censusRegister{
				key: key, name: name, module: censusModule(n), policy: policy, file: rel, node: n,
			})
		}
		for i := 0; i+1 < len(n.Content); i += 2 {
			if n.Content[i].Value == "register" {
				continue
			}
			censusNode(n.Content[i], owner, rel, seen, found)
			censusNode(n.Content[i+1], owner, rel, seen, found)
		}
	case yaml.DocumentNode, yaml.SequenceNode:
		for _, c := range n.Content {
			censusNode(c, owner, rel, seen, found)
		}
	case yaml.AliasNode:
		// An alias repeats the node it names, whose scalars are already counted where it stands.
	}
}

// censusModule is a register task's module, short name.
func censusModule(task *yaml.Node) string {
	if key := moduleOf(task); key != nil {
		return shortName(key.Value)
	}
	return "-"
}

// censusPolicy is how the task's own failure is treated: default (it fails the play), off
// (failed_when: false), ignore (ignore_errors: true) or custom (any other failed_when).
func censusPolicy(task *yaml.Node) string {
	if ie := mappingValue(task, "ignore_errors"); ie != nil && constantTrue(ie) {
		return "ignore"
	}
	fw := mappingValue(task, "failed_when")
	switch {
	case fw == nil:
		return "default"
	case isFalse(fw):
		return "off"
	default:
		return "custom"
	}
}

// censusJinja is a Jinja expression or statement, removed before a script is looked at.
var censusJinja = regexp.MustCompile(`(?s)\{\{.*?\}\}|\{%.*?%\}`)

// censusPipe is a pipe that is not an ||.
var censusPipe = regexp.MustCompile(`(?:^|[^|])\|(?:[^|]|$)`)

// censusUnsetPipe is whether a shell task's script holds a pipe and no pipefail: its exit is
// the last command's, so the policy's "its failure fails the play" does not reach the others.
func censusUnsetPipe(task *yaml.Node) bool {
	key := moduleOf(task)
	if key == nil || shortName(key.Value) != modShell {
		return false
	}
	script := mappingValue(task, key.Value)
	if script != nil && script.Kind == yaml.MappingNode {
		script = mappingValue(script, "cmd")
	}
	if script == nil || script.Kind != yaml.ScalarNode {
		return false
	}
	text := censusJinja.ReplaceAllString(script.Value, "")
	return censusPipe.MatchString(text) && !strings.Contains(text, "pipefail")
}

// censusTemplates is every line of every *.j2 under files/, owned by no task.
func censusTemplates(fsys fs.FS) ([]censusScalar, error) {
	var lines []censusScalar
	err := fs.WalkDir(fsys, "files", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type().IsRegular() && strings.HasSuffix(p, ".j2") {
			data, err := fs.ReadFile(fsys, p)
			if err != nil {
				return err
			}
			for _, line := range splitLines(data) {
				lines = append(lines, censusScalar{file: p, text: line})
			}
		}
		return nil
	})
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return lines, err
}

// censusRow is a listing row: its key, count, verdict and reason.
type censusRow struct {
	key, verdict, reason string
	count                int
}

// readCensusListing reads a listing: # comments, blank lines, and rows of eight tab-separated
// fields: register, module, policy, reader file, kind, count, verdict (fixed, out or ?), reason.
func readCensusListing(name string) (map[string]censusRow, error) {
	f, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	defer closeCensus(f)
	rows := map[string]censusRow{}
	sc := bufio.NewScanner(f)
	for n := 1; sc.Scan(); n++ {
		line := sc.Text()
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Split(line, "\t")
		if len(fields) != 8 {
			return nil, fmt.Errorf("%s:%d: %d fields, want 8", name, n, len(fields))
		}
		count, err := strconv.Atoi(fields[5])
		if err != nil {
			return nil, fmt.Errorf("%s:%d: count: %w", name, n, err)
		}
		key := strings.Join(fields[:5], "\t")
		if _, dup := rows[key]; dup {
			return nil, fmt.Errorf("%s:%d: row repeated", name, n)
		}
		rows[key] = censusRow{key: key, count: count, verdict: fields[6], reason: fields[7]}
	}
	return rows, sc.Err()
}

func closeCensus(f *os.File) {
	if err := f.Close(); err != nil {
		panic(err)
	}
}

// censusMismatches is every census key the listing does not classify (absent, a different
// count, verdict ?, or no reason) and every listing row the census no longer has.
func censusMismatches(census map[string]int, listing map[string]censusRow) []string {
	var out []string
	for key, n := range census {
		row, ok := listing[key]
		switch {
		case !ok:
			out = append(out, "unclassified: "+key+"\t"+strconv.Itoa(n))
		case row.count != n:
			out = append(out, fmt.Sprintf("count changed (%d listed, %d now): %s", row.count, n, key))
		case row.verdict != "fixed" && row.verdict != "out":
			out = append(out, "verdict "+strconv.Quote(row.verdict)+" (fixed or out wanted): "+key)
		case strings.TrimSpace(row.reason) == "":
			out = append(out, "no reason: "+key)
		}
	}
	for key := range listing {
		if _, ok := census[key]; !ok {
			out = append(out, "stale, no longer in the tree: "+key)
		}
	}
	slices.Sort(out)
	return out
}

// writeCensusListing rewrites a listing from the census: classified rows kept, new rows
// written unclassified (?), the header comment kept.
func writeCensusListing(name string, census map[string]int, listing map[string]censusRow) error {
	old, err := os.ReadFile(name)
	if err != nil {
		return err
	}
	var b strings.Builder
	for _, line := range strings.Split(string(old), "\n") {
		if !strings.HasPrefix(line, "#") {
			break
		}
		b.WriteString(line + "\n")
	}
	keys := make([]string, 0, len(census))
	for k := range census {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		row, ok := listing[k]
		if !ok || row.count != census[k] {
			row = censusRow{verdict: "?", reason: row.reason}
		}
		fmt.Fprintf(&b, "%s\t%d\t%s\t%s\n", k, census[k], row.verdict, row.reason)
	}
	return os.WriteFile(name, []byte(b.String()), 0o600)
}

// checkCensus takes the census of fsys and judges it against the listing.
func checkCensus(t *testing.T, fsys fs.FS, listingPath string, update bool) {
	t.Helper()
	census, err := takeCensus(fsys)
	if err != nil {
		t.Fatal(err)
	}
	listing, err := readCensusListing(listingPath)
	if err != nil {
		t.Fatal(err)
	}
	if update {
		if err := writeCensusListing(listingPath, census, listing); err != nil {
			t.Fatal(err)
		}
		return
	}
	if bad := censusMismatches(census, listing); len(bad) > 0 {
		t.Fatalf("%d census rows are not classified in %s (classify each read: fixed, or out with a "+
			"one-line reason; -update-census writes new rows with the verdict ?):\n%s",
			len(bad), listingPath, strings.Join(bad, "\n"))
	}
}

func TestProbeCensusClassifiesEveryRegisterAndReadOfTheTree(t *testing.T) {
	checkCensus(t, censusRepoFS, censusListing, *updateCensus)
}

// A register the listing does not hold, a read whose count changed, an unclassified verdict and
// a row the tree no longer has are each reported; the host_vars register is never seen.
func TestProbeCensusReportsEveryRowTheListingDoesNotClassify(t *testing.T) {
	census, err := takeCensus(os.DirFS(path.Join(filepath.ToSlash(censusFixtureDir), "tree")))
	if err != nil {
		t.Fatal(err)
	}
	for key := range census {
		if strings.Contains(key, "host_vars_must_not_be_read") {
			t.Fatalf("the census opened host_vars: %q", key)
		}
	}
	known := "tasks/probe.yml:known_probe\tcommand\tcustom\tplaybooks/play.yml\trc"
	fresh := "tasks/probe.yml:fresh_probe\tcommand\toff\ttasks/probe.yml\trc"
	listing := map[string]censusRow{
		known:                   {key: known, count: 2, verdict: "out", reason: "r"},
		"gone\t-\t-\t-\t-":      {key: "gone", verdict: "out", reason: "r"},
		fresh + "\tunused-kind": {verdict: "?"},
	}
	got := strings.Join(censusMismatches(census, listing), "\n")
	wants := []string{
		"unclassified: " + fresh,
		"count changed (2 listed, 1 now): " + known,
		"stale, no longer in the tree: gone",
		"stale, no longer in the tree: " + fresh + "\tunused-kind",
	}
	for _, want := range wants {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	listing = map[string]censusRow{known: {count: 1, verdict: "?"}, fresh: {count: 1, verdict: "fixed"}}
	got = strings.Join(censusMismatches(census, listing), "\n")
	if !strings.Contains(got, `verdict "?" (fixed or out wanted): `+known) || !strings.Contains(got, "no reason: "+fresh) {
		t.Errorf("an unclassified verdict or an empty reason passed:\n%s", got)
	}
}

func TestProbeCensusClassifiesEveryRegisterAndReadOfTheFixture(t *testing.T) {
	checkCensus(t, os.DirFS(path.Join(filepath.ToSlash(censusFixtureDir), "tree")),
		filepath.Join(censusFixtureDir, "census.tsv"), false)
}
