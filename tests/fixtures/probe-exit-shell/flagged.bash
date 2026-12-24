#!/usr/bin/env bash
# Fixture for the rule probe-exit-read-as-answer-shell (CLAUDE/QA.md). Every line marked
# "# finding" must be reported, and no other line. clean.bash holds the shapes it must pass.
# Not a script anyone runs. It sets no pipefail, so a pipeline's status is its last stage's.

user=u root=/r ctr=c mnt=/m unit=u.service key=k file=/f vm=v login=l id=i repo=/r name=n
net=n pid=1

# A probe whose own failure reads as "not running": pgrep exits 2 or 3 when it cannot look.
if ! pgrep -f akmods >/dev/null; then # finding
	echo "not building"
fi

# The bash twin of the originating Go instance: sudo's own 1 reads as "not installed".
if ! sudo -u "$user" -H bash -lc "command -v pipx" >/dev/null 2>&1; then # finding
	echo "pipx not installed for $user, skipping"
fi

# A carried test: sudo -n's 1 (a password needed) reads as "absent".
if ! sudo -n test -d "$root"; then # finding
	echo "absent"
fi

# A probe in a podman exec: an exec that cannot run reads as "flag absent".
if podman exec "$ctr" test -e /flag; then # finding
	echo "present"
fi

# A14: ssh-add -l's 1 (an agent with no keys) and 2 (no agent) read the same.
if ! ssh-add -l >/dev/null 2>&1; then # finding
	echo "start an agent"
fi

# A7: grep's 2 (the file missing or unreadable) reads as "not configured".
if ! grep -q NVM_DIR "$HOME/.bashrc"; then # finding
	echo 'export NVM_DIR' >>"$HOME/.bashrc"
fi

# H14: mountpoint's own failure reads as "not mounted"; the unmount is skipped.
mountpoint -q "$mnt" && umount "$mnt" # finding

# A skipped action: systemctl that cannot answer reads as "not enabled".
if systemctl is-enabled --quiet "$unit"; then # finding
	systemctl disable --now "$unit"
fi

# A probe that waits on a process: a pgrep error ends the wait as "gone".
while pgrep -x rclone >/dev/null; do # finding
	sleep 1
done

# A probe read as yes or no in a test capture.
answer=$(grep -qF "$key" "$file" && echo yes || echo no) # finding

# VBoxManage, A9, F2: a listing piped into grep -q; a failed listing is "no match".
if VBoxManage list vms | grep -q "\"$vm\""; then # finding
	echo "imported"
fi

# A9: gh auth status's failure reads as every account needing auth.
status=$(gh auth status 2>&1 | grep -q "$login" && echo authenticated || echo needs_auth) # finding

# A13: lpass's failure reads as "Not logged in".
lpass status 2>&1 | grep -oP 'Logged in as \K.*' || echo "Not logged in" # finding

# A12: modinfo that could not run reads as no module.
version=$(modinfo -F version nvidia 2>/dev/null || echo NONE) # finding

# A11's docker stop: a stop that failed reads as "already stopped".
docker stop "$id" || echo "already stopped" # finding

# F7: any failure of the helper reads as "no alias", and plain git runs.
if ! detected=$(_git-account-helper detect 2>/dev/null); then # finding
	detected=""
fi

# A failure turned into a value with ||.
url=$(git -C "$repo" config --get remote.origin.url 2>/dev/null) || url="" # finding

# F7a: ls-remote's failure is lost in the pipe, and the empty ref reads as "no HEAD".
ref=$(git ls-remote --symref origin HEAD 2>/dev/null | awk '/^ref:/ {print $2}') # finding

# A11's counts, F6: a failed listing counts as 0.
images=$(docker images -q | wc -l) # finding

# H7: a tmux failure gives 0 clients, and the status is lost in the argument.
test "$(tmux list-clients | wc -l)" -gt 1 && tmux detach-client -a # finding

# H1: sudo's or lxc-info's failure reads as "not running"; the stop is skipped.
[ "$(sudo lxc-info -n "$name" -s 2>/dev/null | awk '{print $2}')" = RUNNING ] && lxc-stop -n "$name" # finding

# H4: a failed inspect reads as 0 containers.
count=$(podman network inspect "$net" --format '{{len .Containers}}' 2>/dev/null) || count=0 # finding

# A file read at a revision or from the index: git's 128 is "no such path" and every other
# failure alike, so a repository git cannot read is "the file is not there".
if at_base=$(git show "$ref:$file" 2>/dev/null); then # finding
	echo "$at_base"
fi
staged=$(git -C "$repo" show ":$file" 2>/dev/null) || staged="" # finding
if ! git cat-file blob "HEAD:$file" >/dev/null 2>&1; then # finding
	echo "not committed"
fi

# A pipeline whose stage reads a file: a file it cannot read is counted as none.
printf '%s\n' "$(awk '/x/' "$file" | wc -l)" >&2 # finding
[ "$(tr -d '\n' <"$file" | sha256sum | cut -d ' ' -f 1)" = "$key" ] && echo same # finding

# A probe in a function under set -e is still read by its caller's if.
is_running() {
	systemctl is-active --quiet "$1" # finding
}

# A carried command -v under runuser.
runuser -u "$user" -- sh -c 'command -v rustup' >/dev/null || echo "rustup not installed, skipping" # finding

# kill -0's 1 is "no such process" and "not permitted" alike.
if ! kill -0 "$pid" 2>/dev/null; then # finding
	echo "gone"
fi

# getent's 2 is "not found", but ! reads its 1 and 3 the same.
if ! getent passwd "$name" >/dev/null; then # finding
	useradd "$name"
fi

# A failed switch skips the account, as if it had none to map (the independent search's H10).
for login in a b; do
	gh auth switch --user "$login" 2>/dev/null || continue # finding
	echo "$login"
done

# A bare return in the then of a negated probe returns 0: "not mounted" is a success (H14).
unmount_it() {
	if ! mountpoint -q "$mnt" 2>/dev/null; then # finding
		return
	fi
	umount "$mnt"
}

# A function that answers with a probe's exit is a probe at each call, its capture included
# (H21: the capture is an argument of another function).
app_refs() {
	flatpak list --app --columns=ref # finding
}
has_line() { [[ $'\n'"$1"$'\n' == *$'\n'"$2"$'\n'* ]]; }
if ! has_line "$(app_refs)" "$ref"; then # finding
	flatpak install "$ref"
fi

# A function's last list ends in a carried test (the search's H23 at m3:215).
present() {
	[[ "$user" == enabled ]] || sudo -n test -e "$root/$1" # finding
}

# A function whose output is its answer, from a probe through a pipeline with no pipefail
# (E2: a failed `gh auth status` gives an empty default account).
default_account() {
	gh auth status 2>&1 | grep "Active account: true" -B1 | awk '{print $2}' # finding
}

# The same answer from one branch of the function's last if (E2 as the play writes it).
get_default() {
	if [[ -f "$file" ]]; then
		cat "$file"
	else
		gh auth status 2>&1 | grep "Active account: true" -B1 | awk '{print $2}' # finding
	fi
}

# id with a user operand asks whether the user exists: id's own failure reads as "no such user".
if ! id "$name" >/dev/null 2>&1; then # finding
	echo "no such user"
fi

# A listing of remotes read through a function's capture (H21's llb_user_remotes).
user_remotes() {
	flatpak remotes --user --columns=name # finding
}
if has_line "$(user_remotes)" "$name"; then # finding
	flatpak remote-delete --user "$name"
fi

# `command git` runs git: a failed listing reads as "not a remote name" (E1).
if ! command git remote | grep -qxF -- "$name"; then # finding
	echo "not a remote"
fi

# firewall-cmd's query says 0 or 1, but sudo's own refusal is 1 and firewalld not running is
# its own failure: either reads as "the rule is not in force", and the rule is added or left
# open (issue #754).
if ! sudo firewall-cmd --query-rich-rule="$key" >/dev/null; then # finding
	sudo firewall-cmd --add-rich-rule="$key" >/dev/null
fi
if sudo firewall-cmd --query-rich-rule="$key" >/dev/null; then # finding
	sudo firewall-cmd --remove-rich-rule="$key" >/dev/null
fi

# The negative path prints the negative answer and ends with the script's own "no": the run
# ends, but a probe that could not look is reported as "off" (issue #754's status).
service_on() {
	systemctl --user is-active --quiet "$unit" # finding
}
case "$name" in
status)
	if service_on; then # finding
		echo "ON"
		exit 0
	else
		echo "OFF"
		exit 1
	fi
	;;
esac

# An equality check that a failed grep can pass: an empty expected text, a count piped into
# grep -c (a failed producer counts 0), and a numeric comparison (empty reads as 0).
check() {
	if [ "$2" = "$3" ]; then
		echo "PASS $1"
	else
		echo "FAIL $1" >&2
	fi
}
count_is() {
	if [[ "$2" -eq "$3" ]]; then
		echo "PASS $1"
	else
		echo "FAIL $1" >&2
	fi
}
check "nothing switched" "" "$(grep '^switch' "$file")" # finding
check "none counted" "0" "$(grep -v x "$file" | grep -c y)" # finding
count_is "none" "0" "$(grep -c x "$file")" # finding

# A script held as heredoc text and run elsewhere is judged as a script (S11): captured and
# handed to a guest's sh -c through a wrapper, fed to a shell in a container, to ssh, piped into
# sudo bash, read into a variable and fed as a here-string, and a stub written with a shebang.
GUEST_PREPARE="$(
	cat <<'EOF'
set -eu
if getent passwd "$1" >/dev/null; then # finding
	exit 1
fi
EOF
)"
in_guest "$vm" root sh -c "${GUEST_PREPARE}" sh "$user"
lxc-attach -n "$vm" -- bash -s -- "$unit" <<'EOF'
if ! systemctl is-active --quiet "$1"; then # finding
	echo "not running"
fi
EOF
ssh -o BatchMode=yes "$vm" <<'EOF'
rpm -q "$key" >/dev/null || echo "not installed" # finding
EOF
cat <<'EOF' | sudo bash
pgrep -x rclone >/dev/null || echo "not running" # finding
EOF
read -r -d '' guest_check <<'EOF' || [[ -n "$guest_check" ]]
if ! pgrep -x rclone >/dev/null; then echo "not running"; fi # finding
EOF
podman exec -i "$vm" sh <<<"$guest_check"
cat >"$root/stub" <<'EOF'
#!/usr/bin/env bash
if ! rpm -q "$1" >/dev/null; then echo "not installed"; fi # finding
EOF

printf '%s\n' "$answer" "$status" "$version" "$detected" "$url" "$ref" "$images" "$count" "$staged" >&2
