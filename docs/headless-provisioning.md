# Headless / Unattended Provisioning (Server & Cloud)

`run.bash` can provision a **Fedora Server** or **Fedora Cloud** box end-to-end with
**zero interactive prompts**, driven entirely by `RUN_BASH_*` environment variables.
This is the path for IaC / cloud-init / CI provisioning where no human is at the
keyboard.

It is the same `run.bash` used interactively — headless mode simply supplies every
answer up front from the environment, runs on the box it provisions
(`connection: local`), self-updates the repo to the branch-latest source, and lets the
Ansible layer auto-detect the **server** profile (skipping all GNOME/desktop plays,
per Plan 00061). Fedora Cloud resolves to the server profile too — no separate scope.

> **The authoritative, always-current contract is built into the script:**
>
> ```bash
> ./run.bash --help-run-headless
> ```
>
> This document is the narrative companion; if the two ever disagree, the `--help`
> output wins.

## When headless mode turns on

Headless is ON when **any** of these hold:

- `--headless` flag is passed, or `RUN_BASH_HEADLESS=1` is set; or
- stdin is **not** a TTY **and** at least one `RUN_BASH_*` config var is set.

Force it **off** with `--interactive` (useful for piped-stdin smoke tests).

## Preconditions (fail fast — a headless run never hangs)

- **Run as the non-root target user.** cloud-init `runcmd` is root; drop to the user
  (`sudo -u <user> -i …`).

- **`ALL`-scoped sudo**, held **either** of two ways — exactly one is required:

  - **`NOPASSWD:ALL`** (the default cloud image user has it), **or**
  - ordinary **password sudo** plus `RUN_BASH_SUDO_PASSWORD_FILE` pointing at a `0600`
    file holding this user's password. `run.bash` proves it authenticates during
    preflight, not at the first `dnf`.

  A **command-scoped** sudoers rule is **not** supported by either route: it passes the
  `sudo -k -n true` probe and then fails on `dnf`. The probe cannot detect that — a known
  limitation, stated rather than implied.

  **The playbooks never grant `NOPASSWD` on the server profile.**
  `play-ZZZ-passwordless-sudo.yml` writes its passwordless-sudo block only for a developer
  desktop that declares `passwordless_sudo_for_unattended_deploys: true` and **removes** it
  under `server`, so the credential above has to be one you own: your own sudoers drop-in
  (`docs/headless-server-install.md` Step 0a, which the play never touches) or the password
  file. A server box that relied on the play-written block from an earlier run must supply
  one of those, or its `become` tasks fail with `Missing sudo password` once the block goes.

- **GitHub: a single account + scoped token, or `none`.** Set `RUN_BASH_GITHUB_ACCOUNTS`
  to a single GitHub username (then also provide a scoped token and SSH passphrase, see
  below) **or** to `none` to provision with no GitHub identity at all — an HTTPS-only
  clone, no token or SSH key needed, and no commit signing, since there is no login key
  to sign with ([configuration.md](configuration.md#commit-signing)). `none` is
  incompatible with `RUN_BASH_CONFIG_SOURCE` (non-`none`) and
  `RUN_BASH_RESTORE_PROJECTS=1`, since both need a GitHub identity to pull from. Unset
  fails fast either way.

Any missing or unsafe input aborts immediately with a **big, specific error** naming
the exact fix — a headless run never blocks waiting on a prompt that can't be answered.

## The environment contract

### Non-secret configuration (plain `RUN_BASH_*`)

| Variable                                | Meaning                                                                                                                                                                                                                                                                                                                | Required              |
| --------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | --------------------- |
| `RUN_BASH_HEADLESS=1`                   | Force headless mode.                                                                                                                                                                                                                                                                                                   | —                     |
| `RUN_BASH_USER_EMAIL`                   | Git email.                                                                                                                                                                                                                                                                                                             | **Yes**               |
| `RUN_BASH_GITHUB_ACCOUNTS`              | Single GitHub username (v1). `alias:user` also accepted.                                                                                                                                                                                                                                                               | **Yes**               |
| `RUN_BASH_USER_LOGIN`                   | System login.                                                                                                                                                                                                                                                                                                          | No (current user)     |
| `RUN_BASH_USER_NAME`                    | Full name.                                                                                                                                                                                                                                                                                                             | No (= login)          |
| `RUN_BASH_HOSTNAME`                     | Hostname to set when the box is still named `fedora`.                                                                                                                                                                                                                                                                  | No (leaves default)   |
| `RUN_BASH_PS1_COLOUR`                   | Bash prompt colour for the hostname: one of the functions `/var/local/colours` defines (`white`, `red`, `green`, `yellow`, `blue`, `purple`, `lightblue`, each also `…Bold`). A headless run cannot answer the interactive colour prompt, so this is how a box gets one.                                               | No (`lightblueBold`)  |
| `RUN_BASH_GITHUB_SSH_443`               | `1` declares `github_ssh_over_443: true` in the fresh `localhost.yml`, so the GitHub SSH key is routed over `ssh.github.com:443` always-on (see [github-ssh-over-443.md](github-ssh-over-443.md)) — for a box whose egress blocks port 22. Refused with `RUN_BASH_GITHUB_ACCOUNTS=none`.                               | No (`0`)              |
| `RUN_BASH_CCY_RESTORE_SESSIONS`         | `1` or `0` declares `ccy_restore_sessions: true` or `false` in `localhost.yml` on every run, so ccy and cc sessions restart after a reboot ([ccy.md](https://github.com/LongTermSupport/lts-agentic-ccy/blob/main/docs/ccy.md)). It is written to the file, not passed for one run, so later single-play runs keep it. | No (unset: file kept) |
| `RUN_BASH_SHUTDOWN_WITH_UPDATE_SUDOERS` | `1` or `0` declares `shutdown_with_update_sudoers: true` or `false` in `localhost.yml` on every run, the same way. `0` is for a host whose policy forbids permanent `NOPASSWD` rules ([headless-server-install.md](headless-server-install.md)).                                                                       | No (unset: file kept) |
| `RUN_BASH_CONFIG_SOURCE`                | `hosts/<name>.yml` to import from the private config repo, or `none`.                                                                                                                                                                                                                                                  | No (`none` = fresh)   |
| `RUN_BASH_GIT_REF`                      | Branch name (the checkout tracks its origin tip every run) or 40-hex commit (pinned, detached) to provision from. Unset = the default branch's tip. Honoured with and without a GitHub account, before any checkout code runs.                                                                                         |                       |
| `RUN_BASH_PROVISIONING_PROFILE`         | Force `desktop`/`server`.                                                                                                                                                                                                                                                                                              | No (auto-detect)      |
| `RUN_BASH_OPTIONAL_PLAYBOOKS`           | Space/comma list of optional plays (`play-foo.yml`/`foo`), or `none`. The keyword `server-recommended` expands to a curated, generic dev/server bundle ([manifest](../playbooks/imports/optional/server-recommended.bundle)); combines with explicit plays.                                                            | No (`none`)           |
| `RUN_BASH_RESTORE_PROJECTS`             | `1` to restore projects from the config manifest.                                                                                                                                                                                                                                                                      | No (off)              |
| `RUN_BASH_REBOOT`                       | `1` to reboot at the end.                                                                                                                                                                                                                                                                                              | No (off)              |

### Secrets — prefer `0600` file pointers

Provide each secret as a **path to a `0600` file** (recommended) — the secret bytes
never enter the environment, process listings, or cloud-init user-data:

| Variable                              | Secret                    | Required                                                                                                                              |
| ------------------------------------- | ------------------------- | ------------------------------------------------------------------------------------------------------------------------------------- |
| `RUN_BASH_VAULT_PASSWORD_FILE`        | Ansible vault password    | **Yes, always** — `ansible.cfg` needs a readable `vault-pass.secret` to start at all, whether or not anything ends up vault-encrypted |
| `RUN_BASH_GITHUB_TOKEN_FILE`          | Scoped GitHub PAT         | When `RUN_BASH_GITHUB_ACCOUNTS` is not `none`                                                                                         |
| `RUN_BASH_GITHUB_SSH_PASSPHRASE_FILE` | SSH key passphrase        | When `RUN_BASH_GITHUB_ACCOUNTS` is not `none`                                                                                         |
| `RUN_BASH_SUDO_PASSWORD_FILE`         | This user's sudo password | Only when the user lacks `NOPASSWD:ALL`                                                                                               |

Literal equivalents (`RUN_BASH_GITHUB_TOKEN`, `RUN_BASH_GITHUB_SSH_PASSPHRASE`,
`RUN_BASH_VAULT_PASSWORD`, `RUN_BASH_SUDO_PASSWORD`) are accepted but:

- **Refused on a detected cloud box** — cloud-init persists user-data in the metadata
  service, world-readable indefinitely. Use the `*_FILE` form there.
- **Warned loudly** otherwise, and setting **both** a literal and its `*_FILE` is an
  error.

**GitHub token scope:** every scope in `vars/github-required-scopes.yml`, the one
list. A token short of any is refused with all of them named. The login SSH key stays passphrase-protected (it is loaded
non-interactively via `ssh-agent` + a transient `SSH_ASKPASS` helper), which is why
the passphrase file is required.

## Canonical invocation

Run as the **non-root** target user, branch-latest repo, full setup:

```bash
RUN_BASH_HEADLESS=1 \
RUN_BASH_USER_EMAIL=name@example.com \
RUN_BASH_GITHUB_ACCOUNTS=<gh-username> \
RUN_BASH_GITHUB_TOKEN_FILE=/run/secrets/gh-token \
RUN_BASH_GITHUB_SSH_PASSPHRASE_FILE=/run/secrets/ssh-pass \
RUN_BASH_VAULT_PASSWORD_FILE=/run/secrets/vault-pass \
  ./run.bash
```

`/run/secrets` is `tmpfs` (RAM-backed, wiped on reboot) — a good home for the `0600`
secret files.

## Cloud-init (Fedora Cloud) — fetch secrets out-of-band

`write_files` embeds its content **inside** user-data, which the metadata service
serves forever — so **never** put secret bytes there. Fetch them out-of-band inside
`runcmd`, immediately above the `run.bash` line:

```yaml
runcmd:
  - [ sh, -c, 'aws secretsmanager get-secret-value --secret-id vault
        --query SecretString --output text > /run/secrets/vault-pass' ]
  - [ sh, -c, 'aws secretsmanager get-secret-value --secret-id gh-token
        --query SecretString --output text > /run/secrets/gh-token' ]
  - [ sh, -c, 'sudo -u <user> -i env RUN_BASH_HEADLESS=1
        RUN_BASH_USER_EMAIL=name@example.com RUN_BASH_GITHUB_ACCOUNTS=<gh-username>
        RUN_BASH_GITHUB_TOKEN_FILE=/run/secrets/gh-token
        RUN_BASH_VAULT_PASSWORD_FILE=/run/secrets/vault-pass
        /home/<user>/run.bash' ]
```

Replace `<user>` with the box's non-root distro user. When fetching `run.bash` itself,
pin it to a commit SHA (not `HEAD`) and inspect before running — do not pipe it
straight into a shell.

## One play, unattended

To re-run a single play on a box that is already provisioned, for example from a timer:

```bash
RUN_BASH_HEADLESS=1 ./playbooks/imports/play-claude-yolo.yml
```

This skips the whole provisioning contract above. It needs only a sudo credential that
works without a prompt (NOPASSWD, or `RUN_BASH_SUDO_PASSWORD_FILE`, which may be
`/dev/fd/N`), and it exits with the play's own status. Only one play runs on a host at a
time. A run that finds another in progress exits 75 and says who holds the lock. Details:
`./run.bash --help-run-headless`, section "ONE PLAY, UNATTENDED".

Every play that changed since it last ran here runs under the same contract:

```bash
./run.bash --changed --yes
```

From a shell with no terminal and any `RUN_BASH_*` variable set, run.bash is headless by
itself, and this still needs only the sudo credential. `--yes` is required there, because
nobody can answer the question `--changed` asks. `--rerun` is a menu, so it is refused.
`--optional-only` run headless also needs only the sudo credential (run.bash 1.36.2 and
later).

## Fail-fast, fail-loud guarantee

A headless run never hangs and never half-provisions silently:

- Any missing required value or unmet precondition aborts in **preflight**, before any
  provisioning action, with a message naming the exact fix.
- Any failure **during** provisioning (token rejected, SSH key load, vault mismatch,
  main playbook failure, a requested optional play missing) aborts with a
  **big red banner** naming the step, the concrete reason, and a debug pointer — then
  exits non-zero. It never reports success on failure and never continues past a
  main-playbook failure.
- A requested optional play that **fails** does not stop the others (run.bash 1.36.0 and
  later): the remaining optional plays still run, a summary at the end names every play
  that failed and every play that installed, and the run exits 1. A play ended by a signal
  or Ctrl-C stops the run at once.

## See also

- `./run.bash --help` and `./run.bash --help-run-headless` — the built-in, authoritative contract
- [Installation Guide](installation.md) — the interactive desktop install
- [GitHub Multi-Account Setup](github-multi-account.md) — the account model referenced by `github_accounts`
