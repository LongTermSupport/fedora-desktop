#!/usr/bin/env bash
# qa-ansible.bash — static Ansible QA checks, over playbooks/ tasks/ vars/ environment/ roles/
# (roles/vendor excluded), *.yml and *.yaml. The checks it runs are listed by
# `./scripts/qa-ansible.bash --help`, built from the tool's one catalogue of them
# (src-go/qa/ansible/catalogue.go); a list here would fall behind it.
#
# The tool is Go (src-go/qa/ansible, command src-go/qa/cmd/qa-ansible); lib/go-tool.bash builds
# it into a private directory under the cache and runs it, so the exit code reaches the caller.
# Specification: CLAUDE/Plan/00192-.../SPEC-qa-ansible.md.
#
# stdout:  terse — errors + summary only
# JSON:    ${QA_JSON_OUT:-/tmp/qa-ansible-results.json}
#
# jq usage:
#   jq '.status'                          # "pass" or "fail"
#   jq '.summary'                         # {total, passed, failed}
#   jq '.failures[]'                      # all violations
#   jq '.checks | keys'                   # the check lists the report holds
#   jq '.checks.failFast[]'               # one check's list
#
# Exit codes: 0 no violation, 1 a violation, 2 bad usage or the run could not complete (no
# Ansible directory, a missing playbooks/, an unreadable file, a build failure of the tool).

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source-path=SCRIPTDIR
# shellcheck source=lib/go-tool.bash
source "$SCRIPT_DIR/lib/go-tool.bash"
run_go_tool qa-ansible --scripts "$SCRIPT_DIR" "$@"
