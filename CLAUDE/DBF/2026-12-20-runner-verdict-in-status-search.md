# Independent search: runner verdict written into the child's exit status

Class: a process runner writes its own verdict about a run (a process left over, a timeout, a
kill, a start failure, an interrupt) into the child's exit status. A caller then reads that
status with the child tool's own meaning, so the runner's failure can be taken as a
non-failure.

Searched tree: the fix-713 worktree (branch `fix-713-leftover-status`, at F44 `fe73ede51`),
first-party only. Kept out: `src-go/qa/rules/` and its testdata, `src-go/vendor/` (read only to
learn how the kit's `execx` encodes statuses), `.semgrep/`, `.claude/hooks-daemon/`,
`CLAUDE/Plan/Completed/` and `CLAUDE/Plan/Cancelled/`. No detector or linter was run.

Note on the originating instance: in this worktree, `runSemgrep` does not yet call
`semgrepreport.ExitError`. That call is on branch `fix-706-semgrep-errors` (checks.go:683 there),
where `ExitError` returns nil for code 1. The hazard exists in both versions (finding 2).

## Forms expected before searching

- A runner that sets `Code`, `code`, `status` or `rc` on its own decision (`res.Code = 1`,
  `status = 127`, `return 124`, `128 + signal`, a `TIMED_OUT = -1` sentinel).
- A caller that compares a status with a tool-specific value: `== 1` (grep no match, git
  "no", semgrep or eslint findings, pytest fail), `>= 2` (semgrep or grep "broke"), `== 2`
  (fwupd nothing to do), `124`/`137` (`timeout`), `> 128` (shell signal).
- In-band sentinels that share a value with a real status (-1 for both a timeout and SIGHUP).
- A runner that records a verdict *beside* the status (`Leftover`, `TimedOut`, `ErrWaitDelay`)
  and a caller that drops it. This is a sibling class and is listed separately.
- Bash: `timeout` statuses, `|| rc=$?` followed by `-eq N` or `-gt 1`, and wrapper functions
  that return their own codes. Python: `TimeoutExpired` handlers that return a code, and
  synthesised `returncode` values.

## Findings

T = text search, R = reading. "Hazard" means a pass or non-failure can result.

### In class, the hazard is present

1. `src-go/qa/changed/run.go:607-610` (`runCmd`): `Leftover && Code == 0` becomes `Code = 1`,
   and a note is appended to Stdout. This is the originating encoding. Found by T and R.
   Hazard: yes, through finding 2.
2. `src-go/qa/changed/checks.go:676-682` (`runSemgrep`): the 1 that runCmd wrote is below
   `semgrepAbnormal` (2), so the run goes on to `semgrepFindings`, which passes on a clean
   report. On fix-706, `semgrepreport.ExitError(1, …)` reads 1 as "findings" and returns nil,
   with the same pass. Found by T and R. Hazard: yes (confirmed).
3. `src-go/internal/metadeploy/batch.go:93-112` (`exec`): the kit's runner reports a leftover
   process as `exec.ErrWaitDelay`. `exec` writes that as `status = 0`, and `verdict()` records
   it as `PASS`. The comment says this is deliberate ("finished, and its output complete"). The
   runner's leftover verdict becomes a pass status. Found by R. Hazard: yes. Unsure whether
   the owner means it.

### In class, the failure survives but the runner's verdict is read as the tool's meaning

04. `src-go/qa/changed/ahead.go:36-50` (`emptyDiffError`): a leftover 1 from
    `git rev-parse --verify --quiet` is read as "the ref does not exist", and that line is
    skipped. A leftover 1 from `merge-base --is-ancestor` is read as "not an ancestor". Working
    through the cases, neither turns a refusal into a pass, but the reason given is wrong.
    Found by R.
05. `src-go/qa/changed/collect.go:56-64` (`forkBase`): a leftover 1 has empty stderr, because the
    note goes to Stdout, so it matches git's "no common commit" branch exactly. The run still
    errors, with the wrong cause. Found by T and R.
06. `src-go/qa/changed/checks.go:600-604` (`runEslint` → `js.Findings`, `src-go/qa/js/eslint.go:111-126`):
    1 is ESLint's "findings". The run fails only because the appended note breaks the JSON
    decode. A false pass is avoided by accident. Found by R.
07. `src-go/qa/changed/checks.go:149-155` and `:531-546` (`exec`, `eachFile`) feeding
    `run.go:332-347` (`timed`): a leftover 1 is reported as the gate's own "failed" (findings),
    or as a `bash -n` / `node --check` failure, never as "cannot run". The failure is kept and
    attributed wrongly. Found by R.
08. `src-go/qa/changed/suites.go:103-112` (`closureDirs`) and `collect.go:24-31` (`git`): a
    nonzero status is an error, but the reason printed is Stderr, which is empty. The leftover
    note sits in Stdout. The failure is kept and the reason lost. Found by R.
09. `src-go/qa/changed/checks.go:679`: `proc` gives `Code -1` for a signal kill, and for an
    interrupt with no deadline (`TimedOut` false). -1 is below `semgrepAbnormal`, so it is
    judged as a semgrep report. What saves it is a missing or undecodable report. Found by T
    and R. Unsure whether this is reachable.
10. `src-go/qa/ghscopes/scan.go:169`, `src-go/qa/readywait/scan.go:208`,
    `src-go/qa/sttrules/scan.go:77`: the same `Code >= 2` reading treats -1 as a judged semgrep
    run. The empty-stdout or JSON check saves each one. Their `runTool` wrappers already refuse
    `TimedOut` and `Leftover`. Found by T and R. Low.
11. `src-go/internal/pingbus/statusline/statusline.go:39, 284-299`: the runner's sentinel
    `timedOut = -1` collides with `-int(exitErr.Signal)` for SIGHUP (-1). A command killed by
    SIGHUP is shown as "timed out after 10 s". Display only. Found by R.
12. `helpers/pingbus/statusline.py:85, 247-253, 525-527`: `TIMED_OUT = -1` collides with
    Python's `returncode == -1` (SIGHUP). This is the same defect as 11, in the Python twin.
    Found by T and R.
13. `src-go/internal/vmtest/guest.go:113-131` (`statusOf` returns 124 when the bound is hit),
    `steps.go:126-129` (session wait not finished → 124), `consumer.go:26/145-160` (harness ended
    → `endedStatus = 1`): these runner verdicts become the provisioning rc. `run.go:297-301`
    writes `RUN-BASH-EXIT <rc>`, and `helpers/vmtest/transcript.py:157-162` judges it as a
    product FAIL, "run.bash exit N: provisioning failed in the guest", when it should be a
    harness error. Also `member.go:487-495`: a remote command that exits 124 by itself is
    reported as "did not finish within …". Fails, mislabelled. Found by R.
14. `src-go/internal/vmtest/guest.go:116-131`: a signal kill reaches the transcript as
    `RUN-BASH-EXIT -1`. `transcript.py:34/114-118` (`(\d+)`) rejects it with a TranscriptError,
    so the result is an error and fail-safe. Found by R.

### In class in form, read consistently (no hazard found)

15. Kit `execx` Foreground/Start encode a signal as `128 + n` (vendored `foreground.go:111-114`,
    `start.go:77-79`). Every reader treats `> 128` as "stopped": `internal/consumer/app.go:693,796`,
    `internal/setuprclone/app.go:452-454`, `run.bash:2023,2039`. Found by T and R.
16. `scripts/lib/go-tool.bash:44-74` returns 2 for its own failures (no go, no cache, no
    build). The callers' gates read 2 as "cannot run". `.claude/hooks/handlers/session_start/plan_drift.py:62-67`
    (`EXIT_DRIFT = 1`) does not collide with it. Found by R.
17. `src-go/qa/cmd/qa-lock/main.go:150-163` encodes a start failure or a signal as 2 and an
    interrupt as 130, and `qa/all/gate.go:203-215` reads 2 as "cannot run". That is consistent.
    It drops `res.Leftover`, though (see the sibling list). Found by T and R.
18. `files/var/local/claude-yolo/lib/ssh-handling.bash:753-767` (`timeout` 124/137),
    `files/home/.local/bin/_wsi-claude-process:146-153` (124),
    `files/var/local/claude-yolo/lib/agent-bus-membership.bash:113-123` (124): a child's own
    124 or 137 would be misnamed as a timeout. Failure is kept (the membership one only logs).
    Found by T.
19. `src-go/internal/metadeploy/batch.go:95-105`: 127 for a start failure and 128+n for a signal
    both reach `verdict()` as FAIL. Neither can equal the acceptance UNSET status 2. Found by R.

### Sibling class (runner verdict kept beside the status, then dropped)

`proc.Result.Leftover` is documented with "A caller treats it as a failure". These callers never
read it, so a zero status with a leftover process passes. The status was not encoded, so these
are outside the class as stated. Found by T (`grep -c Leftover` = 0 beside a `Runner.Run`).
Each was checked only for whether it reads `Leftover`; how each one is used was not traced.

- `src-go/qa/godeps/run.go:330-350` (govulncheck: a leftover with code 0 prints `GO-VULN-OK`) and `:171`
- `src-go/qa/cmd/qa-lock/main.go:150-163` (returns go-qa's 0)
- `src-go/qa/ccyversionbase/base.go:295`, `src-go/qa/cmd/qa-hooks-path/main.go`,
  `src-go/qa/branchhygiene/run.go`, `src-go/qa/privatenames/main.go`,
  `src-go/qa/untrackedaudit/gitwork.go:33` (checks TimedOut only), `src-go/qa/bashlimits/gitrun.go`,
  `src-go/qa/internal/qaverdict/qaverdict.go`, `src-go/qa/internal/qalock/qalock.go`,
  `src-go/qa/hiddenbindings/run.go`, `src-go/qa/branchdelete/run.go` (TimedOut only)
- `git ls-files` callers in `src-go/qa/cmd/qa-ansible`, `qa-deployed-drift`, `qa-extracted-trees`,
  `qa-nokill-containerwatch`, `qa-seat-text` and `qa-teamchat-separate` (`main.go`)

Also adjacent: `src-go/internal/engine/engine.go:321` (`SELinuxMode`) discards podman info's
status and reads the text. That is a discarded status, not a runner verdict.

### Checked and clean

The `runTool` wrappers in ghscopes, readywait, sttrules and patterns, together with the
semgrep self-test that runs through them (`internal/semgrepreport/selftest.go`). Also:
`ciscope.git`, `qa/all/gate.go`, hookhandlers, helpertests, plantests, vmtestmanifest,
pushgate, unsigned, discovery, toolchain and plandrift. These refuse `TimedOut` and `Leftover`
before they read the code. Python timeout handlers turn a timeout into an error, never into a
code: host_health, play_ledger, pingbus/forge, agent_bus_lxc/derive, plan_drift and
claude-supervise. `internal/registry/restore.go:553` (88 does not collide). The fwupd `rc 2`
in `imports/play-basic-configs.yml:1061-1072` and `files/usr/local/bin/shutdown-with-update:157-163`
is the tool's own meaning, with no runner in between. `run.bash:1958-2011`.

## What each technique contributed

- Text search found, and reading could not have scaled to: the full list of `.Code`/`returncode`/`rc`
  comparisons against values other than 0 across Go, bash, Python and Ansible; the `>= 2`
  sites (9, 10); the `Leftover` absence census (sibling list); the bash `timeout` sites (18).
- Reading found, and text search could not have: that runCmd's 1 reaches git probes as "no
  such ref" or "no merge base" (4, 5); that the appended Stdout note is what saves eslint (6)
  and what hides the reason (8); the metadeploy `ErrWaitDelay` → 0 → PASS path (3), which has
  no code comparison to grep for; the SIGHUP/timeout sentinel collision (11, 12); the vmtest
  path from 124 to a product FAIL across Go and Python (13, 14).

## Searches run

- `grep -rnE '\.Code\b'` over `src-go/{qa,internal,cmd}` non-test, minus comparisons with 0
- `grep -rnE '(Code|ExitCode|Status|rc|exitCode)\s*(=|\+=)'` for runner-side assignments
- `grep -rnE '(Code|code|status|rc)\s*(>=|>|<=|<)\s*N'` for ordered comparisons
- `grep -rn 'Leftover\|TimedOut'` and `Runner.Run(` per file, to build the census of who reads the flags
- `grep -n 'Code\|ExitCode\|Signal'` in the vendored kit `execx` (how it encodes signals, waits, starts)
- Over tracked bash, Python, YAML and `bin/` scripts: `(rc|status|code|ret|exit_code|$?) (-eq|==|-ne|!=|-ge|-gt|>) (1|2|124|125|126|127|128|137|143|130)`
- Python: `CompletedProcess(|returncode =|TimeoutExpired|return (124|127|-1)`, and tuple returns of codes
- Read in full: all runCmd callers in `qa/changed`, `proc.go`, `execx.go` Run, the vmtest
  status path into `transcript.py`, both statusline implementations, metadeploy `exec`/`verdict`,
  `go-tool.bash`, `run.bash` optional-play status handling
