package gitx

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/execx"
)

// plantedCheckout is a real checkout whose own .git/config names programs, as a container that
// mounts it could write: an fsmonitor, a hooks directory with every hook this package's verbs
// could fire, and (with filter) a clean filter every file is given by .gitattributes. Each
// program appends its name to ran when git starts it.
func plantedCheckout(t *testing.T, filter bool) (g *Git, checkout, ran string) {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	root := t.TempDir()
	g, checkout, ran = New(execx.OS{}), filepath.Join(root, "checkout"), filepath.Join(root, "ran")
	p := upstreamPair{g: g}
	p.git(t, root, "init", "--quiet", "--initial-branch", "main", checkout)
	p.commit(t, checkout, "first")
	program := func(name string) string {
		path := filepath.Join(root, name)
		body := "#!/bin/sh\necho " + name + " >>" + ran + "\nexit 1\n"
		if err := os.WriteFile(path, []byte(body), 0o700); err != nil {
			t.Fatal(err)
		}
		return path
	}
	hooks := filepath.Join(root, "hooks")
	if err := os.Mkdir(hooks, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, hook := range []string{"pre-commit", "commit-msg", "post-commit", "post-merge", "post-checkout", "reference-transaction", "pre-auto-gc"} {
		if err := os.Rename(program(hook), filepath.Join(hooks, hook)); err != nil {
			t.Fatal(err)
		}
	}
	p.git(t, checkout, "config", "core.fsmonitor", program("fsmonitor"))
	p.git(t, checkout, "config", "core.hooksPath", hooks)
	if filter {
		p.git(t, checkout, "config", "filter.planted.clean", program("clean"))
		if err := os.WriteFile(filepath.Join(checkout, ".gitattributes"), []byte("* filter=planted\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return g, checkout, ran
}

func ranPrograms(t *testing.T, ran string) string {
	t.Helper()
	data, err := os.ReadFile(ran)
	if os.IsNotExist(err) {
		return ""
	}
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(data))
}

// Red on the unhardened package: git ran the checkout's fsmonitor and hooks for these verbs.
func TestRealGitRunsNoProgramTheCheckoutNames(t *testing.T) {
	g, checkout, ran := plantedCheckout(t, false)
	ctx := context.Background()
	if err := os.WriteFile(filepath.Join(checkout, "first"), []byte("changed\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := g.ProjectHere(ctx, checkout); err != nil {
		t.Fatal(err)
	}
	if _, err := g.ListFiles(ctx, checkout); err != nil {
		t.Fatal(err)
	}
	if _, err := g.TrackedUnder(ctx, checkout, "."); err != nil {
		t.Fatal(err)
	}
	if _, err := g.ChangedPaths(ctx, checkout); err != nil {
		t.Fatal(err)
	}
	dirty, err := g.Dirty(ctx, checkout)
	if err != nil || !dirty {
		t.Fatalf("dirty %v, %v", dirty, err)
	}
	if got := ranPrograms(t, ran); got != "" {
		t.Fatalf("host git's reads ran programs the checkout names: %q", got)
	}
	if err := g.SetLocalConfig(ctx, checkout, "user.name", "t"); err != nil {
		t.Fatal(err)
	}
	if err := g.SetLocalConfig(ctx, checkout, "user.email", "t@example.com"); err != nil {
		t.Fatal(err)
	}
	if err := g.CommitAll(ctx, checkout, "second"); err != nil {
		t.Fatal(err)
	}
	if got := ranPrograms(t, ran); got != "" {
		t.Fatalf("host git ran programs the checkout names: %q", got)
	}
}

// The overrides hold with no read of the config first (Plan 00266 review 2, S3: a container can
// write the config between that read and git's own): git run straight from command, past the
// check, in a checkout whose own config names an upload-pack for a remote not called origin, a
// gpg program that signing and log.showSignature would run, and an alternate-refs command,
// runs none of them. Red on the hardening before review 2, which named none of these.
func TestRealGitOverridesHoldWithoutTheCheck(t *testing.T) {
	g, checkout, ran := plantedCheckout(t, false)
	ctx := context.Background()
	root := filepath.Dir(checkout)
	p := upstreamPair{g: g}
	up := filepath.Join(root, "up")
	p.git(t, root, "init", "--quiet", "--initial-branch", "main", up)
	p.commit(t, up, "theirs")
	program := func(name string) string {
		path := filepath.Join(root, name)
		if err := os.WriteFile(path, []byte("#!/bin/sh\necho "+name+" >>"+ran+"\nexit 1\n"), 0o700); err != nil {
			t.Fatal(err)
		}
		return path
	}
	for _, kv := range [][2]string{
		{"remote.up.url", up},
		{"remote.up.fetch", "+refs/heads/*:refs/remotes/up/*"},
		{"remote.up.uploadpack", program("uploadpack")},
		{"gpg.program", program("gpg")},
		{"commit.gpgSign", "true"},
		{"log.showSignature", "true"},
		{"core.alternateRefsCommand", program("alternaterefs")},
		{"user.name", "t"},
		{"user.email", "t@example.com"},
	} {
		p.git(t, checkout, "config", kv[0], kv[1])
	}
	tree, err := g.run(ctx, checkout, "rev-parse", "HEAD^{tree}")
	if err != nil {
		t.Fatal(err)
	}
	head, err := g.Head(ctx, checkout)
	if err != nil {
		t.Fatal(err)
	}
	signed := filepath.Join(root, "signed-commit")
	body := "tree " + strings.TrimSpace(string(tree.Stdout)) + "\nparent " + head +
		"\nauthor t <t@example.com> 1700000000 +0000\ncommitter t <t@example.com> 1700000000 +0000\n" +
		"gpgsig -----BEGIN PGP SIGNATURE-----\n \n iQ==\n -----END PGP SIGNATURE-----\n\nsigned\n"
	if err := os.WriteFile(signed, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	sha, err := g.run(ctx, checkout, "hash-object", "-t", "commit", "-w", signed)
	if err != nil {
		t.Fatal(err)
	}
	p.git(t, checkout, "update-ref", "refs/heads/signed", strings.TrimSpace(string(sha.Stdout)))
	if _, err := g.FirstParentLog(ctx, checkout, "signed"); err != nil {
		t.Fatal(err)
	}
	r, err := within(checkout)
	if err != nil {
		t.Fatal(err)
	}
	// Alternates are refused by the walk (review 4); written after it, as a container racing the
	// host would, they still reach no alternate-refs command.
	alternates := filepath.Join(checkout, ".git", "objects", "info", "alternates")
	if err := os.WriteFile(alternates, []byte(filepath.Join(up, ".git", "objects")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"fetch", "--quiet", uploadPackArg, "up"},
		{"commit", "--quiet", "--allow-empty", "--message", "unsigned"},
		{"log", "--first-parent", "-z", "--format=%H", "signed"},
	} {
		if _, err := g.runCmd(ctx, command(r, localTrust, args...)); err != nil {
			t.Fatalf("git %v: %v (ran %q)", args, err, ranPrograms(t, ran))
		}
	}
	if got := ranPrograms(t, ran); got != "" {
		t.Fatalf("host git ran programs the checkout names, with no check first: %q", got)
	}
}

// A clean filter has a name of the checkout's choosing, so no override reaches it: the verbs
// that would run one refuse the checkout instead, and nothing runs.
func TestRealGitRefusesACheckoutFilter(t *testing.T) {
	g, checkout, ran := plantedCheckout(t, true)
	ctx := context.Background()
	if _, err := g.Dirty(ctx, checkout); err == nil || !strings.Contains(err.Error(), "filter.planted.clean") {
		t.Fatalf("status: %v", err)
	}
	if err := g.CommitAll(ctx, checkout, "second"); err == nil {
		t.Fatal("commit ran")
	}
	if got := ranPrograms(t, ran); got != "" {
		t.Fatalf("host git ran programs the checkout names: %q", got)
	}
}

// redirectScene is a checkout with one committed file, and beside it a second directory holding
// a file the checkout's git must never stage, as a host folder a container would point it at.
func redirectScene(t *testing.T) (g *Git, p upstreamPair, checkout, elsewhere string) {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	root := t.TempDir()
	g = New(execx.OS{})
	p = upstreamPair{g: g}
	checkout, elsewhere = filepath.Join(root, "checkout"), filepath.Join(root, "elsewhere")
	p.git(t, root, "init", "--quiet", "--initial-branch", "main", checkout)
	p.commit(t, checkout, "first")
	p.git(t, checkout, "config", "user.name", "t")
	p.git(t, checkout, "config", "user.email", "t@example.com")
	if err := os.Mkdir(elsewhere, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(elsewhere, "hostkey"), []byte("host secret\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return g, p, checkout, elsewhere
}

// committedNames is the names in HEAD's tree at checkout, read by the test's own git.
func committedNames(t *testing.T, g *Git, checkout string) string {
	t.Helper()
	res, err := g.run(context.Background(), checkout, "ls-tree", "--name-only", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(res.Stdout))
}

// Review 3 B1, red before the pins: a checkout's core.worktree (absolute, or relative to .git)
// sent status, add and commit to another directory, whose file landed in the checkout's objects.
// Pinned, git sees and commits the checkout alone, and core.bare cannot turn the tree off.
func TestRealGitIgnoresTheCheckoutsWorkTreeChoice(t *testing.T) {
	for _, tc := range []struct {
		name  string
		key   string
		value func(elsewhere string) string
	}{
		{"absolute core.worktree", "core.worktree", func(e string) string { return e }},
		{"relative core.worktree", "core.worktree", func(string) string { return "../../elsewhere" }},
		{"core.bare", "core.bare", func(string) string { return "true" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g, p, checkout, elsewhere := redirectScene(t)
			ctx := context.Background()
			p.git(t, checkout, "config", tc.key, tc.value(elsewhere))
			if err := os.WriteFile(filepath.Join(checkout, "mine"), []byte("mine\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			paths, err := g.ChangedPaths(ctx, checkout)
			if err != nil || !slices.Equal(paths, []string{"mine"}) {
				t.Fatalf("changed paths %q, %v; want only the checkout's own", paths, err)
			}
			top, err := g.TopLevel(ctx, checkout)
			if err != nil || top != checkout {
				t.Fatalf("top level %q, %v; want %s", top, err, checkout)
			}
			if err := g.CommitAll(ctx, checkout, "second"); err != nil {
				t.Fatal(err)
			}
			if got := committedNames(t, g, checkout); got != "first\nmine" {
				t.Fatalf("HEAD holds %q, want first and mine only (never elsewhere's hostkey)", got)
			}
		})
	}
}

// A .git that is a gitfile naming another repository, or a link to one, is refused before git
// runs: git would follow either to a directory the checkout chose.
func TestRealGitRefusesARedirectingDotGit(t *testing.T) {
	for _, tc := range []struct {
		name  string
		plant func(t *testing.T, dotGit, other string)
	}{
		{"gitfile", func(t *testing.T, dotGit, other string) {
			t.Helper()
			if err := os.WriteFile(dotGit, []byte("gitdir: "+other+"\n"), 0o600); err != nil {
				t.Fatal(err)
			}
		}},
		{"link", func(t *testing.T, dotGit, other string) {
			t.Helper()
			if err := os.Symlink(other, dotGit); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) { refusesRedirect(t, tc.plant) })
	}
}

// refusesRedirect plants a .git by plant in a folder beside a second repository, and holds that
// status, commit and the project probe refuse it, and that neither the other repository nor the
// folder beside got anything.
func refusesRedirect(t *testing.T, plant func(t *testing.T, dotGit, other string)) {
	t.Helper()
	g, p, checkout, elsewhere := redirectScene(t)
	ctx := context.Background()
	other := filepath.Join(filepath.Dir(checkout), "other")
	p.git(t, filepath.Dir(checkout), "init", "--quiet", "--initial-branch", "main", other)
	victim := filepath.Join(filepath.Dir(checkout), "victim")
	if err := os.Mkdir(victim, 0o700); err != nil {
		t.Fatal(err)
	}
	plant(t, filepath.Join(victim, ".git"), filepath.Join(other, ".git"))
	if err := os.WriteFile(filepath.Join(victim, "planted"), []byte("x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := g.ChangedPaths(ctx, victim); !errors.Is(err, ErrRepositoryRedirect) {
		t.Fatalf("status: %v, want ErrRepositoryRedirect", err)
	}
	if err := g.CommitAll(ctx, victim, "x"); !errors.Is(err, ErrRepositoryRedirect) {
		t.Fatalf("commit: %v, want ErrRepositoryRedirect", err)
	}
	if _, err := g.ProjectHere(ctx, victim); !errors.Is(err, ErrRepositoryRedirect) {
		t.Fatalf("project here: %v, want ErrRepositoryRedirect", err)
	}
	if _, err := g.run(ctx, other, "rev-parse", "--verify", "--quiet", "HEAD"); err == nil {
		t.Fatal("the other repository got a commit")
	}
	if names, err := os.ReadDir(elsewhere); err != nil || len(names) != 1 {
		t.Fatalf("elsewhere changed: %v %v", names, err)
	}
}

// Review 4 B1′, red before the walk: a .git directory whose commondir (absolute or relative)
// names another repository, or whose refs or objects are links into one, sent add and commit to
// that repository's branch past GIT_DIR and GIT_WORK_TREE; alternates let the checkout's HEAD
// name another repository's commit and git read its objects. Each is refused before git runs,
// and the other repository is untouched.
func TestRealGitRefusesAGitDirThatReachesAnother(t *testing.T) {
	link := func(name string) func(t *testing.T, dotGit, victim string) {
		return func(t *testing.T, dotGit, victim string) {
			t.Helper()
			mustRemoveAll(t, filepath.Join(dotGit, name))
			mustSymlink(t, filepath.Join(victim, ".git", name), filepath.Join(dotGit, name))
		}
	}
	file := func(name string, body func(victim string) string) func(t *testing.T, dotGit, victim string) {
		return func(t *testing.T, dotGit, victim string) {
			t.Helper()
			if err := os.WriteFile(filepath.Join(dotGit, name), []byte(body(victim)+"\n"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, tc := range []struct {
		name  string
		plant func(t *testing.T, dotGit, victim string)
	}{
		{"absolute commondir", file("commondir", func(v string) string { return filepath.Join(v, ".git") })},
		{"relative commondir", file("commondir", func(string) string { return "../../victim/.git" })},
		{"linked refs", link("refs")},
		{"linked objects", link("objects")},
		{"linked refs and objects", func(t *testing.T, dotGit, victim string) {
			t.Helper()
			link("refs")(t, dotGit, victim)
			link("objects")(t, dotGit, victim)
		}},
		{"linked HEAD", link("HEAD")},
		{"a link deep in refs", func(t *testing.T, dotGit, victim string) {
			t.Helper()
			main := filepath.Join(dotGit, "refs", "heads", "main")
			mustRemoveAll(t, main)
			mustSymlink(t, filepath.Join(victim, ".git", "refs", "heads", "main"), main)
		}},
		{"alternates", func(t *testing.T, dotGit, victim string) {
			t.Helper()
			file(filepath.Join("objects", "info", "alternates"), func(v string) string { return filepath.Join(v, ".git", "objects") })(t, dotGit, victim)
			file(filepath.Join("refs", "heads", "main"), func(v string) string { return headOf(t, v) })(t, dotGit, victim)
		}},
		{"http-alternates", file(filepath.Join("objects", "info", "http-alternates"), func(string) string { return "http://example.com/objects" })},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g, p, checkout, elsewhere := redirectScene(t)
			ctx := context.Background()
			victim := filepath.Join(filepath.Dir(checkout), "victim")
			p.git(t, filepath.Dir(checkout), "init", "--quiet", "--initial-branch", "main", victim)
			p.commit(t, victim, "victimfile")
			p.git(t, victim, "config", "user.name", "v")
			p.git(t, victim, "config", "user.email", "v@example.com")
			before := headOf(t, victim)
			tc.plant(t, filepath.Join(checkout, ".git"), victim)
			if err := os.WriteFile(filepath.Join(checkout, "planted"), []byte("x\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := g.ChangedPaths(ctx, checkout); !errors.Is(err, ErrRepositoryRedirect) {
				t.Errorf("status: %v, want ErrRepositoryRedirect", err)
			}
			if err := g.CommitAll(ctx, checkout, "x"); !errors.Is(err, ErrRepositoryRedirect) {
				t.Errorf("commit: %v, want ErrRepositoryRedirect", err)
			}
			if after := headOf(t, victim); after != before {
				t.Errorf("the victim's main moved from %s to %s: the checkout's commit landed in it", before, after)
			}
			untouched(t, elsewhere)
		})
	}
}

// headOf is the commit main names in the repository at dir, read with no repository variable.
func headOf(t *testing.T, dir string) string {
	t.Helper()
	c := command(nowhere, untrusted, "rev-parse", "--verify", "main")
	c.Dir = dir
	res, err := (execx.OS{}).Run(context.Background(), c)
	if err != nil {
		t.Fatalf("rev-parse in %s: %v", dir, err)
	}
	return strings.TrimSpace(string(res.Stdout))
}

// untouched holds that redirectScene's folder beside the checkout still holds only its hostkey.
func untouched(t *testing.T, elsewhere string) {
	t.Helper()
	if names, err := os.ReadDir(elsewhere); err != nil || len(names) != 1 {
		t.Fatalf("elsewhere changed: %v %v", names, err)
	}
}

func mustRemoveAll(t *testing.T, path string) {
	t.Helper()
	if err := os.RemoveAll(path); err != nil {
		t.Fatal(err)
	}
}

func mustSymlink(t *testing.T, target, path string) {
	t.Helper()
	if err := os.Symlink(target, path); err != nil {
		t.Fatal(err)
	}
}

// A .git past the walk's bound is refused, never read for ever.
func TestRealGitRefusesAnUnboundedGitDir(t *testing.T) {
	g, _, checkout, elsewhere := redirectScene(t)
	deep := filepath.Join(checkout, ".git", "refs", "heads")
	for range gitDirMaxDepth {
		deep = filepath.Join(deep, "d")
	}
	if err := os.MkdirAll(deep, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := g.ChangedPaths(context.Background(), checkout); !errors.Is(err, ErrRepositoryRedirect) || !strings.Contains(err.Error(), "deeper") {
		t.Fatalf("a too-deep .git: %v", err)
	}
	untouched(t, elsewhere)
}

// A linked worktree git made is followed, and pinned to its own git directory; a gitfile that
// names a worktrees directory whose back link is another worktree's is refused.
func TestRealGitLinkedWorktree(t *testing.T) {
	g, p, checkout, _ := redirectScene(t)
	ctx := context.Background()
	wt := filepath.Join(filepath.Dir(checkout), "wt")
	p.git(t, checkout, "worktree", "add", "--quiet", "-b", "side", wt)
	if err := os.WriteFile(filepath.Join(wt, "side"), []byte("side\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := g.CommitAll(ctx, wt, "on side"); err != nil {
		t.Fatal(err)
	}
	branch, on, err := g.Branch(ctx, wt)
	if err != nil || !on || branch != "side" {
		t.Fatalf("branch %q %v %v", branch, on, err)
	}
	if got := committedNames(t, g, wt); got != "first\nside" {
		t.Fatalf("side holds %q", got)
	}
	if got := committedNames(t, g, checkout); got != "first" {
		t.Fatalf("main holds %q", got)
	}
	fake := filepath.Join(filepath.Dir(checkout), "fake")
	if err := os.Mkdir(fake, 0o700); err != nil {
		t.Fatal(err)
	}
	gitfile := "gitdir: " + filepath.Join(checkout, ".git", "worktrees", "wt") + "\n"
	if err := os.WriteFile(filepath.Join(fake, ".git"), []byte(gitfile), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := g.ChangedPaths(ctx, fake); !errors.Is(err, ErrRepositoryRedirect) || !strings.Contains(err.Error(), "not this worktree") {
		t.Fatalf("a borrowed worktree gitdir: %v", err)
	}
}

// A directory below the top finds the repository as git would, and one in no repository is
// git's own refusal.
func TestRealGitFindsTheTopFromBelow(t *testing.T) {
	g, _, checkout, elsewhere := redirectScene(t)
	ctx := context.Background()
	sub := filepath.Join(checkout, "sub")
	if err := os.Mkdir(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	top, err := g.TopLevel(ctx, sub)
	if err != nil || top != checkout {
		t.Fatalf("top %q %v", top, err)
	}
	if in, err := g.ProjectHere(ctx, elsewhere); err != nil || in {
		t.Fatalf("elsewhere in a project: %v %v", in, err)
	}
}

// A git running beside the walk (a fetch, gc, or git show --remerge-diff's temporary object
// directory) removes entries between the directory read and their check. An entry that is gone
// holds nothing git could follow: the walk passes over it, and still fails on any other error.
func TestTheGitDirWalkPassesOverAnEntryThatVanished(t *testing.T) {
	root := t.TempDir()
	sub := filepath.Join(root, "objects")
	if err := os.Mkdir(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(root, "index.lock")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	entry := func(path string) fs.DirEntry {
		info, err := os.Lstat(path)
		if err != nil {
			t.Fatal(err)
		}
		return fs.FileInfoToDirEntry(info)
	}
	gone := &fs.PathError{Op: "lstat", Path: "x", Err: fs.ErrNotExist}
	if err := walkError(root, file, entry(file), gone); err != nil {
		t.Errorf("a vanished file: %v, want nil", err)
	}
	if err := walkError(root, sub, entry(sub), gone); !errors.Is(err, fs.SkipDir) {
		t.Errorf("a vanished directory: %v, want fs.SkipDir", err)
	}
	if err := walkError(root, root, entry(root), gone); err == nil || errors.Is(err, fs.SkipDir) {
		t.Errorf("the git directory itself gone: %v, want a failure", err)
	}
	denied := &fs.PathError{Op: "open", Path: "x", Err: fs.ErrPermission}
	if err := walkError(root, sub, entry(sub), denied); err == nil || !strings.Contains(err.Error(), "walking the git directory") {
		t.Errorf("an unreadable directory: %v, want a failure naming the walk", err)
	}
}

// The repository a directory is in is found as git finds it, so GIT_CEILING_DIRECTORIES stops the
// search upward as it stops git's: a directory below a ceiling is in no repository above it
// (a test suite's scratch tree inside a checkout, or a person's own ceiling).
func TestTheSearchUpwardStopsAtACeiling(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, ".git"), 0o700); err != nil {
		t.Fatal(err)
	}
	scratch := filepath.Join(root, "untracked", "scratch")
	inner := filepath.Join(scratch, "not-a-project")
	if err := os.MkdirAll(inner, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CEILING_DIRECTORIES", "")
	if r, err := within(inner); err != nil || r.workTree != root {
		t.Fatalf("no ceiling: %+v %v, want the work tree %s", r, err, root)
	}
	for _, ceiling := range []string{scratch, "/nowhere:" + scratch, scratch + "/", filepath.Join(root, "untracked")} {
		t.Setenv("GIT_CEILING_DIRECTORIES", ceiling)
		if r, err := within(inner); err != nil || r.workTree != inner {
			t.Errorf("ceiling %q: %+v %v, want no repository above %s", ceiling, r, err, inner)
		}
	}
	t.Setenv("GIT_CEILING_DIRECTORIES", inner)
	if r, err := within(inner); err != nil || r.workTree != root {
		t.Errorf("the directory itself a ceiling: %+v %v, want the work tree %s (git never excludes the start)", r, err, root)
	}
}
