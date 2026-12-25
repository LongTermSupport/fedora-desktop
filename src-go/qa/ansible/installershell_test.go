package ansible

import (
	"os"
	"strings"
	"testing"
	"testing/fstest"
)

const looksUp = "git -C \"$1\" log\n"

func installerFindings(files map[string]string) []string {
	fsys := fstest.MapFS{}
	for name, text := range files {
		fsys[name] = &fstest.MapFile{Data: []byte(text)}
	}
	return playGitDirectories(fsys, nil)
}

func TestPlayGitReadsTheInstallersShell(t *testing.T) {
	for name, c := range map[string]struct{ file, text, at string }{
		"bash file":       {"fedora-install/x.bash", "#!/usr/bin/env bash\n" + looksUp, "fedora-install/x.bash:2: "},
		"sh file":         {"fedora-install/x.sh", looksUp, "fedora-install/x.sh:1: "},
		"in a folder":     {"fedora-install/lib/x.bash", looksUp, "fedora-install/lib/x.bash:1: "},
		"kickstart":       {"fedora-install/ks.cfg", "lang en\n%post --erroronfail\nset -e\n" + looksUp + "%end\n", "fedora-install/ks.cfg:4: "},
		"named bash":      {"fedora-install/ks.cfg", "%pre --interpreter=/bin/bash\n" + looksUp + "%end\n", "fedora-install/ks.cfg:2: "},
		"second section":  {"fedora-install/ks.cfg", "%pre\n:\n%end\n%post\n" + looksUp + "%end\n", "fedora-install/ks.cfg:5: "},
		"does not parse":  {"fedora-install/ks.cfg", "%post\nif (\n%end\n", "fedora-install/ks.cfg:1: "},
		"no end, to last": {"fedora-install/ks.cfg", "%post\n" + looksUp, "fedora-install/ks.cfg:2: "},
	} {
		got := installerFindings(map[string]string{c.file: c.text})
		if len(got) != 1 || !strings.HasPrefix(got[0], c.at+rulePlayGitDirectory) {
			t.Errorf("%s: %q, want one at %s", name, got, c.at)
		}
	}
}

func TestPlayGitLeavesTheInstallersOtherTextAlone(t *testing.T) {
	for name, files := range map[string]map[string]string{
		"no folder":           {"README.md": looksUp},
		"outside a section":   {"fedora-install/ks.cfg": looksUp + "%packages\ngit\n%end\n" + looksUp},
		"another interpreter": {"fedora-install/ks.cfg": "%post --interpreter=/usr/bin/python3\n" + looksUp + "%end\n"},
		"another file":        {"fedora-install/README.md": looksUp},
		"a clone":             {"fedora-install/x.bash": "git clone \"$1\" \"$2\"\n"},
	} {
		if got := installerFindings(files); len(got) != 0 {
			t.Errorf("%s: %q", name, got)
		}
	}
}

func TestThisRepositorysInstallerIsRead(t *testing.T) {
	var sections, scripts int
	for _, inc := range installerShell(os.DirFS("../../..")) {
		if inc.readFail != "" {
			t.Errorf("%s: %s", inc.rel, inc.readFail)
		}
		if strings.HasSuffix(inc.rel, ".cfg") {
			sections++
		} else {
			scripts++
		}
	}
	if sections == 0 || scripts == 0 {
		t.Errorf("read %d kickstart sections and %d scripts, want some of each", sections, scripts)
	}
}
