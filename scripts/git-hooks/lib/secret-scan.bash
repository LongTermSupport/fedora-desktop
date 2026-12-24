#!/bin/bash
# Shared secret-scanning helpers for the git hooks. SOURCE this; do not run it.
#
# `pre-commit` (staged file content) and `commit-msg` (the message) must agree
# on what counts as a private identifier. They did not: pre-commit ran the
# static patterns AND the localhost.yml denylist, while commit-msg ran only the
# static patterns and then printed "✓ Commit message looks clean". So an alias,
# a hostname or a service username with no static pattern was rejected in a
# staged FILE and accepted in a commit MESSAGE — the worse of the two, because
# a file leak is fixed by editing before the push and a commit message cannot
# be fixed by a follow-up commit at all.
#
# The two hooks also disagreed about whitelisting: pre-commit filters per TOKEN
# (Plan 00081), commit-msg still filtered per LINE, so `git@github.com` sharing
# a line with a real address deleted the address along with it. One
# implementation, sourced twice, is what stops the pair drifting again.
#
# Provides:
#   hook_filter_match_lines <pattern>          stdin: N:line -> stdout: survivors
#   hook_build_private_denylist <root> <out>   0 = built, 2 = no localhost.yml
#   hook_scan_text_for_private <denylist>      stdin: text -> stdout: FIELD names
#
# Values from localhost.yml are NEVER printed by anything here. Matches are
# reported by their source FIELD NAME only.

# grep -v that distinguishes "nothing left" (exit 1) from "grep itself broke"
# (exit >= 1). Collapsing the two would turn a bad regex into an empty result,
# which reads as "no leak found" — the exact defect class this file exists for.
#
# The status is captured WHERE IT IS PRODUCED. Written first as
# `if out=$(grep "$@"); then ...; fi` followed by `rc=$?`, which reads the
# status of the *if statement* — zero whenever no branch ran — so the `rc > 1`
# arm below was unreachable and every grep error would have been reported as
# "nothing matched". Found by this repo's own bash-status-after-block rule,
# inside the fix for the sibling defect class.
_hook_grep_v() {
    local out rc=0
    out=$(grep "$@") || rc=$?
    if [ "$rc" -eq 0 ]; then
        printf '%s' "$out"
        return 0
    fi
    if [ "$rc" -gt 1 ]; then
        echo "ERROR: whitelist filter failed (grep exit $rc): $*" >&2
        return 2
    fi
    return 1
}

# Keep a line only if at least one of its matching TOKENS is not whitelisted.
#
# Per TOKEN, never per line. CLAUDE/PlanTriage.md states the rule — "Redact by
# substitution, never by dropping anchored lines", learned from a real leak in
# Plan 00066 — and both hooks were doing the opposite: one legitimate reference
# on a line deleted the whole line, real identifier included.
#
# $1 = token regex (ERE). Remaining args = whitelist regexes applied to the
# tokens; prefix one with `i:` to match case-insensitively.
hook_keep_unwhitelisted() {
    local token_re="$1"
    shift
    local line masked tokens left w rc flags
    while IFS= read -r line; do
        if [ -z "$line" ]; then
            continue
        fi
        # Bracketed placeholders need their surrounding context to be
        # recognisable, so they are masked before tokens are extracted. An ssh remote right
        # after a string escape (`\ngit@host:repo`) is split from the escape's letter, so its
        # token is `git@host` for the exemptions to judge, not `ngit@host` (issue #613).
        masked=$(printf '%s' "$line" \
            | awk '{ while (match($0, /\\[A-Za-z]git@[A-Za-z0-9.-]+:/)) $0 = substr($0, 1, RSTART + 1) " " substr($0, RSTART + 2); gsub(/<[^>]*@[^>]*>/, "<PH>");
                     gsub(/\{\{[^}]*@[^}]*\}\}/, "{{PH}}"); gsub(/(^|[ \t])--vault-id[= ][^ \t]+/, " --vault-id VID"); print }')
        if ! tokens=$(printf '%s' "$masked" | grep -oE -- "$token_re"); then
            continue
        fi
        left="$tokens"
        for w in "$@"; do
            if [ -z "$left" ]; then
                break
            fi
            flags=-vE
            [[ $w == i:* ]] && flags=-viE w=${w#i:}
            left=$(printf '%s' "$left" | _hook_grep_v "$flags" -- "$w") || rc=$?
            if [ "${rc:-0}" -eq 2 ]; then
                return 1
            fi
            rc=0
        done
        if [ -n "$left" ]; then
            printf '%s\n' "$line"
        fi
    done
    # The loop's last statement returns non-zero whenever the final line IS
    # whitelisted, which under `set -e` would abort the caller's command
    # substitution with no output at all — a security gate dying silently on
    # clean input. Plan 00081 shipped that bug once already.
    true
}

# GNOME Shell extension UUIDs are shaped exactly like email addresses —
# `<name>@<author-domain>` — so the email pattern flags every one of them and the
# repo cannot name the extensions it deploys. No worked example is written out
# here: a real UUID would make this file committable only for as long as that
# extension stays declared, and an illustrative fake one would be a genuine
# address-shaped literal this very function has no reason to exempt.
# The exemption is DERIVED from vars/gnome-shell-extensions.yml rather
# than hand-kept here, so adding an extension is one edit and not two — and only
# a value under a `uuid` key in that one tracked, reviewed file is ever exempt.
#
# $1 = repo root. Prints one anchored whole-token ERE per UUID.
# Non-zero = hard failure: a gate that could not build its exemption list has not
# passed, it has not run.
hook_extension_uuid_allowlist() {
    local repo_root="$1"
    local yml="$repo_root/vars/gnome-shell-extensions.yml"

    if [ ! -f "$yml" ]; then
        return 0
    fi

    python3 - "$yml" <<'PYEOF'
import re
import sys

import yaml

with open(sys.argv[1]) as handle:
    document = yaml.safe_load(handle) or {}

groups = document.get("gnome_shell_extensions") or {}
if not isinstance(groups, dict):
    raise SystemExit("gnome_shell_extensions must be a mapping of groups")

for entries in groups.values():
    for entry in entries or []:
        uuid = entry.get("uuid") if isinstance(entry, dict) else None
        if not isinstance(uuid, str) or not uuid:
            continue
        # Anchored whole-token literal, so no address rides along on a UUID's coat-tails.
        # Escaped for grep's ERE, not by re.escape (its `\-` is undefined in ERE).
        print("^" + re.sub(r"([.\[\]{}()\\*+?^$|])", r"\\\1", uuid) + "$")
PYEOF
}

# Apply the whitelist appropriate to a sensitive-pattern regex.
# stdin: `N:content` match lines. stdout: the lines that still look like leaks.
# $1 = pattern. $2 = repo root (optional; without it the derived GNOME extension
# UUID exemption is simply not applied, so the gate errs towards flagging).
hook_filter_match_lines() {
    local pattern="$1" repo_root="${2:-}"
    case "$pattern" in
        *@*)
            local extension_res=() extension_list
            if [ -n "$repo_root" ]; then
                if ! extension_list=$(hook_extension_uuid_allowlist "$repo_root"); then
                    echo "ERROR: could not build the GNOME extension UUID allowlist from" \
                        "$repo_root/vars/gnome-shell-extensions.yml" >&2
                    return 1
                fi
                if [ -n "$extension_list" ]; then
                    mapfile -t extension_res <<<"$extension_list"
                fi
            fi
            # A unit name ends at its type; a template's `@.` (never an address) may carry
            # further suffixes, a file named after it (CLAUDE/ExampleValues.md). The token
            # takes whatever is glued on after a further `@`, so an exemption judges it whole
            # and an address glued to an exempt name is refused with it (CLAUDE/QA.md#exempt-token-shields-glued-address).
            hook_keep_unwhitelisted "${pattern}(@[A-Za-z0-9.@-]*)?" \
                'i:@([A-Za-z0-9-]+\.)*example\.(com|org|net)$' \
                'i:@[A-Za-z0-9.-]+\.(example|test|invalid|localhost)$' \
                '^git@[A-Za-z0-9.-]+$' \
                '@[A-Za-z0-9_.:-]+\.(service|socket|timer|target|mount|path|slice|scope|device|swap|automount)$|@\.(service|socket|timer|target|mount|path|slice|scope|device|swap|automount)(\.[A-Za-z0-9_-]+)*$' \
                ${extension_res[@]+"${extension_res[@]}"}
            ;;
        */home/*)
            # The token regex is widened by `(files)?` so a repo path
            # (files/home/...) is visible in the token itself — a whole-line
            # filter is what let a placeholder home path shield a real one.
            #
            # `etc` is not a username: the hooks daemon generates
            # .claude/HOOKS-DAEMON.md containing "rooted at ``/``/home/etc", a
            # backtick-mangled rendering of the dangerous-roots list. Without it
            # every daemon-upgrade commit is blocked. Deliberately narrow — a
            # system directory that can never be a home directory. `root` is NOT
            # listed.
            hook_keep_unwhitelisted '(files)?/home/[a-z][a-z0-9_-]{2,}[^}]' \
                '^files/home/(bashrc-includes|[a-z-]+)' \
                '/home/(ansible|runner|deploy|build|user|etc)\b'
            ;;
        *credential* | *token*)
            # Besides the placeholders, an exact name that cannot hold a username passes (issue
            # #662): one a tool fixes (cargo's rustc_info.json and cargo_vcs_info.json), or a file
            # this repository tracks (matrix_clients.json). The token takes every word joined to
            # the name by an underscore, so a person's name in front of one is judged with it and
            # refused, and each exception is a whole name. test-secret-scan.bash fails on a
            # tracked name of this shape not listed here: first ask whether it is a person's name,
            # and if so the file itself is the leak to remove; list it only if it cannot be.
            hook_keep_unwhitelisted \
                '([a-z0-9]+_)*[a-z]{3,}_[a-z]{3,}\.(token|key|credential|json)[a-z]*(\(\))?' \
                '\.(keys|values|items)\(\)$' \
                '^(example_|test_|sample_|demo_|(rustc_info|cargo_vcs_info|matrix_clients)\.json$)' \
                '(user_name|company_name)'
            ;;
        *)
            cat
            ;;
    esac
}

# Build the private-identifier denylist from the gitignored localhost.yml.
# $1 = repo root, $2 = output file (one "FIELD<TAB>TOKEN" line per identifier).
# Returns 0 built, 2 localhost.yml absent (caller skips ONLY this check),
# 1 hard failure (caller must abort — a security gate that cannot build its
# denylist has not passed, it has not run).
hook_build_private_denylist() {
    local repo_root="$1" outfile="$2"
    local yml="$repo_root/environment/localhost/host_vars/localhost.yml"
    local allow="$repo_root/.claude/public-token-allowlist.yml"

    # Python's status is the function's: 0 built, 2 no host file in this checkout or the main one.
    python3 - "$yml" "$allow" "$repo_root" > "$outfile" <<'PYEOF' || return "$?"
import os
import subprocess
import sys
import yaml


class VaultTag:
    """Marker so !vault-encrypted values can be skipped, never emitted."""


def _vault(loader, node):
    return VaultTag()


yaml.SafeLoader.add_constructor("!vault", _vault)

yml_path, allow_path, root = sys.argv[1:4]
if not os.path.isfile(yml_path):
    # Gitignored, so a linked worktree has none: read its main checkout's (fedora-desktop#313, #752).
    git = ["git", "-C", root, "rev-parse", "--path-format=absolute", "--show-toplevel", "--git-common-dir"]
    # git sets GIT_DIR for a hook in a linked worktree, and then calls any directory the top.
    env = {k: v for k, v in os.environ.items() if k not in ("GIT_DIR", "GIT_WORK_TREE")}
    top, common = subprocess.run(git, check=True, capture_output=True, text=True, env=env).stdout.splitlines()
    if not os.path.samefile(top, root):
        sys.exit(f"{root} is not the top level of the work tree git finds there ({top})")
    yml_path = os.path.join(common, "..", os.path.relpath(yml_path, root))
    if not os.path.isfile(yml_path):
        sys.exit(2)

with open(yml_path) as fh:
    data = yaml.safe_load(fh) or {}

allow = set()  # public-by-design tokens, subtracted case-insensitively
try:
    with open(allow_path) as fh:
        adoc = yaml.safe_load(fh) or {}
    for tok in (adoc.get("public_tokens") or []):
        if isinstance(tok, str):
            allow.add(tok.strip().lower())
except FileNotFoundError:
    pass

out = {}  # token -> source field name


def add(field, value):
    if isinstance(value, VaultTag) or value is None:
        return
    s = str(value).strip()
    if len(s) < 4 or s.lower() in allow:
        return
    out.setdefault(s, field)


for field in ("user_email", "user_name"):  # top-level identity scalars
    if field in data:
        add(field, data[field])


def harvest_identity_map(field, mapping):
    """Collect KEYS and string VALUES from an identity mapping."""
    if not isinstance(mapping, dict):
        return
    for k, v in mapping.items():
        add(field, k)
        if isinstance(v, dict):
            harvest_identity_map(field, v)
        elif isinstance(v, list):
            for item in v:
                add(field, item)
        else:
            add(field, v)


# Singular and plural spellings, so every *_accounts / *_usernames key is harvested.
IDENTITY_SUFFIXES = (
    "_username", "_usernames",
    "_account", "_accounts",
    "_persona", "_personas",
    "_login", "_logins",
)

for field, value in data.items():
    if field in ("github_accounts", "project_personas"):
        harvest_identity_map(field, value)
    elif field.endswith(IDENTITY_SUFFIXES):
        if isinstance(value, dict):
            harvest_identity_map(field, value)
        elif isinstance(value, list):
            for item in value:
                add(field, item)
        else:
            add(field, value)

for token, field in out.items():
    sys.stdout.write(f"{field}\t{token}\n")
PYEOF
}

# Scan text (stdin) for denylisted identifiers.
# $1 = denylist file. stdout: the source FIELD name of each identifier found,
# deduplicated — never the value.
hook_scan_text_for_private() {
    local denylist="$1"
    local text field token denylist_fd
    text=$(cat)

    if [ ! -s "$denylist" ] || [ -z "$text" ]; then
        return 0
    fi

    local -A seen=()
    if ! exec {denylist_fd}<"$denylist"; then
        echo "secret-scan: the denylist $denylist cannot be read, so nothing can be checked against it" >&2
        return 1
    fi
    while IFS=$'\t' read -r -u "$denylist_fd" field token; do
        if [ -z "$token" ] || [ -n "${seen[$field]:-}" ]; then
            continue
        fi
        # -w, not a bare substring match. A short identity token matches inside longer,
        # unrelated words otherwise, and that is not theoretical: a 5-character
        # lastpass_accounts entry matched inside a company name that this repo already
        # documents in CLAUDE/PlanScriptStandards.md and CLAUDE/Plan/_planlib.inc.bash, so
        # every commit touching either tracked file was rejected with no way to comply.
        #
        # A gate that cannot be satisfied gets bypassed with --no-verify, which is strictly
        # worse than a gate that is precise. -w keeps every real case: an identity value in
        # YAML, in a path, in a URL, or in an email is always bounded by a non-word character.
        # What it gives up is a token glued INSIDE a longer word with no boundary, which is
        # not a shape leaked identifiers take.
        # A here-string, never `printf | grep -q`: grep stops at the first match, the printf
        # still writing large text dies of SIGPIPE, and under pipefail a hit read as a miss.
        if grep -qwF -- "$token" <<<"$text"; then
            seen[$field]=1
            printf '%s\n' "$field"
        fi
    done
    exec {denylist_fd}<&-
}
