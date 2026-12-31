<p align="center">
  <img src="branding/logo.jpg" alt="fedora-desktop logo: a desktop monitor showing a gear and a ticked checklist" width="200">
</p>

# Fedora Desktop Configuration Manager

Transform your fresh Fedora installation into a fully-configured development powerhouse in minutes, not hours.

## What is This?

An Ansible-based automation project that eliminates the tedious manual setup of a new Fedora workstation. Run one command, grab a coffee, and come back to a system ready for serious development work.

**Perfect for:**

- Developers who want consistent environments across machines
- System administrators managing multiple Fedora workstations
- Anyone who's tired of manually reinstalling tools after a fresh OS install
- Teams wanting standardized development setups

## Why Use This?

Instead of spending hours:

- Installing packages one by one
- Configuring Git, SSH, and development tools
- Setting up Docker, LXC, and container environments
- Tweaking bash prompts and shell configurations
- Installing fonts, codecs, and system utilities

You run a single command and get:

- A reproducible, version-controlled system configuration
- Automatic dependency management
- Secure vault-encrypted secrets
- Optional components you can enable as needed
- Battle-tested configurations used in production

## Quick Start

### One-Command Installation

On a fresh Fedora installation, run this as your regular user:

```bash
(source <(curl -fsS https://raw.githubusercontent.com/LongTermSupport/fedora-desktop/HEAD/run.bash?$(date +%s)))
```

That's it. The script will:

1. Verify your Fedora version matches this branch
2. Install Ansible and dependencies
3. Configure GitHub CLI and SSH keys
4. Clone this repository to `~/Projects/fedora-desktop`
5. Run the main configuration playbook

**Time required:** 10-30 minutes depending on your internet connection.

### Before You Run It

Make sure you have:

- [ ] A fresh Fedora installation (check version compatibility below)
- [ ] Enabled third-party repositories during Fedora installation
- [ ] Logged in as your regular user (not root)
- [ ] A stable internet connection

Need more details? See the full [Installation Guide](docs/installation.md).

### Install for Someone Who Does Not Write Code

Setting up a computer for someone who just wants a good desktop, with no GitHub account
and no programming tools? On a fresh Fedora installation, open a terminal as the regular
user and run:

<!-- ssot-quote: docs/installation.md#install-for-someone-who-does-not-write-code -->

```bash
(source <(curl -fsS https://raw.githubusercontent.com/LongTermSupport/fedora-desktop/HEAD/run.bash?$(date +%s)) --consumer)
```

<!-- /ssot-quote -->

It asks for the login password once, then lists the everyday apps you can add
at the end. What it leaves out, and how to update: [Install for Someone Who Does Not Write
Code](docs/installation.md#install-for-someone-who-does-not-write-code).

### Unattended Server / Cloud Install (IaC)

Provisioning a **Fedora Server or Cloud** box with no prompts (cloud-init / CI / an LLM
agent)? Follow the step-by-step [Headless Server Install — Unattended IaC Runbook](docs/headless-server-install.md)
(download `run.bash`, create the secret files, write the vars file, run), with the full
`RUN_BASH_*` contract in [Headless / Unattended Provisioning](docs/headless-provisioning.md).

### Adding GitHub Accounts

This project supports multiple GitHub identities on one machine, each with its own SSH key, `gh` authentication, and per-account `git-<alias>` / `gh-<alias>` shell helpers. **Read the full guide before adding an account: [GitHub Multi-Account Management](docs/github-multi-account.md).**

To add a new GitHub account after initial setup:

```bash
./scripts/gh-account-setup.bash --add=alias:username
./playbooks/imports/play-github-cli-multi.yml
```

The setup script handles everything: GitHub CLI authentication **with the required OAuth scopes**, SSH key generation, key upload, and verification. The playbook then deploys the SSH config and regenerates the per-account shell helpers.

### Running One Play

Run any play by its path, e.g. `./playbooks/imports/play-podman.yml`, from any directory. Its shebang routes through `run.bash`, which sorts out sudo for you. Never run a play under `sudo` (root has no `ansible-playbook`) or via a bare `ansible-playbook` (on password sudo it fails with `sudo: a password is required`). Anything after the path goes to `ansible-playbook`. Details: [docs/playbooks.md](docs/playbooks.md).

> **Do not authenticate with a bare `gh auth login`** — it logs in without the required scopes and the playbook's scope audit will fail. Always use the setup script. See the [full guide](docs/github-multi-account.md#do-not-authenticate-with-a-bare-gh-auth-login).

To check all configured accounts are healthy:

```bash
./scripts/gh-account-setup.bash --check
```

> **On a network that blocks SSH port 22?** Keep `git push`/`pull` working by
> routing GitHub SSH over `ssh.github.com:443`: run `github-ssh-443 auto && eval "$(github-ssh-443 env)"`.
> See [GitHub SSH over Port 443](docs/github-ssh-over-443.md).

## Version Compatibility

**Current branch targets: Fedora 44**

This project uses version-specific branches:

- `F44` - Fedora 44 (current)
- `F45` - Fedora 45 (future)
- Each branch is maintained separately

The bootstrap script automatically verifies your Fedora version matches the branch. If you're running a different version, checkout the appropriate branch or wait for it to be created after the next Fedora release.

## What You Get

### Automatically Installed

The main playbook configures these essentials without any interaction:

**System Foundations**

- Optimized DNF configuration (10 parallel downloads)
- Essential packages (vim, wget, htop, btop, bash-completion, ripgrep)
- Microsoft fonts for document compatibility
- RPM Fusion repositories (free and non-free)

**Development Environment**

- Git with bash-git-prompt (Solarized theme)
- GitHub CLI (gh), including multi-account support
- Node.js (latest LTS) via NVM
- Python with pyenv, PDM, and Hugging Face tools
- Claude Code CLI
- **[CCY — Claude Code YOLO](https://github.com/LongTermSupport/lts-agentic-ccy/blob/main/docs/ccy.md)**: Claude Code in a rootless container with permission prompts disabled
- VS Code (from the Microsoft repository) and JetBrains Toolbox

**Container Platform**

- Podman (rootless) — the default engine
- Docker (rootful) — compatibility engine for tools such as DDEV
- LXC with networking configured
- SSH keys for container access
- Firewall rules for container networking

**Desktop Applications**

- Firefox with managed enterprise policies
- Slack (via Flatpak)
- WireGuard tools and OpenVPN NetworkManager integration

**Shell Experience**

- Custom bash prompt with error state indicators
- Bash history that survives many open terminals — saved at every prompt, timestamped,
  never truncated — and a Ctrl+R that lists the current directory's and git repository's
  commands first ([details](docs/configuration.md#bash-environment))
- [Kitty terminal](docs/kitty.md) with managed configuration and keybindings
- Docker helper functions
- Passwordless sudo for your user, where `localhost.yml` sets
  `passwordless_sudo_for_unattended_deploys: true`

### Agentic Development with CCY

`ccy` runs [Claude Code](https://claude.com/claude-code) inside a disposable, rootless
Podman container with `--dangerously-skip-permissions` — so the agent works without
stopping to ask permission for every action, while the filesystem it can damage is
limited to the project you launched it in.

```bash
cd /path/to/your-project
ccy
```

It brings a named OAuth token pool kept separate from desktop Claude Code, per-project
container images, read-only SSH key mounting for `git push`, container-network
attachment, and an optional supervisor that compacts long sessions before they stall.

**Read the [CCY guide](https://github.com/LongTermSupport/lts-agentic-ccy/blob/main/docs/ccy.md) before relying on the isolation** — it documents the
threat model and exactly what the container can and cannot reach.

### Optional Add-Ons

Choose what you need from these curated playbooks:

**Containerization** ([learn more](docs/containerization.md))

Podman (rootless, the default engine) and Docker (rootful, for tools that need it such
as DDEV) are both installed by the main playbook — see
[Container Engines](CLAUDE/ContainerEngines.md) for which to reach for. Optional on top:

- Distrobox for seamless development environments
- Docker-in-LXC for isolated project testing
- [DDEV](docs/ddev.md) for local PHP/CMS development (Drupal, WordPress, Laravel, Magento)
- [UniFi Network Controller](docs/UnifiSetupGuide.md) self-hosted in a Podman container
- [Browser automation testing](docs/containerization.md#example-2-browser-automation-testing) (via CCY's built-in `agent-browser-headed`, `agent-browser-headless` and `agent-browser-lite-headless`)

**Programming Languages**

- Go compiler and tools
- Rust toolchain

**IDEs & Editors**

- PyCharm Community (via Toolbox)
- Enhanced Vim configuration (already included)

**Hardware Support**

- NVIDIA proprietary drivers
- DisplayLink dock support
- HD audio configuration (192kHz, LDAC, aptX HD)
- TLP battery optimization (laptops)

**Productivity Tools**

- [Speech-to-Text](docs/features/speech-to-text.md) — voice typing across the whole desktop (GPU-accelerated, falls back to CPU)
- [Fast File Manager](docs/fast-file-manager.md) — `lf`-based terminal file manager
- LastPass CLI
- Extra VPN clients: Cloudflare WARP, [NordVPN](docs/nordvpn-installation.md)

See [Playbooks Reference](docs/playbooks.md) for the complete list with usage examples.

## Documentation

Comprehensive guides are available in the [docs/](docs/) directory — start at the
[documentation index](docs/README.md) if you are not sure where to look.

**Installing and upgrading**

- **[Installation Guide](docs/installation.md)** - Step-by-step setup instructions
- **[Headless Server Install](docs/headless-server-install.md)** - Unattended IaC runbook for Fedora Server/Cloud (download → secrets → vars file → run)
- **[Headless / Unattended Provisioning](docs/headless-provisioning.md)** - The full `RUN_BASH_*` contract, trigger rules, and security model
- **[Post-Upgrade Repair](docs/post-upgrade.md)** - Checklist after a major Fedora version upgrade

**Tools and features**

- **[CCY — Claude Code YOLO](https://github.com/LongTermSupport/lts-agentic-ccy/blob/main/docs/ccy.md)** - Containerised Claude Code: security model, tokens, per-project images, supervisor
- **[CCY Debug Mounts](https://github.com/LongTermSupport/lts-agentic-ccy/blob/main/docs/ccy-debug-mounts.md)** - Read-only host access from inside a CCY container
- **[Speech-to-Text](docs/features/speech-to-text.md)** - Press-and-hold voice typing with auto-paste
- **[Fast File Manager](docs/fast-file-manager.md)** - `lf`-based terminal file manager
- **[Kitty Terminal](docs/kitty.md)** - Managed configuration, keybindings, URL copy workflow

**Containers and local development**

- **[Containerization Guide](docs/containerization.md)** - Podman, Docker, LXC and Distrobox explained
- **[DDEV](docs/ddev.md)** - Local PHP/CMS development environments
- **[UniFi Network Controller](docs/UnifiSetupGuide.md)** - Self-hosted controller for whole-house WiFi roaming

**Accounts and networking**

- **[GitHub Multi-Account Management](docs/github-multi-account.md)** - Multiple GitHub identities, SSH keys, and per-account helpers
- **[GitHub SSH over Port 443](docs/github-ssh-over-443.md)** - Keep Git-over-SSH working on networks that block port 22
- **[NordVPN Installation](docs/nordvpn-installation.md)** - OpenVPN-based setup via NetworkManager

**Reference and contributing**

- **[Playbooks Reference](docs/playbooks.md)** - Complete list of what you can install
- **[Configuration Guide](docs/configuration.md)** - Customize your setup
- **[Architecture Overview](docs/architecture.md)** - How the project is structured
- **[Development Guide](docs/development.md)** - Contributing and development workflow

**Quick links:**

- Stuck? Check [Troubleshooting](docs/installation.md#troubleshooting)
- Want to add features? See [Configuration Guide](docs/configuration.md#adding-custom-configurations)
- Running optional playbooks? See [Playbooks Reference](docs/playbooks.md#running-optional-playbooks)

## Project Philosophy

This project follows these core principles:

**Fail Fast** - Errors stop execution immediately with clear messages
**YAGNI** - Only include what's actually needed, keep it simple
**DRY** - Don't repeat yourself, extract common patterns
**Idempotent** - Safe to run multiple times, same result every time
**Security First** - Vault-encrypted secrets, no credentials in version control
**Tooling Is Go** - No more tooling written in bash: tools live in [`src-go/`](src-go/CLAUDE.md), typed and unit tested; bash is only for very small helpers (at most 60 code lines, 90 statements and 4 functions, with no associative arrays, interactive menus or data parsing), plus test suites and plan scripts, which are exempt

Read more about these principles in [CLAUDE.md](CLAUDE.md) if you're contributing.

## Contributing

Contributions are welcome! See the [Development Guide](docs/development.md) for:

- Setting up a development environment
- Project structure and Ansible patterns
- Creating new playbooks
- Testing and debugging procedures
- Pull request guidelines

**Quick contribution checklist:**

- [ ] Test on fresh Fedora installation
- [ ] Verify idempotency (run twice, no changes second time)
- [ ] Follow the Ansible style guide
- [ ] Write new tooling in Go (`src-go/`), never as a bash script past the small-helper limits
- [ ] Update relevant documentation
- [ ] Don't commit secrets (use Ansible Vault)

## Support & Community

- **Bug reports:** [GitHub Issues](https://github.com/LongTermSupport/fedora-desktop/issues)
- **Questions:** [GitHub Discussions](https://github.com/LongTermSupport/fedora-desktop/discussions)
- **Documentation:** [docs/README.md](docs/README.md)

## License

MIT License - see [LICENSE](LICENSE) file for details.

---

**Note:** This is a public repository. Never commit personal information, API keys, or secrets. Use Ansible Vault for sensitive data. See the [security guidelines](CLAUDE/SecurityRules.md#public-repository-warning) for details.
