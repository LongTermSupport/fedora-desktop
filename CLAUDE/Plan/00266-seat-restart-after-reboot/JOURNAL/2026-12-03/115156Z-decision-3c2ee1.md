## 11:51 · decision · —

Owner answer on #471 (trusted remotes), asked which private repositories the shell prompt's
background fetch should keep using their logins for. Verbatim, 3 Dec: "trust by org".

Reading (the lead's, built here): trust whole organisations, and include automatically every
organisation each github_accounts login is an active MEMBER of, whatever its role, not only
those it administers, so an organisation you belong to needs no hand-kept entry. A pending
invitation is not trusted. git_trusted_remotes stays for other forges and extra prefixes.

Change: play-git-configure-and-tools.yml's org query (GET /user/memberships/orgs, needs
read:org, which vars/github-required-scopes.yml already lists so gh-account-setup grants it)
now selects state == active only; its failure message names read:org. Docs
(github-multi-account.md, localhost.yml.dist) and the queued meta-deploy.list entry say so.

Test first: tests/helpers/git_trusted_remotes/test_play_org_query.py reads the task by its
register out of the play and runs its shell block against a fake gh applying the play's --jq
to a memberships reply. Red before the change: only the admin organisation came back, the
member one was dropped. Green after.

Defence Before Fix: not a defect, a policy change on the owner's answer; no detector applies.
