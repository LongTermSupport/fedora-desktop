#!/usr/bin/env bash
# The diff base of a CI run of .github/workflows/qa.yml (issues #245, #552,
# CLAUDE/QA.md#push-without-qa-verdict): the head before a protected push, the tip of the
# protected line a work branch is built on, or a pull request's base; none for a tag, a release
# branch or pull request, a manual run, or a protected push with no usable head before it. The
# workflow's scope gate (actions-qa scope) decides docs, changed or full from the files changed
# since it. Prints line= and base= lines for $GITHUB_OUTPUT. The tool is Go (src-go/qa/ciscope,
# command src-go/qa/cmd/qa-ci-scope).
# Exit codes: 0 decided, 1 the branch contains no single protected line's tip, 2 could not judge.

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source-path=SCRIPTDIR
# shellcheck source=lib/go-tool.bash
source "$SCRIPT_DIR/lib/go-tool.bash"
run_go_tool qa-ci-scope "$@"
