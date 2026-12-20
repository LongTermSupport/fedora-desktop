# Conformance review: deployed-command-verb-unchecked (issue #709)

Reviewer: the Defence Before Fix conformance reviewer, against the method specification 1.1.0
(sections 3, 4, 7 and 8), the toolchain contract and the fallback guide. The work reviewed runs
from `828c9eb47` (the defence, red) to `58701545c` (the final work commit). The report at
`892f45224` is reviewed as a record only, and did not change the verdict on the work.

## Verdict

**The remediation does not conform yet.** The defence is real: proven red, blocking, listed, with
an identifier that resolves. The red and green runs reproduce. Every instance the independent
search found is caught and fixed. Four things stop conformance. The rule reports code that
carries no hazard, and the report does not deal with the upper bound. One part of the class is
not detected and has no recorded route. The independent search ran after the rule was written
and run. The original defect was fixed before the sweep was complete. Findings 1, 2 and 6 can be
fixed in the work or the record. Findings 3 and 4 cannot be undone, so the report must state them
as departures, and no conformance claim may be made for clause 3.1's ordering.

## Reproduction (section 7)

I ran everything in my own detached worktree under `untracked/worktrees/`, from fresh checkouts.
No ignored state was needed beyond the Go module cache. The worktree has been removed.

- **Red at `828c9eb47`, through the entry point** (`bash scripts/qa-ansible.bash`): exit 1, two
  findings: `play-claude-yolo.yml:935` (`teamchat help`) and `tasks/nvidia-boot-image.yml:47`
  (`update-only --newest-kernel`). This matches the report.
- **Each widening's red, through the single-rule harness** (`go test ./ansible/ -run DeployedCommandVerb`). Every red fails as recorded, and every following green passes:
  - `f98a23cd3`: FAIL, want 104 and 115. `cea9eaf49`: PASS.
  - `57d9b31ad`: FAIL, want 126. `0786add5d`: PASS.
  - `cbe657b1b`: FAIL, `play-installs.yml` want [64 77 134 148 164], `imported-tagged.yml` and
    `included-tagged.yml` want [8]. `ba0f9dadc`: PASS.
  - `deb292da1`: FAIL, want 137, 142 and 153. `58701545c`: PASS.
- **The tag widening on real code**: the entry point at `ba0f9dadc` (the rule widened, the tree
  not yet fixed) gives exactly the 6 findings the report names.
- **Green at `58701545c`, through the entry point**: exit 0, "no violation of the 38 checks", with
  `deployed-command-verb-unchecked` named in the pass line. `--help` lists it (line 40). The
  fixture harness passes at the same commit, so the rule was loaded and fires.
- **The final rule over the pre-fix trees**: I built the binary at `58701545c` and ran it with
  `--root`. Over the `ba0f9dadc` tree it gives 10 findings. Over the `828c9eb47^` tree it gives
  12, among them all 7 of search-2's rows. The report's counts are confirmed.
- **The originating symptom** (rc 64 on a host with an old `update-only`) cannot be reproduced
  here: it needs a host and an `ansible-playbook` run. I checked by reading instead. Every
  `update-only` since `ec23aa534` prints its usage to stdout with exit 0 on `--help`, so the new
  assert is reached and fires.
- **Probes I ran myself** (a scratch repository, the final binary):
  - Not seen: a command installed by a `copy` whose dest is `.../bin/{{ item }}` in a loop.
  - Not seen: a command installed by a directory copy (`dest: /usr/local/bin`).
  - Reported, as expected: a single-file install called with a flag.
  - Reported with only `seats` judged: a sub-verb call (`seats list`), as recorded miss 4 says.

## Findings, by severity

### 1. The rule reports code without the hazard, and the upper bound is not dealt with (WORK and REPORT; clause 3.1 upper bound, section 4)

Clause 3.1: "If the [Rule] matches code that does not carry the [Hazard], the [Class] is drawn too
broadly and MUST be narrowed. ... One report on code that does not carry the [Hazard] is enough;
there is no tolerated rate."

- The class sentence restricts itself to "a verb or flag a later commit added". The rule judges
  every verb.
- Of the 12 matches over the `828c9eb47^` tree, 5 are calls that search-2 judged outside the class
  because the verb is as old as every copy that can be installed:
  - teamchat-admin `units list`, `team approve`, `team apply` and `team remove --team`
    (`play-teamchat.yml:655, 827, 853, 863`);
  - teamchat-lightning `copy-look` (`play-teamchat-element.yml:333`).
- The report files the verb-age part under "Detected? no ... wider, not narrower (no miss)". It
  then counts these calls as "12 instances". It also says of the teamchat-element call that it "is
  outside the class by the search's dating ... the probe costs nothing", and code was changed to
  satisfy the rule there.
- That is a false report on real code that was absorbed into a fix instead of being judged.

To resolve, do one of the following:

- **Redraw the class** to "any verb or flag of a command another run installed". Write a hazard
  sentence for verbs as old as the command (search-2 gives one: a release that renames a verb),
  and check that the 5 calls carry it.
- **Narrow the rule**, if a static narrowing is possible.
- **Refer the matter**, if neither is possible: it is a rule that cannot reach the upper bound.

In every case, correct the instance count so that it does not mix in-class instances with
matches outside the class.

### 2. One part of the class is not detected, and it has no route (WORK and REPORT; clause 3.1, section 4)

- **The gap.** The class names "scripts in ... `~/.local/bin`" that this repository deploys. The
  rule keys an install by its literal dest file name. My probe shows that a loop install
  (`dest: .../bin/{{ item }}`) and a directory copy are invisible to it, so a call of such a
  command is never reported.
- **It is real.** The tree installs this way today: `play-collaboration.yml:43` (tmate-share,
  tmate-full), `play-network-tools.yml:129` (lan-scan, qnap-finder, speedtest-isp) and
  `play-rclone.yml:557` (`<name>-push`). No current task calls them with a verb.
- **The record.** The rule's package doc calls this "a lower bound". The report's Scope decision
  marks "this repository deploys" as "yes" and does not list this among the in-class misses.
- **The specification.** The agent definition: "A rule narrower than the class the practitioner
  named, without a widening or one of the recorded routes ... is a finding against clause 3.1."

To resolve:

- **Preferred: widen the rule.** Expand `loop` items into a templated dest. It is a small
  change, within the practitioner's authority.
- **Otherwise:** list the gap as an in-class miss, quote the section 4 bullet ("Leaving a [Rule]
  narrower than ... harder to build without [False positives] ..."), and correct the table row
  to "partly".

### 3. The independent search ran after the rule was written and run (WORK, recorded; clause 3.1 steps 2 and 5)

Clause 3.1 requires the techniques to be "chosen and run **before** the [Rule] is run against the
codebase", and the record of the five things before clause 3.2.

- The first search (committed with the rule in `828c9eb47`) is, by the report's own account, not
  independent. It also missed `teamchat help notice`.
- The independent search (search-2, `5a9b0ae09`) came after the rule, after its red run, and
  after three widenings. It was kept blind to the rule and run over `828c9eb47^`, and it was
  thorough: 390 tasks were read, three techniques were used, each technique's unique finds were
  stated, and the search stopped at saturation. Its results were reconciled in its favour (two
  widenings, `cbe657b1b` and `deb292da1`).
- The report states the cause honestly (the searcher could not be dispatched from a sub-agent,
  then the usage cutoff).

The ordering cannot be repaired after the fact. To resolve: the report must state this as a
departure from clause 3.1 and claim no conformance for that clause's ordering (section 7: "Partial
[Conformance] MUST NOT be described as [Conformance]"). It should not just list it under
toolchain gaps.

### 4. The original defect was fixed before the sweep was complete, and three instances were fixed before any rule caught them (WORK; clauses 3.3 Part A and 3.4)

- **The original was fixed early.** `c13f585a6` fixed the originating instance straight after
  the red run. The independent search had not yet run, and 10 further matches were found later.
  The method fixes the original last.
- **Three instances were fixed before their rule.** `3e68c1747` (the tag fix) also fixed search-2
  rows 4 to 6 (`units print --no-container-start`, `lxc apply --phase absent|present --only-teams`) as a side effect. No rule caught those calls until `58701545c`, which is later.
  Their red (`deb292da1`) exists only on fixtures. I reproduced the retrospective run, so the
  rule does catch them on the pre-fix tree. Still, the fix came before the defence.
- **The record is wrong about the order.** The report's Fixes section says "The 10 the tag and
  argv widenings found, in `3e68c1747`". The `3e68c1747` commit message says "6 findings" but
  lists all 8 teamchat calls.

To resolve: state the order as it happened in the report. Rows 4 to 6 were fixed before the argv
widening, and their proof is the fixture red plus the retrospective run over `ba0f9dadc`.

### 5. Known false positives are left in the rule, and the fixes work around them (WORK; clause 3.1 upper bound)

The rule has two known false-report shapes:

- a `--help` check whose task names the command through a variable (issue #714);
- an install in another task file that the same play imports earlier.

#714 is logged, which is correct. But the upper bound tolerates no false report. The fixes chose
the tolerate-then-assert form so that they would not trigger #714, which is a workaround of the
detector's defect. None of these shapes is in the tree today.

To resolve: fix #714 before merge, or record it as an owner decision with that bullet. Either
way, say that the fixes' form was chosen around it.

### 6. Narrowings and misses have no retained fixture, and the docs lack the narrowing sentences (WORK; clause 3.3 Part B)

- **No retained fixtures.** Part B: "Where the narrower shape was chosen from the outset ... the
  before state is a [Fixture] of the wider pattern the [Rule] does not catch, retained as the
  record of what was left out." The fixture tree holds no case for any of these:
  - the sub-verb (miss 4);
  - the install behind a `when:` (miss 5);
  - the loop or directory install (finding 2);
  - the two false-report shapes (finding 5).
- **No narrowing sentences in the docs.** The sentence behind the same-run exclusion ("the copy
  the call meets is the one the same run installed ...") is only in the report. Part B wants it
  in the remediation docs. `CLAUDE/QA.md#deployed-command-verb-unchecked` has no "What it leaves
  out" part, though the neighbouring rules have one.

To resolve: add the fixtures, marked as not reported, and add a "What it leaves out, and why"
part to the QA.md section.

### 7. The 13 known wider-class hazards are not recorded where decisions can be found (WORK; section 4, clause 8.7, the 1.1.0 obligation on deferred defects)

- Search-2 found 6 deployed programs making 13 unchecked calls with a verb, for example
  `shutdown-with-update` calling `ccy-sessions notify` with only a `-x` check.
- The report refers them with counts (fixed 0, remaining 13), which is right. But they are
  recorded only in the report, and no GitHub issue or plan holds them. Version 1.1.0 requires a
  deferred defect to be recorded where the project's other decisions can be enumerated, naming
  the class.
- The referral also quotes the bullet for "no [Instance] of it exists today", and the report
  itself says that ground no longer applies.

To resolve:

- file an issue (or a plan) naming the wider class and its 13 call sites;
- quote the bullet that fits: the 3.1 table's "Whether the next wider [Rule] is built", or
  "Deciding that a [Class] will not be defended at all, where a [Rule] for it is achievable".

### 8. The reported behaviour is not pinned by a runner check, and the report gives no reason (REPORT; clause 3.1, fifth record item)

The defect was reported as a behaviour: the play stopped at rc 64. Clause 3.1 requires the record
to state "whether the reported behaviour is also pinned by a check a [Runner] executes ... and
where neither is offered, why not."

The report offers only the rule's red and green runs and a rule unit test
(`TestDeployedCommandVerbUncheckedCatchesTheIssue709Shape`). Neither runs the play against an old
`update-only`. To resolve: name a runner check (for example a VM lab scenario), or say why none is
offered.

### 9. Smaller errors in the record (REPORT)

- **"Proof"** lists only the `f98a23cd3` and `57d9b31ad` widenings. It omits the reds
  `cbe657b1b` and `deb292da1`, which appear only in the Scope decision.
- **"The rule is merged at the width above"** is not true: `828c9eb47` is not on `origin/F44`.
  Say "will merge".
- **Quotation check.** Every specification quotation in the report is verbatim in the copy I was
  given (version 1.1.0, 2026-10-02):
  - the "shared a blind spot" sentence;
  - the two section 4 bullets;
  - the widening sentence.
    The "Clause 3.3 Part B's sentence" quotations are the practitioner's own sentences, not quoted
    from the specification. They are labelled correctly but read as if quoted from it.

## What passed

- **Clause 3.2.** The detector reads code. It is a bespoke rule in the project's own Go Ansible
  gate, the right host, with a reason given for not using semgrep (the class spans files).
- **Clause 3.3 Part A.** The red commit is separate from the fixes. Every widening has a red
  commit of its own. All of them reproduce from a fresh checkout.
- **Clause 3.4, search-2's instances.** Each of the 7 is caught and fixed. Each fix addresses the
  hazard: a `--help` assert naming the play, an install given the call's tags, or a
  probe-then-assert. None of them is a suppression or a baseline. The report records which
  fixes were examined individually and which were applied as a group.
- **Clause 3.5.** The rule is blocking in `qa-ansible.bash` (exit 1), which `qa-changed`,
  `qa-all` and CI run. The green run went through that entry point.
- **Clause 3.6.** The message is terse and names the command, the verb, the installing play and
  the fix. The identifier resolves to `CLAUDE/QA.md#deployed-command-verb-unchecked`, versioned
  with the rule. The docs give the correct construction (clause 8.4). The rule is listed by
  `--help` (clause 8.5).
- **Clause 3.1, the rest of the record.** The next wider rule is named. The scope covers every
  YAML tree the class can occur in, and the scanned files match it.
