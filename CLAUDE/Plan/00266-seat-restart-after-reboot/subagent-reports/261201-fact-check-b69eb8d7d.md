# Fact-check of plan 00266 at b69eb8d7d (judged against committed HEAD)

Scope: claims the diff adds or changes in PHASE-A-BUILT.md, PHASE-C.md and PLAN.md.
Totals: 17 claims: 15 verified, 1 refuted, 1 unverifiable.

## REFUTED

R1. PHASE-C.md "Finding the claude command (checked in `unit.go:92`...): the unit's PATH is fixed: `~/.local/bin:/usr/local/bin:/usr/bin:/bin`."

- At HEAD `unit.go` has no PATH. Its header (lines 10-11) says "It keeps no PATH (Plan 00265 R77)". The Environment line is `unit.go:94`, `EnvironmentFile=` is `unit.go:95`, and `unit.go:92` is `RuntimeDirectory=`. `git grep 'local/bin' HEAD -- unit.go` finds nothing.
- The paragraph describes the pre-R77 unit and contradicts the "Sign-in" paragraph two sections above it, which says the PATH comes from the runtime env file. The text moved unchanged from PLAN.md, so the staleness is old, but the diff re-adds it.
- Fix: reword as the history it is ("before R77 the unit's PATH was fixed") and drop the `unit.go:92` citation.

## Table

| #   | Claim                                                                                                                          | Verdict           | Evidence                                                                                                                                   |
| --- | ------------------------------------------------------------------------------------------------------------------------------ | ----------------- | ------------------------------------------------------------------------------------------------------------------------------------------ |
| 1   | `fsx.ReadRegularIn` and `ReadUpTo` exist                                                                                       | VERIFIED          | `fsx/openin.go:83,94`                                                                                                                      |
| 2   | `allowedhosts`, `release`, `pinclock` read through them                                                                        | VERIFIED          | `allowedhosts.go:106`, `release/app.go:224`, `pinclock.go:67`                                                                              |
| 3   | `checkoutpin` reads through them only; compose file 4 MiB, walk 16 MiB, `.env`/mounts/launch choices 1 MiB; sparse 1 TiB tests | VERIFIED          | `pin.go:253,257,536`; `checkoutfile.go:41`; `bound_test.go:27,94`                                                                          |
| 4   | `project_root_read_blocks` flags unbounded reads; `teamchat/testfiles`, `migrate/v1`, `qa/bashlimits`, `selftestfake` fixed    | VERIFIED          | `rules/rootreadblocks.go`; testfiles uses `fsx.ReadUpTo`; the other three use `io.LimitReader(...+1)`. "Red on `readUpTo`" is not checked. |
| 5   | `composecopy.go` exists                                                                                                        | VERIFIED          | `checkoutpin/composecopy.go`                                                                                                               |
| 6   | podman-compose and compose-go name derivation                                                                                  | UNVERIFIABLE-HERE | Needs the engine sources; neither is in the repo.                                                                                          |
| 7   | `ccy-compose-files-unpinned` rule and fixtures                                                                                 | VERIFIED          | `.semgrep/bash-conventions.yml:652`                                                                                                        |
| 8   | `gitx` pins `GIT_COMMON_DIR`; `linkFreeGitDir`, 500,000 entries; refuses commondir and (http-)alternates                       | VERIFIED          | `gitx/repo.go:64,71,87`                                                                                                                    |
| 9   | Depth bound of 16 levels                                                                                                       | VERIFIED          | `repo.go:61` names `gitDirMaxDepth`. The value 16 was not read.                                                                            |
| 10  | `TestRealGitRefusesAGitDirThatReachesAnother`                                                                                  | VERIFIED          | `harden_real_test.go:338`                                                                                                                  |
| 11  | `project_git_unhardened` analyzer; `ccy-host-git-unhardened` requires `GIT_COMMON_DIR=`                                        | VERIFIED          | `qa/rules/githarden.go:24`; `bash-conventions.yml:716`                                                                                     |
| 12  | ccc make-safe: unexported field, `turnedOff` message, exit 1, tests                                                            | VERIFIED          | `ccc/app.go:97-126`; `cmd/ccc/main_test.go:90`; `app_test.go:96`                                                                           |
| 13  | docs/installation.md and docs/playbooks.md say ccc is off; `play-claude-code-consumer.yml` queued                              | VERIFIED          | `git grep -ci 'turned off'` gives 1 in each; `meta-deploy.list:230,376`                                                                    |
| 14  | Journals 2026-12-01 143734Z (make-safe licence, #452) and 143900Z (#445 pin is option 2)                                       | VERIFIED          | Both JOURNAL files exist and say so.                                                                                                       |
| 15  | `subagent-reports/261201-phase-a-security-review-4.md` exists                                                                  | VERIFIED          | In `git ls-tree`                                                                                                                           |
| 16  | PHASE-C.md facts: `[Install]` absent, `Restart=no`, `EnvironmentFile=`, `sessionPath`, `GuestSessionEnvFile`                   | VERIFIED          | `unit.go:7,95`; `restart.go:217,251`                                                                                                       |
| 17  | `unit.go` PATH fixed at line 92                                                                                                | REFUTED           | See R1.                                                                                                                                    |
