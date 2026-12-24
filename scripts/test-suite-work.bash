#!/usr/bin/env bash
# test-suite-work.bash — scripts/lib/_suite-work.inc.bash gives a suite a directory of its own
# under untracked/suite-work and clears what killed suites left there (issue #787).
#
# Every case runs against a throwaway root, never this checkout's own untracked/.
# `set -e` is deliberately NOT used: every case runs, and each result is checked.
set -uo pipefail

REPO_ROOT="$(realpath "$(dirname "${BASH_SOURCE[0]}")/..")"
# shellcheck source=scripts/lib/_suite-work.inc.bash
source "$REPO_ROOT/scripts/lib/_suite-work.inc.bash" || exit 1
TMPROOT="$(mktemp -d)" || exit 1
trap 'rm -rf -- "$TMPROOT"' EXIT

passed=0
failed=0
check() {
    if [[ $2 == "$3" ]]; then
        passed=$((passed + 1))
        printf '  PASS  %s\n' "$1"
    else
        failed=$((failed + 1))
        printf '  FAIL  %s\n        want: %q\n        got:  %q\n' "$1" "$2" "$3" >&2
    fi
}
exists() { if [[ -e $1 || -L $1 ]]; then echo yes; else echo no; fi; }
# make ARG...: one call; OUT is its stdout, RC its status.
make() { suite_work_make "$@" >"$TMPROOT/out" 2>"$TMPROOT/err"; RC=$?; OUT="$(<"$TMPROOT/out")"; }

ROOT="$TMPROOT/checkout"
BASE="$ROOT/untracked/suite-work"
mkdir -p "$ROOT" || exit 1

echo "== a directory of its own"
make "$ROOT" test-example
first="$OUT"
check "the first call makes one in a checkout with no untracked/" "0 yes" "$RC $(exists "$first")"
check "  under untracked/suite-work, named for the suite" "$BASE/test-example" "${first%.*}"
make "$ROOT" test-example
check "a second call makes another" "0 yes" "$RC $(if [[ $OUT != "$first" && -d $OUT ]]; then echo yes; fi)"
check "  and leaves the first alone" "yes" "$(exists "$first")"

echo "== what killed suites left"
mkdir -p "$BASE/old.aaaaaa/deep" "$BASE/young.bbbbbb" "$TMPROOT/target" || exit 1
printf 'kept\n' >"$TMPROOT/target/file"
ln -s "$TMPROOT/target" "$BASE/link.cccccc" || exit 1
printf 'x\n' >"$BASE/old-file"
touch -h -d '25 hours ago' "$BASE/old.aaaaaa" "$BASE/link.cccccc" "$BASE/old-file" || exit 1
touch -d '23 hours ago' "$BASE/young.bbbbbb" || exit 1
touch -d '25 hours ago' "$TMPROOT/target" || exit 1
make "$ROOT" test-example
check "an entry older than a day goes" "0 no no" "$RC $(exists "$BASE/old.aaaaaa") $(exists "$BASE/old-file")"
check "a younger one stays" "yes" "$(exists "$BASE/young.bbbbbb")"
check "an old symlink goes" "no" "$(exists "$BASE/link.cccccc")"
check "  and what it points at stays" "yes" "$(exists "$TMPROOT/target/file")"

echo "== failures"
make
check "no argument is refused, with no path" "2 " "$RC $OUT"
make "$ROOT"
check "one argument is refused" "2 " "$RC $OUT"
make "$ROOT" test-example extra
check "three are refused" "2 " "$RC $OUT"
make relative/root test-example
check "a relative root is refused" "2 " "$RC $OUT"
make "$TMPROOT/nowhere" test-example
check "a root that is not there is refused" "2 " "$RC $OUT"
for name in "" ../out a/b "a b" -x .hidden; do
    make "$ROOT" "$name"
    check "the name '$name' is refused" "2 " "$RC $OUT"
done
# A file where the directory belongs fails for every user, root included.
mkdir -p "$TMPROOT/blocked" && printf 'x\n' >"$TMPROOT/blocked/untracked" || exit 1
make "$TMPROOT/blocked" test-example
check "a root it cannot write fails, with no path" "1 " "$RC $OUT"
check "  and says why" "yes" "$(if [[ -s $TMPROOT/err ]]; then echo yes; else echo no; fi)"
mkdir -p "$TMPROOT/linked/untracked" && ln -s "$TMPROOT/target" "$TMPROOT/linked/untracked/suite-work" || exit 1
make "$TMPROOT/linked" test-example
check "a suite-work that is a symlink is refused" "1 " "$RC $OUT"
check "  and nothing is removed through it" "yes" "$(exists "$TMPROOT/target/file")"
# A stand-in rm that refuses fails for every user; an unwritable directory would not stop root.
mkdir -p "$TMPROOT/bin" "$BASE/stuck.dddddd" && touch -d '25 hours ago' "$BASE/stuck.dddddd" || exit 1
cat >"$TMPROOT/bin/rm" <<'EOF' || exit 1
#!/usr/bin/env bash
echo "rm: cannot remove $*" >&2
exit 1
EOF
chmod +x "$TMPROOT/bin/rm" || exit 1
PATH="$TMPROOT/bin:$PATH" make "$ROOT" test-example
check "an old entry that cannot be removed stops the suite, with no path" "1 " "$RC $OUT"
check "  and names the entry" "1" "$(grep -c 'rm: cannot remove .*/stuck.dddddd' "$TMPROOT/err")"
check "  and says what to do" "1" "$(grep -c 'remove by hand' "$TMPROOT/err")"

printf '\npassed: %d failed: %d\n' "$passed" "$failed"
((failed == 0))
