# Plan 00271: teamchat linked digest

**Status**: In Progress
**Created**: 2026-12-01
**Owner**: dev
**Priority**: Medium

## Overview

The owner, 1 Dec (verbatim, relayed by the coordinator): "the links worked well - lets get this
baked into the coordinator docs/skills and supported by ccy tooling somehow. Reports with
message/thread links should be used extensively to help human stay on top of things. Report
channel is the best place for this and a report shoudl be generated on demand or otherwise at
least once per day when it make sense".

And on issue #450, 1 Dec 16:36Z (verbatim): "the digest is good - lets get this properly added to
the coordinator rules/skill - the <team B> and other team coordinators need to use the same
approach" (a team's name replaced by a placeholder: this repository is public).

A coordinator posted a hand-made digest of waiting threads to the reports room, each line a
`matrix.to` permalink, and the owner confirmed Lightning opens them. This plan makes that a
standing practice in the generic coordinator skill, gives every coordinator the room ids it needs
to build the links, and then makes the linked digest a teamchat verb. It covers the whole of issue
#450.

## Goals

- The generic coordinator skill carries "Status digests to the human" (where, shape, size, links,
  truth), so a coordinator on any team follows it with no project-layer text.
- An agent verb prints each of the team's rooms' ids, so no coordinator needs a human to copy a
  room link.
- `teamchat questions --digest` posts the linked digest itself, in numbered parts, never cut.

## Non-Goals

- An issue tracker for thread-type comms (Task 4.1 records it as an option for the owner; nothing
  is built).
- A timer or daemon that posts on its own: "at least once a day" is the coordinator's duty in the
  skill; a scheduled post can follow if the practice proves it is needed.

## Tasks

### Phase 1: the practice and the room ids (ship first)

- [x] ✅ **Task 1.1 (issue item d)**: The generic coordinator skill gains "Status digests to the
  human", a subsection of section 4 "Writing for a human", as the issue's last comment specifies:
  where (the reports room by `teamchat report`, on demand and at least once a day while anything
  waits), shape (bold point, one line per item with emoji, plain title and permalink, findings by
  severity each handed to someone, the human's action or "Nothing for you to do" last), size
  (numbered parts on exit 10, code body), links (the `matrix.to` form, ids from Task 1.2) and truth
  (section 7). Section 3 says a digest links to threads but asks nothing. Written in the kit's
  `coordinator.txt` and its byte-identical plugin copy (`TestThePluginSkillCopiesAreTheKits`).
- [x] ✅ **Task 1.2 (issue item c)**: `teamchat status` prints each room's id. The verb chosen is
  `status`, not the digest: status already prints one `room` record per room of a verified team
  (`member/engine/status.go` `memberRecords`, `questionsRoomRecord`, `reportsRoomRecord`) from the
  roster (`proto.SideRooms`) and the seat's main room (`proto.Anchors.MainRoom`), while the digest
  prints only a `sent` record and posts as a side effect. The `room` record
  (`member/records/records.go` `Room`) gains `room_id` (null where the roster names no such room)
  and `server` (the team's server name, the link's `via`). Test first.

### Phase 2: the linked digest verb (issue item b)

- [x] ✅ **Task 2.1**: `teamchat questions --digest` (now `member/engine/digest.go`
  `digestLines`) gives each waiting question its permalink to the question's thread
  (`https://matrix.to/#/<questions room id>/<question event id>?via=<server>`), its number,
  headline and age; no question text beyond the headline. Test first. The report follows the
  coordinator skill's shape: a bold headline, one ❓ line per question with its link behind the
  words "open thread" (`[open thread](<link>)`, so no id shows; teamchat's markdown has no
  linkify), and "Answer each in its thread" last.
- [x] ✅ **Task 2.2**: Parts, never cuts: the digest splits into numbered parts (`1/N`), each within
  the report body limit (`proto.MaxReportBody`), at line boundaries, replacing today's
  `and K more` cut; a single over-long line is refused naming the question. Tests at the boundary.
- [x] ✅ **Task 2.3**: When it posts: on demand, and decide whether a post is skipped when the
  waiting set has not changed since the last digest, so the room is not flooded; the decision and
  its reason are recorded here. **Decision: no skip.** The verb posts only when a coordinator runs
  it, and the skill asks for one at least once a day while anything waits: an unchanged set is
  exactly the reminder that daily post exists to give, so skipping it would defeat it. The room is
  already guarded: nothing waiting posts nothing, an identical part within a minute is refused
  `duplicate`, and every part spends the team's `report_per_hour` (6). Before the first part,
  every part's admission (the report window, the duplicate window and the send bucket) is run in
  order over a copy of the store (`engine.admitsAll`), so a digest some part of which a limit
  would refuse is refused whole (14 report-rate, 14 rate, 15 duplicate), and one of more parts
  than the hour or `send_burst` allows at all is 10 body: the room never holds half a digest
  from a refusal the verb could foresee (Task 2.5). No state is added to the store for it.
- [x] ✅ **Task 2.4**: The help text, records and exit classes follow the existing verbs; the
  teamchat skill (`skill.txt` and its plugin copy) and the coordinator skill's closing line on
  `--digest` say the digest carries links.
- [x] ✅ **Task 2.5 (QA review 261201)**: The review's should-fix items and nits: the digest's
  whole check covers every limit, not the report window alone (rule
  `project_multipart_send_unchecked`, CLAUDE/GoProjectRules.md); the HTML each line's link
  reaches the human in is tested; the link sits behind "open thread"; Plan 00209
  DESIGN-questions-v2.md 2.6 describes the parts; the dropped goals are journalled (Task 2.6,
  Task 3.3); the wait figure and the "(not posted yet)" line are tested. Report:
  `subagent-reports/261201-review-fixes.md`.
- [x] ✅ **Task 2.6**: `teamchat permalink '<id>'` (not `link`, which names the keeper's link
  process) prints the `matrix.to` permalink of a message this member holds a record of: one
  delivered to it, pending or dropped, a say or ping it sent in main to an agent, or, for the
  coordinator, a question or folded human post in its index (its room from that record, the
  team's server as `via`, encoded as the digest encodes it). A report, a thread post or a say to
  humans alone has no record, so it is refused with the hand-built route. Dropped by the 19:31Z
  revision with no recorded reason, restored here (journal, review fixes). Tests:
  `member/engine/permalink_test.go` (each record's room: ledger in main, questions and reports,
  pending, dropped, own send; the digest's link; a folded human post; an unknown id; another
  seat's question; `--team` naming another team is exit 64; a room the roster drops is exit 22; a side room
  before the roster; no questions room yet). Review: `subagent-reports/261202-review-link-verb.md`.

### Phase 3: the owner's checks and options

- [ ] ⬜ **Task 3.1 (issue item a, owner task, physical)**: The owner checks, by hand, whether
  Lightning opens a `matrix.to/#/<room>/<event>` link in the app, jumps to the event, and opens its
  thread when the event is a thread root or reply, on the pinned Lightning version and on 0.10.7
  or later if that differs. Recorded on issue #450 and here. (The owner reported on 1 Dec that the
  hand-made digest's links worked; the per-version check is still open.) **Owner, 5 Dec 17:01Z:**
  "your links are to room messages not thread messages". A link to a question's root event shows
  it in the room timeline, not in its thread. A link to a reply inside the thread does open the
  thread (the owner tested one, 5 Dec: "yes that opens the thread properly - this is the style
  you must enforce for all links"). The owner says question threads are created with a first
  thread message, so a question normally has such a target; `digestLines` (`digest.go`) still
  links the root for a question with no thread post, and Task 3.4 must keep a fallback for that
  case. Task 3.4 builds it.
- [x] ✅ **Task 3.2 (issue item e, owner decision only)**: The owner's longer-term option is
  recorded only, not built (owner, 5 Dec, "all recommended"; JOURNAL 5 Dec, 172236Z). Keep Matrix for
  chat, and carry thread-type comms with a lifecycle (open, waiting, closed) in a lightweight
  tracker such as a self-hosted Forgejo.
- [x] ✅ **Task 3.3 (owner decision)**: No grouping for now. The digest stays one flat list, longest
  waiting first (owner, 5 Dec, "all recommended"). "Can wait" and "in flight" need facts the
  question index does not keep, so grouping would need that first.
- [ ] ⬜ **Task 3.4**: Make every link to a question open its thread: link the newest message in
  the thread, never the root event. The owner widened it (5 Dec): "teamchat itself shoudl do work
  deterministicly and we need to give agents/coordinator a terse syntax they can use to generate
  messages which teamchat then formats properly for humans ... come up with some opinionated
  markdown syntax that agents can use and teamchat validates then converts". So it is an agent
  markup: terse tokens (a question, a message, a GitHub issue, pull request, commit or run, the
  status emoji) that teamchat resolves before sending, refusing a message whose token does not
  resolve or which carries a raw id or a hand-written link; `--digest` uses the same converter.
  Design and acceptance: lts-agentic-teamchat issue 63. Built in the teamchat repository. Until
  it ships, a coordinator builds each link by hand to the newest message in the thread.

### Phase 4: release and proof

- [x] ✅ **Task 4.1**: Version bumps for every image change (ccy and container: the skill and
  teamchat are in the image), the changelog, and `play-claude-yolo.yml` and `play-teamchat.yml`
  in `meta-deploy.list`; through CI to F44. Phase 1 is on F44 at `49d119aa5` (CI run
  46735316324 green), as ccy 3.124.88 / container 2.84.97 (the skill) and 3.124.89 / 2.84.98
  (the room ids) in F44's own numbering; both plays were already queued. Phase 2 is on F44 at
  `88793fb2f` (CI run 46747039619 green), as ccy 3.124.90 / container 2.84.99. F44 has no test
  holding the plugin's skill copies to the kit's yet (`TestThePluginSkillCopiesAreTheKits`, kit
  `text_test.go`, came with v2-smoke's `65d98f638`, Plan 00265 R17); it reaches F44 with the
  next v2-smoke batch. Task 2.5's fixes are on F44 at `585e747d7` (CI run 46756076444 green),
  as ccy 3.124.91 / container 2.84.100. Task 2.6 (`e1b561cec`, ccy 3.124.169 / container
  2.84.141 on v2-smoke) reached F44 with the v2-smoke landing, as did
  `TestThePluginSkillCopiesAreTheKits`; the skills on F44 still teach `--digest`'s links and
  `permalink`. Nothing of this plan's image changes is unbumped or off F44, and both plays have
  since been deployed on the laptop (its run of 5 Dec, ccy 3.124.674) and left the queue; the
  proof is Task 4.2's.
- [x] ✅ **Task 4.2**: Proof run: after the deploy, a coordinator posts a real digest to the
  reports room following the skill; its ids are recorded here, and the owner can open each link.
  Posted 5 Dec at about 01:50Z with `teamchat questions --digest`, in two parts:
  `$xqaaF0lnybrYzHA4bId0N4uR_3xJ63493MPTaCvPU5c`, `$ZzsmZ2D7BwSjn9fn4vJtr16IA0xTQp6uGQrhKVdRwlA`.
  The owner opened the links: each opens its question in the room, not its thread (Task 3.4).
- [x] ✅ **Task 4.3**: `qa-reviewer` on the plan's diff. No findings for this plan (scope 3 of
  [261203-qa-review.md](subagent-reports/261203-qa-review.md), a review shared with Plan 00269
  Task 4.1): Task 2.6 on F44, the skills teach `permalink` and the linked `--digest`, the
  changelog has every bump, both plays queued. A pass after Task 4.2's proof run is owed only if
  that run changes code.

## Success Criteria

- [x] The skill text ships to F44 (`49d119aa5`).
- [ ] A coordinator on another team follows the skill with no project-layer text.
- [x] `teamchat status` prints every room's id and the server name (on F44 at `49d119aa5`).
- [ ] A released teamchat posts a linked digest in numbered parts, never cut.
- [ ] A real digest with working links.

## Delivery & Milestones

- Phase 1 first (the skill and the room ids), then Phase 2. Phase 3 is the owner's, at any time.
