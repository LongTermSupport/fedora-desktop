package pushgate

import (
	"fmt"
	"regexp"
	"strings"
)

// CompileGlob turns one GitHub filter pattern (without its leading !) into an anchored regexp:
// * any run of characters but /, ** any run at all (**/ also none, so docs/**/*.md matches
// docs/README.md), ? and + zero-or-one and one-or-more of the character or class before them,
// [...] one character of the listed alphanumerics and ranges a-z, A-Z, 0-9, and \ the next
// character as itself. Anything else this gate cannot be sure GitHub reads the same way (a
// leading / or ./, ***, a quantifier with nothing to repeat, a mid-pattern !, braces) is an error.
func CompileGlob(pattern string) (*regexp.Regexp, error) {
	refuse := func(why string) (*regexp.Regexp, error) {
		return nil, fmt.Errorf("the pattern %q is outside what this gate reads: %s", pattern, why)
	}
	switch {
	case pattern == "":
		return refuse("empty")
	case strings.HasPrefix(pattern, "/"), strings.HasPrefix(pattern, "./"):
		return refuse("a leading / or ./")
	case strings.Contains(pattern, "***"):
		return refuse("***")
	}
	g := &globCompiler{runes: []rune(pattern)}
	g.b.WriteString("^")
	for g.i < len(g.runes) {
		if why := g.step(); why != "" {
			return refuse(why)
		}
	}
	g.b.WriteString("$")
	return regexp.Compile(g.b.String())
}

// globCompiler is CompileGlob's position in the pattern and the regexp written so far.
type globCompiler struct {
	runes []rune
	i     int
	b     strings.Builder
	// repeatable is whether the last thing written is one character or class, which ? and +
	// may follow.
	repeatable bool
}

// peek is whether the rune n places ahead is r.
func (g *globCompiler) peek(n int, r rune) bool {
	return g.i+n < len(g.runes) && g.runes[g.i+n] == r
}

// step compiles the rune at the position and moves past what it consumed; a pattern it cannot
// read answers why.
func (g *globCompiler) step() string {
	c := g.runes[g.i]
	g.i++
	switch c {
	case '*':
		g.star()
	case '?', '+':
		if !g.repeatable {
			return string(c) + " with nothing before it to repeat"
		}
		g.repeatable = false
		g.b.WriteRune(c)
	case '[':
		return g.class()
	case '\\':
		if g.i == len(g.runes) {
			return "a trailing \\"
		}
		g.literal(g.runes[g.i])
		g.i++
	case ']', '!', '{', '}':
		return "a " + string(c) + " outside its place"
	default:
		g.literal(c)
	}
	return ""
}

func (g *globCompiler) literal(c rune) {
	g.b.WriteString(regexp.QuoteMeta(string(c)))
	g.repeatable = true
}

// star writes *, ** or **/ (the opening * already consumed).
func (g *globCompiler) star() {
	g.repeatable = false
	switch {
	case g.peek(0, '*') && g.peek(1, '/'):
		g.i += 2
		g.b.WriteString("(?:.*/)?")
	case g.peek(0, '*'):
		g.i++
		g.b.WriteString(".*")
	default:
		g.b.WriteString("[^/]*")
	}
}

// class writes a [...] class (the [ already consumed).
func (g *globCompiler) class() string {
	end := indexRune(g.runes[g.i:], ']')
	if end < 0 {
		return "an unclosed ["
	}
	class := g.runes[g.i : g.i+end]
	if !validClass(class) {
		return "a class other than alphanumerics and the ranges a-z, A-Z, 0-9"
	}
	g.b.WriteString("[" + string(class) + "]")
	g.i += end + 1
	g.repeatable = true
	return ""
}

func indexRune(rs []rune, r rune) int {
	for i, x := range rs {
		if x == r {
			return i
		}
	}
	return -1
}

// validClass is whether a bracket class holds only alphanumerics and ranges within one of a-z,
// A-Z or 0-9, low end first.
func validClass(class []rune) bool {
	if len(class) == 0 {
		return false
	}
	for i := 0; i < len(class); i++ {
		lo := class[i]
		if !alnum(lo) {
			return false
		}
		if i+2 < len(class) && class[i+1] == '-' {
			hi := class[i+2]
			if !alnum(hi) || kind(lo) != kind(hi) || hi < lo {
				return false
			}
			i += 2
		}
	}
	return true
}

func alnum(r rune) bool { return kind(r) != 0 }

// kind is 1 for a-z, 2 for A-Z, 3 for 0-9, 0 for anything else.
func kind(r rune) int {
	switch {
	case r >= 'a' && r <= 'z':
		return 1
	case r >= 'A' && r <= 'Z':
		return 2
	case r >= '0' && r <= '9':
		return 3
	default:
		return 0
	}
}
