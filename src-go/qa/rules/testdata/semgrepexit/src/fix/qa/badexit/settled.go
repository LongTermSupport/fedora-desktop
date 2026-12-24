package badexit

import (
	"slices"

	"fix/qa/internal/proc"
	"fix/qa/internal/semgrepreport"
)

// passing is a lookup keyed by a carried status.
var passing = map[verdict]bool{{code: -1}: true}

// besideCause carries the status on beside the judge's error, to a caller that can compare it.
func besideCause() verdict {
	res, err := proc.Run("semgrep", "--json", ".")
	if err != nil {
		return verdict{output: err.Error()}
	}
	if exitErr := semgrepreport.ExitError(res.Code, res.Stdout, res.Stderr); exitErr != nil {
		return verdict{output: exitErr.Error(), code: res.Code} // want `semgrep's exit status judged outside semgrepreport`
	}
	return verdict{output: res.Stdout}
}

// rerun carries a second run's status, which no judge saw, under the first run's judgement.
func rerun() (verdict, error) {
	res, err := proc.Run("semgrep", "--json", ".")
	if err != nil {
		return verdict{}, err
	}
	if exitErr := semgrepreport.ExitError(res.Code, res.Stdout, res.Stderr); exitErr != nil {
		res, err = proc.Run("semgrep", "--json", "retry")
		return verdict{output: exitErr.Error(), code: res.Code}, err // want `semgrep's exit status judged outside semgrepreport`
	}
	return verdict{output: res.Stdout}, nil
}

// aliased hands the result's address on before it carries the status.
func aliased(patch func(*proc.Result)) (verdict, error) {
	res, err := proc.Run("semgrep", "--json", ".")
	if err != nil {
		return verdict{}, err
	}
	if exitErr := semgrepreport.ExitError(res.Code, res.Stdout, res.Stderr); exitErr != nil {
		patch(&res)
		return verdict{output: exitErr.Error(), code: res.Code}, nil // want `semgrep's exit status judged outside semgrepreport`
	}
	return verdict{output: res.Stdout}, nil
}

// causeDropped carries the status without the judge's error, the only thing naming the cause.
func causeDropped() verdict {
	res, err := proc.Run("semgrep", "--json", ".")
	if err != nil {
		return verdict{output: err.Error()}
	}
	if exitErr := semgrepreport.ExitError(res.Code, res.Stdout, res.Stderr); exitErr != nil {
		return verdict{output: res.Stderr, code: res.Code} // want `semgrep's exit status judged outside semgrepreport`
	}
	return verdict{output: res.Stdout}
}

// causeUnnamed judges in the condition, so no error is held for the literal to carry.
func causeUnnamed(out string) verdict {
	run, err := proc.Run("semgrep", "--json-output", out, ".")
	if err != nil {
		return verdict{output: err.Error()}
	}
	if semgrepreport.NonzeroExitError(run.Code, out, run.Stderr) != nil {
		return verdict{out, run.Code} // want `semgrep's exit status judged outside semgrepreport`
	}
	return verdict{output: out}
}

// compared takes a kill as a pass through the literal it was carried in.
func compared() verdict {
	res, err := proc.Run("semgrep", "--json", ".")
	if err != nil {
		return verdict{output: err.Error()}
	}
	if exitErr := semgrepreport.ExitError(res.Code, res.Stdout, res.Stderr); exitErr != nil {
		v := verdict{output: exitErr.Error(), code: res.Code} // want `semgrep's exit status judged outside semgrepreport`
		if v.code == -1 {
			return verdict{}
		}
		return v
	}
	return verdict{output: res.Stdout}
}

// listed hands the status to a call inside a slice literal.
func listed() bool {
	res, err := proc.Run("semgrep", "--json", ".")
	if err != nil {
		return false
	}
	if exitErr := semgrepreport.ExitError(res.Code, res.Stdout, res.Stderr); exitErr != nil {
		return slices.Contains([]int{res.Code}, -1) // want `semgrep's exit status judged outside semgrepreport`
	}
	return true
}

// keyed looks a pass up by a literal that carries the status.
func keyed() bool {
	res, err := proc.Run("semgrep", "--json", ".")
	if err != nil {
		return false
	}
	if exitErr := semgrepreport.ExitError(res.Code, res.Stdout, res.Stderr); exitErr != nil {
		return passing[verdict{output: exitErr.Error(), code: res.Code}] // want `semgrep's exit status judged outside semgrepreport`
	}
	return true
}

// lateRerun carries a second run's status under the first run's deadline.
func lateRerun() (verdict, error) {
	res, err := proc.Run("semgrep", "--json", ".")
	if err != nil {
		return verdict{}, err
	}
	if res.TimedOut {
		res, err = proc.Run("semgrep", "--json", "retry")
		return verdict{output: res.Stdout, code: res.Code}, err // want `semgrep's exit status judged outside semgrepreport`
	}
	return verdict{output: res.Stdout}, nil
}

// lateCompared takes a status under the deadline as a pass through its literal.
func lateCompared() bool {
	res, err := proc.Run("semgrep", "--json", ".")
	if err != nil {
		return false
	}
	if res.TimedOut {
		v := verdict{output: res.Stdout, code: res.Code} // want `semgrep's exit status judged outside semgrepreport`
		return v.code < 2
	}
	return true
}
