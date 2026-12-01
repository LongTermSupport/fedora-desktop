## 22:01 · decision · — — Why teamchat link and the grouped digest left the plan

Why `teamchat link '<id>'` and the grouped digest left the plan: no reason was recorded.

The plan as first written (a962ba9e3) had Task 1.1, a `teamchat link '<id>'` helper printing a
message's `matrix.to` permalink, and Task 1.2, a digest grouped "needs you now", "can wait" and
"in flight". The revision of ddbc96b63 (19:31Z, "Plan revised to cover all of issue #450")
dropped both. Neither its commit message, its journal entry (193037Z) nor any other entry says
why: `git log -p` on PLAN.md shows the lines removed and nothing else. What replaced them is the
issue's own item list: item c (the room ids, met by `teamchat status`) in place of the helper,
and a flat digest of the questions waiting on a human in place of the groups.

This entry does not supply a reason after the fact. Both go back into the plan as open work:

- Task 2.6 (open): `teamchat link '<id>'`. The skill tells a coordinator to build links by hand
  from `teamchat status`'s ids; the review found it had no guidance on encoding, which the verb
  applies (RFC 3986 pchar). This change adds that guidance to the skill, so a hand-built link
  is right; the helper would make it one command and remove the chance of a wrong one.
- Task 3.3 (owner's option): the grouped digest. "Can wait" and "in flight" need facts the
  question index does not keep (nothing records that a seat is working on a question), so it is
  a decision for the owner, not a gap to fill.
