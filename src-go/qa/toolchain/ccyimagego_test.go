package toolchain

import (
	"fmt"
	"go/version"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"go.yaml.in/yaml/v3"
	"golang.org/x/mod/modfile"
)

// ccy-image-go-behind (CLAUDE/QA.md): the ccy image carries two Gos and never downloads one
// (GOTOOLCHAIN=path). `go` is GO_VERSION, which must be src-go/go.mod's toolchain line and the
// builder stage's tag, so fedora-desktop's own QA in the container runs on the Go its CI runs on.
// `go<GO_NEXT_VERSION>`, on PATH under that name, is what a module demanding a newer Go is switched
// to; it must reach the floor vars/golang.yml states for the repositories the team works in and
// every go directive here. A module demanding a Go neither carries cannot be built, tested or
// linted in the container, and the edit-time Go lint then refuses or skips every write to it
// (issue #579).

const (
	ccyImageGoRule    = "ccy-image-go-behind"
	ccyBaseDockerfile = "files/var/local/claude-yolo/Dockerfile"
	ccyImageGoFloor   = "ccy_image_go_floor"
	srcGoModFile      = "src-go/go.mod"
	ccyGoSumCheck     = `echo "${go_sha}  /tmp/go.tgz" | sha256sum -c -`
	ccyGoNextSumCheck = `echo "${go_next_sha}  /tmp/go-next.tgz" | sha256sum -c -`
	ccyGoNextOnPath   = `ln -s "/usr/local/go${GO_NEXT_VERSION}/bin/go" "/usr/local/bin/go${GO_NEXT_VERSION}"`
	ccyGoToolchainEnv = "ENV GOTOOLCHAIN=path"
)

var (
	ccyGoArg       = regexp.MustCompile(`(?m)^ARG (GO_(?:NEXT_)?(?:VERSION|SHA256_AMD64|SHA256_ARM64))="?([^"\s]*)"?[ \t]*$`)
	ccyBuilderFrom = regexp.MustCompile(`(?m)^FROM golang:(\S+) AS ccy-builder[ \t]*$`)
	sha256Hex      = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// ccyImageGoFindings is one finding per way the image's Gos fall behind what they must build.
func ccyImageGoFindings(fsys fs.FS) ([]string, error) {
	data, err := fs.ReadFile(fsys, ccyBaseDockerfile)
	if err != nil {
		return nil, fmt.Errorf("cannot read %s, which installs the image's Go: %w", ccyBaseDockerfile, err)
	}
	docker := string(data)
	args := map[string]string{}
	for _, m := range ccyGoArg.FindAllStringSubmatch(docker, -1) {
		args[m[1]] = m[2]
	}
	for _, name := range []string{"GO_VERSION", "GO_NEXT_VERSION"} {
		if !version.IsValid("go" + args[name]) {
			return []string{fmt.Sprintf("%s: %s: ARG %s %q is not a Go version", ccyImageGoRule, ccyBaseDockerfile, name, args[name])}, nil
		}
	}
	findings := ccyGoInstallFindings(docker, args)
	toolchain, err := srcGoToolchain(fsys)
	if err != nil {
		return nil, err
	}
	findings = append(findings, ccyToolchainFindings(docker, args["GO_VERSION"], toolchain)...)
	floor, err := golangVar(fsys, ccyImageGoFloor)
	if err != nil {
		return nil, err
	}
	directives, err := publishedGoDirectives(fsys)
	if err != nil {
		return nil, err
	}
	findings = append(findings, ccyNextGoFindings(args["GO_NEXT_VERSION"], args["GO_VERSION"], floor, directives)...)
	for i := range findings {
		findings[i] = ccyImageGoRule + ": " + findings[i]
	}
	return findings, nil
}

// ccyGoInstallFindings holds each download to its architecture's sum, checked, the next Go to its
// name on PATH, and GOTOOLCHAIN to path, without which the next Go is never chosen.
func ccyGoInstallFindings(docker string, args map[string]string) []string {
	var findings []string
	for _, prefix := range []string{"GO_", "GO_NEXT_"} {
		variable := strings.ToLower(strings.TrimSuffix(prefix, "_")) + "_sha"
		for _, arch := range []string{"AMD64", "ARM64"} {
			sum := prefix + "SHA256_" + arch
			if !sha256Hex.MatchString(args[sum]) {
				findings = append(findings, fmt.Sprintf("%s: ARG %s is not a sha256, so the %s download is unverified", ccyBaseDockerfile, sum, strings.ToLower(arch)))
			}
			if !strings.Contains(docker, variable+`="${`+sum+`}"`) {
				findings = append(findings, fmt.Sprintf("%s: no RUN checks the %s download against %s", ccyBaseDockerfile, strings.ToLower(arch), sum))
			}
		}
	}
	for _, line := range []string{ccyGoSumCheck, ccyGoNextSumCheck} {
		if !strings.Contains(docker, line) {
			findings = append(findings, fmt.Sprintf("%s: no RUN runs %q, so the selected sum never verifies the download", ccyBaseDockerfile, line))
		}
	}
	if !strings.Contains(docker, ccyGoNextOnPath) {
		findings = append(findings, fmt.Sprintf("%s: no RUN puts the next Go on PATH as go<GO_NEXT_VERSION> (%s), the name GOTOOLCHAIN=path looks for", ccyBaseDockerfile, ccyGoNextOnPath))
	}
	if !regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(ccyGoToolchainEnv) + `[ \t]*$`).MatchString(docker) {
		findings = append(findings, fmt.Sprintf("%s: no %q, so a module demanding a newer Go never runs on the next Go", ccyBaseDockerfile, ccyGoToolchainEnv))
	}
	return findings
}

// ccyToolchainFindings holds `go` and the builder stage to src-go/go.mod's toolchain line,
// fedora-desktop's own Go, which CI's setup-go installs.
func ccyToolchainFindings(docker, image, toolchain string) []string {
	if !version.IsValid(toolchain) {
		return []string{fmt.Sprintf("%s: the toolchain line %q names no Go release, so the ccy-builder stage, CI and the image's go have no Go to follow", srcGoModFile, toolchain)}
	}
	var findings []string
	builder := ccyBuilderFrom.FindStringSubmatch(docker)
	if builder == nil || "go"+builder[1] != toolchain {
		findings = append(findings, fmt.Sprintf("%s: the ccy-builder stage is not FROM golang:%s, the toolchain line of %s", ccyBaseDockerfile, strings.TrimPrefix(toolchain, "go"), srcGoModFile))
	}
	if "go"+image != toolchain {
		findings = append(findings, fmt.Sprintf("%s: GO_VERSION %s is not %s, the toolchain line of %s, so local QA and CI would judge with two Gos", ccyBaseDockerfile, image, toolchain, srcGoModFile))
	}
	return findings
}

// ccyNextGoFindings holds the next Go to the floor, to every go directive here and to `go`.
func ccyNextGoFindings(next, image, floor string, directives map[string]string) []string {
	var findings []string
	if version.Compare("go"+next, "go"+image) < 0 {
		findings = append(findings, fmt.Sprintf("%s: GO_NEXT_VERSION %s is older than GO_VERSION %s", ccyBaseDockerfile, next, image))
	}
	if version.Compare("go"+next, "go"+floor) < 0 {
		findings = append(findings, fmt.Sprintf("%s: GO_NEXT_VERSION %s is older than %s %s in %s, the newest Go the team's repositories demand", ccyBaseDockerfile, next, ccyImageGoFloor, floor, golangVarsFile))
	}
	for _, file := range slices.Sorted(maps.Keys(directives)) {
		if version.Compare("go"+next, "go"+directives[file]) < 0 {
			findings = append(findings, fmt.Sprintf("%s: GO_NEXT_VERSION %s is older than the go directive %s of %s", ccyBaseDockerfile, next, directives[file], file))
		}
	}
	return findings
}

func srcGoToolchain(fsys fs.FS) (string, error) {
	data, err := fs.ReadFile(fsys, srcGoModFile)
	if err != nil {
		return "", fmt.Errorf("cannot read %s: %w", srcGoModFile, err)
	}
	mod, err := modfile.Parse(srcGoModFile, data, nil) // ParseLax drops the toolchain line
	if err != nil {
		return "", fmt.Errorf("cannot parse %s: %w", srcGoModFile, err)
	}
	if mod.Toolchain == nil {
		return "", nil
	}
	return mod.Toolchain.Name, nil
}

// golangVar is one Go version vars/golang.yml states, validated where it is read.
func golangVar(fsys fs.FS, key string) (string, error) {
	data, err := fs.ReadFile(fsys, golangVarsFile)
	if err != nil {
		return "", fmt.Errorf("cannot read %s: %w", golangVarsFile, err)
	}
	var vars map[string]string
	if err := yaml.Unmarshal(data, &vars); err != nil {
		return "", fmt.Errorf("cannot parse %s: %w", golangVarsFile, err)
	}
	v := vars[key]
	if !version.IsValid("go" + v) {
		return "", fmt.Errorf("%s: %s %q is not a Go version", golangVarsFile, key, v)
	}
	return v, nil
}

// publishedGoDirectives is the go directive of every go.mod a build here reads, by file.
func publishedGoDirectives(fsys fs.FS) (map[string]string, error) {
	directives := map[string]string{}
	err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if p != "." && slices.Contains(notBuiltOnTheHost, d.Name()) {
				return fs.SkipDir
			}
			return nil
		}
		if path.Base(p) != "go.mod" || !d.Type().IsRegular() {
			return nil
		}
		data, err := fs.ReadFile(fsys, p)
		if err != nil {
			return err
		}
		mod, err := modfile.ParseLax(p, data, nil)
		if err != nil {
			return fmt.Errorf("cannot parse %s: %w", p, err)
		}
		if mod.Go != nil {
			directives[p] = mod.Go.Version
		}
		return nil
	})
	return directives, err
}

func TestTheCCYImageGoIsNotBehind(t *testing.T) {
	findings, err := ccyImageGoFindings(os.DirFS(filepath.Join("..", "..", "..")))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range findings {
		t.Error(f + "; see CLAUDE/QA.md#" + ccyImageGoRule)
	}
}

const (
	// `go` at fedora-desktop's toolchain line, the next Go at the floor.
	goodCCYDockerfile = "FROM golang:1.26.11 AS ccy-builder\n" +
		"FROM node:lts-slim AS base\n" +
		"ARG GO_VERSION=\"1.26.11\"\n" +
		"ARG GO_SHA256_AMD64=\"9849f4e04ee35303714e34fbc3ac8ab44ea3e448a95aa182f91e3b9b79c710ec\"\n" +
		"ARG GO_SHA256_ARM64=\"6c2f29b458b5add0835f18b776f69c8881a6d88428f1484a6da55755e620757e\"\n" +
		"ARG GO_NEXT_VERSION=\"1.27.4\"\n" +
		"ARG GO_NEXT_SHA256_AMD64=\"7226736c2339719cda28fbf3a54d71aa63bcefe376e98cef00034268dab24840\"\n" +
		"ARG GO_NEXT_SHA256_ARM64=\"3392582988a273a87ab5043ee1b2c9c17a2c3c00580bf9326c47a2e0aaaeac92\"\n" +
		"RUN case \"${arch}\" in \\\n" +
		"        amd64) go_sha=\"${GO_SHA256_AMD64}\"; go_next_sha=\"${GO_NEXT_SHA256_AMD64}\" ;; \\\n" +
		"        arm64) go_sha=\"${GO_SHA256_ARM64}\"; go_next_sha=\"${GO_NEXT_SHA256_ARM64}\" ;; \\\n" +
		"    esac \\\n" +
		"    && " + ccyGoSumCheck + " \\\n" +
		"    && " + ccyGoNextSumCheck + " \\\n" +
		"    && " + ccyGoNextOnPath + "\n" +
		ccyGoToolchainEnv + "\n"
	// The image as it was when issue #579 was found, in this shape: no Go newer than 1.26.
	behindCCYDockerfile = "ARG GO_NEXT_VERSION=\"1.27.4\""
)

func ccyImageGoWorld(files map[string]string) fstest.MapFS {
	fsys := fstest.MapFS{}
	for name, body := range map[string]string{
		golangVarsFile:     "---\ngolang_min_version: \"1.26.10\"\nccy_image_go_floor: \"1.27\"\n",
		ccyBaseDockerfile:  goodCCYDockerfile,
		srcGoModFile:       "module m\n\ngo 1.26.0\n\ntoolchain go1.26.11\n",
		"src-go/qa/go.mod": "module q\n\ngo 1.26.10\n",
	} {
		fsys[name] = &fstest.MapFile{Data: []byte(body)}
	}
	for name, body := range files {
		fsys[name] = &fstest.MapFile{Data: []byte(body)}
	}
	return fsys
}

// ccyDockerfileWith is the good image with one text replaced, refusing a replacement that matches
// nothing, so a fixture cannot silently test the good image.
func ccyDockerfileWith(t *testing.T, from, to string) string {
	t.Helper()
	if !strings.Contains(goodCCYDockerfile, from) {
		t.Fatalf("the fixture has no %q", from)
	}
	return strings.Replace(goodCCYDockerfile, from, to, 1)
}

func ccyImageGoMust(t *testing.T, fsys fs.FS, wants ...string) {
	t.Helper()
	findings, err := ccyImageGoFindings(fsys)
	if err != nil {
		t.Fatal(err)
	}
	if len(findings) != len(wants) {
		t.Fatalf("findings = %q, want %d", findings, len(wants))
	}
	for i, want := range wants {
		if !strings.Contains(findings[i], want) {
			t.Errorf("finding %d = %q, want it to contain %q", i, findings[i], want)
		}
	}
}

func TestCCYImageGoRuleAllowsAnImageAtTheFloor(t *testing.T) {
	ccyImageGoMust(t, ccyImageGoWorld(nil))
}

func TestCCYImageGoRuleFiresOnTheImageOfIssue579(t *testing.T) {
	ccyImageGoMust(t, ccyImageGoWorld(map[string]string{
		ccyBaseDockerfile: ccyDockerfileWith(t, behindCCYDockerfile, `ARG GO_NEXT_VERSION="1.26.11"`),
	}), "GO_NEXT_VERSION 1.26.11 is older than ccy_image_go_floor 1.27")
}

func TestCCYImageGoRuleFiresOnAnImageWithNoNextGo(t *testing.T) {
	ccyImageGoMust(t, ccyImageGoWorld(map[string]string{
		ccyBaseDockerfile: ccyDockerfileWith(t, behindCCYDockerfile, ""),
	}), `ARG GO_NEXT_VERSION "" is not a Go version`)
}

func TestCCYImageGoRuleFiresOnAGoDirectiveAboveTheNextGo(t *testing.T) {
	ccyImageGoMust(t, ccyImageGoWorld(map[string]string{
		"tools/x/go.mod":          "module x\n\ngo 1.28.0\n",
		"tools/x/testdata/go.mod": "module t\n\ngo 1.99\n",
	}), "older than the go directive 1.28.0 of tools/x/go.mod")
}

func TestCCYImageGoRuleFiresWhenGoIsNotTheToolchain(t *testing.T) {
	ccyImageGoMust(t, ccyImageGoWorld(map[string]string{
		ccyBaseDockerfile: ccyDockerfileWith(t, `ARG GO_VERSION="1.26.11"`, `ARG GO_VERSION="1.27.4"`),
	}), "GO_VERSION 1.27.4 is not go1.26.11, the toolchain line of src-go/go.mod")
}

func TestCCYImageGoRuleFiresWhenTheBuilderIsNotTheToolchain(t *testing.T) {
	ccyImageGoMust(t, ccyImageGoWorld(map[string]string{
		ccyBaseDockerfile: ccyDockerfileWith(t, "golang:1.26.11", "golang:1.27.4"),
	}), "not FROM golang:1.26.11, the toolchain line of src-go/go.mod")
}

func TestCCYImageGoRuleFiresOnANextGoOlderThanGo(t *testing.T) {
	ccyImageGoMust(t, ccyImageGoWorld(map[string]string{
		ccyBaseDockerfile: ccyDockerfileWith(t, behindCCYDockerfile, `ARG GO_NEXT_VERSION="1.26.10"`),
		golangVarsFile:    "---\nccy_image_go_floor: \"1.26\"\n",
	}), "GO_NEXT_VERSION 1.26.10 is older than GO_VERSION 1.26.11")
}

func TestCCYImageGoRuleFiresOnNoToolchainLine(t *testing.T) {
	ccyImageGoMust(t, ccyImageGoWorld(map[string]string{
		srcGoModFile: "module m\n\ngo 1.26.0\n",
	}), `the toolchain line "" names no Go release`)
}

func TestCCYImageGoRuleFiresOnAnArchitectureWithNoChecksum(t *testing.T) {
	ccyImageGoMust(t, ccyImageGoWorld(map[string]string{
		ccyBaseDockerfile: ccyDockerfileWith(t, "3392582988a273a87ab5043ee1b2c9c17a2c3c00580bf9326c47a2e0aaaeac92", ""),
	}), "GO_NEXT_SHA256_ARM64 is not a sha256")
}

func TestCCYImageGoRuleFiresOnASumNeverChecked(t *testing.T) {
	ccyImageGoMust(t, ccyImageGoWorld(map[string]string{
		ccyBaseDockerfile: ccyDockerfileWith(t, ccyGoNextSumCheck, "true"),
	}), "so the selected sum never verifies the download")
}

func TestCCYImageGoRuleFiresOnAChecksumNoRunUses(t *testing.T) {
	ccyImageGoMust(t, ccyImageGoWorld(map[string]string{
		ccyBaseDockerfile: ccyDockerfileWith(t, `go_sha="${GO_SHA256_AMD64}"`, `go_sha=""`),
	}), "no RUN checks the amd64 download against GO_SHA256_AMD64")
}

func TestCCYImageGoRuleFiresOnANextGoNotOnPath(t *testing.T) {
	ccyImageGoMust(t, ccyImageGoWorld(map[string]string{
		ccyBaseDockerfile: ccyDockerfileWith(t, ccyGoNextOnPath, "true"),
	}), "no RUN puts the next Go on PATH")
}

func TestCCYImageGoRuleFiresOnALocalToolchain(t *testing.T) {
	ccyImageGoMust(t, ccyImageGoWorld(map[string]string{
		ccyBaseDockerfile: ccyDockerfileWith(t, ccyGoToolchainEnv, "ENV GOTOOLCHAIN=local"),
	}), `no "ENV GOTOOLCHAIN=path"`)
}

func TestCCYImageGoRuleRefusesAnUnreadableFloor(t *testing.T) {
	fsys := ccyImageGoWorld(map[string]string{golangVarsFile: "golang_min_version: \"1.26.10\"\n"})
	if _, err := ccyImageGoFindings(fsys); err == nil {
		t.Fatal("a missing ccy_image_go_floor was accepted")
	}
}
