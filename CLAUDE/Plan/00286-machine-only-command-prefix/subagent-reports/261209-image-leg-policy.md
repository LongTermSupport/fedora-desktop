# Task 3.2: the image leg's four questions, built

The four decisions of the independent review (npm installs, the agent-browser template row,
the base image, the runtime rows) against the gate in `src-go/qa/commandclass`. Branch
`ci/286-image-leg-policy`, from F44.

## 1. npm -g installs: done

- `DiscoverNpm` reads each global npm install in the ccy Dockerfile (`install`, `i` or `add`
  with `-g` or `--global`), its continuations joined, and takes each non-flag argument as a
  package (`@version` stripped, `@scope/` kept). It finds `@anthropic-ai/claude-code`,
  `agent-browser`, `typescript-language-server`, `typescript`, `pyright`,
  `bash-language-server`, `intelephense`.
- `src-go/command-classes-npm.tsv` (package, command) declares the nine commands of the
  decision. `CheckNpm` turns each into an install `image:/usr/local/bin/<command>`, and fails
  on an installed package with no line and on a line whose package nothing installs.
- Rows: `claude` BOTH; `tsc`, `pyright` HUMAN; `tsserver` and the four language servers
  MACHINE, exempt as upstream names.
- Red/green: `TestCheckNpmIsRedOnAnUndeclaredPackageAndAStaleLine`,
  `TestGateJoinsTheNpmDeclarationAndTheRuntimeCheck` (no npm list: red on the package and on
  the row it would match; with it: green). Before the list existed, the real tree was red on
  the eight new rows, as no install of them was found.

## 2. The `$name` row: done

A shell `for VAR in w1 w2 ...; do` over literal words expands `$VAR` and `${VAR}` in the dests
of its body, from the head to `done` or the end of the instruction. Any other loop leaves the
variable as template text. The `$name` row is replaced by `agent-browser`,
`agent-browser-lite`, `agent-browser-lite-headed`, `agentbrowser`, all HUMAN.
`TestDiscoverFindsEveryRouteOntoPath` shows a literal loop expanded (`a`, `b`, `${t}-tool`),
a loop over `$TOOLS` kept as a template, and a `$name` after `done` not expanded. With the
expansion in place, the old `$name` row was a stale-row finding.

## 3. Base-image manifest: the triage side is built; the image side is a request to ccy

F44 now installs ccy from the pinned lts-agentic-ccy release (Plan 00270 Task 4.3), and this
repository's ccy trees are frozen. The coordinator ruled that the image side goes to the ccy
repository, and that nothing here edits a ccy-tree file or bumps a version.

**Built here.** `path_probe.py`:

- `list --base-manifest FILE` marks each listed file that the manifest names and that is
  unchanged as `base`: the same sha256, or a link with the same target.
- `image` always passes `--base-manifest /opt/claude-yolo/base-path.manifest`.
- `judge` drops `base` entries from "unclassified". On the image side it reports
  "shipped by the base image and unchanged (its manifest), subtracted: N".
- A base path the image overwrote is not subtracted.
- A missing manifest fails the image leg with exit 2 and
  `no base-image manifest at /opt/claude-yolo/base-path.manifest: the image's build must write it ...`.
  A malformed manifest also fails it.

Tests: `test_base_manifest.py` (a new file, so it cannot conflict with
`ci/286-triage-rpm-count`'s `test_path_probe.py`). Until a ccy release writes the manifest,
the image leg fails by design. The edits to path_probe.py avoid every hunk that branch
changes. A trial `git merge-tree` of the two branches is clean.

**Request for the ccy seat (lts-agentic-ccy Dockerfile).** Put this RUN as the first
instruction after `FROM node:lts-slim AS base`, before any apt, uv or npm layer:

```dockerfile
RUN set -eu; \
    mkdir -p /opt/claude-yolo; \
    find /usr/local/bin/ /usr/bin/ /bin/ -mindepth 1 -maxdepth 1 \( -type f -o -type l \) > /tmp/base-paths; \
    sort -u -o /tmp/base-paths /tmp/base-paths; \
    while IFS= read -r p; do \
      if [ -L "$p" ]; then t="$(readlink "$p")"; printf '%s\tlink\t%s\n' "$p" "$t"; \
      else h="$(sha256sum < "$p")"; printf '%s\tfile\t%s\n' "$p" "${h%% *}"; fi; \
    done < /tmp/base-paths > /opt/claude-yolo/base-path.manifest; \
    rm /tmp/base-paths; \
    test -s /opt/claude-yolo/base-path.manifest; \
    chmod 444 /opt/claude-yolo/base-path.manifest
```

It has no pipelines, so `set -e` sees every failure. Each `$(...)` is an assignment, so a
failing `readlink` or `sha256sum` stops the build.

Manifest format, at `/opt/claude-yolo/base-path.manifest`: one line per entry, tab-separated
`path`, `kind`, `value`. `kind` is `file`, with the lowercase hex sha256 of the content as
`value`, or `link`, with the raw `readlink` target. Lines starting with `#` are comments, and
an empty manifest is refused. The paths are absolute, as `find` prints them under each
directory (`/bin/x` and `/usr/bin/x` may both appear on merged /usr; both are harmless). This
is an image change, so it needs that repository's container version bump.

## 4. Runtime rows: done

`CheckRuntime` fails a row whose runtime column names a file that is missing, or that does
not hold the row's path followed by a non-name character (the `image:` mark dropped, a `~/`
row from `/.local/` on). That boundary stops `/usr/local/bin/teamchat-renamed` from counting
as a link of `teamchat`. Red/green: `TestCheckRuntimeIsRedOnALinkerThatDoesNotLinkTheRow`.
The real rows (`ccy-claude` in `entrypoint.sh`, `teamchat` in `ccystart.go`) pass.

## Also changed

- `qa-changed` routing: the npm list counts as the gate's covered data. `entrypoint.sh` and
  `ccystart.go`, today's two runtime linkers, now trigger the gate. A runtime row that names
  a new linker also needs that file added to the routing.
- CLAUDE/QA.md `command-class` and the gate's package doc describe the new checks. The
  `COVERAGE` line now says that pip and pipx are not read, and npm is read through the list.
- No ccy or container version bump: no image input changed.
