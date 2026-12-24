#!/usr/bin/env bash
# Fixture for the rule probe-exit-read-as-answer-shell (CLAUDE/QA.md): shapes it must pass.
# No line here may be reported. Not a script anyone runs.
set -euo pipefail

user=u unit=u.service key=k file=/f vm=v pid=1 dir=/d

# A builtin run directly: its only non-zero is its answer.
if ! command -v pipx >/dev/null; then
	echo "pipx not installed"
fi
if [[ -d "$dir" ]] || test -e "$file"; then
	echo "present"
fi

# The probe's failure stops the script: no failure is read as an answer.
pgrep -x rclone >/dev/null || exit 1
if ! systemctl is-active --quiet "$unit"; then
	echo "ERROR: $unit is not active" >&2
	exit 1
fi
grep -q "$key" "$file" || die "no $key in $file"
sudo -n test -d "$dir" || return 1

# The exit narrowed to the program's own codes.
rc=0
pgrep -x rclone >/dev/null || rc=$?
case "$rc" in
	0) echo "running" ;;
	1) echo "not running" ;;
	*) exit "$rc" ;;
esac
status=0
grep -q "$key" "$file" || status=$?

# grep on a here-string or on text the script holds: grep's 1 is its only "no".
listing=$(VBoxManage list vms)
if grep -q "\"$vm\"" <<<"$listing"; then
	echo "imported"
fi
if printf '%s\n' "$listing" | grep -q "$vm"; then
	echo "imported"
fi
if echo "$listing" | grep -q "$vm"; then
	echo "imported"
fi

# A capture under errexit and pipefail, alone in an assignment: a failed producer stops it.
count=$(docker images -q | wc -l)

# A stated default, not a negative answer.
cols=$(tput cols) || cols=80

# A file read at a revision whose failure stops the script, and a git show of a commit, which
# asks for no path that could be absent.
at_base=$(git show "$key:$file")
git show "$key:$file" >"$dir/base" || exit 1
if git show --stat "$key"; then
	echo "$at_base"
fi

# id with no user operand reports on the calling process: no answer "absent" to misread.
printf '%s\n' "$(id -u):$(id -gn)" >&2

# A plain command, no probe, whose failure is reported as a failure.
if ! cp "$file" "$dir/"; then
	echo "ERROR: copy failed" >&2
	exit 1
fi

# The probe's output read for its own answer, its stderr captured beside it.
if ! out=$(sudo -u "$user" systemctl --user is-active "$unit" 2>&1); then
	case "$out" in
		inactive | failed) echo "not running" ;;
		*) exit 1 ;;
	esac
fi

# firewall-cmd's query split by its code and its words: only "1 no" is the answer "not in force".
rc=0
answer=$(sudo firewall-cmd --query-rich-rule="$key") || rc=$?
case "$rc $answer" in
	"0 "*) echo "in force" ;;
	"1 no") echo "not in force" ;;
	*) exit 3 ;;
esac

# A negative path that ends the run with only a diagnostic on stderr gives no answer to misread.
if ! systemctl --user is-active --quiet "$unit"; then
	echo "rdt: $unit is off or cannot be asked" >&2
	exit 1
fi

# kill -0 whose failure is reported, not read as gone.
kill -0 "$pid" || exit 1

# A pipeline that only rewrites text the script holds: no stage looks outside the script.
[ "$(printf '%s' "$key" | sha256sum | cut -d ' ' -f 1)" = "$file" ] && echo same
printf '%s\n' "$(tr -d ' ' <<<"$key" | head -n 1)" >&2

# A bare return after the probe hands its own non-zero on; after a negated probe it says 1.
check_unit() {
	systemctl is-enabled --quiet "$unit" || return
	if ! systemctl is-active --quiet "$unit"; then
		return 1
	fi
	echo "$unit"
}

# A function whose list ends in a command that is not a probe answers with that command.
listing() {
	flatpak list --app --columns=ref || exit 1
}
refs=$(listing)

# A loop that skips on a builtin test skips on the answer alone.
for f in "$dir"/*; do
	[[ -f "$f" ]] || continue
	echo "$f"
done

# A grep of one file as the actual of an equality check against a non-empty literal: a grep that
# cannot read the file prints nothing, which the check rejects.
check() {
	local name=$1 want=$2
	if [ "$want" = "$3" ]; then
		echo "PASS $name"
	else
		echo "FAIL $name" >&2
	fi
}
check "names the play" "1" "$(grep -c 'play' "$file")"
check "not rebuilt" "0" "$(grep -c 'rebuilt' "$file")"
check "the tag line" "TAG 1" "$(grep '^TAG' "$file")"

# A heredoc that is data, not a script the code runs: a config file written by cat, a program's
# input, the stdin of a shell given its script by -c, text captured and only printed, Python.
cat >"$file" <<'EOF'
if ! pgrep -x rclone >/dev/null; then echo "not running"; fi
EOF
wc -l <<'EOF' >&2
if ! rpm -q foo; then echo "not installed"; fi
EOF
bash -c 'cat >"$1"' bash "$file" <<'EOF'
if ! pgrep -x rclone >/dev/null; then echo "not running"; fi
EOF
shown="$(
	cat <<'EOF'
if getent passwd u >/dev/null; then echo "exists"; fi
EOF
)"
python3 - "$file" <<'EOF'
import sys
EOF

printf '%s\n' "$status" "$count" "$cols" "$refs" "$shown" >&2
