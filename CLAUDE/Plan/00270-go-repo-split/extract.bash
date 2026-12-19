#!/usr/bin/env bash
# Plan 00270 — extract.bash (Tasks 2.2, 3.1 and 4.1): copy one repository group's code, as it
# stands at one named fedora-desktop commit, into a local clone of the repository it moves to, as
# ONE initial import commit (no history, owner decision Q2). It never pushes.
#
# Usage: ./CLAUDE/Plan/00270-go-repo-split/extract.bash kit|teamchat|ccy <fedora-desktop-commit> [--check]
#
# Runs anywhere this checkout and the network are (the host or a ccy container): it reads git
# objects and a GitHub clone, not machine state, so it calls neither host guard (R2). The
# private-names scan must have a term list to judge against, so a machine without one fails
# at step 5 rather than passing unchecked.
#
# IN ORDER, stopping at the first failure (plan_mode deploy):
#   1. resolve the commit; refuse one not on origin/F44. kit: refuse a KIT_UNITS list that differs
#      from the groupKit rows of src-go/qa/rules/table.go at that commit, and a commit whose
#      src-go/extracted-trees.tsv has no row for the kit repository (the freeze gate, Task 2.1).
#      ccy: the units are table.go's groupCcy rows plus its groupStaysV1 rows, the dormant v1
#      group (PLAN.md, D5 route); refuse a DORMANT_V1 list that differs from the groupStaysV1
#      rows, and a row of another group nested under a ccy unit. Its freeze rows follow the
#      import (the rule in src-go/extracted-trees.tsv), so they are not asked for here.
#      teamchat: refuse a TEAMCHAT_UNITS list that differs from the groupTeamchat rows; the
#      units are every Go package under them (installplay stays here), the plugin tree and each
#      docs/teamchat-*.md. Its dormant v1 packages (migrate/v1, v1names) move as they are (the
#      owner, PLAN.md Q4 note), and its freeze rows are written to the run folder, to land with
#      the import;
#   2. clone the repository into "$(plan_git_cache <repository>)", which is
#      ${XDG_CACHE_HOME:-~/.cache}/fedora-desktop/plan-00270/<repository>/ (outside the checkout),
#      or reuse a clone there, and make
#      a NEW local import branch (teamchat: `ci/import`, else `ci/extract`) from origin/main. A
#      clone folder that is not its own repository, clones another URL, is dirty, or already has
#      that branch (an earlier import) is refused, never reset;
#   3. build one git tree of the units at the commit, in the repository's layout (kit: its Plan
#      00001 Task 2.3; teamchat: its Plan 00001 LAYOUT.md; ccy: ccy_units in
#      _extract-steps.inc.bash), from git objects only, never this work tree;
#   4. refuse an import of a fedora-desktop package the tree does not carry, naming the file
#      (ccy may import kit units and teamchat's published API, teamchatAPI in table.go; teamchat
#      may import kit units);
#   5. the private-names scan (scripts/qa-private-names.bash tree) over that tree, and
#      gitleaks over the same tree unpacked, with no configuration (the new repositories' own
#      secret scan refuses one, so a gitleaks configuration in the tree is refused too); a
#      finding, or a scan that checked nothing, stops the run before any commit;
#   6. unpack the tree into the clone (refusing a destination path already there) and commit it
#      once, signed, the message naming the source commit;
#   7. write the report (what each check covered and what it found) and the import map the
#      go/ast rewrite takes (go-import-rewrite --map OLD=NEW, one per line).
# --check is a dry run: steps 1, 3, 4 and 5 run in full, an existing clone is checked but not
# fetched, and nothing is cloned, branched or committed.
# Module paths are NOT rewritten here: go-import-rewrite does that in the clone (Tasks 2.3, 4.1).
set -euo pipefail
scriptDir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
repoRoot="${scriptDir}"
while [[ "${repoRoot}" != "/" ]] && [[ ! -e "${repoRoot}/ansible.cfg" ]]; do
  if [[ -e "${repoRoot}/.git" ]]; then
    printf '[FATAL] no ansible.cfg between %s and the repo root %s\n' "${scriptDir}" "${repoRoot}" >&2
    exit 1
  fi
  repoRoot="$(dirname "${repoRoot}")"
done
[[ -e "${repoRoot}/ansible.cfg" ]] || { printf '[FATAL] no ansible.cfg above %s\n' "${scriptDir}" >&2; exit 1; }
# shellcheck source-path=SCRIPTDIR
# shellcheck source=../_planlib.inc.bash
source "${repoRoot}/CLAUDE/Plan/_planlib.inc.bash"
plan_init "${BASH_SOURCE[0]}"
# shellcheck source-path=SCRIPTDIR
# shellcheck source=../_git-cache.inc.bash
source "${repoRoot}/CLAUDE/Plan/_git-cache.inc.bash"

PLAN_USAGE="usage: extract.bash kit|teamchat|ccy <fedora-desktop-commit> [--base <repo-commit>] [--check] [-h|--help]  (--base: a re-import, the branch starts at that commit of the repository and the unit directories are replaced; --check: a dry run, nothing cloned or committed; -y is accepted and changes nothing, there is no prompt)"
plan_mode deploy
# --base <commit> makes a re-import: the branch starts at that commit of the repository (the
# earlier raw import) and the unit directories are replaced by the new extract, so the diff from
# the base is exactly the source's change since the base's import.
BASE_COMMIT=""
ARGS=()
while [[ $# -gt 0 ]]; do
  if [[ "$1" == "--base" ]]; then
    if [[ $# -lt 2 ]]; then
      printf '[FATAL] --base needs a commit\n' >&2
      exit 1
    fi
    BASE_COMMIT="$2"
    shift 2
  else
    ARGS+=("$1")
    shift
  fi
done
plan_parse_common_flags "${ARGS[@]}"
if [[ "${#PLAN_REMAINING_ARGS[@]}" -ne 2 ]]; then
  printf '[FATAL] %s\n' "${PLAN_USAGE}" >&2
  exit 1
fi
GROUP="${PLAN_REMAINING_ARGS[0]}"
SOURCE_REV="${PLAN_REMAINING_ARGS[1]}"
case "${GROUP}" in
  kit) REPO_NAME="lts-agentic-go-kit" ;;
  teamchat) REPO_NAME="lts-agentic-teamchat" ;;
  ccy) REPO_NAME="lts-agentic-ccy" ;;
  *)
    printf '[FATAL] unknown group %s: %s\n' "${GROUP}" "${PLAN_USAGE}" >&2
    exit 1
    ;;
esac

SRC_MODULE="github.com/LongTermSupport/fedora-desktop/src-go"
KIT_MODULE="github.com/LongTermSupport/lts-agentic-go-kit"
NEW_MODULE="$(printf 'github.com/LongTermSupport/%s' "${REPO_NAME}")"
REPO_URL="$(printf 'https://github.com/LongTermSupport/%s.git' "${REPO_NAME}")"
IMPORT_BRANCH="ci/extract"
if [[ "${GROUP}" == "teamchat" ]]; then
  IMPORT_BRANCH="ci/import"
fi
BASE_REF="origin/F44"
FREEZE_LIST="src-go/extracted-trees.tsv"
# The clone is kept between runs outside the checkout, in the user's cache: a repository under
# untracked/ is a nested .git that keeps a worktree from being removed (issue #697).
CLONE="$(plan_git_cache "${REPO_NAME}")"

# The kit group: every groupKit row of repoGroups in src-go/qa/rules/table.go, as
# "<path under src-go> <path in the kit repository>". resolve_source refuses the run when this
# list and table.go at the source commit differ.
KIT_UNITS=(
  "internal/clock clock"
  "internal/duration duration"
  "internal/execx execx"
  "internal/fsx fsx"
  "internal/ghlogin ghlogin"
  "internal/gitx gitx"
  "internal/hostvars hostvars"
  "internal/reexec reexec"
  "internal/shellword shellword"
  "internal/stdinread stdinread"
  "internal/sudo sudo"
  "internal/systemd systemd"
  "internal/term term"
  "internal/ttyecho ttyecho"
  "internal/ui ui"
  "internal/fifotest testkit/fifotest"
  "internal/leakcheck testkit/leakcheck"
  "internal/procend testkit/procend"
  "internal/testchild testkit/testchild"
  "internal/testconn testkit/testconn"
  "internal/unitsandbox testkit/unitsandbox"
)

# The teamchat group: exactly table.go's groupTeamchat rows at the source commit. Laid out by
# teamchat_units (its Plan 00001 LAYOUT.md); TEAMCHAT_EXCLUDED stays in fedora-desktop (it tests
# fedora-desktop's play), and TEAMCHAT_PLUGIN lands at plugin/.
TEAMCHAT_UNITS=(cmd/teamchat cmd/teamchat-admin cmd/teamchat-loadgen internal/teamchat)
TEAMCHAT_EXCLUDED=(internal/teamchat/installplay)
TEAMCHAT_PLUGIN="files/opt/claude-yolo/optional/teamchat"

# The dormant v1 group that moves with ccy (PLAN.md, D5 route): exactly table.go's groupStaysV1
# rows at the source commit. Deactivated by Plan 00282 Task 0.4, deleted later in the ccy
# repository, never extended.
DORMANT_V1=(
  "cmd/pingbus-status-line"
  "internal/agentbus"
  "internal/bus"
  "internal/declare"
  "internal/marker"
  "internal/pingbus"
)

# ccy's packages that fedora-desktop's desktop tools import (INVENTORY.md): at the module root,
# outside internal/, so another module may import them.
CCY_PUBLIC=(internal/ccyenv internal/matrixclients internal/playlock)

# ccy's non-Go trees and documents keep their repository paths; CCY_EXCLUDED is left out
# (teamchat's optional plugin and skill move with teamchat, Task 3.1). docs/ccy*.md is read from
# the source commit's docs/ tree.
CCY_FILE_TREES=(files/var/local/claude-yolo files/var/local/claude-code files/opt/claude-yolo)
CCY_EXCLUDED=(files/opt/claude-yolo/optional/teamchat)

# ccy's QA gates (Task 4.1: lxcattach, nokill and their commands) and the src-go/qa plumbing
# they import that the ccy repository's qa module does not hold yet, each at qa/<path>. The
# per-commit version-bump gate (ccyversionbase, qa-ccy-version-base, and branchhygiene, which
# only it imports) stays behind: in the ccy repository the version is the release tag (Task 4.2,
# lts-agentic-ccy issue 98). CCY_QA_PRESENT is plumbing that module already holds (its Plan
# 00001 Task 1.4): an import of it is allowed, and it is not copied.
CCY_QA_UNITS=(
  qa/lxcattach qa/nokill
  qa/cmd/qa-lxc-attach-streams qa/cmd/qa-nokill-containerwatch
  qa/discovery qa/internal/emit qa/internal/rootargs qa/internal/rootpath
)
CCY_QA_PRESENT=(qa/internal/cmdmain qa/internal/cmdmaintest qa/internal/proc qa/internal/testchild)

plan_start_log auto
REPORT="${PLAN_RUN_DIR}/extract-report.md"
IMPORT_MAP="${PLAN_RUN_DIR}/import-map.txt"
FREEZE_ROWS_FILE="${PLAN_RUN_DIR}/freeze-rows.tsv"
STAGE="${PLAN_RUN_DIR}/stage"
SOURCE_SHA=""
UNITS=()
ALLOW_PREFIX=()
ALLOW_EXACT=()
TREE=""
FILE_COUNT=""
IMPORTS_CHECKED=""
PN_COVERAGE=""
GL_COVERAGE=""
IMPORT_COMMIT=""

# shellcheck source-path=SCRIPTDIR
# shellcheck source=_extract-steps.inc.bash
source "${PLAN_SCRIPT_DIR}/_extract-steps.inc.bash"

plan_deploy_leg "resolve ${SOURCE_REV}: on ${BASE_REF}, the ${GROUP} units as table.go" resolve_source
plan_deploy_leg "a new ${IMPORT_BRANCH} in ${CLONE}" prepare_clone
plan_deploy_leg "build the ${GROUP} tree from git objects" build_tree
plan_deploy_leg "no import of a package the ${GROUP} tree does not carry" check_imports
plan_deploy_leg "private-names scan over the ${GROUP} tree" scan_private_names
plan_deploy_leg "gitleaks over the ${GROUP} tree" scan_gitleaks
plan_deploy_leg "one import commit in the clone" import_into_clone
plan_deploy_leg "write the report and the import map" write_report
plan_finish
