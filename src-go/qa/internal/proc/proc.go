// Package proc is the QA module's old name for the kit's process runner, qakit/proc: every command
// a QA tool runs goes through a Runner, so a test can substitute a fake and see the argv. It holds
// no code of its own and goes once its importers name the kit's package.
package proc

import kitproc "github.com/LongTermSupport/lts-agentic-go-kit/qakit/proc"

type (
	// Cmd is one command to run.
	Cmd = kitproc.Cmd
	// Result is how a command ended.
	Result = kitproc.Result
	// Runner runs a command.
	Runner = kitproc.Runner
	// OS runs commands on this machine.
	OS = kitproc.OS
	// Priority makes a QA command a background job.
	Priority = kitproc.Priority
)

// IsNotInstalled is whether err from Run says the program is not on PATH.
func IsNotInstalled(err error) bool { return kitproc.IsNotInstalled(err) }

// OSPriority is the priority control of this process.
func OSPriority() Priority { return kitproc.OSPriority() }
