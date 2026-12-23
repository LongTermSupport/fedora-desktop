// Command edgereach holds the shapes that reach os.Exit without the exit being a contract of the
// function that writes the constant: each constant is read, somewhere, as the child's answer.
package main

import (
	"context"
	"os"

	"fix/qa/internal/proc"
)

// runner is the command's runner.
var runner proc.Runner

func main() {
	switch os.Args[1] {
	case "wrap":
		os.Exit(wrapSemgrep())
	case "straight":
		os.Exit(straight())
	case "shared":
		os.Exit(shared())
	case "value":
		os.Exit(handed())
	case "judged":
		os.Exit(judged())
	case "kept":
		code := kept()
		if code == 1 {
			code = 0
		}
		os.Exit(code)
	}
	if noMergeBase() || each(handed) {
		os.Exit(3)
	}
}

// wrapSemgrep passes semgrep's status on, so its caller reads 1 as semgrep's findings: issue
// #713's own defect, at an exit edge.
func wrapSemgrep() int {
	res, err := runner.Run(context.Background(), proc.Cmd{Argv: []string{"semgrep"}})
	switch {
	case err != nil:
		return 2 // want `2, a value the runner decided`
	case res.Leftover:
		return 1 // want `1, a value the runner decided`
	case res.TimedOut:
		return 124 // want `124, a value the runner decided`
	}
	return res.Code
}

// straight returns the function that runs the child straight, not through a local: its own 2 is
// the command's, the constants of runChild are not.
func straight() int {
	if len(os.Args) < 3 {
		return 2
	}
	return runChild()
}

// runChild reads the runner's result, so its constants stand beside the child's own codes.
func runChild() int {
	res, err := runner.Run(context.Background(), proc.Cmd{Argv: os.Args[2:]})
	if err != nil {
		return 2 // want `2, a value the runner decided`
	}
	return res.Code
}

// gitStatus is git merge-base's status, where 1 is git's "no merge base".
func gitStatus() int {
	res, err := runner.Run(context.Background(), proc.Cmd{Argv: []string{"git", "merge-base"}})
	if err != nil {
		return -1 // want `-1, a value the runner decided`
	}
	return res.Code
}

// shared is given to os.Exit, and noMergeBase reads its result as git's.
func shared() int {
	if len(os.Args) < 3 {
		return 1 // want `1, a value the runner decided`
	}
	return through()
}

// through is reached only from shared, whose result noMergeBase reads too.
func through() int {
	if len(os.Args) > 9 {
		return 1 // want `1, a value the runner decided`
	}
	code := gitStatus()
	return code
}

func noMergeBase() bool { return shared() == 1 }

// handed is given to os.Exit, and handed on as a value to each, which reads its result.
func handed() int {
	if len(os.Args) < 3 {
		return 1 // want `1, a value the runner decided`
	}
	code := gitStatus()
	return code
}

func each(status func() int) bool { return status() == 1 }

// kept is held in the local main gives os.Exit, and main reads that local first.
func kept() int {
	if len(os.Args) < 3 {
		return 1 // want `1, a value the runner decided`
	}
	code := gitStatus()
	return code
}

// judged gives probe's result to judge, which reads it: the 1 becomes a pass.
func judged() int { return judge(probe()) }

func judge(code int) int {
	if code == 1 {
		return 0
	}
	return code
}

// probe's result is judge's argument, not the exit code.
func probe() int {
	if len(os.Args) < 3 {
		return 1 // want `1, a value the runner decided`
	}
	code := gitStatus()
	return code
}
