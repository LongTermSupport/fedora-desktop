//go:build !ccyteamstest

package ccycheckout

// testFileEnv names the stand-in record that only the parity suites' build reads
// (path_tagged.go); this build ignores it.
const testFileEnv = "CCY_TEST_CHECKOUT_FILE"

// path is the record read: File itself, in every build but the parity suites'. No environment
// can point it elsewhere.
func path(func(string) string) string { return File }
