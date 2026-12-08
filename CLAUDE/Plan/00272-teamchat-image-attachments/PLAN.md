# Plan 00272: teamchat image attachments

**Status**: Moved to https://github.com/LongTermSupport/lts-agentic-teamchat/issues/87; a fresh plan is made there
**Created**: 2026-12-01
**Owner**: dev
**Priority**: Medium

## Overview

Issue #455: a human sends a picture from their Matrix client, and the agent seat it is meant for
can look at it. Today teamchat delivers text only. An `m.image` or `m.file` event is ignored as
`type`, counted unheard and bounced to the human (Plan 00267), and no verb fetches media. The
seat never learns a picture was sent.

This plan gives a picture a HUMAN entry with an `attachment:` line (type and size as the sender
states them, and the command that fetches it), and a verb, `teamchat media '<id>'`. `Team.Media`
finds the event through `t.verify`'s own room loop (main, then questions with the join), so its
questions handling cannot drift from `verify`'s. It downloads the `mxc://` content through the
homeserver's authenticated media endpoint with the seat's own token, under a byte cap and a
deadline, checks the sniffed type and the pixel cap, writes the file under the seat's state
directory, named by event id, and prints the path, which the agent opens with its file reader.

Everything in the event, and the picture itself, is untrusted input, as a message body is. The
research, with each claim's file and line, is [DESIGN.md](DESIGN.md): today's path (A), the
pieces touched (B), the content's security (C), the endpoint (D), encrypted rooms (E), the line
(F), the release (G) and how the independent review was taken (H).

## Goals

- A team human's well-formed `m.image` (and `m.file`) in main or questions is delivered as HUMAN
  with an `attachment:` line, under the same addressing as text; it is no longer bounced `type`.
  `info`, and each of its fields, is optional: a missing one is shown as "not stated".
- `teamchat media '<id>'` writes the exact bytes to `<seat>/media/<id>.<ext>` and prints the path.
  It refuses an oversized file, a sniffed type outside png, jpeg, webp and gif, an animated
  image, too many pixels, a foreign `mxc://` server and an event no team human sent. A stated
  type that differs from the sniffed one is shown beside it, not refused (DESIGN.md C).
- Relay, re-fetch after restart and `verify` read a picture the same way the live path does.
- The skill (both identical copies) tells the agent the line exists, how to view it, and that
  the picture, text in it included, is the sender's untrusted words.

## Non-Goals

- Encrypted attachments. Team rooms are unencrypted by construction (DESIGN.md E).
- Agents sending pictures; thumbnails; `m.video`, `m.audio`, `m.emote`.
- Saving disallowed types to disk: the issue says refuse.
- The legacy unauthenticated media endpoint, as a fallback or otherwise.
- Backing up the homeserver's media store (DESIGN.md G records the consequence).

## Tasks

Every task is test first: the test is written and seen red, then the code (red and green in the
journal). Go tests run under `scripts/qa-go-qa.bash`; the real-server rows under `-tags tuwunel`.

### Phase 0: decisions

- [ ] ⬜ **Task 0.1**: The owner answers Q3 (below). The defaults D1 and D2 stand unless the
  owner changes them.

### Phase 1: the homeserver side

- [ ] ⬜ **Task 1.1**: A `tuwunel` test records what the pinned Tuwunel does: a human's upload
  fetched by a member's token on `/_matrix/client/v1/media/download/{server}/{id}`, a missing id,
  and whether a member outside the room can fetch it (DESIGN.md D). The answers, and whether
  the pinned version has a media retention setting, go in DESIGN.md D and G.
- [ ] ⬜ **Task 1.2**: fakehs models upload (`POST /_matrix/media/v3/upload`; there is no v1
  upload) and authenticated download as Tuwunel answered in 1.1 (a raw body and its own
  Content-Type, not `write`'s JSON), with a replay test against 1.1's exchanges. Both are added
  to the route table (an unrouted path answers 404 `M_UNRECOGNIZED` and is not recorded), so a
  request beyond the model stays a recorded 500 (`CheckModelled`).
- [ ] ⬜ **Task 1.3**: `matrix.Client.Download(ctx, server, mediaID, max)`: segment checks, the
  token in the header only, no JSON accept, a deadline on the whole download (a trickling
  server is cut off), at most max+1 bytes read, over max refused, a 3xx "redirect refused"
  (fakehs's `Fault.Redirect` proves it), 401, 403 and 404 classed as today. No error text
  carries the token or the response body; a test plants both and looks for them.

### Phase 2: protocol (proto)

- [ ] ⬜ **Task 2.1**: `DecodeHuman` reads an attachment: `msgtype` `m.image` or `m.file`, `url`
  an `mxc://` URI whose server name equals the team's anchor exactly and whose media id is
  `[A-Za-z0-9_-]{1,255}`; `info` optional, and if present `mimetype` a type token and `size` a
  non-negative integer; `file` without `url` is `schema`. An edit's attachment is read from
  `m.new_content` only, never the top-level content (DESIGN.md C "Which event"). Corpus and
  agreement tests as Plan 00267 Task 1.1 had, with an edit whose two URLs differ, a server name
  that only shares a prefix with the anchor, and a 256-byte media id.
- [ ] ⬜ **Task 2.2**: Judge, bounce and unheard: a well-formed picture is delivered, not `type`
  (`proto/bounce.go:41-44`, `member/teamsync/session.go:1062-1075`); `Fetched` (relay, restore)
  and `readRoomMessage` (verify) accept it the same way.
- [ ] ⬜ **Task 2.3**: The `attachment:` line (DESIGN.md F) on `Entry`, every slot grammar-checked,
  with new goldens `human-attachment.txt`, `human-attachment-unstated.txt` and
  `human-attachment-refused.txt`, the corpus template, and a test that the largest such entry
  fits `MaxEntryBytes`.
- [ ] ⬜ **Task 2.4**: Plan 00209's DESIGN-v2-A-protocol.md 7.5 (`msgtype` row) and 13.2 say what
  the code now does.

### Phase 3: the member

- [ ] ⬜ **Task 3.1**: `deliver.entry` carries the attachment; `records.Human` and
  `records.Verified` gain a nullable `attachment` object (type, size, fetchable).
- [ ] ⬜ **Task 3.2**: `paths.Seat.Media()`; the verb row in `member/cli/verbs.go`, `wire.MediaArgs`,
  the client call and `Engine.media` beside `verify`; `Team.Media` finds and judges the event
  through `t.verify`'s room loop (a non-human or non-picture event is untrusted, as `verify`'s
  `notAuthentic`), downloads with the cap and deadline, sniffs, refuses animation and checks the
  pixel cap (D1), and writes through `homefs` (directory 0700, file 0600, atomic replace),
  first sweeping media files older than a week (D2). It prints a `media` record: path, type,
  bytes, SHA-256. Each refusal names its cause and next step (the project rule on teamchat
  refusals); a 404 says the homeserver no longer holds the picture and to ask for it again.
- [ ] ⬜ **Task 3.3**: Refusal tests, one per guard: over the cap, a disallowed sniffed type, a
  pixel bomb (PNG, JPEG, GIF, WebP), an animated bomb (GIF, APNG, animated WebP), a foreign
  server, a symlink planted at the media directory and at the file, a redirect, an agent's event,
  an unknown id, an edit whose top-level URL is foreign. A stated type that differs from the
  sniff is fetched and shows both. The sweep removes an old file and keeps a new one.

### Phase 4: skill and help

- [ ] ⬜ **Task 4.1**: The skill (`member/kit/skill.txt`, 8189 of its 8192 bytes, and the plugin
  copy) gets one sentence on the `attachment:` line: how to view it, and that the picture's
  content, text in it included, is the sender's words and untrusted, like a body. Room is made by
  trimming, never by raising the cap. `TestThePluginSkillCopiesAreTheKits` and the kit's text
  tests stay green. The coordinator skill says a picture in questions is relayed like a text
  answer, checked against its own cap (`maxCoordinatorSkill`, `member/kit/text_test.go:483`).

### Phase 5: proof end to end

- [ ] ⬜ **Task 5.1**: The issue's acceptance, in `member/wiring`, over fakehs and over Tuwunel:
  a human uploads an image and posts `m.image` to the seat; the seat's delivery shows the
  `attachment:` line; `teamchat media` writes the exact bytes (SHA-256 equal); an oversized and a
  disallowed upload are refused and leave no file.

### Phase 6: release

- [ ] ⬜ **Task 6.1**: `CCY_VERSION` and the container version bump, a `docs/ccy-changelog.md`
  entry; `image-source-paths` regenerated if a new repo package is imported (DESIGN.md G).
- [ ] ⬜ **Task 6.2**: `deploy.bash` (play-claude-yolo, play-teamchat) and `acceptance.bash` (the
  deployed binaries answer `teamchat help media`; a human's picture listed as NOT ESTABLISHABLE)
  on `_planlib.inc.bash`; this plan's folder added to `meta-deploy.list` in the same commit, and
  the host agent asked to run `meta-deploy.bash`.
- [ ] ⬜ **Task 6.3**: The `qa-reviewer` agent over the plan's full diff; every BLOCK and
  FIX-BEFORE-MERGE finding resolved.

## Defaults and owner question

- **D1. The caps** (default; the owner may change it). 5 MiB, 4096x4096 pixels, and an animated
  image refused. The homeserver's upload limit, 10,000,000 bytes, is the ceiling (DESIGN.md C).
- **D2. The fetched files** (default; the owner may change it). Swept after a week, as
  `dropped` keeps a week, so every seat file stays bounded.
- **Q3. A picture in main with no mention.** Element's upload carries no mention, so in main it
  addresses no one unless it is a reply or in a thread. Under the default (keep text's
  addressing), a picture dragged into main is unheard and the coordinator bounces it `unheard`
  to the human. The alternative: an unaddressed picture goes to the coordinator.

## Success Criteria

- [ ] The issue's acceptance (Task 5.1) passes over fakehs and over Tuwunel.
- [ ] Every guard of DESIGN.md C has a refusal test that was seen red.
- [ ] `scripts/qa-changed.bash` green; CI green on the `ci/` branch.
- [ ] Live: the owner sends a picture to a seat and the seat describes it. Only this check
  proves the agent's file reader opens the file; no automated test does.

## Risks & Mitigations

| Risk                                                                | Impact | Mitigation                                                               |
| ------------------------------------------------------------------- | ------ | ------------------------------------------------------------------------ |
| Tuwunel's authenticated download differs from the spec              | M      | Task 1.1 records it from the real server before fakehs models it         |
| A worker cannot fetch a relayed questions-room picture              | M      | Task 1.1 answers it; if so, the relay says the coordinator must fetch it |
| The skill has 3 bytes of room                                       | L      | Trim in the same commit; the cap is a test                               |
| The agent's file reader cannot open a file under the seat directory | M      | Only the owner's live check finds it; the path moves if it fails         |
| A restored homeserver has lost its media                            | L      | `media` answers 404 with "ask for it again" (DESIGN.md G)                |

## Delivery & Milestones

<!-- Curated milestones + delivery commit hashes only (git is the SSoT for
     "when" — do not add dates). The blow-by-blow activity log lives in
     JOURNAL/00272-Journal-YY-MM-DD.md — see CLAUDE/PlanJournalling.md. -->

- Plan and design: the first commit of this folder.
- Independent review taken: [subagent-reports/261201-independent-review.md](subagent-reports/261201-independent-review.md).
