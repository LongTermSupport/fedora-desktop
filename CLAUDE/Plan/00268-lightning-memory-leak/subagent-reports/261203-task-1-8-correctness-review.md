# Task 1.8 correctness review (f08302e80..c4b768dae)

Review only; nothing edited. `go test -p 2 ./internal/lightning/... ./internal/systemd/` and
`python3 -m unittest tests.helpers.agent_bus.test_element` both pass. Most severe first.

## 1. A trip's or an armed tripwire's error is swallowed as "process gone" (fail-fast breach)

`src-go/internal/lightning/watch/watch.go:182` (`case gone(err): continue`), fed by
`watch.go:240` and everything `tripwire()` returns (`tripwire.go:254` on).

`gone()` is `errors.Is(err, fs.ErrNotExist) || errors.Is(err, ESRCH)`, and `errors.Is` walks
`errors.Join` trees. So:

- **Silent un-arming.** `keepLimits`/`tripped` read `memory.high`, `memory.max`,
  `memory.current`, `memory.events` through `readRegular` on `/sys/fs/cgroup`. If the scope
  folder from `/proc/<pid>/cgroup` is not found under the Cgroup FS (a cgroup namespace, a
  wrong root, a path mismatch), every look returns ENOENT, Tick `continue`s, and the armed
  tripwire is never set and never reported. The instance then runs to the kernel's cap kill
  with no capture, which is exactly what the feature exists to prevent.
- **Hidden capture failures.** On a trip, `errors.Join(captureErr, stopErr, endErr, coreErr, noteErr)` is returned. If any one part failed with ENOENT (the log gone, so `logTail` fails;
  the process ending mid-capture, so `fds`/`status` fail), the whole joined error counts as
  gone. Tick drops every other failure with it, notify-send's and a failed SIGKILL's included.
  W17 says "the failure is the look's error after it". Also, `w.seen` loses the entry, because
  it is not added to `alive`.
- Test gap: W17's failing part is a named pipe (`tripwire_test.go:452`), which is not
  ENOENT, so this path is never tested.

Fix: only /proc reads of the process itself may mean gone. Wrap cgroup and capture errors so
that `gone` does not match them (e.g. `fmt.Errorf("...: %v", err)`, or a `tripError` type
that Tick checks before `gone`). Once `in.tripped` is true, always surface the error. Add a
test with an ENOENT cgroup file and one with an ENOENT capture part.

## 2. coredump(): one 30 s context covers 60 one-second asks; the debug check then lies

`tripwire.go:545-575`. `ctx, cancel := context.WithTimeout(ctx, toolBound)` (30 s) covers the
whole `coredumpSteps` (60) loop of `w.Pause()` (1 s each), and the `flatpak info` after it.

- After about 30 s, every `coredumpctl` call fails at once with a deadline error. The loop
  burns the remaining steps without waiting for anything real, so the effective window is
  about 30 s, not 60. Compressing a 3-4 GB core through systemd-coredump can easily take
  longer than that.
- `flatpak info` then runs on the expired context, fails, and lands in `case err != nil`.
  coredump.txt then says "debug extension ... not installed, so the backtrace has no symbols",
  which is false.
- Any coredumpctl failure (permissions, a journal error) is written as "no entry found", and
  `coredump()` returns only `writePart`'s error, so those failures never reach the look's
  error.
- The fakes ignore ctx, so `TestW19*` cannot see this.

Fix: give each Run its own `context.WithTimeout(parent, toolBound)`. Treat only coredumpctl's
"no match" exit (code 1) as "not yet", and return any other error. Run `flatpak info` on a
fresh bounded context. Test with a fake that honours ctx deadlines, or count calls against a
fake clock.

## 3. `coredumpctl info <pid>` can return an older process's core

`tripwire.go:548`. Matching by PID alone selects every journal coredump with that PID, and
the journal keeps them across boots. A desktop app's pid after a boot is often close to a
previous boot's. The first ask can succeed on a stale entry, the loop breaks, and
coredump.txt records the wrong core (W19). Fix: add `--since=@<trip unix time>` (or match
`_BOOT_ID` too), and check that the entry's timestamp is after the SIGABRT.

## 4. A watch restart after a trip error re-trips the same process; W21's test misses this

`TestW21AnInstanceIsTrippedOnce` (`tripwire_test.go:614`) calls `Tick` twice on the same
`Watcher`. In production a failed look ends the loop (`lightning.go:288`, exit 1), and systemd
restarts the service with an empty `seen` map. A process that outlived SIGKILL, or any trip
whose error left the process alive over the line, is captured again (a new folder) and
signalled again on every restart. So W21 holds only within one process lifetime, and the test
does not exercise the path production takes. Fix: persist the trip (for example, scan
`lightning-tripwire-*-<pid>` folders and check `summary.txt`'s start time, as W10 does for
the record). Or document W21 as per-run, and test it through `App.watch` with a restart.

## 5. keepLimits read-back may race systemd's cgroup realisation (PLAUSIBLE)

`tripwire.go:204-221`. systemd applies `set-property` cgroup attributes through its cgroup
realise queue, which can be dispatched after the D-Bus reply. Reading `memory.high` and
`memory.max` right after `systemctl` returns may still show the old values. That gives "limits
do not hold", exit 1 and a restart, which then passes. This is a spurious failure, not a lost
one, but it can flap at every arming. Fix: re-read for a few `Pause()` steps before failing.
Confirm on the laptop together with the owed `--runtime` proof.

## 6. Disarming leaves the old limits on a running instance

`lightning.go:532` (`disarm`) and `tripwire.go:152` (no file means do nothing). Removing
`lightning_tripwire`, or `lightning_diagnostics` (which stops the watch service), deletes the
file only. The running scope keeps the runtime `MemoryHigh=<trip>`, so the kernel throttles it
at the old line with no capture. `MemoryMax=<max>` also replaces the cap drop-in's value until
the instance exits. Neither L20, W14 nor localhost.yml.dist says so. Fix: document "takes full
effect at the instance's next start". Or, when the file is absent but `memory.high` is not
`max`, set `MemoryHigh=infinity` and `MemoryMax=<cap>` back (this needs the cap value).

## 7. memory.events `high` is cumulative, so a raised trip line can trip at once

`tripwire.go:249` (`high > 0`). The count covers the scope's whole life. Suppose the
instance was throttled at an earlier, lower MemoryHigh, for example while the watch was down
or before an owner raised `trip` from 3G to 4G. Its first look under the new line then trips
at once, below the line. Fix: record the `high` count when the limits are (re)set, and trip
on an increase over that baseline.

## 8. Go and Python refuse in a different key order

`helpers/agent_bus/element.py:158-161` checks `lightning_tripwire` before
`lightning_look_from`; `src-go/internal/lightning/entries.go:147-155` checks look_from first.
An entry bad in both is refused under different keys by the two checks, which claim parity
("element.py \_check_tripwire" / "parse_profiles"). Fix: call `_check_look_from` before
`_check_tripwire` in `_parse_one`, or reorder the Go. Add one parity case with both bad.

## 9. notify-send is unbounded, though the toolBound comment says it is bounded

`tripwire.go:49-51` names notify-send as bounded by `toolBound`. `tripwire.go:305` runs it on
the service's own context with no timeout, so a stuck notification daemon or D-Bus call blocks
the watch for ever. Fix: run it under `context.WithTimeout(ctx, toolBound)`.

## 10. A start-time mismatch at signal time is a hard failure, not "ended"

`pidfd.go:47`. Suppose the process is reaped and its pid reused between the trip and the
signal, or between `pidfd_open` and the stat read. `Signal` then returns a plain error.
`stop()` (`tripwire.go:468`) reports "SIGABRT failed"/"SIGKILL failed" as an error, whereas
`endState` treats the same mismatch as ended. This is unlikely, but the two disagree. Fix:
return a `fs.ErrNotExist`-wrapped error for the mismatch, or document why it must stay an
error.

## 11. tripwireOf: Lstat, then a following, blocking ReadFile

`tripwire.go:152-163`. `os.Lstat` checks for a regular file, then `os.ReadFile` opens the
path again. A link or fifo swapped in between is followed, or blocks the watch for ever (the
W13 hazard). `logTail` already does this correctly. Fix: open with `O_NOFOLLOW|O_NONBLOCK`,
`Stat` the open file, then read, as `logTail` does.

## 12. stop() cosmetics and a missed core lookup (nit)

`tripwire.go:478-486`. `dumped` is updated after the `ended` check. A process seen dumping
and ended in the same step is reported "ended after SIGABRT" without "its core dumped". Also,
when SIGKILL follows a dump that was seen (after `dumpSteps`), `aborted` is false, so no
coredumpctl lookup is made for the partial core that may exist.

## Checked, no defect found

- ParseSize and the Python regex agree (leading zero, K, numbers). The margin rule is the same
  in both.
- `human_to_bytes` is binary, as Go's M and G are.
- The play's assert runs after `element.py check`, so `item.lightning_tripwire.max` is
  defined and a string.
- The pidfd stat field index (22) is correct.
- `writePart` uses `openat(O_EXCL|O_NOFOLLOW)` in the held folder.
- `logTail` cuts the first partial line.
