# Independent search: Go tests that walk or list the real checkout (issue #737)

Tree searched: `src-go/` of the worktree at commit `c6f0b383e`. Line numbers are those of the
`func Test...` line. No test, linter or detector was run.

**Class:** a Go test under `src-go/` reads files of the real checkout that it finds by walking or
listing, so no Go source names them.

**Independence notes**

- The dispatch gave the class and hazard only, not a rule.
- Not opened: `src-go/qa/changed/walkers_test.go`, `scripts/qa-routing.tsv`, rule directories, the
  worktree diff.
- One exposure: while reading `qa/changed/realtree_test.go` I saw its comment (about line 270)
  saying that "a walked row" exists and names a companion test. It did not shape the search terms.
- Some later greps over `*_test.go` did not exclude `walkers_test.go`; no line of it was printed.

**Columns:** "where" is `test` (the walk is in the test file) or the helper or production function
that walks. "Found by" is `T` (a text match in the test itself), `T>R` (text matched the walking
function, reading found the test that calls it), or `R` (reading only). All rows are confident
unless marked unsure.

## A. Instances that walk outside `src-go/` (hazard applies): 52

### Module `src-go`

| # | Test (file:line, name) | What is walked on the real checkout | Where | Found by |
|---|---|---|---|---|
| 1 | `internal/checkoutguards/staticunits_test.go:67` TestNoTeamchatUnitIsAStaticFile | `git ls-files`, all tracked (names judged) | helper `trackedFiles` | T |
| 2 | `internal/checkoutguards/unitsandbox_test.go:77` TestNoShippedUnitBindsAFileInsideATmpfs | `git ls-files`, all but `.claude`, `src-go`, `*.md`; contents | helper `trackedFiles` | T>R |
| 3 | `internal/checkoutguards/unitsandbox_test.go:107` TestNoShippedUnitSetsPrivatePIDsWithAnIdmappedState | same | helper `trackedFiles` | T>R |
| 4 | `internal/matrixclientguards/guards_test.go:257` TestEveryMatrixClientInstalledIsListed | `fs.WalkDir` of the whole checkout, keeps `playbooks/`, `tasks/` YAML | `matrixInstalls` > `scanAnsible` (test file) | T |
| 5 | `internal/matrixclientguards/guards_test.go:477` TestNoGuardNamesAClientByHand | `helpers`, `src-go`, `files`, `scripts`, `tasks`, `playbooks`, `run.bash` | `namedByHand` (test file) | T |
| 6 | `internal/consumer/plays_test.go:46` TestOptionalPlaysOfThisCheckout | Glob `playbooks/imports/optional/{common,hardware-specific}/*.yml` | production `optionalPlays` (`consumer/plays.go:37`) | T>R |
| 7 | `internal/watchlist/runs_test.go:255` TestTheShippedRunsLoad | `os.ReadDir` of `CLAUDE/WatchlistRuns`, then `run status` loads each (returns early if absent) | test, and production `watchlist` | T |

### Module `src-go/qa`

| # | Test (file:line, name) | What is walked | Where | Found by |
|---|---|---|---|---|
| 8 | `bashlimits/trees_test.go:71` TestEveryBashFileTheTreesTableExcludesIsUnjudged | `git ls-files --cached`, all | helper `excludedBash` | T |
| 9 | `ghscopes/trees_test.go:101` TestEveryGateLeavesOutWhatTheTreesTableExcludes | `git ls-files`, all; each gate's own listing and hand-over | helper `tableExcluded`, production `handOver` | T |
| 10 | `ghscopes/trees_test.go:218` TestEveryPublishedCCYFileIsStillScannedOrTheSupervisor | `git ls-files`, judged under `.claude/ccy/` | helper `tableExcluded` | T>R |
| 11 | `pushgate/pushgate_test.go:650` TestNoTrackedTextWaitsOnABareRun | `git ls-files`, filtered docs and scripts | helper `scannedTexts` | T |
| 12 | `deployeddrift/review_test.go:199` TestE18ReadsTheModesTheRealPlaysSet | `playbooks/**/*.yml` | production `scanRepo` (`deployeddrift/run.go:317`) | R |
| 13 | `commandclass/commandclass_test.go:539` TestTheRepositoryIsGreenAndOneUnprefixedMachineInstallTurnsItRed | `playbooks/`, `tasks/` YAML | production `Gate` > `readYAML` (`discover.go:94`) | T>R |
| 14 | `ansible/probecensus_test.go:431` TestProbeCensusClassifiesEveryRegisterAndReadOfTheTree | `playbooks`, `tasks`, `vars`, `environment` YAML, `files/**/*.j2` | `takeCensus` (test file) > `yamlFiles` | T |
| 15 | `ansible/pinnednotbuilt_test.go:78` TestNoPlayBuildsACommandThePinnedCcyReleaseShips | `playbooks/**`, `tasks/**` `*.yml` | helper `buildsUnder` | T |
| 16 | `ansible/catalogue_test.go:312` TestNoDocNamesACheckByNumber | Glob `CLAUDE/*.md`, `docs/*.md`, `docs/*/*.md` | test | T |
| 17 | `ansible/managedblock_test.go:69` TestDuplicateManagedBlockProvesItselfAgainstTheFlaggedFixture | `os.ReadDir` `tests/fixtures/ansible-duplicate-managed-block/flagged` | helper `readManagedBlockFixtures` | T>R |
| 18 | `ansible/managedblock_test.go:84` TestDuplicateManagedBlockIsSilentOnTheCleanFixture | same, `clean` | helper | T>R |
| 19 | `ansible/sudoers_test.go:31` TestSudoersRuleProvesItselfAgainstTheFlaggedFixture | `tests/fixtures/ansible-sudoers/flagged/tasks` | production `sudoersRule` | R |
| 20 | `ansible/sudoers_test.go:46` TestSudoersRuleIsSilentOnTheCleanFixture | same, `clean` | production `sudoersRule` | R |
| 21 | `ansible/probecensus_test.go:437` TestProbeCensusReportsEveryRowTheListingDoesNotClassify | `tests/fixtures/ansible-probe-census/tree` | `takeCensus` | T>R |
| 22 | `ansible/probecensus_test.go:473` TestProbeCensusClassifiesEveryRegisterAndReadOfTheFixture | same | `checkCensus` > `takeCensus` | T>R |
| 23 | `toolchain/provisionedgo_test.go:122` TestNoGoMinimumAboveTheProvisionedGo | `fs.WalkDir` whole checkout: `go.mod`, YAML | `goMinimumsAboveProvisioned` (test file) | T |
| 24 | `toolchain/ccyimagego_test.go:170` TestTheCCYImageGoIsNotBehind | whole checkout: `go.mod` | `ccyImageGoFindings` > `publishedGoDirectives` (test file) | T |
| 25 | `toolchain/pins_test.go:195` TestEveryWorkflowSetsUpTheGoFloor | Glob `.github/workflows/*.{yml,yaml}` | helper `workflowFiles` | T>R |
| 26 | `toolchain/releaseworkflow_test.go:238` TestTheReleaseWorkflowKeepsItsPromises | Glob `.github/actions/*/action.yml` | `releaseWorkflowFindings` (test file) | T>R |
| 27 | `internal/semgrepreport/report_test.go:119` TestNoSemgrepRuleIDInTheRepositoryHasADot | Glob `.semgrep/*.yml` | helper `configRuleIDs` | T |
| 28 | `all/realtable_test.go:167` TestEveryQAScriptIsExecutable | Glob `scripts/qa-*.bash` (mode only) | test | T |
| 29 | `all/spectags_test.go:13` TestEveryDeviationTagNamesARowTheSpecFixes | Glob `CLAUDE/Plan/{*,Completed/*}/SPEC-qa-all.md` | production `specbugs.Read` > `Find` | T>R |
| 30 | `changed/spectags_test.go:13` (same name) | the same for `SPEC-qa-changed.md` | `specbugs.Find` | T>R |
| 31 | `gates/isolation_test.go:96` TestShippedCommandsOfTheRealTreeHoldTheLeakedOnes | `os.ReadDir` `files/home/.local/bin` | production `ShippedCommands` (`isolation.go:119`) | T>R |
| 32 | `discovery/realtree_test.go:132` TestTheRealTreeListsAgreeWithGit | `git ls-files` (published and tracked), shebangs read | production `Main` | R |
| 33 | `extractedtrees/readers_test.go:198` TestNoRunTimeReaderReadsDataUnderAFrozenTree | `WalkDir` of playbooks, tasks, vars, files, helpers, scripts, tests, CLAUDE/Plan, src-go, .github, .claude/hooks, extensions | helpers `readerFiles`, `frozenDataFiles` | T |
| 34 | `changed/readers_test.go:92` TestARealDocChangeSelectsOnlyTheFewTestsThatReadIt | Glob `*.md` in root, `docs`, `CLAUDE`, `helpers`, `.claude/rules`; test modules under `tests/helpers`, `CLAUDE/Plan` | test, and production `loadTestReaders` (`readers.go:62`) | T |
| 35 | `changed/readers_test.go:156` TestTheSharedRealTreeReadersAreTheRealTreesAndARootWithoutTheirTestsIsRefused | `tests/helpers`, `CLAUDE/Plan` | `loadRealTreeReaders` > `loadTestReaders` | R |
| 36 | `changed/readers_test.go:174` TestTheRealTestsThatReadAChangedFileAreSelected | same | production `selectReaders` | R |
| 37 | `changed/realtree_test.go:152` TestTheRealRoutingSendsEveryToolchainInputToTheToolchainCheck | same | `checkSemgrepRoute` > `realTreeReaders` | R |
| 38 | `changed/realtree_test.go:167` TestTheRealRoutingSendsAWorkflowToTheGoCheck | same | `checkSemgrepRoute` | R |
| 39 | `changed/realtree_test.go:408` TestTheRealRoutingSendsEveryVmtestManifestInputToTheCheck | `git ls-files` `files/home/.local/share/vmtest`, plus as row 37 | helper `publishedUnder` | T>R |
| 40 | `changed/realtree_test.go:436` TestTheRealRoutingCoversEveryHelperTestsGateInput | as row 37 | `checkSemgrepRoute` | R |
| 41 | `changed/realtree_test.go:506` TestEverySemgrepFileRoutesToTheGateThatReadsIt | `git ls-files` `.semgrep`, plus as row 37 | `publishedUnder` | T>R |
| 42 | `changed/realtree_test.go:697` TestEveryRealDocsGateInputRunsTheDocsCheck | `git ls-files` `docs` (only checks non-empty) | `publishedUnder` | T>R |
| 43 | `changed/realtree_test.go:779` TestEveryRealActivePlanScriptRunsThePlanScriptLoggingCheck | `git ls-files` `CLAUDE/Plan` | `publishedUnder` | T>R |
| 44 | `changed/realtree_test.go:841` TestEveryRealActivePlanCheckerRunsTheCitedConstantSweep | same | `publishedUnder` | T>R |
| 45 | `changed/rulegate_test.go:60` TestNoRealFilePlansARuleGateWhoseRuleReadsNoneOfIt | `git ls-files` of `.`, every published file; production `classify` runs real git | `ourRegularFiles` > `publishedUnder` | T>R |
| 46 | `changed/rulegate_test.go:367` TestTheRuleGateReaderAgreesWithRealSemgrep | same listing, sampled; real semgrep reads them | `ourRegularFiles` | T>R |
| 47 | `changed/fixturerouting_test.go:110` TestEveryFixtureAGoTestReadsIsRoutedToItsPackage | `ReadDir` `tests/fixtures`, `WalkDir` each named fixture | helpers `fixturesWithNoReader`, `aFileAt` | T |
| 48 | `changed/goreads_test.go:613` TestEveryFileAGoTestReadsRunsThatTestWhenItChanges | Glob of each path pattern Go source reads (stat only); walks `src-go` | helpers `goRegularFiles`, `scanGoPackages` | T |
| 49 | `cmd/qa-vmtest-manifest/main_test.go:92` TestTheLiveManifestPasses | discovery's `git ls-files` on the real root, real validator | production `vmtestmanifest/guest.go:146` | R |
| 50 | `cmd/qa-vmtest-manifest/main_test.go:101` TestARealManifestWithNoScenariosIsRejectedByTheRealValidator | `cp -r` of `helpers/vmtest`, `files/home/.local/share/vmtest`, `playbooks/imports/optional` | helper `copyTree` | R |
| 51 | `cmd/qa-vmtest-manifest/main_test.go:114` TestARealManifestWhoseCountDisagreesWithItsCheckerIsExitOne | same | `copyTree` | R |
| 52 | `cmd/qa-vmtest-manifest/main_test.go:127` TestARealFixtureWithoutItsRebootIsExitOne | same | `copyTree` | R |

Unsure, not counted: `all/realtable_test.go:54` TestCaptureTheRealWordingOfTheDetailGates runs the
real gates (which walk) on the real root, but is skipped unless `-capture-wording` is given.

## B. In the class by its wording, but the walk stays inside `src-go/` (hazard not reachable)

- `internal/checkoutguards/unitsandbox_test.go:136` (tracked files under `src-go/`).
- `internal/checkoutguards/extractedpaths_test.go:26` (tracked Go files of `src-go`).
- `internal/helpcheck/helpcheck_test.go:84` (`ReadDir cmd`, `WalkDir cmd, internal, vendor`,
  including embedded non-Go files; `go build`).
- `qa/changed/realtree_test.go:37` (`ReadDir ../../cmd`), `:273` (`goPathMentions` walks `src-go`),
  `:303` (Glob `src-go/<pkg>/*.go`).
- `qa/rules/repoboundary_test.go:127`, `:133`, `:185` (`ReadDir` of package directories);
  `qa/rules/repoboundary_tags_test.go:142` (`WalkDir src-go`).
- `qa/extractedtrees/table_test.go:188` (`WalkDir` of the trees the table lists, all under `src-go`).
- `qa/ansible/catalogue_test.go` tests that parse the package's own `*.go` through `packageSource`.

## Outside the class

- Tests that walk only scratch directories, fake file systems or their package's own `testdata`
  (the other `WalkDir`, `ReadDir` and `Glob` matches, for example the `helpers_test.go` walkers of
  `bash`, `python`, `patterns`, `js`, the fake `git ls-files` replies, `bus/declare` parity).
- Adjacent form, not counted: files named by a data table rather than by Go source or a walk
  (`gates_test.go` CheckScripts, the live version-pins manifest, the `policyOwners` table, the suite
  population from `qa-gates.tsv`, the command-class linkers). A change to such a file has the same
  routing hazard if no Go literal names it. The coordinator may want to decide whether this belongs
  to the class.
- Tests that run a subprocess importing named Python modules from the real root (play lock, unittest
  counts, tool release reader, pingbus parity).

## Attribution by technique

- **Found by text search that reading had not reached** (`T`): walkers in otherwise unrelated test
  files, for example rows 16, 27 and 28, and most of section B.
- **Found only by reading** (no listing call or walker name led to the test; rows marked `R`): 12,
  19, 20, 32, 35-38, 40, 49-52.
- **Text match then reading** (`T>R`): the rest of the indirect rows.

## Searches run

1. All `*.go` under `src-go`: `WalkDir`, `filepath.Walk`, `ReadDir`, `Readdir`, `Readdirnames`,
   `fs.Glob`, `filepath.Glob`, `.Glob(`, `DirFS`, `ls-files`, `ls-tree`.
2. All tests: `"../.."`, `"..", ".."`, `show-toplevel`, `runtime.Caller`, `Getwd`, `repoRoot`,
   `repoDir`, `findRoot`, `moduleRoot`, `srcGoRoot`, `"..`.
3. Tests that start processes: `os/exec`, `proc.OS{}`, `execx.OS{}`; `run(nil)`, relative `Cwd:`.
4. Callers of the walking functions: `trackedFiles`, `publishedUnder`, `checkSemgrepRoute`,
   `loadTestReaders`, `selectReaders`, `specbugs.Read`, `sudoersRule`, `takeCensus`, `gitx.`.

Forms expected before searching: direct walk calls, `git ls-files`, `os.OpenRoot(...).FS()`,
production functions given the repository root, external tools that walk (`cp -r`, `go build`,
semgrep), Python subprocesses.

Limits: the search followed listing calls and real-root references. A production function that
walks a root it derives from the working directory, with no such reference in the test, would be
caught only by searches 3 and 4. `vendor/` was matched by search 1 but its functions were not traced
to callers, beyond the `gitx` references in tests.
