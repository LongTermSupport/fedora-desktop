// Package lxcline is the line `teamchat-admin lxc apply` prints for one seat, as another
// repository's code reads it: the line, its kinds and the why of a seat whose guest could not
// reach its team. They are the host package's own types and values (internal/host/lxc), read
// through here so a consumer holds one definition and no copy.
//
// This package is teamchat's published API (fedora-desktop Plan 00270 Task 3.1): a change to its
// exported names is a change to teamchat's API, made with its callers.
package lxcline

import "github.com/LongTermSupport/lts-agentic-teamchat/internal/host/lxc"

// Line is one output line, one per seat.
type Line = lxc.Line

// Kind is an output line's first field.
type Kind = lxc.LineKind

// The kinds of output line.
const (
	Changed  = lxc.Changed
	Skipped  = lxc.Skipped
	Deferred = lxc.Deferred
)

// WhyReach is the why of a seat whose guest check could not reach its team.
const WhyReach = lxc.WhyReach
