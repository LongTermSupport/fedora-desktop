package gitdirectory

import (
	"math"
	"path"
	"slices"
	"strconv"
	"strings"

	"mvdan.cc/sh/v3/syntax"
)

// runner is a program that runs the command after its own options: which of them take a value, and
// how many words of its own come before the command.
type runner struct {
	valued   []string
	operands int
}

var runners = map[string]runner{
	"sudo":    {valued: []string{"-u", "-g", "-h", "-p", "-C", "-r", "-t", "-U", "-D", "-R", "-T", "--user", "--group", "--chdir"}},
	"env":     {valued: []string{"-u", "-C", "--unset", "--chdir"}},
	"timeout": {valued: []string{"-k", "-s", "--kill-after", "--signal"}, operands: 1},
	"command": {},
	"exec":    {valued: []string{"-a"}},
	"nice":    {valued: []string{"-n"}},
	"ionice":  {valued: []string{"-c", "-n"}},
	"runuser": {valued: []string{"-u", "-g", "-G"}},
	"nohup":   {},
	"setsid":  {},
	"stdbuf":  {valued: []string{"-i", "-o", "-e"}},
	"xargs":   {valued: []string{"-a", "-d", "-E", "-I", "-L", "-n", "-P", "-s"}},
}

// verbs are the git commands a list is taken to hold: a list that starts with the word git may also
// be a list of packages.
var verbs = []string{
	"add", "am", "apply", "archive", "bisect", "blame", "branch", "bundle", "cat-file", "check-attr", "check-ignore",
	"checkout", "checkout-index", "cherry", "cherry-pick", "clean", "clone", "commit", "commit-tree", "config",
	"count-objects", "describe", "diff", "diff-files", "diff-index", "diff-tree", "fast-export", "fast-import", "fetch",
	"filter-branch", "for-each-ref", "format-patch", "fsck", "gc", "grep", "hash-object", "init", "lfs", "log",
	"ls-files", "ls-remote", "ls-tree", "maintenance", "merge", "merge-base", "mv", "name-rev", "notes", "pack-refs",
	"prune", "pull", "push", "range-diff", "read-tree", "rebase", "reflog", "remote", "repack", "replace", "reset",
	"restore", "rev-list", "rev-parse", "revert", "rm", "shortlog", "show", "show-branch", "show-ref", "sparse-checkout",
	"stash", "status", "submodule", "switch", "symbolic-ref", "tag", "update-index", "update-ref", "verify-commit",
	"verify-tag", "whatchanged", "worktree", "write-tree",
}

// gitVariables are the names a script gives git's own path.
var gitVariables = []string{"${git}", "${git_bin}", "${git_cmd}"}

func isGit(word string) bool {
	return word == "git" || strings.HasSuffix(word, "/git") || slices.Contains(gitVariables, strings.ToLower(word))
}

// commandAt is where the command that runs in the end stands, behind the programs that run it; past
// the last word when there is none.
func commandAt(words []string) int {
	at := 0
	for at < len(words) {
		if isAssignment(words[at]) {
			at++
			continue
		}
		name := path.Base(words[at])
		if name == "find" {
			return at + 1 + handedByFind(words[at+1:])
		}
		run, ok := runners[name]
		if !ok {
			return at
		}
		at++
		for at < len(words) && strings.HasPrefix(words[at], "-") {
			if name == "command" && (words[at] == "-v" || words[at] == "-V") {
				return len(words)
			}
			if run.takesNext(words[at]) {
				at++
			}
			at++
		}
		at += run.operands
	}
	return at
}

// takesNext is whether an option's value is the word after it: -u alice, or joined as in -Hu alice,
// but not -ualice.
func (r runner) takesNext(option string) bool {
	if slices.Contains(r.valued, option) || strings.HasPrefix(option, "--") {
		return slices.Contains(r.valued, option)
	}
	at := strings.IndexFunc(option[1:], func(letter rune) bool { return slices.Contains(r.valued, "-"+string(letter)) })
	return at >= 0 && at == len(option)-2
}

// handedByFind is where find's words name the command it runs, or their number.
func handedByFind(words []string) int {
	at := slices.IndexFunc(words, func(word string) bool {
		return slices.Contains([]string{"-exec", "-execdir", "-ok", "-okdir"}, word)
	})
	if at < 0 {
		return len(words)
	}
	return at + 1
}

func isAssignment(word string) bool {
	name, _, ok := strings.Cut(word, "=")
	return ok && syntax.ValidName(name)
}

func isNumber(word string) bool {
	_, err := strconv.Atoi(word)
	return err == nil
}

// setting is what a call does to the variables of the command behind it.
type setting struct {
	names   []string // set, to something
	taken   []string // taken away, or set to nothing
	dropped bool     // everything set around the call is kept from the command
}

func (s *setting) set(name, value string) {
	if value == "" {
		s.take(name)
		return
	}
	s.names = append(s.names, name)
}

func (s *setting) take(name string) {
	s.names = slices.DeleteFunc(s.names, func(set string) bool { return set == name })
	s.taken = append(s.taken, name)
}

func (s *setting) drop() { s.names, s.dropped = nil, true }

// names a repository, or bounds git, by itself or by what is exported where it stands.
func (s *setting) bounded(exported spans, at uint) bool {
	return slices.ContainsFunc(s.names, bounds) || !s.dropped && exported.cover(at, s.taken)
}

// given is the setting a call makes for the command behind the words before it.
func given(call *syntax.CallExpr, before []string) setting {
	var s setting
	for _, assign := range call.Assigns {
		if assign.Name != nil {
			s.set(assign.Name.Value, valueOf(assign))
		}
	}
	for i, word := range before {
		if drops(word, before[i+1:]) {
			s.drop()
		}
		if path.Base(word) == "env" {
			s.env(before[i+1:])
		}
		if name, value, ok := strings.Cut(word, "="); ok && isAssignment(word) {
			s.set(name, value)
		}
	}
	return s
}

func valueOf(assign *syntax.Assign) string {
	if assign.Value == nil {
		return ""
	}
	return text(assign.Value)
}

// env reads env's own options: a clean start (-i), and the variables it takes away (-u NAME).
func (s *setting) env(options []string) {
	for i := 0; i < len(options); i++ {
		word := options[i]
		name, unset := strings.CutPrefix(word, "--unset")
		switch {
		case !strings.HasPrefix(word, "-"):
			return
		case word == "-" || word == "--ignore-environment":
			s.drop()
			continue
		case unset:
			name = strings.TrimPrefix(name, "=")
		case strings.HasPrefix(word, "--"):
			if word == "--chdir" {
				i++
			}
			continue
		default:
			letters, joined, found := strings.Cut(word[1:], "u")
			if strings.Contains(letters, "i") {
				s.drop()
			}
			if !found {
				if word == "-C" {
					i++
				}
				continue
			}
			name = joined
		}
		if name == "" && i+1 < len(options) {
			i++
			name = options[i]
		}
		s.take(name)
	}
}

// drops is whether a program starts its command with an environment of its own: sudo unless told to
// keep it, su and runuser for a login shell.
func drops(program string, options []string) bool {
	if path.Base(program) == "sudo" {
		return !slices.ContainsFunc(options, func(word string) bool {
			return word == "-E" || strings.HasPrefix(word, "--preserve-env")
		})
	}
	return asUser(program) && slices.ContainsFunc(options, func(word string) bool {
		return word == "-" || word == "-l" || word == "--login"
	})
}

// handedTo is where a helper is given a git command with a directory to run, or -1.
func handedTo(words []string) int {
	if len(words) == 0 || words[0] == "echo" || words[0] == "printf" {
		return -1
	}
	return slices.IndexFunc(words[:len(words)-1], isGitWithDirectory(words))
}

func isGitWithDirectory(words []string) func(string) bool {
	at := -1
	return func(word string) bool {
		at++
		return isGit(word) && words[at+1] == "-C"
	}
}

// shellCommand is the text a call gives a shell as its command (bash -c TEXT, su USER -c TEXT, eval
// TEXT), and the words before it.
func shellCommand(words []string) (script string, before []string, ok bool) {
	if len(words) > 1 && words[0] == "eval" {
		return strings.Join(words[1:], " "), nil, true
	}
	if at := slices.IndexFunc(words, asUser); at >= 0 {
		if c := slices.Index(words[at:], "-c"); c >= 0 && at+c+1 < len(words) {
			return words[at+c+1], words[:at+c], true
		}
	}
	at := commandAt(words)
	if at >= len(words) || !slices.Contains([]string{"bash", "sh"}, path.Base(words[at])) {
		return "", nil, false
	}
	command := false
	for at++; at < len(words); at++ {
		word := words[at]
		if !strings.HasPrefix(word, "-") && !strings.HasPrefix(word, "+") {
			return word, words[:at], command
		}
		if strings.HasPrefix(word, "--") {
			continue
		}
		command = command || strings.Contains(word, "c")
		if strings.ContainsAny(word, "oO") {
			at++
		}
	}
	return "", nil, false
}

// asUser is whether a program runs a shell as another user, its command after -c.
func asUser(word string) bool { return slices.Contains([]string{"su", "runuser"}, path.Base(word)) }

// functions are the functions of a script, in source order, an inner one after its outer; and the
// places where the script changes directory.
type functions struct {
	all []*syntax.FuncDecl
	cds []uint
}

// moves is whether the function a place is in, or the script outside every function, changes directory.
func (f functions) moves(at uint) bool {
	return slices.ContainsFunc(f.cds, func(cd uint) bool { return f.around(cd) == f.around(at) })
}

func functionsIn(file *syntax.File) functions {
	var f functions
	syntax.Walk(file, func(node syntax.Node) bool {
		switch node := node.(type) {
		case *syntax.FuncDecl:
			f.all = append(f.all, node)
		case *syntax.CallExpr:
			if isMove(node) {
				f.cds = append(f.cds, node.Pos().Offset())
			}
		}
		return true
	})
	return f
}

// around is the innermost function a place is in, or nil.
func (f functions) around(at uint) *syntax.FuncDecl {
	for _, fn := range slices.Backward(f.all) {
		if fn.Pos().Offset() <= at && at < fn.End().Offset() {
			return fn
		}
	}
	return nil
}

// here is whether a place is in a function that means the person's own checkout.
func (f functions) here(at uint) bool {
	fn := f.around(at)
	return fn != nil && slices.Contains(HereFunctions, fn.Name.Value)
}

// cleared is whether a directory was made or checked for a place: before it in the same function, or
// outside every function, where a function defined before it may still run after it.
func (f functions) cleared(made []uint, at uint) bool {
	own := f.around(at)
	return slices.ContainsFunc(made, func(where uint) bool {
		return f.around(where) == own && where < at || own != nil && f.around(where) == nil
	})
}

// span is a stretch of a script in which an exported variable holds.
type span struct {
	name     string
	from, to uint
}

type spans []span

// cover is whether a variable is exported at a place, one of those taken away there aside.
func (s spans) cover(at uint, taken []string) bool {
	return slices.ContainsFunc(s, func(one span) bool {
		return one.from <= at && at < one.to && !slices.Contains(taken, one.name)
	})
}

// exports are the stretches in which GIT_DIR or GIT_CEILING_DIRECTORIES is exported: from the export
// to the end of the list of commands it stands in. A name the script unsets or empties anywhere has
// none.
func exports(file *syntax.File) spans {
	var all spans
	unset := map[string]bool{}
	empties := func(assigns []*syntax.Assign) {
		for _, assign := range assigns {
			if assign.Name != nil && !assign.Naked && valueOf(assign) == "" {
				unset[assign.Name.Value] = true
			}
		}
	}
	syntax.Walk(file, func(node syntax.Node) bool {
		switch node := node.(type) {
		case *syntax.File:
			all = append(all, exportsIn(node.Stmts, math.MaxUint32)...)
		case *syntax.Block:
			all = append(all, exportsIn(node.Stmts, node.End().Offset())...)
		case *syntax.Subshell:
			all = append(all, exportsIn(node.Stmts, node.End().Offset())...)
		case *syntax.CmdSubst:
			all = append(all, exportsIn(node.Stmts, node.End().Offset())...)
		case *syntax.IfClause:
			all = append(all, exportsIn(node.Then, endOf(node.Then))...)
		case *syntax.ForClause:
			all = append(all, exportsIn(node.Do, endOf(node.Do))...)
		case *syntax.WhileClause:
			all = append(all, exportsIn(node.Do, endOf(node.Do))...)
		case *syntax.CaseItem:
			all = append(all, exportsIn(node.Stmts, endOf(node.Stmts))...)
		case *syntax.DeclClause:
			empties(node.Args)
		case *syntax.CallExpr:
			if len(node.Args) == 0 {
				empties(node.Assigns)
			}
			if words := texts(node.Args); len(words) > 1 && words[0] == "unset" {
				for _, word := range words[1:] {
					unset[word] = true
				}
			}
		}
		return true
	})
	return slices.DeleteFunc(all, func(one span) bool { return unset[one.name] })
}

// endOf is where a list of commands ends.
func endOf(list []*syntax.Stmt) uint {
	if len(list) == 0 {
		return 0
	}
	return list[len(list)-1].End().Offset()
}

// exportsIn are the exports that stand in one list of commands, each up to the list's end, or, joined
// to others with &&, up to the end of those.
func exportsIn(list []*syntax.Stmt, end uint) spans {
	var all spans
	for _, stmt := range list {
		all = append(all, exportOf(stmt, end)...)
	}
	return all
}

func exportOf(stmt *syntax.Stmt, end uint) spans {
	if both, ok := stmt.Cmd.(*syntax.BinaryCmd); ok && both.Op == syntax.AndStmt {
		return append(exportOf(both.X, stmt.End().Offset()), exportOf(both.Y, stmt.End().Offset())...)
	}
	decl, ok := stmt.Cmd.(*syntax.DeclClause)
	if !ok || decl.Variant.Value != "export" {
		return nil
	}
	var all spans
	for _, arg := range decl.Args {
		if arg.Name != nil && valueOf(arg) != "" && bounds(arg.Name.Value) {
			all = append(all, span{name: arg.Name.Value, from: stmt.End().Offset(), to: end})
		}
	}
	return all
}
