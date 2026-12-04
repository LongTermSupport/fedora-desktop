// Command ccc runs Claude Code in a safe container in ~/CCC (internal/ccc).
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/user"
	"strings"
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/ccc"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/ccylimits"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/execx"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// RequiredVersion is ccy's REQUIRED_CONTAINER_VERSION, set by the play with -ldflags -X.
var RequiredVersion string

func main() {
	os.Exit(int(run(context.Background(), os.Args[1:])))
}

func run(ctx context.Context, args []string) term.ExitCode {
	home, homeErr := os.UserHomeDir()
	who, userErr := identityOf(user.Current())
	runner := execx.OS{}
	lim, limErr := limits(os.Getenv, "/proc/meminfo")
	warn(os.Stderr, lim)
	app := &ccc.App{
		Runner:          runner,
		Foreground:      runner,
		Guard:           &ccc.PtyGuard{Foreground: runner, Stdin: os.Stdin, Out: os.Stdout, InFd: terminalFd(os.Stdin)},
		Stdin:           os.Stdin,
		Stdout:          os.Stdout,
		Stderr:          os.Stderr,
		IsTerminal:      term.FileIsTerminal,
		Home:            home,
		Now:             time.Now,
		User:            who,
		TimeZone:        zoneName(os.Readlink("/etc/localtime")),
		Term:            os.Getenv("TERM"),
		Pid:             os.Getpid(),
		RequiredVersion: RequiredVersion,
		Limits:          lim,
		SetupErr:        errors.Join(homeErr, userErr, limErr),
	}
	return app.Run(ctx, args)
}

// limits is ccy's limit set on this machine (internal/ccylimits), whose /proc/meminfo is at
// meminfo; a refusal is an error, and ccc runs no container without the caps. A meminfo that
// cannot be read is one with no MemTotal: the caps are set and its warning says so (issue #524).
func limits(getenv func(string) string, meminfo string) (ccylimits.Limits, error) {
	data, err := os.ReadFile(meminfo)
	if err != nil {
		data = nil
	}
	return ccylimits.Settle(getenv, data)
}

// warn prints the limit set's warning, if any, to stderr: a cap used though out of its bounds.
func warn(stderr io.Writer, lim ccylimits.Limits) {
	if lim.Warning == "" {
		return
	}
	if _, err := fmt.Fprintln(stderr, "ccc: warning: "+lim.Warning); err != nil {
		return
	}
}

// identityOf is the account the folder's snapshots are committed as.
func identityOf(me *user.User, err error) (ccc.Identity, error) {
	if err != nil {
		return ccc.Identity{}, fmt.Errorf("find the account: %w", err)
	}
	return ccc.Identity{Login: me.Username, FullName: fullName(me)}, nil
}

// terminalFd is stdin's descriptor when it is a terminal, for the guard's raw mode; -1 otherwise.
func terminalFd(stdin *os.File) int {
	if term.FileIsTerminal(stdin) {
		return int(stdin.Fd())
	}
	return -1
}

// zoneName is the zone /etc/localtime links to ("Europe/London"); empty, and the container
// left on UTC, when it is not a link into a zoneinfo tree.
func zoneName(link string, err error) string {
	if err != nil {
		return ""
	}
	if _, zone, ok := strings.Cut(link, "zoneinfo/"); ok {
		return zone
	}
	return ""
}

// fullName is the account's full name: the first field of its GECOS entry.
func fullName(u *user.User) string {
	return strings.Split(u.Name, ",")[0]
}
