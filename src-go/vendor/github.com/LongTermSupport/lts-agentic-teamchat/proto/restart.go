package proto

import (
	"regexp"
	"slices"
	"strings"
)

// The typed keys of a restart (Plan 00013): the coordinator's request for a stopped seat of its
// team to be started again, and the host's receipt for it. Both are the meta room's.
const (
	KeyRestart        = "teamchat.restart"
	KeyRestartReceipt = "teamchat.restart_receipt"
)

// The outcomes of a restart receipt.
const (
	RestartDone           = "done"
	RestartRefused        = "refused"
	RestartAlreadyRunning = "already-running"
)

// RestartOutcomes is the closed set of a restart receipt's outcomes.
var RestartOutcomes = []string{RestartDone, RestartRefused, RestartAlreadyRunning}

// MaxRestartReason bounds a refusal's reason: a short name of the failed check.
const MaxRestartReason = 40

// restartReasonRe is a refusal's reason: lower-case words joined by hyphens, never prose.
var restartReasonRe = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

// RestartRequest is `teamchat.restart`: the one seat to start again, named by its user ID (the
// roster's key for it). It carries nothing else, so there is nothing for a host to run: no
// command, path or environment, and a second field is refused.
type RestartRequest struct {
	Target string
}

// RestartReceipt is `teamchat.restart_receipt`: the host's answer to the request event Of. Reason
// is set for a refusal and only then, and names the check that failed.
type RestartReceipt struct {
	Of      string
	Outcome string
	Reason  string
}

// RestartReasonForm is whether reason is a refusal's reason as a receipt may carry it: bounded
// lower-case words joined by hyphens.
func RestartReasonForm(reason string) bool {
	return len(reason) <= MaxRestartReason && restartReasonRe.MatchString(reason)
}

// restartTargetForm is whether id is the user ID of an agent: `@<handle>:<server>`, any server
// (that the server is the team's is the roster lookup's).
func restartTargetForm(id string) bool {
	if !userIDForm(id) {
		return false
	}
	_, isHandle := ParseHandle(strings.SplitN(id[1:], ":", 2)[0])
	return isHandle
}

// onlyKeys is whether obj has no member outside keys.
func onlyKeys(obj Value, keys ...string) bool {
	for _, m := range obj.Members() {
		if !slices.Contains(keys, m.Key) {
			return false
		}
	}
	return true
}

func decodeRestartObject(c *Content, obj Value) string {
	f := readFields(obj, ReasonSchema)
	r := RestartRequest{Target: f.str("target", true, ReasonSchema)}
	if f.rule != "" || !onlyKeys(obj, "v", "target", "kit") || !restartTargetForm(r.Target) {
		return ReasonSchema
	}
	c.Restart = r
	return ""
}

func decodeRestartReceiptObject(c *Content, obj Value) string {
	f := readFields(obj, ReasonSchema)
	r := RestartReceipt{
		Of:      f.str("of", true, ReasonSchema),
		Outcome: f.str("outcome", true, ReasonSchema),
		Reason:  f.str("reason", false, ReasonSchema),
	}
	switch {
	case f.rule != "" || !onlyKeys(obj, "v", "of", "outcome", "reason", "kit"):
		return ReasonSchema
	case !ValidEventID(r.Of) || !slices.Contains(RestartOutcomes, r.Outcome):
		return ReasonSchema
	case f.has("reason") != (r.Outcome == RestartRefused):
		return ReasonSchema
	case f.has("reason") && (len(r.Reason) > MaxRestartReason || !restartReasonRe.MatchString(r.Reason)):
		return ReasonSchema
	}
	c.RestartReceipt = r
	return ""
}

// The names of JudgeRestart's refusals, each a valid restart receipt reason.
const (
	RestartSenderNotCoordinator = "sender-not-coordinator"
	RestartSenderParked         = "sender-parked"
	RestartTargetMalformed      = "target-malformed"
	RestartTargetNotMember      = "target-not-member"
	RestartTargetIsSender       = "target-is-sender"
	RestartTargetCoordinator    = "target-coordinator"
	RestartTargetParked         = "target-parked"
)

// JudgeRestart is the check a restart request passes, by the verb on send and again by the host
// on its own copy of the verified roster, so neither trusts the other. It returns "" and true
// when the request may go on, else the name of the first check that failed and false: the
// sender is the roster's coordinator and not parked; the target is a well-formed agent ID that
// is a member of the roster, is not the sender, is not a coordinator, and is not parked. Whether
// the seat is declared, running or within a rate window is the host's own records, not this
// function's.
func JudgeRestart(roster Roster, sender string, req RestartRequest) (string, bool) {
	if m, ok := roster.Members[sender]; !ok || m.Role != RoleCoordinator {
		return RestartSenderNotCoordinator, false
	} else if m.Parked {
		return RestartSenderParked, false
	}
	target, member := roster.Members[req.Target]
	switch {
	case !restartTargetForm(req.Target):
		return RestartTargetMalformed, false
	case !member:
		return RestartTargetNotMember, false
	case req.Target == sender:
		return RestartTargetIsSender, false
	case target.Role == RoleCoordinator:
		return RestartTargetCoordinator, false
	case target.Parked:
		return RestartTargetParked, false
	}
	return "", true
}

// RestartRequestContent is a restart request's event content: quiet (`m.notice`, no mentions),
// its `body` a line for anyone reading the meta room. It is refused `schema` when a receiver
// would not decode it.
func RestartRequestContent(r RestartRequest) (Value, error) {
	obj := []Member{M("v", Int(WireMajor)), M("target", Str(r.Target))}
	content := Obj(M("msgtype", Str(MsgNotice)), M("body", Str("restart "+r.Target)), M(keyMentions, Obj()), M(KeyRestart, kitted(obj)))
	if _, err := decodeSent(content, MetaKeys); err != nil {
		return Value{}, err
	}
	return content, nil
}

// Restart composes a restart request for the meta room (Plan 00013): JudgeRestart's check on the
// sender's roster first, refused `role` for a sender's failure and `target` for a target's, its
// detail the check's name; then the receiver's own decode. It is exempt from the duplicate window
// (a second request after an unanswered one is the coordinator's to make); the bucket still
// spends.
func (c Composer) Restart(r RestartRequest) (Outgoing, error) {
	if name, ok := JudgeRestart(c.Roster, c.Self, r); !ok {
		if strings.HasPrefix(name, "sender-") {
			return Outgoing{}, refused(ReasonRole, name)
		}
		return Outgoing{}, refused(ReasonTarget, name)
	}
	content, err := RestartRequestContent(r)
	if err != nil {
		return Outgoing{}, err
	}
	if err := c.screen(r.Target); err != nil {
		return Outgoing{}, err
	}
	return Outgoing{Purpose: PurposeMeta, Content: content}, nil
}

// RestartReceiptContent is a restart receipt's event content, quiet like the request's. It is
// refused `schema` when a receiver would not decode it.
func RestartReceiptContent(r RestartReceipt) (Value, error) {
	obj := []Member{M("v", Int(WireMajor)), M("of", Str(r.Of)), M("outcome", Str(r.Outcome))}
	body := "restart " + r.Outcome
	if r.Reason != "" {
		obj = append(obj, M("reason", Str(r.Reason)))
		body += " (" + r.Reason + ")"
	}
	content := Obj(M("msgtype", Str(MsgNotice)), M("body", Str(body+" "+r.Of)), M(keyMentions, Obj()), M(KeyRestartReceipt, kitted(obj)))
	if _, err := decodeSent(content, MetaKeys); err != nil {
		return Value{}, err
	}
	return content, nil
}
