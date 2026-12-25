// Package gitdirectory judges, over parsed bash, whether a git command names the repository it means
// (Defence Before Fix; CLAUDE/QA.md, "play-git-directory-unchecked"; issue #792).
//
// A git command is clean when one of these holds:
//
//   - it names the repository: --git-dir, or GIT_DIR before it;
//   - git may not leave the directory: GIT_CEILING_DIRECTORIES before it;
//   - it asks no repository: init, clone, --version, help, ls-remote with an address, and config with
//     --global, --system or --file;
//   - it is the check itself: rev-parse --show-prefix or --show-toplevel;
//   - its directory was given by a check (checked_top), or made by the same script (init, clone or
//     worktree add on the same words);
//   - it stands in a function of HereFunctions, which says that the repository around the caller's
//     directory is the one meant;
//   - it hands on its caller's words, git "$@": the function it stands in is then a git command
//     itself, judged wherever the script calls it.
package gitdirectory

import (
	"slices"
	"strings"

	"mvdan.cc/sh/v3/syntax"
)

// HereFunctions are the names of the shell functions whose git asks the checkout the person stands
// in: as plain git, through the account routing of the git function, and as a named account.
var HereFunctions = []string{"git_here", "git_here_routed", "git_here_as"}

// handedOn is the word of a wrapper that gives git its caller's words.
const handedOn = "${@}"

// checkFunctions give a directory they checked.
var checkFunctions = []string{"checked_top"}

// runners only run the command that follows them.
var runners = []string{"sudo", "env", "timeout", "command", "exec", "nice", "runuser", "in_lxc"}

// needsNoRepository are the verbs that read no repository.
var needsNoRepository = []string{"init", "clone", "help", "version"}

// questions are the words of a command that asks for the check itself.
var questions = []string{"--show-prefix", "--show-toplevel", "--version", "--help", "--exec-path"}

// Finding is one git command whose directory nobody checked.
type Finding struct {
	Line int
	Verb string
}

// Judge reports the unchecked git commands of a parsed script, in source order.
func Judge(file *syntax.File) []Finding {
	r := reader{wrappers: map[string]bool{}}
	r.findWrappers(file)
	made := r.directories(file)
	var found []Finding
	syntax.Walk(file, func(node syntax.Node) bool {
		var call *syntax.CallExpr
		switch node := node.(type) {
		case *syntax.FuncDecl:
			return !slices.Contains(HereFunctions, node.Name.Value)
		case *syntax.ArrayExpr:
			call = listed(node)
		case *syntax.CallExpr:
			call = node
		default:
			return true
		}
		if git, ok := r.parse(call); ok && !git.clean(made) {
			found = append(found, Finding{Line: int(node.Pos().Line()), Verb: git.verb})
		}
		return true
	})
	return found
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

// reader reads the git commands of one script.
type reader struct {
	// wrappers are the script's functions that hand their own words on to git.
	wrappers map[string]bool
}

// findWrappers names every function that hands its words on to git, directly or through another.
func (r reader) findWrappers(file *syntax.File) {
	for before := -1; before < len(r.wrappers); {
		before = len(r.wrappers)
		syntax.Walk(file, func(node syntax.Node) bool {
			fn, ok := node.(*syntax.FuncDecl)
			if ok && !slices.Contains(HereFunctions, fn.Name.Value) && r.handsOn(fn.Body) {
				r.wrappers[fn.Name.Value] = true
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
	wrapped   bool // run through one of the script's wrappers
}

// named is whether the command says which repository it means, or how far up git may look.
func (c command) named() bool {
	return c.gitDir || slices.Contains(c.names, "GIT_DIR") || slices.Contains(c.names, "GIT_CEILING_DIRECTORIES")
}

// handsOn is whether the command is its caller's own: git "$@", or a wrapper given "$@".
func (c command) handsOn() bool {
	return c.directory == "" && (c.verb == handedOn || c.wrapped && slices.Contains(c.rest, handedOn))
}

func (c command) clean(made map[string]bool) bool {
	return c.named() || c.handsOn() || c.asksNoRepository() || c.directory != "" && made[c.directory]
}

// asksNoRepository is whether the command reads no repository, or asks only which one it is in.
func (c command) asksNoRepository() bool {
	switch c.verb {
	case "":
		return c.directory == ""
	case "config":
		return slices.ContainsFunc(c.rest, ownConfig)
	case "ls-remote":
		return slices.ContainsFunc(c.rest, func(word string) bool { return strings.Contains(word, "://") })
	}
	return slices.Contains(needsNoRepository, c.verb) ||
		slices.ContainsFunc(c.rest, func(word string) bool { return slices.Contains(questions, word) })
}

func ownConfig(word string) bool {
	return word == "--global" || word == "--system" || word == "--file" || word == "-f" || strings.HasPrefix(word, "--file=")
}

// parse reads a call as a git command, with the words that run it for another program set aside.
func (r reader) parse(call *syntax.CallExpr) (command, bool) {
	var c command
	for _, assign := range call.Assigns {
		if assign.Name != nil {
			c.names = append(c.names, assign.Name.Value)
		}
	}
	words := make([]string, len(call.Args))
	for i, word := range call.Args {
		words[i] = text(word)
	}
	if len(words) > 0 && r.wrappers[words[0]] {
		c.wrapped = true
		c.options(words[1:])
		return c, true
	}
	at := slices.IndexFunc(words, func(word string) bool { return word == "git" || strings.HasSuffix(word, "/git") })
	if at < 0 {
		return c, false
	}
	handed := at+1 < len(words) && words[at+1] == "-C"
	if at > 0 && !slices.Contains(runners, words[0]) && !handed {
		return c, false
	}
	for _, word := range words[:at] {
		if name, _, ok := strings.Cut(word, "="); ok {
			c.names = append(c.names, name)
		}
	}
	c.options(words[at+1:])
	return c, true
}

// options reads git's own options, then the verb.
func (c *command) options(words []string) {
	for i := 0; i < len(words); i++ {
		switch word := words[i]; {
		case word == "-C" && i+1 < len(words):
			i++
			c.directory = words[i]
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

// directories are the words a script may give git: made by it, or given by a check.
func (r reader) directories(file *syntax.File) map[string]bool {
	made := map[string]bool{}
	syntax.Walk(file, func(node syntax.Node) bool {
		switch node := node.(type) {
		case *syntax.Assign:
			if node.Name != nil && node.Value != nil && checked(node.Value) {
				made["${"+node.Name.Value+"}"] = true
			}
		case *syntax.CallExpr:
			if git, ok := r.parse(node); ok {
				for _, word := range git.makes() {
					made[word] = true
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
