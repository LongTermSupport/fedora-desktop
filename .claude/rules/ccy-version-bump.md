---
paths:
  - "files/var/local/claude-yolo/**"
  - "helpers/ssh_agent_filter/**"
---

# You are editing CCY — the version bump is MANDATORY

**This tree is no longer deployed:** hosts install ccy from the pinned lts-agentic-ccy release (`files/usr/local/share/ccy/ccy-release.pin`), so an edit here (`helpers/ssh_agent_filter/` included: the release ships its own copy) reaches no host. Make ccy changes in lts-agentic-ccy and move the pin; the gates below still judge this tree until it is deleted. The one part of the checkout's ccy trees still installed is `files/opt/claude-yolo/optional/agent-bus/`, by `agent-bus-install` (`play-agent-bus.yml`), until Plan 00282 removes the old agent bus ([ContainerRules.md](../../CLAUDE/ContainerRules.md#ccy-version-bump-requirement)).

Any code change to the launcher, its `lib/`, or ccy's one-key agent (`helpers/ssh_agent_filter/`, deployed into `lib/`) requires bumping `CCY_VERSION` in the same commit; a change to anything the image is built from (the Dockerfile, a file it copies, or the `src-go/` code its builder stage compiles) bumps the container version too. A pre-commit hook rejects the commit without it. If the project path is `/workspace/` you are inside CCY: edit and commit only, never run a playbook.

- [CLAUDE/ContainerRules.md](../../CLAUDE/ContainerRules.md) — what to bump and where, semantic versioning, the container boundary, the four layers to check before adding a mechanism, and why the ctrl+z patch must not return
- [CLAUDE/QA.md](../../CLAUDE/QA.md) — `./scripts/qa-changed.bash` before each commit, GitHub CI's `qa-all.bash` before a protected branch moves
