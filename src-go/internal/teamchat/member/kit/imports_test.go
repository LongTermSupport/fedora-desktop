package kit_test

import (
	"go/build"
	"runtime/debug"
	"slices"
	"strings"
	"testing"
)

// modulePath is the path of the module this test is built in, read from the test binary's build
// information, so the walk follows the module wherever it lives and whatever it is called.
func modulePath(t *testing.T) string {
	t.Helper()
	bi, ok := debug.ReadBuildInfo()
	if !ok || bi.Main.Path == "" {
		t.Fatal("the test binary carries no main module path")
	}
	return bi.Main.Path
}

// deps is every package of module that pkg imports, itself included, and every standard or
// vendored package they import, read from the source with go/build under the build tags; each
// package of the module is found by its import path through the go command's module lookup.
func deps(t *testing.T, module, pkg string, tags []string) map[string]bool {
	t.Helper()
	ctx := build.Default
	ctx.BuildTags = tags
	seen := map[string]bool{}
	todo := []string{pkg}
	for len(todo) > 0 {
		p := todo[len(todo)-1]
		todo = todo[:len(todo)-1]
		if seen[p] {
			continue
		}
		seen[p] = true
		if !strings.HasPrefix(p, module+"/") {
			continue
		}
		bp, err := ctx.Import(p, ".", 0)
		if err != nil {
			t.Fatalf("%s: %v", p, err)
		}
		todo = append(todo, bp.Imports...)
	}
	return seen
}

// n3e: the production binary imports no fake and no test support, under any of its tags.
func TestTheBinaryImportsNoFake(t *testing.T) {
	module := modulePath(t)
	for _, tags := range [][]string{nil, {"busfailpoints"}, {"teamchatrelease"}, {"tuwunel"}} {
		all := deps(t, module, module+"/cmd/teamchat", tags)
		if !all[module+"/internal/teamchat/member/cli"] {
			t.Fatalf("%v: the walk did not reach cli: %d packages", tags, len(all))
		}
		if bad := testOnly(all); len(bad) > 0 {
			t.Errorf("%v: cmd/teamchat imports %v", tags, bad)
		}
	}
	// The check can fail: a fake's own walk holds the fake and what it imports for tests.
	fake := deps(t, module, module+"/internal/teamchat/member/fakeinbox", nil)
	if bad := testOnly(fake); !slices.Contains(bad, module+"/internal/teamchat/member/fakeinbox") {
		t.Errorf("the fake's own walk: %v", bad)
	}
}

// kitReexec is the test re-exec helper, a package of the kit module (Plan 00270).
const kitReexec = "github.com/LongTermSupport/lts-agentic-go-kit/reexec"

// The check can fail on the re-exec helper too: an import of the kit's reexec is test support.
func TestTheReexecHelperIsTestOnly(t *testing.T) {
	if bad := testOnly(map[string]bool{kitReexec: true, "fmt": true}); !slices.Equal(bad, []string{kitReexec}) {
		t.Errorf("testOnly found %v, want only %s", bad, kitReexec)
	}
}

// testOnly is the packages of all that only tests may import: a fake, testing, reexec.
func testOnly(all map[string]bool) []string {
	var bad []string
	for p := range all {
		base := p[strings.LastIndex(p, "/")+1:]
		if strings.HasPrefix(base, "fake") || p == "testing" || p == kitReexec {
			bad = append(bad, p)
		}
	}
	slices.Sort(bad)
	return bad
}
