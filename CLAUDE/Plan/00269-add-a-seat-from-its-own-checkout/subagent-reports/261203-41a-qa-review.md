# QA review: Plan 00269 decision 4.1-a (1f60aff34..e62f84f98)

The qa-reviewer agent's reply, kept verbatim in substance (it is read-only and cannot write).

**Verdict: BLOCK.**

1. Blocking (Defence Before Fix): the `reissue.command` allowance (`seatnumbertext.go:28`) and
   the LXC doc's `allowed.tsv` row keep known instances; R90 (`REGISTER.md:2247`) allows no
   exceptions, and keeping a known instance is the owner's decision, so Task 4.1 should not be
   ticked.
2. Blocking (same rule): `carry/seal.go:220` and `restore/merge.go:285` still name
   `--handle <pending handle>`, just outside the widened trees; widen to them or have the owner
   decide.
3. Should fix: `Left` returns not found when the pool no longer has the seat, and the park
   reports "Nothing to do" though the member may be unparked.
4. Nit: `PLAN.md:3` repeats "Tasks 4.2 and 4.3 done".

Checked and clean: the version bump (3.124.440 / 2.84.440, changelog), `docs/agent-bus.md` and
the hot help against the code, no leaks. Gates: Go tests untagged and `ccyteamstest`, the rule's
fixtures red to green, the rule over admin, reissue, carry, restore and hot (green, carry and
restore being outside its trees), `qa-seat-text`.

## Disposition (the worker)

1. Not changed here: the coordinator took decision 4.1-a under R90 and allowed exactly this
   outcome for "an admin recovery path where the handle is the only key", with the reason in the
   plan and journal and the coordinator told. Raised again with the coordinator, who may put it
   to the owner.
2. Raised with the coordinator (outside the scope the decision named); listed under the rule's
   "Not caught".
3. Fixed: a seat the pool no longer has is an error naming it (`TestLeftOfASeatThePoolNoLongerHasFails`).
4. Fixed.
