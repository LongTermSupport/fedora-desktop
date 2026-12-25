# owner-question-number: a decision cited by the number of a private question

**Class.** A file of this public repository cites a decision, a ruling or an answer of its owner by
an identifier that only a private room explains, so a reader cannot find out what was decided.

**Hazard.** The reason for a rule or a behaviour is unreadable to anyone outside that room, and
private references spread through public text.

## The rule

`owner-question-number` in `.semgrep/gh-scopes.yml`, a second rule of the gate that already reads
every published file for names that belong elsewhere. It reports a Q followed by two or three
digits. Text: [QA.md](../QA.md#owner-question-number).

- **Red.** The commit that adds the rule reports 33 lines in 20 files.
- **Green.** The commit after it puts each into words. No behaviour changes.

**The next wider rule, not built.** One digit as well. Two kinds of text use one digit and do not
carry the hazard: a plan's own numbered questions, answered in that plan's tracked files, and the
chat tool's examples and tests. The number alone cannot tell those from an owner's question.

## The independent search

Made without sight of the rule, by text patterns and by reading, over everything but the plans. It
found 31 lines in 18 files, every one a question's number of two or three digits. The rule reports
all 31, and two more in the gate's own package, which the search was kept out of. The search found
no event id, message id, room name or thread reference given as the source of a decision.

- What the patterns alone found: every line. Ten have no word about an owner beside them.
- What the reading alone settled: two lines beside a plan's number read as that plan's own question
  and are not.

The search's file is not committed. It lists each number with its line, which is what the class
forbids in this repository.

## Not covered

- `CLAUDE/Plan/`: the plans and their journals still hold such numbers. The rule's message says so.
  The active plans are a later unit; archived plans and journals wait for the owner's decision.
- `.claude/branch-removals.jsonl`, which the hooks daemon writes and nobody edits.
- An owner's question with one digit, as above.
