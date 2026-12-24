# Plan 00299: tool version ranges

**Status**: In Progress (design reviewed; Phase 2 is built against test files; no host uses it before
Task 1.2 is done)
**Created**: 2026-12-23
**Owner**: dev
**Priority**: High

## Overview

Issue [#666](https://github.com/LongTermSupport/fedora-desktop/issues/666). A host should move to
the newest release of our own tools, inside a supported range, without a fedora-desktop release.
The owner: "we should be able to update tooling quickly and eaisly to the latest tag within
supported range - like composer in php", and "range with signed commits - what more do we need.
These are OUR repos".

Today each tool is pinned to one release with its sums written here by hand, so every tool release
needs a commit, a review and a landing in this repository. ccy alone made 12 releases (v0.1.61 to
v0.1.72) from 18 to 23 December.

The shape is Composer's: this repository holds the **range** and the **trusted key**; each host
holds a **lock**, the exact version and sums it installed. An update refreshes the lock and
installs from it.

## Goals

- A tool release inside its range reaches a host by one managed command, with no commit here.
- Only a release signed by a key this repository names is ever installed.
- Each host can say what it runs, and go back to the version before.

## Non-Goals

- Third-party pins (tuwunel, fzf and the rest of `vars/version-pins.yml`): they stay exact.
- The Claude Code version inside images: ccy's Plan 00035 owns that. Its managed update command
  is a different one, not yet built; it updates images, not ccy or teamchat.
- The v0.1.72 teamchat pin step, which goes ahead on today's pins.

## Design

1. **Range.** One data file, a row per tool: repository, range, signing key. `^0.1.72` means at
   least 0.1.72 and below 0.2.0. Leaving the range, or changing a key, is a deliberate change here.

2. **Lock.** Root-owned, on the host: per tool the version, the tagged commit, the sha256 of each
   asset, and the entry it replaced. Only the update command writes it. The plays read it where
   they read the pin today, so a play run never moves a version by itself. A new entry is
   **pending** until its probes pass; the one before it stays beside it as the **confirmed** entry.

3. **Trust.** For each candidate, the tag's signature and the signature on the release's
   `sha256sums.txt` are checked against the keys held here, then each asset against that file. The
   tag alone is not enough: a release's files can be replaced without touching its tag. This is
   no ceremony for a person: the sums come from the signed file, never from a hand copy.

   - **The signed sums carry the trust.** The **release key** signs them: it belongs to the tool's
     own repository and signs nothing else. The **tag key** signs the tag: today it is the key that
     also signs commits, so its check is one of consistency and never a root of trust.
   - **The signed files must name the version and the source commit.** The version must equal the
     tag and the version `update` chose; the commit must be the one the tag points at. Without
     the version, an older release's files, still validly signed, would pass under a newer tag.
     A release that lacks either is refused.
   - **The roles never cross.** Each key is in its own `allowed_signers` list with the one namespace
     it may sign: `file` for the sums, `git` for the tag. Sums signed by the tag key are refused,
     and so is a tag signed by the release key.
   - **A version already in the lock never changes its sums.** The same version with other sums,
     even validly signed, is refused and reported.
   - Each file is downloaded once, and the copy that was verified is the copy installed.
   - The check runs on the host against the keys held here. GitHub's "verified" badge is never the
     evidence.
   - To rotate a key, the new one is added beside the old here, then the old is removed. Removing a
     key also revokes it: the next `update` refuses it, and `status` is red on a host whose lock
     was verified with it.
   - The release key's private half is a CI secret, and pushing a version tag is what makes CI sign.
     So the release workflow itself checks, before it signs, that the tagged commit is on `main`
     and that the tag key signed the tag. Task 1.2 settles who may create those tags, and who holds
     the private half of each key and where.
   - The lock records the id of the key each release was verified with. A first lock made from
     today's pin was not verified by signature: it records `legacy-pin`, which `status` shows
     until the first update replaces it.

4. **Update.** One Go command: `check`, `update`, `status`, `rollback`. `update` takes the newest
   allowed version that verifies, writes it to the lock as pending, runs the plays that own the
   tool on it, and confirms it.

   - **Bad releases.** A range row has an `except` list of versions. `update` never goes below the
     lock, except when the locked version itself is on that list: then it takes the newest allowed
     one, older or not. A bad release already installed is the one case that still needs a commit
     here, by design; a host can hold a version back for itself meanwhile.
   - **Probe.** After the plays, each tool is asked for its version and its self-check. The entry
     is confirmed only when every probe passes.
   - **Rollback.** A failed play or probe drops the pending entry and runs the plays again on the
     confirmed one. If that run fails too, the command says so and exits non-zero, naming both
     versions.
   - **A run cut short** (a power cut, a killed command) leaves a pending entry. `status` shows it,
     and `update` or `rollback` resolves it.
   - **One at a time.** `update` and the unattended self-update take the existing play lock. The
     self-update installs only the confirmed entry, never a pending one, and never refreshes the
     lock.
   - `status` shows the installed version beside the locked one. With no network the host stays as
     it is.

5. **ccy and teamchat move together.** A ccy release names the teamchat its image carries. The
   host installs that same teamchat, read from the verified ccy release, so the two cannot split
   (the class of issue #763). The teamchat files are still checked against teamchat's own signed
   sums. A teamchat fix then needs a ccy release, but none here. teamchat's own row keeps a range
   as a sanity bound: `update` fails by name when ccy names a teamchat outside it.

   - On a host that has both, teamchat never changes without ccy. A host with teamchat alone
     updates it in its own range.
   - `update` also fails when ccy names a teamchat older than the locked one. The way down is an
     `except` list: teamchat's own, or ccy's when ccy itself steps down.
   - A rollback of the pair holds back only the ccy version it left. If teamchat was the cause, the
     next ccy may name the same one again: bar it with `except` here, or on one host with `hold`,
     which takes any tool.

6. **What replaces today's checks.**

   | Today                                                    | With ranges                                                                           |
   | -------------------------------------------------------- | ------------------------------------------------------------------------------------- |
   | sums typed into two `.pin` files                         | dropped: the lock takes them from the signed file                                     |
   | pin-floor test (specified, not landed)                   | kept, aimed at the range: its lower bound is never below the floor the code needs     |
   | `ccy-release-drift`, teamchat half                       | replaced by a test that the lock's teamchat is the one the verified ccy release names |
   | `ccy-release-drift`, container half                      | goes when the in-tree launcher copy is deleted (Plan 00270)                           |
   | ccy's libs, renamed commands and image Go listed here    | read from a manifest in the ccy release (a ccy change)                                |
   | `src-go`'s teamchat module held equal to the pin         | held inside the range: this narrows a check, so it needs the owner's yes by name      |
   | the unattended self-update finds plays from a git change | a lock change counts as a change too, and coupled skips are still reported            |

   A lock can fall below the range when the lower bound is raised. `status` is then red on that
   host, and `update` fixes it. Before teamchat's next message format is switched on, the team's
   coordinator reads `status` for every host and confirms that each is at or above the floor.

7. **Not on hosts.** go-qa-ci, the kit and actions-qa-ci are build dependencies. `go.mod` with
   `go.sum`, and the workflows' commit pins, are already a range-free lock that Go and GitHub
   require. They stay exact; a scheduled job proposes the bump.

## Settled in the review

- **R1**: teamchat follows ccy's releases (point 5). The other way, the image taking the host's
  locked teamchat at start, needs an image change and is left out.
- **R2**: CI runs some commands of the ccy release. A scheduled canary run takes the newest in
  range and names that release when it fails. The gate on a change uses the last version the
  canary passed, so a new release never turns an unrelated change red.
- **R3**: a host updates only when the command is run (a person, the host agent or `meta-deploy`).
  A timer comes only after Task 3.1 has passed on two hosts. ccy's Plan 00035 plans a second
  managed command, for images; this one runs first.

## Tasks

### Phase 1: agree the design

- [x] ✅ **Task 1.1**: Independent review of this plan by the QA seat, with R1 to R3 settled.
- [ ] 🔄 **Task 1.2**: What the two repositories must provide. Read from their releases and
  workflows: every release has signed sums, the newest tags are signed, and each tool has its own
  release key (point 3). Both repositories agreed to the first two parts on 2026-12-23; the source
  commit was added after that. Phase 2 is built against test files in these forms. No host is
  switched to ranges (Phase 3) before what is open here is done:
  - teamchat: each release has a file `teamchat-<tag>.version`, listed in the signed sums, holding
    the tag, the source commit and, on a third line, the source tree's id (the plays name the
    installed programs by it). Not released yet.
  - ccy (its issue 282): each release has a JSON manifest, listed in the signed sums and generated
    from one source: `schema` (1), `version`, `commit`, `teamchat`, `container`, `go`, `libs` (paths
    from the tarball's root) and `commands` (asset, installed name, and whether it goes on the PATH
    or in a library directory). Not released yet.
  - Both release workflows check, before they sign, that the tagged commit is on `main` (they do
    today) and that the tag key signed the tag (open).
  - teamchat's gates that read the pin-floor record move to the range's lower bound and each host's
    `status`, once this plan names the command.
  - The owner's steps, open: a rule in both repositories on who may create version tags, and in ccy
    a `release` environment limited to version tags that holds the key, as teamchat's workflow has
    it. The environment and its secret come before ccy's workflow change, or a release cannot sign.
    The owner also names the public key that signs tags, and who holds its private half and where.

### Phase 2: build, test first

Known state until Plan 00254 Task 7.1 lands: ccy v0.1.73 opens a team that names no client in
Lightning, while this repository's play writes only the Element launcher for it. "Open the team" can
then point at a launcher that was never written. A team with `client:` set is not affected.

- [x] ✅ **Task 2.1**: The range file and the resolver: range rules, draft and pre-release refused,
  bad or missing signature refused, an unknown key refused, sums signed by the tag key refused, a tag
  signed by the release key refused, a version or commit that is missing or does not match refused,
  replaced asset refused, the locked version with other sums refused, older than the lock refused
  unless the locked version is on `except`.
- [ ] 🔄 **Task 2.2**: The command: the lock with its key id, the probe, `status`, hold and
  `rollback`, and the reader of GitHub's releases. Built: `scripts/tool-versions.bash`
  (`src-go/internal/toolrange`), its play runs and probes; tested against fake programs only, never
  run on a host. It refuses to run until `vars/tool-ranges.yml` exists, which waits for Task 1.2's
  keys. The command also releases a hold; a hold never lapses by itself. Open: a host with
  `podfreeze` or `lxcfreeze` gets them from their own plays, which an update of ccy does not run.
  From the review of Task 2.1:
  - `status` is red when the lock's key is no longer listed or the locked release no longer
    verifies, and says so when the lock is above the range.
  - A locked release that no longer verifies: `update` takes nothing older, exits non-zero naming
    it, and leaves the installed tool alone.
  - A newer release that was refused is printed as a warning, also when an older one is installed.
  - `ssh-keygen` failing for another reason than a signature that does not verify is an error,
    not a refusal.
  - The reader follows every page of the release list, takes the signed bytes of a tag exactly as
    git signed them (a fixture made by `git tag -s` proves it), and refuses a lightweight tag.
- [ ] 🔄 **Task 2.3**: The plays and `tasks/` files read the lock, behind one switch,
  `tool_ranges_enabled` in `vars/tool-ranges.yml`: off while it is `false` or that file does not
  exist, as today. Off, every play reads today's pins and makes no lock; tests cover both states.
  It is turned on only when Task 1.2 is done and the owner has said yes. Then a host with no lock
  gets its first one from today's pin, if the installed files are the pinned ones, so the
  change-over moves no version. Built; open is the review, and CI on the landing.
  - The plays name the pin in `lookup('tool_release', …)`, so what finds a play's inputs still
    sees it. The reader is an input of those plays too.
  - Only an update's own play run reads a pending entry.
- [ ] ⬜ **Task 2.4**: The self-update and the table's checks. A check on today's pins stays while the
  switch can be off. Dropping a check under `qa/` loosens a
  rule, so each one goes to the owner by name before it is removed. The pin-floor test reads the two
  `.pin` files, so it is pointed at the range's lower bound here, before Task 3.2 deletes them.

### Phase 3: prove and switch

- [ ] ⬜ **Task 3.1**: Acceptance on two hosts: an update inside the range, a refused bad signature,
  a failed play and a failed probe that each put the old version back, a run on the old lock that
  fails too and is reported, the command killed after the lock write and then resolved, and a
  rollback.
- [ ] ⬜ **Task 3.2**: Delete the switch and the `.pin` files of ccy and teamchat. From then on a host with no lock
  gets a full, verified install of the newest allowed version. Update `CLAUDE.md`,
  `src-go/CLAUDE.md` and the user docs; the `qa-reviewer` agent as the last step.

## Success Criteria

- [ ] A ccy or teamchat release inside the range reaches a host with no commit in this repository.
- [ ] Tests prove that an unsigned, wrongly signed or altered release is refused.
- [ ] `status` names each tool's version, and `rollback` returns to the one before.
- [ ] A host whose lock is below the range's lower bound is red in `status`.

## Delivery & Milestones

- None yet.
