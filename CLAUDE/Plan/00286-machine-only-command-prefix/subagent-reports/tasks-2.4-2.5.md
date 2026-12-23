# Plan 00286 Task 2.5 and the clean-paste fix to Task 2.4 (branch p286-25)

Task 2.4 itself was done elsewhere (8d076477d, 791a94617 on ci/plan286-p2); the brief was
corrected mid-run, so this branch carries Task 2.5 and a fix to that Task 2.4 only.

## Branch

`p286-25`: origin/ci/plan286-p2, merged with origin/p286-wsi (Task 2.3, merged twice: d47819475,
then c26bf613a with its qa-changed suite fix), then Task 2.5 (f1de60e7a) and the clean-paste fix.
Conflicts resolved: PLAN.md ticks, `scripts/bash-limits.allowlist` (both renamed rows kept),
`scripts/test-qa-changed.bash` (both sides copied the class table; one kept). Every commit is
signed (gpgsig header present).

## Task 2.5: the BOTH splits under Q3 (a)

- Only `ccy-network-policy` had a lone human verb (`where`); the other 18 BOTH commands each
  have a person's whole use and keep their names (JOURNAL decision, 18:39Z).
- `ccy --network-policy-file` (F28, `src-go/internal/ccylaunch/networkpolicyfile.go`) prints
  `netpolicy.HostFile(HOME, cwd)`; the bash launcher refuses it (issue #478 self-call rule) and
  its help names it; `help.txt` and the harness goldens were re-recorded.
- The command is installed as `~/.local/bin/_ccy-network-policy` (`launch`, `refresh`; `where`
  removed), class MACHINE; the play removes the old name in the same run (both callers are
  deployed by it). Callers renamed: `lib/network-policy.bash`, the sessprobe process probe (an
  old-name session is still found by its `podman start --attach` child), difftest fakes,
  scenarios and goldens, `scripts/test-ccy-agent-choice.bash`, usage line, docs, changelog.
- ccy 3.125.0, container unchanged (nothing in the image changed). The refusal condition was
  reflowed so the launcher stays within its bash-limits record.

## Fix to Task 2.4: clean-paste

- `register-shortcut.py` found its slot only by `command == CP_BINARY`, so after the rename the
  play added a second Ctrl+Alt+V slot and left the old one pointing at a removed file. `find_slot`
  now also matches `CP_FORMER_BINARY`, which the play passes.
- The registrar writes through `dbus-run-session`, so the logged-in session keeps the old
  command until the next login: `~/.local/bin/clean-paste` stays one release as a forwarding
  shim, with a class-table row for Task 3.3.
- Proof: `tests/helpers/clean_paste/test_register_shortcut.py`; its `main()` test is red on the
  old registrar (a second slot `custom1` is added) and green on the fix.
- This fix must reach F44 before any host run of the Task 2.4 rename.

## Follow-up commits QA found

- 6289ac086: `lib/session-registry.bash` drops `--network-policy-file` (every launcher flag must
  have a replay decision); `internal/wsi` TestW14 fed its fake resolver the pre-rename
  `wsi-resolve-model:` prefix, a Task 2.3 miss that p286-wsi still carries.
- 7d7b393db: `internal/registry` dropFlags, the Go mirror of that list.

## QA

- `scripts/qa-command-class.bash`: COMMAND-CLASS-OK, 116 installs.
- `qa-changed.bash --base origin/ci/plan286-p2` over the whole merged line: every check and suite
  green except three that failed under host load and pass when run alone
  (`test-ccy-container-version-hook.bash` 211/0, `test-wsi-stop-grace.bash` 121/0), the two real
  misses fixed above, and the go gate, which hit its 30-minute limit in diff mode twice on the
  loaded host. In its place: `go test -count=1` of every changed package of the main module
  (17 packages, ccylaunch with difftest, registry, wsi, netpolicy, sessprobe, helpcheck) passes.
  `ansible-syntax` cannot run in a worktree with no vault password file (issue #215).
- qa-reviewer: PASS WITH NITS; its three findings (registrar docstring, a `main()` test, the
  PLAN.md 2.4 wording) are fixed.

## Branch agent-adb511b66d0525bb5-5a70d27c

Its tip dc8699aa1 is an ancestor of p286-25: its eight commits (9bc01d5ec Task 0.1, 3b4e23a54
Tasks 1.1-1.2, 807719b6c Tasks 2.1/3.1 rename, 5f1452cc8, 84e87cf4c, dc8699aa1 and two F44
merges) land with this branch; nothing on it is missing here.

## Faults met while dogfooding

- Edit-time Ansible lint fails in every worktree (no vault password file): issue #215, logged.
- `qa-changed` waited 20+ minutes on another worktree's lock; no fault, but slow.
