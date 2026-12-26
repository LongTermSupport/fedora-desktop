// Package fetchfail judges shell for the rule download-without-fail (CLAUDE/QA.md; issue #798): a
// curl whose output is run or installed must be told to fail on an HTTP error, since without
// --fail the server's error page is a download like any other. --fail-with-body does not count: it
// writes the page all the same, and only curl's exit status tells of the error.
//
// Not seen: a file one play task downloads and another uses, a function that prints a download or
// wraps curl for its callers, a curl named by a variable, a curl inside a quoted string that no
// shell here is seen to run, and a shell started in a new container.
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
	s, _, err := parse(text)
	if err != nil {
		return nil, err
	}
	found := s.findings()
	slices.SortStableFunc(found, func(a, b Finding) int { return cmp.Compare(a.Line, b.Line) })
	return found, nil
}

// findings are those of the script's own commands, then those in the texts they run. A
// substitution in such a text stands in both and is told of once.
func (s script) findings() []Finding {
	var found []Finding
	for _, c := range s.commands {
		if c.name != "curl" || s.told(c) {
			continue
		}
		s.curl = c
		if use := s.useOf(c); use != "" {
			found = append(found, Finding{Line: c.line, Use: use})
		}
	}
	own := len(found)
	for _, f := range s.findingsInTexts() {
		if !slices.Contains(found[:own], f) {
			found = append(found, f)
		}
	}
	return found
}

// parse reads a text as bash.
func parse(text string) (script, *syntax.File, error) {
	file, err := syntax.NewParser(syntax.Variant(syntax.LangBash)).Parse(strings.NewReader(text), "")
	if err != nil {
		return script{}, nil, fmt.Errorf("cannot parse as bash: %w", err)
	}
	s := script{
		source: text,
		values: map[string][]string{}, fillings: map[string][]filling{},
		locals: map[localName]bool{}, sinks: map[string]*syntax.ProcSubst{},
		functions: map[string][]*syntax.FuncDecl{},
	}
	s.read(file)
	return s, file, nil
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
	fed    bool     // xargs gives it words, and no stdin
}

func (c command) place() place { return place{int(c.call.Pos().Offset()), c.around} }

// String is the command by its name and first word.
func (c command) String() string {
	return strings.Join(append([]string{c.name}, c.args[:min(len(c.args), 1)]...), " ")
}

// script is a parsed script's commands, in source order, and what it assigns.
type script struct {
	commands []command
	values   map[string][]string  // every value a plain variable is given
	fillings map[string][]filling // every assignment that lasts
	locals   map[localName]bool
	sinks    map[string]*syntax.ProcSubst // the words >(...), which are commands to write to
	curl     command                      // the download being judged
	hops     int                          // how many files and filters the output has passed through
	source   string

	// The use of a file, and of what this script prints, by the script this one is a text of.
	outer       func(file string) string
	outerStdout func() string

	functions map[string][]*syntax.FuncDecl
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
		case *syntax.FuncDecl:
			s.functions[n.Name.Value] = append(s.functions[n.Name.Value], n)
		case *syntax.Assign:
			s.assign(n, slices.Clone(around))
		case *syntax.Word:
			if len(n.Parts) == 1 {
				if sub, ok := n.Parts[0].(*syntax.ProcSubst); ok && sub.Op == syntax.CmdOut {
					s.sinks[plain(n)] = sub
				}
			}
		}
		around = append(around, n)
		return true
	})
}

func (s *script) assign(n *syntax.Assign, around []syntax.Node) {
	if n.Name == nil {
		return
	}
	if n.Value != nil {
		s.values[n.Name.Value] = append(s.values[n.Name.Value], plain(n.Value))
	}
	s.fill(n, around)
}

func commandOf(call *syntax.CallExpr, around []syntax.Node) (command, bool) {
	words := make([]string, 0, len(call.Args))
	for _, w := range call.Args {
		words = append(words, plain(w))
	}
	fed := slices.ContainsFunc(words, func(w string) bool { return path.Base(w) == "xargs" })
	words = carried(words)
	if len(words) == 0 {
		return command{}, false
	}
	c := command{call: call, path: words[0], name: strings.TrimPrefix(words[0], `\`), args: words[1:], line: int(call.Pos().Line()), around: slices.Clone(around), fed: fed}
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
