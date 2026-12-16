// Package privatenames is the gate for the defect class "an install-specific name reaching a
// commit" (Plan 00245, Phase 3): the names of agent teams, seats, containers, hosts and client
// projects. This is a public repository, and CLAUDE.md "Public Repository" says none of them
// belongs in it. The localhost.yml denylist cannot know them (the file is absent where agents
// commit, and never held them), so this package learns them from the places an agent session can
// read: the status reports of both agent buses (v1 `pingbus status`, v2 `teamchat status`) and the
// machine's host names. Each bus reports only this session's own teams and their members; inside
// a container nothing names the other teams the same bus host serves (the membership mount holds
// this session's teams only), so those reach the gate through the owner's pinned list
// (PinnedName), which always blocks and is never written by this package.
//
// The terms are written to a list inside the git directory (never tracked, never committable),
// read back by the next run so a team that left the bus stays guarded, and only ever reported by
// source label, never by value. The same matcher then judges the staged change (pre-commit), the
// commits being pushed (pre-push) and a whole tree (the QA gate).
//
// A term must be specific before it may block anything: see Derive.
package privatenames

import (
	"sort"
	"strconv"
	"strings"
	"unicode"
)

// The source labels a finding is reported under. A finding never carries the term itself.
const (
	SourceTeam     = "agent-bus team"
	SourceMember   = "agent-bus member"
	SourceHostname = "host name"
	SourcePinned   = "owner pin"
)

// MinSpecificLength is the shortest term that may block a commit. A shorter word is a word, not
// a name: it appears in ordinary prose and code, and a gate that blocks ordinary prose is
// bypassed with --no-verify. Compound names (a hyphen, dot or underscore inside) are measured
// whole, so a seat handle such as name.1 is long enough while its bare project word is not.
const MinSpecificLength = 6

// generic are the words that name a kind of thing, not a particular one. A term whose every
// word is here (dev-infra, test-server) is dropped. These are public words: the list holds no
// install's names.
var generic = map[string]bool{
	"dev": true, "test": true, "tests": true, "infra": true, "infrastructure": true,
	"desktop": true, "local": true, "host": true, "podman": true, "docker": true,
	"main": true, "work": true, "team": true, "teams": true, "apps": true, "app": true,
	"android": true, "server": true, "servers": true, "prod": true, "production": true,
	"staging": true, "docs": true, "tools": true, "core": true, "common": true,
	"shared": true, "default": true, "project": true, "projects": true, "system": true,
	"worker": true, "human": true, "coordinator": true, "claude": true, "agent": true,
	"agents": true, "bus": true, "book": true, "books": true, "recorder": true,
	"speech": true, "viewer": true, "code": true, "hooks": true, "daemon": true,
	"reports": true, "questions": true, "workspace": true, "container": true, "session": true,
	"laptop": true, "workstation": true, "notebook": true, "machine": true, "computer": true,
	"tablet": true, "mobile": true, "netbook": true,
}

// Term is one private name and where it was learned.
type Term struct {
	Source string
	Text   string
}

// Inputs is everything Derive reads.
type Inputs struct {
	// Status is the agent bus's status report: TEAM, MEMBER and SEAT lines, tab separated.
	Status string
	// Hostnames are this machine's names (its own and the host's).
	Hostnames []string
	// Public are the tokens that are public by design (the allowlist); never terms.
	Public []string
	// PublicRepos are the names of the public repositories of the organisation that owns this
	// one: a member project named after one is a public project's name, never a term (#490).
	PublicRepos []string
}

// Derive turns the sources into the terms that may block a commit. The rule that keeps a short
// or generic term from blocking everything, in order: a public token is never a term; a term of
// fewer than MinSpecificLength characters is dropped; a term whose every word is generic is
// dropped; a part of a name (its first word) is never a term alone.
// Output is sorted and free of duplicates.
func Derive(in Inputs) []Term {
	public := map[string]bool{}
	for _, p := range append(append([]string(nil), in.Public...), in.PublicRepos...) {
		public[strings.ToLower(strings.TrimSpace(p))] = true
	}
	d := &deriver{public: public, seen: map[string]bool{}, live: true}
	for line := range strings.SplitSeq(in.Status, "\n") {
		cols := strings.Split(strings.TrimRight(line, "\r"), "\t")
		switch cols[0] {
		case "TEAM":
			if len(cols) > 1 {
				d.add(SourceTeam, cols[1])
			}
			if len(cols) > 2 {
				d.handle(cols[2])
			}
		case "MEMBER":
			if len(cols) > 2 {
				d.handle(cols[2])
			}
		case "SEAT":
			if len(cols) > 5 {
				d.handle(cols[5])
			}
		}
	}
	for _, h := range in.Hostnames {
		d.add(SourceHostname, strings.TrimSpace(h))
	}
	sort.Slice(d.out, func(i, j int) bool { return d.out[i].Text < d.out[j].Text })
	return d.out
}

type deriver struct {
	public map[string]bool
	seen   map[string]bool
	out    []Term
	// live is set for the handles of the live bus roster, whose whole handle is a seat's real name
	// (addWhole); the inventory's handles are the owner's declarations and keep the public rule.
	live bool
}

// isPublic is whether a term names nothing private: a public token itself, or a handle form built
// on one (token.1, token.1+local.podman) whose every other word is a seat number or a generic
// word. A handle whose site is a specific word (token.1+somehost.podman) is not public.
func isPublic(text string, public map[string]bool) bool {
	key := strings.ToLower(text)
	if public[key] {
		return true
	}
	project, rest, found := strings.Cut(key, ".")
	if !found || !public[project] {
		return false
	}
	return !Specific(rest)
}

func (d *deriver) add(source, text string) {
	d.addIf(source, text, isPublic(text, d.public))
}

// addWhole adds a whole handle taken from a live roster: a seat's real name, which no site word,
// however everyday, makes public. Only the exact public name itself is excluded; the rule that
// reads a public project's handle with a generic site as public is for invented placeholders.
func (d *deriver) addWhole(source, text string) {
	d.addIf(source, text, d.public[strings.ToLower(text)])
}

func (d *deriver) addIf(source, text string, public bool) {
	key := strings.ToLower(text)
	if d.seen[key] || !Specific(text) || public || holdsControl(text) {
		return
	}
	d.seen[key] = true
	d.out = append(d.out, Term{Source: source, Text: text})
}

// before is s up to the first sep.
func before(s, sep string) string {
	head, _, found := strings.Cut(s, sep)
	if !found {
		return s
	}
	return head
}

// handle adds a member handle (project.seat+where) in each form a document might write it: the
// whole handle, project.seat, and the project name. A part of a name is never a term alone: the
// first word of a compound project name is often an everyday word, and a gate that refuses
// ordinary prose is bypassed with --no-verify.
func (d *deriver) handle(handle string) {
	handle = strings.TrimSpace(handle)
	if d.live {
		d.addWhole(SourceMember, handle)
	} else {
		d.add(SourceMember, handle)
	}
	base := before(handle, "+")
	d.add(SourceMember, base)
	d.add(SourceMember, before(base, "."))
	d.addSite(handle)
}

// addSite adds a handle's site, the machine's name between the "+" and the engine's word
// (project.seat+site.engine), which is install-specific whatever name the project carries. A
// generic or short site (local, desk) is dropped by add, as any term is (issue 645).
func (d *deriver) addSite(handle string) {
	_, rest, found := strings.Cut(handle, "+")
	if !found {
		return
	}
	if dot := strings.LastIndex(rest, "."); dot > 0 {
		rest = rest[:dot]
	}
	d.add(SourceMember, rest)
}

// Specific is whether a term may block a commit: long enough, and not made only of generic words.
func Specific(text string) bool {
	if len(text) < MinSpecificLength {
		return false
	}
	words := strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	for _, w := range words {
		if !generic[w] && !allDigits(w) {
			return true
		}
	}
	return false
}

func allDigits(s string) bool {
	for _, r := range s {
		if !unicode.IsDigit(r) {
			return false
		}
	}
	return s != ""
}

// holdsControl is whether text holds a control character (a tab, a newline, a carriage return):
// no name has one, and a term with one would make Format write a line Parse refuses (#554).
func holdsControl(text string) bool {
	return strings.ContainsFunc(text, unicode.IsControl)
}

// listSources are the sources a list line may carry: the learned ones (a pinned name is never
// written to the list).
var listSources = map[string]bool{SourceTeam: true, SourceMember: true, SourceHostname: true}

// ListFormat is the newest list format this code reads. The file is shared by every checkout of
// a repository, old ones included, so a list may name its format in a header line: code that
// meets a higher number refuses the list and never rewrites it. Code from before the header reads
// the line as damaged: a scan refuses and a refresh drops the line and rewrites the list.
const ListFormat = 1

// listHeaderPrefix starts the header line, which is `# private-terms format N`.
const listHeaderPrefix = "# private-terms format "

// ListHeader is the header line of the format this code reads.
const ListHeader = listHeaderPrefix + "1"

// NewerFormatError is a list written in a format newer than this code knows.
type NewerFormatError struct{ Version int }

func (e *NewerFormatError) Error() string {
	return "the private-term list is in format " + strconv.Itoa(e.Version) + ", newer than this checkout's " + strconv.Itoa(ListFormat) + "; update this checkout, it is never rewritten by older code"
}

// HeaderError is a first line that starts the header but names no positive whole number as its
// version. It is refused like a newer format, never salvaged: the prefix is unambiguous.
type HeaderError struct{}

func (e *HeaderError) Error() string {
	return "the private-term list starts with a format header whose version is not a positive whole number; it is never rewritten"
}

// isHeader is whether a line starts the format header, whatever follows.
func isHeader(line string) bool {
	return strings.HasPrefix(strings.TrimSpace(line), strings.TrimSpace(listHeaderPrefix))
}

// headerVersion is the version a header line names, or a HeaderError.
func headerVersion(line string) (int, error) {
	rest := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), strings.TrimSpace(listHeaderPrefix)))
	n, err := strconv.Atoi(rest)
	if err != nil || n <= 0 || strconv.Itoa(n) != rest {
		return 0, &HeaderError{}
	}
	return n, nil
}

// bodyLines are the list's lines with their numbers, the blank ones and a first-line header
// left out. A list whose header names a newer format, or no whole-number version, is an error. A
// UTF-8 byte-order mark at the start of the file is not part of the first line.
func bodyLines(text string) ([]numbered, error) {
	var out []numbered
	first := true
	for n, line := range strings.Split(strings.TrimPrefix(text, "\xef\xbb\xbf"), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		if first && isHeader(line) {
			v, err := headerVersion(line)
			if err != nil {
				return nil, err
			}
			if v > ListFormat {
				return nil, &NewerFormatError{Version: v}
			}
		} else {
			out = append(out, numbered{n + 1, line})
		}
		first = false
	}
	return out, nil
}

type numbered struct {
	n    int
	text string
}

// Format is the list file's text: one SOURCE TAB TERM line per term, in format 0 (no header),
// which every checkout reads. Writing the header waits until every checkout reads it.
func Format(terms []Term) string {
	var b strings.Builder
	for _, t := range terms {
		b.WriteString(t.Source + "\t" + t.Text + "\n")
	}
	return b.String()
}

// ParseError is a list line that is not SOURCE TAB TERM. It names the line, never its text.
type ParseError struct{ Line int }

func (e *ParseError) Error() string {
	return "the private-term list is damaged at line " + strconv.Itoa(e.Line)
}

// parseLine is one list line as a term: a known source, a tab, and a term with no control
// character. A line torn by two writers (a tail starting mid-line) fails one of the three.
func parseLine(line string) (Term, bool) {
	source, term, ok := strings.Cut(line, "\t")
	if !ok || term == "" || !listSources[source] || holdsControl(term) {
		return Term{}, false
	}
	return Term{Source: source, Text: term}, true
}

// Parse reads the list file. A damaged line is an error: a list read half is not a list.
func Parse(text string) ([]Term, error) {
	lines, err := bodyLines(text)
	if err != nil {
		return nil, err
	}
	var out []Term
	for _, l := range lines {
		t, ok := parseLine(l.text)
		if !ok {
			return nil, &ParseError{Line: l.n}
		}
		out = append(out, t)
	}
	return out, nil
}

// Salvage reads a damaged list for refresh: the lines that parse, and how many did not. A header
// that is newer or unreadable is still an error: that list is not rebuilt.
func Salvage(text string) ([]Term, int, error) {
	lines, err := bodyLines(text)
	if err != nil {
		return nil, 0, err
	}
	var out []Term
	dropped := 0
	for _, l := range lines {
		if t, ok := parseLine(l.text); ok {
			out = append(out, t)
		} else {
			dropped++
		}
	}
	return out, dropped, nil
}

// Union merges lists, the first spelling of a term (case-folded) winning.
func Union(lists ...[]Term) []Term {
	seen := map[string]bool{}
	var out []Term
	for _, l := range lists {
		for _, t := range l {
			if k := strings.ToLower(t.Text); !seen[k] {
				seen[k] = true
				out = append(out, t)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Text < out[j].Text })
	return out
}
