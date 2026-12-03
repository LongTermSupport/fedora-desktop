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
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"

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
//     file against the content recorded with it; against nothing, the first time) is printed.
//     The approval (V3) records the content it showed beside its digest, for that diff.
//   - A5. The diff is line by line, each line through Shown (K6): `-` and the approved line's
//     number, `+` and the current line's.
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
	// maxDiffLines is the most lines one diff prints.
	maxDiffLines = 2000
)

// ClaudeFiles are the files of a checkout host claude loads at its start (A1).
var ClaudeFiles = []string{
	".claude/settings.json", ".claude/settings.local.json", ".mcp.json",
	"CLAUDE.md", "CLAUDE.local.md", ".claude/CLAUDE.md",
}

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
		if len(w.read) >= maxClaudeFiles {
			return nil, fmt.Errorf("%s: the CLAUDE.md files import more than %d files, which ccy does not follow; import fewer", w.checkout, maxClaudeFiles)
		}
		here, err := w.claudeAdd(rel)
		if err != nil {
			return nil, err
		}
		if here {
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
	for _, line := range claudeDiff(approved, files, maxDiffLines) {
		if _, werr := io.WriteString(w, Shown(line)+"\n"); werr != nil {
			return errors.Join(err, werr)
		}
	}
	return err
}

// approveClaude is V3 for KindClaude: what changed since the last approval (every line, the
// first time) shown, a person's yes, then the digest and the content shown recorded together.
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
	c.say("What host claude would load from " + dir + " at its start (hooks and MCP servers run as you, on this machine), against the last approval:")
	diff := claudeDiff(approved, files, 0)
	if len(diff) == 0 {
		c.say("  (no change in content)")
	}
	for _, line := range diff {
		c.say(line)
	}
	yes, err := c.Confirm(ctx, "Approve this content of "+dir+" for host claude's starts?")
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

// claudeDiff is A5 over every file: each one changed, added or removed under its name; a limit
// above 0 cuts a refusal's diff short, and an approval passes 0, so it shows every line.
func claudeDiff(approved, current []PinnedFile, limit int) []string {
	old := map[string][]byte{}
	var names []string
	for _, f := range approved {
		old[f.Name] = f.Content
		names = append(names, f.Name)
	}
	now := map[string][]byte{}
	for _, f := range current {
		now[f.Name] = f.Content
		if _, ok := old[f.Name]; !ok {
			names = append(names, f.Name)
		}
	}
	var out []string
	for _, name := range names {
		a, wasThere := old[name]
		b, isThere := now[name]
		if wasThere == isThere && string(a) == string(b) {
			continue
		}
		head := "── " + name + " ──"
		switch {
		case !wasThere:
			head = "── " + name + " (new) ──"
		case !isThere:
			head = "── " + name + " (removed) ──"
		}
		out = append(out, head)
		out = append(out, lineDiff(splitLines(a), splitLines(b))...)
	}
	if limit > 0 && len(out) > limit {
		more := len(out) - limit
		out = append(out[:limit], fmt.Sprintf("… and %d more lines (the approval shows them all)", more))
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
