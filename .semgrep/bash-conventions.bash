#!/bin/bash
# Semgrep test cases for .semgrep/bash-conventions.yml
#
# Annotation convention (semgrep's test annotations): a line tagged with a rule id
# expects a finding on the following line; a line tagged as allowed expects no
# finding on the following line. The annotation must sit immediately above the
# line it refers to. This fixture lives beside the rule file so semgrep can
# pair them (a tests/ subdir crashes semgrep's matcher). It is intentionally
# full of error-hiding patterns; semgrep skips dot-directories in normal scans,
# so qa-patterns.bash never flags this file.
#
# For the same reason the repo's own gates exempt it:
#   1. qa-bash.bash discovery excludes .semgrep/
#   2. qa-patterns.bash passes --exclude '.semgrep'
#
# The hooks daemon's lint_on_edit does NOT exempt it, and cannot be made to:
# both a per-handler options.exclude_paths and the project-wide
# daemon.exclude_paths were tried and neither is honoured (verified, not
# assumed — the inert config was removed rather than left in place claiming an
# effect it does not have). So editing this file prints a wall of shellcheck
# findings every time. The edits still land; it is noise, not a blocked write.
#
# Do NOT "fix" the findings in this file. They ARE the tests.

# --- bash-error-hiding-pipe-echo ---

# ok: bash-error-hiding-pipe-echo
if ! some_cmd; then
    echo "ERROR: some_cmd failed" >&2
    exit 1
fi

# ok: bash-error-hiding-pipe-echo
some_cmd

# ok: bash-error-hiding-pipe-echo
VAR=$(some_cmd)

# ruleid: bash-error-hiding-pipe-echo
some_cmd || echo "WARNING: something failed"

# ruleid: bash-error-hiding-pipe-echo
another_cmd || echo "something went wrong"

# ruleid: bash-error-hiding-pipe-echo
default_var=$(some_cmd || echo "default")

# ruleid: bash-error-hiding-pipe-echo
result=$(load_preference 2>/dev/null || echo "")

# Regression cases for Plan 00075: the old `$CMD || echo $MSG` pattern bound a
# bare command word, so every one of these — the shapes that actually occur —
# went unreported.

# ruleid: bash-error-hiding-pipe-echo
some_cmd with args || echo "command WITH arguments"

# ruleid: bash-error-hiding-pipe-echo, ccy-host-git-unhardened, qa-gate-bare-git
tracked_files=$(git ls-files "$ccy_dir" 2>/dev/null || echo "")

# ruleid: bash-error-hiding-pipe-echo
defaulted=$(some_cmd arg1 arg2 || echo "default")

# A ternary is a value expression, not error hiding.
# ok: bash-error-hiding-pipe-echo
state=$([ -f /etc/hostname ] && echo YES || echo NO)

# ok: bash-error-hiding-pipe-echo
annotated_cmd arg || echo "(none found)"  # FAIL-FAST-OK: user-facing empty-list text, not a failure path

# --- bash-error-hiding-or-true ---

# ruleid: bash-error-hiding-or-true
umount /mnt 2>/dev/null || true

# ruleid: bash-error-hiding-or-true
some_cmd || :

# ruleid: bash-error-hiding-or-true
flush_buffers || true  # a trailing comment does not exempt the line

# The enclosed forms hide the failure just the same: the or-true is not at
# the end of the line, a closing bracket or a semicolon follows it.
# ruleid: bash-error-hiding-or-true
pasted=$(wl-paste --no-newline 2>/dev/null || true)

# ruleid: bash-error-hiding-or-true
for pid in $(pgrep -f worker || true); do kill "$pid"; done

# ruleid: bash-error-hiding-or-true
make_it || true; echo continuing

# ruleid: bash-error-hiding-or-true
count=$(grep -c needle haystack || :)

# A quote, a backtick or a brace can end it too: inside a string handed to another
# shell, a command substitution in backticks, or a `{ ...; }` group.
# ruleid: bash-error-hiding-or-true
ssh_run "systemctl stop unit || true"

# ruleid: bash-error-hiding-or-true
ssh_run 'systemctl stop unit || true'

# ruleid: bash-error-hiding-or-true
listing=`ls /nowhere || true`

# ruleid: bash-error-hiding-or-true
{ flush_buffers || true; }

# ok: bash-error-hiding-or-true
# Explicit branch rather than `|| true`, which hides the failure.

# ok: bash-error-hiding-or-true
if ! umount /mnt 2>/dev/null; then echo "note: already unmounted" >&2; fi

# ok: bash-error-hiding-or-true
count=$(( count + 1 ))

# ok: bash-error-hiding-or-true
root_source=$(findmnt -no SOURCE / 2>/dev/null) || root_source=""

# --- bash-status-after-block ---
#
# The exact shape from Plan 00074's prototype.bash: every legitimate grep
# no-match was reported as "grep failed (exit 0)".
#
# NOTE ON ANNOTATION PLACEMENT: the match begins at the block TERMINATOR, so
# semgrep reports the finding on the `fi`/`done`/`esac` line and the `ruleid`
# comment must sit immediately above THAT line — not above the opening `if`.

if out="$(grep -ai pattern /etc/hostname)"; then
    printf '%s\n' "$out"
# ruleid: bash-status-after-block
fi
rc=$?

for f in a b; do
    process "$f"
# ruleid: bash-status-after-block
done
loop_rc=$?

case "$x" in
    a) ;;
# ruleid: bash-status-after-block
esac
case_rc=$?

if check_thing; then
    :
# ruleid: bash-status-after-block
fi
# a comment between them does not exempt it
commented_rc=$?

# The correct forms: capture the status where it is produced.

if out="$(grep -ai pattern /etc/hostname)"; then
    printf '%s\n' "$out"
# ok: bash-status-after-block
else
    else_rc=$?
    echo "grep failed: $else_rc" >&2
fi

# ok: bash-status-after-block
some_cmd
immediate_rc=$?

# --- bash-capture-discards-status ---
#
# The exact shape that took ccy down during a GitHub outage (CCY 3.36.0):
# a 502 error body arrived on stdout and became "the account name".

# ruleid: bash-capture-discards-status
token_user=$(gh api user --jq .login 2>/dev/null)

# ruleid: bash-capture-discards-status
local mtime=$(stat -c %Y "$file" 2>/dev/null)

# ruleid: bash-capture-discards-status, qa-gate-bare-git
export BRANCH="$(git rev-parse --abbrev-ref HEAD 2>/dev/null)"

# A trailing comment is NOT a justification. The rule's regex once anchored `$`
# straight after the closing paren, so any comment at all evaded it and the
# FAIL-FAST-OK exclusion below was decorative. Caught with a probe, fixed, and
# pinned here so it cannot regress.
# ruleid: bash-capture-discards-status
commented_but_unjustified=$(gh api user --jq .login 2>/dev/null)  # just a note

# ok: bash-capture-discards-status
fallback_var=$(findmnt -no SOURCE / 2>/dev/null) || fallback_var=""

# ok: bash-capture-discards-status
if checked_var=$(gh api user --jq .login 2>/dev/null); then
    echo "$checked_var"
fi

# ok: bash-capture-discards-status
kept_stderr=$(gh api user --jq .login 2>&1)

# A trailing comment is NOT a justification. The rule's regex once anchored `$`
# straight after the closing paren, so any comment at all evaded it and the
# FAIL-FAST-OK exclusion below was decorative. Caught with a probe, fixed, and
# pinned here so it cannot regress.
# ruleid: bash-capture-discards-status
commented_but_unjustified=$(gh api user --jq .login 2>/dev/null)  # just a note

# Only the explicit, greppable annotation grants the exemption.
# ok: bash-capture-discards-status
annotated_var=$(gh api user --jq .login 2>/dev/null)  # FAIL-FAST-OK: absence is the expected case here

# --- bash-test-discards-status ---
#
# The assignment rule above only sees `var=$(...)`. The same defect inside a
# TEST walked past it, which is how the docker-in-lxc sysctl bug survived a
# sweep that was specifically looking for this class. This is that exact line,
# as it was before the fix.
# ruleid: bash-test-discards-status
if [ "$(sysctl -n net.ipv4.ip_forward 2>/dev/null)" != "1" ]; then
    echo "sysctl: net.ipv4.ip_forward is not set to 1"
fi

# The `[[ ]]` form is the same defect.
# ruleid: bash-test-discards-status
if [[ "$(mokutil --sb-state 2>/dev/null)" == *enabled* ]]; then
    echo "secure boot on"
fi

# The legitimate case: an empty result genuinely MEANS absent, and the line says
# so where a reader and a grep will both find it.
# ok: bash-test-discards-status
if [ -z "$(ls -A "$dir"/*.token 2>/dev/null)" ]; then  # FAIL-FAST-OK: no glob match IS "no tokens"
    echo "no tokens"
fi

# Capturing first, then testing the status, is the fix — and must not be flagged.
# ok: bash-test-discards-status
if ! value=$(sysctl -n net.ipv4.ip_forward 2>&1); then
    echo "could not read it: $value"
elif [ "$value" != "1" ]; then
    echo "it is $value, expected 1"
fi

# --- pipe-into-grep-q-under-pipefail ---

# ruleid: pipe-into-grep-q-under-pipefail
printf '%s\n' "${items[@]}" | grep -qxF -- "$item"

# ruleid: pipe-into-grep-q-under-pipefail
some_cmd | grep -E -q 'needle'

# ruleid: pipe-into-grep-q-under-pipefail
some_cmd | grep --quiet 'needle'

# ruleid: pipe-into-grep-q-under-pipefail
some_cmd | grep -q 'needle'  # FAIL-FAST-OK:

# ok: pipe-into-grep-q-under-pipefail
some_cmd | grep -E 'needle'

# ok: pipe-into-grep-q-under-pipefail
grep -qxF -- "$item" <<<"$(printf '%s\n' "${items[@]}")"

# ok: pipe-into-grep-q-under-pipefail
some_cmd || grep -q 'needle' file

# ok: pipe-into-grep-q-under-pipefail
some_cmd | grep -q 'needle'  # FAIL-FAST-OK: a one-line producer cannot be killed

# --- probe-error-reads-as-no ---

# ruleid: probe-error-reads-as-no
yes_no() { if "$@"; then echo yes; else echo no; fi; }

# ruleid: probe-error-reads-as-no
has() { if grep -q -F -- "$1" "$work/out"; then echo yes; else echo no; fi; }

# ruleid: probe-error-reads-as-no
check "absent" "no" "$(if grep -qE 'needle' "$file"; then echo yes; else echo no; fi)"

case "$mode" in
    # ruleid: probe-error-reads-as-no
    query) if grep -qFx -- "$rule" "$file"; then echo yes; else echo no; exit 1; fi ;;
esac

# ruleid: probe-error-reads-as-no
says() { if grep -qF -- "$1" <<<"$2"; then echo yes; else echo no; fi; }

# ok: probe-error-reads-as-no
yes_no() {
    local rc=0
    "$@" || rc=$?
    case "$rc" in
        0) echo yes ;;
        1) echo no ;;
        *) echo "error: exit $rc from $1" ;;
    esac
}

# ok: probe-error-reads-as-no
exists() { if [ -e "$1" ]; then echo yes; else echo no; fi; }

# ok: probe-error-reads-as-no
has() { if [[ "$2" == *"$1"* ]]; then echo yes; else echo no; fi; }

# ok: probe-error-reads-as-no
# if grep -q x f; then echo yes; else echo no; fi

# --- ccy-container-default-pids-limit ---

# ruleid: ccy-container-default-pids-limit
podman run -it --rm --name "$NAME" --label ccy=true "$IMAGE" claude

# ruleid: ccy-container-default-pids-limit
CLAUDE_CODE_OAUTH_TOKEN="$T" ccy_agent_container run $DOCKER_FLAGS --rm \
    --name "$CONTAINER_NAME" \
    --label ccy=true \
    "$IMAGE_NAME" \
    "${CCY_AGENT_CMD[@]}" || container_rc=$?

# ruleid: ccy-container-default-pids-limit
"$CONTAINER_ENGINE" run -d "$IMAGE"

# ruleid: ccy-container-default-pids-limit
${ENGINE} create "$IMAGE"

# ruleid: ccy-container-default-pids-limit
exec docker container run -it \
    "$IMAGE"

# ruleid: ccy-container-default-pids-limit
if claude_help=$(container_cmd run --rm --entrypoint claude "$IMAGE" --help 2>&1); then :; fi

# ruleid: ccy-container-default-pids-limit
if ! container_cmd run \
    --name "$temp_name" \
    --entrypoint sh "$IMAGE" -c 'npm install -g x'; then :; fi

# ruleid: ccy-container-default-pids-limit
GH_TOKEN="$gh_token" container_cmd run -it --rm \
    --entrypoint claude "$IMAGE" setup-token 2>&1 | tee "$out"

# ruleid: ccy-container-default-pids-limit
probe="$(container_cmd run --rm --entrypoint claude "$1" --version 2>&1)"

# ruleid: ccy-container-default-pids-limit
echo hi && podman run -i "$IMAGE"

# ruleid: ccy-container-default-pids-limit
podman run -it "$IMAGE"; podman run "${CCY_LIMIT_ARGS[@]}" x

# ruleid: ccy-container-default-pids-limit
podman run -it "$IMAGE" && podman run "${CCY_LIMIT_ARGS[@]}" x

# ruleid: ccy-container-default-pids-limit
podman run -it "$IMAGE"  # TODO add "${CCY_LIMIT_ARGS[@]}"

# ruleid: ccy-container-default-pids-limit
podman run -it --pids-limit -1 "$IMAGE"

# ruleid: ccy-container-default-pids-limit
podman run -it --pids-limit max "$IMAGE"

# A pids limit alone, as every run passed before the memory caps and the slice.
# ruleid: ccy-container-default-pids-limit
CLAUDE_CODE_OAUTH_TOKEN="$T" ccy_agent_container run $DOCKER_FLAGS --rm --pids-limit "$CCY_PIDS_LIMIT" \
    --name "$CONTAINER_NAME" \
    "$IMAGE_NAME" || container_rc=$?

# ruleid: ccy-container-default-pids-limit
podman run -it --rm \
    --pids-limit=16384 "$IMAGE"

# ruleid: ccy-container-default-pids-limit
if claude_help=$(container_cmd run --rm --pids-limit "$CCY_PIDS_LIMIT" --entrypoint claude "$IMAGE" --help 2>&1); then :; fi

# ruleid: ccy-container-default-pids-limit
podman run -d --pids-limit 4096 "$IMAGE"

# A memory cap without the slice and the pids limit.
# ruleid: ccy-container-default-pids-limit
podman run -d --pids-limit 4096 --memory 8g --memory-reservation 6g "$IMAGE"

# The set unquoted, or only its first word, is not the set.
# ruleid: ccy-container-default-pids-limit
podman run -d ${CCY_LIMIT_ARGS[@]} "$IMAGE"

# ruleid: ccy-container-default-pids-limit
podman run -d "$CCY_LIMIT_ARGS" "$IMAGE"

# ok: ccy-container-default-pids-limit
CLAUDE_CODE_OAUTH_TOKEN="$T" ccy_agent_container run $DOCKER_FLAGS --rm "${CCY_LIMIT_ARGS[@]}" \
    --name "$CONTAINER_NAME" \
    "$IMAGE_NAME" || container_rc=$?

# ok: ccy-container-default-pids-limit
podman run -it --rm \
    "${CCY_LIMIT_ARGS[@]}" "$IMAGE"

# ok: ccy-container-default-pids-limit
if claude_help=$(container_cmd run --rm "${CCY_LIMIT_ARGS[@]}" --entrypoint claude "$IMAGE" --help 2>&1); then :; fi

# ok: ccy-container-default-pids-limit
GH_TOKEN="$gh_token" container_cmd run -it --rm "${CCY_LIMIT_ARGS[@]}" \
    --entrypoint claude "$IMAGE" setup-token 2>&1 | tee "$out"

# ok: ccy-container-default-pids-limit
probe="$(container_cmd run --rm "${CCY_LIMIT_ARGS[@]}" --entrypoint claude "$1" --version 2>&1)"

# ok: ccy-container-default-pids-limit
podman ps --filter label=ccy=true --format '{{.Names}}'

# ok: ccy-container-default-pids-limit
podman-compose ps

# ok: ccy-container-default-pids-limit
echo "podman run --rm --network $NET alpine wget -q -O- http://example.com"

# ok: ccy-container-default-pids-limit
echo "Running: $CONTAINER_ENGINE run --rm --entrypoint claude \"$IMAGE\" setup-token"

# ok: ccy-container-default-pids-limit
if ! pgrep -f "${CONTAINER_ENGINE} run.*--name[= ]${name}$" >/dev/null; then :; fi

# ok: ccy-container-default-pids-limit
# a comment that says (podman run x) is not a run

# --- ccy-unattended-refusal-status ---

refusal_fallthrough() {
    case "$rc" in
    3)
        # ruleid: ccy-unattended-refusal-status
        ccy_launch_unattended || return 3
        print_error "Nobody is here to choose another token, so ccy stops."
        ;;
    esac
    exit 1
}

refusal_in_if() {
    # ruleid: ccy-unattended-refusal-status
    if ccy_launch_unattended; then
        print_error "nobody to ask"
        exit 1
    fi
}

refusal_nested_if() {
    # ruleid: ccy-unattended-refusal-status
    if ccy_launch_unattended; then
        if [ -n "${CCY_RESTART_RELAUNCH_SESSION:-}" ]; then
            print_error "a restart"
        fi
        exit "$CCY_EXIT_TOKEN_USED_UP"
    fi
}

refusal_bare_exit() {
    # ruleid: ccy-unattended-refusal-status
    if ccy_launch_unattended; then
        exit
    fi
}

refusal_negated() {
    # ruleid: ccy-unattended-refusal-status
    if ! ccy_launch_unattended; then
        return 3
    fi
    exit 1
}

# ruleid: ccy-unattended-refusal-status
ccy_launch_unattended && exit 1

# ruleid: ccy-unattended-refusal-status
if ccy_nobody_to_ask; then
    # ruleid: ccy-unattended-refusal-status
    ccy_prompt_refuse token-select "Launch with --token NAME."
    exit 1
fi

relabel_refusal() {
    # ruleid: ccy-unattended-refusal-status
    if ccy_nobody_to_ask; then
        print_error "no terminal to ask on"
        return 1
    fi
}

# ruleid: ccy-unattended-refusal-status
if [ -n "$CCY_RESTART_RELAUNCH_SESSION" ] \
    && ! keys_unattended "$file"; then
    print_error "a key needs a passphrase"
    exit 1
fi

restart_refusal() {
    if ! budget_take "$history"; then
        # ruleid: ccy-unattended-refusal-status
        ccy_restart_refuse "$session_id" "its restart budget is spent (see above)."
        exit 1
    fi
}

# ok: ccy-unattended-refusal-status
if ccy_nobody_to_ask; then
    ccy_prompt_refuse token-select "Launch with --token NAME."
    ccy_unattended_stop token-select "nobody could choose a token"
fi

# ok: ccy-unattended-refusal-status
if [ -n "${CCY_RESTART_RELAUNCH_SESSION:-}" ]; then
    ccy_unattended_stop token-expired "the token has expired" "$CCY_RESTART_RELAUNCH_SESSION"
fi

refusal_named() {
    # ok: ccy-unattended-refusal-status
    if ccy_launch_unattended; then
        print_error "Nobody is here to choose another token, so ccy stops."
        ccy_unattended_stop token-used-up "the token has no usage left"
    fi
    return 3
}

safe_answer() {
    # ok: ccy-unattended-refusal-status
    if ccy_launch_unattended; then
        echo "Nobody to ask: taking the default."
        choice=Y
    else
        read -rp "Continue? " choice
    fi
    [ "$choice" = Y ] || exit 1
}

# ok: ccy-unattended-refusal-status
if [ -n "$CCY_RESTART_RELAUNCH_SESSION" ]; then
    exec {fd}<&0 </dev/null
fi

ccy_unattended_stop_like() {
    # ok: ccy-unattended-refusal-status
    [ -z "${3:-}" ] || ccy_restart_refuse "$3" "$2"
    exit "$CCY_EXIT_UNATTENDED_STOP"
}

# ok: ccy-unattended-refusal-status
ccy_launch_unattended && exit "$CCY_EXIT_UNATTENDED_STOP"

# --- bash-self-erasing-clipboard ---

# ruleid: bash-self-erasing-clipboard
printf '%s' "$pw" | wl-copy --paste-once

# ruleid: bash-self-erasing-clipboard
printf '%s' "$pw" | wl-copy -o

# ruleid: bash-self-erasing-clipboard
printf '%s' "$pw" | xclip -selection clipboard -loops 1

# ruleid: bash-self-erasing-clipboard
echo "The password is on the clipboard for one paste." >&2

# ruleid: bash-self-erasing-clipboard
check "served once" "yes" "$(logged 'wl-copy --paste-once')"

# ruleid: bash-self-erasing-clipboard
# after that it is gone from the clipboard

# ok: bash-self-erasing-clipboard
printf '%s' "$pw" | wl-copy

# ok: bash-self-erasing-clipboard
wl-copy --clear

# ok: bash-self-erasing-clipboard
wl-copy --type text/plain < "$file" && curl -o out "$url"

# ok: bash-self-erasing-clipboard
echo "The transcript is typed in one paste at stop." >&2

# --- bash-test-time-window ---

# The ccy-teams launch-start assertion as it was: a recorded time bounded by a
# read of the clock taken after it.
# ruleid: bash-test-time-window
check "launch start" "yes" "$([ -n "$since_ms" ] && [ "$since_ms" -ge "$before_ms" ] && [ "$since_ms" -le "$(date +%s%3N)" ] && echo yes || echo no)"

# The `[[ ]]` form and the seconds clock are the same defect.
# ruleid: bash-test-time-window
if [[ "$recorded" -lt "$(date +%s)" ]]; then echo ok; fi

# The exact value the code under test was given is what to assert.
# ok: bash-test-time-window
[ "$since_ms" -eq 1762000000123 ]

# A bound on how long something took is about elapsed time, not a window.
# ok: bash-test-time-window
[ $(($(date +%s) - started)) -lt 10 ]

# A bound on the real clock that is the point of the test says so.
# ok: bash-test-time-window
[ "$stamp" -le "$(date +%s)" ]  # FAIL-FAST-OK: the stamp is the system clock's own

# --- bash-test-scratch-inside-checkout ---

# The compose-restore suite as it was: a scratch tree inside the checkout and
# nothing stopping git from walking up into it.
# ruleid: bash-test-scratch-inside-checkout
WORK="$(mktemp -d "$REPO_ROOT/untracked/scratch/compose-test.XXXXXX")"
PROJECT="$WORK/project-a"
mkdir -p "$PROJECT"
cd "$PROJECT" || exit 99

# The braced spelling and an unquoted assignment are the same defect.
# ruleid: bash-test-scratch-inside-checkout
SCRATCH=$(mktemp -d "${REPO_ROOT}/untracked/scratch/registry-test.XXXXXX")
trap 'rm -rf "$SCRATCH"' EXIT
mkdir -p "$SCRATCH/home"
mkdir -p "$SCRATCH/bin"

# The fix: the ceiling goes straight after the directory is made.
# ok: bash-test-scratch-inside-checkout
SCRATCH="$(mktemp -d "$REPO_ROOT/untracked/scratch/menus-test.XXXXXX")"
export GIT_CEILING_DIRECTORIES="$REPO_ROOT/untracked"

# Two lines later is still "straight after".
# ok: bash-test-scratch-inside-checkout
work=$(mktemp -d "$REPO_ROOT/untracked/scratch/askpass-test.XXXXXX")
trap 'rm -rf "$work"' EXIT
export GIT_CEILING_DIRECTORIES="$REPO_ROOT/untracked"

# The shared helper makes the directory in the checkout too (issue #787), so it needs the ceiling.
# ruleid: bash-test-scratch-inside-checkout
SCRATCH="$(suite_work_make "$REPO_ROOT" registry-test)" || exit 1
trap 'rm -rf "$SCRATCH"' EXIT
mkdir -p "$SCRATCH/home"
mkdir -p "$SCRATCH/bin"

# ok: bash-test-scratch-inside-checkout
SCRATCH="$(suite_work_make "$REPO_ROOT" registry-test)" || exit 1
export GIT_CEILING_DIRECTORIES="$REPO_ROOT/untracked"

# A directory outside the checkout has no enclosing repository to read.
# ok: bash-test-scratch-inside-checkout
SCRATCH="$(mktemp -d)"

# A suite that needs the checkout's own configuration says so.
# ok: bash-test-scratch-inside-checkout
SCRATCH="$(mktemp -d "$REPO_ROOT/untracked/scratch/x.XXXXXX")"  # FAIL-FAST-OK: the case reads the checkout's remote on purpose

# A comment that quotes the call is not the call.
# ok: bash-test-scratch-inside-checkout
# the suite used to run: mktemp -d "$REPO_ROOT/untracked/scratch/y.XXXXXX"

# ── bash-loop-redirect-unchecked (fedora-desktop#293) ──────────────────────────────────

# The defect: an unreadable rule file read as an empty one.
while IFS= read -r line; do
    allowed+=("$line")
# ruleid: bash-loop-redirect-unchecked
done < "$allowed_file"

# No space, and a status check that checks the last body command instead.
while IFS= read -r stamp; do
    kept+=("$stamp")
# ruleid: bash-loop-redirect-unchecked
done <"$file" || return 1

# A literal path is opened the same way.
while read -r a b; do
    echo "$a $b"
# ruleid: bash-loop-redirect-unchecked
done < /etc/hosts

# The fix: the file opened on its own descriptor, the open checked.
exec {fd}<"$allowed_file" || return 1
while IFS= read -r -u "$fd" line; do
    allowed+=("$line")
# ok: bash-loop-redirect-unchecked
done
exec {fd}<&-

# A here-string has nothing to open.
while IFS= read -r line; do
    echo "$line"
# ok: bash-loop-redirect-unchecked
done <<<"$text"

# A process substitution is another defect's (bash-loop-procsub-unchecked, whose fix is here).
while IFS= read -r -d '' line; do
    echo "$line"
# ok: bash-loop-redirect-unchecked
done < <(find "$dir" -print0)
wait "$!"

# A comment that quotes the form is not the form.
# ok: bash-loop-redirect-unchecked
# the loop used to end: done < "$file"

# ── bash-loop-procsub-unchecked (fedora-desktop#295) ───────────────────────────────────

# The defect: a scan that could not run read as a clean scan.
while IFS= read -r field; do
    found+=("$field")
# ruleid: bash-loop-procsub-unchecked
done < <(printf '%s' "$text" | scan_for_private "$list")

# No space, and a status check that checks the loop instead of the producer.
while read -r name; do
    echo "$name"
# ruleid: bash-loop-procsub-unchecked
done< <(list_networks) || return 1

# mapfile, readarray and a lone read lose the producer's status the same way.
# ruleid: bash-loop-procsub-unchecked
mapfile -t keys < <(discover_keys)
# ruleid: bash-loop-procsub-unchecked
readarray -d '' -t args < <(canonical_args "$@")
# ruleid: bash-loop-procsub-unchecked
read -r width height < <(identify_size "$file")

# fedora-desktop#321/#322: a line-based reader's status collected with `wait "$!"`. bash can
# reap the substitution before the wait, which then fails falsely under load ("pid N is not a
# child of this shell"). The ccy launcher's GPU device flags failed a CI run this way.
# ruleid: bash-loop-procsub-unchecked
mapfile -t GPU_DEVICE_FLAGS < <(gpu_device_flags "$GPU_DEVICE_DIR")
wait "$!" || { print_error "Could not work out the GPU device flags."; exit 1; }
# ruleid: bash-loop-procsub-unchecked
mapfile -t keys < <(discover_keys)
# A comment between the reader and its wait changes nothing.
wait $!
while IFS= read -r net; do
    nets+=("$net")
# ruleid: bash-loop-procsub-unchecked
done < <(container_cmd network ls --format "{{.Name}}")
wait "$!" || { echo "could not list the networks" >&2; return 1; }
# ruleid: bash-loop-procsub-unchecked
mapfile -t keys < <(discover_keys)
if ! wait "$!"; then
    echo "discover_keys failed" >&2
fi
# A `-z` that is part of a word is not a NUL marker.
# ruleid: bash-loop-procsub-unchecked
mapfile -t names < <(list -zone)
wait "$!"

# A wait that is not the next command collects nothing for this reader.
# ruleid: bash-loop-procsub-unchecked
mapfile -t keys < <(discover_keys)
echo "found ${#keys[@]}"
wait "$!"

# The fix: the producer's output captured first (bash always waits for a command
# substitution), its status checked, then read.
fields=$(printf '%s' "$text" | scan_for_private "$list") || return 1
while IFS= read -r field; do
    [ -n "$field" ] || continue
    found+=("$field")
# ok: bash-loop-procsub-unchecked
done <<<"$fields"
GPU_DEVICE_TEXT=$(gpu_device_flags "$GPU_DEVICE_DIR") || { print_error "no GPU flags"; exit 1; }
# An empty capture gives an empty array here, where mapfile <<< would give one "" element.
# ok: bash-loop-procsub-unchecked
! IFS=$'\n' read -r -d '' -a GPU_DEVICE_FLAGS <<<"$GPU_DEVICE_TEXT"
keys_text=$(discover_keys) || return 1
keys=()
# ok: bash-loop-procsub-unchecked
[ -z "$keys_text" ] || mapfile -t keys <<<"$keys_text"

# NUL-separated output cannot be captured (a variable cannot hold a NUL), so it keeps the
# process substitution with its status collected on the next command.
while IFS= read -r -d '' path; do
    paths+=("$path")
# ok: bash-loop-procsub-unchecked
done < <(find "$dir" -type f -print0)
wait "$!" || { echo "find failed in $dir" >&2; return 1; }
# ok: bash-loop-procsub-unchecked
done < <(find "$dir" -type f \
    -name '*.yml' -print0)
wait "$!"
# ok: bash-loop-procsub-unchecked
done < <(git -C "$root" ls-files --others -z)
# A comment between the reader and its wait changes nothing.
wait "$!" || exit 1
# ok: bash-loop-procsub-unchecked
mapfile -d '' -t args < <(canonical_args "$@")
if ! wait "$!"; then
    echo "canonical_args failed" >&2
fi
# ok: bash-loop-procsub-unchecked
mapfile -d '' -t args < <(build_args "$a" \
    "$b")
wait "$!" || builder_rc=$?
# Even NUL output needs its wait: without one the producer's failure is lost.
# ruleid: bash-loop-procsub-unchecked
mapfile -d '' -t args < <(canonical_args "$@")
echo "${#args[@]}"

# An output process substitution has no producer whose status is lost to a reader.
# ok: bash-loop-procsub-unchecked
exec > >(tee "$log") 2>&1

# A comment that quotes the form is not the form.
# ok: bash-loop-procsub-unchecked
# the loop used to end: done < <(list_things)

# --- plan-ansible-adhoc-stdout-parsed ---
# plan_ansible_adhoc runs ansible -v, whose stdout starts with its config file line.
# ruleid: plan-ansible-adhoc-stdout-parsed
plan_ansible_adhoc localhost -m ansible.builtin.debug -a "$args" | jq -r '.plays[0]'
# ruleid: plan-ansible-adhoc-stdout-parsed
ANSIBLE_STDOUT_CALLBACK=json plan_ansible_adhoc localhost -m ansible.builtin.debug -a "$args" |
    jq -r '.plays[0]'
# ruleid: plan-ansible-adhoc-stdout-parsed
msg="$(plan_ansible_adhoc localhost -m ansible.builtin.debug -a "$args")"
# Run for its effect, its status checked, it is not read.
# ok: plan-ansible-adhoc-stdout-parsed
plan_ansible_adhoc localhost -m ansible.builtin.copy -a "$args" || return 1
# ok: plan-ansible-adhoc-stdout-parsed
plan_ansible_adhoc localhost -m ansible.builtin.copy -a "$args" 2>&1 | tee "$log"

# --- ccy-host-applies-checkout-config ---
fixture_mounts() {
    local mounts_file
    # ruleid: ccy-host-applies-checkout-config, ccy-host-checkout-path-by-name
    mounts_file=".claude/ccy/mounts"
    mapfile -t lines <"$mounts_file"
    # ok: ccy-host-applies-checkout-config
    # a comment naming .claude/ccy/mounts is not code
    # ok: ccy-host-applies-checkout-config
    PROJECT_MOUNTS=$(ccy-teams internal project-mounts)
}

fixture_last_launch() {
    # ruleid: ccy-host-applies-checkout-config, ccy-host-checkout-path-by-name
    cat >.claude/ccy/.last-launch.conf <<<"LAST_NETWORK=\"x\""
    # ruleid: ccy-host-applies-checkout-config
    local config_file="$1/.last-launch.conf"
    # ok: ccy-host-applies-checkout-config
    echo "  ✗ .claude/ccy/.last-launch.conf  (contains token names)" >&2
    # ok: ccy-host-applies-checkout-config
    printf '%s\n' "$_name" >"$HOME/.claude/.last-launch.conf"
    # ok: ccy-host-applies-checkout-config
    saved=$("$SCRIPT_DIR/claude-yolo" --read-launch-config "$PWD" "$mode")
}

fixture_here_string_is_no_heredoc() {
    while [ "$#" -gt 0 ]; do
        read -r first <<<done
        # ruleid: ccy-host-checkout-path-by-name
        rm -rf .claude/ccy/sessions
        shift
    done
    echo "$first"
}

# ruleid: ccy-host-applies-checkout-config
fixture_compose_unpinned() {
    while true; do
        # ruleid: ccy-compose-files-unpinned
        if "$@" up -d; then
            return 0
        fi
    done
}

# ruleid: ccy-host-applies-checkout-config
fixture_compose_variable() {
    echo "Run '$compose_cmd up -d' when ready"
    # ruleid: ccy-compose-files-unpinned
    $compose_cmd up -d
}

# ruleid: ccy-host-applies-checkout-config
fixture_compose_podman_subcommand() {
    # ruleid: ccy-compose-files-unpinned
    podman compose up -d
}

# ruleid: ccy-host-applies-checkout-config
fixture_compose_options_before_verb() {
    # ruleid: ccy-compose-files-unpinned
    docker compose -f compose.yaml --project-name proj up -d
}

# ok: ccy-host-applies-checkout-config
fixture_compose_pinned() {
    local restore_start=false
    ccy-teams internal checkout-pin compose "$restore_start" || return 1
    # ruleid: ccy-compose-files-unpinned
    if "$@" up -d; then
        return 0
    fi
}

# ok: ccy-host-applies-checkout-config
fixture_compose_words() {
    echo "Run '$compose_cmd up -d' manually when ready"
    printf '%s\n' "Then run: podman-compose up -d"
    ccy_compose_up podman-compose podman-compose
    podman-compose ps -q
    podman compose -f compose.yaml ps
}

# --- ccy-host-git-unhardened ---
fixture_git_unhardened() {
    local tracked
    # ruleid: ccy-host-git-unhardened, qa-gate-bare-git
    if ! tracked=$(git ls-files "$ccy_dir" 2>&1); then
        return 1
    fi
    # ruleid: ccy-host-git-unhardened, qa-gate-bare-git
    if git check-ignore -q "$file"; then
        return 0
    fi
    # ruleid: ccy-host-git-unhardened, qa-gate-bare-git
    git -c core.fsmonitor=false status --porcelain
    # ruleid: ccy-host-git-unhardened, qa-gate-bare-git
    tracked=$(git -c core.fsmonitor=false -c core.hooksPath=/dev/null ls-files "$ccy_dir" 2>&1)
    # ruleid: ccy-host-git-unhardened
    tracked=$(git --git-dir="$PWD/.git/." -c core.fsmonitor=false -c core.hooksPath=/dev/null ls-files "$ccy_dir" 2>&1)
    # ruleid: ccy-host-git-unhardened
    tracked=$(git --git-dir="$PWD/.git/." --work-tree="$PWD" -c core.fsmonitor=false -c core.hooksPath=/dev/null ls-files "$ccy_dir" 2>&1)
    # ok: ccy-host-git-unhardened
    tracked=$(GIT_COMMON_DIR="$PWD/.git/." git --git-dir="$PWD/.git/." --work-tree="$PWD" -c core.fsmonitor=false -c core.hooksPath=/dev/null ls-files "$ccy_dir" 2>&1)
    # ruleid: ccy-host-git-unhardened
    GIT_DIR="$repo/.git" GIT_WORK_TREE="$repo" git -c core.fsmonitor=false -c core.hooksPath=/dev/null -C "$repo" ls-files -z
    # ok: ccy-host-git-unhardened
    GIT_DIR="$repo/.git" GIT_COMMON_DIR="$repo/.git/." GIT_WORK_TREE="$repo" git -c core.fsmonitor=false -c core.hooksPath=/dev/null -C "$repo" ls-files -z
    # ruleid: ccy-host-git-unhardened, qa-gate-bare-git
    LANG=C git status --porcelain
    # ok: ccy-host-git-unhardened
    url=$(git -C "$repo_path" config --get remote.origin.url 2>&1)
    # ok: ccy-host-git-unhardened
    if probe=$(LC_ALL=C git -C "$project" rev-parse --git-dir 2>&1); then
        first=$(git -C "$repo_path" remote 2>&1)
    fi
    # ok: ccy-host-git-unhardened
    print_error "Not in a git repository root directory (git status will not work)"
    # ok: ccy-host-git-unhardened
    local filter_cmd="git filter-repo --invert-paths"
    # ok: ccy-host-git-unhardened
    echo "  The agent is mounted; git inside signs with every key it holds."
}

# --- tmux-command-word-unescaped ---
fixture_tmux_command_word() {
    # ruleid: tmux-command-word-unescaped
    tmux -L "$CCY_TMUX_SOCKET" "$@"
    # ruleid: tmux-command-word-unescaped
    exec tmux -L "$CCY_TMUX_SOCKET" attach-session -t "=$name"
    # ruleid: tmux-command-word-unescaped
    systemd-run --user --scope --unit "ccy-tmux-$$" -- env -u CCY_PIDS_LIMIT tmux -L "$CCY_TMUX_SOCKET" \
        new-session -d -s "$name" -c "$dir" -- bash -c "$trampoline" ccy-tmux "$launcher" "$@" \; \
        set-hook -g client-attached "$(ccy_tmux_single_attach_hook)"
    # ruleid: tmux-command-word-unescaped
    tmux display-message -p -t "$TMUX_PANE" '#S'
    # ruleid: tmux-command-word-unescaped
    if out=$(tmux -S "$sock" send-keys -t "=${name}:" -l "${text}"); then
        :
    fi
    # ok: tmux-command-word-unescaped
    systemd-run --user --scope --unit "ccy-tmux-$$" -- env -u CCY_PIDS_LIMIT tmux -L "$CCY_TMUX_SOCKET" \
        new-session -d -s "${name/%;/\\;}" -c "${dir/%;/\\;}" -- bash -c "${trampoline/%;/\\;}" ccy-tmux "${launcher/%;/\\;}" "${@/%;/\\;}" \; \
        set-hook -g client-attached "${hook/%;/\\;}"
    # ok: tmux-command-word-unescaped
    tmux -L "$CCY_TMUX_SOCKET" "${@/%;/\\;}"
    # ok: tmux-command-word-unescaped
    exec tmux -L "$CCY_TMUX_SOCKET" attach-session -t "=${name/%;/\\;}"
    # ok: tmux-command-word-unescaped
    tmux display-message -p -t "${TMUX_PANE/%;/\\;}" "#{?#{==:#{pane_pid},$$},#S,}"
    for key in "$@"; do
        # ruleid: tmux-command-word-unescaped
        if [ "${key#t:}" != "$key" ]; then tmux -S "$sock" send-keys -t p -l -- "${key#t:}"; fi
    done
    # ok: tmux-command-word-unescaped
    tmux -L "$CCY_TMUX_SOCKET" kill-server # tmux -t "$x"
    # ok: tmux-command-word-unescaped
    printf "if-shell 'test \$(tmux -L %s list-clients -t =#{q:session_name} | wc -l) -gt 1'" "$socket"
    # ok: tmux-command-word-unescaped
    echo "tmux session '$name': F12 then Detach leaves it running." >&2
    # ok: tmux-command-word-unescaped
    ccy_tmux attach-session -t "=$name"
}

# --- ccy-host-checkout-path-by-name ---
fixture_checkout_path_by_name() {
    # ruleid: ccy-host-checkout-path-by-name
    rm -rf .claude/ccy/sessions
    # ruleid: ccy-host-checkout-path-by-name
    session_count=$(find .claude/ccy/sessions -mindepth 1 -maxdepth 1 -type d | wc -l)
    # ruleid: ccy-host-checkout-path-by-name
    [ -f ".claude/ccy/config.json" ] && rm -f .claude/ccy/config.json
    # ruleid: ccy-host-checkout-path-by-name
    local allowed_file=".claude/ccy/allowed-hostnames"
    # ruleid: ccy-host-checkout-path-by-name
    local state_dir="$PWD/.claude"
    # ruleid: ccy-host-checkout-path-by-name
    ccy_lifecycle_check_supervisor "${PWD}/.claude/ccy/claude-supervise.py"
    # ruleid: ccy-host-checkout-path-by-name
    custom_dockerfile "$CCY_LAUNCHER_PATH" ".claude/ccy" "ccy"
    # ruleid: ccy-host-checkout-path-by-name
    n=${#list[@]}; cp "$template" "$dir/.claude/ccy/Dockerfile"
    # ruleid: ccy-host-checkout-path-by-name
    printf '%s\n' "$line" >".claude/ccy/allowed-hostnames"
    # ruleid: ccy-host-checkout-path-by-name
    done | awk -v root="$PWD/" '{ print }'
    # ok: ccy-host-checkout-path-by-name
    "$SCRIPT_DIR/claude-yolo" --checkout-file "$PWD" remove-tree .claude/ccy/sessions
    # ok: ccy-host-checkout-path-by-name
    "$SCRIPT_DIR/claude-yolo" --checkout-files "$PWD" gitignore
    # ok: ccy-host-checkout-path-by-name
    if [ -d ".claude/ccy/sessions" ] && [ -z "$x" ]; then :; fi
    # ok: ccy-host-checkout-path-by-name
    if [[ ! -f .claude/ccy/Dockerfile ]] || [ -L "$PWD/.claude" ]; then :; fi
    # ok: ccy-host-checkout-path-by-name
    [[ "$path" == *"/.claude/ccy" ]] && :
    # ok: ccy-host-checkout-path-by-name
    GIT_COMMON_DIR="$PWD/.git/." git --git-dir="$PWD/.git/." --work-tree="$PWD" -c core.fsmonitor=false -c core.hooksPath=/dev/null ls-files .claude/ccy
    # ok: ccy-host-checkout-path-by-name
    echo "  Kept .claude/ccy/ — $rmdir_result" >&2
    # ok: ccy-host-checkout-path-by-name
    rmdir_result=x && echo "✓ Removed .claude/ccy/config.json"
    # ok: ccy-host-checkout-path-by-name
    printf '%s\n' "" "This project has CCY disabled via:" \
        "  .claude/ccy/allowed-hostnames  (contains 'never')" >&2
    # ok: ccy-host-checkout-path-by-name
    printf '%s/.claude/ccy/projects/-workspace\n' "$dir"
    # ok: ccy-host-checkout-path-by-name
    printf 'no supervisor (%s; see above).\n' "$PWD/.claude/ccy/claude-supervise.py" >&2
    # ruleid: ccy-host-checkout-path-by-name
    printf '%s\n' never | tee -a "$PWD/.claude/ccy/allowed-hostnames"
    # ok: ccy-host-checkout-path-by-name
    exec "$script_path" "Read .claude/ccy/Dockerfile - it has instructions for you."
    # ok: ccy-host-checkout-path-by-name
    wrapper="python3 /workspace/.claude/ccy/claude-supervise.py --arm --"
    # ok: ccy-host-checkout-path-by-name
    mounts+=(-v "$copy:/workspace/.claude/ccy/ccy.env.local:ro")
    # ok: ccy-host-checkout-path-by-name
    approve="ccy-teams approve mounts $PWD"
    # ruleid: ccy-host-checkout-path-by-name
    echo "${dir}/.claude/ccy"
    # ruleid: ccy-host-checkout-path-by-name
    printf '%s\n' "${arg_path}/.claude/ccy/projects"
    # ok: ccy-host-checkout-path-by-name
    echo "Session path: ${dir}/.claude/ccy"
    # A here-document with no line hides neither its own line nor the code up to the next one.
    # ruleid: ccy-host-checkout-path-by-name
    cat <<PROMPT >.claude/ccy/flag
PROMPT
    # ruleid: ccy-host-checkout-path-by-name
    rm -f .claude/ccy/flag
    # a comment naming .claude/ccy/sessions and "$PWD/.claude" is not code
    cat <<PROMPT
mkdir -p .claude/ccy
PROMPT
}

# --- ccy-compose-files-unpinned ---
fixture_compose_files_pinned() {
    local private pinned=()
    private=$(mktemp -d) || return 1
    # ok: ccy-compose-files-unpinned
    if ccy-teams internal checkout-pin compose-files "$1" "$private" && mapfile -d '' -t pinned <"$private/args" && "$@" "${pinned[@]}" up -d; then
        return 0
    fi
    # ok: ccy-compose-files-unpinned
    ccy_compose_answer "Start the services ($COMPOSE_CMD up -d) [y/N] " N
    # ok: ccy-compose-files-unpinned
    echo "Run 'podman-compose up -d' manually when ready"
    # ok: ccy-compose-files-unpinned
    $CCY_COMPOSE_CMD down
    # ruleid: ccy-compose-files-unpinned
    out=$(podman-compose --env-file .env up -d)
}

# Review 3, item 3: "${pinned[@]}" counts only when compose-files wrote it on that line, and a
# compose file, project directory or .env named from the checkout beside it is red.
fixture_compose_files_pinned_elsewhere() {
    local private pinned=()
    pinned=(--profile web)
    # ruleid: ccy-compose-files-unpinned
    "$@" "${pinned[@]}" up -d
    # ruleid: ccy-compose-files-unpinned
    mapfile -d '' -t pinned <"$private/args" && "$@" "${pinned[@]}" up -d
    # ruleid: ccy-compose-files-unpinned
    if ccy-teams internal checkout-pin compose-files "$1" "$private" && mapfile -d '' -t pinned <"$private/args" && "$@" -f "$PWD/compose.yml" "${pinned[@]}" up -d; then
        return 0
    fi
    # ruleid: ccy-compose-files-unpinned
    if ccy-teams internal checkout-pin compose-files "$1" "$private" && mapfile -d '' -t pinned <"$private/args" && "$@" "${pinned[@]}" --project-directory . up -d; then
        return 0
    fi
}

# --- ccy-compact-window-fixed ---

fixture_compact_window() {
    local ccy_window
    # ruleid: ccy-compact-window-fixed
    podman run --rm "${CCY_LIMIT_ARGS[@]}" -e "CLAUDE_CODE_AUTO_COMPACT_WINDOW=${CLAUDE_CODE_AUTO_COMPACT_WINDOW:-600000}" -e "X=1" "$IMAGE"
    # ruleid: ccy-compact-window-fixed
    export CLAUDE_CODE_AUTO_COMPACT_WINDOW=600000
    # ruleid: ccy-compact-window-fixed
    CLAUDE_CODE_AUTO_COMPACT_WINDOW="480000" claude
    # ruleid: ccy-compact-window-fixed
    podman run "${CCY_LIMIT_ARGS[@]}" -e CLAUDE_CODE_AUTO_COMPACT_WINDOW='600000' "$IMAGE"
    # ruleid: ccy-compact-window-fixed
    : "${CLAUDE_CODE_AUTO_COMPACT_WINDOW:=600000}" && podman run "${CCY_LIMIT_ARGS[@]}" -e "CLAUDE_CODE_AUTO_COMPACT_WINDOW=${CLAUDE_CODE_AUTO_COMPACT_WINDOW:=600000}" "$IMAGE"
    # ok: ccy-compact-window-fixed
    ccy_window=$("$SCRIPT_DIR/claude-yolo" --compact-window "$PWD") || exit 1
    # ok: ccy-compact-window-fixed
    podman run --rm "${CCY_LIMIT_ARGS[@]}" ${ccy_window:+-e "$ccy_window"} "$IMAGE"
    # ok: ccy-compact-window-fixed
    # -e "CLAUDE_CODE_AUTO_COMPACT_WINDOW=${CLAUDE_CODE_AUTO_COMPACT_WINDOW:-600000}" in a comment
    # ok: ccy-compact-window-fixed
    printf '%s\n' "$CLAUDE_CODE_AUTO_COMPACT_WINDOW"
# --- loop-stdin-swallowed-by-ssh (Plan 00268) ---
# The wrapper form matches from the function's definition, and semgrep's matches do not
# overlap, so each wrapper below is defined just before the one loop that proves it.
guest() {
    "${VMTEST}" member-ssh "${MEMBER}" "$@"
}

# The defect (Plan 00268's fetch): the wrapper swallows every name after the first.
fixture_loop_stdin_wrapper() {
    local name names
    # ruleid: loop-stdin-swallowed-by-ssh
    while IFS= read -r name; do
        [[ -n "${name}" ]] || continue
        guest "cat repro/evidence/${name}" > "out/${name}"
    done <<< "${names}"
}

# The wrapper behind an environment word.
guest_env() {
    ssh -o BatchMode=yes h "$@"
}
fixture_loop_stdin_wrapper_env() {
    local name names
    # ruleid: loop-stdin-swallowed-by-ssh
    while IFS= read -r name; do
        TIMEOUT=5 guest_env "cat ${name}"
    done <<< "${names}"
}

# The wrapper after `&&`.
guest_cond() {
    ssh h "$@"
}
fixture_loop_stdin_wrapper_cond() {
    local name names
    # ruleid: loop-stdin-swallowed-by-ssh
    while IFS= read -r name; do
        [[ -n "${name}" ]] && guest_cond "test -e ${name}"
    done <<< "${names}"
}

# The wrapper's name in a message is not a call; the fixed call after it is cleared.
guest_msg() {
    ssh h "$@"
}
fixture_loop_stdin_wrapper_msg() {
    local name names
    # ok: loop-stdin-swallowed-by-ssh
    while IFS= read -r name; do
        printf 'guest_msg named %q\n' "${name}" >&2
        guest_msg "cat ${name}" < /dev/null
    done <<< "${names}"
}

# Fixed: the names read on their own descriptor.
guest_fd() {
    ssh h "$@"
}
fixture_loop_stdin_wrapper_fd() {
    local name list
    # ok: loop-stdin-swallowed-by-ssh
    while IFS= read -r -u 3 name; do
        guest_fd "cat ${name}"
    done 3< "${list}"
}

# The wrapper as an `if` condition.
guest_if() {
    ssh h "$@"
}
fixture_loop_stdin_wrapper_if() {
    local name names
    # ruleid: loop-stdin-swallowed-by-ssh
    while IFS= read -r name; do
        if guest_if "test -e ${name}"; then
            printf '%s\n' "${name}"
        fi
    done <<< "${names}"
}

# A wrapper that is never called in a loop.
guest_unused() {
    ssh h "$@"
}

# Known false negative: a wrapper of a wrapper.
guest_inner() {
    ssh h "$@"
}
guest_outer() {
    guest_inner "$@"
}
fixture_loop_stdin_wrapper_of_wrapper() {
    local name names
    # todoruleid: loop-stdin-swallowed-by-ssh
    while IFS= read -r name; do
        guest_outer "cat ${name}"
    done <<< "${names}"
}

# Known false negatives: a wrapper from a sourced file (none is defined here), ssh through a
# variable, and lxc-attach, which reads stdin the same way.
fixture_loop_stdin_unseen() {
    local name names
    # todoruleid: loop-stdin-swallowed-by-ssh
    while IFS= read -r name; do
        sourced_guest "cat ${name}"
    done <<< "${names}"
    # todoruleid: loop-stdin-swallowed-by-ssh
    while IFS= read -r name; do
        "${SSH}" h "cat ${name}"
    done <<< "${names}"
    # todoruleid: loop-stdin-swallowed-by-ssh
    printf '%s\n' a b | while IFS= read -r name; do
        sudo -n lxc-attach -n "${name}" -- true
    done
}

fixture_loop_stdin_swallowed() {
    local name names list hosts host m h k keys line x url dest
    # ssh named directly, fed by a pipe.
    # ruleid: loop-stdin-swallowed-by-ssh
    printf '%s\n' a b | while read -r host; do
        ssh "${host}" uptime
    done
    # vmtest member-ssh named directly.
    # ruleid: loop-stdin-swallowed-by-ssh
    while IFS= read -r m; do
        "${VMTEST}" member-ssh "${m}" true
    done <<< "${list}"
    # One line.
    # ruleid: loop-stdin-swallowed-by-ssh
    while read -r h; do ssh "$h" true; done <<< "${hosts}"
    # Fixed: stdin from /dev/null.
    # ok: loop-stdin-swallowed-by-ssh
    while IFS= read -r name; do
        ssh h "cat repro/evidence/${name}" < /dev/null > "out/${name}"
    done <<< "${names}"
    # Fixed: ssh -n, alone, after an option with its value, or in a cluster.
    # ok: loop-stdin-swallowed-by-ssh
    while read -r host; do
        ssh -n "${host}" uptime
    done <<< "${hosts}"
    # ok: loop-stdin-swallowed-by-ssh
    while read -r host; do
        ssh -o BatchMode=yes -n "${host}" uptime
    done <<< "${hosts}"
    # ok: loop-stdin-swallowed-by-ssh
    while read -r host; do
        ssh -nT "${host}" uptime
    done <<< "${hosts}"
    # Not fixed: the -n is the remote sudo's, or grep's, never ssh's.
    # ruleid: loop-stdin-swallowed-by-ssh
    while read -r host; do
        ssh "${host}" sudo -n systemctl restart x
    done <<< "${hosts}"
    # ruleid: loop-stdin-swallowed-by-ssh
    while read -r host; do
        ssh -o BatchMode=yes "${host}" cat log | grep -n x
    done <<< "${hosts}"
    # Known false positive: ssh named in a message.
    # todook: loop-stdin-swallowed-by-ssh
    while read -r host; do
        printf 'cannot ssh to %s\n' "${host}" >&2
    done <<< "${hosts}"
    # Fixed: read from fd 3.
    # ok: loop-stdin-swallowed-by-ssh
    while IFS= read -r name <&3; do
        ssh h "cat ${name}"
    done 3< "${list}"
    # Not ssh: ssh-keygen, and a path that names ssh.
    # ok: loop-stdin-swallowed-by-ssh
    while read -r k; do
        ssh-keygen -lf "$k"
        cat "$HOME/.ssh/$k"
    done <<< "${keys}"
    # ssh in the producer is outside the body.
    # ok: loop-stdin-swallowed-by-ssh
    while read -r line; do
        printf '%s\n' "$line"
    done <<< "$(ssh h ls)"
    # ssh after the loop is not in its body.
    # ok: loop-stdin-swallowed-by-ssh
    while read -r line; do
        printf '%s\n' "$line"
    done <<< "${x}"
    ssh h true
    # ssh only in a command string assigned to a variable: git runs it on its own pipes.
    # ok: loop-stdin-swallowed-by-ssh
    while read -r url dest; do
        GIT_SSH_COMMAND="ssh -i key" run_clone "$url" "$dest"
    done <<< "${x}"
    # A for loop does not read stdin.
    # ok: loop-stdin-swallowed-by-ssh
    for h in a b; do
        ssh "$h" true
    done
}

# --- bash-either-or-expansion ---

either_or_expansion() {
    # ruleid: bash-either-or-expansion
    echo "${3:+Renewing token $3}${3:-Creating a token}: no session starts" >&2
    # ruleid: bash-either-or-expansion
    printf '%s\n' "${name:+named $name} ${name:-unnamed}"
    # ok: bash-either-or-expansion
    echo "${3:+Renewing token $3}${3:+}: two :+ forms" >&2
    # ok: bash-either-or-expansion
    echo "${a:+x}${b:-y}: different parameters" >&2
    # ok: bash-either-or-expansion
    # echo "${3:+A}${3:-B} in a comment"
    local what="Creating a token"
    [ -z "$3" ] || what="Renewing token $3"
    echo "$what" >&2
}

# --- prompt-loop-read-unchecked ---

prompt_loop_unchecked() {
    # ruleid: prompt-loop-read-unchecked
    while true; do
        read -r -p "Name: " name
        [ -n "$name" ] && break
    done
    # ruleid: prompt-loop-read-unchecked
    while :; do
        echo "Pick one" >&2
        read -rp "> " pick
        [ "$pick" = 1 ] && break
    done
}
prompt_loop_checked() {
    # ok: prompt-loop-read-unchecked
    while true; do
        read -r -p "Name: " name || { echo "input closed" >&2; exit 1; }
        [ -n "$name" ] && break
    done
    # ok: prompt-loop-read-unchecked
    while true; do
        if ! read -r -p "Name: " name; then
            return 1
        fi
        [ -n "$name" ] && break
    done
    # ok: prompt-loop-read-unchecked
    while true; do
        ccy_read name "Name: "
        [ -n "$name" ] && break
    done
    # ok: prompt-loop-read-unchecked
    while read -r line; do
        echo "$line"
    done <<<"$1"
    # ok: prompt-loop-read-unchecked
    while true; do
        read -r a b <<<"$1"
        [ -n "$a$b" ] && break
    done
}

# --- ccy-token-made-before-github-step ---
# Last in this file: the launcher's marked GitHub step clears every call after it.

token_menu_unguarded() {
    # ruleid: ccy-token-made-before-github-step
    create_token "$token_dir" "$GH_TOKEN" "$IMAGE_NAME" "ccy" "$renew_name"
}
token_menu_guarded() {
    if [ "${CCY_GITHUB_STEP_DONE:-}" != true ]; then
        CCY_TOKEN_REQUEST="${renew_name:-+new}"
        return 0
    fi
    # ok: ccy-token-made-before-github-step
    CCY_TOKEN_REQUEST="" && create_token "$token_dir" "${GH_TOKEN:-}" "${IMAGE_NAME:-}" "ccy" "$renew_name"
}
token_menu_guard_in_another_function() {
    # ruleid: ccy-token-made-before-github-step
    create_token "$token_dir" "$GH_TOKEN" "$IMAGE_NAME" "ccy"
}
# ok: ccy-token-made-before-github-step
create_token() {
    : "a definition, not a call"
}
# ok: ccy-token-made-before-github-step
# create_token "$TOKEN_DIR" "$GH_TOKEN" (a comment)
# ruleid: ccy-token-made-before-github-step
create_token "$TOKEN_DIR" "$GH_TOKEN" "$IMAGE_NAME" "ccy"
build_ssh_mounts_and_validate "ccy" || exit 1
# GH_TOKEN is set from here on.
: "${CCY_GITHUB_STEP_DONE:=true}"
# ok: ccy-token-made-before-github-step
create_token "$TOKEN_DIR" "$GH_TOKEN" "$IMAGE_NAME" "ccy" "$UPDATE_TOKEN_NAME"

# --- bounded-launch-not-awaited ---

launch_checked_and_carried_on() {
    # ruleid: bounded-launch-not-awaited
    timeout --signal=TERM --kill-after=10 20 \
        flatpak run --user "$builder" --run "$dir" \
        >"$log" 2>&1 || rc=$?
    ended="$(clock)"
    reap_leftovers "$profile"
}
launch_one_line_and_carried_on() {
    # ruleid: bounded-launch-not-awaited
    timeout 20 flatpak run "$app" || rc=$?
    rm -rf -- "$profile"
}
launch_bounded_then_waited_for() {
    # A wait after it is no cure: the sandboxed program never got the signal.
    # ruleid: bounded-launch-not-awaited
    timeout 20 flatpak run "$app" || rc=$?
    smoke_wait_gone "$profile"
}
launch_in_background_and_stopped_directly() {
    # ok: bounded-launch-not-awaited
    flatpak run --user "$builder" --run "$dir" >"$log" 2>&1 &
    client=$!
    stop_sandboxed_program "$profile"
    wait "$client" || rc=$?
}
# ok: bounded-launch-not-awaited
timeout 20 curl --fail "$url" >"$out"

# --- deploy-defers-and-passes ---

deferred_and_passed() {
    # ruleid: deploy-defers-and-passes
    printf '==> built %s; installs on the next run with Lightning closed\n' "$sha"
    # ruleid: deploy-defers-and-passes
    say "    the data copy happens at the next deploy"
    # ruleid: deploy-defers-and-passes
    say "    Lightning is open: try again on the next run with every window quit"
}
deferred_and_failed() {
    # ok: deploy-defers-and-passes
    printf '[FAIL] not installed; quit every window and run again, the next run with Lightning closed installs\n' >&2
    # ok: deploy-defers-and-passes
    say "[WARN] the tag is pushed on the next run"
    # ok: deploy-defers-and-passes
    # a comment may say it installs on the next run
    # ok: deploy-defers-and-passes
    say "    tagged; nothing left for the next run"
}

# --- go-build-reads-caller-git ---

stamped_from_the_caller() {
    # ruleid: go-build-reads-caller-git
    go build "${flags[@]}" -o "$out" "./cmd/$tool"
    # ruleid: go-build-reads-caller-git
    GOFLAGS=-mod=vendor go build -trimpath -o "$bin" ./cmd/widget
    # ruleid: go-build-reads-caller-git
    if ! go build -o "$bin" ./cmd/widget; then return 2; fi
    # ruleid: go-build-reads-caller-git
    out=$(go build -o "$bin" ./cmd/widget 2>&1)
    # ruleid: go-build-reads-caller-git
    env GOFLAGS=-mod=vendor GOTOOLCHAIN=local go build -trimpath -o "$bin" ./cmd/widget
    # ruleid: go-build-reads-caller-git
    cd src-go && go build -o "$bin" ./cmd/widget
    # ruleid: go-build-reads-caller-git
    { go build -o "$bin" ./cmd/widget; }
    # ruleid: go-build-reads-caller-git
    go build -o "$bin" \
        -buildvcs=false ./cmd/widget
}
stamped_from_nothing() {
    # ok: go-build-reads-caller-git
    go build -buildvcs=false "${flags[@]}" -o "$out" "./cmd/$tool"
    # ok: go-build-reads-caller-git
    env GOFLAGS=-mod=vendor go build -trimpath -buildvcs=false -o "$bin" ./cmd/widget
    # ok: go-build-reads-caller-git
    go vet ./...
    # ok: go-build-reads-caller-git
    printf '%s\n' "RUN go build -o /out/start ./cmd/start"
    # ok: go-build-reads-caller-git
    for form in 'go vet ./cmd/start' 'true || go build ./cmd/start'; do echo "$form"; done
    # ok: go-build-reads-caller-git
    # go build here would read the hook's GIT_DIR
    # ok: go-build-reads-caller-git
    cd src-go && go build -trimpath -buildvcs=false -o "$bin" ./cmd/widget
}

# --- plan-git-repo-in-checkout ---

# ccy-host-git-unhardened reads every git at a command position once paths are set aside, so
# it is named beside this rule where it fires. A line marked for it alone below is clean for
# plan-git-repo-in-checkout: a finding of this rule on an unmarked line fails the self-test.

scratch="${PLAN_RUN_DIR}/scratch-repo"
# script-repo-in-caller-git reports a file once, at its first repository: this one.
# ruleid: plan-git-repo-in-checkout, ccy-host-git-unhardened, qa-gate-bare-git, script-repo-in-caller-git
git init -q "${scratch}"
repo_in_the_run_directory() {
    # ruleid: plan-git-repo-in-checkout, ccy-host-git-unhardened, qa-gate-bare-git
    git -c init.defaultBranch=main init -q -- "${dir}/project" || return 1
    # ruleid: plan-git-repo-in-checkout, ccy-host-git-unhardened
    git -C "${CONNECT_DIR}" init -q || return 1
    # ruleid: plan-git-repo-in-checkout, ccy-host-git-unhardened, qa-gate-bare-git
    if ! git clone --quiet --bare --filter=tree:0 --no-tags "${url}" "${scratch}"; then
        return 2
    fi
    # ruleid: plan-git-repo-in-checkout, qa-suite-own-checkout-git
    plan_gather_leg "worktree at ${ref}" git -C "${PLAN_REPO_ROOT}" worktree add --detach "${wtRoot}/a" "${ref}"
    # ruleid: plan-git-repo-in-checkout, ccy-host-git-unhardened, qa-gate-bare-git
    out="$(git init --quiet "${PLAN_RUN_DIR}/x" 2>&1)"
    # ruleid: plan-git-repo-in-checkout, ccy-host-git-unhardened
    mkdir -p "${d}" && git -C "${d}" submodule add "${url}" vendor/x
    # ruleid: plan-git-repo-in-checkout, ccy-host-git-unhardened, qa-gate-bare-git
    git clone --quiet "${REPO_URL}" "${CLONE}"
    # ruleid: plan-git-repo-in-checkout, ccy-host-git-unhardened, qa-gate-bare-git
    git init -q "${scratch}" # a comment naming PLAN_GIT_TMP is not the path
}
repo_under_the_temp_directory() {
    # ruleid: ccy-host-git-unhardened, qa-gate-bare-git
    git init -q "${PLAN_GIT_TMP}/scratch-repo"
    # ruleid: ccy-host-git-unhardened, qa-gate-bare-git
    git -c init.defaultBranch=main init -q -- "${PLAN_GIT_TMP}/fake-signing/$1" || return 1
    # ruleid: ccy-host-git-unhardened
    git -C "${PLAN_GIT_TMP}/connect" init -q || return 1
    # ruleid: qa-suite-own-checkout-git
    plan_gather_leg "worktree at ${ref}" git -C "${PLAN_REPO_ROOT}" worktree add --detach "${PLAN_GIT_TMP}/a" "${ref}"
    # ok: plan-git-repo-in-checkout
    lt_attach "${name}" root runuser -u "${LT_AGENT}" -- git init -q "${LT_CHECKOUT}" </dev/null || return 1
    # ok: plan-git-repo-in-checkout
    printf 'run git init -q in %s\n' "${dir}"
    # ok: plan-git-repo-in-checkout
    # git init here would make a nested repository
    # ruleid: ccy-host-git-unhardened
    git -C "${scratch}" commit -qm init
    # ok: plan-git-repo-in-checkout
    git config --file "${gitconfig}" init.defaultBranch main
}
repo_kept_between_runs_in_the_checkout() {
    if [[ ! -d "${mirror}" ]]; then
        # ruleid: plan-git-repo-in-checkout, ccy-host-git-unhardened, qa-gate-bare-git
        git init --quiet --bare "${mirror}" || return 1
    fi
    if [[ -e "${CLONE}" ]]; then
        return 0
    else
        mkdir -p "${SPLIT_DIR}"
        # ruleid: plan-git-repo-in-checkout, ccy-host-git-unhardened, qa-gate-bare-git
        git clone --quiet "${REPO_URL}" "${CLONE}"
    fi
}
repo_kept_between_runs_in_the_cache() {
    if [[ ! -d "${mirror}" ]]; then
        # ruleid: ccy-host-git-unhardened, qa-gate-bare-git
        git init --quiet --bare "$(plan_git_cache lightning-lts.git)" || return 1
    fi
    # ruleid: ccy-host-git-unhardened, qa-gate-bare-git
    git clone --quiet "${REPO_URL}" "$(plan_git_cache "${REPO_NAME}")"
    # ruleid: ccy-host-git-unhardened, qa-gate-bare-git
    if ! dest="$(plan_git_cache "${REPO_NAME}")" || ! git clone --quiet "${REPO_URL}" "${dest}"; then
        return 1
    fi
    # ruleid: plan-git-repo-in-checkout, ccy-host-git-unhardened, qa-gate-bare-git
    git clone --quiet "${REPO_URL}" "${dest}"
}
quoted_git_is_not_read() {
    # ok: plan-git-repo-in-checkout
    bash -c 'git init -q x'
}

# --- console-reopened-by-path ---

split_the_run_log() {
    # ruleid: console-reopened-by-path
    { tee /dev/fd/3 <"${fifo}" | awk '{ print }' >"${log}"; } 3>&1 &
    # ruleid: console-reopened-by-path
    printf 'x\n' | tee -a "${log}" /dev/stderr >/dev/null
    # ruleid: console-reopened-by-path
    printf 'oops\n' >/dev/stderr
    # ruleid: console-reopened-by-path
    echo done 1>> /dev/stdout
    # ruleid: console-reopened-by-path
    exec 2>/dev/fd/1
    # ok: console-reopened-by-path
    tee "${logFifo}" <"${fifo}"
    # ok: console-reopened-by-path
    printf 'oops\n' >&2
    # ok: console-reopened-by-path
    awk 'END { print n + 0 > "/dev/stderr" }' "${file}"
    # ok: console-reopened-by-path
    exec 3>/dev/tty
    # ok: console-reopened-by-path
    # tee /dev/fd/3 once split the log here
    # ok: console-reopened-by-path
    diff <(sort a) /dev/fd/0 <b
}

# --- read-failure-judged-after-the-read ---

wait_for_the_log() {
    rc=0
    # ruleid: read-failure-judged-after-the-read
    grep -q READY "$events/log" 2>/dev/null || rc=$?
    case "$rc" in
    0) return 0 ;;
    1) ;;
    *)
        if [ -e "$events/log" ]; then
            return 1
        fi
        ;;
    esac
}

take_the_answer() {
    # ruleid: read-failure-judged-after-the-read
    if ! answer=$(cat "$answer_file" 2>/dev/null); then
        [[ ! -f "$answer_file" ]] || return 1
    fi
}

wait_for_the_log_in_order() {
    if [ -e "$events/log" ]; then
        rc=0
        # ok: read-failure-judged-after-the-read
        grep -q READY "$events/log" || rc=$?
    fi
}

another_file_is_tested() {
    # ok: read-failure-judged-after-the-read
    pid=$(cat "$pidfile" 2>/dev/null) || pid=""
    [ -e "$socket" ] || return 1
}

first_reader() {
    # ok: read-failure-judged-after-the-read
    cat "$answer_file" 2>/dev/null
}

second_reader() {
    [ -e "$answer_file" ] && return 0
}

# --- qa-gate-bare-git ---
# A line marked for ccy-host-git-unhardened alone below is clean for this rule.
fixture_qa_gate_bare_git() {
    # ruleid: qa-gate-bare-git, plan-root-from-git
    cd "$(git rev-parse --show-toplevel)" || exit 2
    # ruleid: qa-gate-bare-git
    wc -c < <(git ls-files -z)
    # ruleid: qa-gate-bare-git
    echo "at $(git rev-parse HEAD)"
    # ruleid: qa-gate-bare-git, ccy-host-git-unhardened
    LC_ALL=C git --no-pager log -1
    # ok: qa-gate-bare-git
    root=$(checked_top qa-x) || exit 2
    # ruleid: ccy-host-git-unhardened
    files=$(git -C "$root" ls-files)
    # ruleid: ccy-host-git-unhardened
    git --git-dir="$common" rev-parse HEAD
    # ok: qa-gate-bare-git
    git config --file "$scratch/config" user.name x
    # A markdown quotation in a text the script writes: qa-gate-bare-git is silent.
    cat <<'BANNER'
# ruleid: ccy-host-git-unhardened
> git fetch origin && git checkout F45
BANNER
    # ok: qa-gate-bare-git
    echo "not in a git work tree (git status will not work); git ls-files needs one"
    # ok: qa-gate-bare-git
    # git ls-files here would list the enclosing checkout
    # ruleid: qa-gate-bare-git
    echo "listing"; git ls-files
    # ruleid: qa-gate-bare-git
    printf '%s' "$text" | git hash-object --stdin
    # ruleid: qa-gate-bare-git
    echo "on $branch" >&2 && git status
    # ok: qa-gate-bare-git
    echo 'the git log says why; git fetch may help' >&2
    # ruleid: qa-gate-bare-git
    echo "listing"; (git ls-files)
    # ruleid: qa-gate-bare-git
    echo "checking"; if git diff --quiet; then return 0; fi
    # ruleid: qa-gate-bare-git
    echo "status"; LC_ALL=C git status
    # ruleid: qa-gate-bare-git
    printf '%s\n' "$paths" | xargs -r git ls-files --
    # ok: qa-gate-bare-git
    echo "one; two" | grep -c 'git log'
    # ruleid: qa-gate-bare-git
    head_now=`git rev-parse HEAD`
    case "$1" in
        # ruleid: qa-gate-bare-git
        listed) git ls-files ;;
    esac
    # ruleid: qa-gate-bare-git
    'git' ls-files
}

# --- qa-suite-own-checkout-git ---
fixture_suite_own_checkout() {
    # ruleid: qa-suite-own-checkout-git, qa-gate-bare-git, ccy-host-git-unhardened
    (cd "$REPO_ROOT" && git ls-files files) >"$work/files"
    # ruleid: qa-suite-own-checkout-git, ccy-host-git-unhardened
    git -C "${REPO_ROOT}" ls-files >"$work/files"
    # ruleid: ccy-host-git-unhardened
    git -C "$top" ls-files >"$work/files"
    python3 - "$top" <<'PY'
# ruleid: qa-suite-own-checkout-git
listed = subprocess.run(["git", "-C", str(root), "ls-files"], check=True)
# ok: qa-suite-own-checkout-git
listed = subprocess.run(["git", "-C", str(top), "ls-files"], check=True)
# ok: qa-suite-own-checkout-git
asked = ["git", "-C", root, "rev-parse", "--show-toplevel", "--git-common-dir"]
PY
}

# --- the plan scripts' names for the checkout (qa-suite-own-checkout-git) ---
fixture_plan_checkout_names() {
    # ruleid: qa-suite-own-checkout-git, ccy-host-git-unhardened
    git -C "${PLAN_REPO_ROOT}" status --porcelain
    # ruleid: qa-suite-own-checkout-git, ccy-host-git-unhardened
    git -C "$repo_root" log -1
}

# --- plan-root-from-git ---
fixture_plan_root_from_git() {
    # ruleid: plan-root-from-git, qa-gate-bare-git
    REPO_ROOT="$(git rev-parse --show-toplevel)"
    # ruleid: plan-root-from-git, ccy-host-git-unhardened
    repo_root="$(git -C "$(dirname "${BASH_SOURCE[0]}")" rev-parse --show-toplevel)"
    # ok: plan-root-from-git
    # REPO_ROOT="$(git rev-parse --show-toplevel)" is what R1 forbids
    # ok: plan-root-from-git
    REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
}

# --- plan-kept-repo-by-directory ---
fixture_plan_kept_repo_by_directory() {
    # ruleid: plan-kept-repo-by-directory
    keptOne="$(plan_git_cache one.git)" || return 1
    echo "fetching"
    # ruleid: ccy-host-git-unhardened
    git -C "${keptOne}" fetch --quiet
    # ruleid: plan-kept-repo-by-directory
    readonly keptTwo="$(plan_git_cache two)"
    # ruleid: ccy-host-git-unhardened, qa-gate-bare-git
    cd -- "$keptTwo" && git fetch
    # ruleid: plan-kept-repo-by-directory
    keptFour="$(plan_git_cache four)"
    pushd "${keptFour}" >/dev/null || return 1
    # ok: plan-kept-repo-by-directory
    keptThree="$(plan_git_cache three.git)" || return 1
    # git -C "${keptThree}" fetch is what the rule refuses
    echo "not with git -C ${keptThree} fetch" >&2
    # ruleid: ccy-host-git-unhardened
    git --git-dir="${keptThree}" fetch --quiet
    # ruleid: ccy-host-git-unhardened
    git -C "${keptThreeOther}" fetch --quiet
}

# --- curl-answer-no-fail ---
fixture_curl_answer_no_fail() {
    # ruleid: curl-answer-no-fail
    if html=$(curl -sS --max-time 3 "http://${ip}:8080/" 2>&1); then echo "$html"; fi
    # ruleid: curl-answer-no-fail
    page="$(curl -sSL \
        --max-time 3 "$url" | jq -r .name)"
    # ruleid: curl-answer-no-fail
    page=$(curl -sSof "$url")
    # ruleid: curl-answer-no-fail
    page=$(curl --fail-early "$url")
    # ruleid: curl-answer-no-fail
    page=$(curl -sS "$url" | grep --fail x)
    # ruleid: curl-answer-no-fail
    page=$(curl -sS -o /dev/null.bak "$url")
    # ruleid: curl-answer-no-fail
    page=$(curl -sS --data '%{http_code}' "$url")
    # ruleid: curl-answer-no-fail
    page=$(curl -sS -H "X-Note: a -f b" "$url")
    # ok: curl-answer-no-fail
    page=$(curl -sS -H "X-Note: (a); b | c" -H 'X-Two: (d)' -f "$url")
    # ok: curl-answer-no-fail
    if why="$(curl -sS --output=/dev/null "$url" 2>&1)"; then echo "it answers"; fi
    # ok: curl-answer-no-fail
    if why="$(curl -sSo "/dev/null" "$url" 2>&1)"; then echo "it answers"; fi
    # ok: curl-answer-no-fail
    status=$(curl -sSw '\n%{response_code}' --data "a;b" "$url")
    # ok: curl-answer-no-fail
    page=$(curl --fail -sS "$url")
    # ok: curl-answer-no-fail
    page=$(curl --silent \
        --fail-with-body "$url")
    # ok: curl-answer-no-fail
    page=$(curl -fsSL "$url" | jq -r .name)
    # ok: curl-answer-no-fail
    status=$(curl -sS --max-time 3 \
        -o "$body" -w "%{http_code}" "$url")
    # ok: curl-answer-no-fail
    if why="$(curl -sS -o /dev/null "$url" 2>&1)"; then echo "it answers"; fi
    # A flag of the next command, of a comment, or given as data, is not curl's.
    # ruleid: curl-answer-no-fail
    page=$(curl -sS "$url" && rm -f "$body")
    # ruleid: curl-answer-no-fail
    page=$(curl -sS "$url" & wait -f)
    # ruleid: curl-answer-no-fail
    page=$(curl -sS "$url" # -f
    )
    # ruleid: curl-answer-no-fail
    page=$(curl -sS -d -f "$url")
    # ruleid: curl-answer-no-fail
    page=$(curl -sS --data-raw --fail "$url")
    # ok: curl-answer-no-fail
    page=$(curl -sS "$url#part" -f)
    # ok: curl-answer-no-fail
    page=$(curl -sS -d "a=b" -f "$url")
    # ok: curl-answer-no-fail
    page=$(curl -sS -dname=x --fail "$url" && echo done)
    # Other ways the same request is captured.
    # ruleid: curl-answer-no-fail
    page=`curl -sS "$url"`
    # ruleid: curl-answer-no-fail, bash-loop-procsub-unchecked
    read -r page < <(curl -sS "$url")
    # ruleid: curl-answer-no-fail
    page=$(timeout 5 curl -sS "$url")
    # ruleid: curl-answer-no-fail
    page=$(sudo -n curl -sS "$url")
    # ruleid: curl-answer-no-fail
    page=$(command curl -sS "$url")
    # ruleid: curl-answer-no-fail
    page=$(cd "$dir" && \curl -sS "$url")
    # ok: curl-answer-no-fail
    page=`curl -fsS "$url"`
    # ok: curl-answer-no-fail
    page=$(timeout 5 curl --fail -sS "$url")
    # ok: curl-answer-no-fail
    : # documented as `source <(curl ... run)` and `curl`
    # Shell in single quotes is run by whatever takes it; documentation there is refused with it.
    # ruleid: curl-answer-no-fail
    bash -c 'x=$(curl -sS u)'
    # ruleid: curl-answer-no-fail
    ssh host 'x=$(curl -sS u)'
    # ruleid: curl-answer-no-fail
    echo 'run $(curl -sS u)'
    # ruleid: curl-answer-no-fail
    x=$(curl -sS "$url") # --fail
    # ok: curl-answer-no-fail
    echo ok # $(curl u)
    # ok: curl-answer-no-fail
    # x=$(curl -sS u)
}

# --- qa-suite-cd-then-git ---
fixture_suite_cd_then_git() {
    # ruleid: qa-suite-cd-then-git
    cd "$REPO_ROOT" || exit 2
    echo "listing"
    # ruleid: qa-gate-bare-git, ccy-host-git-unhardened
    git ls-files >"$work/files"
    # ok: qa-suite-cd-then-git
    cd "$REPO_ROOT" || exit 2
    cd "$work" || exit 2
    # ruleid: qa-gate-bare-git, ccy-host-git-unhardened
    git status
}

# The request named by a full path, after an environment assignment, or after sudo -u user.
f_wide() {
    # ruleid: curl-answer-no-fail
    page=$(/usr/bin/curl -sS "$url")
    # ruleid: curl-answer-no-fail
    page=$(LANG=C curl -sS "$url")
    # ruleid: curl-answer-no-fail
    page=$(sudo -u bob curl -sS "$url")
    # ruleid: curl-answer-no-fail
    page=$(sudo -u bob LANG=C /usr/bin/curl -sS "$url")
    # ruleid: curl-answer-no-fail
    page=$(sudo -nu bob curl -sS "$url")
    # ruleid: curl-answer-no-fail
    page=$(sudo --user bob curl -sS "$url")
    # ok: curl-answer-no-fail
    page=$(sudo -nu bob curl -fsS "$url")
    # ok: curl-answer-no-fail
    page=$(sudo --user bob curl --fail -sS "$url")
    # ok: curl-answer-no-fail
    page=$(/usr/bin/curl --fail -sS "$url")
    # ok: curl-answer-no-fail
    page=$(LANG=C curl -fsS "$url")
    # ok: curl-answer-no-fail
    page=$(sudo -u bob curl -fsS "$url")
    # ok: curl-answer-no-fail
    page=$(sudo -u bob ls "$url")
    # ok: curl-answer-no-fail
    page=$(LANG=C echo curl "$url")
}
