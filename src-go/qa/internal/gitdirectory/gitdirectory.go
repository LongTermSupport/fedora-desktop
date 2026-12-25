// Package gitdirectory judges, over parsed bash, whether a git command names the repository it means
// (Defence Before Fix; CLAUDE/QA.md, "play-git-directory-unchecked"; issue #792).
//
// A git command is clean when one of these holds:
//
//   - it names the repository: --git-dir, or GIT_DIR before it;
//   - git may not leave the directory: GIT_CEILING_DIRECTORIES before it;
//   - either variable was exported earlier in the same list of commands or in one around it;
//   - it asks no repository: init, clone, --version, help, ls-remote with an address, and config with
//     --global, --system or --file;
//   - it is the check itself: rev-parse --show-prefix or --show-toplevel;
//   - its directory was given by a check (checked_top), or made by the same script (init, clone or
//     worktree add on the same words), earlier in the same function or outside every function;
//   - it names no directory and stands in a function of HereFunctions, or is run by one, and the
//     function it is written in never changes directory: those names say that the repository around
//     the caller's directory is the one meant;
//   - it hands on its caller's words, git "$@": the function it stands in is then a git command
//     itself, judged wherever the script calls it.
//
// A git command is found where it runs (position.go): as the command, behind the programs that run
// another one, in a shell's -c text, and through an array or a function that holds it.
package gitdirectory

import (
	"slices"
	"strings"

	"mvdan.cc/sh/v3/syntax"
)

// HereFunctions are the names of the shell functions whose git asks the checkout the person stands
// in: as plain git, through the account routing of the git function, and as a named account, whose
// first word is the account.
var HereFunctions = []string{"git_here", "git_here_routed", hereAs}

const hereAs = "git_here_as"

// handedOn is the word of a wrapper that gives git its caller's words.
const handedOn = "${@}"

// checkFunctions give a directory they checked.
var checkFunctions = []string{"checked_top"}

// needsNoRepository are the verbs that read no repository.
var needsNoRepository = []string{"init", "clone", "help", "version"}

// showPrefix asks where a directory lies in its checkout: nothing, for the top.
const showPrefix = "--show-prefix"

// questions are the words of a command that asks for the check itself.
var questions = []string{showPrefix, "--show-toplevel", "--version", "--help", "--exec-path"}

// Finding is one git command whose directory nobody checked: the one its -C names, or "".
type Finding struct {
	Line      int
	Verb      string
	Directory string
}

// Judge reports the unchecked git commands of a parsed script, in source order.
func Judge(file *syntax.File) []Finding {
	r := newReader(file)
	made := r.directories(file)
	exported := exports(file)
	var found []Finding
	r.eachCommand(file, func(node syntax.Node, git command) {
		at := node.Pos().Offset()
		named := r.funcs.here(at)
		moves := r.funcs.moves(at)
		git.here = (git.here || named) && !moves
		git.leaves = named && moves
		if git.clean() || !git.dropped && exported.cover(at) || r.funcs.cleared(made[git.directory], at) {
			return
		}
		found = append(found, Finding{Line: int(node.Pos().Line()), Verb: git.verb, Directory: git.directory})
	})
	syntax.Walk(file, func(node syntax.Node) bool {
		if call, ok := node.(*syntax.CallExpr); ok {
			for _, inner := range judgeInner(call, exported.cover(call.Pos().Offset())) {
				inner.Line = int(call.Pos().Line())
				found = append(found, inner)
			}
		}
		return true
	})
	slices.SortStableFunc(found, func(a, b Finding) int { return a.Line - b.Line })
	return found
}

// judgeInner judges the text a call gives a shell as its command, unless a variable set for the
// call, or exported around it, reaches that shell and says which repository is meant.
func judgeInner(call *syntax.CallExpr, exported bool) []Finding {
	words := texts(call.Args)
	script, before, ok := shellCommand(words)
	if !ok {
		return nil
	}
	names, dropped := given(call, before)
	if exported && !dropped || slices.ContainsFunc(names, bounds) {
		return nil
	}
	file, err := syntax.NewParser(syntax.Variant(syntax.LangBash)).Parse(strings.NewReader(script), "")
	if err != nil {
		if strings.Contains(script, "git ") {
			return []Finding{{Verb: "(in a command that cannot be parsed)"}}
		}
		return nil
	}
	return Judge(file)
}

// Asked is every directory a script asks git for its place in, "" for the one it runs in.
func Asked(file *syntax.File) []string {
	var out []string
	newReader(file).eachCommand(file, func(_ syntax.Node, git command) {
		if slices.Contains(git.rest, showPrefix) {
			out = append(out, git.directory)
		}
	})
	return out
}

// Moves is whether a script changes the directory it runs in.
func Moves(node syntax.Node) bool {
	found := false
	syntax.Walk(node, func(node syntax.Node) bool {
		if call, ok := node.(*syntax.CallExpr); ok {
			found = found || isMove(call)
		}
		return !found
	})
	return found
}

func isMove(call *syntax.CallExpr) bool {
	return len(call.Args) > 0 && slices.Contains([]string{"cd", "pushd", "popd"}, text(call.Args[0]))
}

// reader reads the git commands of one script.
type reader struct {
	// wrappers are the script's functions that hand their own words on to git, and the arrays that
	// hold a git command with no verb yet.
	wrappers map[string]bool
	funcs    functions
}

func newReader(file *syntax.File) reader {
	r := reader{wrappers: map[string]bool{}, funcs: functionsIn(file)}
	r.findWrappers(file)
	return r
}

// eachCommand gives every git command of the script, and the call or the list it is written in.
func (r reader) eachCommand(file *syntax.File, give func(syntax.Node, command)) {
	syntax.Walk(file, func(node syntax.Node) bool {
		switch node := node.(type) {
		case *syntax.ArrayExpr:
			if git, ok := r.parse(listed(node)); ok && (git.verb == "" || slices.Contains(verbs, git.verb)) {
				give(node, git)
			}
		case *syntax.CallExpr:
			if git, ok := r.parse(node); ok {
				give(node, git)
			}
		}
		return true
	})
}

// listed is the command a list holds, to be run by its name later.
func listed(list *syntax.ArrayExpr) *syntax.CallExpr {
	call := &syntax.CallExpr{}
	for _, element := range list.Elems {
		if element.Value != nil {
			call.Args = append(call.Args, element.Value)
		}
	}
	return call
}

// findWrappers names every function that hands its words on to git, directly or through another,
// and every array that is git with no verb.
func (r reader) findWrappers(file *syntax.File) {
	for before := -1; before < len(r.wrappers); {
		before = len(r.wrappers)
		syntax.Walk(file, func(node syntax.Node) bool {
			switch node := node.(type) {
			case *syntax.FuncDecl:
				if !slices.Contains(HereFunctions, node.Name.Value) && r.handsOn(node.Body) {
					r.wrappers[node.Name.Value] = true
				}
			case *syntax.Assign:
				if node.Name == nil || node.Array == nil {
					return true
				}
				git, ok := r.parse(listed(node.Array))
				if ok && git.verb == "" && git.directory == "" && !git.named() {
					r.wrappers["${"+node.Name.Value+"[@]}"] = true
				}
			}
			return true
		})
	}
}

// handsOn is whether a function's body gives its words to a git that names no repository.
func (r reader) handsOn(body *syntax.Stmt) bool {
	found := false
	syntax.Walk(body, func(node syntax.Node) bool {
		if call, ok := node.(*syntax.CallExpr); ok {
			git, ok := r.parse(call)
			found = found || ok && !git.named() && git.handsOn()
		}
		return !found
	})
	return found
}

// command is one git call: the variables before it, its directory, its verb and the words after it.
type command struct {
	names     []string
	directory string
	verb      string
	rest      []string
	gitDir    bool
	dropped   bool // run by a program that keeps the variables around it from git
	wrapped   bool // run through one of the script's wrappers
	here      bool // in or through a function that means the person's own checkout
	leaves    bool // in such a function, which changes directory
}

// named is whether the command says which repository it means, or how far up git may look.
func (c command) named() bool {
	return c.gitDir || slices.ContainsFunc(c.names, bounds)
}

// bounds is whether a variable says which repository git uses, or how far up it may look.
func bounds(name string) bool { return name == "GIT_DIR" || name == "GIT_CEILING_DIRECTORIES" }

// handsOn is whether the command is its caller's own: git "$@", or a wrapper given "$@".
func (c command) handsOn() bool {
	return c.directory == "" && (c.verb == handedOn || c.wrapped && slices.Contains(c.rest, handedOn))
}

func (c command) clean() bool {
	return c.named() || c.handsOn() && !c.leaves || c.asksNoRepository() || c.here && c.directory == ""
}

// asksNoRepository is whether the command reads no repository, or asks only which one it is in.
func (c command) asksNoRepository() bool {
	switch c.verb {
	case "":
		return c.directory == ""
	case "config":
		return slices.ContainsFunc(c.rest, ownConfig)
	case "ls-remote":
		return strings.Contains(remote(c.rest), ":")
	case "diff":
		return slices.Contains(c.rest, "--no-index")
	case "lfs":
		return slices.Contains(c.rest, "--system")
	}
	return slices.Contains(needsNoRepository, c.verb) ||
		slices.ContainsFunc(c.rest, func(word string) bool { return slices.Contains(questions, word) })
}

// remote is what an ls-remote asks: its first word that is no option and no option's value.
func remote(words []string) string {
	for i := 0; i < len(words); i++ {
		if slices.Contains([]string{"--sort", "--upload-pack", "--exec", "--server-option", "-o"}, words[i]) {
			i++
			continue
		}
		if !strings.HasPrefix(words[i], "-") {
			return words[i]
		}
	}
	return ""
}

func ownConfig(word string) bool {
	return word == "--global" || word == "--system" || word == "--file" || word == "-f" || strings.HasPrefix(word, "--file=")
}

// parse reads a call as a git command, with the words that run it for another program set aside.
func (r reader) parse(call *syntax.CallExpr) (command, bool) {
	var c command
	words := texts(call.Args)
	at := commandAt(words)
	if at >= len(words) {
		return c, false
	}
	name := words[at]
	handed := false
	switch {
	case isGit(name):
	case r.wrappers[name]:
		c.wrapped = true
	case slices.Contains(HereFunctions, name):
		c.here = true
		if name == hereAs {
			at++
		}
	default:
		if at = handedTo(words); at < 0 {
			return c, false
		}
		handed = true
	}
	c.names, c.dropped = given(call, words[:at])
	c.options(words[min(at+1, len(words)):])
	// A word git with a -C after it, given to another command, is a git command only with a verb.
	// A number after the -C is the context of a search for the word git.
	if handed && (isNumber(c.directory) || !slices.Contains(verbs, c.verb) && !strings.HasPrefix(c.verb, "$")) {
		return c, false
	}
	return c, true
}

// options reads git's own options, then the verb.
func (c *command) options(words []string) {
	for i := 0; i < len(words); i++ {
		switch word := words[i]; {
		case word == "-C" && i+1 < len(words):
			i++
			c.directory = below(c.directory, words[i])
		case word == "-c" && i+1 < len(words):
			i++
		case word == "--git-dir":
			i++
			c.gitDir = true
		case strings.HasPrefix(word, "--git-dir="):
			c.gitDir = true
		case strings.HasPrefix(word, "-"):
			if slices.Contains(questions, word) {
				return
			}
		default:
			c.verb, c.rest = word, words[i+1:]
			return
		}
	}
}

// below is the directory a -C names after the one before it.
func below(before, dir string) string {
	if before == "" || strings.HasPrefix(dir, "/") {
		return dir
	}
	return before + "/" + dir
}

// directories are the words a script may give git, made by it or given by a check, and where.
func (r reader) directories(file *syntax.File) map[string][]uint {
	made := map[string][]uint{}
	syntax.Walk(file, func(node syntax.Node) bool {
		switch node := node.(type) {
		case *syntax.Assign:
			if node.Name != nil && node.Value != nil && checked(node.Value) {
				word := "${" + node.Name.Value + "}"
				made[word] = append(made[word], node.Pos().Offset())
			}
		case *syntax.CallExpr:
			if git, ok := r.parse(node); ok {
				for _, word := range git.makes() {
					made[word] = append(made[word], node.Pos().Offset())
				}
			}
		}
		return true
	})
	return made
}

// makes are the words that may name a repository the command makes.
func (c command) makes() []string {
	switch {
	case c.verb == "init" && c.directory != "":
		return []string{c.directory}
	case c.verb == "init" || c.verb == "clone" || c.verb == "worktree" && slices.Contains(c.rest, "add"):
		return slices.DeleteFunc(slices.Clone(c.rest), func(word string) bool { return strings.HasPrefix(word, "-") })
	}
	return nil
}

// checked is whether a value comes from one of the check functions.
func checked(value *syntax.Word) bool {
	found := false
	syntax.Walk(value, func(node syntax.Node) bool {
		if call, ok := node.(*syntax.CallExpr); ok && len(call.Args) > 0 {
			found = found || slices.Contains(checkFunctions, text(call.Args[0]))
		}
		return !found
	})
	return found
}

func texts(args []*syntax.Word) []string {
	words := make([]string, len(args))
	for i, word := range args {
		words[i] = text(word)
	}
	return words
}

// text is a word as a reader compares it: quotes gone, a plain variable written ${name}, and
// anything else that is expanded as it stands in the source.
func text(word *syntax.Word) string {
	var out strings.Builder
	parts(&out, word.Parts)
	return out.String()
}

func parts(out *strings.Builder, all []syntax.WordPart) {
	for _, part := range all {
		switch part := part.(type) {
		case *syntax.Lit:
			out.WriteString(part.Value)
		case *syntax.SglQuoted:
			out.WriteString(part.Value)
		case *syntax.DblQuoted:
			parts(out, part.Parts)
		case *syntax.ParamExp:
			whole := *part
			whole.Short = false
			source(out, &whole)
		default:
			source(out, part)
		}
	}
}

// source writes a word part as bash prints it.
func source(out *strings.Builder, part syntax.WordPart) {
	if err := syntax.NewPrinter().Print(out, part); err != nil {
		// No other word reads like this one, so it is compared with nothing.
		out.WriteString("(unprintable at " + part.Pos().String() + ")")
	}
}
