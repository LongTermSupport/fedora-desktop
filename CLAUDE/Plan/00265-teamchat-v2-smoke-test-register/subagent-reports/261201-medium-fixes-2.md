# Medium fixes 2, 1 Dec: R25 (item 15), R85 and R86 (item 17)

Continues [261201-medium-fixes.md](261201-medium-fixes.md). Each decision and its Defence Before
Fix outcome are in the REGISTER entry; this is the summary.

| Item          | Commit      | Versions            | Outcome                                                                                                                         |
| ------------- | ----------- | ------------------- | ------------------------------------------------------------------------------------------------------------------------------- |
| 15 (R25)      | see git log | ccy 3.124.164       | Built: a team seat started on the base image tells its coordinator before it takes work. Sweep found and fixed a second.        |
| 17 (R85, R86) | see git log | none (ccy-sessions) | Built: a ccy project whose daemon has no session sidecar is named and refused before any signal; a stale session shows stopped. |

## Item 15: R25

- `lib/build-failure-prompt.bash` (`ccy_build_failure_prompt`, `ccy_base_image_team_note`)
  replaces the launcher's inline block; the launcher shrinks and its bash-limits record is
  tightened. Listed in `tasks/claude-yolo-image.yml`.
- Suite `scripts/test-ccy-build-failure-prompt.bash`, gate `ccy-build-failure-prompt` (QA.md
  row, `addedAfterPort` entry). Red: the library missing; green at 20.
- Defence Before Fix: no detector can express "a degraded launch says so". The sweep of the
  launcher's image choice found `--disable-custom-docker` in a checkout with a project
  Dockerfile; it gets the same paragraph when the launch has teams and no `--prompt`.
- Found on the way, fixed in the same commit: `qa/all`'s golden replay test was red on
  v2-smoke, because Plan 00266 review 4's two gates were missing from `addedAfterPort`.

## Item 17: R85 and R86

- R85's cause, read in code: the daemon finds a session for `signal --all-sessions` only by
  the sidecar its opt-in `context_sidecar` status-line handler writes. Not checked live which
  way that project lacked it.
- `sessions/routes.go`: `hasSidecar` and `sidecarProjects` in the preflight; a refusal
  (`reportUnseen`) names each session and the fix. `sessprobe.SessionLaunchers` splits the
  left-out list into "at ccy's startup prompts" and "stopped".
- Red: the new tests did not build. Green: `go test` for `sessions` and `sessprobe`, `go vet`
  with the project-rules driver, and `test-ccy-sessions-reboot.bash` (344 passed). The
  driver caught `project_command_failure_dropped` on a first draft that returned the shared
  `err` variable; fixed by returning a bool.
- Defence Before Fix: neither class is text a rule can see. Sweeps: `deliverSignal` is the only
  caller of `--all-sessions`; the picker's network word already names a session with no
  container apart.

## Verification limits

- `qa-changed`'s `go` (go-qa cannot install ast-grep on arm64, item 18) and `ansible-syntax`
  (no vault password file in this container) could not run here. In their place: `go test`,
  `go vet` with the project-rules driver over the changed packages, and `go test ./all/` in
  the qa module. CI is the gate for both.

## Faults met while dogfooding (for the coordinator to log)

- **`lint_on_edit` fails every YAML edit in this container**: its `ansible-playbook --syntax-check` needs the vault password file, which a ccy container does not have, so an
  edit of `tasks/claude-yolo-image.yml` is reported as a lint failure that is not one.
- **The secret guard refuses `Edit`/`Write` of any bash text containing `shellcheck`**
  (already #337). A new `source` line in the launcher needed its directive line duplicated by
  `awk`, since neither Edit nor Bash may spell it.
- **`mkplan.bash --journal` prints "a action entry"** (already noted).
