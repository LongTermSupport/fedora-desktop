package toolchain

import (
	"fmt"
	"go/version"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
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
// is fedora-desktop's own Go, which CI follows; it may stay behind the image's Go.
//
// The image is built by the ccy repository, so the image's Go is what the pinned release says:
// the pin's ccy_image_go line, which a bump sets from the ARG GO_VERSION of the release tarball's
// Dockerfile. This tree's frozen Dockerfile no longer builds the shipped image and is not read
// (issue #615). The checksum of the Go download is the ccy repository's to check.

const (
	ccyImageGoRule  = "ccy-image-go-behind"
	ccyReleasePin   = "files/usr/local/share/ccy/ccy-release.pin"
	ccyImageGoKey   = "ccy_image_go"
	ccyImageGoFloor = "ccy_image_go_floor"
	srcGoModFile    = "src-go/go.mod"
)

// ccyImageGoFindings is one finding per way the image's Go falls behind what it must build.
func ccyImageGoFindings(fsys fs.FS) ([]string, error) {
	image, err := pinnedImageGo(fsys)
	if err != nil {
		return nil, err
	}
	var findings []string
	finding := func(format string, a ...any) {
		findings = append(findings, ccyImageGoRule+": "+fmt.Sprintf(format, a...))
	}
	toolchain, err := srcGoToolchain(fsys)
	if err != nil {
		return nil, err
	}
	for _, f := range ccyToolchainFindings(image, toolchain) {
		finding("%s", f)
	}
	floor, err := golangVar(fsys, ccyImageGoFloor)
	if err != nil {
		return nil, err
	}
	if version.Compare("go"+image, "go"+floor) < 0 {
		finding("%s: %s %s is older than %s %s in %s, the newest Go the team's repositories demand", ccyReleasePin, ccyImageGoKey, image, ccyImageGoFloor, floor, golangVarsFile)
	}
	directives, err := publishedGoDirectives(fsys)
	if err != nil {
		return nil, err
	}
	for _, file := range slices.Sorted(maps.Keys(directives)) {
		if version.Compare("go"+image, "go"+directives[file]) < 0 {
			finding("%s: %s %s is older than the go directive %s of %s", ccyReleasePin, ccyImageGoKey, image, directives[file], file)
		}
	}
	return findings, nil
}

// pinnedImageGo is the Go the pinned release's image is built with, validated where it is read.
func pinnedImageGo(fsys fs.FS) (string, error) {
	data, err := fs.ReadFile(fsys, ccyReleasePin)
	if err != nil {
		return "", fmt.Errorf("cannot read %s, which names the image's Go: %w", ccyReleasePin, err)
	}
	var pin struct {
		ImageGo string `yaml:"ccy_image_go"`
	}
	if err := yaml.Unmarshal(data, &pin); err != nil {
		return "", fmt.Errorf("cannot parse %s: %w", ccyReleasePin, err)
	}
	if !version.IsValid("go" + pin.ImageGo) {
		return "", fmt.Errorf("%s: %s %q is not a Go version; a bump sets it from the release tarball's Dockerfile GO_VERSION", ccyReleasePin, ccyImageGoKey, pin.ImageGo)
	}
	return pin.ImageGo, nil
}

// ccyToolchainFindings holds the image's Go to at least src-go/go.mod's toolchain line, fedora-desktop's
// own Go.
func ccyToolchainFindings(image, toolchain string) []string {
	if !version.IsValid(toolchain) {
		return []string{fmt.Sprintf("%s: the toolchain line %q names no Go release, so CI has no Go to follow", srcGoModFile, toolchain)}
	}
	if version.Compare("go"+image, toolchain) < 0 {
		return []string{fmt.Sprintf("%s: %s %s is older than %s, the toolchain line of %s", ccyReleasePin, ccyImageGoKey, image, toolchain, srcGoModFile)}
	}
	return nil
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

const goodCCYPin = "ccy_version: v0.1.24\nccy_image_go: \"1.27.4\"\nccy_sha256:\n  ccy-0.1.24.tar.gz: x\n"

func ccyImageGoWorld(files map[string]string) fstest.MapFS {
	fsys := fstest.MapFS{}
	for name, body := range map[string]string{
		golangVarsFile:     "---\ngolang_min_version: \"1.26.10\"\nccy_image_go_floor: \"1.27\"\n",
		ccyReleasePin:      goodCCYPin,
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
		ccyReleasePin: strings.Replace(goodCCYPin, "1.27.4", "1.26.11", 1),
	}), "ccy_image_go 1.26.11 is older than ccy_image_go_floor 1.27")
}

func TestCCYImageGoRuleFiresOnAGoDirectiveAboveTheImageGo(t *testing.T) {
	ccyImageGoMust(t, ccyImageGoWorld(map[string]string{
		"tools/x/go.mod":          "module x\n\ngo 1.28.0\n",
		"tools/x/testdata/go.mod": "module t\n\ngo 1.99\n",
	}), "older than the go directive 1.28.0 of tools/x/go.mod")
}

func TestCCYImageGoRuleAllowsTheToolchainAtTheImageGo(t *testing.T) {
	ccyImageGoMust(t, ccyImageGoWorld(map[string]string{
		srcGoModFile: "module m\n\ngo 1.26.0\n\ntoolchain go1.27.4\n",
	}))
}

func TestCCYImageGoRuleFiresOnAToolchainAboveTheImageGo(t *testing.T) {
	ccyImageGoMust(t, ccyImageGoWorld(map[string]string{
		srcGoModFile: "module m\n\ngo 1.26.0\n\ntoolchain go1.28.0\n",
	}), "ccy_image_go 1.27.4 is older than go1.28.0, the toolchain line of src-go/go.mod")
}

func TestCCYImageGoRuleFiresOnNoToolchainLine(t *testing.T) {
	ccyImageGoMust(t, ccyImageGoWorld(map[string]string{
		srcGoModFile: "module m\n\ngo 1.26.0\n",
	}), `the toolchain line "" names no Go release`)
}

func TestCCYImageGoRuleIgnoresTheFrozenDockerfile(t *testing.T) {
	ccyImageGoMust(t, ccyImageGoWorld(map[string]string{
		"files/var/local/claude-yolo/Dockerfile": "ARG GO_VERSION=\"1.20.0\"\n",
	}))
}

func TestCCYImageGoRuleRefusesAPinWithNoImageGo(t *testing.T) {
	fsys := ccyImageGoWorld(map[string]string{ccyReleasePin: "ccy_version: v0.1.24\n"})
	if _, err := ccyImageGoFindings(fsys); err == nil {
		t.Fatal("a pin with no ccy_image_go was accepted")
	}
}

func TestCCYImageGoRuleRefusesAPinImageGoThatIsNoVersion(t *testing.T) {
	fsys := ccyImageGoWorld(map[string]string{ccyReleasePin: "ccy_image_go: latest\n"})
	if _, err := ccyImageGoFindings(fsys); err == nil {
		t.Fatal("a ccy_image_go of \"latest\" was accepted")
	}
}

func TestCCYImageGoRuleRefusesAMissingPin(t *testing.T) {
	fsys := ccyImageGoWorld(nil)
	delete(fsys, ccyReleasePin)
	if _, err := ccyImageGoFindings(fsys); err == nil {
		t.Fatal("a missing pin file was accepted")
	}
}

func TestCCYImageGoRuleRefusesAnUnreadableFloor(t *testing.T) {
	fsys := ccyImageGoWorld(map[string]string{golangVarsFile: "golang_min_version: \"1.26.10\"\n"})
	if _, err := ccyImageGoFindings(fsys); err == nil {
		t.Fatal("a missing ccy_image_go_floor was accepted")
	}
}
