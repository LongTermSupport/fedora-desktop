## 10:36 · action · — — Phase 2 tooling: freeze gate and import rewriter built

Phase 2 tooling built ahead of the extraction (Tasks 2.1, 2.3, 2.5), plan state left to the coordinator.

- Freeze gate (Task 2.1): `src-go/extracted-trees.tsv` (header, no row), Go in `src-go/qa/extractedtrees` with command `qa-extracted-trees`, wrapper `scripts/qa-extracted-trees.bash`. A file added or modified under a listed tree fails, naming the repository; a deletion passes (Task 2.6 deletes the tree with the row). Wired into qa-all (`extracted-trees` row in `scripts/qa-gates.tsv`, base from `QA_BASH_LIMITS_BASE` or the merge-base with origin's default branch) and qa-changed (planned for a changed file under a listed tree, or when the gate's own files change; runs with qa-changed's base, or `--files`).
- Red/green: `TestAFrozenTreeRefusesAChangeAndPassesWithoutItsRow` (real git: one row and a change under the tree exits 1 naming the repository; the same change without the row exits 0), `TestDeletingAFrozenTreePasses`, and the qa-changed planning test `TestAChangeUnderAnExtractedTreePlansTheFreezeGate`.
- Import rewriter (Tasks 2.3, 2.5): `src-go/internal/importrewrite`, command `go-import-rewrite` (`--root`, repeatable `--map OLD=NEW`, `--dry-run`), go/parser plus go/format, longest prefix wins, sub-packages included, aliases and comments kept, every file parsed before any is written, golden fixtures under testdata.
- Not wired: the pre-commit hook (adding a call would grow a bash file on the ratchet); qa-changed and CI hold the gate.
