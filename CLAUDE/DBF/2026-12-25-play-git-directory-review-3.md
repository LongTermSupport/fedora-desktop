# Third conformance review: git in a directory a play did not check (issue #792)

The reviewer's report on `268ae922b`, as returned. What a local guard matched in two commands is left out, marked `[…]`.

**Verdict: does not conform.**

**Refusals ([…])**

1. My check that the export files match their commits was refused ([…]). Dropped, so **export fidelity is unverified**.
2. A combined command was refused over […], my search for the include reader. I dropped that search. It also held a print
   of the QA.md section, which I then read with Read; judge whether that routed round the refusal.

**Reproduced (on the exports)**

- Red gate on red tree: exit 1, 8 findings of the rule, no others.
- Final gate: `--root` red 8; `--root` old 18, matching 4+4+9+1; no root exit 0, 40 checks. `--help` lists the rule.
- `go test` of both packages: ok (cached).

**Second review's findings**

1 resolved. 2 resolved. 3 `--sort=` resolved, sibling open (C). 4 its examples resolved; see B. 5 resolved. 6 its forms
resolved; the verb filter opens A. 7 partly (F). 8 **not resolved** (D). 9 counted, but see E. 10 resolved except G.

**Must fix** (code behaviour is reasoning only)

- A. WORK (3.1), new with this fix. A helper's `git -C` counts only if the verb is in `verbs`, which lacks `init`, `clone`,
  `lfs`, `sparse-checkout`, `maintenance`.
  - New miss: `run git -C "$d" lfs pull`.
  - New false report: `run git -C "$d" init; git -C "$d" log`, as the init no longer counts as making `$d`.
- B. WORK (3.1 upper bound). `GIT_DIR=/x bash -c 'git log'` and `GIT_CEILING_DIRECTORIES=/x eval 'git log'` are reported: the
  inner judgement ignores the call's assignments.
- C. WORK (3.1). `git ls-remote --sort version:refname origin` is still clean: the key is taken for an address.
- D. WORK (s4, 3.3B). The record says the hazard is present under `files/`. So rewording the class is a Suppression, not a
  Narrowing, and not the practitioner's or coordinator's to make. s4: leave the rule "unmerged rather than merged in a
  weakened form"; it must not block "until every [Instance] is fixed". The one-case allowance does not apply. Get the owner's
  answer before landing.
  - The telling is mostly honest: date, reason and count are given. But "has no exclusion" is wrong.
  - The folder is not named, so the owner cannot judge the exact-path option.
- E. WORK (s4). Referral 2 is the practitioner's work. Judging one program and reading Python by its first line need no
  owner. It is "not judged", so not yet a known instance.
- F. RECORD (3.1). The third search did not read installer shell. Say saturation is not shown there.
- G. RECORD (3.6, 8.5). The rule's text can mislead:
  - QA.md opens with "shell a play writes to a machine", the old, wider class.
  - The `--help` and table line, "shell a play writes", omits the `files/` exclusion, stated only further down the section.

**Remarks**

- A top-level `cd` anywhere, even later or inside `$(...)`, makes a top-level `git_here` reported.
- A clone inside a function, then use at top level, is reported (matches QA.md).
- `grep git -C 2 log` is still reported.
- QA.md's "Not read" list omits shell written by `blockinfile` or `lineinfile` outside the includes (from its bullets; reader
  unchecked).
- The record may now say the red run was reproduced, subject to refusal 1.

**Quotations and referrals:** the 3.3 and section 4 quotations are verbatim ("Clause 4" means section 4). Both referrals carry
counts: 0/11 and 0/1.

**Programs run:** bash, cat, ls, wc, awk, git (log, status, diff, show, grep, rev-parse), `qa-ansible.bash`, `go test`, Read. I
wrote no file; the gate writes its own JSON under `/tmp`.

**Not checked:** export fidelity; the include reader; my examples as fixtures; "98 files, 11 places"; the four `files/` rows;
`qa-changed`/CI routing; `meta-deploy.list`; alias suite; lint and full QA; toolchain contract and guides.
