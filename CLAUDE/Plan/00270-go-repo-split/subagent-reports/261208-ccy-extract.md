# Plan 00270 Task 4.1: the ccy import is on lts-agentic-ccy `ci/extract`

For lts-agentic-ccy's own seat, which takes it from here (import rewrite, go.mod, fixes:
handoff [261207-phase4-handoff.md](261207-phase4-handoff.md), "Next, in order", steps 2 to 7).

## Result

- **Source commit:** fedora-desktop `d7c487b7011d6493f1e593d44e302c006373a2cb` (origin/F44 at
  the run).
- **Import commit:** `266d423eea82728cb20e8e3fbc526254e371aaa0`, SSH signed, one commit on top of
  lts-agentic-ccy `main` `8d65715` (the `release-signers` commit). Message: "Import the ccy code
  from fedora-desktop d7c487b70…".
- **Branch:** `ci/extract` on lts-agentic-ccy, pushed over SSH. It did not exist before; nothing
  was pushed to `main`, and nothing was force-pushed.
- **Counts:** 72 units (table.go's `groupCcy` rows plus the dormant `groupStaysV1` group:
  `cmd/pingbus-status-line`, `internal/agentbus`, `internal/bus`, `internal/declare`,
  `internal/marker`, `internal/pingbus`), 2257 files, 253603 lines added. Git tree
  `cbfb0847bc8758b0d10a0921f463c8a90cf6a730`.
- **Left out:** `files/opt/claude-yolo/optional/teamchat`, as designed.

## Checks (all passed; nothing refused)

- `extract.bash ccy <sha> --check` first: exit 0, the same tree hash and counts.
- Imports: 1453 quoted fedora-desktop import paths, each carried or allowed.
- Private-names scan: 2257 files against the term list, 0 findings.
- gitleaks over the unpacked tree, no configuration: no leaks.

## Import map

[261208-ccy-import-map.txt](261208-ccy-import-map.txt): 91 rows, one `OLD=NEW` per line for
`go-import-rewrite --map`. Every row maps a `fedora-desktop/src-go/...` path to an
`lts-agentic-ccy/...` or kit path; nothing install-specific. **Not in it:** the 24 teamchat API
packages. Teamchat now has tags `v0.1.0` to `v0.1.4`, so the rewrite seat can add those rows from
teamchat's published layout.

## Faults

- `_extract-steps.inc.bash` line 571 prints "not mapped yet: the 24 teamchat API packages, mapped
  once teamchat v0.1.0 fixes their layout". Teamchat `v0.1.0` to `v0.1.4` exist, so the text is
  stale and the map is still short of those rows. Either extract.bash should map them from the
  pinned teamchat release, or the line should say which step adds them. Not fixed here (out of
  this task's scope); for the coordinator to log.
- The run banner prints "(sudo, if needed, was primed before this log opened)" for a run that
  needs no sudo (`plan_mode deploy` in `_planlib.inc.bash`). Misleading but harmless.
- **Flaky commit hook:** the first `git commit` of this report failed in the commit-msg hook's
  private-names scan with only `ERROR: teamchat status exited 4`. Run by hand straight after,
  `teamchat status` exited 0, and a retry of the commit passed. The scan
  (`src-go/qa/privatenames/main.go`) treats any exit other than 0 or 69 as fatal, and the
  message gives neither teamchat's stderr nor what exit 4 means. Fix: print teamchat's stderr,
  and find out what fails for a moment (exit 4) in a member session. Not fixed here.
- In the fresh clone, `git log --format=%G?` shows `N` and "gpg.ssh.allowedSignersFile needs to
  be configured" because the clone does not point git at its own `release-signers`. The commit
  does carry an SSH signature. Low priority; worth a line in the ccy repo's setup docs.
