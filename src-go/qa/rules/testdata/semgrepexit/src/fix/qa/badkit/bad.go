// Package badkit judges a JSON-mode semgrep run of the kit's runner by its exit status itself.
package badkit

import (
	"fmt"

	"github.com/LongTermSupport/lts-agentic-go-kit/qakit/proc"
)

func scan() error {
	res, err := proc.Run("semgrep", "--json", "--quiet", ".")
	if err != nil {
		return err
	}
	if res.Code >= 2 { // want `semgrep's exit status judged outside semgrepreport`
		return fmt.Errorf("semgrep failed (exit %d)\n%s", res.Code, res.Stderr)
	}
	return nil
}
