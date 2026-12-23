// Package duty is a v2 seat's duty (Plan 00209 PROPOSAL-seat-kinds.md, owner decisions OD1-OD5):
// what a seat is for in one team, beside its wire role (coordinator or worker) and its member
// kind (the transport). It is a host-side fact and never travels on the Matrix wire: the host
// derives it from the team's applied `coordinator` and `duties` and hands it to the session in
// the desired membership (OD2 (a)).
//
// The set is closed: coordinator, worker, host, standby and, declared only, liaison (OD4, Plan
// 00004). The team's coordinator handle is coordinator, a host member (`+<site>.host`) is host,
// every other member is worker; an entry of the team's `duties` overrides that default, and a host
// member is never the coordinator (OD1). A seat the team declares in `standbys` is standby, which
// the declaration derives and no `duties` entry declares (Plan 00002).
//
// This package is teamchat's published API (Plan 00270 Task 1.3): another repository's code
// imports it, so a change to its exported names is a change to teamchat's API, made with its
// callers.
package duty

import (
	"slices"

	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// Duty is a seat's duty in one team.
type Duty string

// The duties.
const (
	Coordinator Duty = "coordinator"
	Worker      Duty = "worker"
	Host        Duty = "host"
	// Liaison carries the coordinator's questions to the human who talks to it. It is only ever
	// declared: Of never derives it.
	Liaison Duty = "liaison"
	// Standby is the seat the team declares in `standbys`: a worker on the wire that stands in for the
	// coordinator when the host tick makes it so. It is only ever derived, from `standbys`: a team's
	// `duties` never declares it.
	Standby Duty = "standby"
)

// All is the closed set, in the order a message lists it.
var All = []Duty{Coordinator, Worker, Host, Liaison, Standby}

// hostType is the handle type of a member on a host (A 2.3).
const hostType = "host"

// Parse is s as a duty; false for anything outside the set.
func Parse(s string) (Duty, bool) {
	d := Duty(s)
	return d, slices.Contains(All, d)
}

// Valid is whether d is one of the set.
func (d Duty) Valid() bool { return slices.Contains(All, d) }

// HostHandle is whether handle is an agent handle of the host type, `<repo>.<seat>+<site>.host`.
func HostHandle(handle string) bool {
	h, ok := proto.ParseHandle(handle)
	return ok && h.Type == hostType
}

// Of is handle's duty in a team whose coordinator is coordinator ("" for none) and whose
// declared overrides are explicit: the override, else coordinator for the coordinator, host for
// a host member, worker for any other.
func Of(handle, coordinator string, explicit map[string]Duty) Duty {
	if d, ok := explicit[handle]; ok {
		return d
	}
	switch {
	case handle == coordinator && coordinator != "":
		return Coordinator
	case HostHandle(handle):
		return Host
	}
	return Worker
}
