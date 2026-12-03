package checkoutpin

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"unicode"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/fsx"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// What host claude loads from a checkout at its start, held to a person's approval (Plan 00266
// Task A.7; issue #445, the owner's decision of 1 Dec: the pin, for every checkout, since any
// checkout may be mounted in a ccy container):
//
//   - A1. ClaudeFiles are read, each present or not: the hook settings (.claude/settings.json and
//     .claude/settings.local.json, whose hooks claude runs on the host), the MCP list (.mcp.json,
//     whose servers it starts) and the CLAUDE.md files it loads at its start; and CLAUDE.md and
//     CLAUDE.local.md in every directory above the checkout, which claude loads too.
//   - A2. Each file a CLAUDE.md names as an import (`@path`, at a line's start or after a blank),
//     and each file those import, up to maxImportDepth hops as claude follows them, is read too:
//     present or not, so one appearing changes the digest. A path outside the checkout is not
//     read (a container does not write it). The scan over-reads: an `@word` in prose is read as
//     an absent file, which costs nothing.
//   - A3. Every read is C1's: through an os.Root of the checkout, a link or anything but a regular
//     file at a name refused, a file over MaxFileBytes refused; a directory a token names is
//     hashed as a directory.
//   - A4. CheckClaudeConfig, which cc-claude runs before it becomes claude: no file present
//     passes; otherwise the digest must be the one recorded, or it is a RefusalError naming
//     `ccy-teams approve claude-config <checkout>`, and what changed since the approval (every
//     file against the content recorded with it; against nothing, the first time) is listed
//     (A6). The approval (V3) records the content it showed beside its digest, for that list.
//   - A5. The diff is line by line, each line through Shown (K6): `-` and the approved line's
//     number, `+` and the current line's.
//   - A6. The escape hatch is the approval, and both screens say what changed in words: a
//     refusal lists each file changed, new or removed since the approval, with what it is (a
//     hook program, a skill, a CLAUDE.md in a sub-folder...), up to maxListed, and ends naming
//     the one command; it shows no content and no digest. The approval lists every such file,
//     asks whether to show the changed lines (A5) first, then asks for the yes it records. There
//     is no way to start host claude once without approving: see Plan 00266 Task A.7.
//   - A7. The programs the settings run from inside the checkout are read too, each present or
//     not: every word of a `command` value in the settings files and .mcp.json (hooks, the
//     status line, MCP servers) that names a path in the checkout, `$CLAUDE_PROJECT_DIR` read as
//     the checkout: one with a `/`, or a bare word that is not a command's program (`bash
//     stop.sh`), and every word of an `args` list. What those programs run in turn is not
//     followed (the hooks daemon, issue #508).
//   - A8. What claude loads later in a session is read too: every file under ClaudeFolders
//     (hook programs, rules, agents, commands, skills), and every CLAUDE.md and CLAUDE.local.md
//     in a sub-folder (and what they import, A2). The sub-folder walk does not enter .git or a
//     nested checkout (a folder holding .git, which has its own approval), records a folder it
//     may not read as unreadable, and stops at maxWalkEntries; a link in a folder is refused (A3).
//     A folder a container makes look like a checkout, and a link to a folder the walk does not
//     enter, are known limits with a change during a session (issue #507).
const (
	// KindClaude approves ClaudeFiles and their imports.
	KindClaude Kind = "claude-config"
	// maxImportDepth is how many hops of imports claude follows.
	maxImportDepth = 5
	// maxClaudeFiles bounds the files there that one read follows (an absent one costs a name).
	maxClaudeFiles = 64
	// maxClaudeBytes is the most one read takes over all its files.
	maxClaudeBytes = 16 << 20
	// maxDiffCells bounds the line diff's table; a larger pair is shown whole, removed then added.
	maxDiffCells = 4_000_000
	// maxFolderFiles bounds the files A8 reads.
	maxFolderFiles = 4096
	// maxWalkEntries bounds the files and folders the sub-folder walk visits (A8).
	maxWalkEntries = 500_000
	// maxListed is the most changed files a refusal lists (A6).
	maxListed = 20
)

// ClaudeFiles are the files of a checkout host claude loads at its start (A1).
var ClaudeFiles = []string{
	".claude/settings.json", ".claude/settings.local.json", ".mcp.json",
	"CLAUDE.md", "CLAUDE.local.md", ".claude/CLAUDE.md",
}

// claudeSettings are the files of ClaudeFiles whose commands claude runs (A7).
var claudeSettings = []string{".claude/settings.json", ".claude/settings.local.json", ".mcp.json"}

// ClaudeFolders are the folders whose every file claude runs or loads during a session (A8).
var ClaudeFolders = []string{".claude/hooks", ".claude/rules", ".claude/agents", ".claude/commands", ".claude/skills"}

// projectDirVar is how a setting names the checkout.
var projectDirVar = regexp.MustCompile(`\$\{?CLAUDE_PROJECT_DIR\}?`)

// importToken is an import in a CLAUDE.md: `@` and a path, at a line's start or after any
// space (Unicode's too), the path running to the next space but an escaped one (`\ `).
var importToken = regexp.MustCompile(`(?:^|[\s\p{Z}])@((?:[^\s\p{Z}\\]|\\.)+)`)

// ClaudeConfigRead is the files A1 and A2 read in checkout, their digest, and whether any is
// there.
func ClaudeConfigRead(checkout string) (files []PinnedFile, digest string, present bool, err error) {
	root, err := os.OpenRoot(checkout)
	if err != nil {
		return nil, "", false, err
	}
	defer closeRoot(root, &err)
	w := composeWalk{root: root, checkout: checkout, seen: map[string]bool{}, left: maxClaudeBytes}
	var queue []queuedImport
	for _, name := range ClaudeFiles {
		here, err := w.claudeAdd(name)
		if err != nil {
			return nil, "", false, err
		}
		if here && strings.HasSuffix(name, ".md") {
			queue = append(queue, queuedImport{name, 0})
		}
	}
	nested, err := w.later()
	if err != nil {
		return nil, "", false, err
	}
	queue = append(queue, nested...)
	if err := w.ancestors(); err != nil {
		return nil, "", false, err
	}
	for i := 0; i < len(queue); i++ {
		more, err := w.followImports(queue[i])
		if err != nil {
			return nil, "", false, err
		}
		queue = append(queue, more...)
	}
	if len(w.read) == 0 {
		return nil, "", false, nil
	}
	sum := sha256.Sum256(w.text.Bytes())
	return w.read, hex.EncodeToString(sum[:]), true, nil
}

// later hashes A7's programs and A8's folders and sub-folder CLAUDE.md files, and is those
// CLAUDE.md files there, whose imports are to follow.
func (w *composeWalk) later() ([]queuedImport, error) {
	if err := w.programs(); err != nil {
		return nil, err
	}
	for _, dir := range ClaudeFolders {
		if err := w.folder(dir); err != nil {
			return nil, err
		}
	}
	nested, err := w.subfolderClaudeFiles()
	if err != nil {
		return nil, err
	}
	var queue []queuedImport
	for _, name := range nested {
		if w.seen[name] {
			queue = append(queue, queuedImport{name, 0})
			continue
		}
		here, err := w.claudeAdd(name)
		if err != nil {
			return nil, err
		}
		if here {
			queue = append(queue, queuedImport{name, 0})
		}
	}
	return queue, nil
}

// programs hashes each checkout path a setting names as a program to run (A7), present or not.
func (w *composeWalk) programs() error {
	for _, settings := range claudeSettings {
		var doc any
		if json.Unmarshal(w.content(settings), &doc) != nil {
			continue // not JSON, so claude runs nothing from it; its bytes are hashed (A1)
		}
		for _, command := range commandsIn(doc) {
			for _, rel := range programPaths(w.checkout, command.text, command.argsOnly) {
				if err := w.programAdd(rel); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// programAdd hashes one program file once, marked as one.
func (w *composeWalk) programAdd(rel string) error {
	if !w.seen[rel] {
		if _, err := w.claudeAdd(rel); err != nil {
			return err
		}
	}
	for i := range w.read {
		if w.read[i].Name == rel {
			w.read[i].Program = true
		}
	}
	return nil
}

// settingCommand is a command line a setting gives, or an MCP server's argument list joined by
// spaces (argsOnly: no word of it is a program found on PATH).
type settingCommand struct {
	text     string
	argsOnly bool
}

// commandsIn is every string value of a `command` key, and every `args` list, anywhere in doc,
// in the order of the keys (a map's own order would change the digest from read to read).
func commandsIn(doc any) []settingCommand {
	var out []settingCommand
	switch v := doc.(type) {
	case map[string]any:
		for _, key := range slices.Sorted(maps.Keys(v)) {
			value := v[key]
			if s, ok := value.(string); ok && key == "command" {
				out = append(out, settingCommand{s, false})
			}
			if list, ok := value.([]any); ok && key == "args" {
				out = append(out, settingCommand{joinStrings(list), true})
			}
			out = append(out, commandsIn(value)...)
		}
	case []any:
		for _, item := range v {
			out = append(out, commandsIn(item)...)
		}
	}
	return out
}

// joinStrings is the strings of list, joined by spaces.
func joinStrings(list []any) string {
	var words []string
	for _, item := range list {
		if s, ok := item.(string); ok {
			words = append(words, s)
		}
	}
	return strings.Join(words, " ")
}

// programPaths are the checkout paths a command names (A7), quotes dropped and
// `$CLAUDE_PROJECT_DIR` read as the checkout's own folder, relative to it (claude runs a hook
// there) or absolute inside it: each word holding a `/`, and each bare word that is an argument
// (`bash stop.sh`, an MCP server's `server.js`), not the program a shell finds on PATH.
func programPaths(checkout, command string, argsOnly bool) []string {
	text := projectDirVar.ReplaceAllString(command, ".")
	text = strings.NewReplacer(`"`, "", `'`, "").Replace(text)
	var out []string
	for _, segment := range strings.FieldsFunc(text, func(r rune) bool { return strings.ContainsRune(";&|()<>`\n", r) }) {
		for i, word := range strings.FieldsFunc(segment, unicode.IsSpace) {
			if rel, ok := programPath(checkout, word, argsOnly || i > 0); ok {
				out = append(out, rel)
			}
		}
	}
	return out
}

// programPath is one word of a command as a checkout path (programPaths), or false.
func programPath(checkout, word string, argument bool) (string, bool) {
	switch {
	case strings.ContainsAny(word[:1], "$~-") || strings.Contains(word, "://") || strings.Contains(word, "="):
		return "", false
	case !strings.Contains(word, "/") && !argument:
		return "", false
	}
	rel := path.Clean(word)
	if path.IsAbs(rel) {
		if !strings.HasPrefix(rel, checkout+"/") {
			return "", false
		}
		rel = strings.TrimPrefix(rel, checkout+"/")
	}
	return rel, rel != "." && rel != ".." && !strings.HasPrefix(rel, "../")
}

// folder hashes every file under one of ClaudeFolders (A8); a link in it is refused (A3).
func (w *composeWalk) folder(dir string) error {
	info, err := w.root.Lstat(dir)
	switch {
	case errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR):
		w.text.WriteString(dir + "\x00nofolder\x00")
		return nil
	case err != nil:
		return wrapRel(w.checkout, dir, err)
	case !info.IsDir():
		_, err := w.claudeAdd(dir)
		return err
	}
	return fs.WalkDir(w.root.FS(), dir, func(name string, entry fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return wrapRel(w.checkout, name, err)
		case entry.IsDir() || w.seen[name]:
			return nil
		case w.folderFiles >= maxFolderFiles:
			return fmt.Errorf("%s: %s hold more than %d files, which ccy does not read for an approval; hold fewer", w.checkout, strings.Join(ClaudeFolders, ", "), maxFolderFiles)
		}
		w.folderFiles++
		_, err = w.claudeAdd(name)
		return err
	})
}

// subfolderClaudeFiles are the CLAUDE.md and CLAUDE.local.md files in the checkout's
// sub-folders (A8), .git and nested checkouts not entered, an unreadable folder hashed as such.
func (w *composeWalk) subfolderClaudeFiles() ([]string, error) {
	var found []string
	visited := 0
	err := fs.WalkDir(w.root.FS(), ".", func(name string, entry fs.DirEntry, err error) error {
		if visited++; visited > maxWalkEntries {
			return fmt.Errorf("%s holds more than %d files and folders, too many to look through for the CLAUDE.md files claude loads from its sub-folders; start claude in the project's own folder", w.checkout, maxWalkEntries)
		}
		if errors.Is(err, fs.ErrPermission) && entry != nil && entry.IsDir() {
			w.text.WriteString(name + "\x00unreadable\x00")
			return fs.SkipDir
		}
		if err != nil {
			return wrapRel(w.checkout, name, err)
		}
		if entry.IsDir() {
			if name != "." && (entry.Name() == ".git" || w.nestedCheckout(name)) {
				return fs.SkipDir
			}
			return nil
		}
		base := entry.Name()
		if strings.Contains(name, "/") && name != ".claude/CLAUDE.md" && (base == "CLAUDE.md" || base == "CLAUDE.local.md") {
			found = append(found, name)
		}
		return nil
	})
	return found, err
}

// nestedCheckout is whether a folder holds .git, so is a checkout of its own.
func (w *composeWalk) nestedCheckout(dir string) bool {
	_, err := w.root.Lstat(dir + "/.git")
	return err == nil
}

// ancestorFiles are the files claude loads from each directory above the one it starts in.
var ancestorFiles = []string{"CLAUDE.md", "CLAUDE.local.md"}

// ancestors hashes ancestorFiles in every directory above the checkout, by their full path
// (A1): a worktree inside another checkout loads that checkout's, which its container writes.
// Their imports are not followed.
func (w *composeWalk) ancestors() error {
	for dir := filepath.Dir(w.checkout); ; dir = filepath.Dir(dir) {
		root, err := os.OpenRoot(dir)
		if err != nil {
			return fmt.Errorf("the CLAUDE.md files above %s: %w", w.checkout, err)
		}
		err = w.ancestorIn(root, dir)
		if closeErr := root.Close(); err == nil {
			err = closeErr
		}
		if err != nil || dir == filepath.Dir(dir) {
			return err
		}
	}
}

// ancestorIn hashes ancestorFiles in one directory above the checkout.
func (w *composeWalk) ancestorIn(root *os.Root, dir string) error {
	for _, name := range ancestorFiles {
		full := filepath.Join(dir, name)
		content, here, err := readPinnedUpTo(root, name, MaxFileBytes)
		if errors.Is(err, fs.ErrPermission) {
			w.text.WriteString(full + "\x00unreadable\x00")
			continue
		}
		if err != nil {
			return wrapRel(dir, name, err)
		}
		w.left -= int64(len(content))
		w.entry(full, here, content)
	}
	return nil
}

// queuedImport is a file read whose imports are still to follow, and its hops from A1's files.
type queuedImport struct {
	name  string
	depth int
}

// followImports hashes each file q imports not hashed yet (A2), and is those there, to follow.
func (w *composeWalk) followImports(q queuedImport) ([]queuedImport, error) {
	if q.depth >= maxImportDepth {
		return nil, nil
	}
	var more []queuedImport
	for _, rel := range w.imports(q.name) {
		if w.seen[rel] {
			continue
		}
		if w.importFiles >= maxClaudeFiles {
			return nil, fmt.Errorf("%s: the CLAUDE.md files import more than %d files, which ccy does not follow; import fewer", w.checkout, maxClaudeFiles)
		}
		here, err := w.claudeAdd(rel)
		if err != nil {
			return nil, err
		}
		if here {
			w.importFiles++
			more = append(more, queuedImport{rel, q.depth + 1})
		}
	}
	return more, nil
}

// claudeAdd hashes one file of A1 or A2 (A3), and says whether it is there.
func (w *composeWalk) claudeAdd(name string) (bool, error) {
	w.seen[name] = true
	info, err := w.root.Lstat(name)
	switch {
	case errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR):
		w.entry(name, false, nil)
		return false, nil
	case err != nil:
		return false, wrapRel(w.checkout, name, err)
	case info.IsDir():
		w.text.WriteString(name + "\x00dir\x00")
		return false, nil
	}
	content, here, err := w.readBounded(name, MaxFileBytes)
	if err != nil {
		return false, wrapRel(w.checkout, name, err)
	}
	w.entry(name, here, content)
	return here, nil
}

// imports are the checkout paths one file names as imports (A2), as written and with trailing
// punctuation cut, either of which claude may read.
func (w *composeWalk) imports(from string) []string {
	var out []string
	for _, m := range importToken.FindAllStringSubmatch(string(w.content(from)), -1) {
		token := strings.ReplaceAll(m[1], `\ `, " ")
		for _, ref := range []string{token, strings.TrimRight(token, ".,;:!?)]}'\"`")} {
			if rel, ok := w.importPath(from, ref); ok {
				out = append(out, rel)
			}
		}
	}
	return out
}

// importPath is an import's path relative to the checkout, or false when it is outside it.
func (w *composeWalk) importPath(from, ref string) (string, bool) {
	p := ref
	if startsAtHome(p) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", false
		}
		p = term.ExpandHome(p, home)
	}
	var rel string
	if path.IsAbs(p) {
		p = path.Clean(p)
		if !strings.HasPrefix(p, w.checkout+"/") {
			return "", false
		}
		rel = strings.TrimPrefix(p, w.checkout+"/")
	} else {
		rel = path.Clean(path.Join(path.Dir(from), p))
	}
	if rel == "." || rel == ".." || strings.HasPrefix(rel, "../") {
		return "", false
	}
	return rel, true
}

// CheckClaudeConfig is A4: nil when dir's files are approved or absent; otherwise the refusal,
// with what changed written to w.
func CheckClaudeConfig(getenv func(string) string, dir string, w io.Writer) error {
	checkout, err := RealCheckout(dir)
	if err != nil {
		return err
	}
	files, digest, present, err := ClaudeConfigRead(checkout)
	if err != nil || !present {
		return err
	}
	store, err := Locate(getenv)
	if err != nil {
		return err
	}
	err = store.Verify(checkout, KindClaude, digest)
	if refusal, refused := errors.AsType[*RefusalError](err); !refused || refusal == nil {
		return err
	}
	approved, readErr := store.readContent(checkout, KindClaude)
	if readErr != nil {
		return errors.Join(err, readErr)
	}
	changes := claudeChanges(approved, files)
	lines := append([]string{"What changed in the files host claude runs or loads from " + checkout + " since you last approved them:"},
		changeLines(changes, maxListed)...)
	if len(changes) == 0 {
		lines = append(lines, "  (no file's content changed: a covered folder appeared or went, or a folder became unreadable or readable)")
	}
	if approved == nil {
		lines = append([]string{"The files host claude runs or loads from " + checkout + ", none approved yet:"}, roleCounts(changes)...)
	}
	lines = append(lines, "A ccy container that mounts this checkout can write these files, and host claude runs its hooks, status line and MCP servers as you, so it waits for your look.")
	for _, line := range lines {
		if _, werr := io.WriteString(w, Shown(line)+"\n"); werr != nil {
			return errors.Join(err, werr)
		}
	}
	return err
}

// claudeChange is one file changed, new or removed since the approval (A6).
type claudeChange struct {
	state, name, role string
}

// claudeChanges are the files of current that differ from approved, in approved's order and
// then current's.
func claudeChanges(approved, current []PinnedFile) []claudeChange {
	old := map[string]PinnedFile{}
	var names []string
	for _, f := range approved {
		old[f.Name] = f
		names = append(names, f.Name)
	}
	now := map[string]PinnedFile{}
	for _, f := range current {
		now[f.Name] = f
		if _, ok := old[f.Name]; !ok {
			names = append(names, f.Name)
		}
	}
	var out []claudeChange
	for _, name := range names {
		a, wasThere := old[name]
		b, isThere := now[name]
		switch {
		case !wasThere:
			out = append(out, claudeChange{"new", name, claudeRole(b)})
		case !isThere:
			out = append(out, claudeChange{"removed", name, claudeRole(a)})
		case string(a.Content) != string(b.Content):
			out = append(out, claudeChange{"changed", name, claudeRole(b)})
		}
	}
	return out
}

// claudeRole is what a file is to claude, in words a person recognises (A6).
func claudeRole(f PinnedFile) string {
	name := f.Name
	base := path.Base(name)
	switch {
	case strings.HasPrefix(name, ".claude/hooks/"):
		return "a hook program"
	case f.Program:
		return "a program a setting runs (a hook, the status line or an MCP server)"
	case name == ".claude/settings.json" || name == ".claude/settings.local.json":
		return "settings: hooks, permissions, status line"
	case name == ".mcp.json":
		return "the MCP server list"
	case strings.HasPrefix(name, ".claude/rules/"):
		return "a rule"
	case strings.HasPrefix(name, ".claude/agents/"):
		return "an agent"
	case strings.HasPrefix(name, ".claude/commands/"):
		return "a slash command"
	case strings.HasPrefix(name, ".claude/skills/"):
		return "a skill"
	case path.IsAbs(name):
		return "a CLAUDE.md above the checkout"
	case slices.Contains(ClaudeFiles, name):
		return "a CLAUDE.md"
	case base == "CLAUDE.md" || base == "CLAUDE.local.md":
		return "a CLAUDE.md in a sub-folder"
	}
	return "a file a CLAUDE.md imports"
}

// roleCounts is how many of the changes are of each role, one role a line, in first-seen order.
func roleCounts(changes []claudeChange) []string {
	count := map[string]int{}
	var roles []string
	for _, ch := range changes {
		if count[ch.role] == 0 {
			roles = append(roles, ch.role)
		}
		count[ch.role]++
	}
	out := make([]string, 0, len(roles))
	for _, role := range roles {
		out = append(out, fmt.Sprintf("  %4d × %s", count[role], role))
	}
	return out
}

// changeLines are the changes, one a line, cut at limit (0: all).
func changeLines(changes []claudeChange, limit int) []string {
	width := 0
	for _, ch := range changes {
		width = min(max(width, len(ch.name)), 48)
	}
	var out []string
	for i, ch := range changes {
		if limit > 0 && i == limit {
			out = append(out, fmt.Sprintf("  … and %d more (the approval lists them all)", len(changes)-limit))
			break
		}
		out = append(out, fmt.Sprintf("  %-7s  %-*s  %s", ch.state, width, ch.name, ch.role))
	}
	return out
}

// approveClaude is V3 for KindClaude (A6): what changed since the last approval listed, its
// lines shown when asked, a person's yes, then the digest and the content shown recorded
// together.
func (c Command) approveClaude(ctx context.Context, dir string) term.ExitCode {
	files, digest, present, err := ClaudeConfigRead(dir)
	if err != nil {
		return c.fail(err)
	}
	if !present {
		c.say("✗ nothing to approve in " + dir + ": none of " + strings.Join(ClaudeFiles, ", ") + " is there")
		return term.ExitFailure
	}
	store, err := Locate(c.Getenv)
	if err != nil {
		return c.fail(err)
	}
	approved, err := store.readContent(dir, KindClaude)
	if err != nil {
		c.say("⚠  " + err.Error() + "; showing every line")
		approved = nil
	}
	c.say("Host claude, started in " + dir + ", runs and loads the files below: its hooks, status line and MCP servers run as you, on this machine, and a ccy container that mounts this checkout can write them.")
	changes := claudeChanges(approved, files)
	switch {
	case len(changes) == 0:
		c.say("  (no change since the last approval)")
	case approved == nil:
		c.say("None of them is approved yet:")
	default:
		c.say("Changed since the last approval:")
	}
	for _, line := range changeLines(changes, 0) {
		c.say(line)
	}
	if len(changes) > 0 {
		show, err := c.Confirm(ctx, "Show the changed lines before you decide?")
		if err != nil {
			return c.fail(err)
		}
		if show {
			for _, line := range claudeDiff(approved, files) {
				c.say(line)
			}
		}
	}
	yes, err := c.Confirm(ctx, "Approve these files of "+dir+" for host claude's starts?")
	if err != nil {
		return c.fail(err)
	}
	if !yes {
		c.say("Not approved; nothing recorded.")
		return term.ExitFailure
	}
	if err := os.MkdirAll(filepath.Dir(store.contentPath(dir, KindClaude)), 0o700); err != nil {
		return c.fail(err)
	}
	if err := store.recordContent(dir, KindClaude, files); err != nil {
		return c.fail(err)
	}
	if err := store.Record(dir, KindClaude, digest, c.Now()); err != nil {
		return c.fail(err)
	}
	c.say("✓ Approved. A change to them needs approving again.")
	return term.ExitOK
}

// snapshot is the content an approval showed, kept beside its digest for A4's diff.
type snapshot struct {
	Checkout string       `json:"checkout"`
	Files    []PinnedFile `json:"files"`
}

func (s Store) contentPath(checkout string, kind Kind) string {
	return s.path(checkout, kind) + ".content"
}

// recordContent keeps the files an approval showed; Record has made the directory.
func (s Store) recordContent(checkout string, kind Kind, files []PinnedFile) error {
	text, err := json.Marshal(snapshot{Checkout: checkout, Files: files})
	if err != nil {
		return err
	}
	return fsx.WriteAtomic(s.contentPath(checkout, kind), "the content approved of "+string(kind)+" in "+checkout, text, 0o600)
}

// readContent is the files the last approval showed; none when there was none.
func (s Store) readContent(checkout string, kind Kind) ([]PinnedFile, error) {
	file := s.contentPath(checkout, kind)
	data, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var snap snapshot
	if err := json.Unmarshal(data, &snap); err != nil {
		return nil, fmt.Errorf("%s is not the approved content of %s; approve again (%s): %w", file, checkout, ApproveVerb(kind, checkout), err)
	}
	if snap.Checkout != checkout {
		return nil, fmt.Errorf("%s is the approved content of %s, not of %s; approve again: %s", file, snap.Checkout, checkout, ApproveVerb(kind, checkout))
	}
	return snap.Files, nil
}

// claudeDiff is A5 over every file changed, added or removed (claudeChanges), each under its
// name, every line shown.
func claudeDiff(approved, current []PinnedFile) []string {
	content := func(files []PinnedFile, name string) []byte {
		for _, f := range files {
			if f.Name == name {
				return f.Content
			}
		}
		return nil
	}
	var out []string
	for _, ch := range claudeChanges(approved, current) {
		head := "── " + ch.name + " ──"
		if ch.state != "changed" {
			head = "── " + ch.name + " (" + ch.state + ") ──"
		}
		out = append(out, head)
		out = append(out, lineDiff(splitLines(content(approved, ch.name)), splitLines(content(current, ch.name)))...)
	}
	return out
}

func splitLines(b []byte) []string {
	text := strings.TrimSuffix(string(b), "\n")
	if text == "" {
		return nil
	}
	return strings.Split(text, "\n")
}

// lineDiff is A5 for one file: the lines of a not in b's longest common run, then b's.
func lineDiff(a, b []string) []string {
	if len(a)*len(b) > maxDiffCells {
		var out []string
		for i, l := range a {
			out = append(out, fmt.Sprintf("-%5d  %s", i+1, l))
		}
		for j, l := range b {
			out = append(out, fmt.Sprintf("+%5d  %s", j+1, l))
		}
		return out
	}
	// common[i][j] is the longest common run of a[i:] and b[j:].
	common := make([][]int, len(a)+1)
	for i := range common {
		common[i] = make([]int, len(b)+1)
	}
	for i := len(a) - 1; i >= 0; i-- {
		for j := len(b) - 1; j >= 0; j-- {
			if a[i] == b[j] {
				common[i][j] = common[i+1][j+1] + 1
			} else {
				common[i][j] = max(common[i+1][j], common[i][j+1])
			}
		}
	}
	var out []string
	i, j := 0, 0
	for i < len(a) || j < len(b) {
		switch {
		case i < len(a) && j < len(b) && a[i] == b[j]:
			i, j = i+1, j+1
		case j < len(b) && (i == len(a) || common[i][j+1] > common[i+1][j]):
			out = append(out, fmt.Sprintf("+%5d  %s", j+1, b[j]))
			j++
		default:
			out = append(out, fmt.Sprintf("-%5d  %s", i+1, a[i]))
			i++
		}
	}
	return out
}
