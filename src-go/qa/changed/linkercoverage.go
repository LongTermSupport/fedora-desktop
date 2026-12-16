package changed

import (
	"context"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/commandclass"
)

func (s *session) uncoveredLinkers(_ context.Context, _ []commandclass.Row) ([]string, error) {
	return nil, nil
}

func runCommandClassOver(ctx context.Context, s *session, _ []commandclass.Row) (checkResult, error) {
	return s.script(ctx, nil, "qa-command-class.bash")
}
