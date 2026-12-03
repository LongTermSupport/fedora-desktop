# wthreadlinks3: digest thread links, review fixes (issue #506)

Branch `ci/teamchat-thread-links`, continuing 506103202 (which merges F44 18b67833a). Owner's
request (3 Dec 13:11Z): a link must open the question's thread, not scroll to the question;
post an opener in every question's thread and link to posts inside the thread.

## What a link opens in Lightning (source evidence)

Lightning at 873f24ce3b4e8b944b0c80ef1d1c16cc7a900f2e, matrix-sdk-ui 0.18.0:

- A clicked matrix.to link ends in `PaginationController::jumpToEvent`
  (`src/models/PaginationController.cpp:304-328`): an event loaded in the main timeline is only
  scrolled to (311-317). The main timeline hides thread replies (`rust/src/timeline.rs:744-748`),
  so a thread reply always takes the context path (322-325); a root is found and scrolled to.
- The context timeline uses `TimelineEventFocusThreadMode::Automatic`
  (`rust/src/timeline.rs:4017-4025`), which treats the target as in a thread only if the event
  itself carries a thread relation (`event_focused/mod.rs:161-170` of the patched SDK). A root
  has none.
- `ContextController::onTimelineReset` (`src/models/ContextController.cpp:202-221`): a target
  whose `threadRootId` is set and differs from it emits `threadReplyHit` (187-200), which
  `AppController` turns into `thread()->openThreadAt(roomId, rootId, eventId)`
  (`src/app/AppController.cpp:2485-2491`): the thread view opens at that post.

So only a link to a post inside the thread opens the thread; a link to the question (the root)
scrolls to it and flashes it, which is what the owner saw. Full trace: the first worker's report.

## Behaviour now

- `ask-human` posts the thread's opener right after the question, every time the question is
  posted. A question that is queued (no event id yet) cannot be threaded under; neither can a
  refused opener's: the next `questions --digest` opens those threads.
- `questions --digest` never links a root. It links the thread's newest post, or the opener it
  posts for an empty thread; a thread whose opener is on its way, or left out for budget, gets
  "(its thread opens shortly; run the digest again)", never a root link.

## Review findings fixed (test first, each red before the fix)

1. Second opener while ask-human's is queued: `emptyThreads` skips a question with an own thread
   post on its way: in `sending`, or placed while an own questions post awaits its echo
   (`TestDigestDoesNotOpenAThreadWhoseOpenerIsOnItsWay`). A placement whose send was dropped no
   longer holds the thread shut (`TestDigestOpensAThreadWhoseOpenerWasDropped`; correctness
   review 2 F1).
2. Openers spending budget before the check: `digestFits` composes the openers and, for k from
   all empty threads down to none, the parts as they will be posted, and checks them whole with
   `admitsAll`; it posts the first k admitted, then the parts. A refused digest posts nothing
   (`TestDigestRefusedPostsNoOpener`); an opener the bucket has no room for is left for the next
   run (`TestDigestLeavesOutAnOpenerTheSendRateCannotTake`). One clock reading serves the check
   and the post (review 2 F2), and parts that grow past the checked count are checked again.
3. Skill text: coordinator skill says `thread Q<n>` marks waiting only once no human post in its
   thread is unanswered, and an answer outside the thread is answered with `reply '<id>'`; the
   "second `sent`" link advice is replaced by "a post in its thread (`--digest` links one)"; the
   member skill says "ask-human: 2 if its opener went". Kit and deployed copies byte-identical,
   8188/8192 and 24549/24576 bytes.

## Defence before fix

Class: a send or questions post made before a verb's whole check, spending the budget the check
judges. `project_multipart_send_unchecked` now also flags a call of `send`, `qpost` or a one-level
wrapper before a function's first `admitsAll` (or wrapper) call. Red: fixture (4 findings) and
the real `digest.go:49` of 506103202 through `go vet -overlay`. Green: 0 findings over
`./internal/teamchat/...`; sweep found no other instance. Catalogue: GoProjectRules.md.

## Left, filed

Issue #515: a dropped send's placement outlives it in the index (beyond the digest), a slow
opener can use the request deadline, `admitsAll` does not count `MaxSending`, no re-check of
emptiness at post time, the member skill does not list `--digest`'s records.

## Versions

ccy 3.124.631, container 2.84.613, merged with F44 24d874ea1 (3.124.630 / 2.84.592); this
branch's entry is the 631 one, above F44's 630 and 613, and entries 610-612 are kept.
