# Correctness review: trust every organisation an account is a member of (#471)

Range: effd39184..b87766334 (one commit, b87766334), worktree <worktree>.
Read-only review; nothing edited but this report.

## Verdict

No correctness bug found. The play's query and filter do what the comments and docs now say;
the endpoint and scope are right; the new test exercises the play's own shell block, is red on
the old filter, and passes from the repo root. Two nits and one security note below.

## What was checked

- **Query and filter** (`playbooks/imports/play-git-configure-and-tools.yml:281-285`):
  `gh api --paginate user/memberships/orgs --jq '.[] | select(.state == "active") | .organization.login'`.
  GET /user/memberships/orgs returns the authenticated user's memberships with `state`
  `active` or `pending`; dropping `.role == "admin"` makes every active membership (admin or
  member) trusted and every pending invitation excluded, which is exactly what the comment
  (l.273-279), docs/github-multi-account.md, localhost.yml.dist and the meta-deploy.list
  entry say. `--paginate` with `--jq` applies the filter per page and concatenates, so every
  page is covered. Token is fetched per login (`gh auth token --user "$GH_LOGIN"`), so it is
  asked as each account.
- **Scope**: the endpoint needs `read:org` for a classic/OAuth token; `vars/github-required-scopes.yml`
  lists `read:org`, which gh-account-setup.bash requests. The fail message (l.304-309) now
  names read:org. A login without it gets a 403, rc != 0, and the assert fails naming the fix:
  probe-then-fail is intact.
- **Downstream**: the assert's name regex (`^[A-Za-z0-9][A-Za-z0-9-]*$`) matches every GitHub
  org login, and the /etc/git-trusted-remotes template is unchanged, so member orgs flow in by
  the same path admin orgs did.
- **Test** (`tests/helpers/git_trusted_remotes/test_play_org_query.py`): locates the task by
  `register`, extracts `ansible.builtin.shell` under the ansible interpreter (PyYAML), and runs
  it with `/bin/bash -c` against a fake `gh` that applies the play's own `--jq` with `jq -r`
  (same raw-string output as gh's --jq). With the old filter it would return only
  `lanternworks`, so it is a genuine red/green on the change. Ran
  `python3 -m unittest -v tests.helpers.git_trusted_remotes.test_play_org_query` from the
  worktree root: 3 tests, OK. The directory has no `__init__.py`, consistent with the other
  namespace-package helper tests that qa-helper-tests names explicitly; `helpers.github_scopes`
  imports because the repo root is cwd.
- **CI (ubuntu-latest)**: `.github/workflows/qa.yml` pip-installs `ansible` (so
  `ansible-playbook` has a Python shebang with PyYAML, as test_play_pinned_list.py already
  relies on), `jq` and `/bin/bash` are on the runner image. Should run in the helper-tests gate.
- **Stale wording sweep**: no remaining "administers"/"only a member of" in docs, play, vars or
  gitx. `fedora-install/push.bash:460-461` still filters `.role == "admin"`, but that is a
  different purpose (choosing push targets), not the trust list: consistent.

## Findings

1. **nit — plan drift**, `CLAUDE/Plan/00266-seat-restart-after-reboot/PLAN.md:125`: still
   says the play derives the list from "users, organisations they administer, alias hosts".
   It narrates an earlier review's fix, but PLAN.md was not touched by this commit and nothing
   in it records the owner's "trust by org" change except the JOURNAL entry. A reader of
   PLAN.md gets the old policy. Suggest amending that clause or adding a line under the Q3
   item pointing at the journal decision.

2. **nit — doc reflow**, `docs/github-multi-account.md` (the paragraph at ~l.228-236): the
   reflow leaves "the commented example in" alone on its line before "`localhost.yml.dist`
   shows the forms". Renders fine in Markdown; cosmetic only.

3. **security note (not a defect; owner-decided)**: the trust list guards against a
   container-mounted checkout redirecting a host-run fetch to a repository the host's logins
   can read, copying it into the container-visible checkout (trusted.go l.15-20). Moving from
   admin orgs to all active member orgs widens that set to every private repository the login
   can read in any organisation it belongs to, including large orgs where the owner is an
   ordinary member. That is precisely the owner's "trust by org" answer, recorded verbatim in
   the journal, so it is in scope; worth stating plainly to the owner when the deploy is
   announced. Pending invitations are correctly excluded. Organisations with OAuth-app or SAML
   restrictions may still be listed as active memberships; their fetches would then fail on
   auth, not leak, so no new exposure there.

No other findings.
