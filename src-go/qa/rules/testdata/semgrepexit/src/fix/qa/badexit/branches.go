package badexit

import (
	"fix/qa/internal/proc"
	"fix/qa/internal/semgrepreport"
)

// passedOnKill compares the status inside the judge's failure branch: a kill taken as a pass.
func passedOnKill() (verdict, error) {
	res, err := proc.Run("semgrep", "--json", ".")
	if err != nil {
		return verdict{}, err
	}
	if exitErr := semgrepreport.ExitError(res.Code, res.Stdout, res.Stderr); exitErr != nil {
		if res.Code == -1 { // want `semgrep's exit status judged outside semgrepreport`
			return verdict{}, nil
		}
		return verdict{}, exitErr
	}
	return verdict{}, nil
}

// otherResult carries a status the judge never saw: the failure judged was another run's.
func otherResult() verdict {
	res, err := proc.Run("semgrep", "--json", ".")
	if err != nil {
		return verdict{}
	}
	other, err := proc.Run("semgrep", "--json", "other")
	if err != nil {
		return verdict{}
	}
	if semgrepreport.ExitError(other.Code, other.Stdout, other.Stderr) != nil {
		return verdict{code: res.Code} // want `semgrep's exit status judged outside semgrepreport`
	}
	return verdict{}
}

// passedBranch carries the status where the judge passed the run, and in its else branch.
func passedBranch() verdict {
	res, err := proc.Run("semgrep", "--json", ".")
	if err != nil {
		return verdict{}
	}
	if semgrepreport.ExitError(res.Code, res.Stdout, res.Stderr) == nil {
		return verdict{code: res.Code} // want `semgrep's exit status judged outside semgrepreport`
	}
	if exitErr := semgrepreport.ExitError(res.Code, res.Stdout, res.Stderr); exitErr != nil {
		return verdict{output: exitErr.Error()}
	} else {
		return verdict{code: res.Code} // want `semgrep's exit status judged outside semgrepreport`
	}
}

// passedHeld carries the status where the judge's error, held by the if's init, is nil: a pass.
func passedHeld() verdict {
	res, err := proc.Run("semgrep", "--json", ".")
	if err != nil {
		return verdict{}
	}
	if exitErr := semgrepreport.ExitError(res.Code, res.Stdout, res.Stderr); exitErr == nil {
		return verdict{code: res.Code} // want `semgrep's exit status judged outside semgrepreport`
	}
	return verdict{}
}

// deferredLiteral builds the literal in a function literal inside the judged body: it runs when
// called, not where it stands.
func deferredLiteral() func() verdict {
	res, err := proc.Run("semgrep", "--json", ".")
	if err != nil {
		return nil
	}
	if exitErr := semgrepreport.ExitError(res.Code, res.Stdout, res.Stderr); exitErr != nil {
		return func() verdict {
			return verdict{code: res.Code} // want `semgrep's exit status judged outside semgrepreport`
		}
	}
	return nil
}

// finished carries the status of a run that did not time out, unjudged.
func finished() verdict {
	res, err := proc.Run("semgrep", "--json", ".")
	if err != nil {
		return verdict{}
	}
	if !res.TimedOut {
		return verdict{code: res.Code} // want `semgrep's exit status judged outside semgrepreport`
	}
	return verdict{}
}
