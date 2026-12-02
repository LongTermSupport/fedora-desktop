package main

import "testing"

func TestRunNeedsThePlanRootAndDispatchesThroughTheApp(t *testing.T) {
	// The wrapper hands the queue's folder over in the environment; without it nothing runs.
	if code := run(func(string) string { return "" }, []string{"--help"}); code != 64 {
		t.Fatalf("no plan root: exit %d", code)
	}
	env := func(string) string { return t.TempDir() }
	if code := run(env, []string{"--help"}); code != 0 {
		t.Fatalf("--help: exit %d", code)
	}
	if code := run(env, []string{"--frobnicate"}); code != 64 {
		t.Fatalf("--frobnicate: exit %d", code)
	}
}
