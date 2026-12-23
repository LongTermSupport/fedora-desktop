// Package probeexit is the shell half of the rule probe-exit-read-as-answer-shell (CLAUDE/QA.md):
// a probe whose answer is read from its exit status alone, where a non-zero status that the
// probe or the command carrying it can also give for its own failure is read as the negative
// answer, or where the failure is turned into a negative value. It judges a script over its
// mvdan.cc/sh syntax tree. Shell files, the scripts plays run (shell, command, raw) and the bash
// plays write (copy content, blockinfile blocks, templates) are all judged by it.
package probeexit

import (
	"fmt"
	"path"
	"slices"
	"strings"

	"mvdan.cc/sh/v3/syntax"
)

// The forms of a site, as its findings and the census name them.
const (
	FormProbe    = "probe"    // a probe's exit tested
	FormPipe     = "pipe"     // a producer piped into a filter whose exit is tested
	FormValue    = "value"    // a command's failure turned into a negative value
	FormCapture  = "capture"  // a captured probe or pipeline whose failure is lost
	FormFunction = "function" // a probe's exit returned as a function's answer
)

// The verdicts of a site.
const (
	VerdictFinding    = "finding"
	VerdictFailClosed = "fail-closed" // every non-zero ends the run
	VerdictNarrowed   = "narrowed"    // the exit or output is split by what the program said
	VerdictHeld       = "held"        // a capture under errexit and pipefail, alone in an assignment
)

// Site is one place the rule judged: a probe's exit or output read.
type Site struct {
	Line    int
	Form    string
	Probe   string
	Verdict string
}

// Finding is a site the rule reports.
type Finding = Site

// fixtureMark ends a fixture line the rule must report.
const fixtureMark = "# finding"

// FixtureMarks are the lines of a fixture that end in the finding mark.
func FixtureMarks(text string) []int {
	var marks []int
	for i, line := range strings.Split(text, "\n") {
		if strings.HasSuffix(strings.TrimSpace(line), fixtureMark) {
			marks = append(marks, i+1)
		}
	}
	return marks
}

// Findings are the sites of a bash script the rule reports. A script that does not parse is an
// error: a rule that could not read it has not judged it.
func Findings(text string) ([]Finding, error) {
	sites, err := Sites(text)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(sites, func(s Site) bool { return s.Verdict != VerdictFinding }), nil
}

// FindingsInTemplate is Findings over a script that holds Jinja (a play's script, a template).
func FindingsInTemplate(text string) ([]Finding, error) {
	return Findings(JinjaAsWords(text))
}

// SitesInTemplate is Sites over a script that holds Jinja.
func SitesInTemplate(text string) ([]Site, error) {
	return Sites(JinjaAsWords(text))
}

// Sites are every place of a bash script where the rule judged a probe, each with its verdict.
func Sites(text string) ([]Site, error) {
	file, err := syntax.NewParser(syntax.Variant(syntax.LangBash)).Parse(strings.NewReader(text), "")
	if err != nil {
		return nil, fmt.Errorf("cannot parse as bash: %w", err)
	}
	j := &judge{
		handled: map[syntax.Node]bool{}, plain: map[*syntax.CmdSubst]bool{}, funcProbes: map[string]bool{},
		funcs: map[string]*syntax.FuncDecl{}, asserted: map[*syntax.CmdSubst]bool{},
	}
	j.settings(file)
	j.probeFunctions(file)
	syntax.Walk(file, j.visit)
	inner, err := heredocSites(file)
	if err != nil {
		return nil, err
	}
	j.sites = append(j.sites, inner...)
	slices.SortStableFunc(j.sites, func(a, b Site) int { return a.Line - b.Line })
	return slices.Compact(j.sites), nil
}

// setting is a `set` that turns errexit or pipefail on or off from its offset.
type setting struct {
	offset uint
	option string
	on     bool
}

type judge struct {
	sites   []Site
	handled map[syntax.Node]bool
	plain   map[*syntax.CmdSubst]bool
	sets    []setting
	// funcProbes are the functions of the script whose answer is a probe's exit: a call of one
	// is judged as the probe it returns.
	funcProbes map[string]bool
	// funcs are the script's functions by name.
	funcs map[string]*syntax.FuncDecl
	// asserted are the captures passed as the actual of an equality check (assertion).
	asserted map[*syntax.CmdSubst]bool
	// zeroStatus is that the non-zero path being judged starts with $? at 0 (the then of a
	// negated condition), so a bare exit or return there is a success.
	zeroStatus bool
}

// probeFunctions finds the functions whose last statement answers with a probe's exit, to a
// fixed point, since such a function may end in a call of another.
func (j *judge) probeFunctions(file *syntax.File) {
	var funcs []*syntax.FuncDecl
	syntax.Walk(file, func(node syntax.Node) bool {
		if f, ok := node.(*syntax.FuncDecl); ok {
			funcs = append(funcs, f)
			j.funcs[f.Name.Value] = f
		}
		return true
	})
	for grew := true; grew; {
		grew = false
		for _, f := range funcs {
			if _, at := j.functionProbe(f); at != nil && !j.funcProbes[f.Name.Value] {
				j.funcProbes[f.Name.Value] = true
				grew = true
			}
		}
	}
}

// settings records every `set` of errexit and pipefail, and every command substitution that is
// the whole value of a plain assignment statement.
func (j *judge) settings(file *syntax.File) {
	syntax.Walk(file, func(node syntax.Node) bool {
		n, ok := node.(*syntax.CallExpr)
		if !ok {
			return true
		}
		if len(n.Args) == 0 {
			for _, a := range n.Assigns {
				if cs := soleSubst(a.Value); cs != nil {
					j.plain[cs] = true
				}
			}
			return true
		}
		if lit(n.Args[0]) == "set" {
			j.readSet(n)
		}
		return true
	})
}

func (j *judge) readSet(call *syntax.CallExpr) {
	args := words(call.Args[1:])
	for i, a := range args {
		if len(a) < 2 || (a[0] != '-' && a[0] != '+') {
			continue
		}
		on := a[0] == '-'
		flags := a[1:]
		if strings.Contains(flags, "e") {
			j.sets = append(j.sets, setting{call.Pos().Offset(), "errexit", on})
		}
		if strings.Contains(flags, "o") && i+1 < len(args) {
			switch args[i+1] {
			case "pipefail", "errexit":
				j.sets = append(j.sets, setting{call.Pos().Offset(), args[i+1], on})
			}
		}
	}
}

// inEffect is whether an option is on at an offset, by the last `set` before it.
func (j *judge) inEffect(option string, offset uint) bool {
	on := false
	for _, s := range j.sets {
		if s.offset < offset && s.option == option {
			on = s.on
		}
	}
	return on
}

func (j *judge) add(pos syntax.Pos, form, probe, verdict string) {
	j.sites = append(j.sites, Site{Line: int(pos.Line()), Form: form, Probe: probe, Verdict: verdict})
}

func (j *judge) visit(node syntax.Node) bool {
	switch n := node.(type) {
	case *syntax.IfClause:
		j.ifClause(n)
	case *syntax.WhileClause:
		j.whileClause(n)
	case *syntax.BinaryCmd:
		if j.handled[n] {
			return true
		}
		switch n.Op {
		case syntax.OrStmt:
			j.handled[n] = true
			j.status(n.X, []*syntax.Stmt{n.Y})
		case syntax.AndStmt:
			j.handled[n] = true
			j.status(n.X, nil)
		case syntax.Pipe, syntax.PipeAll:
		}
	case *syntax.FuncDecl:
		j.function(n)
	case *syntax.CallExpr:
		j.assertion(n)
	case *syntax.CmdSubst:
		j.capture(n)
	}
	return true
}

// ifClause judges each condition: its non-zero runs the else (nothing, an elif or an else), or
// the then of a negated condition.
func (j *judge) ifClause(c *syntax.IfClause) {
	for ; c != nil && len(c.Cond) > 0; c = c.Else {
		cond := c.Cond[len(c.Cond)-1]
		switch {
		case cond.Negated:
			j.zeroStatus = true
			j.status(cond, c.Then)
			j.zeroStatus = false
		case c.Else != nil && len(c.Else.Cond) == 0:
			j.status(cond, c.Else.Then)
		default:
			j.status(cond, nil)
		}
	}
}

// whileClause judges a loop's condition whose non-zero ends the loop and lets the run go on.
func (j *judge) whileClause(w *syntax.WhileClause) {
	if len(w.Cond) == 0 {
		return
	}
	cond := w.Cond[len(w.Cond)-1]
	if w.Until == cond.Negated {
		j.status(cond, nil)
	}
}

// function judges a function whose answer is a probe's exit, at the statement that gives it.
func (j *judge) function(f *syntax.FuncDecl) {
	if p, at := j.functionProbe(f); at != nil {
		j.add(at.Pos(), FormFunction, p, VerdictFinding)
	}
}

// functionProbe is the probe whose exit a function returns as its answer, and the statement
// that runs it: the last statement is a probe, a pipeline into a filter, a pipeline from a
// probe whose failure pipefail does not carry (the function's output is then its answer), a
// list whose last command is one of these, or an if one of whose branches ends in one.
func (j *judge) functionProbe(f *syntax.FuncDecl) (string, *syntax.Stmt) {
	block, ok := f.Body.Cmd.(*syntax.Block)
	if !ok || len(block.Stmts) == 0 {
		return "", nil
	}
	return j.answerProbe(block.Stmts[len(block.Stmts)-1])
}

func (j *judge) answerProbe(s *syntax.Stmt) (string, *syntax.Stmt) {
	if s.Negated {
		return "", nil
	}
	switch c := s.Cmd.(type) {
	case *syntax.CallExpr:
		if p, ok := j.probeOf(c); ok {
			return p, s
		}
	case *syntax.IfClause:
		for ; c != nil; c = c.Else {
			if len(c.Then) == 0 {
				continue
			}
			if p, at := j.answerProbe(c.Then[len(c.Then)-1]); at != nil {
				return p, at
			}
		}
	case *syntax.BinaryCmd:
		if p, ok := j.binaryAnswer(s, c); ok {
			return p, s
		}
	}
	return "", nil
}

// binaryAnswer is the probe a list's last command or a pipeline gives as a function's answer.
func (j *judge) binaryAnswer(s *syntax.Stmt, c *syntax.BinaryCmd) (string, bool) {
	switch c.Op {
	case syntax.AndStmt, syntax.OrStmt:
		p, at := j.answerProbe(c.Y)
		return p, at != nil
	case syntax.Pipe, syntax.PipeAll:
		if p, ok := pipeProbe(c); ok {
			j.handled[c] = true
			return p, true
		}
		if p, ok := pipeProducer(c); ok && j.probeStage(c) && !j.inEffect("pipefail", s.Pos().Offset()) {
			return p, true
		}
	}
	return "", false
}

// probeStage is that a pipeline's first stage is a probe (not merely a producer).
func (j *judge) probeStage(b *syntax.BinaryCmd) bool {
	c, ok := pipeStages(b)[0].Cmd.(*syntax.CallExpr)
	if !ok {
		return false
	}
	_, isProbe := j.probeOf(c)
	return isProbe
}

// status judges a statement whose exit is read: neg is what runs on its non-zero (nil: nothing,
// the guarded action is skipped).
func (j *judge) status(stmt *syntax.Stmt, neg []*syntax.Stmt) {
	switch c := stmt.Cmd.(type) {
	case *syntax.BinaryCmd:
		j.handled[c] = true
		switch c.Op {
		case syntax.AndStmt, syntax.OrStmt:
			j.status(c.X, neg)
			j.status(c.Y, neg)
		case syntax.Pipe, syntax.PipeAll:
			if p, ok := pipeProbe(c); ok {
				j.judgeSite(stmt.Pos(), FormPipe, p, neg, nil)
			}
		}
	case *syntax.Block:
		if len(c.Stmts) > 0 {
			j.status(c.Stmts[len(c.Stmts)-1], neg)
		}
	case *syntax.Subshell:
		if len(c.Stmts) > 0 {
			j.status(c.Stmts[len(c.Stmts)-1], neg)
		}
	case *syntax.CallExpr:
		j.call(stmt, c, neg)
	}
}

// call judges a simple command whose exit is read.
func (j *judge) call(stmt *syntax.Stmt, c *syntax.CallExpr, neg []*syntax.Stmt) {
	if len(c.Args) == 0 {
		j.assignment(stmt, c, neg)
		return
	}
	if p, ok := j.probeOf(c); ok {
		j.judgeSite(stmt.Pos(), FormProbe, p, neg, nil)
		return
	}
	name := path.Base(lit(c.Args[0]))
	if !builtins[name] && valueFallback(neg) {
		j.add(stmt.Pos(), FormValue, name, VerdictFinding)
	}
}

// assignment judges `v=$(cmd)` whose exit is read: the substitution's command is the probe.
func (j *judge) assignment(stmt *syntax.Stmt, c *syntax.CallExpr, neg []*syntax.Stmt) {
	var vars []string
	for _, a := range c.Assigns {
		vars = append(vars, a.Name.Value)
	}
	for _, a := range c.Assigns {
		cs := soleSubst(a.Value)
		if cs == nil || len(cs.Stmts) == 0 {
			continue
		}
		j.handled[cs] = true
		j.captured(stmt.Pos(), cs.Stmts[len(cs.Stmts)-1], neg, vars)
	}
}

// captured judges the command of a substitution whose assignment's exit is read.
func (j *judge) captured(pos syntax.Pos, inner *syntax.Stmt, neg []*syntax.Stmt, vars []string) {
	switch ic := inner.Cmd.(type) {
	case *syntax.CallExpr:
		if p, ok := j.probeOf(ic); ok {
			j.judgeSite(pos, FormProbe, p, neg, vars)
			return
		}
		if len(ic.Args) > 0 && !builtins[path.Base(lit(ic.Args[0]))] && valueFallback(neg) {
			j.add(pos, FormValue, path.Base(lit(ic.Args[0])), VerdictFinding)
		}
	case *syntax.BinaryCmd:
		if ic.Op != syntax.Pipe && ic.Op != syntax.PipeAll {
			return
		}
		j.handled[ic] = true
		if p, ok := pipeProducer(ic); ok {
			j.judgeSite(pos, FormPipe, p, neg, vars)
		}
	}
}

// judgeSite records a probe read: not a finding where every non-zero ends the run, or where the
// non-zero path reads the program's own code or words.
func (j *judge) judgeSite(pos syntax.Pos, form, probe string, neg []*syntax.Stmt, vars []string) {
	switch {
	case failClosed(neg, !j.zeroStatus):
		j.add(pos, form, probe, VerdictFailClosed)
	case narrowed(neg, vars):
		j.add(pos, form, probe, VerdictNarrowed)
	default:
		j.add(pos, form, probe, VerdictFinding)
	}
}

// capture judges a command substitution not read through a status: a probe or a pipeline from
// a producer, whose failure is lost unless it stands alone in an assignment under errexit (and,
// for a pipeline, pipefail).
func (j *judge) capture(cs *syntax.CmdSubst) {
	if j.handled[cs] || len(cs.Stmts) == 0 {
		return
	}
	inner := cs.Stmts[len(cs.Stmts)-1]
	off := cs.Pos().Offset()
	held := j.plain[cs] && j.inEffect("errexit", off)
	if g, ok := oneFileGrep(inner); ok && j.asserted[cs] {
		// A grep that cannot read its file prints nothing, which the check rejects.
		j.add(cs.Pos(), FormCapture, g, VerdictNarrowed)
		return
	}
	switch ic := inner.Cmd.(type) {
	case *syntax.CallExpr:
		if p, ok := j.probeOf(ic); ok {
			j.capturedSite(cs.Pos(), p, held)
		}
	case *syntax.BinaryCmd:
		if ic.Op != syntax.Pipe && ic.Op != syntax.PipeAll {
			return
		}
		if p, ok := pipeProducer(ic); ok {
			j.capturedSite(cs.Pos(), p, held && j.inEffect("pipefail", off))
		}
	}
}

// assertion marks the captures a call passes as the actual of an equality check: the call is of
// a function of the script that compares two of its arguments as text and has a path for their
// mismatch, and the other argument is a literal, non-empty text with no pattern in it.
func (j *judge) assertion(call *syntax.CallExpr) {
	if len(call.Args) == 0 {
		return
	}
	f := j.funcs[lit(call.Args[0])]
	if f == nil {
		return
	}
	for _, pair := range equalityPairs(f) {
		for _, p := range [][2]int{pair, {pair[1], pair[0]}} {
			want, got := p[0], p[1]
			if want >= len(call.Args) || got >= len(call.Args) || !literalText(call.Args[want]) {
				continue
			}
			if cs := soleSubst(call.Args[got]); cs != nil {
				j.asserted[cs] = true
			}
		}
	}
}

// equalityPairs are the positional parameters a function compares as text with = or ==, or !=,
// in an if that has a path for their mismatch.
func equalityPairs(f *syntax.FuncDecl) [][2]int {
	locals := positionalLocals(f)
	var pairs [][2]int
	syntax.Walk(f.Body, func(node syntax.Node) bool {
		c, ok := node.(*syntax.IfClause)
		if !ok || len(c.Cond) == 0 {
			return true
		}
		cond := c.Cond[len(c.Cond)-1]
		x, y, op, ok := textComparison(cond)
		if !ok {
			return true
		}
		equal := op != syntax.TsNoMatch
		if cond.Negated {
			equal = !equal
		}
		mismatchPath := c.Else != nil
		if !equal {
			mismatchPath = len(c.Then) > 0
		}
		a, okA := positional(x, locals)
		b, okB := positional(y, locals)
		if mismatchPath && okA && okB {
			pairs = append(pairs, [2]int{a, b})
		}
		return true
	})
	return pairs
}

// textComparison is the two words and the operator of a condition that compares text: a [[ ]]
// test, or a [ or test command.
func textComparison(s *syntax.Stmt) (x, y *syntax.Word, op syntax.BinTestOperator, ok bool) {
	switch c := s.Cmd.(type) {
	case *syntax.TestClause:
		b, isBin := c.X.(*syntax.BinaryTest)
		if !isBin {
			return nil, nil, 0, false
		}
		wx, okX := b.X.(*syntax.Word)
		wy, okY := b.Y.(*syntax.Word)
		if b.Op == syntax.TsMatchShort || b.Op == syntax.TsMatch || b.Op == syntax.TsNoMatch {
			return wx, wy, b.Op, okX && okY
		}
	case *syntax.CallExpr:
		args := c.Args
		if len(args) == 5 && lit(args[0]) == "[" && lit(args[4]) == "]" || len(args) == 4 && lit(args[0]) == "test" {
			switch lit(args[2]) {
			case "=", "==":
				return args[1], args[3], syntax.TsMatch, true
			case "!=":
				return args[1], args[3], syntax.TsNoMatch, true
			}
		}
	}
	return nil, nil, 0, false
}

// positionalLocals are a function's variables set to one positional parameter (local x="$2").
func positionalLocals(f *syntax.FuncDecl) map[string]int {
	locals := map[string]int{}
	record := func(as []*syntax.Assign) {
		for _, a := range as {
			if a.Name == nil || a.Value == nil {
				continue
			}
			if n, ok := positional(a.Value, nil); ok {
				locals[a.Name.Value] = n
			}
		}
	}
	syntax.Walk(f.Body, func(node syntax.Node) bool {
		switch n := node.(type) {
		case *syntax.DeclClause:
			record(n.Args)
		case *syntax.CallExpr:
			if len(n.Args) == 0 {
				record(n.Assigns)
			}
		}
		return true
	})
	return locals
}

// positional is the positional parameter a word is the plain value of: $2, "${2}", or a local
// set to one.
func positional(w *syntax.Word, locals map[string]int) (int, bool) {
	parts := w.Parts
	if len(parts) == 1 {
		if dq, ok := parts[0].(*syntax.DblQuoted); ok {
			parts = dq.Parts
		}
	}
	if len(parts) != 1 {
		return 0, false
	}
	p, ok := parts[0].(*syntax.ParamExp)
	if !ok || p.Param == nil || p.Excl || p.Length || p.Index != nil || p.Slice != nil || p.Repl != nil || p.Exp != nil {
		return 0, false
	}
	name := p.Param.Value
	if len(name) == 1 && name[0] >= '1' && name[0] <= '9' {
		return int(name[0] - '0'), true
	}
	n, ok := locals[name]
	return n, ok
}

// literalText is a word that is fixed, non-empty text with no pattern character.
func literalText(w *syntax.Word) bool {
	var b strings.Builder
	for _, p := range w.Parts {
		switch n := p.(type) {
		case *syntax.Lit:
			b.WriteString(n.Value)
		case *syntax.SglQuoted:
			b.WriteString(n.Value)
		case *syntax.DblQuoted:
			for _, q := range n.Parts {
				l, ok := q.(*syntax.Lit)
				if !ok {
					return false
				}
				b.WriteString(l.Value)
			}
		default:
			return false
		}
	}
	return b.Len() > 0 && !strings.ContainsAny(b.String(), "*?[")
}

// oneFileGrep is a grep of exactly one file, writing only its stdout: one it cannot read makes
// it print nothing.
func oneFileGrep(s *syntax.Stmt) (string, bool) {
	c, ok := s.Cmd.(*syntax.CallExpr)
	if !ok || s.Negated || len(c.Args) == 0 {
		return "", false
	}
	if slices.ContainsFunc(s.Redirs, func(r *syntax.Redirect) bool { return r.Op == syntax.DplOut || r.Op == syntax.RdrAll }) {
		return "", false
	}
	args := words(c.Args)
	name := path.Base(args[0])
	if !filters[name] || name == "rg" || len(grepFiles(args[1:])) != 1 {
		return "", false
	}
	return name, true
}

func (j *judge) capturedSite(pos syntax.Pos, probe string, held bool) {
	if held {
		j.add(pos, FormCapture, probe, VerdictHeld)
		return
	}
	j.add(pos, FormCapture, probe, VerdictFinding)
}

// soleSubst is the command substitution that is a word's whole value, or nil.
func soleSubst(w *syntax.Word) *syntax.CmdSubst {
	if w == nil {
		return nil
	}
	parts := w.Parts
	if len(parts) == 1 {
		if dq, ok := parts[0].(*syntax.DblQuoted); ok {
			parts = dq.Parts
		}
	}
	if len(parts) != 1 {
		return nil
	}
	if cs, ok := parts[0].(*syntax.CmdSubst); ok {
		return cs
	}
	return nil
}

// pipeStages are a pipeline's commands in order.
func pipeStages(b *syntax.BinaryCmd) []*syntax.Stmt {
	var stages []*syntax.Stmt
	var walk func(s *syntax.Stmt)
	walk = func(s *syntax.Stmt) {
		if bc, ok := s.Cmd.(*syntax.BinaryCmd); ok && (bc.Op == syntax.Pipe || bc.Op == syntax.PipeAll) {
			walk(bc.X)
			walk(bc.Y)
			return
		}
		stages = append(stages, s)
	}
	walk(b.X)
	walk(b.Y)
	return stages
}

// pipeProbe is a pipeline ending in a filter whose exit is the answer, fed by a producer that
// can fail: the producer's failure is the filter's "no match".
func pipeProbe(b *syntax.BinaryCmd) (string, bool) {
	stages := pipeStages(b)
	last := commandName(stages[len(stages)-1])
	if !filters[last] {
		return "", false
	}
	for _, s := range stages[:len(stages)-1] {
		if name, ok := producer(s); ok {
			return name + " | " + last, true
		}
	}
	return "", false
}

// pipeProducer is a pipeline fed by a producer that can fail, whatever its last stage.
func pipeProducer(b *syntax.BinaryCmd) (string, bool) {
	stages := pipeStages(b)
	for _, s := range stages[:len(stages)-1] {
		if name, ok := producer(s); ok {
			return name + " | " + commandName(stages[len(stages)-1]), true
		}
	}
	return "", false
}

// producer is a pipeline stage that runs a program (or a function) that can fail.
func producer(s *syntax.Stmt) (string, bool) {
	c, ok := s.Cmd.(*syntax.CallExpr)
	if !ok || len(c.Args) == 0 {
		return "", false
	}
	args := words(c.Args)
	if args[0] == "command" && len(args) > 1 && !strings.HasPrefix(args[1], "-") {
		// `command git …` runs git, bypassing a function of the same name.
		args = args[1:]
	}
	name := path.Base(args[0])
	switch {
	case trivialProducers[name], builtins[name]:
		return "", false
	case name == "cat" && len(operands(args[1:])) == 0:
		return "", false
	case rewritesStdin(name, args[1:]) && !readsInput(s):
		// It looks at nothing outside the script, so it has no answer to lose.
		return "", false
	}
	return name, true
}

// readsInput is that a stage's stdin is redirected from a file or a command.
func readsInput(s *syntax.Stmt) bool {
	return slices.ContainsFunc(s.Redirs, func(r *syntax.Redirect) bool {
		return r.Op == syntax.RdrIn || r.Op == syntax.RdrInOut
	})
}

func commandName(s *syntax.Stmt) string {
	c, ok := s.Cmd.(*syntax.CallExpr)
	if !ok || len(c.Args) == 0 {
		return ""
	}
	return path.Base(lit(c.Args[0]))
}

// failClosed is a non-zero path that ends the run: an exit or return with a non-zero status
// (or a bare one first, which hands the probe's own status on, unless the path starts at a zero
// status: the then of a negated condition), false, or a die-like call. A path that prints a
// negative answer before it ends is not: the run ends on the answer "no", not on a failure.
func failClosed(neg []*syntax.Stmt, handsStatus bool) bool {
	return endsClosed(neg, handsStatus) == pathClosed
}

// The ends of a non-zero path, as endsClosed reads them.
const (
	pathOpen     = iota // the path goes on
	pathClosed          // the path ends the run on a failure
	pathAnswered        // the path printed a negative answer first
)

func endsClosed(neg []*syntax.Stmt, handsStatus bool) int {
	for i, s := range neg {
		var end int
		switch c := s.Cmd.(type) {
		case *syntax.CallExpr:
			switch {
			case printsAnswer(s, c):
				end = pathAnswered
			case endsRun(c, i == 0 && handsStatus):
				end = pathClosed
			}
		case *syntax.Block:
			end = endsClosed(c.Stmts, i == 0 && handsStatus)
		case *syntax.Subshell:
			end = endsClosed(c.Stmts, i == 0 && handsStatus)
		}
		if end != pathOpen {
			return end
		}
	}
	return pathOpen
}

// endsRun is a command that ends the run with a failure; first is whether it is the first
// command of the path, where a bare exit or return hands the probe's own status on.
func endsRun(c *syntax.CallExpr, first bool) bool {
	if len(c.Args) == 0 {
		return false
	}
	args := words(c.Args)
	name := path.Base(args[0])
	switch name {
	case "exit", "return":
		return len(args) == 1 && first || len(args) > 1 && args[1] != "0"
	case "false":
		return true
	}
	return failWords.MatchString(name)
}

// narrowed is a non-zero path that keeps the exit status ($?) or reads, in a case or a test,
// the status or what the probe printed (a variable it was captured into).
func narrowed(neg []*syntax.Stmt, vars []string) bool {
	found := false
	for _, s := range neg {
		syntax.Walk(s, func(node syntax.Node) bool {
			switch n := node.(type) {
			case *syntax.Assign:
				if n.Value != nil && readsParam(n.Value, "?") {
					found = true
				}
			case *syntax.CaseClause:
				if readsParam(n.Word, append([]string{"?"}, vars...)...) {
					found = true
				}
			case *syntax.TestClause:
				if readsParam(n, append([]string{"?"}, vars...)...) {
					found = true
				}
			}
			return !found
		})
	}
	return found
}

func readsParam(node syntax.Node, names ...string) bool {
	found := false
	syntax.Walk(node, func(n syntax.Node) bool {
		if p, ok := n.(*syntax.ParamExp); ok && p.Param != nil && slices.Contains(names, p.Param.Value) {
			found = true
		}
		return !found
	})
	return found
}

// valueFallback is a non-zero path that only gives a negative answer: it sets a variable to a
// negative value, or prints one, and does nothing else.
func valueFallback(neg []*syntax.Stmt) bool {
	if len(neg) == 0 {
		return false
	}
	negative := false
	for _, s := range neg {
		c, ok := s.Cmd.(*syntax.CallExpr)
		if !ok {
			return false
		}
		says, only := answers(c)
		if !only {
			return false
		}
		negative = negative || says
	}
	return negative
}

// answers is whether a command gives a negative answer (sets a negative value or prints one),
// and whether it does nothing else (a no-op counts as nothing else).
func answers(c *syntax.CallExpr) (negative, only bool) {
	if len(c.Args) == 0 {
		for _, a := range c.Assigns {
			if !negativeValue(lit(a.Value)) {
				return false, false
			}
		}
		return true, true
	}
	args := words(c.Args)
	switch path.Base(args[0]) {
	case ":", "true":
		return false, true
	case "continue", "break":
		// The item or the loop is skipped: the failure is read as "nothing to do here".
		return true, true
	case "echo", "printf":
		says := slices.ContainsFunc(args[1:], negativeText) || len(args) == 2 && negativeValue(args[1])
		return says, says
	}
	says := slices.ContainsFunc(args[1:], func(a string) bool { return negativeWords.MatchString(a) })
	return says, says
}

func negativeValue(s string) bool {
	return negativeValues[strings.ToLower(s)] || negativeWords.MatchString(s)
}

func negativeText(s string) bool {
	t := strings.ToLower(strings.TrimSpace(s))
	return negativeWords.MatchString(s) || negativeValues[t] && t != ""
}

// printsAnswer is an echo or printf whose one printed word is a negative value, written
// anywhere but stderr or /dev/null: the run's payload is the answer "no". A sentence is not
// matched: whether it is an answer or an error that names a guessed reason is not in its text
// (the record's referred P2).
func printsAnswer(s *syntax.Stmt, c *syntax.CallExpr) bool {
	word, ok := printedWord(words(c.Args))
	if !ok || word == "" || !negativeValues[strings.ToLower(word)] {
		return false
	}
	return !slices.ContainsFunc(s.Redirs, func(r *syntax.Redirect) bool {
		if r.N != nil && r.N.Value != "1" {
			return false
		}
		to := lit(r.Word)
		return r.Op == syntax.DplOut && to == "2" || to == "/dev/null" || to == "/dev/stderr"
	})
}

// printedWord is the one word an echo or printf prints, its line end dropped: echo's operands
// after its options, or printf's format when it holds no conversion, else its one argument.
func printedWord(args []string) (string, bool) {
	if len(args) == 0 {
		return "", false
	}
	ops := args[1:]
	switch path.Base(args[0]) {
	case "echo":
		for len(ops) > 0 && (ops[0] == "-n" || ops[0] == "-e" || ops[0] == "-ne" || ops[0] == "-en") {
			ops = ops[1:]
		}
	case "printf":
		if len(ops) > 0 && strings.Contains(ops[0], "%") {
			ops = ops[1:]
		}
	default:
		return "", false
	}
	if len(ops) != 1 {
		return "", false
	}
	return strings.TrimSpace(strings.TrimSuffix(ops[0], `\n`)), true
}

// probeOf is the probe a simple command runs, directly or through a carrier.
func (j *judge) probeOf(c *syntax.CallExpr) (string, bool) {
	if len(c.Args) == 0 {
		return "", false
	}
	args := words(c.Args)
	if j.funcProbes[args[0]] {
		return args[0], true
	}
	return probeWords(args, 0)
}

// probeWords is the probe a command's words run.
func probeWords(args []string, depth int) (string, bool) {
	if len(args) == 0 || depth > 3 {
		return "", false
	}
	name := path.Base(args[0])
	if inner, ok := unwrap(name, args[1:]); ok {
		if len(inner) > 0 && builtinProbes[path.Base(inner[0])] {
			return name + " " + path.Base(inner[0]), true
		}
		if p, ok := probeWords(inner, depth+1); ok {
			return name + " " + p, true
		}
		if script, ok := scriptArg(name, args[1:]); ok {
			if p, ok := scriptProbe(script, depth+1); ok {
				return name + " " + p, true
			}
		}
		return "", false
	}
	if script, ok := scriptArg(name, args[1:]); ok {
		if p, ok := scriptProbe(script, depth+1); ok {
			return name + " " + p, true
		}
		return "", false
	}
	if fn := probes[name]; fn != nil && fn(args[1:]) {
		return name, true
	}
	return "", false
}

// scriptProbe is the probe a script's first command runs, a builtin test included.
func scriptProbe(script string, depth int) (string, bool) {
	file, err := syntax.NewParser(syntax.Variant(syntax.LangBash)).Parse(strings.NewReader(script), "")
	if err != nil || len(file.Stmts) == 0 {
		return "", false
	}
	c, ok := file.Stmts[len(file.Stmts)-1].Cmd.(*syntax.CallExpr)
	if !ok || len(c.Args) == 0 {
		return "", false
	}
	args := words(c.Args)
	if builtinProbes[path.Base(args[0])] {
		return path.Base(args[0]), true
	}
	return probeWords(args, depth)
}

// scriptArg is the script a `bash -c`, `sh -c`, `su -c` or `runuser -c` is given.
func scriptArg(name string, args []string) (string, bool) {
	switch name {
	case "bash", "sh", "su", "runuser":
	default:
		return "", false
	}
	for i, a := range args {
		if a == "--" && name != "runuser" {
			return "", false
		}
		if strings.HasPrefix(a, "-") && !strings.HasPrefix(a, "--") && strings.HasSuffix(a, "c") && i+1 < len(args) {
			return args[i+1], true
		}
	}
	return "", false
}

// valued are each carrier's options that take the next argument as their value.
var valued = map[string]map[string]bool{
	"sudo":          set("-u", "-g", "-C", "-D", "-p", "-r", "-t", "-h", "-U", "--user", "--group", "--chdir", "--prompt"),
	"runuser":       set("-u", "-g", "-G", "-l", "--user", "--group", "-s", "--shell"),
	"env":           set("-u", "-C", "-S", "--unset", "--chdir"),
	"timeout":       set("-k", "-s", "--kill-after", "--signal"),
	"nsenter":       set("-t", "-S", "-G", "--target"),
	"exec":          set("-u", "-e", "-w", "--user", "--env", "--workdir", "--env-file", "--detach-keys"),
	"lxc-attach":    set("-n", "--name", "-P", "-s", "-v", "-u", "-g", "--uid", "--gid"),
	"ssh":           set("-o", "-i", "-p", "-l", "-F", "-J", "-E", "-b", "-c", "-D", "-L", "-R", "-W", "-S", "-O", "-Q", "-m", "-e", "-B", "-I", "-w"),
	"flatpak-spawn": set(),
}

func set(words ...string) map[string]bool {
	m := map[string]bool{}
	for _, w := range words {
		m[w] = true
	}
	return m
}

// unwrap is the command a carrier runs, or false when the words are not a carried command.
func unwrap(name string, args []string) ([]string, bool) {
	switch name {
	case "sudo", "runuser", "env", "nsenter", "flatpak-spawn":
		rest := skipOptions(args, valued[name], name == "env")
		return rest, len(rest) > 0
	case "timeout":
		rest := skipOptions(args, valued[name], false)
		if len(rest) < 2 {
			return nil, false
		}
		return rest[1:], true
	case "podman", "docker":
		ops := args
		if len(ops) > 1 && ops[0] == "container" {
			ops = ops[1:]
		}
		if len(ops) == 0 || ops[0] != "exec" {
			return nil, false
		}
		rest := skipOptions(ops[1:], valued["exec"], false)
		if len(rest) < 2 {
			return nil, false
		}
		return rest[1:], true
	case "lxc-attach":
		if at := slices.Index(args, "--"); at >= 0 {
			return args[at+1:], at+1 < len(args)
		}
		return nil, false
	case "ssh":
		rest := skipOptions(args, valued[name], false)
		if len(rest) < 2 {
			return nil, false
		}
		return strings.Fields(strings.Join(rest[1:], " ")), true
	}
	return nil, false
}

// skipOptions drops leading options (and the values of valued ones, and `--`), and for env its
// NAME=value words.
func skipOptions(args []string, valuedOpts map[string]bool, assigns bool) []string {
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--":
			return args[i+1:]
		case valuedOpts[a]:
			i++
		case strings.HasPrefix(a, "-") && len(a) > 1:
		case assigns && strings.Contains(a, "="):
		default:
			return args[i:]
		}
	}
	return nil
}

// words are the literal text of each word; a part the shell expands stands as {V}.
func words(ws []*syntax.Word) []string {
	out := make([]string, 0, len(ws))
	for _, w := range ws {
		out = append(out, lit(w))
	}
	return out
}

func lit(w *syntax.Word) string {
	if w == nil {
		return ""
	}
	var b strings.Builder
	writeParts(&b, w.Parts)
	return b.String()
}

func writeParts(b *strings.Builder, parts []syntax.WordPart) {
	for _, p := range parts {
		switch n := p.(type) {
		case *syntax.Lit:
			b.WriteString(n.Value)
		case *syntax.SglQuoted:
			b.WriteString(n.Value)
		case *syntax.DblQuoted:
			writeParts(b, n.Parts)
		default:
			b.WriteString("{V}")
		}
	}
}
