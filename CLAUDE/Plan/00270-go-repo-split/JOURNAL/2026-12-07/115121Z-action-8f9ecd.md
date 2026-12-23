## 11:51 · action · — — extract.bash: the review's findings fixed

The qa-reviewer blocked the first `extract.bash kit` (Task 2.2). Its blocking finding was in the
plan library, not the script: `plan_deploy_leg` ran each leg as an if-condition, so bash
ignored `set -e` inside the leg and a failed clone, fetch, commit or grep in the middle of a
leg still ended in "all legs OK". The library now runs a deploy leg as a plain statement
under the caller's `set -e` (library 1.5.0, its own commit, with a red/green test in
`scripts/test-planlib.bash`).

The script itself now:

- refuses a source commit that is not on `origin/F44`;
- refuses a kit list that differs from the `groupKit` rows of `src-go/qa/rules/table.go` at
  that commit;
- refuses a commit without a freeze-gate row for the kit repository in
  `src-go/extracted-trees.tsv`, so Task 2.1 has to land first;
- refuses a clone folder that is not its own repository or clones another URL, and one that
  already has a local `ci/extract`, where it used to reset that branch with `checkout -B` and
  drop an earlier import commit;
- fails a private-names scan that checked nothing (the tool says SKIPPED and exits 0 with no
  term list), and gitleaks output that does not say what it scanned;
- signs the import commit and checks the signature is there;
- honours `--check` as a dry run: every check runs, and nothing is cloned, branched or
  committed;
- writes a report that names what each check covered.

A `--check` run against a stand-in freeze list passed end to end: 21 units, 128 files, 88
import paths checked, private-names against 27 terms, and gitleaks found no leaks. The real
script stops at step 1 today, because the freeze list does not exist yet.

Still open: `internal/gitx/trusted.go` names the fedora-desktop repository in a string, which
no import check can see. That is for the plan to decide.
