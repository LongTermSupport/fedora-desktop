# Project Architecture

Technical deep dive into how the project is structured and how it works.

## Quick Overview

**What you'll learn:**

- [Directory structure](#directory-structure) - Where everything lives
- [Execution flow](#execution-flow) - Bootstrap → main → optional
- [Configuration management](#configuration-management) - How settings work
- [Branching strategy](#branching-strategy) - Version-specific branches
- [Security model](#security-model) - Vault encryption and SSH keys

**Best for:** Contributors, system administrators, and curious developers who want to understand the internals.

**Time to read:** 8-10 minutes

## Directory Structure

```
fedora-desktop/
├── ansible.cfg                    # Ansible configuration
├── requirements.yml               # Ansible role and collections, at full commits
├── run.bash                      # Bootstrap installer script
├── vault-pass.secret             # Vault password (gitignored)
├── CLAUDE.md                     # Claude Code instructions
│
├── vars/
│   └── fedora-version.yml        # Target Fedora version
│
├── environment/
│   └── localhost/
│       ├── hosts.yml             # Inventory definition
│       └── host_vars/
│           └── localhost.yml     # User-specific variables
│
├── playbooks/
│   ├── playbook-main.yml         # Main orchestrator
│   └── imports/
│       ├── play-*.yml            # Core playbooks
│       └── optional/
│           ├── common/           # General optional features
│           ├── hardware-specific/# Hardware drivers/configs
│           ├── experimental/     # Bleeding-edge features
│           ├── untested/         # Playbooks not yet verified
│           └── archived/         # Deprecated playbooks
│
├── docs/                         # User-facing documentation
├── CLAUDE/                       # Agent topic docs (style, QA, security, plans)
├── extensions/                   # GNOME Shell extensions source
├── helpers/                      # Stdlib-only Python helpers (TDD'd, CI-tested)
├── tasks/                        # Standalone Ansible task files
├── tests/                        # Test suite
├── fedora-install/               # Fedora installation helpers (ISO/kickstart)
│
├── files/                        # Static configuration files
│   ├── etc/                     # System configs
│   ├── home/                    # User configs
│   ├── opt/                     # Opt-tree payloads
│   ├── usr/                     # /usr payloads
│   └── var/                     # Variable data
│
├── scripts/                      # Utility scripts
├── roles/                        # Ansible roles
│   └── vendor/                  # Third-party roles (from requirements.yml)
│
└── untracked/                    # Runtime data (gitignored)
    └── facts/                    # Ansible fact cache
```

## Execution Flow

### 1. Bootstrap Phase (`run.bash`)

The bootstrap script:

- Validates system requirements
- Checks Fedora version against `vars/fedora-version.yml`
- Upgrades every package, then installs core dependencies (before any Ansible process starts)
- Configures GitHub CLI authentication
- Generates SSH keys
- Clones the repository
- Collects user configuration
- Initializes Ansible vault
- Executes main playbook

### 2. Main Playbook Execution

`playbook-main.yml` orchestrates these playbooks in order (all run by default — none are optional):

01. **play-AA-preflight-sanity.yml**: Version and dependency checks
02. **play-AB-dnf-upgrade.yml**: Full system package upgrade
03. **play-basic-configs.yml**: System packages and base configuration
04. **play-prevent-ssh-suspend.yml**: Prevent SSH session suspend
05. **play-suspend-and-lid-policy.yml**: Make a suspend request stick, and set lid behaviour
    - Disarms power-delivery wakeup sources, installs a hook that re-issues an aborted
      suspend, and enables battery idle-suspend. See `CLAUDE/Plan/00104-...`.
06. **play-network-wait-tuning.yml**: Network startup tuning
07. **play-mask-intel-lpmd.yml**: Mask `intel_lpmd.service` where it only adds boot noise
    - No-op on hosts where the unit is absent (e.g. AMD), so it imports unconditionally.
08. **play-systemd-user-tweaks.yml**: Systemd user session tweaks
09. **play-nvm-install.yml**: Node Version Manager setup
10. **play-git-configure-and-tools.yml**: Git configuration and tools
11. **play-git-hooks-security.yml**: Security pre-commit hooks
12. **play-firefox.yml**: Firefox browser configuration
13. **play-github-cli-multi.yml**: GitHub CLI multi-account support
14. **play-fonts.yml**: Microsoft core fonts, and Noto Color Emoji as the emoji fallback
15. **play-rpm-fusion.yml**: Third-party repository setup
16. **play-browsers.yml**: Additional browser setup
17. **play-toolbox-install.yml**: JetBrains Toolbox
18. **play-lxc-install-config.yml**: LXC container support
    - Rootful Docker is optional (`imports/optional/common/play-docker.yml`,
      podman-first policy). On Docker hosts, run Docker _before_ this play so
      the `DOCKER-USER` iptables chain exists when LXC reconciles outbound
      connectivity; on podman-only hosts the Docker-coexistence block is
      skipped. See the "Reconcile iptables" block in
      `play-lxc-install-config.yml`.
19. **play-podman.yml**: Rootless Podman (default container engine)
20. **play-python.yml**: Python/pyenv setup
21. **play-claude-code-consumer.yml**: `ccc`, Claude Code in rootless podman in `~/CCC` with
    CCY's image and none of its GitHub setup, for every install (a consumer install gets no CCY).
    It builds the image through `tasks/claude-yolo-image.yml`, which play-claude-yolo.yml shares.
22. **play-comms.yml**: Communication applications
23. **play-gnome-shell.yml**: GNOME Shell configuration
24. **play-gnome-shell-extensions.yml**: GNOME Shell extensions
25. **play-markless.yml**: Markless tool setup
26. **play-terminal-emulators.yml**: Terminal emulator configuration
27. **play-tmux-sessions.yml**: Detachable tmux sessions behind a single-key menu
28. **play-vscode.yml**: Visual Studio Code
29. **play-vpn.yml**: VPN configuration
30. **play-teamchat.yml**: Agent team bus (teamchat) host software, and the teams host_vars declare
    - Only on a host that declares `teamchat_teams` or `teamchat_owner_group`; after the VPN play
      because a team may listen on a WireGuard address.
31. **play-claude-yolo.yml**: Claude Code on the host (`cc`) and in a container (CCY)
    - One play for both, because `cc` sources CCY's lib at runtime: deployed
      separately, a new lib could run under an old `cc`.
    - After play-teamchat.yml: on a host that declares teamchat it also installs the pinned
      teamchat, into the owner group and directories that play makes.
32. **play-gsettings.yml**: GNOME settings
33. **play-ZZ-repo-cleanup.yml**: Post-run repository cleanup
34. **play-ZZZ-passwordless-sudo.yml**: Passwordless sudo as host_vars declares it, last so
    revoking it strands no later play

### Desktop or server — the `provisioning_profile` / `scope` pair

**This repo provisions both a Fedora desktop and a headless Fedora server from the same source
tree.** That is the defining architectural constraint, and it is what the `scope` line in every
play exists to serve.

Which target is being built is auto-detected with **zero flags** into `provisioning_profile`
(`environment/localhost/group_vars/desktop.yml`), from `systemctl get-default`:

| `systemctl get-default` | `provisioning_profile` |
| ----------------------- | ---------------------- |
| `graphical.target`      | `desktop`              |
| anything else           | `server`               |

The detection is **server-biased when uncertain** — a box that cannot prove it is a desktop is
provisioned as a server, so GUI work is never done on a headless host by accident.

Override for testing or CI (extra-vars have the highest precedence, so the lookup is skipped
entirely rather than merely outvoted):

```bash
./run.bash -e provisioning_profile=desktop
./run.bash -e provisioning_profile=server
```

**Every play declares a `scope`** in its play-level `vars:` block — `general | gnome | server`.
A play whose scope does not match the detected profile ends immediately via a two-task guard
that is byte-identical everywhere (the QA gate compares the text). `general` plays run on both.

Full rules: [CLAUDE/AnsibleStyle.md](../CLAUDE/AnsibleStyle.md) §Provisioning Profile Self-Guard.
Per-playbook behaviour: [playbooks.md](playbooks.md#desktop-vs-headless-server-provisioning).

### 3. Optional Components

Manually executed based on needs:

- **common/**: Development tools, applications
- **hardware-specific/**: NVIDIA, DisplayLink, laptop power/thermal management
- **experimental/**: LXDE, VirtualBox
- **archived/**: Deprecated playbooks (e.g. `play-tlp-battery-optimisation.yml` moved here)

## Configuration Management

### Ansible Configuration (`ansible.cfg`)

Key settings:

- **Inventory**: `./environment/localhost`
- **Connection**: Local transport (not SSH)
- **Privilege Escalation**: sudo with `-HE` flags
- **Vault**: Password file at `./vault-pass.secret`
- **Fact Caching**: JSON files in `./untracked/facts/`

### Variable Hierarchy

1. **Global Variables**: `vars/fedora-version.yml`
2. **Host Variables**: `environment/localhost/host_vars/localhost.yml`
3. **Playbook Variables**: Defined in individual playbooks
4. **Vault-encrypted**: API keys and secrets

### File Management

Static files are organized by destination:

- `files/etc/`: System configuration files
- `files/home/`: User configuration files
- `files/var/`: Variable data and scripts

## Branching Strategy

- Each Fedora version has its own branch (F42, F43, etc.)
- Branch name corresponds to Fedora version
- `vars/fedora-version.yml` defines target version
- Default branch updated to current working version

## Security Model

- Vault encryption for sensitive data
- SSH key generation and management
- Passwordless sudo only on a developer desktop that declares
  `passwordless_sudo_for_unattended_deploys: true`; every other host has it removed
- GitHub CLI multi-account support
- Vault password file (**plaintext**, gitignored) — it holds the key that decrypts the vaulted
  values, so it is by definition not itself encrypted
