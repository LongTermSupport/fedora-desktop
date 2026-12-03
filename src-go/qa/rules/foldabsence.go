package rules

import (
	"golang.org/x/tools/go/analysis"
)

// ErrorFoldedToAbsence flags a failure branch that says "not there" for every error.
var ErrorFoldedToAbsence = &analysis.Analyzer{
	Name:       "project_error_folded_to_absence",
	Doc:        `project_error_folded_to_absence is not built yet.`,
	Run:        perPass(func(*analysis.Pass) {}),
	ResultType: noResultType,
}
