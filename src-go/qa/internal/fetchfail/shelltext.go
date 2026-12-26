package fetchfail

import (
	"slices"
	"strings"

	"mvdan.cc/sh/v3/syntax"
)

// shellText is a text a command runs as shell, with the line of the script it begins on. It keeps
// every line break, so a line inside it is a line of the script.
type shellText struct {
	text string
	line int
}

// textOf is the text a command runs as shell: a shell's -c, eval's words, or the here-document or
// here-string a shell reads its commands from.
func (s script) textOf(c command) (shellText, bool) {
	if c.name == "eval" && len(c.args) > 0 {
		words := c.call.Args[len(c.call.Args)-min(len(c.args), len(c.call.Args)):]
		return s.unquotedAll(words), true
	}
	l, ok := languageOf(c.name)
	if !ok || !l.shell || lists(c) {
		return shellText{}, false
	}
	switch program := l.program(c.args); {
	case program.from == fromText && program.at < len(c.args):
		text := c.args[program.at]
		for _, w := range c.call.Args {
			if written := plain(w); written == text {
				return shellText{s.unquoted(w), int(w.Pos().Line())}, true
			} else if strings.HasSuffix(written, "="+text) {
				_, value, _ := strings.Cut(s.unquoted(w), "=")
				return shellText{value, int(w.Pos().Line())}, true
			}
		}
	case program.from == fromStdin:
		return s.stdinText(c)
	}
	return shellText{}, false
}

// stdinText is the text a command's own redirection gives it to read.
func (s script) stdinText(c command) (shellText, bool) {
	stmt, ok := c.around[len(c.around)-1].(*syntax.Stmt)
	if !ok {
		return shellText{}, false
	}
	for _, r := range stmt.Redirs {
		switch {
		case !givesStdin(r) || r.Op == syntax.RdrIn:
		case r.Op == syntax.WordHdoc:
			return shellText{s.unquoted(r.Word), int(r.Word.Pos().Line())}, true
		case r.Hdoc != nil:
			text := s.source[r.Hdoc.Pos().Offset():r.Hdoc.End().Offset()]
			if !quoted(r.Word) {
				text = unescaped(text, "$`\\")
			}
			return shellText{text, int(r.Hdoc.Pos().Line())}, true
		}
	}
	return shellText{}, false
}

// quoted is a here-document's end word that keeps the shell from expanding the document.
func quoted(end *syntax.Word) bool {
	return slices.ContainsFunc(end.Parts, func(part syntax.WordPart) bool {
		lit, ok := part.(*syntax.Lit)
		return !ok || strings.Contains(lit.Value, `\`)
	})
}

// unquotedAll are words joined by what stands between them, as eval joins its own.
func (s script) unquotedAll(words []*syntax.Word) shellText {
	var b strings.Builder
	for i, w := range words {
		if i > 0 {
			b.WriteString(s.source[words[i-1].End().Offset():w.Pos().Offset()])
		}
		b.WriteString(s.unquoted(w))
	}
	return shellText{b.String(), int(words[0].Pos().Line())}
}

// unquoted is a word as the command is given it, with its variables and substitutions as written.
func (s script) unquoted(w *syntax.Word) string {
	return s.joined(w.Parts, "", func(part syntax.WordPart) string {
		switch part := part.(type) {
		case *syntax.SglQuoted:
			return part.Value
		case *syntax.DblQuoted:
			return s.joined(part.Parts, "\"$`\\", nil)
		}
		return s.written(part, "")
	})
}

// joined are parts of a word with what stands between them, which is a line break the shell passes
// over.
func (s script) joined(parts []syntax.WordPart, escapable string, read func(syntax.WordPart) string) string {
	var b strings.Builder
	for i, part := range parts {
		if i > 0 {
			b.WriteString(s.source[parts[i-1].End().Offset():part.Pos().Offset()])
		}
		if read != nil {
			b.WriteString(read(part))
		} else {
			b.WriteString(s.written(part, escapable))
		}
	}
	return b.String()
}

// written is a part of a word: a literal without its backslashes, anything else as it stands.
func (s script) written(part syntax.WordPart, escapable string) string {
	text := s.source[part.Pos().Offset():part.End().Offset()]
	if _, ok := part.(*syntax.Lit); ok {
		return unescaped(text, escapable)
	}
	return text
}

// unescaped is a text without the backslashes that stand before one of these characters, or before
// any when none are named. One before a line break stays: it means the same one shell further in.
func unescaped(text, escapable string) string {
	var b strings.Builder
	for i := 0; i < len(text); i++ {
		if text[i] == '\\' && i+1 < len(text) {
			next := text[i+1]
			if next != '\n' && (escapable == "" || strings.IndexByte(escapable, next) >= 0) {
				b.WriteByte(next)
			} else {
				b.WriteString(text[i : i+2])
			}
			i++
			continue
		}
		b.WriteByte(text[i])
	}
	return b.String()
}

// inside is a command's text as a script of its own, whose output and files the script around it
// may use. A text that is no bash as it stands here is none.
func (s script) inside(c command) (script, *syntax.File, int, bool) {
	t, ok := s.textOf(c)
	if !ok {
		return script{}, nil, 0, false
	}
	inner, file, err := parse(t.text)
	if err != nil {
		return script{}, nil, 0, false
	}
	inner.hops = s.hops
	inner.outer = func(file string) string { return s.useOfFile(file, c) }
	inner.outerStdout = func() string { return s.useOfStdout(c) }
	return inner, file, t.line, true
}

// findingsInTexts are the findings in the texts the script's commands run, by the script's lines.
func (s script) findingsInTexts() []Finding {
	var found []Finding
	for _, c := range s.commands {
		s.curl = c
		inner, _, line, ok := s.inside(c)
		if !ok {
			continue
		}
		for _, f := range inner.findings() {
			f.Line += line - 1
			found = append(found, f)
		}
	}
	return found
}
