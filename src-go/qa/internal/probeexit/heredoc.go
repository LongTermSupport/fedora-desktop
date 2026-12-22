package probeexit

import (
	"fmt"
	"path"
	"strings"

	"mvdan.cc/sh/v3/syntax"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/discovery"
)

// A heredoc is judged as a script when what the code does with it runs it as one:
//
//   - it is the stdin of a shell reading its script from stdin (bash, sh or dash with no script
//     operand and no -c, or with -s), named first or behind the carriers unwrap knows (sudo,
//     runuser, env, timeout, nsenter, flatpak-spawn, podman or docker exec, lxc-attach), or of
//     an ssh with no remote command, or whose remote command is such a shell;
//   - it is the stdin of a `cat` piped into such a command;
//   - it is captured whole into a variable (`V=$(cat <<EOF …)`, `read … V <<EOF`) and the
//     variable is run: the script of a -c (`sh -c "$V"`, a carrier's or a wrapper function's
//     words included), the remote command of an ssh, `eval "$V"`, or a here-string fed to a
//     shell as above;
//   - its first line is a bash or sh shebang (a script by what it is, as the gate finds files).
//
// Any other heredoc is data (a config file, a program's input, a script in another language)
// and is not read. Expansions of an unquoted heredoc run in the outer script, which judges them
// there; inside the heredoc they stand as a plain word.

// scriptShells are the shells that read a script from stdin or from -c.
var scriptShells = map[string]bool{"bash": true, "sh": true, "dash": true}

// heredocSites are the sites of every heredoc of a file that the file runs as a shell script, at
// their lines in the file.
func heredocSites(file *syntax.File) ([]Site, error) {
	run := runVariables(file)
	var bodies []*syntax.Redirect
	syntax.Walk(file, func(node syntax.Node) bool {
		switch n := node.(type) {
		case *syntax.Stmt:
			bodies = append(bodies, stmtScripts(n, run)...)
		case *syntax.Assign:
			if n.Name != nil && run[n.Name.Value] && capturesHeredoc(n.Value) {
				bodies = append(bodies, heredocsOf(soleSubst(n.Value).Stmts[0])...)
			}
		case *syntax.BinaryCmd:
			if (n.Op == syntax.Pipe || n.Op == syntax.PipeAll) && isCat(n.X) && readsScript(callWords(n.Y)) {
				bodies = append(bodies, heredocsOf(n.X)...)
			}
		}
		return true
	})
	var out []Site
	seen := map[*syntax.Redirect]bool{}
	for _, body := range bodies {
		if seen[body] {
			continue
		}
		seen[body] = true
		inner, err := Sites(heredocText(body))
		if err != nil {
			return nil, fmt.Errorf("the heredoc script at line %d: %w", body.Hdoc.Pos().Line(), err)
		}
		for _, s := range inner {
			s.Line += int(body.Hdoc.Pos().Line()) - 1
			out = append(out, s)
		}
	}
	return out, nil
}

// stmtScripts are the heredocs of one statement that are run as scripts.
func stmtScripts(s *syntax.Stmt, run map[string]bool) []*syntax.Redirect {
	var out []*syntax.Redirect
	fed := readsScript(callWords(s))
	readInto := readTarget(s)
	for _, body := range heredocsOf(s) {
		if fed || run[readInto] || discovery.ShellShebang(firstLine(heredocText(body))) {
			out = append(out, body)
		}
	}
	return out
}

// runVariables finds the variables captured whole from a heredoc, and keeps those the file runs.
func runVariables(file *syntax.File) map[string]bool {
	captured := map[string]bool{}
	run := map[string]bool{}
	syntax.Walk(file, func(node syntax.Node) bool {
		switch n := node.(type) {
		case *syntax.Assign:
			if n.Name != nil && capturesHeredoc(n.Value) {
				captured[n.Name.Value] = true
			}
		case *syntax.Stmt:
			if name := readTarget(n); name != "" && len(heredocsOf(n)) > 0 {
				captured[name] = true
			}
			for _, name := range ranVariables(n) {
				run[name] = true
			}
		}
		return true
	})
	for name := range run {
		if !captured[name] {
			delete(run, name)
		}
	}
	return run
}

// capturesHeredoc is a value that is the whole output of a `cat` of a heredoc.
func capturesHeredoc(w *syntax.Word) bool {
	cs := soleSubst(w)
	return cs != nil && len(cs.Stmts) == 1 && isCat(cs.Stmts[0]) && len(heredocsOf(cs.Stmts[0])) > 0
}

// ranVariables are the variables a statement runs as a script.
func ranVariables(s *syntax.Stmt) []string {
	c, ok := s.Cmd.(*syntax.CallExpr)
	if !ok || len(c.Args) == 0 {
		return nil
	}
	var out []string
	args := words(c.Args)
	if args[0] == "eval" && len(c.Args) == 2 {
		out = appendParam(out, c.Args[1])
	}
	for i, a := range args {
		name := path.Base(a)
		switch {
		case scriptShells[name] || name == "su" || name == "runuser":
			out = appendParam(out, scriptWord(c.Args, args, i))
		case name == "ssh":
			if rest := skipOptions(args[i+1:], valued["ssh"], false); len(rest) == 2 {
				out = appendParam(out, c.Args[len(args)-1])
			}
		}
	}
	if readsScript(args) {
		for _, r := range s.Redirs {
			if r.Op == syntax.WordHdoc {
				out = appendParam(out, r.Word)
			}
		}
	}
	return out
}

// scriptWord is the word a shell named at index i is given as its -c script, or nil.
func scriptWord(ws []*syntax.Word, args []string, i int) *syntax.Word {
	for k := i + 1; k+1 < len(args) && strings.HasPrefix(args[k], "-"); k++ {
		if !strings.HasPrefix(args[k], "--") && strings.HasSuffix(args[k], "c") {
			return ws[k+1]
		}
	}
	return nil
}

// appendParam adds the name of a word that is one variable's expansion, alone.
func appendParam(out []string, w *syntax.Word) []string {
	if w == nil || len(w.Parts) != 1 {
		return out
	}
	part := w.Parts[0]
	if dq, ok := part.(*syntax.DblQuoted); ok {
		if len(dq.Parts) != 1 {
			return out
		}
		part = dq.Parts[0]
	}
	if pe, ok := part.(*syntax.ParamExp); ok && pe.Param != nil && pe.Exp == nil && pe.Repl == nil &&
		pe.Index == nil && pe.Slice == nil && !pe.Length && !pe.Excl {
		out = append(out, pe.Param.Value)
	}
	return out
}

// readsScript is a command, by its words, that runs its stdin as a shell script.
func readsScript(args []string) bool {
	for depth := 0; len(args) > 0 && depth < 4; depth++ {
		name := path.Base(args[0])
		if scriptShells[name] {
			return shellReadsStdin(args[1:])
		}
		if name == "ssh" {
			rest := skipOptions(args[1:], valued["ssh"], false)
			if len(rest) <= 1 {
				return len(rest) == 1
			}
			args = strings.Fields(strings.Join(rest[1:], " "))
			continue
		}
		inner, ok := unwrap(name, args[1:])
		if !ok {
			return false
		}
		args = inner
	}
	return false
}

// shellReadsStdin is a shell's arguments that leave it reading its script from stdin: no -c and
// no script operand, or -s.
func shellReadsStdin(args []string) bool {
	stdin := false
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--":
			return stdin || i+1 == len(args)
		case a == "-o" || a == "+o":
			i++
		case strings.HasPrefix(a, "--"):
		case strings.HasPrefix(a, "-") || strings.HasPrefix(a, "+"):
			if strings.Contains(a[1:], "c") {
				return false
			}
			if strings.Contains(a[1:], "s") {
				stdin = true
			}
		default:
			return stdin
		}
	}
	return true
}

// readTarget is the variable a `read` statement reads its heredoc into, or "".
func readTarget(s *syntax.Stmt) string {
	args := callWords(s)
	if len(args) < 2 || args[0] != "read" {
		return ""
	}
	return args[len(args)-1]
}

// isCat is a `cat` that writes its stdin and nothing else.
func isCat(s *syntax.Stmt) bool {
	args := callWords(s)
	return len(args) > 0 && args[0] == "cat" && (len(args) == 1 || len(args) == 2 && args[1] == "-")
}

func callWords(s *syntax.Stmt) []string {
	if s == nil {
		return nil
	}
	c, ok := s.Cmd.(*syntax.CallExpr)
	if !ok {
		return nil
	}
	return words(c.Args)
}

func heredocsOf(s *syntax.Stmt) []*syntax.Redirect {
	var out []*syntax.Redirect
	for _, r := range s.Redirs {
		if r.Hdoc != nil && (r.Op == syntax.Hdoc || r.Op == syntax.DashHdoc) {
			out = append(out, r)
		}
	}
	return out
}

// heredocText is a heredoc's body as the script it runs: its literal text, with each expansion
// the outer script makes standing as one word, followed by a line continuation for each line it
// spanned, so the body keeps its lines. In a heredoc whose delimiter is not quoted, the outer
// shell removes the backslash of \$, \` and \\ before the script runs.
func heredocText(r *syntax.Redirect) string {
	quoted := true
	if r.Word != nil && len(r.Word.Parts) == 1 {
		if lt, ok := r.Word.Parts[0].(*syntax.Lit); ok && !strings.Contains(lt.Value, "\\") {
			quoted = false
		}
	}
	var b strings.Builder
	for _, p := range r.Hdoc.Parts {
		if l, ok := p.(*syntax.Lit); ok {
			if quoted {
				b.WriteString(l.Value)
			} else {
				writeUnescaped(&b, l.Value)
			}
			continue
		}
		b.WriteString("_V_")
		b.WriteString(strings.Repeat("\\\n", int(p.End().Line()-p.Pos().Line())))
	}
	return b.String()
}

// writeUnescaped writes an unquoted heredoc's literal text with the backslashes the outer shell
// removes (before $, ` and \) taken out; a backslash before a newline is kept, keeping the line.
func writeUnescaped(b *strings.Builder, s string) {
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) && strings.IndexByte("$`\\", s[i+1]) >= 0 {
			i++
		}
		b.WriteByte(s[i])
	}
}

func firstLine(s string) string {
	if at := strings.IndexByte(s, '\n'); at >= 0 {
		return s[:at]
	}
	return s
}
