package privatenames

import (
	"errors"
	"io/fs"
	"net/url"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/emit"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/proc"
)

// PublicReposName is the file in the git directory that keeps the names of the public
// repositories of the organisation that owns this one, one to a line. A seat is often named after
// a project, and a project of the organisation that is public is not private (#490): its name is
// then a public token for the derivation. The list is fetched when absent and on refresh, never
// on every commit, so a hook costs no network call.
const PublicReposName = "public-repos"

// githubLogin is what an organisation or user name may be; anything else (a space, a leading
// hyphen that gh would read as a flag, shell syntax) is no owner at all.
var githubLogin = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]*$`)

// ownerOf is the owner part of a git remote URL (scp form, ssh:// or https://), or "" when the
// remote does not name exactly owner/repository: a local path, a nested path, a malformed name.
func ownerOf(remote string) string {
	remote = strings.TrimSpace(remote)
	var path string
	switch {
	case strings.Contains(remote, "://"):
		u, err := url.Parse(remote)
		if err != nil {
			return ""
		}
		path = u.Path
	default:
		host, rest, found := strings.Cut(remote, ":")
		if !found || strings.Contains(host, "/") {
			return ""
		}
		path = rest
	}
	segments := strings.Split(strings.Trim(path, "/"), "/")
	if len(segments) != 2 || segments[1] == "" || !githubLogin.MatchString(segments[0]) {
		return ""
	}
	return segments[0]
}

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
	data, err := a.env.ReadFile(path)
	switch {
	case err == nil:
		kept = parseRepoNames(string(data))
		if !refresh {
			return kept, nil
		}
	case errors.Is(err, fs.ErrNotExist):
	default:
		return nil, errors.New("the kept public repository names are unreadable: " + err.Error())
	}
	remote, err := a.run(proc.Cmd{Argv: []string{"git", "remote", "get-url", "origin"}, Dir: a.env.Cwd})
	if err != nil && !errors.Is(err, exec.ErrNotFound) {
		return nil, errors.New("git cannot name the origin remote: " + err.Error())
	}
	owner := ""
	if err == nil && remote.Code == 0 {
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
		errOut.Line("private-names: the public repository names could not be listed (gh repo list failed); a member named after a public repository stays private until the list is kept")
		return kept, nil
	case listed:
	}
	if werr := a.env.WriteFile(path, []byte(strings.Join(names, "\n")+"\n")); werr != nil {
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
	res, err := a.run(proc.Cmd{Argv: []string{"gh", "repo", "list", owner, "--visibility", "public", "--limit", "1000", "--json", "name", "--jq", ".[].name"}, Dir: a.env.Cwd})
	switch {
	case errors.Is(err, exec.ErrNotFound):
		return nil, listNoGh
	case err != nil || res.Code != 0:
		return nil, listFailed
	}
	return parseRepoNames(res.Stdout), listed
}
