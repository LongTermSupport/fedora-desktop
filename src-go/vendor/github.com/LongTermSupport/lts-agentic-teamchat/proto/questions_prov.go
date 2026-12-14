package proto

import (
	"errors"
	"fmt"
	"slices"
)

// ErrNotPlaced is a provisional entry (QX3) that cannot be placed: the number is not the next,
// the question it answers is not indexed, or its transaction is already placed.
var ErrNotPlaced = errors.New("proto: the own post cannot be placed in the question index")

// PlacedThread is an own thread post of the coordinator, placed provisionally: a post in
// question N's thread (Close when it closes it, Reopen when it puts it back to open) replying to
// ReplyTo, or, with N 0, a plain reply to the human post ReplyTo (A 10.3).
type PlacedThread struct {
	N       int64
	Close   bool
	Reopen  bool
	ReplyTo string
}

// provisional is an own post placed when its send is recorded and replaced, in stream order,
// when its echo is folded (QX3). It is in no stored state: a restart places it again.
type provisional struct {
	txn, sender string
	isQuestion  bool
	q           IndexedQuestion
	thread      PlacedThread
}

func (p provisional) clone() provisional {
	p.q = p.q.clone()
	return p
}

// echoes is whether the folded content is this entry's own post, which the sender and the
// content's shape tell: sends are one at a time per team and in order, so the first entry of a
// shape is the one an echo of that shape belongs to.
func (p provisional) echoes(c Content) bool {
	if p.isQuestion {
		return c.Key == KeyQuestion && c.Question.N == p.q.N
	}
	t := c.Thread
	sameReply := c.Relation.InReplyTo == p.thread.ReplyTo
	// A plain reply placed for an answer that names a question the index dropped is echoed by
	// that numbered post (PlaceThread).
	sameN := t.N == p.thread.N && (t.N != 0 || sameReply) || p.thread.N == 0 && t.N != 0 && sameReply
	return c.Key == KeyThread && sameN && t.Close == p.thread.Close && t.Reopen == p.thread.Reopen
}

func (x *QuestionIndex) placed(txn string) bool {
	return slices.ContainsFunc(x.prov, func(p provisional) bool { return p.txn == txn })
}

// PlaceQuestion places the coordinator's own question at q.N, which must be Next(), as a
// provisional entry (QX3): the next ask numbers above it, a duplicate of it is seen, and it
// counts as open, before its echo is folded.
func (x *QuestionIndex) PlaceQuestion(txn, sender string, q Question, body string) error {
	if q.N != x.Next() || x.placed(txn) {
		return fmt.Errorf("%w: a question at Q%d, transaction %q, with Q%d next", ErrNotPlaced, q.N, txn, x.Next())
	}
	headline, section, err := QuestionForm(q.N, body)
	if err != nil {
		return err
	}
	x.prov = append(x.prov, provisional{txn: txn, sender: sender, isQuestion: true, q: IndexedQuestion{
		N: q.N, Headline: headline, Hash: sectionHash(section), From: x.indexUser(sender), Why: q.Why, AskedBy: x.indexUsers(q.AskedBy),
		Re: slices.Concat([]string{}, q.Re), RemindAfterS: q.RemindAfterS, Unanswered: []string{}, Provisional: true,
	}})
	return nil
}

// PlaceThread places the coordinator's own thread post provisionally (QX3): in a question's
// thread it is applied to that question (a closing post closes it, and a post answers the human
// posts up to the one it replies to, as its echo will), and a reply to a human post takes that
// post out of Unattached.
func (x *QuestionIndex) PlaceThread(txn, sender string, t PlacedThread) error {
	if t.N > 0 {
		q, held := x.Question(t.N)
		switch {
		case !held && t.ReplyTo != "" && !t.Close && !t.Reopen:
			// An answer to a post of a question the closed window dropped (Composer.Thread):
			// it places as the plain reply it counts as.
			t.N = 0
		case !held || q.Redacted():
			return fmt.Errorf("%w: a thread post in Q%d, which is not indexed", ErrNotPlaced, t.N)
		}
	}
	if t.N == 0 && t.ReplyTo == "" || x.placed(txn) {
		return fmt.Errorf("%w: a thread post, transaction %q, naming no question and no post", ErrNotPlaced, txn)
	}
	x.prov = append(x.prov, provisional{txn: txn, sender: sender, thread: t})
	return nil
}

// Dropped is a provisional entry whose echo was folded and not counted: its transaction, the
// number it was sent as, and whether it was a thread post rather than a question.
type Dropped struct {
	Txn    string
	N      int64
	Thread bool
}

// TakeDropped is the provisional entries whose echo was folded and not counted (an admin's
// question took the number first, QX3), which the link logs and the hooks tell; it empties the
// list.
func (x *QuestionIndex) TakeDropped() []Dropped {
	dropped := x.dropped
	x.dropped = nil
	return dropped
}

// echoed replaces the provisional entry the folded event is the echo of. A numbered post that
// was not counted drops the entry and is reported by TakeDropped; a plain reply (no number, so
// none another question could hold) is never reported; one already folded is left alone.
func (x *QuestionIndex) echoed(v Verdict, r foldResult) {
	if r == repeated {
		return
	}
	i := slices.IndexFunc(x.prov, func(p provisional) bool { return p.sender == v.Event.Sender && p.echoes(v.Content) })
	if i < 0 {
		return
	}
	if p := x.prov[i]; r == notCounted && (p.isQuestion || p.thread.N != 0) {
		d := Dropped{Txn: p.txn, N: p.q.N, Thread: !p.isQuestion}
		if d.Thread {
			d.N = p.thread.N
		}
		x.dropped = append(x.dropped, d)
	}
	x.prov = slices.Delete(x.prov, i, i+1)
}

// overlay applies the coordinator's own placed thread posts to a question's view.
func (x *QuestionIndex) overlay(q IndexedQuestion) IndexedQuestion {
	for _, p := range x.prov {
		if p.isQuestion || p.thread.N != q.N {
			continue
		}
		q.Closed = (q.Closed || p.thread.Close) && !p.thread.Reopen
		x.answerThrough(&q, p.thread.ReplyTo)
	}
	return q
}

// ThreadPlaced is whether an own post in question n's thread (an opener or any other) is placed
// and its echo not folded yet: queued or in flight, it will put a post in the thread, so a fresh
// opener would only repeat it.
func (x *QuestionIndex) ThreadPlaced(n int64) bool {
	return slices.ContainsFunc(x.prov, func(p provisional) bool { return !p.isQuestion && p.thread.N == n })
}

func (x *QuestionIndex) repliedProvisionally(post string) bool {
	return slices.ContainsFunc(x.prov, func(p provisional) bool {
		return !p.isQuestion && p.thread.N == 0 && p.thread.ReplyTo == post
	})
}
