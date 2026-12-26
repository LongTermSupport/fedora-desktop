// Package fetchfail judges shell for the rule download-without-fail (CLAUDE/QA.md; issue #798): a
// curl whose output is run or installed must be told to fail on an HTTP error, since without
// --fail the server's error page is a download like any other. --fail-with-body does not count: it
// writes the page all the same, and only curl's exit status tells of the error.
//
// Not seen: a file one play task downloads and another uses, a function that prints a download or
// wraps curl for its callers, a curl named by a variable, a curl inside a quoted string, and a
// shell started in a new container.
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
	s := script{arrays: map[string][]assigned{}, values: map[string][]assigned{}}
	s.read(file)
	var found []Finding
	for _, c := range s.commands {
		if c.name != "curl" || s.told(c.args, c, 0) {
			continue
		}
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
	arrays   map[string][]assigned // every element an array is given
	values   map[string][]assigned // every value a plain variable is given
	hops     int                   // how many files and filters the output has passed through
}

// assigned is one value the script gives a name, with the nodes around the assignment.
type assigned struct {
	value  string
	around []syntax.Node
}

// surelyBefore is an assignment that has been made wherever this command runs: nothing the command
// does not share decides whether it is made.
func (a assigned) surelyBefore(c command) bool {
	for i, n := range a.around {
		inner := i+1 < len(a.around)
		switch n := n.(type) {
		case *syntax.IfClause:
			at := slices.Index(c.around, syntax.Node(n))
			if at < 0 || inner && inElse(n, a.around[i+1]) != inElse(n, c.around[at+1]) {
				return false
			}
		case *syntax.BinaryCmd:
			if inner && a.around[i+1] == syntax.Node(n.Y) && !slices.Contains(c.around, syntax.Node(n.Y)) {
				return false
			}
		case *syntax.CaseItem, *syntax.WhileClause, *syntax.ForClause:
			if !slices.Contains(c.around, n) {
				return false
			}
		}
	}
	return true
}

func inElse(n *syntax.IfClause, child syntax.Node) bool {
	return n.Else != nil && child == syntax.Node(n.Else)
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
			s.assign(n, slices.Clone(around))
		}
		around = append(around, n)
		return true
	})
}

func (s *script) assign(n *syntax.Assign, around []syntax.Node) {
	switch {
	case n.Name == nil:
	case n.Array != nil:
		for _, e := range n.Array.Elems {
			s.arrays[n.Name.Value] = append(s.arrays[n.Name.Value], assigned{plain(e.Value), around})
		}
	case n.Value != nil:
		s.values[n.Name.Value] = append(s.values[n.Name.Value], assigned{plain(n.Value), around})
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
	return s.expandWhere(word, func(assigned) bool { return true })
}

// expandWhere is expand with only the values that count.
func (s script) expandWhere(word string, counts func(assigned) bool) string {
	for range maxDepth {
		next := variable.ReplaceAllStringFunc(word, func(name string) string {
			if values := s.values[name[1:]]; len(values) == 1 && counts(values[0]) {
				return values[0].value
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

// told is whether the script shows this curl told to write no error page. An array or a variable
// the script does not surely fill shows nothing, so it does not clear the curl.
func (s script) told(args []string, curl command, depth int) bool {
	told := false
	for i := 0; i < len(args) && depth < maxDepth; i++ {
		arg := args[i]
		switch {
		case arg == "--fail-with-body":
			told = false // of the two options curl may keep the later one
		case arg == "--fail" || hasFlag(arg, "f"):
			told = true
		case allOf.MatchString(arg):
			told = told || s.told(s.elements(allOf.FindStringSubmatch(arg)[1], curl), curl, depth+1)
		case strings.HasPrefix(arg, "$"):
			value := s.expandWhere(arg, func(a assigned) bool { return a.surelyBefore(curl) })
			told = told || s.told(strings.Fields(value), curl, depth+1)
		}
		if takesNext(arg, valueLetters, nil) {
			i++
		}
	}
	return told
}

// elements are what an array surely holds where the command runs.
func (s script) elements(name string, c command) []string {
	var held []string
	for _, a := range s.arrays[name] {
		if a.surelyBefore(c) {
			held = append(held, a.value)
		}
	}
	return held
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
