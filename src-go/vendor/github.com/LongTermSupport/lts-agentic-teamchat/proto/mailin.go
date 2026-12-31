package proto

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// KindMail is the kind of a delivered entry that is a mail the reader account posted in mail-in
// (Plan 00024 Task 1.6): text an outsider steers, so it is data, shown inside the fence and never a
// human's word, an address, a verb or a ping.
const KindMail = "MAIL"

// DecodeMail reads the reader's post in mail-in, and the judge holds it itself rather than trust
// the adapter's check: a plain text, `msgtype`, a string `body`, an empty `m.mentions` or none, and
// no other key (so an edit, a reply, a typed key and a media message are each refused, and an edit made after delivery is never
// delivered again), a body of 1 to MaxText bytes of valid UTF-8 with no control character (a
// newline included, and no format character or line or paragraph separator: the adapter posts a
// plain short string). The reason is `size` for a body past the cap
// and `schema` for anything else. What it does not stop: a no-break or ideographic space and a
// private-use character pass it, and the fence that shows the body (the escape in one body line)
// stops those; a look-alike letter passes it and is shown as itself, which no layer stops.
func DecodeMail(content Value) (string, string) {
	if content.kind != KindObject {
		return "", ReasonSchema
	}
	for _, m := range content.members {
		if m.Key != "msgtype" && m.Key != "body" && m.Key != keyMentions {
			return "", ReasonSchema
		}
	}
	if mentions, ok := content.Get(keyMentions); ok && (mentions.kind != KindObject || len(mentions.members) != 0) {
		return "", ReasonSchema
	}
	if msgtype(content) != MsgText {
		return "", ReasonSchema
	}
	f := readFields(content, ReasonSchema)
	body := f.str("body", true, ReasonSchema)
	switch {
	case f.rule != "":
		return "", ReasonSchema
	case len(body) > MaxText:
		return "", ReasonSize
	case body == "" || !utf8.ValidString(body) || strings.ContainsFunc(body, notPlainMailRune):
		return "", ReasonSchema
	}
	return body, ""
}

// notPlainMailRune is whether r has no place in a mail's plain short string: a control character
// (C0, DEL, C1), a format character (bidi marks and isolates, zero-width characters, the byte order
// mark, the tag characters, a soft hyphen) or a line or paragraph separator. The adapter strips the
// invisible and reordering ones before it posts, so a body that holds one did not come through it.
func notPlainMailRune(r rune) bool {
	return unicode.IsControl(r) || unicode.In(r, unicode.Cf, unicode.Zl, unicode.Zp)
}

// mailIn is the room seat's rule in mail-in: the declared reader's post alone is read, and any other
// sender is dropped for it before a byte of the content is parsed; a body the strict decoder
// refuses is dropped with its reason; the rest is delivered as mail.
func (j Judge) mailIn(v Verdict) Verdict {
	if j.Roster.Comms.Reader == "" || v.Event.Sender != j.Roster.Comms.Reader {
		return drop(v, ReasonSender)
	}
	body, reason := DecodeMail(v.Event.Content)
	if reason != "" {
		return drop(v, reason)
	}
	v.MailBody = body
	return deliver(v, KindMail)
}
