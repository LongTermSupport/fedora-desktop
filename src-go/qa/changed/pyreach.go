package changed

import (
	"path"
	"slices"
	"strings"
)

// A Python test reads repository files it names by path: a literal ("docs/agent-bus.md",
// ".qa-versions"), or a path it builds from its own location (pathlib.Path(__file__).resolve()
// .parents[3] / "docs" / "agent-bus.md", os.path.join(os.path.dirname(__file__), "..", "x")),
// through constants that hold either. pyReaches reads those built paths, so that a change to a
// file a test module reads selects that module, as suiteReaches does for the bash suites.
//
// It reads the text, not the program: the file is cut into tokens (comments dropped, strings
// whole, a line inside brackets joined to the next), and from every token a path expression is
// evaluated: __file__, a name bound to a path or a string, Path(...), .resolve(), .parent,
// .parents[N], .with_name(s), .joinpath(...), os.path.dirname/abspath/realpath/join, and the /
// operator with a string. An upper-case name holding ROOT or REPO that the file does not bind to
// a path, and a call to a *repo_root function, are the repository root. A reach is a path built
// with at least one named segment: the repository root, a path leaving it and the test's own
// directory alone are none. A path whose next segment is not known (ROOT / "docs" / name)
// reaches its directory. What it cannot see is a path built at run time from data (a listing,
// a walk, git ls-files): such a test takes an explicit unit-tests:<module> routing row.

// pyTok is a token: n a name, s a string's value, d an integer, o an operator, x anything else.
type pyTok struct {
	kind byte
	text string
}

// pyLexer cuts a file into logical lines of tokens.
type pyLexer struct {
	text  string
	i     int
	depth int
	cur   []pyTok
	lines [][]pyTok
}

// twoByteOps are the operators of two bytes, so that // is not read as the path operator.
var twoByteOps = []string{"==", "!=", "<=", ">=", ":=", "->", "//", "**", "+=", "-=", "/=", "*="}

// pyLines is the file's logical lines as tokens.
func pyLines(text string) [][]pyTok {
	l := &pyLexer{text: text}
	for l.i < len(l.text) {
		l.step()
	}
	l.end()
	return l.lines
}

func (l *pyLexer) end() {
	if len(l.cur) > 0 {
		l.lines = append(l.lines, l.cur)
	}
	l.cur = nil
}

func (l *pyLexer) step() {
	c := l.text[l.i]
	switch {
	case c == '#':
		if n := strings.IndexByte(l.text[l.i:], '\n'); n >= 0 {
			l.i += n
		} else {
			l.i = len(l.text)
		}
	case c == '\\' && strings.HasPrefix(l.text[l.i+1:], "\n"):
		l.i += 2
	case c == '\n':
		if l.depth == 0 {
			l.end()
		}
		l.i++
	case c == ' ' || c == '\t' || c == '\r':
		l.i++
	case c == '"' || c == '\'':
		l.str("")
	case isNameStart(c):
		l.word()
	case c >= '0' && c <= '9':
		l.number()
	default:
		l.op()
	}
}

func (l *pyLexer) str(prefix string) {
	tok, n := pyString(l.text[l.i:], prefix)
	l.cur = append(l.cur, tok)
	l.i += n
}

// word is a name, or the prefix of a string literal (r"...", f'...').
func (l *pyLexer) word() {
	j := l.i
	for j < len(l.text) && isNameByte(l.text[j]) {
		j++
	}
	word := l.text[l.i:j]
	l.i = j
	if j < len(l.text) && (l.text[j] == '"' || l.text[j] == '\'') && isStringPrefix(word) {
		l.str(strings.ToLower(word))
		return
	}
	l.cur = append(l.cur, pyTok{'n', word})
}

func (l *pyLexer) number() {
	j := l.i
	for j < len(l.text) && (isNameByte(l.text[j]) || l.text[j] == '.') {
		j++
	}
	kind := byte('d')
	if strings.ContainsFunc(l.text[l.i:j], func(r rune) bool { return r < '0' || r > '9' }) {
		kind = 'x'
	}
	l.cur = append(l.cur, pyTok{kind, l.text[l.i:j]})
	l.i = j
}

func (l *pyLexer) op() {
	op := l.text[l.i : l.i+1]
	if l.i+1 < len(l.text) && slices.Contains(twoByteOps, l.text[l.i:l.i+2]) {
		op = l.text[l.i : l.i+2]
	}
	switch op {
	case "(", "[", "{":
		l.depth++
	case ")", "]", "}":
		l.depth = max(l.depth-1, 0)
	}
	l.cur = append(l.cur, pyTok{'o', op})
	l.i += len(op)
}

func isNameStart(c byte) bool {
	return c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

func isStringPrefix(word string) bool {
	return len(word) <= 2 && strings.Trim(strings.ToLower(word), "rbuf") == ""
}

// pyString reads the string literal at the start of s (its quote first) and how many bytes it
// takes. An f-string with a replacement field is not a known value.
func pyString(s, prefix string) (pyTok, int) {
	quote := s[:1]
	if strings.HasPrefix(s, strings.Repeat(quote, 3)) {
		quote = s[:3]
	}
	raw := strings.Contains(prefix, "r")
	i := len(quote)
	for i < len(s) && !strings.HasPrefix(s[i:], quote) {
		if s[i] == '\\' && !raw || s[i] == '\\' && raw && i+1 < len(s) {
			i++
		}
		if len(quote) == 1 && i < len(s) && s[i] == '\n' {
			break
		}
		i++
	}
	value := s[len(quote):min(i, len(s))]
	n := min(i+len(quote), len(s))
	if strings.Contains(prefix, "f") && strings.Contains(value, "{") || strings.Contains(value, "\\") {
		return pyTok{'x', value}, n
	}
	return pyTok{'s', value}, n
}

// pyVal is a value: a repository path (repo-relative, joined once a named segment was added), a
// string, or nothing known.
type pyVal struct {
	kind   byte // p path, s string, 0 unknown
	s      string
	joined bool
}

var unknown = pyVal{}

func pathVal(p string, joined bool) pyVal { return pyVal{kind: 'p', s: p, joined: joined} }

// pyEval evaluates path expressions over one logical line.
type pyEval struct {
	toks   []pyTok
	i      int
	env    map[string]pyVal
	file   string
	record func(pyVal)
}

// op is whether the next token is the operator text.
func (e *pyEval) op(text string) bool {
	return e.i < len(e.toks) && e.toks[e.i] == pyTok{'o', text}
}

// chain is a primary followed by "/ primary" any number of times.
func (e *pyEval) chain() pyVal {
	v := e.primary()
	for e.op("/") {
		e.i++
		r := e.primary()
		switch {
		case v.kind == 'p' && r.kind == 's':
			v = joinVal(v, r.s)
		default:
			e.keep(v)
			v = unknown
		}
	}
	return v
}

// keep records a built path before an expression turns it into something unknown.
func (e *pyEval) keep(v pyVal) {
	if v.kind == 'p' && v.joined {
		e.record(v)
	}
}

// joinVal is base joined with a string; a named segment (not . or ..) makes it a reach.
func joinVal(base pyVal, seg string) pyVal {
	if strings.HasPrefix(seg, "/") || seg == "" {
		return unknown
	}
	named := slices.ContainsFunc(strings.Split(seg, "/"), func(part string) bool { return part != "." && part != ".." && part != "" })
	return pathVal(path.Join(base.s, seg), base.joined || named)
}

func dirVal(v pyVal, n int) pyVal {
	for range n {
		if v.s == "." || path.Base(v.s) == ".." {
			v.s = path.Join(v.s, "..")
		} else {
			v.s = path.Dir(v.s)
		}
	}
	return v
}

// primary is an atom and its trailers.
func (e *pyEval) primary() pyVal {
	if e.i >= len(e.toks) {
		return unknown
	}
	tok := e.toks[e.i]
	var v pyVal
	dotted := ""
	switch {
	case tok.kind == 'n':
		e.i++
		v, dotted = e.name(tok.text), tok.text
	case tok.kind == 's':
		var b strings.Builder
		for e.i < len(e.toks) && e.toks[e.i].kind == 's' {
			b.WriteString(e.toks[e.i].text)
			e.i++
		}
		v = pyVal{kind: 's', s: b.String()}
	case tok.kind == 'o' && tok.text == "(":
		e.i++
		v = e.chain()
		if !e.op(")") {
			e.keep(v)
			return unknown
		}
		e.i++
	default:
		return unknown
	}
	return e.trailers(v, dotted)
}

func (e *pyEval) name(n string) pyVal {
	if n == "__file__" {
		return pathVal(e.file, false)
	}
	if v, ok := e.env[n]; ok && v.kind != 0 {
		return v
	}
	if strings.ToUpper(n) == n && (strings.Contains(n, "ROOT") || strings.Contains(n, "REPO")) {
		return pathVal(".", false)
	}
	return unknown
}

// trail is a primary while its trailers are read: the value so far, the dotted name an unknown
// value was reached by (os.path.join), and a path method waiting for its call or index.
type trail struct {
	v              pyVal
	dotted, method string
}

// pathMethods are the path attributes whose call or index gives a path.
var pathMethods = []string{"parents", "resolve", "absolute", "joinpath", "with_name", "expanduser"}

// trailers applies .attr, (args) and [index] to v.
func (e *pyEval) trailers(v pyVal, dotted string) pyVal {
	t := trail{v: v, dotted: dotted}
	for {
		switch {
		case e.op(".") && e.i+1 < len(e.toks) && e.toks[e.i+1].kind == 'n':
			e.i++
			e.attr(&t, e.toks[e.i].text)
			e.i++
		case e.op("("):
			e.i++
			t = trail{v: e.call(t.v, t.method, t.dotted, e.args(")"))}
		case e.op("["):
			e.i++
			e.index(&t)
		default:
			if t.method != "" {
				e.keep(t.v)
				return unknown
			}
			return t.v
		}
	}
}

func (e *pyEval) attr(t *trail, attr string) {
	if t.method != "" {
		e.keep(t.v)
		t.v, t.method = unknown, ""
	}
	switch {
	case t.v.kind == 'p' && attr == "parent":
		t.v = dirVal(t.v, 1)
	case t.v.kind == 'p' && slices.Contains(pathMethods, attr):
		t.method = attr
	case t.v.kind == 0 && t.dotted != "":
		t.dotted += "." + attr
	default:
		e.keep(t.v)
		t.v, t.dotted = unknown, ""
	}
}

// index is .parents[N], or an index that makes the value unknown.
func (e *pyEval) index(t *trail) {
	if t.method == "parents" && e.i+1 < len(e.toks) && e.toks[e.i].kind == 'd' && e.toks[e.i+1] == (pyTok{'o', "]"}) {
		n := 0
		for _, r := range e.toks[e.i].text {
			n = n*10 + int(r-'0')
		}
		e.i += 2
		t.v, t.method = dirVal(t.v, n+1), ""
		return
	}
	e.args("]")
	e.keep(t.v)
	*t = trail{v: unknown}
}

// args reads comma-separated arguments up to the closing bracket, each a chain or unknown; a
// keyword argument or anything that is not a chain is skipped to the next comma at its depth.
func (e *pyEval) args(closing string) []pyVal {
	var out []pyVal
	for e.i < len(e.toks) && !e.op(closing) {
		v := e.chain()
		if !e.op(",") && !e.op(closing) {
			e.keep(v)
			v = unknown
			e.skipArg(closing)
		}
		out = append(out, v)
		if e.op(",") {
			e.i++
		}
	}
	if e.i < len(e.toks) {
		e.i++
	}
	return out
}

// skipArg moves to the next comma or closing bracket at this depth.
func (e *pyEval) skipArg(closing string) {
	depth := 0
	for ; e.i < len(e.toks); e.i++ {
		t := e.toks[e.i]
		if t.kind != 'o' {
			continue
		}
		switch {
		case depth == 0 && (t.text == "," || t.text == closing):
			return
		case t.text == "(" || t.text == "[" || t.text == "{":
			depth++
		case t.text == ")" || t.text == "]" || t.text == "}":
			depth--
		}
	}
}

// call is the value of a call: a path method on v, or a function reached by dotted.
func (e *pyEval) call(v pyVal, method, dotted string, args []pyVal) pyVal {
	switch method {
	case "resolve", "absolute", "expanduser":
		return v
	case "with_name":
		if len(args) == 1 && args[0].kind == 's' {
			return joinVal(dirVal(v, 1), args[0].s)
		}
	case "joinpath":
		return e.joinAll(v, args)
	}
	if method != "" {
		e.keep(v)
		return unknown
	}
	last := dotted[strings.LastIndex(dotted, ".")+1:]
	switch {
	case dotted == "":
		e.keep(v)
	case strings.HasSuffix(last, "repo_root"):
		return pathVal(".", false)
	case len(args) == 0:
	case slices.Contains([]string{"Path", "PurePath", "PosixPath", "abspath", "realpath", "normpath", "fspath", "str"}, last) && args[0].kind == 'p':
		return args[0]
	case last == "dirname" && args[0].kind == 'p':
		return dirVal(args[0], 1)
	case last == "join" && strings.Contains(dotted, "path") && args[0].kind == 'p':
		return e.joinAll(args[0], args[1:])
	}
	return unknown
}

func (e *pyEval) joinAll(v pyVal, segs []pyVal) pyVal {
	for _, a := range segs {
		if a.kind != 's' {
			e.keep(v)
			return unknown
		}
		v = joinVal(v, a.s)
	}
	return v
}

// pyReaches is the repository paths (repo-relative, files or directories) the Python test at
// rel builds, in the order they appear.
func pyReaches(text, rel string) []string {
	env := map[string]pyVal{}
	var out []string
	record := func(v pyVal) {
		if p, ok := inRepo(v.s); ok && p != "." && p != path.Dir(rel) && !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	for _, line := range pyLines(text) {
		for start := range line {
			e := &pyEval{toks: line, i: start, env: env, file: rel, record: record}
			e.keep(e.chain())
		}
		if target, rhs, ok := assignmentOf(line); ok {
			e := &pyEval{toks: line, i: rhs, env: env, file: rel, record: func(pyVal) {}}
			if v := e.chain(); e.i == len(line) && v.kind != 0 {
				env[target] = v
			} else {
				env[target] = unknown
			}
		}
	}
	return out
}

// assignmentOf is the name a line binds (NAME = ..., NAME: type = ...) and where its value starts.
func assignmentOf(line []pyTok) (string, int, bool) {
	if len(line) < 3 || line[0].kind != 'n' {
		return "", 0, false
	}
	for i := 1; i < len(line); i++ {
		if line[i].kind == 'o' && line[i].text == "=" {
			return line[0].text, i + 1, i == 1 || line[1].kind == 'o' && line[1].text == ":"
		}
	}
	return "", 0, false
}

// pyMentions is the paths the file's code names whole in a string literal: each run of path
// bytes in a string that holds a slash, less a leading ./ and trailing full stops. A docstring
// or a comment is prose, not a read: a logical line of strings alone names nothing.
func pyMentions(text string) map[string]bool {
	out := map[string]bool{}
	for _, line := range pyLines(text) {
		if !slices.ContainsFunc(line, func(t pyTok) bool { return t.kind != 's' && t.kind != 'x' }) {
			continue
		}
		for _, t := range line {
			if t.kind != 's' && t.kind != 'x' {
				continue
			}
			for run := range strings.FieldsFuncSeq(t.text, func(r rune) bool { return !isPathRune(r) }) {
				// A bare name ("CLAUDE.md", "ansible.cfg") is any directory's file, most often a
				// scratch tree's; a root file is named "./x" or built from the root (pyReaches).
				if p := strings.TrimRight(strings.TrimPrefix(run, "./"), "."); p != "" && strings.Contains(run, "/") {
					out[p] = true
				}
			}
		}
	}
	return out
}

// isPathRune is a character that continues a repository path.
func isPathRune(r rune) bool {
	return r == '_' || r == '-' || r == '.' || r == '/' || r == '@' || r == '+' ||
		r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z'
}
