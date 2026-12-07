package unitsandbox

import (
	"io/fs"
	"slices"
	"testing"
	"testing/fstest"
)

// module is a module's tree: one judged renderer, one that no test judges for each key, and the
// files the scan must pass over.
var module = fstest.MapFS{
	"host/sandbox.go":           {Data: []byte(`const unit = "TemporaryFileSystem=/run"`)},
	"host/pids.go":              {Data: []byte(`const unit = "PrivatePIDs=yes"`)},
	"host/tmpfs.go":             {Data: []byte(`const unit = "TemporaryFileSystem=/var"`)},
	"host/plain.go":             {Data: []byte(`package host`)},
	"host/sandbox_test.go":      {Data: []byte(`const unit = "PrivatePIDs=yes"`)},
	"host/testdata/fixture.go":  {Data: []byte(`const unit = "PrivatePIDs=yes"`)},
	"testdata/top.go":           {Data: []byte(`const unit = "PrivatePIDs=yes"`)},
	"vendor/example.com/m/m.go": {Data: []byte(`const unit = "PrivatePIDs=yes"`)},
	"host/notes.txt":            {Data: []byte(`PrivatePIDs=yes`)},
	"host/link.go":              {Data: []byte("tmpfs.go"), Mode: 0o777 | fs.ModeSymlink},
}

func moduleFiles() []string {
	var out []string
	for name := range module {
		out = append(out, name)
	}
	slices.Sort(out)
	return out
}

func TestAGoFileWritingTheKeysThatNoTestJudgesIsAFinding(t *testing.T) {
	got, err := UnjudgedRenderers(module, moduleFiles(), []string{"host/sandbox.go"})
	if err != nil {
		t.Fatal(err)
	}
	want := []RendererFinding{{File: "host/pids.go", Key: "PrivatePIDs="}, {File: "host/tmpfs.go", Key: "TemporaryFileSystem="}}
	if !slices.Equal(got, want) {
		t.Fatalf("findings %v, want %v", got, want)
	}
	if s := got[0].String(); s != "host/pids.go writes PrivatePIDs= but no test judges what it renders" {
		t.Fatalf("finding reads %q", s)
	}
}

func TestEveryRendererJudgedIsNoFinding(t *testing.T) {
	got, err := UnjudgedRenderers(module, moduleFiles(), []string{"host/sandbox.go", "host/pids.go", "host/tmpfs.go"})
	if err != nil || len(got) != 0 {
		t.Fatalf("findings %v, error %v", got, err)
	}
}

// A file the list names that the tree cannot read is an error, never a pass over it.
func TestAListedFileTheTreeCannotReadIsAnError(t *testing.T) {
	if _, err := UnjudgedRenderers(module, []string{"host/gone.go"}, nil); err == nil {
		t.Fatal("a missing file was passed over")
	}
}
