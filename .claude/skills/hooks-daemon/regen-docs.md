# Regenerate Generated Docs

Force-regenerate the daemon's generated documentation to its canonical form,
**without restarting the daemon**.

## Usage

A CLI verb, not a skill subcommand (Plan 00330 — the CLI name is the one
agents use). On a self-install the wrapper is `bin/hooks-daemon`:

```bash
.claude/hooks-daemon/bin/hooks-daemon regenerate-docs
```

It is also step 14 of the housekeeping pass, where it acts without
confirmation because it is idempotent (see [housekeeping.md](housekeeping.md)).

## What It Regenerates

Two artifacts are rewritten from live config + handler metadata in one shot:

1. **`.claude/HOOKS-DAEMON.md`** — the active-handler summary (priorities, behaviours,
   per-event handler tables). Same output as `generate-docs`.
2. **The `<hooksdaemon>` block in your project `CLAUDE.md`** — the active-handler
   guidance the daemon injects at startup. Surrounding user content is preserved;
   only the `<hooksdaemon>...</hooksdaemon>` section is replaced.

Both are written in the daemon's canonical (formatter-aligned) form, so a later
edit will not produce churn diffs.

## When to Use

- **Resolving a git merge/rebase conflict** that left conflict markers or stale
  content inside `.claude/HOOKS-DAEMON.md` or the `CLAUDE.md` `<hooksdaemon>` block.
  Run `regenerate-docs`, then stage the clean result — the regenerated content reflects
  your merged `.claude/hooks-daemon.yaml`, not either conflicting side.
- After hand-editing `.claude/hooks-daemon.yaml` when you want the generated docs
  refreshed but do **not** want to bounce the running daemon.
- Any time the generated docs have drifted from the live config.

## regenerate-docs vs restart

| Action            | Refreshes generated docs                 | Restarts daemon | Use when                                      |
| ----------------- | ---------------------------------------- | --------------- | --------------------------------------------- |
| `regenerate-docs` | Yes                                      | No              | Fixing/refreshing docs only (e.g. merge fix)  |
| `restart`         | `CLAUDE.md` block ONLY, on a home branch | Yes             | Applying config/handler changes to the daemon |

A `restart` regenerates **only** the `<hooksdaemon>` block in `CLAUDE.md`, and
the daemon never commits it: the block is written into the working tree and you
commit it with your work (SessionStart says so while it is uncommitted). On a
work branch the restart writes it. On a home branch (`branches.home`, default
the default branch) it writes only in `branches.mode: single-branch`; in the
default feature-branch mode it leaves the block alone and SessionStart reports a
stale block (recomputed at each SessionStart, so it goes away once the block is
current). A linked worktree is left alone, and so is a detached HEAD or an
unresolved home, which asks you to set `branches.home` at SessionStart.
`regenerate-docs` writes the block, uncommitted, on a work branch, in
single-branch mode and in a linked worktree; run it on a work branch and commit
the result there. On a feature-branch-mode home branch, on a detached HEAD or
where no home resolves it refuses and exits non-zero. `branches.home_commit` is
deprecated and has no effect. A restart never
rewrites `.claude/HOOKS-DAEMON.md`. That is deliberate: the file's
`> Generated on … (vX.Y.Z)` line records the version the project's tracked
assets were deployed from, and the upgrade reads it, so a restart must not
restamp it. The cost is that a handler added in-repo refreshes one artefact and
leaves the other stale. The daemon's own repository catches that with a QA
check (`scripts/qa/check_generated_doc_drift.py`); a client project has no such
check.

`regenerate-docs` is the only command that refreshes BOTH, which makes it the
one to run after adding or removing a handler — not just after a merge
conflict.

## Options

```bash
.claude/hooks-daemon/bin/hooks-daemon regenerate-docs --project-root PATH   # a linked worktree on a work branch
.claude/hooks-daemon/bin/hooks-daemon regenerate-docs --include-disabled   # list disabled handlers in HOOKS-DAEMON.md
.claude/hooks-daemon/bin/hooks-daemon regenerate-docs --output PATH         # alternate HOOKS-DAEMON.md output path
```

A project that keeps its home branch in the main checkout and works only in linked
worktrees runs the first form from the main checkout. The worktree has no daemon of
its own and needs none: the one installed in the main checkout writes both files into
the worktree, and nothing in the main checkout changes.

## Verify

```bash
git diff -- .claude/HOOKS-DAEMON.md CLAUDE.md
```

The diff should show only the regenerated, conflict-free content. If `CLAUDE.md`
was changed, the daemon leaves the regenerated `<hooksdaemon>` block
uncommitted in the working tree (it never commits CLAUDE.md); commit it with
your work.
