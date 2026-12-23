## QA Review: wtsmoke `f08302e80..ac34ccfa8` (R81, R87 design, R94 `project_empty_page_end`)

**Verdict**: FIX-BEFORE-MERGE

Note: the range also carries #444, R89, R75 and the medium-review commits (`0a0a7c0ee`..`8bdd4ac7f`). I checked those only for version and leak hygiene.

### Should fix

1. **The rule's scope was narrowed by the agent, not the owner.** `src-go/qa/rules/emptypageend.go:73-84`, `CLAUDE/GoProjectRules.md:4944-4946`
   - The rule only fires in two cases: when the empty-chunk test sits in an `&&`/`||` chain that also reads the page's `End`, or when it is the whole condition of an `if` whose body is just a `break`.
   - So `if older || len(p.Chunk) == 0 { break }` is not flagged. That is the exact removed shape minus `p.End` (compare `traffic.go:189`). An `if` that `return`s on an empty chunk is not flagged either.
   - The catalogue records this as "Known limit … review holds those". Defence Before Fix says narrowing a rule is the owner's decision. Either extend the rule (any chain term that is an empty-chunk test leading to break or return in a loop that reads `End`), or take the limit to the owner and record that they decided it.

2. **The instance that started this has no test.** `history_window.go:113`
   - The catalogue's green list (`GoProjectRules.md:4962-4968`) names a red-first test for eight readers. `windowRead`, the R81 reader the class was found in, has none.
   - `261203-r81-review-disposition.md:13-14` says "No test: the fake homeserver never returns such a page". R94 then built that injection: `emptyPageFirst` (`heard_test.go`), in the same `teamsync` package.
   - Add `TestHistoryWindowReadsPastAnEmptyPage` using `w.emptyPageFirst`.
   - Related: the real-tree red proof (`GoProjectRules.md:4957-4961`) lists 8 findings and none is `history_window.go`. The original was fixed in `98f36a420`, before the rule existed in `6fde2e4c4`. That is the reverse of the "only then fix the original" order. Prove the rule red on `809201399:history_window.go:89` with an `-overlay`, as was done for `heard.go`, and record it.

3. **A sibling of the same class remains: a read capped by its page limit returns short and says nothing.** `heard.go:44-69`, `notice/notice.go:145-164`
   - `ReadReceipts` loops `for range maxHeardPages` (10). When the cap runs out before `sinceMS` it returns `out, nil`, which looks like a complete read. `LatestOwn` returns "not found" after `MaxPages`.
   - The R94 hazard text is "reads short and says nothing". These are that, by a different route, and R94 makes it more likely: empty pages now use up the page budget.
   - `windowRead` (`history_window.go:118`) and `traffic.readRoom` already refuse at their bound. Apply the same in these two, or put the decision on record in REGISTER.

### Nits

4. **The rule commit fails its own count test.** `6fde2e4c4` adds `EmptyPageEnd` to `All()` (`table.go:537`) but leaves `rules_test.go:242` at 81. `TestAllIsValid` is red at that commit, which breaks bisection. `ac34ccfa8` fixes it, so the tip is fine.
5. **A tracked report opens with the reviewer's chatter.** `subagent-reports/261203-r81-qa-review.md:1` starts with the reviewer's own "STOPPING BECAUSE: … I did not write the report file …" text and a checkout path. Strip that preamble.
6. **The skill trim dropped useful facts.** In `kit/skill.txt` / `SKILL.md`, cutting to fit the 8,192-byte cap removed "a wait is noted on stderr after a second" and "and flags" from the `teamchat help` line. These are small losses of fact made to fit the cap. The R81 disposition already reported the cap to the coordinator.
7. **No issues filed yet.** R94 and R87 both say "**Issue:** TBF". The Dogfood rule asks for a logged issue.

### Checked and clean

- **Rule catalogue:** the rule is in `All()`, the table row is at `GoProjectRules.md:118`, the section is at `:4925`, `src-go/CLAUDE.md:259` is updated, and the count is 82. The `isZero` guard on the constant kind (`testchown.go:224`) stops `Int64Val` from panicking on `""` and does not change `project_test_chown`'s judgement of integer constants.
- **The fixes:** all eight readers now end on `End` alone. `serverestore.go:546` adds the refusal for a page that does not move, since that read has no page bound. The v1 migration keeps its `*End == from` stop. The `servecarry.go:202` and `builder.go:256/295/311/338` chunk tests are correctly left alone (single-event read, page kept, forward head).
- **The tests run production code:** they drive `roomEvents`, `ReadReceipts` (through fakehs fault injection), `LatestOwn`, `fill`, `buildBack`, `newerThan`, `readRoom` and the v1 `history`, not copies of them.
- **Version:** CCY `3.124.456` with a current comment; `REQUIRED_CONTAINER_VERSION` and the Dockerfile LABEL agree at `2.84.456`. Each commit `.450`..`.456` has its own changelog section, and the container 2.84.452 → 2.84.456 jumps match the changelog headers.
- **Plan and docs:** PLAN.md items 16, 18 and 21 match REGISTER R81, R94 and R87. The "nine readers" count matches 8 rule findings plus `windowRead`. `DESIGN-v2-B-member.md`, `verbs.go:308` help, the skill and the changelog describe `--since/--until/--shape`. `SKILL.md` and `kit/skill.txt` carry identical diffs. R87's "8,190 of 8,192 bytes" is confirmed by `wc -c`.
- **Public repo:** added lines hold no usernames, hosts, IPs or emails. "laptop" is a generic role. The `/workspace/untracked/wtsmoke` path follows the existing practice of earlier tracked handoffs.

### Mechanical gates

- **`qa-all.bash`:** not run, as instructed.
- **Targeted tests:** `go test ./rules -run 'TestEmptyPageEnd|TestAllIsValid'` passed. The empty-page and window tests in `admin`, `teamsync`, `engine`, `notice`, `traffic` and `migrate/v1` all passed.
- **`plan-qa --sweep`:** ran from `/workspace`, so it judged the main checkout, not this worktree. It reported 2 blocking findings, both in other plans (00244, 00238), and none in 00265.
- **`ansible-playbook --syntax-check`:** not applicable; no playbook changed.