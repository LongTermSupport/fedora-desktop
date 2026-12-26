package vmtest

import (
	"context"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// Fault injection over whole runs (E28-E47, "fail-closed at every step"): each command a
// passing run makes is made to fail in turn. Whatever fails, the run ends with a status it
// owns (pass, or exit 1 with a reason), never a panic; and once the guest is booted, the
// teardown still asks libvirt to remove it.

// faultRunner is the kit's fake with its at'th command exiting 1.
type faultRunner struct {
	inner execx.Runner
	at    int
	mu    sync.Mutex
	n     int
}

func (f *faultRunner) Run(ctx context.Context, c execx.Cmd) (execx.Result, error) {
	f.mu.Lock()
	f.n++
	hit := f.n == f.at
	f.mu.Unlock()
	if hit {
		return execx.Result{ExitCode: 1}, &execx.ExitError{Name: c.Name, Code: 1, Stderr: "injected fault"}
	}
	return f.inner.Run(ctx, c)
}

func (k *kit) runner() execx.Runner {
	if k.faultAt > 0 {
		return &faultRunner{inner: k.fake, at: k.faultAt}
	}
	return k.fake
}

// faultScenarios are passing runs, each built fresh by its function.
var faultScenarios = map[string]func(t *testing.T) (*kit, []string){
	"server": func(t *testing.T) (*kit, []string) {
		t.Helper()
		return runKit(t, "pass"), []string{"run", "server-fast-provision"}
	},
	"server-reboot": func(t *testing.T) (*kit, []string) {
		t.Helper()
		k := runKit(t, "pass")
		k.scenario("server-fast-provision", map[string]string{"reboot_before_checks": "true"})
		k.write("guest-prepare-server-fast-provision.bash", "fixture\n")
		boots := 0
		k.gw.remote = func(remote string) (execx.Result, bool) {
			switch {
			case strings.Contains(remote, "guest-prepare.bash"):
				return execx.Result{Stdout: []byte(prepareDoneMarker + "\n")}, true
			case remote == bootIDCommand:
				boots++
				return execx.Result{Stdout: []byte(map[bool]string{true: "first\n", false: "second\n"}[boots == 1])}, true
			}
			return execx.Result{}, false
		}
		return k, []string{"run", "server-fast-provision"}
	},
	"server-host-only": func(t *testing.T) (*kit, []string) {
		t.Helper()
		k := runKit(t, "pass")
		k.scenario(hostOnlyID, map[string]string{"host_only": "true"})
		k.write(hostOnlyFile, hostOnlyID+"\n")
		k.write(scrubLibrary, "lib\n")
		k.write(scrubFront, "front\n")
		dir := t.TempDir()
		token, pp := filepath.Join(dir, "token"), filepath.Join(dir, "pp")
		k.writeAbs(token, plantedToken+"\n")
		k.writeAbs(pp, passphraseValue+"\n\n")
		k.fake.On([]string{"bash"}, execx.Result{})
		return k, []string{"run", hostOnlyID, "--github-account", "throwaway-lab-user", "--github-token-file", token, "--github-ssh-passphrase-file", pp}
	},
	"desktop-developer": func(t *testing.T) (*kit, []string) {
		t.Helper()
		k := runKit(t, "pass")
		k.scenario("desktop-fresh-install", map[string]string{"base": "desktop", "base_name": "desktop-44", "profile": "desktop", "reboot_before_checks": "true"})
		k.write(allowlistFile, "desktop-fresh-install\n")
		k.write("guest-acceptance-desktop.bash", "checker\n")
		k.builtBase("desktop-44")
		k.write("bases/desktop-44/luks-passphrase", "pp\n")
		k.gw.remote = func(remote string) (execx.Result, bool) {
			switch {
			case strings.HasPrefix(remote, "loginctl"):
				return seat0(remote), true
			case remote == "cat /var/lib/vmtest/run.exit":
				return execx.Result{Stdout: []byte("0\n")}, true
			}
			return execx.Result{}, false
		}
		return k, []string{"run", "desktop-fresh-install"}
	},
	"desktop-consumer": func(t *testing.T) (*kit, []string) {
		t.Helper()
		k := runKit(t, "pass")
		k.scenario("desktop-consumer-install", map[string]string{"base": "desktop", "base_name": "desktop-44", "profile": "desktop", "audience": "consumer", "reboot_before_checks": "true"})
		k.write(allowlistFile, "desktop-consumer-install\n")
		k.write("guest-acceptance-desktop-consumer-install.bash", "checker\n")
		k.builtBase("desktop-44")
		k.write("bases/desktop-44/luks-passphrase", "pp\n")
		k.gw.remote = func(remote string) (execx.Result, bool) {
			if strings.HasPrefix(remote, "loginctl") {
				return seat0(remote), true
			}
			return execx.Result{}, false
		}
		return k, []string{"run", "desktop-consumer-install"}
	},
}

func TestFaultInjectionOverWholeRuns(t *testing.T) {
	for name, build := range faultScenarios {
		t.Run(name, func(t *testing.T) {
			k, args := build(t)
			k.wantCode(k.run(args...), term.ExitOK)
			total := len(k.fake.Calls())
			if total < 10 {
				t.Fatalf("a passing run made only %d calls", total)
			}
			hostOnly := callIndex(k.fake.Calls(), guestDropDir) >= 0
			if !hostOnly && k.count(" redact ") != 0 {
				t.Fatal("a run that was given no secret was scrubbed")
			}
			judged := 0
			for at := 1; at <= total; at++ {
				if runWithFault(t, build, at) {
					judged++
				}
			}
			if hostOnly && judged < 5 {
				t.Fatalf("only %d faults fell between the delivery and the scrub", judged)
			}
		})
	}
}

// Two ends of a host-only run no single fault reaches: an interrupt, and a scrub that fails
// after the run has already failed, where both are told (E45).
func TestE45ScrubOnEveryEnd(t *testing.T) {
	build := faultScenarios["server-host-only"]
	needles := "cat > " + guestDropDir + "/needles"

	k, args := build(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	k.gw.remote = func(remote string) (execx.Result, bool) {
		if strings.Contains(remote, needles) {
			cancel()
		}
		return execx.Result{}, false
	}
	if code := k.runCtx(ctx, args...); code == term.ExitOK {
		t.Fatal("an interrupted run passed")
	}
	if !scrubbedLast(t, k, "interrupted") {
		t.Fatal("the interrupt came before the delivery")
	}

	k, args = build(t)
	k.wantCode(k.run(args...), term.ExitOK)
	at := callIndex(k.fake.Calls(), needles) + 1
	k, args = build(t)
	k.faultAt = at
	k.fake.OnFunc([]string{"bash"}, func(execx.Cmd) (execx.Result, error) {
		return execx.Result{ExitCode: 1}, nil
	})
	k.wantCode(k.run(args...), term.ExitFailure)
	for _, want := range []string{"injected fault", "a supplied secret survived redaction in "} {
		if !strings.Contains(k.err.String(), want) {
			t.Errorf("stderr does not say %q:\n%s", want, k.err.String())
		}
	}
	if n := k.count(" redact "); n != 1 {
		t.Errorf("a scrub that failed was tried %d times", n)
	}
}

// An interrupt that comes while the scrub runs does not stop it (E45).
func TestE45ScrubOutlivesAnInterrupt(t *testing.T) {
	k, args := faultScenarios["server-host-only"](t)
	ctx, interrupt := context.WithCancel(context.Background())
	defer interrupt()
	var scrub context.Context
	k.tweak = func(c *cli) {
		c.bound = func(parent context.Context, d time.Duration) (context.Context, context.CancelFunc) {
			bounded, cancel := context.WithTimeout(parent, d)
			if d == scrubLimit {
				scrub = bounded
			}
			return bounded, cancel
		}
	}
	steps := 0
	k.fake.OnFunc([]string{"bash"}, func(execx.Cmd) (execx.Result, error) {
		if scrub == nil {
			return execx.Result{}, nil
		}
		interrupt()
		steps++
		return execx.Result{}, scrub.Err()
	})
	k.runCtx(ctx, args...)
	if steps < 3 || strings.Contains(k.err.String(), "NOT safe to share") {
		t.Fatalf("the interrupt stopped the scrub after %d steps:\n%s", steps, k.err.String())
	}
}

// An interrupt does not stop the scrub, so it has a bound of its own; a scrub that ran into it
// says that the artefacts are not safe to share (E45).
func TestE45ScrubIsBounded(t *testing.T) {
	if scrubLimit != 600*time.Second {
		t.Errorf("the scrub's bound is %v, and E45 says 600 s", scrubLimit)
	}
	k, args := faultScenarios["server-host-only"](t)
	bounded := false
	k.tweak = func(c *cli) {
		c.bound = func(parent context.Context, d time.Duration) (context.Context, context.CancelFunc) {
			if d != scrubLimit {
				return context.WithTimeout(parent, d)
			}
			bounded = true
			return expiredBound(parent, d)
		}
	}
	k.fake.OnFunc([]string{"bash"}, func(execx.Cmd) (execx.Result, error) {
		if bounded {
			return execx.Result{}, context.DeadlineExceeded
		}
		return execx.Result{}, nil
	})
	k.wantCode(k.run(args...), term.ExitFailure)
	if !strings.Contains(k.err.String(), "(redact: context deadline exceeded); the run's artefacts are NOT safe to share") {
		t.Fatalf("a scrub past its bound is not told:\n%s", k.err.String())
	}
}

// runWithFault runs the scenario with its at'th command failing and judges how it ended. It
// reports whether the fault came after a secret was delivered and before the scrub.
func runWithFault(t *testing.T, build func(*testing.T) (*kit, []string), at int) bool {
	t.Helper()
	k, args := build(t)
	k.faultAt = at
	code := k.run(args...)
	if code != term.ExitOK && code != term.ExitFailure {
		t.Errorf("fault at call %d: exit %d", at, code)
	}
	if code == term.ExitFailure && !strings.Contains(k.err.String(), "ERROR: ") && !strings.Contains(k.out.String(), "verdict=") {
		t.Errorf("fault at call %d: exit 1 with no reason:\n%s", at, k.err.String())
	}
	calls := k.fake.Calls()
	booted := callIndex(calls, "--name vmtest-run-")
	if booted >= 0 && booted < at-1 && callIndex(calls[booted:], "undefine --nvram vmtest-run-") < 0 {
		t.Errorf("fault at call %d: the booted guest was never removed", at)
	}
	if strings.Contains(k.err.String(), "a supplied secret survived redaction") {
		return false // the scrub was tried and is itself what failed
	}
	return scrubbedLast(t, k, "fault at call "+strconv.Itoa(at))
}

// scrubbedLast checks that a run whose guest was given a secret redacted and verified its
// transcript once, after the guest was gone (E45). It is false for a run that delivered none.
func scrubbedLast(t *testing.T, k *kit, when string) bool {
	t.Helper()
	calls := k.fake.Calls()
	if callIndex(calls, "mkdir -p "+guestDropDir) < 0 {
		return false
	}
	redacts, verifies := k.count(" redact "), k.count(" verify ")
	if redacts != 2 || verifies != 1 {
		t.Errorf("%s: %d redactions and %d verifications of the transcript, want 2 and 1", when, redacts, verifies)
		return true
	}
	if callIndex(calls[callIndex(calls, " redact "):], "undefine --nvram vmtest-run-") >= 0 {
		t.Errorf("%s: the transcript was scrubbed before the guest was gone", when)
	}
	return true
}

// callIndex is the first call whose line contains sub, or -1.
func callIndex(calls []execx.Cmd, sub string) int {
	for i, c := range calls {
		if strings.Contains(c.Line(), sub) {
			return i
		}
	}
	return -1
}
