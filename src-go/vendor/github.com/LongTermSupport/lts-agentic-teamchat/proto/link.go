package proto

import "strings"

// Link is where a message sits among its room's replies: the thread it is in (Root, "" for
// none), the message it answers (Re, "" for none) and whether Re is only the thread's fallback,
// the message a client names when its user chose none (`is_falling_back`).
type Link struct {
	Root, Re string
	Fallback bool
}

// HumanLink is the link of a human's message: its chosen reply, or in a thread with none the
// fallback the client named.
func HumanLink(h Human) Link {
	l := Link{Root: h.ThreadRoot, Re: h.ReplyTo}
	if l.Re == "" && l.Root != "" && h.FallbackTo != "" {
		l.Re, l.Fallback = h.FallbackTo, true
	} else if l.Re == "" {
		l.Re = h.FallbackTo
	}
	return l
}

// Link is the link of a decoded relation.
func (r Relation) Link() Link {
	switch r.Kind {
	case RelReply:
		return Link{Re: r.InReplyTo}
	case RelThread:
		return Link{Root: r.Root, Re: r.InReplyTo, Fallback: r.FallingBack}
	case RelNone:
		return Link{}
	}
	return Link{}
}

// Quote is the first non-blank line of text, trimmed and cut to MaxHeadline code points: what a
// `re:` or `thread:` line quotes of the message it names. "" when text has no such line.
func Quote(text string) string {
	for line := range strings.Lines(text) {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if r := []rune(line); len(r) > MaxHeadline {
			return string(r[:MaxHeadline])
		}
		return line
	}
	return ""
}

// Sentence says plainly where the message sits, never a bare empty value.
func (l Link) Sentence() string {
	switch {
	case l.Root == "" && l.Re == "":
		return "top-level, no reply link"
	case l.Root == "":
		return "a room-level reply"
	case l.Fallback:
		return "an in-thread reply, fallback: the client named no message"
	case l.Re == "":
		return "an in-thread reply, no message named"
	}
	return "an in-thread reply"
}
