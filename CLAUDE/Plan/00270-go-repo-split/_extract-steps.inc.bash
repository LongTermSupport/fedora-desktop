# shellcheck shell=bash
# _extract-steps.inc.bash — the legs of extract.bash (Plan 00270 Tasks 2.2 and 3.1), sourced by it
# after its variables are set: GROUP, SOURCE_REV, SRC_MODULE, REPO_NAME, REPO_URL, TABLE_GROUP,
# IMPORT_GROUPS, IMPORT_BRANCH, FREEZE_ROWS_FIRST, V1_CHECK, GROUP_UNITS, EXTRA_TREES, EXCLUDED,
# BASE_REF, FREEZE_LIST, SPLIT_DIR, CLONE, REPORT, FREEZE_ROWS_FILE and STAGE in; SOURCE_SHA,
# TREES, GROUP_TREE, GROUP_FILES, IMPORTS_CHECKED, V1_COVERAGE, PN_COVERAGE, GL_COVERAGE and
# IMPORT_COMMIT out. Kept in their own file so the legs, run by name through plan_deploy_leg, are
# seen as used (PlanScriptStandards.md). Every leg runs under `set -e` (plan_deploy_leg), so any
# failing command stops the run.

# The kit's test helpers land in its testkit folder (the kit repository's Plan 00001 Task 2.3).
KIT_TESTKIT=(fifotest leakcheck procend testchild testconn unitsandbox)
# The v1 parity tests (PLAN.md Task 4.1): a path segment naming one is a v1 parity test.
V1_PARITY_SEGMENTS=(pycompat pyjson)
# teamchat's published API, read from table.go at the source commit.
declare -A TEAMCHAT_API=()
# Every Go package directory of the source trees, for place_path.
declare -A PACKAGE_DIRS=()

# src_git runs git on this checkout's repository, wherever the script was started from. A
# worktree's .git is a file naming its git directory.
src_git() {
  local dotgit="${PLAN_REPO_ROOT}/.git" line
  if [[ -f "${dotgit}" ]]; then
    read -r line <"${dotgit}"
    dotgit="${line#gitdir: }"
  fi
  git --git-dir="${dotgit}" "$@"
}

# table_units GROUPNAME prints the units table.go at the source commit puts in that group, one
# per line, sorted (empty when there are none).
table_units() {
  local table rows
  table="$(src_git show "${SOURCE_SHA}:src-go/qa/rules/table.go")"
  rows="$(grep -oE '\{unit: "[^"]+", group: [A-Za-z0-9]+\}' <<<"${table}")" || [[ $? -eq 1 ]]
  if [[ -n "${rows}" ]]; then
    awk -F'"' -v want=", group: ${1}}" '$3 == want { print $2 }' <<<"${rows}" | sort
  fi
}

resolve_source() {
  local unit listed tabled freeze rows
  SOURCE_SHA="$(src_git rev-parse --verify --end-of-options "${SOURCE_REV}^{commit}")"
  if ! src_git merge-base --is-ancestor "${SOURCE_SHA}" "${BASE_REF}"; then
    printf '[FATAL] %s is not on %s: the import must name a commit everyone can look up (fetch, or merge it to F44 first)\n' "${SOURCE_SHA}" "${BASE_REF}" >&2
    return 1
  fi
  # The unit list here must be exactly table.go's rows of the group at that commit.
  listed="$(printf '%s\n' "${GROUP_UNITS[@]}" | sort)"
  tabled="$(table_units "${TABLE_GROUP}")"
  if [[ -z "${tabled}" ]]; then
    printf '[FATAL] src-go/qa/rules/table.go at %s has no %s row\n' "${SOURCE_SHA}" "${TABLE_GROUP}" >&2
    return 1
  fi
  if [[ "${listed}" != "${tabled}" ]]; then
    printf '[FATAL] GROUP_UNITS of %s in extract.bash differ from the %s rows of src-go/qa/rules/table.go at %s (< extract.bash, > table.go):\n' "${GROUP}" "${TABLE_GROUP}" "${SOURCE_SHA}" >&2
    diff <(printf '%s\n' "${listed}") <(printf '%s\n' "${tabled}") >&2 || [[ $? -eq 1 ]]
    return 1
  fi
  TREES=()
  for unit in "${GROUP_UNITS[@]}"; do
    TREES+=("src-go/${unit}")
  done
  TREES+=("${EXTRA_TREES[@]+"${EXTRA_TREES[@]}"}")
  if [[ "${GROUP}" == teamchat ]]; then
    rows="$(src_git ls-tree --name-only "${SOURCE_SHA}" docs/)"
    rows="$(grep -E '^docs/teamchat-[^/]+\.md$' <<<"${rows}")" || [[ $? -eq 1 ]]
    if [[ -n "${rows}" ]]; then
      mapfile -t -O "${#TREES[@]}" TREES <<<"${rows}"
    fi
  fi
  for unit in "${TREES[@]}"; do
    if ! src_git cat-file -e "${SOURCE_SHA}:${unit}"; then
      printf '[FATAL] %s is a tree of the %s group but does not exist at %s\n' "${unit}" "${GROUP}" "${SOURCE_SHA}" >&2
      return 1
    fi
  done
  # The freeze gate (Task 2.1) must exist; the kit's rows came before its extraction.
  if ! src_git cat-file -e "${SOURCE_SHA}:${FREEZE_LIST}"; then
    printf '[FATAL] %s does not exist at %s: the freeze gate (Plan 00270 Task 2.1) comes first\n' "${FREEZE_LIST}" "${SOURCE_SHA}" >&2
    return 1
  fi
  freeze="$(src_git show "${SOURCE_SHA}:${FREEZE_LIST}")"
  rows="$(grep -vE '^[[:space:]]*(#|$)' <<<"${freeze}")" || [[ $? -eq 1 ]]
  if [[ "${FREEZE_ROWS_FIRST}" -eq 1 && "${rows}" != *"${REPO_NAME}"* ]]; then
    printf '[FATAL] %s at %s has no row naming %s: add the freeze-gate row (Plan 00270 Task 2.1) first\n' "${FREEZE_LIST}" "${SOURCE_SHA}" "${REPO_NAME}" >&2
    return 1
  fi
  printf 'source commit: %s (on %s; %s %s units match table.go; %s trees; freeze gate present)\n' "${SOURCE_SHA}" "${BASE_REF}" "${#GROUP_UNITS[@]}" "${GROUP}" "${#TREES[@]}"
}

# check_existing_clone refuses a clone folder that is not its own git repository (git would
# walk up to this checkout), that clones another repository, that is dirty, or that already
# has the import branch (checking it out again would drop an import commit made before).
check_existing_clone() {
  local top here origin dirty
  here="$(realpath -e -- "${CLONE}")"
  top="$(git -C "${CLONE}" rev-parse --show-toplevel)"
  if [[ "${top}" != "${here}" ]]; then
    printf '[FATAL] %s exists but is not a git repository of its own (git answers for %s); move or remove it by hand\n' "${CLONE}" "${top}" >&2
    return 1
  fi
  origin="$(clone_git remote get-url origin)"
  if [[ "${origin}" != "${REPO_URL}" ]]; then
    printf '[FATAL] %s clones %s, not %s\n' "${CLONE}" "${origin}" "${REPO_URL}" >&2
    return 1
  fi
  dirty="$(clone_git status --porcelain --untracked-files=all)"
  if [[ -n "${dirty}" ]]; then
    printf '[FATAL] %s is dirty; commit, move or remove it by hand first:\n%s\n' "${CLONE}" "${dirty}" >&2
    return 1
  fi
  if clone_git rev-parse --verify --quiet "refs/heads/${IMPORT_BRANCH}" >/dev/null; then
    printf '[FATAL] %s already has a local %s (an earlier import?); this script never replaces it. Push or rename it by hand first.\n' "${CLONE}" "${IMPORT_BRANCH}" >&2
    return 1
  fi
}

# clone_git runs git in the clone, once check_existing_clone (or a fresh clone) has shown it is a
# repository of its own.
clone_git() {
  git --git-dir="${CLONE}/.git" --work-tree="${CLONE}" "$@"
}

prepare_clone() {
  if [[ -e "${CLONE}" ]]; then
    check_existing_clone
    if [[ "${PLAN_CHECK}" -eq 1 ]]; then
      printf 'clone: %s is usable (--check: not fetched, no branch made)\n' "${CLONE}"
      return 0
    fi
    clone_git fetch --quiet origin
  else
    if [[ "${PLAN_CHECK}" -eq 1 ]]; then
      printf 'clone: %s would be cloned from %s (--check: not cloned)\n' "${CLONE}" "${REPO_URL}"
      return 0
    fi
    mkdir -p "${SPLIT_DIR}"
    git clone --quiet "${REPO_URL}" "${CLONE}"
  fi
  clone_git checkout --quiet -b "${IMPORT_BRANCH}" origin/main
  printf 'clone: %s on a new %s at %s\n' "${CLONE}" "${IMPORT_BRANCH}" "$(clone_git rev-parse HEAD)"
}

# is_excluded PATH succeeds when PATH is, or lies under, an EXCLUDED path.
is_excluded() {
  local ex
  for ex in "${EXCLUDED[@]+"${EXCLUDED[@]}"}"; do
    if [[ "${1}" == "${ex}" || "${1}" == "${ex}/"* ]]; then
      return 0
    fi
  done
  return 1
}

# place_path PATH prints where a source file (a path from the repository root) lands in the new
# repository, or nothing for a file that stays here. teamchat follows lts-agentic-teamchat's
# Plan 00001 LAYOUT.md: a package of teamchatAPI at the module root under its path below
# internal/teamchat, every other teamchat package under internal, the commands under cmd, the
# plugin tree under plugin, and a package's non-Go files (testdata and the like) with it.
place_path() {
  local path="${1}" rel name dir
  if is_excluded "${path}"; then
    return 0
  fi
  case "${GROUP}:${path}" in
    kit:src-go/internal/*)
      rel="${path#src-go/internal/}"
      name="${rel%%/*}"
      if [[ " ${KIT_TESTKIT[*]} " == *" ${name} "* ]]; then
        printf 'testkit/%s\n' "${rel}"
      else
        printf '%s\n' "${rel}"
      fi
      ;;
    teamchat:src-go/cmd/*)
      printf 'cmd/%s\n' "${path#src-go/cmd/}"
      ;;
    teamchat:files/opt/claude-yolo/optional/teamchat/plugin/*)
      printf 'plugin/%s\n' "${path#files/opt/claude-yolo/optional/teamchat/plugin/}"
      ;;
    teamchat:files/opt/claude-yolo/optional/teamchat/*)
      printf 'plugin/%s\n' "${path#files/opt/claude-yolo/optional/teamchat/}"
      ;;
    teamchat:docs/*)
      printf '%s\n' "${path}"
      ;;
    teamchat:src-go/internal/teamchat/*)
      rel="${path#src-go/internal/teamchat/}"
      dir="$(dirname "${rel}")"
      while [[ "${dir}" != "." && -z "${PACKAGE_DIRS[${dir}]+x}" ]]; do
        dir="$(dirname "${dir}")"
      done
      if [[ "${dir}" == "." ]]; then
        printf '[FATAL] %s lies in no Go package of internal/teamchat, so it has no place in the layout\n' "${path}" >&2
        return 1
      fi
      if [[ -n "${TEAMCHAT_API[${dir}]+x}" ]]; then
        printf '%s\n' "${rel}"
      else
        printf 'internal/%s\n' "${rel}"
      fi
      ;;
    *)
      printf '[FATAL] %s has no place in the %s layout (place_path)\n' "${path}" "${GROUP}" >&2
      return 1
      ;;
  esac
}

# read_teamchat_layout fills TEAMCHAT_API from table.go's teamchatAPI at the source commit, and
# PACKAGE_DIRS from the directories of internal/teamchat holding a .go file outside testdata.
read_teamchat_layout() {
  local table block line names dir
  table="$(src_git show "${SOURCE_SHA}:src-go/qa/rules/table.go")"
  block="$(awk '/^var teamchatAPI = \[\]string\{/{on=1; next} on && /^\}/{exit} on' <<<"${table}")"
  while IFS= read -r line; do
    line="${line#*\"internal/teamchat/}"
    line="${line%%\"*}"
    [[ -n "${line}" && "${line}" != *[[:space:]]* ]] || continue
    TEAMCHAT_API["${line}"]=1
  done <<<"${block}"
  if [[ "${#TEAMCHAT_API[@]}" -eq 0 ]]; then
    printf '[FATAL] no teamchatAPI list in src-go/qa/rules/table.go at %s\n' "${SOURCE_SHA}" >&2
    return 1
  fi
  names="$(src_git ls-tree -r --name-only "${SOURCE_SHA}" -- src-go/internal/teamchat/)"
  while IFS= read -r line; do
    [[ "${line}" == *.go && "/${line}/" != */testdata/* ]] || continue
    dir="$(dirname "${line#src-go/internal/teamchat/}")"
    PACKAGE_DIRS["${dir}"]=1
  done <<<"${names}"
  for dir in "${!TEAMCHAT_API[@]}"; do
    if [[ -z "${PACKAGE_DIRS[${dir}]+x}" ]]; then
      printf '[FATAL] teamchatAPI names internal/teamchat/%s, which is no Go package at %s\n' "${dir}" "${SOURCE_SHA}" >&2
      return 1
    fi
  done
}

build_tree() {
  local index="${PLAN_RUN_DIR}/${GROUP}.index" listing="${PLAN_RUN_DIR}/${GROUP}.ls-tree"
  local placed="${PLAN_RUN_DIR}/${GROUP}.index-info" meta path dest mode type sha dupes
  if [[ "${GROUP}" == teamchat ]]; then
    read_teamchat_layout
  fi
  src_git ls-tree -r "${SOURCE_SHA}" -- "${TREES[@]}" >"${listing}"
  : >"${placed}"
  while IFS=$'\t' read -r meta path; do
    read -r mode type sha <<<"${meta}"
    if [[ "${type}" != blob ]]; then
      printf '[FATAL] %s is a %s, not a file; this script copies files only\n' "${path}" "${type}" >&2
      return 1
    fi
    dest="$(place_path "${path}")"
    [[ -n "${dest}" ]] || continue
    printf '%s %s\t%s\n' "${mode}" "${sha}" "${dest}" >>"${placed}"
  done <"${listing}"
  dupes="$(cut -f2 "${placed}" | sort | uniq -d)"
  if [[ -n "${dupes}" ]]; then
    printf '[FATAL] two source files land at the same path:\n%s\n' "${dupes}" >&2
    return 1
  fi
  GIT_INDEX_FILE="${index}" src_git read-tree --empty
  GIT_INDEX_FILE="${index}" src_git update-index --index-info <"${placed}"
  GROUP_TREE="$(GIT_INDEX_FILE="${index}" src_git write-tree)"
  GROUP_FILES="$(grep -c '' "${placed}")"
  mkdir -p "${STAGE}"
  GIT_INDEX_FILE="${index}" src_git checkout-index --all --prefix="${STAGE}/"
  write_freeze_rows
  printf '%s tree %s: %s files (the source paths and where each lands: %s)\n' "${GROUP}" "${GROUP_TREE}" "${GROUP_FILES}" "${placed}"
}

# freeze_rows_for TREE prints the freeze-gate rows that cover TREE but no EXCLUDED path: TREE
# itself, or, when an excluded path lies inside it, each of its entries apart from that path.
freeze_rows_for() {
  local tree="${1}" ex child children inside=0
  if is_excluded "${tree}"; then
    return 0
  fi
  for ex in "${EXCLUDED[@]+"${EXCLUDED[@]}"}"; do
    if [[ "${ex}" == "${tree}/"* ]]; then
      inside=1
    fi
  done
  if [[ "${inside}" -eq 0 ]]; then
    printf '%s\tgithub.com/LongTermSupport/%s\n' "${tree}" "${REPO_NAME}"
    return 0
  fi
  children="$(src_git ls-tree --name-only "${SOURCE_SHA}" -- "${tree}/")"
  while IFS= read -r child; do
    freeze_rows_for "${child}"
  done <<<"${children}"
}

# write_freeze_rows writes the rows src-go/extracted-trees.tsv takes for this group, to land in
# the fedora-desktop commit that records the import (never ahead of it).
write_freeze_rows() {
  local tree
  : >"${FREEZE_ROWS_FILE}"
  for tree in "${TREES[@]}"; do
    freeze_rows_for "${tree}" >>"${FREEZE_ROWS_FILE}"
  done
  printf 'freeze-gate rows for the import commit: %s (%s rows)\n' "${FREEZE_ROWS_FILE}" "$(grep -c '' "${FREEZE_ROWS_FILE}")"
}

# check_imports fails on any quoted fedora-desktop package path in a copied Go file that is not
# a unit (or a package below one) of the group or of a group it may import, or that stays here.
check_imports() {
  local hits line file path rel unit ok importable bad=0
  local -a allowed=()
  for importable in "${IMPORT_GROUPS[@]}"; do
    mapfile -t -O "${#allowed[@]}" allowed < <(table_units "${importable}")
  done
  IMPORTS_CHECKED=0
  hits="$(grep -rnoE --include='*.go' '"github\.com/LongTermSupport/fedora-desktop[^"]*"' "${STAGE}")" || [[ $? -eq 1 ]]
  while IFS= read -r line; do
    [[ -n "${line}" ]] || continue
    IMPORTS_CHECKED=$((IMPORTS_CHECKED + 1))
    file="${line%%:*}"
    path="${line#*:*:\"}"
    path="${path%\"}"
    rel="${path#"${SRC_MODULE}"/}"
    ok=0
    if [[ "${rel}" != "${path}" ]] && ! is_excluded "src-go/${rel}"; then
      for unit in "${allowed[@]}"; do
        if [[ "${rel}" == "${unit}" || "${rel}" == "${unit}/"* ]]; then
          ok=1
          break
        fi
      done
    fi
    if [[ "${ok}" -eq 0 ]]; then
      printf '[ESCAPE] %s imports %s, which is not in %s\n' "${file#"${STAGE}"/}" "${path}" "${IMPORT_GROUPS[*]}" >&2
      bad=1
    fi
  done <<<"${hits}"
  if [[ "${bad}" -ne 0 ]]; then
    printf '[FATAL] the %s trees import outside %s (above); cut the edge in fedora-desktop first (Plan 00270 Task 1.2)\n' "${GROUP}" "${IMPORT_GROUPS[*]}" >&2
    return 1
  fi
  printf 'imports: %s quoted fedora-desktop import paths checked, every one inside %s\n' "${IMPORTS_CHECKED}" "${IMPORT_GROUPS[*]}"
}

# check_v1 refuses a tree holding a v1 package (a stays-v1 unit of table.go, or a directory
# named v1 or v1 and a word), a v1 parity test (V1_PARITY_SEGMENTS), or a v1 name in a file: a
# name of src-go/qa/teamchatseparate/v1-names.txt at the source commit, the list teamchat's own
# separation gate holds. Every finding is written to v1-findings.txt in the run folder.
check_v1() {
  local findings="${PLAN_RUN_DIR}/v1-findings.txt" names line name next hits paths seg unit
  local nnames=0 nfound=0
  local -a v1units=()
  if [[ "${V1_CHECK}" -ne 1 ]]; then
    printf 'v1: %s\n' "${V1_COVERAGE}"
    return 0
  fi
  mapfile -t v1units < <(table_units groupStaysV1)
  : >"${findings}"
  paths="$(cut -f2 "${PLAN_RUN_DIR}/${GROUP}.ls-tree")"
  while IFS= read -r line; do
    is_excluded "${line}" && continue
    for seg in ${line//\// }; do
      if [[ "${seg}" =~ ^v1[a-z]*$ ]]; then
        printf 'v1 package: %s\n' "${line}" >>"${findings}"
        break
      fi
      if [[ " ${V1_PARITY_SEGMENTS[*]} " == *" ${seg} "* ]]; then
        printf 'v1 parity test: %s\n' "${line}" >>"${findings}"
        break
      fi
    done
    for unit in "${v1units[@]+"${v1units[@]}"}"; do
      if [[ "${line}" == "src-go/${unit}/"* ]]; then
        printf 'v1 package (stays-v1): %s\n' "${line}" >>"${findings}"
      fi
    done
  done <<<"${paths}"
  names="$(src_git show "${SOURCE_SHA}:src-go/qa/teamchatseparate/v1-names.txt")"
  while IFS= read -r line; do
    [[ -n "${line}" && "${line}" != \#* ]] || continue
    nnames=$((nnames + 1))
    if [[ "${line}" == *" !"* ]]; then
      name="${line%% !*}"
      next="${line#* !}"
      hits="$(grep -rlP -- "\\Q${name}\\E(?!\\Q${next}\\E)" "${STAGE}")" || [[ $? -eq 1 ]]
    else
      name="${line}"
      hits="$(grep -rliF -- "${name}" "${STAGE}")" || [[ $? -eq 1 ]]
    fi
    if [[ -n "${hits}" ]]; then
      printf 'v1 name %s in:\n%s\n' "${line}" "${hits}" >>"${findings}"
    fi
  done <<<"${names}"
  if [[ "${nnames}" -eq 0 ]]; then
    printf '[FATAL] v1-names.txt at %s lists no name, so the v1 scan would check nothing\n' "${SOURCE_SHA}" >&2
    return 1
  fi
  nfound="$(grep -c '' "${findings}")" || [[ $? -eq 1 ]]
  V1_COVERAGE="${GROUP_FILES} files against ${nnames} v1 names, the v1 package and parity-test paths; ${nfound} finding line(s)"
  if [[ "${nfound}" -ne 0 ]]; then
    cat "${findings}" >&2
    printf '[FATAL] the %s tree holds v1 (above, and in %s): the new repository carries v2 only (PLAN.md Q4); remove it in fedora-desktop first (Plan 00282)\n' "${GROUP}" "${findings}" >&2
    return 1
  fi
  printf 'v1: %s\n' "${V1_COVERAGE}"
}

# scan_private_names passes only on the tool's own coverage line naming a non-empty term list
# and no finding: a scan that learned no terms says SKIPPED and exits 0, which is not a pass.
scan_private_names() {
  local out="${PLAN_RUN_DIR}/private-names.out" text
  if ! env --chdir="${PLAN_REPO_ROOT}" ./scripts/qa-private-names.bash tree "${GROUP_TREE}" >"${out}" 2>&1; then
    cat "${out}" >&2
    printf '[FATAL] the private-names scan failed or found a name (above)\n' >&2
    return 1
  fi
  text="$(cat "${out}")"
  printf '%s\n' "${text}"
  PN_COVERAGE="$(grep -E '^private-names: .* scanned against [1-9][0-9]* terms, 0 finding\(s\)$' <<<"${text}")" || [[ $? -eq 1 ]]
  if [[ -z "${PN_COVERAGE}" ]]; then
    printf '[FATAL] the private-names scan checked nothing (no term list here?): run this where the list is built, a ccy container or the host after play-git-hooks-security.yml\n' >&2
    return 1
  fi
}

scan_gitleaks() {
  local out="${PLAN_RUN_DIR}/gitleaks.out" text scanned
  command -v gitleaks >/dev/null || {
    printf '[FATAL] gitleaks is not installed: on the host run ./playbooks/imports/play-python.yml; in a ccy container, ccy --rebuild\n' >&2
    return 1
  }
  if ! gitleaks dir "${STAGE}" --redact --no-banner --no-color --exit-code 3 >"${out}" 2>&1; then
    cat "${out}" >&2
    printf '[FATAL] gitleaks failed or found a secret in the %s tree (above)\n' "${GROUP}" >&2
    return 1
  fi
  text="$(cat "${out}")"
  printf '%s\n' "${text}"
  scanned="$(grep -oE 'scanned ~[0-9]+ bytes[^)]*\)' <<<"${text}")" || [[ $? -eq 1 ]]
  if [[ -z "${scanned}" || "${text}" != *"no leaks found"* ]]; then
    printf '[FATAL] gitleaks exited 0 without saying what it scanned and that it found nothing\n' >&2
    return 1
  fi
  GL_COVERAGE="${scanned} over the ${GROUP_FILES} files of the ${GROUP} tree, no leaks found"
}

import_into_clone() {
  local raw top
  if [[ "${PLAN_CHECK}" -eq 1 ]]; then
    IMPORT_COMMIT="none (--check: nothing committed)"
    printf 'import: skipped (--check)\n'
    return 0
  fi
  while IFS= read -r top; do
    if [[ -e "${CLONE}/${top}" ]]; then
      printf '[FATAL] %s already exists in the %s repository; this script makes the initial import only\n' "${top}" "${REPO_NAME}" >&2
      return 1
    fi
  done < <(src_git ls-tree --name-only "${GROUP_TREE}")
  GIT_INDEX_FILE="${PLAN_RUN_DIR}/${GROUP}.index" src_git checkout-index --all --prefix="${CLONE}/"
  clone_git add --all
  import_message | clone_git commit --quiet --gpg-sign --file=-
  raw="$(clone_git cat-file commit HEAD)"
  if [[ "${raw}" != *$'\ngpgsig '* ]]; then
    printf '[FATAL] the import commit in %s carries no signature\n' "${CLONE}" >&2
    return 1
  fi
  IMPORT_COMMIT="$(clone_git rev-parse HEAD)"
  printf 'committed %s (signed) on %s in %s (not pushed)\n' "${IMPORT_COMMIT}" "${IMPORT_BRANCH}" "${CLONE}"
}

# import_message prints the import commit's message.
import_message() {
  printf 'Import the %s trees from fedora-desktop %s\n\n' "${GROUP}" "${SOURCE_SHA}"
  printf 'One clean import with no history (fedora-desktop Plan 00270, owner decision Q2): the\n'
  printf '%s group exactly as it stands at fedora-desktop commit %s.\n' "${GROUP}" "${SOURCE_SHA}"
  if [[ "${GROUP}" == kit ]]; then
    printf 'Each internal package is at the module root, the test helpers in testkit.\n'
  else
    printf "The layout is this repository's Plan 00001 LAYOUT.md: the published API packages at\n"
    printf 'the module root, the other teamchat packages in internal, the commands in cmd, the\n'
    printf 'plugin and skills in plugin.\n'
  fi
  printf 'The import paths still name %s; the go/ast rewrite follows.\n' "${SRC_MODULE}"
}

write_report() {
  local title="extract.bash ${GROUP}"
  if [[ "${PLAN_CHECK}" -eq 1 ]]; then
    title="${title} --check (dry run: nothing cloned or committed)"
  fi
  {
    printf '# %s\n\n' "${title}"
    printf -- '- source commit: %s (on %s)\n' "${SOURCE_SHA}" "${BASE_REF}"
    printf -- '- %s units: %s, the %s rows of src-go/qa/rules/table.go at the source commit\n' "${GROUP}" "${#GROUP_UNITS[@]}" "${TABLE_GROUP}"
    printf -- '- trees: %s\n' "${TREES[*]}"
    printf -- '- %s tree: %s (%s files)\n' "${GROUP}" "${GROUP_TREE}" "${GROUP_FILES}"
    printf -- '- imports: %s quoted fedora-desktop import paths checked, none outside %s\n' "${IMPORTS_CHECKED}" "${IMPORT_GROUPS[*]}"
    printf -- '- v1: %s\n' "${V1_COVERAGE}"
    printf -- '- private-names: %s\n' "${PN_COVERAGE#private-names: }"
    printf -- '- gitleaks: %s\n' "${GL_COVERAGE}"
    printf -- '- clone: %s, branch %s, import commit %s (not pushed)\n' "${CLONE}" "${IMPORT_BRANCH}" "${IMPORT_COMMIT}"
    printf -- '- freeze-gate rows to land with the import: %s\n' "${FREEZE_ROWS_FILE}"
  } >"${REPORT}"
}
