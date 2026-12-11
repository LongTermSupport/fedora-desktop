package ccylaunch

import (
	"os"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/netpolicy"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// networkpolicyfile.go is F28, `ccy --network-policy-file` (Plan 00286 Task 2.5): the one
// question a person asks of a session's network policy, where the owner's list for this
// checkout lives on the host. The policy itself is held by _ccy-network-policy, which only
// programs call.

const (
	networkPolicyFileFlag  = "--network-policy-file"
	networkPolicyFileUsage = "Usage: ccy --network-policy-file"
)

// networkPolicyFile prints the checkout's policy file: netpolicy.HostFile of HOME and the
// directory the run starts in, the file `_ccy-network-policy launch` reads there.
func (f Front) networkPolicyFile() term.ExitCode {
	if len(f.Args) != 1 {
		return f.failWith(term.ExitUsage, "ccy: --network-policy-file takes no argument. "+networkPolicyFileUsage)
	}
	home := f.getenv("HOME")
	if home == "" {
		return f.fail("ccy: HOME is not set, so the network policy file cannot be placed")
	}
	dir := f.Dir
	if dir == "" {
		wd, err := os.Getwd()
		if err != nil {
			return f.fail("ccy: the working directory: " + err.Error())
		}
		dir = wd
	}
	var p term.Printer
	p.Print(f.Stdout, netpolicy.HostFile(home, dir)+"\n")
	if err := p.Err(); err != nil {
		return f.fail("ccy: could not write the answer: " + err.Error())
	}
	return term.ExitOK
}
