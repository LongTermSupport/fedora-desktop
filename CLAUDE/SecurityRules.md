# Security Rules

## Public Repository Warning

**THIS IS A PUBLIC REPOSITORY — EXTREME CAUTION REQUIRED**

### Never Commit

- ❌ **Personal information** — Names, email addresses, usernames, account IDs
- ❌ **Local configuration** — File paths with usernames, home directories, hostnames
- ❌ **Credentials** — API keys, tokens, passwords, SSH keys, certificates
- ❌ **Private data** — IP addresses, internal URLs, company information
- ❌ **Sensitive examples** — Real usernames in code examples or comments
- ❌ **Vault passwords** — vault-pass.secret is gitignored for a reason
- ❌ **Debug output** — Logs or error messages containing sensitive data
- ❌ **Account mappings** — Hardcoded user-to-account associations

### Always Use

- ✅ **Generic placeholders** — `user`, `example.com`, `<username>`, `{{ user_login }}`
- ✅ **Ansible variables** — Reference variables instead of hardcoded values
- ✅ **Ansible Vault** — Encrypt ALL sensitive data in host_vars/localhost.yml
- ✅ **Dynamic detection** — Query systems at runtime (e.g., `gh api user`, `ssh -T`)
- ✅ **Documentation variables** — Use `{{ user_login }}` in examples, never real usernames
- ✅ **Gitignore** — Keep sensitive files out of git (.credentials, .secret, etc.)

### Pre-Commit Checks

**Before committing:**

1. Review ALL changes with `git diff`
2. Search for usernames: `git diff | grep -i "yourname"`
3. Check for email addresses: `git diff | grep -E "[a-z0-9._%+-]+@[a-z0-9.-]+\.[a-z]{2,}"`
4. Verify no hardcoded paths: `git diff | grep "/home/"`
5. Confirm no tokens/keys visible: `git diff | grep -E "(token|key|password|secret)"`

**Automated Protection:** `scripts/git-hooks/pre-commit` and `commit-msg` scan staged files and commit messages for secrets/sensitive patterns. Both source `scripts/git-hooks/lib/secret-scan.bash`, which holds the per-token whitelist filtering and the private-identifier denylist built from the gitignored `localhost.yml` — one implementation, so the two hooks cannot drift apart again (they had: only `pre-commit` ran the denylist, leaving commit **messages**, the surface no follow-up commit can fix, guarded by the weaker check). A linked worktree has no `localhost.yml` of its own (the file is gitignored), so the denylist is built from the main checkout's, which shares its repository; only when neither has the file is the check skipped, and a git that cannot name the main checkout fails the commit (fedora-desktop#313). Enforced by Ansible on every main playbook run. Manual install: `git config core.hooksPath scripts/git-hooks`

**Install-specific names (teams, seats, containers, hosts, client projects):** the denylist above does not read the team declarations, and `localhost.yml` is absent in a CCY container, so `pre-commit` also runs `scripts/qa-private-names.bash staged`, `commit-msg` runs it over the message (`message FILE`), and the `pre-push` hook runs it over every commit being pushed (messages and added lines). It learns the names from `pingbus status`, `teamchat status` (each reports only this session's own teams) and the machine's host names into `<git dir>/private-terms` (never tracked, mode 0600), keeps the terms of teams that left (the file starts with a `# private-terms format N` line: a list of a newer format than the checkout knows, or a header whose version is not a positive whole number, is refused and never rewritten, and every scan prints the list file it used with its counts; the list is shared by every worktree of a repository, and a checkout from before the header reads that line as damaged: its scan refuses and its `refresh` drops the line and rewrites the list, so update a checkout before it scans), and always blocks the names in `<git dir>/private-terms-pinned` (the route for another team on the same bus host, which no container can learn). Because that rewrite is in the old form and the list serves every worktree, never run `refresh` from a branch older than 251e4eee4 (the reader of the header): merge the protected line into the branch first (#686). The pinned file is generated, never hand-edited: `play-git-hooks-security.yml` runs `qa-private-names pin`, which writes (mode 0600, replaced whole, so a team removed from the inventory drops out) the names the machine's host_vars declare (team ids, display names, coordinator and duty handles, and trusted owners and repositories of `teamchat_teams`, `agent_bus_teams` and `agent_bus_element_teams`; container, user, repo, host and site of `teamchat_lxc_members` and `agent_bus_lxc_members`; `teamchat_site`; every token name of each role of `ccy_failover_tokens`, the reserve included, and each `ccy_failover_sessions` name, whole and without its `ccy-` prefix, whose directory and arguments are not read), each held to the learned-name rule (specific, not in the public allowlist); humans, urls and checkout paths are not read; the teams a bus host serves (its teamchat-ctl state directories), and the owner's `private_name_terms`. Each `private_name_terms` item must be vault-encrypted or the play refuses it, naming the variable, never the value; `localhost.yml` is gitignored, so the vault guards only against a forced add or a stray copy. The list is as fresh as the last run of that play (the main playbook runs it): a team added by `play-teamchat.yml` or an agent-bus play is pinned at the next run of `play-git-hooks-security.yml`. In a CCY container a list it cannot build fails the hook instead of skipping: a bus client that is installed but cannot start, or no installed bus client and no team name learned or pinned. Findings name a place and a source, never the name. A name is replaced with a placeholder (`container-A`, `project B`, `<repo>`); a name that is public by design is an owner decision in `.claude/public-token-allowlist.yml`. Rules for short and generic terms: [scripts/git-hooks/README.md](../scripts/git-hooks/README.md).

**Example values in docs/comments:** Use the reserved placeholders the scanner whitelists (RFC 5737 IPs, `example.com` emails/hostnames, `{{ user_login }}`/`<user>`). The full schema is in `CLAUDE/ExampleValues.md` — the rejection message names the exact placeholder to use.

### External Posts Are Not Scanned

The pre-commit and commit-msg hooks fire only on `git commit`. They do nothing
for `gh issue create`, `gh pr create`, gists, or web pastes, and GitHub keeps
prior bodies in its edit history, so a later scrub does not redact the original.
Scrub identifiers **before** any external post, and treat `CLAUDE/Plan/` as
public — it lives in this repo. Full procedure:
[AgentNotes.md → Scrub identifiers before posting](AgentNotes.md#scrub-identifiers-before-posting-to-any-publicexternal-surface).

### If Accidentally Committed

1. DO NOT just delete in next commit — it's still in git history
2. Use `git filter-branch` or BFG Repo-Cleaner to purge from history
3. Rotate ALL exposed credentials immediately
4. Inform team/users if credentials were pushed to remote

---

## Vault Management

**This project uses VARIABLE-level encryption, NOT file-level encryption.**

- **Vault password**: Stored in `vault-pass.secret` (gitignored)
- **Vault ID**: Uses `localhost` vault ID with matching enforced (`vault_id_match=true`)
- **Encryption method**: Individual sensitive values encrypted with `ansible-vault encrypt_string`
- **File format**: `environment/localhost/host_vars/localhost.yml` is a regular YAML file with encrypted string values
- **Editing**: Use a regular text editor (vim, nano, etc.) — DO NOT use `ansible-vault edit`
- **Adding and updating values**: `./vault.bash set <varname>` encrypts and
  appends a **new** variable and refuses if it already exists;
  `./vault.bash replace <varname>` re-encrypts an **existing** one in place.
  Reach for `replace` whenever the variable is already present. `./vault.bash --help`
  lists the read-side commands (`get`, `list`, `dump`, `encrypt`).
- **Adding items to a list whose every item is vaulted** (such as `private_name_terms`):
  `scripts/vault-list.bash add <varname> [--import FILE]`. It asks for each value with the echo
  off, encrypts it through `./vault.bash encrypt`, keeps the existing items, skips a value
  already listed, and decrypts the list again to check it. Only counts are printed.

**Example of variable-level encryption:**

```yaml
# Regular unencrypted variables
user_login: example_user
user_name: Example User

# Encrypted variables (created with ansible-vault encrypt_string)
lastfm_api_key: !vault |
  $ANSIBLE_VAULT;1.2;AES256;localhost
  66386439653162636163623333...
```

---

## Security Principles

- **Never hardcode secrets** in version control
- **Validate inputs** before using them
- **Principle of least privilege** — Minimal permissions required
- **No credentials in logs** — Sanitise output
- **No secrets in `argv`** — `/proc` is world-readable, so a command line is not private. Pass a secret by environment-variable name or on stdin
- **Passwordless sudo** for the main user only where the host declares `passwordless_sudo_for_unattended_deploys: true` (a developer desktop whose deploys an agent runs unattended); never on a server or consumer install
- **SSH key authentication** for GitHub
- **Proper file permissions** on sensitive files (`mode: 0600`)
