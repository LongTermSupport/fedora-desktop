# Plan 00270: plan restart, Task 1.1 and Task 1.2's clock edge

Worked in a detached worktree at F44 8248c7a29. No branch, no push.

## Commits, in order

| Commit    | What                                                                                                                                                               |
| --------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| 2a9470944 | Plan up to date: Q1 applied, repository names, go-qa-ci a QA library only, Q3 collisions marked, the owner's restart rule, two journal entries, status In Progress |
| 46d2a3f3a | Task 1.1: `project_repo_boundary`, its fixture, the group table and the 45-edge ratchet; GoProjectRules.md entry; rule count 85                                    |
| bbc622629 | Task 1.2: the clock moves to `internal/clock` (kit); three ratchet rows removed; ccy 3.124.648, container 2.84.648                                                 |
| 2a968995a | Task 1.2: the two `cmd/` importers of the clock (left out of bbc622629's staging; bbc622629 alone does not build, push the pair together)                          |

## Task 1.1: red, then the ratchet

The driver as `go vet -vettool -project_repo_boundary` over src-go, untagged and with
`busfailpoints`, `ccyteamstest`, `difftest` and `tuwunel`, with the ratchet emptied: 105 findings
in 88 files, 45 distinct edges, no package without a row. Kept (untracked, not committed) in
`untracked/scratch/red-270p1.txt` of the worktree. The defect lines:

```
internal/stdinread/stdinread.go:24:2: internal/stdinread (kit) imports internal/teamchat/clock (teamchat), against the repository order kit <- teamchat <- ccy <- stays (project_repo_boundary): ...
internal/leakcheck/leakcheck.go:28:2: internal/leakcheck (kit) imports internal/teamchat/clock (teamchat), against the repository order ...
internal/ui/lines_pipe_test.go:14:2: internal/ui (kit) imports internal/teamchat/clock (teamchat), against the repository order ...
```

With the ratchet in place the same run is clean on every tag. Groups: INVENTORY.md's table, plus
the units added since it was written: `checkout-gate`/`checkoutgate`, `git-prompt-git`/`promptgit`,
`meta-deploy`/`metadeploy`, `helpcheck` (stays); `teamchat-loadgen` (teamchat);
`teamchat-lightning`, `boottime`, `checkoutpin` (ccy); and `teamchat/installplay` as stays (its
own row, as INVENTORY.md says it stays).

After the clock move the rule caught one more edge the Task 1.1 sweep could not see: the clock's
own test imported teamchat (`lock`, `matrix`, `homefs`, `paths`). That test and the two seam
assertions moved unchanged into `teamchat/member/lock/clock_ext_test.go`.

## QA

- `go build ./...` both modules: pass.
- `go test -race`: `qa/rules` whole (pass, 436 s); every package the move touched (pass; the one
  "FAIL" is `teamchat/matrix/tuwunelhs` untagged, `[setup failed]` because every file carries the
  `tuwunel` tag, which `go test` of an all-tagged package always reports; not this change).
- golangci-lint: `qa/rules`, every touched package, `tuwunelhs` with `--build-tags tuwunel`: 0 issues.
- `./scripts/qa-changed.bash --base 8248c7a29`: **not run**. It routed the diff (the ccy
  suites, ready-wait, the Go gate) and then waited on the QA lock held by another worktree's
  qa-changed for over 10 minutes; stopped per the brief, so CI is the verdict. The go-qa gate's
  known arm64 failure (fedora-desktop#426) was therefore not reached here.

## Edges left, in the order I would cut them

1. `internal/procend` (kit) test → `internal/teamchat/reexec`: move the re-exec test helper to kit
   (or a kit test helper beside `testchild`). Small.
2. `internal/teamchat/admin` test → `internal/teams/seatadd` (teamchat on ccy, a contract test):
   the contract test moves to the ccy side, which may import teamchat.
3. `internal/teamchat/member/guest` → `internal/teams/seatchoice` and `internal/transcript`
   (production code, teamchat on ccy). **Needs a decision**: either `transcript` (a leaf, no
   deps) and the part of `seatchoice` guest uses go down to kit or teamchat, or guest's handle
   derivation moves to ccy. Owner or coordinator call, because it decides what teamchat's guest
   may know about ccy's sessions.
4. `internal/teams/declwrite` (ccy) → `internal/hostvars` (stays): ccy-teams' v2 declaration
   writer edits Ansible host_vars. **Needs a decision**: the writer stays in fedora-desktop
   (as the provisioner hook's side), or hostvars' generic YAML block editing moves to kit.
5. The 37 v1 edges (Task 1.5): `teams` and 22 subpackages on `agentbus`/`declare`/`bus/seat`/
   `pingbus/pyjson`, `lightning` on `bus/seat`/`bus/pycompat`. Big; Q4 already decides the
   direction (v1 stays here), so no new question, but it is the bulk of the work.

Also still in Task 1.2, not imports (the rule cannot see them): `systemd` and `sudo` split, the
provisioner hook for `main.RootDir`, `matrixclients`/`compactfloor`/`hostcheckout` config, the
checkout-reading tests.

## Tooling faults met (Dogfood; not filed, coordinator to log)

- `lint_on_edit` runs `go vet` on `analysistest` fixtures under `qa/rules/testdata/<rule>/src/fix`
  as if they were module packages, and denies every write ("package fix/... is not in std"). A
  false R-LINT-FAILURE on every new rule fixture.
- `mkplan.bash --journal` prints "wrote a action entry" (article).
- The Bash secret guard denied a fixture-writing heredoc batch as "scan stopped before it
  finished"; worked round with the Write tool (the intended route anyway).
