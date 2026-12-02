package gitx

import "github.com/LongTermSupport/fedora-desktop/src-go/internal/execx"

// NewTrusting is New with the trusted-remotes list read from file instead of TrustedRemotesFile.
func NewTrusting(r execx.Runner, file string) *Git {
	return &Git{runner: r, trustedFile: file}
}
