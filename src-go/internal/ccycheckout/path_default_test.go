//go:build !ccyteamstest

package ccycheckout

import "testing"

// The production build reads File whatever the environment says.
func TestNoEnvironmentRedirectsTheRecord(t *testing.T) {
	env := func(k string) string {
		if k == testFileEnv {
			return "/elsewhere"
		}
		return ""
	}
	if got := path(env); got != File {
		t.Fatalf("read %q, want %q", got, File)
	}
}
