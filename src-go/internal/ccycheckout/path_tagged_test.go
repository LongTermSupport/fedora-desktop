//go:build ccyteamstest

package ccycheckout

import "testing"

// The parity suites' build reads the stand-in the environment names, else File.
func TestTheStandInRedirectsTheRecord(t *testing.T) {
	env := func(k string) string {
		if k == testFileEnv {
			return "/scratch/checkout"
		}
		return ""
	}
	if got := path(env); got != "/scratch/checkout" {
		t.Fatalf("read %q", got)
	}
	if got := path(noEnv); got != File {
		t.Fatalf("with no stand-in read %q, want %q", got, File)
	}
}
