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

// ccy-image-go-behind (CLAUDE/QA.md): the ccy image's Go runs with GOTOOLCHAIN=local, so it never
// fetches a newer one. An image Go older than a module's go directive cannot build, test or lint
// that module, and the edit-time Go lint then refuses or skips every write to it (issue #579). The
// image Go is held to the floor vars/golang.yml states for the repositories the team works in, to
// every go directive in this repository, and to at least src-go/go.mod's toolchain line. That line
// is fedora-desktop's own Go, which the builder stage's tag and CI follow; it may stay behind the
// image's Go.

const (
	ccyImageGoRule    = "ccy-image-go-behind"
	ccyBaseDockerfile = "files/var/local/claude-yolo/Dockerfile"
	ccyImageGoFloor   = "ccy_image_go_floor"
	srcGoModFile      = "src-go/go.mod"
	ccyGoSumCheck     = `echo "${go_sha}  /tmp/go.tgz" | sha256sum -c -`
)

var (
	ccyGoArg       = regexp.MustCompile(`(?m)^ARG (GO_VERSION|GO_SHA256_AMD64|GO_SHA256_ARM64)="?([^"\s]*)"?[ \t]*$`)
	ccyBuilderFrom = regexp.MustCompile(`(?m)^FROM golang:(\S+) AS ccy-builder[ \t]*$`)
	sha256Hex      = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// ccyImageGoFindings is one finding per way the image's Go falls behind what it must build.
func ccyImageGoFindings(fsys fs.FS) ([]string, error) {
	docker, err := fs.ReadFile(fsys, ccyBaseDockerfile)
	if err != nil {
		return nil, fmt.Errorf("cannot read %s, which installs the image's Go: %w", ccyBaseDockerfile, err)
	}
	args := map[string]string{}
	for _, m := range ccyGoArg.FindAllStringSubmatch(string(docker), -1) {
		args[m[1]] = m[2]
	}
	image := args["GO_VERSION"]
	if !version.IsValid("go" + image) {
		return []string{fmt.Sprintf("%s: %s: ARG GO_VERSION %q is not a Go version", ccyImageGoRule, ccyBaseDockerfile, image)}, nil
	}
	var findings []string
	finding := func(format string, a ...any) {
		findings = append(findings, ccyImageGoRule+": "+fmt.Sprintf(format, a...))
	}
	for _, arch := range []string{"AMD64", "ARM64"} {
		if !sha256Hex.MatchString(args["GO_SHA256_"+arch]) {
			finding("%s: ARG GO_SHA256_%s is not a sha256, so the %s download is unverified", ccyBaseDockerfile, arch, strings.ToLower(arch))
		}
		if !strings.Contains(string(docker), `go_sha="${GO_SHA256_`+arch+`}"`) {
			finding("%s: no RUN checks the %s download against GO_SHA256_%s", ccyBaseDockerfile, strings.ToLower(arch), arch)
		}
	}
	if !strings.Contains(string(docker), ccyGoSumCheck) {
		finding("%s: no RUN runs %q, so the selected sum never verifies the download", ccyBaseDockerfile, ccyGoSumCheck)
	}
	toolchain, err := srcGoToolchain(fsys)
	if err != nil {
		return nil, err
	}
	for _, f := range ccyToolchainFindings(string(docker), image, toolchain) {
		finding("%s", f)
	}
	floor, err := golangVar(fsys, ccyImageGoFloor)
	if err != nil {
		return nil, err
	}
	if version.Compare("go"+image, "go"+floor) < 0 {
		finding("%s: GO_VERSION %s is older than %s %s in %s, the newest Go the team's repositories demand", ccyBaseDockerfile, image, ccyImageGoFloor, floor, golangVarsFile)
	}
	directives, err := publishedGoDirectives(fsys)
	if err != nil {
		return nil, err
	}
	for _, file := range slices.Sorted(maps.Keys(directives)) {
		if version.Compare("go"+image, "go"+directives[file]) < 0 {
			finding("%s: GO_VERSION %s is older than the go directive %s of %s", ccyBaseDockerfile, image, directives[file], file)
		}
	}
	return findings, nil
}

// ccyToolchainFindings holds the builder stage to src-go/go.mod's toolchain line, fedora-desktop's
// own Go, and the image's Go to at least that line.
func ccyToolchainFindings(docker, image, toolchain string) []string {
	if !version.IsValid(toolchain) {
		return []string{fmt.Sprintf("%s: the toolchain line %q names no Go release, so the ccy-builder stage and CI have no Go to follow", srcGoModFile, toolchain)}
	}
	var findings []string
	builder := ccyBuilderFrom.FindStringSubmatch(docker)
	if builder == nil || "go"+builder[1] != toolchain {
		findings = append(findings, fmt.Sprintf("%s: the ccy-builder stage is not FROM golang:%s, the toolchain line of %s", ccyBaseDockerfile, strings.TrimPrefix(toolchain, "go"), srcGoModFile))
	}
	if version.Compare("go"+image, toolchain) < 0 {
		findings = append(findings, fmt.Sprintf("%s: GO_VERSION %s is older than %s, the toolchain line of %s", ccyBaseDockerfile, image, toolchain, srcGoModFile))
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
	// The image's Go ahead of fedora-desktop's own toolchain line, which the builder follows.
	goodCCYDockerfile = "FROM golang:1.26.11 AS ccy-builder\n" +
		"FROM node:lts-slim AS base\n" +
		"ARG GO_VERSION=\"1.27.4\"\n" +
		"ARG GO_SHA256_AMD64=\"7226736c2339719cda28fbf3a54d71aa63bcefe376e98cef00034268dab24840\"\n" +
		"ARG GO_SHA256_ARM64=\"3392582988a273a87ab5043ee1b2c9c17a2c3c00580bf9326c47a2e0aaaeac92\"\n" +
		ccySumSelection
	ccySumSelection = "RUN case \"${arch}\" in \\\n" +
		"        amd64) go_sha=\"${GO_SHA256_AMD64}\" ;; \\\n" +
		"        arm64) go_sha=\"${GO_SHA256_ARM64}\" ;; \\\n" +
		"    esac \\\n" +
		"    && " + ccyGoSumCheck + "\n"
	// The image as it was when issue #579 was found: Go 1.26 under a floor of 1.27.
	behindCCYDockerfile = "FROM golang:1.26.11 AS ccy-builder\n" +
		"FROM node:lts-slim AS base\n" +
		"ARG GO_VERSION=\"1.26.11\"\n" +
		"ARG GO_SHA256_AMD64=\"9849f4e04ee35303714e34fbc3ac8ab44ea3e448a95aa182f91e3b9b79c710ec\"\n" +
		"ARG GO_SHA256_ARM64=\"6c2f29b458b5add0835f18b776f69c8881a6d88428f1484a6da55755e620757e\"\n" +
		ccySumSelection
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
		ccyBaseDockerfile: behindCCYDockerfile,
	}), "GO_VERSION 1.26.11 is older than ccy_image_go_floor 1.27")
}

func TestCCYImageGoRuleFiresOnAGoDirectiveAboveTheImageGo(t *testing.T) {
	ccyImageGoMust(t, ccyImageGoWorld(map[string]string{
		"tools/x/go.mod":          "module x\n\ngo 1.28.0\n",
		"tools/x/testdata/go.mod": "module t\n\ngo 1.99\n",
	}), "older than the go directive 1.28.0 of tools/x/go.mod")
}

func TestCCYImageGoRuleAllowsTheToolchainAtTheImageGo(t *testing.T) {
	ccyImageGoMust(t, ccyImageGoWorld(map[string]string{
		ccyBaseDockerfile: strings.Replace(goodCCYDockerfile, "golang:1.26.11", "golang:1.27.4", 1),
		srcGoModFile:      "module m\n\ngo 1.26.0\n\ntoolchain go1.27.4\n",
	}))
}

func TestCCYImageGoRuleFiresWhenTheBuilderIsNotTheToolchain(t *testing.T) {
	ccyImageGoMust(t, ccyImageGoWorld(map[string]string{
		ccyBaseDockerfile: strings.Replace(goodCCYDockerfile, "golang:1.26.11", "golang:1.27.4", 1),
	}), "not FROM golang:1.26.11, the toolchain line of src-go/go.mod")
}

func TestCCYImageGoRuleFiresOnAToolchainAboveTheImageGo(t *testing.T) {
	ccyImageGoMust(t, ccyImageGoWorld(map[string]string{
		ccyBaseDockerfile: strings.Replace(goodCCYDockerfile, "golang:1.26.11", "golang:1.28.0", 1),
		srcGoModFile:      "module m\n\ngo 1.26.0\n\ntoolchain go1.28.0\n",
	}), "GO_VERSION 1.27.4 is older than go1.28.0, the toolchain line of src-go/go.mod")
}

func TestCCYImageGoRuleFiresOnNoToolchainLine(t *testing.T) {
	ccyImageGoMust(t, ccyImageGoWorld(map[string]string{
		srcGoModFile: "module m\n\ngo 1.26.0\n",
	}), `the toolchain line "" names no Go release`)
}

func TestCCYImageGoRuleFiresOnAnArchitectureWithNoChecksum(t *testing.T) {
	ccyImageGoMust(t, ccyImageGoWorld(map[string]string{
		ccyBaseDockerfile: strings.Replace(goodCCYDockerfile, "3392582988a273a87ab5043ee1b2c9c17a2c3c00580bf9326c47a2e0aaaeac92", "", 1),
	}), "GO_SHA256_ARM64 is not a sha256")
}

func TestCCYImageGoRuleFiresOnASumNeverChecked(t *testing.T) {
	ccyImageGoMust(t, ccyImageGoWorld(map[string]string{
		ccyBaseDockerfile: strings.Replace(goodCCYDockerfile, ccyGoSumCheck, "true", 1),
	}), "so the selected sum never verifies the download")
}

func TestCCYImageGoRuleFiresOnAChecksumNoRunUses(t *testing.T) {
	ccyImageGoMust(t, ccyImageGoWorld(map[string]string{
		ccyBaseDockerfile: strings.Replace(goodCCYDockerfile, `go_sha="${GO_SHA256_AMD64}"`, `go_sha=""`, 1),
	}), "no RUN checks the amd64 download against GO_SHA256_AMD64")
}

func TestCCYImageGoRuleRefusesAnUnreadableFloor(t *testing.T) {
	fsys := ccyImageGoWorld(map[string]string{golangVarsFile: "golang_min_version: \"1.26.10\"\n"})
	if _, err := ccyImageGoFindings(fsys); err == nil {
		t.Fatal("a missing ccy_image_go_floor was accepted")
	}
}
