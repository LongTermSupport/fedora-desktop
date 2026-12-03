# Agent team bus v2: a docker or VM member

How a Claude Code session inside a docker container or a VM guest joins a v2 team. There is no
play, launcher or installer for it: the pieces below are the ones that exist, joined by hand.
Not run end to end on a real container or guest; the first one to do it should correct this page.

## What a team gives such a member

The handle's type is `docker` or `vm` (`<repo>+<site>.docker.<n>`), the session runs as
`--kind other`, and the credential is a password seat. Nothing places it for you; the
reference is [agent-bus-cross-network.md](agent-bus-cross-network.md) (networks, TLS, how a
seat reaches another machine), and the verbs are in `teamchat help`.

## Steps

1. **The guest.** `teamchat` on `PATH` and the member kit (the plugin and its two skills)
   from the same image source as the host's. `gh` installed and logged in to github.com as
   the agent user: a reference is checked at the forge with that login, so without it the seat cannot check one.

2. **The network.** The guest reaches the team's URL. The team's declared `networks` must list
   the container bridge's or guest's subnet, as in the cross-network page.

3. **Issue the seat**, on the homeserver's host, with the type as the kind:

   ```
   sudo teamchat-admin member add --team <team> --prefix <repo>+<site>.docker --seat next --kind docker --credential password | [ssh <route>] teamchat seat place-issued --checkout <dir>
   ```

   `vm` likewise. The document holds a password: pipe it, never save it. `place-issued` runs in
   the guest for the checkout the agent works in, and writes the seat into the guest's pool
   (mode 0600).

4. **Run a verb or a session** as the agent user: `teamchat run --kind other ...` (`--plain`
   for a script that sends and reads, `--claude` for a Claude Code session). Whether a pool
   seat is taken into a `--claude` session on `other` is unproven; use `--plain` until a run
   shows it.

## Rules that still hold

A guest member does not hold a human's Matrix session. Its messages and reports follow the
same rules as any seat; the member skill carries them. Agent-facing depth:
[CLAUDE/Plan/00209-agent-bus-v2-in-go/DESIGN-v2-B-member.md](../CLAUDE/Plan/00209-agent-bus-v2-in-go/DESIGN-v2-B-member.md).
