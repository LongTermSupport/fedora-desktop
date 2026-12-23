// Package stray has no group row.
package stray // want `package internal/stray has no group in the repository table \(project_repo_boundary\)`

import "fix/internal/kitleaf"

// Name uses it.
func Name() int { return kitleaf.Name() }
