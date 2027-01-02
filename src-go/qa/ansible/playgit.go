package ansible

import (
	"fmt"
	"hash/fnv"
	"io/fs"
	"path"
	"regexp"
	"slices"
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
// shell or raw task or a cron job that runs git, whose directory an earlier task of the same play
// must have asked for with `git rev-parse --show-prefix` and failed on when the answer is not
// empty, under no condition the later task does not have too; and the shell includes and scripts
// the plays write, and the installer's shell (installerShell), each judged on its syntax tree
// (package gitdirectory).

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
	inc.text = namedJinja(inc.text)
	file, err := parseShell(inc)
	if err != nil {
		return []string{playGitHead(inc.taskAt) + "the shell here cannot be read or parsed, so the rule cannot judge it: " + err.Error()}
	}
	var out []string
	for _, f := range gitdirectory.Judge(file) {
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

// checkedTops are the directories the tasks so far asked git about, each with the conditions its
// check ran under.
type checkedTops map[string][][]string

// cover is whether a check of dir ran whenever a task under these conditions runs.
func (c checkedTops) cover(dir string, conditions []string) bool {
	return dir != "" && slices.ContainsFunc(c[dir], func(needed []string) bool {
		return !slices.ContainsFunc(needed, func(one string) bool { return !slices.Contains(conditions, one) })
	})
}

func judgeGitTasks(rel string, tasks []uxTask) []string {
	checked := checkedTops{}
	var play *yaml.Node
	var out []string
	for _, t := range tasks {
		if p := playOf(t); p != play {
			play, checked = p, checkedTops{}
		}
		for _, why := range checked.judge(t) {
			out = append(out, playGitHead(rel+":"+t.line())+why)
		}
	}
	return out
}

// judge says what is wrong with the git of one task, and records what the task checks.
func (c checkedTops) judge(t uxTask) []string {
	conditions := conditionsOver(t)
	switch t.module {
	case "git":
		if !inEnvironment(t, gitCeiling) {
			return []string{"the git module looks above its dest; set " + gitCeiling + " to the parent of dest"}
		}
	case "git_config":
		repo := scalarArg(managedArgs(t), "repo")
		if repo != "" && !c.cover(namedJinja(repo), conditions) {
			return []string{"no earlier task checked that repo is the top of its own checkout"}
		}
	case modCommand, modShell, modRaw, "cron":
		return c.judgeCommand(t, conditions)
	}
	return nil
}

func (c checkedTops) judgeCommand(t uxTask, conditions []string) []string {
	git := readGitTask(t)
	// The answer is judged when the task ends, so a check covers the tasks after its own.
	defer func() {
		for _, dir := range git.asked {
			c[dir] = append(c[dir], conditions)
		}
	}()
	if inEnvironment(t, gitCeiling) || inEnvironment(t, "GIT_DIR") {
		return nil
	}
	var out []string
	for _, f := range git.found {
		if !c.cover(f.Directory, conditions) {
			out = append(out, "git "+f.Verb+" runs in a directory no earlier task checked")
		}
	}
	return out
}

// playOf is the play a task is in, or nil in a file of tasks.
func playOf(t uxTask) *yaml.Node {
	if len(t.enclosing) > 0 && mappingValue(t.enclosing[0], "hosts") != nil {
		return t.enclosing[0]
	}
	return nil
}

// conditionsOver are the conditions a task runs under: its own when, and those around it.
func conditionsOver(t uxTask) []string {
	var out []string
	for _, holder := range append([]*yaml.Node{t.node}, t.enclosing...) {
		if when := mappingValue(holder, "when"); when != nil {
			out = append(out, nodeText(when))
		}
	}
	return out
}

// gitTask is what a command task does with git: the directories it asks git about, failing on a
// wrong answer, and the git commands that need one, each with the directory it runs in.
type gitTask struct {
	asked []string
	found []gitdirectory.Finding
}

func readGitTask(t uxTask) gitTask {
	text := commandText(t.moduleValue())
	if words := argvWords(t); words != nil {
		text = quoted(words)
	}
	if t.module == "cron" {
		text = scalarArg(managedArgs(t), "job")
	}
	file, err := syntax.NewParser(syntax.Variant(syntax.LangBash)).Parse(strings.NewReader(namedJinja(text)), "")
	if err != nil {
		if strings.Contains(text, "git ") {
			return gitTask{found: []gitdirectory.Finding{{Verb: "(in a command that cannot be parsed)"}}}
		}
		return gitTask{}
	}
	from := namedJinja(scalarArg(managedArgs(t), "chdir"))
	if gitdirectory.Moves(file) {
		from = ""
	}
	git := gitTask{found: gitdirectory.Judge(file)}
	for i, f := range git.found {
		git.found[i].Directory = directoryFrom(from, f.Directory)
	}
	if failsOnAnswer(t) {
		for _, dir := range gitdirectory.Asked(file) {
			git.asked = append(git.asked, directoryFrom(from, dir))
		}
	}
	return git
}

// directoryFrom is the directory a -C names for a command that starts in from; "" is not known.
func directoryFrom(from, dir string) string {
	switch {
	case dir == "":
		return from
	case strings.HasPrefix(dir, "/") || strings.HasPrefix(dir, "$") || strings.HasPrefix(dir, jinjaName):
		return dir
	case from == "":
		return ""
	}
	return path.Join(from, dir)
}

// jinjaName starts the word an expression is replaced by.
const jinjaName = "JINJA"

// namedJinja is text a shell parser reads, in which the same expression is always the same word.
func namedJinja(text string) string {
	return neutralJinja(jinjaExpr.ReplaceAllStringFunc(text, func(span string) string {
		inner := strings.TrimSpace(strings.TrimSuffix(jinjaExpr.FindStringSubmatch(span)[1], "| quote"))
		sum := fnv.New32a()
		if _, err := sum.Write([]byte(inner)); err != nil {
			return span
		}
		return fmt.Sprintf("%s%08x", jinjaName, sum.Sum32()) + strings.Repeat("\n", strings.Count(span, "\n"))
	}))
}

// failsOnAnswer is whether the task fails when its command prints anything.
func failsOnAnswer(t uxTask) bool {
	register := scalarArg([]*yaml.Node{t.node}, "register")
	condition := strings.ReplaceAll(nodeText(mappingValue(t.node, keyFailedWhen)), `"`, "'")
	return register != "" && strings.Contains(condition, register+".stdout != ''")
}

// quoted is an argv as one shell line, each expression kept as a word.
func quoted(words []string) string {
	out := make([]string, 0, len(words))
	for _, w := range words {
		q, err := syntax.Quote(namedJinja(w), syntax.LangBash)
		if err != nil {
			q = "J"
		}
		out = append(out, q)
	}
	return strings.Join(out, " ")
}

// inEnvironment is whether the task, or a block or play around it, sets name.
func inEnvironment(t uxTask, name string) bool {
	for _, holder := range append([]*yaml.Node{t.node}, reversed(t.enclosing)...) {
		env := mappingValue(holder, keyEnvironment)
		if env == nil || env.Kind != yaml.MappingNode {
			continue
		}
		if value := mappingValue(env, name); value != nil {
			return value.Value != "" && value.Tag != "!!null"
		}
	}
	return false
}
