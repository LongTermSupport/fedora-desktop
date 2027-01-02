// Package procread judges shell for the rule proc-read-ends-with-process (CLAUDE/QA.md; issue
// #797): a read of a process's file under /proc fails once that process has ended, so something
// must take the status of the command that reads it.
//
// Not seen: a path another function makes, a function's caller that drops the status its last
// command gave, and a program named by a variable.
package procread

import (
	"bytes"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"mvdan.cc/sh/v3/syntax"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/probeexit"
)

// Findings are the lines of a bash script's reads whose status nothing takes, in order.
func Findings(text string) ([]int, error) {
	file, err := syntax.NewParser(syntax.Variant(syntax.LangBash)).Parse(strings.NewReader(text), "")
	if err != nil {
		return nil, fmt.Errorf("cannot parse as bash: %w", err)
	}
	s := script{held: map[string][]string{}, pipefail: strings.Contains(text, "pipefail")}
	s.names(file)
	return s.judge(file), nil
}

// FindingsInTemplate are the findings in a script that holds Jinja tags.
func FindingsInTemplate(text string) ([]int, error) {
	return Findings(probeexit.JinjaAsWords(text))
}

// script is what a parsed script says of its variables and its pipes.
type script struct {
	held     map[string][]string // every value a variable is given
	pipefail bool
}

func (s *script) names(file *syntax.File) {
	syntax.Walk(file, func(n syntax.Node) bool {
		switch n := n.(type) {
		case *syntax.Assign:
			if n.Name != nil && n.Value != nil {
				s.held[n.Name.Value] = append(s.held[n.Name.Value], plain(n.Value))
			}
		case *syntax.WordIter:
			for _, w := range n.Items {
				s.held[n.Name.Value] = append(s.held[n.Name.Value], plain(w))
			}
		}
		return true
	})
}

func (s *script) judge(file *syntax.File) []int {
	var found []int
	var around []syntax.Node
	syntax.Walk(file, func(n syntax.Node) bool {
		if n == nil {
			around = around[:len(around)-1]
			return true
		}
		around = append(around, n)
		if stmt, ok := n.(*syntax.Stmt); ok && s.reads(stmt) && !s.taken(around) {
			found = append(found, int(stmt.Pos().Line()))
		}
		return true
	})
	slices.Sort(found)
	return slices.Compact(found)
}

// namesOnly are commands that are given a path and do not read what it names.
var namesOnly = []string{"[", "test", "echo", "printf", "rm", ":"}

// reads reports whether a statement itself reads a process's file, by an argument or as its input.
func (s *script) reads(stmt *syntax.Stmt) bool {
	for _, r := range stmt.Redirs {
		if r.Op == syntax.RdrIn && s.isProcess(plain(r.Word)) {
			return true
		}
	}
	call, ok := stmt.Cmd.(*syntax.CallExpr)
	if !ok || len(call.Args) == 0 || slices.Contains(namesOnly, plain(call.Args[0])) {
		return false
	}
	return slices.ContainsFunc(call.Args[1:], func(w *syntax.Word) bool { return s.isProcess(plain(w)) })
}

// A file of a process the script does not know to be alive: a number held in a variable, printed
// by a command or matched by a pattern, or a thread of the reader's own, which can end before it.
var (
	processFile = regexp.MustCompile(`^/proc/(?:[^/]*[$*?\[][^/]*|self/task/[^/]*[$*?\[][^/]*)/.`)
	ownNumber   = regexp.MustCompile(`^/proc/(?:\$\$|\$BASHPID)/`)
	leading     = regexp.MustCompile(`^\$(\w+)`)
)

// maxDepth is how many variables deep a path is followed, so one made from itself ends.
const maxDepth = 5

// isProcess reports whether a word may name such a file, its leading variable followed to each
// value it is given.
func (s *script) isProcess(word string) bool { return s.follow(word, 0) }

func (s *script) follow(word string, depth int) bool {
	if processFile.MatchString(word) {
		return !ownNumber.MatchString(word)
	}
	name := leading.FindStringSubmatch(word)
	return name != nil && depth < maxDepth && slices.ContainsFunc(s.held[name[1]], func(value string) bool {
		return s.follow(value+word[len(name[0]):], depth+1)
	})
}

// taken reports whether something takes the status of the innermost statement: a condition, ||,
// !, the next statement's $?, or a function whose last command it is, which hands it on.
func (s *script) taken(around []syntax.Node) bool {
	for i := len(around) - 1; i > 0; i-- {
		if stmt, ok := around[i].(*syntax.Stmt); ok && stmt.Negated {
			return true
		}
		switch s.step(around[:i], around[i]) {
		case taken:
			return true
		case lost:
			return false
		case handedOn:
		}
	}
	return false
}

// fate is what a node does with the status of the node inside it.
type fate int

const (
	handedOn fate = iota
	taken
	lost
)

// step is what the last of around does with child's status.
func (s *script) step(around []syntax.Node, child syntax.Node) fate {
	at := len(around) - 1
	switch n := around[at].(type) {
	case *syntax.BinaryCmd:
		return s.inChain(n, child)
	case *syntax.CmdSubst:
		if handsStatus(n, around[:at]) && isLast(child, n.Stmts) {
			return handedOn
		}
		return lost
	case *syntax.ProcSubst:
		return lost
	case *syntax.FuncDecl:
		return taken
	default:
		return inList(n, child)
	}
}

func (s *script) inChain(n *syntax.BinaryCmd, child syntax.Node) fate {
	if child != syntax.Node(n.X) {
		return handedOn
	}
	switch n.Op {
	case syntax.OrStmt:
		return taken
	case syntax.Pipe, syntax.PipeAll:
		if !s.pipefail {
			return lost
		}
	case syntax.AndStmt:
	}
	return handedOn
}

func inList(n, child syntax.Node) fate {
	stmts, condition := listOf(n, child)
	switch {
	case stmts == nil:
		return handedOn
	case askedNext(child, stmts) || condition && isLast(child, stmts):
		return taken
	case condition || !isLast(child, stmts) || !handsOn(n):
		return lost
	}
	return handedOn
}

// listOf is the list of statements of n that holds child, and whether it is n's condition.
func listOf(n, child syntax.Node) (stmts []*syntax.Stmt, condition bool) {
	var lists [][]*syntax.Stmt
	switch n := n.(type) {
	case *syntax.IfClause:
		lists, condition = [][]*syntax.Stmt{n.Cond, n.Then}, true
	case *syntax.WhileClause:
		lists, condition = [][]*syntax.Stmt{n.Cond, n.Do}, true
	case *syntax.ForClause:
		lists = [][]*syntax.Stmt{n.Do}
	case *syntax.CaseItem:
		lists = [][]*syntax.Stmt{n.Stmts}
	case *syntax.Block:
		lists = [][]*syntax.Stmt{n.Stmts}
	case *syntax.Subshell:
		lists = [][]*syntax.Stmt{n.Stmts}
	case *syntax.File:
		lists = [][]*syntax.Stmt{n.Stmts}
	}
	for i, list := range lists {
		if slices.ContainsFunc(list, func(s *syntax.Stmt) bool { return child == syntax.Node(s) }) {
			return list, condition && i == 0
		}
	}
	return nil, false
}

// handsOn reports whether the status of n's last statement is n's own whenever it runs.
func handsOn(n syntax.Node) bool {
	switch n.(type) {
	case *syntax.IfClause, *syntax.CaseItem, *syntax.Block, *syntax.Subshell:
		return true
	}
	return false
}

// handsStatus reports whether a substitution's status is its statement's: it is the whole value
// of the last assignment of a statement that runs no command.
func handsStatus(sub *syntax.CmdSubst, around []syntax.Node) bool {
	for i := len(around) - 1; i >= 0; i-- {
		call, ok := around[i].(*syntax.CallExpr)
		if !ok {
			continue
		}
		if len(call.Args) > 0 || len(call.Assigns) == 0 {
			return false
		}
		value := call.Assigns[len(call.Assigns)-1].Value
		return value != nil && !value.Pos().After(sub.Pos()) && !sub.End().After(value.End())
	}
	return false
}

func isLast(child syntax.Node, stmts []*syntax.Stmt) bool {
	return child == syntax.Node(stmts[len(stmts)-1])
}

// askedNext reports whether the statement after child reads $?.
func askedNext(child syntax.Node, stmts []*syntax.Stmt) bool {
	at := slices.IndexFunc(stmts, func(s *syntax.Stmt) bool { return child == syntax.Node(s) })
	if at < 0 || at+1 >= len(stmts) {
		return false
	}
	asked := false
	syntax.Walk(stmts[at+1], func(n syntax.Node) bool {
		if p, ok := n.(*syntax.ParamExp); ok && p.Param != nil && p.Param.Value == "?" {
			asked = true
		}
		return !asked
	})
	return asked
}

var braced = regexp.MustCompile(`\$\{(\w+)\}`)

// plain is a word as written, without its quotes, ${name} as $name.
func plain(w *syntax.Word) string {
	var b bytes.Buffer
	if err := syntax.NewPrinter().Print(&b, w); err != nil {
		return ""
	}
	return braced.ReplaceAllString(strings.NewReplacer(`"`, "", `'`, "").Replace(b.String()), "$$$1")
}
