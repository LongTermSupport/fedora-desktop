// Package checkoutpin is the fixture's approval check.
package checkoutpin

import "io"

// CheckClaudeConfig is nil when the files host claude loads from dir are approved.
func CheckClaudeConfig(_ func(string) string, _ string, _ io.Writer) error { return nil }
