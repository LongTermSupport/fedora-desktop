---
name: update-versions
description: Review and bump the pinned upstream version variables hardcoded in the Ansible playbooks (markless, ouch, rescrobbled, nvm, RapidRAW, ART, DisplayLink/evdi, cuDNN, …). Use when the user asks to check whether pinned dependencies/versions are outdated, review or audit version pins, or update a playbook to a newer upstream release. Runs scripts/check-pinned-versions.bash for the drift report, then guides applying a bump safely — including any adjacent sha256 checksum and asset-filename changes.
allowed-tools: [Bash, Read, Edit, Grep]
---

# Update pinned upstream versions

Several playbooks hardcode an upstream release version in a play var
(`marklessVersion: "0.9.6"`, `ouchVersion`, `rescrobbledVersion`,
`nvm_version`, `rapidraw_version`, `art_version`,
`displaylink_version`, `evdi_version`, `cudnn_version`, …). These pins drift as
upstream ships new releases. This skill reviews the drift and helps apply bumps
safely.

The playbook is always the single source of truth for the current value — the
review script reads the pin straight from the file, it is never duplicated.

## Step 1 — Review drift (always start here)

Run the review script from the repo root:

```bash
"${CLAUDE_PROJECT_DIR}/scripts/check-pinned-versions.bash"
```

It prints a table of `PINNED` vs upstream `LATEST` and the status of each pin,
and exits:

- `0` — every pin matches upstream latest (nothing to do).
- `1` — one or more pins are behind, or a manual pin (cuDNN) needs a human.
- `2` — hard error (e.g. `gh` missing/unauthenticated, or the manifest has
  drifted from the playbooks — fix the manifest row it names).

Report the outdated pins to the user and confirm which ones to bump before
editing anything. Bumping every dependency at once is rarely wanted — some are
intentionally held back (a newer release may need a matching checksum, a new
asset name, or a Fedora-version-specific build).

## Step 2 — Apply a bump (per pin, deliberately)

For each pin the user agrees to update:

1. **Edit the version var** in its playbook to the new value (drop or keep the
   `v`/`release-` prefix to match the existing style in that file).

2. **Update any adjacent checksum — this is the easy thing to miss.** Several of
   these playbooks pin a `sha256`/checksum next to the version and the download
   will FAIL verification if you bump the version but not the hash. Known
   checksum-pinning plays, each with one sha256 per architecture (x86_64 and
   aarch64, bumped together): `play-markless.yml`, `play-photography.yml`
   (`rapidraw_builds`, `art_sha256s`), `play-cli-tools.yml` (`ouchBuilds`, the
   release API's `digest` per asset), `play-network-tools.yml`
   (`ooklaSpeedtestSha256s`, computed: Ookla publishes none), `play-qobuz.yml`
   (`hifiRsBuilds`, computed: the release has no digests), `play-basic-configs.yml`
   (`yq_builds`), `play-python.yml` (`shellcheck_builds`, `golangci_lint_builds`,
   `gitleaks_builds`, whose versions are `.qa-versions`' pins), `play-nvidia.yml`
   (`cudnn_wheels`, PyPI's digests), and the agent team bus's
   `files/usr/local/share/agent-bus/tuwunel.pin` (from the release API's
   per-asset `digest`). Grep the same file for `sha256`/`checksum`/
   `digest` and fetch the new release's published hash (or compute it from the
   asset) before proceeding.

3. **Confirm the release asset filename still matches.** Maps like
   `rapidraw_builds` embed a filename pattern per architecture that upstream sometimes changes between releases.
   Check the new release's actual asset names on GitHub and update the pattern if
   it changed, otherwise the `get_url`/download 404s.

4. **DisplayLink is a pair.** `displaylink_version`, `evdi_version`, and
   `evdi_rpm_release` move together and are Fedora-release-specific — verify the
   `fedora-{{ fedora_version }}-...` asset exists for the target release before
   bumping.

5. **Re-run QA** (bash + ansible syntax etc.):

   ```bash
   ./scripts/qa-all.bash
   ```

6. **Re-run the review script** to confirm the pin now reads as up-to-date.

7. **Deploy + test on the HOST, not in the CCY container** (this repo is
   edit-and-commit-only inside `/workspace/`). Tell the user the exact play to
   run, e.g. `./playbooks/imports/play-markless.yml`.

8. **Commit** the version (and checksum/asset) change, referencing the upstream
   release. Do not bundle unrelated pins in one commit.

## cuDNN (manual)

`cudnn_version` in `play-nvidia.yml` is NVIDIA-hosted, not a GitHub release, so
the script only flags it for a human. Check the CUDA/cuDNN repo or
developer.nvidia.com for the current version and matching CUDA compatibility
before bumping.

## Tracking a new pin

When a new playbook hardcodes an upstream version, add an entry to
`vars/version-pins.yml`, the manifest `scripts/check-pinned-versions.bash` reads. Its
header documents the fields (`playbook`, `var`, `github`, `tag_prefix`, `note`,
`installed`); `./scripts/qa-version-pins.bash` validates it.

The manifest holds playbook pins only. The ccy base image pins its release binaries as
`ARG <NAME>_VERSION` with one `ARG <NAME>_SHA256_AMD64` / `_ARM64` per architecture in
`files/var/local/claude-yolo/Dockerfile` (yq, Lightpanda, opencode, Go), and the project image
`.claude/ccy/Dockerfile` does the same (shellcheck, golangci-lint, gitleaks, yq, gum,
ImageMagick). Go's `GO_VERSION` moves with `src-go/go.mod`'s `toolchain` line and the base
image's `FROM golang:` builder tag; `GO_NEXT_VERSION`, the second Go on PATH, moves with the
newest Go the team's repositories demand (rule ccy-image-go-behind, CLAUDE/QA.md). The script reports neither: check
those by hand, bump the version and every architecture's checksum together, and bump the container version with the base image's
(CLAUDE/ContainerRules.md). yq is pinned in three places that move together: both
Dockerfiles and `play-basic-configs.yml`.
