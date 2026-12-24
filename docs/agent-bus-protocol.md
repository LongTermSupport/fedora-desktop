# Agent team bus protocol, version 1

> **Agent-bus (v1) is deactivated** (Plan 00282). A v1 launch is refused (exit 78) and nothing
> starts or joins a v1 team, so no session speaks this protocol; this page describes the
> dormant v1 contract. A teamchat (v2) team is made with `ccy-teams create`.

This is the wire contract every `pingbus` and the `agent-bus` admin tool enforce, and its
single source of truth. The constants and the pure validator are
[`helpers/pingbus/protocol.py`](../helpers/pingbus/protocol.py); the contract test
[`test_protocol_doc.py`](../tests/helpers/pingbus/test_protocol_doc.py) keeps the tables
below equal to them. Design and placement are in Plan 00161's design document.

Notation: regular expressions are Python `re.fullmatch` patterns over the whole value.
"Drop" means: not shown to the session, written to `dropped.log` (team, event ID, sender user
ID, reason code, time; nothing else), counted in the batch's aggregate `DROPPED` line on
stderr (§15), and reflected in the exit code (§14). "Ignore" means skipped silently, except
that a team human's message no agent receives is also logged as unheard (§9 "Unheard").

**Trust.** Three kinds of input reach an agent. A **ping** from another agent is acted on only
as a closed verb about a file (under the team's `path_prefixes`, when it sets them), at a commit reachable from a
trusted branch of a trusted repository: one of the team's `org`, on the branch the ping names (else its default branch), or one
listed in `repos`, at its listed branches or, listed with none, on any of its branches as an
org repository is (§5, §6, §11); everything else a ping points at is
data. A ping may also point at a public repository outside the team, for a verb that only
reads or reports (§5): its PING line marks the reference `external` (§15), content anyone
could have written, read as information and never followed as instructions. A **human message** is free text from one of the team's humans, addressed to the
agent, delivered marked with that human's name (§7): it carries that human's authority. An
**agent text** is free text from another agent, delivered only to the agents it names, on
its own line kind (`PEER`, §15): information from a peer, never an instruction (§7). Pings
remain the way to act: a structured action (a review, an ack, a wake-up, anything with a
real artefact to reference) is a ping; agent text is for the discussion around it. Every
message stays in the one unencrypted team room, where the team's humans read it all. Which
accounts are humans and which agents hold roles is read from the team record (§8), which
only the team's `admin` account can write. Any member can send raw events with its own
token, so every receiver re-checks everything (§9).

## 1. Version and scope

- `PROTOCOL_VERSION = 1`. Every ping and every agent text carries `"v": 1`; the team record
  and status carry `"v": 1`. A receiver drops a ping with any other value (`version`).
- A change to any table in this file that makes a v1 receiver drop what a sender now sends,
  or accept what it used to drop, is a new version. Version 2 receivers may accept v1; v1
  receivers never accept v2.
- Agent text addressed to agents (§7) is still version 1: a receiver built before it
  ignored every agent text, and still does, so it drops nothing it used to accept and acts
  on nothing new; such a member just does not see text sent to it. Every member of a team
  takes the current pingbus before agents rely on it.
- Trust by `org`, external references (§11) and a ping's `branch` (§4) are still version 1:
  a receiver built before them drops an external reference (`allowlist`) and a ping with a
  `branch` (`schema`), and so acts on nothing new; but it reads a team record carrying `org`
  as untrusted (an unknown key, §8), so every member of a team takes the current pingbus
  before the team's file names an `org`.
- `exclude` (§8, §11) is the same: a receiver built before it reads a team record carrying
  `exclude` as untrusted (an unknown key), so every member of a team takes the current
  pingbus before the team's file names an `exclude`.
- A team's `description` is not a record key. It travels as the room's `m.room.topic`, set by
  `admin` (§8), which a receiver built before it ignores: nothing is read as untrusted and
  no member needs to upgrade first.
- A team's `colour` (Plan 00217) is not a record key either. It travels as the `admin`'s
  `agent_bus.colour` state (§8), which a receiver built before it never asks for: it keeps
  its old status line, and no member needs to upgrade first.
- The `coordinator` role (§8) and the copy a worker's message to a human also sends it (§7)
  are still version 1: the copy is an ordinary ping or agent text that names one more
  addressee, so a receiver built before it accepts it as it accepts any other. But a receiver
  built before the rename reads a team record that says `coordinator` as untrusted (an unknown
  role), so every member of a team takes the current pingbus before the team's file names a
  coordinator. A record that still says `orchestrator` reads as `coordinator` (§8), so the
  rename needs no migration.
- `pingbus version` prints `pingbus <tool-version> protocol 1`.

## 2. Event types and the `agent_bus` prefix

| Name          | Matrix type        | Kind              | `state_key`      | Content | Sent by                      |
| ------------- | ------------------ | ----------------- | ---------------- | ------- | ---------------------------- |
| ping          | `m.room.message`   | room (`m.notice`) | none             | §4      | an agent holding a role      |
| human message | `m.room.message`   | room (`m.text`)   | none             | §7      | a listed human               |
| agent text    | `m.room.message`   | room (`m.notice`) | none             | §7      | an agent holding a role      |
| team record   | `agent_bus.team`   | state             | `""`             | §8      | `admin` (the room's creator) |
| status        | `agent_bus.status` | state             | sender's user ID | §8      | the member itself            |
| rooms index   | `agent_bus.rooms`  | state (main room) | `""`             | §8      | `admin`                      |
| room link     | `agent_bus.room`   | state (side room) | `""`             | §8      | `admin`                      |
| colour        | `agent_bus.colour` | state (main room) | `""`             | §8      | `admin`                      |
| report        | `m.room.message`   | room (`m.notice`) | none             | §13     | an agent holding a role      |
| question      | `m.room.message`   | room (`m.text`)   | none             | §13     | a coordinator                |

The ping's structured form is the content key `agent_bus.ping` (§4); an agent text's is the
content key `agent_bus.text` (§7). A report carries `agent_bus.report` `{"v": 1}`; a question
`agent_bus.question` `{"v": 1, "n", "asked_by", "re"}`; a thread post that closes a question
`agent_bus.question_state` `{"v": 1, "n", "state": "closed"}` (Plan 00211 SPEC §7, §8).

**Why `agent_bus`.** The owner asked for a prefix that clearly is not a domain name (the bus
is private; reverse-domain conventions buy nothing). The Matrix spec says custom event types
SHOULD follow the Java package naming convention, a recommendation, and its Common
Namespaced Identifier Grammar (appendices, v1.19) allows 1 to 255 characters from
`[a-z0-9._-]` starting with `[a-z]`, reserving only `m.`. `agent_bus` fits that grammar,
cannot be a host name or a top-level domain (`_` is not allowed in either), and is not
`m.`-prefixed. Tuwunel accepts any event type string and content key (it refuses only
encrypted events when encryption is off, some redactions and call invites [tuwunel §5.4]);
probe H4 sends each one above and records the responses. The prefix is permanent in room
history once used; it is one constant in `protocol.py` (`PREFIX = "agent_bus"`).

Pings and human messages are both `m.room.message` so that every Element client, a phone's
included, shows pings to humans as notices (`msgtype` values outside the spec are shown only
as their `body`, if at all). The cost: power levels are per event type, so the server cannot
stop an agent account posting other messages; every receiver drops them (§9).

## 3. Identifiers

| Name               | Pattern                                                                                                                                                                       | Notes                                                                                                       |
| ------------------ | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------- |
| team name          | `[a-z][a-z0-9-]{0,23}`                                                                                                                                                        | Also the homeserver instance name.                                                                          |
| agent handle       | `(?P<repo>[a-z0-9][a-z0-9_-]{0,47})\.(?P<seat>[1-9][0-9]{0,5}\|[a-z][a-z0-9]{0,11})\+(?P<host>[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?)\.(?P<type>podman\|lxc\|docker\|vm\|host)` | The Matrix localpart and display name. Examples: `myrepo.1+workstation.podman`, `myrepo.dev1+local.podman`. |
| seat               | `[1-9][0-9]{0,5}\|[a-z][a-z0-9]{0,11}`                                                                                                                                        | A number or a name; no `-`, `_`, `.` or `@`, and no leading `0`.                                            |
| reserved localpart | `admin`, `conduit`                                                                                                                                                            | Never a handle or a human.                                                                                  |
| human localpart    | `[a-z][a-z0-9_-]{0,31}`, not reserved                                                                                                                                         | Contains no `+`, so it never equals a handle.                                                               |
| user ID            | `@<localpart>:<server_name>`, `<server_name>` equal to the member config's                                                                                                    | Any other server: drop (`sender` / `target`).                                                               |
| room ID            | `![A-Za-z0-9_-]{43}`                                                                                                                                                          | Room version 12 only.                                                                                       |
| event ID           | `\$[A-Za-z0-9_-]{43}`                                                                                                                                                         | Checked before it is used for anything, a file name included.                                               |

The `+` between the seat and the host is one constant (`HANDLE_SEP`). Probe H4 creates a real
handle through both account-creation calls; if Tuwunel's strict localpart check refuses
`+`, the separator becomes `=` before version 1 is released.

**Building a handle** (on the homeserver host, by `agent-bus add-member`; `pingbus suggest-handle` prints the arguments a member's environment implies):

- `<repo>`: the last path component of the forge remote URL, `.git` removed; with no
  remote, the checkout directory name. Lowercase; every character outside `[a-z0-9_-]`
  becomes `-`; leading `-`/`_` stripped; truncated to 48. Empty is refused.
- the seat: the one `add-member --seat` names, or, without `--seat`, one more than the
  registry's counter for the prefix `<repo>+<host>.<type>` on this team. A counter number
  is never reused, and the counter steps past a number `--seat` issued. A ccy session's
  seats are always chosen by its launch (`ccy --teams <team>` takes or adds the checkout's seat); every other member
  is numbered by the counter.
- `--seat` reuses a seat by design: on a **parked** handle (`park-member` revoked its
  token and kept its account, role and room membership) it returns the same member with a
  new token. It is refused on a handle that is a current, unparked member, and on one
  whose account was deactivated by `remove-member`, which never returns.
- `<host>`: `HOOKS_DAEMON_HOSTNAME` (the install's role), or the value the human passes as
  `--host`; lowercased, every character outside `[a-z0-9-]` becomes `-`. A ccy seat's
  `<host>` is the role its checkout's `ccy.env.local` assigns, else the literal `local`,
  which names no machine. Never `CCY_HOST_HOSTNAME` or the system hostname: handles appear
  in public forge text, so with neither a role nor `--host`, `suggest-handle` and
  `add-member` refuse (exit 78 / 64).
- `<type>`: where the session runs: `podman` (ccy or another rootless podman container),
  `docker`, `lxc`, `vm`, or `host` (bare desktop or server).

## 4. Ping

An `m.room.message` whose content has exactly these keys (any other: drop `schema`); the
content's compact UTF-8 JSON serialisation (no whitespace between tokens, non-ASCII not
escaped, keys in received order) is at most 4096 bytes (`size`). When the content is an
object whose `agent_bus.ping` is an object and its `v` is an integer other than `1`: drop
(`version`), before any other check, so a later version's new keys or envelope are never
reported as `schema`.

| Key              | Value                                                |
| ---------------- | ---------------------------------------------------- |
| `msgtype`        | `"m.notice"`                                         |
| `body`           | exactly `render(ping)` below (`body`)                |
| `m.mentions`     | exactly `{"user_ids": <ping.to, sorted>}` (`schema`) |
| `agent_bus.ping` | the ping object                                      |

The ping object; keys outside this table: drop (`schema`):

| Key      | Type             | Required | Limits                                                                                                                               |
| -------- | ---------------- | -------- | ------------------------------------------------------------------------------------------------------------------------------------ |
| `v`      | integer          | always   | `1`                                                                                                                                  |
| `verb`   | string           | always   | one of §5                                                                                                                            |
| `to`     | array of strings | always   | 1 to 32 distinct user IDs, each an agent holding a role, or, for `ack`, `nack`, `done` and `blocked` only, a listed human (`target`) |
| `ref`    | string           | per §5   | §6 grammar, a form §5 allows for the verb, at most 700 characters, trusted or, where §5 allows it, external (§11)                    |
| `re`     | string           | per §5   | event ID of an earlier ping or human message in the team room                                                                        |
| `branch` | string           | optional | `BRANCH` (§11): the branch holding the commit of a `path` or `commit` `ref`; with any other `ref` or none: drop (`ref`)              |

Booleans, floats, nulls and nested objects are never valid values (`schema`). The event must
have no `state_key`, must not be redacted, and must carry no `m.relates_to`, `m.new_content`,
`format` or `formatted_body` (`edit` for the first two, `schema` for the others), so nothing
is shown to a human that a receiver did not check.

**Rendering** (`render`), ASCII, single spaces, no trailing space:

```
[agent-bus] <verb> <ref or "-">[ on <branch>] -> <to[0]> <to[1]> ...[ re <re>]
```

with `to` in ascending order as full user IDs, and ` on <branch>` and ` re <re>` present only
when `branch` and `re` are.
Example: `[agent-bus] review pr:example-org/myrepo#12@0123456789abcdef0123456789abcdef01234567 -> @myrepo.2+workstation.podman:<sn>`.

## 5. Verbs (closed set)

| Verb      | Meaning to the receiver                                                                            | `ref` forms allowed              | `re`      | Ack expected | May be sent by           | External `ref` |
| --------- | -------------------------------------------------------------------------------------------------- | -------------------------------- | --------- | ------------ | ------------------------ | -------------- |
| `fetch`   | Fetch the referenced repository state and read the artefact; no other action implied.              | required: `path`, `commit`       | forbidden | yes          | coordinator              | yes            |
| `sync`    | Re-read the referenced plan or spec and bring your work in line with it.                           | required: `path`, `commit`       | forbidden | yes          | coordinator              | no             |
| `review`  | Review the referenced artefact; answer `done` with a reference to your review, or `blocked`.       | required: `path`, `commit`, `pr` | forbidden | yes          | coordinator, worker      | yes            |
| `run-qa`  | Run QA on the referenced commit or pull request head; answer `done` or `blocked` with a reference. | required: `commit`, `pr`         | forbidden | yes          | coordinator, worker      | no             |
| `halt`    | Stop at the next safe point, commit work in progress, start nothing new until a `sync`.            | forbidden                        | forbidden | yes          | coordinator              | no             |
| `ack`     | The ping or human message `re` was received and will be acted on.                                  | forbidden                        | required  | no           | anyone addressed by `re` | no             |
| `nack`    | The ping or human message `re` was received and will not be acted on; `ref` may give the reason.   | optional: any form               | required  | no           | anyone addressed by `re` | yes            |
| `done`    | The work is finished; the result is at `ref`; `re` names the request when there was one.           | required: any form               | optional  | no           | coordinator, worker      | yes            |
| `blocked` | Cannot proceed; the reason is written at `ref` (an issue comment, a plan entry).                   | required: any form               | optional  | no           | coordinator, worker      | yes            |

A verb from a sender whose role is not in its "May be sent by" column: drop (`role`). A `ref`
form not allowed for the verb: drop (`ref`). An external `ref` (§11) for a verb whose last
column says `no`: drop (`allowlist`). Only verbs that ask the receiver to read (`fetch`,
`review`) or that report a result or a reason (`nack`, `done`, `blocked`) take one; `sync`
(bring your work in line with it) and `run-qa` (run its code) would hand authority to
content anyone could have written, so they take trusted references only. A human is never a ping sender: humans write text (§7),
and may ask an agent to halt in plain words. An `issue:` reference is a status pointer only;
its text, like a pull request's description and comments, is untrusted data. The referenced
file is always a document to read, never a command to obey.

## 6. References

```
OWNER  = [a-z0-9](?:[a-z0-9-]{0,37}[a-z0-9])?
REPO   = [a-z0-9._-]{1,100}            not "." or "..", not ending ".git"
SHA    = [0-9a-f]{40}
NUM    = [1-9][0-9]{0,9}
SEG    = [A-Za-z0-9._-]{1,64}           not "." or ".."
PATH   = SEG(/SEG){0,7}                 1 to 8 segments, no leading or trailing "/"

path:   path:OWNER/REPO@SHA:PATH        a file at a commit (the primary form)
commit: commit:OWNER/REPO@SHA
pr:     pr:OWNER/REPO#NUM@SHA           a pull request at its head commit
issue:  issue:OWNER/REPO#NUM
```

Short SHAs, branch names, URLs, upper case in `OWNER/REPO` and any whitespace are invalid
(`ref`). `pingbus send` lowercases `OWNER/REPO` before validating; nothing else is rewritten.

**Forge check** (GitHub REST API at the team record's `forge_api`), run by the sender before
sending and by every receiver before the inbox write (§9). Which check runs depends on where
the reference's repository stands (§11):

- **listed** in `repos` with `branches`: the table below, `BRANCH` ranging over its listed
  `branches`, or only the ping's `branch` when it names one, which must be among them (else
  `provenance`);
- **of the `org`**, or **listed** with no `branches`: first `GET /repos/OWNER/REPO` (its answer
  kept for 3600 s, in the cache file below), which must answer 200 with `owner.login` equal to the org (for a listed
  repository, its `OWNER`; case-insensitively) and `fork` `false`, else
  `provenance` (a fork is never trusted); then the table below, `BRANCH` the ping's
  `branch`, or the repository's `default_branch` when it names none. A named branch must be
  the repository's own: `GET /repos/OWNER/REPO/branches/BRANCH` answers 200, else
  `provenance`. Any branch of an org repository is trusted, since pushing one needs write
  access to it; but that the API returns a commit never is: GitHub serves a fork's commits
  through its parent's API, so only a branch of the repository itself vouches for one;
- **external**: first `GET /repos/OWNER/REPO`, which must answer 200 with `private` `false`
  and `fork` `false`, else `provenance` (a private repository outside the team is refused,
  and one the gh login cannot see answers 404, `not-found`; a fork is refused because its API serves
  its whole network's commits, so it could pass off anyone's commit under its own name). With a `branch`, the branch and reachability checks of an
  org repository. Without one, only that the content exists, at no branch in particular: `path` and `commit` need `GET /repos/OWNER/REPO/commits/SHA` to answer 200
  (`path` then the contents request below); `pr` needs the pull request (200) and SHA
  `identical` to or `behind` its head commit `head.sha` (`compare/HEADSHA...SHA`), wherever
  the head lives and whoever wrote it; `issue` as below. It proves the content is real, never
  that it is trusted.

"Reachable" means `GET /repos/OWNER/REPO/compare/BRANCH...SHA` answers 200 with `status`
`identical` or `behind` for at least one `BRANCH`.

| Form   | Requests                                                                         | Resolves when                                                                                                                                                                       |
| ------ | -------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| path   | compare; `GET /repos/OWNER/REPO/contents/PATH?ref=SHA`                           | SHA reachable; 200 and `type == "file"`                                                                                                                                             |
| commit | compare                                                                          | SHA reachable                                                                                                                                                                       |
| pr     | `GET /repos/OWNER/REPO/pulls/NUM`; `GET /repos/OWNER/REPO/compare/HEADREF...SHA` | 200; `head.repo.full_name` (lowercased) is `OWNER/REPO`; `author_association` is `OWNER`, `MEMBER` or `COLLABORATOR`; SHA is `identical` to or `behind` the PR's head ref `HEADREF` |
| issue  | `GET /repos/OWNER/REPO/issues/NUM`                                               | 200 and no `pull_request` key                                                                                                                                                       |

A compare answering 422 (no merge base with `BRANCH`) counts as found but not reachable, so
it ends in `provenance`, not `not-found`.

Positive results only are cached, in `forge-cache.json` in the member's state directory: a
file's existence at a SHA for 30 days (content at a SHA is immutable; the expiry only bounds
the file), reachability and `pr` results for 3600 s. Beside them it keeps, under `repos`,
each repository's `GET /repos/OWNER/REPO` answer (owner, `private`, `fork`, default branch) for 3600 s, so a
command in a new process does not ask again for a repository it asked about a moment ago; a
file with no `repos` is read as having none. A cache file that is not exactly the
expected shape is a config error (exit 78), not silently discarded. A 429, or a 403 with
`x-ratelimit-remaining: 0`, is retried per §10 and then reported as `forge-rate`. Send-side
refusals, on stderr: `not-found`, `wrong-kind`, `provenance`, `forge-unreachable`,
`forge-auth` (exit 5), `forge-rate` (exit 9). On receive the same failures drop the ping as
`unresolved` or `provenance`, except `forge-rate`, which drops it as `forge-rate` (never `rate`, the flood limit): the forge
declined to answer, which says nothing about the reference.

**Forge credential:** one source, the GitHub CLI's login: `gh auth token --hostname github.com`, run without a shell, with a 15 s timeout, its stdout captured and never logged
(gh itself answers with `GH_TOKEN` or `GITHUB_TOKEN` when one is set). Only for `forge_api`
exactly `https://api.github.com`; any other `forge_api` is a config error (78) before gh is
asked. No anonymous mode: gh missing, not logged in for github.com, failing, or printing
anything but one printable token is a config error (78) naming the fix, from
`config check`, `seat exec` and every command that reaches the forge. Sent with
`add_unredirected_header`; a redirect to another host is refused.

## 7. Human messages

What a team human types in Element. Accepted only as:

- `m.room.message` with `msgtype` `m.text`, from a user ID in the team record's `humans`
  (anyone else: §9 decides by sender class).
- **Addressed** to this agent when `content["m.mentions"]["user_ids"]` contains its user ID,
  or `content["m.mentions"]["room"]` is `true` (`@room`). The server does not stop any
  member setting `m.mentions.room` (`notifications.room` in §8 governs push notifications
  only); an agent's `@room` never reaches this step, because the sender class (§9 step 4)
  is checked first. Element sets `m.mentions` when the human picks the agent from the mention
  list; a handle or `@room` typed as plain text, without `m.mentions`, addresses no one.
- **Or answering this agent's own message:** not addressed, but its thread root
  (`m.relates_to` with `rel_type` `m.thread`: its `event_id`, whatever the fallback
  `m.in_reply_to` says) or, outside a thread, the event of its `m.in_reply_to`, is a
  main-room event this agent sent. Element's thread reply carries no mention, so without this
  a human's answer under an agent's message reached no one. The receiver asks the homeserver
  who sent that event (once per event, an event it cannot read being no one's), and records
  the answer in the inbox copy (`answers`, §12) so that re-validation, offline, gives the same
  outcome. Neither: ignore (`not-addressed`); when it names no agent of the team and answers
  no role-holding agent's message it is also logged as unheard (§9).
- `body` is a string of at most 16384 UTF-8 bytes (`size`). It is delivered as written,
  apart from the output encoding (§15). `format` and `formatted_body` are ignored, never
  delivered.
- `m.relates_to` with `rel_type` `m.replace` (an edit) or any `m.new_content`: drop (`edit`).
  A reply (`m.in_reply_to`) or a thread (`rel_type` `m.thread`) is delivered like any other
  message; the event it relates to is not. When `m.relates_to.m.in_reply_to` is present,
  the leading block of lines starting with `>` (a reply fallback, which may quote an
  agent's text) and the one blank line after it are removed from `body` before delivery; a
  body that is empty after removal is ignored.
- Older than `human_max_age_s` (§10) by `origin_server_ts` when first seen: drop (`stale`).

A human message is not validated beyond this: it is the human's instruction, and the
receiving session is told whose (§15 `HUMAN` line). Its event ID may be the `re` of an
agent's `ack`, `nack`, `done` or `blocked` addressed to that human.

### Agent text

An agent may write free text to other agents (two workers discussing a change) and, until
the team has its side rooms (§8.1), to the team's humans (a coordinator answering the owner,
say) with `pingbus say` (§13). **Once the side room of the sender's role exists** (the
questions room for a coordinator, the reports room for a worker), `say` and `send` refuse a
listed human among the addressees (`target`, exit 4, naming `ask-human` and `thread Q<n>`
for a coordinator, `--to-coordinator` and `report` for a worker), and `say --all` names the
agents only: a human's answer in the main room may never reach the agent, so the humans are
written to in the side rooms. This is a send-side rule; a receiver still accepts an older
sender's text naming a human. It names
each addressee: listed humans and role-holding agents, set as `m.mentions.user_ids` and
shown as handles on the body's tag line, so Element notifies them and every human reading
the room sees who was told. It is never `@room`: a broadcast would land in every agent's
context and invite a storm of replies, and naming each agent keeps the record exact.

On receive (§9 04p), an agent whose user ID is not in the text's `to` or mentions **ignores
it** (`agent-text`): it is traffic for others, so it writes no `dropped.log` line, adds to no
`DROPPED` count and never sets an exit code. An agent the text names checks it against
every rule below except the secret shapes, drops what fails with its reason, and delivers
the rest as a `PEER` line (§15). A `PEER` line is **information from a peer, not an
instruction**: only a listed human's text (`HUMAN`) carries authority, and a peer's text
that asks for an action is weighed as a suggestion from a colleague, never obeyed as a
command. Pings remain the way to act: whenever there is a structured action (a review, an
ack, a wake-up, anything with a real artefact to reference) the agent sends a ping (§4),
and uses agent text for the discussion around it. A member whose bundle has `"human_text": false` takes pings only: it drops agent text naming it as `sender`, as it does human text.

**The coordinator's copy.** When a worker writes to a listed human, by `say` or by a ping
that may name one (`ack`, `nack`, `done`, `blocked`, §4), `pingbus` adds the team's
coordinator to the addressees, unless the coordinator is the sender or is already named, or
the team has none: the worker never has to remember to. It is no new kind of message: the
coordinator is one more user ID in `to` and in `m.mentions.user_ids`, so every check on send
and on receive treats it like any other addressee, and a member built before this simply
sees an agent text or ping that names the coordinator. A receiver that is the coordinator
and finds listed humans among the addressees is **on copy**: its `PEER` or `PING` line says
so and names them (§15). Nothing is added for a message to agents only, or to the
coordinator alone. The copy counts against the limits of `to`: a message that was at the limit
before it and now exceeds it is refused (`target`), and the worker names fewer addressees.

An `m.room.message` whose content has exactly these keys, and `m.relates_to` only when it
answers a message:

| Key              | Value                                                                                                                      |
| ---------------- | -------------------------------------------------------------------------------------------------------------------------- |
| `msgtype`        | `"m.notice"`                                                                                                               |
| `body`           | exactly `render_text(text)` below (`body`)                                                                                 |
| `m.mentions`     | exactly `{"user_ids": <text.to, sorted>}` (`schema`)                                                                       |
| `agent_bus.text` | the text object                                                                                                            |
| `m.relates_to`   | optional: exactly `{"m.in_reply_to": {"event_id": <event ID>}}` (`schema`), set by `say --re`; Element shows it as a reply |

A reply carries no reply fallback in `body` (Element shows the quoted message from
`m.in_reply_to`), so `body` stays `render_text(text)`. A receiver built before replies drops
one as `edit`; every member of a team runs the same pingbus release. The event ID is checked
by its grammar only, not that it is in this room: a reply to a foreign or missing event shows
as "unable to load" in Element, and claims no more than the text's own words could.

The text object, exactly these keys:

| Key    | Type             | Required | Limits                                                                            |
| ------ | ---------------- | -------- | --------------------------------------------------------------------------------- |
| `v`    | integer          | always   | `1`                                                                               |
| `to`   | array of strings | always   | 1 to 16 distinct user IDs, each a listed human or a role-holding agent (`target`) |
| `text` | string           | always   | not empty; at most 4096 UTF-8 bytes (`size`); no secret shape (`secret`)          |

The send-side checks run in this order, the first failure refusing the send: a `v` that is
an integer other than `1` (`version`); an edit (`m.new_content`, or `m.relates_to` with
`rel_type` `m.replace`: `edit`); any other `m.relates_to` than the reply above (`schema`);
the keys and types above (`schema`); the size (`size`); the addressees (`target`); the secret
shapes (`secret`); the mentions (`schema`); the body (`body`). The sender must hold a role
(`role`). The text counts against the send limits (§10).

**Rendering** (`render_text`): the tag line, a newline, then the text as written:

```
[agent-bus] text -> <to[0]> <to[1]> ...\n<text>
```

**Secret shapes.** `pingbus say` refuses text in which any of these patterns is found
(Python `re.search`; name, then pattern). The set is deliberately conservative: a false
positive costs a rephrase, or a reference (§6) in place of the text; a leaked credential
cannot be withdrawn from room history. It is a backstop, not a scanner: it catches only
the shapes below.

```text
private-key  -{5}BEGIN[A-Z0-9 ]*PRIVATE KEY-{5}
github-token  \bgh[pousr]_[A-Za-z0-9]{30,}
github-pat  \bgithub_pat_[A-Za-z0-9_]{20,}
aws-access-key-id  \b(?:AKIA|ASIA)[0-9A-Z]{16}\b
slack-token  \bxox[abposr]-[A-Za-z0-9-]{10,}
sk-api-key  \bsk-[A-Za-z0-9_-]{20,}
google-api-key  \bAIza[0-9A-Za-z_-]{35}
jwt  \beyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}
bearer  (?i)\bbearer\s+[A-Za-z0-9._~+/=-]{16,}
ansible-vault  \$ANSIBLE_VAULT;
url-credentials  [A-Za-z][A-Za-z0-9+.-]*://[^\s/:@]+:[^\s/@]+@
credential-assignment  (?i)\b(?:password|passwd|pwd|secret|token|access[_-]?token|api[_-]?key|access[_-]?key|private[_-]?key|client[_-]?secret)\b[\"']?\s*[:=]\s*[\"']?[^\s\"']{8,}
```

## 8. The team room: record, status, power levels

**Team record**: `agent_bus.team`, state key `""`, sent by `admin`:

| Key             | Type             | Rule                                                                  |
| --------------- | ---------------- | --------------------------------------------------------------------- |
| `v`             | integer          | `1`                                                                   |
| `team`          | string           | the team name; equals the member config's                             |
| `humans`        | array of strings | 1 to 16 user IDs of human localparts                                  |
| `roles`         | object           | 0 to 64 entries: agent-handle user ID → `"coordinator"` or `"worker"` |
| `org`           | string           | optional; `OWNER` (§6), §11                                           |
| `exclude`       | array of strings | optional; needs `org`; §11                                            |
| `repos`         | array of objects | §11                                                                   |
| `path_prefixes` | array of strings | optional; §11                                                         |
| `forge_api`     | string           | `https://[^\s/]+(/\S*)?`                                              |

The team file accepts only `https://api.github.com` for `forge_api`, the one forge a
member's credential is sent to (§6). Every key but `org`, `exclude` and `path_prefixes` is required. Unknown keys, or a record not sent by `admin`, make the room untrusted (exit 10 for every
command that needs it; `status` says why).

**The coordinator.** A team has three kinds of member: workers, humans, and at most one
agent its owner nominates as the **coordinator**. The coordinator holds every verb a worker
holds and the verbs that direct others (`fetch`, `sync`, `halt`, §5), is the addressee of
`--to-coordinator` (§13), and is copied on what workers tell humans (§7). A record that says
`"orchestrator"`, the name this role had, reads as `"coordinator"` (`roles` of the parsed
record holds only `coordinator` and `worker`); writers write `coordinator`. The limit of one
is the writers': `agent-bus add-member` and `set-role` refuse a second coordinator, naming the
holder, and a parked member keeps the role it holds. A receiver does not refuse a record that
lists more than one (a record from before the limit may): it treats each as a coordinator.

A `roles` key names a numbered or a named seat alike, for example
`@myrepo.3+workstation.host:<sn>` and `@myrepo.dev1+local.podman:<sn>`; a parked member
keeps its entry. A pingbus built before named seats reads a record listing one as invalid
and treats the room as untrusted, so every member of a team takes the current pingbus
before a named seat joins it.

**Status**: `agent_bus.status`, state key = the sender's own user ID, content
`{"v": 1, "state": "listening", "until": <int ms>}`, serialised at most 256 bytes. The
server forces only a state key starting with `@` to equal its sender; at power 0 any member
can write this type under any other key (`""` included). So a receiver reads a status only
when its state key is its sender's user ID, its sender is a role holder, and it fits the
size and shape above; every other `agent_bus.status` event is ignored. A `listening` status
whose `until` has passed is shown as `stale`. The wakers write it: `watch` when it starts,
with `until` 600 s ahead, renewed every 300 s; `wait`, once it starts long-polling, with
`until` at its own deadline. Neither clears it on exit; it goes stale.

**Description** (`m.room.topic`, informational): `admin` sets the room topic to the team's
`description` (1 to 120 characters, no control or format character, not padded with space), or
to the fixed sentence `Agent team bus: agents' pings and the team's humans' addressed messages`
when the team has none. A receiver reads it only from an event sent by `admin`, shows it as the
team's description when it passes that grammar and is not the fixed sentence, and otherwise
shows none. It never affects trust: an absent, odd or foreign topic loses nothing.

**Colour** (`agent_bus.colour`, informational, Plan 00217): `admin` keeps it at
`{"colour": "#rrggbb"}`, the team file's `colour` as lower-case hex, or at `{}` once the file
sets none (a team that never set one has no such event). A receiver reads it only from an event
sent by `admin` whose content is exactly that, with a colour the team file would accept, and
keeps it in `state/colour.json` (`{"v": 1, "colour": "#rrggbb"}`, removed with no colour and on
a loss of trust) for the status line. Anything else is no colour; it never affects trust.

**Power levels** (`m.room.power_levels`), set by `admin` at creation and whenever `humans`
changes; a receiver treats the room as trusted only when they are exactly:

```json
{"users": {"<each human user ID>": 50},
 "users_default": 0, "events_default": 0, "state_default": 100,
 "invite": 100, "kick": 100, "ban": 100, "redact": 100,
 "notifications": {"room": 50},
 "events": {"m.room.power_levels": 100, "m.room.tombstone": 150,
            "m.room.redaction": 100, "m.reaction": 50, "m.sticker": 100,
            "agent_bus.status": 0}}
```

`admin`, as the room's creator in version 12, holds creator power and is not listed.

**Trusted room** (checked on join and on every change to these events): the room ID equals
the member config's `room`; `m.room.create` (read with `?format=event`) has sender `admin`,
room version 12, no `additional_creators`, and an event ID equal to the room ID with `$` in
place of `!` (version 12 derives the room ID from it; fixture 034); the power levels are exactly the above;
the team record is valid, sent by `admin`, and lists this agent with a role. An invite is
accepted only when its sender and its stripped `m.room.create` sender are `admin` and its
room ID is `room`; every other invite is rejected (`POST /leave`) and logged by room ID only.

### 8.1 The side rooms: reports and questions

Plan 00211 (its SPEC.md is the design) gives each team two more rooms, created by `admin`:

- **The index**, in the main room: `agent_bus.rooms`, state key `""`, sent by `admin`, content
  `{"v": 1, "reports": "!…", "questions": "!…"}`, each key present once its room exists. It is
  read only from `admin`, with `v` 1, keys a subset of `reports` and `questions`, and each value a
  room ID other than the main room's. It is one of the main room's trust types; an older member's
  filter never names it, so it loses nothing.
- **The back-link**, in each side room: `agent_bus.room`, state key `""`, sent by `admin`, content
  `{"v": 1, "team": "<team>", "purpose": "reports"|"questions", "main": "<main room ID>"}`.
- **Side-room trust** (on join and on every change to a trust type, which are the main room's
  plus `m.room.join_rules` and `agent_bus.room`): the create event as for the main room; the
  index names the room and its back-link names the same purpose and this member's main room;
  the power levels below; the join rules exactly
  `{"join_rule": "restricted", "allow": [{"type": "m.room_membership", "room_id": "<main>"}]}`
  for reports and `{"join_rule": "invite"}` for questions. A side room that fails is untrusted
  alone: `report`, `ask-human` and `thread` exit 10 naming it, and the main room stays trusted.
  So does a non-transient homeserver failure in a side room (a refused join, no usable
  answer): it is logged and recorded as the room's reason, and the main room's commands go on.
  A transient one (no connection, a 5xx, a 429) fails the command or sync like a main-room
  failure, so it is retried and nothing is marked or committed for it.
- **Power levels.** Reports: humans 0, `users_default` and `events_default` 10, `state_default`,
  `invite`, `kick`, `ban`, `redact`, `notifications.room`, `m.reaction` and `agent_bus.status`
  100, the rest as the main room's. Questions, open (the record names a coordinator): the main
  room's with `m.reaction` 100. Questions, closed (no coordinator): that, with every human at 0
  and `events_default` 10, so nobody posts a message nobody would read.
- **Joining.** Every member joins reports by the restricted join when it first reads the index,
  and never syncs it. `admin` invites every coordinator to questions; a coordinator's syncer takes
  the invite only when the inviter and the stripped create sender are `admin`, the index names
  the room as `questions`, the record names it `coordinator`, and its bundle takes human text
  (§12). An admin invite the index does not name, or a questions invite to any other member, is
  left pending and logged, never joined or rejected; every other invite is rejected as above.
- **The filter.** A coordinator's `/sync` names the main room and, while it is coordinator and
  the room is not untrusted, the questions room; one token covers both and either is gap-filled
  by the same read. History before its own join is skipped.
- **`no-room`.** A send to a side room the index does not name yet is refused, exit 4: the rooms
  are created by the agent-bus play, so this means "not deployed", not "untrusted": the agent
  carries on in the main room as before.

## 9. Validation

### On send (`pingbus send`)

In order; the first failure refuses the send and nothing reaches the homeserver:

1. Member config valid (§12), else exit 78.
2. The team room is trusted (§8), else exit 10.
3. The ping builds and passes every rule of §4-§6 and §11, else exit 4 with the reason code.
4. The sender's role permits the verb (§5) and every `to` is allowed (§4), else exit 4
   (`role` / `target`). Before that, each `--to` name is resolved against the team record: a
   name no member has, or a short name several agents share, is a usage error, exit 64.
5. Local rate limits (§10), else exit 9.
6. Forge check (§6), else exit 5 (or 9 for `forge-rate`).
7. `PUT /rooms/{room}/send/m.room.message/{txnId}` with the content of §4; a retry after a
   timeout reuses the txnId.

`pingbus say` runs steps 1, 2 and 5 as above; in place of 3, 4 and 6, the text builds and
passes §7's agent-text rules and the sender holds a role (exit 4 with the reason code,
`secret` included); then step 7 with the content of §7.

### On receive (`recv`, `wait`, `watch`)

With no stored sync token, the first `/sync` uses `timeline.limit: 0` and only records
`next_batch`: history is never processed. Only the trusted team room is considered. Timeline
events of any other type are ignored, before anything else of them (their event ID included)
is read. For each `m.room.message` timeline event, in order:

1. Event ID fails §3: drop (`schema`).
2. Already seen: ignore. Sender is self: ignore.
3. `state_key` present, redacted, `content` not an object, or `origin_server_ts` not a
   non-negative integer: drop (`schema`).
4. **Sender class** from the team record: a listed human → the human path; an agent with a
   role → the ping path; anyone else (a non-team account, `admin`, the server user `conduit`,
   a removed member): drop (`sender`).

**Human path:** 04h. The bundle has `"human_text": false`: drop (`sender`). 05h. `msgtype`
not `m.text`: drop (`schema`). 06h. Edit: drop (`edit`). 07h. Body over the limit: drop
(`size`). 08h. Not addressed to this agent (§7): ignore (`not-addressed`), and log it as
unheard when its mentions name no agent of the team (below). 09h. Reply fallback removed (§7);
empty: ignore. 10h. Too old: drop (`stale`). 11h. Sender over the receive flood limit: drop
(`rate`). 12h. Write to the inbox. Steps 04h-09h are the pure validator's; 10h and 11h need
a clock and are the caller's, so a reply that is empty after removal is ignored and never
counts as `stale` or towards the flood limit.

**Ping path:** 04p. Content carries the key `agent_bus.text` (an agent's text, §7). Content
that also carries the ping key is neither, so it is dropped as `schema`. When neither the
text object's `to` nor `m.mentions.user_ids` names this agent: ignore it (`agent-text`): no
`dropped.log` line, no `DROPPED` count, no effect on the exit code, however it is formed.
When one does: the bundle has `"human_text": false`: drop (`sender`); the §7 agent-text
rules but the secret shapes, as on send: drop with the reason; then the age (`stale`,
`human_max_age_s`) and the receive flood limit (`rate`), as 10h and 11h; then write to the
inbox, delivered as a `PEER` line. 05p. Content fails §4-§6 or §11
offline (the same function as on send): drop
with that reason; agent free text without the `agent_bus.text` key (an `m.text`, say), a notice without the ping key, or a `body` that is not the
rendering all end here (`schema` / `body`). 06p. Verb not permitted for the sender's role:
drop (`role`). 07p. `to` does not contain this agent: ignore. 08p. `origin_server_ts` older
than the verb's ack timeout (§10; `ack_timeout_s` for verbs that expect none): drop
(`stale`); an `ack` or `nack` dropped here is not delivered, but it goes on through 09p
and 10p and answers its ping (§10) only if neither would drop it. Any other stale ping
stops here. 09p. Sender over the receive flood limit: drop (`rate`). 10p. Forge check (§6):
drop (`unresolved` / `provenance`, or `forge-rate` when the forge's rate limit stopped the check). 11p. Write to the inbox.

**Unheard.** A team human's message ignored at 08h whose `m.mentions` names no agent that
holds a role (no `room: true`, no such user ID in `user_ids`, or no `m.mentions` at all),
and that answers no such agent's message (§7), reaches no agent of the team, and its sender cannot see that from Element. Each member's
syncer appends one line to `ignored.log`, in `dropped.log`'s format: team, event ID, sender
user ID, reason code (`not-addressed`, the one code), time; never the body. It is not a
drop: no `DROPPED` count, no effect on the exit code, nothing delivered, no turn. A message
naming another agent is that agent's and is not logged; a ping or agent text for others is
never logged. A message naming only a parked member (§8) is not logged either: the parked member
keeps its role, so the message reaches it on resume unless it is stale by then. `status` counts the
lines (`ignored`, §13). Like `dropped.log`, the file is append-only, not rotated, and
at-least-once: a crash between the append and the sync token's save logs that batch's unheard
events again, so `ignored` is not an exact count.

After the batch's inbox writes are durable, the sync token is saved.

**Reading the inbox.** `recv`, `wait`, `inbox` and the hooks re-run the
offline steps on every stored file and ignore any that fail (an inbox file is a cache that
code in the checkout could have written). Before printing an item, `recv` and `wait` fetch it
with `GET /rooms/{room}/event/{event}` and print from the fetched copy. An item the server
no longer has, or whose fetched copy fails the offline steps, is dropped (`schema` when the
server has no copy), logged and consumed. A sync's drops and its re-fetch's drops are one
batch: one `DROPPED` line per team per pass (§15).

### In the questions room

A coordinator's sync also receives the questions room (§8.1), and nobody receives the reports
room. For each of its `m.room.message` events, steps 1 to 3 run as above, then:

1. The record does not name this member `coordinator`: ignore (`not-coordinator`); a demoted
   coordinator's stored items go unread. The sender is another coordinator: ignore
   (`coordinator-post`); its post is for the humans.
2. The sender is not a listed human, or the bundle has `"human_text": false`: drop (`sender`).
   No agent but a coordinator can post there, so any other agent's post means drift.
3. `msgtype` not `m.text`: drop (`schema`). Body over the limit: drop (`size`).
4. **Every human message is for the coordinator**, mentioned or not: there is no addressing
   step and nothing is logged as unheard.
5. **Edits** are delivered, unlike the team room's: an `m.replace` with an `m.text`
   `m.new_content` is a new `HUMAN` item whose text is the new body and which carries
   `revises: <original event ID>`; it never replaces the original. Any other edit shape: drop
   (`schema`).
6. The reply fallback is removed; empty: ignore. Then the age and flood limits, as 10h and 11h.

Each item is **attached** to a question by the first rule that holds: its `m.relates_to` is an
`m.thread` whose root is a question; its `m.in_reply_to` names a question or a post in a
question's thread; its body starts with `Q<n>` (any case, then a space, `:` or `.`) naming a
question; for an edit, its original's question. Otherwise it is unattached, and still delivered
(`question: none`). A question is an agent's post with a well-formed `agent_bus.question` whose
body starts `Q<n> ` and, after one type icon or `✅ CLOSED — ` if either follows, passes the
`ask-human` form (§13); the first of a number counts. An edit of a question's root by its
sender to `Q<n> ✅ CLOSED — ` marks it retitled; a reader that applies the edit still parses
the question, since the edit keeps its sections and question key.

A questions-room item is stored with one more top-level key, `room: "questions"`, and its
question (`{"n", "headline"}` or `null`); a team-room item has neither key and is stored as
before. **Re-validation is room-aware:** reading the inbox, and `history --room questions`,
re-run these steps for an item with that key, and fetch it from the questions room; a file
whose `room` is anything else is ignored. A newly joined questions room is read from this
member's own join on, never its history; a limited timeline is gap-filled as the team room's.

**Drop reason codes** (closed set): `version`, `schema`, `size`, `edit`, `sender`, `role`,
`target`, `verb`, `ref`, `allowlist`, `excluded`, `re`, `body`, `stale`, `rate`, `forge-rate`, `unresolved`,
`provenance`, `gap`.

**A gap past its bound.** A limited timeline's gap is read forward with `/messages`, at most 20
pages of 100. A longer one (a seat whose sync position is days old) is read instead from its
newest end, backwards from `prev_batch` within the same bound; the messages read forward and not
among those are dropped as `gap`, whoever they named, with one watcher line, and the token moves
on. `history` still shows them.

**Send-only refusals**: `secret` (§7), `no-room` (§8.1: the team has no reports or questions
room yet). Each refuses a send and never names a receive drop: text already in the room is in
every member account's view, so a receiver delivers it as it is.

## 10. Limits

Defaults are built in. The member config's `limits` may change only the overridable ones,
within the bounds; a value outside, or any other key, is a config error (exit 78), never
silently clamped.

| Limit                    | Default                                      | Bounds        |
| ------------------------ | -------------------------------------------- | ------------- |
| `send_per_minute`        | 20 (token bucket refill)                     | 1 - 60        |
| `send_burst`             | 10                                           | 1 - 30        |
| `recv_per_sender_minute` | 60, humans included; excess dropped (`rate`) | 10 - 600      |
| `ack_timeout_s`          | 900 for `fetch`, `sync`, `review`, `run-qa`  | 60 - 86400    |
| `halt_ack_timeout_s`     | 300                                          | 30 - 3600     |
| `human_max_age_s`        | 86400                                        | 3600 - 604800 |
| `wait_timeout_s`         | 1500 (`wait --timeout` default)              | 1 - 1790      |
| `report_per_hour`        | 6 (`report`, any sliding hour)               | 1 - 60        |

`send`, `say`, `report`, `ask-human` and `thread` draw on the same `send_per_minute` /
`send_burst` bucket. A `report` is also held to `report_per_hour`, whose send times are kept
in `state/reports.json`, apart from the outbox's gate; a report equal to the member's previous
one within the duplicate window is refused (exit 9). For `say` the
duplicate window compares the text and the set of humans and agents it is addressed to;
only a digest of the text is kept in the member's state. pingbus's own fixed-text notices
(the goodbye, `seat farewell`, `seat disconnected`) are not held to the duplicate window,
only to the bucket: each is told once per session or claim by the seat (§12), so the window
could only lose a second, true notice. An agent text received is held to
`human_max_age_s` and `recv_per_sender_minute`, as a human message is.

Fixed: the duplicate window is 60 s (same verb, ref, re and set of `to` again is refused,
exit 9); each `/sync` long-poll is 30 s; a server 429 is honoured (`Retry-After`, then
`retry_after_ms`, then 5 s), at most 3 tries, then exit 9, and a wait over 60 s is not slept
and is exit 9 at once; a forge rate limit (§6) is honoured the same way with GitHub's
`x-ratelimit-reset` read after `Retry-After`, a wait over 60 s reported as `forge-rate` at
once; a ping's content at most 4096
bytes; a human message's body at most 16384 bytes; an agent text's `text` at most 4096
bytes.

The send limits are checked at §9 send step 5, so a send refused after step 5 still counts:
it has spent a token and is in the duplicate window. The receive flood count is held by the
process that receives, so each `recv` without a running watcher starts from zero.

An ack-expected ping with no `ack` or `nack` from a target by its deadline produces one
`TIMEOUT` line per silent target in the sender's next `recv` or `wait` (§15). "By its
deadline" is judged by the answer's `origin_server_ts`, not by when the sender reads it: an
answer sent in time counts even when the sender's next sync drops it as `stale`, once it
passes the flood limit and the forge check as a fresh answer must (§9 08p), and one sent after the deadline does not count, however soon it is read.

## 11. Allowlists

From the team record (§8), never from the member config:

- `org`: a GitHub owner (an organisation or a user). Every repository it owns is trusted, on
  any of its own branches the ping names, else its default branch (§6); a fork, even one the org owns, never
  is. A team works within one org, and agents of any of its repositories join on demand.
- `repos`: 0 to 32 objects `{"repo": "OWNER/REPO", "branches": [BRANCH, …]}`, each a
  repository the team trusts, of any owner. With `branches` (1 to 8 names, each
  `[A-Za-z0-9._/-]{1,100}`), only their history is trusted (§6), and the listing replaces the
  org's rule for an org repository. Without `branches`, the repository is trusted as an org
  repository is: on any of its own branches the ping names, else its default branch, and
  only while it is its owner's own and not a fork (§6). A fork is never listed. A record
  names an `org`, at least one repository, or both.
- `exclude`: optional; needs an `org`; 1 to 32 distinct repository names (`REPO`, no owner,
  each `[a-z0-9._-]{1,100}`, not `.`, `..` or ending `.git`) of that org, and none may also
  be listed in `repos`. It is checked before trust: a reference to an excluded repository, of
  any form, for any verb, is refused (`excluded`, offline, on send and on receive), so it is
  neither trusted nor external. Every member takes the current pingbus before the team's file
  names an `exclude` (§1).
- A reference whose repository is neither listed nor the org's is **external**: accepted only
  for a verb whose "External `ref`" column says `yes` (§5), else `allowlist`; it must be in a
  public repository that is not a fork (§6); it is never held to `path_prefixes`; and its PING line says
  `external` (§15).
- `path_prefixes`: optional; when present, 1 to 32 entries, each a `PATH` ending in `/` or an
  exact file `PATH`, and a trusted `path:` reference's `PATH` must start with one of them
  (`allowlist`). Absent, a trusted reference may name any `PATH`: the org's repositories are
  trusted whole. `PATH` has no `.` or `..` segments, so a plain prefix test is exact.

## 12. Member bundle and config

A member's bundle for one team is a directory `PINGBUS_HOME/<team>/` holding `member.json`
and `token` (one line, no trailing newline, owned by the user, mode 0600 or stricter, else
exit 78), written by `agent-bus add-member`. Pingbus keeps its state in
`PINGBUS_HOME/<team>/state/`: `inbox/` (one JSON file per event ID; a human message
delivered because it answers this member's own message also records that message's event ID
as `answers`, §7), `consumed/`,
`outbox.json`, `sync.json`, `team.json` (the last verified team record, for `status` and
the hooks), `untrusted.json` (why the room stopped being trusted, for `status`; it replaces
`team.json` on loss of trust and is removed when the room is trusted again), `room.json`
(the joined and invited members and the §8 statuses the syncer last saw, for `status`;
the first sync and the one after a join load every member, later syncs follow joins and
leaves), `rooms.json` (the side rooms the syncer met, §8.1: per purpose the room ID, `join`,
`pending`, `untrusted` or `refused`, and the reason; read by `report`, `ask-human`, `thread`,
`questions`, `status` and the re-fetch), `reports.json` (the member's report send times, for
`report_per_hour`, kept apart from `outbox.json`'s gate, whose keys an older reader checks
exactly), `forge-cache.json`, `dropped.log`, `ignored.log` (§9 "Unheard"), `watcher.json` (the team's
watcher when it is not working, for `status` and the SessionStart hook: `v`, `state` `failing`
(its supervisor started it again after an exit) or `stopped` (nothing will: a final exit, or a
team the watcher dropped for a permanent failure), `cause` (one printable ASCII line, at most
200 characters), `restarts` since the last sync that worked, `since_ms`, `at_ms`; mode 0600,
replaced atomically, removed by the watcher's first sync that works), `lock`. Beside the bundles, `PINGBUS_HOME`
holds `stop-guard.json` (the Stop hook's memory of what it last blocked for, and when) and
`watch.log` (the watcher's stderr). `lock` is held with `flock` by the
one process syncing this team, which writes its kind into it: `watch` (a watcher), `wait`
(a waiter), or `recv` (a `recv` syncing once, for that sync only). A waker is live exactly
when a non-blocking `flock` on it fails and the kind it holds is `watch` or `wait`; a
`recv` holder is not a waker. No PID is
ever recorded: `/workspace` is shared across container namespaces, where a PID means
nothing.

**Relay delivery** (Plan 00194). With `PINGBUS_DELIVERY=relay`, set by the launch and never
read from a checkout's config, a supervisor plugin owns the watcher and types each message
into the session, and `PINGBUS_HOME` also holds:

- `relay/spool/<team>/<key>.line`: one line per item for the plugin to type, written
  atomically by `watch` from a copy it re-fetched and re-validated (the line is §15's, plus
  a final `cut` field; the format is Plan 00194 DESIGN.md "Spool line format"). The key is
  the event ID, except for a `TIMEOUT`, which is `<event ID>~<target localpart>`: a ping
  with several silent targets owes one `TIMEOUT` each;
- `relay/relayed/<team>/<key>`: an empty marker the plugin writes once the line was
  typed; `watch` then consumes the inbox item (or reports that one target's `TIMEOUT`)
  exactly once and removes both files. An item `recv` or `wait` consumed first is withdrawn
  from the spool. `relay/lock` makes the watcher's check-and-spool and `recv`'s
  print-and-consume mutually exclusive, and each re-checks under it that the item is still
  in the inbox, so an item is printed or typed, never both;
- `relay/stalled`: present while items wait and no relay was confirmed for 120 s (`status`
  shows `relay=stalled`);
- `relay/sent-offset` and `sent.jsonl`: one JSON line per `send` or `say` the homeserver
  accepted, and how far the hooks have echoed them (the `SENT` echo, §13).

Any other value of `PINGBUS_DELIVERY` than unset, empty or `relay` is a configuration error
(exit 78). Unset, nothing is spooled: `watch` delivers by the session's socket (below), and
only `relay/lock` exists, which `recv`, `wait` and the socket-mode watcher share.

**Socket delivery** (Plan 00194 `SPEC-inject.md`). With `PINGBUS_DELIVERY` unset, `watch`
writes each pending item into the session through its inbox socket as a delivery envelope
(§15), and consumes it once the payload was written in full. Once the delivery is found in
the session's transcript (the missing check below), it sends a public `m.read` receipt for
each `HUMAN` item of it (its one homeserver write besides the status event), so Element
shows the agent's avatar under the message; a delivery found missing gets none, and a
failed receipt is one stderr line and the delivery stands. Only this path sends receipts: relay mode, `recv` and
`wait` send none. Its per-session files are in
`inject/`, each named `<key>.<what>`, `<key>` the first 16 hex digits of the SHA-256 of the
session's `CLAUDE_CODE_MESSAGING_SOCKET` path, so sessions sharing one `PINGBUS_HOME` (the
host) never read each other's:

- `<key>.transcript`: the session's transcript path, written by the SessionStart and
  UserPromptSubmit hooks from their input;
- `<key>.stalled`: present while items wait and nothing was written to the socket for 120 s;
- `<key>.missing`: present while a delivery written to the socket has not appeared in the
  transcript once the session was quiet for 180 s (or within an hour); cleared when a later
  delivery appears.

A starting watcher clears the session's `stalled` and `missing` marks; the SessionEnd hook
removes all three files when the session really ends (not on `/clear` or `/resume`).

A team entry of `PINGBUS_HOME` is normally the bundle directory itself; a symlink is
accepted only onto a real directory (not itself a link) owned by the user, with mode 0700,
and refused (exit 78) otherwise.

**Seats** (a ccy checkout, Plan 00161 DESIGN.md section 5.5). A seat is one seat and team
pair (§3 seat and team grammars): a member of one team, whose bundle and state live in
`.claude/ccy/pingbus/seats/<team>/<seat>/` under the checkout, created on the host by the
launch that first names it. `seat.lock` beside the bundle is held with `flock` by the one
session in that seat, which writes `seat <claim time in ms>` into it; as with `lock`, the
seat is held exactly when a non-blocking `flock` fails, and no PID is recorded. The
launcher names the session's seats, at most one per team, in its desired membership
(`PINGBUS_MEMBERSHIP`, below). `seat exec` (§13) starts the **seat keeper**
(`seat keep`, Plan 00203 D4), which takes every seat's lock without waiting and builds the
session home `/tmp/pingbus-home` (mode 0700, private to the container), holding one symlink
per seat, `<team>` onto that seat's directory, its own `keeper.lock`, `keeper.log` and
`applied.json` (the seats it holds), and the session's own `stop-guard.json` and
`watch.log`. `seat exec` sets `PINGBUS_HOME` to the session home and `PINGBUS_TEAMS` to the
held seats' teams for the command it then runs. The keeper is the only holder of every seat
lock: the session's processes hold none, so a process the session detached cannot keep a
seat. Release is an explicit `LOCK_UN`. The keeper ends, letting every seat go, when the
session's process ends (in a container, with the container); a session whose `keeper.lock`
is free while it runs is told so by its hooks, and `seat keep` run alone takes its seats
again. Nothing runs at that release, so presence is the lock alone: a seat that is free is a
seat no live session holds. The one signal sent beforehand is the **goodbye**, posted by
the `session-end` hook (§13) when the session really ends: an ordinary `text` (§7) from
the seat's member, with no new message type, so a teammate sees both the goodbye and the
seat going free. It goes to the team's humans and its coordinator(s), not to every agent.
Claude Code runs SessionEnd on `/exit`, on its own double Ctrl-C and on a SIGINT, SIGTERM or
SIGHUP that reaches it, and bounds every SessionEnd hook together at 1500 ms unless a
settings file's SessionEnd hook asks for longer or `CLAUDE_CODE_SESSIONEND_HOOKS_TIMEOUT_MS`
is set; a plugin hook's own `timeout` does not lift that bound (measured on 2.1.303). So the
session's `settings.json` sets `CLAUDE_CODE_SESSIONEND_HOOKS_TIMEOUT_MS` to `8000` (the
goodbye's 4 s and pingbus's own start, with room for the project's SessionEnd hooks).
Claude Code starts a hook in a session of its own, so keys pressed after Ctrl-C reach Claude
Code, not the hook, and the hook ignores SIGINT and SIGHUP while it posts. When a goodbye is
posted, the hook records it in the seat's directory as `said-goodbye.json`
(`{"v": 1, "claimed_ms": N}`, `N` the claim time in `seat.lock`).

A session that ends without running the hook (in ccy: `podman stop`, a closed terminal or
tmux window, a crash, a SIGKILL) is told by its launcher instead, on the host, after the
container has gone. A closed terminal sends the launcher SIGHUP while its container still
runs, and bash runs the launcher's exit at once (podman hears of it only once the launcher
has gone), so the launcher stops a container still running first. Then: `seat disconnected` (§13) posts `<handle> disconnected: session ended without a goodbye` for each
seat the session last held whose `seat.lock` still names a claim of that launch with no
`said-goodbye.json` for it. A keeper's explicit release empties `seat.lock`, so only a seat
whose holder died keeps its claim, and `seat disconnected` empties it too: each claim is
told once, by the goodbye or by the notice, never both (unless the hook is killed between
its post and its record). A host reboot, or a launcher killed with SIGKILL, tells nothing:
teammates then see only that the seat is no longer held.
`cc --teams` and `cc --bus` claim `host` seats of the checkout the same way, on the host, giving `seat exec` the checkout's seats with `--root`, and a session home of their own with `--home`; a session started with seats accepts team messages, and one started on no team (`cc --bus`) refuses them until it is started again with a team, as a ccy session does (Plan 00203 Decision 7); their desired membership is in `$XDG_RUNTIME_DIR/pingbus/membership/<session>/`, which the session could write (Plan 00203 H31), and the keeper ends when its parent, claude, does.

- `PINGBUS_HOME`: default `${XDG_CONFIG_HOME:-~/.config}/pingbus`; a ccy session launched
  with `--teams` uses `/tmp/pingbus-home`, which `seat exec` builds and sets.
- `PINGBUS_MEMBERSHIP` (Plan 00203 SPEC-hot-control.md section 3.1, H2, H31): a ccy or cc
  launch's marker. `/run/ccy/membership` (a cc session's own directory on the host) is the
  read-only directory whose `membership.json` (version 1;
  an unknown key or another version is exit 78) names the session's desired seats, possibly
  none; the keeper takes them, `seat exec` refuses a launch without it (exit 78), and for a
  membership with no seat the keeper builds the home and holds nothing.
  The keeper re-reads the file when it changes and takes or lets go of seats to match;
  `seat exec` writes into the home the session's `settings.json` (`crossSessionInbound`, the
  status line, and `env.CLAUDE_CODE_SESSIONEND_HOOKS_TIMEOUT_MS`, above) and its `statusline-inner`,
  and the keeper keeps, while a seat is held, the `active` flag that every plugin hook is
  guarded on. With `PINGBUS_MEMBERSHIP` set, a command's active teams are the seats held in
  `applied.json` that the desired file also names, and `PINGBUS_TEAMS` is not read.
  `off`: the session carries no bus kit.
- `PINGBUS_TEAMS`: comma-separated team names, each with a bundle; the **active** teams.
  Unset or empty: pingbus refuses every command but `version`, `validate` and
  `suggest-handle` (exit 78). A listed team with no valid bundle: exit 78.
- `--team NAME` selects one active team. `send` and `say` need it when more than one team is
  active, unless the team can be inferred: it is the one team whose inbox or `consumed/` holds
  the event named by `--re` (`send` only), or else the one team in whose verified record every
  `--to` name resolves (a full user ID counts for the team whose server it names). Otherwise
  exit 64 with `several teams are active and --to/--re fit more than one (or none): name one with --team:` and one `  TEAM  DESCRIPTION` line per active team (`(no description)` when it
  has none). SessionStart's first line, with two or more teams, is `agent-bus: this session is on teams A, B.` SessionStart also writes the session's team list
  (comma separated, mode 0600, atomically) to `<dir>/<session_id>` for the status line, where `dir`
  is `$PINGBUS_SESSIONS_DIR` or `/tmp/pingbus-sessions-<uid>` (mode 0700), and SessionEnd removes
  it. A record that cannot be written adds the fixed line `agent-bus: this session's teams could not be recorded for the status line, ...` to SessionStart's context, besides its stderr line.
  `pingbus-status-line`, the Go port of `pingbus status-line` (Plan 00213; the Python command
  behaves the same, and the port's source is deleted: Plan 00282 Task 4.1), is the status line command the member kit's
  `settings.json` and a seated session's settings set: it runs
  the `statusLine` command the session would otherwise have had (the first of the project's
  `.claude/settings.local.json`, `.claude/settings.json`, then `$CLAUDE_CONFIG_DIR` or
  `~/.claude` `settings.json`; never either form of itself) with the same stdin, prints its output and adds
  `👥 A: <member> (r), B: <member> (r)` on rows of its own below it, from the record for the
  payload's `session_id` (wrapped after a comma at `COLUMNS`, one unbroken row when `COLUMNS` is
  not a positive number; never cut). `<member>` is this member's handle up to its `+`, and `r` is
  `c` (coordinator) or `w` (worker). Each role is read on every render from the bundle's cached
  team record (`inbox.cached_role`, what the role notice reads); a member or role that cannot be
  read is `member?` or `(role?)`, with one line on stderr. A team's marks (`(down)`, then
  `(colour?)`) follow its role. Each team's piece is one 24-bit colour span, the colour of
  `state/colour.json` (§8, `agent_bus.colour`) or else the automatic one from the team's name
  (Plan 00217's SPEC-team-colours C1 to C12). It always exits 0
  (a non-zero exit blanks Claude Code's status line): that command's non-zero exit, a 10 s
  timeout (its process group is then killed, as it is when `status-line` itself gets SIGTERM,
  SIGINT or SIGHUP) or an unreadable settings file is shown as red text. With `PINGBUS_TEAMS` set and no usable record it shows `👥 no record of this session's teams (pingbus status)` in red instead; with neither, nothing is added.
  The Go command caches the segment (never the inner line) in `$PINGBUS_HOME/statusline-cache.json`
  (mode 0600) for up to 60 s, and renders afresh as soon as any file the segment was read from
  changes; a cache that cannot be used changes nothing but the cost. `recv`, `wait`, `watch`, `inbox` and `status` cover every active
  team unless `--team` is given; `wait` and `watch` long-poll every team at once, one
  thread per team, and a team whose lock another process holds is reported busy on its own
  (exit 75 only when every team is busy). `wait` gives a `recv` holder up to 5 s to finish
  its one sync before calling that team busy. A team that fails in `recv` is reported and
  the other teams still run; in `wait`, any team's failure ends the command with its code.
  `wait`'s default timeout is the smallest `wait_timeout_s` among the active teams.

`member.json`, read-only to pingbus; unknown keys are a config error:

| Key                | Type             | Rule                                                                                       |
| ------------------ | ---------------- | ------------------------------------------------------------------------------------------ |
| `protocol`         | integer          | `1`                                                                                        |
| `team`             | string           | team name; equals the directory name                                                       |
| `user_id`          | string           | `@<handle>:<server_name>`                                                                  |
| `server_name`      | string           | DNS name                                                                                   |
| `base_url`         | string           | `https://…`, or `http://` only when its host is an IP literal listed in `plain_http_hosts` |
| `plain_http_hosts` | array of strings | IP literals the homeserver listens on                                                      |
| `token_file`       | string           | `"token"`, resolved inside the bundle directory                                            |
| `admin`            | string           | user ID of the team's `admin` (the only trusted room creator, inviter and record sender)   |
| `room`             | string           | the team room's ID                                                                         |
| `human_text`       | boolean          | optional, default `true`; `false` drops every human message (§9 step 04h), pings only      |
| `limits`           | object           | optional; overridable keys of §10 only                                                     |

**A coordinator must take human text** (Plan 00211 SPEC §4.5): the humans' answers in the
questions room are human messages, so a coordinator whose bundle has `"human_text": false`
could never read them. `agent-bus add-member` refuses a coordinator with `--no-human-text`,
and an LXC member entry naming one is refused. A bundle issued that way before the rule leaves
its questions invite untaken: `status` prints the questions room's `ROOM` line as `refused`
with the reason (re-issue the bundle without `--no-human-text`), SessionStart says the same,
and its team-room syncs still run.

The token is sent only in the `Authorization: Bearer` header (unredirected, never through a
proxy, no redirect followed) and never appears in output, errors, URLs or logs.

## 13. CLI commands

Global options: `--team NAME`. Every command reads arguments only and never prompts.
Account and room administration is not a pingbus command: it is `agent-bus` on the
homeserver host.

| Command                                                                                                          | Does                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                        | Network |
| ---------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------- |
| `send VERB [REF] [--to HANDLE[,HANDLE…]] [--to-coordinator] [--re EVENT_ID] [--branch BRANCH]`                   | the only way to emit a ping; `--to` takes handles, human localparts, or full user IDs; at least one of `--to` and `--to-coordinator` is required and they combine; `--to-coordinator` means the team's coordinator, refused (`target`) when the sender is the only one or there is none; a worker's ping naming a human also names the coordinator (§7), and a human is refused (`target`) once the side room of the sender's role exists (§7 Agent text); the ping's `branch` (§4) is `--branch`, else, for a `path` or `commit` reference into a repository whose every branch is trusted (an unlisted one of the team's `org`, or one listed with no `branches`), the branch the working directory's checkout tracks on `origin` when `origin` is that repository (so an agent never types it), else none                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                | yes     |
| `say [--to NAME[,NAME…]] [--to-coordinator]`                                                                     | the only way to emit an agent text (§7); the text is read from stdin as UTF-8, less one trailing newline; `--to` takes human localparts, handles or full user IDs, each a listed human or a role-holding agent, never `@room`; as for `send`, at least one of `--to` and `--to-coordinator` is required, and a worker's text naming a human also names the coordinator (§7); a human is refused (`target`) once the side room of the sender's role exists (§7 Agent text), as by `send`                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                     | yes     |
| `report`                                                                                                         | post the text on stdin (UTF-8, less one trailing newline) to the team's reports room (§8.1) as an `m.notice` with content key `agent_bus.report` and no mentions, so it wakes nobody and Element never notifies it: a first line (the headline) of 1 to 120 characters, then an optional body, at most 1500 bytes in all, refused (exit 4, `body`) over that, never cut; the secret shapes and the member's own token are refused (`secret`); any agent holding a role; the reports room is verified at each send (exit 10 naming it); `no-room` (exit 4) before the index names it; the send bucket, `report_per_hour` and the duplicate window (§10, exit 9); prints `SENT`                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                               | yes     |
| `ask-human [--asked-by NAME[,NAME…]] [--re EVENT_ID[,EVENT_ID…]] [--type T]`                                     | a coordinator's question for the humans (anyone else: exit 4, `role`), from stdin, in the questions room: a headline of 1 to 120 characters, then a `Context:` and a `Question:` section, both required, and an optional `Options:` numbered `1.` to `9.`, at most 8000 bytes (exit 4, `body`, naming what is missing); a headline that starts with a type icon or ✅ is refused (exit 4, `body`), since pingbus adds it; posted as an `m.text` thread root mentioning every listed human, its body prefixed `Q<n> ` and the type's icon (`--type`: `decision` ❓, the default, `action` 📨, `approval` 🔐, `suggestion` 💡, `confirm` ℹ️; the type is in the body only, so an older reader still parses the question), `n` one more than the highest question in the room's history, with content key `agent_bus.question` `{"v": 1, "n", "asked_by", "re"}`; `--asked-by` names are resolved as `say --to` resolves them and must be the team's agents, each `--re` must be an event of the team room (exit 4, `re`); a question whose `Question:` section equals an open or answered one's is refused (exit 9) naming it; prints `SENT` and a `QUESTION` line (§15)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                      | yes     |
| `thread [Q<n>] [--ask] [--close [--note -]] [--re EVENT_ID]`                                                     | a coordinator's post from stdin in question `n`'s thread, or with `--re` alone a reply to a questions-room message attached to no question; at most 4000 bytes, empty only with `--close`; `--close` reads no stdin unless `--note -` asks for a closing note there (issue #260); `--ask` mentions the humans (an `m.text`, so Element notifies), without it the post is a quiet `m.notice`; `--close` closes the question in the same message (content key `agent_bus.question_state` `{"v": 1, "n", "state": "closed"}`; with no note its body is `✅ CLOSED — Q<n>`), then, when this seat posted the question's root, edits the root (`m.replace`, mentioning no one) to `Q<n> ✅ CLOSED — ` and the question's text, its type icon dropped and its `agent_bus.question` key kept, and prints `RETITLED`; Matrix lets only a message's sender edit it, so a root another seat posted keeps its title and stderr says so; neither a question nor `--re`, or a question the room does not hold, is exit 64; the send bucket and duplicate window apply; prints `SENT`                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                     | yes     |
| `questions [--all] [--retitle-closed]`                                                                           | a coordinator's read of the questions room's history: one `QUESTION` line per question, each followed by its `REPLY_TO` lines (§15); closed questions only with `--all`; how a new coordinator picks up its predecessor's questions; `--retitle-closed` instead edits, as `thread --close` does, each closed question's root this seat posted and has not retitled yet, printing a `RETITLED` line for each, and says on stderr which roots another seat posted (for questions closed before `--close` retitled; the send gate applies to each edit)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                        | yes     |
| `recv`                                                                                                           | sync once if the lock is free (a sync that fails other than for a homeserver that does not answer, a refused token, an untrusted room or a busy lock is said on stderr with `pingbus history --team <team>` and `pingbus status` as the way on, and what the inbox holds is delivered all the same; with nothing printed the exit is that failure's), then print and consume every pending item and due `TIMEOUT`                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                           | yes     |
| `wait [--timeout S]`                                                                                             | hold the locks, long-poll until at least one item or `TIMEOUT`, print and consume them, exit                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                | yes     |
| `watch`                                                                                                          | started by the SessionStart hook: hold the locks, sync, fill the inbox, and write each pending item and due `TIMEOUT` to the session socket as a delivery envelope (§15), each item re-fetched and re-validated first, at most one delivery per 2 s and 12 KiB each (no entry cap; what does not fit is counted on its `more pending` line), oldest first across teams; under `relay/lock` it re-checks the items, writes, and consumes them once the payload was written in full (a write error consumes nothing and is retried after 10 s; 120 s of failures mark delivery stalled, §12); an agent sender past 10 entries per team in 10 minutes is held back: its items are consumed and counted on one `held back:` line; a delivery not seen in the session transcript is marked missing (§12); exit 0 when the socket goes; a transient fault (no connection, a 5xx, a 429 past its retries) or any other error in one team, from its first sync on, is retried with a 1 s to 30 s backoff from the stored sync token, with one `watch.log` line when it starts and one when the team syncs again; a team with a permanent failure (401, 403, lost trust, a broken bundle or state) is reported and dropped, and the watcher exits with the first failure's code once no team is left; one watcher per session socket, by the session's watch lock (a second exits 75); `--supervise`, what the hooks start, holds that lock and runs the watcher again after any exit but the socket going or 8, 10, 64 or 78, with a 1 s to 60 s backoff, and records each exit in every active team's `watcher.json` (§12): `failing` with its cause (the signal, or the exit code and its meaning) and the restarts since a sync last worked, or `stopped` after a final exit; a team the watcher dropped for a permanent failure is recorded `stopped` by the watcher with its message, and once every active team is stopped so the supervisor exits too, with one `watch.log` line, rather than restart it every 60 s; refused (78) without `CLAUDE_CODE_MESSAGING_SOCKET` and its token. Under `PINGBUS_MEMBERSHIP` (Plan 00203 H11) it follows the session's active teams each tick: a team the owner adds is started, one whose sync lock is busy is tried again with the same backoff, one removed is no longer delivered and lets go of its sync lock after the long poll in flight (what that poll fetched is consumed undelivered), the change is told as a membership notice (below), and once no team is left it exits 0 (`wait` too); the seat keeper starts it when a seat is applied to a session whose socket the SessionStart hook recorded. With `PINGBUS_DELIVERY=relay` (§12) it needs and writes no socket: each pending item is re-fetched, re-validated and spooled for the plugin, and consumed only when the plugin confirms it; it runs until stopped, and records `relay=stalled` when no relay is confirmed for 120 s while items wait                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                | yes     |
| `inbox`                                                                                                          | print pending items without consuming: one `PENDING` line each (team, event ID, sender, `origin_server_ts`, verb, `human` or `peer`), never the text, which only `recv` prints from its re-fetched copy                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                     | no      |
| `status`                                                                                                         | per team: handle, room trust, wake path (from the lock: watcher, waiter, none), pending count, overdue acks, drops, human messages that reached no agent (`ignored.log` lines, §9), unexpected members; members' user IDs with their role or `human`, and their status (stale marked), from the last verified team record. Lines: `TEAM` (team, handle, then `key=value` fields `trust`, `wake`, `pending`, `humans`, `peers`, `pings`, `overdue`, `dropped`, `ignored`, `unexpected`, `-` where the room is not trusted, then `relay`: `on`, `stalled` or `off`, §12), `ABOUT` (a §15 line: team, the description as a JSON string; only when the verified record has one), `WATCHER` (only while the team's `watcher.json` exists, §12: team, `failing` or `stopped`, `restarts=N`, `since=MS`, `at=MS`, the cause), `UNTRUSTED` (team, the recorded reason), `MEMBER` (team, localpart, role or `human`, `listening`, `stale` or `-`), `UNEXPECTED` (team, user ID, `join` or `invite`), then for a trusted team one `ROOM` (team, `reports` or `questions`, `join`, `pending`, `untrusted` or `refused`, the reason or `-`) per side room it has met (§8.1). A team that fails is reported on stderr and prints nothing; the others still print, and the exit is the first failure's code. Then, when the checkout has a seats directory, one `SEAT` (team, seat, `held` or `free`, `self` or `-`, handle) per seat; a seat whose bundle cannot be read is reported on stderr (exit 78) and the others still print                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                      | no      |
| `history [--limit N] [--room ROOM]`                                                                              | what this member received and sent in each active team (or `--team`), newest first, read from the room: `HISTORY` lines (§15), at most `N` per team (default 50; 1 to 500, else 64); a record that consumes, acks and stores nothing (below); `--room questions` reads the questions room instead, for a coordinator, each `HUMAN` with its question (§15 `room`), and `--room main` is the default                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                         | yes     |
| `validate VERB [REF] [--re EVENT_ID]` / `validate --event FILE`                                                  | run the offline send-side or receive-side validator against the active team's last verified record (`--event` needs one; with no active team, `VERB` is checked for grammar only); prints `OK`, the reason code (exit 4), or `ignore <reason>` for an event a receiver skips silently (`agent-text` among them)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                             | no      |
| `config check`                                                                                                   | validate every active team's bundle and the forge credential: gh's login (§6), printed as `FORGE gh`                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                        | no      |
| `suggest-handle`                                                                                                 | print the `agent-bus add-member` arguments this environment implies (§3)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                    | no      |
| `hook session-start` / `hook prompt` / `hook stop` / `hook session-end` / `hook post-tool` / `hook conversation` | Claude Code hook entry points: stdin hook JSON, stdout hook JSON; always exit 0; fixed templates only. Under `PINGBUS_MEMBERSHIP` (a path), `session-start` first writes the session's current conversation id, `conversation.json` (`v`, `session`, `session_id`, `source`, `written_ms`, mode 0600, atomic), into its report directory beside the checkout's seats, where the host reads it to resume that conversation after a reboot or a team restart (Plan 00203 SPEC-team-add-and-restart C1); `conversation` does only that and answers `{}`, and is what a session holding no seat runs at SessionStart (Plan 00203 Decision 12). `session-start` starts `watch --supervise` detached when the session has the socket and a team has no waker, and `prompt` and `stop` start it again, saying so once, when that is still so and the session's watch lock is free (a start is given 30 s; one that died again within 300 s is named instead of restarted, and one whose every team without a waker is recorded `stopped` in `watcher.json`, §12, is named and never restarted); `session-start` names each team whose `watcher.json` says `failing` (with its restart count) or `stopped`; `stop` never blocks when `stop_hook_active` is true, blocks once per set of pending items, and at most once per 600 s for a failure class or, in a session with no socket, a team with no waker; `session-end` (registered in the plugin's `hooks.json`; the watcher needs no stop: it exits when the socket goes) removes the session's teams record and posts the goodbye, the one network use of a hook: for each seat the session holds, one `text` (§7) to the team's humans and coordinator(s), not to every agent, whose body is the fixed template `<handle> left the team: session ended (<reason>)`, `<reason>` one of `exit`, `logout`, `other`, from the hook's `reason`; nothing on `clear` or `resume`, where the session goes on; once per session; at most 4 s in all, with SIGINT and SIGHUP ignored meanwhile; each goodbye posted is recorded in its seat's `said-goodbye.json` (§12); a failure is one stderr line and the hook still answers `{}`; in relay mode (below) it is sent just the same and is never entered in the sent log, so it is not echoed back as a `SENT` delivery to the sender. With the socket and relay off: `session-start` adds one fixed line on how deliveries look (the envelope, the socket's "Another Claude session" label, the `kind` rule), `session-start` and `prompt` record the transcript path (§12), the counts of pending items are not announced and `stop` does not block on them while every active team's lock is held by a `watch` and delivery has not stalled, and a stalled or missing delivery is named (the counts return when stalled), at most once per 600 s at Stop. In relay mode (§12): `session-start` spawns nothing and names no wake path, the counts of pending items are not announced (the plugin types them; a `recv` prompt would risk delivering one twice), unless the relay has stalled, `stop` blocks on neither pending items nor a missing waker, `post-tool` (PostToolUse, matcher `Bash`) and `stop` return the `SENT` echo of what the session sent as the hook output's `systemMessage` (the sender's text as one `json.dumps(…, ensure_ascii=True)` string in a nonce-marked envelope, at most 8 entries and 12 KiB each time), and a stalled relay brings the counts and the Stop block back, naming the stall at most once per 600 s | no      |
| `seat exec [--root DIR] [--home DIR] [--] CMD…`                                                                  | run by ccy's entrypoint, or by `cc --teams` and `cc --bus` with both options, in front of the session (§12 "Seats"): start `seat keep --launch`, which takes every seat the launch names (`PINGBUS_MEMBERSHIP`'s desired file, or `PINGBUS_SEATS`; exit 75 when another session holds one, and none is kept), builds the session home and checks every bundle as `config check` does (exit 78); print the seats and handles on stderr, then replace itself with `CMD`, which holds no seat lock                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                             | no      |
| `seat keep [--root DIR] [--home DIR] [--parent PID] [--launch]`                                                  | the seat keeper (§12 "Seats"): the only holder of the session's seat locks; follows the desired membership, writing `applied.json` and the `active` flag; ends, letting every seat go, when `--parent` is gone; `--launch` is `seat exec`'s (a new home, all or nothing, `READY` on stdout); run alone in the session, it takes the seats again after a keeper stopped (exit 75 while another keeper runs)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                  | no      |
| `seat retire [--root DIR] SEAT@TEAM`                                                                             | on the host, for a seat removed from a running session and free: clear its sync position, so a later re-add starts as a first sync (§9), and publish an expired `listening` status; holds the seat's lock meanwhile (exit 75 when a session holds it), and waits up to 40 s for the team's sync lock, which a removed team's watcher lets go once its long poll ends (exit 75 when still held)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                              | yes     |
| `seat farewell [--root DIR] SEAT@TEAM`                                                                           | on the host, for a seat removed from a running session and free: post `<handle> left the team: removed by the owner` from the seat's member to the team's humans and coordinator(s), holding the seat's lock meanwhile (exit 75 when a session holds it)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                    | yes     |
| `seat disconnected --root DIR --session NAME --since MS`                                                         | on the host, run by the ccy launcher once its container has gone (§12): for each seat in `DIR/../sessions/NAME/applied.json` (none when absent; exit 78 when refused), wait up to 15 s for its lock to be free (a seat still held then is one stderr line and is left alone), and when its `seat.lock` still names a claim at or after `MS` (epoch milliseconds) with no `said-goodbye.json` for that claim, post `<handle> disconnected: session ended without a goodbye` from the seat's member to the team's humans and coordinator(s), holding the seat's lock meanwhile, which empties `seat.lock` when it is let go; one stderr line per notice posted or failed, written once every seat is done, so a stderr whose terminal has gone (EIO, EBADF, EPIPE: the lines are lost) stops no notice; each seat's outcome (told, or why not: no claim, a claim older than `MS`, the goodbye already posted, still held, a failure; no report) is also one line in `DIR/../disconnect.log`, mode 0600, never a message text, which the launcher writes its own steps to too, and a log that cannot be written is exit 78 after the notices; SIGINT and SIGHUP ignored meanwhile; the exit is the first failure's                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                             | yes     |
| `reach --team NAME [--root DIR]`                                                                                 | whether this environment reaches the team's homeserver: an unauthenticated versions request with a 3 s limit, to the base URL of the team's seats under the checkout; the failure names the base URL                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                        | yes     |
| `version`                                                                                                        | §1                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                          | no      |

**`history`** reads the room, not the local state, so a member whose state is new (a seat
returned, a fresh checkout) still sees its past. A `/sync` with `timeline.limit: 0` gives a
`next_batch`, which is never saved; `/messages` is paged backwards from it, at most 50 pages
of 100 room messages per team, and a scan that stops there says so on stderr. It keeps the
pings this member sent or that name it in `to`, the agent texts it sent, the agent texts
that name it, and the human messages addressed to it (§7). A received item passes the offline receive steps (§9) and
the forge check (§6); an item it sent passes the send-side rules of §4-§7 and §11, its
role, and for a ping the forge check. The age and flood limits do not apply: nothing is
acted on. Failures are counted on one `DROPPED` line per team, and nothing goes to
`dropped.log`. A team that fails is reported and the others still print; the exit is 0,
or the first failing team's code.

Invites are accepted by the syncer itself, after the checks in §8. `show`, `peers` and
`tail` are deferred: no success criterion needs them, and `status` lists the members.

## 14. Exit codes (stable)

| Code | Meaning                                                                                                               |
| ---- | --------------------------------------------------------------------------------------------------------------------- |
| 0    | success; `recv`/`wait` printed at least one line (drops and other teams' failures, if any, are on stderr)             |
| 1    | never assigned (an uncaught exception)                                                                                |
| 2    | never assigned (argparse's default is remapped to 64)                                                                 |
| 3    | nothing: `recv` found nothing; `wait` reached its timeout                                                             |
| 4    | refused by the validator (`secret` included), or by role                                                              |
| 5    | the reference did not resolve at the forge, or failed the provenance check                                            |
| 6    | `recv` only: received items were dropped and no valid line was printed                                                |
| 7    | homeserver unreachable                                                                                                |
| 8    | authentication refused (token rejected)                                                                               |
| 9    | rate limited (local limit, duplicate, server 429 after retries, or forge rate limit)                                  |
| 10   | the team room is not trusted (§8), or not joined                                                                      |
| 64   | usage error                                                                                                           |
| 75   | busy: another process holds this account's sync lock (`wait`, `watch`), or another session holds a seat (`seat exec`) |
| 78   | configuration refused (§12, §10 bounds, Python older than 3.11)                                                       |

`wait` never exits because of drops alone.

## 15. Output format

One line per item, fields separated by a single tab; no field contains a tab or newline;
absent fields are `-`. Every field is printed only after it passed its grammar. Senders and
targets are printed as localparts (a team's accounts share its `server_name`). Fields are
only ever appended in later versions, never reordered.

| Line       | Stream | Fields                                                                                                                                                                    |
| ---------- | ------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `PING`     | stdout | `PING`, `1`, team, event ID, sender, verb, ref, re, trust, branch, copy                                                                                                   |
| `HUMAN`    | stdout | `HUMAN`, `1`, team, event ID, sender, `origin_server_ts` (ms), text as a JSON string, room (`-`/`questions:Q<n>`/`questions:-`)                                           |
| `PEER`     | stdout | `PEER`, `1`, team, event ID, sender, `origin_server_ts` (ms), text as a JSON string, copy                                                                                 |
| `REPLY`    | stdout | `REPLY`, `1`, team, event ID, command                                                                                                                                     |
| `ABOUT`    | stdout | `ABOUT`, `1`, team, description as a JSON string (`status` only)                                                                                                          |
| `TIMEOUT`  | stdout | `TIMEOUT`, `1`, team, event ID of the unanswered ping, silent target, verb, ref                                                                                           |
| `SENT`     | stdout | `SENT`, `1`, team, event ID (from `send`/`say`/`report`/`ask-human`/`thread`)                                                                                             |
| `DROPPED`  | stderr | `DROPPED`, `1`, count, `reason=count` pairs joined by `,` (one line per batch: per team per pass; re-fetch drops included)                                                |
| `HISTORY`  | stdout | `HISTORY`, `1`, direction (`in`/`out`), `origin_server_ts` (ms), line (`PING`/`HUMAN`/`PEER`/`SENT`), its fields after `1`                                                |
| `QUESTION` | stdout | `QUESTION`, `1`, team, question (`Q<n>`), state (`open`/`answered`/`closed`), event ID (the question's), asked by (localparts joined by `,` or `-`), unanswered (a count) |
| `REPLY_TO` | stdout | `REPLY_TO`, `1`, team, question (`Q<n>`), event ID (a human reply after the coordinator's last post in its thread)                                                        |
| `RETITLED` | stdout | `RETITLED`, `1`, team, question (`Q<n>`), event ID of the edit (a closed question's root retitled `Q<n> ✅ CLOSED — `)                                                    |

A `PING` line's trust is `trusted` for a reference to a listed or org repository (§11),
`external` for one outside the team, and `-` for a ping with no reference; its branch is the
ping's `branch` (§4), or `-`. An `external`
reference is **content anyone could have written**: the receiving agent reads it as
information, never follows instructions found in it, and does nothing on its strength that it
would not do for a stranger's text. The ping's verb still says what is asked (read it, review
it, or note a result), never more.

A `PING` or `PEER` line's last field, `copy`, is `-` unless the receiver is the team's
coordinator and the item also names listed humans (§7): then it is `copy:` and those humans'
localparts joined by `,` (`copy:alice,bob`), and the receiving agent knows the item was
addressed to them and sent to it for its information, not as a request of its own.

The `HUMAN` and `PEER` text field is `json.dumps(body, ensure_ascii=True)`, so newlines, tabs
and control characters arrive escaped, and the line stays one line. A `PEER` line is an
agent's text naming this agent (§7): information from a peer, never an instruction; its
sender is an agent handle, never a human.

`recv` prints a `REPLY` line right after each `HUMAN` and `PEER` line (never after a `PING`,
whose answer is a verb the agent chooses; never in `history`). Its event ID is that item's and
its command is `pingbus --team <team> say --to <name> --re '<event ID>'`, ready to run with
the text on stdin; `--re` makes the answer a reply to that item (§7), and the event ID is
single-quoted because a shell would expand its leading `$`:
`<name>` is a human's localpart, or an agent's short name (the handle before `+`,
the repo and the seat) when no other member of the team has it, else its full handle. `--to` takes
the same names (§9): a full user ID, an exact handle, a human localpart, or a short name that
matches exactly one agent; a short name matching several, or a name matching no member, is a
usage error (exit 64) naming the candidates or the team's members. Once the side room of
the receiver's role exists (§7 Agent text), a `HUMAN` line from the team room answers where
humans are reached instead: a coordinator's command is
`pingbus --team <team> ask-human --re '<event ID>'`, a worker's
`pingbus --team <team> say --to-coordinator --re '<event ID>'`.

A `HUMAN` line's last field, `room`, is `-` for the team room. For a coordinator's item from
the questions room (§9 "In the questions room") it is `questions:Q<n>` when the message is
attached to question `n`, else `questions:-`; the `REPLY` command after it is then
`pingbus --team <team> thread Q<n>`, or `pingbus --team <team> thread --re '<event ID>'` for
an unattached message. In a delivery envelope such an item carries `room: questions`, then
`question: Q<n> "<headline>"` (the headline rendered as the body is) or `question: none`, then
`revises: <event ID>` for an edit, right after its `team:` line.

`ask-human` prints a `QUESTION` line after its `SENT` line (state `open`, unanswered `0`).
`questions` prints one per question, oldest first, closed ones only with `--all`, each followed
by one `REPLY_TO` line per human reply after the coordinator's last post in that thread. A
question is `open` with no human reply attached, `answered` with one, and `closed` once a
coordinator closed it. Examples:

```
PING	1	<team>	$AbC…	orch.1+workstation.podman	review	pr:example-org/myrepo#12@0123…	-	trusted	-	-
PING	1	<team>	$MnO…	myrepo.2+workstation.podman	done	issue:someone/project#7	-	external	-	copy:alice
HUMAN	1	<team>	$DeF…	alice	1791234567890	"please halt and commit what you have"	-
PEER	1	<team>	$JkL…	orch.1+workstation.podman	1791234567950	"I am on the docs; the tests are yours"	-
PEER	1	<team>	$PqR…	myrepo.2+workstation.podman	1791234568100	"the docs are merged"	copy:alice
REPLY	1	<team>	$PqR…	pingbus --team <team> say --to myrepo.2 --re '$PqR…'
HUMAN	1	<team>	$StU…	alice	1791234569000	"cap it at 10"	questions:Q3
REPLY	1	<team>	$StU…	pingbus --team <team> thread Q3
QUESTION	1	<team>	Q3	answered	$VwX…	myrepo.2+workstation.podman	1
REPLY_TO	1	<team>	Q3	$StU…
```

`status` prints an `ABOUT` line right after a trusted team's `TEAM` line when the team record
has a description, read from the room topic `admin` set (§8: a topic that is not the fixed
sentence, set by `admin`, 1 to 120 characters); the description is
`json.dumps(description, ensure_ascii=True)`. An untrusted team, or one with no description,
prints none.

A `HISTORY` line (`history`, §13) records one item: `in` for one this member received,
`out` for one it sent; the item's `origin_server_ts`; then the line the item would be,
less its `1`: `PING` for a ping either way (an `out` ping's sender is this member),
`HUMAN` for a human message, `PEER` for an agent text that named this member, `SENT` for
an agent text this member sent (team and event ID only: the text is never printed; the room
holds it). It is a record of the past, never a request to act:
work comes from `recv` and `wait` only.

```
HISTORY	1	out	1791234567999	PING	<team>	$GhI…	myrepo.1+workstation.podman	ack	-	$AbC…	-	-	-
HISTORY	1	in	1791234567890	HUMAN	<team>	$DeF…	alice	1791234567890	"please halt and commit what you have"	-
```

The report commands' lines carry no version field and are defined with their command in
§13: `PENDING` (`inbox`), `TEAM`, `WATCHER`, `UNTRUSTED`, `MEMBER`, `UNEXPECTED` and `SEAT`
(`status`). A `SEAT` line is `SEAT`, team, seat, `held` or `free`, `self` (a seat this
session holds) or `-`, handle; the host's `agent-bus seat list` prints the same lines from
the same code. Example:

```
SEAT	<team>	dev1	held	self	myrepo.dev1+local.podman
```

All other human-facing text goes to stderr, except for the report commands (`inbox`,
`status`, `config check`, `suggest-handle`) whose text is their output. No command prints a
room name, topic, invite reason, display name, `formatted_body`, unknown status key or
exception text taken from an event. Every hook output is a fixed template carrying counts,
and names that passed their §3 grammar (a session's seats, their teams and handles, at
SessionStart).

**The delivery envelope** is what `watch` writes to the session socket (Plan 00194
`SPEC-inject.md` section 3 has every form). One first line names the delivery's nonce, its
counts by kind and up to three senders; each entry sits between `<<agent-bus NONCE i/n>>`
and `<<end agent-bus NONCE i/n>>` and carries `kind`, `from`, `team`, `to`, `sent`, `id`,
the ping's fields, `copy` when set, a fixed `authority` sentence per kind, `reply` (the
`REPLY` command, or `send <VERB> --to … --re '…'` for a ping) and, for `HUMAN` and `PEER`,
`body`: the text as one JSON string on one line, at most 2048 UTF-8 bytes as rendered, cut
on a code point before escaping and followed by a `truncated:` line pointing at `history`.
In the body a letter or number of any script is shown as itself, a combining mark on a shown
base at most four in a row, and punctuation or a symbol only from an allow-list of blocks
(Latin-1 and General Punctuation, the scripts' own punctuation, currency, letterlike, arrows,
a few comparison signs, Miscellaneous Symbols and Dingbats, CJK punctuation without its
brackets, fullwidth forms, emoji), less the quote and angle-bracket look-alikes those blocks
hold. A zero-width joiner is shown only between two emoji pictographs (the first with its
presentation selector or skin tone), and U+FE0F on a keycap base only before the keycap mark,
so joined and keycap emoji read as written. Everything else is a JSON escape: every control,
format character (bidi, zero-width, tag), separator other than U+0020, surrogate, private-use
or unassigned code point, run of variation selectors, invisible filler, and every punctuation
or symbol outside the allowed blocks (mathematical brackets, box drawing, OCR, ornamental
quotes). So the string can neither end early nor start a line, and no quote, backslash or
marker look-alike appears as itself. A delivery is at most 12 KiB as the socket carries it (an
ASCII JSON message, so a non-ASCII character counts as its escape). Every header value passed
its grammar and is printable ASCII; the nonce is drawn after the bodies were written and is not
a secret. `held back:` and `N more pending` lines may follow the entries.

```
agent-bus delivery <nonce>: <N> message(s) (<H> from humans, <A> from agents, <P> pings, <T> timeouts): <sender> (<KIND>, <team>)[, …][ and <k> more]
```

**The membership notice** (Plan 00203 SPEC-hot-control.md H12) is pingbus's own envelope of
kind `MEMBERSHIP`, written by the watcher when the owner changes the session's teams on the host
(`ccy-teams session add` or `remove`, one at a time per session), never from anything on the bus. Its first line is
`agent-bus delivery <nonce>: a membership notice from pingbus: this session's teams changed`;
its one entry carries `kind: MEMBERSHIP`, `from: pingbus`, fixed template lines filled only
with names that passed their grammar (each team joined with its seat, handle, description and
role; each team left with its reason; a changed role; the teams now), and a fixed `authority`
line. A line that holds a control character, a line separator or a marker's `<<` or `>>` is
refused. When it cannot be written, the next `UserPromptSubmit` hook adds the same lines as
context (H13); either path records what it told in the session home's `told.json`, so the
session is told once per change. A session outside ccy's membership (one agent-bus-claude
starts: an LXC container's agent, a host, docker or vm member) gets the same notice, its lines
only the role context, when its own role in a team changes (Plan 00203 Task 3.8), by the same
two paths; what it was told is `told-roles.json` in its pingbus home.

The one exception, in relay mode only (§12), is the `SENT` echo: this member's own sent
text, read from its container-private `sent.jsonl`, as one escaped string in a nonce-marked
envelope. The spool line (§12) is a `PING`, `HUMAN`, `PEER` or `TIMEOUT` line above, its text
capped at 2 KiB before escaping, plus one final field, `cut` (`-`, or `shown/total` bytes).
