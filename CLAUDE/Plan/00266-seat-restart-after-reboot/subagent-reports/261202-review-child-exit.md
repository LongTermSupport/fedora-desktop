# Review: `project_child_exit` against `git-prompt-git` (issue #471, owner question 2)

The owner asked for a review of the rule before answering question 2. Read at v2-smoke 68d7c22e9;
nothing was run.

## What the rule is for

`CLAUDE/GoProjectRules.md`, `project_child_exit`: a child's exit code means what the child's
documentation says, not the tool's. The defect it was written for: `ccy --teams` exited 78, the
code of `agent-bus seat choose`, which no ccy usage text named, and the owner's prompt said
"Unknown error code". The fix it asks for is `term.FromChild(code)`, which keeps the codes the
tools document (64, 75, 77, 78, 130) and makes any other 1.

## Why it flags `git-prompt-git`

`src-go/internal/promptgit/promptgit.go:69-73` hands git's own exit code on as the command's:
`return term.ExitCode(exitErr.Code)`. The rule flags every conversion of an error's `Code` to
`term.ExitCode`.

## Whether the hazard is there

No. The hazard is a code the tool's documentation does not name. `git-prompt-git` is git, for
the shell prompt: its package doc says git's exit status is the command's (P1), and that git's own
refusal keeps git's status (P2). Its one caller, bash-git-prompt, was written against real git,
whose codes (0, 1, 128, ...) are git's documented ones. `FromChild` would turn git's 128 into 1,
which is a different answer from the one the prompt was written for. Whether bash-git-prompt
branches on 128 itself is unchecked here (its source is not in this repository); P1 and P2 hold
either way.

The rule's own catalogue already accepts this shape. Its "Not caught" list names three sites
that hand on a child's code because their spec says so (`vmtest member-ssh` exits with the
remote command's status as ssh does; `vmtest verify`; `open`'s `128 + n`), and says "the hazard
... cannot arise there". Those pass only because they read the code through a helper, which the
rule cannot see. `git-prompt-git` is the same case, read directly.

So the rule is stricter than its purpose here (the owner's standing rule of 2 Dec: "We should
always fix a stricter than purpose problem").

## Recommendation

Option (a) of question 2, built so that it stays narrow and visible:

- **`term.PassThrough(code int) ExitCode`** in `internal/term`, which owns exit codes. Its doc
  says: for a command whose spec makes a child's exit status its own (a wrapper that stands in
  for that program).
- **The rule names the packages allowed to call it**, as data in the rule with each one's spec
  line: `internal/promptgit` (P1, P2), and `internal/vmtest` for its two pass-throughs (E58, E60).
  A call anywhere else is flagged. So is a direct conversion of an error's `Code` anywhere, as
  today.
- **The vmtest helpers move onto it too.** Every documented pass-through is then one greppable
  call, not a hole in the rule.
- **Red and green:**
  - red: a fixture package not on the list that calls `PassThrough`;
  - green: the listed packages;
  - the real tree: `promptgit` goes green with no rule change for anyone else.

Option (b), exiting 1 and changing the prompt script, breaks P1 (the command stops being git to
its caller), and changes a vendored prompt. Not recommended.

## For the owner

**Decision:** may the rule accept a pass-through that is declared by name, for the three
commands whose spec says the child's code is theirs (the prompt's git, and vmtest's two)?
Recommended: yes, as above. Every other conversion stays flagged as it is.
