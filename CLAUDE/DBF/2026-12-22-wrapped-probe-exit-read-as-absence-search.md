# Independent search: a wrapped probe's exit read as absence (#719 part 2)

The `defence-before-fix:independent-searcher` agent ran this search on 2026-12-22, against F44
c805b4dca, before any rule for the class existed. The agent could not write this file itself:
its agent type has no Write tool, and the hook R-ANSIBLE-DIRECT-SYSTEM-CHANGE refused its Bash
heredoc because the text names tools. Its final reply was saved by the daemon, and the
coordinator copied it here unchanged in content, the agent's notes on that refusal excepted.

**Class searched.** In first-party Go (`src-go/`, excluding `src-go/vendor/` and test fixtures),
a probe whose answer is read from its exit status alone, where a non-zero status is taken as the
negative answer ("absent", "not installed", "not running", "skipping"), although the command that
carries the probe can fail for its own reasons with the same status.

**Finding count: 8**, plus about 20 near-misses judged outside the class.

## Independence

- **Rules directory:** the agent did not open `src-go/qa/rules/`, `.semgrep/` or any file under
  `CLAUDE/DBF/`. One absence-word grep over `qa/` did not exclude `qa/rules`, so it printed single
  lines from `qa/rules/foldabsence.go` and `qa/rules/tmuxgone.go`. The agent did not open or use
  them.
- **Scratch file:** the agent wrote one scratch file under `untracked/` and deleted it.

## Findings, all under `src-go/`

1. `internal/sysupdate/sysupdate.go:235-238`, `userTool`, high confidence. The probe is
   `command -v` through `sudo -u -H bash -lc`. Any non-zero prints "not installed, skipping".
   Sudo's own exit 1 and a failing login profile land there too. This is the originating instance.
2. `internal/ftpcamera/teardown.go:105-110`, `firewallHas`, high confidence. The probe is
   `firewall-cmd --query-*` through `sudo -n`. Exit 1 other than the password case means "absent",
   so `closeFirewall` skips the `--remove-*` step. A sudo refusal or command-not-found also exits
   1, so teardown can leave the ftp service or passive ports open and report success.
3. `internal/sysupdate/sysupdate.go:250-263`, `akmodsBuilding`, unsure. The probe is `pgrep`, and
   any non-zero reads as "no build running". Exits 2 and 3 are also non-zero. A unit-state check
   follows, which softens it.
4. `internal/ftpcamera/remote.go:110-116`, `findMount`, unsure. The probe is `findmnt`, and exit 1
   reads as "no mount". Exit 1 is findmnt's generic failure code. The harm is a misleading hint.
5. `internal/rclonerc/mounts.go:30-33`, `Mounts`, unsure. The probe is `findmnt`, and exit 1 with
   empty stdout returns "no mounts". A findmnt failure also gives exit 1 with empty stdout.
6. `internal/lightning/watch/tripwire.go:545-554`, unsure. The probe is `flatpak info <app>.Debug`.
   Any error other than "cannot run" prints "not installed, so the backtrace has no symbols". This
   is a bare `err != nil`, not an exit-code check. It only changes the wording in a crash evidence
   file.
7. `qa/changed/ahead.go:36-42`, unsure. The probe is `git rev-parse --verify --quiet`. Any non-zero
   (1 for missing, 128 for fatal) is read as "line absent on origin" and skipped.
8. `qa/privatenames/publicrepos.go:108-118`, unsure. The probe is `git remote get-url origin`. Any
   non-zero (2 or 128) leaves the owner empty, so the public-names refresh is skipped and the gate
   runs on a stale list.

## Near-misses judged outside the class

- **`exec.LookPath` sites:** those passing a bare program name are not in the class.
- **Exact-code probes:** `getent` exit 2, `podman exists` exit 1, `test -r` over ssh exit 1, the
  `git rev-parse` and `merge-base` probes with an exact code and empty output, and `fwupdmgr` and
  `dnf needs-restarting` are matched exactly.
- **Text-guarded probes:** tmux (`goneAnswer`), `chatclientinfo`, `nvidiastatus` `rpm -q`, and the
  `engine` image inspect also require a stderr phrase.
- **Reported as a failure:** `findmnt --target`, the `reclaim` "skipping" with the error text, and
  `wsitoken` exit 1 (JSON validated afterwards) report a failure, not absence.
- **Vendored:** the kit's `UnitActive` and `UnitState` read any `ExitError` as inactive. Several
  first-party callers depend on that, but the code is vendored, so it is not counted.

## Technique comparison

- **Text search only:** the qa-module sites (7, and the `.Code` comparisons) and the `findmnt`
  constants (4, 5) turned up from scanning every `ExitedNonZero` and `.Code` comparison.
- **Reading only:**
  - Site 2: the carrier is hidden behind `rootCapture`, so the vendored `sudo` wrapper had to be
    read to see that it shares exit 1.
  - Site 6: the fold is a bare `err != nil`.
  - Site 8: the fold is `err == nil && Code == 0`, with no absence word nearby.
  - The vendored `UnitActive` fold also needed the dependency to be read.
- **Saturation:** after the call-site sweep of every runner, `Capture` and `Sudo.*` caller, the last
  several packages read produced nothing new.
