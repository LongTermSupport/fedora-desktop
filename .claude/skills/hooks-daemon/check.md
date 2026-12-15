# Hooks Daemon Environment Check

Run a verbose, on-demand audit of the Claude Code environment and daemon
configuration.

## Usage

A CLI verb, not a skill subcommand (Plan 00330). On a self-install the
wrapper is `bin/hooks-daemon`:

```bash
.claude/hooks-daemon/bin/hooks-daemon check
```

## What It Reports

SessionStart is deliberately quiet — it only surfaces things that need action
(a daemon update, a missing `.gitignore` entry). `check` is where you get the
full picture on demand:

- **Claude Code configuration** — each optimal setting with its current value,
  and for anything sub-optimal: why it matters, how to fix it, where to set it,
  and a docs link. Covers:
  - Agent Teams (`CLAUDE_CODE_EXPERIMENTAL_AGENT_TEAMS`)
  - Code Mode (`CLAUDE_CODE_EXPERIMENTAL_CODE_MODE`) — `[INFO]` only: reports
    requested or not requested (only the session itself can confirm a REPL
    tool is offered), is left out of the N/M optimal count, and shows a "to try
    it" hint when not requested. An experimental opt-in, never a
    misconfiguration.
  - Effort Source — `[WARN]` when `CLAUDE_CODE_EFFORT_LEVEL`, or a top-level
    `effortLevel` in the project or local settings file, pins one level on
    every model and overrides the per-model `modelSettings` levels. It never
    recommends a level: effort is settings.json's call.
  - Extended Thinking (`alwaysThinkingEnabled`)
  - Max Output Tokens (`CLAUDE_CODE_MAX_OUTPUT_TOKENS`)
  - Auto Memory (`CLAUDE_CODE_DISABLE_AUTO_MEMORY`)
  - Bash Working Directory (`CLAUDE_BASH_MAINTAIN_PROJECT_WORKING_DIR`)
  - Idle Compaction (`idleCompaction`; fails on `idleCompaction: false`,
    `autoCompactEnabled: false`, or `DISABLE_AUTO_COMPACT`, `DISABLE_COMPACT`,
    `FORCE_PROMPT_CACHING_5M`; interactive sessions on the one-hour cache,
    Claude Code 2.1.290 or later)
  - Idle Compaction Threshold (`CLAUDE_CODE_IDLE_COMPACT_MIN_TOKENS`) —
    `[WARN]` when idle compaction is on and the variable is unset (default
    200000\) or above 100000, the lowest value Claude Code accepts. The fix
    text adds `"env": {"CLAUDE_CODE_IDLE_COMPACT_MIN_TOKENS": "100000"}` to
    `~/.claude/settings.json`; an explicit value is never overwritten.
- **Container runtime** — docker / podman / lxc / generic, or desktop/host.
  (Also shown continuously by the status-line environment icon.)
- **Git `core.fileMode`** — warns when `false` (hooks can lose their exec bit).
- **Hook registration** — drift between `settings.json` and
  `settings.local.json`.

## Example Output

```
Hooks Daemon — Environment Check

Claude Code configuration: 4/6 optimal
  [OK  ] Agent Teams: CLAUDE_CODE_EXPERIMENTAL_AGENT_TEAMS='1'
  [INFO] Code Mode: not requested (experimental opt-in)
         Fix:   To try it: export CLAUDE_CODE_EXPERIMENTAL_CODE_MODE="1"
  [OK  ] Effort Source: no model has an explicit effort level, so each runs at its own default
  [OK  ] Extended Thinking: alwaysThinkingEnabled=True
  [MISS] Max Output Tokens: Not set (default: 32000)
         Why:   ...
         Fix:   Set environment variable: export CLAUDE_CODE_MAX_OUTPUT_TOKENS="64000"
         Where: ~/.bashrc, ~/.zshrc, or settings.json env section
         Docs:  https://code.claude.com/docs/en/settings
  [OK  ] Auto Memory: Enabled (default)
  [MISS] Bash Working Directory: Not set
         ...

Container runtime:
  In a podman container

Git core.fileMode:
  true (OK)

Hook registration:
  OK — all hooks registered correctly in settings.json
```

## Notes

- The audit is **advisory** — it always exits `0` and never blocks.
- It reuses the SessionStart handlers' own check logic, so the report and the
  (quiet) session-start advisories stay in sync — a single source of truth.
- The quick "is it running?" question is the routed `health` subcommand
  (see [health.md](health.md)); `check` is the verbose audit behind it.
