// Package badkitfailure drops the failure of a command run through the kit's own execx.
package badkitfailure

import (
	"context"
	"fmt"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

// statement drops the whole result.
func statement(ctx context.Context, r execx.Runner, c execx.Cmd) {
	r.Run(ctx, c) // want `a command's failure is only tested, never carried`
}

// tested keeps only whether it failed.
func tested(ctx context.Context, r execx.Runner, c execx.Cmd) string {
	out, err := execx.Combined(ctx, r, c) // want `a command's failure is only tested, never carried`
	if err != nil {
		return "failed"
	}
	return out
}

// deferred drops the result when the function ends.
func deferred(ctx context.Context, r execx.Runner, c execx.Cmd) {
	defer r.Run(ctx, c) // want `a command's failure is only tested, never carried`
}

// returned carries it.
func returned(ctx context.Context, r execx.Runner, c execx.Cmd) error { // want returned:"returns a command's failure"
	if _, err := r.Run(ctx, c); err != nil {
		return fmt.Errorf("run: %w", err)
	}
	return nil
}
