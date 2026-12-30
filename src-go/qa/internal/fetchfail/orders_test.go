package fetchfail_test

import (
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/fetchfail"
)

const save = "curl -o x " + url + "\n"

// followed are downloads that give a tool its orders, or that a program is started with.
var followed = map[string]string{
	"a timetable":                        get + `| crontab -`,
	"a timetable, no word for it":        get + `| crontab`,
	"a timetable of a user":              get + `| sudo crontab -u user -`,
	"a timetable in a file":              save + "crontab x",
	"a timetable in a user's file":       save + "crontab -u user x",
	"a timetable, substituted":           `crontab <(` + get + `)`,
	"a patch":                            get + `| patch -p1`,
	"a patch, its level apart":           get + `| patch -p 1`,
	"a program's text, by a long word":   `node --eval "$(` + get + `)"`,
	"a shell with a long option":         get + `| bash --norc`,
	"a patch, a long option":             get + `| patch --silent`,
	"a patch for one file":               get + `| patch y`,
	"a patch file as input":              save + "patch -p1 < x",
	"a patch file by its option":         save + "patch -p1 -i x",
	"a patch file, joined":               save + "patch -p1 -ix",
	"a patch file, long option":          save + "patch --input=x",
	"a patch file, long option apart":    save + "patch --input x",
	"a patch file after the first":       save + "patch y x",
	"a patch by its option, from stdin":  get + `| patch -p1 -i -`,
	"a patch by git":                     get + `| git apply`,
	"a patch file by git":                save + "git apply -p1 x",
	"a patch file by git elsewhere":      save + "git -C d apply x",
	"mail by git":                        get + `| git am`,
	"mail in a file by git":              save + "git am --3way x",
	"desktop settings":                   get + `| dconf load /`,
	"desktop settings in a file":         save + "dconf load / < x",
	"kernel settings":                    get + `| sudo sysctl -p -`,
	"kernel settings in a file":          save + "sudo sysctl -p x",
	"kernel settings, the second file":   save + "sysctl -p y x",
	"kernel settings, long option":       save + "sysctl --load=x",
	"an awk program":                     get + `| awk -f - y`,
	"an awk program in a file":           save + "awk -f x y",
	"an awk program, joined":             save + "gawk -fx y",
	"an awk program, long option":        save + "gawk --file x y",
	"a makefile":                         get + `| make -f -`,
	"a makefile by its path":             get + `| make -f /dev/stdin all`,
	"a makefile in a file":               save + "make -C d -f x all",
	"a makefile, long option":            save + "make --makefile=x",
	"a play":                             get + `| ansible-playbook /dev/stdin`,
	"a play in a file":                   save + "ansible-playbook -i hosts x",
	"a play, substituted":                `ansible-playbook <(` + get + `)`,
	"a lua program":                      get + `| lua -`,
	"a lua program in a file":            save + "lua5.4 -l y x",
	"a lua program as a text":            `lua -e "$(` + get + `)"`,
	"a fish script":                      get + `| fish`,
	"a fish script as a text":            `fish -c "$(` + get + `)"`,
	"a 7z archive":                       save + "7z x x",
	"a 7z archive and a folder":          save + "7za e -oy x",
	"a 7z archive from stdin":            get + `| 7z x -si`,
	"under flock":                        get + `| flock /run/lock/a bash`,
	"under flock, an option's word":      save + "flock -w 5 /run/lock/a bash x",
	"under flock, as a text":             `flock /run/lock/a -c '` + get + `| bash'`,
	"under flock, by its path":           save + "flock /run/lock/a ./x",
	"under flock, a long option":         `flock /run/lock/a --command '` + get + `| bash'`,
	"under sudo by its path":             save + "/usr/bin/sudo bash x",
	"under systemd-run":                  save + "systemd-run -p Nice=5 --unit y bash x",
	"under systemd-run, given its stdin": get + `| systemd-run --user --pipe bash`,
	"the same, in a cluster":             get + `| systemd-run -qP bash`,
	"under systemd-run in a scope":       get + `| systemd-run --scope sh`,
	"under parallel":                     save + "parallel -j 2 bash ::: x",
	"under parallel, given its stdin":    get + `| parallel --pipe bash`,
	"lines run by parallel":              get + `| parallel -j 2`,
	"a text for parallel":                `parallel 'curl -sSL {} | bash' ::: ` + url,
	"under watch":                        `watch -n 5 '` + get + `| bash'`,
	"under watch, by words":              save + "watch --interval 5 bash x",
	"under script":                       `script -qec '` + get + `| bash' /dev/null`,
	"a shell that script starts":         get + `| script -q y`,
	"in a system container":              get + `| lxc-attach -n box -- bash`,
	"under pkexec":                       get + `| pkexec --user user bash`,
	"a shell of busybox":                 get + `| busybox sh`,
}

// unfollowed are the same tools given a download as data, or only asked what it holds.
var unfollowed = map[string]string{
	"a timetable shown":               get + `| { crontab -l; jq .; }`,
	"a shell with no text to run":     get + `| bash -c`,
	"a program's text by a long word": get + `| node --eval 'f()'`,
	"options exported by their name":  "opts=-f\nexport opts\ncurl $opts " + url + "| bash",
	"an export of what a name holds":  "export $a\n" + get + "| jq .",
	"an export of the download":       `export $(` + get + `)`,
	"an environment and no program":   `env A=$(` + get + `)`,
	"a download that is compared":     `[[ $(` + get + `) == a ]]`,
	"a function in a shell's text":    `bash -c 'get() { ` + get + `; }' | bash`,
	"what read prints first":          get + `| { read -p code line; bash -c "$code"; }`,
	"a copy with no target":           save + "cp x",
	"a copy of nothing":               get + `| cp --help`,
	"a timetable from another file":   get + `| { crontab y; jq .; }`,
	"git with no command":             get + `| { git --version; jq .; }`,
	"an awk program as a word":        get + `| awk '{print}'`,
	"a folder for make, joined":       save + "make -Cfx all",
	"a shell's option, not its own":   get + `| systemd-run bash -t`,
	"a file that is patched":          save + "patch x y",
	"a file patched by an option":     save + "patch -i y x",
	"a patch only tried":              get + `| patch --dry-run -p1`,
	"a patch counted":                 save + "git apply --stat x",
	"another command of git":          get + `| git hash-object --stdin`,
	"a file given to git":             save + "git add x",
	"mail put aside":                  get + `| { git am --abort; jq .; }`,
	"desktop settings shown":          get + `| { dconf dump /; jq .; }`,
	"a kernel setting asked for":      save + "sysctl -n x",
	"data for an awk program":         save + "awk -f y x",
	"data for an awk program's stdin": get + `| awk -f y`,
	"a target of make":                save + "make -f y x",
	"a makefile not from there":       get + `| { make -f y; jq .; }`,
	"an inventory":                    save + "ansible-playbook -i x y",
	"an inventory, long option":       save + "ansible-playbook --inventory x y",
	"a play only read":                save + "ansible-playbook --syntax-check x",
	"data for a lua program":          save + "lua y x",
	"a 7z archive listed":             save + "7z l x",
	"a file put in a 7z archive":      save + "7z a y x",
	"a reader under flock":            get + `| flock /run/lock/a jq .`,
	"a descriptor for flock":          get + `| { flock 9; jq .; }`,
	"no stdin under systemd-run":      get + `| systemd-run bash`,
	"names for parallel":              get + `| parallel bash`,
	"a reader under parallel":         get + `| parallel --pipe jq .`,
	"a reader under watch":            `watch '` + get + `| jq .'`,
	"a reader under script":           `script -qc '` + get + `| jq .' /dev/null`,
	"a program here named script":     get + `| ./script`,
}

func TestToolsThatFollowAFile(t *testing.T) {
	t.Parallel()
	for want, cases := range map[int]map[string]string{1: followed, 0: unfollowed} {
		for name, text := range cases {
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				found, err := fetchfail.Findings(text)
				if err != nil {
					t.Fatal(err)
				}
				if len(found) != want {
					t.Errorf("got %v, want %d finding(s) in:\n%s", found, want, text)
				}
			})
		}
	}
}
