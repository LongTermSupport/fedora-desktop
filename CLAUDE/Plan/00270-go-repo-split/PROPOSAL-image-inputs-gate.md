# Proposal: the container-version gate stops guarding inputs the image no longer reads from this checkout

Status: proposal, awaiting the owner. Nothing here is done. The owner decides because it narrows what a commit gate checks.

## Evidence

- A vendor refresh (`go mod vendor` dropping an unused kit package) is refused by the pre-commit gate `CCY-IMAGE-INPUT`: it counts `src-go/vendor/modules.txt` as an image input and asks for the Dockerfile label and `REQUIRED_CONTAINER_VERSION` to be bumped.
- The inputs list is `files/var/local/claude-yolo/image-source-paths` (11 lines): `src-go/go.mod`, `go.sum`, `vendor/modules.txt`, and the packages the in-tree Dockerfile's builder stage compiles (`cmd/ccy-start-claude`, `internal/ccystart`, three vendored kit packages, ...). `scripts/git-hooks/lib/ccy-image-source-paths.bash` derives it from that in-tree Dockerfile.
- `tasks/claude-yolo-image.yml` takes the Dockerfile, entrypoint, plugins, docs and libs from `{{ ccy_release_tree }}` (the pinned release). Its own comment says `image-source-paths` and the digest "fed the builder stage of the Dockerfile this checkout held before the release (Plan 00270 Task 4.3)", and the play removes them from the build context. So the in-tree Dockerfile and its builder inputs build nothing.
- The label here is held equal to the release launcher's required version (2.84.731). A bump here for a file the image does not read cannot match the release.
- Not everything is release-side: the same task file still reads `{{ root_dir }}/vars/fzf-pin.yml` (line 66) and installs `container-images` with `build-go-command.yml` (line 378). The list of real checkout inputs has to include these, or the change has to show they do not reach the image.

## The class

A gate guards the inputs of a build that no longer reads this checkout (a stale-input gate). The same class: `scripts/qa-ccy-version-bump.bash`, `ccy-image-copied-changed.bash`, `ccy-image-staged.bash`, `test-ccy-container-version-hook.bash` and the `CCY-IMAGE-SOURCES` check.

## Smallest change (option A)

1. Red test first, in `scripts/test-ccy-container-version-hook.bash`: a staged change to only `src-go/vendor/modules.txt`, `go.mod` or `go.sum`, with an unchanged label, is accepted. Today it is refused.
2. Retire `image-source-paths`, its generator and `CCY-IMAGE-SOURCES` in the same change: their only reader is the unused in-tree Dockerfile.
3. What stays guarded: every file the play still copies into the image's build context from this checkout (`vars/fzf-pin.yml` and whatever step 4 finds), and the equality of the label and `REQUIRED_CONTAINER_VERSION`.

## Proof the inputs list is right

4. A Go test (tooling is Go) that reads the image tasks and lists every `src:` not under `ccy_release_tree`; the gate's checkout-input list must equal that set. A new checkout-sourced input then fails the test until it is added to the gate, which is the guard the generated list gave.
5. Documentation to follow: `CLAUDE/QA.md` (the `ccy-image-sources` and version-bump rows), `CLAUDE/ContainerRules.md`, `src-go/CLAUDE.md` (the image-source-paths paragraph), `.claude/rules/ccy-version-bump.md`.

## Wider option

The in-tree `files/var/local/claude-yolo/Dockerfile` and its builder-only Go trees (`cmd/ccy-start-claude`, `internal/ccystart`) are dead for the image. Deleting them is this plan's own work (frozen trees); afterwards only the label-equals-release check remains. Option A is the step that does not wait for that.

## Open

Whether the gate should instead assert that the label equals the release's required version, which is a stronger check than "bumped".
