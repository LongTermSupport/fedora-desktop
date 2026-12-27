package ansible

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

// The deployed-command-verb-unchecked rule (CLAUDE/QA.md, "deployed-command-verb-unchecked";
// issue #709): any verb or flag of a command another run installed, with nothing checking the
// installed copy has it. A play runs a command this repository installs, with a verb or flag,
// while the copy on the host was installed by another run, maybe at an older commit, before
// the verb existed or after a release renamed it. The play cannot know which copy it meets, so
// every verb couples it to an installed copy of unknown age. Such a host fails with the
// command's own usage error (update-only: rc 64, "takes no arguments but ..."), which does not
// say which play to run first.
//
// A command is one some task of the scanned files installs: a build-go-command.yml or
// ccy-release-command.yml import (a vars key ending in command_dest), a copy, template,
// get_url or file link whose dest is under a bin or libexec directory, or a copy, template,
// synchronize or get_url of one file into one (a dest that is the directory itself, or ends in
// / inside one: the src's base name, or a get_url's url's; fileInstallKey), one per item of its
// loop when the dest or src names the item (loopList: loop, with_items or with_list over a
// literal list or a list variable, or with_fileglob or a fileglob lookup of one quoted pattern,
// over the repository's regular files it matches as Python's glob does (globPattern: no dotfile
// unless the part starts with a dot, [!...] the negation), its directory searched for as a
// relative src is; the item as {{ item }}, {{ item.key }} or {{ item | basename }}, or by its
// loop_control.loop_var), a file or symlink of a repository directory a copy or
// synchronize puts into one (src {{ root_dir }}/<dir>/, or a relative src searched for beside
// the file, its parent or a play that imports it, as Ansible searches; the src read through the
// variables each run sets, once per item of a loop when it names {{ item }}; one it cannot place
// or read is a finding of its own, and one still a template after that is not read), or a
// member an unarchive into one includes (by its base name). It is known by its file name, so a
// call through a variable is resolved to it. A file's variables (readVerbFiles) are those it
// sets (vars, set_fact), then those of the files its plays' vars_files load, then the lists and
// scalars the imports of each run that reaches it set for it, through every importer to the
// play (an import's own vars, or the importing file's; runVariables), then those of the
// repository's files of variables (vars/, group_vars); an install's dest, a directory copy's src
// and its remote_src are read through them, and so are a call's command, the list variables of
// its argv and the --help read and asserts that check it. A loop over a list, or a dest, only
// some runs set installs in those runs alone, so it pairs only with a call those same runs reach
// (install.via, everyRun). A call is judged once per run that reaches its file, through that
// run's variables, and reported when any run leaves it unchecked (uncheckedCall).
//
// The rule reports a command, shell or raw task that runs such a command (the first word,
// after a bare sudo, exec, env, VAR=value or an interpreter) with an argument other than --help,
// -h or --version, in a play's pre_tasks, tasks or post_tasks; a sudo or env with options, a
// wrapper command (timeout, nice), a shell keyword (if, !) and a play's handlers are not read,
// nor a backquoted command, a bash -c command line, a loop whose items are the command lines,
// args: cmd:, an expect task's command, a pipe lookup, or an install made by a command task
// (go build -o, install) (CLAUDE/QA.md's left-out list, referred to the owner in issue #716). An argv may be a YAML list or a template of Jinja list literals, joined with +
// or picked by a conditional (jinjaArgvs): each argv a conditional can pick is a call of its
// own, whose first element names the command (a concatenation with ~ by its last part, a quoted
// path: '/home/' ~ user_login ~ '/.local/bin/ccy-sessions'), each quoted string is a word, and
// any other element is a value; a name that is a whole term of the sum is a list variable read
// through the run's variables (listVariableWords: a YAML list, or a template opening with a
// list literal), each list it can be a call of its own with the list's flags as words. An
// argument naming the task's loop item is read once per item of its loop, the item put in as an
// install's is (callItems, callLoop): a literal list or a YAML list variable of the run's
// (listLoop), a Jinja list literal or a variable of the run's holding one (each list a
// conditional can pick; templateLoop), dict2items over a literal dict (dictItems), or a fileglob
// loop (globItems, as on the install side; a directory that could not be read is a finding);
// with no loop of its own, the loop of the nearest include_tasks of its run that loops
// (includeLoop). An item that is no string literal, and every item of any other loop (a
// variable no scanned file or importer sets, a registered fact, a filter), exists only when the
// play runs, so an argument naming it is a value. An argument that is a template is first read through
// the task's own vars, its blocks' and play's, and the run's (taskVars, resolvedArgs); one still
// a template after that and after the item is put in is a value (commandCallOf), its value known
// only when the play runs. It is reported unless the copy it
// meets is the one the same run installed (below), or unless the call is checked:
// the command's --help read earlier into a register (resolved through the run's variables as
// the call is), then asserts or fails that test that register and name the play to run
// (play-<name>.yml), together covering the call's first argument and every later flag (a word
// after them that is no flag is a value, and is not judged; an assert or fail over a loop the
// gate reads checks each item it tests, the item put in for its loop variable as a template or
// a bare name: loopItemTexts); or the call's own failure
// tolerated (failed_when) and a later assert or fail that tests its register and names the
// play, as play-nvidia's --boot-floor call does. An assert or fail tests a register through a
// variable its own vars, its blocks' or play's, or the run's define from it
// (checkTextResolved).
//
// What it leaves out, and why (CLAUDE/QA.md; the fixture tree keeps each miss as a record
// marked LEFT-OUT). A call after an install of the same command earlier in the same run: in the
// same file, in a task file it imports or includes before the call (directly or through that
// file's own imports, importedInstall), or, for a task file, before the import of it in the
// file that imports it, or before that file's own import, up the run's importer chain to the
// play, in each run that reaches the call (installedInRun); such an
// install counts only when it runs under every --tags selection that runs the call (tagsCover,
// on the tags each task carries and inherits from its blocks and play; applyImport for the
// gates each import or include on the chain adds). The copy the call meets is then
// the one the same run installed from the same commit, so it cannot predate the verb. The
// misses, where the hazard can arise: an install behind a when: counts as done, and so does one
// --skip-tags skips; a sub-verb (seats list) is a value, so only seats is judged; a flag an
// assert names anywhere counts as checked, though another verb's usage may print it (requiring
// the verb in the same string would report a command whose usage prints its flags on lines
// below the verb, so that is left to the owner); a loop over a
// variable no run's variables hold (a host_vars list, which the gate does not read), a
// directory copy whose src is still a template other than root_dir once the run's variables
// and its loop's items are read (a variable no scanned file or importer sets, a registered
// fact: its value exists only when the play runs), a copy whose remote_src is true once the run's
// variables are read (its src is on the managed host; one false, or still a template, is a
// repository copy), a get_url into a directory whose url is still a template once the run's
// variables are read (the file's name is the server's or the url's, known only when the play
// runs), a fileglob loop whose pattern is still a template other than root_dir after that, and
// an unarchive with no include install no command the rule knows; an argument naming an item
// that exists only when the play runs (above), or still a template once the task's variables
// are read, is a value; and an argv with no static command name (a template that
// is no list literals, or a first element that is no quoted path, name or concatenation ending
// in one) gives no call. A task file imported through a variable the rule cannot
// resolve errs the other way: its install is not paired, so a call after it is reported. The
// tags an import_playbook gives are not read either, nor those an importer gives an install and
// a call of one file; they reach both alike, so they cannot split a pair the rule pairs.

// ruleDeployedVerb is the rule ID, printed with every finding and the anchor of its section.
const ruleDeployedVerb = "deployed-command-verb-unchecked"

// probeArgs ask a command about itself; they are no verb a later commit could add.
var probeArgs = map[string]bool{"--help": true, "-h": true, "--version": true}

// interpreters run the script named by their first argument.
var interpreters = map[string]bool{"python3": true, "python": true, "bash": true, "sh": true}

// namesPlay is a message that names the play to run.
var namesPlay = regexp.MustCompile(`play-[A-Za-z0-9_-]+\.yml`)

// binDir is a dest under a directory of commands.
var binDir = regexp.MustCompile(`/(?:s?bin|libexec)/[^/]+$`)

// plainVar is a template of one variable name.
var plainVar = regexp.MustCompile(`\{\{([A-Za-z_][A-Za-z0-9_]*)\}\}`)

// verbFile is one scanned file's tasks in run order and the variables it sets.
type verbFile struct {
	rel   string
	tasks []uxTask
	vars  map[string]string
	// exprs are its scalar variables as written, so a template's spaces are kept.
	exprs map[string]string
	// lists are the list variables it sets, and those of the files its plays' vars_files load,
	// which a loop may name.
	lists map[string]*yaml.Node
	// repoLists are the list variables of the repository's files of variables (vars/,
	// group_vars), read after those a run's importers set (runVariables).
	repoLists map[string]*yaml.Node
	// ownVars are the scalars it sets and its plays' vars_files load, without the repository's,
	// which a run's importers come before (runVariables); repoVars are the repository's.
	ownVars  map[string]string
	repoVars map[string]string
	// ownExprs and repoExprs are the same scalars as written (exprs), for runVariables.
	ownExprs  map[string]string
	repoExprs map[string]string
	// varsFiles are the entries of its plays' vars_files, as written.
	varsFiles []string
}

// install is one task that installs a command: its file, its place in that file's tasks, its
// tags, its own and inherited, and the runs that make it (runKey), nil for every run that
// reaches its file: a loop over a list only some runs' importers set installs in those alone.
type install struct {
	rel   string
	index int
	tags  []string
	via   []string
}

// commandCall is one command a task runs: its file name, the keys it may be installed under,
// its first argument, and the words a --help check must name (the first argument and every
// later flag; a word after them that is no flag is a value), and those nothing checks.
type commandCall struct {
	name, verb string
	keys       []string
	verbs      []string
	// unchecked are the verbs and flags nothing before the call checks (uncheckedVerbs).
	unchecked []string
}

// deployedCommandVerbUnchecked returns the rule's findings over a set of files, "<rel>:<line>:
// <rule>: <why>", in file then task order, one per task. A file the YAML library cannot parse
// is left out: the per-file rules report it. fsys is the repository, whose directories a
// directory copy installs.
func deployedCommandVerbUnchecked(fsys fs.FS, sources []yamlSource) []string {
	files := readVerbFiles(sources)
	installed, unknown, runs := collectInstalls(fsys, files)
	var findings []string
	for _, f := range files {
		search := fileSearch{fsys: fsys, rel: f.rel, importers: importerDirs(files, f.rel)}
		scopes := make([]runScope, 0, len(runs[f.rel]))
		for _, run := range runs[f.rel] {
			scope := runVariables(files, f, run)
			scope.include = includeLoop(fsys, files, run)
			scopes = append(scopes, scope)
		}
		for i, t := range f.tasks {
			if err, ok := unknown[taskKey{f.rel, i}]; ok {
				findings = append(findings, f.rel+":"+t.line()+": "+ruleDeployedVerb+": the directory this task copies or globs "+
					"could not be read or found, so the commands it installs, or the items its loop runs, are not known: "+err.Error())
			}
			if c, ok := uncheckedCall(files, installed, runs[f.rel], scopes, f, i, search); ok {
				missing := strings.Join(c.unchecked, " and ")
				findings = append(findings, f.rel+":"+t.line()+": "+ruleDeployedVerb+": this task runs "+c.name+" "+c.verb+
					", and "+c.name+" is installed by "+installers(installsOf(installed, c))+
					", not earlier in this run (imports followed "+strconv.Itoa(maxImportDepth)+
					" deep; an install further away is not seen), with nothing before the call checking the installed copy has "+missing+": a host whose "+c.name+" predates "+missing+
					" fails with the command's usage error; read "+c.name+" --help first, assert "+missing+" is in it and fail "+
					"naming the play that installs it, as tasks/nvidia-boot-image.yml does")
			}
		}
	}
	return findings
}

// taskKey is one task: its file and its place in that file's tasks.
type taskKey struct {
	rel   string
	index int
}

// collectInstalls is every install of every command the files make, by the command's key; each
// install task whose copied directory could not be read or placed (unknown, reported with the
// calls so the findings stay in file then task order); and the runs that reach each file
// (importRuns), by its path.
func collectInstalls(fsys fs.FS, files []verbFile) (map[string][]install, map[taskKey]error, map[string][][]importStep) {
	installed := map[string][]install{}
	unknown := map[taskKey]error{}
	importers := importerIndex(files)
	memo := map[int][][]importStep{}
	runs := map[string][][]importStep{}
	for fi, f := range files {
		dirs := importerDirs(files, f.rel)
		fileRuns := importRuns(importers, fi, memo, 0)
		runs[f.rel] = fileRuns
		for i, t := range f.tasks {
			names, err := runInstalls(fsys, t, files, fi, dirs, fileRuns)
			if err == nil {
				err = loopGlobError(fsys, t, files, fi, dirs, fileRuns)
			}
			if err != nil {
				unknown[taskKey{f.rel, i}] = err
			}
			for _, n := range names {
				installed[n.name] = append(installed[n.name], install{rel: f.rel, index: i, tags: tagsOf(t), via: n.via})
			}
		}
	}
	return installed, unknown, runs
}

// loopReaders are the modules whose fileglob loop the call side reads (callLoop): a call, an
// include whose loop its tasks' calls take their item from, and a check.
var loopReaders = map[string]bool{
	modCommand: true, modShell: true, modRaw: true, modIncludeTasks: true, modAssert: true, modFail: true,
}

// loopGlobError is the error of a fileglob loop of a call, include or check of the file fi whose
// directory could not be read in some run that reaches it (runs, with their variables): its
// items, and so the verbs they give, are then not known.
func loopGlobError(fsys fs.FS, t uxTask, files []verbFile, fi int, dirs []string, runs [][]importStep) error {
	patterns, glob := loopGlob(t)
	if !glob || !loopReaders[t.module] {
		return nil
	}
	search := fileSearch{fsys: fsys, rel: files[fi].rel, importers: dirs}
	for _, run := range runs {
		if _, err := globItems(search, patterns, runVariables(files, files[fi], run).vars); err != nil {
			return err
		}
	}
	return nil
}

// readVerbFiles is each YAML file's tasks and variables: its own, then those of the files its
// plays' vars_files load, then those of the repository's files of variables (vars/,
// group_vars), each where no earlier source sets the name. The variables a run's importers set
// come between the last two, per run (runVariables).
func readVerbFiles(sources []yamlSource) []verbFile {
	files := make([]verbFile, 0, len(sources))
	varFiles := map[string]verbFile{}
	repository := newVerbFile("")
	for _, src := range sources {
		if f, ok := readVerbFile(src); ok {
			files = append(files, f)
		}
		if v, ok := readVarsFile(src); ok {
			varFiles[src.rel] = v
			if isRepositoryVarsFile(src.rel) {
				inherit(repository, v)
			}
		}
	}
	for _, f := range files {
		for _, entry := range f.varsFiles {
			if v, ok := varFiles[varsFileRel(f.rel, entry)]; ok {
				inherit(f, v)
			}
		}
	}
	for i := range files {
		files[i].ownVars = maps.Clone(files[i].vars)
		files[i].ownExprs = maps.Clone(files[i].exprs)
		inherit(files[i], verbFile{vars: repository.vars, exprs: repository.exprs})
		files[i].repoLists = repository.lists
		files[i].repoVars = repository.vars
		files[i].repoExprs = repository.exprs
	}
	return files
}

// importStep is one import or include task: the index of its file and its index there.
type importStep struct{ file, task int }

// maxImportDepth bounds how many imports a run is followed through, so a cycle ends.
const maxImportDepth = 8

// importerIndex is, for each file's index, every import or include task of the scanned files
// that brings it in.
func importerIndex(files []verbFile) map[int][]importStep {
	index := map[int][]importStep{}
	for gi, g := range files {
		for ti, t := range g.tasks {
			if t.module != modImportTasks && t.module != modIncludeTasks {
				continue
			}
			for fi, f := range files {
				if importsFile(t, g.vars, f.rel) {
					index[fi] = append(index[fi], importStep{gi, ti})
				}
			}
		}
	}
	return index
}

// importRuns is each way a run reaches the file fi: the import tasks from the file the run
// starts at (one nothing imports, or one maxImportDepth imports away) to fi, outermost first;
// one empty run for a file nothing imports. memo keeps each file's runs.
func importRuns(importers map[int][]importStep, fi int, memo map[int][][]importStep, depth int) [][]importStep {
	if runs, ok := memo[fi]; ok {
		return runs
	}
	var runs [][]importStep
	if depth < maxImportDepth {
		for _, step := range importers[fi] {
			for _, r := range importRuns(importers, step.file, memo, depth+1) {
				runs = append(runs, append(slices.Clone(r), step))
			}
		}
	}
	if len(runs) == 0 {
		runs = [][]importStep{nil}
	}
	if depth == 0 {
		memo[fi] = runs
	}
	return runs
}

// runScope is the variables a file reached by one run may name: its scalars, the same scalars
// as written (a template's spaces kept), and its lists.
type runScope struct {
	vars  map[string]string
	exprs map[string]string
	lists map[string]*yaml.Node
	// include is the loop of the nearest include_tasks of the run that loops (includeLoop),
	// whose item a task of the file with no loop of its own names; nil when none does.
	include *callItems
}

// runVariables is the variables a file reached by a run may name: its own (and its plays'
// vars_files'), then those each import of the run sets for it, the nearest first, as the
// import's own vars set them or else as its file does (vars, set_fact, vars_files), then the
// repository's.
func runVariables(files []verbFile, f verbFile, run []importStep) runScope {
	scope := runScope{vars: maps.Clone(f.ownVars), exprs: maps.Clone(f.ownExprs), lists: maps.Clone(f.lists)}
	add := func(from verbFile) {
		addMissing(scope.vars, from.ownVars)
		addMissing(scope.exprs, from.ownExprs)
		addMissing(scope.lists, from.lists)
	}
	for i := len(run) - 1; i >= 0; i-- {
		g := files[run[i].file]
		if v := mappingValue(g.tasks[run[i].task].node, keyVars); v != nil && v.Kind == yaml.MappingNode {
			own := newVerbFile("")
			setVars(v, &own)
			own.ownVars, own.ownExprs = own.vars, own.exprs
			add(own)
		}
		add(g)
	}
	add(verbFile{ownVars: f.repoVars, ownExprs: f.repoExprs, lists: f.repoLists})
	return scope
}

// addMissing gives to each entry of from whose name it does not hold.
func addMissing[V any](to, from map[string]V) {
	for name, value := range from {
		if _, ok := to[name]; !ok {
			to[name] = value
		}
	}
}

// runKey names a run by its import tasks, outermost first ("" for a file's own run).
func runKey(files []verbFile, run []importStep) string {
	key := ""
	for _, step := range run {
		key = stepKey(key, files[step.file].rel, step.task)
	}
	return key
}

// stepKey is the run key a run reaches a file by: the run key of the importing file, then its
// import task at index task.
func stepKey(key, rel string, task int) string {
	step := rel + ":" + strconv.Itoa(task)
	if key == "" {
		return step
	}
	return key + ">" + step
}

// everyRun is whether an install made in the runs via (nil for every run) is made in each of
// the runs keys.
func everyRun(via, keys []string) bool {
	return via == nil || !slices.ContainsFunc(keys, func(k string) bool { return !slices.Contains(via, k) })
}

// runInstall is the key of a command a task installs and the runs that install it (nil for
// every run that reaches the task's file).
type runInstall struct {
	name string
	via  []string
}

// runInstalls is the commands a task of the file fi installs in the runs that reach it
// (installedNames, with each run's lists), each once, in order.
func runInstalls(fsys fs.FS, t uxTask, files []verbFile, fi int, dirs []string, runs [][]importStep) ([]runInstall, error) {
	var names []runInstall
	for _, run := range runs {
		got, err := installedNames(fsys, t, files[fi], dirs, runVariables(files, files[fi], run))
		if err != nil {
			return nil, err
		}
		key := runKey(files, run)
		for _, name := range got {
			i := slices.IndexFunc(names, func(n runInstall) bool { return n.name == name })
			if i < 0 {
				names = append(names, runInstall{name: name})
				i = len(names) - 1
			}
			if !slices.Contains(names[i].via, key) {
				names[i].via = append(names[i].via, key)
			}
		}
	}
	for i := range names {
		if len(names[i].via) == len(runs) {
			names[i].via = nil
		}
	}
	return names, nil
}

// uncheckedCall is the first call of task i of f, in any run that reaches f (runs, each with its
// variables: scopes), that runs an installed command with a verb, meets a copy another run may
// have installed, and is not checked. Each run reads the command, its flags and the check
// through its own variables, so a call is judged once per run; search is where f's fileglob
// loops look (callLoop).
func uncheckedCall(files []verbFile, installed map[string][]install, runs [][]importStep, scopes []runScope, f verbFile, i int, search fileSearch) (commandCall, bool) {
	tags := tagsOf(f.tasks[i])
	for r, run := range runs {
		for _, c := range taskCalls(f.tasks[i], scopes[r], search) {
			ins := installsOf(installed, c)
			if len(ins) == 0 || c.verb == "" || probeArgs[c.verb] {
				continue
			}
			if installedInRun(files, ins, run, f, i, [][]string{tags}) {
				continue
			}
			if c.unchecked = uncheckedVerbs(f, i, c, scopes[r], search); len(c.unchecked) > 0 {
				return c, true
			}
		}
	}
	return commandCall{}, false
}

// installedInRun is whether the command is installed before task index of f in the run that
// reaches f by run (its import tasks, outermost first), by an install that runs whenever the
// call does: earlier in f or a task file f imports before the task (installedEarlierIn), or
// before the run's import of f in the importing file, and so on up the run to the play (each
// import adding its own tag gates: applyImport).
func installedInRun(files []verbFile, ins []install, run []importStep, f verbFile, index int, gates [][]string) bool {
	if installedEarlierIn(files, ins, []string{runKey(files, run)}, f, index, gates) {
		return true
	}
	if len(run) == 0 {
		return false
	}
	step := run[len(run)-1]
	g := files[step.file]
	return installedInRun(files, ins, run[:len(run)-1], g, step.task, applyImport(g.tasks[step.task], gates))
}

// newVerbFile is a file with no tasks or variables yet.
func newVerbFile(rel string) verbFile {
	return verbFile{rel: rel, vars: map[string]string{}, exprs: map[string]string{}, lists: map[string]*yaml.Node{}}
}

// readVerbFile is one file's tasks and variables, or false when it is not YAML.
func readVerbFile(src yamlSource) (verbFile, bool) {
	f := newVerbFile(src.rel)
	dec := yaml.NewDecoder(bytes.NewReader(src.data))
	for {
		var doc yaml.Node
		err := dec.Decode(&doc)
		if errors.Is(err, io.EOF) {
			return f, true
		}
		if err != nil {
			return verbFile{}, false
		}
		for _, top := range doc.Content {
			f.tasks = append(f.tasks, runTasks(top)...)
			collectVars(top, &f)
		}
	}
}

// readVarsFile is the variables a file of variables sets (one document, a mapping at its top),
// or false for any other file.
func readVarsFile(src yamlSource) (verbFile, bool) {
	var doc yaml.Node
	if yaml.Unmarshal(src.data, &doc) != nil || len(doc.Content) != 1 || doc.Content[0].Kind != yaml.MappingNode {
		return verbFile{}, false
	}
	f := newVerbFile(src.rel)
	setVars(doc.Content[0], &f)
	return f, true
}

// isRepositoryVarsFile is whether a file is one of the repository's files of variables: under
// vars/, or a group_vars file.
func isRepositoryVarsFile(rel string) bool {
	return strings.HasPrefix(rel, keyVars+"/") || strings.Contains(rel, "/group_vars/")
}

// varsFileRel is the scanned path a vars_files entry of the file rel names: under
// {{ root_dir }} (or the config file's directory it stands for), or relative to the playbook;
// "" for any other.
func varsFileRel(rel, entry string) string {
	e := squeezeTemplates(entry)
	if i := strings.Index(e, "}}/"); i >= 0 && strings.HasPrefix(e, "{{") {
		if head := e[:i+2]; head == "{{root_dir}}" || strings.Contains(head, "CONFIG_FILE") {
			return e[i+3:]
		}
		return ""
	}
	if strings.HasPrefix(e, "/") || strings.Contains(e, "{{") {
		return ""
	}
	return path.Join(path.Dir(rel), e)
}

// inherit gives f each variable from that f does not set itself.
func inherit(f, from verbFile) {
	for name, value := range from.vars {
		if _, ok := f.vars[name]; !ok {
			f.vars[name] = value
		}
	}
	for name, value := range from.exprs {
		if _, ok := f.exprs[name]; !ok {
			f.exprs[name] = value
		}
	}
	for name, list := range from.lists {
		if _, ok := f.lists[name]; !ok {
			f.lists[name] = list
		}
	}
}

// scalarItems is the text of each scalar item of a list, or of a lone scalar.
func scalarItems(n *yaml.Node) []string {
	var out []string
	for _, item := range itemsOf(n) {
		if item.Kind == yaml.ScalarNode {
			out = append(out, item.Value)
		}
	}
	return out
}

// setVars adds each scalar and list a mapping of variables sets.
func setVars(m *yaml.Node, f *verbFile) {
	for j := 0; j+1 < len(m.Content); j += 2 {
		switch v := m.Content[j+1]; v.Kind {
		case yaml.ScalarNode:
			f.vars[m.Content[j].Value] = squeezeTemplates(v.Value)
			f.exprs[m.Content[j].Value] = strings.TrimSpace(v.Value)
		case yaml.SequenceNode:
			f.lists[m.Content[j].Value] = v
		case yaml.DocumentNode, yaml.MappingNode, yaml.AliasNode:
		}
	}
}

// collectVars adds every scalar and list a vars mapping or a set_fact sets, and every
// vars_files entry, anywhere under n.
func collectVars(n *yaml.Node, f *verbFile) {
	if n.Kind == yaml.MappingNode {
		for i := 0; i+1 < len(n.Content); i += 2 {
			key, value := n.Content[i].Value, n.Content[i+1]
			if (key == keyVars || shortName(key) == modSetFact) && value.Kind == yaml.MappingNode {
				setVars(value, f)
			}
			if key == "vars_files" {
				f.varsFiles = append(f.varsFiles, scalarItems(value)...)
			}
		}
	}
	for _, child := range n.Content {
		collectVars(child, f)
	}
}

// squeezeTemplates takes the spaces out of each {{ }}, so a template is one word.
func squeezeTemplates(s string) string {
	return templateBraces.ReplaceAllStringFunc(strings.TrimSpace(s), func(m string) string {
		return strings.Join(strings.Fields(m), "")
	})
}

// resolve replaces each {{name}} of the file's variables with its value, a few levels deep.
func resolve(word string, vars map[string]string) string {
	for range 4 {
		next := plainVar.ReplaceAllStringFunc(word, func(m string) string {
			if v, ok := vars[plainVar.FindStringSubmatch(m)[1]]; ok {
				return v
			}
			return m
		})
		if next == word {
			break
		}
		word = next
	}
	return word
}

// commandKeys are the keys a command word may be installed under, its variables resolved: the
// directory's own name and the file name ("bin/update-only"), so /usr/bin/git is not the git
// installed into /usr/local/libexec/git-prompt. A bare word is found on PATH: bin or sbin.
func commandKeys(word string, vars map[string]string) []string {
	p := strings.Trim(resolve(squeezeTemplates(word), vars), `"'`)
	if !strings.Contains(p, "/") {
		return []string{"bin/" + p, "sbin/" + p}
	}
	return []string{installKey(p)}
}

// installKey is a path's directory name and file name, "bin/update-only".
func installKey(p string) string {
	return path.Base(path.Dir(p)) + "/" + path.Base(p)
}

// installsOf is every install of a call's command, under any of its keys.
func installsOf(installed map[string][]install, c commandCall) []install {
	var ins []install
	for _, k := range c.keys {
		ins = append(ins, installed[k]...)
	}
	return ins
}

// installedNames is the keys of the commands a task of f installs: one command, one per item
// of a loop its dest or src names the item in, every file of a repository directory it copies
// into a directory of commands, or each member an unarchive into one includes; scope is the
// variables the run reaching f sets (runVariables): the lists a loop may name, and the scalars
// its dest, src, url, a directory copy's remote_src, and an import's command_dest may. The
// error is a directory that could not be read.
func installedNames(fsys fs.FS, t uxTask, f verbFile, importers []string, scope runScope) ([]string, error) {
	vars := scope.vars
	switch t.module {
	case modImportTasks, modIncludeTasks:
		return commandDestKeys(t, vars), nil
	case modUnarchive:
		return unarchivedNames(t, resolve(squeezeTemplates(argText(t, "dest")), vars)), nil
	case modCopy, modTemplate, "get_url", modFile, modSynchronize:
		dest := argText(t, "dest")
		if t.module == modFile {
			if argText(t, "state") != "link" {
				return nil, nil
			}
			if dest == "" {
				dest = argText(t, "path")
			}
		}
		dest = asItem(squeezeTemplates(dest), t)
		search := fileSearch{fsys: fsys, rel: f.rel, importers: importers}
		names, err := directoryCopyNames(t, resolve(dest, vars), search, scope)
		if err != nil || names != nil {
			return names, err
		}
		loop, err := loopList(t, scope, search)
		if err != nil {
			return nil, err
		}
		for _, in := range loopInstalls(dest, asItem(squeezeTemplates(argText(t, "src")), t), loop) {
			if key := fileInstallKey(t, resolve(in.dest, vars), resolve(in.src, vars), vars); key != "" {
				names = append(names, key)
			}
		}
		return names, nil
	}
	return nil, nil
}

// fileSearch is where a relative path of the file rel is looked for in the repository fsys, as
// Ansible looks: beside the file, its parent or a play that imports it (importers, their
// directories), directly or under files/ (sourceDir).
type fileSearch struct {
	fsys      fs.FS
	rel       string
	importers []string
}

// fileInstall is one file a task installs: its dest and its src, a loop's item in place.
type fileInstall struct{ dest, src string }

// loopInstalls is a dest and src for each item of a task's loop (loopList) when the dest or the
// src names the item ({{item}}, {{item.key}} of a mapping item, {{item|basename}}); an item that
// leaves the dest naming it is no install. Any other dest and src are themselves.
func loopInstalls(dest, src string, loop taskLoop) []fileInstall {
	if !loop.read || !strings.Contains(dest, "{{item") && !strings.Contains(src, "{{item") {
		return []fileInstall{{dest, src}}
	}
	var ins []fileInstall
	for _, item := range loop.items {
		if d := itemSubstituted(dest, item); !strings.Contains(d, "{{item") {
			ins = append(ins, fileInstall{d, itemSubstituted(src, item)})
		}
	}
	return ins
}

// commandDirOnly is a dest that is a directory of commands itself, its last part bin, sbin or
// libexec, with or without a closing /.
var commandDirOnly = regexp.MustCompile(`/(?:s?bin|libexec)/?$`)

// fileInstallKey is the key of the command a copy, template, get_url, synchronize or file link
// installs at dest (resolved), or "": a dest under a directory of commands is the command; a
// dest that is a directory of commands itself, or a dest ending in / inside one, takes the file
// name of its src (copy, template, synchronize) or of its url's path (get_url), when that has a
// static value (installedFileName).
func fileInstallKey(t uxTask, dest, src string, vars map[string]string) string {
	if commandDirOnly.MatchString(dest) || strings.HasSuffix(dest, "/") && commandDir.MatchString(dest) {
		name := installedFileName(t, src, vars)
		if name == "" {
			return ""
		}
		return installKey(strings.TrimSuffix(dest, "/") + "/" + name)
	}
	if binDir.MatchString(dest) {
		return installKey(dest)
	}
	return ""
}

// installedFileName is the name a file installed into a directory takes: its src's base name
// for a copy, template or synchronize (a src ending in / is a directory: directoryCopyNames),
// the base name of its url's path for a get_url; "" when that is still a template once the
// run's variables are read, or there is none. A get_url's server may name the file instead
// (Content-Disposition); the url's name is the one known before the play runs.
func installedFileName(t uxTask, src string, vars map[string]string) string {
	switch t.module {
	case "get_url":
		u, err := url.Parse(resolve(squeezeTemplates(argText(t, "url")), vars))
		if err != nil || strings.Contains(u.String(), "{{") {
			return ""
		}
		if name := path.Base(u.Path); name != "/" && name != "." {
			return name
		}
	case modCopy, modTemplate, modSynchronize:
		if src != "" && !strings.HasSuffix(src, "/") && !strings.Contains(src, "{{") {
			return path.Base(src)
		}
	}
	return ""
}

// loopVar is the name a task's loop gives each item: loop_control.loop_var, or item.
func loopVar(t uxTask) string {
	if lc := mappingValue(t.node, "loop_control"); lc != nil && lc.Kind == yaml.MappingNode {
		if v := mappingValue(lc, "loop_var"); v != nil && v.Kind == yaml.ScalarNode && v.Value != "" {
			return v.Value
		}
	}
	return "item"
}

// asItem is s (its templates squeezed) with the task's loop_var written as item, so a loop with
// its own loop_var is read as any other.
func asItem(s string, t uxTask) string {
	v := loopVar(t)
	if v == "item" {
		return s
	}
	return strings.NewReplacer("{{"+v+"}}", "{{item}}", "{{"+v+".", "{{item.", "{{"+v+"|", "{{item|").Replace(s)
}

// commandDestKeys is the key of the command a build-go-command.yml or ccy-release-command.yml
// import installs, by its vars key ending in command_dest, or nothing.
func commandDestKeys(t uxTask, vars map[string]string) []string {
	v := mappingValue(t.node, keyVars)
	if v == nil || v.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(v.Content); i += 2 {
		if strings.HasSuffix(v.Content[i].Value, "command_dest") && v.Content[i+1].Kind == yaml.ScalarNode {
			return []string{installKey(strings.Trim(resolve(squeezeTemplates(v.Content[i+1].Value), vars), `"'`))}
		}
	}
	return nil
}

// modSynchronize is ansible.posix.synchronize, which copies a directory as copy does.
const modSynchronize = "synchronize"

// commandDir is a directory of commands, or a path inside one.
var commandDir = regexp.MustCompile(`/(?:s?bin|libexec)(?:/|$)`)

// unarchivedNames is the key of each member an unarchive into a directory of commands
// includes, by its base name (the play's extra_opts may strip the leading directories). With
// no include the members are not known, so nothing.
func unarchivedNames(t uxTask, dest string) []string {
	args := t.moduleValue()
	if args == nil || args.Kind != yaml.MappingNode || !commandDir.MatchString(dest) {
		return nil
	}
	var names []string
	for _, item := range itemsOf(mappingValue(args, "include")) {
		if item.Kind == yaml.ScalarNode {
			names = append(names, installKey(strings.TrimSuffix(dest, "/")+"/"+path.Base(item.Value)))
		}
	}
	return names
}

// listLoopKeys are the keys a task's loop over a list's items may be under.
var listLoopKeys = []string{"loop", "with_items", "with_list"}

// fileglobLookup is a loop over a fileglob lookup of one quoted pattern, its templates squeezed:
// {{ lookup('fileglob', 'p', wantlist=True) }}, {{ query('fileglob', 'p') }} or q(...).
var fileglobLookup = regexp.MustCompile(`^\{\{(?:lookup|query|q)\(['"]fileglob['"],['"]([^'"]*)['"](?:,wantlist=True)?\)(?:\|list)?\}\}$`)

// taskLoop is the items a task loops over, and whether its loop is one the gate reads.
type taskLoop struct {
	items []*yaml.Node
	read  bool
}

// itemsOfList is the items of a list node, read when there is one.
func itemsOfList(list *yaml.Node) taskLoop {
	if list == nil {
		return taskLoop{}
	}
	return taskLoop{items: list.Content, read: true}
}

// loopList is the items an install loops over: a literal list under loop, with_items or
// with_list, a YAML list variable of the run's (scope), named by the loop's template, or the repository's files
// a with_fileglob or a fileglob lookup loop finds (globItems); not read for any other. The
// error is a directory a fileglob could not read.
func loopList(t uxTask, scope runScope, search fileSearch) (taskLoop, error) {
	if patterns, glob := loopGlob(t); glob {
		return globItems(search, patterns, scope.vars)
	}
	return listLoop(t, scope), nil
}

// loopGlob is the patterns of a task's with_fileglob or fileglob lookup loop, and whether its
// loop is one.
func loopGlob(t uxTask) ([]string, bool) {
	if patterns := mappingValue(t.node, "with_fileglob"); patterns != nil {
		return scalarItems(patterns), true
	}
	for _, key := range listLoopKeys {
		if items := mappingValue(t.node, key); items != nil {
			if m := fileglobLookup.FindStringSubmatch(squeezeTemplates(items.Value)); items.Kind == yaml.ScalarNode && m != nil {
				return []string{m[1]}, true
			}
			return nil, false
		}
	}
	return nil, false
}

// listLoop is the items of a task's loop over a literal list under loop, with_items or
// with_list, or over a YAML list variable of the run's (scope) its template names (a variable
// holding a template is templateLoop's, on the call side); not read for any
// other.
func listLoop(t uxTask, scope runScope) taskLoop {
	for _, key := range listLoopKeys {
		items := mappingValue(t.node, key)
		if items == nil {
			continue
		}
		if items.Kind == yaml.ScalarNode {
			s := squeezeTemplates(items.Value)
			if m := plainVar.FindStringSubmatch(s); m != nil && m[0] == s {
				return itemsOfList(scope.lists[m[1]])
			}
		}
		if items.Kind == yaml.SequenceNode {
			return itemsOfList(items)
		}
		return taskLoop{}
	}
	return taskLoop{}
}

// globItems is the repository's regular files each fileglob pattern finds: its directory looked
// for as Ansible looks for a relative one (under {{ root_dir }}, or beside the file, its parent
// or a play that imports it, directly or under files/: sourceDir), its last part matched
// against that directory's entries (globDir). A pattern still a template other than root_dir
// once the run's variables (vars) are read has no static value and finds nothing, as does one
// whose directory is in no such place (Ansible finds nothing there either); the error is a
// directory that could not be read.
func globItems(search fileSearch, patterns []string, vars map[string]string) (taskLoop, error) {
	found := taskLoop{read: true}
	for _, pattern := range patterns {
		p := resolve(squeezeTemplates(pattern), vars)
		if strings.Contains(strings.TrimPrefix(p, "{{root_dir}}/"), "{{") {
			continue
		}
		dir, err := sourceDir(search.fsys, search.rel, path.Dir(p), search.importers)
		if err != nil {
			return taskLoop{}, err
		}
		if dir == "" {
			continue
		}
		files, err := globDir(search.fsys, dir, path.Base(p))
		if err != nil {
			return taskLoop{}, err
		}
		found.items = append(found.items, files...)
	}
	return found, nil
}

// globDir is a scalar node of the path of each regular file of the directory dir whose name
// matches the pattern as Python's glob matches it (globPattern; a symlink by what it names, as
// Ansible's fileglob reads it).
func globDir(fsys fs.FS, dir, pattern string) ([]*yaml.Node, error) {
	entries, err := fs.ReadDir(fsys, dir)
	if err != nil {
		return nil, err
	}
	re, err := regexp.Compile(globPattern(pattern))
	if err != nil {
		return nil, fmt.Errorf("the fileglob pattern %q cannot be read: %w", pattern, err)
	}
	var files []*yaml.Node
	for _, e := range entries {
		hidden := strings.HasPrefix(e.Name(), ".") && !strings.HasPrefix(pattern, ".")
		if hidden || !re.MatchString(e.Name()) {
			continue
		}
		p := path.Join(dir, e.Name())
		info, err := fs.Stat(fsys, p)
		if err != nil {
			return nil, err
		}
		if info.Mode().IsRegular() {
			files = append(files, &yaml.Node{Kind: yaml.ScalarNode, Value: p})
		}
	}
	return files, nil
}

// globPattern is the regular expression of one part of a fileglob pattern, as Python's fnmatch
// reads it (glob's own rule, that a name starting with a dot matches only a part starting with
// one, is globDir's): * any run of characters, ? one, [...] a class whose leading ! is its
// negation and whose ] right after the [ or ! is a member, and a [ no ] closes itself; every
// other character, \ included, itself.
func globPattern(pattern string) string {
	var b strings.Builder
	b.WriteString(`^(?s:`)
	for i := 0; i < len(pattern); i++ {
		switch pattern[i] {
		case '*':
			b.WriteString(".*")
		case '?':
			b.WriteString(".")
		case '[':
			j := i + 1
			if j < len(pattern) && pattern[j] == '!' {
				j++
			}
			if j < len(pattern) && pattern[j] == ']' {
				j++
			}
			for j < len(pattern) && pattern[j] != ']' {
				j++
			}
			if j >= len(pattern) {
				b.WriteString(`\[`)
				continue
			}
			b.WriteString(globClass(pattern[i+1 : j]))
			i = j
		default:
			b.WriteString(regexp.QuoteMeta(pattern[i : i+1]))
		}
	}
	b.WriteString(`)$`)
	return b.String()
}

// globClass is the regular expression of a fileglob class's members (between its brackets): a
// leading ! negates it, and a \, [, ] or leading ^ is a member, escaped.
func globClass(members string) string {
	var b strings.Builder
	b.WriteByte('[')
	if rest, negated := strings.CutPrefix(members, "!"); negated {
		b.WriteByte('^')
		members = rest
	}
	for k := 0; k < len(members); k++ {
		if ch := members[k]; ch == '\\' || ch == '[' || ch == ']' || ch == '^' && k == 0 {
			b.WriteByte('\\')
		}
		b.WriteByte(members[k])
	}
	b.WriteByte(']')
	return b.String()
}

// itemSubstituted is s with a loop item in place of {{item}} (and its base name in place of
// {{item|basename}}), or of {{item.key}} for each scalar key of a mapping item; any other
// mention of the item is left as it is.
func itemSubstituted(s string, item *yaml.Node) string {
	switch item.Kind {
	case yaml.ScalarNode:
		s = strings.ReplaceAll(s, "{{item|basename}}", path.Base(item.Value))
		s = strings.ReplaceAll(s, "{{item}}", item.Value)
	case yaml.MappingNode:
		for i := 0; i+1 < len(item.Content); i += 2 {
			if item.Content[i+1].Kind == yaml.ScalarNode {
				s = strings.ReplaceAll(s, "{{item."+item.Content[i].Value+"}}", item.Content[i+1].Value)
			}
		}
	case yaml.DocumentNode, yaml.SequenceNode, yaml.AliasNode:
	}
	return s
}

// directoryCopyNames is the keys of the commands a copy or synchronize of a repository
// directory (its contents: a src ending in /) into a directory of commands installs: each file
// or symlink under it (copy installs a symlink as a command too), at its place under dest. Its
// src is resolved through the variables the run sets (scope: f's, its importers', the
// repository's), and one naming {{item}} once per item of a loop over a literal list or a list
// variable the run sets (loopList), dest as well. Nil for any other task, and for a src still a
// template other than root_dir (a variable no scanned file or importer sets, a registered fact,
// a loop the gate cannot read), whose value exists only when the play runs, and for a copy
// from the managed host (fromManagedHost: remote_src true once the run's variables are read);
// an error for a
// directory that could not be read or placed in the repository (search: the file and the
// directories of the plays that import it), since the commands it installs are then not known.
func directoryCopyNames(t uxTask, dest string, search fileSearch, scope runScope) ([]string, error) {
	if t.module != modCopy && t.module != modSynchronize || fromManagedHost(t, scope.vars) {
		return nil, nil
	}
	fsys, rel, importers := search.fsys, search.rel, search.importers
	src := resolve(asItem(squeezeTemplates(argText(t, "src")), t), scope.vars)
	if !strings.Contains(src, "{{item") {
		return copiedDirNames(fsys, src, dest, rel, importers)
	}
	loop, err := loopList(t, scope, search)
	if err != nil || !loop.read {
		return nil, err
	}
	var names []string
	for _, item := range loop.items {
		got, err := copiedDirNames(fsys, itemSubstituted(src, item), itemSubstituted(dest, item), rel, importers)
		if err != nil {
			return nil, err
		}
		names = append(names, got...)
	}
	return names, nil
}

// fromManagedHost is whether a copy takes its src from the managed host: its remote_src is true
// once the variables the run sets are read (vars). No file of the repository holds that src, so
// the commands it installs are not known, as for a run-time template. A remote_src that is false,
// or still not a boolean after that, is a repository copy: its src is looked for, never left
// out on doubt.
func fromManagedHost(t uxTask, vars map[string]string) bool {
	node := argNode(managedArgs(t), "remote_src")
	if t.module != modCopy || node == nil || node.Kind != yaml.ScalarNode {
		return false
	}
	resolved := &yaml.Node{Kind: yaml.ScalarNode, Value: resolve(squeezeTemplates(node.Value), vars)}
	remote, plain := boolOf(resolved)
	return remote && plain
}

// copiedDirNames is the keys of the commands a copy of the repository directory src (ending in
// /) into the directory of commands dest installs, as directoryCopyNames says; nil for a src
// still a template other than root_dir, or any other src or dest.
func copiedDirNames(fsys fs.FS, src, dest, rel string, importers []string) ([]string, error) {
	if !strings.HasSuffix(src, "/") || !commandDir.MatchString(dest) ||
		strings.Contains(strings.TrimPrefix(src, "{{root_dir}}/"), "{{") {
		return nil, nil
	}
	dir, err := sourceDir(fsys, rel, strings.TrimSuffix(src, "/"), importers)
	if err != nil {
		return nil, err
	}
	if dir == "" {
		return nil, fmt.Errorf("its src %q could not be found in the repository (under root_dir, or beside this "+
			"file, its parent or a play that imports it, directly or under files/)", src)
	}
	dest = strings.TrimSuffix(dest, "/")
	var names []string
	err = fs.WalkDir(fsys, dir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && (d.Type().IsRegular() || d.Type()&fs.ModeSymlink != 0) {
			names = append(names, installKey(dest+strings.TrimPrefix(p, dir)))
		}
		return err
	})
	return names, err
}

// sourceDir is the repository directory a copy's src names from the file rel: under
// {{ root_dir }}, or a relative src found as Ansible finds one, beside the file, its parent or
// a play that imports it (importers, their directories), directly or under files/ (a play's
// files/, or a role's for a role's tasks); "" when none is a directory, and an error for a path
// that could not be looked at.
func sourceDir(fsys fs.FS, rel, src string, importers []string) (string, error) {
	var candidates []string
	if dir, ok := strings.CutPrefix(src, "{{root_dir}}/"); ok {
		candidates = []string{dir}
	} else if !strings.HasPrefix(src, "/") && !strings.Contains(src, "{{") {
		base := path.Dir(rel)
		for _, dir := range append([]string{base, path.Dir(base)}, importers...) {
			candidates = append(candidates, path.Join(dir, "files", src), path.Join(dir, src))
		}
	}
	for _, candidate := range candidates {
		info, err := fs.Stat(fsys, candidate)
		switch {
		case errors.Is(err, fs.ErrNotExist):
		case err != nil:
			return "", err
		case info.IsDir():
			return candidate, nil
		}
	}
	return "", nil
}

// taskCalls is every command a command, shell or raw task runs, with its first argument, read
// through the variables of the run that reaches its file (scope, runVariables), once per item
// of its loop when an argument names the item (callItems: its own loop, callLoop, its fileglob
// looked for from search; with none, the loop of the run's nearest include that loops).
func taskCalls(t uxTask, scope runScope, search fileSearch) []commandCall {
	vars := taskVars(t, scope.vars)
	if t.module != modCommand && t.module != modShell && t.module != modRaw {
		return nil
	}
	items := taskItems(t, scope, search)
	v := t.moduleValue()
	if v != nil && v.Kind == yaml.MappingNode {
		if argv := mappingValue(v, "argv"); argv != nil {
			return argvCalls(argv, scope, vars, items)
		}
		v = mappingValue(v, "cmd")
	}
	items.split = true
	var calls []commandCall
	for _, line := range strings.Split(nodeText(v), "\n") {
		if i := strings.Index(line, " #"); i >= 0 {
			line = line[:i]
		}
		for _, command := range commandSeparators.Split(squeezeTemplates(line), -1) {
			calls = append(calls, callOf(strings.Fields(strings.NewReplacer(`"`, "", "'", "").Replace(command)), vars, items)...)
		}
	}
	return calls
}

// argvCalls is the commands an argv runs: a YAML list's, or one per argv of a template
// (jinjaArgvs, a list variable read through the run's variables, scope), its words read
// through the task's variables (vars, taskVars), each argument naming the loop item read once
// per item (callItems).
func argvCalls(argv *yaml.Node, scope runScope, vars map[string]string, items callItems) []commandCall {
	switch argv.Kind {
	case yaml.ScalarNode:
		var calls []commandCall
		for _, words := range jinjaArgvs(argv.Value, func(name string) [][]string { return listVariableWords(scope, name) }) {
			calls = append(calls, callOf(words, vars, items)...)
		}
		return calls
	case yaml.SequenceNode:
		words := make([]string, 0, len(argv.Content))
		for _, item := range argv.Content {
			words = append(words, squeezeTemplates(nodeText(item)))
		}
		return callOf(words, vars, items)
	case yaml.DocumentNode, yaml.MappingNode, yaml.AliasNode:
	}
	return nil
}

// taskItems is the loop a task's mentions of the item are read by: its own (callLoop), or, for a
// task with no loop of its own, the loop of the nearest include of its run that loops
// (runScope.include), or none.
func taskItems(t uxTask, scope runScope, search fileSearch) callItems {
	if !hasLoop(t) && scope.include != nil {
		return *scope.include
	}
	return callItems{t: t, loop: callLoop(t, scope, search)}
}

// hasLoop is whether a task has a loop: loop, or any with_ keyword.
func hasLoop(t uxTask) bool {
	for i := 0; i+1 < len(t.node.Content); i += 2 {
		if key := t.node.Content[i].Value; key == "loop" || strings.HasPrefix(key, "with_") {
			return true
		}
	}
	return false
}

// includeLoop is the loop of the nearest include_tasks of a run (its import tasks, outermost
// first) that loops: the include task, for its loop_var, and its items, read as a call's loop is
// (callLoop) through the variables of the run that reaches the including file; nil when no
// include of the run loops.
func includeLoop(fsys fs.FS, files []verbFile, run []importStep) *callItems {
	for i := len(run) - 1; i >= 0; i-- {
		g := files[run[i].file]
		t := g.tasks[run[i].task]
		if t.module != modIncludeTasks || !hasLoop(t) {
			continue
		}
		search := fileSearch{fsys: fsys, rel: g.rel, importers: importerDirs(files, g.rel)}
		return &callItems{t: t, loop: callLoop(t, runVariables(files, g, run[:i]), search)}
	}
	return nil
}

// callLoop is the items a call's or check's loop gives, as the call side reads them: those of a
// fileglob loop (globItems; a directory that could not be read is a finding of its own,
// loopGlobError, and gives no items here), of a literal list or a YAML list variable of the
// run's (listLoop), or of a template (templateLoop). Not read for any other loop, whose items
// exist only when the play runs.
func callLoop(t uxTask, scope runScope, search fileSearch) taskLoop {
	if patterns, glob := loopGlob(t); glob {
		loop, err := globItems(search, patterns, scope.vars)
		if err != nil {
			return taskLoop{}
		}
		return loop
	}
	if loop := listLoop(t, scope); loop.read {
		return loop
	}
	for _, key := range listLoopKeys {
		if items := mappingValue(t.node, key); items != nil && items.Kind == yaml.ScalarNode {
			return templateLoop(strings.TrimSpace(items.Value), scope, 0)
		}
	}
	return taskLoop{}
}

// templateLoop is the items of a loop written as a template: a Jinja list literal (each list a
// conditional can pick: templateListElements), dict2items over a literal dict (dictItems), or a
// variable of the run's (scope) holding either, a few levels deep. An element that is no string
// literal is an item known only when the play runs (runTimeItem). Not read for any other
// template: a variable no scanned file or importer sets, a registered fact, a filter.
func templateLoop(expr string, scope runScope, depth int) taskLoop {
	if m := plainVar.FindStringSubmatch(squeezeTemplates(expr)); m != nil && m[0] == squeezeTemplates(expr) {
		if list := scope.lists[m[1]]; list != nil {
			return itemsOfList(list)
		}
		if next, ok := scope.exprs[m[1]]; ok && depth < 4 {
			return templateLoop(next, scope, depth+1)
		}
		return taskLoop{}
	}
	if items, ok := dictItems(expr); ok {
		return taskLoop{items: items, read: true}
	}
	alternatives := templateListElements(expr)
	if alternatives == nil {
		return taskLoop{}
	}
	loop := taskLoop{read: true}
	for _, elements := range alternatives {
		for _, e := range elements {
			if e.name || e.path || e.spread || e.word == jinjaValue {
				loop.items = append(loop.items, runTimeItem())
			} else {
				loop.items = append(loop.items, &yaml.Node{Kind: yaml.ScalarNode, Value: e.word})
			}
		}
	}
	return loop
}

// runTimeItem is a loop item known only when the play runs: an empty mapping, so no mention of
// the item is replaced (itemSubstituted) and an argument naming it stays a value.
func runTimeItem() *yaml.Node {
	return &yaml.Node{Kind: yaml.MappingNode}
}

// dictItems is the items dict2items makes of a literal dict, {{ {'k': 'v', ...} | dict2items }}:
// a mapping of key and value per entry, a value that is no string literal left out (so
// {{ item.value }} stays a value); false for any other template, or a key that is no string
// literal.
func dictItems(expr string) ([]*yaml.Node, bool) {
	if !strings.HasPrefix(expr, "{{") || !strings.HasSuffix(expr, "}}") {
		return nil, false
	}
	tokens, ok := listTokens(expr[2 : len(expr)-2])
	n := len(tokens)
	if !ok || n < 4 || tokens[0].text != "{" || tokens[n-3].text != "}" || tokens[n-2].text != "|" ||
		tokens[n-1].kind != 'i' || tokens[n-1].text != "dict2items" {
		return nil, false
	}
	var items []*yaml.Node
	for _, entry := range splitEntries(tokens[1 : n-3]) {
		if len(entry) < 3 || entry[0].kind != 's' || entry[1].text != ":" {
			return nil, false
		}
		item := &yaml.Node{Kind: yaml.MappingNode, Content: []*yaml.Node{
			{Kind: yaml.ScalarNode, Value: "key"}, {Kind: yaml.ScalarNode, Value: entry[0].text},
		}}
		if len(entry) == 3 && entry[2].kind == 's' {
			item.Content = append(item.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: "value"},
				&yaml.Node{Kind: yaml.ScalarNode, Value: entry[2].text})
		}
		items = append(items, item)
	}
	return items, true
}

// splitEntries is a dict literal's tokens (inside its braces) split at each comma outside every
// bracket and brace, empty entries dropped.
func splitEntries(tokens []listToken) [][]listToken {
	var entries [][]listToken
	depth, start := 0, 0
	for i, t := range tokens {
		switch {
		case t.kind == '(' || t.kind == '[' || t.text == "{":
			depth++
		case t.kind == ')' || t.kind == ']' || t.text == "}":
			depth--
		case t.kind == ',' && depth == 0:
			if i > start {
				entries = append(entries, tokens[start:i])
			}
			start = i + 1
		}
	}
	if start < len(tokens) {
		entries = append(entries, tokens[start:])
	}
	return entries
}

// callItems is the loop of the task a call is in, by which the call's arguments that name the
// item are read: the task whose loop it is (for its loop_var: the call's own, or an include's),
// its items (callLoop), and whether an argument the item is put in is split into words, as a command line's
// is, or stays one word, as an argv's does.
type callItems struct {
	t     uxTask
	loop  taskLoop
	split bool
}

// argumentWords is the arguments of a call once per item of its loop when one names the item
// (asItem; the item put in as an install's is, itemSubstituted), each mention left unread
// after that a value (jinjaValue); with the items not read, each argument naming the item is a
// value. The arguments themselves, once, when none names the item.
func (c callItems) argumentWords(args []string) [][]string {
	named := slices.ContainsFunc(args, func(w string) bool { return strings.Contains(asItem(w, c.t), "{{item") })
	if !named {
		return [][]string{args}
	}
	if !c.loop.read {
		return [][]string{c.substituted(args, nil)}
	}
	choices := make([][]string, 0, len(c.loop.items))
	for _, item := range c.loop.items {
		choices = append(choices, c.substituted(args, item))
	}
	return choices
}

// substituted is args with the item put in each that names it (none: nil), split into words
// when c.split, and any argument still naming the item a value.
func (c callItems) substituted(args []string, item *yaml.Node) []string {
	out := make([]string, 0, len(args))
	for _, w := range args {
		s := asItem(w, c.t)
		if !strings.Contains(s, "{{item") {
			out = append(out, w)
			continue
		}
		if item != nil {
			s = itemSubstituted(s, item)
		}
		switch {
		case strings.Contains(s, "{{item"):
			out = append(out, jinjaValue)
		case c.split:
			out = append(out, strings.Fields(s)...)
		default:
			out = append(out, s)
		}
	}
	return out
}

// callOf is the command one command's words run, with its first argument, or none; one call
// per item of its loop when an argument names the item (callItems.argumentWords).
func callOf(words []string, vars map[string]string, items callItems) []commandCall {
	for len(words) > 0 {
		head := path.Base(words[0])
		switch {
		case head == "sudo" || head == "exec" || head == "env" || strings.Contains(words[0], "=") && !strings.HasPrefix(words[0], "-"):
			words = words[1:]
		case interpreters[head] && len(words) > 1 && !strings.HasPrefix(words[1], "-"):
			words = words[1:]
		case words[0] == jinjaValue:
			return nil
		default:
			keys := commandKeys(words[0], vars)
			var calls []commandCall
			for _, args := range items.argumentWords(resolvedArgs(words[1:], vars, items.split)) {
				calls = append(calls, commandCallOf(keys, args))
			}
			return calls
		}
	}
	return nil
}

// taskVars is the scalars a task's words are read through: the run's (vars), then those its
// play's, its blocks' and its own vars set, each nearer one in place of a farther, as
// checkTextResolved reads a check's.
func taskVars(t uxTask, vars map[string]string) map[string]string {
	scope := maps.Clone(vars)
	for _, n := range append(slices.Clone(t.enclosing), t.node) {
		v := mappingValue(n, keyVars)
		if v == nil || v.Kind != yaml.MappingNode {
			continue
		}
		for i := 0; i+1 < len(v.Content); i += 2 {
			if v.Content[i+1].Kind == yaml.ScalarNode {
				scope[v.Content[i].Value] = squeezeTemplates(v.Content[i+1].Value)
			}
		}
	}
	return scope
}

// resolvedArgs is a call's arguments, each {{name}} read through the task's variables (vars,
// taskVars), a command line's argument split into words again when split.
func resolvedArgs(args []string, vars map[string]string, split bool) []string {
	out := make([]string, 0, len(args))
	for _, w := range args {
		r := resolve(w, vars)
		if split && r != w {
			out = append(out, strings.Fields(r)...)
			continue
		}
		out = append(out, r)
	}
	return out
}

// commandCallOf is the call of the command installed under keys with the arguments args: its
// first argument and every later flag are its verbs. An argument still a template once the
// task's variables and loop items are read (before any =) is a value, known only when the play
// runs.
func commandCallOf(keys, args []string) commandCall {
	c := commandCall{name: path.Base(keys[0]), keys: keys}
	for i, w := range args {
		if w != jinjaValue && !strings.Contains(strings.SplitN(w, "=", 2)[0], "{{") && (i == 0 || isFlag(w)) {
			c.verbs = append(c.verbs, strings.SplitN(w, "=", 2)[0])
		}
	}
	if len(c.verbs) > 0 {
		c.verb = c.verbs[0]
	}
	return c
}

// isFlag is whether a word after the first is a flag: a leading -, but not a bare - (stdin) or
// a negative number, which are values no later commit adds.
func isFlag(w string) bool {
	return len(w) > 1 && w[0] == '-' && (w[1] < '0' || w[1] > '9')
}

// jinjaValue stands for an argv element that is no string literal: a value, never a verb.
const jinjaValue = "\x00value"

// jinjaKeywords are the words after which a [ opens a list literal, not a subscript.
var jinjaKeywords = map[string]bool{"if": true, "else": true, "in": true, "and": true, "or": true, "not": true}

// listToken is one token of a template expression: a string literal ('s'), a name ('i'), a
// bracket or comma (the byte itself), or anything else ('o').
type listToken struct {
	kind byte
	text string
	pos  int
}

// jinjaElement is one element of a list literal: where it starts, and its word, a string
// literal's text, a name, or jinjaValue.
type jinjaElement struct {
	pos  int
	word string
	name bool
	// path is a concatenation with ~ whose last part is a string literal path (word): it names
	// that path's command when it is the first element, and is a value anywhere else.
	path bool
	// spread is a name that is a whole term of a sum ([cmd, 'x'] + flags): a list variable,
	// whose items join the argv.
	spread bool
}

// jinjaChunk is the list element being read: its first and last tokens, how many tokens it
// has, whether a list literal is inside it (whose own elements are read instead), and whether
// it is other than a concatenation (string literals and names joined by ~).
type jinjaChunk struct {
	first, last listToken
	count       int
	hasList     bool
	notConcat   bool
}

// jinjaFrame is one open bracket: a list literal with the element being read, a subscript or
// a parenthesis, and the byte that closes it.
type jinjaFrame struct {
	list  bool
	close byte
	chunk jinjaChunk
}

// jinjaArgvs is the argvs of an argv written as a template of Jinja list literals, joined with
// + or picked by a conditional: one argv for each choice its conditionals can make
// (jinjaAlternatives), each the elements of its list literals in order, the first naming the
// command (a quoted path, a variable as {{name}}, or a concatenation with ~ whose last part is
// a quoted path, as that path), each further string literal a word, and
// every other element jinjaValue; a name that is a whole term of the sum is a list variable,
// which lists (when not nil) reads: each list it can be is a choice of its own, its words in
// place of the name. Nil for anything else or anything it cannot read.
func jinjaArgvs(s string, lists func(name string) [][]string) [][]string {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, "{{") || !strings.HasSuffix(s, "}}") {
		return nil
	}
	tokens, ok := listTokens(s[2 : len(s)-2])
	if !ok {
		return nil
	}
	if _, balanced := jinjaElements(tokens); !balanced {
		return nil
	}
	alternatives := jinjaAlternatives(tokens)
	argvs := make([][]string, 0, len(alternatives))
	for _, elements := range alternatives {
		slices.SortFunc(elements, func(a, b jinjaElement) int { return a.pos - b.pos })
		choices := [][]string{make([]string, 0, len(elements))}
		for i, e := range elements {
			choices = joinWords(choices, elementWords(e, i, lists))
		}
		argvs = append(argvs, choices...)
	}
	return argvs
}

// elementWords is the choices of words the element at index i of an argv stands for: a spread
// list variable's words, one choice per list it can be (lists; none when it is not known), the
// command (a name as {{name}}, a concatenation as its path) first, then a string literal's text
// or jinjaValue.
func elementWords(e jinjaElement, i int, lists func(name string) [][]string) [][]string {
	switch {
	case e.spread:
		if lists != nil {
			if choices := lists(e.word); choices != nil {
				return choices
			}
		}
		return [][]string{{}}
	case e.name && i == 0:
		return [][]string{{"{{" + e.word + "}}"}}
	case e.name, e.path && i > 0:
		return [][]string{{jinjaValue}}
	}
	return [][]string{{e.word}}
}

// joinWords is each of the argvs a with each choice of b after it, or, past maxAlternatives,
// every choice of b after each of a.
func joinWords(a, b [][]string) [][]string {
	if len(a)*len(b) > maxAlternatives {
		b = [][]string{slices.Concat(b...)}
	}
	joined := make([][]string, 0, len(a)*len(b))
	for _, x := range a {
		for _, y := range b {
			joined = append(joined, slices.Concat(x, y))
		}
	}
	return joined
}

// listVariableWords is the words of each list the variable name of a run's variables (scope)
// can be, nil when it is no list: a YAML list (one choice), or a template that opens with a
// list literal or a parenthesis ({{ ['--yes'] if c else [] }}), one choice per list its
// conditionals can pick. A flag is a word; any other item is jinjaValue, since only a flag is
// judged after the first argument.
func listVariableWords(scope runScope, name string) [][]string {
	if list := scope.lists[name]; list != nil {
		words := make([]string, 0, len(list.Content))
		for _, item := range list.Content {
			if item.Kind == yaml.ScalarNode && !strings.Contains(item.Value, "{{") {
				words = append(words, flagWord(item.Value))
			} else {
				words = append(words, jinjaValue)
			}
		}
		return [][]string{words}
	}
	return templateListWords(scope.exprs[name])
}

// flagWord is a list variable's item as an argv word: a flag itself, anything else jinjaValue.
func flagWord(w string) string {
	if isFlag(w) {
		return w
	}
	return jinjaValue
}

// templateListWords is the words of each list a template that opens with a list literal or a
// parenthesis can be (listVariableWords), nil for any other expression.
func templateListWords(expr string) [][]string {
	var choices [][]string
	for _, elements := range templateListElements(expr) {
		words := make([]string, 0, len(elements))
		for _, e := range elements {
			if e.name || e.path || e.spread || e.word == jinjaValue {
				words = append(words, jinjaValue)
			} else {
				words = append(words, flagWord(e.word))
			}
		}
		choices = append(choices, words)
	}
	return choices
}

// templateListElements is the elements, in order, of each list a template that opens with a list
// literal or a parenthesis can be (jinjaAlternatives), nil for any other expression or one whose
// brackets do not balance.
func templateListElements(expr string) [][]jinjaElement {
	if !strings.HasPrefix(expr, "{{") || !strings.HasSuffix(expr, "}}") {
		return nil
	}
	tokens, ok := listTokens(expr[2 : len(expr)-2])
	if !ok || len(tokens) == 0 || tokens[0].kind != '[' && tokens[0].kind != '(' {
		return nil
	}
	if _, balanced := jinjaElements(tokens); !balanced {
		return nil
	}
	alternatives := jinjaAlternatives(tokens)
	for _, elements := range alternatives {
		slices.SortFunc(elements, func(a, b jinjaElement) int { return a.pos - b.pos })
	}
	return alternatives
}

// maxAlternatives bounds the argvs one template is read as; past it, the choices of a later
// term are not multiplied out but read together, as one choice.
const maxAlternatives = 64

// jinjaAlternatives is the list elements of each choice a balanced expression's conditionals
// can make: "x if c else y" is the choices of x and of y (the condition is no part of the
// argv), "x + y" each choice of x joined to each of y, a parenthesised expression its inner
// expression's, and any other term the elements of every list literal inside it.
func jinjaAlternatives(tokens []listToken) [][]jinjaElement {
	if i := depthZero(tokens, "if"); i >= 0 {
		choices := jinjaAlternatives(tokens[:i])
		rest := tokens[i+1:]
		if e := depthZero(rest, "else"); e >= 0 {
			return append(choices, jinjaAlternatives(rest[e+1:])...)
		}
		return append(choices, nil)
	}
	alternatives := [][]jinjaElement{nil}
	for len(tokens) > 0 {
		end := depthZero(tokens, "+")
		if end < 0 {
			end = len(tokens)
		}
		alternatives = joinChoices(alternatives, termAlternatives(tokens[:end]))
		tokens = tokens[min(end+1, len(tokens)):]
	}
	return alternatives
}

// termAlternatives is the choices of one balanced term of a sum: a lone name's (a list
// variable, spread), a parenthesised expression's, or the elements of every list literal inside
// any other term, as one choice.
func termAlternatives(term []listToken) [][]jinjaElement {
	if len(term) == 1 && term[0].kind == 'i' && !jinjaKeywords[term[0].text] {
		return [][]jinjaElement{{{pos: term[0].pos, word: term[0].text, name: true, spread: true}}}
	}
	if len(term) >= 2 && term[0].kind == '(' && closingIndex(term) == len(term)-1 {
		return jinjaAlternatives(term[1 : len(term)-1])
	}
	elements, balanced := jinjaElements(term)
	if !balanced {
		return [][]jinjaElement{nil}
	}
	return [][]jinjaElement{elements}
}

// closingIndex is the index of the bracket that closes the one tokens opens with, or -1.
func closingIndex(tokens []listToken) int {
	depth := 0
	for i, t := range tokens {
		switch t.kind {
		case '(', '[':
			depth++
		case ')', ']':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

// joinChoices is each of the choices a joined to each of b, or, past maxAlternatives, every
// choice of b joined together onto each of a.
func joinChoices(a, b [][]jinjaElement) [][]jinjaElement {
	if len(a)*len(b) > maxAlternatives {
		b = [][]jinjaElement{slices.Concat(b...)}
	}
	joined := make([][]jinjaElement, 0, len(a)*len(b))
	for _, x := range a {
		for _, y := range b {
			joined = append(joined, slices.Concat(x, y))
		}
	}
	return joined
}

// depthZero is the index of the first token outside every bracket whose text is text (a name
// or an operator), or -1.
func depthZero(tokens []listToken, text string) int {
	depth := 0
	for i, t := range tokens {
		switch t.kind {
		case '(', '[':
			depth++
		case ')', ']':
			depth--
		case 'i', 'o':
			if depth == 0 && t.text == text {
				return i
			}
		}
	}
	return -1
}

// jinjaElements is every element of every list literal of an expression's tokens, or false
// when its brackets do not balance.
func jinjaElements(tokens []listToken) ([]jinjaElement, bool) {
	var r listReader
	prev := listToken{kind: 'o'}
	for _, t := range tokens {
		switch t.kind {
		case '[', '(':
			r.open(t, t.kind == '[' && opensList(prev))
		case ']', ')':
			if !r.close(t) {
				return nil, false
			}
		case ',':
			r.comma(t)
		default:
			r.count(t)
		}
		prev = t
	}
	return r.elements, len(r.stack) == 0
}

// listReader is the open brackets of an expression being read and the elements read so far.
type listReader struct {
	stack    []jinjaFrame
	elements []jinjaElement
}

// innerList is the innermost open list literal, or nil.
func (r *listReader) innerList() *jinjaFrame {
	for i := len(r.stack) - 1; i >= 0; i-- {
		if r.stack[i].list {
			return &r.stack[i]
		}
	}
	return nil
}

// count adds a token to the element the innermost list literal is reading.
func (r *listReader) count(t listToken) {
	if f := r.innerList(); f != nil {
		if f.chunk.count == 0 {
			f.chunk.first = t
		}
		operand := t.kind == 's' || t.kind == 'i'
		if f.chunk.count%2 == 1 {
			operand = t.kind == 'o' && t.text == "~"
		}
		f.chunk.notConcat = f.chunk.notConcat || !operand
		f.chunk.last = t
		f.chunk.count++
	}
}

// finish records the element a chunk holds.
func (r *listReader) finish(c jinjaChunk) {
	if e, ok := c.element(); ok {
		r.elements = append(r.elements, e)
	}
}

// open opens a bracket: a list literal, a subscript or a parenthesis.
func (r *listReader) open(t listToken, list bool) {
	r.count(t)
	if f := r.innerList(); list && f != nil {
		f.chunk.hasList = true
	}
	closer := byte(')')
	if t.kind == '[' {
		closer = ']'
	}
	r.stack = append(r.stack, jinjaFrame{list: list, close: closer})
}

// close closes the innermost bracket, or is false when t does not close it.
func (r *listReader) close(t listToken) bool {
	if len(r.stack) == 0 || r.stack[len(r.stack)-1].close != t.kind {
		return false
	}
	top := r.stack[len(r.stack)-1]
	r.stack = r.stack[:len(r.stack)-1]
	if top.list {
		r.finish(top.chunk)
	}
	r.count(t)
	return true
}

// comma ends a list literal's element, or is a token of the element when inside parentheses.
func (r *listReader) comma(t listToken) {
	if len(r.stack) == 0 || !r.stack[len(r.stack)-1].list {
		r.count(t)
		return
	}
	top := &r.stack[len(r.stack)-1]
	r.finish(top.chunk)
	top.chunk = jinjaChunk{}
}

// opensList is whether a [ after the token prev opens a list literal: at the start, after an
// operator, an opening bracket, a comma or a keyword; after a name, a string or a closing
// bracket it is a subscript.
func opensList(prev listToken) bool {
	switch prev.kind {
	case 'o', '(', '[', ',':
		return true
	case 'i':
		return jinjaKeywords[prev.text]
	}
	return false
}

// element is the list element a chunk holds: none when it is empty or holds a list literal, a
// string literal's text, a name, a concatenation with ~ ending in a string literal path (that
// path), or jinjaValue for any other expression.
func (c jinjaChunk) element() (jinjaElement, bool) {
	switch {
	case c.count == 0 || c.hasList:
		return jinjaElement{}, false
	case c.count == 1 && c.first.kind == 's':
		return jinjaElement{pos: c.first.pos, word: c.first.text}, true
	case c.count == 1 && c.first.kind == 'i':
		return jinjaElement{pos: c.first.pos, word: c.first.text, name: true}, true
	case c.count%2 == 1 && !c.notConcat && c.last.kind == 's' && strings.Contains(c.last.text, "/"):
		return jinjaElement{pos: c.first.pos, word: c.last.text, path: true}, true
	}
	return jinjaElement{pos: c.first.pos, word: jinjaValue}, true
}

// listTokens is a template expression's tokens, or false for an unterminated string.
func listTokens(s string) ([]listToken, bool) {
	var tokens []listToken
	for i := 0; i < len(s); {
		ch := s[i]
		switch {
		case ch == ' ' || ch == '\t' || ch == '\n' || ch == '\r':
			i++
		case ch == '\'' || ch == '"':
			text, end, ok := stringLiteral(s, i)
			if !ok {
				return nil, false
			}
			tokens = append(tokens, listToken{kind: 's', text: text, pos: i})
			i = end
		case isNameByte(ch):
			j := i
			for j < len(s) && isNameByte(s[j]) {
				j++
			}
			tokens = append(tokens, listToken{kind: 'i', text: s[i:j], pos: i})
			i = j
		case strings.IndexByte("[](),", ch) >= 0:
			tokens = append(tokens, listToken{kind: ch, text: string(ch), pos: i})
			i++
		default:
			tokens = append(tokens, listToken{kind: 'o', text: string(ch), pos: i})
			i++
		}
	}
	return tokens, true
}

// stringLiteral is the text of the quoted string starting at s[i], a backslash escaping the
// byte after it, and the index after its closing quote, or false when it is unterminated.
func stringLiteral(s string, i int) (string, int, bool) {
	var b strings.Builder
	for j := i + 1; j < len(s); j++ {
		switch {
		case s[j] == s[i]:
			return b.String(), j + 1, true
		case s[j] == '\\' && j+1 < len(s):
			j++
		}
		b.WriteByte(s[j])
	}
	return "", 0, false
}

// isNameByte is whether a byte belongs to a name or a number: a letter, a digit, _ or a dot.
func isNameByte(ch byte) bool {
	return ch == '_' || ch == '.' || ch >= '0' && ch <= '9' || ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z'
}

// installedEarlierIn is whether the command is installed earlier in each run of task index of
// f (keys, runKey), by a task that runs under every tag selection that runs the call: earlier
// in f itself, or in a task file an import_tasks or include_tasks of f before index brings in,
// directly or through its own imports (importedInstall), made in each of those runs (everyRun).
func installedEarlierIn(files []verbFile, ins []install, keys []string, f verbFile, index int, gates [][]string) bool {
	if slices.ContainsFunc(ins, func(in install) bool {
		return in.rel == f.rel && in.index < index && gatesCovered([][]string{in.tags}, gates) && everyRun(in.via, keys)
	}) {
		return true
	}
	for ti, t := range f.tasks[:index] {
		step := importLink{from: f, task: t, index: ti, outer: keys, wrap: func(g [][]string) [][]string { return g }}
		if importedInstall(files, ins, step, gates, 0) {
			return true
		}
	}
	return false
}

// importLink is one import or include task on a chain from the call's file: the file it is in,
// the task and its index there, the run keys that reach that file along the chain (outer), and
// wrap, the tag gates the chain's earlier imports give a task this one brings in.
type importLink struct {
	from  verbFile
	task  uxTask
	index int
	outer []string
	wrap  func([][]string) [][]string
}

// importedInstall is whether the task file an import or include brings in installs the
// command, itself or through its own imports, at most maxImportDepth further (every task of
// that file runs before what follows the import), by an install that runs under every tag
// selection that runs the call (its gates, those each import of the chain gives it:
// applyImport) and is made in each run that reaches it along the chain (everyRun).
func importedInstall(files []verbFile, ins []install, link importLink, gates [][]string, depth int) bool {
	through := make([]string, 0, len(link.outer))
	for _, key := range link.outer {
		through = append(through, stepKey(key, link.from.rel, link.index))
	}
	wrap := func(g [][]string) [][]string { return link.wrap(applyImport(link.task, g)) }
	if slices.ContainsFunc(ins, func(in install) bool {
		return in.rel != link.from.rel && importsFile(link.task, link.from.vars, in.rel) &&
			gatesCovered(wrap([][]string{in.tags}), gates) && everyRun(in.via, through)
	}) {
		return true
	}
	if depth >= maxImportDepth {
		return false
	}
	for _, g := range files {
		if g.rel == link.from.rel || !importsFile(link.task, link.from.vars, g.rel) {
			continue
		}
		for ti, t := range g.tasks {
			next := importLink{from: g, task: t, index: ti, outer: through, wrap: wrap}
			if (t.module == modImportTasks || t.module == modIncludeTasks) && importedInstall(files, ins, next, gates, depth+1) {
				return true
			}
		}
	}
	return false
}

// gatesCovered is whether an install whose tag gates are installGates runs whenever a call
// whose gates are callGates does: under a plain run, and under each smallest --tags selection
// that runs the call (callSelections). A task runs only when each of its gates passes, and a
// gate passes under more tags, never fewer, so those selections decide.
func gatesCovered(installGates, callGates [][]string) bool {
	if allGatesPass(callGates, nil, true) && !allGatesPass(installGates, nil, true) {
		return false
	}
	return !slices.ContainsFunc(callSelections(callGates), func(s []string) bool {
		return !allGatesPass(installGates, s, false)
	})
}

// tagsCover is whether a task with the install's tags runs under every selection that runs a
// task with the call's tags (gatesCovered, one gate each).
func tagsCover(installTags, callTags []string) bool {
	return gatesCovered([][]string{installTags}, [][]string{callTags})
}

// allGatesPass is whether every gate passes (gatePasses).
func allGatesPass(gates [][]string, selection []string, plain bool) bool {
	return !slices.ContainsFunc(gates, func(g []string) bool { return !gatePasses(g, selection, plain) })
}

// gatePasses is whether a gate of tags passes a plain run (every task not tagged never) or
// --tags with the selection: a gate tagged never passes only when the selection names one of
// its tags (never too, as --tags never does); otherwise one tagged always passes every
// selection, one with no tags only untagged, and any other passes when the selection names one
// of its tags.
func gatePasses(g, selection []string, plain bool) bool {
	never := slices.Contains(g, "never")
	switch {
	case plain:
		return !never
	case !never && slices.Contains(g, "always"):
		return true
	case len(g) == 0:
		return slices.Contains(selection, "untagged")
	}
	return slices.ContainsFunc(g, func(tag string) bool { return tag != "always" && slices.Contains(selection, tag) })
}

// callSelections is each smallest --tags selection that passes every gate: one tag picked from
// each gate (none for one that always passes, untagged for one with no tags, which passes only
// --tags untagged; an install then counts only when it is untagged too, or tagged always).
func callSelections(gates [][]string) [][]string {
	selections := [][]string{nil}
	for _, g := range gates {
		var picks []string
		switch {
		case !slices.Contains(g, "never") && slices.Contains(g, "always"):
			continue
		case len(g) == 0:
			picks = []string{"untagged"}
		default:
			picks = slices.DeleteFunc(slices.Clone(g), func(tag string) bool { return tag == "always" })
		}
		var next [][]string
		for _, s := range selections {
			for _, pick := range picks {
				next = append(next, append(slices.Clone(s), pick))
			}
		}
		selections = next
	}
	return selections
}

// applyImport is the tag gates a task in an imported or included file passes, from its gates
// within that file (the last one the tags the task carries and inherits there; one gate for a
// task, more inside an include): an import_tasks gives its tags (own and inherited) to every
// task it imports, so they join that last gate; an include_tasks gives its tasks only the tags
// of its apply, and is a gate of its own, which becomes the last.
func applyImport(importTask uxTask, gates [][]string) [][]string {
	out := slices.Clone(gates)
	last := len(out) - 1
	if importTask.module == modImportTasks {
		out[last] = union(out[last], tagsOf(importTask))
		return out
	}
	if v := importTask.moduleValue(); v != nil && v.Kind == yaml.MappingNode {
		if apply := mappingValue(v, "apply"); apply != nil && apply.Kind == yaml.MappingNode {
			out[last] = union(out[last], tagsIn([]*yaml.Node{apply}))
		}
	}
	return append(out, tagsOf(importTask))
}

// union is the tags of a and b, each once.
func union(a, b []string) []string {
	out := slices.Clone(a)
	for _, tag := range b {
		if !slices.Contains(out, tag) {
			out = append(out, tag)
		}
	}
	return out
}

// importerDirs is the directory of each file that imports or includes the file rel, each once.
func importerDirs(files []verbFile, rel string) []string {
	var dirs []string
	for _, f := range files {
		if slices.ContainsFunc(f.tasks, func(t uxTask) bool { return importsFile(t, f.vars, rel) }) &&
			!slices.Contains(dirs, path.Dir(f.rel)) {
			dirs = append(dirs, path.Dir(f.rel))
		}
	}
	return dirs
}

// importsFile is whether a task imports or includes the file rel.
func importsFile(t uxTask, vars map[string]string, rel string) bool {
	if t.module != modImportTasks && t.module != modIncludeTasks {
		return false
	}
	v := t.moduleValue()
	if v != nil && v.Kind == yaml.MappingNode {
		v = mappingValue(v, modFile)
	}
	if v == nil || v.Kind != yaml.ScalarNode {
		return false
	}
	target := resolve(squeezeTemplates(v.Value), vars)
	return target == rel || strings.HasSuffix(target, "/"+rel)
}

// uncheckedVerbs is the call's verbs and flags nothing checks, none when the call at task index
// of f is checked: --help read before it into a register, and each of the call's verbs and
// flags asserted in that register with the play named, or its failure tolerated and its
// register asserted after it with the play named. The help read and the asserts are resolved
// through the variables of the run the call is judged in (scope), as the call is, so the two
// name the same command however each spells it; search is where a fileglob loop of f looks.
func uncheckedVerbs(f verbFile, index int, c commandCall, scope runScope, search fileSearch) []string {
	tasks, vars := f.tasks, scope.vars
	helpRegister := ""
	unchecked := slices.Clone(c.verbs)
	for _, t := range tasks[:index] {
		if slices.ContainsFunc(taskCalls(t, scope, search), func(p commandCall) bool {
			return p.name == c.name && (p.verb == "--help" || p.verb == "-h")
		}) {
			helpRegister = argRegister(t)
			continue
		}
		if helpRegister == "" || !testsRegister(t, vars, helpRegister) {
			continue
		}
		unchecked = slices.DeleteFunc(unchecked, func(v string) bool { return checksVerb(t, scope, search, v) })
		if len(unchecked) == 0 {
			return nil
		}
	}
	register := argRegister(tasks[index])
	if register != "" && mappingValue(tasks[index].node, "failed_when") != nil &&
		slices.ContainsFunc(tasks[index+1:], func(t uxTask) bool { return namesThePlay(t, vars, register) }) {
		return nil
	}
	return unchecked
}

// namesThePlay is whether a task is an assert or fail that tests what and names a play.
func namesThePlay(t uxTask, vars map[string]string, what string) bool {
	if t.module != modAssert && t.module != modFail {
		return false
	}
	return containsWord(checkTextResolved(t, vars), what) && namesPlay.MatchString(t.message())
}

// checksVerb is whether a task is an assert or fail that names a play and tests the verb: in
// its test as written (checkTextResolved), or, over a loop the gate reads, in its test with an
// item in place of the loop variable (loopItemTexts), so each item is a verb it checks.
func checksVerb(t uxTask, scope runScope, search fileSearch, verb string) bool {
	if t.module != modAssert && t.module != modFail || !namesPlay.MatchString(t.message()) {
		return false
	}
	return slices.ContainsFunc(loopItemTexts(t, checkTextResolved(t, scope.vars), scope, search), func(text string) bool {
		return containsWord(text, verb)
	})
}

// loopItemTexts is a task's text once per item of the loop its item comes from (taskItems: its
// own, read as a call's is, or its run's nearest include's), each mention of the item replaced
// by it: as a template ({{ item }}, {{ item.<key> }}: itemSubstituted) or as a bare name in an
// expression (item in x.stdout, item.key); the text itself when the loop is not read or the
// text does not name the item.
func loopItemTexts(t uxTask, text string, scope runScope, search fileSearch) []string {
	items := taskItems(t, scope, search)
	name := loopVar(items.t)
	bare := regexp.MustCompile(`(^|[^\w.{'"])` + regexp.QuoteMeta(name) + `((?:\.\w+)?)\b`)
	if !items.loop.read || !containsWord(text, name) {
		return []string{text}
	}
	texts := make([]string, 0, len(items.loop.items))
	for _, item := range items.loop.items {
		s := itemSubstituted(asItem(squeezeTemplates(text), items.t), item)
		texts = append(texts, itemSubstituted(bare.ReplaceAllString(s, "${1}{{item${2}}}"), item))
	}
	return texts
}

// checkTextResolved is an assert's or fail's test with the definition of each variable it
// reads appended, a few levels deep: the task's own vars, then its blocks' and play's, then
// those of the run the call is judged in (fileVars: the file's vars and set_fact, its
// importers', the repository's; runVariables). A test of a variable its vars define from a register tests
// that register.
func checkTextResolved(t uxTask, fileVars map[string]string) string {
	scope := maps.Clone(fileVars)
	for _, n := range append(slices.Clone(t.enclosing), t.node) {
		v := mappingValue(n, keyVars)
		if v == nil || v.Kind != yaml.MappingNode {
			continue
		}
		for i := 0; i+1 < len(v.Content); i += 2 {
			scope[v.Content[i].Value] = nodeText(v.Content[i+1])
		}
	}
	names := slices.Sorted(maps.Keys(scope))
	text := t.checkText()
	read := map[string]bool{}
	for range 4 {
		grown := false
		for _, name := range names {
			if !read[name] && containsWord(text, name) {
				read[name] = true
				text += "\n" + scope[name]
				grown = true
			}
		}
		if !grown {
			break
		}
	}
	return text
}

// containsWord is whether text holds word with no letter, digit, _ or - on either side, so a
// check of --newest is no check of --new.
func containsWord(text, word string) bool {
	return regexp.MustCompile(`(?:^|[^\w-])` + regexp.QuoteMeta(word) + `(?:[^\w-]|$)`).MatchString(text)
}

// testsRegister is whether an assert's or fail's test reads the register by its whole name,
// directly or through the variables it reads (checkTextResolved).
func testsRegister(t uxTask, vars map[string]string, register string) bool {
	return containsWord(checkTextResolved(t, vars), register)
}

// installers is the files that install a command, each once, in order.
func installers(ins []install) string {
	var rels []string
	for _, in := range ins {
		if !slices.Contains(rels, in.rel) {
			rels = append(rels, in.rel)
		}
	}
	return strings.Join(rels, ", ")
}
