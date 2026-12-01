# Plan 00272: teamchat image attachments

**Status**: Not Started (design; owner questions Q1-Q4 open)
**Created**: 2026-12-01
**Owner**: dev
**Priority**: Medium

## Overview

Issue #455: a human sends a picture from their Matrix client, and the agent seat it is meant for
can look at it. Today teamchat delivers text only. An `m.image` or `m.file` event is ignored as
`type`, counted unheard and bounced to the human (Plan 00267), and no verb fetches media. The
seat never learns a picture was sent.

This plan gives a picture a HUMAN entry with an `attachment:` line (type and size as the sender
states them, and the command that fetches it), and a verb, `teamchat media '<id>'`. The verb
re-fetches and judges the event as `verify` does, downloads the `mxc://` content through the
homeserver's authenticated media endpoint with the seat's own token, and checks the size and the
sniffed type. It writes the file under the seat's state directory, named by event id, and prints
the path, which the agent opens with its file reader.

Everything in the event is untrusted input, as a message body is. The research, with each claim's
file and line, is [DESIGN.md](DESIGN.md): today's path (A), the pieces touched (B), the content's
security (C), the endpoint (D), encrypted rooms (E), the line (F) and the release (G).

## Goals

- A team human's well-formed `m.image` (and `m.file`) in main or questions is delivered as HUMAN
  with an `attachment:` line, under the same addressing as text; it is no longer bounced `type`.
- `teamchat media '<id>'` writes the exact bytes to `<seat>/media/<id>.<ext>` and prints the path.
  It refuses an oversized file, a type outside png, jpeg, webp and gif (by sniffing), a type claim
  the bytes contradict, too many pixels, a foreign `mxc://` server and an event no team human sent.
- Relay, re-fetch after restart and `verify` read a picture the same way the live path does.
- The skill (both identical copies) tells the agent the line exists and how to view it.

## Non-Goals

- Encrypted attachments. Team rooms are unencrypted by construction (DESIGN.md E).
- Agents sending pictures; thumbnails; `m.video`, `m.audio`, `m.emote`.
- Saving disallowed types to disk (Q2 may change this).
- The legacy unauthenticated media endpoint, as a fallback or otherwise.

## Tasks

Every task is test first: the test is written and seen red, then the code (red and green in the
journal). Go tests run under `scripts/qa-go-qa.bash`; the real-server rows under `-tags tuwunel`.

### Phase 0: decisions

- [ ] ⬜ **Task 0.1**: The owner answers Q1-Q4 (below). The plan's defaults stand until then.

### Phase 1: the homeserver side

- [ ] ⬜ **Task 1.1**: A `tuwunel` test records what the pinned Tuwunel does: a human's upload
  fetched by a member's token on `/_matrix/client/v1/media/download/{server}/{id}`, a missing id,
  and whether a member outside the room can fetch it (DESIGN.md D). The answers go in DESIGN.md D.
- [ ] ⬜ **Task 1.2**: fakehs models upload and authenticated download as Tuwunel answered in 1.1
  (a raw body and its own Content-Type, not `write`'s JSON), with a replay test against 1.1's
  exchanges. Both are added to the route table (an unrouted path answers 404 `M_UNRECOGNIZED`
  and is not recorded), so a request beyond the model stays a recorded 500 (`CheckModelled`).
- [ ] ⬜ **Task 1.3**: `matrix.Client.Download(ctx, server, mediaID, max)`: segment checks, the
  token in the header only, no JSON accept, at most max+1 bytes read, over max refused, a 3xx
  "redirect refused" (fakehs's `Fault.Redirect` proves it), 401, 403 and 404 classed as today.

### Phase 2: protocol (proto)

- [ ] ⬜ **Task 2.1**: `DecodeHuman` reads an attachment: `msgtype` `m.image` or `m.file`, `url`
  an `mxc://` URI of the team's server with a bounded media id, `info.mimetype` a type token,
  `info.size` a non-negative integer; `file` without `url` is `schema`. Corpus and agreement tests
  as Plan 00267 Task 1.1 had. An edit of a picture's caption follows A 7.5's edit rule.
- [ ] ⬜ **Task 2.2**: Judge, bounce and unheard: a well-formed picture is delivered, not `type`
  (`proto/bounce.go:41-44`, `member/teamsync/session.go:1062-1075`); `Fetched` (relay, restore)
  and `readRoomMessage` (verify) accept it the same way.
- [ ] ⬜ **Task 2.3**: The `attachment:` line (DESIGN.md F) on `Entry`, every slot grammar-checked,
  with new goldens `human-attachment.txt` and `human-attachment-refused.txt`, the corpus template,
  and a test that the largest such entry fits `MaxEntryBytes`.
- [ ] ⬜ **Task 2.4**: Plan 00209's DESIGN-v2-A-protocol.md 7.5 (`msgtype` row) and 13.2 say what
  the code now does.

### Phase 3: the member

- [ ] ⬜ **Task 3.1**: `deliver.entry` carries the attachment; `records.Human` and
  `records.Verified` gain a nullable `attachment` object (type, size, fetchable).
- [ ] ⬜ **Task 3.2**: `paths.Seat.Media()`; the verb row in `member/cli/verbs.go`, `wire.MediaArgs`,
  the client call and `Engine.media` beside `verify`; `Team.Media` re-fetches and judges the event
  (a non-human or non-picture event is untrusted, as `verify`'s `notAuthentic`), downloads with
  the cap, sniffs, checks the pixel cap, and writes through `homefs` (directory 0700, file 0600,
  atomic replace). It prints a `media` record: path, type, bytes, SHA-256. Each refusal names its
  cause and next step (the project rule on teamchat refusals).
- [ ] ⬜ **Task 3.3**: Refusal tests, one per guard: over the cap, a disallowed sniffed type, a
  claim the bytes contradict, a pixel bomb (PNG, JPEG, GIF, WebP), a foreign server, a symlink
  planted at the media directory and at the file, a redirect, an agent's event, an unknown id.

### Phase 4: skill and help

- [ ] ⬜ **Task 4.1**: The skill (`member/kit/skill.txt`, 8189 of its 8192 bytes, and the plugin
  copy) gets one sentence on the `attachment:` line; room is made by trimming, never by raising
  the cap. `TestThePluginSkillCopiesAreTheKits` and the kit's text tests stay green. The
  coordinator skill says a picture in questions is relayed like a text answer.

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

## Owner questions

- **Q1. The caps.** Default: 5 MiB and 8000x8000 pixels, the bounds the Claude API documents for
  an image; the homeserver's upload limit, 10,000,000 bytes, is the ceiling.
- **Q2. A disallowed type.** Default: the line says it is not fetched, and `media` refuses it.
  The issue allows "saved without being opened" instead.
- **Q3. A picture in main with no mention.** Element's upload carries no mention, so in main it
  addresses no one unless it is a reply or in a thread; it is then unheard and the coordinator
  bounces it `unheard`. Default: keep text's addressing. The alternative: an unaddressed picture
  goes to the coordinator.
- **Q4. The fetched files.** Default: kept until the seat is set aside or removed. The
  alternative is a sweep after an age, as `dropped` keeps a week.

## Success Criteria

- [ ] The issue's acceptance (Task 5.1) passes over fakehs and over Tuwunel.
- [ ] Every guard of DESIGN.md C has a refusal test that was seen red.
- [ ] `scripts/qa-changed.bash` green; CI green on the `ci/` branch.
- [ ] Live: the owner sends a picture to a seat and the seat describes it.

## Risks & Mitigations

| Risk                                                                | Impact | Mitigation                                                               |
| ------------------------------------------------------------------- | ------ | ------------------------------------------------------------------------ |
| Tuwunel's authenticated download differs from the spec              | M      | Task 1.1 records it from the real server before fakehs models it         |
| A worker cannot fetch a relayed questions-room picture              | M      | Task 1.1 answers it; if so, the relay says the coordinator must fetch it |
| The skill has 3 bytes of room                                       | L      | Trim in the same commit; the cap is a test                               |
| The agent's file reader cannot open a file under the seat directory | M      | Task 5.1 opens the path as the agent would; Q4 if it must move           |

## Delivery & Milestones

<!-- Curated milestones + delivery commit hashes only (git is the SSoT for
     "when" — do not add dates). The blow-by-blow activity log lives in
     JOURNAL/00272-Journal-YY-MM-DD.md — see CLAUDE/PlanJournalling.md. -->

- Plan and design: the first commit of this folder.
