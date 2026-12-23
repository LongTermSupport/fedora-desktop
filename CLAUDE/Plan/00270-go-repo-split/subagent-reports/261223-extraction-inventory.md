# Extraction inventory: agentic tooling, fedora-desktop at origin/F44 `8fd9c3801`

Read-only. Sizes are tracked text files on origin/F44 (`git grep -c ''`, summed per tree).

Plan drift: `origin/fix-a43-install-paths` adds journal entry `2026-12-22/162823Z-decision-d1fa6c.md`. It holds branch `p270-qa-retire` until Task 4.3, because F44 still has 41 files in the launcher trees (confirmed: 39 + 2). Otherwise that branch's PLAN.md is behind F44, not ahead.

## 1. Extracted vs still here

`src-go/extracted-trees.tsv` has 91 rows. 53 are deleted from disk (21 kit, the teamchat plugin, 31 ccy). **38 are still present: 751 files, 64179 lines.**

Extracted and consumed by pinned release:

- **go-kit** (21 leaf trees): deleted, rows only (tsv:12-32). Consumed as a vendored module.
- **teamchat**: deleted (`9cdb5b413`). Installed from `teamchat-release.pin`.
- **ccy commands**: claude-yolo, cc-project-dir, cc-claude, cc-token, ccy-sessions, ccy-teams, ccy-token-usable, ccy-network-policy, ccy-ssh-alias, failover and screen-watch.
  - Installed by `play-claude-yolo.yml:313-917` through `tasks/ccy-release-command.yml`.
  - Pin: `ccy_version: v0.1.69` (`ccy-release.pin:44`). Their Go trees are deleted.
- **podfreeze/lxcfreeze**: from the ccy release. `tasks/deploy-freeze.yml:36-41` imports `ccy-release-command.yml`, and the trees are deleted. Open: #763 (self-update leaves them behind a pin bump).
- **ccy gate `qa/lxcattach`** and its cmd: deleted. The gate runs ccy's release command (PLAN.md:426-427).
- **md-viewer**: already its own repository (`play-md-viewer.yml:101`).

Still here, built or shipped from this checkout:

- **ccc**: built by `play-claude-code-consumer.yml:81-83` (`build-go-command.yml`). #736 is open. `origin/fix-736-ccc-release` is 5 commits ahead of F44 (`430d4c661` deletes the copy) and is not merged.
- **container-images**: built by `play-podman.yml:155` and `tasks/claude-yolo-image.yml:420`.
- **teamchat-lightning / agent-bus-lightning**: built by `play-teamchat-element.yml:274` and `play-agent-bus-element.yml:326`.
- **chat-client-info**: built by `play-claude-yolo.yml:537`. It imports the frozen `matrixclients`.
- **ccy QA gates**: `qa/nokill` and `qa-nokill-containerwatch` are present, along with `qa/ccyversionbase`.
- **Launcher file trees**: `files/var/local/claude-yolo/` (39 files, 17102 lines) and `files/var/local/claude-code/` (2, 509).
  - Neither is deployed (`.claude/rules/ccy-version-bump.md:9`).
  - Hooks, tests and gates still read them (Task 4.3).
- **`files/opt/claude-yolo/`** (16 files):
  - `optional/teamchat` is deleted (Unit A).
  - docs, skills and child-claude are dead copies (Unit O, #761).
  - `optional/agent-bus` (v1) waits for Plan 00282.
- **ccy docs**: `docs/ccy.md` (2696 lines), `docs/ccy-changelog.md` (8509), `docs/ccy-debug-mounts.md`. Task 4.1 lists `docs/ccy*.md` to move.
- **v1 bus helpers**: `helpers/{agent_bus,agent_bus_lxc,pingbus,containerwatch,ccy_failover_inputs}`, 46 files and 26607 lines, with tests of 152 files and 41699 lines.
  - Not extracted. Plan 00282 deletes the v1 ones (Task 4.2, `00282 PLAN.md:590-592`).
- **Host helpers**: `helpers/self_update` (10 files, 3459 lines), `play_ledger`, `play_lock`, `agents_slice`. These stay, and #681 lists them as unassigned.
- **Mail adapter**: UNCHECKED. I found none under `helpers/` or `src-go/`. The only match is the dormant file mailbox: `CLAUDE/AgentMailbox.md`, `scripts/agent-mailbox-watch.bash` and its test.

## 2. Is fedora-desktop cleaned up? No.

The 38 tsv rows still present, grouped by what holds each:

- **P1 (#736)**, deployed: `cmd/ccc`, `internal/ccc` (16 files, 2383 lines), `keyrelay`.
- **P2 / L**, deployed: `cmd/container-images`, `internal/containerimages` (27, 7423), `engine`, `playlock`.
  - `checkoutpin` (29, 5870) has no release; the owner's decision is open (PLAN.md:393-397).
- **P3**, deployed: the `cmd/*-lightning` commands, `internal/lightning` (20, 8676), `internal/bus` (183, 9921). Plan 00282 Task 4.1.
- **P4**, v1: `cmd/pingbus-status-line`, `internal/pingbus` (343, 7255). No play builds it any more. Plan 00282 Task 4.1.
- **D**: `cmd/ccy-start-claude`, `internal/ccystart`. The frozen Dockerfile builds them (PLAN.md:356).
- **L**: registry, screen, tmuxccy, restore, tokens, ccylimits, compactwindow, compactfloor, boottime, allowedhosts, hostcheckout.
- **M / Task 4.6**: `desktopenv` and `matrixclients`. Desktop tools still import them (#677, #680).
- **Q**: `qa/nokill` and its cmd; `qa/discovery` and `qa/internal/{proc,emit,rootargs,rootpath,cmdmain,cmdmaintest}` (25, 3427).
  - These wait on a go-kit release (PLAN.md:423-428).
  - Task 4.5 says 5 of these rows are wrong.

Leftovers outside the tsv:

- `src-go/internal/hostgit`: a copy kept for the desktop tools (PLAN.md:235-240).
- Per-commit ccy version machinery for a tree no host receives. Task 4.2 says "nothing is bumped per commit" (PLAN.md:255), but these remain:
  - `CLAUDE.md:11` and `:275` ("CCY version bump required..."), which contradict `ccy-version-bump.md:9`;
  - `scripts/qa-ccy-version-{bump,base}.bash`;
  - four `scripts/git-hooks/lib/ccy-*.bash`, 13 gate/lib files in all, 811 lines.
  - All retire with the trees (PLAN.md:333-345).
- 16 `scripts/test-ccy-*.bash` (6219 lines) that test the undeployed copy (PLAN.md:270-273).
- `helpers/ssh_agent_filter/` (345 lines): the release ships its own copy (`CLAUDE/ContainerRules.md:65`). Whether a task deletes it is UNCHECKED.
- teamchat-scope project rules: 26 rules (PLAN.md:136), 133 fixture files under `qa/rules/testdata/**/teamchat` (3719 lines), and `qa/teamchatseparate`. They go upstream per Q3; no issue found.
- Docs: `docs/ccy*.md` and `docs/agent-bus*.md` are full copies. `docs/ccy.md:2480` still describes the `CCY_VERSION` line.
- The plan's own state lags the tree:
  - PLAN.md:367 marks Unit T 🔄, but its trees (`teams`, `sessions`, `conversation`, `sessclose`, `ccylaunch` and their cmds) and Units E, F, G and V1 are all deleted on F44.
  - PLAN.md:354 says "Fourteen trees"; 32 non-kit rows are gone.
- The freeze gate itself: #765 and Task 8.3.
- Umbrella issues: #681 (split the tools out, then make the repository private) and #599. Issue 666 is UNCHECKED: not viewed.

## 3. Worth extracting next

| Candidate                                      | Files/lines              | Reason                                                 |
| ---------------------------------------------- | ------------------------ | ------------------------------------------------------ |
| Generic QA (`qa/{all,changed,gates,pushgate,`  | 713/74792 (+Q: 25/3427)  | Not repo-specific; the go-qa-ci library (Q1, Q3);      |
| `readywait,toolchain,bashlimits,ciscope,`      |                          | #681's "largest CI win". all/changed include goldens   |
| `unsigned,bash,python,js,docs}`)               |                          |                                                        |
| VM lab (`internal/vmtest`, cmd, helper, qa)    | 85/19029                 | Self-contained; #681 proposes a public repo            |
| `internal/ftpcamera` + cmd                     | 39/7524                  | Generic service (#681)                                 |
| Release tooling (`release`, `releasever`, cmd) | 14/2153                  | Shared signed-release flow; owner decision open (#681) |
| `internal/watchlist` + cmd                     | 10/2876                  | Generic; owner decision open (#681)                    |
| `helpers/containerwatch`                       | 5/2220                   | ccy container watchdog; v1-only is UNCHECKED           |
| `helpers/self_update`                          | 10/3459                  | Generic engine, but drives host plays: likely stays    |
| Agent mailbox (script, its test, doc)          | 3 files, lines UNCHECKED | Dormant; move to ccy or delete                         |

The desktop tools stay here (PLAN.md:55-57).

## Sources

- tsv rows: `git show origin/F44:src-go/extracted-trees.tsv`, then `git ls-tree -d origin/F44 <row>` per row.
- Plan 00270: PLAN.md, `subagent-reports/261214-frozen-closure.md`, and the a43 journal entry above.
- Plan 00282: PLAN.md:586-607.
- Plays and pins: `git grep -n go_command_name:/ccy_command_name: origin/F44 -- playbooks tasks`, `tasks/deploy-freeze.yml`, `ccy-release.pin:44`.
- `git log origin/F44..origin/fix-736-ccc-release`.
- Issues viewed: #736 and #681. Issues read by title (`gh issue list`): #761, #763, #765, #677, #680, #599.
- Two Bash commands were refused (R-SECRET-BASH-MENTION). They were not retried; one `git grep -c` pass supplied the sizes.
