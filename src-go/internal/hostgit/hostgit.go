// Package hostgit is the git of this host's own tools: gitx with the host's trusted-remotes list
// and this repository's own remote, so a fetch reaches the remotes the host's logins are allowed
// to and no others. Every tool that fetches builds its git here, never from gitx.New alone,
// which trusts nothing.
package hostgit

import (
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/gitx"
)

// TrustedRemotesFile is the host's list of remotes its logins may reach, one URL per line, written
// from git_trusted_remotes by play-git-configure-and-tools.yml.
const TrustedRemotesFile = "/etc/git-trusted-remotes"

// OwnRepository is this repository, trusted over ssh with no list: run.bash's checkout and the
// tools' own updates need it before any list exists.
const OwnRepository = "LongTermSupport/fedora-desktop"

// New is a gitx.Git over r that trusts TrustedRemotesFile and OwnRepository.
func New(r execx.Runner) *gitx.Git {
	return gitx.New(r, gitx.TrustedRemotes(TrustedRemotesFile), gitx.OwnRepositories(OwnRepository))
}
