package privatenames

import (
	"errors"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/proc"
)

// Every name below is invented: this file is committed to a public repository. In these tests
// "acme" is the organisation that owns the repository, and zebra-billing is one of its public
// repositories that a seat is also named after (#490).

const (
	remoteKey       = "git remote get-url origin"
	ghKey           = "gh repo list acme --visibility public --limit 1000 --json name --jq .[].name"
	publicReposFile = "/repo/.git/" + PublicReposName
)

func TestOwnerOfARemoteURL(t *testing.T) {
	for url, want := range map[string]string{
		"git@github.com:acme/shop.git":             "acme",
		"git@github.com-alias:acme/shop":           "acme",
		"https://github.com/acme/shop.git":         "acme",
		"ssh://git@github.com/acme/shop.git":       "acme",
		"https://github.com/acme/shop/":            "acme",
		"git@gitlab.com:acme/shop.git":             "",
		"https://example.org/acme/shop.git":        "",
		"git@github.com.evil.example:acme/shop":    "",
		"/srv/local/path/shop.git":                 "",
		"":                                         "",
		"https://github.com/shop.git":              "",
		"git@github.com:acme/team/sub/shop.git":    "",
		"https://github.com/ac me/shop.git":        "",
		"https://github.com/acme$(id)/shop.git":    "",
		"git@github.com:-oProxyCommand=x/shop.git": "",
	} {
		if got := ownerOf(url); got != want {
			t.Errorf("ownerOf(%q) = %q, want %q", url, got, want)
		}
	}
}

// A member project named after a public repository of the owning organisation is not a private
// term, and neither is its handle (project.seat), while the other members stay private.
func TestDeriveDropsAMemberNamedAfterAPublicRepository(t *testing.T) {
	got := termTexts(Derive(Inputs{Status: status, PublicRepos: []string{"Zebra-Billing", "other"}}))
	for _, unwanted := range []string{"zebra-billing", "zebra-billing.2"} {
		if strings.Contains(got, "|"+unwanted+"|") {
			t.Errorf("%q names a public repository and must not be a term: %s", unwanted, got)
		}
	}
	for _, want := range []string{"acme-ops", "shop-front", "pump.1", "zebra-billing.2+local.host"} {
		if !strings.Contains(got, "|"+want+"|") {
			t.Errorf("%q must stay a term: %s", want, got)
		}
	}
}

func TestPublicRepositoryNamesAreReadOneToALine(t *testing.T) {
	got := parseRepoNames("zebra-billing\n\n  other-repo \r\nthird\n")
	if strings.Join(got, ",") != "zebra-billing,other-repo,third" {
		t.Errorf("got %v", got)
	}
}

func publicRepoRig(fl files) rig {
	return newRig(true, map[string]proc.Result{
		stagedKey: {Stdout: diff}, "pingbus status": {Stdout: status},
		remoteKey: {Stdout: "git@github.com:acme/shop.git\n"},
		ghKey:     {Stdout: "zebra-billing\nanother-public\n"},
	}, fl, "")
}

// The scan fetches the organisation's public repository names when it has none, keeps them in
// the git directory, and a seat named after one of them no longer blocks the project's name.
func TestAMemberNamedAfterAPublicRepositoryDoesNotBlockItsName(t *testing.T) {
	r := publicRepoRig(files{})
	if code := r.run("staged"); code != ExitOK {
		t.Fatalf("exit %d: %s", code, r.text())
	}
	if got := r.files[publicReposFile]; !strings.Contains(got, "zebra-billing") || !strings.Contains(got, "another-public") {
		t.Fatalf("the public repository names were not kept: %q", got)
	}
}

// Issue #719: git remote get-url exits 2 for a checkout with no origin, which is no complaint,
// and 128 when git itself failed, which is not "no remote": the refresh is not skipped quietly.
func TestARemoteGitCannotNameIsAFailureNotNoRemote(t *testing.T) {
	r := publicRepoRig(files{publicReposFile: "zebra-billing\n"})
	r.fake.answers[remoteKey] = proc.Result{Code: 128, Stderr: "fatal: unable to read config\n"}
	if code := r.run("refresh"); code != ExitCannotRun {
		t.Fatalf("exit %d, want %d: %s", code, ExitCannotRun, r.text())
	}
	if !strings.Contains(r.text(), "fatal: unable to read config") {
		t.Fatalf("git's own error is not said: %s", r.text())
	}
}

// Issue #718: a run the runner cut short is a failure of the command, whatever its exit status.
func TestARunTheRunnerCutShortIsAFailure(t *testing.T) {
	for name, cut := range map[string]proc.Result{
		"timed out": {TimedOut: true},
		"leftover":  {Leftover: true},
		"failed":    {Code: 1, Leftover: true},
	} {
		t.Run("git diff "+name, func(t *testing.T) {
			r := publicRepoRig(files{publicReposFile: "zebra-billing\n"})
			res := r.fake.answers[stagedKey]
			res.TimedOut, res.Leftover, res.Code = cut.TimedOut, cut.Leftover, cut.Code
			r.fake.answers[stagedKey] = res
			if code := r.run("staged"); code != ExitCannotRun || !strings.Contains(r.text(), "git diff") || strings.Contains(r.text(), "exited 1") {
				t.Fatalf("exit %d: %s", code, r.text())
			}
		})
		t.Run("git remote "+name, func(t *testing.T) {
			r := publicRepoRig(files{publicReposFile: "zebra-billing\n"})
			res := r.fake.answers[remoteKey]
			res.TimedOut, res.Leftover = cut.TimedOut, cut.Leftover
			r.fake.answers[remoteKey] = res
			if code := r.run("refresh"); code != ExitCannotRun || !strings.Contains(r.text(), "git remote get-url") {
				t.Fatalf("exit %d: %s", code, r.text())
			}
		})
		t.Run("gh repo list "+name, func(t *testing.T) {
			r := publicRepoRig(files{publicReposFile: "old-name\n"})
			res := r.fake.answers[ghKey]
			res.TimedOut, res.Leftover = cut.TimedOut, cut.Leftover
			r.fake.answers[ghKey] = res
			if code := r.run("refresh"); code != ExitOK || !strings.Contains(r.text(), "could not be listed") {
				t.Fatalf("exit %d: %s", code, r.text())
			}
			if r.files[publicReposFile] != "old-name\n" {
				t.Fatalf("a cut-short listing replaced the kept names: %q", r.files[publicReposFile])
			}
		})
	}
}

func TestACheckoutWithNoOriginIsNoComplaint(t *testing.T) {
	r := publicRepoRig(files{publicReposFile: "zebra-billing\n"})
	r.fake.answers[remoteKey] = proc.Result{Code: 2, Stderr: "error: No such remote 'origin'\n"}
	if code := r.run("refresh"); code != ExitOK {
		t.Fatalf("exit %d: %s", code, r.text())
	}
}

// Exit 2 means "no such remote", but not from a run that left a process: that is no answer.
func TestNoOriginSaidByARunThatLeftAProcessIsAFailure(t *testing.T) {
	r := publicRepoRig(files{publicReposFile: "zebra-billing\n"})
	r.fake.answers[remoteKey] = proc.Result{Code: noSuchRemote, Leftover: true}
	if code := r.run("refresh"); code != ExitCannotRun || !strings.Contains(r.text(), "left a process holding its output open") {
		t.Fatalf("exit %d: %s", code, r.text())
	}
}

// A later scan reads the kept names and does not ask GitHub again: a hook runs on every commit.
func TestAKeptListIsReadWithoutAskingGitHubAgain(t *testing.T) {
	r := publicRepoRig(files{publicReposFile: "zebra-billing\n"})
	r.fake.fails = map[string]error{ghKey: errors.New("must not be called")}
	if code := r.run("staged"); code != ExitOK {
		t.Fatalf("exit %d: %s", code, r.text())
	}
	if strings.Contains(r.text(), "could not be listed") {
		t.Fatalf("GitHub was asked although the names were kept: %s", r.text())
	}
}

// refresh asks again and replaces the kept names.
func TestRefreshReplacesTheKeptNames(t *testing.T) {
	r := publicRepoRig(files{publicReposFile: "old-name\n"})
	if code := r.run("refresh"); code != ExitOK {
		t.Fatalf("exit %d: %s", code, r.text())
	}
	got := r.files[publicReposFile]
	if strings.Contains(got, "old-name") || !strings.Contains(got, "zebra-billing") {
		t.Fatalf("the kept names were not replaced: %q", got)
	}
}

// A listing that fails keeps what was kept, and says so; it is never a reason to skip the gate.
func TestAFailedListingKeepsTheKeptNamesAndSaysSo(t *testing.T) {
	r := publicRepoRig(files{publicReposFile: "zebra-billing\n"})
	r.fake.fails = map[string]error{ghKey: errors.New("HTTP 502")}
	if code := r.run("refresh"); code != ExitOK {
		t.Fatalf("exit %d: %s", code, r.text())
	}
	if r.files[publicReposFile] != "zebra-billing\n" {
		t.Fatalf("the kept names changed: %q", r.files[publicReposFile])
	}
	if !strings.Contains(r.text(), "public repository names could not be listed") {
		t.Fatalf("the failure was not reported: %s", r.text())
	}
}

// With no listing and nothing kept the name stays private (the gate still judges), and the
// refusal says why and what the fix is.
func TestWithNoListingTheNameStaysPrivateAndTheRefusalNamesItsCause(t *testing.T) {
	r := publicRepoRig(files{})
	r.fake.fails = map[string]error{ghKey: errors.New("HTTP 502")}
	if code := r.run("staged"); code != ExitFindings {
		t.Fatalf("exit %d: %s", code, r.text())
	}
	for _, want := range []string{
		"public repository names could not be listed",
		"a team member's name",
		"public_tokens",
	} {
		if !strings.Contains(r.text(), want) {
			t.Errorf("the output lacks %q: %s", want, r.text())
		}
	}
}

// A first listing that fails is kept as an empty list, so a hook does not call gh again on every
// commit; refresh and pin ask again.
func TestAFailedFirstListingIsKeptSoACommitDoesNotAskAgain(t *testing.T) {
	r := publicRepoRig(files{})
	r.fake.fails = map[string]error{ghKey: errors.New("HTTP 502")}
	if code := r.run("staged"); code != ExitFindings {
		t.Fatalf("exit %d: %s", code, r.text())
	}
	if got, kept := r.files[publicReposFile]; !kept || got != "" {
		t.Fatalf("the failed listing was not kept as an empty list: %q, %t", got, kept)
	}
	r.errOut.Reset()
	r.out.Reset()
	r.run("staged")
	if strings.Contains(r.text(), "could not be listed") {
		t.Fatalf("GitHub was asked again on a second commit: %s", r.text())
	}
}

// A listing that reached the limit may be cut off: the names beyond it stay private, and it says so.
func TestAListingAtTheLimitSaysItMayBeCutOff(t *testing.T) {
	var names strings.Builder
	for i := range publicRepoLimit {
		names.WriteString("repo-" + strings.Repeat("x", i%7) + "\n")
	}
	r := publicRepoRig(files{})
	r.fake.answers[ghKey] = proc.Result{Stdout: names.String()}
	r.run("staged")
	if !strings.Contains(r.text(), "may be cut off") {
		t.Fatalf("the limit was not reported: %s", r.text())
	}
}

// The pinned list is judged by the same public names: a seat handle equal to a public repository
// is not pinned, and pin asks GitHub again, so a list kept long ago does not decide it.
func TestPinLeavesOutAHandleOfAPublicRepositoryAndRefreshesTheKeptNames(t *testing.T) {
	fl := files{publicReposFile: "stale-name\n"}
	w := pinRig(`{"teamchat_teams": [{"team": "quillworks", "coordinator": "zebra-billing.1+local.host"}]}`, fl)
	w.fake.answers[remoteKey] = proc.Result{Stdout: "git@github.com:acme/shop.git\n"}
	w.fake.answers[ghKey] = proc.Result{Stdout: "zebra-billing\n"}
	if code := w.run("pin"); code != ExitOK {
		t.Fatalf("exit %d: %s", code, w.text())
	}
	got := strings.Join(pinnedBody(t, fl[pinnedFile]), "|")
	if strings.Contains(got, "zebra-billing") || !strings.Contains(got, "quillworks") {
		t.Fatalf("pinned names: %s", got)
	}
	if strings.Contains(fl[publicReposFile], "stale-name") || !strings.Contains(fl[publicReposFile], "zebra-billing") {
		t.Fatalf("the kept names were not refreshed: %q", fl[publicReposFile])
	}
}

// gh not installed, or no remote to name the organisation: nothing extra is public, and the gate
// runs as before without a complaint about a tool most hosts of this repository have.
func TestWithoutGhOrARemoteNothingExtraIsPublic(t *testing.T) {
	r := newRig(true, map[string]proc.Result{stagedKey: {Stdout: diff}, "pingbus status": {Stdout: status}}, files{}, "")
	if code := r.run("staged"); code != ExitFindings {
		t.Fatalf("exit %d: %s", code, r.text())
	}
}

// Any refusal over a term learned from a member or team name names that cause.
func TestARefusalOverAMemberNameNamesItsCause(t *testing.T) {
	r := newRig(true, map[string]proc.Result{stagedKey: {Stdout: diff}, "pingbus status": {Stdout: status}}, files{}, "")
	if code := r.run("staged"); code != ExitFindings {
		t.Fatalf("exit %d: %s", code, r.text())
	}
	if !strings.Contains(r.text(), "a team member's name") || !strings.Contains(r.text(), "public_tokens") {
		t.Fatalf("the refusal does not name its cause: %s", r.text())
	}
}
