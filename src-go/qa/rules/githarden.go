package rules

import (
	"go/ast"
	"go/constant"
	"go/types"
	"slices"
	"strings"

	"golang.org/x/tools/go/analysis"
)

// gitxPkg owns every git src-go starts (commandOwners), and its command function is the one
// builder of a git command (Plan 00266 Phase A, "Git in a mounted checkout").
const gitxPkg = "internal/gitx"

// gitSeam is the function of gitxPkg that builds a git command under the hardening.
const gitSeam = "command"

const gitHardenFix = " (project_git_unhardened): a checkout a container mounts holds a .git/config the container can write, and a git built here reads it unhardened (its fsmonitor, hooks and ssh command run on the host); build it with gitx's command, under the hardening, and probe first with checkedRun for a verb that can start a filter, driver or helper"

// GitHarden confines the building of a git command to gitx's command.
var GitHarden = &analysis.Analyzer{
	Name: "project_git_unhardened",
	Doc: `project_git_unhardened flags every composite literal of internal/execx's Cmd whose Name is
the constant "git" (spelled out, or a constant of that value), except in the function command of
internal/gitx.

A checkout a ccy container mounts is the container's to write, .git/config and .git/hooks
included, and gitx runs git on the host in such checkouts: cc-project-dir, the teams flows, the
launcher's in-repo check, the shell prompt's fetch and run.bash's checkout gate. Git reads the
repository's own config, so a planted core.fsmonitor, core.hooksPath or core.sshCommand was a
program the host ran (Plan 00266 Phase A, class "host git runs a mounted checkout's own config").
gitx's command gives every git command-scope configuration (GIT_CONFIG_*) that outranks the
repository's value of each such key; its checkedRun first refuses a repository whose own config
names a filter, a diff or merge driver, a credential helper or another remote's upload-pack,
which no override can reach. The defect the rule exists for was gitx's own two builders (run and
ProjectHere); the sweep found the prompt fetch and the checkout gate's fetch.

Inside internal/gitx it also flags a verb that must run behind the config check (checkedVerbs:
those that can reach a filter of the checkout's naming, which no override reaches, and those
that reach a remote) given to g.run, or given to command by a function that never calls
g.checked; and git arguments it cannot read (a spread slice, a variable before the verb),
which could hide such a verb. The defect was review 2's S3: CommitAll's commit, which can run
a clean filter when it refreshes the index, ran through g.run past the check.

Inside internal/gitx it also requires the seam to set GIT_DIR, GIT_COMMON_DIR and
GIT_WORK_TREE, and a repo with a git directory to be made only by pinned, which must call
linkFreeGitDir (the bounded walk that refuses links, a commondir and alternates in the git
directory). The defect was review 4's B1': a .git directory with a commondir file, or with refs
and objects linked into another repository, took the host's add and commit there.

Inside internal/gitx it also flags, for every git built or run there (command, run, runIn,
checkedRun, checkedRunIn): a status or diff with no constant --ignore-submodules,
--ignore-submodules=all or =dirty (submoduleVerbs: such a verb starts a child git in each
populated submodule, which reads the submodule's own config, unchecked and unpinned, so its
filter ran on the host: review 5's B1, the shell prompt's status, and its sweep found CommitAll's
add); an add in a function that never calls noGitlinks (add takes no such flag); a verb that reaches a remote
(remoteVerbs) other than through command in a function that calls g.checkedRemote, the check
that refuses a remote URL that is a local path, file://, a remote helper or any transport but
https and ssh (review 5's B2: the prompt's fetch copied a host repository the checkout named by
path into the checkout); checkedRemote itself when it never calls checked; and arguments it
cannot read given to checkedRun or checkedRunIn.

Inside internal/gitx a login is flagged wherever it is spelled outside command: an assignment of
GIT_SSH_COMMAND, GIT_SSH or GIT_SSH_VARIANT, or a -c pair of core.sshCommand or a credential.*
key. command runs ssh only through the gate for the host's trusted remotes and names the host's
credential helpers only for those remotes; any of these would outrank the gate (owner, issue
#471 question 3: the prompt fetch set GIT_SSH_COMMAND after command, so its ssh keys reached any
remote the checkout named).

Inside internal/gitx a repository option (-C, --git-dir, --work-tree, ...) or variable (GIT_DIR=,
...) is flagged wherever it is spelled, except as a rev-parse query: an argument after a constant
rev-parse in a git call, or the exact option word as a constant of gitx's type revParseOperand,
whose values may be made a string only as such an argument (owner, issue #471 1a: in rev-parse
--git-dir the word asks where the repository is; before the verb it chooses one).

Test files are not judged: they build the command they expect a fake to see.

Not caught: a Cmd whose Name is set after it is built, or a git run under another name (a
path to it, a shell); a call to checked whose answer the function then ignores; which config
keys start a program (gitx's TestEveryGitRunsHardened and its real-git tests hold the
hardening list).

How to fix: command(dir, t, args...), run through g.runCmd, or g.run / g.checkedRun, with the
verb as a constant.`,
	Run:        perPass(runGitHarden),
	ResultType: noResultType,
}

func runGitHarden(pass *analysis.Pass) {
	inGitx := ownedBy(pass.Pkg.Path(), gitxPkg)
	for _, f := range pass.Files {
		if isTestFile(pass, f) {
			continue
		}
		for _, decl := range f.Decls {
			if inGitx && funcName(decl) == gitSeam {
				judgeGitPins(pass, decl)
				continue
			}
			if inGitx {
				judgeRepoMaking(pass, decl)
			}
			judgeGitCommands(pass, decl)
			if inGitx {
				judgeRepositoryChoice(pass, decl)
			}
			if inGitx && !slices.Contains(gitVerbSeams, funcName(decl)) {
				judgeGitVerbs(pass, decl)
				judgeGitReach(pass, decl)
			}
		}
	}
}

// gitPins are the variables the seam sets for every git it builds in a repository: git ranks
// them above core.worktree, core.bare, a .git file and a commondir file, which the checkout
// writes (Plan 00266 review 3, B1, and review 4, B1').
var gitPins = []string{"GIT_DIR=", "GIT_COMMON_DIR=", "GIT_WORK_TREE="}

// repoMaker is the one gitxPkg function that makes a repo with a git directory, and gitDirWalk
// the walk it must call first: a git directory whose refs or objects are links, or that holds a
// commondir or alternates, sends git to another repository past every pin (review 4, B1').
const (
	repoMaker  = "pinned"
	gitDirWalk = "linkFreeGitDir"
)

const repoMakerFix = " (project_git_unhardened): a .git directory whose refs, objects or HEAD are links, or that holds a commondir or alternates, sends add and commit to another repository past GIT_DIR; only gitx's pinned makes a repo with a git directory, and it walks that directory with linkFreeGitDir first"

// judgeRepoMaking reports a repo literal that names a gitDir outside repoMaker, and repoMaker
// when it never calls gitDirWalk.
func judgeRepoMaking(pass *analysis.Pass, decl ast.Decl) {
	name := funcName(decl)
	walks := false
	ast.Inspect(decl, func(n ast.Node) bool {
		switch node := n.(type) {
		case *ast.CallExpr:
			if gitxCallee(pass, node) == gitDirWalk {
				walks = true
			}
		case *ast.CompositeLit:
			if name != repoMaker && isGitxRepo(pass, node) && namesGitDir(node) {
				pass.Reportf(node.Pos(), "repo with a git directory made outside gitx.pinned%s", repoMakerFix)
			}
		}
		return true
	})
	if name == repoMaker && !walks {
		pass.Reportf(decl.Pos(), "gitx.pinned never walks the git directory%s", repoMakerFix)
	}
}

// isGitxRepo is whether lit is of the package's own type repo.
func isGitxRepo(pass *analysis.Pass, lit *ast.CompositeLit) bool {
	named, isNamedType := pass.TypesInfo.TypeOf(lit).(*types.Named)
	return isNamedType && named.Obj().Pkg() == pass.Pkg && named.Obj().Name() == "repo"
}

// namesGitDir is whether lit sets its gitDir field, or sets its fields by position.
func namesGitDir(lit *ast.CompositeLit) bool {
	for _, elt := range lit.Elts {
		kv, isKV := elt.(*ast.KeyValueExpr)
		if !isKV {
			return true
		}
		if key, isIdent := kv.Key.(*ast.Ident); isIdent && key.Name == "gitDir" {
			return true
		}
	}
	return false
}

// repositoryChoices are the environment variables, and the git options, that name another
// repository or work tree than the seam pinned; only the seam may say either.
var (
	repositoryEnv     = []string{"GIT_DIR=", "GIT_WORK_TREE=", "GIT_COMMON_DIR=", "GIT_INDEX_FILE=", "GIT_OBJECT_DIRECTORY=", "GIT_ALTERNATE_OBJECT_DIRECTORIES=", "GIT_NAMESPACE="}
	repositoryOptions = []string{"-C", "--git-dir", "--work-tree", "--bare", "--namespace"}
)

const gitPinFix = " (project_git_unhardened): the checkout's core.worktree, core.bare or a .git gitfile or link sends git's status, add and commit to any directory; only gitx's command names the repository, by GIT_DIR, GIT_COMMON_DIR and GIT_WORK_TREE from the directory the caller gave (repo.go), and every git it builds carries all three"

// judgeGitPins reports the seam when it never sets both repository pins.
func judgeGitPins(pass *analysis.Pass, decl ast.Decl) {
	found := map[string]bool{}
	ast.Inspect(decl, func(n ast.Node) bool {
		if e, isExpr := n.(ast.Expr); isExpr {
			if word, isConst := stringConst(pass, e); isConst {
				for _, pin := range gitPins {
					if strings.HasPrefix(word, pin) {
						found[pin] = true
					}
				}
			}
		}
		return true
	})
	for _, pin := range gitPins {
		if !found[pin] {
			pass.Reportf(decl.Pos(), "git command built without the %s pin%s", strings.TrimSuffix(pin, "="), gitPinFix)
		}
	}
}

// revParseOperandType is the gitxPkg string type of a word asked of rev-parse. A repository
// option spelled exactly (--git-dir, no value) is a query there, never git's own option, so a
// constant of this type is not judged a repository choice; the type's value reaches git only as
// an operand after rev-parse (owner, issue #471 1a).
const revParseOperandType = "revParseOperand"

const revParseFix = " (project_git_unhardened): a rev-parse query such as --git-dir is git's own repository option anywhere but after rev-parse; give it to git only as an argument after a constant rev-parse"

// judgeRepositoryChoice reports, in a gitxPkg function other than the seam, a string constant
// that names a repository variable or option, unless it is a rev-parse query (after a constant
// rev-parse in a git call, or an exact option word of type revParseOperandType); a
// revParseOperandType value made another type anywhere but there; and an assignment that
// replaces a Cmd's Dir, Env or Unset (which would drop the seam's pins) instead of appending to
// it.
func judgeRepositoryChoice(pass *analysis.Pass, decl ast.Decl) {
	queries := revParseOperands(pass, decl)
	ast.Inspect(decl, func(n ast.Node) bool {
		switch node := n.(type) {
		case *ast.BasicLit:
			word, isConst := stringConst(pass, node)
			query := queries[node] || (isRevParseOperand(pass, pass.TypesInfo.TypeOf(node)) && slices.Contains(repositoryOptions, word))
			if isConst && namesRepository(word) && !query {
				pass.Reportf(node.Pos(), "git repository named outside gitx.command (%q)%s", word, gitPinFix)
			}
			if isConst && namesLogin(word) {
				pass.Reportf(node.Pos(), "git login chosen outside gitx.command (%q)%s", word, gitLoginFix)
			}
		case *ast.CallExpr:
			if isRevParseOperandOut(pass, node) && !queries[node] {
				pass.Reportf(node.Pos(), "rev-parse operand given to git outside rev-parse%s", revParseFix)
			}
		case *ast.AssignStmt:
			judgeCmdAssign(pass, node)
		}
		return true
	})
}

// revParseOperands are the arguments that follow a constant rev-parse verb in decl's git calls.
func revParseOperands(pass *analysis.Pass, decl ast.Decl) map[ast.Node]bool {
	out := map[ast.Node]bool{}
	ast.Inspect(decl, func(n ast.Node) bool {
		call, isCall := n.(*ast.CallExpr)
		if !isCall || !slices.Contains(gitReachers, gitxCallee(pass, call)) {
			return true
		}
		at, readable := gitVerbAt(pass, call, gitArgsAfter[gitSeam])
		if !readable || at < 0 {
			return true
		}
		if verb, isConst := stringConst(pass, call.Args[at]); !isConst || verb != "rev-parse" {
			return true
		}
		for _, arg := range call.Args[at+1:] {
			out[ast.Unparen(arg)] = true
		}
		return true
	})
	return out
}

// isRevParseOperand is whether t is gitxPkg's revParseOperandType.
func isRevParseOperand(pass *analysis.Pass, t types.Type) bool {
	named, isNamedType := t.(*types.Named)
	return isNamedType && named.Obj().Pkg() == pass.Pkg && named.Obj().Name() == revParseOperandType
}

// isRevParseOperandOut is whether call converts a revParseOperandType value to another type.
func isRevParseOperandOut(pass *analysis.Pass, call *ast.CallExpr) bool {
	fun, found := pass.TypesInfo.Types[call.Fun]
	if !found || !fun.IsType() || len(call.Args) != 1 || isRevParseOperand(pass, fun.Type) {
		return false
	}
	return isRevParseOperand(pass, pass.TypesInfo.TypeOf(call.Args[0]))
}

// loginEnv and loginConfig are the environment assignments and the -c pairs that choose the ssh
// command or the credential helpers a git uses; each would outrank gitx's gate for the host's
// trusted remotes (trusted.go), so only the seam may say them (Plan 00266 review 5, owner
// question 3: the prompt fetch's GIT_SSH_COMMAND outranked core.sshCommand).
var (
	loginEnv    = []string{"GIT_SSH_COMMAND=", "GIT_SSH=", "GIT_SSH_VARIANT="}
	loginConfig = []string{"core.sshcommand=", "credential."}
)

const gitLoginFix = " (project_git_unhardened): the checkout's config names the remote a fetch reaches, so the host's logins go only through gitx's gate for the host's trusted remotes, which command builds as core.sshCommand and URL-scoped credential helpers; an ssh command or helper chosen anywhere else outranks the gate and takes the logins to any repository they can read; pass the ssh command as the trust's ssh and let command gate it"

// namesLogin is whether word assigns a login variable or is a -c pair naming a login key.
func namesLogin(word string) bool {
	for _, prefix := range loginEnv {
		if strings.HasPrefix(word, prefix) {
			return true
		}
	}
	lower := strings.ToLower(word)
	for _, prefix := range loginConfig {
		if strings.HasPrefix(lower, prefix) && strings.Contains(word, "=") {
			return true
		}
	}
	return false
}

// namesRepository is whether word is a repository variable's assignment or a repository option.
func namesRepository(word string) bool {
	for _, prefix := range repositoryEnv {
		if strings.HasPrefix(word, prefix) {
			return true
		}
	}
	for _, opt := range repositoryOptions {
		if word == opt || strings.HasPrefix(word, opt+"=") {
			return true
		}
	}
	return false
}

// judgeCmdAssign reports an assignment to an execx.Cmd's Dir, or one to its Env or Unset that
// is not an append to the same field.
func judgeCmdAssign(pass *analysis.Pass, assign *ast.AssignStmt) {
	for i, lhs := range assign.Lhs {
		sel, isSel := lhs.(*ast.SelectorExpr)
		if !isSel || !isExecxCmd(derefType(pass.TypesInfo.TypeOf(sel.X))) {
			continue
		}
		field := sel.Sel.Name
		if field != "Dir" && field != "Env" && field != "Unset" {
			continue
		}
		if field != "Dir" && i < len(assign.Rhs) && appendsTo(pass, assign.Rhs[i], sel) {
			continue
		}
		pass.Reportf(assign.Pos(), "git command's %s replaced after gitx.command built it%s", field, gitPinFix)
	}
}

// appendsTo is whether e is append(<same field as sel>, ...).
func appendsTo(pass *analysis.Pass, e ast.Expr, sel *ast.SelectorExpr) bool {
	call, isCall := e.(*ast.CallExpr)
	if !isCall || len(call.Args) == 0 {
		return false
	}
	if id, isIdent := call.Fun.(*ast.Ident); !isIdent || id.Name != "append" {
		return false
	}
	first, isSel := call.Args[0].(*ast.SelectorExpr)
	if !isSel || first.Sel.Name != sel.Sel.Name {
		return false
	}
	a, aok := first.X.(*ast.Ident)
	b, bok := sel.X.(*ast.Ident)
	return aok && bok && pass.TypesInfo.Uses[a] == pass.TypesInfo.Uses[b] && pass.TypesInfo.Uses[a] != nil
}

// derefType is t, or what t points at.
func derefType(t types.Type) types.Type {
	if p, isPtr := t.(*types.Pointer); isPtr {
		return p.Elem()
	}
	return t
}

// checkedVerbs are the git verbs that must run behind gitx's config check (checkedRun, or
// checked before command): those that can reach a program whose name the checkout chooses (a
// filter, through the index or a checkout of files), which no override reaches, and those
// that reach a remote, whose ssh command and credential helpers are the host's only once
// checked has read which they are (Plan 00266 review 2, S3).
var checkedVerbs = []string{
	"add", "am", "apply", "checkout", "cherry-pick", "clone", "commit", "diff", "fetch",
	"ls-remote", "merge", "mv", "pull", "push", "rebase", "reset", "restore", "revert", "rm",
	"stash", "status", "submodule", "switch", "worktree",
}

// gitVerbSeams are gitx's runners, which pass on arguments they were given; their callers are
// judged.
var gitVerbSeams = []string{gitSeam, "Git.run", "Git.runIn", "Git.checkedRun", "Git.checkedRunIn"}

// gitArgsAfter is how many arguments of each gitx builder come before git's own.
var gitArgsAfter = map[string]int{gitSeam: 2, "run": 2, "runIn": 2}

// judgeGitVerbs reports, in a gitxPkg function, a git verb of checkedVerbs run through run, or
// built through command by a function that does not call checked; and git arguments it cannot
// read (a spread slice, a variable before the verb), which could hide such a verb.
func judgeGitVerbs(pass *analysis.Pass, decl ast.Decl) {
	callsChecked := false
	var builds []*ast.CallExpr
	ast.Inspect(decl, func(n ast.Node) bool {
		call, isCall := n.(*ast.CallExpr)
		if !isCall {
			return true
		}
		switch gitxCallee(pass, call) {
		case "checked", remoteCheck:
			callsChecked = true
		case gitSeam, "run", "runIn":
			builds = append(builds, call)
		}
		return true
	})
	for _, call := range builds {
		name := gitxCallee(pass, call)
		verb, readable := gitVerb(pass, call, gitArgsAfter[name])
		switch {
		case !readable:
			pass.Reportf(call.Pos(), "git arguments this rule cannot read%s", gitVerbFix)
		case !slices.Contains(checkedVerbs, verb):
		case name == "run" || name == "runIn" || !callsChecked:
			pass.Reportf(call.Pos(), "git %s run past the config check%s", verb, gitVerbFix)
		}
	}
}

const gitVerbFix = " (project_git_unhardened): a verb that can start a filter of the checkout's naming, or that reaches a remote, runs through g.checkedRun (or g.checked, then command), so the checkout's own config is refused first and only the host's credential helpers and ssh command are used; give the verb as a constant, never through a slice or variable"

// submoduleVerbs start a child git in each populated submodule unless told to ignore its work
// tree; the child reads the submodule's own config, which no check saw and no pin reaches (Plan
// 00266 review 5, B1). ignoreSubmoduleFlags are the words that stop it (git's bare
// --ignore-submodules is all).
// gitlinkVerbs take no such flag (add refreshes every gitlink of the index by a child status), so
// a function running one must first call gitlinkCheck, which refuses an index holding a gitlink.
var (
	submoduleVerbs       = []string{"status", "diff", "diff-files", "diff-index"}
	ignoreSubmoduleFlags = []string{"--ignore-submodules", "--ignore-submodules=all", "--ignore-submodules=dirty"}
	gitlinkVerbs         = []string{"add"}
)

const gitlinkCheck = "noGitlinks"

// remoteVerbs reach a remote whose URL the checkout's config names, and remoteCheck is the gitx
// function that refuses one the host must not fetch from (review 5, B2).
var remoteVerbs = []string{"clone", "fetch", "ls-remote", "pull", "push"}

const remoteCheck = "checkedRemote"

// gitReachers are the gitx functions that build or run a git; checkedRunners are those of them
// the older verb judge does not read.
var (
	gitReachers    = []string{gitSeam, "run", "runIn", "checkedRun", "checkedRunIn"}
	checkedRunners = []string{"checkedRun", "checkedRunIn"}
)

const (
	gitSubmoduleFix = " (project_git_unhardened): status and diff start a child git in every populated submodule, which reads that submodule's own config (unchecked, unpinned), so a filter it names runs on the host; pass --ignore-submodules=dirty (or =all) as a constant"
	gitlinkFix      = " (project_git_unhardened): add refreshes every gitlink of the index by starting a child git in that submodule, which reads the submodule's own config (unchecked, unpinned), and add takes no --ignore-submodules; call gitx's noGitlinks first, in the same function"
	gitRemoteFix    = " (project_git_unhardened): the checkout's config names the remote, and a local path or file:// URL copies another of the host's repositories into the checkout; build the git with command after g.checkedRemote, which refuses every remote but https and ssh"
)

// judgeGitReach reports, in a gitxPkg function, a status or diff without an ignore-submodules
// flag, an add with no noGitlinks first, a remote verb not built by command after checkedRemote, checkedRemote when it never
// calls checked, and unreadable arguments given to the checked runners.
func judgeGitReach(pass *analysis.Pass, decl ast.Decl) {
	callsRemoteCheck, callsChecked, callsGitlinkCheck := false, false, false
	var reaches []*ast.CallExpr
	ast.Inspect(decl, func(n ast.Node) bool {
		call, isCall := n.(*ast.CallExpr)
		if !isCall {
			return true
		}
		switch name := gitxCallee(pass, call); {
		case name == remoteCheck:
			callsRemoteCheck = true
		case name == "checked":
			callsChecked = true
		case name == gitlinkCheck:
			callsGitlinkCheck = true
		case slices.Contains(gitReachers, name):
			reaches = append(reaches, call)
		}
		return true
	})
	if funcName(decl) == "Git."+remoteCheck && !callsChecked {
		pass.Reportf(decl.Pos(), "gitx.checkedRemote never calls checked%s", gitRemoteFix)
	}
	for _, call := range reaches {
		name := gitxCallee(pass, call)
		verb, readable := gitVerb(pass, call, gitArgsAfter[gitSeam])
		switch {
		case !readable:
			if slices.Contains(checkedRunners, name) {
				pass.Reportf(call.Pos(), "git arguments this rule cannot read%s", gitVerbFix)
			}
		case slices.Contains(submoduleVerbs, verb) && !constArgIn(pass, call, ignoreSubmoduleFlags):
			pass.Reportf(call.Pos(), "git %s recurses into submodules%s", verb, gitSubmoduleFix)
		case slices.Contains(gitlinkVerbs, verb) && !callsGitlinkCheck:
			pass.Reportf(call.Pos(), "git %s recurses into submodules%s", verb, gitlinkFix)
		case slices.Contains(remoteVerbs, verb) && (name != gitSeam || !callsRemoteCheck):
			pass.Reportf(call.Pos(), "git %s reaches a remote with no transport check%s", verb, gitRemoteFix)
		}
	}
}

// constArgIn is whether one argument of call is a string constant in words.
func constArgIn(pass *analysis.Pass, call *ast.CallExpr, words []string) bool {
	for _, arg := range call.Args {
		if word, isConst := stringConst(pass, arg); isConst && slices.Contains(words, word) {
			return true
		}
	}
	return false
}

// gitxCallee is the name of the gitxPkg function or method call calls ("command", "run",
// "checked", ...), or "" for any other.
func gitxCallee(pass *analysis.Pass, call *ast.CallExpr) string {
	var id *ast.Ident
	switch fun := call.Fun.(type) {
	case *ast.Ident:
		id = fun
	case *ast.SelectorExpr:
		id = fun.Sel
	default:
		return ""
	}
	fn, isFunc := pass.TypesInfo.Uses[id].(*types.Func)
	if !isFunc || fn.Pkg() != pass.Pkg {
		return ""
	}
	return fn.Name()
}

// gitVerb is the first git argument of call (after skip leading ones) that is no option and no
// -c pair's value; readable is false when an argument before it, or the verb itself, is not a
// string constant, or the arguments are a spread slice.
func gitVerb(pass *analysis.Pass, call *ast.CallExpr, skip int) (verb string, readable bool) {
	at, readable := gitVerbAt(pass, call, skip)
	if at < 0 {
		return "", readable
	}
	return stringConst(pass, call.Args[at])
}

// gitVerbAt is the index in call's arguments of the verb gitVerb reads, or -1 for none (and for
// arguments it cannot read, readable false).
func gitVerbAt(pass *analysis.Pass, call *ast.CallExpr, skip int) (at int, readable bool) {
	if call.Ellipsis.IsValid() {
		return -1, false
	}
	pairValue := false
	for i := min(skip, len(call.Args)); i < len(call.Args); i++ {
		tv, found := pass.TypesInfo.Types[call.Args[i]]
		if !found || tv.Value == nil || tv.Value.Kind() != constant.String {
			return -1, false
		}
		word := constant.StringVal(tv.Value)
		switch {
		case pairValue:
			pairValue = false
		case word == "-c":
			pairValue = true
		case !strings.HasPrefix(word, "-"):
			return i, true
		}
	}
	return -1, true
}

// judgeGitCommands reports each execx.Cmd literal in decl whose Name is "git".
func judgeGitCommands(pass *analysis.Pass, decl ast.Decl) {
	ast.Inspect(decl, func(n ast.Node) bool {
		lit, isLit := n.(*ast.CompositeLit)
		if !isLit || !isExecxCmd(pass.TypesInfo.TypeOf(lit)) {
			return true
		}
		for _, elt := range lit.Elts {
			kv, isKV := elt.(*ast.KeyValueExpr)
			if !isKV {
				continue
			}
			if key, isIdent := kv.Key.(*ast.Ident); isIdent && key.Name == "Name" && isGitName(pass, kv.Value) {
				pass.Reportf(lit.Pos(), "git command built outside gitx.command%s", gitHardenFix)
			}
		}
		return true
	})
}

// isExecxCmd is whether t is internal/execx's Cmd.
func isExecxCmd(t types.Type) bool {
	named, isNamedType := t.(*types.Named)
	if !isNamedType || named.Obj().Pkg() == nil {
		return false
	}
	return named.Obj().Name() == "Cmd" && ownedBy(named.Obj().Pkg().Path(), execxPkg)
}

// isGitName is whether e is a constant whose value is "git".
func isGitName(pass *analysis.Pass, e ast.Expr) bool {
	tv, found := pass.TypesInfo.Types[e]
	return found && tv.Value != nil && tv.Value.Kind() == constant.String && constant.StringVal(tv.Value) == "git"
}
