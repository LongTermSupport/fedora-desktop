# Plan 00271 Task 2.6: the permalink verb

## What ships

`teamchat permalink '<id>'` prints a `permalink` record (`team`, `id`, `room`, `url`) whose url is
the message's `matrix.to` link. It links a message this member holds a record of:

- one delivered to it, pending or dropped (each names its own room: main, questions or reports);
- a say or ping it sent in main to an agent (the sent list; `trackSent` records nothing else);
- for the coordinator, a question root or a folded human post in its question index.

A report, a question thread post or a say to humans alone has no record and is refused with the
hand-built route. Main's room id comes from the seat, a side room's from the verified roster; the
team's server is the `via`. The link is built by the digest's own `matrixLink`, so the encoding is
the digest's.

The verb is `permalink`, not the plan's `link`, because `link` already names the keeper's link
process (`cli.outside`). PLAN.md Task 2.6 and both skills say so.

## Refusals

- An id this member holds no record of: exit 23 `not-found`, naming the id, the team, what is
  linkable and the hand-built route (the room's `room_id` and `server` in `teamchat status`).
- A question another seat coordinates: the same exit 23; this member has no index to read.
- `--team` naming a team other than the one whose records hold the id: exit 64 usage from the
  shared team resolution (CL6), naming the team the message is in.
- A coordinator whose team has not taken up the questions room yet: the index's role refusal is
  read as "no record" (exit 23), not passed on as a posting refusal.
- A side room before the roster is verified: exit 20 `not-ready`, run status and retry.
- A side room the verified roster does not name: exit 22 `untrusted` (a room is missing), run
  status and tell a human.

## Tests

`member/engine/permalink_test.go`: each record's room (ledger in questions and reports, pending,
dropped, own send), the digest's link for a question, a folded human post, an unknown id,
another seat's question, `--team` naming another team, a dropped room (exit 22), a side room
before the roster (and main's link before it), no questions room yet. Each new branch test is
proven red against a mutant through `go test -overlay` (the Pending lookup removed, the reports
room mapped to questions, the Attachment lookup on a wrong id, the `--team` flag ignored, the
role refusal passed on); each mutant turned its test red. Final runs: `go test -race` over
`./internal/teamchat/member/...` (30 packages green, then engine again after the `--team` test
was corrected to exit 64), project-rules vet, golangci-lint 0 issues, gofmt clean. Also the cli verb tables (`verbs_test.go`, `team_test.go`), the
client's args, the wire deadline, the record's encoding, and the kit tests that both skills name
the verb and its record.

## Review fixes

From my review of the earlier agent's work: the unknown-id refusal's next step; two refusal
tests; the single-team verb list in `cli/team_test.go`; the teamchat skill naming the verb.
From the independent review (`261202-review-link-verb.md`): version bumps from HEAD; the texts
(`permalink.go`, `verbs.go`, `coordinator.txt` and its copy, PLAN.md) say exactly what is
linkable, rather than recording more sends; a dropped room is exit 22; tests for Pending,
Attachment, the reports room and `--team`; the exit numbers in the test comments;
`indexView` reused; the role refusal for an unknown id. Not changed: nit 10 (`shownRoomID`'s
reports default is safe because the store validates rooms; the analyzer does not flag a switch).

## Left open

- **The teamchat skill is at 8190 of its 8192-byte cap** (`TestTheSkillIsShortAndInOrder`). It was
  8190 at HEAD; the permalink line fitted only by shortening four unpinned phrases ("which
  cannot confirm" is gone from the receipt line). The next addition must trim first.
- A seat's reports, thread posts and says to humans are not linkable: no record holds them.
  Recording them is a larger change to the sent list, left for an owner decision.
