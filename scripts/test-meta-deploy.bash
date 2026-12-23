#!/usr/bin/env bash
# Tests for CLAUDE/Plan/meta-deploy.bash reading its queue from CLAUDE/Plan/meta-deploy.list.
#
# Each case copies the script into a throwaway repo tree (ansible.cfg and .git markers, one
# executable plan folder) beside a list file written for the case, and runs only --list, so
# nothing is deployed. Safe in the CCY container.
#
#   scripts/test-meta-deploy.bash
set -uo pipefail

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
REPO_ROOT="$(cd "${HERE}/.." && pwd -P)"
SCRATCH="$(mktemp -d)"
trap 'rm -rf "${SCRATCH}"' EXIT
FAILS=0
PASSED=0

mkdir -p "${SCRATCH}/.git" "${SCRATCH}/CLAUDE/Plan/00001-demo"
: >"${SCRATCH}/ansible.cfg"
cp "${REPO_ROOT}/CLAUDE/Plan/meta-deploy.bash" "${SCRATCH}/CLAUDE/Plan/"
# The wrapper builds the Go command through scripts/lib/go-tool.bash, found beside the checkout's
# scripts; the scratch tree borrows the real ones.
ln -s "${REPO_ROOT}/scripts" "${SCRATCH}/scripts"
printf '#!/usr/bin/env bash\n' >"${SCRATCH}/CLAUDE/Plan/00001-demo/deploy.bash"
chmod +x "${SCRATCH}/CLAUDE/Plan/00001-demo/deploy.bash"
# A run asks sudo first whether it needs a password (issue #707). The cases here are about the
# queue, not sudo, so they run against a passwordless sudo: a stub that answers yes to anything
# and runs nothing. The password paths are the Go tests' (src-go/internal/metadeploy).
mkdir -p "${SCRATCH}/bin"
printf '#!/usr/bin/env bash\nexit 0\n' >"${SCRATCH}/bin/sudo"
chmod +x "${SCRATCH}/bin/sudo"
export PATH="${SCRATCH}/bin:${PATH}"

# check <name> <expected exit> <expected output fragment> <actual exit> <actual output>
check() {
    if [[ "$4" == "$2" && "$5" == *"$3"* ]]; then
        printf 'PASS  %s\n' "$1"
        PASSED=$((PASSED + 1))
    else
        printf 'FAIL  %s (exit %s, wanted %s, wanted output containing: %s)\n%s\n' "$1" "$4" "$2" "$3" "$5"
        FAILS=$((FAILS + 1))
    fi
}

# run_case <name> <expected exit> <expected output fragment> <list content>
run_case() {
    local out status
    printf '%s' "$4" >"${SCRATCH}/CLAUDE/Plan/meta-deploy.list"
    out="$("${SCRATCH}/CLAUDE/Plan/meta-deploy.bash" --list 2>&1)"
    status=$?
    check "$1" "$2" "$3" "${status}" "${out}"
}

run_case "comments and blank lines are ignored" 0 "1 entry:" $'# why\n\n00001-demo\n# more\n'
run_case "words after a plan folder are shown" 0 "00001-demo --flag" $'00001-demo --flag\n'
run_case "empty queue is reported plainly" 0 "queue is empty" $'# nothing pending\n\n'
run_case "missing plan folder is fatal" 1 "nothing runnable" $'00001-demo\n00002-gone\n'
run_case "missing plan script is fatal" 1 "nothing runnable" $'00001-demo/nope.bash\n'
run_case "missing playbook is fatal" 1 "nothing runnable" $'playbooks/imports/nope.yml\n'
run_case "absolute path is malformed, names the line" 1 "line 3" $'# c\n00001-demo\n/etc/passwd\n'
run_case "parent traversal is malformed, names the line" 1 "line 2" $'00001-demo\n../x\n'
run_case "trailing comment is malformed, names the line" 1 "line 1" $'00001-demo # why\n'
run_case "words after a script entry are malformed" 1 "line 1" $'00001-demo/deploy.bash extra\n'

# changed-plays: every play changed since it ran here, through the checkout's own run.bash, at
# the entry's place in the list. The fixture run.bash says what it was asked.
printf '#!/usr/bin/env bash\nprintf "fixture run.bash %%s\\n" "$*"\n' >"${SCRATCH}/run.bash"
chmod +x "${SCRATCH}/run.bash"
run_case "changed-plays is listed as run.bash --changed --yes" 0 "run.bash --changed --yes" $'changed-plays\n'
run_case "words after changed-plays are malformed" 1 "line 1" $'changed-plays --all\n'
mkdir -p "${SCRATCH}/CLAUDE/Plan/00004-order"
printf '#!/usr/bin/env bash\necho "STEP before"\n' >"${SCRATCH}/CLAUDE/Plan/00004-order/first.bash"
printf '#!/usr/bin/env bash\necho "STEP after"\n' >"${SCRATCH}/CLAUDE/Plan/00004-order/second.bash"
chmod +x "${SCRATCH}/CLAUDE/Plan/00004-order/first.bash" "${SCRATCH}/CLAUDE/Plan/00004-order/second.bash"
printf '00004-order/first.bash\nchanged-plays\n00004-order/second.bash\n' >"${SCRATCH}/CLAUDE/Plan/meta-deploy.list"
out="$("${SCRATCH}/CLAUDE/Plan/meta-deploy.bash" 2>&1)"
status=$?
order="out of order"
if [[ "${out}" == *"STEP before"*"fixture run.bash --changed --yes"*"STEP after"* ]]; then
    order="in list order"
fi
check "changed-plays runs run.bash --changed --yes at its place in the list" "0 in list order" "STEP before" "${status} ${order}" "${out}"
check "changed-plays is named in the summary" 0 "PASS  run.bash --changed --yes" "${status}" "${out}"
printf '#!/usr/bin/env bash\nexit 4\n' >"${SCRATCH}/run.bash"
printf 'changed-plays\n' >"${SCRATCH}/CLAUDE/Plan/meta-deploy.list"
out="$("${SCRATCH}/CLAUDE/Plan/meta-deploy.bash" 2>&1)"
check "a failing changed-plays run fails the batch and is named" 1 "FAIL  run.bash --changed --yes (exit 4)" "$?" "${out}"

# The run path, on harmless fixture scripts: a failing unit must fail the batch and be named.
printf '#!/usr/bin/env bash\nexit 3\n' >"${SCRATCH}/CLAUDE/Plan/00001-demo/acceptance.bash"
chmod +x "${SCRATCH}/CLAUDE/Plan/00001-demo/acceptance.bash"
printf '00001-demo/acceptance.bash\n' >"${SCRATCH}/CLAUDE/Plan/meta-deploy.list"
out="$("${SCRATCH}/CLAUDE/Plan/meta-deploy.bash" 2>&1)"
check "a failing unit fails the batch and is named" 1 "FAIL  00001-demo-acceptance.bash (exit 3)" "$?" "${out}"
printf '00001-demo\n' >"${SCRATCH}/CLAUDE/Plan/meta-deploy.list"
out="$("${SCRATCH}/CLAUDE/Plan/meta-deploy.bash" 2>&1)"
check "a passing deploy then a failing acceptance is named" 1 "FAIL  00001-demo/acceptance.bash (exit 3)" "$?" "${out}"

# Exit 2 from an acceptance script is COULD NOT ESTABLISH, as an entry or as a plan's acceptance;
# from a playbook or any other script it is a failure (ansible-playbook exits 2 when a host
# failed). Each still fails the batch.
printf '#!/usr/bin/env bash\nexit 2\n' >"${SCRATCH}/CLAUDE/Plan/00001-demo/acceptance.bash"
printf '00001-demo/acceptance.bash\n' >"${SCRATCH}/CLAUDE/Plan/meta-deploy.list"
out="$("${SCRATCH}/CLAUDE/Plan/meta-deploy.bash" 2>&1)"
check "an acceptance script's exit 2 is COULD NOT ESTABLISH" 1 "UNSET 00001-demo-acceptance.bash (exit 2 — COULD NOT ESTABLISH" "$?" "${out}"
check "the closing line counts it" 1 $'\n0 of 1 unit passed; 1 could not establish.' 1 "${out}"
printf '#!/usr/bin/env bash\nexit 2\n' >"${SCRATCH}/CLAUDE/Plan/00001-demo/deploy-stage-2.bash"
chmod +x "${SCRATCH}/CLAUDE/Plan/00001-demo/deploy-stage-2.bash"
printf '00001-demo/deploy-stage-2.bash\n' >"${SCRATCH}/CLAUDE/Plan/meta-deploy.list"
out="$("${SCRATCH}/CLAUDE/Plan/meta-deploy.bash" 2>&1)"
check "a deploy script's exit 2 is a failure" 1 "FAIL  00001-demo-deploy-stage-2.bash (exit 2)" "$?" "${out}"
printf '00001-demo\n' >"${SCRATCH}/CLAUDE/Plan/meta-deploy.list"
out="$("${SCRATCH}/CLAUDE/Plan/meta-deploy.bash" 2>&1)"
check "a plan's acceptance exit 2 is COULD NOT ESTABLISH" 1 "UNSET 00001-demo/acceptance.bash (exit 2 — COULD NOT ESTABLISH" "$?" "${out}"
mkdir -p "${SCRATCH}/playbooks"
printf '#!/usr/bin/env bash\nexit 2\n' >"${SCRATCH}/playbooks/demo.yml"
chmod +x "${SCRATCH}/playbooks/demo.yml"
printf 'playbooks/demo.yml\n' >"${SCRATCH}/CLAUDE/Plan/meta-deploy.list"
out="$("${SCRATCH}/CLAUDE/Plan/meta-deploy.bash" 2>&1)"
check "a playbook's exit 2 is a failure" 1 "FAIL  demo.yml (exit 2)" "$?" "${out}"
# A playbook entry may carry ansible-playbook arguments, --tags above all, so one part of a
# play runs alone; they are listed, passed to the play and named in the summary.
printf '#!/usr/bin/env bash\nprintf "fixture play %%s\\n" "$*"\n' >"${SCRATCH}/playbooks/demo.yml"
run_case "words after a playbook are listed" 0 "demo.yml --tags lightning" $'playbooks/demo.yml --tags lightning\n'
out="$("${SCRATCH}/CLAUDE/Plan/meta-deploy.bash" 2>&1)"
check "words after a playbook are passed to it" 0 "fixture play --tags lightning" "$?" "${out}"
check "a tagged playbook is named with its words" 0 "PASS  demo.yml --tags lightning" 0 "${out}"
# M10: an entry guarded by when-hostvar=<key> runs only where the checkout's host_vars holds that
# key. Elsewhere it is reported as not on this host and the batch still passes; the guard word is
# never passed to the play. A host_vars that cannot be read is refused before anything runs.
GUARDED=$'playbooks/demo.yml --tags a when-hostvar=teamchat_element_teams\nplaybooks/demo.yml --tags b\n'
run_case "--list with no host_vars still validates, the guard not judged here" 0 \
    "(when-hostvar=teamchat_element_teams: cannot tell here)" "${GUARDED}"
out="$("${SCRATCH}/CLAUDE/Plan/meta-deploy.bash" 2>&1)"
status=$?
check "a run with a guard and no host_vars is refused" 1 "cannot read the host_vars" "${status}" "${out}"
ran_any=no
[[ "${out}" == *"fixture play"* ]] && ran_any=yes
check "and nothing ran" "1 no" "" "${status} ${ran_any}" "${out}"
mkdir -p "${SCRATCH}/environment/localhost/host_vars"
printf 'other_key: 1\n' >"${SCRATCH}/environment/localhost/host_vars/localhost.yml"
run_case "--list shows a guard this host lacks" 0 "(when-hostvar=teamchat_element_teams: not on this host)" "${GUARDED}"
out="$("${SCRATCH}/CLAUDE/Plan/meta-deploy.bash" 2>&1)"
status=$?
check "a guarded entry not on this host is skipped and the batch passes" 0 \
    "SKIP  demo.yml --tags a (not on this host: its host_vars has no teamchat_element_teams)" "${status}" "${out}"
check "the closing line counts it apart" 0 $'\n1 of 2 units passed; 1 not on this host.' "${status}" "${out}"
ran_guarded=no
[[ "${out}" == *"fixture play --tags a"* ]] && ran_guarded=yes
check "the guarded play did not run" "0 no" "" "${status} ${ran_guarded}" "${out}"
printf 'teamchat_element_teams:\n  - team: a\n' >"${SCRATCH}/environment/localhost/host_vars/localhost.yml"
out="$("${SCRATCH}/CLAUDE/Plan/meta-deploy.bash" 2>&1)"
status=$?
check "a guarded entry runs where its key is present, without the guard word" 0 \
    $'fixture play --tags a\n' "${status}" "${out}"
check "and passes" 0 "PASS  demo.yml --tags a" "${status}" "${out}"
run_case "an unknown guard word is refused, naming the line" 1 "line 1: unknown guard word when-host=x" \
    $'playbooks/demo.yml when-host=x\n'
mkdir -p "${SCRATCH}/CLAUDE/Plan/00003-triage"
printf '#!/usr/bin/env bash\nexit 0\n' >"${SCRATCH}/CLAUDE/Plan/00003-triage/triage.bash"
chmod +x "${SCRATCH}/CLAUDE/Plan/00003-triage/triage.bash"
printf '00003-triage\n' >"${SCRATCH}/CLAUDE/Plan/meta-deploy.list"
out="$("${SCRATCH}/CLAUDE/Plan/meta-deploy.bash" 2>&1)"
check "a triage-only plan passes with no verdict of its own" 0 "all 1 unit passed." "$?" "${out}"

# The closing line counts each outcome on its own and names only those that occurred (#532).
printf '#!/usr/bin/env bash\nexit 1\n' >"${SCRATCH}/CLAUDE/Plan/00003-triage/deploy.bash"
printf '#!/usr/bin/env bash\nexit 0\n' >"${SCRATCH}/CLAUDE/Plan/00003-triage/acceptance.bash"
chmod +x "${SCRATCH}/CLAUDE/Plan/00003-triage/deploy.bash" "${SCRATCH}/CLAUDE/Plan/00003-triage/acceptance.bash"
printf '00003-triage\n' >"${SCRATCH}/CLAUDE/Plan/meta-deploy.list"
out="$("${SCRATCH}/CLAUDE/Plan/meta-deploy.bash" 2>&1)"
check "a failed deploy and its skipped acceptance are counted apart" 1 $'\n1 of 3 units passed; 1 failed, 1 skipped.' "$?" "${out}"
rm "${SCRATCH}/CLAUDE/Plan/00003-triage/deploy.bash" "${SCRATCH}/CLAUDE/Plan/00003-triage/acceptance.bash"

# summary-counts-nongating-failure-as-pass (#203): a triage that fails does not gate the deploy
# and leaves the exit code 0, but the summary must still name it as failed and count it, never
# close with "all N units passed".
mkdir -p "${SCRATCH}/CLAUDE/Plan/00005-noisy"
printf '#!/usr/bin/env bash\nexit 1\n' >"${SCRATCH}/CLAUDE/Plan/00005-noisy/triage.bash"
printf '#!/usr/bin/env bash\nexit 0\n' >"${SCRATCH}/CLAUDE/Plan/00005-noisy/deploy.bash"
chmod +x "${SCRATCH}/CLAUDE/Plan/00005-noisy/triage.bash" "${SCRATCH}/CLAUDE/Plan/00005-noisy/deploy.bash"
printf '00005-noisy\n' >"${SCRATCH}/CLAUDE/Plan/meta-deploy.list"
out="$("${SCRATCH}/CLAUDE/Plan/meta-deploy.bash" 2>&1)"
status=$?
# The identifier and its documentation, printed with each case so a failure says what to read.
NG_ID="[summary-counts-nongating-failure-as-pass: CLAUDE/QA.md#summary-counts-nongating-failure-as-pass]"
check "a failed non-gating triage keeps the exit code 0 ${NG_ID}" 0 "PASS  00005-noisy/deploy.bash" "${status}" "${out}"
check "a failed non-gating triage is named as failed ${NG_ID}" 0 "FAIL  00005-noisy/triage.bash (before) (exit 1, non-gating" "${status}" "${out}"
check "the closing line counts a non-gating failure ${NG_ID}" 0 \
    $'\n1 of 3 units passed; 2 non-gating triage runs failed.' "${status}" "${out}"
nonGatingClaim="no false all-passed"
[[ "${out}" == *"all 3 units passed."* ]] && nonGatingClaim="claims all passed"
check "the closing line never says all passed over a failed triage ${NG_ID}" "0 no false all-passed" "" "${status} ${nonGatingClaim}" "${out}"

# A meta-deploy entry never prompts the owner (#466; CLAUDE/AgentNotes.md): every unit runs with
# stdin from /dev/null, so a read gets end of input instead of holding the batch, even when
# meta-deploy's own stdin has something to give. Every unit also sees RUN_BASH_HEADLESS=0, so
# run.bash stays in desktop mode under that closed stdin. One unit of each run site reads stdin
# and prints what it got; its capture log is then checked, one row per run site.
mkdir -p "${SCRATCH}/CLAUDE/Plan/00006-asks"
ASKS="${SCRATCH}/CLAUDE/Plan/00006-asks"
cat >"${ASKS}/asks.bash" <<'READER'
#!/usr/bin/env bash
echo "HEADLESS=${RUN_BASH_HEADLESS-unset}"
if IFS= read -r a; then echo "UNIT READ ${a}"; else echo "UNIT GOT EOF"; fi
READER
for reader in "${ASKS}/triage.bash" "${ASKS}/deploy.bash" "${ASKS}/acceptance.bash" "${SCRATCH}/playbooks/asks.yml" "${SCRATCH}/run.bash"; do
    cp "${ASKS}/asks.bash" "${reader}"
done
chmod +x "${ASKS}"/*.bash "${SCRATCH}/playbooks/asks.yml" "${SCRATCH}/run.bash"
printf '00006-asks/asks.bash\nplaybooks/asks.yml\nchanged-plays\n00006-asks\n' >"${SCRATCH}/CLAUDE/Plan/meta-deploy.list"
out="$(printf 'typed\n%.0s' {1..20} | "${SCRATCH}/CLAUDE/Plan/meta-deploy.bash" 2>&1)"
status=$?
captureDir="${out#*capturing each unit to }"
captureDir="${captureDir%%$'\n'*}"
# <run site> <capture log>
while read -r site log; do
    seen="$(cat "${captureDir}/${log}" 2>&1)"
    verdict="stdin closed, desktop mode"
    [[ "${seen}" == *"UNIT GOT EOF"* ]] || verdict="the unit read meta-deploy's stdin or did not run"
    [[ "${seen}" == *"HEADLESS=0"* ]] || verdict="${verdict}; RUN_BASH_HEADLESS is not 0"
    check "a unit's stdin is /dev/null and RUN_BASH_HEADLESS=0: ${site}" "0 stdin closed, desktop mode" "" "${status} ${verdict}" "${seen}"
done <<'SITES'
script-entry 00006-asks-asks.bash.log
playbook-entry asks.yml.log
changed-plays run.bash.log
triage-before 00006-asks-triage-before.log
deploy 00006-asks-deploy.log
triage-after 00006-asks-triage-after.log
acceptance 00006-asks-acceptance.log
SITES

# A unit's steps for the owner (a sign-in, say) are printed after the summary, not buried under
# the units that ran after it: the unit writes them into META_DEPLOY_OWNER_STEPS.
mkdir -p "${SCRATCH}/CLAUDE/Plan/00007-steps"
printf '#!/usr/bin/env bash\necho "OWNER STEP: sign in" >"%s/00007.txt"\n' "\${META_DEPLOY_OWNER_STEPS}" \
    >"${SCRATCH}/CLAUDE/Plan/00007-steps/deploy.bash"
chmod +x "${SCRATCH}/CLAUDE/Plan/00007-steps/deploy.bash"
printf '00007-steps\n00003-triage\n' >"${SCRATCH}/CLAUDE/Plan/meta-deploy.list"
out="$("${SCRATCH}/CLAUDE/Plan/meta-deploy.bash" 2>&1)"
status=$?
stepsAfter="the owner's steps are not after the summary"
[[ "${out##*Summary}" == *"OWNER STEP: sign in"* ]] && stepsAfter="the owner's steps follow the summary"
check "a unit's owner steps are printed after the summary" "0 the owner's steps follow the summary" "" "${status} ${stepsAfter}" "${out}"

# Several units' steps print in file-name order, whatever order the units ran in.
mkdir -p "${SCRATCH}/CLAUDE/Plan/00008-steps"
printf '#!/usr/bin/env bash\necho "OWNER STEP: first" >"%s/00002.txt"\n' "\${META_DEPLOY_OWNER_STEPS}" \
    >"${SCRATCH}/CLAUDE/Plan/00008-steps/deploy.bash"
chmod +x "${SCRATCH}/CLAUDE/Plan/00008-steps/deploy.bash"
printf '00007-steps\n00008-steps\n' >"${SCRATCH}/CLAUDE/Plan/meta-deploy.list"
out="$("${SCRATCH}/CLAUDE/Plan/meta-deploy.bash" 2>&1)"
status=$?
order="the steps are not in file-name order"
[[ "${out##*Summary}" == *"OWNER STEP: first"*"OWNER STEP: sign in"* ]] && order="the steps are in file-name order"
check "owner steps print in file-name order" "0 the steps are in file-name order" "" "${status} ${order}" "${out}"

# --only <entry> (#488): just the named entries run, the rest stay queued; an unknown name is
# refused, naming it and listing the queued entries, before anything runs.
printf '#!/usr/bin/env bash\necho "RAN seven"\n' >"${SCRATCH}/CLAUDE/Plan/00007-steps/deploy.bash"
printf '#!/usr/bin/env bash\necho "RAN eight"\n' >"${SCRATCH}/CLAUDE/Plan/00008-steps/deploy.bash"
printf '00007-steps\n00008-steps\n00003-triage\n' >"${SCRATCH}/CLAUDE/Plan/meta-deploy.list"
out="$("${SCRATCH}/CLAUDE/Plan/meta-deploy.bash" --only 00008-steps 2>&1)"
status=$?
only="ran only the named entry"
[[ "${out}" == *"RAN eight"* && "${out}" != *"RAN seven"* && "${out}" == *"all 1 unit passed."* ]] || only="ran something else"
check "--only runs just the named entry" "0 ran only the named entry" "" "${status} ${only}" "${out}"
out="$("${SCRATCH}/CLAUDE/Plan/meta-deploy.bash" --only 00099-gone 2>&1)"
status=$?
check "--only refuses an unknown entry, naming it" 64 "00099-gone" "${status}" "${out}"
check "--only lists the queued entries when it refuses" 64 "00007-steps" "${status}" "${out}"
queued="$(grep -c . "${SCRATCH}/CLAUDE/Plan/meta-deploy.list")"
check "--only leaves the queue file as it was" 0 "3" 0 "${queued}"

rm -f "${SCRATCH}/CLAUDE/Plan/meta-deploy.list"
out="$("${SCRATCH}/CLAUDE/Plan/meta-deploy.bash" --list 2>&1)"
check "missing list file is fatal" 1 "meta-deploy.list" "$?" "${out}"

: >"${SCRATCH}/CLAUDE/Plan/meta-deploy.list"
out="$("${SCRATCH}/CLAUDE/Plan/meta-deploy.bash" --list 2>&1)"
check "an empty list says nothing to run" 0 "Nothing to run" "$?" "${out}"

# The real queue is valid in either state. An entry present must show the --list summary; an
# empty queue must say it has nothing to run. The state is read with the script's own rule:
# a line that is not blank and not a whole-line comment is an entry.
REAL_LIST="${REPO_ROOT}/CLAUDE/Plan/meta-deploy.list"
if grep -qvE '^[[:space:]]*(#.*)?$' "${REAL_LIST}"; then
    REAL_WANT="--list changed nothing"
else
    REAL_WANT="Nothing to run"
fi
out="$("${REPO_ROOT}/CLAUDE/Plan/meta-deploy.bash" --list 2>&1)"
check "the real list validates" 0 "${REAL_WANT}" "$?" "${out}"

if [[ "${FAILS}" -gt 0 ]]; then
    printf '%d case(s) failed\n' "${FAILS}" >&2
    exit 1
fi
printf 'passed: %d\n' "${PASSED}"
