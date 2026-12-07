package vmtest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/execx"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// loopUnder makes a symlink named name inside dir that points at itself, so a stat of anything
// below it fails with ELOOP (as root too), and returns that path.
func loopUnder(t *testing.T, dir, name string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, name)
	if err := os.Symlink(name, p); err != nil {
		t.Fatal(err)
	}
	return p
}

// A path that cannot be looked at is not a path that is not there: each verb that decides on
// absence refuses the failure, saying which path it could not look at.
func TestAPathThatCannotBeLookedAtIsRefusedNotTakenForAbsent(t *testing.T) {
	cases := []struct {
		name  string
		setup func(k *kit)
		args  []string
		path  string // what the refusal names
	}{
		{"link-down", func(k *kit) { loopUnder(t, k.home, "links") }, []string{"link-down", "x30-n1"}, "links/x30-n1"},
		{"member-down", func(k *kit) { loopUnder(t, k.home, "members") }, []string{"member-down", "m1"}, "members/m1"},
		{"the distribution key directory", func(k *kit) {
			k.gpg = filepath.Join(loopUnder(t, filepath.Dir(k.gpg), "gpgloop"), "keys")
		}, []string{"ensure-base", "server-fast"}, "gpgloop/keys"},
		{"the checkout", func(k *kit) {
			bad := filepath.Join(loopUnder(t, filepath.Dir(k.gpg), "coloop"), "checkout")
			k.write("lab.env", "VMTEST_FEDORA_VERSION="+testFedora+"\nVMTEST_REPO_URL="+testRepoURL+
				"\nVMTEST_REPO_BRANCH="+testBranch+"\nVMTEST_CHECKOUT="+bad+"\n")
		}, []string{"verify", "run1"}, "coloop/checkout"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			k := memberKit(t)
			tc.setup(k)
			k.wantCode(k.run(tc.args...), term.ExitFailure)
			k.wantErr("cannot look at ")
			k.wantErr(tc.path)
			if strings.Contains(k.out.String(), "VMTEST-") {
				t.Fatalf("a refused run reported success: %q", k.out.String())
			}
		})
	}
}

// download decides on a copy already held from a stat of the destination: a destination that
// cannot be looked at is refused, curl never asked.
func TestDownloadRefusesADestinationItCannotLookAt(t *testing.T) {
	k := fetchKit(t)
	loop := loopUnder(t, k.path("images"), imageName) // images/<image> -> itself: stat gives ELOOP
	k.wantCode(k.run("fetch", "server-fast"), term.ExitFailure)
	k.wantErr("cannot look at " + loop)
	if k.count("curl ") != 0 {
		t.Fatalf("curl ran against a destination that could not be looked at: %v", k.lines("curl "))
	}
}

// download decides "not modified" from a stat of what curl wrote: a result that cannot be looked
// at is a failure, never a copy that is current.
func TestDownloadRefusesAResultItCannotLookAt(t *testing.T) {
	k := fetchKit(t)
	k.write("images/"+imageName, "an old copy")
	k.fake.OnFunc([]string{"curl"}, func(c execx.Cmd) (execx.Result, error) {
		partial := argAfter(c.Args, "-o")
		if err := os.Symlink(filepath.Base(partial), partial); err != nil {
			return execx.Result{}, err
		}
		return execx.Result{}, nil
	})
	k.wantCode(k.run("fetch", "server-fast"), term.ExitFailure)
	k.wantErr("cannot look at ")
	if strings.Contains(k.err.String(), "is current") {
		t.Fatalf("an unreadable result was taken for not modified: %s", k.err.String())
	}
}
