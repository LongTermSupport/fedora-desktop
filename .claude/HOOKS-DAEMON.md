# Hooks Daemon - Active Configuration

> Generated on 2026-12-22 (v3.80.14) by `generate-docs`. Regenerate: `.claude/hooks-daemon/bin/hooks-daemon generate-docs`

## Plan Mode

> Write plans DIRECTLY to project version control.

**Plan location**: `CLAUDE/Plan/{number}-{name}/PLAN.md`
**Next number**: Scan `CLAUDE/Plan/` (including `Completed/`) for highest number, increment.
**Workflow docs**: @CLAUDE/PlanWorkflow.md

The redirect handler intercepts `~/.claude/plans/` writes as a safety net only.

## Active Handlers

### PreToolUse (89 handlers)

| Priority | Handler | Behaviour | Description |
|----------|---------|----------|-------------|
| 9 | usage_pause_tool_gate | BLOCKING | Deny and halt the main thread's tools outside the pause allow-list while paused |
| 10 | ask_user_question_blocker | BLOCKING | Allow AskUserQuestion only when every question is prefix-justified |
| 10 | curl_pipe_shell | BLOCKING | Block curl/wget piped to shell commands |
| 10 | destructive_git | BLOCKING | Block destructive git commands that permanently destroy data |
| 10 | host_command_guard | BLOCKING | Deny the four commands of owner ruling A6 that reach past the project |
| 10 | lock_file_edit_blocker | BLOCKING | Block direct editing of package manager lock files |
| 10 | pip_break_system | BLOCKING | Block pip install --break-system-packages commands |
| 10 | sed_blocker | BLOCKING | Block sed used for file modification - Claude gets sed wrong and causes file destruction |
| 10 | sudo_pip | BLOCKING | Block sudo pip install commands |
| 10 | usage_spawn_cutoff | BLOCKING | Deny new sub-agent, workflow and background spawns near the usage limit |
| 11 | daemon_location_guard | BLOCKING | Prevent agents from cd-ing into .claude/hooks-daemon and running commands |
| 12 | absolute_path | BLOCKING | Require absolute paths for Read/Write/Edit tool file_path parameters |
| 13 | error_hiding_blocker | BLOCKING | Block error-hiding patterns in code written via Write or Edit tools |
| 13 | root_recursion_guard | BLOCKING | Block recursive scanners (grep -r, find, fd, rg, ...) rooted at ``/``/home/etc |
| 14 | artifact_publish_blocker | BLOCKING | Deny artefact publishing; allow read-only enumeration |
| 14 | issue_filing_gate | BLOCKING | Deny an upstream issue whose body nothing checked |
| 14 | project_containment | BLOCKING | Deny a write to a path named outside the repository root |
| 14 | secret_file_guard | BLOCKING | Deny any tool call that would put a protected file's contents into context |
| 14 | subagent_cron_delete_blocker | BLOCKING | Deny ``CronDelete`` inside a subagent; the coordinator is unaffected |
| 14 | subagent_worktree_write_guard | BLOCKING | Deny a subagent's write into a checkout other than the one it works in |
| 15 | dangerous_permissions | BLOCKING | Block chmod 777 and dangerous permission commands |
| 15 | pipe_blocker | BLOCKING | Block expensive commands piped to tail/head to prevent information loss |
| 15 | security_antipattern | BLOCKING | Block Write/Edit of files containing security antipatterns |
| 15 | tdd_enforcement | BLOCKING | Enforce TDD by blocking production file creation without corresponding test file |
| 15 | worktree_file_copy | BLOCKING | Prevent copying files between worktrees and main repo |
| 16 | write_clobber_guard | BLOCKING | Deny ``Write`` to an existing file that was not read this session |
| 17 | self_matching_process_probe | BLOCKING | Block a liveness probe whose pattern matches the shell running it |
| 18 | github_auto_close_keywords | BLOCKING | Deny git messages carrying GitHub auto-closing keyword references |
| 18 | scratch_keep_marker_guard | BLOCKING | Block every agent write route onto a file named `.scratch-keep` |
| 18 | write_protected_paths | BLOCKING | Deny any agent write to a configured path; reading is never denied |
| 19 | ancestry_preserving_merge | BLOCKING | Block every route that lands without a merge commit |
| 19 | scratch_cap_guard | BLOCKING | Deny a directory-creating command into scratch at the block cap |
| 20 | branch_pool_pressure_advisor | ADVISORY | Warn on tool calls as a branch pool fills toward the point where creation is refused |
| 20 | detached_head_commit_guard | BLOCKING | Refuse ``git commit`` on a detached HEAD, outside an operation that needs it |
| 20 | git_message_backtick | BLOCKING | Block a double-quoted git message whose backticks would be executed |
| 20 | git_stash | BLOCKING | Block or warn about git stash based on mode configuration |
| 20 | merge_to_main_approval | BLOCKING | Deny a merge into the main checkout's default branch while the key is on |
| 21 | host_seat_lane_guard | BLOCKING | Refuse a host-duty seat's test, build, lint or QA command |
| 21 | seat_terminal_wait_guard | BLOCKING | Deny EnterPlanMode while a teamchat seat is connected |
| 30 | plan_number_helper | BLOCKING | Detect bash commands attempting to discover plan numbers and provide correct answer |
| 30 | plan_status_snapshot | ADVISORY | Record a PLAN.md's pre-write status for `goal_injection` to consume |
| 30 | qa_suppression | BLOCKING | Block QA suppression comments across all supported languages |
| 31 | plan_journal_guard | BLOCKING | Deny a journal entry written by hand rather than through `mkplan.bash --journal` |
| 32 | subagent_full_qa_blocker | BLOCKING | Deny a declared full-suite QA run inside a sub-agent; the coordinator runs it |
| 34 | verification_result_gate | ADVISORY | Advise when a verifier's exit status is never consumed before a mutator |
| 35 | markdown_organization | BLOCKING | Enforce markdown file organization rules |
| 36 | bash_safe_mode | ADVISORY | Require a bash safety prelude on multi-statement Bash invocations |
| 36 | remote_docs_provenance | BLOCKING | Deny a remote-tree write whose content lacks valid provenance |
| 37 | remote_docs_routing | BLOCKING | Route a fetch to the vendored copy; warn when that copy is stale |
| 38 | lsp_enforcement | BLOCKING | Enforce LSP tool usage instead of Grep/Bash grep for symbol lookups |
| 38 | remote_docs_commit_gate | BLOCKING | Deny a commit that would enter an unattributed vendored document |
| 39 | reference_repo_freshness | BLOCKING | Gate a read of a governed reference repo on a cached freshness reading |
| 39 | resume_guard | BLOCKING | Gate a SendMessage that would cold-resume a large stopped agent |
| 39 | subagent_context_budget | BLOCKING | Advise a subagent past ``soft_tokens``; past ``hard_tokens`` allow only its handoff |
| 40 | branch_creation_guard | BLOCKING | Hold the open work branches to ``branches.wip.cap`` (the deny starts ``wip.creation_grace`` |
| 40 | gh_issue_comments | BLOCKING | Ensure gh issue view commands use --json with body and comments |
| 40 | gh_pr_comments | BLOCKING | Ensure gh pr view commands use --json with body and comments |
| 40 | global_npm_advisor | NON-TERMINAL | Advise on global npm/yarn package installations |
| 40 | long_running_command_guard | BLOCKING | Send a likely-long foreground Bash call to ``run_in_background`` |
| 40 | plan_time_estimates | BLOCKING | Block time estimates in plan documents |
| 42 | comment_changelog | BLOCKING | Block Write/Edit content that writes historical narrative into a comment |
| 42 | conflict_marker_commit_gate | BLOCKING | Deny a commit that would record a merge-conflict marker |
| 42 | installed_plugin_edit_advisor | ADVISORY | Say so when a write lands in an installed Claude Code plugin's files |
| 43 | comment_size | BLOCKING | Block/advise on over-long comments, tiered like plan-doc-size |
| 43 | plan_close_approval | BLOCKING | Deny an agent's terminal status flip of a PLAN.md while the key is on |
| 43 | staged_lint_gate | ADVISORY | Warn-first cheap-syntax-check backstop over staged files on git commit |
| 44 | plan_qa_commit_gate | ADVISORY | Warn-first cross-file plan QA gate on git commit |
| 44 | plan_qa_edit | BLOCKING | Blocking/advisory edit-time lint for plan documents |
| 44 | sensitive_content | BLOCKING | Block Write/Edit content matching configured public patterns or a secret word list |
| 45 | plan_workflow | ADVISORY | Provide guidance when creating plan files |
| 46 | agent_dispatch_recorder | NON-TERMINAL | Record ``name -> subagent_type`` for a NAMED dispatch, and every dispatch's tier row |
| 46 | agent_isolation_advisor | ADVISORY | Advise ``isolation: worktree`` when peers are already active in this checkout |
| 46 | scratch_unowned_entry | ADVISORY | Advise (or block) a write creating an entry directly in a scratch root |
| 47 | docs_qa_commit_gate | ADVISORY | Warn-first STAGED docs QA gate on git commit |
| 47 | docs_qa_edit | ADVISORY | Blocking/advisory EDIT-time lint for documentation-scoped files |
| 48 | dispatch_declaration | BLOCKING | Advise or (strict mode) require a file-handoff declaration on Task dispatch |
| 49 | guard_config_commit_gate | ADVISORY | Report, at commit time, a config change that weakens this project's guards |
| 50 | npm_command | ADVISORY | Enforce llm: prefixed npm commands and block direct npx tool usage |
| 50 | validate_instruction_content | BLOCKING | Validates content being written to CLAUDE.md and README.md files |
| 53 | github_issue_assignment_guard | BLOCKING | Deny issue-tied work on an unclaimed, foreign or unapproved issue |
| 55 | web_search_year | ADVISORY | Validate WebSearch queries don't use outdated years |
| 57 | daemon_docs_guard | ADVISORY | Warn when reading from the hooks-daemon internal CLAUDE/ docs directory |
| 59 | branch_reject_dispatch_gate | BLOCKING | Admit a branch-reject reviewer dispatch only on the daemon's prompt; else deny |
| 59 | merge_qa_advisor | ADVISORY | Advise the static checks to run before merging a work branch with no recorded green run |
| 60 | british_english | ADVISORY | Warn about American English spellings in content files (non-blocking) |
| 60 | review_round_advisor | ADVISORY | Advise from the ``advise_at``-th review dispatch on one plan or branch |
| 60 | spawn_rate_advisor | ADVISORY | Advise at the live-agent cap and near the five-hour limit; never deny |
| 60 | subagent_tier_advisor | ADVISORY | Advise a cheaper tier on an unchosen or up-overridden dispatch, and a floor below it |
| 60 | workflow_fanout_advisor | ADVISORY | Advise on a Workflow script's agent count, inherited sites and per-family ceiling |

### PostToolUse (22 handlers)

| Priority | Handler | Behaviour | Description |
|----------|---------|----------|-------------|
| 10 | validate_eslint_on_write | ADVISORY | Run ESLint validation on TypeScript/TSX files after write |
| 25 | lint_on_edit | BLOCKING | Run language-aware lint validation on files after Write/Edit |
| 26 | git_hooks_executable_fixer | NON-TERMINAL | Detect git's "not set as executable" hint and fix the hooks automatically |
| 27 | background_process_tracker | ADVISORY | Track backgrounded Bash processes and advise on watchdog/harvest (never kills) |
| 28 | command_hints | ADVISORY | Inject a rate-limited advisory HINT when a configured command is detected |
| 29 | recovery_cron_advisor | ADVISORY | Advisory handler that manages failsafe recovery cron across plan lifecycle |
| 30 | goal_injection | ADVISORY | Write a goal-intent signal when a plan TRANSITIONS to In Progress |
| 31 | markdown_table_formatter | NON-TERMINAL | Auto-format markdown tables after Write/Edit of .md files |
| 32 | budget_exhaustion_detector | ADVISORY | Advisory PostToolUse handler that flags budget-exhaustion messaging |
| 33 | branch_reject_agent_binder | NON-TERMINAL | Fill a review dispatch record's agent id from the Agent call's result |
| 33 | dispatch_model_recorder | NON-TERMINAL | Merge ``resolvedModel``, ``modelsUsed`` and ``agentId`` onto the dispatch's tier row |
| 33 | model_downgrade_recorder | ADVISORY | Publish Claude Code's own automatic model-downgrade record, silently |
| 34 | merge_qa_report | ADVISORY | Post-hoc plan/docs QA report over what a merge/pull/rebase just introduced |
| 35 | daemon_sync_after_merge | ADVISORY | Advise a restart when a merge/pull/rebase changed daemon config or handlers |
| 36 | cron_record_keeper | ADVISORY | Record every CronCreate and forget every CronDelete, silently |
| 37 | plan_fact_check_feed | ADVISORY | Feed plan edits to the debouncer so a burst yields one pending fact-check |
| 38 | operator_signal_notice | ADVISORY | Surface a pending operator signal as hook context, once per signal per agent thread |
| 39 | cleanup_after_merge | ADVISORY | Delete or advise deleting the branch a merge into the default just landed |
| 40 | branch_touch_recorder | ADVISORY | Write the creator and touch records of the branches a call created or changed |
| 41 | evacuation_recorder | ADVISORY | Keep the evacuations of this turn for destructive_git's same-turn check |
| 42 | scratch_inventory_refresher | ADVISORY | Start an inventory refresh after a directory-creating command into scratch |
| 44 | ci_state_reading | ADVISORY | Read a `gh` CI output as queued, stuck, pending or unknown. Advisory, never denies |

### SessionStart (41 handlers)

| Priority | Handler | Behaviour | Description |
|----------|---------|----------|-------------|
| 15 | disclosure_reset_session_start | NON-TERMINAL | Reset DisclosureTracker state for the firing agent on SessionStart |
| 47 | autonomy_notice | ADVISORY | State at session start that autonomy is off here, and why |
| 48 | coordinator_board | ADVISORY | Tell a coordinator seat where the board is: `teamchat status`. Advisory, never denies |
| 48 | coordinator_conduct | ADVISORY | Tell a coordinator seat its bus conduct, and what to re-read after a compaction |
| 48 | work_queue_rebrief | ADVISORY | List the agents the durable work queue records as still running |
| 49 | guard_config_drift | ADVISORY | Name any uncommitted change that weakens this project's guards |
| 50 | project_handler_load_checker | ADVISORY | Loudly alert at session start when project handlers failed to load |
| 51 | hook_registration_checker | ADVISORY | Validate hook registrations in Claude Code settings on session start |
| 51 | plugin_hooks_advisor | ADVISORY | Name the enabled plugins whose hooks run beside the daemon's |
| 52 | optimal_config_checker | ADVISORY | Check Claude Code environment for optimal configuration on session start |
| 53 | git_filemode_checker | ADVISORY | Warn when git core.fileMode=false is detected |
| 53 | pre_push_hook_gap_checker | ADVISORY | Warn when the daemon's pre-push hook is not in the effective hooks directory |
| 54 | gitignore_safety_checker | ADVISORY | Warn when required .claude/ paths are absent from .gitignore |
| 55 | suggest_status_line | ADVISORY | Suggest setting up daemon-based statusline on session start |
| 55 | version_check | ADVISORY | Check daemon version against latest GitHub release on new sessions |
| 56 | branch_sweep | ADVISORY | Summarise branches that need attention: unpushed, merged, dormant, over the cap |
| 56 | git_upstream_checker | ADVISORY | Full-fetch + configurable pull policy when a branch is behind upstream |
| 56 | scratch_sweep | ADVISORY | Create and announce this session's scratch directory |
| 57 | plan_qa_sweep | ADVISORY | Advisory SessionStart sweep over the plan tree (silent when clean) |
| 58 | ccy_supervisor_integrity | ADVISORY | Advisory: warn when the ccy supervisor is armed but its files are unsafe |
| 59 | deployed_artefact_drift | ADVISORY | Advise when a deployed daemon-owned file differs from its template |
| 59 | plan_workflow_asset_checker | ADVISORY | Advise when plan_workflow is enabled but its assets are not provisioned |
| 60 | contract_staleness | ADVISORY | Advise a vendored-contract refresh when Claude Code has moved on |
| 61 | skill_opportunity_detector | ADVISORY | TTL-gated advisory pointing at the ``skill-scan`` CLI |
| 62 | secret_file_hygiene_checker | ADVISORY | Advise (never block) unsafe on-disk state for existing protected files |
| 63 | model_fallback_detector | ADVISORY | Detect a safety-triggered model fallback from the session transcript |
| 64 | docs_qa_sweep | ADVISORY | Advisory SessionStart sweep over the documentation corpus (silent when clean) |
| 65 | tool_disable_advisor | NON-TERMINAL | Advise when a declared never-want tool is not disabled at source |
| 66 | monorepo_detector | ADVISORY | Advise when manifests exist below the repo root but not at it |
| 67 | config_optimisation_reminder | ADVISORY | Remind the agent when the config-optimisation review is stale |
| 68 | remote_docs_staleness | ADVISORY | Report vendored documents that are stale or no longer parse |
| 69 | lsp_noise_checker | ADVISORY | Advise when a project's LSP config lets noise into the diagnostics stream |
| 70 | failsafe_cron_session_advisor | ADVISORY | Advise establishing the failsafe recovery cron at session start |
| 70 | persistent_cron_assertor | ADVISORY | State the project's declared crons and instruct a CronList reconcile |
| 71 | reference_repo_sweep | ADVISORY | Fetch, safely fast-forward and record every governed reference repo |
| 72 | forge_settings_advisor | ADVISORY | Name GitHub settings that allow squash/rebase merges, linear history or force pushes |
| 72 | relay_binary_checker | ADVISORY | Warn when the relay is enabled but its binary is missing or cannot run |
| 72 | routine_qa_sweep | ADVISORY | Advisory SessionStart sweep over the Routine tree (silent when clean) |
| 72 | unproven_venv_advisor | ADVISORY | Name a running venv built for another lock, and list venvs not proven stale |
| 72 | workflow_linter_advisor | ADVISORY | Suggest actions-qa-ci when a project has workflows and none uses it |
| 73 | session_actions_directive | ADVISORY | Signal the ccy supervisor when a session starts with must-do items |

### PreCompact (2 handlers)

| Priority | Handler | Behaviour | Description |
|----------|---------|----------|-------------|
| 15 | disclosure_reset_pre_compact | NON-TERMINAL | Reset DisclosureTracker state for the firing agent on PreCompact |
| 20 | compaction_signal | NON-TERMINAL | Write a ``<session>.compacting`` signal on PreCompact for the supervisor |

### UserPromptSubmit (13 handlers)

| Priority | Handler | Behaviour | Description |
|----------|---------|----------|-------------|
| 9 | usage_pause_gate | BLOCKING | Record and enforce the usage pause on UserPromptSubmit |
| 20 | git_context_injector | CONTEXT | Inject current git status as context when user submits a prompt |
| 25 | standing_authorisations | ADVISORY | Inject the authorisations a project has recorded in its config |
| 37 | failsafe_cron_blockage_suppressor | BLOCKING | Suppress a delivered failsafe-cron tick while the session is stably |
| 38 | stop_failure_resolver | ADVISORY | Resolve this session's recorded StopFailure when it submits a prompt |
| 39 | limit_rebrief | ADVISORY | Re-brief after a usage-limit resume; name a background or teammate agent a limit killed |
| 41 | focus_mode_trigger | ADVISORY | Turn the session's focus mode on or off from the prompt; renew it on every human prompt |
| 43 | evacuation_turn_marker | ADVISORY | Start a new main-thread turn at each prompt |
| 44 | branch_pool_pressure_prompt | ADVISORY | Warn on prompts as a branch pool fills toward the point where creation is refused |
| 54 | owner_directives_register | ADVISORY | Replay the owner's recorded directives to a coordinator seat. Advisory, never denies |
| 55 | critical_thinking_advisory | ADVISORY | Periodically inject advisory context encouraging critical evaluation |
| 56 | idle_housekeeping_advisory | ADVISORY | After N consecutive no-op recovery ticks, advise a report-first |
| 58 | daemon_upgrade_detector | ADVISORY | Advise when the INSTALLED daemon version has changed underneath this process |

### PermissionRequest (2 handlers)

| Priority | Handler | Behaviour | Description |
|----------|---------|----------|-------------|
| 10 | auto_approve_reads | TERMINAL | Auto-approve read-only tool permission requests |
| 20 | seat_permission_prompt_guard | TERMINAL | Deny a permission request while a teamchat seat is connected |

### Notification (1 handler)

| Priority | Handler | Behaviour | Description |
|----------|---------|----------|-------------|
| 50 | quota_resume_recorder | ADVISORY | Record each ``quota_auto_resume_*`` notification, silently |

### Stop (9 handlers)

| Priority | Handler | Behaviour | Description |
|----------|---------|----------|-------------|
| 3 | owner_wait_stop_guard | BLOCKING | Refuse a coordinator's waiting stop until the owner was told, notifying, on the bus |
| 4 | idle_workable_issue_stop_gate | BLOCKING | Refuse a main-thread idle stop while a workable issue is cached and nothing runs |
| 5 | goal_loop_detector | NON-TERMINAL | Log a session's goal-loop cycles to the transition log; always allow |
| 6 | usage_pause_stop_gate | BLOCKING | Allow a paused session's stop only when its crons are exactly the resume cron |
| 7 | cron_stop_enforcer | BLOCKING | Block a Stop while a declared persistent cron was never created |
| 9 | background_task_recorder | NON-TERMINAL | Record a Stop's finished agent tasks for the live count; always allow |
| 9 | branch_stop_guard | BLOCKING | Main-thread Stop: judge the branches this session touched |
| 9 | teammate_reap_advisor | ADVISORY | Report the Stop payload's ``background_tasks`` count and name ``TaskStop`` |
| 15 | auto_continue_stop | TERMINAL | Intercept Stop events and enforce explicit stop reasons or auto-continue |

### SubagentStop (8 handlers)

| Priority | Handler | Behaviour | Description |
|----------|---------|----------|-------------|
| 7 | cron_subagent_stop_enforcer | BLOCKING | Block a SubagentStop while a declared persistent cron is missing |
| 8 | subagent_report_path_verifier | BLOCKING | Block a SubagentStop whose claimed report file does not exist |
| 9 | subagent_cache_aggregator | NON-TERMINAL | Record a stopping sub-agent's prompt-cache totals for the status line |
| 10 | subagent_report_persistence | NON-TERMINAL | Persist every stopping sub-agent's final reply to a gitignored file |
| 11 | subagent_handoff_gate | BLOCKING | Block an over-hard-budget subagent's stop until its handoff file exists |
| 12 | branch_subagent_stop_guard | BLOCKING | SubagentStop: judge the branches this sub-agent touched |
| 13 | branch_reject_verdict_recorder | NON-TERMINAL | Record a branch-reject reviewer's verdict from its final, clean stop |
| 15 | subagent_report_size_blocker | TERMINAL | Block a SubagentStop whose ``last_assistant_message`` is oversized |

### Status (18 handlers)

| Priority | Handler | Behaviour | Description |
|----------|---------|----------|-------------|
| 2 | multithread_indicator | NON-TERMINAL | Show this thread's rank among live Agent-View threads (``🧵 Y/X``) |
| 4 | environment_indicator | NON-TERMINAL | Show 💻 (desktop/host) or a container icon (🐳 docker / 📦 podman / 🧊 lxc) |
| 5 | git_repo_name | NON-TERMINAL | Show git repository name at start of status line |
| 6 | account_display | NON-TERMINAL | Display Claude account username in status line |
| 6 | host_hostname | NON-TERMINAL | Show ``@machine-name`` for the host this session is really running on |
| 10 | model_context | NON-TERMINAL | Format model name with effort level and colour-coded context tokens |
| 11 | downgrade_indicator | NON-TERMINAL | Surface a silent model-family downgrade (e.g. fable/opus -> lower) in the status line |
| 12 | context_sidecar | NON-TERMINAL | Write an observe-only context-state sidecar for the PTY supervisor |
| 13 | supervisor_indicator | NON-TERMINAL | Show whether the ccy PTY supervisor is overseeing the session |
| 14 | current_time | NON-TERMINAL | Display current local time in status line (24-hour format, no seconds) |
| 15 | prompt_cache_indicator | NON-TERMINAL | Render prompt-cache health as `main`, `⑂` and `Σ` background-coloured chips |
| 16 | usage_indicator | NON-TERMINAL | Show 5-hour and weekly subscription usage, colour-coded, with reset countdown |
| 17 | spend_meter | NON-TERMINAL | Render the running sub-agents, and any measurement failures in red |
| 18 | session_mode_indicator | NON-TERMINAL | Render this session's top session mode and how many more are active |
| 20 | git_branch | NON-TERMINAL | Show current git branch with magicmonty-style status icons if in a git repo |
| 25 | working_directory | NON-TERMINAL | Display working directory when it differs from project root |
| 28 | startup_cleanup | NON-TERMINAL | Show 🧹 briefly after daemon startup to indicate stale-file cleanup ran |
| 32 | upgrade_notifier | NON-TERMINAL | Show a daemon-upgrade-available indicator on the status line |

### WorktreeCreate (1 handler)

| Priority | Handler | Behaviour | Description |
|----------|---------|----------|-------------|
| 50 | worktree_create | TERMINAL | Create a git worktree at a semantic path and return its absolute path |

### WorktreeRemove (1 handler)

| Priority | Handler | Behaviour | Description |
|----------|---------|----------|-------------|
| 50 | worktree_remove | TERMINAL | Remove a worktree without loss, then delete its branch when proven merged |

### PostToolUseFailure (2 handlers)

| Priority | Handler | Behaviour | Description |
|----------|---------|----------|-------------|
| 10 | agent_terminated_early_failure_detector | ADVISORY | PostToolUseFailure advisory: surfaces a foreground Agent/Task dispatch killed by a harness usage limit |
| 20 | branch_reject_dispatch_releaser | NON-TERMINAL | Release a review dispatch record when its Agent call failed before any agent ran |

### StopFailure (1 handler)

| Priority | Handler | Behaviour | Description |
|----------|---------|----------|-------------|
| 50 | stop_failure_recorder | ADVISORY | Record each rate-limit or credential StopFailure, silently |

### Daemon Plugin (5 handlers)

| Priority | Handler | Behaviour | Description |
|----------|---------|----------|-------------|
| 8 | SystemPathsHandler | TERMINAL | Block Write/Edit operations on deployed system files |
| 10 | AnsibleEnforcementHandler | TERMINAL | Block direct system management commands - enforce Ansible deployment |
| 11 | HiddenGitMutationHandler | TERMINAL | Deny running an uncommitted script whose text holds a git mutation |
| 30 | HooksPathHandler | NON-TERMINAL | Warn at a new session's start when the repository's git hooks do not run |
| 35 | PlanDriftHandler | NON-TERMINAL | Advise at a session's start when another line holds a newer copy of a plan |

### Pseudo Nitpick (2 handlers)

| Priority | Handler | Behaviour | Description |
|----------|---------|----------|-------------|
| 10 | dismissive_language | ADVISORY | Detect dismissive language in assistant messages via nitpick pseudo-event |
| 20 | hedging_language | ADVISORY | Detect hedging language in assistant messages via nitpick pseudo-event |

## Quick Config Reference

**Config file**: `.claude/hooks-daemon.yaml`
**Enable/disable**: Set `enabled: true/false` under handler name
**Handler options**: Set under `options:` key per handler
