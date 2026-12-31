# Playbooks Reference

Complete catalog of available features and how to use them.

> **Scope**: this catalogues the playbooks you **provision a machine with** —
> `playbooks/playbook-main.yml` and everything under `playbooks/imports/`.
>
> `playbooks/dev/` is **deliberately excluded**. Those are repo-development playbooks that
> operate on this repository rather than configuring your desktop — e.g.
> `play-collect-diagnostics.yml`, which gathers a host diagnostic snapshot into
> `untracked/diagnostics/` so the playbooks themselves can be audited. They are documented in
> [playbooks/dev/CLAUDE.md](../playbooks/dev/CLAUDE.md).
>
> This note exists so an absence here reads as a **decision**. A playbook missing from this
> catalogue without one has historically meant it was forgotten, not excluded.

## Quick Navigation

**Just installed?** Start with [Optional Playbooks](#optional-playbooks) to see what you can add.

**Creating your own?** See [Creating Custom Playbooks](#creating-custom-playbooks) for templates.

**Common tasks:**

- [Podman (default engine)](#play-podmanyml) - Rootless container engine
- [Set up Distrobox](#play-distroboxyml) - Seamless dev environments
- [Python development](#play-pythonyml) - pyenv and PDM

## Desktop vs. Headless Server Provisioning

This repo provisions **both** a Fedora desktop and a headless Fedora server from
the same playbooks. Which one you get is **auto-detected with zero flags** — the
`provisioning_profile` variable is computed from `systemctl get-default`:

- `graphical.target` → **desktop** (all playbooks run)
- anything else (`multi-user.target`, a lookup failure, an unrecognised target) →
  **server** (GUI-only playbooks and GUI-only tasks auto-skip)

Detection is **server-biased when uncertain**: only a confirmed graphical target
is treated as a desktop, so a headless box never tries to run GNOME-only tasks.

**Run a play by its path, from any directory, never under `sudo` and never via a bare
`ansible-playbook`.** Every play's shebang hands it to `run.bash`, which changes to the
repo root (Ansible only finds `ansible.cfg` there), probes sudo, and adds
`--ask-become-pass` only when the box needs it. That matters because Ansible runs
`become` in its own pty, so a sudo ticket in your shell is invisible to it: on ordinary
password sudo, which is every server profile and any desktop without NOPASSWD, a bare
`ansible-playbook` run dies at its first privileged task with `sudo: a password is required`. Running under `sudo` fails differently, because root has no `ansible-playbook`.
Anything after the path (`-vvv`, `--check`, `-e …`) passes straight through.
`./run.bash <playbook>` is the same thing spelled out.

**To catch up after a pull, run `./run.bash --changed`.** It lists every play that has run
on this machine and needs to run again, asks once whether to go ahead, then runs them in
the order `playbook-main.yml` imports them (optional plays last) and stops at the first
failure. If sudo needs a password, each play asks for it, as it does when run on its own. A
play needs to run again when its own file, or any file it deploys, has changed since the
commit it last ran from. For a play that builds a Go command from `src-go/`, that includes
every Go package the command imports, so a change to a shared package such as
the vendored kit's `src-go/vendor/github.com/LongTermSupport/lts-agentic-go-kit/ui` makes every play building a command that uses it run again. Every play
loads `environment/localhost/group_vars/desktop.yml`, so a change there is judged a variable
at a time: a variable changed, added or removed (or one whose value uses such a variable)
makes a play run again only when the variable's name appears, as a whole word, in the play's
own file or a file it includes, templates, copies or runs (`helpers/play_ledger/group_vars.py`
has the full rule). Before the
list, it says why each play runs, one line each: the changed paths, the changed Go
packages by package with the commands built from them, such as
`src-go/internal/freeze (built into podfreeze)`, and the changed variables it reads. It also runs again when its last run failed, or when one of
its inputs (or the group_vars file) was uncommitted during that run: each run records which
paths were uncommitted, so a stray file no play reads makes no play run again. A record
that cannot name them all (one from before they were recorded, or more than 50) counts as
any input. Only a full run decides a play: a run
narrowed by `--tags`, `--skip-tags`, `--limit`, `--start-at-task` or `--step` covered part of it, so
a failed one is named but does not make the play run again. A play whose run failed on a
machine where it cannot apply is cleared with
`python3 -m helpers.play_ledger.check_freshness --forget-play <play>` from the checkout,
which the failure line prints; it is judged again once it runs. A removed play
that has a successor in `helpers/play_ledger/retired-plays.json` runs that successor
instead. It also names any play it cannot judge (one holding a reference it cannot
follow), and any other play that is no longer in the checkout. It runs neither. A play with
no record in the ledger here (it ran before the ledger existed, or not through `run.bash`)
runs when a file its copy or template tasks deploy is on this machine and shows it ran, and
its reason line names those files. A file a package owns counts only when `rpm -V` reports
its content changed, and a file two plays deploy counts for neither. The other plays with
no record are counted and named, and not run: those none of whose files shows a run, and
those that deploy no file that can be looked for (a play that only installs packages), of
which it cannot tell whether they ran.
`./run.bash --changed --yes` runs the list without asking, for a caller nobody answers,
such as meta-deploy's `changed-plays` entry; it still needs a terminal, because a headless
run refuses `--changed`. The
health report judges plays the same way, so the plays it lists as changed or failed are
the plays `--changed` runs, and it prints this command with the checkout's full path.

**To pick the plays yourself, run `./run.bash --rerun`.** It lists the checkout's plays as
`--changed` judges them, as a numbered menu in the same order, and marks with `*` the ones
that have to run again; the other plays with no record here are listed unmarked. Type a number
(`3`), several (`1 4` or `1,4`), `a` for every play marked `*`, or `q` to quit. A mistyped
answer says what was wrong and asks again, up to three times, and end of input cancels
without running anything. The pick runs at once, in menu order, under the same play lock
as `--changed`, and stops at the first failure. It uses the ledger and the judgement
`--changed` uses, and the same refusals (no playbook path, no `--optional-only`, no
`--headless`). The panel's "Re-run a play…" row opens it.

**Every play run refuses a checkout the remote does not hold.** Before a single play
(`./run.bash <play>.yml`, or the play file itself), before `--changed` asks (when it has plays
to run), before `--rerun` shows its menu, before `--optional-only`'s plays and before an
install's main playbook (after its pull), `run.bash` fetches and refuses when the
checkout has uncommitted changes (tracked, or untracked and not ignored), when its branch has
no upstream, is behind it, ahead of it or diverged from it, or when the fetch fails. The
refusal names each cause and its fix (commit or stash, `git pull --ff-only`, `git push`,
`git push -u`) and ends with the same command with `--force` first (before a playbook path,
as words after it go to Ansible), which runs anyway and says on stderr what it overrode. A
detached checkout (a `RUN_BASH_GIT_REF` pin) is checked for uncommitted changes only. The
check is `src-go/cmd/checkout-gate`; its package doc, `src-go/internal/checkoutgate`, lists
every case. Two runs are not gated: the self-update cycle's plays (it pins
`RUN_BASH_ANSIBLE_PLAYBOOK`; its clone sits on a signed release behind the branch tip by
design, and `helpers/self_update/update.py` judges it), and `--consumer`, whose
`git pull --ff-only` already refuses a dirty or diverged checkout and brings it level, and
whose user commits nothing.

```bash
# Zero-flag default — auto-detects desktop vs. server:
./playbooks/playbook-main.yml

# Force a profile (testing / CI / an atypical box):
./playbooks/playbook-main.yml -e provisioning_profile=server
./playbooks/playbook-main.yml -e provisioning_profile=desktop
```

**Every playbook is safe to run standalone.** Each GUI-oriented play self-guards,
so running one on its own auto-detects and cleanly no-ops on a server:

```bash
./playbooks/imports/play-firefox.yml
# runs fully on a desktop; ends immediately (guard) on a server

./playbooks/imports/play-podman.yml
# general play — runs on both desktop and server
```

How a play is classified (`scope: general | gnome | server`) and the self-guard
mechanism are documented in `CLAUDE/AnsibleStyle.md` ("Provisioning Profile
Self-Guard"). On a server, GUI-only plays end via their guard and a handful of
`general` plays skip their one or two GUI-only tasks (e.g. `play-vpn.yml`'s
`NetworkManager-openvpn-gnome`, `play-basic-configs.yml`'s USB-audio fix).

**Install audience.** A second, separate axis says who uses the machine:
`install_audience` is `developer` (the default, every existing machine) or `consumer`
(chosen once with `./run.bash --consumer` and recorded in `localhost.yml`; see
[Install for Someone Who Does Not Write Code](installation.md#install-for-someone-who-does-not-write-code)).
Each play declares `audience: all | developer` beside `scope`; a `developer` play ends
itself straight away on a consumer box, naming why, and the optional-play menu offers a
consumer only the `all` plays. The design is in
[Plan 00228](../CLAUDE/Plan/Completed/00228-consumer-install-without-github/PLAN.md).

## Core Playbooks (Automatically Run)

These playbooks are executed automatically by `playbook-main.yml` during initial installation. They run in the order listed below. Do **not** run them manually — just run `playbook-main.yml`.

### play-AA-preflight-sanity.yml

**Purpose**: Validates system requirements\
**Actions**:

- Verifies Ansible version >= 2.9.9
- Confirms Fedora distribution and version
- Ensures system matches target in `vars/fedora-version.yml`

### play-AB-dnf-upgrade.yml

**Purpose**: DNF upgrade — refresh and upgrade all packages\
**Actions**:

- Refreshes DNF metadata
- Upgrades all installed packages to latest versions (a no-op under `./run.bash` and
  `./run.bash --consumer`, which upgrade every package before any Ansible process starts, so
  python3 is never replaced under a running `ansible-playbook`: Plan 00229)
- Removes half-installed kernels, and says a reboot is due when the running kernel is not the
  newest installed

### play-basic-configs.yml

**Purpose**: Essential system configuration\
**Actions**:

- Installs basic packages (vim, wget, bash-completion, htop, btop, etc.), and removes packages
  the repo does not want (Thunar, whose D-Bus file-manager name clashes with Nautilus)
- Sets up Vim with Deus colorscheme
- Configures bash environment and custom PS1 prompt, with its stale-fetch mark
  (`_git-fetch-age`, a Go binary built from `src-go/`, so this play imports `play-golang.yml`)
- Moves bash history (user and root) to a private `~/.local/state/bash/history`, written at
  every prompt and never truncated, and gives the desktop user a Ctrl+R that ranks the
  current directory's commands first, with up-arrow kept to the current terminal — see
  [configuration.md](configuration.md#bash-environment)
- Copies SSH keys to root user
- Sets `kernel.yama.ptrace_scope=1` (`/etc/sysctl.d/60-fedora-desktop-ptrace.conf`, which
  overrides Fedora's default of 0), applies it and reads it back: a process can attach to
  another only if it started it, so nothing running as you can read a password out of a
  running sudo, Ansible or ssh. As your user you can no longer `gdb -p` or `strace -p` a
  process you did not start; run the tool as the parent (`strace <cmd>`), or use sudo
- Installs YQ binary
- Caps the journal's size (`/etc/systemd/journald.conf.d/50-fedora-desktop-size.conf`,
  `journald_system_max_use` in `host_vars`, 500M by default) and restarts journald when the
  cap changes; `update-only --tidy` vacuums to the same cap at each `shutdown-with-update`.
  The journal is kept on disk (`Storage=persistent`) and is the one system log: rsyslog is
  disabled and stopped on every run (never masked) unless `host_vars` sets
  `rsyslog_disabled: false`, for a host that forwards or reads syslog. The rotated
  `/var/log/messages-*` files already on disk are not removed by the play: the rsyslog
  package's logrotate stanza has no `notifempty`, so logrotate keeps rotating the empty file
  and the old ones drop off after its rotate count (Fedora's default is weekly, rotate 4)
- Optimizes DNF with parallel downloads
- Configures hardware settings
- On the **desktop** profile, installs ABRT, sets the crash-reporting policy
  (`abrt_auto_reporting`) and installs a daily timer that removes problem records older
  than `abrt_retention_days` — see [configuration.md](configuration.md#crash-reporting-abrt)

### play-prevent-ssh-suspend.yml

**Purpose**: Prevent suspend during SSH sessions\
**Actions**:

- Configures systemd inhibitor so active SSH sessions block suspend
- Reads the AC suspend policy back as the target user, over that user's own session bus, and
  **aborts the run** unless it is `'nothing'` — a policy written but not in effect is a failed
  fix, not an applied one

### play-suspend-and-lid-policy.yml

**Purpose**: Make a suspend request stick, and set lid-close behaviour\
**Actions**:

- Configures systemd-logind lid-close action (suspend on battery, ignore on AC)
- Keeps UPower reporting the lid (`IgnoreLid=false`) and asserts it does, because GNOME
  switches the built-in panel off from UPower's lid state: without it a docked laptop with
  the lid shut keeps an invisible monitor windows get lost on. Suspend is unaffected —
  logind reads the lid itself
- Disarms the AC adapter and USB-C power-delivery ports as wakeup sources, so unplugging a
  cable cannot abort a suspend in progress
  - **Trade-off you will notice**: plugging in the mains no longer wakes a sleeping machine.
    Use the lid or the power button. USB and Thunderbolt stay armed, so waking from an
    attached keyboard still works.
- Installs a `system-sleep` hook that re-issues the suspend if it aborts within 10s with the
  lid still closed (window derived from the ~3s abort measured in Plan 00104)
- Enables GNOME idle-suspend on battery (the AC sibling stays disabled — see
  `play-prevent-ssh-suspend.yml`)
- Stops the **GDM greeter** idle-suspending a plugged-in machine, via a `dconf` drop-in for the
  `gdm` database. The greeter owns the display whenever nobody is logged in, and otherwise
  inherits GNOME's default of suspending on AC after 900s — which is how a machine left running
  overnight was found asleep after its session died
  - The `dconf update` compile is **gated on the database actually being stale**, not run every
    time. It rewrites every database under `/etc/dconf/db`, including the `local` and `site`
    ones a logged-in user's profile stacks, and each rewrite notifies live sessions — a
    notification that has crashed a running GNOME Shell. The gate compares each compiled
    database against its drop-ins, so a stale one is still repaired on any run
- Verifies the wakeup policy applied, printing a `COVERAGE:` line on every real run (skipped
  under `--check`, where sysfs has not been written). A host with no such hardware passes and
  says so rather than failing

**This play is on the default provisioning path and will abort the run** (`any_errors_fatal`)
in five cases:

- UPower does not report a lid on a host whose firmware has one — GNOME would keep the
  built-in panel live with the lid shut (skipped under `--check`, where upowerd has not been
  restarted).
- `/usr/lib/systemd/system-sleep` is missing — systemd scans only that path, so the recovery
  hook would be installed where nothing runs it. Checked in preflight, before anything is
  written.
- the GNOME power schema is unreadable on a non-`server` profile host — e.g. provisioning
  over SSH before first graphical login. Layer 3 cannot be set, leaving no backstop.
- the GDM greeter does not read back `'nothing'` for its AC suspend policy — the drop-in
  exists but is not in effect, which is a failed fix wearing the appearance of an applied one.
- the wakeup policy did not apply, or a targeted device could not be vouched for — its
  `power/wakeup` was unreadable, held a value that is neither `enabled` nor `disabled`, or
  its device entry no longer resolves. This check runs **last**, deliberately, so that a
  failed verification can never abort the run before the recovery hook and the backstop are
  installed.

A host with no `/sys/power/state` (cannot sleep) ends cleanly for that host instead, and a
host with no upower simply skips the `IgnoreLid` task, and a host whose firmware has no lid
skips the read-back.

### play-network-wait-tuning.yml

**Purpose**: Mask `NetworkManager-wait-online.service`\
**Actions**:

- Masks the unit outright, so boot neither stalls on it nor ends with it in a `failed` state
- Writes an `NM_ONLINE_TIMEOUT=5` drop-in that is **inert while masked** — it applies only if
  someone later unmasks the unit, capping the stall at 5s instead of the 30s default
- Clears any stale `failed` record left by earlier boots (`systemctl reset-failed`)

> **Superseded behaviour**: the first version of this play (Plan 00044) only capped the timeout
> to 5s. That reduced the stall but the unit still *failed* on every Wi-Fi-only boot — the cap
> fires **as** the failure exit rather than avoiding it. Plan 00053 replaced the cap with the
> mask. To reverse: `sudo systemctl unmask NetworkManager-wait-online.service`.

### play-mask-intel-lpmd.yml

**Purpose**: Mask `intel_lpmd.service` where it only produces boot noise\
**Actions**:

- Probes for the unit and masks it **only if present** — a no-op on hosts without it (e.g. AMD),
  which is why it can be imported unconditionally
- Removes the recurring `Open /proc/sys/kernel/sched_itmt_enabled failed` error from
  `journalctl -b -p err` on Intel hosts whose kernel does not expose that knob

> On a TuneD-managed desktop, `tuned-ppd` already owns the GNOME Power Mode panel, so masking
> `intel_lpmd` does not change the user-visible power model. To reverse:
> `sudo systemctl unmask intel_lpmd.service`.

### play-systemd-user-tweaks.yml

**Purpose**: Systemd user service tweaks\
**Actions**:

- On a developer install, enables lingering for user systemd services (survive logout, start
  at boot)
- Applies user-level systemd configuration adjustments
- Installs the disk alert (tag `disk-alert`): `fd-disk-alert.timer` runs `_fd-disk-alert`
  hourly in your user manager. A local filesystem at or over `disk_alert_threshold_percent`
  used (`host_vars`, 85 by default) gets a line in
  `journalctl --user -u fd-disk-alert.service --no-pager` and, while you are logged in to the
  desktop, a critical notice naming `reclaim`: once when it crosses the line, then every 6
  hours while it stays over. It runs from boot on a developer install, and while you are logged
  in on a consumer one

### play-nvm-install.yml

**Purpose**: Node.js environment setup\
**Actions**:

- Installs Node Version Manager (NVM)
- Installs Node.js version 20
- Sets up bash integration

### play-git-configure-and-tools.yml

**Purpose**: Git environment configuration\
**Actions**:

- Configures git user name and email
- Installs bash-git-prompt with Solarized theme; its background fetch runs `_git-prompt-fetch`
  (a Go binary from `src-go/`, so this play imports `play-golang.yml`), which can never ask
  for a passphrase. It is checked out at the commit in `bash_git_prompt_version`, fetched on
  every run; an edit to a tracked file in `~/.bash-git-prompt` stops the play
- Installs GitHub CLI (gh)
- Adds a bashrc prompt offering to start `ssh-agent` on SSH sessions without one
- Signs every commit and tag with this machine's login key, `~/.ssh/id`, through the
  ssh-agent that holds it unlocked. `play-github-cli-multi.yml` signs each GitHub account's
  repositories with that account's login key, and registers them all as signing keys. A
  ccy container signs with the session's own SSH key. A headless box provisioned with
  `RUN_BASH_GITHUB_ACCOUNTS=none` has no login key and does not sign. See
  [configuration.md](configuration.md#commit-signing).
- Note: SSH keys are generated by run.bash as ~/.ssh/id (Ed25519)

### play-git-hooks-security.yml

**Purpose**: Configure git security hooks\
**Actions**:

- Deploys project-level git hooks via `core.hooksPath`
- Scans staged files and commit messages for secrets/sensitive patterns

### play-firefox.yml

**Purpose**: Firefox with enterprise policies\
**Actions**:

- Firefox browser from DNF
- **Firefox Profile Switcher Connector** for multi-profile management
- **Enterprise policies** via `/etc/firefox/policies/policies.json`

**What policies control**:

- Default homepage and search engine
- Extension installation sources
- Privacy and security settings
- Update behaviour
- Developer tools access

**Customizing policies**: Edit `files/etc/firefox/policies/policies.json` in repository, re-run playbook

### play-github-cli-multi.yml

**Purpose**: Multi-account GitHub CLI management\
**Actions**:

- **Multiple GitHub accounts** (work, personal, open-source, etc.)
- **SSH keys per account** with account-specific configuration
- **Commit signing per account**: each account's login key signs in that account's
  repositories and is registered on it as a signing key, with `~/.ssh/id` registered too.
  See [configuration.md](configuration.md#commit-signing).
- **Bash helper functions** for seamless account switching
- **Account-specific operations** (clone, remote setup, gh commands)

**Setup process**:

1. Authenticate each account **with the required scopes** via `./scripts/gh-account-setup.bash` (do **not** use a bare `gh auth login` — it misses the scopes the playbook audits for)
2. Run the playbook to deploy SSH config and regenerate the bash helper functions
3. SSH keys are generated per account, and uploaded as login and signing keys, automatically
4. Bash functions are available after `source ~/.bashrc`

> Full workflow, commands, scopes, and troubleshooting: **[GitHub Multi-Account Management](github-multi-account.md)**.

**Available functions**:

```bash
gh-list                    # List all configured accounts
gh-whoami                  # Show current active account
gh-status                  # Check authentication status
gh-switch work             # Switch to work account
github-test-ssh            # Test SSH for all accounts

# Account-specific commands (example with 'work')
gh-work pr list            # Run gh CLI as work account
clone-work owner/repo      # Clone with work account SSH
remote-work owner/repo     # Set git remote for work account
gh-token-work              # Get GitHub token
gh-work-make-default       # Set as default account
```

**Configuration files**:

- Account definitions: `environment/localhost/host_vars/localhost.yml`
- SSH keys: `~/.ssh/github_<alias>` (per account)
- SSH config: `~/.ssh/config` (separate host blocks)
- Bash functions: `~/.bashrc-includes/gh-aliases.inc.bash`

**Adding new accounts**: `./scripts/gh-account-setup.bash --add=alias:username` then re-run the playbook — see [GitHub Multi-Account Management](github-multi-account.md#adding-a-new-account-the-important-workflow)

**Example workflow**:

```bash
# Work on company project
gh-switch work
clone-work company/private-repo
cd private-repo
gh-work pr create

# Switch to personal project
gh-switch personal
clone-personal myusername/hobby-project
cd hobby-project
gh-personal issue list
```

### play-fonts.yml

**Purpose**: Microsoft core fonts, and colour emoji in terminals\
**Actions**:

- Installs the Microsoft core fonts (msttcore)
- Installs Noto Color Emoji and deploys `/etc/fonts/conf.d/69-colour-emoji-fallback.conf`,
  which makes it the emoji fallback after the text fonts, so a terminal draws colour emoji
  instead of Symbola's or Noto Emoji's monochrome ones, while digits stay in the text font
- Rebuilds the font caches when that file changes, and keeps every system font cache file
  readable by every user (0644) on each run
- Moves Symbola, which Fedora prefers for serif, after the colour font in the serif list

The cost of the fallback: a text symbol such as a check mark that none of the fonts listed
for the family has, but some other installed text font has, is now drawn from the colour
emoji font. Flatpak apps read their own fontconfig and are not changed by this file.

A running program keeps the fonts it started with. After this play changes the file, or after
a `dnf upgrade` replaces an emoji font, close and reopen terminal windows: a terminal left
open across a font upgrade can draw the wrong emoji (Plan 00185, issue #60).

### play-rpm-fusion.yml

**Purpose**: Third-party repository setup\
**Actions**:

- Enables RPM Fusion free and non-free repositories
- Required for many multimedia codecs and proprietary software

### play-browsers.yml

**Purpose**: Additional browsers\
**Actions**:

- Installs Google Chrome, Brave and Vivaldi from their vendor DNF repositories. Pure
  Chromium is deliberately excluded — it has no Widevine, so DRM streaming stays broken
- Owns each vendor repository file. Chrome's and Vivaldi's packages would otherwise
  write their own copy on every install and upgrade (`repo_add_once` in
  `/etc/default/`), and Vivaldi's copy repeats the `[vivaldi]` id, which makes dnf refuse
  to use either

### play-toolbox-install.yml

**Purpose**: JetBrains Toolbox installation\
**Actions**:

- Downloads and installs JetBrains Toolbox
- Configures desktop integration
- Keeps Toolbox's own autostart entry at mode 0644 on every run. Toolbox writes it
  executable, and the autostart generator complains at every login

### play-lxc-install-config.yml

**Purpose**: LXC full-system containers\
**Actions**:

- Installs LXC from the `ganto/lxc4` Copr, plus `lxc-templates` and the play's declared
  dependencies (`dnsmasq`, `iptables-nft`, `NetworkManager`)
- Configures container networking
- Sets up SSH configuration for containers
- Binds `lxcbr0` to firewalld's trusted zone where firewalld is installed; it never installs or
  starts a firewall
- Detects rootful Docker: on Docker hosts it reconciles the DOCKER-USER iptables chain for LXC outbound connectivity (run the optional `play-docker.yml` first), and stops if Docker is not on its iptables firewall backend, the only one that creates that chain; on podman-only hosts the Docker-coexistence block is skipped

### play-podman.yml

**Purpose**: Install Podman and podman-compose (default container engine)\
**Actions**:

- Installs Podman (rootless, daemonless)
- Installs podman-compose for compose-file workflows
- Default engine for CCY and all new container work
- Installs `container-images` from the pinned ccy release, and `container-images-prune.timer`, the daily prune of the podman store (see [Containerization Guide](containerization.md#the-daily-prune-of-the-podman-store))
- See [Containerization Guide](containerization.md) for Podman vs Docker role split

### play-golang.yml

**Purpose**: Go toolchain, imported by `play-python.yml` and `play-claude-yolo.yml` (not optional)

- Golang compiler and standard tools from DNF repositories
- Fails below `golang_min_version`, which `vars/golang.yml` holds
- The toolchain only: no QA tooling, because `play-claude-yolo.yml` imports this play and runs unattended on self-update
- `golangci-lint` and `gcc` (for `go test -race`) are installed by `play-python.yml`, the QA toolchain play, which also imports this one so its toolchain check finds `go`

### play-python.yml

**Purpose**: Python development environment\
**Actions**:

- **pyenv** for Python version management
- **Python versions**: 3.11.13 (LTS), 3.12.11 (stable), 3.13.1 (latest)
- **PDM** (Python Dependency Manager) for modern dependency management
- **pipx** for isolated CLI tool installations
- **Hugging Face Hub CLI** for ML model management
- Development dependencies: SDK headers, compression libs, cryptography support
- The QA toolchain at the `.qa-versions` pins (ruff, semgrep, shellcheck, golangci-lint, with the gcc `go test -race` needs); the Go toolchain comes from the `play-golang.yml` it imports

**What you get**:

```bash
# Switch Python versions
pyenv versions
pyenv global 3.12.11

# PDM workflow
pdm init
pdm add requests
pdm install

# Isolated tools
pipx install black
pipx install ruff
```

**Installed Python versions**:

- 3.11.13 - Long-term support (recommended for production)
- 3.12.11 - Current stable (best balance)
- 3.13.1 - Latest features (experimental)

**Package managers**:

- pip - Standard (pre-installed with Python)
- PDM - Modern, fast, PEP-compliant (recommended for new projects)
- pipx - For installing CLI tools in isolation

### play-claude-yolo.yml

**Purpose**: Claude Code on the host (`cc`) and in a container (CCY)\
**Actions**:

- **Claude Code CLI**: installs the native `claude` binary on the `latest` channel and
  deploys the `cc` wrapper, which shares CCY's token pool and lib
- Tightens the host `~/.claude` session store and the `~/.claude.json` state file beside it to
  owner-only permissions
- Installs ccy from the pinned release of `lts-agentic-ccy`
  (`files/usr/local/share/ccy/ccy-release.pin`): each command (`claude-yolo`, `ccy-teams`,
  `ccy-sessions`, `cc-claude` and the rest) is downloaded and refused unless its sha256 is the
  pinned one, and the launcher, its libs and the image's build context come from the release's
  tarball, checked the same way. The image is built from the release's commit. The checkout
  holds no copy of ccy's source
- On a host that declares teamchat (`teamchat_teams` or `teamchat_owner_group`), installs the
  pinned teamchat release's programs (`tasks/teamchat-release-install.yml`, shared with
  `play-teamchat.yml`): the ccy pin couples teamchat's to its own, and the unattended
  self-update runs only this play. The host must have had `play-teamchat.yml` run first
- Installs Go through the `play-golang.yml` it imports, for the command still built from the
  checkout (`chat-client-info`)
- Removes the per-container Go caches older launchers kept (`~/.cache/ccy/<container>/go` and
  its lock); a link there is refused rather than followed
- Removes what the retired `claude-browser` left, its image only while `/opt/claude-browser` is
  still there to show whose image it is. A `claude-browser:latest` image without that directory
  stays, and so does a distrobox container called `playwright-tests`: nothing on the host shows
  who made either (rule `container-removed-by-name`)
- **CCY (YOLO Mode)**: General-purpose development container with browser automation built in
- Unified token management
- Custom Dockerfile support per project
- Proper isolation with container home directories
- Uses Podman by default (rootless); Docker override available
- See [Containerisation Guide](containerization.md) for full details

> **Note**: `cc` and CCY are one play because `cc` sources CCY's lib at runtime. Deployed
> separately, a new lib could run under an old `cc`.

### play-claude-code-consumer.yml

**Purpose**: `ccc`, Claude Code in a safe container for someone who does not write code\
**Actions**:

- Builds CCY's image (`tasks/claude-yolo-image.yml`, shared with `play-claude-yolo.yml`),
  installs the `ccc` command of the same pinned ccy release (sha256-checked, issue #736), and
  adds a "Claude" entry to the app grid
- `ccc` is turned off for now: every run says so and exits 1 until fedora-desktop issue #452
  (a session can make the host run code) is fixed
- `ccc` always works in `~/CCC`, a local git repository with no remote; it mounts only that
  folder and its own Claude state, signs in once into CCY's token pool, and needs no GitHub
- Inside a `ccc` session the folder's `.git` is read-only, so `git add` and `git commit` fail
  there; `ccc` commits the changed folder itself when the session ends
- Core on every install; imports `play-podman.yml`, which is now for every audience
- Design and the parity with CCY: `CLAUDE/Plan/00233-ccc-claude-code-for-consumers/PLAN.md`

**What's installed**:

- git, gh, ripgrep, jq, yq, vim, python, Node.js (current LTS), Claude Code
- **agent-browser CLI**: Token-efficient browser automation (no Playwright needed), driving
  **two engines** — Chromium, and Lightpanda — through three mode-named wrappers

**Key features of agent-browser**:

- 93% context reduction for multi-page flows vs traditional DOM inspection
- Headed mode (`agent-browser-headed`) for watching a run on your desktop
- Reference-based selection (`@e1`, `@e2`) from compact accessibility snapshots
- Version-matched built-in docs: `agent-browser-headless skills get core --full`

**Three commands, one CLI** — the mode is always explicit; bare `agent-browser` is blocked
and prints this matrix:

| Command                       | Engine     | Window? | Per page fetch                 | Use for                                                       |
| ----------------------------- | ---------- | ------- | ------------------------------ | ------------------------------------------------------------- |
| `agent-browser-headed`        | Chromium   | yes     | ~1.2 s, 15 procs, ~1345 MB RSS | The user asked to watch: acceptance tests, UI debugging       |
| `agent-browser-headless`      | Chromium   | no      | ~1.2 s, 15 procs, ~1345 MB RSS | Screenshots, PDFs, geometry, visual checks nobody watches     |
| `agent-browser-lite-headless` | Lightpanda | no      | ~0.4 s, 1 proc, ~25 MB RSS     | Reading, text/markdown extraction, scraping, JS-rendered SPAs |

Lightpanda executes JavaScript with the same fidelity as Chromium (verified against
`fetch()`, ES modules, custom elements + shadow DOM and a React 18 client render) but has
**no layout or paint pipeline**. It fails *silently* outside that scope: `screenshot`
exits 0 while writing a placeholder image, and `get box` exits 0 while returning
fabricated geometry. Pick the engine by the task; do not rely on the exit code.

**Usage**:

```bash
# Create a token
ccy --create-token

# General development (browser automation included)
cd ~/Projects/my-project
ccy

# Inside CCY — cheap engine for content. Name the session on every command and
# close it in the same chain: the daemon persists between calls, so a session
# you do not close outlives the task.
agent-browser-lite-headless --session docs open https://example.com \
  && agent-browser-lite-headless --session docs get text body \
  && agent-browser-lite-headless --session docs close

# Full Chromium while you watch — a headed session is a real window on the
# desktop, so the close is not optional.
agent-browser-headed --session ui open https://example.com
agent-browser-headed --session ui snapshot -i        # Get @refs for elements
agent-browser-headed --session ui click @e5          # Click using reference
agent-browser-headed --session ui fill @e3 "test"    # Fill form fields
agent-browser-headed --session ui screenshot /tmp/page.png
agent-browser-headed --session ui close              # Close what you opened, every time

# Same Chromium, no window, for unattended visual work
agent-browser-headless --session shot open https://example.com \
  && agent-browser-headless --session shot screenshot /tmp/page.png \
  && agent-browser-headless --session shot close
```

A forgotten session is reaped by the image's idle timeout after five minutes, down from
upstream's hour; see `AGENT_BROWSER_IDLE_TIMEOUT_MS` in [ccy.md](https://github.com/LongTermSupport/lts-agentic-ccy/blob/main/docs/ccy.md#per-project-configuration).
That is the safety net for a crashed agent, not a substitute for closing. Each command also
allows only one open session at a time and refuses a second; see
[One open session per browser command](https://github.com/LongTermSupport/lts-agentic-ccy/blob/main/docs/ccy.md#one-open-session-per-browser-command).

**Token efficiency example**:

```bash
# Traditional DOM inspection: 100,000+ tokens for 5-page flow
# agent-browser: ~8,000 tokens for same flow (93% reduction!)
```

**Custom Dockerfiles**:

```bash
# AI-guided customisation (comprehensive planning)
ccy --custom-docker

# Quick template-based customisation
ccy --custom
```

### play-comms.yml

**Purpose**: Communication applications\
**Actions**:

- Enables Flathub repository
- Installs Slack
- Grants the Slack sandbox read-only access to the home directory, so a file
  dragged in from Nautilus outside `~/Downloads` can be read instead of being
  rejected as "a type of file not supported by Slack"
- Grants it read-only access to `/var/lib/lxc` as well, so a file in a folder
  symlinked into an LXC container can be dragged in too

### play-gnome-shell.yml & play-gnome-shell-extensions.yml

**Purpose**: GNOME desktop customization and extensions

**GNOME Text Editor** (`play-gnome-shell.yml`): installs the editor and writes a per-user
`~/.local/share/applications/org.gnome.TextEditor.desktop` so each file opens in a new
window on the current workspace. Undoing it is in
[configuration.md](configuration.md#gnome-text-editor-windows).

**System extensions**:

- **dash-to-dock**: Application dock with customization. Intellihide is set to
  `ALL_WINDOWS` so the dock hides behind any overlapping window; on the default
  focused-application mode it stayed on top of an un-maximised Ptyxis terminal

**Third-party extensions** (via gnome-shell-extension-installer):

- **Blur my Shell** (3193): Blur effects for panels and overview
- **Vitals** (1460): System monitoring (CPU, memory, temperature)
- **AppIndicator Support** (615): System tray icons
- **Clipboard Indicator** (779): Clipboard history manager
- **Just Perfection** (3843): Customize GNOME Shell behaviour
- **Tiling Shell** (7065): Window tiling and snapping
- **Space Bar** (5090): Workspace navigation enhancements

**Custom extensions**:

- **workspace-names-overview**: Show workspace names in overview

**The declared set**: all three groups above are listed in
`vars/gnome-shell-extensions.yml`, which is the single source the play, the VM
acceptance check and the pre-commit secret scanner all read. Nothing keeps a
second copy.

**Enabling**: every extension in that file — including the DNF-installed
dash-to-dock — is written into `org.gnome.shell enabled-extensions` as declared
state, not requested with `gnome-extensions enable`. That command asks the
*running* shell to enable a UUID, and on a fresh install the shell has not
scanned the new directory yet, so the request is lost: the VM acceptance lab
found a fresh desktop ending with everything installed, compiled and loaded, and
none of it enabled. The setting is read at session start and watched live, so
declaring it works either way.

Two things the play deliberately does **not** do. It never removes anything from
the list, so extensions you enabled yourself survive every run. And it only ever
declares, enables and health-checks the UUIDs in that file — your own extensions
in the same directory are not touched, not re-enabled if you turned them off, and
cannot fail the run if one of them goes stale.

On a fresh install they come up in the session after the reboot `run.bash`
recommends.

**What you get**:

- Enhanced window management (tiling)
- System monitoring in top bar
- Clipboard history access
- Visual enhancements (blur effects)
- Better workspace navigation

### play-markless.yml

**Purpose**: Install Markless — terminal-based Markdown viewer\
**Actions**:

- Installs Markless for rendering Markdown in the terminal

### play-tmux-sessions.yml

**Purpose**: Detachable terminal sessions for long-running work, with the multiplexer hidden
behind one key (scope `general`, so servers get it too)\
**Actions**:

- Installs `tmux` and deploys the system-wide `/etc/tmux.conf`
- Status bar off (Claude Code's own status line stays the only one), mouse on, 50k scrollback
- **F12** opens a menu: new / rename / switch / detach / kill session
- Proves tmux parses the deployed config before the play reports success

User guide: [tmux-sessions.md](tmux-sessions.md)

### play-terminal-emulators.yml

**Purpose**: Modern high-performance terminal emulators optimized for Claude Code\
**Actions**:

- **Alacritty**: GPU-accelerated, lowest input latency, OpenGL rendering
- **Kitty**: Feature-rich with native tabs, image protocol, ligature support
- **Ghostty**: New GTK4 terminal (v1.0 Dec 2025), zero config, hundreds of themes
- **Foot**: Wayland-native minimalist, 21MB memory, CPU rendering, server/client mode

**Comparison**:

| Terminal  | GPU | Latency | Features | Memory | Best For                |
| --------- | --- | ------- | -------- | ------ | ----------------------- |
| Alacritty | ✅  | Lowest  | Minimal  | ~50MB  | Speed, responsiveness   |
| Kitty     | ✅  | Low     | Rich     | ~80MB  | Power users, features   |
| Ghostty   | ❌  | Low     | Balanced | ~40MB  | GTK integration, themes |
| Foot      | ❌  | Medium  | Minimal  | ~20MB  | Wayland, efficiency     |

All terminals support:

- True colour (24-bit)
- Fast rendering
- Excellent Claude Code performance
- Customizable via config files

**Usage**:

```bash
# Launch your preferred terminal
alacritty
kitty
ghostty
footclient  # or 'foot' for standalone
```

### play-vscode.yml

**Purpose**: Visual Studio Code installation\
**Actions**:

- Adds Microsoft's official Fedora repository
- Installs VS Code with GPG key verification
- Latest stable version

**Recommended extensions** (install via VS Code):

- Python: ms-python.python
- Rust: rust-lang.rust-analyzer
- Go: golang.go
- GitLens: eamodio.gitlens
- Claude Code: Anthropic's official extension

### play-vpn.yml

**Purpose**: VPN client setup\
**Actions**:

- **WireGuard** tools and NetworkManager integration
- **OpenVPN** firewall rule, only where firewalld is already installed (the play never installs or
  starts a firewall)
- Network profile importing

**Usage**:

```bash
# Import WireGuard config
nmcli connection import type wireguard file vpn-config.conf

# Connect
nmcli connection up vpn-name

# Disconnect
nmcli connection down vpn-name
```

### play-teamchat.yml

**Purpose**: Agent team bus v2 host (teamchat), imported by `playbook-main.yml` only for a host
that declares `teamchat_teams` or `teamchat_owner_group`\
**Actions**:

- Installs the signed teamchat release that `files/usr/local/share/teamchat/teamchat-release.pin`
  names: each binary for the target's architecture is downloaded and refused unless its sha256
  is the pinned one; nothing is built. The install is `tasks/teamchat-release-install.yml`,
  which `play-claude-yolo.yml` imports too
- Installs the pinned Tuwunel homeserver, the units teamchat-admin prints, and applies each team
  declared in `teamchat_teams`
- Runs against any inventory host (`teamchat_hosts`); each part runs alone with `--tags`. The
  play's header comment is the full reference

### play-gsettings.yml

**Purpose**: Desktop settings configuration\
**Actions**:

- Applies custom GNOME settings via dconf: Caps Lock off, middle-click paste of the
  selected text on, and middle-click no longer closes Ptyxis tabs

### play-ZZ-repo-cleanup.yml

**Purpose**: Repository cleanup — remove orphaned third-party repos / COPRs\
**Actions**:

- Removes stale or orphaned DNF repository files added by earlier playbooks
- Runs after all the other plays that add repositories (ZZ prefix)

### play-ZZZ-passwordless-sudo.yml

**Purpose**: Passwordless sudo, set by the host's declared choice, last in a main run\
**Actions**:

- On a developer desktop, keeps `NOPASSWD: ALL` for the user when host_vars says
  `passwordless_sudo_for_unattended_deploys: true` (a host whose deploys an agent runs
  unattended), and removes it when it says false or says nothing; any other value stops the
  play before it changes anything
- On the **server** profile and a consumer install it removes that grant, because a permanent
  `NOPASSWD:ALL` on a box reached by automation is a ladder to root (headless runs get their
  credential from the preflight contract instead — see
  [headless-provisioning.md](headless-provisioning.md))
- Removes the kickstart's first-boot rule (`/etc/sudoers.d/99-fedora-desktop-setup`); the
  kickstart's first-boot wrapper removes it too, for a run that fails before this play
- Runs last: run.bash decides once, before a run, whether Ansible needs the sudo password, so a
  grant revoked earlier would fail every later play; no other play touches the grant, so a play
  run on its own leaves it as it was. Within the play, each removal runs only where what it
  removes exists, so the last grant to go is removed by the play's last privileged task

## Optional Playbooks

Run these manually as needed after the main installation completes.

**General syntax**:

```bash
cd ~/Projects/fedora-desktop
./playbooks/imports/optional/<category>/<playbook>.yml
```

**Note:** Most optional playbooks don't require `--ask-become-pass` as they use sudo internally. If prompted for a password, just enter your sudo password.

### Common Optional Features

Popular add-ons for development work:

#### play-advanced-kernel-management.yml

Auto-retain previous minor kernel version:

- Keeps prior kernel available for rollback after upgrades

#### play-agent-bus-element.yml

Element Desktop for watching an agent team bus (Plan 00161):

- Installs the Element Desktop Flatpak and, for each team in `agent_bus_element_teams`
  (host_vars; placeholder in `localhost.yml.dist`), a locked-down profile pinned to the
  team's homeserver and an "<team> team (Element)" launcher
  (`flatpak run im.riot.Riot --profile <team>`)
- Each team opens in its `client:` (`element` or `lightning`), else `agent_bus_matrix_client`,
  else Element. A Lightning team gets its own instance under
  `~/.var/app/org.lightning_matrix.Lightning/teams/<team>/`, its homeserver pre-filled, and an
  "<team> team (Lightning)" launcher, written by the Go command `agent-bus-lightning` (tag
  `agent-bus-lightning`). The launcher groups the team's notifications on their own and names
  the team settings preset the play places in Lightning's data root
  (`lightning-team-preset.ini`, vendored from lightning-lts). A team moved to the other client loses its launcher there and keeps
  its signed-in data; a Lightning instance is never removed, only shown by the play as kept,
  for you to delete
- Refuses a `user_login` holding pingbus bundles (`~/.config/pingbus/`): the profile
  holds the human's session, so agents run as a dedicated user, never as the human. The
  one folder it tolerates is what `cc --teams` leaves, the owner's Matrix consent
  record alone (`check_user` in `helpers/agent_bus/element.py` is the rule)

#### play-claude-devtools.yml

Claude DevTools (ccdt) — retired. The play now only removes what its old install made: the
`ccdt` command, its shell alias, `/opt/claude-devtools`, and the `claude-devtools` image while
that directory is still there to show whose image it is. Where the directory has already gone,
the image stays.

#### play-clean-paste.yml

Clean Paste — Ctrl+Alt+V clipboard sanitiser:

- Strips formatting and hidden characters from clipboard content before pasting

#### play-cli-tools.yml

CLI Tools — the one home for small command-line utilities (rule:
[AnsibleStyle.md](../CLAUDE/AnsibleStyle.md#small-cli-utilities-go-in-play-cli-toolsyml)):

- **`imgpaste <image>`** prints a short bash block that carries the image as base64 with
  its sha256. Paste the block into any agent's chat, including one on a remote server
  with no clipboard. The agent runs it, the checksum proves the paste arrived intact, and
  the agent views the decoded WebP. Big or busy images are shrunk step by step until the
  block fits about 40,000 characters, the size an agent is known to copy exactly; one
  that cannot fit is refused with a hint to crop it. Installs ImageMagick (and asserts it
  can write WebP) and `file`
- **`open`** opens any file, directory or URL. It uses the registered default app when
  there is one, like `xdg-open`, and shows a chooser when there is not (fzf, else a
  numbered menu; `-a` forces it). It never offers a GUI app with no display: over SSH you
  get terminal viewers, and only installed ones. `open .`, `open -l FILE` (what could
  open this), `open -d FILE` (choose and remember), `open -t FILE` (terminal only),
  `open -n FILE` (print the command, run nothing). A Go binary built from
  `src-go/cmd/open` (the play installs the Go toolchain first); desktop apps are listed,
  registered as defaults and started through `gio`. Installs the MIME and viewer stack it
  delegates to (`xdg-utils`, `perl-File-MimeInfo`, `fzf`, `chafa`, `w3m`,
  `poppler-utils`, `bsdtar`, `jq`, `tree` and others). Fedora ships no `/usr/bin/open`,
  so nothing is masked
- **`randfile [DIR]`** prints one random file of DIR (the current directory by default):
  regular files only, not hidden ones, not in subdirectories. It composes with `open`:
  `open "$(randfile)"`, `open "$(randfile ~/Pictures)"`. Plain bash
- **`convert FILE --to FORMAT[,FORMAT...]`** writes FILE in each format beside it
  (`convert notes.md --to docx` makes `notes.docx`); `convert FILE` lists what FILE can
  become. It calls a proven converter for each pair and converts nothing itself: Markdown
  to DOCX through `pandoc`, which the play installs. An existing output is kept unless
  `--force`, and a failed conversion leaves no half-written file. A Go binary built from
  `src-go/cmd/convert`. In the login user's shells it shadows ImageMagick's legacy
  `/usr/bin/convert` alias; run ImageMagick as `magick`
- **`reclaim`** is a menu (a Go binary built from `src-go/cmd/reclaim`) that reports what is
  using disk (`reclaim report` prints it non-interactively) and runs targeted cleanups
  (dnf autoremove/clean, old kernels, journal vacuum, container prune,
  flatpak/cache/trash, and Rust `target/` build trees not built for 14 days),
  **each behind an explicit confirmation**; `reclaim build-trees` lists the Rust build trees
  with their size and age without removing anything. Installs `ncdu`, `duf`
  and `trash-cli`, plus the `baobab` GUI analyser on desktops only
- **`mpv FILE`** plays an audio or video file from a terminal (`mpv clip.ogg`). Installed
  on desktops only, from Fedora's own repositories (no RPM Fusion needed)
- **`compress` / `uncompress`** in `/usr/local/bin` wrap a pinned static `ouch` binary:
  `compress myfolder` makes `myfolder.tar.xz` (`--zip`, `--7z`), and `uncompress` extracts
  any supported archive into `./NAME/`. The play refuses to run while the `ncompress`
  package is installed, because its legacy `/usr/bin/compress` would shadow the wrappers

Run one tool alone with `--tags imgpaste`, `open-command`, `randfile`, `convert-command`,
`disk-reclaim`, `mpv` or `compression-helpers`. The play is `scope: general` and in the `server-recommended` bundle.

#### play-cloudflare-dns.yml

Cloudflare encrypted DNS — DNS-over-TLS with malware filtering, no client:

- Points `systemd-resolved` at `1.1.1.2` / `1.0.0.2` (Cloudflare's malware-blocking
  "for Families" tier) over DNS-over-TLS, with certificate verification
- Replaces the only capability this host ever used WARP for — see below

#### play-cloudflare-warp.yml

**Removes** Cloudflare WARP. This play is an uninstaller, not an installer:

- The stable `cloudflare-warp` RPM hard-requires `webkit2gtk3`, which Fedora retired in F44
  (libsoup2 is EOL). The package is uninstallable **and blocks the F43 → F44 distupgrade**
  (`nothing provides webkit2gtk3 needed by cloudflare-warp-…`).
- Its install branch is intentionally dead, gated behind `cloudflare_warp_uninstall: true`.
  Flip that only once Cloudflare ships an F44-compatible RPM **and** you want the client back.
- The encrypted, malware-filtered DNS it used to provide is now supplied natively by
  `play-cloudflare-dns.yml`, with no client and no `webkit2gtk3`.

#### play-collaboration.yml

Collaboration tools:

- Installs team collaboration and screen-sharing applications

#### play-container-watch.yml

Container watchdog. It reports on processes, and it **automatically stops a container that
is in a runaway restart loop** — the one action it is permitted to take:

- Deploys the `containerwatch` helper, its CLI wrapper, and a `systemd --user` timer that runs
  periodic scans
- Reports two different things: a **process** that is both old and hot inside a container, and a
  **container in a crash loop**. The second is not a tidiness matter — a container restarting
  without bound registers a transient unit per cycle, and enough of them exhaust the session
  D-Bus accounting and take GNOME Shell down with every window you had open
- States which container engines a scan actually covered, on a clean report as well as a dirty
  one, so "0 findings" cannot quietly mean "no engine answered"
- **Stops a crash-looping container** after 100 restarts inside a rolling ten-minute window.
  Only ever a graceful `stop`, and **only** for a container whose restart policy is unbounded
  — one with no restart policy cannot be restarted by the engine anyway, so whatever is
  cycling it is something else and stopping it would not help. A capped `on-failure:N` gives
  up by itself. This puts whole classes of container out of reach by construction
- **Audits restart policies**, which is the half that helps before anything goes wrong.
  `on-failure:N` is the only policy podman caps; `always` and `unless-stopped` retry for ever
  and ignore any retry count set beside them, so a container can look bounded and not be —
  and there is no backoff, so a failing container restarts at engine speed
- `container-watch policies` lists every container's policy and acts on nothing
- **To turn stopping off**, set `"containment": false` in the watchdog's config. It must be a
  JSON boolean — `"false"` or `0` is rejected with an error rather than quietly read as
  "enabled", because a mistyped opt-out must not hand you the destructive behaviour
- **The allowlist caveat**: an allowlist entry exempts a container from containment only if it
  names the container and carries **no** `cmd_pattern`. An entry with a `cmd_pattern` is a
  statement about processes, and does not exempt the container from being stopped
- Installs no panel extension of its own: on a desktop the findings appear as the
  **Containers** section of the single Fedora Desktop panel, deployed by
  `play-fedora-desktop-panel.yml`
- Writes a `report.json` and emits a DBus signal
- **Works on a server**, where it matters most: the helper, CLI and user timer are not
  desktop-gated, and with no panel to read the journal line is the whole notification
- The single stop call site is enforced by a dedicated QA gate, which holds that one file to a
  **stricter** rule than the rest of the watchdog — it may issue a graceful stop and may not
  name `kill`, `rm`, `pause` or a force flag at all. See [CLAUDE/QA.md](../CLAUDE/QA.md)

#### play-host-health-login-report.yml

Login-time host health report — **the report never re-runs a play or installs anything**;
a play runs only when a person asks for one by name (`fedora-desktop-health --run-play`,
below):

- The desktop notification only counts the findings and says where to read them — the
  panel or `fedora-desktop-health`; it never carries the findings themselves
- Merges four checks into **one** message: DKMS modules missing a build for the
  **running** kernel, failed system and user units, and anything `shutdown-with-update`
  or `reboot-with-update` journalled as an error in the **previous** boot (a failed update
  step, or a refusal that left the machine up; one boot only, so it does not linger;
  silence from a system journal this user cannot read is reported as unchecked), whether
  the play ledger is there
  to read at all, plays that have to run again here, and repo pins
  that differ from what is installed. Where `play-self-update.yml` is enabled, also the
  unattended cycle's last result (below)
- **Plays that have to run again are exactly the plays `./run.bash --changed` runs**,
  because both use one judgement (`helpers/play_ledger/changed_plays.py`): a play whose
  own file or any file it deploys changed since the commit it last ran from (each finding
  names up to three changed paths, and on a line of its own up to three changed Go
  packages with the commands built from them), whose last full run failed, or which last ran
  from a checkout with uncommitted changes, or which has no ledger record here but whose
  deployed files show it ran (headed "no run of it is recorded here"); this holds on an
  empty ledger too. Below them the report prints the command that runs
  them all, ready to paste: this checkout's full path, found where the code runs, plus
  `run.bash --changed`. Only plays under `playbooks/imports/` are judged, as by
  `--changed`; the status document's coverage for the section names the plays it cannot
  judge (a reference it cannot follow), the plays with no record that it does not run, and the ledgered plays
  outside that directory
- A play that was run here and has since been deleted is reported as "no longer in the
  checkout". When a play is merged into another, add it to
  `helpers/play_ledger/retired-plays.json` (`{"<removed play>": "<successor>"}`): the
  successor is then reported as changed, and clears once it has run successfully at a
  commit without the old play. An entry whose play still exists, or whose successor does
  not, is reported as an error rather than ignored
- **"The ledger is marked BROKEN"** means a play ran without being recorded. The reason
  line says why. Once the cause is fixed, clear it from the checkout with
  `python3 -m helpers.play_ledger.check_freshness --clear-broken`, which is the command the
  finding prints. It never clears itself. Clearing does not recover the plays that ran
  unrecorded, so re-run any you rely on being judged. An ad-hoc `ansible -m` or
  `ansible-console` command does not mark it, nor does a play outside the checkout (a
  private play run from a linked worktree): that play gets no record, and one
  `LEDGER-PLAY-NOT-TRACKED` line on stderr names it
- **Silent when clean.** Nothing is shown on a healthy login — a check that speaks every
  time gets muted
- A check that *could not run* is reported as a finding, never as a pass. That is the
  whole point: the failure this exists for was a reboot that left both DisplayLink
  monitors dark while every automated check in the repo stayed green
- Exit 3 means "there are findings", which is a successful run of the check, so a drifted
  host does not also register as a broken service. It is deliberately not 1: Python exits
  1 for an uncaught exception, so a report that crashed would otherwise be indistinguishable
  from one that ran and found something — and `systemctl --user is-failed` would stay silent
  about a health surface that had stopped working

**One play, one collector, several triggers.** Only the triggers are profile-specific; the checks are not. `scope: general`, branching on `provisioning_profile`:

- **desktop** — a `systemd --user` unit at the **end of a graphical login**, not at boot,
  so somebody is present to read the notification. The collector also runs **hourly** on
  a `--user` timer, so drift a `git pull` introduces reaches the panel icon without a login
- **server** — `graphical-session.target` never activates and there is no session bus, so
  the timer is the only trigger. A `git fetch` at every SSH login would slow every login
  and can hang on an unreachable remote. Here the timer is **daily**, derived from the
  consumer's 14-day staleness bound rather than picked: one failed run, one reboot or a
  day powered off must not read as a stale host, but a collector that has stopped must be
  reported well inside the fortnight
- **After every play run the ledger records**, on both profiles, the play-ledger callback restarts the
  collector and waits for it, so fixing a finding clears it without waiting for the timer,
  and the run ends with the document describing it (the first shell after a
  `run.bash --changed` batch reads its last play as run). If that collection fails or
  cannot be requested, the run prints a `HEALTH-REFRESH-FAILED` line: the play itself
  succeeded, but the panel may show the old result until the next scheduled collection

**The terminal reads it on both profiles.** A `~/.bashrc-includes` snippet prints what the
collector left at the next interactive shell, locally or over SSH, and
`~/.local/bin/fedora-desktop-health` prints the whole report on demand:

- **A short notice once a day, then one line.** Every tmux pane and terminal tab is a new
  interactive shell, and the same wall of findings on each is how a report gets muted. The
  snippet prints a notice of at most ten lines the first time a given report is seen on a
  given day: the three findings that matter most, a count of the rest and of the plays that
  changed since they ran, and the commands that show and clear them. After that it prints a
  one-line reminder naming `fedora-desktop-health`, and the checkout's `run.bash --changed`
  too when plays have to run again. A report with different findings is shown again at
  once. The stamp lives beside the status document; if it cannot be written the notice
  prints again, which costs noise rather than a finding
- **`fedora-desktop-health` always answers**, with every finding and the changed plays by name
  (`run.bash --changed` says which files changed, before it asks to run them). A clean host
  gets a sentence saying so and when the status was collected, because silence is the right reply at login and the wrong
  one to a direct question. `--hold` waits for Enter before exiting, which is how the panel
  opens it in a terminal window that would otherwise close with it
- **`fedora-desktop-health --run-play <playbooks/...yml>` runs one play instead**, which
  is what the panel's play runner launches. It refuses any name that is not a
  repo-relative play under `playbooks/` which this host's ledger lists, is present in the
  checkout and is executable, and says why. The play runs through its own shebang, as
  running it by path does, and the command exits with the play's status
- **`fedora-desktop-health --rerun` runs the checkout's `./run.bash --rerun` instead**, the
  play menu, and exits with its status. It is what the panel's "Re-run a play…" row
  launches: the panel does not know where the checkout is, and this command does
- The snippet prints **only for an interactive shell**. bash reads `~/.bashrc` for a
  non-interactive shell too when sshd started it, so anything printed unconditionally
  breaks `scp`, `sftp` and `rsync` to the host with a protocol error
- It fails loudly if `~/.bashrc` does not source `~/.bashrc-includes` — run
  `playbook-main.yml` first. A snippet nothing reads looks exactly like a healthy host
- **The checkout needs a remote the timer can fetch without an agent** (on a server
  especially, where the timer is the only trigger). A timer
  has no `ssh-agent`, and the freshness check never prompts, so an SSH remote with a
  passphrase-protected key reports "never reached the remote" on every login. Use an
  HTTPS remote, or a key usable without an agent
- **A document from before the last reboot is reported as not-checked**, however recent
  it is. Only the timer route can outlive a reboot, and results collected under the
  previous kernel say nothing about DKMS modules for the one now running — which is the
  exact shape of the failure that started this work

#### play-fedora-desktop-panel.yml

The `fedora-desktop` GNOME Shell panel — **it offers; a person decides**:

- Deploys the panel extension that renders this machine's drift state from the host
  status document
- It runs no check and applies no fix. The only things it launches are a terminal
  showing the full report and a terminal showing the play menu, where a person picks
- **"Re-run a play…"** is one row, not a list of plays. It opens
  `fedora-desktop-health --rerun --hold` in the default terminal, which runs
  `./run.bash --rerun`: a numbered menu of the plays that have run here, changed or failed
  ones marked, to pick from. The label carries a count of the plays `./run.bash --changed`
  would run, the changed and failed ones, for example "Re-run a play… (2 changed)"; a play
  the check cannot judge is not counted. The panel says what
  it launched, never that a play ran — the next report reads the outcome from the ledger.
  The row does not change the icon
- **"Open the full report in a terminal"**, one row under the collection time, opens
  `fedora-desktop-health --hold` in the user's default terminal through `xdg-terminal-exec`,
  which this play installs. The panel is the indicator; the text in the terminal is the
  reading surface. The command comes from `play-host-health-login-report.yml`, and the row
  says so if that play has not run here
- **Findings wrap, and "Copy these findings" puts them on the clipboard** as the menu
  shows them. A menu label cannot be selected, and a finding can carry a command to run
- **When there are findings it offers the Claude Code handoff command**, one row at the
  bottom of the health section. Activating it **copies** the command — `claude` reads the
  repository it starts in, and the panel does not know where the checkout is, so a launch
  would open it somewhere it cannot see the playbooks. No row at all when there is no
  handoff file; the findings are still listed either way
- **An absent document reads as `unavailable`, never as healthy.** "Nothing is known
  about this host" is a third state, distinct from "nothing is wrong" — conflating them is
  the failure this plan exists for
- **"Containers"** is the container watchdog's surface (`play-container-watch.yml` runs the
  backend). It lists process and crash-loop findings and the restart-policy advisories;
  activating a finding copies its inspect command, an advisory its remedy. It reads the
  watchdog's own report and never starts a scan or touches a container. A newly appeared
  finding raises one desktop notification, deduped. The section is hidden on a host without
  the watchdog; with no report yet it says "no scan recorded since this boot" and counts
  as fine (the subject is live); an unreadable report reads as `unavailable`
- **One icon, worst of everything.** A container finding counts as a finding like any
  other: the icon takes the worst of the host-health sections and the containers section,
  using the same three states and no extra colour. The section with findings is listed
  first, and the notification names the container, so a new crash loop is visible even
  while standing drift already has the icon amber. Advisories never move the icon
- **Retires the old Container Watch extension**: removes `container-watch@fedora-desktop`
  from the declared enabled-extensions key and deletes its deployed directory, so the
  top bar carries one icon. The old icon goes at once but the containers section loads only
  at the next login, so container alerts are absent until then. Transitional; it can go once
  no managed host could still carry the old extension
- Enables the extension by **declaring the gsettings key**, not by asking the running
  shell: a fresh deploy has not been scanned yet, so `gnome-extensions enable` is silently
  lost
- Its own play rather than part of `play-host-health-login-report.yml` because the panel
  is a generic multi-section surface with a lifecycle of its own, not that report's UI
- **Log out and back in afterwards.** On Wayland that is the only way to load extension
  JavaScript; toggling the extension just restarts the code already in memory

#### play-ddev.yml

DDEV local development environment:

- Installs DDEV for PHP/WordPress/Drupal local dev
- Requires rootful Docker (run the optional `play-docker.yml` first)
- See [docs/ddev.md](ddev.md) for full setup guide

#### play-docker.yml

Docker container platform (rootful — compatibility engine for DDEV). Optional under the
podman-first policy (`CLAUDE/ContainerEngines.md`): Podman is the default engine, and
`docker-ce-cli` package-conflicts with `podman-docker`, so hosts choose one `docker` CLI
provider.

- Removes any previous rootless Docker setup (legacy cleanup)
- Adds Docker CE repository; installs Docker CE and tools
- Configures rootful system daemon (`docker.service` / `docker.socket`)
- Adds user to `docker` group (root-equivalent by design; deliberate for DDEV compatibility —
  see `CLAUDE/ContainerEngines.md` for the security trade-off analysis)
- On LXC hosts, run it before `play-lxc-install-config.yml` so the DOCKER-USER chain is
  reconciled for LXC outbound connectivity
- See [Containerization Guide](containerization.md) for rootful vs rootless rationale

#### play-distrobox.yml

Distrobox installation:

- Installs distrobox package
- Provides seamless container integration for development
- Enables running GUI apps from other distros
- Auto-shares home directory with containers
- See [Containerization Guide](containerization.md) for comparison with LXC/Docker

#### play-fast-file-manager.yml

Configure fast file manager and optimize file picker performance:

- Installs and configures a fast file manager
- Tunes GTK file-picker portal for snappier response
- See [docs/fast-file-manager.md](fast-file-manager.md) for details

#### play-btrfs-maintenance.yml

Keep a btrfs root from running out of unallocated space (skipped, and said so, where the root
is not btrfs):

- Installs `btrfsmaintenance` and sets eight keys of `/etc/sysconfig/btrfsmaintenance` in place
  (the package's other keys stay as shipped): a monthly balance of `/` with a rising usage list
  (`0 5 10 20`, so the emptiest chunks move first) and a monthly scrub; trim stays with
  `fstrim.timer` and defrag stays off
- Prints `btrfs filesystem usage -b /` before the balance, and fails on a root mounted read-only
- Starts the package's refresh unit when the file changed, so the new periods take effect, and
  starts a balance in the background instead of waiting a month. A later edit of the settings
  starts one again, and it starts at deploy whatever the power state
- A balance that stops on `ENOSPC` (no unallocated space for a later pass) is not a failure of
  the play and loses nothing; `btrfs balance cancel /` stops one, and
  `journalctl -u btrfs-balance.service` says how it ended
- Deletes nothing

#### play-ftp-camera.yml

Install camera FTP server (Sony A7V):

- Deploys an FTP server for tethered shooting from Sony cameras
- Creates a Wi-Fi hotspot profile (`ftp-camera --hotspot`) for the camera to join. Its
  password is three random words, made on the first run and saved vault-encrypted;
  `ftp-camera` shows the network name and password whenever the hotspot is up

#### play-gnome-shell-dev.yml

Install GNOME Shell development tools:

- Development dependencies for writing and testing GNOME Shell extensions

#### play-hd-audio.yml

High-fidelity audio system:

- **HD sample rate support**: 44.1kHz, 48kHz, 88.2kHz, 96kHz, 176.4kHz, **192kHz**
- **Dynamic rate switching**: Automatic based on active audio streams
- **PipeWire optimization**: Quantum tuning (32-8192) for low latency
- **Bluetooth codecs**: every installed codec and every role (A2DP, HFP) is enabled —
  LDAC (HQ), aptX / aptX HD / aptX LL (RPM Fusion `pipewire-codec-aptx`), AAC, Opus,
  SBC-XQ, mSBC for calls. WirePlumber picks the best one the headphones support
- **Realtime audio threads**: adds you to the `pipewire` group so PipeWire gets its
  realtime priority from rlimits rather than the RTKit cap (takes effect at next login)
- **High-quality resampling**: Quality level 10
- **WirePlumber 0.5 format**: the ALSA and Bluetooth rules are SPA-JSON in
  `~/.config/wireplumber/wireplumber.conf.d/`. The play removes the Lua files older runs
  wrote, which 0.5 ignores. It stops if any other Lua configuration is left in
  `main.lua.d/` or `bluetooth.lua.d/`, and names those files so you can port or delete them

**What you get**:

- Studio-quality audio playback up to 192kHz/24-bit
- LDAC codec for wireless headphones (990kbps)
- Optimized latency for music production
- Better Bluetooth headphone compatibility (controller mode: bredr — classic Bluetooth
  only, so LE Audio and BLE devices are off)

**For audiophiles**:

- Works with external DACs
- Supports high-resolution audio files (FLAC, DSD)
- Professional music production capabilities
- Low-latency monitoring

#### play-image-watermarking.yml

Image watermarking — installs `watermark` command (ImageMagick 7 + exiftool):

- Batch image watermarking with EXIF metadata preservation
- `watermark` is a Go binary built from this checkout (`src-go/cmd/watermark`), so the play
  installs the Go toolchain first; its config files are `KEY=VALUE` data, never run as shell

#### play-lastpass.yml

LastPass CLI password manager:

- LastPass command-line interface
- **Single or multi-account** support
- Account-specific aliases (lpass-work, lpass-personal)

**Setup**: accounts come from `lastpass_accounts` in host_vars, a mapping of name to email
(`default: user@example.com` for one account); its shape is in
[Configuration → LastPass Accounts](configuration.md#lastpass-accounts). Undeclared, a run at
a terminal prompts for it and saves it; an unattended run (`run.bash --yes`, which exports
`ASSUME_YES`; `RUN_BASH_HEADLESS` on; or no terminal) stops before installing anything,
naming the variable.

- The play never logs in or out: it installs and configures, and says how to log in by hand
- The shell exports `LPASS_AGENT_DISABLE=1`: no key agent, every command asks for the
  master password

**Usage**:

```bash
# Single account
lpass login user@example.com
lpass show github
lpass logout

# Multi-account
lpass-login work
lpass-work show github
lpass-status  # Check all accounts
```

#### play-lightweight-ides.yml

Install lightweight IDEs:

- Installs compact editor/IDE options as alternatives to VS Code

#### play-md-viewer.yml

Markdown viewer — installs `md-viewer` (Go on Gio, from
[LongTermSupport/md-viewer](https://github.com/LongTermSupport/md-viewer)):

- Builds it at the commit pinned in the play, with Gio's build and runtime libraries
- Adds a desktop file and makes it the default for `text/markdown`, so a `.md` file opens
  rendered from Nautilus; `md-viewer FILE.md` from a terminal
- Plan 00199 tracks it

#### play-network-tools.yml

Network discovery tools:

- Installs nmap, arp-scan, and other network diagnostic utilities
- Does not install avahi (it would turn on an mDNS daemon that answers on the LAN); `lan-scan`
  uses avahi's name lookup only where avahi is already installed
- Installs Ookla's Speedtest CLI (`speedtest`, pinned and checksum-verified) and
  `speedtest-isp`, which tests against your ISP's own Ookla server when
  `speedtest_isp` is set in host_vars, else the nearest server

#### play-nordvpn-openvpn.yml

NordVPN OpenVPN manager:

- Installs openvpn and NetworkManager-openvpn packages
- Builds and installs the `nord` command (Go, `src-go/cmd/nord`) for interactive OpenVPN
  connection management
- Uses NordVPN service credentials (stored encrypted in `localhost.yml`)
- See [docs/nordvpn-installation.md](nordvpn-installation.md) for setup guide

#### play-lxcfreeze.yml

`lxcfreeze` — freeze and thaw LXC containers. The LXC counterpart to `podfreeze`
below:

- Installs `~/.local/bin/lxcfreeze` from the pinned `lts-agentic-ccy` release (a Go
  binary, downloaded and refused unless its sha256 is the one
  `files/usr/local/share/ccy/ccy-release.pin` gives) with the shared `tasks/deploy-freeze.yml`. It also removes the old bash tool's
  `~/.local/lib/freeze` library, which nothing reads now. No LXC packages: every
  `lxc-*` binary it calls comes from `play-lxc-install-config.yml`, a core play.
  `fzf` comes with the tool, so either play alone gives both the same picker (it is
  optional, a plain numbered menu is used without it)
- Targets a container by name, a whole bridge (`--bridge BR`), or everything
  (`--all`). No target opens a menu of groups, each row saying what choosing it does
  right now (`FREEZE 3`, `THAW 1`), and choosing one opens it — same menu, same
  drill-down, same keys as `podfreeze`, because it is the same code
- **The verb is derived**, as in `podfreeze`: anything running is frozen, a set with
  nothing running is thawed, so the same choice twice toggles it. `-n` previews
- **Rootful, unlike `podfreeze`** — `/var/lib/lxc` is root-only, so even the
  read-only inventory escalates. It says so before prompting, and a refused `sudo` is
  a named failure rather than an empty machine. `sudo` is readied again before each
  inventory load and each freeze or thaw, so an idle menu that outlives sudo's
  timestamp asks again, with the reason, rather than prompting from inside a capture
- A `STOPPED` container is not listed: it can be neither frozen nor thawed
- Freezing is the **cgroup freezer, not suspend-to-disk**: frozen containers do not
  survive a reboot
- **Thaw renews the DHCP lease** inside each container it thaws, via `lxc-attach` and
  NetworkManager. The freezer stops the DHCP client too, so a freeze longer than the
  one-hour lease would otherwise leave the container unreachable until
  NetworkManager's own retry, minutes later
- **A container with no `nmcli`** (one using `dhclient`, `systemd-networkd` or a static
  address) has no NetworkManager lease to renew: its thaw is a success, printed as
  `✓ <name> — thawed; no DHCP lease renewed — the container has no nmcli`. A renewal
  that fails where `nmcli` IS present still exits non-zero, naming the container and
  saying it IS thawed
- **The list carries an `IPV4` column** (`lxc-info -iH`), blank when the container has
  no address. A blank beside `RUNNING` is exactly that expired-lease symptom, so the
  cell is left empty rather than filled with a placeholder word — and a probe that
  FAILED prints `(unknown)` instead, so a column that could not answer never looks like
  a machine that lost every address
- **Freezing says what it costs** before the freeze: ssh sessions into the container,
  and any agent socket forwarded over one, die with the frozen TCP connection. The
  address comes back on thaw; the connections do not, so reconnect
- Separate from `play-podfreeze.yml` because this repo's LXC is rootful and Podman is
  not, so one tool would prompt for root on every menu open. What the two genuinely
  share is one Go package (`src-go/internal/freeze`: the menu and the decisions) and
  one deployment task file both plays import (Plan 00122 Phase 4, Plan 00192)
- Works on desktop and server (`scope: general`)

#### play-podfreeze.yml

`podfreeze` — freeze (pause) and thaw (unpause) Podman containers. The LXC
counterpart is `play-lxcfreeze.yml` above:

- Installs `~/.local/bin/podfreeze` from the pinned `lts-agentic-ccy` release (a Go
  binary, downloaded and refused unless its sha256 is the one
  `files/usr/local/share/ccy/ccy-release.pin` gives) with the shared
  `tasks/deploy-freeze.yml`, which also removes the old
  bash tool's `~/.local/lib/freeze` library. `fzf` comes with the tool, so either
  play alone gives both tools the same picker (it is optional — a plain numbered
  menu is used without it)
- Targets a container by name, a whole network (`--network NET`), every CCY
  (Claude YOLO) session (`--ccy`), or everything (`--all`)
- **Targets by session identity too** — `--github ID`, `--token LABEL`,
  `--ssh-key NAME` freeze or thaw every CCY session running as that GitHub
  account, using that Anthropic token, or with that SSH key mounted. These read
  `ccy-github` / `ccy-token` / `ccy-ssh-keys`, labels CCY stamps on each session
  at launch, so they see only sessions started by **CCY 3.40.0 or later**; older
  sessions are still reachable by name or via `--ccy`. An unknown value is an
  error listing the known ones, never a silent empty set
- **No target opens a menu of groups** — all CCY containers, all containers,
  everything on a given network, and one row per GitHub account / token / SSH
  key in use — each row saying what choosing it does right now (`FREEZE 8`,
  `THAW 3`). An identity axis is offered unless a single value covers **every**
  CCY session, since only then are that row and "all CCY containers" the same
  button. One account plus some sessions started by an older CCY is still one
  distinct value, and the row is offered — it is a narrower target than "all
  CCY containers", which is exactly when the distinction matters
- **Choosing a group opens it** — a second screen lists the group's members,
  each showing the verb it will get, with **"act on all of it" as the first
  row**. So the whole group is still one keypress (ENTER), while picking
  specific containers is optional (TAB under fzf, numbers otherwise). This is
  where you see that "network: podman — FREEZE 5" includes a live Claude
  session. It acts, re-reads the machine, and returns to the group menu until
  you quit
- **The verb is derived**: anything running is frozen, a set with nothing
  running is thawed, so the same choice twice toggles it. An explicit
  `freeze`/`thaw` still wins, for scripts
- No confirmation prompt — freezing is undone by doing it again, and the menu
  row already named the verb and the count. Use `-n` to look without acting
- Resolves and prints the exact set it touched, with CCY rows marked
- `podfreeze list` (what is running, what is frozen). Refuses to run inside a
  container
- Freezing is the **cgroup freezer, not suspend-to-disk**: frozen containers do
  not survive a reboot. The reboot-surviving equivalent (`podman container checkpoint`, CRIU) needs root and is unavailable on this rootless setup
- The menu, the drill-down, the derived verb, the dry run and the act loop are the
  shared Go package, so `lxcfreeze` behaves identically; only the inventory, the group
  axes and the two state words are podman's (Plan 00122 Phase 4, Plan 00192)
- Works on desktop and server (`scope: general`)

#### play-photography.yml

Photography tools:

- Installs RAW processors, colour management utilities, and camera tethering tools
- Enforces darktable 5.6.0+ (native Sony A7V support); pulls it from Fedora's `updates-testing` repo only while the stable repo is still behind
- Removes any locally built darktable (release tag `.ai`), the retired `darktable-ai` nightly, and the mock chroots and package used to build it

#### play-matrix-clients.yml

Matrix desktop clients, independent of the agent team bus:

- Installs Nheko (Flathub `im.nheko.Nheko`), a plain install with no profiles
- Installs Lightning (Flathub `org.lightning_matrix.Lightning`), a native Qt 6 client on the
  Matrix Rust SDK
- Every client it installs is on the one Matrix client list,
  `helpers/pingbus/matrix_clients.json`, which the agent-bus guards read: a `host` member
  refuses to run beside any of their profiles, and `cc --teams` asks the owner's consent for
  each (QA rule `matrix-client-unlisted` fails a client installed here and not listed)
- Installs Element Desktop (Flathub `im.riot.Riot`) and grants it the keyring (secret service),
  through `tasks/element-desktop.yml`, which `play-agent-bus-element.yml` imports as well because
  `ccy-teams` runs that play on its own (Plan 00244)

#### play-qobuz.yml

Qobuz apps — gapless HD audio streaming from Qobuz:

- **hifi-rs**: Rust-based Qobuz CLI player
- **rescrobbled**: Last.fm scrobbling systemd service, for hifi-rs (x86_64 only: rescrobbled
  publishes no aarch64 build, so scrobbling is skipped there)

**Shell functions**:

```bash
play [album/track]    # Play a Qobuz URL with hifi-rs
hplay [album/track]   # Alias for play
qobuz_status          # Show hifi-rs status
```

**Features**:

- High-resolution audio streaming (up to 24-bit/192kHz)
- Last.fm scrobbling via rescrobbled, which covers hifi-rs — hifi-rs has no
  scrobbler of its own
- rescrobbled's `player-ignorelist` holds anchored MPRIS identities of players
  that scrobble themselves, so their tracks are not submitted twice. It lists
  QBZ, which this repo does not install: the entry is inert unless a machine
  has QBZ from elsewhere, and prevents silent duplicate scrobbles when it does

#### play-rclone.yml

Install and configure rclone with cloud storage mounts:

- Installs rclone and configures cloud storage remotes (e.g. Google Drive, S3)
- Sets up systemd mount units for persistent cloud mounts

#### play-remote-desktop-toggle.yml

Remote desktop quick toggle:

- Deploys a helper to enable/disable GNOME remote desktop (RDP/VNC) on demand

#### play-rust-dev.yml

Rust development environment:

- **Rustup** toolchain manager for Rust version management
- **Stable toolchain** with automatic updates
- **Essential components**: rustfmt, clippy, rust-analyzer, rust-src, llvm-tools-preview
- **cargo-binstall** for faster binary installations
- **20+ Cargo tools** for development workflow

**Cargo tools installed**:

- `cargo-watch` - Auto-rebuild on file changes
- `cargo-edit` - Add/remove/upgrade dependencies from CLI
- `cargo-audit` - Security vulnerability scanning
- `cargo-outdated` - Check for outdated dependencies
- `cargo-expand` - Expand macros (debugging)
- `cargo-machete` - Find unused dependencies
- `cargo-nextest` - Next-generation test runner
- `cargo-deny` - Dependency linting
- `cargo-tarpaulin` - Code coverage

**What you get**:

```bash
# Rust toolchain
rustc --version
cargo --version
rustfmt --version
cargo clippy --version

# Development workflow
cargo new my-project
cd my-project
cargo watch -x run          # Auto-rebuild
cargo clippy                # Linting
cargo audit                 # Security check
cargo nextest run           # Fast testing
```

**Cargo configuration optimizations**:

- Parallel jobs optimized for your CPU
- Git fetch with shallow clones
- Sparse registry for faster updates

**System dependencies included**: GCC, CMake, OpenSSL, SQLite, PostgreSQL, MySQL development libraries for common crate compilation

#### play-self-update.yml

Unattended self-update for an always-on headless server that hosts ccy sessions (server
profile, Plan 00137). **Off unless `self_update_enabled: true`**; turning it off removes
everything it installed.

- A nightly root timer fast-forwards a root-owned deploy clone under
  `/var/lib/fedora-desktop/`, by default only to the newest signed release tag of the
  branch's Fedora major (`self_update_channel: tags`), on a commit signed by one of the
  owner's pinned keys (the desktop's `~/.ssh/id` and the GitHub account keys its ccy
  sessions sign with); `self_update_channel: branch` follows the newest signed commit
  instead ([configuration.md](configuration.md#unattended-server-self-update)). The play
  itself puts the clone on that commit (a branch with no release tag fails the play), and the cycle runs nothing from a
  clone whose HEAD is unsigned, whose files differ from it, or that holds any file the
  commit does not (ignored files included), other than the host_vars copy the play puts
  there. Re-running the play never edits an existing clone's files, and on the tags channel it
  only moves one forward, to a release fetched since (it fetches the release tags first; it
  moves a clone back only when it has just made it, and otherwise refuses and says how to
  re-clone). It prints where the clone was anchored. Clearing a dirty clone takes a fresh
  clone: see [configuration.md](configuration.md#unattended-server-self-update).
- It runs the allowlisted plays that commit affects, warns the ccy sessions, winds them
  down (`ccy-sessions wind-down`: each finishes its turn and compacts while its prompt cache
  is warm, within ten minutes), and reboots. The sessions come back through the boot-time
  restore, and a post-boot unit checks they did.
- When the commit moves a release pin (`files/usr/local/share/<tool>/*.pin`) that a play off
  the allowlist reads too (the freeze tools read the ccy pin), or reads a pin that must move
  with it (`play-teamchat.yml` reads the teamchat pin, which the ccy pin's
  `ccy_teamchat_version` is held equal to; the element plays build their Lightning commands from
  the teamchat module `src-go/go.mod` requires at that version), that play does not run
  unattended. The cycle alerts before its first play (`coupled-pin-skipped`, in the journal
  and Slack), naming the play and the pin; run that play through the main run to bring the
  host back to one release.
- A failed play means no reboot. The host-health report (login snippet and
  `fedora-desktop-health`) shows a cycle that failed, one that has recorded nothing for
  more than three days, and a reboot whose post-boot check never ran. It reads a copy of
  the result in `/var/lib/fedora-desktop/self-update-status/`, readable by you and
  writable only by root.
- It installs a sudoers rule for one root-owned command
  (`/usr/local/sbin/fedora-desktop-self-update`), with only its `run`, `run --dry-run`,
  `verify` and `status` argument lists, and nothing broader.
- The cycle's plays run on a root-owned ansible-core from dnf, with collections in a
  root-owned path under `/usr/local/share/fedora-desktop/`. They never use your pipx
  install, and Ansible's plugin and role search paths skip `~/.ansible`, so no code
  anything running as you could modify is loaded. Each cycle asks `ansible-config` for
  the settings the plays will get and refuses to run if any search path is still in
  your home. The plays still run as you, so the
  files they write as you (such as `~/.ansible/tmp`) are not protected from you.
- It refuses to install the cycle unless `kernel.yama.ptrace_scope` is 1, which
  [play-basic-configs.yml](#play-basic-configsyml) sets on every install.
- Inputs, and the desktop-side signing keys: [configuration.md](configuration.md#unattended-server-self-update).

#### play-speech-to-text.yml

GPU-accelerated speech-to-text with AI enhancement:

- **faster-whisper** with NVIDIA CUDA GPU acceleration
- **RealtimeSTT** for real-time streaming transcription
- **Model sizes**: tiny, base, small, medium, large-v3
- **Claude Code integration**: Professional text formatting (corporate/natural modes)
- **GNOME Shell extension** with keyboard shortcuts
- **Auto-paste**: Text types automatically at cursor

**Keyboard shortcuts**:

- **Insert**: Record and transcribe (raw)
- **Ctrl+Insert**: Record with corporate AI processing 🤖
- **Alt+Insert**: Record with natural AI processing 💬

**Requirements**: NVIDIA GPU with drivers installed (`play-nvidia.yml`)

**See comprehensive guide**: [Speech-to-Text Documentation](features/speech-to-text.md)

#### play-unifi-controller.yml

Deploy UniFi Network Controller for seamless WiFi roaming (Podman Compose):

- Runs the UniFi controller in a rootless Podman container
- Manages WiFi access point adoption and roaming configuration

#### play-videography.yml

Videography tools:

- Installs video editing and transcoding tools (Kdenlive, FFmpeg extras, etc.)

#### play-vm-test-lab.yml

VM lifecycle acceptance-testing lab (rootless libvirt/QEMU):

- Installs the libvirt/QEMU stack, `virt-install`, `guestfs-tools`, `virtiofsd`, `swtpm` — by name, no pinned versions
- Asserts `/dev/kvm` is openable by the user (no TCG fallback, no group juggling)
- Enables `systemd --user` lingering, creates `~/.local/share/vmtest/`
- Renders `vars/vm-test-scenarios.yml` into the lab's `scenarios.json` and the bridge's scenario allowlist
- See [VM Acceptance Testing](vm-acceptance-testing.md) for the freshness probe and the manifest

### Hardware-Specific

#### play-displaylink.yml

DisplayLink dock support:

- Installs DisplayLink drivers
- Removes `/usr/src/evdi-*` source trees an upgrade left behind, once no package owns
  them and DKMS no longer registers them
- Creates suspend/resume service
- Configures display management
- Deploys the `dock-recovery-on-unlock` GNOME extension, which starts the dock recovery
  service when the screen is unlocked. The resume service runs while the screen is still
  locked, and the recovery never repaints a locked session, so a background left black
  by a monitor change is repainted at the unlock instead. A polkit rule lets the desktop
  user start that one service from the active local session. The extension loads at the
  next login.

#### play-ipu6-webcam.yml

Install Intel IPU6 webcam userspace stack:

- Deploys userspace drivers for Intel IPU6 (Alder Lake / Raptor Lake) built-in webcams

#### play-laptop-thermal-diagnostics.yml

Laptop thermal management cleanup and diagnostic tools:

- Removes conflicting thermal daemons
- Installs `thermald`, `turbostat`, `s-tui` and other thermal diagnostics

#### play-musiccast.yml

MusicCast controllers (experimental) — SSDP diagnostics and gyrc GUI:

- Installs SSDP discovery tools and the gyrc GUI for Yamaha MusicCast devices

#### play-nvidia.yml

NVIDIA GPU drivers:

- Installs proprietary NVIDIA drivers
- Configures kernel modules
- Installs the CUDA toolkit and cuDNN on x86_64 (`nvidia_install_cuda: false` to skip). NVIDIA
  publishes no CUDA toolkit for Fedora aarch64, so there the driver is installed alone, and
  `nvidia_install_cuda: true` fails the play
- Leaves nouveau (and nova_core, with the NVIDIA GSP firmware they load) out of the
  initramfs, through `/etc/dracut.conf.d/50-fedora-desktop-omit-nouveau.conf`. That cuts an
  initramfs from about 163M to about 60M, so three kernels fit a 1G `/boot`. nouveau stays
  under `/lib/modules`. The play refuses to do this unless the proprietary module is built
  for the next boot's kernel and that kernel's command line blacklists both nouveau and
  nova_core (RPM Fusion's driver package adds `modprobe.blacklist=nouveau,nova_core`), so a
  display nouveau drives is never touched
- Only the next boot kernel's image is rebuilt, and only while it still carries nouveau or
  nova_core (`lsinitrd` lists it on every run), so a rebuild that failed is retried on the
  next run and a host already without them changes nothing. Turning the setting off rebuilds
  it once, when the drop-in is removed. The next boot's kernel is the newest installed one
  (`update-only --newest-kernel`); if the boot menu's default is another kernel the play
  stops and writes nothing, as a pinned default is yours to decide
- dracut builds the new image under `/var/tmp`, so `/boot` is never half written: the play
  checks `/boot` has room for that image (its real size, plus 8 MiB) beside the old one,
  copies it in under a temporary name, checks the copy (`lsinitrd` reads it and nouveau and
  nova_core are gone), and only then renames it over the old image. A failure before that
  leaves `/boot` as it was. The older kernels' images are left as they were, a known-good
  fallback in the boot menu, and each new kernel's image is built without nouveau when it is
  installed
- The system upgrade holds the kernel back while `/boot` is under its floor
  (`update-only --boot-floor`, described under `update-only` in [ccy.md](https://github.com/LongTermSupport/lts-agentic-ccy/blob/main/docs/ccy.md))
- The way back: boot an older kernel entry (its image was not touched) or the rescue entry,
  set `nvidia_initramfs_omit_nouveau: false` in `host_vars/localhost.yml`, and run
  `play-nvidia-boot-image.yml`. It deletes the drop-in and rebuilds the next boot's image
  with nouveau
- Check the result with `./scripts/nvidia-status.bash` (a read-only report; `--check` gives only
  the exit status)

#### play-nvidia-boot-image.yml

The next boot's initramfs without nouveau, and nothing else: the same tasks `play-nvidia.yml`
ends with (above), with no package installed or upgraded, no CUDA and no akmods. For a host
whose driver is in place and whose `/boot` is too full for `play-nvidia.yml`'s upgrade to run
first. It refuses, writing nothing, unless the newest installed kernel is the boot menu's
default, the proprietary module is built for it and its command line blacklists nouveau and
nova_core. It needs `update-only` from `play-basic-configs.yml`. Recovery is as for
`play-nvidia.yml`: boot an older kernel entry or the rescue entry, set
`nvidia_initramfs_omit_nouveau: false` and run this play again.

### Experimental

#### play-docker-in-lxc-support.yml

Configure Docker-in-LXC support:

- Configures host for Docker inside LXC containers
- Loads kernel modules (overlay, br_netfilter)
- Configures sysctl for IP forwarding
- Installs `docker-in-lxc` command for project-based containers
- **Requires**: `play-lxc-install-config.yml` (core)
- See [Containerization Guide](containerization.md) for advanced use cases

**Usage**:

```bash
cd ~/Projects/my-docker-project
docker-in-lxc --create  # Create LXC for this project
docker-in-lxc --enter   # Enter the container
# Inside: docker-compose up
```

#### play-docker-overlay2-migration.yml

Migrate Docker to native overlay2:

- Migrates an existing Docker installation from legacy storage driver to native overlay2

#### play-lxde-install.yml

LXDE desktop (experimental):

- Installs LXDE as alternative lightweight desktop environment

#### play-virtualbox-windows.yml

Install VirtualBox:

- Installs VirtualBox
- Configures Windows VM support
- Sets up ACPI tools

#### play-virtualbox-windows-vm-setup.yml

Build the Windows 11 VM itself (download + import + interactive-use tuning):

- Split out of `play-virtualbox-windows.yml` (Plan 00061) — that play installs the **engine**,
  this one provisions the **VM**
- `scope: gnome` — it provisions a GUI Windows desktop workflow, so it ends immediately on a
  server profile
- Run the engine play first:

```bash
./playbooks/imports/optional/experimental/play-virtualbox-windows.yml
./playbooks/imports/optional/experimental/play-virtualbox-windows-vm-setup.yml
```

### Archived

#### play-tlp-battery-optimisation.yml

Laptop power management (deprecated):

- TLP battery optimization
- Note: Conflicts with newer power-profiles-daemon

## Running Optional Playbooks

```bash
# Install communication applications (this is core — runs automatically)
# No need to run play-comms.yml manually

# Install Distrobox
./playbooks/imports/optional/common/play-distrobox.yml

# Install NVIDIA drivers
./playbooks/imports/optional/hardware-specific/play-nvidia.yml

# Rebuild the next boot's initramfs without nouveau, nothing else
./playbooks/imports/optional/hardware-specific/play-nvidia-boot-image.yml

# Set up DDEV (requires Docker, which is core)
./playbooks/imports/optional/common/play-ddev.yml

# Advanced: Docker-in-LXC support
./playbooks/imports/optional/experimental/play-docker-in-lxc-support.yml

# VM acceptance-testing lab (rootless libvirt/QEMU)
./playbooks/imports/optional/common/play-vm-test-lab.yml
```

## Creating Custom Playbooks

Place custom playbooks in `playbooks/imports/optional/` following the naming convention `play-<feature>.yml`.

Template:

```yaml
- hosts: desktop
  name: Your Feature Name
  become: true  # If root required
  vars:
    root_dir: "{{ lookup('ansible.builtin.config', 'CONFIG_FILE') | dirname }}"
  vars_files:
    - "{{ root_dir }}/vars/fedora-version.yml"  # If version-specific
  tasks:
    - name: Your task here
      package:
        name: your-package
        state: present
```
