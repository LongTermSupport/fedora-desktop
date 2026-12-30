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
	return !s.sumsItself(file) && slices.ContainsFunc(s.commands, func(c command) bool {
		return checksSum(c) && s.namesInSum(c, file) && s.ranAfter(c, from) && s.stops(c, use)
	})
}

// longValued are curl's long options that take the next word. After one that is not here the word
// counts as an address, which clears less.
var longValued = []string{
	"--output", "--output-dir", "--header", "--user", "--user-agent", "--retry", "--retry-delay", "--retry-max-time",
	"--connect-timeout", "--max-time", "--proto", "--proto-redir", "--cacert", "--write-out", "--data", "--request", "--max-redirs",
}

// tellsByStatus is a curl whose exit status tells of an HTTP error, though it writes the error
// page. The status of a curl given several addresses is the last one's only.
func tellsByStatus(args []string) bool {
	addresses := 0
	for i := 0; i < len(args); i++ {
		switch arg := args[i]; {
		case arg == "--no-fail" || endsOperation(arg):
			return false
		case takesNext(arg, valueLetters, longValued):
			i++
		case arg == "--url":
			addresses++
			i++
		case !strings.HasPrefix(arg, "-") || strings.HasPrefix(arg, "--url="):
			addresses++
		}
	}
	several := slices.ContainsFunc(args, func(arg string) bool {
		return strings.Contains(arg, "://") && strings.ContainsAny(strings.ReplaceAll(arg, "${", ""), "{[")
	})
	return addresses == 1 && !several && slices.Contains(args, "--fail-with-body")
}

var sumProgram = regexp.MustCompile(`^(sha(1|224|256|384|512)|b2)sum$|^shasum$`)

func checksSum(c command) bool {
	return sumProgram.MatchString(c.name) &&
		slices.ContainsFunc(c.args, func(arg string) bool { return arg == "--check" || ofCluster(arg, "c") })
}

// sumsItself is whether the script makes a sum of the file, which a check of it would then pass.
func (s script) sumsItself(file string) bool {
	return slices.ContainsFunc(s.commands, func(c command) bool {
		return sumProgram.MatchString(c.name) && readsFile(c, file)
	})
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
	inverted bool          // a ! has made a success of it
	excused  bool          // it is a list's first half, which set -e passes over
	ended    bool          // it is a statement of its own, so only set -e or a trap acts on it
	at       []syntax.Node // what stands around that statement
}

func (s script) stopsRun(failed, use run) bool {
	around := s.outOfPipe(failed, use)
	var f failure
	for i := len(around) - 1; i >= 0; i-- {
		_, inherits := around[i].(*syntax.Subshell)
		if !inherits && startsShell(around[i]) && !slices.Contains(use.around, around[i]) {
			if f.ended || !handsOn(around, i) {
				return false
			}
			continue
		}
		if v := s.outward(&f, around, i, failed, use); v != undecided {
			return v == stopped && !inOwnShell(around[:i+1], use.around)
		}
	}
	return s.strict(failed, use) || s.trapped(f, failed, use)
}

// startsShell is a node whose commands run in a shell of their own.
func startsShell(n syntax.Node) bool {
	switch n := n.(type) {
	case *syntax.Subshell, *syntax.CmdSubst, *syntax.ProcSubst, *syntax.CoprocClause:
		return true
	case *syntax.Stmt:
		return n.Background
	}
	return false
}

// handsOn is whether a failure at the end of a substitution is the status of the command it stands
// in: an assignment of nothing else.
func handsOn(around []syntax.Node, at int) bool {
	sub, ok := around[at].(*syntax.CmdSubst)
	if !ok || childOf(around, at) != syntax.Node(sub.Stmts[len(sub.Stmts)-1]) {
		return false
	}
	for _, n := range slices.Backward(around[:at]) {
		switch n := n.(type) {
		case *syntax.DblQuoted:
			ok = len(n.Parts) == 1
		case *syntax.Word:
			ok = len(n.Parts) == 1
		case *syntax.Assign:
		case *syntax.CallExpr:
			return len(n.Args) == 0 && len(n.Assigns) == 1
		default:
			return false
		}
		if !ok {
			return false
		}
	}
	return false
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
		if n.Negated && f.ended {
			return passedOver // set -e does nothing inside what a ! turns round
		}
		f.inverted = f.inverted != n.Negated
		return undecided
	case *syntax.DblQuoted, *syntax.Word, *syntax.Assign, *syntax.CallExpr:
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
			last := child == syntax.Node(n.Cond[len(n.Cond)-1])
			again := n.Until != f.inverted && last && !f.ended && !holdsCall(n, "break")
			return settled(again && !slices.ContainsFunc(use.around, func(u syntax.Node) bool { return holdsNode(n.Do, u) }))
		}
	case *syntax.Block:
		if child == syntax.Node(n.Stmts[len(n.Stmts)-1]) {
			return undecided // its status is the group's, or the function's
		}
	case *syntax.Subshell:
		if child == syntax.Node(n.Stmts[len(n.Stmts)-1]) {
			return undecided // its status is the subshell's
		}
	}
	if !f.ended && (f.inverted || f.excused) {
		return passedOver
	}
	if !f.ended {
		*f = failure{ended: true, at: around[:i+1]}
	}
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

// outOfPipe is what stands around the pipe a command is part of, where its failure is the pipe's: it
// ends the pipe, or pipefail is on and the later run is not in the pipe itself. Any other command
// keeps the pipe around it, where outOfList passes over its failure.
func (s script) outOfPipe(failed, use run) []syntax.Node {
	around := failed.around
	for i := len(around) - 1; i >= 0; i-- {
		switch n := around[i].(type) {
		case *syntax.Stmt:
		case *syntax.BinaryCmd:
			last := childOf(around, i) == syntax.Node(n.Y)
			if !isPipe(n) || !last && (slices.Contains(use.around, syntax.Node(n)) || !s.lastSays(pipefail.set, failed, nil)) {
				return around
			}
			around = around[:i]
		default:
			return around
		}
	}
	return around
}

// leaves is whether these statements, run after a failure, end what the later run is in.
func (s script) leaves(stmts []*syntax.Stmt, failed, use run) bool {
	for _, stmt := range stmts {
		if slices.Contains(use.around, syntax.Node(stmt)) {
			return false
		}
		if stmt.Background {
			continue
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
	if made := s.functions[name]; len(made) > 0 {
		return !slices.ContainsFunc(made, func(fn *syntax.FuncDecl) bool { return !s.exits([]*syntax.Stmt{fn.Body}) })
	}
	switch name {
	case "exit":
		return true
	case "return":
		call := failed.path[:len(failed.path)-1]
		inner := lastFunction(failed.around)
		return len(call) > 0 && len(use.path) > len(call) && slices.Equal(call, use.path[:len(call)]) &&
			(inner < 0 || slices.Contains(use.around, failed.around[inner]))
	case "continue", "break":
		for _, n := range slices.Backward(failed.around) {
			switch n.(type) {
			case *syntax.ForClause, *syntax.WhileClause:
				return slices.Contains(use.around, n)
			}
		}
		return false
	}
	return false
}

// exits is whether these statements of a function surely end the script: an exit in the function's
// own shell that no return may come before.
func (s script) exits(stmts []*syntax.Stmt) bool {
	for _, stmt := range stmts {
		if stmt.Background {
			continue
		}
		switch n := stmt.Cmd.(type) {
		case *syntax.Block:
			if s.exits(n.Stmts) {
				return true
			}
		case *syntax.CallExpr:
			if len(n.Args) > 0 && plain(n.Args[0]) == "exit" && len(s.functions["exit"]) == 0 {
				return true
			}
		}
		if holdsCall(stmt, "return") {
			return false
		}
	}
	return false
}

// holdsCall is whether a command by this name stands anywhere inside.
func holdsCall(in syntax.Node, name string) bool {
	found := false
	syntax.Walk(in, func(n syntax.Node) bool {
		if call, ok := n.(*syntax.CallExpr); ok && len(call.Args) > 0 && plain(call.Args[0]) == name {
			found = true
		}
		return true
	})
	return found
}

// inheritsStrict is whether a set -e run in one place holds in another: bash drops it in $(...).
func inheritsStrict(set, at []syntax.Node) bool {
	return !slices.ContainsFunc(at, func(n syntax.Node) bool {
		_, ok := n.(*syntax.CmdSubst)
		return ok && !slices.Contains(set, n)
	})
}

// strict is whether a failure ends the shell the later run is in: set -e has surely been run there,
// and nothing that may have been run since takes it back.
func (s script) strict(at, use run) bool {
	return s.lastSays(errexit.set, at, func(set run) bool {
		return !inOwnShell(set.around, use.around) && inheritsStrict(set.around, use.around)
	})
}

// trapped is whether a trap on ERR ends the shell the later run is in. A function and a shell inside
// do not have the trap of the script around them unless errtrace is on.
func (s script) trapped(f failure, at, use run) bool {
	return s.lastSays(s.trapsFailure, at, func(set run) bool {
		if inOwnShell(set.around, use.around) {
			return false
		}
		call := set.path[:len(set.path)-1]
		sameCall := len(at.path) > len(call) && slices.Equal(call, at.path[:len(call)])
		inside := slices.ContainsFunc(f.at, func(n syntax.Node) bool {
			own := sameCall && slices.Contains(set.around, n)
			return !own && (startsShell(n) || s.isBody(n))
		})
		return !inside || s.lastSays(errtrace.set, at, func(set run) bool { return len(set.path) == 1 })
	})
}

// isBody is a function's body, which stands around what a call of the function runs.
func (s script) isBody(n syntax.Node) bool {
	for _, made := range s.functions {
		if slices.ContainsFunc(made, func(fn *syntax.FuncDecl) bool { return syntax.Node(fn.Body) == n }) {
			return true
		}
	}
	return false
}

// trapsFailure is whether a command sets or takes back the trap on ERR, and whether the one it sets
// surely ends the script.
func (s script) trapsFailure(c command) (on, says bool) {
	words := c.args
	if len(words) > 0 && words[0] == "--" {
		words = words[1:]
	}
	if c.name != "trap" || !slices.ContainsFunc(words, func(w string) bool { return strings.EqualFold(w, "ERR") }) {
		return false, false
	}
	if len(words) == 1 || len(words) >= len(c.call.Args) {
		return false, true
	}
	_, file, err := parse(s.unquoted(c.call.Args[len(c.call.Args)-len(words)]))
	if err != nil {
		return false, true
	}
	for _, stmt := range file.Stmts {
		if s.exits([]*syntax.Stmt{stmt}) || s.callsExit(stmt) {
			return true, true
		}
		if holdsCall(stmt, "return") {
			break
		}
	}
	return false, true
}

// callsExit is a call of a function made here that surely ends the script.
func (s script) callsExit(stmt *syntax.Stmt) bool {
	call, ok := stmt.Cmd.(*syntax.CallExpr)
	if !ok || stmt.Background || len(call.Args) == 0 {
		return false
	}
	name := plain(call.Args[0])
	return len(s.functions[name]) > 0 && s.ends(name, run{}, run{})
}

// lastSays is whether the last command run before a place that turns something on or off surely
// turned it on there. One that turns it on counts only where it lasts.
func (s script) lastSays(sets func(command) (on, says bool), at run, lasts func(set run) bool) bool {
	type made struct {
		on bool
		run
	}
	var before []made
	for _, c := range s.commands {
		on, says := sets(c)
		if !says {
			continue
		}
		for _, r := range s.runsOf(c.place(), 0) {
			holds := surely(r.around, at.around) && (lasts == nil || lasts(r))
			if slices.Compare(r.path, at.path) < 0 && !inOwnShell(r.around, at.around) && (!on || holds) {
				before = append(before, made{on, r})
			}
		}
	}
	if len(before) == 0 {
		return false
	}
	return slices.MaxFunc(before, func(a, b made) int { return slices.Compare(a.path, b.path) }).on
}

// shellOption is an option of bash by its long name and its letter, if it has one.
type shellOption struct{ name, letter string }

var (
	errexit  = shellOption{"errexit", "e"}
	errtrace = shellOption{"errtrace", "E"}
	pipefail = shellOption{name: "pipefail"}
)

// set is whether a command turns the option on or off, and which. A shopt that names it is taken to
// turn it off.
func (o shellOption) set(c command) (on, says bool) {
	if c.name == "shopt" {
		return false, slices.Contains(c.args, o.name)
	}
	if c.name != "set" {
		return false, false
	}
	for i, arg := range c.args {
		if arg == "--" {
			break
		}
		named, lettered := i > 0 && arg == o.name, o.letter != "" && strings.Contains(arg, o.letter)
		switch {
		case lettered && ofCluster(arg, o.letter), named && strings.HasPrefix(c.args[i-1], "-"):
			on, says = true, true
		case lettered && strings.HasPrefix(arg, "+"), named:
			on, says = false, true
		}
	}
	return on, says
}
