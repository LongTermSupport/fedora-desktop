# Plan 00273: teamchat question register rebuild

**Status**: In Progress
**Created**: 2026-12-01
**Owner**: dev
**Priority**: High

## Overview

After a coordinator's container was recreated, `teamchat questions --all` listed only Q1. Q2 and
every later question were gone, and the human posts in their threads were listed as unattached.
The messages and threads were still intact on the homeserver.

**Where the register lives.** It is the `questions` key of the member's `store.json`
(`member/state/store.go`, field `Questions`), in the session's seat directory: a host
directory, mounted at `/run/teamchat/seats` in a ccy container. A recreate releases the seat and
takes it again, and the take makes that directory fresh (`seat/take.go` `copyToSession`,
`mkdirFresh`; the new `seat.json` carries `released_ms`). So the store starts empty by design.
With no key, the member builds the index from the room's start (QX1: `teamsync/questions.go`
`qindex`, then `builder.go`). The local state was always meant to be rebuilt from the room.
The defect is in that rebuild, and this was the first full rebuild of a questions room longer
than one page.

**Root cause.** The builder read backwards to the room's start, folded the oldest page, then
read forwards from that page's `start` token. On Tuwunel a pagination token is an event's count
and excludes that event in both directions, as `from` and as `to`. A backward page's `end`
names the oldest event the page gave. Read forwards, that token skips the event it names: the
oldest event of the second-oldest backward page (the boundary). A backward read from the
team's sync token also skips the event `next_batch` names, which can be the room's newest. The
fold counts an agent's question only at the next number (`proto/questions_fold.go` `count`:
`N <= highest+1+slots`). So losing one question's event loses that question and every question
after it, and their threads' human posts become unattached. That is the reported symptom, with
the boundary event being Q2.

fakehs hid this. It modelled a backward `end` as the position just before the oldest event,
`to` as inclusive, and `prev_batch` as the position before the first timeline event. A token
read in the other direction therefore lost nothing, and every QX1 test passed.

**Evidence.** The real-Tuwunel corpus that fakehs is replayed against
(`tests/helpers/pingbus/fixtures/tuwunel`, `072-messages-gap-fill`) passes only with `to`
exclusive. With fakehs made faithful, `TestQX1AnEmptiedStoreRebuildsTheSameQuestions` (a run
that asks Q1-Q3 with threads, closes Q1 and replies; the store emptied; a second run builds
again; the same numbers, states, threads and attachments expected) is red on the old builder,
which rebuilt Q1 only, and green on the fix.

## Defence Before Fix

- **Class:** a fake homeserver whose pagination-token semantics differ from Tuwunel's, so code
  that reads a token in another direction than the read that produced it, or from a sync
  token, passes every test and skips an event in production. The hazard is silently lost
  events, made unbounded for questions by the fold's numbering chain.
- **Detector:** no static rule can express it. A token is an opaque string carried through the
  store and through struct fields, and the direction it came from is a runtime fact. The
  defence is the fake itself: fakehs now models Tuwunel's tokens (count, exclusive in both
  directions as `from` and `to`, `end` naming the last event given, `prev_batch` naming the
  first timeline event). Every test of every package that uses fakehs now sees the skip, and
  the recorded Tuwunel corpus still replays.
- **Sweep:** every `/messages` read in `src-go/internal/teamchat` was checked. Only the
  question index builder read a token in the other direction, or read backwards from a sync
  token. The sender's recovery, the reports `heard` read, the side-room fills (from
  `prev_batch`) and the admin readers all read backwards from the live end or from a
  `prev_batch`/`end` of the same direction.

## Fix

`teamsync/builder.go`:

- The backward read starts at the room's live end, not at the team's sync token.
- At the turn (`buildTurn`), the oldest page is folded together with the first forward page, in
  one write.
- When the forward page does not begin with the boundary, the boundary event is fetched by id
  and folded between the two pages.
- A room whose history is one page reads forwards from that page's own `end`, and events
  already held are not folded twice.
- A turn that meets a new redaction leaves the rebegun run as it is (QX7).

## Recovery

The fix makes recovery automatic for a member whose store holds no questions key: on its next
start it builds the register again from the questions room, with the same numbers, states and
threads, because the room's events carry them (`n` and `close` on each agent post, the thread
relation on each human post). A recreate of the coordinator's container after the image with the
fix is built (the same event that lost the register) empties the store, and so rebuilds it.
A coordinator that keeps its present store also keeps the index it built at 16:08Z, with Q1
only, until its store is emptied.

## Tasks

- [x] ✅ **Task 1.1**: Root cause found and proven by a red test, `TestQX1AnEmptiedStoreRebuildsTheSameQuestions`.
- [x] ✅ **Task 1.2**: fakehs models Tuwunel's pagination tokens, and the Tuwunel corpus replays.
- [x] ✅ **Task 1.3**: The builder folds the boundary event and starts at the live end; teamsync and every fakehs user are green.
- [ ] ⬜ **Task 1.4**: ccy and container version bump; host run queued in `meta-deploy.list`.
  The laptop's `play-claude-yolo.yml` run at F44 2172bc9e0 passed (3 Dec) and left the list.
- [ ] ⬜ **Task 1.5**: Recover the coordinator's register (recreate its container after the run) and confirm `teamchat questions --all` lists Q1-Q41.
- [ ] ⬜ **Task 1.6**: `qa-reviewer` over the change.

## Success Criteria

- [ ] After the host run and a recreate, the coordinator lists every question with its number,
  state and thread, and no human post of a numbered thread is unattached.

## Delivery & Milestones

- <!-- delivery commit hash -->
