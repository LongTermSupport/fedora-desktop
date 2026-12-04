package chooser

import (
	"io/fs"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// unlookable makes the PATH lookup of one tool fail for a reason other than the tool being
// absent, as a search that cannot read a PATH folder does.
func (r *rig) unlookable(tool string) {
	look := r.Host.LookPath
	r.Host.LookPath = func(name string) (string, error) {
		if name == tool {
			return "", fs.ErrPermission
		}
		return look(name)
	}
}

func wantLookFailure(t *testing.T, r *rig, tool string) {
	t.Helper()
	contains(t, "stderr", r.stderr(), "could not look for "+tool, "permission denied")
	if strings.Contains(r.stderr(), "not installed") {
		t.Fatalf("a failed lookup was said to be a missing tool: %q", r.stderr())
	}
}

func TestAFailedLookupOfFzfIsNotSaidToBeAMissingTool(t *testing.T) {
	r := newRig(t, alphaCovers+betaWiden)
	r.unlookable("fzf")
	exit(t, r.run("--type=podman"), term.ExitFailure, r)
	wantLookFailure(t, r, "fzf")
}

func TestAFailedLookupOfGumForTheConsentIsNotSaidToBeAMissingTool(t *testing.T) {
	r := newRig(t, alphaCovers)
	r.consentRig()
	r.hostSeat()
	r.unlookable("gum")
	exit(t, r.run("--type=host", "1@alpha"), 78, r)
	wantLookFailure(t, r, "gum")
}

func TestAFailedLookupOfGumForTheWideningIsNotSaidToBeAMissingTool(t *testing.T) {
	r := newRig(t, alphaCovers+betaWiden)
	r.Script.Fzf = []string{"|beta"}
	r.unlookable("gum")
	exit(t, r.run("--type=podman"), term.ExitFailure, r)
	wantLookFailure(t, r, "gum")
}

func TestAFailedLookupOfGumForTheSummaryIsNotSaidToBeAMissingTool(t *testing.T) {
	s := newSummaryRig(t, alphaCovers)
	s.unlookable("gum")
	exit(t, s.summary("--type=podman", "--token=t"), term.ExitFailure, s.rig)
	wantLookFailure(t, s.rig, "gum")
}
