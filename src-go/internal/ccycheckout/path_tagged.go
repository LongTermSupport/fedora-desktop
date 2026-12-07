//go:build ccyteamstest

package ccycheckout

// testFileEnv names a stand-in for File.
const testFileEnv = "CCY_TEST_CHECKOUT_FILE"

// path is, in the binary the parity suites build with -tags ccyteamstest, the stand-in
// testFileEnv names instead of File, so a suite can run the commands over its own checkout. The
// production build never compiles this file.
func path(getenv func(string) string) string {
	if stand := getenv(testFileEnv); stand != "" {
		return stand
	}
	return File
}
