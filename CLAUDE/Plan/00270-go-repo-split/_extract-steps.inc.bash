# shellcheck shell=bash
# _extract-steps.inc.bash — the legs of extract.bash (Plan 00270 Task 2.2), sourced by it after
# its variables are set: SOURCE_REV, SRC_MODULE, KIT_URL, KIT_REPO_NAME, KIT_BRANCH, BASE_REF,
# FREEZE_LIST, SPLIT_DIR, CLONE, KIT_UNITS, REPORT and STAGE in; SOURCE_SHA, KIT_TREE,
# KIT_FILES, IMPORTS_CHECKED, PN_COVERAGE, GL_COVERAGE and IMPORT_COMMIT out. Kept in their own
# file so the legs, run by name through plan_deploy_leg, are seen as used
# (PlanScriptStandards.md). Every leg runs under `set -e` (plan_deploy_leg), so any failing
# command stops the run.

# kit_units_in_table prints the units table.go at the source commit puts in the kit group,
# one per line, sorted.
kit_units_in_table() {
  local table rows
  table="$(git -C "${PLAN_REPO_ROOT}" show "${SOURCE_SHA}:src-go/qa/rules/table.go")"
  rows="$(grep -oE '\{unit: "[^"]+", group: groupKit\}' <<<"${table}")" || [[ $? -eq 1 ]]
  rows="${rows//\{unit: \"/}"
  rows="${rows//\", group: groupKit\}/}"
  if [[ -n "${rows}" ]]; then
    sort <<<"${rows}"
  fi
}

resolve_source() {
  local unit src listed tabled freeze rows
  SOURCE_SHA="$(git -C "${PLAN_REPO_ROOT}" rev-parse --verify --end-of-options "${SOURCE_REV}^{commit}")"
  if ! git -C "${PLAN_REPO_ROOT}" merge-base --is-ancestor "${SOURCE_SHA}" "${BASE_REF}"; then
    printf '[FATAL] %s is not on %s: the import must name a commit everyone can look up (fetch, or merge it to F44 first)\n' "${SOURCE_SHA}" "${BASE_REF}" >&2
    return 1
  fi
  # The kit list here must be exactly table.go's groupKit rows at that commit.
  listed="$(for unit in "${KIT_UNITS[@]}"; do printf '%s\n' "${unit%% *}"; done | sort)"
  tabled="$(kit_units_in_table)"
  if [[ -z "${tabled}" ]]; then
    printf '[FATAL] src-go/qa/rules/table.go at %s has no groupKit row\n' "${SOURCE_SHA}" >&2
    return 1
  fi
  if [[ "${listed}" != "${tabled}" ]]; then
    printf '[FATAL] KIT_UNITS in extract.bash differ from the groupKit rows of src-go/qa/rules/table.go at %s (< extract.bash, > table.go):\n' "${SOURCE_SHA}" >&2
    diff <(printf '%s\n' "${listed}") <(printf '%s\n' "${tabled}") >&2 || [[ $? -eq 1 ]]
    return 1
  fi
  for unit in "${KIT_UNITS[@]}"; do
    src="${unit%% *}"
    if ! git -C "${PLAN_REPO_ROOT}" cat-file -e "${SOURCE_SHA}:src-go/${src}"; then
      printf '[FATAL] src-go/%s is a groupKit row but does not exist at %s\n' "${src}" "${SOURCE_SHA}" >&2
      return 1
    fi
  done
  # The freeze gate (Task 2.1) must hold the kit's row before the extraction.
  if ! git -C "${PLAN_REPO_ROOT}" cat-file -e "${SOURCE_SHA}:${FREEZE_LIST}"; then
    printf '[FATAL] %s does not exist at %s: the freeze gate (Plan 00270 Task 2.1) comes first\n' "${FREEZE_LIST}" "${SOURCE_SHA}" >&2
    return 1
  fi
  freeze="$(git -C "${PLAN_REPO_ROOT}" show "${SOURCE_SHA}:${FREEZE_LIST}")"
  rows="$(grep -vE '^[[:space:]]*(#|$)' <<<"${freeze}")" || [[ $? -eq 1 ]]
  if [[ "${rows}" != *"${KIT_REPO_NAME}"* ]]; then
    printf '[FATAL] %s at %s has no row naming %s: add the freeze-gate row (Plan 00270 Task 2.1) first\n' "${FREEZE_LIST}" "${SOURCE_SHA}" "${KIT_REPO_NAME}" >&2
    return 1
  fi
  printf 'source commit: %s (on %s; %s kit units match table.go; freeze-gate row present)\n' "${SOURCE_SHA}" "${BASE_REF}" "${#KIT_UNITS[@]}"
}

# check_existing_clone refuses a clone folder that is not its own git repository (git would
# walk up to this checkout), that clones another repository, that is dirty, or that already
# has the import branch (checking it out again would drop an import commit made before).
check_existing_clone() {
  local top here origin dirty
  here="$(cd "${CLONE}" && pwd -P)"
  top="$(git -C "${CLONE}" rev-parse --show-toplevel)"
  if [[ "${top}" != "${here}" ]]; then
    printf '[FATAL] %s exists but is not a git repository of its own (git answers for %s); move or remove it by hand\n' "${CLONE}" "${top}" >&2
    return 1
  fi
  origin="$(git -C "${CLONE}" remote get-url origin)"
  if [[ "${origin}" != "${KIT_URL}" ]]; then
    printf '[FATAL] %s clones %s, not %s\n' "${CLONE}" "${origin}" "${KIT_URL}" >&2
    return 1
  fi
  dirty="$(git -C "${CLONE}" status --porcelain --untracked-files=all)"
  if [[ -n "${dirty}" ]]; then
    printf '[FATAL] %s is dirty; commit, move or remove it by hand first:\n%s\n' "${CLONE}" "${dirty}" >&2
    return 1
  fi
  if git -C "${CLONE}" rev-parse --verify --quiet "refs/heads/${KIT_BRANCH}" >/dev/null; then
    printf '[FATAL] %s already has a local %s (an earlier import?); this script never replaces it. Push or rename it by hand first.\n' "${CLONE}" "${KIT_BRANCH}" >&2
    return 1
  fi
}

prepare_clone() {
  if [[ -e "${CLONE}" ]]; then
    check_existing_clone
    if [[ "${PLAN_CHECK}" -eq 1 ]]; then
      printf 'clone: %s is usable (--check: not fetched, no branch made)\n' "${CLONE}"
      return 0
    fi
    git -C "${CLONE}" fetch --quiet origin
  else
    if [[ "${PLAN_CHECK}" -eq 1 ]]; then
      printf 'clone: %s would be cloned from %s (--check: not cloned)\n' "${CLONE}" "${KIT_URL}"
      return 0
    fi
    mkdir -p "${SPLIT_DIR}"
    git clone --quiet "${KIT_URL}" "${CLONE}"
  fi
  git -C "${CLONE}" checkout --quiet -b "${KIT_BRANCH}" origin/main
  printf 'clone: %s on a new %s at %s\n' "${CLONE}" "${KIT_BRANCH}" "$(git -C "${CLONE}" rev-parse HEAD)"
}

build_tree() {
  local index="${PLAN_RUN_DIR}/kit.index" unit src dest names
  GIT_INDEX_FILE="${index}" git -C "${PLAN_REPO_ROOT}" read-tree --empty
  for unit in "${KIT_UNITS[@]}"; do
    src="${unit%% *}"
    dest="${unit#* }"
    GIT_INDEX_FILE="${index}" git -C "${PLAN_REPO_ROOT}" read-tree --prefix="${dest}/" "${SOURCE_SHA}:src-go/${src}"
  done
  KIT_TREE="$(GIT_INDEX_FILE="${index}" git -C "${PLAN_REPO_ROOT}" write-tree)"
  names="$(git -C "${PLAN_REPO_ROOT}" ls-tree -r --name-only "${KIT_TREE}")"
  KIT_FILES="$(grep -c '' <<<"${names}")"
  mkdir -p "${STAGE}"
  git -C "${PLAN_REPO_ROOT}" archive --format=tar --output="${PLAN_RUN_DIR}/kit.tar" "${KIT_TREE}"
  tar -x -f "${PLAN_RUN_DIR}/kit.tar" --directory="${STAGE}"
  printf 'kit tree %s: %s files\n' "${KIT_TREE}" "${KIT_FILES}"
}

# check_imports fails on any quoted fedora-desktop package path in a copied Go file that is not
# a kit unit or a package below one.
check_imports() {
  local hits line file path rel unit ok bad=0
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
    if [[ "${rel}" != "${path}" ]]; then
      for unit in "${KIT_UNITS[@]}"; do
        unit="${unit%% *}"
        if [[ "${rel}" == "${unit}" || "${rel}" == "${unit}/"* ]]; then
          ok=1
          break
        fi
      done
    fi
    if [[ "${ok}" -eq 0 ]]; then
      printf '[ESCAPE] %s imports %s, which is not in the kit group\n' "${file#"${STAGE}"/}" "${path}" >&2
      bad=1
    fi
  done <<<"${hits}"
  if [[ "${bad}" -ne 0 ]]; then
    printf '[FATAL] the kit group imports outside itself (above); cut the edge in fedora-desktop first (Plan 00270 Task 1.2)\n' >&2
    return 1
  fi
  printf 'imports: %s quoted fedora-desktop import paths checked, every one inside the kit group\n' "${IMPORTS_CHECKED}"
}

# scan_private_names passes only on the tool's own coverage line naming a non-empty term list
# and no finding: a scan that learned no terms says SKIPPED and exits 0, which is not a pass.
scan_private_names() {
  local out="${PLAN_RUN_DIR}/private-names.out" text
  if ! env --chdir="${PLAN_REPO_ROOT}" ./scripts/qa-private-names.bash tree "${KIT_TREE}" >"${out}" 2>&1; then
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
    printf '[FATAL] gitleaks failed or found a secret in the kit tree (above)\n' >&2
    return 1
  fi
  text="$(cat "${out}")"
  printf '%s\n' "${text}"
  scanned="$(grep -oE 'scanned ~[0-9]+ bytes[^)]*\)' <<<"${text}")" || [[ $? -eq 1 ]]
  if [[ -z "${scanned}" || "${text}" != *"no leaks found"* ]]; then
    printf '[FATAL] gitleaks exited 0 without saying what it scanned and that it found nothing\n' >&2
    return 1
  fi
  GL_COVERAGE="${scanned} over the ${KIT_FILES} files of the kit tree, no leaks found"
}

import_into_clone() {
  local unit dest raw
  if [[ "${PLAN_CHECK}" -eq 1 ]]; then
    IMPORT_COMMIT="none (--check: nothing committed)"
    printf 'import: skipped (--check)\n'
    return 0
  fi
  for unit in "${KIT_UNITS[@]}"; do
    dest="${unit#* }"
    if [[ -e "${CLONE}/${dest}" ]]; then
      printf '[FATAL] %s already exists in the kit repository; this script makes the initial import only\n' "${dest}" >&2
      return 1
    fi
  done
  tar -x -f "${PLAN_RUN_DIR}/kit.tar" --directory="${CLONE}"
  git -C "${CLONE}" add --all
  git -C "${CLONE}" commit --quiet --gpg-sign --file=- <<EOF
Import the kit packages from fedora-desktop ${SOURCE_SHA}

One clean import with no history (fedora-desktop Plan 00270 Task 2.2, owner decision Q2): the
kit group's packages exactly as they stand at fedora-desktop commit ${SOURCE_SHA}, each
src-go/internal/<pkg> at <pkg>, the test helpers at testkit/<pkg>. The import paths still name
${SRC_MODULE}; the go/ast rewrite follows (this repository's Plan 00001 Task 2.4).
EOF
  raw="$(git -C "${CLONE}" cat-file commit HEAD)"
  if [[ "${raw}" != *$'\ngpgsig '* ]]; then
    printf '[FATAL] the import commit in %s carries no signature\n' "${CLONE}" >&2
    return 1
  fi
  IMPORT_COMMIT="$(git -C "${CLONE}" rev-parse HEAD)"
  printf 'committed %s (signed) on %s in %s (not pushed)\n' "${IMPORT_COMMIT}" "${KIT_BRANCH}" "${CLONE}"
}

write_report() {
  local title="extract.bash kit"
  if [[ "${PLAN_CHECK}" -eq 1 ]]; then
    title="${title} --check (dry run: nothing cloned or committed)"
  fi
  {
    printf '# %s\n\n' "${title}"
    printf -- '- source commit: %s (on %s)\n' "${SOURCE_SHA}" "${BASE_REF}"
    printf -- '- kit units: %s, the groupKit rows of src-go/qa/rules/table.go at the source commit\n' "${#KIT_UNITS[@]}"
    printf -- '- kit tree: %s (%s files)\n' "${KIT_TREE}" "${KIT_FILES}"
    printf -- '- imports: %s quoted fedora-desktop import paths checked, none outside the kit group\n' "${IMPORTS_CHECKED}"
    printf -- '- private-names: %s\n' "${PN_COVERAGE#private-names: }"
    printf -- '- gitleaks: %s\n' "${GL_COVERAGE}"
    printf -- '- clone: %s, branch %s, import commit %s (not pushed)\n' "${CLONE}" "${KIT_BRANCH}" "${IMPORT_COMMIT}"
  } >"${REPORT}"
}
