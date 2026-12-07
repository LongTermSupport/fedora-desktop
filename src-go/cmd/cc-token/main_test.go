package main

import (
	"bytes"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/cctoken"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

func TestRunDispatchesThroughTheApp(t *testing.T) {
	var out, errOut bytes.Buffer
	app := cctoken.NewApp()
	app.Stdout, app.Stderr = &out, &errOut
	if code := run(app, []string{"args", "--token", "work", "--teams"}); code != term.ExitOK {
		t.Fatalf("exit %d, stderr %q", code, errOut.String())
	}
	if out.String() != "work\n--teams\n.\n" {
		t.Fatalf("stdout %q", out.String())
	}
}
