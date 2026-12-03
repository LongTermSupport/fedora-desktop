package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestRunNeedsThePlanRootAndDispatchesThroughTheApp(t *testing.T) {
	// The wrapper hands the queue's folder over in the environment; without it nothing runs.
	var out, errOut bytes.Buffer
	if code := run(func(string) string { return "" }, []string{"--list"}, &out, &errOut); code != 64 {
		t.Fatalf("no plan root: exit %d", code)
	}
	if !strings.Contains(errOut.String(), "META_DEPLOY_PLAN_ROOT is not set") || out.Len() != 0 {
		t.Fatalf("no plan root: stdout %q stderr %q", out.String(), errOut.String())
	}
	env := func(string) string { return t.TempDir() }
	if code := run(env, []string{"--frobnicate"}, &out, &errOut); code != 64 {
		t.Fatalf("--frobnicate: exit %d", code)
	}
}

// Asking for help needs no environment: the usage is on stdout before the plan root is read.
func TestHelpNeedsNoPlanRoot(t *testing.T) {
	var out, errOut bytes.Buffer
	getenv := func(string) string { t.Fatal("asking for help read the environment"); return "" }
	if code := run(getenv, []string{"--help"}, &out, &errOut); code != 0 ||
		!strings.Contains(out.String(), "meta-deploy") || errOut.Len() != 0 {
		t.Fatalf("--help: exit %d stdout %q stderr %q", code, out.String(), errOut.String())
	}
}
