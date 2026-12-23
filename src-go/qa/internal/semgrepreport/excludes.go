package semgrepreport

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Excludes is a rule's paths.exclude globs, matched as semgrep matches a path against them.
// semgrep drops a file an exclude matches without saying so, so a gate that hands it such a file
// and then refuses a pass over every file it did not read must know the excludes too.
type Excludes []*regexp.Regexp

// CompileExcludes turns paths.exclude globs into the expressions Matches uses.
func CompileExcludes(globs []string) (Excludes, error) {
	out := make(Excludes, 0, len(globs))
	for _, glob := range globs {
		re, err := regexp.Compile(globRegexp(glob))
		if err != nil {
			return nil, fmt.Errorf("cannot read the exclude %q: %w", glob, err)
		}
		out = append(out, re)
	}
	return out, nil
}

// Matches is whether some glob drops the repository-relative path.
func (e Excludes) Matches(path string) bool {
	for _, re := range e {
		if re.MatchString(path) {
			return true
		}
	}
	return false
}

// Scope is which files a rule file reads: each rule's own paths.exclude. A rule file of several
// rules reads a file when any one of them does, so a file one rule excludes is still read when a
// sibling rule does not exclude it.
//
// A rule with a paths.include reads every file unless each include glob names files by an
// extension in its last segment (`.github/workflows/*.yml`, `scripts/ci-*.bash`). A caller drops
// work for a file judged unread (qa-changed drops the gate), so a wrong "unread" is the dangerous
// error, and include matching is unproven against semgrep: a bare (`docs`) or trailing-slash
// (`docs/`) directory pattern is one globRegexp does not match against `docs/a.md`, where semgrep
// does. Such a rule is judged to read everything, which only keeps a gate; a file-glob include
// cannot be a directory pattern and is matched as written.
type Scope struct {
	rules []ruleScope
}

// ruleScope is one rule's paths: the files it names (none listed: every file) less its excludes.
type ruleScope struct {
	include  Excludes
	restrict bool
	exclude  Excludes
}

// ParseScope reads the paths of every rule of the rule file named name. A file that does not
// decode, or holds no rule, is an error: an empty scope would read nothing, so every file would
// look excluded.
func ParseScope(name string, data []byte) (Scope, error) {
	var doc struct {
		Rules []struct {
			Paths struct {
				Include []string `yaml:"include"`
				Exclude []string `yaml:"exclude"`
			} `yaml:"paths"`
		} `yaml:"rules"`
	}
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return Scope{}, fmt.Errorf("cannot decode %s: %w", name, err)
	}
	if len(doc.Rules) == 0 {
		return Scope{}, fmt.Errorf("%s holds no rule", name)
	}
	var s Scope
	for _, r := range doc.Rules {
		exclude, err := CompileExcludes(r.Paths.Exclude)
		if err != nil {
			return Scope{}, fmt.Errorf("in %s: %w", name, err)
		}
		rs := ruleScope{exclude: exclude}
		if fileGlobs(r.Paths.Include) {
			if rs.include, err = CompileExcludes(r.Paths.Include); err != nil {
				return Scope{}, fmt.Errorf("in %s: %w", name, err)
			}
			rs.restrict = true
		} else if len(r.Paths.Include) > 0 {
			rs.exclude = nil
		}
		s.rules = append(s.rules, rs)
	}
	return s, nil
}

// Reads is whether some rule of the file reads the repository-relative path.
func (s Scope) Reads(path string) bool {
	for _, r := range s.rules {
		if r.restrict && !r.include.Matches(path) {
			continue
		}
		if !r.exclude.Matches(path) {
			return true
		}
	}
	return false
}

// fileExtensions are the extensions of the file kinds a semgrep rule here names. A wildcard plus
// any other dot can name a directory (`build/*.app`, `*.egg-info`), so it is not a file pattern.
var fileExtensions = []string{"yml", "yaml", "bash", "sh", "md", "go", "json", "toml", "py", "j2", "tsv"}

// fileGlobs is whether globs is a non-empty list each of which ends in a file pattern: a last
// path segment with a wildcard followed by a literal extension (`*.yml`, `ci-*.bash`) and no
// further wildcard. A dot alone proves nothing (`.github`, `vendor/github.com`, `docs/v1.2` are
// directories) and a literal file path says nothing of what else matches, so those are not file
// patterns and their rule reads everything.
func fileGlobs(globs []string) bool {
	for _, g := range globs {
		last := g[strings.LastIndex(g, "/")+1:]
		star := strings.LastIndex(last, "*")
		if star < 0 || strings.Contains(last, "**") || !strings.Contains(last[star:], ".") || strings.ContainsAny(last[star+1:], "*?[") {
			return false
		}
		if !slices.Contains(fileExtensions, last[strings.LastIndex(last, ".")+1:]) {
			return false
		}
	}
	return len(globs) > 0
}

// RuleExcludes is the paths.exclude list of one rule, read from the rule's YAML mapping. A rule
// without one has none; a paths or exclude of any other shape is refused, so a list written wrong
// is never read as no excludes.
func RuleExcludes(rule *yaml.Node) ([]string, error) {
	if rule.Kind != yaml.MappingNode {
		return nil, errors.New("a rule is not a mapping")
	}
	paths := valueOf(rule, "paths")
	if paths == nil {
		return nil, nil
	}
	if paths.Kind != yaml.MappingNode {
		return nil, errors.New("paths is not a mapping")
	}
	list := valueOf(paths, "exclude")
	if list == nil {
		return nil, nil
	}
	if list.Kind != yaml.SequenceNode {
		return nil, errors.New("paths.exclude is not a list")
	}
	globs := make([]string, 0, len(list.Content))
	for _, item := range list.Content {
		if item.Kind != yaml.ScalarNode {
			return nil, errors.New("a paths.exclude entry is not a string")
		}
		globs = append(globs, item.Value)
	}
	return globs, nil
}

// valueOf is the value of a key in a mapping node, or nil.
func valueOf(m *yaml.Node, key string) *yaml.Node {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return m.Content[i+1]
		}
	}
	return nil
}

// globRegexp turns a semgrep path glob into an expression that matches the way a gitignore
// pattern does: at any depth, unless the glob starts with `/`, which anchors it to the root.
// `*` stays within a path segment, `**` crosses segments and `**/` may match no directory.
func globRegexp(glob string) string {
	var b strings.Builder
	if rooted, ok := strings.CutPrefix(glob, "/"); ok {
		glob = rooted
		b.WriteString("^")
	} else {
		b.WriteString("^(?:.*/)?")
	}
	for i := 0; i < len(glob); i++ {
		switch {
		case strings.HasPrefix(glob[i:], "**/"):
			b.WriteString("(?:.*/)?")
			i += 2
		case strings.HasPrefix(glob[i:], "**"):
			b.WriteString(".*")
			i++
		case glob[i] == '*':
			b.WriteString("[^/]*")
		case glob[i] == '?':
			b.WriteString("[^/]")
		default:
			b.WriteString(regexp.QuoteMeta(glob[i : i+1]))
		}
	}
	b.WriteString("$")
	return b.String()
}
