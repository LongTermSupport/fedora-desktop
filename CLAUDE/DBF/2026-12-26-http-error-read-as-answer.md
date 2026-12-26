# An HTTP error taken for the answer (issue #801)

Specification: Defence Before Fix 1.1.0.

## The class

A request made with curl whose HTTP error is taken for its answer, because curl was not told to fail
and nothing reads the HTTP status.

## The rules

- Go: [project_curl_no_fail](../GoProjectRules.md#project_curl_no_fail), over both modules, tests
  included.
- Shell: [curl-answer-no-fail](../QA.md#curl-answer-no-fail), over every published shell script.

Both block and have no allowlist. The limits of each are in its catalogue section.

The next wider shell rule, every curl with neither a fail flag nor a printed status, was not built:
it would report a curl whose answer nobody reads, such as `run.bash`'s wait for the network, where
any answer from the server is the answer wanted.

## The sweep

Text search over shell, playbooks, templates, Python and JavaScript for curl, and over the Go modules
for a curl command and for Go's own HTTP client, each hit read.

- Go: six curl requests. One in the class, the speech-to-text recorder's request to a whisper.cpp
  server. Five clean: four fail on an HTTP error, one prints the status and judges it.
- Shell: two in the class, both `qnap-finder`'s requests for a page. The scripts that capture an
  answer elsewhere fail, print the status, or throw the answer away.
- Python and JavaScript: none.

The search was made by the author of the rules, before them for Go and after the Go rule for shell.
No independent searcher ran, and no conformance reviewer: this record does not claim either.

## Red and green

- Go rule red: the commit that adds it, over `internal/wsi`, one finding. Green: the fix.
- Shell rule red: the commit that adds it, over `qnap-finder`, two findings. Green: the fix.
- `TestW21AServerRequestThatFailsDeliversNothing` holds that the recorder reports the failed request,
  ends in the error state and delivers nothing, in each way it delivers, for a server that cannot be
  reached and for one that answers with an HTTP error. `scripts/test-qnap-finder.bash` holds the
  finder's two requests. Both were red in the commit before the fix.
