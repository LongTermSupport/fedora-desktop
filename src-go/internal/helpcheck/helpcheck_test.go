package helpcheck

import (
	"bytes"
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/containerimages"
	freezecli "github.com/LongTermSupport/fedora-desktop/src-go/internal/freeze/cli"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/lightning"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/netpolicy"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/nord"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/reclaim"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/release"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/sessions"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/admin"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/loadgen"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/cli"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/vaultlist"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/vmtest"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/watchlist"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

// command is how one cmd/ command is held to the help rule: every verb path in verbs (the
// command alone is always checked) asked with --help, or the reason --help is not the
// command's own to answer. Each notOurs entry narrows the rule, so each is one the owner
// approved (Plan 00269 part (e)); a new one waits for the owner's approval.
type command struct {
	verbs   [][]string
	notOurs string
}

// commands names every directory under cmd/: a new command fails the test until it is here.
var commands = map[string]command{
	"agent-bus-lightning":    {verbs: lightning.HelpVerbs()},
	"cc-claude":              {notOurs: "its arguments are claude's own: cc-claude --help is claude's help"},
	"cc-project-dir":         {},
	"cc-token":               {},
	"ccc":                    {notOurs: "turned off (issue #452): every run refuses until it comes back"},
	"ccy-network-policy":     {verbs: netpolicy.HelpVerbs()},
	"ccy-sessions":           {verbs: sessions.HelpVerbs()},
	"ccy-start-claude":       {notOurs: "the ccy container's entrypoint: its arguments are claude's own"},
	"ccy-teams":              {verbs: teams.HelpVerbs()},
	"ccy-token-usable":       {},
	"chat-client-info":       {},
	"checkout-gate":          {},
	"claude-yolo":            {notOurs: "its --help needs the bash launcher beside it; ccylaunch's TestFrontAnswersItself holds F8"},
	"consumer-install":       {},
	"container-images":       {verbs: containerimages.HelpVerbs()},
	"convert":                {},
	"ftp-camera":             {},
	"gh-account-setup":       {},
	"git-fetch-age":          {},
	"git-prompt-fetch":       {},
	"git-prompt-git":         {notOurs: "its arguments are git's own, and it answers only the verbs the prompt runs"},
	"go-import-rewrite":      {},
	"histclean":              {},
	"lxcfreeze":              {verbs: freezecli.HelpVerbs()},
	"meta-deploy":            {},
	"nord":                   {verbs: nord.HelpVerbs()},
	"nvidia-status":          {},
	"open":                   {},
	"pingbus-status-line":    {},
	"podfreeze":              {verbs: freezecli.HelpVerbs()},
	"rclone-cache-status":    {},
	"rclone-tail":            {},
	"reclaim":                {verbs: reclaim.HelpVerbs()},
	"release-plan":           {verbs: release.HelpVerbs()},
	"scp-with-key":           {},
	"setup-rclone":           {},
	"ssh-copy-id-with-key":   {},
	"ssh-with-key":           {},
	"stt":                    {},
	"teamchat":               {verbs: cli.HelpVerbs()},
	"teamchat-admin":         {verbs: admin.HelpVerbs()},
	"teamchat-lightning":     {verbs: lightning.V2HelpVerbs()},
	"teamchat-loadgen":       {verbs: loadgen.HelpVerbs()},
	"tls-trust-check":        {},
	"update-only":            {},
	"vault-list":             {verbs: vaultlist.HelpVerbs()},
	"vmtest":                 {verbs: vmtest.HelpVerbs()},
	"watchlist":              {verbs: watchlist.HelpVerbs()},
	"watermark":              {},
	"wsi":                    {},
	"wsi-claude-token":       {},
	"wsi-lower-media-volume": {},
	"wsi-postprocess":        {},
}

// TestEveryCommandAnswersHelp is the detector of the class "asking for help is not help":
// every command, and every verb of it, run with --help must exit 0 with its usage on stdout
// and change nothing. Each runs as its built binary in a sandbox: an empty HOME and working
// directory, a PATH with no program on it, stdin from /dev/null.
func TestEveryCommandAnswersHelp(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	dirs, err := os.ReadDir(filepath.Join(root, "cmd"))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, d := range dirs {
		if d.IsDir() {
			names = append(names, d.Name())
		}
	}
	for _, n := range names {
		if _, ok := commands[n]; !ok {
			t.Errorf("cmd/%s is not in this test's commands: list its verbs, so --help is checked on each", n)
		}
	}
	for n := range commands {
		if !slices.Contains(names, n) {
			t.Errorf("commands names %s, which is not a directory under cmd/", n)
		}
	}
	readSources(t, root)
	sandbox := t.TempDir()
	bin := filepath.Join(sandbox, "bin")
	build(t, root, bin)
	for _, n := range names {
		c := commands[n]
		if c.notOurs != "" {
			continue
		}
		for _, verb := range append([][]string{nil}, c.verbs...) {
			t.Run(strings.Join(append([]string{n}, verb...), " "), func(t *testing.T) {
				askHelp(t, filepath.Join(bin, n), verb)
			})
		}
	}
}

// readSources reads every file the binaries can be built from (embedded files too), and the
// module files: the go
// command's test cache keys a cached pass on the files the test itself read, never on what its
// child go build read, so without this a change to a command could replay an old pass.
func readSources(t *testing.T, root string) {
	t.Helper()
	r, err := os.OpenRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := r.Close(); err != nil {
			t.Error(err)
		}
	}()
	for _, f := range []string{"go.mod", "go.sum"} {
		if _, err := r.ReadFile(f); err != nil {
			t.Fatal(err)
		}
	}
	for _, dir := range []string{"cmd", "internal", "vendor"} {
		err := fs.WalkDir(r.FS(), dir, func(p string, d fs.DirEntry, err error) error {
			switch {
			case err != nil:
				return err
			case d.IsDir() && d.Name() == "testdata":
				return fs.SkipDir
			case !d.Type().IsRegular():
				return nil
			}
			_, err = r.ReadFile(p)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

// build builds every command with the ccyteamstest tag, so the commands that read the checkout
// the play records read the stand-in askHelp writes.
func build(t *testing.T, root, bin string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Minute)
	defer cancel()
	out, err := execx.Combined(ctx, execx.OS{}, execx.Cmd{
		Name: "go", Dir: root,
		Args: []string{"build", "-tags", "ccyteamstest", "-o", bin + "/", "./cmd/..."},
	})
	if err != nil {
		t.Fatalf("go build ./cmd/...: %v\n%s", err, out)
	}
}

func askHelp(t *testing.T, bin string, verb []string) {
	t.Helper()
	box := t.TempDir()
	for _, d := range []string{"home", "work", "empty-path"} {
		if err := os.Mkdir(filepath.Join(box, d), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	record := filepath.Join(box, "checkout-record")
	if err := os.WriteFile(record, []byte(filepath.Join(box, "checkout")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	before := tree(t, box)
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	res, err := execx.OS{}.Run(ctx, execx.Cmd{
		Name: bin, Args: append(slices.Clone(verb), "--help"), Dir: filepath.Join(box, "work"), CleanEnv: true,
		Env: []string{
			"HOME=" + filepath.Join(box, "home"), "PATH=" + filepath.Join(box, "empty-path"), "TERM=dumb", "LANG=C",
			"CCY_TEST_CHECKOUT_FILE=" + record,
		},
		Stdin: bytes.NewReader(nil),
	})
	if err != nil && !execx.ExitedNonZero(err) {
		t.Fatalf("could not run: %v", err)
	}
	// The usage names what it is the usage of: the verb, or the command itself.
	name := filepath.Base(bin)
	if len(verb) > 0 {
		name = verb[len(verb)-1]
	}
	if res.ExitCode != 0 || !strings.Contains(string(res.Stdout), name) {
		t.Errorf("exit %d with %d bytes on stdout not naming %q; want exit 0 and the usage on stdout\nstderr: %s",
			res.ExitCode, len(res.Stdout), name, res.Stderr)
	}
	if after := tree(t, box); !slices.Equal(before, after) {
		t.Errorf("asking for help changed the sandbox:\nbefore %q\nafter  %q", before, after)
	}
}

// tree is every path under dir, so a run that wrote anything is seen.
func tree(t *testing.T, dir string) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(dir, func(p string, _ fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		out = append(out, p)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}
