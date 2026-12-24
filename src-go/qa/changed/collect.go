package changed

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/gittree"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/proc"
)

// collected is the changed files: those still on disk, those deleted (which have nothing left
// to check but may still owe a whole gate), and one note per git-listed path that is neither.
type collected struct {
	existing, deleted, notes []string
	// added are the existing files the base does not have, a renamed file's new name among them.
	added []string
}

// sessionRunner runs a command as the session does, isolated, so the top-level question is asked
// under the same environment as every other git command.
type sessionRunner struct{ s *session }

func (r sessionRunner) Run(ctx context.Context, cmd proc.Cmd) (proc.Result, error) {
	return r.s.runCmd(ctx, cmd)
}

// openTree opens the root as its work tree's top level, once per session: a root inside another
// checkout is refused, never diffed as that checkout (issue #752).
func (s *session) openTree(ctx context.Context) error {
	if s.tree != nil {
		return nil
	}
	tree, err := gittree.Open(ctx, sessionRunner{s}, filepath.EvalSymlinks, s.root)
	if err != nil {
		return fmt.Errorf("cannot list changed files: %w", err)
	}
	s.tree = &tree
	return nil
}

// gitCmd is git with args in the root's work tree, opened first if it is not yet.
func (s *session) gitCmd(ctx context.Context, args ...string) (proc.Cmd, error) {
	if err := s.openTree(ctx); err != nil {
		return proc.Cmd{}, err
	}
	return s.tree.Cmd(args...), nil
}

// git runs git in the root and returns its standard output, failing on any non-zero status.
func (s *session) git(ctx context.Context, args ...string) (string, error) {
	cmd, err := s.gitCmd(ctx, args...)
	if err != nil {
		return "", err
	}
	res, err := s.runCmd(ctx, cmd)
	if err != nil {
		return "", err
	}
	if res.Code != 0 {
		return "", fmt.Errorf("git %s exited %d: %s", strings.Join(args, " "), res.Code, strings.TrimSpace(res.Stderr))
	}
	return res.Stdout, nil
}

// nulList splits git's -z output.
func nulList(out string) []string {
	var names []string
	for name := range strings.SplitSeq(out, "\x00") {
		if name != "" {
			names = append(names, name)
		}
	}
	return names
}

// forkBase moves a --base ref that HEAD does not contain to the commit HEAD split from it (issue
// 675). Diffed against the ref itself, every change the ref took since the split would be judged
// too, reversed, as this branch's. A ref HEAD contains is its own split point and stays as named.
func (s *session) forkBase(ctx context.Context) error {
	if !s.opts.baseGiven || s.opts.explicit {
		return nil
	}
	ref := s.opts.base
	fail := func(err error) error { return fmt.Errorf("cannot list changed files vs %s: %w", ref, err) }
	// merge-base first: its refusal of a bad ref names the ref, and its exit 1 with nothing said
	// is the one answer for a ref that shares no commit with HEAD.
	cmd, err := s.gitCmd(ctx, "merge-base", ref, "HEAD")
	if err != nil {
		return fail(err)
	}
	res, err := s.runCmd(ctx, cmd)
	if err != nil {
		return fail(err)
	}
	switch {
	case res.Code == 1 && strings.TrimSpace(res.Stderr) == "":
		return fail(errors.New("no commit HEAD shares with it, so there is no point HEAD split from it to diff from"))
	case res.Code != 0:
		return fail(fmt.Errorf("git merge-base %s HEAD exited %d: %s", ref, res.Code, strings.TrimSpace(res.Stderr)))
	}
	tip, err := s.git(ctx, "rev-parse", "--verify", ref+"^{commit}")
	if err != nil {
		return fail(err)
	}
	tip, fork := strings.TrimSpace(tip), strings.TrimSpace(res.Stdout)
	if fork != tip {
		s.opts.baseName, s.opts.base = ref, fork
	}
	return nil
}

// baseLabel names what the changed files were diffed against, for the report.
func (s *session) baseLabel() string {
	if s.opts.baseName == "" {
		return s.opts.base
	}
	return fmt.Sprintf("%s, from where this branch split from it (%.12s)", s.opts.baseName, s.opts.base)
}

// collectGit lists the files changed against base (the working tree against base, so staged,
// unstaged and committed-since-base changes all appear) plus untracked files that are not
// ignored. A failing git is an error: a bad ref must not read as "nothing to check".
func (s *session) collectGit(ctx context.Context, base string) (collected, error) {
	fail := func(err error) (collected, error) {
		return collected{}, fmt.Errorf("cannot list changed files vs %s: %w", base, err)
	}
	// One diff gives every file with its status, so an edit made while this runs cannot put a file in
	// one list and not in another. Without renames, a renamed file is one deleted and one added.
	diff, err := s.git(ctx, "diff", "--name-status", "-z", "--no-renames", base, "--")
	if err != nil {
		return fail(err)
	}
	present, removed, created, err := byStatus(diff)
	if err != nil {
		return fail(err)
	}
	untracked, err := s.git(ctx, "ls-files", "-z", "--others", "--exclude-standard")
	if err != nil {
		return fail(err)
	}
	loose := nulList(untracked)
	fresh := slices.Concat(created, loose)
	names := slices.Concat(present, loose)
	slices.Sort(names)
	var out collected
	for _, name := range slices.Compact(names) {
		regular, err := isRegular(filepath.Join(s.root, name))
		if err != nil {
			return collected{}, err
		}
		if regular {
			out.existing = append(out.existing, name)
			if slices.Contains(fresh, name) {
				out.added = append(out.added, name)
			}
		} else {
			out.notes = append(out.notes, name+": not a regular file (a directory, submodule or dangling link), not checked")
		}
	}
	slices.Sort(removed)
	for _, name := range slices.Compact(removed) {
		if !slices.Contains(out.existing, name) {
			out.deleted = append(out.deleted, name)
		}
	}
	return out, nil
}

// byStatus splits git's --name-status -z output (a status, then its path) into the files that are
// there, those of them the base lacks, and the deleted ones.
func byStatus(diff string) (present, removed, created []string, err error) {
	fields := nulList(diff)
	if len(fields)%2 != 0 {
		return nil, nil, nil, fmt.Errorf("git diff --name-status gave a status without a path: %q", fields[len(fields)-1])
	}
	for pair := range slices.Chunk(fields, 2) {
		switch status, name := pair[0], pair[1]; status {
		case "D":
			removed = append(removed, name)
		case "A":
			created = append(created, name)
			present = append(present, name)
		case "M", "T", "U":
			present = append(present, name)
		default:
			return nil, nil, nil, fmt.Errorf("git diff --name-status gave %s an unknown status %q", name, status)
		}
	}
	return present, removed, created, nil
}

// isRegular is whether path is a regular file, following symlinks; a path that is not there is
// simply not a file.
func isRegular(path string) (bool, error) {
	info, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("cannot stat %s: %w", path, err)
	}
	return info.Mode().IsRegular(), nil
}

// collectExplicit takes the files named on the command line: cleaned to repo-relative paths
// (a path outside the repository is refused), de-duplicated, and a path that is not there is
// dropped with a word on stderr, unless none exists, which is an error (an all-typo list must
// not pass as "nothing to check"). A named directory or other non-file is refused.
func (s *session) collectExplicit(args []string) (collected, error) {
	var out collected
	for _, arg := range args {
		rel, err := s.relative(arg)
		if err != nil {
			return collected{}, err
		}
		if slices.Contains(out.existing, rel) {
			continue
		}
		info, err := os.Stat(filepath.Join(s.root, rel))
		switch {
		case errors.Is(err, fs.ErrNotExist):
			s.errf("qa-changed: %s does not exist, ignored\n", rel)
		case err != nil:
			return collected{}, fmt.Errorf("cannot stat %s: %w", rel, err)
		case !info.Mode().IsRegular():
			return collected{}, fmt.Errorf("%s is not a regular file", rel)
		default:
			out.existing = append(out.existing, rel)
		}
	}
	if len(out.existing) == 0 {
		return collected{}, fmt.Errorf("--files names no existing file (%s)", strings.Join(args, " "))
	}
	return out, nil
}

// relative cleans a path given on the command line to a path relative to the root.
func (s *session) relative(arg string) (string, error) {
	rel := filepath.Clean(arg)
	if filepath.IsAbs(rel) {
		var err error
		if rel, err = filepath.Rel(s.root, rel); err != nil {
			return "", fmt.Errorf("%s is outside the repository %s", arg, s.root)
		}
	}
	if rel == "." || rel == ".." || strings.HasPrefix(rel, "../") {
		return "", fmt.Errorf("%s is outside the repository %s or is the root itself", arg, s.root)
	}
	return rel, nil
}
