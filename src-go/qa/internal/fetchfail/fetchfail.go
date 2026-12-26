// Package fetchfail judges shell for the rule download-without-fail (CLAUDE/QA.md; issue #798): a
// curl whose output is run or installed must be told to fail on an HTTP error, since without
// --fail the server's error page is a download like any other.
//
// Not seen: a file one play task downloads and another uses, a function that prints a download or
// wraps curl for its callers, a curl named by a variable, a curl inside a quoted string, a shell
// started in a new container, and whether a script stops on the exit status of a curl told
// --fail-with-body.
package fetchfail

import (
	"bytes"
	"cmp"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"

	"mvdan.cc/sh/v3/syntax"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/probeexit"
)

// Finding is one curl, by its line, and what runs or installs its output.
type Finding struct {
	Line int
	Use  string
}

// Findings are the rule's findings in one bash script, in line order.
func Findings(text string) ([]Finding, error) {
	file, err := syntax.NewParser(syntax.Variant(syntax.LangBash)).Parse(strings.NewReader(text), "")
	if err != nil {
		return nil, fmt.Errorf("cannot parse as bash: %w", err)
	}
	s := script{arrays: map[string][]string{}, values: map[string][]string{}}
	s.read(file)
	var found []Finding
	for _, c := range s.commands {
		if c.name != "curl" {
			continue
		}
		told := s.told(c.args, 0)
		if told == ofFailure {
			continue
		}
		s.atOnce = told == ofItsStatus
		if use := s.useOf(c); use != "" {
			found = append(found, Finding{Line: c.line, Use: use})
		}
	}
	slices.SortFunc(found, func(a, b Finding) int { return cmp.Compare(a.Line, b.Line) })
	return found, nil
}

// FindingsInTemplate are the findings in a script that holds Jinja tags.
func FindingsInTemplate(text string) ([]Finding, error) {
	return Findings(probeexit.JinjaAsWords(text))
}

// command is one simple command: its name without its directory, what follows it, and the nodes
// around it, the outermost first and its own statement last.
type command struct {
	call   *syntax.CallExpr
	path   string // the name as written
	name   string
	args   []string
	line   int
	around []syntax.Node
	in     *syntax.FuncDecl
	texts  []string // what here-strings and here-documents give it
	input  string   // the file its stdin is read from
}

// String is the command by its name and first word.
func (c command) String() string {
	return strings.Join(append([]string{c.name}, c.args[:min(len(c.args), 1)]...), " ")
}

// script is a parsed script's commands, in source order, and what it assigns.
type script struct {
	commands []command
	arrays   map[string][]string
	values   map[string][]string // every value a plain variable is given
	atOnce   bool                // only a use that comes before curl's exit status is known counts
}

func (s *script) read(file *syntax.File) {
	var around []syntax.Node
	syntax.Walk(file, func(n syntax.Node) bool {
		if n == nil {
			around = around[:len(around)-1]
			return true
		}
		switch n := n.(type) {
		case *syntax.CallExpr:
			if c, ok := commandOf(n, around); ok {
				s.commands = append(s.commands, c)
			}
		case *syntax.Assign:
			s.assign(n)
		}
		around = append(around, n)
		return true
	})
}

func (s *script) assign(n *syntax.Assign) {
	switch {
	case n.Name == nil:
	case n.Array != nil:
		for _, e := range n.Array.Elems {
			s.arrays[n.Name.Value] = append(s.arrays[n.Name.Value], plain(e.Value))
		}
	case n.Value != nil:
		s.values[n.Name.Value] = append(s.values[n.Name.Value], plain(n.Value))
	}
}

func commandOf(call *syntax.CallExpr, around []syntax.Node) (command, bool) {
	words := make([]string, 0, len(call.Args))
	for _, w := range call.Args {
		words = append(words, plain(w))
	}
	words = carried(words)
	if len(words) == 0 {
		return command{}, false
	}
	c := command{call: call, path: words[0], name: strings.TrimPrefix(words[0], `\`), args: words[1:], line: int(call.Pos().Line()), around: slices.Clone(around)}
	if strings.HasPrefix(c.name, "/") {
		c.name = path.Base(c.name)
	}
	for _, n := range around {
		if fn, ok := n.(*syntax.FuncDecl); ok {
			c.in = fn
		}
	}
	if stmt, ok := around[len(around)-1].(*syntax.Stmt); ok {
		c.readInput(stmt)
	}
	return c, true
}

// readInput is what the command's own redirections give it to read.
func (c *command) readInput(stmt *syntax.Stmt) {
	for _, r := range stmt.Redirs {
		word := plain(r.Word)
		switch {
		case !givesStdin(r):
		case r.Op == syntax.WordHdoc:
			c.texts = append(c.texts, word)
		case r.Op != syntax.RdrIn:
			c.texts = append(c.texts, plain(r.Hdoc))
		default:
			c.input = word
		}
	}
}

var braced = regexp.MustCompile(`\$\{(\w+)\}`)

// plain is a word as written, without its quotes, ${name} as $name.
func plain(w *syntax.Word) string {
	if w == nil {
		return ""
	}
	var b bytes.Buffer
	if err := syntax.NewPrinter().Print(&b, w); err != nil {
		return ""
	}
	return braced.ReplaceAllString(strings.NewReplacer(`"`, "", `'`, "").Replace(b.String()), "$$$1")
}

// maxDepth is how many variables deep a value is followed, so one made from itself ends.
const maxDepth = 5

var variable = regexp.MustCompile(`\$[A-Za-z_]\w*`)

// expand is a word with each variable replaced that the script gives one value only.
func (s script) expand(word string) string {
	for range maxDepth {
		next := variable.ReplaceAllStringFunc(word, func(name string) string {
			if values := s.values[name[1:]]; len(values) == 1 {
				return values[0]
			}
			return name
		})
		if next == word {
			break
		}
		word = next
	}
	return word
}

// valueLetters are curl's short options that take a value, which ends a cluster.
const valueLetters = "AbcCdDeEFhHKmoPQrtTuUwxXyYz"

// allOf is every element of an array: ${name[@]} or ${name[*]}, with a default or without.
var allOf = regexp.MustCompile(`^\$\{(\w+)\[[@*]\](?::?[-+].*)?\}$`)

// telling is what a script shows curl told to do about an HTTP error.
type telling int

const (
	ofNothing telling = iota
	// --fail-with-body: the exit status tells of the error and the error page is written all the same.
	ofItsStatus
	// --fail: no error page is written.
	ofFailure
)

// told reads curl's options. An array or a variable the script does not fill shows nothing, so it
// does not clear the curl.
func (s script) told(args []string, depth int) telling {
	last := ofNothing
	for i := 0; i < len(args) && depth < maxDepth; i++ {
		arg, shown := args[i], ofNothing
		switch {
		case arg == "--fail-with-body":
			shown = ofItsStatus
		case arg == "--fail" || hasFlag(arg, "f"):
			shown = ofFailure
		case allOf.MatchString(arg):
			shown = s.told(s.arrays[allOf.FindStringSubmatch(arg)[1]], depth+1)
		case strings.HasPrefix(arg, "$"):
			shown = s.told(strings.Fields(s.expand(arg)), depth+1)
		}
		if shown != ofNothing {
			last = shown // the later of the two options is the one curl keeps
		}
		if takesNext(arg, valueLetters, nil) {
			i++
		}
	}
	return last
}

// hasFlag is a cluster of curl's short options that holds this one, and not in an option's value.
func hasFlag(arg, flag string) bool {
	if len(arg) < 2 || arg[0] != '-' || arg[1] == '-' {
		return false
	}
	flags := arg[1:]
	if at := strings.IndexAny(flags, valueLetters); at >= 0 {
		flags = flags[:at]
	}
	return strings.Contains(flags, flag)
}
