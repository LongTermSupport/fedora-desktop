#!/usr/bin/env bash
# Unit tests for scripts/git-hooks/lib/secret-scan.bash — the pre-commit secret scanner.
#
#   scripts/test-secret-scan.bash
#
# Run this whenever the scanner is touched. It IS wired into qa-all.bash (the
# `secret-scan-tests` gate), so a regression here fails QA — this file previously claimed
# the opposite, which invited an author to treat it as optional.
#
# EVERY value here is SYNTHETIC. The real denylist is built from a gitignored file holding
# the owner's actual identifiers, and a test that hardcoded those would put them in this
# public repository — the exact leak the scanner exists to prevent.
#
# The regression that prompted this file: matching was a bare substring test, so a
# 5-character identity token matched inside an unrelated longer word already committed here,
# and every commit touching those tracked files was rejected with no way to comply.
set -uo pipefail
unset GIT_DIR GIT_WORK_TREE

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
readonly HERE
LIB="${HERE}/git-hooks/lib/secret-scan.bash"
readonly LIB

if [[ ! -e "${LIB}" ]]; then
    printf 'FATAL: library not found: %s\n' "${LIB}" >&2
    exit 1
fi

# shellcheck source-path=SCRIPTDIR
# shellcheck source=git-hooks/lib/secret-scan.bash
source "${LIB}"

TMPROOT="$(mktemp -d)"
readonly TMPROOT
cleanup() { rm -rf "${TMPROOT}"; }
trap cleanup EXIT

PASSED=0
FAILED=0

# deny <field> <token>... — write a synthetic denylist and echo its path.
deny() {
    local out="${TMPROOT}/deny-$$-${RANDOM}.tsv"
    : >"${out}"
    while [[ "$#" -gt 0 ]]; do
        printf '%s\t%s\n' "$1" "$2" >>"${out}"
        shift 2
    done
    printf '%s' "${out}"
}

# assert_scan <label> <expected-fields> <denylist> <text>
# expected-fields is the exact stdout expected, newline separated, or "" for none.
assert_scan() {
    local label="$1" expected="$2" denylist="$3" text="$4"
    local actual
    actual="$(printf '%s' "${text}" | hook_scan_text_for_private "${denylist}")"
    if [[ "${actual}" == "${expected}" ]]; then
        printf 'PASS: %s\n' "${label}"
        PASSED=$((PASSED + 1))
    else
        printf 'FAIL: %s\n      expected [%s]\n      actual   [%s]\n' \
            "${label}" "${expected}" "${actual}"
        FAILED=$((FAILED + 1))
    fi
}

# ── the regression: a short token must not match inside a longer word ─────────────────────

DL="$(deny lastpass_accounts acme)"
assert_scan "a short token does NOT match inside a longer word" \
    "" "${DL}" "the donor of the concept is acmecorp-infra, see its plan library"
assert_scan "the same token DOES match when it stands alone" \
    "lastpass_accounts" "${DL}" "lastpass_user: acme"

# ── the shapes a leaked identifier actually takes must all still be caught ────────────────

assert_scan "caught at the start of an email local part" \
    "lastpass_accounts" "${DL}" "contact acme@example.com for access"
assert_scan "caught inside a filesystem path" \
    "lastpass_accounts" "${DL}" "state lives under /srv/deploy/acme/current"
assert_scan "caught inside a URL with credentials" \
    "lastpass_accounts" "${DL}" "https://acme:redacted@host.example.com/repo.git"
assert_scan "caught in a YAML value" \
    "lastpass_accounts" "${DL}" $'accounts:\n  - acme\n'
assert_scan "caught when quoted" \
    "lastpass_accounts" "${DL}" 'login = "acme"'

# The documented trade-off of -w, asserted so nobody discovers it by surprise: a token
# welded inside a longer word with no boundary on either side is not reported.
assert_scan "NOT caught when welded inside a longer word (the -w trade-off)" \
    "" "${DL}" "the variable is called myacmevalue here"

# ── the OTHER -w edge: a token whose first or last character is not a word character ─────
#
# `-w` requires the match to be bounded by non-word characters, or the text edge. For a
# token that itself starts or ends with punctuation, the boundary test is applied to the
# token's own edge characters — so `.internal` is only found when the character BEFORE the
# dot is also a non-word character. Measured: `mydomain.internal` does NOT match `.internal`
# under -w, though it does under a bare substring test. The denylist is built from raw
# localhost.yml values, so a token of that shape is possible. This case documents the exact
# behaviour so it is a known trade-off and not a surprise; if such a token ever appears in
# the real denylist, the matcher should anchor on [^A-Za-z0-9_] instead of relying on -w.
DL_PUNCT="$(deny private_domain '.internal')"
assert_scan "a punctuation-edged token matches when bounded by whitespace" \
    "private_domain" "${DL_PUNCT}" "suffix is .internal here"
assert_scan "a punctuation-edged token is NOT found glued to a word (documented -w edge)" \
    "" "${DL_PUNCT}" "host is mydomain.internal here"

# ── full email tokens still match, dots and all ──────────────────────────────────────────

DL_EMAIL="$(deny user_email 'someone@example.com')"
assert_scan "a full email token matches literally" \
    "user_email" "${DL_EMAIL}" "git config user.email someone@example.com"
assert_scan "a full email token is FIXED-string, not a regex" \
    "" "${DL_EMAIL}" "git config user.email someoneXexample.com"

# ── multi-field behaviour ────────────────────────────────────────────────────────────────

DL_MULTI="$(deny github_accounts acmedev user_email 'someone@example.com')"
assert_scan "two different fields are both reported, in denylist order" \
    $'github_accounts\nuser_email' "${DL_MULTI}" \
    "acmedev pushed as someone@example.com"

DL_DUP="$(deny github_accounts acmedev github_accounts acmeops)"
assert_scan "a field matching twice is reported ONCE" \
    "github_accounts" "${DL_DUP}" "both acmedev and acmeops appear here"

# ── degenerate inputs must not produce a false clean pass ────────────────────────────────

EMPTY_DL="${TMPROOT}/empty.tsv"
: >"${EMPTY_DL}"
assert_scan "an empty denylist reports nothing" "" "${EMPTY_DL}" "acme is everywhere"
assert_scan "empty text reports nothing" "" "${DL}" ""

# The match stops grep at the token, while the text it reads is still being written to it. With
# text bigger than a pipe buffer the writer died of SIGPIPE and, under `set -o pipefail`, the
# match read as no match: an identifier near the top of a large commit was not reported.
# Many lines, not one: grep reads a whole line before it matches, so one long line is read to
# its end and never leaves the writer anything to be cut off from.
LARGE_TEXT="acme leads"$'\n'"$(seq 1 200000)"
assert_scan "a token near the top of text larger than a pipe buffer is caught" \
    "lastpass_accounts" "${DL}" "${LARGE_TEXT}"

# ── the derived GNOME extension UUID exemption ───────────────────────────────────────────
#
# A GNOME extension UUID is shaped exactly like an email address, so the email pattern
# flags every one and the repo could not name the extensions it deploys. The exemption is
# DERIVED from vars/gnome-shell-extensions.yml at scan time. This is a public-repo security
# gate, so the question these cases answer is not "does the exemption work" but "can a real
# address get through it".

EMAIL_PAT='[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}'
REPO_ROOT="$(cd "${HERE}/.." && pwd -P)"

# assert_filter <label> <expected-stdout> <repo-root> <line>
assert_filter() {
    local label="$1" expected="$2" root="$3" line="$4"
    local actual
    actual="$(printf '%s\n' "${line}" | hook_filter_match_lines "${EMAIL_PAT}" "${root}")"
    if [[ "${actual}" == "${expected}" ]]; then
        printf 'PASS: %s\n' "${label}"
        PASSED=$((PASSED + 1))
    else
        printf 'FAIL: %s\n      expected [%s]\n      actual   [%s]\n' \
            "${label}" "${expected}" "${actual}"
        FAILED=$((FAILED + 1))
    fi
}

DECLARED_UUID="Vitals@CoreCoding.com"
# A non-exempt address the email pattern matches. `.internal` is ICANN-reserved and
# unroutable, and — unlike example.com/.test/.invalid — is NOT on the whitelist above,
# which is exactly what this test needs: a string that must still be reported.
#
# Assembled from two halves rather than written out, because the pre-commit hook scans
# THIS file too: a literal non-exempt address here would be correctly flagged and would
# block every commit that touches the suite. Neither half matches the pattern alone.
RESERVED_TLD="internal"
REAL_ADDRESS="someone@corp.${RESERVED_TLD}"
# Derived from the UUID under test rather than written out, so it cannot drift if the
# declared UUID changes, and so this file does not carry a second address-shaped literal.
NEAR_MISS="${DECLARED_UUID,,}"

assert_filter "a declared extension UUID is exempt" \
    "" "${REPO_ROOT}" "1:      uuid: ${DECLARED_UUID}"
assert_filter "a real address is still flagged" \
    "1: contact: ${REAL_ADDRESS}" "${REPO_ROOT}" "1: contact: ${REAL_ADDRESS}"
# Per TOKEN, never per line — one legitimate reference must not shield a real one.
# CLAUDE/PlanTriage.md records the leak that taught this.
assert_filter "a UUID does not shield a real address on the same line" \
    "1: ${DECLARED_UUID} and ${REAL_ADDRESS}" "${REPO_ROOT}" \
    "1: ${DECLARED_UUID} and ${REAL_ADDRESS}"
# The UUID entries use the case-SENSITIVE arm, so a near-miss is not exempt.
assert_filter "a case-differing near-miss of a UUID is NOT exempt" \
    "1: ${NEAR_MISS}" "${REPO_ROOT}" "1: ${NEAR_MISS}"

# Ansible's `--vault-id <label>@<source>` is not an address. Only the argument of that flag
# is exempt; the source here ends in a file extension so the email pattern does match it.
# Assembled from halves for the same reason as REAL_ADDRESS: this file is scanned too.
VAULT_EXT="txt"
VAULT_ARG="prod@vault-pass.${VAULT_EXT}"
assert_filter "a --vault-id label@source argument is not an email" \
    "" "${REPO_ROOT}" "1: ansible-vault encrypt_string 'x' --vault-id ${VAULT_ARG}"
assert_filter "a --vault-id=label@source argument is not an email" \
    "" "${REPO_ROOT}" "1: ansible-vault encrypt_string 'x' --vault-id=${VAULT_ARG}"
assert_filter "a --vault-id argument does not shield a real address on the same line" \
    "1: --vault-id ${VAULT_ARG} mail ${REAL_ADDRESS}" "${REPO_ROOT}" \
    "1: --vault-id ${VAULT_ARG} mail ${REAL_ADDRESS}"
assert_filter "the same label@source without --vault-id is still flagged" \
    "1: use ${VAULT_ARG}" "${REPO_ROOT}" "1: use ${VAULT_ARG}"
assert_filter "a real address AS the --vault-id flag's neighbour word is still flagged" \
    "1: --vault-idx ${REAL_ADDRESS}" "${REPO_ROOT}" "1: --vault-idx ${REAL_ADDRESS}"

# ── the ANCHORS are the load-bearing part, so they get their own cases ────────────────────
#
# The emitter prints "^" + re.escape(uuid) + "$". Without those two anchors the exemption
# becomes a substring match, and every case above STILL PASSES — measured: a variant with
# the anchors dropped ships every case that predates them green, and a green qa-all.bash. (It was
# `passed: 24` when measured, before the three anchor and two escaping cases; reproducing it today
# gives 26 green out of 29.) So the suite proved the
# exemption worked and not that it was tight, which is the only property that matters here.
# Each anchor is held by at least one case below, which is the property that matters and is
# not the same as every case holding both. Measured, naming the fixtures rather than the
# operation because the two read as opposites: dropping only `^` fails UUID_WITH_HEAD alone,
# and dropping only `$` fails UUID_WITH_TAIL and EMBEDDED.
#
# These three are derived from the declared UUID rather than written out, so they grow no
# new address-shaped literal and cannot drift if the declared set changes. Named for where
# the EXTRA text sits, because naming them for the operation reads as the opposite.
UUID_WITH_TAIL="${DECLARED_UUID}pany"           # a longer address the UUID is a strict PREFIX of
UUID_WITH_HEAD="x${DECLARED_UUID}"              # a longer address the UUID is a strict SUFFIX of
# A deeper domain under the same left-hand side. The TLD must be one the scanner does NOT
# already whitelist, or the case proves nothing: a first draft used `.example`, which is
# RFC 2606 reserved and correctly exempt for that reason, so it passed the filter and looked
# like an anchoring hole. See CLAUDE/ExampleValues.md for the reserved set.
EMBEDDED="${DECLARED_UUID}.evil.${RESERVED_TLD}"

# re.escape is the OTHER load-bearing call, and the anchors do not cover it: a near-miss of
# the SAME LENGTH is inside the anchors, so only the escaping can reject it. Substituting a
# letter for an interior dot leaves a string the email pattern still matches, which an
# unescaped `.` would match as a wildcard.
#
# This one IS written out, because the three above cannot carry the property: the declared
# UUID they derive from has no interior dot whose substitution leaves a string the email
# pattern still matches, and a near-miss the pattern does not match is never reached by the
# exemption at all. So unlike them it drifts if that extension ever leaves the vars file. The first
# assertion below is what makes the drift loud: without it the near-miss would keep passing
# on the wrong grounds, because an UNDECLARED UUID's near-miss is flagged either way, and
# the case would prove nothing about escaping while still reporting green.
DOTTED_UUID="appindicatorsupport@rgcjonas.gmail.com"   # exempt: itself a declared UUID
WILDCARD_NEAR_MISS="${DOTTED_UUID/rgcjonas./rgcjonasX}"

assert_filter "the dotted UUID is itself exempt" \
    "" "${REPO_ROOT}" "1: ${DOTTED_UUID}"
assert_filter "a same-length near-miss that only an unescaped dot would match is NOT exempt" \
    "1: ${WILDCARD_NEAR_MISS}" "${REPO_ROOT}" "1: ${WILDCARD_NEAR_MISS}"

assert_filter "a longer address starting with a declared UUID is NOT exempt" \
    "1: ${UUID_WITH_TAIL}" "${REPO_ROOT}" "1: ${UUID_WITH_TAIL}"
assert_filter "an address ending with a declared UUID is NOT exempt" \
    "1: ${UUID_WITH_HEAD}" "${REPO_ROOT}" "1: ${UUID_WITH_HEAD}"
assert_filter "a declared UUID extended by a further domain is NOT exempt" \
    "1: ${EMBEDDED}" "${REPO_ROOT}" "1: ${EMBEDDED}"
# Without a repo root the exemption is simply absent, which is the safe direction:
# the gate errs towards flagging rather than towards allowing.
assert_filter "with no repo root the UUID is flagged, not exempt" \
    "1:      uuid: ${DECLARED_UUID}" "" "1:      uuid: ${DECLARED_UUID}"

# A malformed vars file must HARD FAIL the filter, never quietly yield no exemption and
# let the scan continue: a security gate that could not build its exemption list has not
# passed, it has not run.
BAD_ROOT="${TMPROOT}/bad-root"
mkdir -p "${BAD_ROOT}/vars"
printf 'gnome_shell_extensions: [this, is, not, a, mapping]\n' \
    >"${BAD_ROOT}/vars/gnome-shell-extensions.yml"
if printf '1: x\n' | hook_filter_match_lines "${EMAIL_PAT}" "${BAD_ROOT}" >/dev/null 2>&1; then
    printf 'FAIL: a malformed vars file did NOT fail the filter\n'
    FAILED=$((FAILED + 1))
else
    printf 'PASS: a malformed vars file hard-fails the filter\n'
    PASSED=$((PASSED + 1))
fi

# An absent vars file is not an error — a checkout without one simply gets no exemption.
ABSENT_ROOT="${TMPROOT}/absent-root"
mkdir -p "${ABSENT_ROOT}"
assert_filter "an absent vars file yields no exemption and no error" \
    "1: uuid: ${DECLARED_UUID}" "${ABSENT_ROOT}" "1: uuid: ${DECLARED_UUID}"

# A UUID with a hyphen is exempt and its exemption is a valid ERE (issue #301). Python's
# re.escape writes `-` as `\-`, an undefined escape in POSIX ERE, which GNU grep 3.8+ warns about
# and may one day read differently. Derived from the declared UUID, so no new address literal.
HYPHEN_ROOT="${TMPROOT}/hyphen-root"
HYPHEN_UUID="dash-${DECLARED_UUID}"
mkdir -p "${HYPHEN_ROOT}/vars"
printf 'gnome_shell_extensions:\n  group:\n    - uuid: %s\n' "${HYPHEN_UUID}" \
    >"${HYPHEN_ROOT}/vars/gnome-shell-extensions.yml"
assert_filter "a declared UUID with a hyphen is exempt" \
    "" "${HYPHEN_ROOT}" "1: ${HYPHEN_UUID}"
HYPHEN_STDERR="$(printf '1: %s\n' "${HYPHEN_UUID}" \
    | hook_filter_match_lines "${EMAIL_PAT}" "${HYPHEN_ROOT}" 2>&1 >/dev/null)"
if [[ -z "${HYPHEN_STDERR}" ]]; then
    printf 'PASS: a hyphenated UUID exemption makes grep print nothing on stderr\n'
    PASSED=$((PASSED + 1))
else
    printf 'FAIL: the hyphenated UUID exemption made grep complain: %s\n' "${HYPHEN_STDERR}"
    FAILED=$((FAILED + 1))
fi

# ── unit-name-with-suffix-read-as-email (issue #204) ─────────────────────────────────────
#
# A systemd unit name is exempt (`name@instance.service`), but the exemption was anchored at the
# unit type, so a file NAMED after a template unit (the unit name plus `.golden`, `.j2`, `.in`)
# was refused as an email address. A template's `@` is followed directly by `.`, which no address
# can be (a domain never starts with a dot), so that shape is exempt with any further suffixes.
# Failures here: CLAUDE/QA.md#unit-name-with-suffix-read-as-email.
#
# Assembled from halves, like REAL_ADDRESS: before the fix these were exactly what the hook
# refused, so a literal here would have blocked the commit that added the cases.
UNIT_AT="demo-unit@"
for unitFile in ".service.golden" ".socket.j2" ".timer.in" ".service.golden.orig"; do
    assert_filter "unit-name-with-suffix-read-as-email: a template unit file ${unitFile} is not an email" \
        "" "${REPO_ROOT}" "1:     golden: ${UNIT_AT}${unitFile}"
done
assert_filter "unit-name-with-suffix-read-as-email: a template file does not shield a real address" \
    "1: ${UNIT_AT}.service.golden and ${REAL_ADDRESS}" "${REPO_ROOT}" \
    "1: ${UNIT_AT}.service.golden and ${REAL_ADDRESS}"
# The boundary, deliberately: an INSTANCE unit with a further suffix has a domain-shaped tail
# (`tty1.service.golden`), and so has a real address under a `service` label, so both stay
# flagged. Only the template's `@.` is provably not an address.
assert_filter "unit-name-with-suffix-read-as-email: an instance unit with a suffix is still flagged" \
    "1: ${UNIT_AT}tty1.service.golden" "${REPO_ROOT}" "1: ${UNIT_AT}tty1.service.golden"
assert_filter "unit-name-with-suffix-read-as-email: a real address under a service label is flagged" \
    "1: someone@help.service.${RESERVED_TLD}" "${REPO_ROOT}" "1: someone@help.service.${RESERVED_TLD}"
assert_filter "unit-name-with-suffix-read-as-email: an @. shape that is not a unit type is flagged" \
    "1: ${UNIT_AT}.corp.${RESERVED_TLD}" "${REPO_ROOT}" "1: ${UNIT_AT}.corp.${RESERVED_TLD}"

# ── exempt-token-shields-glued-address ───────────────────────────────────────────────────
#
# The email pattern stops at the next `@`, so an address glued straight onto an exempt name
# splits into an exempt prefix and an orphan `@domain` the pattern does not match. Each case
# glues one; the filter must judge the token with what is glued to it, never the prefix alone.
# Failures here: CLAUDE/QA.md#exempt-token-shields-glued-address.
assert_filter "exempt-token-shields-glued-address: after a template unit file" \
    "1: ${UNIT_AT}.service.${REAL_ADDRESS}" "${REPO_ROOT}" "1: ${UNIT_AT}.service.${REAL_ADDRESS}"
assert_filter "exempt-token-shields-glued-address: after an instance unit" \
    "1: ${UNIT_AT}tty1.service${REAL_ADDRESS}" "${REPO_ROOT}" "1: ${UNIT_AT}tty1.service${REAL_ADDRESS}"
GIT_AT="git@"
assert_filter "exempt-token-shields-glued-address: after a git remote host" \
    "1: ${GIT_AT}host.${REAL_ADDRESS}" "${REPO_ROOT}" "1: ${GIT_AT}host.${REAL_ADDRESS}"
assert_filter "exempt-token-shields-glued-address: a git remote is still exempt" \
    "" "${REPO_ROOT}" "1: url = ${GIT_AT}github.com:org/repo.git"
assert_filter "exempt-token-shields-glued-address: a git remote with a host alias is still exempt" \
    "" "${REPO_ROOT}" "1: url = ${GIT_AT}github.com-work:org/repo.git"

# ── ssh-remote-after-escape-read-as-email (fedora-desktop#613) ────────────────────────────
#
# An ssh remote written in a string literal right after an escape (`"...\ngit@host:repo.git"`)
# took the escape's letter into the token (`ngit@host`), so the `git@` remote exemption did not
# see it. A backslash and one letter before `git@<host>:` end the token there; an address after
# an escape, or `git@` with no `:` path, is still judged as before.
assert_filter "ssh-remote-after-escape-read-as-email: a remote after \\n is not an email" \
    "" "${REPO_ROOT}" "1: []byte(\"local\\x00remote.origin.url\\n${GIT_AT}github.com:\" + repo + \".git\")"
assert_filter "ssh-remote-after-escape-read-as-email: a remote after \\t is not an email" \
    "" "${REPO_ROOT}" "1: \"origin\\t${GIT_AT}github.com:org/repo.git\""
assert_filter "ssh-remote-after-escape-read-as-email: an address after \\n is still flagged" \
    "1: \"to:\\n${REAL_ADDRESS}\"" "${REPO_ROOT}" "1: \"to:\\n${REAL_ADDRESS}\""
assert_filter "ssh-remote-after-escape-read-as-email: an address after \\n ending in : is still flagged" \
    "1: \"to:\\n${REAL_ADDRESS}: hi\"" "${REPO_ROOT}" "1: \"to:\\n${REAL_ADDRESS}: hi\""
assert_filter "ssh-remote-after-escape-read-as-email: an escaped git@ with no : path is still flagged" \
    "1: \"\\n${GIT_AT}corp.${RESERVED_TLD}\"" "${REPO_ROOT}" "1: \"\\n${GIT_AT}corp.${RESERVED_TLD}\""
assert_filter "ssh-remote-after-escape-read-as-email: a letter-glued git@ remote is still flagged" \
    "1: x${GIT_AT}corp.${RESERVED_TLD}:repo.git" "${REPO_ROOT}" "1: x${GIT_AT}corp.${RESERVED_TLD}:repo.git"
assert_filter "ssh-remote-after-escape-read-as-email: a remote does not shield an address on its line" \
    "1: \"\\n${GIT_AT}github.com:o/r.git\" ${REAL_ADDRESS}" "${REPO_ROOT}" \
    "1: \"\\n${GIT_AT}github.com:o/r.git\" ${REAL_ADDRESS}"
assert_filter "ssh-remote-after-escape-read-as-email: a reserved example address is still exempt" \
    "" "${REPO_ROOT}" "1: \"\\nname@example.com\""

# ── a denylist that is there but cannot be read fails the scan (fedora-desktop#293) ───────
#
# The scan used to read the denylist with `done < file`, so a file it could not open ran the
# loop zero times and every commit passed as clean. Run in its own bash, as an account that
# cannot read the file (root reads any file, so as nobody when this runs as root).
UNREAD_DIR="${TMPROOT}/unreadable"
mkdir -p "${UNREAD_DIR}"
cp "${LIB}" "${UNREAD_DIR}/secret-scan.bash"
UNREAD_DL="${UNREAD_DIR}/deny.tsv"
printf 'name\tacme\n' >"${UNREAD_DL}"
cat >"${UNREAD_DIR}/scan.bash" <<'EOF'
source "$1" || exit 90
printf 'acme' | hook_scan_text_for_private "$2"
EOF
chmod 755 "${TMPROOT}" "${UNREAD_DIR}"
chmod 644 "${UNREAD_DIR}/secret-scan.bash" "${UNREAD_DIR}/scan.bash"
chmod 000 "${UNREAD_DL}"
as_reader=()
if [[ "$(id -u)" -eq 0 ]]; then
    as_reader=(setpriv --reuid=65534 --regid=65534 --clear-groups)
fi
"${as_reader[@]}" bash "${UNREAD_DIR}/scan.bash" "${UNREAD_DIR}/secret-scan.bash" "${UNREAD_DL}" \
    >"${TMPROOT}/unread.out" 2>"${TMPROOT}/unread.err"
unread_rc=$?
if [[ "${unread_rc}" -eq 1 ]] && [[ "$(<"${TMPROOT}/unread.err")" == *'cannot be read'* ]]; then
    printf 'PASS: an unreadable denylist fails the scan and is named\n'
    PASSED=$((PASSED + 1))
else
    printf 'FAIL: an unreadable denylist gave status %s: %s\n' "${unread_rc}" "$(cat "${TMPROOT}/unread.err")"
    FAILED=$((FAILED + 1))
fi

# ── a linked worktree is screened with its main checkout's host file (fedora-desktop#313) ──
#
# The host file is gitignored, so a worktree made by a bare `git worktree add` has none of its
# own, and the denylist check was skipped there with an info line. The worktree shares its
# repository with the main checkout, which has the file. Synthetic values only.
WT_MAIN="${TMPROOT}/wt-main"
WT_HOST_DIR="${WT_MAIN}/environment/localhost/host_vars"
mkdir -p "${WT_HOST_DIR}"
git -C "${WT_MAIN}" init -q
git -C "${WT_MAIN}" -c user.name=t -c user.email=t@example.com commit -q --allow-empty -m root
git -C "${WT_MAIN}" worktree add -q "${TMPROOT}/wt-linked"
printf 'user_name: zebrafinch\n' >"${WT_HOST_DIR}/localhost.yml"
wt_rc=0
hook_build_private_denylist "${TMPROOT}/wt-linked" "${TMPROOT}/wt.tsv" || wt_rc=$?
if [[ "${wt_rc}" -eq 0 && $'\n'"$(<"${TMPROOT}/wt.tsv")"$'\n' == *$'\nuser_name\tzebrafinch\n'* ]]; then
    printf 'PASS: a linked worktree builds the denylist from its main checkout\n'
    PASSED=$((PASSED + 1))
else
    printf 'FAIL: a linked worktree gave status %s and %s\n' "${wt_rc}" "$(cat "${TMPROOT}/wt.tsv")"
    FAILED=$((FAILED + 1))
fi
mkdir -p "${WT_MAIN}/copy"
wt_rc=0
hook_build_private_denylist "${WT_MAIN}/copy" "${TMPROOT}/wt.tsv" 2>"${TMPROOT}/wt.err" || wt_rc=$?
if [[ "${wt_rc}" -eq 1 && "$(<"${TMPROOT}/wt.err")" == *'is not the top level'* ]]; then
    printf 'PASS: a copy inside another checkout is refused, not screened with the host file of that checkout\n'
    PASSED=$((PASSED + 1))
else
    printf 'FAIL: a copy inside another checkout gave status %s: %s\n' "${wt_rc}" "$(<"${TMPROOT}/wt.err")"
    FAILED=$((FAILED + 1))
fi
# With GIT_DIR set git calls any directory the top, and git sets it for a hook in a linked worktree.
wt_rc=0
GIT_DIR="${WT_MAIN}/.git" hook_build_private_denylist "${WT_MAIN}/copy" "${TMPROOT}/wt.tsv" 2>"${TMPROOT}/wt.err" || wt_rc=$?
if [[ "${wt_rc}" -eq 1 && "$(<"${TMPROOT}/wt.err")" == *'is not the top level'* ]]; then
    printf 'PASS: a copy inside the repository GIT_DIR names is refused\n'
    PASSED=$((PASSED + 1))
else
    printf 'FAIL: a copy inside the repository GIT_DIR names gave status %s: %s\n' "${wt_rc}" "$(<"${TMPROOT}/wt.err")"
    FAILED=$((FAILED + 1))
fi
rm "${WT_HOST_DIR}/localhost.yml"
wt_rc=0
hook_build_private_denylist "${TMPROOT}/wt-linked" "${TMPROOT}/wt.tsv" || wt_rc=$?
if [[ "${wt_rc}" -eq 2 ]]; then
    printf 'PASS: with no host file in either checkout the check is still the optional skip\n'
    PASSED=$((PASSED + 1))
else
    printf 'FAIL: with no host file anywhere the builder gave status %s\n' "${wt_rc}"
    FAILED=$((FAILED + 1))
fi
mkdir -p "${TMPROOT}/not-a-repo"
wt_rc=0
hook_build_private_denylist "${TMPROOT}/not-a-repo" "${TMPROOT}/wt.tsv" 2>"${TMPROOT}/wt.err" || wt_rc=$?
if [[ "${wt_rc}" -eq 1 ]]; then
    printf 'PASS: a git that cannot name the main checkout fails the check, never skips it\n'
    PASSED=$((PASSED + 1))
else
    printf 'FAIL: outside a repository the builder gave status %s\n' "${wt_rc}"
    FAILED=$((FAILED + 1))
fi

# ── a private-identifier scan that cannot run refuses the commit (fedora-desktop#295) ─────
#
# The hooks read the scanner through `done < <(scan)`, whose status bash never checks, so a
# scan that failed found nothing and the commit passed as clean. The real hooks run in a scratch
# repository with a synthetic host file, the private-names gate stubbed, and a scanner that
# fails: each must refuse, and with the real scanner pre-commit must pass (the control).
HOOK_REPO="${TMPROOT}/hook-repo"
mkdir -p "${HOOK_REPO}/scripts" "${HOOK_REPO}/environment/localhost/host_vars"
git -C "${HOOK_REPO}" init -q
cp -r "${REPO_ROOT}/scripts/git-hooks" "${HOOK_REPO}/scripts/"
printf '#!/bin/bash\nexit 0\n' >"${HOOK_REPO}/scripts/qa-private-names.bash"
chmod 755 "${HOOK_REPO}/scripts/qa-private-names.bash"
cp "${HOOK_REPO}/scripts/qa-private-names.bash" "${HOOK_REPO}/scripts/qa-nested-scratch.bash"
printf '#!/bin/sh\nexec "%s/qa-ccy-version-base.bash" "$@"\n' "${HERE}" >"${HOOK_REPO}/scripts/qa-ccy-version-base.bash"
chmod 755 "${HOOK_REPO}/scripts/qa-ccy-version-base.bash"
printf 'cap = 10\nwarn_days = 3\nfail_days = 7\nexempt = ["F44"]\n' >"${HOOK_REPO}/scripts/branch-policy.toml"
printf 'user_name: zebrafinch\n' >"${HOOK_REPO}/environment/localhost/host_vars/localhost.yml"
printf 'hello\n' >"${HOOK_REPO}/note.txt"
printf 'a message\n' >"${HOOK_REPO}/msg.txt"
git -C "${HOOK_REPO}" add note.txt
hook_rc=0
(cd "${HOOK_REPO}" && bash scripts/git-hooks/pre-commit) >"${TMPROOT}/hook.out" 2>&1 || hook_rc=$?
if [[ "${hook_rc}" -eq 0 ]]; then
    printf 'PASS: with a scan that runs, pre-commit passes a clean change\n'
    PASSED=$((PASSED + 1))
else
    printf 'FAIL: pre-commit refused a clean change (status %s): %s\n' "${hook_rc}" "$(cat "${TMPROOT}/hook.out")"
    FAILED=$((FAILED + 1))
fi

# ── merge-scan-rescans-parent-content (fedora-desktop#613) ────────────────────────────────
#
# A conflicted merge is committed through pre-commit, whose list holds every path the other
# parent changed, so content a parent already holds was judged again (a clean merge, through
# pre-merge-commit, is not scanned at all). A merge's scan covers the lines of each staged file
# that are in neither parent's copy of it: the resolutions. Run in the same scratch repository
# (its synthetic host file feeds the private-identifier half); the merge is concluded and a
# change staged again afterwards, for the cases below.
mgit() {
    GIT_DIR="${HOOK_REPO}/.git" GIT_WORK_TREE="${HOOK_REPO}" \
        git -c core.hooksPath=/dev/null -c user.name=t -c user.email=t@example.com "$@"
}
printf 'base\n' >"${HOOK_REPO}/clash.txt"
mgit add clash.txt && mgit commit -q -m base
mgit checkout -q -b work-b
printf 'side\n' >"${HOOK_REPO}/clash.txt"
printf 'contact %s\nowner zebrafinch\n' "${REAL_ADDRESS}" >"${HOOK_REPO}/landed.txt"
mgit add clash.txt landed.txt && mgit commit -q -m side
mgit checkout -q -
printf 'main\n' >"${HOOK_REPO}/clash.txt"
mgit commit -q -am main
merge_rc=0
mgit merge -q work-b >"${TMPROOT}/merge-start.out" 2>&1 || merge_rc=$?
MERGE_HOOK="${HOOK_REPO}/scripts/git-hooks/pre-commit"
MERGE_OUT="${TMPROOT}/merge.out"
# assert_merge_verdict <label> <pass|refuse> <resolution of clash.txt>
assert_merge_verdict() {
    local label="$1" want="$2" rc=0 ok=""
    printf '%s\n' "$3" >"${HOOK_REPO}/clash.txt"
    mgit add clash.txt
    # As git starts a hook: at the top level of the repository it judges.
    (cd "${HOOK_REPO}" && GIT_DIR="${HOOK_REPO}/.git" GIT_WORK_TREE="${HOOK_REPO}" bash "${MERGE_HOOK}") >"${MERGE_OUT}" 2>&1 || rc=$?
    if [[ "${want}" == pass && "${rc}" -eq 0 ]]; then
        ok=1
    elif [[ "${want}" == refuse && "${rc}" -eq 1 ]]; then
        # grep's 1 (landed.txt not named) is the refusal wanted; an output it cannot read is no verdict.
        local named_rc=0
        grep -q 'landed.txt' "${MERGE_OUT}" || named_rc=$?
        case "${named_rc}" in
            0) ;;
            1) ok=1 ;;
            *) printf 'FAIL: merge-scan-rescans-parent-content: cannot read %s (grep exit %s)\n' "${MERGE_OUT}" "${named_rc}" ;;
        esac
    fi
    if [[ -n "${ok}" ]]; then
        printf 'PASS: merge-scan-rescans-parent-content: %s\n' "${label}"
        PASSED=$((PASSED + 1))
    else
        printf 'FAIL: merge-scan-rescans-parent-content: %s (status %s): %s\n' "${label}" "${rc}" "$(cat "${MERGE_OUT}")"
        FAILED=$((FAILED + 1))
    fi
}
if [[ "${merge_rc}" -eq 1 ]] && mgit rev-parse -q --verify MERGE_HEAD >"${TMPROOT}/merge-head.out"; then
    assert_merge_verdict "content a parent holds is not judged again" pass "resolved"
    assert_merge_verdict "a resolution that adds an address is refused" refuse "resolved ${REAL_ADDRESS}"
    assert_merge_verdict "a resolution that adds a private identifier is refused" refuse "resolved by zebrafinch"
    assert_merge_verdict "a parent's line kept in the resolution is not judged again" pass "main"
else
    printf 'FAIL: merge-scan-rescans-parent-content: the scratch merge did not stop on its conflict (status %s): %s\n' \
        "${merge_rc}" "$(cat "${TMPROOT}/merge-start.out")"
    FAILED=$((FAILED + 1))
fi
mgit commit -q --no-edit
printf 'hello again\n' >>"${HOOK_REPO}/note.txt"
mgit add note.txt

# assert_commit_msg_verdict <pass|refuse> <message> [the reason a refusal must give]
assert_commit_msg_verdict() {
    local want="$1" text="$2" reason="${3:-}" rc=0 gave=1
    printf '%s\n' "${text}" >"${HOOK_REPO}/msg-probe.txt"
    (cd "${HOOK_REPO}" && bash scripts/git-hooks/commit-msg msg-probe.txt) >"${TMPROOT}/hook.out" 2>&1 || rc=$?
    if [[ -n "${reason}" ]] && [[ "$(<"${TMPROOT}/hook.out")" != *"${reason}"* ]]; then
        gave=0
    fi
    if { [[ "${want}" == pass && "${rc}" -eq 0 ]] || [[ "${want}" == refuse && "${rc}" -ne 0 && "${gave}" -eq 1 ]]; }; then
        printf 'PASS: commit-msg gives the %s verdict on %s\n' "${want}" "${text}"
        PASSED=$((PASSED + 1))
    else
        printf 'FAIL: commit-msg wanted %s on "%s", status %s: %s\n' "${want}" "${text}" "${rc}" "$(cat "${TMPROOT}/hook.out")"
        FAILED=$((FAILED + 1))
    fi
}
assert_commit_msg_verdict pass "a clean message about nothing private"
assert_commit_msg_verdict refuse "a message that names zebrafinch"

# ── username-in-filename-false-positive (fedora-desktop#662) ──────────────────────────────
#
# The username-in-filename check refuses two words joined by an underscore, then .token, .key or
# .json. A name a tool fixes (cargo's .rustc_info.json) or the name of a file this public
# repository tracks holds no username, so naming it leaks nothing; a name of the same shape that
# is neither is refused, for that reason. The person-shaped name is built here, so this file
# does not hold it. The tracked names are swept only when this suite runs (a full QA run, or a
# change it names); a message naming a new one is still refused at its own commit.
person_name="kestrel"
person_name+="_moorhen"
username_reason="Specific username in filename"
assert_commit_msg_verdict pass "the last build time is read from .rustc_info.json"
assert_commit_msg_verdict pass "the source commit is read from .cargo_vcs_info.json"
assert_commit_msg_verdict refuse "the key is ${person_name}.token" "${username_reason}"
assert_commit_msg_verdict refuse "the login is in ${person_name}.json" "${username_reason}"
assert_commit_msg_verdict refuse "a longer name, myrustc_info.json" "${username_reason}"
assert_commit_msg_verdict refuse "a name in front, ${person_name}_rustc_info.json" "${username_reason}"
assert_commit_msg_verdict refuse "a name in front, ${person_name}_cargo_vcs_info.json" "${username_reason}"
assert_commit_msg_verdict refuse "a name in front, ${person_name}_matrix_clients.json" "${username_reason}"
# shellcheck source=lib/checked-top.bash
source "${HERE}/lib/checked-top.bash"
checkout_top=$(cd "${REPO_ROOT}" && checked_top test-secret-scan) || exit 2
git -C "${checkout_top}" ls-files >"${TMPROOT}/tracked.txt"
awk -F/ 'match($NF, /([a-z0-9]+_)*[a-z]{3,}_[a-z]{3,}\.(token|key|json)/) { print substr($NF, RSTART, RLENGTH) }' \
    "${TMPROOT}/tracked.txt" | sort -u >"${TMPROOT}/tracked-names.txt"
if [[ -s "${TMPROOT}/tracked-names.txt" ]]; then
    while IFS= read -r tracked_name; do
        assert_commit_msg_verdict pass "the tracked file ${tracked_name} is named"
    done <"${TMPROOT}/tracked-names.txt"
else
    printf 'FAIL: no tracked file name of the username-in-filename shape was found: either the sweep has stopped reading, or the last such file was renamed and this guard should go\n'
    FAILED=$((FAILED + 1))
fi
printf '\nhook_scan_text_for_private() { echo "secret-scan: forced failure" >&2; return 1; }\n' \
    >>"${HOOK_REPO}/scripts/git-hooks/lib/secret-scan.bash"
assert_hook_refuses_failed_scan() {
    local hook="$1" rc=0
    shift
    (cd "${HOOK_REPO}" && bash "scripts/git-hooks/${hook}" "$@") >"${TMPROOT}/hook.out" 2>&1 || rc=$?
    if [[ "${rc}" -ne 0 && "$(<"${TMPROOT}/hook.out")" == *'forced failure'* ]]; then
        printf 'PASS: %s refuses when the private-identifier scan cannot run\n' "${hook}"
        PASSED=$((PASSED + 1))
    else
        printf 'FAIL: %s with a failed scan gave status %s: %s\n' "${hook}" "${rc}" "$(cat "${TMPROOT}/hook.out")"
        FAILED=$((FAILED + 1))
    fi
}
assert_hook_refuses_failed_scan pre-commit
assert_hook_refuses_failed_scan commit-msg msg.txt

# ── the real hook must actually use the word-boundary matcher ────────────────────────────
#
# A structural assertion, because the behaviour above is only reached through this call and
# a future edit could silently drop the flag.
if [[ "$(<"${LIB}")" == *'grep -qwF'* ]]; then
    printf 'PASS: the matcher uses word-boundary fixed-string matching\n'
    PASSED=$((PASSED + 1))
else
    printf 'FAIL: the matcher no longer uses grep -qwF — the regression above can return\n'
    FAILED=$((FAILED + 1))
fi

printf '\npassed: %d   failed: %d\n' "${PASSED}" "${FAILED}"
if [[ "${FAILED}" -gt 0 ]]; then
    printf 'test-secret-scan: FAILED\n'
    exit 1
fi
printf 'test-secret-scan: PASSED\n'
