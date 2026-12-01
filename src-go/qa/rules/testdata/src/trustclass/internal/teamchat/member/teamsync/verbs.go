// Package teamsync stands for teamchat's teamsync: history, which proves no reference.
package teamsync

import (
	"trustclass/internal/teamchat/member/records"
	"trustclass/internal/teamchat/proto"
)

// historyOf is the defect (Plan 00265 R16): an unproven reference given the class external.
func historyOf(ref string) records.Ping {
	ping := records.Ping{Ref: &ref}
	ping.Trust = proto.TrustExternal // want `a trust class \(proto.TrustExternal\) named outside proto: .* \(project_trust_class_unproven\)`
	return ping
}

// asKey is the same, as a composite literal key.
func asKey(ref string) records.Ping {
	return records.Ping{Ref: &ref, Trust: proto.TrustTrusted} // want `a trust class \(proto.TrustTrusted\) named outside proto: .* \(project_trust_class_unproven\)`
}

// compared names a class too: a comparison decides on a class this code did not prove.
func compared(p records.Ping) bool {
	return p.Trust == proto.TrustExternal // want `a trust class \(proto.TrustExternal\) named outside proto: .* \(project_trust_class_unproven\)`
}

// literalField is the way round: the class spelled as a literal into a Trust field.
func literalField(ref string) records.Ping {
	ping := records.Ping{Ref: &ref, Trust: "external"} // want `a trust class \("external"\) given to a Trust field outside proto: .* \(project_trust_class_unproven\)`
	ping.Trust = "trusted"                             // want `a trust class \("trusted"\) given to a Trust field outside proto: .* \(project_trust_class_unproven\)`
	return ping
}

// proven takes the class from the proof: clean.
func proven(ref string, f proto.ForgeCheck) records.Ping {
	return records.Ping{Ref: &ref, Trust: f.Trust()}
}

// unproven says nothing proved it: clean.
func unproven(ref string) records.Ping {
	ping := records.Ping{Ref: &ref}
	ping.Trust = proto.TrustUnproven
	return ping
}

// teamTrust is another word in a Trust field: clean.
func teamTrust() records.Team {
	return records.Team{Trust: "unverified"}
}
