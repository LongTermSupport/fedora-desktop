// Package fetchfail judges shell for the rule download-without-fail (CLAUDE/QA.md; issue #798): a
// curl whose output is run or installed must be told to fail on an HTTP error, since without
// --fail the server's error page is a download like any other.
//
// Not seen: a file one play task downloads and another uses, a function that prints a download or
// wraps curl for its callers, a curl named by a variable, and a curl inside a quoted string.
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
	s := script{arrays: map[string][]string{}}
	s.read(file)
	var found []Finding
	for _, c := range s.commands {
		if c.name != "curl" || !s.saysNothingOfFailure(c.args) {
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
	call    *syntax.CallExpr
	name    string
	args    []string
	line    int
	around  []syntax.Node
	in      *syntax.FuncDecl
	herestr []string
}

// String is the command by its name and first word.
func (c command) String() string {
	return strings.Join(append([]string{c.name}, c.args[:min(len(c.args), 1)]...), " ")
}

// script is a parsed script's commands, in source order, and the arrays it fills.
type script struct {
	commands []command
	arrays   map[string][]string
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
			if n.Array != nil && n.Name != nil {
				for _, e := range n.Array.Elems {
					s.arrays[n.Name.Value] = append(s.arrays[n.Name.Value], plain(e.Value))
				}
			}
		}
		around = append(around, n)
		return true
	})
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
	c := command{call: call, name: strings.TrimPrefix(words[0], `\`), args: words[1:], line: int(call.Pos().Line()), around: slices.Clone(around)}
	if strings.HasPrefix(c.name, "/") {
		c.name = path.Base(c.name)
	}
	for _, n := range around {
		if fn, ok := n.(*syntax.FuncDecl); ok {
			c.in = fn
		}
	}
	if stmt, ok := around[len(around)-1].(*syntax.Stmt); ok {
		for _, r := range stmt.Redirs {
			if r.Op == syntax.WordHdoc {
				c.herestr = append(c.herestr, plain(r.Word))
			}
		}
	}
	return c, true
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

// carriers run the command that follows them; the value is their options that take a word.
var carriers = map[string][]string{
	"sudo": {"-u", "-g", "--user", "--group"}, "env": {"-u"}, "timeout": {"-k", "-s"}, "nice": {"-n"},
	"exec": {"-a"}, "command": nil, "nohup": nil, "time": nil, "retry": nil,
	"RUN": nil, // a Dockerfile's step
}

var (
	assignment = regexp.MustCompile(`^\w+=`)
	duration   = regexp.MustCompile(`^[0-9.]+[smhd]?$`)
)

// carried is a command's words from the program that does the work.
func carried(words []string) []string {
	for len(words) > 0 {
		valued, ok := carriers[path.Base(words[0])]
		if !ok {
			return words
		}
		words = words[1:]
		for len(words) > 0 {
			switch w := words[0]; {
			case slices.Contains(valued, w) && len(words) > 1:
				words = words[2:]
				continue
			case strings.HasPrefix(w, "-") || assignment.MatchString(w) || duration.MatchString(w):
				words = words[1:]
				continue
			}
			break
		}
	}
	return words
}

// valueLetters are curl's short options that take a value, which ends a cluster.
const valueLetters = "AbcCdDeEFhHKmoPQrtTuUwxXyYz"

// allOf is every element of an array: ${name[@]} or ${name[*]}, with a default or without.
var allOf = regexp.MustCompile(`^\$\{(\w+)\[[@*]\](?::?[-+].*)?\}$`)

// saysNothingOfFailure is a curl that nothing in the script shows to have --fail. An array the
// script does not fill shows nothing, so it does not clear the curl.
func (s script) saysNothingOfFailure(args []string) bool {
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if array := allOf.FindStringSubmatch(arg); array != nil {
			if !s.saysNothingOfFailure(s.arrays[array[1]]) {
				return false
			}
			continue
		}
		if arg == "--fail" || arg == "--fail-with-body" {
			return false
		}
		if len(arg) < 2 || arg[0] != '-' || arg[1] == '-' {
			continue
		}
		at := strings.IndexAny(arg[1:], valueLetters)
		flags := arg[1:]
		if at >= 0 {
			flags = flags[:at]
		}
		if strings.Contains(flags, "f") {
			return false
		}
		if at == len(arg)-2 {
			i++
		}
	}
	return true
}
