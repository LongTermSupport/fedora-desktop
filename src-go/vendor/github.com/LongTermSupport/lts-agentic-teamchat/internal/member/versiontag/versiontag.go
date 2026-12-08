// Package versiontag is the one definition of what `--version` prints before the digest: a
// release tag, or Devel for a build that set none. It has no dependencies, so the binary's
// command line and the keeper that reads a kit's `--version` both use it.
package versiontag

import "regexp"

// Devel is what `--version` prints before the digest for a build that set no release tag.
const Devel = "devel"

// releaseForm is a release tag as the release workflow's trigger names it.
var releaseForm = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+$`)

// Release reports whether v is a release tag: v<major>.<minor>.<patch>.
func Release(v string) bool { return releaseForm.MatchString(v) }

// Is reports whether v is what `--version` prints before the digest: a release tag, or Devel. A
// caller that reads `--version` accepts nothing else there.
func Is(v string) bool { return v == Devel || Release(v) }
