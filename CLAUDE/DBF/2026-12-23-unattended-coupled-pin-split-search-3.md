# Independent search, third technique: unattended-moved pin whose coupled partner is deployed by a non-allowlisted play

Searcher: independent; dispatched with the class and hazard, not the rule. It had no Write tool, so the coordinator of the remediation copied its reply here unchanged in substance.

The search ran no detector and did not run `affected_plays`. It did not open the rule's files: `coupled_pins.py`, its tests, and the QA.md section.

**Technique: change history.** It read the files that changed together in every pin commit, and the commit messages that say "must match", "bump both" and the like. Text search for pin names and reading of the plays that consume each pin were the earlier techniques (`2026-12-23-unattended-coupled-pin-split-search.md`). This one was not to repeat them.

## Searches run

- `git ls-files` filtered for pin, release and version files. That gave 758 names, narrowed to about 60 pin files outside docs and tests.
- `git log --name-only` over the release pins and version vars:
  - `ccy-release.pin` and `teamchat-release.pin`;
  - both `tuwunel.pin` files;
  - `vars/*pin*`, `vars/teamchat-release.yml` and `vars/fedora-version.yml`.
- `git show --stat` of the main bump commits: 38da1e198, 2ab177ff3, fe5df6b0e, aff966f83, 1abe63a09, 4b5e5c080, 972322ded, 11ef82c8b, 683094d9a, aeb8dbd52 and 4715334f9.
- `git log --grep` for "must match", "in step", "mismatch", "bump both", "lockstep" and similar.
- The history of each of the launcher, `src-go/go.mod` and the ccc play.
- A read of `play-claude-code-consumer.yml`, and a grep for the files that import the shared task files.

## Candidates

Each candidate is a coupling seen in commit history where the two sides are deployed by different plays and one side is off the allowlist. The allowlist holds only `play-claude-yolo.yml`.

### 1. The teamchat module vendored into `teamchat-lightning`, against the pinned teamchat release (medium)

- **Evidence:**
  - aeb8dbd52 ("Vendor teamchat v0.1.67 with the host pin") moved `src-go/go.mod`, `go.sum` and the vendored tree in the same commit as the pin; its message says "bump both together".
  - 38da1e198 did the same for v0.1.69.
  - 4715334f9 added `TestTheVendoredTeamchatIsThePinnedRelease`, which holds the two equal in the repository.
- **Side A, the pinned release:** the host teamchat programs from `teamchat-release.pin`. They are installed by `play-claude-yolo.yml`, which is allowlisted, through `tasks/teamchat-release-install.yml`, and also by `play-teamchat.yml`.
- **Side B, the vendored module:** compiled into `teamchat-lightning` and built by `play-teamchat-element.yml` through `tasks/build-go-command.yml`, which is not on the allowlist.
- **Guard:** a repository QA test only. It cannot see a host that holds a new teamchat pin beside an old built `teamchat-lightning`.
- **Not confirmed:** whether the Lightning binary talks to the installed teamchat at runtime.

### 2. The container version ccc requires, against the image the unattended cycle rebuilds (medium)

This is instance 4 of the first search, found again by a different technique.

- **Evidence:**
  - `play-claude-code-consumer.yml` builds ccc with `-X main.RequiredVersion=<REQUIRED_CONTAINER_VERSION>`, read from the pinned release's launcher.
  - Every ccy pin bump moves the container version: 38da1e198, c3708852a, aff966f83 and others.
  - 38da1e198 says "ccc is not pinned ... built from this tree by play-claude-code-consumer.yml".
  - 1abe63a09 shows that both plays share the image tasks.
- **Side A:** the image, rebuilt by `play-claude-yolo.yml`, which is allowlisted.
- **Side B:** ccc with its baked-in required version, built by `play-claude-code-consumer.yml`, which is not on the allowlist.
- **Not confirmed:** what ccc does on a mismatch.

### 3. The two `tuwunel.pin` files (low: a negative)

- The two files are byte-identical.
- They never changed together.
- The unattended cycle moves neither.
- So this is a duplicated pin, not an instance.

## Checked and not new

- The ccy pin against the teamchat pin was fixed in 2ab177ff3 and fe5df6b0e. 683094d9a moved the teamchat install into the allowlisted play.
- The ccy pin against the launcher's `CCY_VERSION`, `REQUIRED_CONTAINER_VERSION` and the Dockerfile LABEL is held equal by fe5df6b0e. The launcher is not deployed.

## Found by this technique that text search and reading could not

- **Candidate 1:** the coupling is in no pin file or play. It shows only as `go.mod` and the vendored tree moving in step with the release pin, at 38da1e198, aeb8dbd52 and 4715334f9. A search for pin names, or a reading of the plays that consume each pin, misses a Go module version.
- **Candidate 2, in part:** commit prose states the ccc and shared-image coupling.
- **Candidate 3:** only history shows the two files never moved together.

## Saturation

This technique found an instance the earlier two missed, candidate 1. Under SPEC 1.1.0 clause 3.1 the search is therefore not yet saturated, and a further technique is owed.
