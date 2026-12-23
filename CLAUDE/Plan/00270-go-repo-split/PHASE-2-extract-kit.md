# Phase 2: extract kit (the leaf)

Detail moved out of [PLAN.md](PLAN.md) to keep it under the plan size limit. The task checkboxes stay in PLAN.md.

- [x] ✅ **Task 2.1**: A freeze gate here: a commit touching a tree listed in
  `src-go/extracted-trees.tsv` fails, naming the repository it now lives in. It is proved red,
  and the row is added before the extraction. Done: `scripts/qa-extracted-trees.bash` (Go:
  `src-go/qa/extractedtrees`), in `qa-changed` and `qa-all`; the 21 kit trees have their rows,
  and `--files src-go/internal/execx/exec.go` is refused naming `lts-agentic-go-kit`. The rows
  came after the import (Task 2.2), not before it: the import was made while this gate was
  unlanded, and one kit file changed here after it (`ttyecho_test.go`, `1c7a3d7d6`), carried to
  the kit by Task 2.4's commit there.
- [x] ✅ **Task 2.2**: Done in the kit repository: its initial commit `7e8e2e0` is the kit tree
  of fedora-desktop `a588f2e9e3df5291ad8ced8582810d22b4c08515` (on F44), gitleaks and the
  denylist scan green in its CI. Clean import, no history (Q2). A plan-folder script `extract.bash kit`
  copies the repository's paths, as they stand at one named fedora-desktop commit, into a
  clone of `lts-agentic-go-kit` at `${XDG_CACHE_HOME:-~/.cache}/fedora-desktop/plan-00270/lts-agentic-go-kit/`
  (outside the checkout since issue #697; made, or an
  existing clean one reused), on a new local `ci/extract`, never this checkout. It runs the
  private-names scan and gitleaks over that tree, and fails before any commit if either
  finds something or checked nothing. The tree is then committed as one signed initial commit
  whose message names the source sha. No `git filter-repo`, no `git subtree`, and no step for
  a human to run.
  - Status: [extract.bash](extract.bash) is written and its `--check` dry run passes end to
    end against a stand-in freeze list. It refuses a source commit not on `origin/F44`, a kit
    list that differs from the `groupKit` rows of `src-go/qa/rules/table.go` at that commit,
    a commit without the freeze-gate row (so Task 2.1 comes first), a clone folder that is
    not its own repository or clones another URL, and a clone that already has a local
    `ci/extract` (an earlier import is never reset). The report names what each check
    covered.
  - Open, for the plan to decide: `internal/gitx/trusted.go` names the fedora-desktop
    repository as a trusted one in a string, which no import check can see; it goes into the
    kit as it stands.
- [x] ✅ **Task 2.3**: In the new repository, from its first commits: the module path
  (`github.com/LongTermSupport/lts-agentic-go-kit`), imports rewritten by a Go tool over `go/ast` (never
  `sed`), and the CI in [CI.md](CI.md). The full hooks-daemon setup: the daemon installed, its
  config and handlers, and the planning workflow (`CLAUDE/Plan/`, `mkplan.bash`, plan QA), with
  a `CLAUDE.md` pointing at the shared rules. Then tag `v0.1.0`. Done there: the rewrite
  `8a1918f`, go-qa on amd64 and arm64 with the 39 generic rules, the cross build and public
  safety required on `main`, the daemon and planning workflow, and `v0.1.0` signed on the
  CI-green `ee63ff3`, resolving through the module proxy. Its GitHub release with checksums
  waits on the kit's release workflow (its Plan 00001 Task 3.1); a library pin needs only the
  tag and `go.sum`.
- [ ] ⬜ **Task 2.4**: The new repository's first plan carries `HANDOVER.md`: the fedora-desktop
  commit sha the code was taken from, the source paths and where each landed, and the exact
  commands to read its history in fedora-desktop (for example
  `git log --follow <sha> -- <path>` and `git blame <sha> -- <path>`, run in a fedora-desktop
  clone).
- [x] ✅ **Task 2.5**: Switch fedora-desktop over: `require` the pinned tag, `go mod vendor`,
  add a `go-deps.allowlist` row, and rewrite the imports with the same tool, while the old tree
  still sits beside it unused. Built: kit `v0.1.0` required and vendored with its allowlist
  row; go-import-rewrite (given `--skip DIR`, so the frozen kit trees keep their imports)
  moved 1047 files to the kit module; the project rules find a kit owner in the kit module
  (`kitHomes` in `qa/rules/table.go`, held to this plan's freeze rows by a test), since they
  matched owners by the `/internal/<pkg>` suffix only; the ccy image's `image-source-paths`
  regenerated, with the CCY and container versions bumped. Done: CI green on it (run
  47905372444, `0eed1f185`), on F44 since `9dd09a206`.
- [ ] 🔄 **Task 2.6**: Once the carve-out is proven (fedora-desktop builds from the new
  repository, no capability is lost, CI is green on F44, the aarch64 lane included), one plain
  deletion commit
  removes the moved tree from fedora-desktop, and the freeze gate's row (Task 2.1) goes in with
  it. Never a force-push or a history rewrite.
  - Acceptance: the Phase 1 checks again, `go list -deps ./...` naming the kit module at the
    pinned tag, and a commit to the deleted path refused by the freeze gate.
  - Status: the deletion commit is built on a work branch: the 21 kit trees removed (their 21
    freeze rows kept, so the gate refuses any file recreated under them: `--files src-go/internal/clock/x.go` is refused naming `lts-agentic-go-kit`), `go build` and
    `go vet` clean in both modules, `go list -deps ./...` naming the kit module at `v0.1.0`,
    `image-source-paths` unchanged when regenerated. Docs, comments and tests that named a
    deleted tree as a live package now name the kit's (history, red/green records and fixture
    worlds keep the old names). Defence Before Fix: two tests had gone hollow (an import guard
    in `teamchat/member/kit` and one in `teamchat/seat` matched the old paths, so a kit import
    passed them); `checkoutguards`' `TestNoLiteralNamesAnExtractedTree` now refuses any Go
    literal of this module naming an extracted tree by its old path, red on those two and a
    dead sweep exclusion, then fixed. Phase 1 checks: `go build` (both modules), the boundary
    rule's tests, and `qa-changed.bash` all pass, except its Go stage, which cannot run on arm64
    ([#426](https://github.com/LongTermSupport/fedora-desktop/issues/426)) and is judged by CI;
    the full `qa-all` and the `go-binary-suites.tsv` suites are CI's on the `ci/` branch. Follow-up:
    the QA module's twins of kit packages
    ([#577](https://github.com/LongTermSupport/fedora-desktop/issues/577)). `go.mod` tidied
    (the Charm modules now indirect), so CCY 3.124.708 and container 2.84.706. Under the
    teamchat freeze the deletion leaves the frozen teamchat trees byte-identical to F44 (landed
    on F44: `d33ef4a11`, in F44's history at `d7c487b70`; what is left of this task is only its
    F44-arm gate, below), so the
    two hollow guards there stay; by the owner's Q76 answer the sweep judges only deleted trees
    and skips files under a frozen tree still present (taken from `extracted-trees.tsv`, so the
    skip ends with the tree), and the fix lands upstream
    ([lts-agentic-teamchat#86](https://github.com/LongTermSupport/lts-agentic-teamchat/issues/86);
    [report](subagent-reports/261208-kitfreeze.md)). CI: green on
    the branch (run 47924818281) and the full run on F44 `9dd09a206` (47916707771). F44-arm's
    last QA run (`589acbba6`, 2 November, diverged from F44) failed, so that half of the gate
    is not met; it lands when the coordinator settles it
    ([report](subagent-reports/261207-phase2c-kit.md)).
  - Decision, the repo-boundary rule after kit leaves: the 21 `groupKit` rows of `repoGroups`
    go (`TestRepoGroupRowsExist` needs each row to be a directory), and no rule replaces them.
    An import of the kit module is outside src-go, so the rule never judges it, and it needs no
    judging: kit is the bottom of the order, so every group may import it, and a kit package
    cannot import a fedora-desktop one, because every package of src-go another module could
    import is `internal/`, which Go refuses. Mapping the kit module path onto `groupKit` was
    considered and dropped: it could only ever answer "allowed". `groupKit` itself stays (the
    rule's fixtures use it, and teamchat's rows may still need it until Phase 3). The
    reasoning is in the rule's doc and its GoProjectRules.md entry. `extract.bash kit` reads
    the rows at its source commit, so it still works for a commit before this one, and is
    unchanged.
