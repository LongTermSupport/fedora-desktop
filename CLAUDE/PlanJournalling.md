# Plan Journalling

> **Reference, not gospel.** This document describes how the hooks daemon
> supports per-plan journalling. It is deliberately copy-and-customisable:
> a client project can adopt it verbatim, tune the conventions to taste, or
> replace the narrative wholesale — the only hard contract is the small set
> of **daemon-enforced** rules called out in the POLICY section at the end.

## Why journal a plan?

`PLAN.md` captures **what** the work is and **why** — goals, tasks, decisions,
success criteria. It is a living *specification*, curated and rewritten as the
plan evolves. What it structurally cannot hold is the **linear time-series of
what actually happened**: the findings, the dead-ends, the in-flight decisions,
the hand-off state a future agent needs to pick the work back up.

A **journal** is that stream. Each plan folder gains a `JOURNAL/` sub-directory
holding one write-once file per entry, grouped in a folder per day. The journal grounds future agents in ways
`PLAN.md` cannot — especially **roads not taken** (why an approach was
abandoned) and **hand-off context** (where the last session left off).

| Question                              | Look in    |
| ------------------------------------- | ---------- |
| What are we building and why?         | `PLAN.md`  |
| What tasks remain? What's the status? | `PLAN.md`  |
| What did we try at 14:00 that failed? | `JOURNAL/` |
| Where did the last session hand off?  | `JOURNAL/` |
| Why was option B rejected mid-flight? | `JOURNAL/` |

Two diaries would drift; one specification (`PLAN.md`) plus one activity log
(`JOURNAL/`) stay coherent.

## Layout

```
CLAUDE/Plan/NNNNN-name/
  PLAN.md
  JOURNAL/
    YYYY-MM-DD/                    # one folder per UTC day with activity
      HHMMSSZ-<category>-<hex>.md  # one file per entry
      HHMMSSZ-<category>-<hex>.md
    NNNNN-Journal-YY-MM-DD.md      # legacy day-file (read; written only to resolve a merge conflict)
```

- `JOURNAL/` is an upper-case landmark sibling of `PLAN.md`, **inside** the plan
  folder — so archiving a plan (`git mv` into `Completed/`) carries the journal
  for free.

- Entry files are named `HHMMSSZ-<category>-<hex>.md` inside a `YYYY-MM-DD`
  folder, both UTC. The time sorts the folder; the hex suffix keeps two writers
  in the same second apart.

- **One file per entry.** An entry file is written once and never opened again,
  so two branches journalling the same day add different files and cannot
  conflict. A day with no activity has **no folder**.

- **Legacy day-files** (`NNNNN-Journal-YY-MM-DD.md` directly in `JOURNAL/`, one
  per day with entries appended) remain in older plans. They are read alongside
  the entry files and never migrated. No entry is added to one. The one write
  is a merge conflict in a day-file, which two branches appending the same day
  can still cause: resolve it with
  `CLAUDE/Plan/mkplan.bash --resolve-conflict <day-file>`, which writes the
  union of both sides' entries in time order and stages the file. A hand edit
  cannot resolve it, and `git checkout --ours`/`--theirs` drops the other side's
  entries.

- `mkplan.bash` scaffolds `JOURNAL/` plus a seeded `plan scaffolded` entry file
  automatically when a `_JOURNAL_TEMPLATE_.md` is present in the plan directory.

- **`mkplan.bash --journal` is the only way to add an entry.** It reads the
  clock itself in UTC and writes the heading, so no caller ever supplies a time:

  ```bash
  CLAUDE/Plan/mkplan.bash --journal <plan-number> <category> <body-file> \
      [--ref R] [--title T]
  ```

  Write the body (no heading) to a fresh file in your scratch session directory
  first; `mkplan.bash --help` prints the full usage. The daemon's
  `plan_journal_guard` (rule `R-JOURNAL-HAND-WRITTEN-ENTRY`) **denies** an entry
  written by hand and any change to an existing journal file, by `Write`, `Edit`
  or Bash. What it denies and allows is owned by
  [PlanWorkflow.core.md](core/PlanWorkflow.core.md#journal-entries-mkplanbash---journal-is-the-only-way);
  `hooks-daemon explain-handler plan_journal_guard` prints it.

## Entry grammar

Each entry is a heading with a fixed grammar followed by a free markdown body:

```
## HH:MM · CATEGORY · REF   [— optional short title]
```

- **`HH:MM`** — UTC 24-hour time written by `mkplan.bash --journal` (the date
  is the folder name, also UTC), matching the file name's `HHMMSS` prefix. An
  entry file holds exactly one heading and is UTC by construction. A legacy
  day-file records its zone with a sentinel line in its preamble:

  ```
  _Scaffolded by `mkplan.bash`; timestamps in this file are UTC._
  ```

  A legacy day-file **without** that line predates the sentinel: its times are
  local with the zone unrecorded (never rewritten, never migrated). The
  daemon's `journal-entry-future-dated` check reads that line to decide which
  clock to judge a day-file's timestamps by; times run monotonically down a
  day-file.

- **`CATEGORY`** — one of a small fixed core set:
  `action` · `finding` · `decision` · `thought` · `blocker` · `handoff` ·
  `correction`. `mkplan.bash --journal` accepts exactly these seven and
  rejects any other.

- **`REF`** — optional task/phase reference (`T2.1`, `P2`, or `—` for none).

- Separator is the middot `·` (U+00B7).

Bodies may embed fenced logs, diffs, or code snippets — put a one-line takeaway
*above* the fence so a skim reader gets the point without expanding it.

### Append-only discipline

A journal is **append-only**. New entries are new files; earlier entries are
never edited, moved or removed. This is a rule about the journal only: `PLAN.md` is edited in place
([PlanWorkflow.md](PlanWorkflow.md#planmd-is-edited-in-place-append-only-is-a-journal-rule)). **Corrections are new entries**, not rewrites — if you got
something wrong at 09:00, add an 11:00 `correction` entry that names it:
`mkplan.bash --journal <plan-number> correction <body-file> --ref 09:00` (or
`--ref <YY-MM-DD/HH:MM>` for an entry of an earlier day, in its entry folder or a
legacy day-file; the `--ref` is required and must name an existing entry,
otherwise the script writes nothing). This keeps the log an honest record of
what was believed when.

**This repo's rule is narrower than the daemon's `journal-entry-ordering`
remediation.** That advisory leads with a `correction` entry, but still allows
*"Only if the out-of-order entry is NOT yet committed may you move it back to
its chronological slot instead, keeping its text unchanged"*. Do not take that
fallback here: moving an entry is an edit to an earlier entry, which is the one
thing this section forbids. Disclose the misordering in a new `correction` entry
whose `--ref` names the misordered entry instead: an entry named by a
`correction` of the same day no longer counts for `journal-entry-ordering`, so
the advisory clears without any move. An advisory that stays red is a smaller cost
than a log that can be rearranged, because the whole value of the log is that nobody
can go back and tidy what they believed at the time.

### Hand-off convention

The resumer's entry point is the **newest entry file** (the last file of the
newest date folder; a legacy day-file dated later wins). End a
work session with a `handoff` entry naming what's done, what's next, and any
in-flight state — so the next agent (or the failsafe recovery cron) can resume
without re-deriving context.

## Good vs. noise

Journal **meaningful events**, not every tool call. The log is a narrative a
human or agent reads to reconstruct the work — not a keystroke trace.

**Good** (worth an entry):

```
## 14:05 · finding · T1.4 — append-only check can't use try/except-return
The error_hiding audit flags `return None` inside `except`. Fixed by splitting
regex-match (guard-clause None) from calendar validity (precondition via stdlib
`calendar`), so no ValueError is ever caught. QA error_hiding now clean.

## 15:20 · decision · T1.6 — grandfather at plan number, not date
Chose number threshold (≥163) over a date cutoff for `journal-folder-present`:
survives clean across branches and needs no git query. Legacy plans below the
threshold are never nagged.
```

**Noise** (do not journal):

```
## 14:06 · action · — ran pytest      ← tick-spam; only log a meaningful result
## 14:07 · action · — read a file     ← not an event
## 14:08 · thought · — hmm            ← empty; say something or omit
```

Cadence is a *convention*: journal when something is worth grounding a future
agent on. It is never enforced per-tool-call — the daemon never turns
journalling into a heartbeat.

## Lifecycle touchpoints

| When                         | Do                                                                                         |
| ---------------------------- | ------------------------------------------------------------------------------------------ |
| Plan created (`mkplan.bash`) | `JOURNAL/` + a seeded entry file scaffolded; add an `action` entry with `--journal`        |
| Work happens                 | Append `action`/`finding`/`decision`/`blocker` entries with `mkplan.bash --journal`        |
| A day rolls over             | Nothing to do: `--journal` creates the new `YYYY-MM-DD/` folder with the day's first entry |
| Session ends / context low   | Append a `handoff` entry naming next steps, with `mkplan.bash --journal`                   |
| Plan archived                | `JOURNAL/` moves with the folder automatically                                             |

## Notes & Updates migration

Historically the blow-by-blow stream was crammed into `PLAN.md`'s
`## Notes & Updates` section, which strained the file and got compressed away.
Going forward, that stream lives in `JOURNAL/`; `PLAN.md` keeps only a thin,
curated `## Delivery & Milestones` stub (milestone lines + delivery commit
hashes for the completion checklist). Legacy plans that still carry
`## Notes & Updates` are never rewritten — the change applies to new material.

---

## POLICY vs CONVENTION

Everything above is **convention** you can tune, **except** the small set of
rules the daemon actually checks. They are governed by `plan_workflow.qa.journal.*`
in `.claude/hooks-daemon.yaml`. Two of them deny rather than advise:
`plan_journal_guard`, a handler (see [Layout](#layout)), and the
`journal-dayfile-is-today` check, which ships `block` through its own
`today_only_mode` knob. The other checks ship **ADVISE** (they add context, they
do not block).

### Daemon-enforced (POLICY)

| Check                         | Stage         | What it checks                                                                                                                                                                          | Knob                              |
| ----------------------------- | ------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | --------------------------------- |
| `journal-dayfile-naming`      | edit + sweep  | a day-file matches `NNNNN-Journal-YY-MM-DD.md` with the right plan number and a real date; an entry file sits in a real `YYYY-MM-DD` folder and matches `HHMMSSZ-<category>-<6 hex>.md` | `mode`                            |
| `journal-dayfile-is-today`    | edit + commit | an EXISTING journal file is never edited (a legacy day-file or an entry file); at commit, a staged change or deletion of an entry file                                                  | `today_only_mode` (ships `block`) |
| `journal-append-only`         | edit          | a legacy day-file edit only appends — never rewrites/removes earlier entries                                                                                                            | always advise                     |
| `journal-entry-ordering`      | edit + sweep  | entry times increase within a day; an entry named by a same-day `correction` is left out                                                                                                | `mode`                            |
| `journal-entry-future-dated`  | edit          | no entry is stamped more than 30 minutes ahead of the clock (UTC for entry files and sentinel day-files, local for legacy ones)                                                         | `mode`                            |
| `journal-entry-with-progress` | commit        | a commit that changes a plan's `PLAN.md` tasks stages a journal entry for that plan; plans below `grandfather_before` are skipped; always advise                                        | `grandfather_before`              |
| `journal-completion-entry`    | commit        | a commit that flips a plan to Complete, Cancelled or Superseded stages a closing journal entry; off unless `enforce_on_completion` is true; always advise                               | `enforce_on_completion`           |
| `journal-folder-present`      | sweep         | an In-Progress plan ≥ `grandfather_before` has a `JOURNAL/`                                                                                                                             | `grandfather_before`              |
| `journal-freshness`           | sweep         | a plan's newest journal date (entry folder or day-file) isn't older than `freshness_days`                                                                                               | `freshness_days`                  |

Configuration block (defaults shown):

```yaml
plan_workflow:
  qa:
    journal:
      enabled: true          # master switch for all journal checks
      mode: advise           # advise | block | off (naming, ordering, future-dated)
      today_only_mode: block # advise | block | off (journal-dayfile-is-today)
      dir_name: JOURNAL       # journal sub-directory name
      freshness_days: 3       # nag a quiet JOURNAL/ sooner than plan staleness
      enforce_on_completion: false # journal-completion-entry
      grandfather_before: 0   # plans below this number are never nagged for a JOURNAL/
```

Set `grandfather_before` to the plan number at which your project adopted
journalling, so pre-existing journal-less plans are never nagged (no backfill).

### Client-tunable (CONVENTION)

Cadence, hand-off style, the `## Delivery & Milestones` stub, and everything in
the narrative sections above are yours to adapt. The checks above and their
knobs are enforced, and so is `plan_journal_guard`. The heading grammar
(category set, middot separator) is written by `mkplan.bash --journal`, so it is
fixed while the guard is on.
