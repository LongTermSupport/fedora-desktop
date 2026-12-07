# Plan 00270: questions for the owner

Each question carries the recommendation it was asked with. A decided one quotes the owner
and names the tasks that apply it. [PLAN.md](PLAN.md) keeps the one-line state of each.

- **Q1. Names.** Recommendation (superseded by the decision below): `ccy`, `teamchat` and
  `lts-go-kit`, all public, MIT like this
  repository. Not `go-kit`: that is the name of a well-known Go project. **DECIDED** (owner,
  2026-12-02, in the team's questions room): "lts-agentic as prefix so its consistently lts
  prefixed. use go-qa-ci", then, correcting the coordinator's first reading: "when i said use
  go-qa-ci - i mean INSTALL AND USE THE GO-QA-CI library - it is a QA and CI library that is
  first party. it is NOT somewhere to put random helpers". So every new repository installs
  and uses go-qa-ci for its QA and CI, and the shared leaves get their own repository.
  Created public and empty: `LongTermSupport/lts-agentic-ccy`,
  `LongTermSupport/lts-agentic-teamchat` and `LongTermSupport/lts-agentic-go-kit`. A go-qa-ci
  seat for the team is requested.
- **Q2. History. DECIDED** (owner, 2026-11-26): "defintely no force pushign history to
  fedora-desktop, I'm not even hugely attached to the history - some initial commit is fine.
  Make sure full hooks daemon setup is done for each repo with full planning etc and theh the
  first plan can have a handover doc that descreibe the history and confirms how to get
  history from fedora-desktop if required. fedora-desktop can then have a deletion commit
  once the carve-out is completed." No history split of any kind (neither `git filter-repo`
  nor `git subtree`). Applied in PLAN.md Tasks 2.2 to 2.6.
- **Q3. Shared gates** (bash limits, private names, push gate, branch hygiene, go-deps,
  toolchain). Recommendation: upstream them into go-qa-ci, which every repository already
  pins, rather than a fourth repository or a copy per repository. That recommendation was
  written before Q1, and collides with the owner's ruling there that go-qa-ci is a QA and CI
  library, "NOT somewhere to put random helpers": the gates are QA, but the plumbing they
  share (INVENTORY.md's qa table, last row) is not. **Settled by agents** (2026-12-04, an
  engineering trade-off; the owner may reverse it): each new repository copies the gates
  first, and the generic ones go upstream into go-qa-ci after, without the plumbing (PLAN.md
  Task 1.4).
- **Q4. The v1 bus** (`agentbus`, `bus`, `declare`, `marker`, `pingbus`, and `lightning`'s v1
  reads). **DECIDED** (owner, 2026-11-26): "The new repo is defintely only for v2 the new repo
  is absolutely clean". No v1 code, v1 parity test or v1 compatibility shim leaves this
  repository (PLAN.md Tasks 1.5 and 4.1). **Superseded in part** (owner, 2026-12-04, the
  fedora-desktop team's questions-room question Q44): "V1 should be FULLY REMOVED". v1 is
  removed from fedora-desktop too, by Plan 00282 (PLAN.md Phase 7).
- **Q5. How a host installs the Go commands.** Recommendation: the plays build them from the
  pinned module (from the proxy, `-mod=readonly`, `go.sum`-checked: the same
  `tasks/build-go-command.yml` route an external module takes today). The signed release
  binaries are what an LXC or another host installs. **Settled by agents** (2026-12-04; the
  owner may reverse it), against that recommendation: every host installs the signed release
  binaries, version and sha256 pinned in a reviewed fedora-desktop commit, so one artefact is
  built once and every host runs the same bytes (PLAN.md Task 3.3).
- **Q6. ccy's non-Go payload** (image sources, bash, plugins). Recommendation: a signed
  release tarball pinned by version and sha256 in the play, rather than a git submodule.
  **Settled by agents** (2026-12-04; the owner may reverse it) as recommended (PLAN.md Task
  4.2).
- **Q7. Who writes an LXC seat's network policy.** Recommendation: this repository's host-side
  LXC play, on the container's veth, because this host owns the policy. Not the other
  repository's provisioner, and never nftables inside the container. **DECIDED** (owner,
  2026-11-26): "yes new ocntainers are secure", approving the limits as proposed (PLAN.md
  Task 5.3).
- **Q8. teamchat inside ccy, or apart.** Recommendation: apart. The homeserver side has
  nothing to do with ccy, and the two release on different cadences. **DECIDED** (coordinator,
  2026-12-07, the recommended answer under the owner's standing rule; the owner created the two
  repositories apart).
- **Q9. Order of ccy and contained mode.** Recommendation: extract ccy first with no
  behaviour change (Phase 4), then build contained mode there (Phase 5). That way a fault
  points to one change. **DECIDED** (coordinator, 2026-12-07, the recommended answer under the
  owner's standing rule).
