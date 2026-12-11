// Package kitparts is the parts of the member kit as another repository's code checks them: the
// parts `teamchat kit assemble` places, and which of them are directories. The lists are the kit
// package's own (internal/member/kit), read through here so a consumer holds one definition and no
// copy.
//
// This package is teamchat's published API (fedora-desktop Plan 00270 Task 3.1): a change to its
// exported names is a change to teamchat's API, made with its callers.
package kitparts

import (
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/kit"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
)

// Parts are every file and directory of the kit at k, relative to its directory, in the order the
// assembler makes them.
func Parts(k paths.Kit) []string { return kit.Parts(k) }

// Dirs are the parts of the kit at k that are directories; every other part is a file.
func Dirs(k paths.Kit) []string { return kit.Dirs(k) }
