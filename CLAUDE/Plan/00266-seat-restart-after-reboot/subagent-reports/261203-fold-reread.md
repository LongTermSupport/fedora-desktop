# project_error_folded_to_absence: the "examined for one type, default still absent" shape (review finding W6)

Files touched: `src-go/qa/rules/foldabsence.go`, `foldabsence_test.go` (unchanged),
`testdata/foldabsence/src/fix/internal/{badfold,goodfold}/*.go`.

## The shape

`keeper/seats.go` `reread`: in the failure branch `code := state.CodeMissing` ("missing"), then
`errors.AsType[*state.InvalidError](err)` replaces it for one kind. Every other error keeps
"missing". The old rule skipped any branch in which err was examined anywhere.

## Fixtures (written first)

badfold (each `// want` on the outer `if err != nil`): RereadAsType, RereadAs, IsThenFold
(`errors.Is` arm returns, claim after the if), ElseFold (claim in the else of the told error),
SwitchDefault, TypeSwitchDefault (claim in `default`), NegatedBody (`if !errors.Is(...) { claim }`).

goodfold (must stay clean): DefaultNotAbsent (same shape, default says "unknown"), DefaultWrapped,
NegatedGuard (`if !errors.Is(err, NotExist) { return err }` then the claim), ElseOfNegated,
SwitchGuarded (claim only in the `errors.Is` case), TypeSwitchGuarded, ElseIfChain, Derived
(`gone := errors.Is(...)`, claim under `if gone`), DerivedPair (`_, own := errors.AsType[..](err)`).
The old Told, Nested, Legacy, Typed, Usage, Generic fixtures are unchanged and pass.

## Red

Before the rule change: `TestErrorFoldedToAbsence` failed with exactly seven
"no diagnostic was reported matching `error is read as absence`" lines, at the seven new badfold
lines; no goodfold line failed.

## Rule change

When the failure branch claims absence AND examines err, it is now still reported if a claim is
made on a path the examination does not guard (`folder` in foldabsence.go):

- Guarded: the body of an `if` whose init or condition examines err (or a variable assigned from
  an examination: `gone := errors.Is(..)`, `_, ok := errors.AsType[..](err)`); a `case` clause of a
  switch whose tag is err or whose case expressions examine it; a case of a type switch on err
  (not `default`).
- For a negated test (`!x`, `x != y`): the body is NOT guarded (it is the "other errors" path), the
  else is, and so is the rest of the enclosing block after it (the early-return guard).
- Not guarded, so a claim there is reported: an else of a positive test, a `default`, statements
  after a positive test, and any claim in a statement that examines nothing.
- A statement that holds an examination somewhere inside (a loop, a closure) is treated as
  examining, as before (no report), to keep false positives low.

The Doc comment still names "an err examined to pick one type while the rest still folds" under
"Not caught"; that sentence needs removing in the catalogue step (GoProjectRules.md row too). I did
not touch those files (outside the assigned set).

## Verification

`go test ./rules -run "TestErrorFoldedToAbsence|TestStatErrorDropped|TestAllIsValid"`: ok.
Two false positives found by the first sweep were fixed with fixtures (derived variable, and a
multi-value assignment of derived variables): deliverloop.go `connect` and
qa `branchdelete/run.go` `run`.

## Sweep (both modules)

- src-go: three findings
  - `internal/teamchat/member/keeper/seats.go:234` (already flagged by the old rule; `rewatch`,
    watch failure published as `CodeMissing`)
  - `internal/teamchat/member/keeper/seats.go:254` (`reread`, the new shape)
  - `internal/ghaccount/app.go:467` (NEW, unexpected): in `if _, err := os.Stat(given); err != nil`
    the message tells NotExist from the other errors correctly, but the branch then returns the one
    sentinel `errVaultFileMissing` for both. Judge: the printed message is right, the returned
    value (named "missing") says absent for a stat failure. Genuine fold of the sentinel; not
    fixed here.
- src-go/qa: clean.
- Caveat: during the sweep other agents' edits left `internal/ftpcamera` and `internal/reclaim`
  unable to type-check (`onPath`/`have` now return two values), and `internal/nvidiastatus` did in
  an earlier pass, so those packages were not analysed. Re-run the sweep once they compile.

## False-positive analysis

Remaining fold risks: a claim made on a path guarded by something the rule cannot see (a helper
`isGone(err)` result stored in a struct field, a guard through a map, a claim reached only after an
`os.IsNotExist` check split across a function boundary) would be reported. Derived variables are
followed only within the failure branch. A claim in an if with positive test whose body is judged
guarded never reports, so `if errors.Is(err, X) { claim-wrong-thing }` is not judged (same as
before). Observed over both modules: zero false positives after the two fixes.

The throwaway runner `src-go/qa/cmd/zz-foldscan` was removed by the sweep script.
