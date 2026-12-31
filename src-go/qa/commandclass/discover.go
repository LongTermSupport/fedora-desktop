package commandclass

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Install is one command the source installs into a PATH directory, or a dest whose directory is
// a template, which cannot be placed statically (Unplaced; triage on the machine covers it).
type Install struct {
	// Path is the normalised install path (Row.Path's form); an unresolved part keeps its
	// template text.
	Path string
	// Source is the file and line of the first task that installs it.
	Source string
	// Unplaced marks a dest whose directory is a template, so the gate cannot say whether it is
	// on PATH; it is counted, never judged.
	Unplaced bool
}

// The roots the plays are read from.
const (
	playDir = "playbooks"
	taskDir = "tasks"
)

// hostPathDirs are the PATH directories a command is completed from.
var hostPathDirs = []string{"~/.local/bin", "/usr/local/bin", "/usr/local/sbin", "/usr/bin", "/usr/sbin", "/bin", "/sbin"}

// OnPath says whether an install path lies in a PATH directory.
func OnPath(p string) bool {
	return slices.Contains(hostPathDirs, path.Dir(p))
}

// Discover reads every install route the gate knows: in each play and task file, a
// go_command_dest, and a copy, template, get_url or unarchive dest or a file link. The installs
// are sorted by path, each once with its first source.
func Discover(fsys fs.FS) ([]Install, error) {
	found := map[string]string{}
	add := func(p, src string) {
		if _, dup := found[p]; !dup {
			found[p] = src
		}
	}
	files, docs, err := readYAML(fsys)
	if err != nil {
		return nil, err
	}
	// fileVars is each file's values from the vars files it loads and, for a task file, those
	// its importing plays load: a shared install task reads its dest from them.
	fileVars := map[string]map[string]string{}
	for _, f := range files {
		if err := varsFilesOf(fsys, f, docs[f], fileVars); err != nil {
			return nil, err
		}
	}
	for _, f := range files {
		discoverYAML(f, docs[f], fileVars[f], add)
	}
	out := make([]Install, 0, len(found))
	for p, src := range found {
		out = append(out, Install{Path: p, Source: src, Unplaced: strings.Contains(path.Dir(p), "{{")})
	}
	slices.SortFunc(out, func(a, b Install) int { return strings.Compare(a.Path, b.Path) })
	return out, nil
}

// readYAML is every play and task file, in walk order, and each one's documents.
func readYAML(fsys fs.FS) ([]string, map[string][]*yaml.Node, error) {
	var files []string
	docs := map[string][]*yaml.Node{}
	for _, dir := range []string{playDir, taskDir} {
		err := fs.WalkDir(fsys, dir, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if !d.Type().IsRegular() || (!strings.HasSuffix(p, ".yml") && !strings.HasSuffix(p, ".yaml")) {
				return nil
			}
			parsed, err := decodeAll(fsys, p)
			if err != nil {
				return err
			}
			files = append(files, p)
			docs[p] = parsed
			return nil
		})
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, nil, err
		}
	}
	return files, docs, nil
}

func decodeAll(fsys fs.FS, file string) ([]*yaml.Node, error) {
	body, err := fs.ReadFile(fsys, file)
	if err != nil {
		return nil, err
	}
	var docs []*yaml.Node
	dec := yaml.NewDecoder(bytes.NewReader(body))
	for {
		var doc yaml.Node
		if err := dec.Decode(&doc); err != nil {
			if errors.Is(err, io.EOF) {
				return docs, nil
			}
			return nil, fmt.Errorf("%s: %w", file, err)
		}
		docs = append(docs, &doc)
	}
}

// discoverYAML walks one file's installs. Its own vars: blocks come first; loaded are the values
// of the vars files it and its importers load, which fill only what those blocks leave unset.
func discoverYAML(file string, docs []*yaml.Node, loaded map[string]string, add func(p, src string)) {
	w := walker{file: file, vars: map[string]string{}, add: add}
	for _, doc := range docs {
		w.collectVars(doc)
	}
	fillUnset(w.vars, loaded)
	for _, doc := range docs {
		w.walk(doc, w.vars, nil)
	}
}

// varsFilesOf adds to fileVars the values of each vars file a play in file loads, for file and
// for every task file that play imports or includes. A vars file it names that is not in the
// tree, or whose place it cannot read, is an error: the gate would judge without its values.
// Two limits: the values reach only a task file the play imports directly, not one that task
// file imports in turn; and a task file two plays import with different vars files takes the
// values of the first play walked.
func varsFilesOf(fsys fs.FS, file string, docs []*yaml.Node, fileVars map[string]map[string]string) error {
	var plays []*yaml.Node
	for _, doc := range docs {
		findKey(doc, "vars_files", &plays)
	}
	for _, play := range plays {
		loaded := map[string]string{}
		refs := mapValue(play, "vars_files")
		for _, ref := range refs.Content {
			p, ok := repoPath(file, ref.Value)
			if ref.Kind != yaml.ScalarNode || !ok {
				return fmt.Errorf("%s:%d: vars_files names %q, a place the gate cannot read", file, ref.Line, ref.Value)
			}
			vdocs, err := decodeAll(fsys, p)
			if err != nil {
				return fmt.Errorf("%s:%d: vars_files names %s: %w", file, ref.Line, p, err)
			}
			for _, vd := range vdocs {
				for _, root := range vd.Content {
					fillUnset(loaded, scalars(root))
				}
			}
		}
		fillUnset(ensure(fileVars, file), loaded)
		for _, target := range importedTasks(file, play) {
			fillUnset(ensure(fileVars, target), loaded)
		}
	}
	return nil
}

// findKey appends each mapping under n that has key.
func findKey(n *yaml.Node, key string, out *[]*yaml.Node) {
	if n.Kind == yaml.MappingNode && mapValue(n, key) != nil {
		*out = append(*out, n)
	}
	for _, c := range n.Content {
		findKey(c, key, out)
	}
}

// importedTasks is each task file a play imports or includes by a name the gate can place.
func importedTasks(file string, n *yaml.Node) []string {
	var out []string
	if n.Kind == yaml.MappingNode {
		for i := 0; i+1 < len(n.Content); i += 2 {
			if p, ok := importTarget(file, n.Content[i].Value, n.Content[i+1]); ok {
				out = append(out, p)
			}
		}
	}
	for _, c := range n.Content {
		out = append(out, importedTasks(file, c)...)
	}
	return out
}

// importTarget is the task file one key and value import or include, in the short form or as
// its file: argument.
func importTarget(file, key string, ref *yaml.Node) (string, bool) {
	switch strings.TrimPrefix(key, "ansible.builtin.") {
	case "import_tasks", "include_tasks":
	default:
		return "", false
	}
	if ref.Kind == yaml.MappingNode {
		ref = mapValue(ref, "file")
	}
	if ref == nil || ref.Kind != yaml.ScalarNode {
		return "", false
	}
	return repoPath(file, ref.Value)
}

// mapValue is a mapping's value for key, or nil.
func mapValue(n *yaml.Node, key string) *yaml.Node {
	for i := 0; i+1 < len(n.Content); i += 2 {
		if n.Content[i].Value == key {
			return n.Content[i+1]
		}
	}
	return nil
}

// repoPath places a file a play names in the tree: a path under a leading template (the
// repository root, as "{{ root_dir }}/vars/x.yml" names it), or a plain path relative to the
// naming file's directory. Any other template, or an absolute path, cannot be placed.
func repoPath(from, ref string) (string, bool) {
	ref = strings.TrimSpace(ref)
	if strings.HasPrefix(ref, "{{") {
		_, rest, found := strings.Cut(ref, "}}/")
		if !found || rest == "" || strings.Contains(rest, "{{") {
			return "", false
		}
		return path.Clean(rest), true
	}
	if ref == "" || strings.Contains(ref, "{{") || path.IsAbs(ref) {
		return "", false
	}
	return path.Clean(path.Join(path.Dir(from), ref)), true
}

// ensure is m's map for key, made when absent.
func ensure(m map[string]map[string]string, key string) map[string]string {
	if m[key] == nil {
		m[key] = map[string]string{}
	}
	return m[key]
}

// fillUnset copies into dst each value of src whose key dst does not yet set.
func fillUnset(dst, src map[string]string) {
	for k, v := range src {
		if _, set := dst[k]; !set {
			dst[k] = v
		}
	}
}

// walker reads one YAML file. vars is every scalar variable any vars: block of the file sets
// (the first setting wins); a task's own vars: override it for that task.
type walker struct {
	file string
	vars map[string]string
	add  func(p, src string)
}

func (w *walker) collectVars(n *yaml.Node) {
	if n.Kind == yaml.MappingNode {
		for i := 0; i+1 < len(n.Content); i += 2 {
			if n.Content[i].Value == "vars" {
				for k, v := range scalars(n.Content[i+1]) {
					if _, set := w.vars[k]; !set {
						w.vars[k] = v
					}
				}
			}
		}
	}
	for _, c := range n.Content {
		w.collectVars(c)
	}
}

// scalars is a mapping's scalar values by key.
func scalars(n *yaml.Node) map[string]string {
	out := map[string]string{}
	if n.Kind != yaml.MappingNode {
		return out
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		if v := n.Content[i+1]; v.Kind == yaml.ScalarNode {
			out[n.Content[i].Value] = v.Value
		}
	}
	return out
}

// item is one loop item: a scalar ("" key) or a mapping's scalar fields.
type item map[string]string

func (w *walker) walk(n *yaml.Node, vars map[string]string, items []item) {
	if n.Kind == yaml.MappingNode {
		vars, items = w.task(n, vars, items)
	}
	for _, c := range n.Content {
		w.walk(c, vars, items)
	}
}

// task reads one mapping as a task: its vars and loop, which its children inherit, and any
// install it makes.
func (w *walker) task(n *yaml.Node, vars map[string]string, items []item) (map[string]string, []item) {
	keys := map[string]*yaml.Node{}
	for i := 0; i+1 < len(n.Content); i += 2 {
		keys[n.Content[i].Value] = n.Content[i+1]
	}
	if local, ok := keys["vars"]; ok {
		merged := maps(vars)
		for k, v := range scalars(local) {
			merged[k] = v
		}
		vars = merged
	}
	for _, key := range []string{"loop", "with_items"} {
		if l, ok := keys[key]; ok {
			items = loopItems(l)
		}
	}
	for _, key := range destParameters {
		if d, ok := keys[key]; ok && d.Kind == yaml.ScalarNode {
			w.install(d.Value, d.Line, vars, items)
		}
	}
	for key, v := range keys {
		w.module(strings.TrimPrefix(key, "ansible.builtin."), v, vars, items)
	}
	return vars, items
}

func maps(in map[string]string) map[string]string {
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

// loopItems is a literal loop's items; a loop over a variable is nil, so `item` stays a template.
func loopItems(n *yaml.Node) []item {
	if n.Kind != yaml.SequenceNode {
		return nil
	}
	var out []item
	for _, c := range n.Content {
		switch c.Kind {
		case yaml.ScalarNode:
			out = append(out, item{"": c.Value})
		case yaml.MappingNode:
			out = append(out, item(scalars(c)))
		case yaml.DocumentNode, yaml.SequenceNode, yaml.AliasNode:
		}
	}
	return out
}

func (w *walker) module(mod string, v *yaml.Node, vars map[string]string, items []item) {
	if v.Kind != yaml.MappingNode {
		return
	}
	args := scalars(v)
	line := func(key string) int {
		for i := 0; i+1 < len(v.Content); i += 2 {
			if v.Content[i].Value == key {
				return v.Content[i+1].Line
			}
		}
		return v.Line
	}
	switch mod {
	case "copy", "template", "get_url":
		dest := args["dest"]
		if dest == "" {
			return
		}
		if strings.HasSuffix(dest, "/") {
			dest += path.Base(args["src"])
		}
		w.install(dest, line("dest"), vars, items)
	case "unarchive":
		if dest := strings.TrimSuffix(args["dest"], "/"); dest != "" {
			w.install(dest+"/<unarchive "+path.Base(args["src"])+">", line("dest"), vars, items)
		}
	case "file":
		if args["state"] != "link" && args["state"] != "hard" {
			return
		}
		key := "path"
		if args["dest"] != "" {
			key = "dest"
		}
		w.install(args[key], line(key), vars, items)
	default:
	}
}

var (
	varRef  = regexp.MustCompile(`\{\{\s*([A-Za-z_][A-Za-z0-9_]*)\s*\}\}`)
	itemRef = regexp.MustCompile(`\{\{\s*item(?:\.([A-Za-z_][A-Za-z0-9_]*)|\[['"]([A-Za-z_][A-Za-z0-9_]*)['"]\])?\s*\}\}`)
	homeRef = regexp.MustCompile(`^(?:/home/\{\{\s*user_login\s*\}\}|\{\{\s*(?:user_home|ansible_env\.HOME|ansible_user_dir|real_user_home\.stdout|ansible_facts\['getent_passwd'\]\[user_login\]\[4\])\s*\}\})/`)
)

// destParameters are the keys a caller of a shared install task sets its dest in: the Go build
// task's go_command_dest and the ccy release task's ccy_command_dest.
var destParameters = []string{"go_command_dest", "ccy_command_dest"}

// isParameter reports whether dest is a shared task file's own dest: the caller's parameter,
// found where it is set.
func isParameter(dest string) bool {
	for _, key := range destParameters {
		if strings.TrimSpace(dest) == "{{ "+key+" }}" {
			return true
		}
	}
	return false
}

func (w *walker) install(dest string, line int, vars map[string]string, items []item) {
	if dest == "" || isParameter(dest) {
		return
	}
	dest = expand(dest, vars)
	dests := []string{dest}
	if itemRef.MatchString(dest) && len(items) > 0 {
		dests = dests[:0]
		for _, it := range items {
			dests = append(dests, withItem(dest, it))
		}
	}
	for _, d := range dests {
		d = homeRef.ReplaceAllString(d, "~/")
		if OnPath(d) || strings.Contains(path.Dir(d), "{{") {
			w.add(d, fmt.Sprintf("%s:%d", w.file, line))
		}
	}
}

// expand substitutes the variables it knows, a few rounds deep; the rest stay template text.
func expand(s string, vars map[string]string) string {
	for range 5 {
		next := varRef.ReplaceAllStringFunc(s, func(ref string) string {
			if v, ok := vars[varRef.FindStringSubmatch(ref)[1]]; ok {
				return v
			}
			return ref
		})
		if next == s {
			return s
		}
		s = next
	}
	return s
}

// withItem substitutes one loop item; a field the item lacks stays template text.
func withItem(s string, it item) string {
	return itemRef.ReplaceAllStringFunc(s, func(ref string) string {
		m := itemRef.FindStringSubmatch(ref)
		field := m[1] + m[2]
		if v, ok := it[field]; ok {
			return v
		}
		return ref
	})
}
