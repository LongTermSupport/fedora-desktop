# Independent search, fourth technique: unattended-moved pin whose coupled partner is deployed by a non-allowlisted play

The third technique (change history, `2026-12-23-unattended-coupled-pin-split-search-3.md`)
found an instance the first two had missed: the teamchat module vendored into `src-go` and
compiled into the Lightning commands. Under clause 3.1 a further technique was owed. This file
records it.

**Technique: asking someone who knows the system.** Clause 3.1 names it: "asking someone who knows
the system is a third." It is independent of the three before it: it reads neither the tree's text
nor its history, and it does not invoke the detector in any configuration. The two seats that own
the systems a pin here couples to were asked which commands built in this repository depend on
a value their release pins:

- **the teamchat repository's seat**, which owns the teamchat release that
  `teamchat-release.pin` names;
- **the ccy repository's seat**, which owns the ccy release that `ccy-release.pin` names.

## Answers, in substance

- **The teamchat repository's seat:** no other command. The kit and the member binary come from
  the teamchat release itself, not from this repository's `src-go`.
- **The ccy repository's seat:** six commands in this repository's `src-go/cmd` are also shipped by
  the ccy release, and each one, built here, can fall out of step with the pinned release:
  agent-bus-lightning, teamchat-lightning, ccc, container-images, ccy-start-claude and
  pingbus-status-line.

## Each of the six, checked by reading the plays and the build tasks

| Command             | Built by a play here                                                                                                                                    | On the allowlist                   | Pinned value in it                                                                                     | Verdict                                                                                                                             |
| ------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------- | ---------------------------------- | ------------------------------------------------------------------------------------------------------ | ----------------------------------------------------------------------------------------------------------------------------------- |
| agent-bus-lightning | `play-agent-bus-element.yml`                                                                                                                            | no                                 | compiles the vendored teamchat module at the pins' version                                             | in class; caught by the widened rule (the `GOMOD` coupling, `b727ec690`)                                                            |
| teamchat-lightning  | `play-teamchat-element.yml`                                                                                                                             | no                                 | the same                                                                                               | in class; caught by the widened rule                                                                                                |
| ccc                 | `play-claude-code-consumer.yml`                                                                                                                         | no                                 | ldflag `-X main.RequiredVersion=` read at play time from the launcher in the pinned ccy release's tree | in class; caught through the play's read of `ccy-release.pin`, since the ldflag's value is in the release tarball, not the checkout |
| container-images    | `play-podman.yml:153`, `tasks/claude-yolo-image.yml:417` (the claude play) and `play-claude-code-consumer.yml`                                          | podman and consumer no, claude yes | none: no ldflags; it imports only go-kit, which no pin names                                           | outside the class                                                                                                                   |
| ccy-start-claude    | no play; the image's Dockerfile builder stage builds it at `CCY_SOURCE_COMMIT` (the ccy pin's `ccy_source_commit`) inside the claude play's image build | n/a                                | the source commit, from the ccy pin                                                                    | outside the class                                                                                                                   |
| pingbus-status-line | no play builds it (no reference under `playbooks/`, `tasks/` or `files/home/`)                                                                          | n/a                                | n/a                                                                                                    | outside the class                                                                                                                   |

**The clause 3.3 Part B sentence for each one outside the class, and how it was confirmed:**

- container-images: "No pinned value is compiled into it, so it drifts with this repository's
  source only, never with a pin." Confirmed by reading its build (no ldflags) and its imports
  (go-kit only).
- ccy-start-claude: "Its only builder is the image build of the allowlisted claude play, which runs
  whenever the pin moves, so there is no skip to report." Confirmed by reading the Dockerfile
  builder stage and the image task.
- pingbus-status-line: "Nothing in this repository deploys it, so nothing here can be skipped."
  Confirmed by a text search of `playbooks/`, `tasks/` and `files/home/` for the command's name.

## Saturation

Of the six, three are in the class, and each is caught by the rule as widened at `b727ec690`:
agent-bus-lightning and teamchat-lightning by the Go module coupling, ccc through its play's pin
read. That catch is the confirmation step, not part of the technique. The other three are
outside the class. The teamchat repository's seat named nothing more.

This technique turned up no in-class instance the rule now misses. Under clause 3.1 ("the search
is complete when the last technique added found nothing the earlier ones had missed") the search
is saturated with this fourth technique.
