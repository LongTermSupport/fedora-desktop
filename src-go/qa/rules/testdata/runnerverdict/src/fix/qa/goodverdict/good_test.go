package goodverdict

import (
	"context"
	"testing"

	"fix/qa/internal/proc"
)

type fake struct{ res proc.Result }

func (f fake) Run(context.Context, proc.Cmd) (proc.Result, error) { return f.res, nil }

// A test reading the code of a run its fake built is not judged.
func TestCode(t *testing.T) {
	res, err := fake{res: proc.Result{Code: 1}}.Run(context.Background(), proc.Cmd{})
	if err != nil || res.Code != 1 {
		t.Fatal(res.Code)
	}
}
