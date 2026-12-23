# Stat sweep 2, group G (function-value stats)

Both sites are invisible to statscan2 (the stat goes through an `Env` func field); fixed anyway.

## 1. src-go/qa/docs/links.go, nestedRepository (was line 233)

- Before, absence: no hint. Before, failure (ELOOP, EACCES, I/O): taken for "no .git here", the
  hint silently left out or attached to the wrong ancestor.
- Now: absence keeps today's behaviour; any other failure is returned (`cannot look for a nested repository at <dir>: <errno>`) through judgePath, so the gate exits 2 (cannot run). The absent
  test is shared with `present` as `lookedAt(err, what)` (same list: not-exist, ENOTDIR,
  ENAMETOOLONG); `nestedRepository` now returns `(string, error)`.
- Test: `TestD12ANestedRepositoryThatCannotBeLookedAtIsRefused` (links_test.go), seen red
  (exit 1, hint absent) then green. It uses an Env whose Lstat fails with ELOOP for any `.git`:
  a real parent-loop cannot reach this code, because `present` stats the target first and
  would refuse it earlier.

## 2. src-go/internal/nvidiastatus/sections.go, gather (was line 191)

- Before, absence: `keyFile=false`. Before, failure: also `keyFile=false`, so the report said
  "Not found and no MOK keys enrolled" (a red fault) or took the key as absent.
- Now: `fsx.Absent` is absence (unchanged). Any other failure sets `facts.keyErr` (errno, the
  PathError stripped); `secureBoot` then sets `mok = mokUncertain` and runs no `--test-key`;
  `mokKey` prints `⚠ akmods MOK Key: Could not look at the key file (<errno>)` and
  `ℹ This is NOT the same as 'key file not found' — the file was not looked at`.
- Test: `TestKeyFileThatCannotBeLookedAtIsNotAbsent` (sections_test.go; world gained
  `keyErr`), seen red (report said "Not found and no MOK keys enrolled") then green.

## Verification

`go build ./...`, `go test ./internal/nvidiastatus`, `go test ./docs` (qa module), `go vet`,
statscan2 on both packages (silent) and golangci-lint on both: clean.

## For the owner

Nothing left over. No foreign callers touched; `nestedRepository` is private to qa/docs.
