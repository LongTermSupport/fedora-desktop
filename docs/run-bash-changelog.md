# `run.bash` changelog

`RUN_BASH_VERSION` is the version string printed in the installer banner and in every
`hl_abort` panic. This file is what it means.

**Why this file exists.** This history used to live in a single trailing comment on the
`RUN_BASH_VERSION` line in `run.bash`. By v1.12.0 that comment was **4,791 characters on one
line** — a changelog wearing a comment's clothes, unreadable in any editor and unreviewable in
a diff. Version history is documentation; it belongs in a document. The comment is now a
pointer here.

Each entry names its governing plan. The plan's `PLAN.md` carries the design and the
`JOURNAL/` carries the blow-by-blow, so nothing below needs to re-argue a decision — this is
the index, not the record.

---

## 1.42.2 — an existing checkout is used only at its own top level (issue #791)

Before `run.bash` updates or pins an existing `~/Projects/fedora-desktop`, it checks that the
directory is the top level of a git checkout of its own, and stops with the directory's name when it
is not. The offer to file a GitHub issue after a failed play makes the same check. `GIT_DIR` and
`GIT_WORK_TREE` from the caller's environment are not used.

## 1.42.1 — a program that could not answer is no longer read as "no" (issue #719)

With the network down, `gh auth status` fails as it does with no login, so the install asked for
a login; it now asks GitHub who is logged in, and stops when GitHub cannot be asked. It stops too
when the account's SSH keys cannot be listed, instead of uploading a key that may be there
already, and when `localhost.yml` or the host_vars file cannot be read, instead of writing over
it. An empty or missing `~/.ssh/id.pub` stops the run, instead of passing for a key the account
already has. The optional plays' hardware column says `COULD NOT LOOK` where `lspci`, `lsmod` or
`lsusb` failed, never that the hardware is absent. The advice to choose SSH in the GitHub login is
one line, no longer a box.

## 1.42.0 — `NEVER` is now `UNSEEN`: no file found is no evidence either way (issue #711)

A play with no ledger record and none of its deployed files found here was marked `NEVER`
and described as not run here, though the check looks at no package, service or in-place
edit, so a play whose packages are installed got it too. The helper's marker is now
`UNSEEN <play>`, `--all` prints the state `unseen`, and `--changed` and `--rerun` say that
finding no file is no evidence either way. Such a play is still not run.

## 1.41.1 — a comment names the play that sets ptrace_scope

Comment only: `kernel.yama.ptrace_scope=1` is now set on every install by
`play-basic-configs.yml`, not only by the self-update server, so the note on the single-play
route's stdin password says so. No behaviour change.

## 1.41.0 — the v1 agent bus's sudoers input is gone (Plan 00282 Task 1.1)

`RUN_BASH_AGENT_BUS_READ_ONLY_SUDOERS` is no longer read: the main playbook runs the v2 team
bus (`play-teamchat.yml`) in place of the v1 `play-agent-bus.yml`, which was the only reader of
the `agent_bus_read_only_sudoers` key it declared. Setting it now declares nothing.

## 1.40.0 — every play run meets the checkout gate (Plan 00265 R78)

A single play (`./run.bash <play>.yml`, or the play file through its shebang),
`--optional-only` and an install's main playbook (after its pull, before the SSH agent goes)
now run `checkout-gate` too, as `--changed` and `--rerun` do. `--force` is accepted with any of
them; put it before a playbook path, because words after the path go to Ansible. The refusal
repeats the command line run.bash was given, with `--force` first. Not gated: the self-update
cycle's plays (`RUN_BASH_ANSIBLE_PLAYBOOK`; its clone is a signed release that
`helpers/self_update/update.py` judges, behind the branch tip by design) and `--consumer`,
whose `git pull --ff-only` refuses a dirty or diverged checkout. A single play shares
`--changed`'s preflight (`play_preflight`).

## 1.39.0 — `--changed` and `--rerun` refuse a checkout the remote does not hold (Plan 00265 R78)

Before running plays, `--changed` and `--rerun` run the Go `checkout-gate`: after a fetch,
a checkout with uncommitted changes, or a branch with no upstream, behind, ahead of or
diverged from it, or a failed fetch, is refused, naming each cause and its fix. `--force`
runs anyway and says what it overrode; given without `--changed` or `--rerun` it is refused.
This replaces the warning about uncommitted changes. `--rerun` is gated before its menu, so a
pick is never thrown away; `--changed` only when it has plays to run.

## 1.38.1 — the plays with no ledger record are told apart, and listed compactly (issue #323)

A file a package owns no longer counts as a sign that a play ran unless `rpm -V` reports its
content changed from the package's own, and a file two plays deploy counts for neither. A
play with no record that none of its files shows ran is `NEVER`; one that deploys no file
that can be looked for (it only installs packages, say) is the new marker `UNJUDGED`,
because whether it ran cannot be told. `--changed` lists each kind as a count and the play
names on one line, on stdout with the other lists, and runs neither. `--rerun` gives each
its own word, and `--all` prints the state `unjudged`.

## 1.38.0 — `--changed` judges plays with no ledger record too (issue #323)

`--changed` used to judge only the plays the play ledger had a record of, so a play that
deployed its files here before the ledger existed, or not through `run.bash`, was never run
again and never named. Now a host play with no record here runs when a file its copy or
template tasks deploy is on this machine (the reason line names the files), and one with
nothing of it found is listed as never run here, not judged, and not run: running every
unrecorded play would install what the owner never chose. `--rerun` shows both, the first
marked `*`, the second unmarked as "never run here, not judged". The helper's new marker is
`NEVER <play>`, and `--all` prints the states `unrecorded` and `never`.

## 1.37.0 — the two sudoers switches can be declared headless

A host whose policy forbids permanent `NOPASSWD` sudoers rules had no way to say so before
the first play ran. `RUN_BASH_SHUTDOWN_WITH_UPDATE_SUDOERS=0|1` and
`RUN_BASH_AGENT_BUS_READ_ONLY_SUDOERS=0|1` now declare `shutdown_with_update_sudoers` and
`agent_bus_read_only_sudoers` in `localhost.yml`, with the semantics of
`RUN_BASH_CCY_RESTORE_SESSIONS`: unset leaves the file alone, any other value fails
preflight, and the key is applied on every headless run after the file is written and before
any play, rewritten only when it differs. The three inputs share one reconcile,
`hl_reconcile_bools`, which replaces `hl_reconcile_ccy_restore`, so `run.bash` stays at its
bash-limits record.

## 1.36.3 — `RUN_BASH_GIT_REF` is honoured with a GitHub account too (issue #225)

`RUN_BASH_GIT_REF` used to work only when no GitHub account was configured. With an account
configured, `run.bash` cloned or pulled the branch tip, and it ran `helpers.github443` and
`helpers.github_scopes` from an unpinned checkout. It then logged that the checkout was
already at the declared ref. A caller that verified a signed commit could therefore be
provisioned from a later, unverified one.

Every clone and pull of the checkout now goes through `fd_checkout`, which does two things:

- It clones the checkout when it is absent.
- With the ref set, it puts the checkout on that ref instead of pulling. This happens on
  every path, before any code from the checkout runs.

The consumer hand-off goes through it too. The scope list's cache clone is no longer
shallow, so it can be pinned. Defended by `scripts/test-run-bash-git-ref.bash`
([checkout-ref-bypass](../CLAUDE/QA.md#checkout-ref-bypass)).

A caller that verifies a commit can tell this fix is in it by one exact comment line,
`# run-bash-capability: git-ref-account-mode`, at column 0, above `fd_checkout`. Versions
diverge across branches, so callers key on the line, not on a version number. Pass a 40-hex
commit, not a branch name, to get a verified pin: a branch can move between steps.

## 1.36.2 — headless `--changed --yes` runs its plays like one play (Plan 00214 Task 4.3d)

Run headless (an agent shell has no terminal, so a set `RUN_BASH_*` turns it on),
`--changed --yes` and `--optional-only` now need only the sudo credential an unattended play
needs, not the first-install input. A sudo password reaches every play of the batch.
Headless `--rerun`, and `--changed` without `--yes`, are refused before anything runs and
name `--changed --yes`.

## 1.36.1 — the dirty-checkout warning says only a play reading the change is offered again (Plan 00141)

A play run now records which paths were uncommitted, and `--changed` offers a play again only
when one of them is its own input (or the list was cut, or the record predates the list). The
warning before `--changed` and `--rerun` says so, instead of promising every play is offered
again.

## 1.36.0 — a failed optional play no longer ends the developer run (Plan 00228 Task 6.6)

The headless `RUN_BASH_OPTIONAL_PLAYBOOKS` list, the attended menu (a number, A, W and B), the
hardware plays it runs by itself, and the optional plays `--rerun` and `--changed` pick all go
on past a failed optional play. At the end a summary on stderr names every optional play
installed, failed (with its exit status and the `./run.bash <play>` that retries it alone) or
stopped part way, and the run exits 1 before the setup marker when any failed. A play ended by
a signal, or by Ctrl-C (Ansible's exit 99), stops the run at once with its own status. Every
name in `RUN_BASH_OPTIONAL_PLAYBOOKS` is resolved before any play runs. Main plays, `--rerun`'s
included, still stop at the first failure. The consumer path (Task 2.6) already worked this way.

## 1.35.0 — every package is upgraded before any Ansible process starts (Plan 00229 Task 2.2)

The dependency step runs `dnf -y upgrade --refresh` before it installs Ansible's dependencies,
on the developer and the headless path alike, and a failed upgrade stops the run there. The
main playbook's upgrade play used to replace python3 under the running `ansible-playbook`; its
extension modules then no longer matched the interpreter, and the first later import of one
failed (`lookup('url')` in `play-toolbox-install.yml`: "name 'ssl' is not defined"), so a fresh
install from a base behind the repos died there. `play-AB-dnf-upgrade.yml` stays in the main
playbook as a no-op upgrade with its kernel cleanup, and its reboot notice now fires whenever
the running kernel is not the newest installed. `consumer-install` upgrades first the same way.

## 1.34.0 — a busy play lock is waited for, not refused at once (Plan 00201 Task 2.19)

When another play run holds the shared play lock, run.bash says who holds it and waits up to
30 minutes for it (`python3 -m helpers.play_lock.lock wait`, on run.bash's own descriptor),
then goes ahead, or exits 75 as before if it is still held. `FEDORA_DESKTOP_PLAY_LOCK_WAIT`
(seconds) changes the bound.

## 1.33.1 — a consumer box is never offered a GitHub issue (Plan 00228)

`--consumer` on a developer box is refused before anything runs (no dnf, no git pull). On a
consumer box a failed single play, `--changed` or `--rerun` says the log is the output on
screen and gives the public issues URL instead of offering to file a GitHub issue. The
`--help` columns line up again, and the step counter's lookup is one condition.

## 1.33.0 — `--consumer`: the install for someone who does not write code (Plan 00228)

`--consumer`, or a checkout whose host_vars says `install_audience: consumer`, installs git
and Go, clones or pulls `~/Projects/fedora-desktop` over HTTPS and execs
`scripts/consumer-install.bash` (the Go command `consumer-install`), passing
`--optional-only` on. A single play, `--changed` and `--rerun` stay with run.bash; a headless
consumer run is refused. Every other run takes the developer path unchanged. The optional
menu's auto-run loop, whose list was always empty, is gone.

## 1.32.1 — a re-run injects only the missing Ansible dependencies (Plan 00188)

The Ansible step reads the venv's injected packages from `pipx list --json` and injects only
the ones it lacks, so a re-run on a complete install prints one `✓` line and no pipx
warnings. A missing dependency is still injected, and a failed inject or an unreadable
listing stops the run. Whether Ansible is installed is now judged by its venv directory.

## 1.32.0 — a play run by meta-deploy does not offer to file an issue

A failed attended play offers to file a GitHub issue. With `RUN_BASH_OFFER_ISSUE=0` it does
not, and still exits with the play's status. `CLAUDE/Plan/meta-deploy.bash` sets it, so a
failed playbook entry no longer holds the batch, and its summary, at that question.

## 1.31.0 — `--changed --yes` runs the list without asking (Plan 00141)

`./run.bash --changed --yes` runs the changed plays without the "Run them now?" question,
and if a play fails it does not offer to file a GitHub issue. It is for a caller nobody
answers, such as a plan script in `meta-deploy.bash`. `--yes` with anything but
`--changed` is refused.

## 1.30.0 — a machine new to the config repo is offered "Add new host" first (found running Plan 00139 Task 1.4)

When the config repo has no saved config for this machine, the config step listed the other
machines' configs and a Skip, and saving this one as its own host was buried in the next
menu. Now, when this machine has a usable local config, the first choice, and the Enter
default, is "Add new host '<hostname>'": it saves the local config as
`hosts/<hostname>.yml` and uses it, with no second menu. The other machines' entries say
that choosing one copies that machine's settings here, the legacy file is named as such,
and Skip says what it leaves for the next menu.

## 1.29.3 — a wrong headless SSH passphrase fails instead of hanging (found in Plan 00135 T6.2)

`run.bash --headless` unlocks the login key through a transient `SSH_ASKPASS`. The helper
answered every question ssh-add asked, and ssh-add asks a wrong answer "Bad passphrase, try
again" for ever, so a wrong `RUN_BASH_GITHUB_SSH_PASSPHRASE` hung the run. The helper now
answers only the first question for the key, so ssh-add fails at once and the run stops
saying the passphrase is wrong. New gate: `scripts/test-run-bash-ssh-agent-start.bash`,
with the real ssh-agent and ssh-add.

## 1.29.2 — every config-repo read tells a 404 from a failure; the save keeps the config off argv

1.29.1 fixed the existence check but left the other config-repo reads treating any failure
as "not there". Every read now goes through `config_repo_read`: a 404 is "not there", and
an expired token, a network fault or anything else stops the run with gh's words. A saved
config that was listed but can no longer be read stops the run rather than quietly
dropping the pull option. "No config repo found" now also says that a token short of the
required scopes gets the same 404. The save sends `localhost.yml` to gh as a request body
file rather than a `--field` argument, where any user on the machine could read it.

## 1.29.1 — the config repo is read as the primary account (found running Plan 00139 Task 1.4)

The config step reported "No config repo found" for a `fedora-desktop-config` repo that
exists. The repo is private to the primary account, but the calls rode on gh's active
account, and by then a `gh-<alias>` wrapper had switched that to its own account and then
to the saved default rather than back. Every config-repo call now carries the primary's own
token (`gh_primary`), whichever account gh has active. The existence check tells a 404 from
any other failure: an expired token, a missing token or a network fault stops the run with
gh's words instead of reading as "no repo".

## 1.29.0 — `--rerun` picks plays to run again from a menu (Plan 00141)

`./run.bash --rerun` lists every play that has run on this machine as a numbered menu, the
ones that have to run again marked `*` (inputs changed since, or the last run failed). The
operator types numbers (`3`, `1 4`), `a` for every marked play, or `q`. A mistyped answer
names what was wrong and asks again, up to three times. The pick runs at once, in
`playbook-main.yml` order, under one play lock, and stops at the first failure. It reads the
same ledger and judgement as `--changed` (`changed_plays.py --all`), and shares its
preflight, dirty-checkout warning and run loop. The panel's "Re-run a play…" row opens it.

## 1.28.1 — `--changed` warns before a run from a dirty checkout; retired plays (Plan 00141)

A run from a checkout with uncommitted changes is recorded as dirty, and `--changed`
offers it again. It now says so before it asks, so the repeat is expected rather than a
surprise. A `git status` that fails stops it. A play the retired-plays map names is no
longer reported as gone on every run: its successor runs until it has taken the old
play over, which is the rule the login report already uses. `--help` names every reason
a play runs again, and the order.

## 1.28.0 — `--changed` runs every play whose inputs changed since it ran here (Plan 00141)

`./run.bash --changed` lists each play that has run on this machine and has to run again,
asks once, then runs them through the single-play runner under one play lock. They run in
the order `playbook-main.yml` imports them, then the optional plays by path. It stops at
the first failure with that play's exit status. A play has to run again when any of its
inputs changed between the commit it last ran from and the working tree, when its last
run did not succeed, or when it ran from a checkout with uncommitted changes. The inputs
are its own file and every checkout file it deploys, read by Plan 00137's path-to-play
mapper. Only plays under `playbooks/imports/` count. A play whose references cannot be
followed is named as one it cannot judge, and a play no longer in the checkout is named
as gone; neither is run. The helper is `helpers/play_ledger/changed_plays.py`.

## 1.27.1 — the primary-account list reads each login whole (Plan 00139)

1.27.0 split each account line on a space, but `main` sets `IFS` to newline and tab, so a
login was read as `<login> -` and switching to it failed. The lines are now tab-separated
and read with an explicit tab `IFS`. The test runs the chooser under `main`'s `IFS`.

## 1.27.0 — with several GitHub accounts logged in, the owner picks the primary one (Plan 00139)

The primary account, whose `<account>/fedora-desktop-config` holds the machine's saved
config, was simply gh's active account. Any tool that switched accounts and did not switch
back left run.bash looking for the config repo under the wrong account. With one account
logged in, that account is still the primary. With several, run.bash lists them and marks
each that owns a `fedora-desktop-config` repo. Enter takes that account when exactly one
owns a repo; failing that, the saved default (`gh-set-default`), then the active account.
gh is then switched to the choice. Headless keeps the active account, since it logs in
with one token.

## 1.26.2 — the scope-list failure names both files it needs (Plan 00139)

When no checkout holds the scopes list and its helper, the abort says so, naming both,
and points at the error printed above it.

## 1.26.1 — a streamed run on a box with an older checkout still finds the scopes helper (Plan 00139)

A streamed run.bash used `~/Projects/fedora-desktop` when it held the scopes list, even if
it predated `helpers/github_scopes`, so the run stopped before the pull that would have
brought the helper in. A checkout now counts only when it holds both. An older one gets
a shallow HTTPS clone in `~/.cache/fedora-desktop-scopes` for the scope check, and the
repository step pulls the checkout up to date as before. The HTTPS URL is defined once.

## 1.26.0 — every required GitHub scope in one authorisation (Plan 00139)

The first `gh auth login` was a bare login, and a separate `auth refresh -s admin:public_key` followed it. Every other scope in `vars/github-required-scopes.yml` then
surfaced later, as a third browser flow in `gh-account-setup.bash`, or as a failed scope
audit in `play-github-cli-multi.yml`. Now the login asks for every scope in the file, and an
existing login gets every missing scope in ONE `auth refresh`. Headless names every missing
scope at once. The list is read from the checkout run.bash runs from. A streamed run.bash
first clones the public repository over HTTPS, and the repository step moves origin to SSH
as before. What a token's scopes satisfy is decided by `helpers/github_scopes`, which is also
what `gh-account-setup.bash` and the play use. `ghCheckTokenPermission` and its private copy
of the scope hierarchy are gone.

## 1.25.0 — an unattended single play never writes the sudo password to a file (Plan 00137)

`--headless <play>.yml` with password sudo used to copy the password into a 0600 `mktemp`
file for the whole play. Any process running as that user could read it, which undid the
self-update server's `ptrace_scope=1`. The single-play route now proves the password with
`sudo -S` reading it from a pipe, and hands it to Ansible as `--become-password-file -`,
with stdin a pipe that holds only the password. `-` is the one value the CLI does not
`realpath`: a pipe's `/dev/fd/N` resolves to `/proc/<pid>/fd/pipe:[…]`, which does not
exist, so the descriptor path cannot be used directly. Ansible reads stdin to EOF before
the first task, so a task still sees an exhausted stdin. The full headless provisioning
run is unchanged: it calls `sudo` throughout, through the askpass helper.

## 1.24.0 — `RUN_BASH_CCY_RESTORE_SESSIONS`: a headless box can opt in to session restore (Plans 00135, 00137)

A box provisioned only through `RUN_BASH_*` variables had no way to set
`ccy_restore_sessions`, because it is a host_vars key. `RUN_BASH_CCY_RESTORE_SESSIONS=1`
or `0` now makes `localhost.yml` declare exactly one `ccy_restore_sessions: true` or
`false` line. The file is rewritten only when it differs. Unset leaves it alone, and any
other value is refused. It is written to the file rather than passed as an extra-var,
because every later run of `play-claude-yolo.yml` decides the restore unit's state again,
including single-play and self-update runs that never see the variable.

## 1.23.0 — an unattended single play can pin the ansible-playbook it runs (Plan 00137)

`RUN_BASH_ANSIBLE_PLAYBOOK=/abs/path` names the exact `ansible-playbook` an unattended
single play must run. The self-update cycle uses it to run a root-owned system
ansible-core, never the user's pipx copy. When it is set, `~/.local/bin` is not put first
on PATH, and the play is refused unless `command -v ansible-playbook` resolves to exactly
that file. A relative pin is refused, and so is a pin on any other kind of run, rather
than ignored.

## 1.22.1 — a `/dev/fd/N` secret is read from the descriptor, not reopened (Plan 00137)

1.22.0 accepted `RUN_BASH_SUDO_PASSWORD_FILE=/dev/fd/N` and then opened that path. Opening
`/dev/fd/N` re-checks the target's permissions. So the case it was built for, a root caller
handing a user a root-only 0600 file, failed with `Permission denied`. The descriptor itself
was readable all along. The descriptor is now read directly, and a test passes the password
over a socket, whose path nobody can reopen, so the difference is proven in any environment.

## 1.22.0 — one play can run unattended, and play runs on a host take one shared lock (Plan 00137)

`--headless <play>.yml` (or `RUN_BASH_HEADLESS=1` through a play's shebang) used to be
refused: headless meant the whole provisioning contract, and a single play needs none of it.
It now runs that one play unattended. Its preflight checks only the sudo credential (NOPASSWD,
or `RUN_BASH_SUDO_PASSWORD_FILE`, which may be `/dev/fd/N` so a root caller can hand over a
root-only file as an inherited descriptor). PATH gains `~/.local/bin`, stdin is closed, and a
failure exits with the play's status instead of offering to file an issue. The auto-detected
case changes with it: a piped single play with a `RUN_BASH_*` variable set used to be refused,
and now runs unattended.

Every single-play run, interactive or not, now takes the host's play lock
(`helpers/play_lock/lock.py`) before it starts, so two play runs cannot overlap; the panel's
`--run-play` goes through the same route and is covered by it. A run that finds the lock held
exits 75 and names the holder. A holder can pass the lock to its child through
`FEDORA_DESKTOP_PLAY_LOCK_FD`, which is proven before it is trusted.

Minor: new behaviour on a path that used to refuse; an interactive single play with the lock
free prints exactly what it did before.

## 1.21.1 — a headless run without `admin:public_key` aborts instead of waiting at a browser prompt; key titles carry the hostname (Plan 00063)

Raised by a downstream headless consumer against Plan 00063's promise that every interactive
point has a headless branch that fails loud. When the GitHub token lacks `admin:public_key`,
the SSH-access step runs `gh auth refresh`, which opens a device-code flow in a browser. On a
headless box there is no browser and no human, so the run did not fail fast: it waited at that
prompt for ever, with the banner already saying provisioning was unattended. The step now takes
the same guard every other prompt in this file takes — `hl_abort` under `HEADLESS`, naming the
missing scope and the two ways to supply it — and the interactive path is unchanged. The
upload-failure branch of the same step goes through `fatal`, so a failed `gh ssh-key add` also
ends a headless run with the banner rather than one red line.

The uploaded key was titled `fedora-desktop setup <date>`, so two boxes set up on the same
day were indistinguishable in `/user/keys` and revoking one meant guessing. The title now
carries the short hostname as well as the date — distinguishing when the box has been given a
hostname (`RUN_BASH_HOSTNAME` headless), since boxes left at the default share one.

Patch: no run that previously completed now fails; the title change is cosmetic.

## 1.21.0 — an ssh-agent that survives teardown aborts the run instead of warning (Plan 00063)

`ssh-agent -k` returns non-zero for two states that are not alike: the agent was already gone,
or the kill **failed** and it is still running. `hl_ssh_agent_stop` reported both as
"agent may already be gone", warned, and continued — so a surviving agent left an unlocked key
reachable through `$SSH_AUTH_SOCK` for every remaining step of the run (ansible-galaxy, the
main playbook, each optional playbook, the reboot) while the run exited 0. That is the exact
exposure the function exists to close.

The two states are now told apart by `/proc/<pid>`, which answers without signalling anything
and without a redirect that would hide the answer. An already-gone agent stays silent and
returns 0; a survivor aborts via `headless_fail`, naming the pid and what is exposed.
`HL_SSH_AGENT_PID` is deliberately left set on that path so the `hl_cleanup` EXIT trap still
gets its attempt at the agent this could not kill.

Minor rather than patch: a run that previously succeeded with a warning now fails.
`scripts/test-run-bash-ssh-agent-teardown.bash` covers all five cases and is wired into
`qa-all.bash`; against the previous body it fails 5 of its 10 assertions.

## 1.20.2 — the localhost.yml reconcile compares without `diff` (Plan 00119)

1.20.1's reconcile read the file's current GitHub half through `diff`, which exits 1 on any
difference — exactly the case the reconcile exists for — and `set -e` took that as a failure,
so the first run that needed the reconcile died silently at "Loading Personal Configuration".
One awk classifier now yields both views (strip and extract) with no diff involved.

## 1.20.1 — headless: the GitHub inputs are reconciled into an existing localhost.yml; 443 applied before the first SSH use (Plan 00119)

Two defects found on the first real headless run with an account. (1) An existing
`localhost.yml` was kept untouched, so a box first provisioned with
`RUN_BASH_GITHUB_ACCOUNTS=none` and later declared an account kept `github_accounts: {}`:
the multi-account play generated no key and no Host block while `gh` was logged in. With the
default `RUN_BASH_CONFIG_SOURCE=none` the inputs are the declaration, so the file's GitHub
half (`github_accounts`, `github_ssh_over_443`, their comments) is now reconciled to them on
every run — rewritten only on a difference, everything else in the file preserved. A declared
config source keeps the old keep-if-configured behaviour. (2) With `RUN_BASH_GITHUB_SSH_443=1`,
step 10 switched the repository's origin to SSH and pulled over `github.com:22` before
`play-github-cli-multi.yml` had written the 443 override, so a port-22-blocked box timed out
there. Step 10 now applies the override first, through the repository's own `helpers/github443`
module (same managed blocks the play reconciles), bootstrapping the checkout over HTTPS on a
fresh box.

## 1.20.0 — `RUN_BASH_GITHUB_SSH_443`: a headless box declares the always-on 443 route (Plan 00119)

Headless provisioning with a GitHub account had no input for `github_ssh_over_443`, so a box
whose egress blocks port 22 could upload its key (HTTPS) and then hang on every SSH use of it.
`RUN_BASH_GITHUB_SSH_443=1` writes `github_ssh_over_443: true` into the fresh `localhost.yml`,
and `play-github-cli-multi.yml` installs the always-on `ssh.github.com:443` route in the same
run. Strictly `0`/`1`; refused together with `RUN_BASH_GITHUB_ACCOUNTS=none`, where there is no
key to route.

## 1.19.0 — `RUN_BASH_PS1_COLOUR`: a headless box gets a prompt colour (Plan 00108)

A headless run reached `play-basic-configs.yml`'s interactive colour prompt with no tty, the
prompt returned an empty answer, and the box was left with `PS1_COLOUR=` — every prompt on it
silently fell back to the prompt script's own colour, indistinguishable from a desktop's default.
`RUN_BASH_PS1_COLOUR` names the colour and is forwarded to the main playbook as the `PS1_Colour`
extra-var, validated against the functions `/var/local/colours` defines. The empty-answer path
now takes the documented default.

## 1.18.1 — headless optional playbooks receive the become password (Plan 00107)

`hl_run_optional_playbooks` ran each optional play bare, while the main playbook and the
interactive runner pass `--become-password-file` on the password-sudo path. It worked only
because the main playbook had just granted `NOPASSWD:ALL`; with the server profile no longer
granting it, the first optional play's `become` failed with `a password is required`. The
optional runner now uses the same become contract as the main playbook.

## 1.18.0 — `RUN_BASH_GIT_REF`: provision from a declared branch or commit (Plan 00106)

Headless HTTPS path only. A branch name puts the checkout on that branch at its origin tip
(`checkout -B`, so every run tracks the tip); a 40-hex commit pins it, detached. Unset keeps
the previous behaviour, the default branch's tip. Replaces `git pull` when set, since a pull
cannot run on a detached pin. A ref that does not resolve aborts rather than provisioning
from whatever was already checked out.

## 1.17.0 — resync with `plan-00066-ccy-ci-runner` (Plan 00090)

That branch (internally Plan 00068) diverged from this line at **1.10.0** — not 1.11.0, an
earlier version of this note misstated the divergence point — and both lines independently
minted a 1.11.0 of their own from there: this line's was Plan 00065 Phase 5
(`server-recommended`), the branch's was Plan 00073 (sudo password). The same happened one
version later, at 1.12.0: this line's was Plan 00082 (`GITHUB_ACCOUNTS=none`), the branch's
was Plan 00074 (the legacy-grub fix).

Merging both required renumbering this line's post-1.10.0 versions so neither collision
survives — see 1.13.0–1.16.0 below, each carrying its real governing plan number (the
version bump was independent of history; the plan number is the actual identity). The
branch's 1.11.0 and 1.12.0 are kept as-is, since renumbering the smaller side of a
2-vs-4-version collision moves fewer entries.

## 1.16.0 — headless PATH gap for pipx-installed tools (Plan 00085)

`pipx`-installed tools land in `~/.local/bin`, which a fresh headless shell has not yet
exported onto `PATH`. Exported before any pipx-installed tool is used headlessly.

## 1.15.0 — headless no longer requires `NOPASSWD:ALL` (Plan 00084, porting Plan 00073)

Plan 00073 built `RUN_BASH_SUDO_PASSWORD[_FILE]` as a second, equally supported sudo
credential on the (at the time) 1.11.0 line that later became `plan-00066-ccy-ci-runner`.
Plan 00084 ports the same design onto this line (example-team Plan 00045) so it composes with
1.14.0's `RUN_BASH_GITHUB_ACCOUNTS=none`:

- Preflight **asserts** one of NOPASSWD:ALL or the password file and decides
  `HL_SUDO_OPTS` once (D1).
- `hl_sudo_askpass_start` writes a `0600` password file plus a `0700` `SUDO_ASKPASS`
  helper — the sudo twin of `hl_ssh_agent_start`, unlinked by the same EXIT trap (D4).
- `hl_sudo_probe_password` **proves** the password authenticates during preflight rather
  than mid-provision.
- Every privileged call site goes through `_sudo` (D2), byte-identical to bare `sudo`
  whenever `HL_SUDO_OPTS` is empty — i.e. on every pre-existing path.
- The two Ansible invocations gain a third branch using ansible-core's native
  `--become-password-file` (D3).

**Known limitation, stated rather than implied:** `sudo -k -n true` is a *weak* probe — a
command-scoped rule passes `true` and still fails `dnf` — and the password probe is exactly
as weak. `ALL`-scoped sudo remains the documented requirement for **both** credentials.

## 1.14.0 — `RUN_BASH_GITHUB_ACCOUNTS=none` in headless (Plan 00082)

Preflight now accepts `none`: skips the `GITHUB_TOKEN_FILE`/`GITHUB_SSH_PASSPHRASE_FILE`
requirement, and rejects it combined with `RUN_BASH_CONFIG_SOURCE` or
`RUN_BASH_RESTORE_PROJECTS=1` — both need a GitHub identity. The SSH keygen block, the
gh-install/auth/SSH-key-upload/known-hosts/self-clone block (now an HTTPS-only clone in the
empty branch), the "GitHub SSH Key Passphrase" vault-encrypt step, and the "Setting Up
GitHub Multi-Account Access" step all gain an explicit `HL_GITHUB_ACCOUNTS=none` branch that
skips GitHub/SSH setup entirely. `hl_write_localhost_yml` writes an explicit
`github_accounts: {}` (not an omitted key) so both `github_accounts_configured` and the
function's own idempotency re-run check read it correctly.

Revives the design `--help-run-headless` documented before it was deferred at 1.9.1 — the
two "latent server-profile playbook bugs" cited as blockers there were re-verified against
current files and are (1) already fixed (`play-lxc`'s `git@` clone) and (2) not reproducible
from current file state (`play-git-configure-and-tools.yml` installs `gh` unconditionally,
before `play-github-cli-multi.yml` runs, regardless of GitHub config). No change to the
GitHub-configured headless path or the interactive path. See
`CLAUDE/Plan/00082-run-bash-github-accounts-none/PLAN.md`.

## 1.13.0 — `server-recommended` optional-play bundle (Plan 00065 Phase 5)

`RUN_BASH_OPTIONAL_PLAYBOOKS` accepts the reserved keyword `server-recommended`, expanded
from the tracked manifest `playbooks/imports/optional/server-recommended.bundle` into its
listed plays before the existing per-token resolver runs. Composes with explicit tokens, and
the resolved token list is de-duplicated — a play named twice (via the bundle plus an
explicit token, or two explicit tokens) runs once. Unknown-token and failed-play handling
unchanged.

## 1.12.0 — the legacy-grub check gets four outcomes (Plan 00074)

The "Checking for Legacy Grub Configurations" step held two opposite defects.

- **It reported an absence it could not prove.** `grubby --info=ALL 2>/dev/null | grep -q …`
  turned a *failing* grubby into `✓ No legacy cgroup configuration found`: after the pipe,
  empty stdout and a genuine negative are indistinguishable, and `pipefail` does not
  separate them either (both are non-zero pipelines).
- **It reported a failure it had proven, and continued.** `error()` is `echo -e` and does not
  exit, so a verifiably-failed removal printed a message, printed manual instructions, and
  let the installer run on and exit `0`.

`check_legacy_grub_cgroup` now produces four distinct outcomes. Only a **non-zero** grubby
exit is fatal — exit 0 with no legacy args is still a valid negative answer, so boxes with
unusual boot entries are unaffected. Both failure states call the new `fatal`.

**New:** `fatal <step> <what> [debug]` — the both-modes abort (`hl_abort` when headless,
`error` + `exit 1` otherwise) that interactive code had never had. Its absence is *how* the
skip-and-warn above arose: by accident, not by choice.

Extracted to a top-level function so a stub `grubby` can drive all four states. Both defects
had survived because inline code inside `main()` could not be tested at all.

## 1.11.0 — headless no longer requires `NOPASSWD:ALL` (Plan 00073)

`RUN_BASH_SUDO_PASSWORD[_FILE]` becomes a second, equally supported sudo credential.

- Preflight **asserts** one of the two and decides `HL_SUDO_OPTS` once (D1).
- `hl_sudo_askpass_start` writes a `0600` password file plus a `0700` `SUDO_ASKPASS` helper —
  the sudo twin of `hl_ssh_agent_start`, unlinked by the same EXIT trap.
- `hl_sudo_probe_password` **proves** the password authenticates during preflight rather than
  mid-provision.
- Every privileged call site goes through `_sudo` (D2), byte-identical to bare `sudo`
  whenever `HL_SUDO_OPTS` is empty — i.e. on every pre-existing path.
- The two Ansible invocations gain a third branch using ansible-core's native
  `--become-password-file` (D3).

**Known limitation (D5), stated rather than implied:** `sudo -k -n true` is a *weak* probe — a
command-scoped rule passes `true` and still fails `dnf` — and the password probe is exactly as
weak. `ALL`-scoped sudo remains the documented requirement for **both** credentials.

## 1.10.0 — headless flows through the full body (Plan 00063)

Flips the honest-stop: a headless run now executes the whole installer rather than stopping
early. `gh-account-setup` receives `RUN_BASH_HEADLESS` and fails loud on any interactive `gh`
web/scope-refresh; the main playbook gets `RUN_BASH_PROVISIONING_PROFILE` passthrough plus a
D7 loud-fatal on failure; optional playbooks via `RUN_BASH_OPTIONAL_PLAYBOOKS`; project
restore via `RUN_BASH_RESTORE_PROJECTS`; reboot via `RUN_BASH_REBOOT`.

> End-to-end execution is **host-verified on a real server**. In a container this is
> `bash -n` + shellcheck + preflight acceptance only.

## 1.9.5 — `localhost.yml` assembly (Plan 00063)

`hl_write_localhost_yml` (idempotent keep, else `RUN_BASH_CONFIG_SOURCE` pull from the private
config repo, else fresh from `RUN_BASH_*` identity + `github_accounts`), `hl_pull_config_source`
(private-repo gate + loud 404), and `hl_reconcile_vault` (D6: provided-or-fail, verified against
encrypted values, **never** auto-generating over `!vault`). Headless branch for
`github_ssh_passphrase` reuses the resolved passphrase and vault-encrypts it. Interactive
config/vault blocks are wrapped under `if HEADLESS != true`.

## 1.9.4 — GitHub/SSH execution mechanics (Plan 00063)

`hl_ssh_agent_start` (ssh-agent + a transient `0700` `SSH_ASKPASS` reading a `0600` passphrase
file, V3.13), `hl_ssh_agent_stop` (killed after the last git op, V3.12), and the `hl_cleanup`
EXIT trap (unlink secret files + backstop agent kill, V3.11). Headless branches for keygen
(`-P` from the resolved passphrase, then agent load), hostname (`RUN_BASH_HOSTNAME` or leave
the default), and `gh` token auth (`gh auth login --with-token` from stdin, `git_protocol=ssh`).
All fail loud via `hl_abort`.

## 1.9.3 — the execution slice begins (Plan 00063)

Adds `hl_abort` (big loud banner, exit 1) for headless *execution* failures, and a headless
backstop at the top of every shared interactive prompt helper (`confirm`, `promptForValue`,
`promptChoice`, `promptSecretConfirmed`, `promptDefault`, `prompt_verified_vault_password`,
`prompt_github_accounts_yaml`) so a headless run that ever reaches a prompt fails loud instead
of hanging (fail-fast rule 11).

## 1.9.2 — the login SSH key stays passphrase-protected (Plan 00063)

`RUN_BASH_GITHUB_SSH_PASSPHRASE_FILE` becomes required in v1 (D6), mirroring the interactive
no-empty-passphrase rule, because headless loads the key non-interactively via
ssh-agent/`SSH_ASKPASS` (D5) and has no TTY to prompt from later.

## 1.9.1 — defer the GitHub-empty path (Plan 00063)

Headless v1 requires a single GitHub account plus a token file, and fails fast on
`RUN_BASH_GITHUB_ACCOUNTS=none`. Help text and acceptance aligned. The empty-GitHub path is
blocked by two latent server-profile playbook bugs, so failing fast beats provisioning a box
that would break at the playbook stage.

## 1.9.0 — headless preflight (Plan 00063)

`headless_preflight` validates and resolves all `RUN_BASH_*` input up front: non-root check,
NOPASSWD-sudo probe, required email/accounts, and secret `*_FILE` resolution with the V3.10
guardrails (file-precedence; fail fast on both-set, unreadable, or a literal on a cloud box;
warn on a literal elsewhere; unset literals before the first child process). Adds the
`set -u`-safe secret-file EXIT trap.

---

## See also

- [Headless / Unattended Provisioning](headless-provisioning.md) — the reference contract
- [Headless Server Install](headless-server-install.md) — the step-by-step walkthrough
- `./run.bash --help-run-headless` — the authoritative, always-current contract in the script
