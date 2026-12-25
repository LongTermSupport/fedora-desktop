// Package badkit writes the verdict of the kit's runner into the child's status.
package badkit

import (
	"context"

	"github.com/LongTermSupport/lts-agentic-go-kit/qakit/proc"
)

func runCmd(ctx context.Context, r proc.Runner, c proc.Cmd) (proc.Result, error) {
	res, err := r.Run(ctx, c)
	if err != nil {
		return proc.Result{}, err
	}
	if res.Leftover && res.Code == 0 {
		res.Code = 1 // want `the runner's exit status rewritten outside the runner`
	}
	return res, nil
}
