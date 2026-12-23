# qa-reviewer: Plan 00269 Tasks 3.2 (the question) and 3.3 (the reissue run)

Verdict: fix before merge, nothing blocking. Reviewed the staged diff (`seatadd/lost.go`,
`seatadd.go`, `sshissuer.go`, their tests, `teams/seatadd_test.go`, PLAN.md, the journal entry).
No credential is lost or misplaced; no secret leaks.

## Checked clean

- S33's words and 78 (through `isConfig`); a leave at the question 130, a broken question 1, with
  nothing issued. S31's rows and question match the spec; a null sign-in never reads "never";
  the hidden tags carry the handle.
- A failed list, or one for another team, stops before any issue; a reissue answering another
  handle is refused before placement; a stdout holding a bundle is S28's issued-but-not-placed.
- `SSHIssuer`: pointer receiver, `ready` set only after both checks pass, a fresh issuer per add;
  tests assert the four ssh commands.
- The tests run the real issuers and `failed()` over faked sudo and execx. Every new question
  has a heading. No install-specific text.

## Findings and what was done

1. (should fix) The reissue dropped its decode error: **fixed**, "its answer is not a document"
   apart from another handle, tested.
2. (should fix) The recovery's refusals named handles (S34): **fixed**, both say it in words
   ("another seat ... than the one asked", "the placement answered another seat than the one
   issued"), tested. The new seat's reissue pipe is Task 2.5's open item, not counted.
3. (should fix) S27 not held on the reissue path: **fixed**, a test asserts the reissued document
   cleared after placement, the marker in no argv and no stream, and ssh's failed reissue stdout
   cleared.
4. (should fix) PLAN.md's status overstated: **fixed**, the status line names the open pipe.
5. (nit) A failed list or reissue said "nothing was issued": **fixed**, each run says what was not
   done ("nothing was listed", "no new credential was given"), tested.
6. (nit) A loop over one element in a test: **fixed**.

Not run: `qa-all.bash` (sub-agent rule) and the go gate (#426 on arm64); `go test` on
`internal/teams/...` and golangci-lint on `teams` and `teams/seatadd` pass.
