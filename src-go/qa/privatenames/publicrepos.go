package privatenames

import (
	"errors"
	"io/fs"
	"net/url"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/proc"
	"github.com/LongTermSupport/lts-agentic-go-kit/qakit/emit"
)

// PublicReposName is the file in the git directory that keeps the names of the public
// repositories of the organisation that owns this one, one to a line. A seat is often named after
// a project, and a project of the organisation that is public is not private (#490): its name is
// then a public token for the derivation. The list is fetched when absent and on refresh, never
// on every commit, so a hook costs no network call.
const PublicReposName = "public-repos"

// noSuchRemote is git remote get-url's status for a remote that is not configured; git's own
// failures exit 128 (issue #719).
const noSuchRemote = 2

// githubLogin is what an organisation or user name may be; anything else (a space, a leading
// hyphen that gh would read as a flag, shell syntax) is no owner at all.
var githubLogin = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]*$`)

// ownerOf is the owner part of a git remote URL (scp form, ssh:// or https://), or "" when the
// remote does not name exactly owner/repository: a local path, a nested path, a malformed name.
func ownerOf(remote string) string {
	remote = strings.TrimSpace(remote)
	var host, path string
	switch {
	case strings.Contains(remote, "://"):
		u, err := url.Parse(remote)
		if err != nil {
			return ""
		}
		host, path = u.Hostname(), u.Path
	default:
		hostPart, rest, found := strings.Cut(remote, ":")
		if !found || strings.Contains(hostPart, "/") {
			return ""
		}
		host, path = afterLast(hostPart, "@"), rest
	}
	if !githubHost(host) {
		return ""
	}
	segments := strings.Split(strings.Trim(path, "/"), "/")
	if len(segments) != 2 || segments[1] == "" || !githubLogin.MatchString(segments[0]) {
		return ""
	}
	return segments[0]
}

// githubHost is whether a remote's host is GitHub, the only host gh asks (a lookalike, or another
// forge where the same owner name belongs to someone else, clears nothing). An ssh alias that
// begins github.com- is how this repository's own checkouts name it.
func githubHost(host string) bool {
	host = strings.ToLower(host)
	return host == "github.com" || (strings.HasPrefix(host, "github.com-") && githubLogin.MatchString(strings.TrimPrefix(host, "github.com-")))
}

// afterLast is what follows the last sep in s, or s when it holds none.
func afterLast(s, sep string) string {
	if i := strings.LastIndex(s, sep); i >= 0 {
		return s[i+len(sep):]
	}
	return s
}

// publicRepoLimit is how many repositories one listing asks for.
const publicRepoLimit = 1000

// parseRepoNames reads the repository names one to a line.
func parseRepoNames(out string) []string {
	var names []string
	for line := range strings.SplitSeq(out, "\n") {
		if name := strings.TrimSpace(line); name != "" {
			names = append(names, name)
		}
	}
	return names
}

// publicRepoNames are the public repositories of the organisation that owns this checkout. The
// kept list answers unless it is absent or refresh is asked for; then GitHub is asked (gh) about
// the owner the origin remote names. A listing that cannot be made keeps what was kept and says
// so: it is never a reason to skip the gate, and the names it would have cleared stay private.
// gh not installed, or no remote to name an owner, is no complaint: most hosts have neither.
func (a app) publicRepoNames(common string, refresh bool, errOut *emit.Emitter) ([]string, error) {
	path := filepath.Join(common, PublicReposName)
	var kept []string
	haveKept := false
	data, err := a.env.ReadFile(path)
	switch {
	case err == nil:
		haveKept = true
		kept = parseRepoNames(string(data))
		if !refresh {
			return kept, nil
		}
	case errors.Is(err, fs.ErrNotExist):
	default:
		return nil, errors.New("the kept public repository names are unreadable: " + err.Error())
	}
	var remote proc.Result
	cmd, err := a.gitCmd("remote", "get-url", "origin")
	if err == nil {
		remote, err = a.run(cmd)
	}
	if err != nil && !errors.Is(err, exec.ErrNotFound) {
		return nil, errors.New("git cannot name the origin remote: " + err.Error())
	}
	owner := ""
	switch {
	case err != nil:
	case remote.TimedOut:
		return nil, errors.New("git remote get-url origin did not finish within its bound")
	case remote.Leftover:
		return nil, errors.New("git remote get-url origin left a process holding its output open")
	case remote.Code == noSuchRemote:
	case remote.Code != 0:
		return nil, errors.New("git cannot name the origin remote (git remote get-url exited " + strconv.Itoa(remote.Code) + "): " + strings.TrimSpace(remote.Stderr))
	default:
		owner = ownerOf(remote.Stdout)
	}
	if owner == "" {
		return kept, nil
	}
	names, outcome := a.listPublic(owner)
	switch outcome {
	case listNoGh:
		return kept, nil
	case listFailed:
		errOut.Line("private-names: the public repository names could not be listed (gh repo list failed); a member named after a public repository stays private until refresh or pin lists them")
		if !haveKept {
			// An empty kept list, so a hook does not ask again on every commit.
			if werr := a.env.ReplaceFile(path, nil); werr != nil {
				return nil, errors.New("the public repository names cannot be kept: " + werr.Error())
			}
		}
		return kept, nil
	case listed:
	}
	if len(names) >= publicRepoLimit {
		errOut.Line("private-names: the organisation has " + strconv.Itoa(publicRepoLimit) + " or more public repositories, so the list may be cut off; a member named after one beyond it stays private")
	}
	if werr := a.env.ReplaceFile(path, []byte(strings.Join(names, "\n")+"\n")); werr != nil {
		return nil, errors.New("the public repository names cannot be kept: " + werr.Error())
	}
	return names, nil
}

// listOutcome is how asking gh for an owner's public repositories ended.
type listOutcome int

const (
	listed     listOutcome = iota // the names came back
	listNoGh                      // gh is not installed: nothing to ask
	listFailed                    // gh ran and failed: reported, never a reason to skip the gate
)

func (a app) listPublic(owner string) ([]string, listOutcome) {
	res, err := a.run(proc.Cmd{Argv: []string{"gh", "repo", "list", owner, "--visibility", "public", "--limit", strconv.Itoa(publicRepoLimit), "--json", "name", "--jq", ".[].name"}, Dir: a.env.Cwd})
	switch {
	case errors.Is(err, exec.ErrNotFound):
		return nil, listNoGh
	case err != nil || res.TimedOut || res.Leftover || res.Code != 0:
		return nil, listFailed
	}
	return parseRepoNames(res.Stdout), listed
}
