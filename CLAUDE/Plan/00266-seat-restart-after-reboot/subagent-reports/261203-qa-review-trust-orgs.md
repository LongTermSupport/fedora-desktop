## QA Review: effd39184..b87766334 (Plan 00266, #471 "trust by org"), worktree `<worktree>`

**Verdict**: FIX-BEFORE-MERGE (one piece of plan drift; the code change is clean)

### Blocking

None.

### Should fix

1. **PLAN.md still describes the old admin-only policy**: `<worktree>/CLAUDE/Plan/00266-seat-restart-after-reboot/PLAN.md:125` reads "the play derives the default list from `github_accounts` (users, organisations they administer, alias hosts)". The commit added a JOURNAL decision entry but left PLAN.md unchanged. That sentence now contradicts the play, the docs and meta-deploy.list. Under the Plan Commit Rule, PLAN.md has to say what the code does now. Fix: change it to "organisations they are an active member of", with a pointer to the #471 decision entry (`JOURNAL/2026-12-03/115156Z-decision-3c2ee1.md`).

### Nits

None worth raising.

### Checked and clean

- **Verification exercises the real code path.** The test loads the task by its `register` name, under ansible-playbook's own interpreter, and runs the play's own `shell:` block with `/bin/bash`. A fake `gh` applies the play's own `--jq` to the reply. I ran it: `python3 -m unittest tests.helpers.git_trusted_remotes.test_play_org_query`, 3 tests, OK.
- **Red on the old filter.** I fed the old jq (`.state == "active" and .role == "admin"`) a reply holding active-admin, active-member and pending-admin memberships. It returned only the admin organisation, so the new assertion `["lanternworks","quill-and-ferry"]` fails on the parent commit. The pending invitations (member and admin) are both checked as excluded.
- **IaC placement.** The edit is in the play that owns `/etc/git-trusted-remotes`, `play-git-configure-and-tools.yml:280-309`, with no new play. gitx (`src-go/internal/gitx/trusted.go`) only reads the file, so no Go change was needed.
- **Fail-fast.** The probe has `failed_when: false # FAIL-FAST-OK`, the assert after it checks `rc` and the name forms, and the shell block opens with `set -euo pipefail` and runs under `executable: /bin/bash`. The failure message now names `read:org`.
- **Scope dependency.** `read:org` is listed at `vars/github-required-scopes.yml:22`, and the test checks this through `helpers/github_scopes/scopes.load_required`, the same loader gh-account-setup uses.
- **Docs.** `docs/github-multi-account.md:228-236`, the comment in `localhost.yml.dist` and the play comment all match the new behaviour. Its stale "organisation you are only a member of" example is gone, and the new example uses `git.example.com`. I swept `docs/`, `CLAUDE/*.md`, `vars/`, `scripts/`, `helpers/` and `src-go/` for the admin-only wording: no other hits.
- **meta-deploy.list.** The existing play entry was updated in place, not duplicated, which follows the header's "exactly what needs running NOW" rule. It is non-interactive and states the expected outcome.
- **Version bumps.** No files changed under `files/var/local/claude-yolo/` or `src-go/` (checked with `git diff --name-only`), so no ccy or container bump is due.
- **Public-repo safety.** The organisation names are invented (`lanternworks`, `quill-and-ferry`, `invited-*`), the login is `example-user` and the token is `fake-token-for-test`. No real users, paths or hosts appear in the diff or the journal entry.
- **Test placement.** It sits beside the precedent `tests/helpers/private_name_pin/test_play_pinned_list.py`. It fails rather than skips when `jq` or `ansible-playbook` is missing, as the missing-dependency rule requires. It imports only the standard library plus the repo helper.

### Mechanical gates

- **qa-all.bash:** not run. Full-suite QA is forbidden inside a sub-agent (R-SUBAGENT-FULL-QA), so it is the coordinator's to run.
- **qa-helper-tests.bash** (required, since `tests/helpers/` changed): **not finished.** My own `timeout 300` killed it (exit 124) before it printed anything. Whether the gate picks up the new test is therefore **not demonstrated**. By its contract (`scripts/qa-helper-tests.bash:5-8`) it names every `test_*.py` in git's index under `tests/helpers/`, and `git ls-files` shows `tests/helpers/git_trusted_remotes/test_play_org_query.py` is tracked. The coordinator should run the gate in full and confirm the module appears in its run list.
- **syntax-check:** **could not run.** `ansible-playbook --syntax-check` exits 1 in the worktree with "vault password file …/vault-pass.secret was not found", and a no-op password source was refused. The only change to the play is inside a single-quoted jq string and a folded `fail_msg`, and the test parsed the play with PyYAML. Neither of those is Ansible's own parser, so the coordinator should syntax-check it in the main checkout.
- **plan-qa --sweep:** the worktree has no `.claude/hooks-daemon/bin`. Running `<checkout>/.claude/hooks-daemon/bin/hooks-daemon plan-qa --sweep` exited 1. Its findings were staleness notes on plan 00195, with none for 00266. It may have swept the main checkout rather than the worktree, so it would not have seen the PLAN.md:125 drift either way.

Relevant files:

- `<worktree>/CLAUDE/Plan/00266-seat-restart-after-reboot/PLAN.md`
- `<worktree>/playbooks/imports/play-git-configure-and-tools.yml`
- `<worktree>/tests/helpers/git_trusted_remotes/test_play_org_query.py`
- `<worktree>/CLAUDE/Plan/meta-deploy.list`
- `<worktree>/docs/github-multi-account.md`
