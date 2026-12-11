# Plan 00286 Task 3.2: image-leg review fixes

The four fixes an independent qa-reviewer asked for on `ci/286-image-leg-policy` (tip `879ad062b`).

## 1. The meta-deploy entry (blocking)

`CLAUDE/Plan/meta-deploy.list`, the `00286-machine-only-command-prefix` entry: the host leg's
verdict is the one to report. The image listing leg exits 2 naming the missing
`/opt/claude-yolo/base-path.manifest` until a ccy release writes it
([lts-agentic-ccy#162](https://github.com/LongTermSupport/lts-agentic-ccy/issues/162)), and the
image judging leg then fails for want of its listing. Relaunching ccy or rebuilding the image
does not change that. The "launch ccy and run it again" advice is gone. The entry still asks
nothing.

## 2. Every runtime linker is routed to the check

`TestEveryRealCommandClassLinkerRunsTheCommandClassCheck` in `src-go/qa/changed/realtree_test.go`
reads the live `src-go/command-classes.tsv` through `commandclass.Parse`. It then classifies each
distinct `runtime` value through the real `scripts/qa-routing.tsv`, as `qa-changed` does, and
requires the `command-class` check.

- Red: with `files/var/local/claude-yolo/entrypoint.sh` removed from the command-class routing
  row, the test failed and named that file.
- Green: with the row restored, the whole `qa/changed` package passed.

Limit: diff mode reruns this test when `qa-routing.tsv` changes, because that row runs the whole
Go gate. A change to the class table alone runs the `command-class` check, not this test. I
tried adding a `go` row for the table with package `qa/changed`, but the routing loader refuses a
row that matches only `src-go/` files ("go-qa's diff mode sees them"). Whether go-qa's diff mode
reruns `qa/changed` for a `.tsv` change under `src-go/` is not proven here. A full run always
covers it.

## 3. The gate reads a Dockerfile that no longer builds the shipped image

This is recorded in PLAN.md Task 3.2 and in the `command-class` section of CLAUDE/QA.md. The
follow-up is to move the image half of the check to the ccy repository, or mirror it there, after
the freeze. It is filed as
[#615](https://github.com/LongTermSupport/fedora-desktop/issues/615). The search found no
existing issue for it: #614 covers a different miss, the `ccy_command_dest` key.

## 4. npm arguments the gate cannot read

`npmGlobalPackages` (`src-go/qa/commandclass/discover.go`) now returns an error, which
`DiscoverNpm` prefixes with the Dockerfile line, for either of these:

- a word holding `$`
- a flag not in the known valueless set (`-g`, `--global`, `--no-fund`, `--no-audit`,
  `--ignore-scripts`, `--force`), unless it is written `--name=value`

The gate then exits 2 and cannot judge.

`TestDiscoverNpmRefusesAFlagValueAndAVariable` covers `--prefix /x`, `-C /x`, `$EXTRA` and
`${EXTRA}`. It was red on all four before the change and green after. The real tree stays green:
`COMMAND-CLASS-OK: 128 install(s)`.
