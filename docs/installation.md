# Installation Guide

Get your Fedora system configured for development in 10-30 minutes.

> **Provisioning a server or cloud box unattended?** This guide covers the
> interactive desktop install. For a fully unattended, prompt-free provision of a
> Fedora **Server** or **Cloud** box (IaC / cloud-init / CI), see
> [Headless / Unattended Provisioning](headless-provisioning.md).

## Before You Begin

### System Requirements

You need:

- **Fresh Fedora installation** - Fedora 44 (check version: `cat /etc/fedora-release`)
- **Regular user account** - Do not run as root
- **Internet connection** - Stable connection required for downloading packages
- **Sudo privileges** - Your user must be in the `wheel` group

Strongly recommended:

- **Encrypted root filesystem** - Set during Fedora installation
- **Third-party repositories enabled** - Enable during Fedora installation setup

### Why Third-Party Repositories?

Many features require packages from RPM Fusion (free and non-free):

- Microsoft fonts
- Media codecs
- NVIDIA drivers (if using optional hardware playbooks)
- Various proprietary software

If you didn't enable them during installation, don't worry - the playbook will set them up, but some packages may fail initially.

## Quick Install

### One-Command Installation

From your Fedora desktop, open a terminal and run:

```bash
(source <(curl -fsS https://raw.githubusercontent.com/LongTermSupport/fedora-desktop/HEAD/run.bash?$(date +%s)))
```

**That's it!** Grab a coffee and come back in 10-30 minutes.

### What Happens During Installation

The bootstrap script (`run.bash`) performs these steps in order:

**Phase 1: Validation** (30 seconds)

- Checks Fedora version matches target (Fedora 44)
- Verifies you're running as regular user (not root)
- Checks internet connectivity

**Phase 2: Dependencies** (2-5 minutes)

- Upgrades every package first (on an older install image this takes longer), then installs
  git, ansible, python3-libdnf5
- May prompt for sudo password

**Phase 3: GitHub Setup** (1-2 minutes)

- Configures GitHub CLI (gh)
- Generates Ed25519 SSH keys (`~/.ssh/id`, `~/.ssh/id.pub`)
- Prompts for GitHub authentication

**Phase 4: Repository** (30 seconds)

- Clones project to `~/Projects/fedora-desktop`
- Checks out appropriate branch

**Phase 5: Configuration** (interactive)

- Asks for your full name
- Asks for your email address
- Asks for bash prompt color preference (red, green, blue, etc.)
- Creates Ansible vault password

**Phase 6: Main Playbook** (5-20 minutes)

- Runs all core playbooks automatically
- Installs packages and configures system
- See [Core Playbooks](playbooks.md#core-playbooks-automatically-run) for details

**Expected output:** Ansible task results showing "ok", "changed", or "skipped" for each step. Green text is good, yellow is normal changes, red means errors.

### Install for Someone Who Does Not Write Code

For a family computer, or anyone who wants a well set up Fedora desktop without the
programming tools, open a terminal and run:

```bash
(source <(curl -fsS https://raw.githubusercontent.com/LongTermSupport/fedora-desktop/HEAD/run.bash?$(date +%s)) --consumer)
```

It asks for your login password once (nothing shows as you type), checks it straight away,
and then works on its own. It needs a Fedora Workstation desktop: on a computer set up as a
server it stops before changing anything.

- **No accounts needed.** No GitHub account, no SSH key, no email address, no vault
  password to choose: one is made at random and stays on this computer. Some apps are
  downloaded from public GitHub pages, which needs no account.
- **Claude is included, but turned off for now.** A known security issue (fedora-desktop
  issue #452) lets a session make this computer run code, so "Claude" in the app grid (and
  `ccc` in a terminal) only says so and stops; it comes back when that is fixed. Then it opens
  Claude Code in a sealed container that works only in the `~/CCC` folder; you sign in
  once the first time. It needs no GitHub account. It is turned off for now, until a known
  security issue is fixed (issue #452): `ccc` says so and starts nothing. The
  speech-to-text app's Claude rewrite items (Ctrl+Insert, Alt+Insert and the panel's
  post-processing items) are not part of this install and are hidden; plain dictation
  (Insert) works.
- **Left out:** programming languages and tools, the developer container tools (ccy,
  podman-compose and the Docker-compatible socket), Slack and the other developer plays.
  Each ends itself straight away on this kind of install. One exception: Go is installed,
  because the installer itself is a Go program built on the computer, and some of the
  everyday tools are built with it too. It is the installer's toolchain, not a language
  offered to you.
- **If something fails**, the error is in the output on screen (nothing is saved to a
  file). Fix what it says and run the same command again, or report it at the project's
  [issues page](https://github.com/LongTermSupport/fedora-desktop/issues).
- **At the end** it lists the everyday apps you can add, such as Qobuz, photography and
  video editing, VPNs and graphics drivers. Type their numbers (for example `1 4`), or
  press Enter for none. Restart the computer when it says it has finished.
- **To update, or add apps later:** run `~/Projects/fedora-desktop/run.bash` again (add
  `--optional-only` to go straight to the apps). The computer remembers it is this kind of
  install, so the flag is not needed again. The app grid also has an "Update fedora-desktop"
  entry that opens a terminal and runs the same thing (the window may close when it ends).
- **Settings live only on this computer** (`environment/localhost/host_vars/localhost.yml`
  and the vault password beside it in `~/Projects/fedora-desktop`). Nothing is backed up
  anywhere else.

A consumer install stays a consumer install: running `run.bash` again never turns it into
a developer one, and there is no flag for that. To get a developer machine, start from a
fresh Fedora install and use the developer instructions above. On a computer already set up
as a developer install, `--consumer` refuses before it changes anything; the design is in [Plan 00228](../CLAUDE/Plan/Completed/00228-consumer-install-without-github/PLAN.md).

## Manual Installation

If you prefer step-by-step control or the quick install failed:

### Step 1: Install Dependencies

```bash
sudo dnf install -y git ansible python3-libdnf5
```

**Why these packages?**

- `git` - Clone the repository
- `ansible` - Run the configuration playbooks
- `python3-libdnf5` - Modern DNF Python bindings for Ansible

### Step 2: Clone Repository

```bash
mkdir -p ~/Projects
git clone https://github.com/LongTermSupport/fedora-desktop.git ~/Projects/fedora-desktop
cd ~/Projects/fedora-desktop
```

### Step 3: Checkout Correct Branch

```bash
# Check your Fedora version
cat /etc/fedora-release

# Checkout matching branch
git checkout F44  # Replace with your version (F44, F45, etc.)
```

### Step 4: Install Ansible Requirements

```bash
ansible-galaxy install -r requirements.yml
```

This installs the role and Ansible collections the plays need, each fetched with git from its
own repository at the commit `requirements.yml` names.

### Step 5: Configure User Variables

Copy the distribution template and edit it in a normal text editor:

```bash
cp environment/localhost/host_vars/localhost.yml.dist \
   environment/localhost/host_vars/localhost.yml
$EDITOR environment/localhost/host_vars/localhost.yml
```

`localhost.yml` is a **plain YAML file** — do **not** use `ansible-vault edit` or
`ansible-vault view` on it (those commands fail with "input is not vault encrypted
data" because this project uses variable-level, not file-level, encryption).

Set these variables in the file:

```yaml
user_login: "your-username"
user_name: "Your Full Name"
user_email: "your.email@example.com"
```

For any secret values (API keys, tokens), encrypt them individually:

```bash
ansible-vault encrypt_string 'the-secret-value' --name 'variable_name'
```

Paste the resulting `!vault |` block into `localhost.yml` as the variable's value.
See `CLAUDE/SecurityRules.md` for the full vault workflow.

### Step 6: Save Vault Password

```bash
# Create vault password file with the password you just set
echo "your-vault-password" > vault-pass.secret
chmod 600 vault-pass.secret
```

### Step 7: Run Main Playbook

```bash
./playbooks/playbook-main.yml
```

Enter your sudo password when prompted. This runs all core playbooks automatically.

## What Gets Installed

### Core Components (Automatic)

The main playbook installs and configures:

**System Setup**

- Preflight sanity checks (Fedora version validation)
- Basic packages (vim, wget, htop, btop, bash-completion, ripgrep, etc.)
- DNF optimization (10 parallel downloads, fastest mirror)
- Passwordless sudo for your user, only where `localhost.yml` sets
  `passwordless_sudo_for_unattended_deploys: true`
- RPM Fusion repositories

**Development Tools**

- Git configuration (name, email from host_vars)
- bash-git-prompt with Solarized theme
- GitHub CLI (gh)
- SSH keys (Ed25519 at `~/.ssh/id`)
- Node.js (latest LTS) via NVM
- Claude Code CLI
- JetBrains Toolbox

**Container Platform**

- LXC and LXD packages
- Container networking (lxcbr0 bridge)
- SSH configuration for containers
- Firewall rules for container access

**Enhancements**

- Custom bash prompt with error indicators
- Durable, timestamped bash history shared across terminals, and a Ctrl+R that ranks the
  current directory's commands first
- Microsoft fonts
- Vim with Deus colorscheme

**Time required:** 5-20 minutes depending on internet speed

### Optional Components

Must be run manually after main playbook. See [Playbooks Reference](playbooks.md#optional-playbooks) for the complete catalog.

**Note:** Docker (rootful) is **optional** — the main playbook does not install it.
Podman is the default container engine; install Docker only when a tool needs it for
compatibility (e.g. DDEV) via `playbooks/imports/optional/common/play-docker.yml`. See
`CLAUDE/ContainerEngines.md` for the Podman-first / Docker-for-compatibility policy.

Popular optional components:

```bash
cd ~/Projects/fedora-desktop

# Docker (rootful compatibility engine — required for DDEV)
./playbooks/imports/optional/common/play-docker.yml

# Distrobox
./playbooks/imports/optional/common/play-distrobox.yml
```

The Python development environment (pyenv and its Python versions, `play-python.yml`) and
VS Code (`play-vscode.yml`) are not optional: the main playbook installs both.

## Verifying Installation

After installation completes, verify the setup:

```bash
# Check Ansible can connect
ansible desktop -m ping
# Expected: localhost | SUCCESS

# Check installed Node.js version
node --version
# Expected: the current Node.js LTS release — the playbook tracks NVM's
# lts/* alias rather than pinning a major version

# Check Git configuration
git config --global user.name
git config --global user.email
# Expected: Your name and email

# Check LXC installation
sudo lxc-ls --version
# Expected: Version number

# Verify bash customizations
echo $PS1 | grep -q "01;3" && echo "Custom prompt configured"
# Expected: Custom prompt configured
```

## Troubleshooting

### Version Mismatch Error

**Symptom:** `Fedora version mismatch` error during preflight checks

**Cause:** Your Fedora version doesn't match the branch target

**Solution:**

```bash
# 1. Check your Fedora version
cat /etc/fedora-release
# Output: Fedora release 44 (Forty Four)

# 2. Check target version for current branch
cd ~/Projects/fedora-desktop
cat vars/fedora-version.yml
# Output: fedora_version: 44

# 3. If versions don't match, checkout correct branch
git fetch origin
git checkout F44  # Replace with your version

# 4. Re-run the playbook
./playbooks/playbook-main.yml
```

### Bootstrap Script Fails to Download

**Symptom:** `curl` command fails or hangs

**Solutions:**

**Check internet connection:**

```bash
ping -c 3 raw.githubusercontent.com
```

**Try alternative download method:**

```bash
wget -O run.bash https://raw.githubusercontent.com/LongTermSupport/fedora-desktop/HEAD/run.bash
chmod +x run.bash
./run.bash
```

**Manual installation:** See [Manual Installation](#manual-installation) section above.

### Third-Party Repository Issues

**Symptom:** Some packages fail to install with "No package available" errors

**Cause:** RPM Fusion repositories not enabled

**Solution:**

```bash
# Install RPM Fusion repositories manually
sudo dnf install -y \
  https://download1.rpmfusion.org/free/fedora/rpmfusion-free-release-$(rpm -E %fedora).noarch.rpm \
  https://download1.rpmfusion.org/nonfree/fedora/rpmfusion-nonfree-release-$(rpm -E %fedora).noarch.rpm

# Re-run the playbook
cd ~/Projects/fedora-desktop
./playbooks/playbook-main.yml
```

### Permission Denied Errors

**Symptom:** `sudo: <user> is not in the sudoers file`

**Cause:** User not in wheel group (doesn't have sudo privileges)

**Solution:**

```bash
# Switch to root
su -

# Add user to wheel group
usermod -aG wheel your-username

# Exit root
exit

# Log out and log back in for changes to take effect
# Test sudo access
sudo whoami
# Expected: root
```

### Ansible Not Found

**Symptom:** `ansible: command not found` after installation

**Cause:** Ansible not installed or not in PATH

**Solution:**

```bash
# Install Ansible
sudo dnf install -y ansible

# Verify installation
ansible --version
```

### GitHub CLI Authentication Fails

**Symptom:** GitHub CLI (gh) authentication fails during bootstrap

**Solutions:**

**Skip for now and configure manually later:**

```bash
# After installation completes
gh auth login
# Follow interactive prompts
```

**Use SSH key manually:**

```bash
# Add your SSH public key to GitHub
cat ~/.ssh/id.pub

# Go to https://github.com/settings/keys
# Click "New SSH key" and paste the contents
```

### Playbook Hangs or Takes Too Long

**Symptom:** Ansible playbook appears stuck on a task

**Common causes:**

- **Slow mirror:** DNF downloading from slow repository mirror
- **Large packages:** Installing large packages like JetBrains Toolbox
- **First run:** Package cache being built for first time

**What to do:**

- **Be patient:** Some tasks legitimately take 5-10 minutes
- **Check activity:** Look for disk I/O or network activity
- **Increase verbosity:** Run with `-v` flag to see what's happening:
  ```bash
  ./playbooks/playbook-main.yml -v
  ```

**Force timeout if truly stuck:**

- Press `Ctrl+C` to stop
- Check the last task that ran
- Run playbook again (it's idempotent, safe to re-run)

### Vault Password Issues

**Symptom:** `ERROR! Attempting to decrypt but no vault secrets found`

**Cause:** Vault password file missing or incorrect

**Solution:**

```bash
# Check if vault password file exists
ls -la ~/Projects/fedora-desktop/vault-pass.secret

# If missing, recreate it
cd ~/Projects/fedora-desktop
echo "your-vault-password" > vault-pass.secret
chmod 600 vault-pass.secret

# Verify the file parses cleanly (localhost.yml is a plain YAML file with
# individual !vault values — do NOT use ansible-vault view/edit on it)
python3 -c "import yaml, sys; yaml.safe_load(open('environment/localhost/host_vars/localhost.yml'))" \
  && echo "localhost.yml parses OK"
```

> **Note:** `ansible-vault view` / `ansible-vault edit` will fail with
> "input is not vault encrypted data" even when everything is correct —
> this project uses variable-level encryption, not file-level encryption.
> See `CLAUDE/SecurityRules.md` for the correct workflow.

### NVM Installation Fails

**Symptom:** Node.js not available after installation

**Cause:** NVM not properly loaded in current shell

**Solution:**

```bash
# Source NVM in current shell
export NVM_DIR="$HOME/.nvm"
[ -s "$NVM_DIR/nvm.sh" ] && \. "$NVM_DIR/nvm.sh"

# Verify Node.js
node --version

# If still not working, check NVM installation
ls -la ~/.nvm/

# Re-run NVM playbook
cd ~/Projects/fedora-desktop
./playbooks/imports/play-nvm-install.yml
```

### Still Having Issues?

**Get help:**

1. **Check existing issues:** [GitHub Issues](https://github.com/LongTermSupport/fedora-desktop/issues)
2. **Search discussions:** [GitHub Discussions](https://github.com/LongTermSupport/fedora-desktop/discussions)
3. **Open new issue:** Include:
   - Fedora version (`cat /etc/fedora-release`)
   - Branch name (`git branch`)
   - Error message (full output)
   - Steps to reproduce

**Debug mode:**

```bash
# Run playbook with maximum verbosity
./playbooks/playbook-main.yml -vvv

# Check Ansible facts
ansible desktop -m setup

# Verify inventory
ansible-inventory --list
```
