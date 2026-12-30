package downloadfail

import (
	"bytes"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/playscripts"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/qatrees"
)

// script is one text to judge as bash. An excerpt is a document's block, which need not be a whole
// script.
type script struct {
	path, text     string
	jinja, excerpt bool
	lineOf         func(n int) int
}

func itself(n int) int { return n }

// shellLanguages are the languages of the document blocks that are judged, beside dockerfile.
var shellLanguages = []string{"bash", "sh", "shell"}

// kind is a kind of file: the discovery's list it is in, which of that list it is, and its scripts.
type kind struct {
	list  string
	wants func(rel string) bool
	of    func(rel string, data []byte) ([]script, error)
}

var kinds = []kind{
	{"shell", func(rel string) bool { return !strings.HasPrefix(rel, fixtureTree) }, whole},
	{"yaml", playscripts.IsPlay, ofPlay},
	{"markdown", func(string) bool { return true }, ofDocument},
	{"tracked-files", func(rel string) bool { return path.Ext(rel) == ".j2" }, ofTemplate},
	{"tracked-files", isDockerfile, ofDockerfile},
}

// read is every script of the tree, and how many files they are from.
func read(fsys fs.FS, list func(name string) ([]string, error)) (scripts []script, files int, err error) {
	trees, err := qatrees.Load(fsys)
	if err != nil {
		return nil, 0, err
	}
	for _, k := range kinds {
		rels, err := list(k.list)
		if err != nil {
			return nil, 0, err
		}
		for _, rel := range slices.DeleteFunc(rels, func(rel string) bool { return !k.wants(rel) }) {
			found, err := k.read(fsys, trees, rel)
			if err != nil {
				return nil, 0, err
			}
			if len(found) > 0 {
				files++
			}
			scripts = append(scripts, found...)
		}
	}
	return scripts, files, nil
}

// read is the scripts of one file, none for one under an excluded tree.
func (k kind) read(fsys fs.FS, trees qatrees.Table, rel string) ([]script, error) {
	if out, err := trees.ExcludesFile(fsys, rel); err != nil || out {
		return nil, err
	}
	data, err := fs.ReadFile(fsys, rel)
	if err != nil {
		return nil, fmt.Errorf("cannot read %s: %w", rel, err)
	}
	found, err := k.of(rel, data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", rel, err)
	}
	return found, nil
}

func whole(rel string, data []byte) ([]script, error) {
	return []script{{path: rel, text: string(data), lineOf: itself}}, nil
}

// isDockerfile is an image's build file by its name, docker's or podman's.
func isDockerfile(rel string) bool {
	base := path.Base(rel)
	return strings.HasPrefix(base, "Dockerfile") || strings.HasPrefix(base, "Containerfile")
}

func ofDockerfile(rel string, data []byte) ([]script, error) {
	return []script{{path: rel, text: runInstructions(string(data)), lineOf: itself}}, nil
}

func ofTemplate(rel string, data []byte) ([]script, error) {
	if !playscripts.IsShellTemplate(rel, data) {
		return nil, nil
	}
	return []script{{path: rel, text: string(data), jinja: true, lineOf: itself}}, nil
}

func ofPlay(rel string, data []byte) ([]script, error) {
	held, err := playscripts.Of(data)
	if err != nil {
		return nil, err
	}
	scripts := make([]script, 0, len(held))
	for _, s := range held {
		scripts = append(scripts, script{path: rel, text: s.Text, jinja: true, lineOf: s.LineOf})
	}
	return scripts, nil
}

// placeholder is a name in angle brackets that a document's reader fills in. The start of a
// here-document (<<END>file) is none.
var placeholder = regexp.MustCompile(`(^|[^<])<[A-Za-z0-9]([\w ./:@-]*\w)?>`)

// asWord is a placeholder as one plain word, where bash would read two redirections.
func asWord(held string) string {
	before, name, _ := strings.Cut(held, "<")
	return before + strings.ReplaceAll(strings.TrimSuffix(name, ">"), " ", "_")
}

// ofDocument is a document's fenced blocks in a language that is judged.
func ofDocument(rel string, data []byte) ([]script, error) {
	var scripts []script
	err := ast.Walk(goldmark.DefaultParser().Parse(text.NewReader(data)), func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		block, ok := n.(*ast.FencedCodeBlock)
		if !ok || !entering || block.Lines().Len() == 0 {
			return ast.WalkContinue, nil
		}
		language := strings.ToLower(string(block.Language(data)))
		code := string(block.Lines().Value(data))
		switch {
		case language == "dockerfile":
			code = runInstructions(code)
		case !slices.Contains(shellLanguages, language):
			return ast.WalkContinue, nil
		}
		first := bytes.Count(data[:block.Lines().At(0).Start], []byte("\n")) + 1
		scripts = append(scripts, script{
			path: rel, text: placeholder.ReplaceAllStringFunc(code, asWord), excerpt: true,
			lineOf: func(n int) int { return first + n - 1 },
		})
		return ast.WalkContinue, nil
	})
	return scripts, err
}
