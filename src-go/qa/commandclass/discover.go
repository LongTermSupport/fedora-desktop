package commandclass

import (
	"bufio"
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

// The roots the plays and the image are read from.
const (
	playDir    = "playbooks"
	taskDir    = "tasks"
	Dockerfile = "files/var/local/claude-yolo/Dockerfile"
)

// hostPathDirs and imagePathDirs are the PATH directories a command is completed from.
var (
	hostPathDirs  = []string{"~/.local/bin", "/usr/local/bin", "/usr/local/sbin", "/usr/bin", "/usr/sbin", "/bin", "/sbin"}
	imagePathDirs = []string{"/usr/local/bin", "/usr/bin", "/bin"}
)

// OnPath says whether an install path lies in a PATH directory.
func OnPath(p string) bool {
	if abs, image := strings.CutPrefix(p, ImagePrefix); image {
		return slices.Contains(imagePathDirs, path.Dir(abs))
	}
	return slices.Contains(hostPathDirs, path.Dir(p))
}

// Discover reads every install route the gate knows: in each play and task file, a
// go_command_dest, and a copy, template, get_url or unarchive dest or a file link; in the ccy
// image's Dockerfile, a COPY, an install, a redirect, a link or a tar -C into a PATH directory.
// The installs are sorted by path, each once with its first source.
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
	if err := discoverDockerfile(fsys, add); err != nil {
		return nil, err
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

var (
	pathDir     = `(/usr/local/s?bin|/usr/s?bin|/s?bin)`
	dockerDest  = regexp.MustCompile(`(?:^COPY\s.*\s|>\s*|\binstall\s.*\s|\bln\s+-s\S*\s+\S+\s+)"?(` + pathDir + `/[A-Za-z0-9_.${}-]+)"?`)
	dockerTarTo = regexp.MustCompile(`\btar\s.*-C\s+` + pathDir + `\s+([A-Za-z0-9_.-]+)`)
	// dockerFor is a shell for loop's head: its variable and its word list.
	dockerFor = regexp.MustCompile(`\bfor\s+([A-Za-z_][A-Za-z0-9_]*)\s+in\s+([^;]*?)\s*;\s*do\b`)
	// literalWord is a loop word the text alone determines: no expansion, glob or quote.
	literalWord = regexp.MustCompile(`^[A-Za-z0-9_.+/@:%=,-]+$`)
	dockerDone  = regexp.MustCompile(`(?:^|[\s;&|])done\b`)
)

// dockerLoop is a shell for loop over literal words, open from its head to its done.
type dockerLoop struct {
	name  string
	words []string
}

// newDockerLoop reads a loop head; a loop over anything but literal words is nil, so its
// variable stays template text in the dests it names.
func newDockerLoop(line string) *dockerLoop {
	m := dockerFor.FindStringSubmatch(line)
	if m == nil {
		return nil
	}
	words := strings.Fields(m[2])
	if len(words) == 0 {
		return nil
	}
	for _, w := range words {
		if !literalWord.MatchString(w) {
			return nil
		}
	}
	return &dockerLoop{name: m[1], words: words}
}

// expand is a dest once per word when it names the loop's variable, else the dest alone.
func (l *dockerLoop) expand(dest string) []string {
	braced, bare := "${"+l.name+"}", "$"+l.name
	if !strings.Contains(dest, bare) && !strings.Contains(dest, braced) {
		return []string{dest}
	}
	out := make([]string, 0, len(l.words))
	for _, w := range l.words {
		out = append(out, strings.ReplaceAll(strings.ReplaceAll(dest, braced, w), bare, w))
	}
	return out
}

func discoverDockerfile(fsys fs.FS, add func(p, src string)) error {
	lines, err := dockerfileLines(fsys)
	if err != nil {
		return err
	}
	var loop *dockerLoop
	for i, raw := range lines {
		line := strings.TrimSpace(raw)
		src := fmt.Sprintf("%s:%d", Dockerfile, i+1)
		if dockerFor.MatchString(line) {
			loop = newDockerLoop(line)
		}
		if m := dockerDest.FindStringSubmatch(line); m != nil {
			dests := []string{m[1]}
			if loop != nil {
				dests = loop.expand(m[1])
			}
			for _, d := range dests {
				add(ImagePrefix+d, src)
			}
		}
		if m := dockerTarTo.FindStringSubmatch(line); m != nil {
			add(ImagePrefix+m[1]+"/"+m[2], src)
		}
		if dockerDone.MatchString(line) || !strings.HasSuffix(line, `\`) {
			loop = nil
		}
	}
	return nil
}

// dockerfileLines is the Dockerfile's lines; none when the tree has no Dockerfile.
func dockerfileLines(fsys fs.FS) ([]string, error) {
	body, err := fs.ReadFile(fsys, Dockerfile)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var lines []string
	sc := bufio.NewScanner(bytes.NewReader(body))
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		lines = append(lines, sc.Text())
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("%s: %w", Dockerfile, err)
	}
	return lines, nil
}

// NpmTablePath declares the commands each npm package the ccy image installs globally puts on
// PATH (package, command; tab-separated). npm takes them from the package's bin map at build
// time, which the gate cannot ask on CI, so they are declared; the plan's triage on the built
// image proves the declaration complete.
const NpmTablePath = "src-go/command-classes-npm.tsv"

// npmBinDir is where a global npm install links a package's commands in the node image.
const npmBinDir = "/usr/local/bin"

// NpmLine is one command a package puts on PATH.
type NpmLine struct {
	Package, Command string
	Line             int
}

var (
	npmPackageShape = regexp.MustCompile(`^(@[a-z0-9][a-z0-9._-]*/)?[a-z0-9][a-z0-9._-]*$`)
	npmCommandShape = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]*$`)
)

// ParseNpm reads the npm table strictly: every line not blank and not a # comment is a package
// and a command, tab-separated, and no command is listed twice.
func ParseNpm(text string) ([]NpmLine, error) {
	var out []NpmLine
	seen := map[string]int{}
	for i, line := range strings.Split(text, "\n") {
		n := i + 1
		if strings.TrimSpace(line) == "" || strings.HasPrefix(line, "#") {
			continue
		}
		cols := strings.Split(line, "\t")
		if len(cols) != 2 || !npmPackageShape.MatchString(cols[0]) || !npmCommandShape.MatchString(cols[1]) {
			return nil, fmt.Errorf("%s line %d: want a package and a command, tab-separated: %q", NpmTablePath, n, line)
		}
		if first, dup := seen[cols[1]]; dup {
			return nil, fmt.Errorf("%s line %d: the command %s is already listed on line %d", NpmTablePath, n, cols[1], first)
		}
		seen[cols[1]] = n
		out = append(out, NpmLine{Package: cols[0], Command: cols[1], Line: n})
	}
	return out, nil
}

// NpmInstall is one package a global npm install in the Dockerfile installs.
type NpmInstall struct {
	Package, Source string
}

// DiscoverNpm reads each global npm install (`install`, `i` or `add`, with `-g` or `--global`)
// in the Dockerfile, its backslash continuations joined, and takes every argument that is not a
// flag as a package, a trailing @version stripped and a leading @scope/ kept; a word it cannot
// read as a package or a valueless flag is an error naming the line (npmGlobalPackages). The
// packages are sorted, each once with its first source.
func DiscoverNpm(fsys fs.FS) ([]NpmInstall, error) {
	lines, err := dockerfileLines(fsys)
	if err != nil {
		return nil, err
	}
	found := map[string]string{}
	for i := 0; i < len(lines); i++ {
		src := fmt.Sprintf("%s:%d", Dockerfile, i+1)
		joined := strings.TrimSpace(lines[i])
		for strings.HasSuffix(joined, `\`) && i+1 < len(lines) {
			i++
			joined = strings.TrimSuffix(joined, `\`) + " " + strings.TrimSpace(lines[i])
		}
		pkgs, err := npmGlobalPackages(joined)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", src, err)
		}
		for _, pkg := range pkgs {
			if _, dup := found[pkg]; !dup {
				found[pkg] = src
			}
		}
	}
	out := make([]NpmInstall, 0, len(found))
	for p, src := range found {
		out = append(out, NpmInstall{Package: p, Source: src})
	}
	slices.SortFunc(out, func(a, b NpmInstall) int { return strings.Compare(a.Package, b.Package) })
	return out, nil
}

// npmValuelessFlags are the npm install flags known to take no value, so the word after one is
// read as a package. Any other flag is refused unless written --name=value in one word: it may
// take the next word as its value (--prefix /x), which would otherwise be counted as a package.
var npmValuelessFlags = []string{"-g", "--global", "--no-fund", "--no-audit", "--ignore-scripts", "--force"}

// npmGlobalPackages is the packages of each global npm install in one joined instruction. A
// flag the gate cannot tell takes no value, and a word holding a shell variable (whose packages
// are not in the text), are refused rather than read.
func npmGlobalPackages(instruction string) ([]string, error) {
	var out []string
	for _, cmd := range shellCommands(instruction) {
		if len(cmd) < 3 || cmd[0] != "npm" || !slices.Contains([]string{"install", "i", "add"}, cmd[1]) {
			continue
		}
		args := cmd[2:]
		if !slices.Contains(args, "-g") && !slices.Contains(args, "--global") {
			continue
		}
		for _, a := range args {
			switch {
			case strings.Contains(a, "$"):
				return nil, fmt.Errorf("a global npm install names %q, a shell variable whose packages the gate cannot read; list the packages literally", a)
			case slices.Contains(npmValuelessFlags, a), strings.HasPrefix(a, "--") && strings.Contains(a, "="):
			case strings.HasPrefix(a, "-"):
				return nil, fmt.Errorf("a global npm install passes %q, a flag the gate does not know takes no value; write its value as --name=value in one word", a)
			default:
				out = append(out, npmPackage(a))
			}
		}
	}
	return out, nil
}

// shellCommands splits one joined instruction at the shell's command separators into the
// words of each command, quotes stripped.
func shellCommands(instruction string) [][]string {
	var out [][]string
	var cur []string
	flush := func() {
		if len(cur) > 0 {
			out = append(out, cur)
		}
		cur = nil
	}
	for _, w := range strings.Fields(instruction) {
		ends := strings.HasSuffix(w, ";")
		w = strings.Trim(strings.TrimSuffix(w, ";"), `"'`)
		switch w {
		case "&&", "||", "|", "RUN", "":
			flush()
			continue
		}
		cur = append(cur, w)
		if ends {
			flush()
		}
	}
	flush()
	return out
}

// npmPackage is a package argument without its @version: name@1 is name, @scope/name@^2 is
// @scope/name.
func npmPackage(arg string) string {
	if at := strings.LastIndex(arg, "@"); at > 0 {
		return arg[:at]
	}
	return arg
}

// CheckNpm turns each declared command of a package the Dockerfile installs into an install on
// the image's PATH, and finds each package installed with no command declared and each line
// whose package no global npm install installs.
func CheckNpm(lines []NpmLine, pkgs []NpmInstall) ([]Install, []string) {
	installed := map[string]string{}
	for _, p := range pkgs {
		installed[p.Package] = p.Source
	}
	declared := map[string]bool{}
	var installs []Install
	var findings []string
	for _, l := range lines {
		declared[l.Package] = true
		src, ok := installed[l.Package]
		if !ok {
			findings = append(findings, fmt.Sprintf(
				"%s line %d: no global npm install in %s installs the package %s; remove the line",
				NpmTablePath, l.Line, Dockerfile, l.Package))
			continue
		}
		installs = append(installs, Install{
			Path:   ImagePrefix + path.Join(npmBinDir, l.Command),
			Source: fmt.Sprintf("%s (npm %s)", src, l.Package),
		})
	}
	for _, p := range pkgs {
		if !declared[p.Package] {
			findings = append(findings, fmt.Sprintf(
				"%s: npm installs the package %s globally and %s declares none of its commands; add a line per command its bin map puts on PATH",
				p.Source, p.Package, NpmTablePath))
		}
	}
	return installs, findings
}
