# Plan 00282, Phase 1 removal blockers: Tasks 1.1 and 1.4

Worktree: detached at F44 `8248c7a29`. Two signed commits (shas in the final reply).

## Owner's ruling

Recorded by `mkplan.bash --journal` (JOURNAL 2026-12-04, decision): the 4 Dec rulings ("V1
should be FULLY REMOVED"; bug fixes only on fedora-desktop until the extraction) are the owner
saying otherwise to Task 0.2's stop for the code and the removal play. They do not authorise
the purge: Task 0.3 still gates it. Quoted in PLAN.md under Task 1.1.

## Task 1.1 (built; host acceptance queued)

- `playbook-main.yml` imports `play-teamchat.yml` in place of `play-agent-bus.yml`, guarded by
  `when: teamchat_teams is defined or teamchat_owner_group is defined`. A host that declares
  neither skips the whole play, input checks included. A host that declares teams but no owner
  group is refused by the play's own input check, which names the group, before any change.
  Hosts that declare teamchat still need a clean committed `src-go` on the controller. That is
  the play's existing fail-fast and now applies to the main run.
- Test: `scripts/test-teamchat-play-jinja.bash` section 5 (gate `teamchat-play-jinja`):
  - it reads the main playbook's import of the play and the guard,
  - renders the `when` over four declarations,
  - runs the real play under it (become off) for the skip case and the refusal case.
    It passes on the change (66 passed). It fails on the old main playbook (`0 1 unguarded`) and
    on an unguarded import (`1 0 unguarded`).
- `ansible-playbook --syntax-check playbooks/playbook-main.yml` passes. This needed a scratch
  vault password file, because a worktree has none. That fault is already logged as #215 and
  #332. The edit-time lint hook reports the same missing file as "lint FAILED" on every play
  edit here, which is the same issue.
- `run.bash` 1.41.0 drops `RUN_BASH_AGENT_BUS_READ_ONLY_SUDOERS`. The headless test checks that
  the old name now declares nothing (44 passed). The headless docs and the changelog are
  updated to match.
- Queued: `playbooks/playbook-main.yml`, placed before the plan's triage entry. Its description
  says:
  - the v1 play no longer runs;
  - the v1 services and timers keep running the last-installed v1 software;
  - nothing stops, removes or purges anything of v1.
  - Caveat: `play-agent-bus.yml` is still in the tree, so `changed-plays` can still run it by
    path on a host whose ledger records it, until Task 4.3 deletes it.

## Task 1.4 (image half built; ccy 3.124.649, container 2.84.649)

- Dockerfile:
  - the builder stage no longer builds the zipapp or `pingbus-status-line`, and installs no
    Python;
  - the runtime stage makes no pingbus link;
  - the build fails if the context's `optional/agent-bus` still exists.
- `tasks/claude-yolo-image.yml` stages no v1 plugin or settings, and removes
  `/opt/claude-yolo/optional/agent-bus` from the build context.
- `image-source-paths` is regenerated. The git-hook image libs lose the `bundle.py` branch and
  skip the whole `optional/agent-bus/` tree.
- `ccy-start-claude` refuses a v1 mount launch, saying v1 is removed and naming the way on. This
  is tested red then green.
- The parity oracle keeps only the no-team launches. The host still passes
  `PINGBUS_MEMBERSHIP=off`, and the oracle is the only bash-parity proof of the supervisor wrap.
- The entrypoint guard covers `TEAMCHAT_*` only.
- Three test suites and the docs (`ccy.md`, `ContainerRules.md`, the changelog) are updated to
  match.
- Not done:
  - `claude-yolo`'s two `agent-bus-*` libs. They are the shared `--teams` plumbing over
    `ccy-teams internal`, so they go with Phase 3.
  - host `cc` and `cc-teams.bash`.
- Host effect: the queued main run deploys this change. After it, a ccy session launched or
  restored onto a v1 team is refused. The laptop has four v1 teams. The coordinator should
  confirm that this matches the owner's ruling before the run.

## Tasks 1.2 and 1.3: what next, and what each needs from a host

- **1.2 next.** The v2 Element/Lightning play is built. What remains is to:
  - queue `play-teamchat-element.yml`;
  - drop the `play-agent-bus-element.yml --tags agent-bus-lightning` entry.
    Host needs:
  - a host with a v2 Lightning or Element team, with `teamchat_element_teams` declared;
  - the owner to look at the screen: the CA is trusted in both clients, the new units run, and
    the old v1-named units are gone.
- **1.3 after.** The removal play is built and syntax-checked. Host needs:
  - two runs on the laptop, then `remove-v1-acceptance.bash`;
  - before that, each v1 team declared absent and removed. This is an owner action through the
    v1 play or `ccy-teams`; the removal play refuses while any v1 team exists.
  - the purge waits on Task 0.3.
  - issue #299 to be checked.

## QA

Targeted runs, all green:

- `test-teamchat-play-jinja.bash`: 66 passed, and red on both old variants.
- `test-run-bash-headless-localhost-yml.bash`: 44 passed.
- `test-ccy-agent-bus.bash`: 20 passed.
- `test-ccy-image-build-lock.bash`: 259 passed.
- `go test ./internal/ccystart ./cmd/ccy-start-claude`: ok.
- `qa-teamchat-separate`: ok.
- Syntax checks of the main playbook and `play-claude-yolo.yml`: ok, with a scratch vault file.

`test-ccy-container-version-hook.bash` hit my own 500 s timeout when run alone, at 178 passed
and 0 failed. qa-changed runs it as well.

`qa-changed.bash --base 8248c7a29` found three failures:

- docs: `architecture.md` still listed the v1 play as a core playbook. Fixed in the third
  commit.
- go-qa: ast-grep is pinned for amd64 only. This is the known arm64 failure, #426.
- ansible-syntax: exit 2, because a worktree has no vault password file (#215, #332).

The final reply gives the rest of the run.
