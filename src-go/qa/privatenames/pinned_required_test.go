package privatenames

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/proc"
)

// Every name below is invented: this file is committed to a public repository.

const requirePinnedOn = "require_pinned_on_push: true\n"

// pushRig is a container push of one commit with no finding in it.
func pushRig(fl files) rig {
	logKey := "git log -p -U0 --no-color --no-ext-diff --format=" + LogFormat + " "
	answers := map[string]proc.Result{
		"pingbus status": {Stdout: status},
		logKey + "cccc --not --remotes=origin bbbb": {Stdout: ""},
	}
	return newRig(true, answers, fl, "refs/heads/a cccc refs/heads/a bbbb\n")
}

// With the setting on, a push judged without the owner's pinned list is judged on a half-known list,
// and a ci/ ref is public the moment it is pushed: it fails closed and says why (issue 624).
func TestAPushWithNoPinnedListFailsClosedWhenTheSettingIsOn(t *testing.T) {
	r := pushRig(files{"/repo/" + SettingsPath: requirePinnedOn})
	if code := r.run("push", "origin", "url"); code != ExitCannotRun {
		t.Fatalf("exit %d: %s", code, r.text())
	}
	for _, want := range []string{PinnedName, "push"} {
		if !strings.Contains(r.text(), want) {
			t.Errorf("%q missing from the refusal: %s", want, r.text())
		}
	}
}

func TestAPushWithThePinnedListPassesWhenTheSettingIsOn(t *testing.T) {
	r := pushRig(files{"/repo/" + SettingsPath: requirePinnedOn, pinnedFile: "quillworks\n"})
	if code := r.run("push", "origin", "url"); code != ExitOK {
		t.Fatalf("exit %d: %s", code, r.text())
	}
}

// Off is the default, and there is no settings file at all in most checkouts: nothing changes.
func TestAPushWithNoPinnedListPassesWhenTheSettingIsOffOrAbsent(t *testing.T) {
	for name, fl := range map[string]files{
		"absent": {},
		"off":    {"/repo/" + SettingsPath: "require_pinned_on_push: false\n"},
	} {
		r := pushRig(fl)
		if code := r.run("push", "origin", "url"); code != ExitOK {
			t.Errorf("%s: exit %d: %s", name, code, r.text())
		}
	}
}

// Only a push is held to it: a commit keeps its warning, since nothing is published by it.
func TestACommitWithNoPinnedListStillOnlyWarnsWhenTheSettingIsOn(t *testing.T) {
	r := newRig(true, map[string]proc.Result{"pingbus status": {Stdout: status}, stagedKey: {Stdout: ""}}, files{"/repo/" + SettingsPath: requirePinnedOn}, "")
	if code := r.run("staged"); code != ExitOK {
		t.Fatalf("exit %d: %s", code, r.text())
	}
}

// A settings file that is not a YAML mapping of known keys cannot be read as a yes or a no, so the
// scan cannot judge: fail fast, never read it as off.
func TestAnUnreadableSettingsFileIsRefused(t *testing.T) {
	r := pushRig(files{"/repo/" + SettingsPath: "require_pinned_on_push: maybe\n"})
	if code := r.run("push", "origin", "url"); code != ExitCannotRun {
		t.Fatalf("exit %d: %s", code, r.text())
	}
}
