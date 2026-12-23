package unitsandbox

import (
	"fmt"
	"io/fs"
	"slices"
	"strings"
)

// rendererKeys are the directives whose writer must have its rendered units judged: by Check for
// TemporaryFileSystem= and by CheckPIDNamespace for PrivatePIDs=.
var rendererKeys = []string{"TemporaryFileSystem=", "PrivatePIDs="}

// RendererFinding is a Go file that writes Key into a unit with no test judging what it renders.
type RendererFinding struct{ File, Key string }

func (f RendererFinding) String() string {
	return f.File + " writes " + f.Key + " but no test judges what it renders"
}

// UnjudgedRenderers is the guard that every Go file of a module that writes TemporaryFileSystem=
// or PrivatePIDs= is one whose rendered units a test judges. It takes the module's tree and the
// files to read (slash-separated from the tree's root, as git lists them), so each repository
// runs it over its own module. judged names the renderers a test judges with Check and
// CheckPIDNamespace. Tests, vendor/, testdata/ and symlinks are not renderers; a listed file the
// tree cannot read is an error, never a pass over it.
func UnjudgedRenderers(fsys fs.FS, files, judged []string) ([]RendererFinding, error) {
	var out []RendererFinding
	for _, name := range files {
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") || strings.HasPrefix(name, "vendor/") ||
			strings.HasPrefix(name, "testdata/") || strings.Contains(name, "/testdata/") {
			continue
		}
		info, err := fs.Lstat(fsys, name)
		if err != nil {
			return nil, fmt.Errorf("renderer scan: %w", err)
		}
		if !info.Mode().IsRegular() {
			continue
		}
		data, err := fs.ReadFile(fsys, name)
		if err != nil {
			return nil, fmt.Errorf("renderer scan: %w", err)
		}
		for _, key := range rendererKeys {
			if strings.Contains(string(data), key) && !slices.Contains(judged, name) {
				out = append(out, RendererFinding{File: name, Key: key})
			}
		}
	}
	return out, nil
}
