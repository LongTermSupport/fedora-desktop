#!/usr/bin/env bash
# meta-deploy.bash — run the queue in meta-deploy.list, in order, or just the entries you name.
#
#   CLAUDE/Plan/meta-deploy.bash                 run everything in meta-deploy.list
#   CLAUDE/Plan/meta-deploy.bash --list          show what would run, change nothing
#   CLAUDE/Plan/meta-deploy.bash --only <entry>  run just the named entry (repeatable); the rest stay queued.
#     <entry> is the entry's path, or its whole line as listed, quoted:
#     --only 'playbooks/imports/play-x.yml --tags y'. The path alone is refused when two entries
#     share it, unless one entry's whole line is that bare path, which then runs.
#
# The tool is Go (src-go/internal/metadeploy, command src-go/cmd/meta-deploy); lib/go-tool.bash
# builds it from this checkout on each run and its exit code is this script's. The list is
# written by hand and explained in meta-deploy.list. HOST ONLY: every plan script refuses to run
# in the CCY container by design.
set -euo pipefail

scriptDir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
export META_DEPLOY_PLAN_ROOT="${META_DEPLOY_PLAN_ROOT:-${scriptDir}}"
# shellcheck source-path=SCRIPTDIR
# shellcheck source=../../scripts/lib/go-tool.bash
source "${scriptDir}/../../scripts/lib/go-tool.bash"
run_go_command meta-deploy "$@"
