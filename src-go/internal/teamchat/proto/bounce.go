package proto

import "slices"

// Bouncer is what a member chooses its bounces by (C2 and section A's order note of Plan
// 00267): who it is, the team's server, the roster as it stands, and the Lookup its judge
// used, which says whose a human post's reply, thread or edit names.
type Bouncer struct {
	Self, Server string
	Roster       Roster
	Lookup       Lookup
}

// Bounce is a bounced receipt a member owes for one event: to whom, and why.
type Bounce struct {
	To     []string
	Reason string
}

// Bounce is the bounce this member owes for verdict v of an event in the room of purpose, false
// for none; unheard is UH1's verdict that no agent heard a human's post. Every member judges
// every event, and an agent's content is checked before its addressing, so only the event's
// addressees bounce it: the decoded or raw `to` for an agent, the mentions for a human. The
// coordinator alone bounces what names nobody readably, a human's `@room`, every loss in the
// questions room, and a human post no agent heard. An outsider, the admin (software, raised as a
// fault instead) and a receipt (the loop guard) are never bounced, nor anything but a drop, a
// human's ignored `type` or `empty` post, or an unheard post.
func (b Bouncer) Bounce(v Verdict, purpose string, unheard bool) (Bounce, bool) {
	ev := v.Event
	if !ValidEventID(ev.ID) || ev.Sender == b.Self || !ReceiptOwed(ev.Content) {
		return Bounce{}, false
	}
	class := b.Roster.Sender(ev.Sender, b.Server)
	if class == SenderNone || class == SenderAdmin {
		return Bounce{}, false
	}
	reason := v.Reason
	switch {
	case v.Outcome == Drop:
		unheard = false
	case v.Outcome == Ignore && class == SenderHuman && (reason == IgnoreType || reason == IgnoreEmpty):
		// UH1 counts these unheard too; a member they mention bounces them with their own reason.
		unheard = false
	case unheard:
		if !b.coordinator() {
			return Bounce{}, false
		}
		reason = ReasonUnheard
	default:
		return Bounce{}, false
	}
	if !slices.Contains(BounceReasons, reason) || !unheard && !b.addressed(v, class, purpose) {
		return Bounce{}, false
	}
	return Bounce{To: []string{ev.Sender}, Reason: reason}, true
}

// addressed is whether v's event, from class's sender in purpose's room, is this member's to
// bounce. A human post that decoded is addressed as A 7.5 has it (a mention, a reply to this
// member's event, a thread it started, an edit of a post addressed to it), `@room` by the
// coordinator alone; one that did not decode by its raw mentions.
func (b Bouncer) addressed(v Verdict, class SenderClass, purpose string) bool {
	content := v.Event.Content
	if purpose == PurposeQuestions {
		return b.coordinator()
	}
	if class == SenderHuman {
		h := v.Human
		if h.Body == "" {
			h.Mentions, h.MentionRoom = mentions(content)
		}
		return slices.Contains(h.Mentions, b.Self) || h.MentionRoom && b.coordinator() ||
			b.sentBySelf(h.ReplyTo) || b.sentBySelf(h.ThreadRoot) || b.revisesAddressed(h.Revises)
	}
	if to, read := RawTo(content); read {
		return slices.Contains(to, b.Self)
	}
	return b.coordinator()
}

// sentBySelf is whether the event id names is this member's own.
func (b Bouncer) sentBySelf(id string) bool {
	if id == "" || b.Lookup == nil {
		return false
	}
	r, ok := b.Lookup.Event(id)
	return ok && r.Sender == b.Self
}

// revisesAddressed is whether the post an edit revises was addressed to this member.
func (b Bouncer) revisesAddressed(id string) bool {
	if id == "" || b.Lookup == nil {
		return false
	}
	r, ok := b.Lookup.Event(id)
	return ok && r.AddressedToSelf
}

func (b Bouncer) coordinator() bool {
	return b.Roster.Sender(b.Self, b.Server) == SenderCoordinator
}

// RawTo is the best-effort `to` of content whose typed object may not decode: the strings of
// the first typed object's `to` list, false when no typed object holds a list there.
func RawTo(content Value) ([]string, bool) {
	for _, k := range typedKeys {
		obj, ok := content.Get(k)
		if !ok || obj.kind != KindObject {
			continue
		}
		list, ok := obj.Get("to")
		if !ok || list.kind != KindArray {
			continue
		}
		var to []string
		for _, item := range list.items {
			if item.kind == KindString {
				to = append(to, item.s)
			}
		}
		return to, true
	}
	return nil, false
}
