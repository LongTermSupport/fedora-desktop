package fetchfail

import (
	"regexp"
	"slices"
	"strings"

	"mvdan.cc/sh/v3/syntax"
)

// guarded is whether a file cannot reach a command that would run it unless it is what was asked
// for: curl's exit status stops the script first, or a check of the file's sum does.
func (s script) guarded(file string, from, use command) bool {
	if s.curl.call == nil {
		return false
	}
	if tellsByStatus(s.curl.args) && s.stops(s.curl, use) {
		return true
	}
	return slices.ContainsFunc(s.commands, func(c command) bool {
		return checksSum(c) && s.namesInSum(c, file) && s.ranAfter(c, from) && s.stops(c, use)
	})
}

// tellsByStatus is a curl of one operation whose exit status tells of an HTTP error, though it
// writes the error page.
func tellsByStatus(args []string) bool {
	return slices.Contains(args, "--fail-with-body") &&
		!slices.ContainsFunc(args, func(arg string) bool { return arg == "--no-fail" || endsOperation(arg) })
}

var sumProgram = regexp.MustCompile(`^(sha(1|224|256|384|512)|b2)sum$|^shasum$`)

func checksSum(c command) bool {
	return sumProgram.MatchString(c.name) &&
		slices.ContainsFunc(c.args, func(arg string) bool { return arg == "--check" || ofCluster(arg, "c") })
}

// namesInSum is whether the sums a check reads, as this script writes them, name the file.
func (s script) namesInSum(check command, file string) bool {
	names := func(text string) bool {
		return slices.ContainsFunc(strings.Fields(text), func(word string) bool {
			return sameFile(strings.TrimPrefix(word, "*"), file)
		})
	}
	if slices.ContainsFunc(check.texts, names) {
		return true
	}
	for i, n := range check.around {
		pipe, ok := n.(*syntax.BinaryCmd)
		if !ok || !isPipe(pipe) || childOf(check.around, i) != syntax.Node(pipe.Y) {
			continue
		}
		for _, c := range s.commands {
			if slices.Contains(printers, c.name) && slices.Contains(c.around, syntax.Node(pipe.X)) && slices.ContainsFunc(c.args, names) {
				return true
			}
		}
	}
	return false
}

// stops is whether a failure of a command keeps a later one from running, each time it would.
func (s script) stops(c, use command) bool {
	failures := s.runsOf(c.place(), 0)
	return !slices.ContainsFunc(s.runsOf(use.place(), 0), func(u run) bool {
		return !slices.ContainsFunc(failures, func(f run) bool {
			return slices.Compare(f.path, u.path) < 0 && s.stopsRun(f, u)
		})
	})
}

// failure is what is known of a failed command's status on its way out through the script.
type failure struct {
	inverted bool // a ! has made a success of it
	excused  bool // it is a list's first half, which set -e passes over
	ended    bool // it is a statement of its own, so only set -e acts on it
}

func (s script) stopsRun(failed, use run) bool {
	around, ok := lastOfPipe(failed.around)
	if !ok || inOwnShell(around, use.around) {
		return false
	}
	var f failure
	for i := len(around) - 1; i >= 0; i-- {
		if v := s.outward(&f, around, i, failed, use); v != undecided {
			return v == stopped
		}
	}
	return s.strict(failed)
}

// verdict is what one step out from a failed command settles.
type verdict int

const (
	undecided verdict = iota
	stopped
	passedOver
)

func settled(stops bool) verdict {
	if stops {
		return stopped
	}
	return passedOver
}

// outward follows a failure into the node around it at this place.
func (s script) outward(f *failure, around []syntax.Node, i int, failed, use run) verdict {
	child := childOf(around, i)
	switch n := around[i].(type) {
	case *syntax.Stmt:
		f.inverted = f.inverted != n.Negated
		return undecided
	case *syntax.BinaryCmd:
		return s.outOfList(f, n, child, failed, use)
	case *syntax.IfClause:
		if holdsNode(n.Cond, child) {
			last := child == syntax.Node(n.Cond[len(n.Cond)-1])
			return settled(!f.ended && last && s.branchStops(n, *f, failed, use))
		}
	case *syntax.WhileClause:
		if holdsNode(n.Cond, child) {
			return passedOver
		}
	}
	if !f.ended && (f.inverted || f.excused) {
		return passedOver
	}
	*f = failure{ended: true}
	return undecided
}

// outOfList follows a failure out of one half of a list.
func (s script) outOfList(f *failure, n *syntax.BinaryCmd, child syntax.Node, failed, use run) verdict {
	switch {
	case child == syntax.Node(n.Y) && !isPipe(n):
		return undecided
	case isPipe(n) || f.inverted || f.ended:
		return passedOver
	case n.Op == syntax.OrStmt:
		return settled(s.leaves([]*syntax.Stmt{n.Y}, failed, use))
	case slices.Contains(use.around, syntax.Node(n.Y)):
		return stopped
	}
	f.excused = true
	return undecided
}

// branchStops is whether the branch a failed condition takes keeps the later run from happening.
func (s script) branchStops(n *syntax.IfClause, f failure, failed, use run) bool {
	inThen := slices.ContainsFunc(use.around, func(u syntax.Node) bool { return holdsNode(n.Then, u) })
	if f.inverted {
		return n.Else != nil && slices.Contains(use.around, syntax.Node(n.Else)) || s.leaves(n.Then, failed, use)
	}
	return inThen || n.Else != nil && len(n.Else.Cond) == 0 && s.leaves(n.Else.Then, failed, use)
}

func holdsNode(stmts []*syntax.Stmt, n syntax.Node) bool {
	return slices.ContainsFunc(stmts, func(stmt *syntax.Stmt) bool { return syntax.Node(stmt) == n })
}

// lastOfPipe is what stands around the pipe a command ends, whose status is the pipe's; a command
// before the end of a pipe has no status anyone sees.
func lastOfPipe(around []syntax.Node) ([]syntax.Node, bool) {
	for i := len(around) - 1; i >= 0; i-- {
		switch n := around[i].(type) {
		case *syntax.Stmt:
		case *syntax.BinaryCmd:
			if !isPipe(n) {
				return around, true
			}
			if childOf(around, i) != syntax.Node(n.Y) {
				return nil, false
			}
			around = around[:i]
		default:
			return around, true
		}
	}
	return around, true
}

// leaves is whether these statements, run after a failure, end what the later run is in.
func (s script) leaves(stmts []*syntax.Stmt, failed, use run) bool {
	for _, stmt := range stmts {
		if slices.Contains(use.around, syntax.Node(stmt)) {
			return false
		}
		switch n := stmt.Cmd.(type) {
		case *syntax.Block:
			if s.leaves(n.Stmts, failed, use) {
				return true
			}
		case *syntax.CallExpr:
			if len(n.Args) > 0 && s.ends(plain(n.Args[0]), failed, use) {
				return true
			}
		}
	}
	return false
}

// ends is whether a command by this name ends what the later run is in: the script, the function
// call or the turn of a loop that both are in, or a function made here that ends the script.
func (s script) ends(name string, failed, use run) bool {
	switch name {
	case "exit":
		return true
	case "return":
		call := failed.path[:len(failed.path)-1]
		return len(use.path) > len(call) && slices.Equal(call, use.path[:len(call)])
	case "continue", "break":
		for _, n := range slices.Backward(failed.around) {
			switch n.(type) {
			case *syntax.ForClause, *syntax.WhileClause:
				return slices.Contains(use.around, n)
			}
		}
		return false
	}
	return slices.ContainsFunc(s.commands, func(c command) bool {
		return c.name == "exit" && c.in != nil && c.in.Name.Value == name && !inBranch(c)
	})
}

// inBranch is a command that something inside its function decides on.
func inBranch(c command) bool {
	return !surely(c.around[slices.Index(c.around, syntax.Node(c.in))+1:], nil)
}

// strict is whether a failure ends the script where a run stands: set -e has surely been run, and
// nothing that may have been run since takes it back.
func (s script) strict(at run) bool {
	type made struct {
		on bool
		run
	}
	var before []made
	for _, c := range s.commands {
		on, says := setsStrict(c)
		if !says {
			continue
		}
		for _, r := range s.runsOf(c.place(), 0) {
			if slices.Compare(r.path, at.path) < 0 && !inOwnShell(r.around, at.around) && (!on || surely(r.around, at.around)) {
				before = append(before, made{on, r})
			}
		}
	}
	if len(before) == 0 {
		return false
	}
	return slices.MaxFunc(before, func(a, b made) int { return slices.Compare(a.path, b.path) }).on
}

// setsStrict is whether a command turns set -e on or off, and which.
func setsStrict(c command) (on, says bool) {
	if c.name != "set" {
		return false, false
	}
	for i, arg := range c.args {
		if arg == "--" {
			break
		}
		named := i > 0 && arg == "errexit"
		switch {
		case ofCluster(arg, "e"), named && strings.HasPrefix(c.args[i-1], "-"):
			on, says = true, true
		case strings.HasPrefix(arg, "+") && strings.Contains(arg, "e"), named:
			on, says = false, true
		}
	}
	return on, says
}
