package loadgen

import (
	"context"
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/duration"
)

// Run takes s's steps in order, each at its offset from the start on c, and stops at the first
// failure (LG8) or when ctx ends.
func Run(ctx context.Context, g *Generator, s Schedule, c Clock) error {
	return RunEach(ctx, g, s, c, nil)
}

// RunEach is Run calling each, when not nil, before the first step and after every step made
// (LG9); an error from each stops the run.
func RunEach(ctx context.Context, g *Generator, s Schedule, c Clock, each func() error) error {
	if each == nil {
		each = func() error { return nil }
	}
	if err := each(); err != nil {
		return err
	}
	start := c.WallMS()
	for {
		st, ok := s.Next()
		if !ok {
			return nil
		}
		if err := step(ctx, g, c, start, st); err != nil {
			return err
		}
		if err := each(); err != nil {
			return err
		}
	}
}

// step waits for st's offset from start, then makes it.
func step(ctx context.Context, g *Generator, c Clock, start int64, st Step) error {
	if wait := start + st.AtMS - c.WallMS(); wait > 0 {
		d, err := duration.Times(int(wait), time.Millisecond)
		if err != nil {
			return err
		}
		if err := c.Sleep(ctx, d); err != nil {
			return err
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if st.Pattern != "" {
		return g.Unit(ctx, st.Pattern)
	}
	return g.Kind(ctx, st.Kind)
}
