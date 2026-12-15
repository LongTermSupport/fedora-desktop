# DBF conformance review: project_statfs_block_size (issue #657)

Specification: method 1.1.0 (sections 3, 4, 7, 8 read first). Reviewed commits: defence 4f07f1388,
fix cf8e283a2, widening b332c30bd (final). Draft report: `dbf/dbf-report-statfs-block-size.md` (uncommitted).

## Reproduction (section 7)

- Red at 4f07f1388 (detached worktree of my own, driver built from that commit):
  `go test ./rules/ -run TestStatfsBlockSize -count=1` in `src-go/qa` is `ok` (fixtures fire).
  `go vet -vettool=<driver> ./...` in `src-go` reports exactly one finding,
  `internal/wsi/app.go:89:9 ... (project_statfs_block_size)`; in `src-go/qa` none.
  `<driver> help project_statfs_block_size` resolves offline to the Doc text. RED CONFIRMED, on the
  originating instance, in a commit of its own.
- Green at b332c30bd: driver rebuilt, fixture test `ok`, vet over both modules 0 findings of this
  rule, the rule appears in the driver's `help` listing (loaded), `go test ./internal/wsi/
  ./internal/diskspace/` ok. GREEN CONFIRMED for the rule and the targeted tests.
- NOT done: a full `./scripts/qa-changed.bash --base origin/F44` through the entry point (about 20
  minutes; the remediator's run is pending and the report's "Conformance review: Pending" records
  none). Clause 3.5's "demonstrated through the entry point" is therefore UNVERIFIED by me; I used
  `go vet -vettool` plus the targeted tests. Not verified: the `.github/workflows/qa.yml` path, the
  "285 rules" count, and that the original-defect tests fail on the pre-fix code (they enter history
  in the same commit as the fix, cf8e283a2; the red figure `40960 vs 10240` rests on the report).
- Quotations: the three clause quotations in the Scope decision (3.3 Part B, 3.1 single-instance,
  section 4 next-wider-rule bullet) match the specification verbatim (whitespace-normalised check).

## Findings, by severity

1. MEDIUM, about the work and the report. Clause 3.1 (class bounds), section 4 (bullets on the next
   wider rule and on a class left undefended). The class sentence recorded at attribution names
   "C/Python f_bavail, f_bfree, f_blocks (statvfs)". The rule is Go only and does not detect that part;
   the Scope decision table says so ("no, in-class miss, referred"). The route used is the section 4
   next-wider-rule bullet, but that bullet "reaches no further than the one wider rule already on the
   record", and the referral bundles two extensions (cross-function flow in Go, and a Python semgrep
   rule). A Python part named inside the class is not a "wider rule"; it is part of the class the
   practitioner drew, which no widening or recorded route (owner decision on an undefended class where a
   rule is achievable) covers as written. Resolve either by redrawing the class sentence to Go (the
   practitioner's call under section 4 bullet 1, with the sentence for why Python is outside, e.g. no
   tracked reader and a separate detector) and naming ONE next wider rule, or by building the semgrep
   rule and fixture, or by referring the Python part under the "class will not be defended where
   achievable" bullet.

2. MEDIUM, about the work. Clause 3.1 (rule no narrower than the class), 3.3. A same-class spelling the
   rule misses and the record does not name: the arithmetic done by method call, e.g.
   `new(big.Int).Mul(big.NewInt(int64(st.Bavail)), big.NewInt(int64(st.Bsize)))`. I probed the final
   driver with 11 spellings in a scratch package: float64 and int64 conversions, parenthesised count,
   a Bsize copied to a variable, a count doubled by `+=`, `Bavail*4*1024` and `Bavail*100/1024` were
   all reported; the struct-field carry (`holder{free: st.Bavail}` then `h.free * Bsize`) was missed,
   as the Doc says; the `math/big` form was missed and appears in neither the Doc's "Not caught", the
   catalogue nor the report's table. No fixture holds it as the record of what was left out (3.3
   Part B). Resolve: widen the rule to calls of `Mul`/`Div`/`Lsh` with a count operand, or record it
   with the cross-function gap as left-out, with a retained fixture, and refer it with finding 1.

3. LOW, about the record. Clause 3.1 ("recorded before clause 3.2") and the Scope decision's "written
   before the sweep". The search file first appears in 4f07f1388, the same commit as the rule; the
   Scope decision lives only in the uncommitted report, and PLAN.md carries only ticked tasks. The
   history shows no point at which the search or the scope decision preceded the rule. The search file's
   content is credible (two independent techniques, each with what it alone found, rule directory
   excluded) but ordering is asserted, not shown. Resolve: commit the report with the Scope decision
   and state how ordering is evidenced (journal entries with time, or the search file's own commit
   before the rule); do not rewrite history.

4. LOW, about the proof. Clause 3.3 Part A / 3.1 step 3. The widening to decimal units (fixture
   `decimalUnit`) and its fixture arrive in one commit (b332c30bd). "Red before, green after" cannot be
   reconstructed from commits, only from the report. The fixture does fire at the final commit. I could
   not rerun the old rule on the new fixture (history-rewriting-adjacent checkout was blocked in the
   sandbox), so the red-before claim is UNVERIFIED. Resolve: split the fixture into its own commit
   before the rule change, or say the proof rests on the report.

5. LOW, about the report. Clause 3.5, section 7. "Conformance review: Pending" and the green entry-point
   run are not recorded; the Permanence section claims green through `qa-changed.bash` without a result.
   Fill in once that run ends, with the rule's appearance in its listing.

## Checked and found sound

- Rule exists in `rules.All()` and blocks via the go-qa analyzers stage; message carries the stable
  identifier; the identifier resolves through the driver's `help` to Doc shipped in the repo, and the
  catalogue row and section exist in `CLAUDE/GoProjectRules.md`.
- Sweep scope: first-party Go in both modules, tests included; the other languages by the independent
  search (text search over every tracked file, plus reading). Count 1, matching the search; fix of
  `freeKB` through `internal/diskspace`, no suppression, no baseline; one instance, examined
  individually.
- Findings of the search file are all placed (caught, or outside the class with a sentence); the
  narrowings each carry a sentence, and the multiple-of-1000 gap was widened rather than kept.
- The next wider rule is named with a reason and referred under a verbatim section 4 bullet (form is
  right; the content problem is finding 1). Count fixed 1, remaining 0.
- The original defect is fixed after the sweep, last, with tests in `wsi` and `diskspace`.
- Gaps reported, not worked around (go-qa-ci docs_dir; the searcher's missing Write tool).

# Second review (commits 16e8b5897 and 69be37f45; tip 69be37f45)

I did not run a second full `qa-changed` run; the coordinator is running it. Reproduced here: the
targeted checks and probes below, in a throwaway detached worktree and the review worktree.

## Reproduction

- (a) `go test ./rules/ -run TestStatfsBlockSize -count=1` in `src-go/qa`: ok. My `math/big` probe is
  now reported: `new(big.Int).Mul(big.NewInt(int64(st.Bavail)), big.NewInt(int64(st.Bsize)))` and
  `n.Mul(n, big.NewInt(4096))` on a count-holding `n` are flagged; `n.Mul(n, ...Frsize...)` is silent.
  Finding 2 (first review) RESOLVED.
- (b) `semgrep --test --config .semgrep/statvfs-size.yml .semgrep/statvfs-size.py`: all tests passed.
  `./scripts/qa-statvfs-size.bash`: `proved: statvfs-block-size`, `passed: 448 failed: 0`.
  `go test ./cmd/qa-statvfs-size/` in `src-go/qa`: ok.
- (c) Python probe, ten spellings, `semgrep --config .semgrep/statvfs-size.yml`:
  flagged: `st.f_bavail * st.f_bsize`; `(st.f_bavail + 0) * st.f_bsize`; a Bsize copied to a variable;
  `int(st.f_bavail) * int(st.f_bsize)`; `st.f_bavail * 4 * 1024`; a product nested in a `%` format.
  Silent (correctly): `st.f_bavail * st.f_frsize`. MISSED: the augmented form
  `free = st.f_bavail; free *= st.f_bsize`; `getattr(st, "f_bavail") * st.f_bsize`; and the tuple form
  `st[4] * st[0]` (`os.statvfs` returns a tuple, so index reads are a real spelling).

## Findings

1. MEDIUM, about the work (clause 3.1, lower bound; 3.3 Part B). The Python rule is narrower than the
   Go rule and than the class sentence on spellings: the augmented assignment (`*=`, `//=`, `<<=`)
   is missed, although the Go rule and the Go fixtures (`compound`) cover it and the report's table
   row says "the forms above in Python" are detected. The report's own Python width line lists only
   product, quotient and shift, so the table row overclaims. No fixture records what was left out.
   Resolve: add the compound forms (a pattern for each, with a fixture line each) or narrow the table
   row and record the compound form as left out with a retained fixture and the next-wider-rule or
   owner route. Tuple indexing and `getattr` are lower: widen or record them with the same fixture
   discipline, since neither is named in the rule's header comment.
2. LOW, about the report (clause 3.1, record). The report's catalogue of what is not caught covers
   cross-function flow only; the Python misses above and the Go cross-function gap should sit in one
   list. Resolve with finding 1.
3. LOW, about the proof (3.3 Part A). The widening reds (decimal unit, `math/big`, Python) are
   between-commit runs quoted in the report with a stated caveat, not commits of their own; the
   report says so. I accept this as honestly recorded, but it remains UNVERIFIED by me.
4. LOW, about the report. "Conformance review" is still to be filled from this verdict, and the
   entry-point green run (the coordinator's `qa-changed` on 69be37f45) is not yet recorded.

## Resolved or accepted since the first review

- First-review finding 1 (class sentence names Python, rule Go only): RESOLVED by building the Python
  rule rather than referring it; the referral now names the single next wider rule (cross-function,
  field and file flow, in both languages) under the verbatim section 4 bullet. No C exists
  (the report's `git ls-files` claim is plausible: one vendored `.c` file); not re-verified.
- First-review findings 3 and 4 (record ordering; widening red): the report now states the ordering
  caveat (search file written before the rule but committed with it) and the between-commit red runs.
  Ordering still rests on the session record, not the history; accepted as recorded, not as shown.
- Gate wiring for the Python rule exists (a `qa-gates.tsv` row, a `qa-changed` check, a blocking
  wrapper that refuses to pass over a file semgrep did not read); the real-tree Python count is 0.

## Verdict

The Go rule is conforming as drawn. The remediation does not yet conform: finding 1 (the Python rule
misses the compound spelling the Go rule catches, and the report claims it) must be widened or
recorded. Findings 2 to 4 are record items. Nothing else new.

# Third review (commit 2f1894dbc)

The full `qa-changed` run is the coordinator's; I did not start one.

## (a) Reproduction

- Red: the rule as of 69be37f45 (taken from history) run with `semgrep --test` over the fixture of
  2f1894dbc, copied out of the rule's exclude path, reports `missed lines: [34, 37, 39, 41, 43, 81,
  52, 54], incorrect lines: []`. This is exactly the coordinator's list. It is a between-commit run, as
  the report says; it is not a commit of its own (clause 3.3 Part A, accepted as recorded before).
- Green: `semgrep --test --config .semgrep/statvfs-size.yml .semgrep/statvfs-size.py` all passed;
  `./scripts/qa-statvfs-size.bash` `proved: statvfs-block-size`, `passed: 448 failed: 0`;
  `go test ./cmd/qa-statvfs-size/` in `src-go/qa` ok.

## (b) Probes (28 spellings, rule at 2f1894dbc)

Correctly reported: product with `f_bsize`; parenthesised count; Bsize held in a variable; augmented
`*=`; `int()` casts; `* 4 * 1024`; `getattr(st, "f_bavail") * st.f_bsize`; `st[4] * st[0]`; a product
nested in a `%` format; walrus inside the product (`(n := st.f_bavail) * st.f_bsize`); `free *=
(st.f_bsize)`; `(free) *= st.f_bsize`; `free //= 1024`; a product inside `sum([...])`; `fstatvfs`; a
product plus a Frsize name elsewhere in the function (the `between` defect is fixed); `st[3] * st[0]`.
Correctly silent: `f_bavail * f_frsize` (also `// 1024`), `st[3] * st[1]`.

Missed:

1. `_, frsize, blocks, *_ = os.statvfs(p)` then `blocks * 4096`, and the same unpacked from a name
   then `blocks * st.f_bsize`; `f_bsize, f_frsize, f_blocks, f_bfree, f_bavail = os.statvfs(p)[:5]`
   then `f_bavail * f_bsize`. IN CLASS (a count read from the statvfs result). Widen: the rule already
   follows a name assigned a count, and the fixture names the index forms; unpacking is the same
   read. This is the commonest way Python code spells it, so it should not be left out.
2. A walrus-assigned name used later: `if (n := st.f_bavail) > 0: return n * st.f_bsize`. IN CLASS,
   same mechanism as a plain `n = st.f_bavail`. Widen (the walrus inside the product is already seen).
3. Operator spellings: `st.f_bavail.__mul__(...)`, `int.__mul__(count, 4096)`, `operator.mul(count,
   size)`. IN CLASS but exotic, no sight of one in the tree. Go's `math/big` calls were widened for
   the same reason, so consistency says widen; the alternative is to record them as left out, with a
   `ruleid`-free fixture of the wider pattern kept (clause 3.3 Part B), and refer them with the one
   wider rule.
4. A count carried through a dict or other container (`d = {"free": st.f_bavail}; d["free"] *
   st.f_bsize`): OUT of this rule's reach as flow, and the one wider rule already on the record
   (field and container flow). Record only; no change.

## Findings

1. MEDIUM, about the work (clause 3.1 lower bound; 3.3 Part B). Misses 1 and 2 are in the class and
   unrecorded: the rule's header and QA.md "What it sees / does not see" should be checked for them.
   Resolve by widening (unpacking from a statvfs result or a name holding one, and a walrus-assigned
   name), each with a `ruleid` and an `ok` line, or by recording them with fixtures of the wider
   pattern kept and referring them. Doubt is not a narrowing sentence: no sentence can be written that
   the hazard cannot arise in `blocks * 4096` after unpacking.
2. LOW (same clauses). Miss 3: widen or record, as above.
3. LOW, about the report. The report's Python "Width" and the table row must match what is seen; I did
   not re-read the final text of QA.md and the revised report after 2f1894dbc beyond the table lines
   already cited, so I mark that UNVERIFIED. The Conformance review section still awaits this verdict
   and the entry-point result.

## Resolved

- Second-review finding 1: the augmented forms, `getattr` and the index forms are now seen; the
  `between` defect the practitioner found is fixed and has a fixture. RESOLVED for those spellings.

## Verdict

Not conforming yet: the Python half still misses unpacking and walrus-assigned counts, which the rule
already follows for plain assignment. Everything else I probed behaves as claimed.

# Fourth review (commit a0a0168fc)

The full `qa-changed` run is the coordinator's; I did not start one.

## (a) Reproduction

- Red: the rule of 2f1894dbc (from history) run with `semgrep --test` over the a0a0168fc fixture, copied
  out of the exclude path: `missed lines: [103, 110, 112, 81, 91], incorrect lines: []` (five wrong
  lines, as stated). A between-commit run, as the report records.
- Green: `semgrep --test` all passed; `./scripts/qa-statvfs-size.bash` `proved: statvfs-block-size`,
  `passed: 448 failed: 0`; `go test ./cmd/qa-statvfs-size/` in `src-go/qa` ok.

## (b) Probes (28 earlier spellings and 12 new, rule at a0a0168fc)

Third-review misses 1 to 3 now reported: unpacking from the call, from a name, and from a `[:5]` slice
then `blocks * 4096`, `bavail * bsize`; a walrus-bound count in an `if` and a `while` test then
`n * st.f_bsize`, `n << 12`; `st.f_bavail.__mul__(st.f_bsize)` and `operator.mul` with a bsize or
constant side; a stand-in `for st in [os.statvfs(p)]` loop variable. Correctly silent:
`bavail * frsize` and `blocks * frsize` after unpacking, `bavail / blocks`, `n * st.f_frsize`,
`operator.mul(st.f_bavail, st.f_frsize)`, `st[3] * st[1]`.

Remaining behaviour that is not as claimed or not seen:

1. FALSE POSITIVE (clause 3.1 upper bound, "one report is enough"): `_, frsize, blocks, *_ =
   os.statvfs(p); size = frsize; return blocks * size` is flagged (probe line 19). The size is the
   fragment size, held in a second name. The rule excludes a name unpacked at index 1 and a name
   assigned `st.f_frsize` (the `size = st.f_frsize` form is fixtured), but not a name assigned an
   unpacked Frsize name. Widen the exclusion (a name assigned from a name unpacked at index 1) with a
   `between`-style fixture line, or record the narrowing sentence; no hazard sentence is possible, so
   widen.
2. `operator.imul(count, 4096)` (the in-place function form, not in the header's list) and
   `int.__mul__(count, 4096)` (the unbound-method call) are silent. In class, exotic, no instance
   in the tree: widen if cheap, else record with the other function-call spellings.
3. A count in a dict or other container, `d = {"free": st.f_bavail}; d["free"] * st.f_bsize`: record
   only, under the one wider rule (cross-function, field and container flow). Unchanged.

## (c) QA.md "statvfs-block-size" and the rule header against the rule

QA.md "What it sees" lists the product, the quotient, the shift, the augmented forms, `operator` and
dunder calls, `getattr`, index, a name assigned a count (walrus included), and unpacking; "does not
see" names the container and multi-name flow and points at the Go rule's limit. That matches what I
observed, except: it lists `operator.mul` and `__mul__` generally, while `operator.imul` and the
unbound `int.__mul__(...)` are silent (point 2), and it does not mention the false positive of point 1.
I did not re-read the whole revised report text; its Conformance review section is still pending.

## Findings

1. LOW to MEDIUM, about the work (clause 3.1 upper bound): the false positive in point 1.
2. LOW, about the work and the docs (3.1 lower bound; 3.3 Part B): point 2, and the QA.md and header
   wording that implies every `operator` spelling is seen.
3. Third-review findings 1 and 2 (unpacking, walrus, operator and dunder calls): RESOLVED.

## Verdict

Close, not yet conforming: one false positive and one unrecorded exotic spelling remain. Neither
touches the Go rule or the originating fix. Once point 1 is fixed with a fixture (or shown to carry a
hazard sentence), point 2 is widened or recorded, and the entry-point result is recorded in the
report, I would conform the remediation.

# Fifth review (commit 787e3374f)

The full `qa-changed` run is the coordinator's; I did not start one.

## (a) Reproduction

- Red: the rule of a0a0168fc (from history) over the 787e3374f fixture, copied out of the exclude path:
  `missed lines: [117, 119], incorrect lines: [127]`, as stated.
- Green: `semgrep --test` all passed; `./scripts/qa-statvfs-size.bash` `proved: statvfs-block-size`,
  `passed: 448 failed: 0`; `go test ./cmd/qa-statvfs-size/` in `src-go/qa` ok.

## (b) Probes

- Fourth-review false positive fixed: `size = frsize; blocks * size` after unpacking is silent.
- `operator.imul`, `ifloordiv` and `int.__mul__`, `int.__lshift__` with a count are reported;
  `int.__mul__(count, st.f_frsize)` is silent. The earlier 28-spelling set is unchanged, with
  `int.__mul__(count, 4096)` (earlier t20) now reported too.
- Adjacent, all one-name-hop limits of the same kind:
  1. `size = frsize; other = size; blocks * other` (two copies of the fragment size): flagged.
     `size = frsize * 1; blocks * size`: flagged. Both are false positives, but only through a copy
     of the size by more than one hop or an expression; contrived, no instance in the tree.
  2. `size = blocks; size * 4096` (a count copied from an unpacked count name): silent.
     In class, the same hop limit.

## (c) Verdict

Everything within the practitioner's authority now conforms to the extent I can reproduce it: the Go
rule and its widenings, the Go fix and tests, the Python rule, its blocking gate, and the records of
the search, scope and referral. The adjacent items in (b) are one limit, a name followed one hop
only, which QA.md already lists under what the rule does not see ("through more than one name") and
which belongs to the one wider rule on the record (cross-function, field and container flow, in both
languages). The false-positive side of that limit should be named in QA.md and the header beside the
miss side, with a retained fixture, since clause 3.1's upper bound counts a false report; I treat it
as a record finding, not a work finding.

Remaining record findings only:

1. LOW: name the two false-positive forms (chained or expression-derived fragment size) next to the
   miss in QA.md "does not see" and the rule header, and keep a fixture line of each as the record of
   what was left out (clause 3.3 Part B).
2. LOW: the report's Conformance review section and the entry-point green result (the coordinator's
   `qa-changed` on the final commit) must be recorded; I have not seen either. The report text after
   787e3374f was not re-read in full, so any claim in it beyond those cited here is UNVERIFIED.
3. The widening and fix reds remain between-commit runs, recorded as such (accepted earlier).

## Verdict

Conforming as to the work, subject to the entry-point result being recorded and finding 1 written
down. Not a conformance claim for the report until finding 2 is filled in.
