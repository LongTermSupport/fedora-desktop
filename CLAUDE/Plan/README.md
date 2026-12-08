# Implementation Plans Directory

This directory contains implementation plans following the claude-code-hooks-daemon plan workflow.

## Plan Workflow

**IMPORTANT**: All non-trivial implementation work should follow the planning workflow documented in [PlanWorkflow.md](../PlanWorkflow.md).

### Quick Reference

Plans use numbered prefixes for sequential organization:

- `001-description/` - First plan
- `002-description/` - Second plan
- etc.

Each plan directory contains:

- `PLAN.md` - Main plan document with tasks, goals, and progress tracking
- Supporting files (implementation, tests, documentation)

### Task Status Icons

Use these Unicode icons in plan documents:

- ⬜ `TODO` - Not started
- ✅ `DONE` - Completed successfully
- 🔄 `IN_PROGRESS` - Currently working on
- 🚫 `BLOCKED` - Cannot proceed (dependency/issue)
- ❌ `FAILED` - Attempted but failed (requires rework)
- ⏸️ `PAUSED` - Temporarily suspended
- 👁️ `REVIEW` - Needs review/approval
- 💤 `DORMANT` - Paused indefinitely, blocked on an external/human decision

## Active Plans

- [00286-machine-only-command-prefix](00286-machine-only-command-prefix/) - Moved to https://github.com/LongTermSupport/lts-agentic-ccy/issues/96; a fresh plan is made there. Was: Not Started (design and inventory; owner questions Q1-Q5 open). Commands on PATH that only programs call take a `_<family>-` name (the `_ccy-` rule of #484, widened to every family), held by a QA gate that makes every installed command declare HUMAN, MACHINE or BOTH.

- [00285-seat-levels-and-coordinator-failover](00285-seat-levels-and-coordinator-failover/) - Moved to https://github.com/LongTermSupport/lts-agentic-teamchat/issues/18; a fresh plan is made there. Was: Not Started (design written and reviewed; OQ1 and OQ7 asked of the owner and gating Phase 1, OQ3 open for Phase 3, the other six decided by the coordinator; no code). A v2 team declares a standby coordinator that works as a worker while the primary is present and is made coordinator by the host when the primary's machine is away, then hands back; the first step toward seat levels (controller, a lead per site, workers). Addresses `lts-agentic-teamchat#18` (opened here as issue 419).

- [00284-plan-drift-detector](00284-plan-drift-detector/) - In Progress. A warn-only detector fetches origin and compares each plan in the checked-out tree with the same plan on origin's other lines, reporting a plan another line has journal entries or task ticks for that this tree lacks; run at session start and by a coordinator before dispatching a plan. Addresses hooks-daemon #342.

- [00283-v2-team-wind-down-and-shutdown](00283-v2-team-wind-down-and-shutdown/) - In Progress (verbs and the per-machine compact built; D1-D3 decided by the coordinator, D4-D7 open for the owner). A coordinator winds down every seat of a v2 team on every machine (cancel crons, commit, push, journal, then a compact typed by code) and a separate shut-down verb ends them too. Addresses #291 and #290 (its team half; the machine-local half is built).

- [00282-v1-agent-bus-removal](00282-v1-agent-bus-removal/) - In Progress (Task 0.1 and Port 1 built; owner decisions D1-D3 open). v1 (the agent bus) is removed from the tree and every host, executing Plan 00209 Task 6.5: prove no host runs it, move Element and Lightning to v2 names and put the v2 play in the main playbook, a removal play (purge gated by Plan 00178 Task 2.2), the ccy image without the v1 kit, then the v1 branches of `ccy-teams` rewritten and v1 deleted. The v1-to-v2 gap sweep and its review are the research; ports are listed in priority order and not tied to the deletion, drops each with a reason.

- [00280-ccy-tooling-takeover-from-the-infrastructure-repo](00280-ccy-tooling-takeover-from-the-infrastructure-repo/) - In Progress (inventory received, nothing moved yet). ccy and teamchat client tooling the estate's infrastructure repository built moves here (or to the split repositories): first the session-token failover timer, ported to Go as `_ccy-session-token-failover`; each old copy removed only once ours is proven.

- [00279-fedora-desktop-laptop-host-seat](00279-fedora-desktop-laptop-host-seat/) - In Progress (placed and started; the Task 1.5 proof is next). The `fedora-desktop` team's own `cc --teams` host seat on the owner's laptop: declared, issued, placed and started with the existing verbs, then proven live.

- [00278-v1-teams-full-removal](00278-v1-teams-full-removal/) - In Progress (after #478; the second export cancelled by the owner). The owner's full removal of v1 (pingbus / agent-bus) teams everywhere: v2 stops needing v1 first, then the laptop's v1 teams, the v1 software and plays, and the retired v2 teams; proof is the five surveys finding nothing. Takes over Plan 00209 Task 6.5.

- [00276-lightning-local-build](00276-lightning-local-build/) - In Progress (the build cycle is queued in meta-deploy; the host run is next). Builds our Lightning (`lts` of the private lightning-lts: upstream main plus our commits) and installs it at user level as `org.lightning_matrix.Lightning//lts-local` beside the Flathub build; each install is tagged, and the last three are kept for `rollback.bash`.

- [00275-ccy-container-oom-containment](00275-ccy-container-oom-containment/) - Not Started (design revised after review 1; Q1, Q2, Q4, Q5 open). A runaway in one ccy container is killed on its own: a per-container cap with no swap, `oom_score_adj` 1000 on all but the Claude CLI, `OOMPolicy=continue`, oomd told to omit agent containers, memory in the status line, and one typed warning per rise past 80%.

- [00274-agents-slice-desktop-headless-reserve](00274-agents-slice-desktop-headless-reserve/) - In Progress (built and tested; awaits the host run of play-claude-yolo.yml). agents.slice keeps 16 GiB outside it on a desktop and 2 GiB on a headless server (provisioning_profile, or the host's ccy_agents_slice_reserve_mb), plus a declared ccy_agents_slice_extra_reserve_mb; worked out by the tested helper helpers/agents_slice. Addresses #458: user-level drop-ins turn off systemd-oomd's per-slice pressure kill on the user manager's root slice, agents.slice and every agents-\*.slice.

- [00273-teamchat-question-register-rebuild](00273-teamchat-question-register-rebuild/) - In Progress (fix built; host run and the coordinator's recreate next). A coordinator's question register, rebuilt from the questions room after a container recreate, lost Q2 onwards: on Tuwunel the rebuild skipped the event where its backward and forward reads met. fakehs now reads tokens as Tuwunel does; the builder fetches that event.

- [00272-teamchat-image-attachments](00272-teamchat-image-attachments/) - Moved to https://github.com/LongTermSupport/lts-agentic-teamchat/issues/87; a fresh plan is made there. Was: Not Started (design; owner questions Q1-Q4 open). Issue #455: a human's picture reaches the seat as a HUMAN entry with an `attachment:` line, and `teamchat media '<id>'` fetches it through the authenticated media endpoint with the seat's token, size-capped and type-sniffed, into the seat's state directory by event id.

- [00271-teamchat-linked-digest](00271-teamchat-linked-digest/) - In Progress. Issue #450: the coordinator skill's status digests to the human (done); `teamchat status` prints each room's id; `questions --digest` posts matrix.to permalinks in numbered parts; Lightning check and tracker option for the owner.

- [00270-go-repo-split](00270-go-repo-split/) - In Progress (Phase 1; owner questions Q1, Q2, Q4 and Q7 decided, Q3, Q5, Q6, Q8 and Q9 open; the three repositories exist, empty). Split the Go code into standalone public repositories (lts-agentic-go-kit, lts-agentic-teamchat, lts-agentic-ccy), leaves first, each with full CI and signed releases that fedora-desktop pins; includes issue #441's "already contained" ccy mode for LXC seats.

- [00269-add-a-seat-from-its-own-checkout](00269-add-a-seat-from-its-own-checkout/) - In Progress (Phases 2 and 3 and Tasks 4.2 and 4.3 done; Task 4.1 built, held on the owner's decision 4.1-a; Task 4.4 acceptance on real hosts open). Adding a seat is one owner step in the team's own checkout on the machine where it runs, even when the team is served elsewhere: issued over the owner's ssh and sudo, placed from memory, no seat number; an enrolled seat whose credential this machine lost is recovered by a reissue on the owner's word. Replaces another repository's two seat scripts.

- [00268-lightning-memory-leak](00268-lightning-memory-leak/) - In Progress (research done; laptop evidence next). Find and fix, upstream where it lives, the memory growth that took a busy team's Lightning to 84.7G and an oomd kill.

- [00267-teamchat-lossless-delivery](00267-teamchat-lossless-delivery/) - In Progress (design's three questions answered; build test-first). Every addressed teamchat message ends delivered or bounced, visibly to its sender.

- [00266-seat-restart-after-reboot](00266-seat-restart-after-reboot/) - In Progress (design for the owner). Containers and seats back after a reboot, rebuilt from validated records; first closes checkout config the host applies unasked.

- [00265-teamchat-v2-smoke-test-register](00265-teamchat-v2-smoke-test-register/) - In Progress. The running register of every v2 agent-team fault found while smoke testing it for real work (teamchat, `ccy --teams`, `ccy-teams`, `ccy-sessions`), each fixed in its own unit and merged on the integration branch `v2-smoke`.

- [00264-runtime-ad-hoc-teams-on-a-bus-guest](00264-runtime-ad-hoc-teams-on-a-bus-guest/) - Moved to https://github.com/LongTermSupport/lts-agentic-teamchat/issues/95; a fresh plan is made there. Was: Not Started (design written; waiting on the owner's decisions). The owner's question Q61: create, approve and remove agent-bus teams at runtime on a bus guest with no play run, and what stays in IaC. Recommends a policy-bounded request spool, and a closing notice plus tombstone so members' seats release cleanly.

- [00263-machine-qa-queue](00263-machine-qa-queue/) - In Progress (design done; waiting on the owner's decisions D1-D4). A machine-level QA queue, so that many agent sessions on one machine run at most N heavy QA jobs at once. Staged: N lock files mounted into each container and a CPU cap per container first, then the queue, with jobs run in cached checkouts. It is built as the standalone repository `LongTermSupport/agentic-qa-queue`; this plan tracks it until that repository exists.

- [00262-split-tool-repos](00262-split-tool-repos/) - Cancelled: Overtaken by Plan 00270 and the three lts-agentic repositories that now exist. Was: Not Started (awaiting owner decisions). The interim CI wins (Go cache in CI, parallel jobs) and the proposal behind the repository split; the split itself is now Plan 00270's.

- [00261-dbf-declared-but-unenforced-configuration](00261-dbf-declared-but-unenforced-configuration/) - Not Started. A Defence Before Fix analyzer that fails when a team-record or member-config field is read only by its parser or validator.

- [00260-ccy-per-session-github-app-token](00260-ccy-per-session-github-app-token/) - Moved to https://github.com/LongTermSupport/lts-agentic-ccy/issues/128; a fresh plan is made there. Was: Not Started. A GitHub App installation token minted on the host per session for the project's one repository, checked and revoked if broader, in place of the full `GH_TOKEN`.

- [00259-ccy-agent-written-files-never-run-on-host](00259-ccy-agent-written-files-never-run-on-host/) - Moved to https://github.com/LongTermSupport/lts-agentic-ccy/issues/92; a fresh plan is made there. Was: Not Started. Stop files an agent writes in the read-write project mount (git hooks and config, agent settings) from running on the host as the owner.

- [00258-starred-repos-deep-dive](00258-starred-repos-deep-dive/) - In Progress. The watch list extended to the owner's GitHub stars: full clones under `untracked/starred-repos/<licence>/<owner>/<repo>` (licence read from the licence file: lift or clean room), studied in baseline or diff runs that record the commit studied per repository; the first run is an in-depth baseline.

- [00257-cross-host-lxc-team-members](00257-cross-host-lxc-team-members/) - In Progress (architecture note: per-seat placement (A) versus a per-host proxy (B), A recommended; owner's choice open). Owner Q44: an LXC container on any host joins any v2 team, with the homeserver on the same host or another one.

- [00256-ccy-session-idle-stand-down](00256-ccy-session-idle-stand-down/) - Moved to https://github.com/LongTermSupport/lts-agentic-ccy/issues/81; a fresh plan is made there. Was: Dormant (parked by the owner, not a priority). Explicit stand-down only (no idle trigger): end a ccy session, stop its compose services, keep its record, `ccy-sessions wake NAME`; triggered by #290/#291's wind-down.

- [00255-cc-session-sandbox-and-deploy-broker](00255-cc-session-sandbox-and-deploy-broker/) - Moved to https://github.com/LongTermSupport/lts-agentic-ccy/issues/73; a fresh plan is made there. Was: In Progress (host triage read into RESEARCH.md §13; owner decisions D1-D9 open). Issue #101, options 3 + 4: a root-owned deploy broker runs committed plays at a commit on GitHub for cc agents, then cc seals each session (Matrix clients' data, browsers, password store and keyring hidden; the session bus filtered), and passwordless sudo goes last, so the owner can run plays at every step.

- [00254-lightning-default-team-client](00254-lightning-default-team-client/) - In Progress (owner decision D4 open). Lightning becomes the default team client, Element selectable (issue #253): one separate Lightning instance per team (a hard requirement, proven on the host first), the thread-root clipping fix taken upstream (patch prototyped), then team CA trust, per-team launchers with a pre-filled homeserver, and ccy-teams opening teams in Lightning.

- [00253-element-fork-thread-switch-case-study](00253-element-fork-thread-switch-case-study/) - Dormant (parked by the owner). Element shows the previously open thread when another is clicked: the likely cause, an upstream fix, and a case study of forking Element.

- [00252-ccy-egress-proxy-per-request-policy-and-credential-injection](00252-ccy-egress-proxy-per-request-policy-and-credential-injection/) - Moved to https://github.com/LongTermSupport/lts-agentic-ccy/issues/146; a fresh plan is made there. Was: Not Started (research; owner decisions first). A host-side proxy in front of the ccy container, after devvm: per-request host, method and path rules (GitHub limited to named repos under one token), and credentials held by the proxy so the container has only placeholders; relates to the Claude token forwarder of Plan 00146.

- [00251-team-seat-status-for-the-coordinator](00251-team-seat-status-for-the-coordinator/) - Moved to https://github.com/LongTermSupport/lts-agentic-teamchat/issues/48; a fresh plan is made there. Was: In Progress (design chosen; probes before a spec). Each v2 seat's state (working, idle, blocked, rate-limited, gone) for its coordinator, with change notices that cost a turn only when there is something to act on.

- [00250-branches-cleaned-up-when-done](00250-branches-cleaned-up-when-done/) - In Progress. A done branch is deleted with its worktree: defences first (delete on merge, no hidden git mutations in scripts, scratch outside worktrees), then every instance cleaned through the tools.

- [00249-agent-bus-retention](00249-agent-bus-retention/) - Moved to https://github.com/LongTermSupport/lts-agentic-teamchat/issues/94; a fresh plan is made there. Was: Not Started (plan only; owner decisions D1-D15 open, the 14-day maximum decided). Bounds agent team bus homeserver storage: RocksDB's WAL archive, 75-90% of each database and pruned by nothing, first; then a 14-day event cap per room through Tuwunel's `purge_history`, from a per-team `retention_days` (default and ceiling 14) and a timer the play installs. Research cites Tuwunel 1.9.4; `triage.bash` measures each team's storage.

- [00248-teams-quick-launch](00248-teams-quick-launch/) - Moved to https://github.com/LongTermSupport/lts-agentic-ccy/issues/78; a fresh plan is made there. Was: Not Started (plan only; owner decisions D1-D11 open). Every team start (`ccy --teams`, `--teams TEAM`, the picker's and the create wizard's "Start a ccy session", adding a team to a running session) settled on the one launch summary of Plan 00201 Task 2.33: each team, seat and role defaulted, Enter accepts all, a held seat or used-up token shown and asked; proposes to supersede Plan 00223's separate screen

- [00246-agent-bus-v2-landing-and-cross-network](00246-agent-bus-v2-landing-and-cross-network/) - In Progress. Split out of Plan 00209 Phase 8: v2 (`teamchat`) lands on F44 through pull request 124 (the project-rule, suppression-record, gitleaks and Go-test gates), then cross-network membership (team CIDRs, TLS with the team CA pinned, a remote seat's token issued over ssh) on its own branch

- [00247-shell-history-clean-and-skip](00247-shell-history-clean-and-skip/) - In Progress. `nohist` (run a command with no history) and `histclean` (remove matching history entries after a confirmation).

- [00245-valuable-work-never-untracked](00245-valuable-work-never-untracked/) - In Progress. Valuable work written to untracked places gets lost; triage, then a blocking defence (Defence Before Fix).

- [00244-element-quits-while-typing](00244-element-quits-while-typing/) - On Hold (the quit investigation is parked by the owner: it has not happened again lately; reopen if it does). The Element client vanished twice mid-typing with no crash record; the leading cause is a stray Ctrl+Q whose quit prompt defaults to "Close Element", so the next Enter confirms it. Then the owner decides: live with it, report upstream, or compare clients.

- [00243-arm64-aarch64-support](00243-arm64-aarch64-support/) - In Progress. Full arm64 support, swept and kept by a QA rule, proven on the example-team aarch64 test bed; F44 is the aarch64 line, `F44-arm` is retired.

- [00242-consumer-install-follow-ups](00242-consumer-install-follow-ups/) - Not Started. What Plan 00228's consumer install decided on but did not build: the "Update fedora-desktop" launcher, a route from a consumer box to a developer one, run.bash as a thin Go wrapper, the mixed plays gated, a consumer `--changed` in Go, the kickstart choice, and the final review's open findings (the re-run's unchecked speech-to-text play, play-rclone's developer closing message).

- [00241-agent-bus-message-style](00241-agent-bus-message-style/) - In Progress (the style is drafted; the owner's review is pending). Agents' messages read well in Element: agents write markdown, and pingbus sends it as Matrix HTML beside the plain body, in one style (STYLE.md) with a fixed headline emoji per kind of message. Two deploys: the receivers accept the formatted shape first, then the senders send it.

- [00240-team-sessions-report-tooling-issues-to-fedora-desktop](00240-team-sessions-report-tooling-issues-to-fedora-desktop/) - Moved to https://github.com/LongTermSupport/lts-agentic-ccy/issues/145; a fresh plan is made there. Was: Not Started (the owner's questions Q1-Q3 open). Sessions running fedora-desktop tooling in other repositories (ccy, LXC, other members) learn where the tooling comes from and report a defect in it cleanly: a skill shipped in the pingbus plugin every team member loads, and a Go generator with a fixed field set, as the hooks daemon's issue-report does.

- [00238-runaway-process-alert](00238-runaway-process-alert/) - Not Started (research plan; Mozilla's docs read; host tests and the owner's questions Q1-Q7 open). Which Firefox tab is burning CPU or memory, from outside the UI: a control port is rejected, a privileged extension hangs on signing; proposed a Go user service that alerts on any runaway process and names a Firefox tab process as such, never killing, plus Firefox's built-ins and an optional cap on its app scope.

- [00237-qa-runs-one-at-a-time](00237-qa-runs-one-at-a-time/) - In Progress. QA never runs in parallel: qa-all, qa-changed and the Go gate run alone take one flock(2) lock in the git common directory, shared by every worktree, CCY container and the host; a second run waits naming the holder (`--no-wait` fails at once), a nested run inherits the lock, and the whole QA process tree runs at nice 19, ionice idle.

- [00239-ccy-project-image-rebuilds-cheap](00239-ccy-project-image-rebuilds-cheap/) - Moved to https://github.com/LongTermSupport/lts-agentic-ccy/issues/144; a fresh plan is made there. Was: Not Started (research done; the owner's questions open; the host measurement first). A ccy release or a Claude Code update no longer rebuilds a heavy project image in full: the rebuild keyed on the base's inputs, the version label last, working cache mounts, kept builder caches; R-FRESH (layer max age, daily digest check, refresh timer, staleness shown) so cheaper never means a frozen base.

- [00236-subagents-cannot-speak-for-their-seat](00236-subagents-cannot-speak-for-their-seat/) - Moved to https://github.com/LongTermSupport/lts-agentic-teamchat/issues/93; a fresh plan is made there. Was: Not Started (decided by the owner). A hooks-daemon project rule that applies only inside a sub-agent denies pingbus's speaking commands, `ccy-teams` mutations and the Agent tool, each with a reason pointing at the final reply to the coordinator; read-only pingbus stays allowed and the main session is never affected; coordinators are told not to use fork sub-agents for worker tasks.

- [00235-podman-images-cleaned-up-automatically](00235-podman-images-cleaned-up-automatically/) - Not Started (research done; the owner's questions decided; the host triage is queued). The rootless podman store filled half the disk with untagged images: ccy removes what its build replaced, a daily user timer (play-podman.yml) prunes and logs dangling images, host-health names low disk and an overgrown store, and a QA rule refuses a build with no cleanup.

- [00234-stt-model-manager-fits-gpu](00234-stt-model-manager-fits-gpu/) - In Progress (the owner's look passed; its two follow-ups, a checking message on opening and a readable GPU line, are built and wait on the host run). The speech-to-text model manager shows which models fit this machine's NVIDIA GPU, preselects the best English-only one that fits and refuses one that does not.

- [00232-ccy-network-policy-per-container](00232-ccy-network-policy-per-container/) - In Progress (deployed and ACCEPTED on the host at CCY 3.101.1; left: the final review, the owner's points, and why a seated headless session outlives its input). Issue #114: a network policy per ccy container, held in its own network namespace from the host; the default refuses private ranges and the host itself, derives everything agent teams need, and tells the session its limits.

- [00233-ccc-claude-code-for-consumers](00233-ccc-claude-code-for-consumers/) - In Progress (built; host deploy and acceptance open). `ccc`: a Go command that runs Claude Code in rootless podman, always in `~/CCC` (a local git repository, no forge), mounting only that folder and its own state and carrying only the sign-in token; ccy's image, token pool and bypass mode without its GitHub, SSH or bus prerequisites; core on every install, started as `ccc` or from a "Claude" app grid entry.

- [00231-shutdown-with-update-runs-without-a-password-prompt](00231-shutdown-with-update-runs-without-a-password-prompt/) - In Progress. Run bare, shutdown-with-update and reboot-with-update hand themselves to sudo, which a scoped, argument-pinned sudoers rule lets the desktop user through without a password; a consumer install with no ccy has no sessions to warn. Under Defence Before Fix: the `sudoers-rule` check in `qa-ansible`.

- [00230-optional-plays-fail-fast-ask-for-missing-settings-friendly-errors](00230-optional-plays-fail-fast-ask-for-missing-settings-friendly-errors/) - In Progress. The optional plays failed late on a missing setting, hid failures behind `no_log` and ran `ansible-vault` outside the checkout. Under Defence Before Fix: five `qa-ansible` rules, a shared ask-and-vault-save task file, and every instance fixed.

- [00229-stt-capture-raw-pcm](00229-stt-capture-raw-pcm/) - In Progress. Dictation pasted "so so so": pipewire 1.6.10's `pw-record` writes an AU container to stdout and the server read it as raw PCM. Under Defence Before Fix: `--raw` everywhere, a container header fails the dictation, and a semgrep rule against a stdout capture without `--raw`.

- [00227-ccy-sessions-cold-migrate-to-another-machine](00227-ccy-sessions-cold-migrate-to-another-machine/) - Moved to https://github.com/LongTermSupport/lts-agentic-ccy/issues/143; a fresh plan is made there. Was: Not Started (owner Decisions 1-14 open). ccy sessions and whole agent teams moved cold to another laptop by Go send and receive verbs that refuse while any member runs, host members resumed by recorded id and LXC members by `ccy --continue`

- [00226-cc-runs-under-the-hooks-daemon-supervisor](00226-cc-runs-under-the-hooks-daemon-supervisor/) - Moved to https://github.com/LongTermSupport/lts-agentic-ccy/issues/75; a fresh plan is made there. Was: Not Started (owner Decisions 5-7 open). Host `cc` sessions run under the project's hooks-daemon supervisor as ccy's do, only in a checkout Claude Code already trusts. Addresses #113

- [00225-team-liaison-role](00225-team-liaison-role/) - Moved to https://github.com/LongTermSupport/lts-agentic-teamchat/issues/92; a fresh plan is made there. Was: Not Started (plan only; agent bus v2 only, since v1 is feature-frozen; usable once Plan 00209 Phase 6 migrates a team). A `liaison` team role that talks to the humans for the coordinator: hand-offs posted verbatim, relays the coordinator checks on the homeserver, one conversation across Claude Code and Element, progress updates, read-only code and no write credentials

- [00223-ccy-one-confirm-relaunch](00223-ccy-one-confirm-relaunch/) - Moved to https://github.com/LongTermSupport/lts-agentic-ccy/issues/78; a fresh plan is made there. Was: Not Started. One Quick Launch screen for ccy, accepted with one Enter, `ccy --teams` included: only the seat is rechecked, and a used-up token goes to the token chooser

- [00224-coordinator-desktop-notifications](00224-coordinator-desktop-notifications/) - Moved to https://github.com/LongTermSupport/lts-agentic-ccy/issues/142; a fresh plan is made there. Was: Not Started. A team's coordinator in a ccy or LXC container can send the owner a desktop notification through one Go command, `notify-owner`, and a host relay that checks the role from the host's own records; no session D-Bus in any container

- [00222-worker-tool-restrictions](00222-worker-tool-restrictions/) - Moved to https://github.com/LongTermSupport/lts-agentic-teamchat/issues/57; a fresh plan is made there. Was: Not Started. Workers lose `AskUserQuestion` and four other human-facing tools by default (the coordinator keeps them): a PreToolUse hook in the member kit, a Go guard reading the live per-team role so hot role changes need no restart, a per-team opt-out; Claude Code's deny rules, env vars and a hooks-daemon handler compared in RESEARCH-mechanisms.md; v2 requirements recorded for Plan 00209

- [00221-team-member-labels-and-a-tree-board](00221-team-member-labels-and-a-tree-board/) - Moved to https://github.com/LongTermSupport/lts-agentic-teamchat/issues/65; a fresh plan is made there. Was: Not Started. Owner-set labels on worker seats (`infra`, `front`; never the coordinator), shown on the status line, in envelopes, `pingbus status` and the board, and told to the agent; `ccy-teams` redrawn as a tree (team, coordinator, workers with seat, label, handle and where each runs, people) in measured colour; v1 parts that Plan 00209 replaces named in DESIGN.md section 4

- [00220-wireguard-overlay-and-remote-team-members](00220-wireguard-overlay-and-remote-team-members/) - Cancelled: Superseded by Plan 00209 direction 7: the bus builds no overlay, and remote members are v2 only. Was: Not Started. Agent teams across machines: a vault-backed WireGuard overlay in `play-vpn.yml` (one per machine, hub and spoke on this desktop, a dedicated firewalld zone, one public UDP port), the homeserver on the overlay address for named peers only, a `host` member on a second laptop; remote ccy seats left to v2 (Plan 00209)

- [00219-desktop-checks-over-dbus](00219-desktop-checks-over-dbus/) - Not Started. Agents check the desktop without the owner: a read-only `org.fedoradesktop.DesktopFacts` object in the panel extension (active workspace, each window's class, app id, workspace and focus; no titles) and a Go `desktop-check` that runs checks needing window changes or screenshots in a throwaway headless shell, never on the owner's screen; for Plans 00198 and 00185

- [00218-stt-clip-review-tool](00218-stt-clip-review-tool/) - Not Started. `stt-review` (#112): a Go terminal queue over a folder of private speech clips, opened from the speech-to-text panel; plays each clip with an empty text box (no engine text shown), and the typed `<clip>.human.txt` sidecar, or `[inaudible]`, is the only state; the hand-checked reference for Plan 00179's engine review

- [00217-team-colours-in-the-status-line](00217-team-colours-in-the-status-line/) - In Progress. Each agent team on the status line in its own colour: an automatic one from the team's name, in a palette legible on dark terminals (WCAG AA, tested), and a `colour:` override per team carried to every member as admin room state; Go and Python status lines changed together, parity oracle re-recorded

- [00215-opencode-install-and-agent-bus-member](00215-opencode-install-and-agent-bus-member/) - In Progress. opencode (the open-source terminal coding agent) in the ccy image, pinned, and `ccy --opencode` (`-oc`) to run it instead of Claude Code; opencode sessions designed as agent-bus v2 members through a member-adapter seam, the build waiting on Plan 00209

- [00214-update-all-changed-plays](00214-update-all-changed-plays/) - In Progress. One command clears every stale play (#110): the health report and `run.bash --changed` share one judgement of which plays have to run again, the report and startup notice print this checkout's `run.bash --changed`, and meta-deploy gains a `changed-plays` entry

- [00216-ccy-image-build-lock](00216-ccy-image-build-lock/) - In Progress. Only one ccy image build at a time: a launch waits for another's build of the same image and uses it (a kernel flock per image, no timeout, progress on stderr), and `ccy --build-lock` shows and stops a hung build

- [00213-agent-bus-performance-go-carve-out](00213-agent-bus-performance-go-carve-out/) - In Progress. pingbus starts a Python interpreter on every status-line refresh and hook event, costing several CPU threads across a team; cut the refresh rate, skip the host pyenv shim, then port `pingbus status-line` to Go with a parity test (the hooks port moved to Plan 00209)

- [00212-stt-pauses-media-while-recording](00212-stt-pauses-media-while-recording/) - In Progress. A speech-to-text recording lowers the playing media to a third of its own volume and restores it exactly when the microphone closes (a player whose sound is not found is paused instead); a panel menu switch, on by default

- [00211-agent-bus-reports-and-questions-rooms](00211-agent-bus-reports-and-questions-rooms/) - Cancelled: v1 pingbus. teamchat already has both rooms, and v1 is frozen and being removed (Plan 00282). Was: In Progress (Phase 1 deployed and accepted; Phase 2, the admin side, queued as deploy 2). A reports room and a questions room per team, kept by the agent-bus play.

- [00210-convert-cli-markdown-to-docx](00210-convert-cli-markdown-to-docx/) - In Progress. A Go `convert` command that turns a file into the formats its type supports, through proven engines; Markdown to DOCX through pandoc first (#102)

- [00209-agent-bus-v2-in-go](00209-agent-bus-v2-in-go/) - In Progress. v2 of the agent bus, `teamchat`: a separate system in Go beside v1, sharing none of v1's wire, files or locks, inert with no team; teams move to it one at a time by a migration the owner runs. Design in DESIGN-v2.md (chapters A-D), its decisions defaulted in section 7; milestones N0-N6

- [00208-stt-paste-uses-stale-clipboard](00208-stt-paste-uses-stale-clipboard/) - In Progress. Speech-to-text auto-paste pasted the previous dictation: the paste key now waits until the clipboard reads back as this dictation's text, or nothing is pasted and the failure is said

- [00206-deployed-tools-never-run-from-checkout](00206-deployed-tools-never-run-from-checkout/) - Not Started. What the desktop runs is a deployed, versioned copy installed by its play, never the live checkout; audit (7 runtime offenders), design, a gate, and the moves riskiest first, with owner decisions D1-D7

- [00196-team-coordinator-role](00196-team-coordinator-role/) - In Progress. One agent per team is the coordinator: copied on what workers tell humans, addressable with `--to-coordinator`, set from `ccy-teams` and bare `ccy --teams`

- [00197-agent-bus-seat-broker-daemon](00197-agent-bus-seat-broker-daemon/) - Cancelled: v1 (`sudo agent-bus add-member`). A seat adding itself is done in v2 by Plan 00269. Was: In Progress (design written). A host daemon that grants team seats on the owner's approval, so `ccy --teams` inside an LXC container joins with no config edit

- [00201-ccy-teams-many-teams-per-session-descriptions-and-a-picker](00201-ccy-teams-many-teams-per-session-descriptions-and-a-picker/) - In Progress. `ccy --teams`: one session on several teams, a description for every team, and a picker instead of a hard stop when no team covers the checkout

- [00200-repo-watch-list](00200-repo-watch-list/) - In Progress. A list of external public repositories scanned at intervals for ideas, with a `watchlist` Go command, a scout agent and a `/watchlist` skill; findings become issues or plans

- [00203-teams-hot-control-and-robustness](00203-teams-hot-control-and-robustness/) - In Progress. Add, remove, move and re-role a running ccy session's teams from `ccy-teams` without a relaunch, and make every server-side and session-side part of the team system recover by itself

- [00205-ssh-team-members](00205-ssh-team-members/) - Moved to https://github.com/LongTermSupport/lts-agentic-ccy/issues/141; a fresh plan is made there. Was: In Progress (research done; owner decisions open). Team members reached over plain ssh instead of only `lxc-attach`, with no need to know how the member is virtualised; options and a recommendation, nothing built

- [00204-go-tui-polish](00204-go-tui-polish/) - Moved to https://github.com/LongTermSupport/lts-agentic-go-kit/issues/11; a fresh plan is made there. Was: In Progress. What the Go tools' TUI should be: a frame with a breadcrumb, a context line and a footer of visible actions, wizards that keep their answers, and Bubble Tea v2 as a vendored dependency; D1 and D2 decided, the dependency infrastructure (vendored, pinned, allowlisted, govulncheck) built, the UI not yet

- [00202-ccy-claude-code-mod](00202-ccy-claude-code-mod/) - In Progress. Design a ccy Claude Code mod as the one place ccy extends the Claude Code UX, with its own GUI as the primary surface: a band, a ccy pane (Health, Mounts, Deploy) and a Teams pane (Status, Who, Pending, Homeserver); research and owner decisions, nothing built yet

- [00207-team-roles-and-minimum-models](00207-team-roles-and-minimum-models/) - Moved to https://github.com/LongTermSupport/lts-agentic-teamchat/issues/91; a fresh plan is made there. Was: Not Started (design; owner decisions D1-D26, D19 decided). Explicit team roles with a minimum model and effort per role, enforced at assignment, launch and run time

- [00190-docker-podman-coexistence-on-host](00190-docker-podman-coexistence-on-host/) - Not Started. The Docker/Podman coexistence concerns left on #41 after Plan 00091

- [00189-ouch-download-sha256-pin](00189-ouch-download-sha256-pin/) - In Progress. The ouch tarball is checked against a pinned sha256 (#63)

- [00188-run-bash-rerun-noise](00188-run-bash-rerun-noise/) - Not Started. A `run.bash` re-run injects only missing pipx packages, with no warnings (#54)

- [00187-stt-panel-robot-face](00187-stt-panel-robot-face/) - In Progress. The speech-to-text panel shows 🤖 or 💬 while Claude post-processes (#100); deployed, the owner's look after a logout is left

- [00186-lxc-claude-session-reboot-warning](00186-lxc-claude-session-reboot-warning/) - Moved to https://github.com/LongTermSupport/lts-agentic-ccy/issues/67; a fresh plan is made there. Was: Not Started (low priority). Claude sessions inside LXC containers get the reboot warning and restore (#55)

- [00184-deployed-tools-menu](00184-deployed-tools-menu/) - Not Started (low priority). One launcher and panel item for the deployed user tools (#81)

- [00182-run-bash-private-plays-and-config-clone](00182-run-bash-private-plays-and-config-clone/) - Not Started. `run.bash` runs private plays from a local clone of the config repo (#49, #97)

- [00181-ccy-session-limits](00181-ccy-session-limits/) - Moved to https://github.com/LongTermSupport/lts-agentic-ccy/issues/68; a fresh plan is made there. Was: Not Started. ccy memory limits and admission by free RAM (#67), and #61's remaining host checks

- [00180-desktop-only-pr-merge-gate](00180-desktop-only-pr-merge-gate/) - Not Started. A written, scope-picked QA gate for PRs merged from a desktop (#94)

- [00179-stt-recording-batch-and-engine-research](00179-stt-recording-batch-and-engine-research/) - In Progress. Batch transcription of long recordings, and the engine and CPU-path decisions (#98, #11, #9, #84)

- [00191-go-cli-tooling](00191-go-cli-tooling/) - In Progress (high priority). This repo's large interactive tools leave bash for a Go module under `src-go/`: `ccy-teams` first, then `ccy-sessions`, then possibly `ccy`; and a new `go-qa-ci` repository, sibling of rust-qa-ci, that its QA runs

- [00195-slack-reads-lxc-vhosts-through-project-symlinks](00195-slack-reads-lxc-vhosts-through-project-symlinks/) - In Progress (medium priority). Slack Flatpak granted `/var/lib/lxc:ro` so a file dragged from a folder symlinked into an LXC container uploads; follow-up to 00103

- [00194-agent-bus-live-delivery-supervisor-plugin](00194-agent-bus-live-delivery-supervisor-plugin/) - Cancelled: v1 bus. Its remaining tasks were moved to v2, where the teamchat link delivers messages live. Was: In Progress (high priority). Agent bus messages delivered live into a ccy team session by a ccy supervisor plugin, with human and agent text kept distinct

- [00192-bash-line-in-the-sand-go-for-tooling](00192-bash-line-in-the-sand-go-for-tooling/) - In Progress (high priority). No more tooling in bash: the limits in `CLAUDE.md`, a Go gate with a ratchet allowlist, project DBF rules for `src-go/`, and the bash (then standalone Python) tools rewritten in Go, one feature branch per programme

- [00177-ccy-teams-human-friendly](00177-ccy-teams-human-friendly/) - In Progress; the host agent's re-tests are left. `ccy-teams` made human friendly: honest failures (a refused sudo is not "no teams"), an offer to create a team when there is none, clear prompts, colour

- [00176-dash-to-dock-stays-up-over-windows-again](00176-dash-to-dock-stays-up-over-windows-again/) - Blocked on the owner (five observations at the screen). Dash to Dock stays up over Ptyxis again; the answers decide the fix.

- [00174-polyglot-tooling-folders-with-qa-ci](00174-polyglot-tooling-folders-with-qa-ci/) - Cancelled: Overtaken by the "tooling is Go" rule and the split into separate repositories. Was: Not Started. One tooling folder per language, each with its own QA pipeline; first consumer is Plan 00155's Rust mapper.

- [00173-shutdown-with-update-always-goes-down](00173-shutdown-with-update-always-goes-down/) - Blocked on the owner (Phase 3 host deploy; whether cc sessions should be shown the warning). Evening run accepted. On a desktop, `shutdown-with-update` always updates and powers off; ccy sessions with no container never block it.

- [00172-bluetooth-headset-mic-for-dictation](00172-bluetooth-headset-mic-for-dictation/) - In Progress (triage done). A Bluetooth headset chosen as input still left dictation on the laptop mic; fix in `play-hd-audio.yml`.

- [00171-stt-insert-never-ignored-icon-in-sync](00171-stt-insert-never-ignored-icon-in-sync/) - In Progress (built; host deploy and acceptance pending). Insert is never swallowed and the stt icon stays in sync, via session-tokened signals.

- [00170-unifi-network-tooling](00170-unifi-network-tooling/) - In Progress. A vaulted UniFi controller login, a read-only API client and a DSCP probe.

- [00169-ccy-image-keeps-its-tools-current](00169-ccy-image-keeps-its-tools-current/) - In Progress (Phase 1 accepted on the host; Phase 3 next). The ccy image keeps its tools current; ccy refuses a git that cannot read the repo.

- [00168-managed-config-files-changed-out-of-band](00168-managed-config-files-changed-out-of-band/) - Not Started. Report play-managed files changed since their play ran. Issue #91.

- [00165-ccy-container-uses-host-time-zone](00165-ccy-container-uses-host-time-zone/) - In Progress (owner's clock check left). ccy containers run in the host's time zone through `TZ`.

- [00161-agent-team-bus-matrix](00161-agent-team-bus-matrix/) - Implements #59: a private Matrix homeserver per team, the `pingbus` CLI (pings point at committed artefacts, never free text), a warden for human `!` commands, hooks that wake idle sessions, ccy opt-in, Element profiles.

- [00160-ccy-env-local-override](00160-ccy-env-local-override/) - In Progress (owner check left). ccy sources an untracked `ccy.env.local` after `ccy.env`, from a tracked `.dist` template.

- [00159-speech-to-text-vocabulary](00159-speech-to-text-vocabulary/) - Not Started. A personal vocabulary primes Whisper and a "heard => meant" list corrects its text.

- [00158-ccy-sessions-take-over](00158-ccy-sessions-take-over/) - In Progress (two tasks left). `ccy-sessions` Ctrl-T takes over a session open in another terminal.

- [00156-speech-to-text-auto-model-never-downloaded](00156-speech-to-text-auto-model-never-downloaded/) - In Progress (host verification left). The `auto` model was never downloaded, a regression from Plan 00148.

- [00155-headset-button-toggles-speech-to-text](00155-headset-button-toggles-speech-to-text/) - In Progress (design settled; needs Plan 00174). A headset button toggles speech-to-text through a gesture-to-key mapper.

- [00154-ccy-sessions-freeze-and-thaw](00154-ccy-sessions-freeze-and-thaw/) - Moved to https://github.com/LongTermSupport/lts-agentic-ccy/issues/140; a fresh plan is made there. Was: Not Started. Freeze and thaw ccy sessions from the `ccy-sessions` picker through `podfreeze`.

- [00153-release-tags-fedora-major-semver](00153-release-tags-fedora-major-semver/) - In Progress, blocked on the owner (the release workflow is built and green on CI but has never run: it needs the owner's GitHub objects, then host acceptance and the first tag). Signed `44.MINOR.PATCH` release tags that the self-update follows.

- [00148-stt-unlimited-dictation-loop-and-buffer](00148-stt-unlimited-dictation-loop-and-buffer/) - In Progress (host checks and owner decisions open). Delayed stop, unlimited dictation and a model review; new speech-to-text work goes here.

- [00149-up-arrow-loses-an-interrupted-command](00149-up-arrow-loses-an-interrupted-command/) - Dormant (not reproduced). A command stopped with Ctrl+C is missing from up-arrow history.

- [00147-tmux-f12-menu-fedora-desktop-items](00147-tmux-f12-menu-fedora-desktop-items/) - Not Started (owner decisions). A "Fedora Desktop" entry in the tmux F12 menu, built from drop-ins.

- [00146-ccy-token-switch-through-the-supervisor](00146-ccy-token-switch-through-the-supervisor/) - Moved to https://github.com/LongTermSupport/lts-agentic-ccy/issues/139; a fresh plan is made there. Was: Not Started (Phase 0 build and host spike next). Hot-swap a running ccy or `cc` session's token through a host HTTPS proxy that swaps a placeholder, keeping the 1M context; one switch core for `ccy-sessions`, the status line and `ccy-teams` failover.

- [00144-single-fedora-desktop-panel-icon](00144-single-fedora-desktop-panel-icon/) - In Progress (deployed; logout and visual check left). Container Watch folds into the one Fedora Desktop panel icon.

- [00143-pointer-lag-and-trackpoint-speed](00143-pointer-lag-and-trackpoint-speed/) - In Progress (needs a capture at the laptop). Intermittent touchpad lag and a TrackPoint that is far too fast.

- [00141-run-bash-changed-plays](00141-run-bash-changed-plays/) - In Progress (host run left). `./run.bash --changed` runs every play whose inputs changed.

- [00139-commit-signing-everywhere](00139-commit-signing-everywhere/) - In Progress (host verification left). Every commit and tag made on the owner's machine is signed. Addresses #4.

- [00136-host-health-report-in-a-terminal](00136-host-health-report-in-a-terminal/) - In Progress (host run left). The host health report as a command, a login reminder and a panel row.

- [00137-unattended-server-self-update](00137-unattended-server-self-update/) - In Progress (server proof left). A headless server updates itself, runs the affected plays and reboots with sessions restored.

- [00135-ccy-sessions-survive-a-reboot](00135-ccy-sessions-survive-a-reboot/) - In Progress (reboot test and Phase 10 host check left). ccy sessions are recorded and restored after a reboot. Issue #44.

- [00134-startup-log-triage-and-status-panel-unavailable](00134-startup-log-triage-and-status-panel-unavailable/) - In Progress (host checks left). False "crash" notices and the status panel's question mark after a reboot.

- [00131-semgrep-or-true-rule-is-blind-to-the-enclosed-form](00131-semgrep-or-true-rule-is-blind-to-the-enclosed-form/) - Not Started. The semgrep `|| true` rule misses the `$( cmd || true )` form; 18 live sites.

- [00129-semgrep-per-rule-coverage-is-invisible](00129-semgrep-per-rule-coverage-is-invisible/) - Not Started (one owner decision). The pattern gate's file count hides per-rule coverage gaps.

- [00128-qa-tool-abort-silences-thirty-gates](00128-qa-tool-abort-silences-thirty-gates/) - In Progress (owner decision on Phase 2). One absent dev-only dependency aborts `qa-all.bash` before about thirty gates run.

- [00127-docker-and-podman-inside-lxc](00127-docker-and-podman-inside-lxc/) - Dormant (parked by the owner). Docker and Podman inside the LXC system containers.

- [00121-run-log-secret-scrubber-and-token-scenario](00121-run-log-secret-scrubber-and-token-scenario/) - Dormant (parked by the owner). A fail-closed run-log secret scrubber and the `server-github-token` scenario.

- [00119-headless-github-ssh-443-input](00119-headless-github-ssh-443-input/) - In Progress (a run on a port-22-blocked box left). `RUN_BASH_GITHUB_SSH_443=1` for headless provisioning.

- [00118-ccy-selinux-enforcing-host](00118-ccy-selinux-enforcing-host/) - In Progress (an attended launcher run left). ccy works on an SELinux-enforcing host through relabelled mounts.

- [00117-vmtest-acceptance-script-version-gate](00117-vmtest-acceptance-script-version-gate/) - Not Started. An acceptance run records its guest checker's version and fails a mismatch.

- [00116-ccy-deploy-keys-and-forwarded-agent](00116-ccy-deploy-keys-and-forwarded-agent/) - In Progress (an attended `--ssh-agent` push left). ccy supports deploy-key remotes and a forwarded agent.

- [00115-playbook-shebang-runs-through-run-bash](00115-playbook-shebang-runs-through-run-bash/) - In Progress (a headless proof left). Every play's shebang routes it through run.bash.

- [00114-run-bash-single-play-mode](00114-run-bash-single-play-mode/) - In Progress (a run on a password-sudo box left). `./run.bash <playbook>` runs one play with the right become handling.

- [00113-ccy-ci-runner-implementation](00113-ccy-ci-runner-implementation/) - Moved to https://github.com/LongTermSupport/lts-agentic-ccy/issues/138; a fresh plan is made there. Was: Not Started. Build the non-interactive ccy CI runner that Plan 00068 specified.

- [00109-desktop-drift-detection-and-fedora-desktop-panel](00109-desktop-drift-detection-and-fedora-desktop-panel/) - In Progress (host tasks left). Desktop drift detection surfaced at login and in one `fedora-desktop` panel.

- [00104-suspend-aborts-on-dock-unplug-never-resuspends](00104-suspend-aborts-on-dock-unplug-never-resuspends/) - Blocked (needs the laptop and dock). Unplugging the dock aborts suspend and nothing re-suspends.

- [00098-encrypted-claude-transcripts-at-rest](00098-encrypted-claude-transcripts-at-rest/) - In Progress. Reduce the exposure of plaintext Claude Code transcripts.

- [00093-ccy-version-gate-covers-two-files-of-eight](00093-ccy-version-gate-covers-two-files-of-eight/) - Cancelled: Overtaken: the gate now takes its list from the Dockerfile's COPY sources. The gaps still open are lts-agentic-ccy#9 and #43. Was: Not Started. The CCY version gate covers two of eight files; widen and test it.

- [00092-ccy-child-claude-spawn-mode](00092-ccy-child-claude-spawn-mode/) - Moved to https://github.com/LongTermSupport/lts-agentic-ccy/issues/137; a fresh plan is made there. Was: Blocked (host deploy and `ccy --rebuild`). Opt-in mode for a ccy session to spawn authenticated child `claude` processes.

- [00089-ssh-handling-runner-token-guard](00089-ssh-handling-runner-token-guard/) - Moved to https://github.com/LongTermSupport/lts-agentic-ccy/issues/136; a fresh plan is made there. Was: Dormant (host image rebuild and live launch). An exported `GH_TOKEN` is used explicitly by a `--no-ssh` runner.

- [00088-claude-code-state-dir-stale-home-fact](00088-claude-code-state-dir-stale-home-fact/) - Dormant (downstream live re-proof). `claude_state_dir` comes from `user_login`, not a poisoned `HOME`.

- [00086-kernel-modules-absent-enumeration](00086-kernel-modules-absent-enumeration/) - Dormant (downstream live re-proof). A guest without `kernel-modules` no longer fails the kernel enumeration.

- [00074-grub-cgroup-check-reports-absence-it-cannot-prove](00074-grub-cgroup-check-reports-absence-it-cannot-prove/) - Blocked (host Task 3.3). run.bash's grub cgroup check aborts on a proven failure.

- [00073-headless-sudo-password-file](00073-headless-sudo-password-file/) - Dormant (host verification). `RUN_BASH_SUDO_PASSWORD_FILE` for headless runs with password sudo.

- [00072-ccy-assert-rootless-engine](00072-ccy-assert-rootless-engine/) - Moved to https://github.com/LongTermSupport/lts-agentic-ccy/issues/135; a fresh plan is made there. Was: Dormant (host desktop check). ccy refuses a container engine that is not rootless.

- [00069-plan-md-edited-in-place](00069-plan-md-edited-in-place/) - Not Started. State that `PLAN.md` is edited in place and narration goes to `JOURNAL/`.

- [00065-headless-server-cloud-base-blocker-fixes](00065-headless-server-cloud-base-blocker-fixes/) - Dormant (a fresh Cloud Base run). Fixes from the first headless run on Fedora Cloud Base.

- [00064-open-command-universal-file-opener](00064-open-command-universal-file-opener/) - Dormant (host deploy and live checks). `open`, one command for any file, directory or URL.

- [00063-headless-run-bash-server-cloud-provisioning](00063-headless-run-bash-server-cloud-provisioning/) - In Progress (in production use; token and SSH paths await a host run). Unattended headless `run.bash` provisioning.

- [00062-disk-reclaim-tui](00062-disk-reclaim-tui/) - Blocked (host tasks). `reclaim`, a confirm-first disk reclamation TUI.

- [00061-headless-server-provisioning](00061-headless-server-provisioning/) - Dormant (host acceptance run). Headless Fedora Server provisioning with a per-play scope gate.

- [00058-github-version-pin-updates](00058-github-version-pin-updates/) - Dormant (darktable bump and a host run). Bump every upstream version pin that is behind.

- [00056-displaylink-dock-hotplug-recovery](00056-displaylink-dock-hotplug-recovery/) - Dormant (needs a DisplayLink dock). Recover from a dock replug without logging out.

- [00055-container-process-watchdog](00055-container-process-watchdog/) - Dormant (host deploy and verify). A reporting-only watchdog for long-running container processes.

- [00054-github-ssh-443-host-level](00054-github-ssh-443-host-level/) - Dormant (host deploy and live test). One `GITHUB_SSH_443` signal across the host and ccy.

- [00053-fedora-44-fresh-install-audit](00053-fedora-44-fresh-install-audit/) - Dormant (needs a fresh Fedora 44 install). The first fresh-install host audit.

- [00051-ansible-lint-improvement](00051-ansible-lint-improvement/) - Dormant (owner to keep or cancel). ansible-lint compliance and FQCN across the playbooks.

- [00049-full-repo-audit](00049-full-repo-audit/) - In Progress (two deferred items and owner calls left). A full repository audit across ten dimensions.

- [00048-cc-token-source-parity](00048-cc-token-source-parity/) - In Progress (Phase 4 host deploy). Host `cc` gets ccy's named-token chooser.

- [00046-localhost-yml-leak-guard](00046-localhost-yml-leak-guard/) - In Progress (research done). A handler that blocks `gh` posts carrying `localhost.yml` values.

- [00045-project-personas-multi-tool-accounts](00045-project-personas-multi-tool-accounts/) - Dormant (owner's Phase 1 decision gate). A `project_personas` map driving several tools' accounts.

- [00041-remote-desktop-quick-toggle](00041-remote-desktop-quick-toggle/) - Dormant (host deploy and a test from a second machine). A quick-settings toggle for GNOME Remote Desktop.

- [00040-raw-clipping-scanner](00040-raw-clipping-scanner/) - Dormant (host probes and manual tests). `clip-scan` flags clipped Sony ARW files before import.

- [00039-ftp-camera-viewer-tui](00039-ftp-camera-viewer-tui/) - Dormant (host test matrix). Live preview modes for `ftp-camera`.

- [00038-musiccast-controller](00038-musiccast-controller/) - Blocked (owner reads `DECISION.md`). A MusicCast controller with Qobuz browse and play.

- [00037-image-watermarking-toolkit](00037-image-watermarking-toolkit/) - Dormant (owner to resume). A `watermark` CLI with visible marks and licence metadata.

- [00035-gh-multi-account-hardening](00035-gh-multi-account-hardening/) - Dormant (owner decision). Harden the fresh-install flow around gh accounts and SSH keys.

- [034-localhost-config-account](034-localhost-config-account/) - Dormant (owner to keep or cancel). Declare the config repo's GitHub account in `localhost.yml`.

- [032-compression-helpers](032-compression-helpers/) - In Progress (host re-run of acceptance left). `compress` / `uncompress` wrappers around `ouch`.

- [031-reliable-screen-sharing](031-reliable-screen-sharing/) - Dormant (owner go-ahead for Phase 3). Reliable screen-sharing alternatives on Wayland. Issue #17.

- [030-phpantom-lsp](030-phpantom-lsp/) - Dormant (owner go/no-go). PHPantom as the PHP language server instead of Intelephense.

- [029-rapid-raw-cloud-ai](029-rapid-raw-cloud-ai/) - Dormant (owner to schedule or cancel). RapidRAW generative AI on rented cloud GPUs.

- [028-fedora-screen-sharing](028-fedora-screen-sharing/) - Dormant (owner to keep or cancel). Fedora 43 Slack and Meet screen-sharing fixes.

- [026-repo-spring-cleaning](026-repo-spring-cleaning/) - In Progress (unscheduled since April). Repository cleanup outside ccy: status scripts and playbook hygiene.

- [023-hostname-based-inventory](023-hostname-based-inventory/) - Dormant (owner to keep or cancel). Ansible inventory keyed by machine hostname.

- [022-install-security-and-resilience](022-install-security-and-resilience/) - In Progress (blocked tasks). Install fixes from real-hardware kickstart testing.

- [018-fedora-kickstart-install](018-fedora-kickstart-install/) - Dormant (owner to close or retarget). The automated Fedora kickstart install pipeline.

- [014-whisper-model-manager](014-whisper-model-manager/) - Dormant (desktop tests). `wsi-model-manager`, a TUI for Whisper models.

- [007-speech-to-text-resource-leak-fixes](007-speech-to-text-resource-leak-fixes/) - Dormant (laptop tests, or cancel). Speech-to-text mic leak, truncation and paste fixes.

- [004-comprehensive-feature-documentation](004-comprehensive-feature-documentation/) - Dormant (owner to keep or cancel). User documentation for the major features.

## Completed Plans

- [00281-coordinator-procedure-from-field-practice](Completed/00281-coordinator-procedure-from-field-practice/) - The shipped `teamchat:coordinator` skill gains the procedures the most mature team's coordinator has proved in the field, made generic and checked by that coordinator, and fedora-desktop gets its own coordinator layer, `CLAUDE/Coordinator.md`, which `CLAUDE.md` points a coordinator at.

- [00277-owner-lightning-team-account](Completed/00277-owner-lightning-team-account/) - The owner's Lightning account for this repository's agent team, `fedora-desktop`, from one meta-deploy run: it finds the team-admin checkout, runs its bus-CA play's first pass and `owner-lightning.bash`, and hands the sign-in steps to meta-deploy's summary. The owner signed in on 2 Dec.

- [00178-agent-team-history-export](Completed/00178-agent-team-history-export/) - Exported and verified each v1 team's room history (JSON and Markdown with a digest: `teamchat-admin migrate export` and `export-verify`). The owner's read of it was cancelled with the second export, 2 Dec.

- [00228-consumer-install-without-github](Completed/00228-consumer-install-without-github/) - `./run.bash --consumer` sets fedora-desktop up for a non-coder: no GitHub account, the public repo over HTTPS, only plays with `audience: all`, via a Go `consumer-install`; attended only. VM-accepted (consumer 20 of 20, fresh 16 of 16, server-fast 13 of 13 at be1611132). The launcher, the route to a developer box and Tasks 6.1-6.4 moved to Plan 00242.

- [00198-gnome-text-editor-opens-a-new-window-on-the-current-workspace](Completed/00198-gnome-text-editor-opens-a-new-window-on-the-current-workspace/) - Opening a file from Nautilus opened it as a tab in the editor's existing window on another workspace (D-Bus activation). `play-gnome-shell.yml` writes a per-user desktop file with D-Bus activation off and `--new-window`, regenerated from the system file on every run. Deployed and accepted; the owner confirmed each file opens where they are.

- [00080-ccy-session-network-isolation](Completed/00080-ccy-session-network-isolation/) - Superseded by Plan 00232, never built. It decided on a network per ccy session. Plan 00232's default policy refuses the shared bridge's own subnet instead, so sessions cannot reach each other and `ccy --connect` keeps working.

- [00185-terminal-emoji-glyphs](Completed/00185-terminal-emoji-glyphs/) - Colour emoji in the terminal (#60): `play-fonts.yml` makes Noto Color Emoji the emoji fallback after the text fonts, moves Symbola after it for serif, and keeps the font caches readable by every user (rule `root-umask`). Host acceptance 19 of 19; the screen check is Plan 00219's.

- [00167-cc-refuses-to-start-outside-a-repo](Completed/00167-cc-refuses-to-start-outside-a-repo/) - `cc` outside a git working tree offers this machine's fedora-desktop checkout (`[Y/n]`) or refuses, and in a subdirectory starts at the repository's top, through the Go `cc-project-dir`. Issue #90. Deployed; host acceptance and the owner's `cc` checks passed.

- [00199-quick-markdown-viewer](Completed/00199-quick-markdown-viewer/) - A desktop viewer that renders a Markdown file nicely and opens quickly. Nothing existing fitted, so the owner had md-viewer built (its own repository, Go on Gio); a play installs it and makes it the `text/markdown` default. The owner uses it and closed the plan as working.

- [00183-prompt-shows-stale-tracking-ref](Completed/00183-prompt-shows-stale-tracking-ref/) - The git prompt never shows up-to-date against a stale tracking ref (#52): a stale-fetch mark (`git-fetch-age`) and a prompt fetch that can never ask for a passphrase (`git-prompt-fetch`). Deployed and accepted on the host, and seen in a real interactive shell.

- [00193-coral-adoption-audit](Completed/00193-coral-adoption-audit/) - Audit of the external agent-supervision project coral against ccy, ccy-sessions, ccy-teams, the agent bus and the hooks daemon. Recommendation: leave it and borrow ideas. The owner decided it is not useful here; coral goes on the repo watch list (Plan 00200).

- [00164-stt-enter-lost-after-focus-retake](Completed/00164-stt-enter-lost-after-focus-retake/) - When a dictation's window lost focus, the text was pasted back into it but the Enter did not send it. Both recorders wait for the window to keep focus before the paste and check it again before the Enter. Deployed; the owner confirmed Enter works.

- [00166-laptop-panel-stays-on-with-lid-closed-when-docked](Completed/00166-laptop-panel-stays-on-with-lid-closed-when-docked/) - Docked with the lid closed, GNOME kept the laptop panel live because `IgnoreLid=true` hid the lid from UPower. The play sets `IgnoreLid=false` and asserts UPower sees the lid; deployed and accepted. Undocked suspend rows waived by the owner.

- [00163-ccy-one-key-agent-forwarding](Completed/00163-ccy-one-key-agent-forwarding/) - ccy forwards one chosen key from the owner's ssh-agent through a filtering socket, never the whole agent, so a headless launch can use a passphrase-protected key with no prompt. Accepted on the host by Plan 00161: every seat launched headless on a passphrase key, and inside a seat the agent listed one key, refused changes and signed with it.

- [00157-cc-desktop-launcher-broken](Completed/00157-cc-desktop-launcher-broken/) - Bug: host `cc` stopped starting sessions. Triage found the wrapper, its libraries, the claude install and the credentials all sound; `cc` worked again once the session the boot restore had started (`cc --continue`) was gone. Likely cause, unconfirmed: claude's "No conversation found to continue" in that restored session. Left behind: a triage whose interactive-shell probe cannot hang, and a reaper for a hung run.

- [00151-container-clipboard-sharing](Completed/00151-container-clipboard-sharing/) - Ctrl+V image paste works inside ccy: `wl-clipboard` and a 5 s `wl-paste` guard in the shared image (container 2.41+), deployed with a 20-check acceptance and confirmed by the owner. LXC stays a documented manual recipe, as this repo has no LXC config under IaC.

- [00150-image-paste-cli](Completed/00150-image-paste-cli/) - Feature: `imgpaste <image>` prints a self-decoding bash block (WebP, base64, sha256) to paste into any Claude chat, so screenshots reach agents with no clipboard. Deployed by the new `play-cli-tools.yml`, the one play for small CLI utilities. Host acceptance 8 of 8.

- [00142-qa-tool-pin-does-not-converge-under-pipx-uv](Completed/00142-qa-tool-pin-does-not-converge-under-pipx-uv/) - `play-python.yml` could not move a QA tool at the wrong version onto its pin: under pipx's uv backend `install --force` re-runs `uv venv` on the existing venv, which uv refuses. An off-pin tool is now removed, installed fresh and re-pinned; reproduced offline and gated. Search: "A virtual environment already exists".

- [00145-ccy-key-menu-steers-away-from-keys-that-cannot-push](Completed/00145-ccy-key-menu-steers-away-from-keys-that-cannot-push/) - Bug fix: ccy's launch-time SSH key menu accepted a key its own push probe had just found cannot push. When any key can push, the menu now offers only those; the full list is behind `a`, and a key there that cannot push needs a `y`. CCY 3.71.0. Host-confirmed by the owner.

- [00079-podman-container-control](Completed/00079-podman-container-control/) - `podfreeze`: freeze and unfreeze Podman containers individually, as a CCY group, or by network, via `podman pause` — the one mechanism that works rootless. Renumbered from 00078 after two clones each handed out that number from a `--local` counter.

- [00140-agent-browser-sessions-leak](Completed/00140-agent-browser-sessions-leak/) - Agents leave browser sessions running and open new ones, and every session name is its own Chromium. Upstream's skill tells them to make one per task, and bare `close` shuts only one. A guard in the three browser commands refuses a new session while one is live (`CCY_BROWSER_MAX_SESSIONS`, default 1) and names the one to reuse or close.

- [00138-bash-history-and-ctrl-r](Completed/00138-bash-history-and-ctrl-r/) - Bash history is saved at every prompt, timestamped and unlimited in `~/.local/state/bash` (user and root), and Ctrl+R searches every terminal's history, ranking this directory's then this repo's commands first, via a builtins-only recorder (Atuin rejected). Deployed; acceptance 15/15.

- [00130-legacy-plan-scripts-lose-their-last-log-chunk](Completed/00130-legacy-plan-scripts-lose-their-last-log-chunk/) - `PlanWorkflow.md` taught `exec > >(tee "$LOG") 2>&1` and a plan-local `logs/` tree, both forbidden by PlanScriptStandards R4. The doc is fixed, and the ten scripts already written from it were converted and each run to its last line. The one it could not run, 00066's, was moot once that plan was cancelled.

- [00112-gnome-extensions-enabled-state-declared](Completed/00112-gnome-extensions-enabled-state-declared/) - Plan 00110's desktop scenario found a fresh install leaves every deployed GNOME extension INITIALIZED and none enabled (the enable races the shell's scan and its failure is hidden); make the enabled list declared, idempotent gsettings state and let the desktop scenario certify it.

- [00132-crashloop-killed-shell-then-greeter-suspended-on-ac](Completed/00132-crashloop-killed-shell-then-greeter-suspended-on-ac/) - A container crash loop exhausted the session D-Bus quota and killed `gnome-shell`, then the unmanaged GDM greeter idle-suspended the plugged-in machine. Both fixed and deployed; the watchdog now stops a runaway restart loop instead of only reporting it.

- [00133-ccy-auto-compact-window-default-and-daemon-check](Completed/00133-ccy-auto-compact-window-default-and-daemon-check/) - CCY sets `CLAUDE_CODE_AUTO_COMPACT_WINDOW=600000` for every session. The first attempt shipped `600k`, which the variable parses as 600 and floors to 100,000 — six times tighter than intended, and survivable enough to run for a week. Three review rounds were needed because the first two corrections were each wrong in turn.

- [00099-rclone-rc-auth-broke-unmigrated-clients](Completed/00099-rclone-rc-auth-broke-unmigrated-clients/) - Plan 00094 authenticated the rclone RC on a false premise, so three unmigrated clients got HTTP 401 and reported it as a dead mount for a week. One sourced credential library, every client migrated, plus the new `qa-deployed-drift.bash` gate. Re-deployed and ACCEPTED on the host, `COVERAGE: 9 of 9`.

- [00124-chrome-install-gpg-failure-on-upgraded-host](Completed/00124-chrome-install-gpg-failure-on-upgraded-host/) - The key was never missing: rpm 6 names `gpg-pubkey` packages by full fingerprint where the helper assumed a short id, so the lookup matched nothing and reported an absent key that was verifying packages throughout. ACCEPTED on the host, 23 assertions.

- [00075-fail-signal-discard-sweep-and-gate](Completed/00075-fail-signal-discard-sweep-and-gate/) - Sweeps repo-owned bash, Python and playbooks for one defect class — a command's failure silently converted into data and then trusted — and builds a gate that fails the build rather than advising. Closed after re-checking its last task: both hooks-daemon defects it meant to report upstream had since been fixed there.

- [00122-lxc-freeze-thaw-shared-with-podfreeze](Completed/00122-lxc-freeze-thaw-shared-with-podfreeze/) - `podfreeze` groups, previews and toggles Podman containers; LXC is a first-class engine here with no equivalent. Adds a sibling `lxcfreeze` — rootful, so a separate tool rather than a flag — on a shared library both tools source. ACCEPTED on the host: 12 of 12 checks, 33 assertions, 0 failed. `podfreeze`'s fzf picker remains the one path no gate exercises.

**Older completed plans** — everything beyond the most recent 30 — are in
[Completed/README.md](Completed/README.md), moved there verbatim. The retention window
keeps this index readable; the archive keeps the record whole.

## Cancelled Plans

- [009-claude-devtools](Cancelled/009-claude-devtools/) - Cancelled. `ccdt` removed completely at the owner's word; its play now only removes the old install.

- [013-claude-devtools](Cancelled/013-claude-devtools/) - Cancelled. A byte-identical copy of Plan 011; superseded by Plan 009.

- [011-claude-devtools](Cancelled/011-claude-devtools/) - Cancelled. A renumbered, never-started copy of Plan 009; superseded by Plan 009.

- [00066-ftp-camera-airbnb-wifi-and-hotspot-triage](Cancelled/00066-ftp-camera-airbnb-wifi-and-hotspot-triage/) - Two `ftp-camera` failures on untrusted WiFi: `--async-copy` stalling after the first frame, and a `--hotspot` IaC gap. CANCELLED by the owner with its HOST triage never run. The hotspot profile, `triage.bash` and `--debug-ftp` shipped. The retry loop has no confirmed cause.

- [027-contextual-shell-history](Cancelled/027-contextual-shell-history/) - Atuin for directory-aware recall. CANCELLED: superseded by Plan 00138; Atuin can only filter by directory, not rank, and its bash hook exposes command lines in argv.

- [00042-darktable-ai-features](Cancelled/00042-darktable-ai-features/) - Enable darktable's AI features via a source-built RPM and the upstream nightly AppImage. CANCELLED: the pre-release path never worked reliably, and darktable 5.6.0+ (Fedora 44 ships 5.6.1) decodes the Sony A7V natively, so the local rebuild and cameras.xml overlay are no longer needed. The AI playbooks were removed; `play-photography.yml` now enforces the darktable version floor and cleans up the retired install.

- [00100-ccy-token-usage-limits](Cancelled/00100-ccy-token-usage-limits/) - Show per-account usage in `ccy`'s token menu. CANCELLED on host evidence: all four stored tokens return 403 on `/api/oauth/usage`, because a setup-token lacks the `user:profile` scope and nothing client-side can mint it. The figures are reachable as `/v1/messages` response headers instead — taken up by Plan 00074.

- [012-fix-plugin-handlers](Cancelled/012-fix-plugin-handlers/) - Upstream bug in `claude-code-hooks-daemon`; bug report filed at `untracked/upstream-bug-report-plugin-handler-suffix.md`

- [00036-cc-ccy-parity](Cancelled/00036-cc-ccy-parity/) - Cancelled — superseded by Plan 00048. Was: bashrc include exporting `CLAUDE_CODE_NO_FLICKER` + `CLAUDE_CODE_DISABLE_MOUSE` on every host shell. Both vars independently obsoleted — NO_FLICKER dropped from ccy in commit a32c3d3 (Plan 00047 Path D), DISABLE_MOUSE now owned by Plan 00047. Per-invocation wrapper-script approach in Plan 00048 covers the remaining cc/ccy parity space.

## Archive

The `Archive/` directory contains legacy plans created before adopting the structured plan workflow:

- **ccb-browser-automation.md** - CCB browser automation implementation
- **ccyb.md** - CCY background service planning
- **speech-to-text.md** - Speech-to-text integration
- **workspace-names-overview.md** - Workspace naming conventions

These are preserved for reference but don't follow the current plan structure.

## Creating New Plans

See [PlanWorkflow.md](../PlanWorkflow.md) for complete instructions.

**Quick start** — use the scaffolding script (reads the authoritative git counter and creates the numbered folder atomically):

```bash
CLAUDE/Plan/mkplan.bash "my-feature"
```

Then add an index row for the new plan under **Active Plans** above. The `PLAN.md`
skeleton is rendered from the tracked, project-owned template
[`_TEMPLATE_.md`](_TEMPLATE_.md).

## Plan Workflow Integration

The hooks daemon enforces plan workflow standards:

- ✅ `plan_number_helper` - Directs plan creation through `mkplan.bash` and the authoritative git counter (replaced `validate_plan_number`, removed in daemon 3.53.0)
- ✅ `plan_time_estimates` - Blocks time estimates in plans
- ✅ `plan_workflow` - Provides guidance when creating plans
- ✅ `plan_qa_edit` / `plan_qa_commit_gate` / `plan_qa_sweep` - Lint plan-tree drift (status headers, row↔folder bijection, archive placement) at edit, commit, and session-start; policy under `plan_workflow.qa` in `.claude/hooks-daemon.yaml`

## References

- [PlanWorkflow.md](../PlanWorkflow.md) - Complete plan workflow documentation
- [CLAUDE.md](../../CLAUDE.md) - Project-level Claude configuration
