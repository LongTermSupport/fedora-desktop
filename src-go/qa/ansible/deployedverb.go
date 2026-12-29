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
// (go build -o, install) (CLAUDE/QA.md's left-out list, referred to the owner in issue #716).
// An argv may be a YAML list or a template of Jinja list literals, joined with + or picked by a
// conditional (jinjaArgvs): each argv a conditional can pick is a call of its own, each element
// a word; a name that is a whole term of the sum is a list variable read through the run's
// variables (listVariableWords: a YAML list, or a template that is a list), each list it can be
// a call of its own. A word that is or holds a template is each text the template can be
// (deployedverb_items.go: expandText): a variable through the task's own vars, its blocks' and
// play's, and the run's (taskVars), a string literal its text, a conditional each of its
// branches, and those joined with ~. A word naming a loop's item is read once per item of the
// loop that names that variable (callItems, by its loop_var), an install's dest and src as a
// call's words: the task's own loop, then that of each include_tasks of its run that loops, the
// nearest first (includeLoop). A call's loop is a literal list or a YAML list variable of the
// run's (listLoop), a Jinja list literal or a variable of the run's holding one (each list a
// conditional can pick; templateLoop), dict2items over a literal dict (dictItems), or a fileglob
// loop (globItems, as on the install side; a directory that could not be read is a finding).
// What is still a template after that, any other expression (a filter, a lookup, a test), and
// every item of any other loop (a variable no scanned file or importer sets, a registered fact)
// is a value (commandCallOf), known only when the play runs. It is reported unless the copy it
// meets is the one the same run installed (below), or unless the call is checked:
// the command's --help read earlier into a register (resolved through the run's variables as
// the call is), then asserts or fails that test that register and name the play to run
// (play-<name>.yml), together covering the call's first argument and every later flag (a word
// after them that is no flag is a value, and is not judged; an assert or fail over a loop the
// gate reads checks each item it tests, the item put in for its loop variable as a template or
// a bare name: checkedTexts); or the call's own failure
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
// an unarchive with no include install no command the rule knows; an argument whose text exists
// only when the play runs (above) is a value; and an argv with no static command name (a
// template that is no list literals, or a first element whose file name is still a template)
// gives no call the rule can pair. A task file imported through a variable the rule cannot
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
	// tooMany is whether its words can be more than maxAlternatives texts: they are not read,
	// and with no keys the command itself is one of them.
	tooMany bool
}

// takesVerb is whether a call gives, or can give, its command a verb: a first argument that is
// not one of probeArgs.
func (c commandCall) takesVerb() bool {
	return c.tooMany || c.verb != "" && !probeArgs[c.verb]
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
			at := f.rel + ":" + t.line() + ": " + ruleDeployedVerb + ": "
			if err, ok := unknown[taskKey{f.rel, i}]; ok {
				findings = append(findings, at+unknownInstall(err))
			}
			if c, ok := uncheckedCall(files, installed, runs[f.rel], scopes, f, i, search); ok {
				findings = append(findings, at+callFinding(c, installsOf(installed, c)))
			}
		}
	}
	return findings
}

// unknownInstall is what a finding says of a task whose installs, or whose loop's items, are not
// known, for err.
func unknownInstall(err error) string {
	if errors.Is(err, errTooManyChoices) {
		return "the commands this task installs are not known: " + err.Error()
	}
	return "the directory this task copies or globs could not be read or found, so the commands it installs, " +
		"or the items its loop runs, are not known: " + err.Error()
}

// callFinding is what a finding says of a call (uncheckedCall) of a command ins installs.
func callFinding(c commandCall, ins []install) string {
	if c.tooMany {
		called := "a command"
		if len(c.keys) > 0 {
			called = c.name + " (installed by " + installers(ins) + ")"
		}
		return "this task runs " + called + " with words that can be more than " + strconv.Itoa(maxAlternatives) +
			" different commands, which the gate does not read, so no verb of it is judged: use fewer conditionals"
	}
	missing := strings.Join(c.unchecked, " and ")
	return "this task runs " + c.name + " " + c.verb +
		", and " + c.name + " is installed by " + installers(ins) +
		", not earlier in this run (imports followed " + strconv.Itoa(maxImportDepth) +
		" deep; an install further away is not seen), with nothing before the call checking the installed copy has " + missing + ": a host whose " + c.name + " predates " + missing +
		" fails with the command's usage error; read " + c.name + " --help first, assert " + missing + " is in it and fail " +
		"naming the play that installs it, as tasks/nvidia-boot-image.yml does"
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
		scope := runVariables(files, files[fi], run)
		scope.include = includeLoop(fsys, files, run)
		got, err := installedNames(fsys, t, files[fi], dirs, scope)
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
// loops look (callLoop). A call that can be more commands than are read (tooMany) is returned
// where one of them may be such a call.
func uncheckedCall(files []verbFile, installed map[string][]install, runs [][]importStep, scopes []runScope, f verbFile, i int, search fileSearch) (commandCall, bool) {
	tags := tagsOf(f.tasks[i])
	for r, run := range runs {
		for _, c := range taskCalls(f.tasks[i], scopes[r], search) {
			if c.tooMany && len(c.keys) == 0 {
				return c, true
			}
			ins := installsOf(installed, c)
			if len(ins) == 0 || !c.takesVerb() || installedInRun(files, ins, run, f, i, [][]string{tags}) {
				continue
			}
			c.unchecked = uncheckedVerbs(f, i, c, scopes[r], search)
			if c.tooMany || len(c.unchecked) > 0 {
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

// setVars adds each scalar and list a mapping of variables sets. root_dir is not one: it is the
// scanned tree's root, which paths are read against as written, so its value is never put in its
// place.
func setVars(m *yaml.Node, f *verbFile) {
	for j := 0; j+1 < len(m.Content); j += 2 {
		if m.Content[j].Value == "root_dir" {
			continue
		}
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

// commandKeys are the keys a command word (its variables resolved) may be installed under: the
// directory's own name and the file name ("bin/update-only"), so /usr/bin/git is not the git
// installed into /usr/local/libexec/git-prompt. A bare word is found on PATH: bin or sbin.
func commandKeys(word string) []string {
	p := strings.Trim(word, `"'`)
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
		search := fileSearch{fsys: fsys, rel: f.rel, importers: importers}
		ins, err := taskInstalls(t, dest, scope, search)
		if err != nil {
			return nil, err
		}
		var names []string
		for _, in := range ins {
			copied, err := directoryCopyNames(t, in, search, vars)
			if err != nil {
				return nil, err
			}
			names = append(names, copied...)
			if key := fileInstallKey(t, in.dest, in.src, vars); key != "" && copied == nil {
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

// taskInstalls is the files a task installs at dest (fileInstalls), an item of its loops, or of
// its run's includes', in place (installItems).
func taskInstalls(t uxTask, dest string, scope runScope, search fileSearch) ([]fileInstall, error) {
	items, err := installItems(t, scope, search)
	if err != nil {
		return nil, err
	}
	return fileInstalls(squeezeTemplates(dest), squeezeTemplates(argText(t, "src")), items, scope.vars)
}

// installItems is the loops an install's mentions of an item are read by, the nearest first: its
// own (loopList), then those of the includes of its run that loop. The error is a directory a
// fileglob could not read.
func installItems(t uxTask, scope runScope, search fileSearch) (callItems, error) {
	if !hasLoop(t) {
		return includeItems(scope), nil
	}
	loop, err := loopList(t, scope, search)
	return itemsNamed(loopVar(t), loop, scope.include), err
}

// fileInstalls is a dest and src, their templates squeezed, read through the run's variables
// (vars, expandWords), once per item of the loops they name (argumentWords); a dest whose file
// name is an item's the gate cannot read is no install, one whose directory is still is. The
// error is a dest or src that can be more texts than are read (errTooManyChoices).
func fileInstalls(dest, src string, items callItems, vars map[string]string) ([]fileInstall, error) {
	var ins []fileInstall
	for _, words := range expandWords([]string{dest, src}, vars, false) {
		for _, row := range items.argumentWords(words, vars, false) {
			if slices.ContainsFunc(row, holdsTooMany) {
				return nil, errTooManyChoices
			}
			if !strings.Contains(path.Base(row[0]), unreadMark) {
				ins = append(ins, fileInstall{dest: row[0], src: row[1]})
			}
		}
	}
	return ins, nil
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
				return []string{strings.ReplaceAll(m[1], string(gapMark), " ")}, true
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
// leading ! negates it, a character, - and a further one are a range, and every other character
// is a member, each written by its number, so none is an operator. A range that runs backwards
// holds nothing, as Python reads it: a class left with no member matches no character, and its
// negation any one.
func globClass(members string) string {
	rest, negated := strings.CutPrefix(members, "!")
	set := []rune(rest)
	var b strings.Builder
	for k := 0; k < len(set); k++ {
		low, high := set[k], set[k]
		if k+2 < len(set) && set[k+1] == '-' {
			high = set[k+2]
			k += 2
		}
		if low <= high {
			fmt.Fprintf(&b, `\x{%X}-\x{%X}`, low, high)
		}
	}
	switch {
	case b.Len() == 0 && negated:
		return "."
	case b.Len() == 0:
		return `[^\x{0}-\x{10FFFF}]`
	case negated:
		return "[^" + b.String() + "]"
	}
	return "[" + b.String() + "]"
}

// directoryCopyNames is the keys of the commands a copy or synchronize of a repository
// directory (its contents: a src ending in /) into a directory of commands installs: each file
// or symlink under it (copy installs a symlink as a command too), at its place under dest; in is
// its src and dest, read through the run's variables and its loops' items (fileInstalls). Nil
// for any other task, and for a src still a template other than root_dir (a variable no scanned
// file or importer sets, a registered fact, a loop the gate cannot read), whose value exists only
// when the play runs, and for a copy from the managed host (fromManagedHost: remote_src true once
// the run's variables, vars, are read); an error for a directory that could not be read or placed
// in the repository (search: the file and the directories of the plays that import it), since
// the commands it installs are then not known.
func directoryCopyNames(t uxTask, in fileInstall, search fileSearch, vars map[string]string) ([]string, error) {
	if t.module != modCopy && t.module != modSynchronize || fromManagedHost(t, vars) {
		return nil, nil
	}
	return copiedDirNames(search.fsys, in.src, in.dest, search.rel, search.importers)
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
// of the loops whose item an argument names (taskItems: its own, its fileglob looked for from
// search, then the run's includes').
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
	unquoted := strings.NewReplacer(`"`, "", "'", "")
	var calls []commandCall
	for _, line := range strings.Split(nodeText(v), "\n") {
		if i := strings.Index(line, " #"); i >= 0 {
			line = line[:i]
		}
		for _, text := range templateChoices(squeezeTemplates(line)) {
			if holdsTooMany(text) {
				// The line's commands, installed ones or not, are among what is not read.
				calls = append(calls, commandCall{tooMany: true})
				continue
			}
			for _, command := range lineCommands(text) {
				calls = append(calls, callsOf(strings.Fields(unquoted.Replace(command)), vars, items, true)...)
			}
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
		for _, words := range jinjaArgvs(argv.Value, func(name string) [][]string { return listVariableWords(scope, name, 0) }) {
			calls = append(calls, callsOf(words, vars, items, false)...)
		}
		return calls
	case yaml.SequenceNode:
		words := make([]string, 0, len(argv.Content))
		for _, item := range argv.Content {
			words = append(words, squeezeTemplates(nodeText(item)))
		}
		return callsOf(words, vars, items, false)
	case yaml.DocumentNode, yaml.MappingNode, yaml.AliasNode:
	}
	return nil
}

// taskItems is the loops a task's mentions of an item are read by, the nearest first: its own
// (callLoop), then those of the includes of its run that loop (runScope.include).
func taskItems(t uxTask, scope runScope, search fileSearch) callItems {
	if hasLoop(t) {
		return itemsNamed(loopVar(t), callLoop(t, scope, search), scope.include)
	}
	return includeItems(scope)
}

// includeItems is the loops of the includes of a run that loop, the nearest first, or none.
func includeItems(scope runScope) callItems {
	if scope.include == nil {
		return callItems{}
	}
	return *scope.include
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
// first) that loops: its loop_var and its items, read as a call's loop is (callLoop) through the
// variables of the run that reaches the including file, inside the loop of the next such include
// further out; nil when no include of the run loops.
func includeLoop(fsys fs.FS, files []verbFile, run []importStep) *callItems {
	for i := len(run) - 1; i >= 0; i-- {
		g := files[run[i].file]
		t := g.tasks[run[i].task]
		if t.module != modIncludeTasks || !hasLoop(t) {
			continue
		}
		search := fileSearch{fsys: fsys, rel: g.rel, importers: importerDirs(files, g.rel)}
		items := itemsNamed(loopVar(t), callLoop(t, runVariables(files, g, run[:i]), search), includeLoop(fsys, files, run[:i]))
		return &items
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
// conditional can pick: templateListElements, each element's items: elementItems), dict2items
// over a literal dict (dictItems), or a variable of the run's (scope) holding either, a few
// levels deep. Not read for any other template: a variable no scanned file or importer sets, a
// registered fact, a filter.
func templateLoop(expr string, scope runScope, depth int) taskLoop {
	if m := plainVar.FindStringSubmatch(squeezeTemplates(expr)); m != nil && m[0] == squeezeTemplates(expr) {
		if list := scope.lists[m[1]]; list != nil {
			return itemsOfList(list)
		}
		if next, ok := scope.exprs[m[1]]; ok && depth < maxVariableDepth {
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
			loop.items = append(loop.items, elementItems(e, scope, depth)...)
		}
	}
	return loop
}

// elementItems is the items an element of a loop's list literal gives: those of a list variable
// joined to it (templateLoop; one known only when the play runs for any other), or each text its
// expression can be (scalarChoices).
func elementItems(e jinjaElement, scope runScope, depth int) []*yaml.Node {
	if e.spread {
		if loop := templateLoop(templateOf(e.tokens), scope, depth+1); loop.read {
			return loop.items
		}
		return []*yaml.Node{{Kind: yaml.ScalarNode, Value: unreadValue}}
	}
	var items []*yaml.Node
	for _, text := range scalarChoices(e.tokens) {
		items = append(items, &yaml.Node{Kind: yaml.ScalarNode, Value: text})
	}
	return items
}

// dictItems is the items dict2items makes of a literal dict, {{ {'k': 'v', ...} | dict2items }}:
// a mapping of key and value per entry and text its value can be (scalarChoices); false for any
// other template, or a key that is no string literal.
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
		for _, text := range scalarChoices(entry[2:]) {
			items = append(items, &yaml.Node{Kind: yaml.MappingNode, Content: []*yaml.Node{
				{Kind: yaml.ScalarNode, Value: "key"},
				{Kind: yaml.ScalarNode, Value: entry[0].text},
				{Kind: yaml.ScalarNode, Value: "value"},
				{Kind: yaml.ScalarNode, Value: text},
			}})
		}
	}
	return items, true
}

// splitEntries is a list or dict literal's tokens (inside its brackets) split at each comma
// outside every bracket and brace, empty entries dropped.
func splitEntries(tokens []listToken) [][]listToken {
	var entries [][]listToken
	depth, start := 0, 0
	for i, t := range tokens {
		switch {
		case t.kind == '(' || t.kind == '[' || t.kind == 'o' && t.text == "{":
			depth++
		case t.kind == ')' || t.kind == ']' || t.kind == 'o' && t.text == "}":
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

// callsOf is the commands one command's words run, each with its first argument: one call per
// choice its words' templates make, read through the task's variables (vars, expandWords; split
// for a command line's), and per item of its loops when an argument names one (argumentWords).
func callsOf(words []string, vars map[string]string, items callItems, split bool) []commandCall {
	var calls []commandCall
	for _, row := range expandWords(words, vars, split) {
		row = fromCommand(row)
		if len(row) == 0 {
			continue
		}
		if holdsTooMany(row[0]) {
			calls = append(calls, commandCall{tooMany: true})
			continue
		}
		keys := commandKeys(row[0])
		for _, args := range items.argumentWords(row[1:], vars, split) {
			calls = append(calls, commandCallOf(keys, args))
		}
	}
	return calls
}

// fromCommand is a command's words from the command itself on: after a bare sudo, exec, env,
// VAR=value or an interpreter with a script.
func fromCommand(words []string) []string {
	for len(words) > 0 {
		head := path.Base(words[0])
		switch {
		case head == "sudo" || head == "exec" || head == "env" || strings.Contains(words[0], "=") && !strings.HasPrefix(words[0], "-"):
		case interpreters[head] && len(words) > 1 && !strings.HasPrefix(words[1], "-"):
		default:
			return words
		}
		words = words[1:]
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

// commandCallOf is the call of the command installed under keys with the arguments args: its
// first argument and every later flag are its verbs. An argument still a template once the
// task's variables and loop items are read (before any =) is a value, known only when the play
// runs, and so is an empty one.
func commandCallOf(keys, args []string) commandCall {
	c := commandCall{name: path.Base(keys[0]), keys: keys, tooMany: slices.ContainsFunc(args, holdsTooMany)}
	for i, w := range args {
		verb, _, _ := strings.Cut(w, "=")
		if verb != "" && !strings.Contains(verb, "{{") && (i == 0 || isFlag(w)) {
			c.verbs = append(c.verbs, verb)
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

// jinjaKeywords are the words after which a [ opens a list literal, not a subscript.
var jinjaKeywords = map[string]bool{"if": true, "else": true, "in": true, "and": true, "or": true, "not": true}

// listToken is one token of a template expression: a string literal ('s'), a name ('i'), a
// bracket or comma (the byte itself), or anything else ('o').
type listToken struct {
	kind byte
	text string
}

// jinjaElement is one element of a list: the tokens of its expression.
type jinjaElement struct {
	tokens []listToken
	// spread is a name that is a whole term of a sum ([cmd, 'x'] + flags): a list variable,
	// whose items join the list.
	spread bool
}

// jinjaArgvs is the argvs of an argv written as a template of Jinja list literals, joined with
// + or picked by a conditional: one argv for each choice its conditionals can make
// (jinjaAlternatives), each the elements of its list literals in order, each element a word
// (scalarChoices: a string literal's text, a name as {{name}}, those joined by ~, each branch of
// a conditional, any other expression as a template of its own); a name that is a whole term of
// the sum is a list variable, which lists (when not nil) reads: each list it can be is a choice
// of its own, its words in place of the name. Nil for anything else or anything it cannot read.
func jinjaArgvs(s string, lists func(name string) [][]string) [][]string {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, "{{") || !strings.HasSuffix(s, "}}") {
		return nil
	}
	tokens, ok := listTokens(s[2 : len(s)-2])
	if !ok {
		return nil
	}
	if !bracketsClose(tokens) {
		return nil
	}
	return alternativeWords(jinjaAlternatives(tokens), lists)
}

// alternativeWords is the words of each list of elements (elementWords), nil for no list.
func alternativeWords(alternatives [][]jinjaElement, lists func(name string) [][]string) [][]string {
	var argvs [][]string
	for _, elements := range alternatives {
		choices := [][]string{nil}
		for _, e := range elements {
			choices = joinWords(choices, elementWords(e, lists))
		}
		argvs = append(argvs, choices...)
	}
	return argvs
}

// elementWords is the choices of words an element of a list stands for: a spread list
// variable's words, one choice per list it can be (lists; none when it is not known), or each
// text its expression can be (scalarChoices).
func elementWords(e jinjaElement, lists func(name string) [][]string) [][]string {
	if e.spread {
		if lists != nil {
			if choices := lists(e.tokens[0].text); choices != nil {
				return choices
			}
		}
		return [][]string{nil}
	}
	var choices [][]string
	for _, text := range scalarChoices(e.tokens) {
		choices = append(choices, []string{text})
	}
	return choices
}

// maxVariableDepth bounds how many list variables one is read through, so one that names itself
// ends.
const maxVariableDepth = 4

// listVariableWords is the words of each list the variable name of a run's variables (scope)
// can be, nil when it is no list: a YAML list (one choice), or a template that is a list
// (templateListElements: {{ ['--yes'] if c else [] }}), one choice per list its conditionals can
// pick, itself read through further list variables.
func listVariableWords(scope runScope, name string, depth int) [][]string {
	if list := scope.lists[name]; list != nil {
		words := make([]string, 0, len(list.Content))
		for _, item := range list.Content {
			if item.Kind == yaml.ScalarNode {
				words = append(words, squeezeTemplates(item.Value))
			} else {
				words = append(words, unreadValue)
			}
		}
		return [][]string{words}
	}
	if depth >= maxVariableDepth {
		return nil
	}
	return alternativeWords(templateListElements(scope.exprs[name]), func(next string) [][]string {
		return listVariableWords(scope, next, depth+1)
	})
}

// templateListElements is the elements, in order, of each list a template can be
// (jinjaAlternatives) that opens with a list literal, a parenthesis, or a name a sum or a
// conditional follows; nil for any other expression or one whose brackets do not balance.
func templateListElements(expr string) [][]jinjaElement {
	if !strings.HasPrefix(expr, "{{") || !strings.HasSuffix(expr, "}}") {
		return nil
	}
	tokens, ok := listTokens(expr[2 : len(expr)-2])
	if !ok || !opensAList(tokens) || !bracketsClose(tokens) {
		return nil
	}
	return jinjaAlternatives(tokens)
}

// opensAList is whether an expression opens as a list templateListElements reads.
func opensAList(tokens []listToken) bool {
	if len(tokens) == 0 {
		return false
	}
	named := len(tokens) > 1 && tokens[0].kind == 'i' && (tokens[1].text == "+" || tokens[1].text == "if")
	return named || tokens[0].kind == '[' || tokens[0].kind == '('
}

// jinjaAlternatives is the list elements of each choice a balanced expression's conditionals
// can make: "x if c else y" is the choices of x and of y (conditionalBranches; the condition is
// no part of the list), "x + y" each choice of x joined to each of y, a parenthesised expression
// its inner expression's, and any other term the elements of every list literal inside it.
func jinjaAlternatives(tokens []listToken) [][]jinjaElement {
	branches, whole := conditionalBranches(tokens)
	var choices [][]jinjaElement
	for _, branch := range branches {
		choices = append(choices, sumAlternatives(branch)...)
	}
	if !whole {
		choices = append(choices, nil)
	}
	return choices
}

// sumAlternatives is the choices of a sum's terms (termAlternatives) joined.
func sumAlternatives(tokens []listToken) [][]jinjaElement {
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
		return [][]jinjaElement{{{tokens: term, spread: true}}}
	}
	if inner, ok := insideParentheses(term); ok {
		return jinjaAlternatives(inner)
	}
	return literalAlternatives(term)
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

// joinChoices is each of the choices a with each of b after it (joinLists).
func joinChoices(a, b [][]jinjaElement) [][]jinjaElement {
	mark := jinjaElement{tokens: []listToken{{kind: 's', text: tooManyMark}}}
	return joinLists(a, b, mark, func(e jinjaElement) string { return strconv.FormatBool(e.spread) + templateOf(e.tokens) })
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

// bracketsClose is whether each bracket of an expression closes the one last opened, and none is
// left open.
func bracketsClose(tokens []listToken) bool {
	var closers []byte
	for _, t := range tokens {
		switch t.kind {
		case '[':
			closers = append(closers, ']')
		case '(':
			closers = append(closers, ')')
		case ']', ')':
			if len(closers) == 0 || closers[len(closers)-1] != t.kind {
				return false
			}
			closers = closers[:len(closers)-1]
		}
	}
	return len(closers) == 0
}

// listLiterals is the tokens inside each list literal of a balanced expression, but for one
// inside another.
func listLiterals(tokens []listToken) [][]listToken {
	var literals [][]listToken
	prev := listToken{kind: 'o'}
	for i := 0; i < len(tokens); i++ {
		if tokens[i].kind == '[' && opensList(prev) {
			end := i + closingIndex(tokens[i:])
			literals = append(literals, tokens[i+1:end])
			i = end
		}
		prev = tokens[i]
	}
	return literals
}

// literalAlternatives is the elements of the list literals of a balanced expression, in order:
// one choice for each its elements' conditionals make between lists (entryAlternatives).
func literalAlternatives(tokens []listToken) [][]jinjaElement {
	alternatives := [][]jinjaElement{nil}
	for _, literal := range listLiterals(tokens) {
		for _, entry := range splitEntries(literal) {
			alternatives = joinChoices(alternatives, entryAlternatives(entry))
		}
	}
	return alternatives
}

// entryAlternatives is the elements one entry of a list literal stands for: the entry itself, or
// the elements of the list literals a branch of it holds, whose condition is no part of the
// list.
func entryAlternatives(entry []listToken) [][]jinjaElement {
	branches, whole := conditionalBranches(entry)
	if !slices.ContainsFunc(branches, func(b []listToken) bool { return len(listLiterals(b)) > 0 }) {
		return [][]jinjaElement{{{tokens: entry}}}
	}
	var choices [][]jinjaElement
	for _, branch := range branches {
		if len(listLiterals(branch)) == 0 {
			choices = append(choices, []jinjaElement{{tokens: branch}})
			continue
		}
		choices = append(choices, literalAlternatives(branch)...)
	}
	if !whole {
		choices = append(choices, nil)
	}
	return choices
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

// listTokens is a template expression's tokens, or false for an unterminated string.
func listTokens(s string) ([]listToken, bool) {
	var tokens []listToken
	for i := 0; i < len(s); {
		ch := s[i]
		switch {
		case isSpaceByte(ch) || ch == gapMark:
			i++
		case ch == '\'' || ch == '"':
			text, end, ok := stringLiteral(s, i)
			if !ok {
				return nil, false
			}
			tokens = append(tokens, listToken{kind: 's', text: strings.ReplaceAll(text, string(gapMark), " ")})
			i = end
		case isNameByte(ch):
			j := i
			for j < len(s) && isNameByte(s[j]) {
				j++
			}
			tokens = append(tokens, listToken{kind: 'i', text: s[i:j]})
			i = j
		case strings.IndexByte("[](),", ch) >= 0:
			tokens = append(tokens, listToken{kind: ch, text: s[i : i+1]})
			i++
		default:
			tokens = append(tokens, listToken{kind: 'o', text: s[i : i+1]})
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
// its test as written (checkTextResolved), or, over a loop the gate reads, its own or an
// include's of the run (taskItems), in its test with an item in place of the loop's variable
// (checkedTexts), so each item is a verb it checks.
func checksVerb(t uxTask, scope runScope, search fileSearch, verb string) bool {
	if t.module != modAssert && t.module != modFail || !namesPlay.MatchString(t.message()) {
		return false
	}
	items := taskItems(t, scope, search)
	return slices.ContainsFunc(items.checkedTexts(checkTextResolved(t, scope.vars), taskVars(t, scope.vars)), func(text string) bool {
		return containsWord(text, verb)
	})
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
