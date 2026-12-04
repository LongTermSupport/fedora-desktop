// Command teamchat-lightning writes one Lightning instance and launcher per team the desktop's
// human watches in Lightning, and removes the launchers of teams that are not (Plan 00282 Task
// 1.2); its watch verb is the diagnostics watchdog the teamchat-lightning-watch user service
// runs; its close and reopen verbs quit the running team instances around an install of a new
// Lightning build and open the same teams again (Plan 00276's deploy). It is internal/lightning's
// v2 path: the list on stdin is teamchat_element_teams' own
// keys, a team's url is its approved record's, and the user check is v2's recorded consent.
// play-teamchat-element.yml runs it.
package main

import (
	"context"
	"io"
	"os"
	"os/signal"
	"os/user"
	"strconv"
	"syscall"
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/execx"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/lightning"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/lightning/watch"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/element"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	code := run(ctx, os.Args[1:], os.Stdin, os.Stdout, os.Stderr)
	stop()
	os.Exit(int(code))
}

func run(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) term.ExitCode {
	return app(ctx, args, stdin, stdout, stderr).Run()
}

// app is the command on the real system; its watch has the tripwire's world as v1's does.
func app(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) lightning.App {
	return lightning.App{
		Args: args, Stdin: stdin, Stdout: stdout, Stderr: stderr,
		Euid: os.Geteuid(), UID: os.Getuid(), Home: passwdHome,
		Watch: &lightning.WatchEnv{
			Ctx: ctx, Proc: os.DirFS("/proc"), Run: execx.OS{}, Now: time.Now, Wait: lightning.IntervalWait,
			Cgroup: os.DirFS("/sys/fs/cgroup"), Signal: watch.Pidfd{}, Pause: watch.PauseWait,
		},
		V2: &lightning.V2Env{
			ApprovedURL: lightning.FileApprovedURL(paths.ApprovedFile),
			Consented:   element.Consented,
		},
		Restart: &lightning.RestartEnv{
			Ctx: ctx, Proc: os.DirFS("/proc"), Signal: watch.Pidfd{}, Run: execx.OS{},
			Getenv: os.Getenv, Step: lightning.RestartStepWait,
		},
	}
}

// passwdHome is a uid's home in the passwd database.
func passwdHome(uid int) (string, error) {
	u, err := user.LookupId(strconv.Itoa(uid))
	if err != nil {
		return "", err
	}
	return u.HomeDir, nil
}
