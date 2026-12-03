// Package proto stands for teamchat's proto: the trust classes and the one proof that decides one.
package proto

// The trust classes of a proven reference, and the state of one nothing proved.
const (
	TrustTrusted  = "trusted"
	TrustExternal = "external"
	TrustUnproven = "unproven"
)

// RefExternal is the class of a reference outside the team's repositories.
const RefExternal = 3

// ForgeCheck is a reference the forge check proved.
type ForgeCheck struct{ Class int }

// Trust is the class of a proven reference: proto names its own classes, not flagged.
func (f ForgeCheck) Trust() string {
	if f.Class == RefExternal {
		return TrustExternal
	}
	return TrustTrusted
}

// Envelope is a delivered entry.
type Envelope struct{ Ref, Trust string }

// Lint is proto's own check of an envelope: not flagged.
func Lint(e Envelope) bool {
	return e.Ref == "" || e.Trust == TrustTrusted || e.Trust == TrustExternal
}
