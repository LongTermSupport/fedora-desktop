## 18:05 · decision · —

Plan-coherence gate findings, resolved by evidence

- Plan 00048 Task 1.0: re-opened. Child "verify ccy works end-to-end (Phase 4, host)" is open and Phase 4 tasks 4.3, 4.6, 4.7 are still open in the same file.
- Plan 00089 Task 1.1: re-opened. Child is a host rebuild and `--no-ssh` proof; cannot be verified in a container.
- Plan 00109 Task 5.4: re-opened (in progress). Children are three host checks (docked unlock, undocked unlock, refresh clearing a black background); not verifiable here.
- Plan 00254 Task 3.1: re-opened, minimal edit. Children are the triage spec items; the parent text records that `--env` does NOT reach the sandbox, so the first child is false as written and none can be ticked.
- Plan 00266 Tasks B.4 and B.8: re-opened, minimal edit. Children are "known, not built" and owner-decision items, genuinely open.
- Plan 022 Task 1.2: three children ticked. Evidence in fedora-install/ks.cfg: lines 354-357 emit ignoredisk, clearpart --list and the part lines for the FDINST branch; lines 370-371 keep clearpart --all and zerombr for first install; lines 348 and 368 echo the two messages.
