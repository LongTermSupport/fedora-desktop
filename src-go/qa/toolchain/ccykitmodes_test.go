package toolchain

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// ccy-image-writable-kit (CLAUDE/QA.md): the ccy image ships trees whose files a check reads only
// when no group or other may write them. teamchat's trusted read refuses a group- or
// other-writable settings.json at seat start (exit 78), and the supervisor a writable plugin.
// `git archive` writes its entries 0664/0775 and tar run as root keeps them, so every archive the
// builder unpacks into its output (/out/, which the image copies) must be followed in its RUN by
// the chmod that sets them, and the image must fail its build on a writable file in each tree.

const (
	ccyKitModeRule    = "ccy-image-writable-kit"
	ccyBaseDockerfile = "files/var/local/claude-yolo/Dockerfile"
)

// ccyModeCheckedTrees are the image trees a check reads by mode.
var ccyModeCheckedTrees = []string{"/opt/claude-yolo/optional", "/opt/claude-yolo/supervisor-plugins"}

var ccyTarIntoOut = regexp.MustCompile(`tar -x\S* \S+ -C (/out/\S+)`)

// ccyKitModeFindings is one finding per archive unpacked into the image without its modes set,
// and per mode-checked tree the build does not refuse writable.
func ccyKitModeFindings(docker string) []string {
	var findings []string
	for _, run := range strings.Split(docker, "\nRUN ") {
		end := strings.Index(run, "\n\n")
		if end < 0 {
			end = len(run)
		}
		run = run[:end]
		for _, m := range ccyTarIntoOut.FindAllStringSubmatchIndex(run, -1) {
			dest := run[m[2]:m[3]]
			if !strings.Contains(run[m[1]:], "chmod -R u=rwX,go=rX "+dest+";") {
				findings = append(findings, ccyKitModeRule+": "+ccyBaseDockerfile+": the archive unpacked into "+dest+
					" keeps its archive modes: follow it with `chmod -R u=rwX,go=rX "+dest+";`")
			}
		}
	}
	for _, tree := range ccyModeCheckedTrees {
		if !strings.Contains(docker, `writable="$(find `+tree+` -perm /022)"`) {
			findings = append(findings, ccyKitModeRule+": "+ccyBaseDockerfile+": no RUN fails the build on a group- or other-writable file under "+tree)
		}
	}
	return findings
}

func TestTheCCYImageShipsNoWritableKit(t *testing.T) {
	docker, err := os.ReadFile(filepath.Join("..", "..", "..", ccyBaseDockerfile))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range ccyKitModeFindings(string(docker)) {
		t.Error(f + "; see CLAUDE/QA.md#" + ccyKitModeRule)
	}
}

const (
	ccyKitGates = "RUN chmod 755 x \\\n" +
		"    && writable=\"$(find /opt/claude-yolo/optional -perm /022)\" \\\n" +
		"    && if [ -n \"${writable}\" ]; then exit 1; fi\n\n" +
		"RUN chown -R root:root /opt/claude-yolo/supervisor-plugins \\\n" +
		"    && writable=\"$(find /opt/claude-yolo/supervisor-plugins -perm /022)\" \\\n" +
		"    && if [ -n \"${writable}\" ]; then exit 1; fi\n"
	// The builder stage as it was when seats failed to start: the kit unpacked, modes kept.
	ccyKitUnset = "RUN set -eu; \\\n" +
		"    git -C /teamchat archive -o /tmp/kit.tar FETCH_HEAD plugin; \\\n" +
		"    tar -xf /tmp/kit.tar -C /out/optional/teamchat --strip-components=1; \\\n" +
		"    install -m 0755 /tmp/teamchat /out/optional/teamchat/bin/teamchat\n\n"
	ccyKitSet = "RUN set -eu; \\\n" +
		"    git -C /teamchat archive -o /tmp/kit.tar FETCH_HEAD plugin; \\\n" +
		"    tar -xf /tmp/kit.tar -C /out/optional/teamchat --strip-components=1; \\\n" +
		"    chmod -R u=rwX,go=rX /out/optional/teamchat; \\\n" +
		"    install -m 0755 /tmp/teamchat /out/optional/teamchat/bin/teamchat\n\n"
	// The builder's source tree is compiled, never shipped: its modes do not matter.
	ccySourceUnpack = "RUN set -eu; \\\n" +
		"    tar -xf /tmp/source.tar -C /src; \\\n" +
		"    go build ./cmd/x\n\n"
)

func ccyKitModeMust(t *testing.T, docker string, wants ...string) {
	t.Helper()
	findings := ccyKitModeFindings(docker)
	if len(findings) != len(wants) {
		t.Fatalf("findings = %q, want %d", findings, len(wants))
	}
	for i, want := range wants {
		if !strings.Contains(findings[i], want) {
			t.Errorf("finding %d = %q, want it to contain %q", i, findings[i], want)
		}
	}
}

func TestCCYKitModeRuleFiresOnTheKitThatStoppedSeats(t *testing.T) {
	ccyKitModeMust(t, "FROM golang AS ccy-builder\n"+ccyKitUnset+"FROM base\n"+ccyKitGates,
		"unpacked into /out/optional/teamchat keeps its archive modes")
}

func TestCCYKitModeRuleAllowsAKitWithItsModesSet(t *testing.T) {
	ccyKitModeMust(t, "FROM golang AS ccy-builder\n"+ccyKitSet+ccySourceUnpack+"FROM base\n"+ccyKitGates)
}

func TestCCYKitModeRuleFiresOnAnImageWithoutTheBuildGate(t *testing.T) {
	ccyKitModeMust(t, "FROM golang AS ccy-builder\n"+ccyKitSet+"FROM base\nRUN true\n",
		"under /opt/claude-yolo/optional", "under /opt/claude-yolo/supervisor-plugins")
}
