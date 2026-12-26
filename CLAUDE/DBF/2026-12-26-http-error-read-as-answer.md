# An HTTP error taken for the answer (issue #801)

Specification: Defence Before Fix 1.1.0.

## The class

A request made with curl whose HTTP error is taken for its answer, because curl was not told to fail
and the HTTP status is not printed.

## The rules

- Go: [project_curl_no_fail](../GoProjectRules.md#project_curl_no_fail), over both modules, tests
  included.
- Shell: [curl-answer-no-fail](../QA.md#curl-answer-no-fail), over every published shell script.

Both block and have no allowlist. The limits of each, and why the two differ on an answer thrown
away, are in the catalogue sections.

The next wider shell rule, every curl with neither a fail flag nor a printed status, was not built: it
would report a request that asks only whether anything answers, where any answer is the one wanted.

## The sweep

Text search over shell, playbooks, templates, Python and JavaScript for curl, and over the Go modules
for a curl command and for Go's own HTTP client, each hit read. Backticks were searched for after the
shell rule was written: none hold a curl.

- Go: six requests, one in the class.
- Shell: two requests in the class.
- Python and JavaScript: none.

All three are fixed. The search was made by the author of the rules, before them for Go and after the
Go rule for shell. No independent search and no conformance review is recorded here yet, and this
record claims neither.

## Red and green

- Go rule: one finding at the commit that adds it, none after the fix.
- Shell rule: two findings at the commit that adds it, none after the fix.
- The tests of all three requests answer with an HTTP error. They were red in the commit before the
  fix and pass after it.
