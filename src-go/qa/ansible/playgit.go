package ansible

import (
	"io/fs"
	"regexp"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
	"mvdan.cc/sh/v3/syntax"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/gitdirectory"
)

// The play-git-directory-unchecked rule (CLAUDE/QA.md, "play-git-directory-unchecked"). A task
// that runs git in a directory acts on the repository git finds from there, which is the wanted
// one only when the directory is the top of its own checkout.
//
// The rule reads, in every play and task file: a git module task, which must set
// GIT_CEILING_DIRECTORIES in its environment; a git_config task on a repository, and a command,
// shell or raw task that runs git, whose directory an earlier task of the same file must have
// asked for with `git rev-parse --show-prefix` and failed on when the answer is not empty; and
// the shell includes and scripts the plays write, and the installer's shell (installerShell), each
// judged on its syntax tree (package gitdirectory).

const rulePlayGitDirectory = "play-git-directory-unchecked"

// gitCeiling bounds where git looks for a repository.
const gitCeiling = "GIT_CEILING_DIRECTORIES"

// shellShebang is the first line of a script for sh or bash.
var shellShebang = regexp.MustCompile(`^#!.*\b(?:ba)?sh\b`)

func playGitHead(at string) string { return at + ": " + rulePlayGitDirectory + ": " }

// playGitDirectories returns the rule's findings: the tasks', in file then task order, then the
// written shell's, then the installer's.
func playGitDirectories(fsys fs.FS, sources []yamlSource) []string {
	var out []string
	var scripts []includeText
	for _, src := range sources {
		for _, doc := range parsedDocs(src.data) {
			for _, top := range doc.Content {
				out = append(out, judgeGitTasks(src.rel, ruleTasks(top))...)
				scripts = append(scripts, writtenScripts(src.rel, runTasks(top))...)
			}
		}
	}
	scripts = append(allIncludes(fsys, sources), scripts...)
	for _, inc := range append(scripts, installerShell(fsys)...) {
		out = append(out, judgeShell(inc)...)
	}
	return out
}

// judgeShell judges the shell one task writes, or one piece of the installer's.
func judgeShell(inc includeText) []string {
	parsed, fail := parseInclude(inc)
	if fail != "" {
		return []string{playGitHead(inc.taskAt) + "the shell here cannot be read or parsed, so the rule cannot judge it"}
	}
	var out []string
	for _, f := range gitdirectory.Judge(parsed.file) {
		at := inc.rel + ":" + strconv.Itoa(inc.first+f.Line-1)
		out = append(out, playGitHead(at)+"git "+f.Verb+" runs in a directory nothing checked")
	}
	return out
}

// writtenScripts is every shell script a task holds as the content of the file it writes.
func writtenScripts(rel string, tasks []uxTask) []includeText {
	var out []includeText
	for _, t := range tasks {
		if t.module != modCopy {
			continue
		}
		node := argNode(managedArgs(t), "content")
		if node == nil || !shellShebang.MatchString(node.Value) {
			continue
		}
		first := node.Line
		if node.Style&(yaml.LiteralStyle|yaml.FoldedStyle) != 0 {
			first++
		}
		out = append(out, includeText{rel: rel, first: first, text: node.Value, taskAt: rel + ":" + t.line()})
	}
	return out
}

func judgeGitTasks(rel string, tasks []uxTask) []string {
	checked := map[string]bool{}
	var out []string
	for _, t := range tasks {
		at := playGitHead(rel + ":" + t.line())
		switch t.module {
		case "git":
			if !inEnvironment(t, gitCeiling) {
				out = append(out, at+"the git module looks above its dest; set "+gitCeiling+" to the parent of dest")
			}
		case "git_config":
			repo := scalarArg(managedArgs(t), "repo")
			if repo != "" && !checked[normaliseTemplate(repo)] {
				out = append(out, at+"no earlier task checked that repo is the top of its own checkout")
			}
		case modCommand, modShell, modRaw:
			dir, asks, verbs := gitTask(t)
			if asks {
				checked[dir] = true
				continue
			}
			if checked[dir] || inEnvironment(t, gitCeiling) || inEnvironment(t, "GIT_DIR") {
				continue
			}
			for _, verb := range verbs {
				out = append(out, at+"git "+verb+" runs in a directory no earlier task checked")
			}
		}
	}
	return out
}

// gitTask is what a command task does with git: the directory it names (its -C, or its chdir),
// whether it is the check itself, and the git commands that need one.
func gitTask(t uxTask) (string, bool, []string) {
	text := commandText(t.moduleValue())
	words := argvWords(t)
	if words == nil {
		words = strings.Fields(text)
	} else {
		text = quoted(words)
	}
	dir := normaliseTemplate(scalarArg(managedArgs(t), "chdir"))
	for i, w := range words {
		if w == "-C" && i+1 < len(words) {
			dir = normaliseTemplate(words[i+1])
		}
	}
	file, err := syntax.NewParser(syntax.Variant(syntax.LangBash)).Parse(strings.NewReader(neutralJinja(text)), "")
	if err != nil {
		if strings.Contains(text, "git ") {
			return dir, false, []string{"(a command that cannot be parsed)"}
		}
		return dir, false, nil
	}
	var verbs []string
	for _, f := range gitdirectory.Judge(file) {
		verbs = append(verbs, f.Verb)
	}
	return dir, dir != "" && strings.Contains(text, "--show-prefix") && failsOnAnswer(t), verbs
}

// failsOnAnswer is whether the task fails when its command prints anything.
func failsOnAnswer(t uxTask) bool {
	register := scalarArg([]*yaml.Node{t.node}, "register")
	condition := strings.ReplaceAll(nodeText(mappingValue(t.node, keyFailedWhen)), `"`, "'")
	return register != "" && strings.Contains(condition, register+".stdout != ''")
}

// quoted is an argv as one shell line, each Jinja tag kept as a word.
func quoted(words []string) string {
	out := make([]string, 0, len(words))
	for _, w := range words {
		q, err := syntax.Quote(neutralJinja(w), syntax.LangBash)
		if err != nil {
			q = "J"
		}
		out = append(out, q)
	}
	return strings.Join(out, " ")
}

// inEnvironment is whether the task, or a block or play around it, sets name.
func inEnvironment(t uxTask, name string) bool {
	for _, holder := range append([]*yaml.Node{t.node}, t.enclosing...) {
		if env := mappingValue(holder, keyEnvironment); env != nil && env.Kind == yaml.MappingNode && mappingValue(env, name) != nil {
			return true
		}
	}
	return false
}
