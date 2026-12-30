package fetchfail

import (
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"mvdan.cc/sh/v3/syntax"
)

// valueLetters are curl's short options that take a value, which ends a cluster.
const valueLetters = "AbcCdDeEFhHKmoPQrtTuUwxXyYz"

// held is a word that is one variable, or every element of an array, with a default or without, or
// with a word that stands in its place when it is set.
var held = regexp.MustCompile(`^\$(?:([A-Za-z_]\w*)|\{(\w+)(?:\[[@*]\])?(?::?(?:-.*|\+(.*)))?\})$`)

// heldName is the variable whose value a word is, or nothing.
func heldName(word string) string {
	parts := held.FindStringSubmatch(word)
	if parts == nil {
		return ""
	}
	name := parts[1] + parts[2]
	if strings.Contains(word, "+") && heldName(parts[3]) != name {
		return ""
	}
	return name
}

// endsOperation is the option after which curl's options are for another address.
func endsOperation(arg string) bool { return arg == "--next" || hasFlag(arg, ":") }

// told is whether the script shows this curl told to write no error page, each time it runs it.
func (s script) told(curl command) bool {
	for _, r := range s.runsOf(curl.place(), 0) {
		if !s.toldBy(curl.args, r, 0) {
			return false
		}
	}
	return true
}

// toldBy is whether these words hold the option where a run stands. An array or a variable the
// script does not surely fill with it shows nothing, so it does not clear the curl. Each of several
// operations needs its own.
func (s script) toldBy(args []string, at run, depth int) bool {
	told := false
	for i := 0; i < len(args) && depth < maxDepth; i++ {
		arg := args[i]
		switch {
		case arg == "--fail-with-body" || arg == "--no-fail":
			told = false // a curl that takes both of the first may keep the later one
		case arg == "--fail" || hasFlag(arg, "f"):
			told = true
		case heldName(arg) != "":
			told = told || s.filledToFail(heldName(arg), at, depth)
		}
		if endsOperation(arg) {
			if !told {
				return false
			}
			told = false
		}
		if takesNext(arg, valueLetters, nil) {
			i++
		}
	}
	return told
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

// filling is one assignment to an array or a variable, by the words it gives.
type filling struct {
	words []string
	adds  bool   // it keeps what was there
	slot  string // the place in the array it writes over, as written
	place place
}

// place is where something stands in the script, with the nodes around it.
type place struct {
	at     int
	around []syntax.Node
}

// localName is a name a function keeps to itself.
type localName struct {
	fn   syntax.Node
	name string
}

// fill notes an assignment that lasts: not one made for a single command.
func (s *script) fill(n *syntax.Assign, around []syntax.Node) {
	declared := false
	switch parent := around[len(around)-1].(type) {
	case *syntax.CallExpr:
		if len(parent.Args) > 0 {
			return
		}
	case *syntax.DeclClause:
		if inner := lastFunction(around); inner >= 0 && slices.Contains([]string{"local", "declare", "typeset"}, parent.Variant.Value) {
			declared = true
			s.locals[localName{around[inner], n.Name.Value}] = true
		}
	}
	if n.Naked && !declared {
		return
	}
	f := filling{adds: n.Append, place: place{int(n.Pos().Offset()), around}}
	if n.Index != nil && !n.Append {
		f.slot = "(a place nothing here can read)"
		if word, ok := n.Index.(*syntax.Word); ok {
			f.slot = plain(word)
		}
		if strings.HasPrefix(f.slot, "${#") {
			f.adds, f.slot = true, ""
		}
	}
	if n.Array != nil {
		for _, e := range n.Array.Elems {
			f.words = append(f.words, plain(e.Value))
		}
	} else {
		f.words = strings.Fields(plain(n.Value))
	}
	s.fillings[n.Name.Value] = append(s.fillings[n.Name.Value], f)
}

// run is one time a place is run: the calls that lead to it and the place itself, by where they
// stand, so runs compare in the order they happen; and the nodes around it, a called function's
// inside put where the call is.
type run struct {
	path   []int
	around []syntax.Node
}

// runsOf are the runs of a place. One in a function nothing here calls is run after the script.
func (s script) runsOf(p place, depth int) []run {
	inner := lastFunction(p.around)
	if inner < 0 {
		return []run{{[]int{p.at}, p.around}}
	}
	var runs []run
	for _, c := range s.commands {
		if depth == maxDepth || !calls(c, p.around[inner]) {
			continue
		}
		for _, r := range s.runsOf(c.place(), depth+1) {
			runs = append(runs, run{
				append(slices.Clone(r.path), p.at),
				append(slices.Clone(r.around), p.around[inner+1:]...),
			})
		}
	}
	if runs == nil {
		return []run{{[]int{math.MaxInt, p.at}, p.around}}
	}
	return runs
}

func calls(c command, fn syntax.Node) bool {
	f, ok := fn.(*syntax.FuncDecl)
	return ok && c.name == f.Name.Value && !slices.Contains(c.around, fn)
}

func lastFunction(around []syntax.Node) int {
	for i, n := range slices.Backward(around) {
		if _, ok := n.(*syntax.FuncDecl); ok {
			return i
		}
	}
	return -1
}

// reaches is whether what an assignment gives is still there in the function a later run is in: a
// function's own name ends with the call that made it.
func (s script) reaches(name string, f filling, made, at run) bool {
	inner := lastFunction(f.place.around)
	if inner < 0 || !s.locals[localName{f.place.around[inner], name}] {
		return true
	}
	call := made.path[:len(made.path)-1]
	return len(at.path) > len(call) && slices.Equal(call, at.path[:len(call)])
}

// filledToFail is whether a name surely holds the option at a run: an assignment that has surely
// been made gives it, and none that may have been made since takes it away.
func (s script) filledToFail(name string, at run, depth int) bool {
	type made struct {
		by filling
		run
	}
	var before []made
	for _, f := range s.fillings[name] {
		for _, r := range s.runsOf(f.place, 0) {
			if slices.Compare(r.path, at.path) < 0 && !inOwnShell(r.around, at.around) && s.reaches(name, f, r, at) {
				before = append(before, made{f, r})
			}
		}
	}
	slices.SortStableFunc(before, func(a, b made) int { return slices.Compare(a.path, b.path) })
	holds := false
	var whole []string
	for _, m := range before {
		gives := s.toldBy(m.by.words, m.run, depth+1)
		sure := surely(m.around, at.around)
		switch {
		case m.by.adds:
			holds = holds || gives && sure
		case m.by.slot != "":
			at, err := strconv.Atoi(m.by.slot)
			spares := err == nil && (at >= len(whole) || !s.toldBy(whole[at:at+1], m.run, depth+1))
			holds = gives && sure || holds && (gives || spares)
		default:
			holds = gives && (holds || sure)
			whole = m.by.words
		}
	}
	return holds
}

// childOf is the node a list has inside the one at this place, if any.
func childOf(around []syntax.Node, at int) syntax.Node {
	if at+1 < len(around) {
		return around[at+1]
	}
	return nil
}

// inOwnShell is an assignment made in a shell of its own that the later run is not in.
func inOwnShell(made, later []syntax.Node) bool {
	for i, n := range made {
		apart := false
		switch n := n.(type) {
		case *syntax.Subshell, *syntax.CmdSubst, *syntax.ProcSubst:
			apart = !slices.Contains(later, n)
		case *syntax.Stmt:
			apart = n.Background && !slices.Contains(later, syntax.Node(n))
		case *syntax.BinaryCmd:
			apart = isPipe(n) && !slices.Contains(later, childOf(made, i))
		}
		if apart {
			return true
		}
	}
	return false
}

// surely is whether nothing the later run does not share decides that the assignment is made.
func surely(made, later []syntax.Node) bool {
	for i, n := range made {
		child, at := childOf(made, i), slices.Index(later, n)
		maybe := false
		switch n := n.(type) {
		case *syntax.IfClause:
			maybe = at < 0 || inElse(n, child) != inElse(n, childOf(later, at))
		case *syntax.CaseItem, *syntax.WhileClause, *syntax.ForClause, *syntax.FuncDecl:
			maybe = at < 0
		case *syntax.BinaryCmd:
			maybe = child == syntax.Node(n.Y) && !slices.Contains(later, child)
		}
		if maybe {
			return false
		}
	}
	return true
}

func inElse(n *syntax.IfClause, child syntax.Node) bool {
	return n.Else != nil && child == syntax.Node(n.Else)
}
