# Defence Before Fix report: a Go test that walks the tree does not run when a walked file changes (issue #737)

## Specification followed

The project's hard rule (`CLAUDE.md`, "Defence Before Fix") and the `defence-before-fix:dbf`
skill. The independent search is in
[2026-12-24-unrouted-tree-walk-search.md](2026-12-24-unrouted-tree-walk-search.md).

## Toolchain

Language: Go tests, and the routing table `scripts/qa-routing.tsv` that diff-mode QA reads. Rule
host: the tests of `src-go/qa/changed`, which already judge that table against the paths Go source
names (`goreads_test.go`, `realtree_test.go`). No new gate: the Go gate runs them.

## Defect and class

Originating instance: a play gained a `register:` with no census row. Its own CI run was green,
because no row sent a play to `qa/ansible`, whose test walks every play. The next full run was red.

Class: a Go test reads files of the checkout that it finds by walking or listing, so no Go source
names them, and a change to one of those files does not run the test in diff mode.

Hazard: a change lands green and turns a later, unrelated full run red.

## Rule

`TestEveryFileATreeWalkReadsRunsTheWalkingTest`: `treeWalkers` says, for each walking test, which
files its walk opens. Each published file outside `src-go/` is planned alone, and each walker that
opens it must be in that plan.

`TestEveryTestThatListsFilesSaysWhatItLists` finds the walkers: a `_test.go` file that itself calls
`WalkDir`, `filepath.Walk`, `ReadDir` or `Glob`, or runs `git ls-files`, must be in `treeWalkers`,
or in `ownTreeWalkers` with the tree it lists.

`TestEveryPackageThatNamesAWalkedFileRunsForIt`: a row with the flag `walked` is exempt from the
older check that a row's packages name its files, so a package that does name one of them needs a row
of its own for it.

A row flagged `walked` covers no deleted file: a walk that no longer finds a file checks nothing of it.

## Scope decision

The search found 52 tests that walk outside `src-go/`. The first draft of the rule knew six walks.

| Search rows                  | Verdict                                                                                                    |
| ---------------------------- | ---------------------------------------------------------------------------------------------------------- |
| 1, 4, 5, 11, 14, 23, 33      | Caught by the first draft                                                                                  |
| 2, 3, 6 to 10, 12, 13, 16    | In the class and missed: each walk now has a `treeWalkers` entry and a `walked` row                        |
| 25 to 32, 34 to 44, 49 to 52 | The same                                                                                                   |
| 15                           | In the class: its files are a part of those of row 14, in the same package                                 |
| 17 to 22, 47                 | In the class: the rows of `tests/fixtures`, which `TestEveryFixtureAGoTestReadsIsRoutedToItsPackage` holds |
| 24                           | Outside: it opens each `go.mod`, and every one of them is under `src-go/`, which diff mode sees            |
| 45, 46, 48                   | In the class and missed: they judge file names, so they have a `names-only` row, see below                 |

**What the rule cannot see.** A test whose walk is made by a function it calls, in a file that is no
`_test.go` file, is not found by itself. The search found such walks by reading. The ones it found
have entries; a new one needs an entry by hand. Following calls would need whole-program analysis,
which no detector here does. Two more limits: the scope each entry of `treeWalkers` gives is a copy,
made by hand, of what the test walks, so a walk that widens to a new tree fails no test; and an entry of
`ownTreeWalkers` speaks for a whole file, so a listed file that later walks the checkout passes.

**Rows 45, 46 and 48** judge the router over the name of every file in the tree, and so does the new
walk test. A new file of an unusual kind can turn them red; an edit cannot. Row 46 hands real files to
semgrep, but asks only which paths it opens. The flag `names-only` on their row matches a file the
change adds or deletes: a new file, a rename, a copy, or a file that was ignored until now. One
`git diff` gives every list, so an edit made meanwhile cannot make them disagree. A deletion
counts too, since a name judged against a table can fail when it goes. The rule files whose content
row 46 reads have a plain `walked` row. So an ordinary edit does not run `qa/changed` for its name.

**The next wider class**, not built: a file named by a data table and by no Go source and no walk.
The search names examples. It has the same hazard and needs a different detector, one that reads each
table.

`TestAnAddedOrDeletedFileRunsTheTestsThatJudgeNames` and `TestCollectGitSaysWhichFilesTheBaseLacks`
hold that flag.

## Proof

Red: with every `walked` row taken out of the table, the walk test reports 22 of its walks, the census
of the plays among them (a change to 139 of the 148 files it walks did not run it), and the names test
reports the added and the deleted file. The other two walks were routed already. Green, with the rows:
`go test -count=1 ./changed/` in `src-go/qa`.

Cost, measured in one local run: any edit now also runs `internal/checkoutguards` and `qa/discovery`
(16 s for the second); a document adds `qa/pushgate` (11 s) and `qa/ansible` (7 s). `qa/changed` (165 to
189 s) runs for an added or deleted file, and for the files its own walks read.

## Not verified

- No conformance review has been run.
- The red proof (22 walks) is a run recorded here. No test repeats it.
- The added running time in CI is not measured; the times above are from this container.
