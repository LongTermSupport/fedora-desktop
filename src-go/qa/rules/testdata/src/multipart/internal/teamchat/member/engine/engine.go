// Package engine stands for teamchat's engine: the sends of one verb, one part or many.
package engine

import "context"

// Engine stands for the engine; send posts one part, admitsAll checks every part first.
type Engine struct{}

type part struct{}

func (e *Engine) send(_ context.Context, _ part) error { return nil }

func (e *Engine) admitsAll(_ context.Context, _ []part) error { return nil }

// Digest is the originating defect: each part sent in turn, nothing checked for all of them, so
// part 1 posts and part 2 is refused.
func (e *Engine) Digest(ctx context.Context, parts []part) error {
	for _, p := range parts {
		if err := e.send(ctx, p); err != nil { // want `a send in a loop with no whole check before it \(project_multipart_send_unchecked\)`
			return err
		}
	}
	return nil
}

// ThreeClause is the same loss in a counted loop.
func (e *Engine) ThreeClause(ctx context.Context, parts []part) error {
	for i := 0; i < len(parts); i++ {
		if err := e.send(ctx, parts[i]); err != nil { // want `a send in a loop with no whole check before it \(project_multipart_send_unchecked\)`
			return err
		}
	}
	return nil
}

// sendPart is a wrapper that sends one part.
func (e *Engine) sendPart(ctx context.Context, p part) error { return e.send(ctx, p) }

// ThroughWrapper sends each part through the wrapper.
func (e *Engine) ThroughWrapper(ctx context.Context, parts []part) error {
	for _, p := range parts {
		if err := e.sendPart(ctx, p); err != nil { // want `a send in a loop with no whole check before it \(project_multipart_send_unchecked\)`
			return err
		}
	}
	return nil
}

// InClosure sends each part from a function literal called in the loop.
func (e *Engine) InClosure(ctx context.Context, parts []part) (err error) {
	for _, p := range parts {
		func() {
			err = e.send(ctx, p) // want `a send in a loop with no whole check before it \(project_multipart_send_unchecked\)`
		}()
	}
	return err
}

// CheckedAfter checks every part only once the loop has sent them: both findings hold.
func (e *Engine) CheckedAfter(ctx context.Context, parts []part) error {
	for _, p := range parts {
		if err := e.send(ctx, p); err != nil { // want `a send in a loop with no whole check before it \(project_multipart_send_unchecked\)` `spent before the whole check`
			return err
		}
	}
	return e.admitsAll(ctx, parts)
}

// Checked checks every part before the first is sent: clean.
func (e *Engine) Checked(ctx context.Context, parts []part) error {
	if err := e.admitsAll(ctx, parts); err != nil {
		return err
	}
	for _, p := range parts {
		if err := e.send(ctx, p); err != nil {
			return err
		}
	}
	return nil
}

// fits is a wrapper that checks every part.
func (e *Engine) fits(ctx context.Context, parts []part) error { return e.admitsAll(ctx, parts) }

// CheckedThroughWrapper checks every part through the wrapper before the loop: clean.
func (e *Engine) CheckedThroughWrapper(ctx context.Context, parts []part) error {
	if err := e.fits(ctx, parts); err != nil {
		return err
	}
	for _, p := range parts {
		if err := e.send(ctx, p); err != nil {
			return err
		}
	}
	return nil
}

// one sends one part, in no loop: clean.
func (e *Engine) one(ctx context.Context, p part) error { return e.send(ctx, p) }

// Serve answers one request per turn of its loop, each a verb of its own sending once: a call
// two levels above send is not judged (the rule's known limit, and the serve loop's case).
func (e *Engine) Serve(ctx context.Context, reqs []part) error {
	for _, r := range reqs {
		if err := e.dispatch(ctx, r); err != nil {
			return err
		}
	}
	return nil
}

func (e *Engine) dispatch(ctx context.Context, r part) error { return e.one(ctx, r) }

// qpost posts one questions-room post: it spends the same budgets a send does.
func (e *Engine) qpost(_ context.Context, _ part) error { return nil }

// openAll posts one opener per thread, a one-level wrapper of qpost (a loop of posts each
// complete in itself, which the loop rule leaves alone).
func (e *Engine) openAll(ctx context.Context, threads []part) error {
	for _, p := range threads {
		if err := e.qpost(ctx, p); err != nil {
			return err
		}
	}
	return nil
}

// OpenedBeforeCheck is issue #506's review finding: the digest's thread openers were posted
// before its whole check, so they spent the budget the check then refused the parts for.
func (e *Engine) OpenedBeforeCheck(ctx context.Context, threads, parts []part) error {
	if err := e.openAll(ctx, threads); err != nil { // want `spent before the whole check \(project_multipart_send_unchecked\)`
		return err
	}
	if err := e.fits(ctx, parts); err != nil {
		return err
	}
	for _, p := range parts {
		if err := e.send(ctx, p); err != nil {
			return err
		}
	}
	return nil
}

// PostedBeforeCheck posts directly before the check.
func (e *Engine) PostedBeforeCheck(ctx context.Context, opener part, parts []part) error {
	if err := e.qpost(ctx, opener); err != nil { // want `spent before the whole check \(project_multipart_send_unchecked\)`
		return err
	}
	return e.admitsAll(ctx, parts)
}

// SentBeforeCheck sends one part, in no loop, before the check of the rest.
func (e *Engine) SentBeforeCheck(ctx context.Context, first part, parts []part) error {
	if err := e.send(ctx, first); err != nil { // want `spent before the whole check \(project_multipart_send_unchecked\)`
		return err
	}
	return e.admitsAll(ctx, parts)
}

// OpenedAfterCheck checks first, then opens and sends: clean.
func (e *Engine) OpenedAfterCheck(ctx context.Context, threads, parts []part) error {
	if err := e.fits(ctx, parts); err != nil {
		return err
	}
	if err := e.openAll(ctx, threads); err != nil {
		return err
	}
	for _, p := range parts {
		if err := e.send(ctx, p); err != nil {
			return err
		}
	}
	return nil
}
