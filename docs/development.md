# Development Guide

Contributing to the Fedora Desktop Configuration Manager.

## Welcome Contributors!

This guide helps you:

- Set up your development environment
- Understand the branching strategy
- Follow Ansible style guidelines
- Test your changes
- Submit pull requests

**Essential reading for:**

- First-time contributors
- Anyone adding new playbooks
- Maintainers creating version branches

**Quick links:**

- [Development setup](#development-environment) - Get started
- [Ansible style guide](#ansible-style-guide) - Code standards
- [Testing procedures](#testing) - Verify your changes
- [Pull request process](#contributing) - Submit changes

## Development Environment

### Recommended Setup

- **IDE**: PyCharm Community Edition
- **Plugins**:
  - [Ansible Plugin](https://plugins.jetbrains.com/plugin/14893-ansible)
  - [Ansible Vault Editor](https://plugins.jetbrains.com/plugin/14278-ansible-vault-editor)
- **Linting**: ansible-lint

### Project Setup

```bash
# Clone repository
git clone https://github.com/LongTermSupport/fedora-desktop.git
cd fedora-desktop

# Install development dependencies
sudo dnf install -y ansible ansible-lint

# Install Ansible Galaxy requirements
ansible-galaxy install -r requirements.yml

# Set up git security hooks (deployed automatically by play-git-hooks-security.yml)
git config core.hooksPath scripts/git-hooks
```

## Branching Strategy

### Branch Naming

- Format: `F<VERSION>` (e.g., `F42`, `F43`)
- Each branch targets specific Fedora version
- Version defined in `vars/fedora-version.yml`

### Creating New Version Branch

A Fedora release has two halves. This section is the **repo** half — cutting the
branch and retiring the old one. The **machine** half — upgrading an actual
workstation to the new release — is `scripts/fedora-upgrade.bash`, covered under
[Upgrading a Machine](#upgrading-a-machine) below. Do the repo half first: the
upgrade script reads its target from the branch you run it out of.

`vars/fedora-version.yml` is the single source of truth for the target version.
Step 1 is the only place the number is typed; `run.bash`, `scripts/setup.bash`,
the GNOME compat helper, `fedora-upgrade.bash` and the version-dependent
playbooks all read it from there. Do not hardcode the release anywhere else.

```bash
# 1. Update version in configuration
vim vars/fedora-version.yml
# Change: fedora_version: 44

# 2. Commit the change
git add vars/fedora-version.yml
git commit -m "Update target Fedora version to 44"

# 3. Create and push new branch
git checkout -b F44
git push -u origin F44

# 4. Set as default branch on GitHub
gh repo edit --default-branch F44

# 5. Mark every older branch superseded (see below — do not skip)
./scripts/mark-branches-superseded.bash

# 6. Retire the version that fell out of support (see Branch Lifecycle):
#    tag it, then lock it. Never delete it.

# 7. Update branch-specific changes
# - Test all playbooks
# - Update package versions if needed
# - Fix any compatibility issues
```

### Upgrading a Machine

Once the branch exists, upgrade a workstation onto it:

```bash
git checkout F44          # the branch decides the target release
sudo ./scripts/fedora-upgrade.bash
```

The script reads `vars/fedora-version.yml` rather than carrying its own copy of
the version, so it cannot target a different release from the branch it is run
out of. It applies any pending updates first — rebooting if there were any, in
which case run it again — then does `dnf system-upgrade` and reboots into the
new release.

After the machine comes back up, `dnf system-upgrade` will have replaced the
system Python and broken every `pipx` venv stacked on it. The repair checklist
is [Post-Upgrade Repair Guide](post-upgrade.md).

### Marking Retired Branches Superseded

Step 5 is not optional housekeeping. Old branches stay public and keep turning up
in search results, bookmarks and old links, and their READMEs look perfectly
current — nothing on the page says the branch is abandoned or which branch
replaced it. Someone can follow one all the way through an install before
noticing.

`scripts/mark-branches-superseded.bash` puts a banner at the top of the README on
every retired `F<VERSION>` branch, naming the branch that is now current:

```bash
./scripts/mark-branches-superseded.bash --dry-run   # preview the exact banner
./scripts/mark-branches-superseded.bash             # stamp and push
./scripts/mark-branches-superseded.bash --check     # exit 1 if any are stale
```

It re-stamps **all** retired branches, not just the one you have just retired.
The banner names the current branch, so when F45 lands, the banners sitting on
F42 and F43 still point at F44 and must be refreshed — otherwise they advertise a
branch that is itself no longer current. Running it after every release keeps all
of them accurate; re-running changes nothing on a branch whose banner is already
right, so it is safe to run at any time.

Because the banner names a branch, a skipped run leaves behind something worse
than no banner: one that is confidently wrong. `--check` is the detector — it
writes nothing and exits 1 if any retired branch is missing or stale, so it can
run in CI on the active branch and fail loudly rather than waiting for someone
to notice.

Each branch is edited in its own temporary git worktree, so your checkout is
never switched. Branches are read from and written straight back to `origin`;
your local `refs/heads/*` are never touched.

Two things to know before you run it:

- **It needs push-bypass** on the PR-protected `F*` branches. The repository
  owner has this; anyone else will see the push rejected and the script exit
  non-zero.
- **Commits are marked `[skip ci]`.** A retired branch's workflows are not
  maintained and are not expected to still pass, so a plain push would turn an
  untouched branch red on a failure that has nothing to do with the banner.

### After Changing the Default Branch — Resync Local Clones

Step 4 above changes the default branch on GitHub, but **existing clones keep
pointing their local `origin/HEAD` at the old default** (e.g. `main` or the
previous `F<VERSION>`). This is a stale local symref, not a GitHub state — so
`git rev-parse origin/HEAD`, `git-oss-checkout-default`, and similar helpers
will resolve to the wrong branch until each clone is resynced.

Every contributor (and any automation) should run, once, after the default
branch moves:

```bash
git remote set-head origin --auto   # repoints local origin/HEAD to the new default
```

Verify with:

```bash
git symbolic-ref refs/remotes/origin/HEAD          # -> refs/remotes/origin/F44
gh repo view --json defaultBranchRef --jq .defaultBranchRef.name   # -> F44
```

The two must agree. If they disagree, the local symref is stale — re-run the
`set-head` command above.

### Branch Lifecycle

**Two Fedora versions are supported at a time, never more:**

- **Active**: the current Fedora version branch, the GitHub default.
- **Maintenance**: the previous version (critical fixes only).
- **Retired**: anything older. Reference only, and locked.

When a new version branch is cut, the active branch becomes maintenance, and the
old maintenance branch is retired in the same release.

**A retired branch is kept, never deleted.** Machines still checked out on it must
keep pulling, and old links must keep working. Retiring one is three steps:

1. **Banner it:** `./scripts/mark-branches-superseded.bash` (step 5 above).

2. **Tag its last commit** `F<VERSION>-final`, signed and annotated, so it is visible
   under Tags. It is not a release tag: the self-update reads only
   `<major>.<minor>.<patch>` tags. Copy `refs/heads/F<VERSION>` to
   `refs/archive/F<VERSION>` as well, as the existing retired branches have.

3. **Lock it:** add the branch to the ruleset **Lock retired F-version branches**
   (rules: update, deletion, non-fast-forward; organisation admins bypass, so the
   banner script can still re-stamp it):

   ```bash
   id=$(gh api repos/LongTermSupport/fedora-desktop/rulesets \
     --jq '.[] | select(.name=="Lock retired F-version branches") | .id')
   gh api repos/LongTermSupport/fedora-desktop/rulesets/"$id" > ruleset.json
   # add "refs/heads/F<VERSION>" to .conditions.ref_name.include, then:
   gh api -X PUT repos/LongTermSupport/fedora-desktop/rulesets/"$id" --input ruleset.json
   ```

Every retired branch carries the superseded banner, the `-final` tag and the lock.
A retired branch missing any of them is a bug. `--check` above finds a missing or
stale banner.

## Ansible Style Guide

### Playbook Structure

```yaml
- hosts: desktop
  name: Descriptive Name  # Clear, action-oriented
  become: true  # Only if needed
  vars:
    root_dir: "{{ lookup('ansible.builtin.config', 'CONFIG_FILE') | dirname }}"
  vars_files:
    - "{{ root_dir }}/vars/fedora-version.yml"  # If version-dependent
  tasks:
    - name: Clear task description
      module_name:
        parameter: value
```

### File Modifications

**Always use `blockinfile` over `lineinfile`:**

```yaml
- name: Update configuration
  blockinfile:
    path: /path/to/file
    marker: "# {mark} ANSIBLE MANAGED: Purpose"
    block: |
      configuration content
    create: yes  # If file should be created
    owner: "{{ user_login }}"
    group: "{{ user_login }}"
    mode: '0644'
```

### Package Management

```yaml
# Simple installations
- name: Install packages
  package:
    name: "{{ packages }}"
    state: present
  vars:
    packages:
      - package1
      - package2

# Fedora-specific features
- name: Install from DNF
  dnf:
    name: package-name
    state: present
    enablerepo: repo-name  # If needed
```

### Variable Naming

- Use descriptive names: `user_login`, not `ul`
- Group related variables: `lastpass_accounts`, `github_accounts`
- Document complex variables with comments

### Task Organization

- Group related tasks with `block`
- Use meaningful tags for selective execution
- Order tasks logically: checks → installation → configuration

## Testing

### Local Testing

```bash
# Syntax check
./playbooks/playbook-main.yml --syntax-check

# Dry run
./playbooks/playbook-main.yml --check

# Run specific tags
./playbooks/playbook-main.yml --tags packages

# Test individual playbook
./playbooks/imports/play-basic-configs.yml -vv
```

### Debugging

```bash
# Verbose output levels
-v    # Basic debug
-vv   # More detailed
-vvv  # Connection debug
-vvvv # Full debug

# Step through execution
ansible-playbook playbook.yml --step

# Start at specific task
ansible-playbook playbook.yml --start-at-task="Task Name"
```

### Fact Gathering

```bash
# View all facts
ansible desktop -m setup

# Filter facts
ansible desktop -m setup -a "filter=ansible_distribution*"

# Save facts to file
ansible desktop -m setup --tree /tmp/facts
```

### Run QA Before Committing

**Required before every commit** that touches Bash, Python, Ansible or extension JavaScript:

```bash
./scripts/qa-changed.bash
```

It checks only what the diff touches (`--base origin/F44` covers a burst of local commits).
A protected branch (F44) moves only to a commit GitHub CI passed: push to a `ci/<topic>`
branch first, where CI runs `qa-changed.bash` in diff mode against F44's tip, then push that
same commit to F44 once CI is green; F44's own push is judged again in diff mode, and a red run
there is fixed forward. `./scripts/qa-all.bash` runs every gate; CI runs it on a release, a tag,
a manual run, or a push that changes the QA tooling or its pins.

See `CLAUDE/QA.md` for full details on what each check covers.

## Contributing

### Before Submitting

1. **Test on fresh Fedora installation**
2. **Verify idempotency** (run twice, no changes second time)
3. **Check style compliance** with ansible-lint
4. **Update documentation** if adding features
5. **Test both with and without** third-party repos

### Pull Request Process

1. Fork repository
2. Create feature branch from appropriate version branch
3. Make changes following style guide
4. Test thoroughly
5. Submit PR with clear description

### Adding New Playbooks

1. Create in appropriate directory:

   - `imports/` for core features
   - `imports/optional/common/` for general optional features
   - `imports/optional/hardware-specific/` for hardware support
   - `imports/optional/experimental/` for bleeding-edge

2. Follow naming convention: `play-<feature-name>.yml`

3. Include standard headers:

```yaml
- hosts: desktop
  name: Feature Description
  become: true  # If needed
  vars:
    root_dir: "{{ lookup('ansible.builtin.config', 'CONFIG_FILE') | dirname }}"
```

4. Document in `docs/playbooks.md`

### Commit Messages

Use conventional format:

```
type: description

- Detail 1
- Detail 2

Fixes #issue
```

Types:

- `feat`: New feature
- `fix`: Bug fix
- `docs`: Documentation
- `style`: Formatting
- `refactor`: Code restructuring
- `test`: Testing
- `chore`: Maintenance

## Security Considerations

### Vault Usage

```bash
# Encrypt sensitive variables
ansible-vault encrypt_string 'secret' --name 'var_name'

# Always use vault for:
# - API keys
# - Passwords
# - Tokens
# - Private configuration
```

### File Permissions

```yaml
- name: Secure file
  copy:
    src: source
    dest: /path/to/dest
    owner: "{{ user_login }}"
    group: "{{ user_login }}"
    mode: '0600'  # Restrictive for sensitive files
```

### Never Commit

- `vault-pass.secret`
- Personal API keys
- SSH private keys
- Temporary files in `untracked/`

## Resources

- [Ansible Documentation](https://docs.ansible.com/)
- [Ansible Best Practices](https://docs.ansible.com/ansible/latest/user_guide/playbooks_best_practices.html)
- [Fedora Packaging Guidelines](https://docs.fedoraproject.org/en-US/packaging-guidelines/)
- [Project Issues](https://github.com/LongTermSupport/fedora-desktop/issues)
