// Command ccy-network-policy, installed as _ccy-network-policy (Plan 00286: only ccy calls it),
// holds a ccy session's network policy (internal/netpolicy, Plan 00232): `launch` runs the
// session's container under it (the bash launcher calls it), and `refresh` updates every live
// session's allow sets (ccy --connect and --disconnect). `ccy --network-policy-file` prints the
// checkout's policy file on the host.
package main

import (
	"context"
	"net"
	"net/netip"
	"os"
	"os/exec"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/netpolicy"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

func main() {
	os.Exit(int(run(os.Args[1:])))
}

func run(args []string) term.ExitCode {
	dir, err := os.Getwd()
	if err != nil {
		var p term.Printer
		p.Print(os.Stderr, "_ccy-network-policy: the working directory: "+err.Error()+"\n")
		return term.ExitFailure
	}
	app := netpolicy.App{
		Args: args, Getenv: os.Getenv, Runner: execx.OS{}, Fg: execx.OS{}, TakeSecret: execx.TakeSecret, LookPath: exec.LookPath,
		Ifaces: netpolicy.SystemIfaces,
		Resolve: func(ctx context.Context, host string) ([]netip.Addr, error) {
			return net.DefaultResolver.LookupNetIP(ctx, "ip", host)
		},
		HostsFile: "/etc/hosts", Dir: dir, Stdout: os.Stdout, Stderr: os.Stderr,
	}
	return app.Run(context.Background())
}
