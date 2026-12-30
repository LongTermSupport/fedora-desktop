package fetchfail_test

import (
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/fetchfail"
)

// Every program the judge knows to read a download as something to run or unpack is one.
func TestEachReaderOfAPipeIsAUse(t *testing.T) {
	t.Parallel()
	for _, reader := range []string{
		"sh", "bash", "dash", "ksh", "zsh", "python", "python3 -", "perl", "ruby", "node", "php",
		"tar xz", "bsdtar -xf-", "cpio -i", "rpm2cpio -", "gpg --dearmor | tar x", "tee x.sh | bash",
	} {
		found, err := fetchfail.Findings("curl -sSL " + url + "| " + reader)
		if err != nil {
			t.Fatal(err)
		}
		if len(found) != 1 {
			t.Errorf("piped to %s: got %v, want one finding", reader, found)
		}
	}
}

// A mode that lets nobody run the file makes no command of it.
func TestOnlyAnExecutableModeIsAUse(t *testing.T) {
	t.Parallel()
	for mode, want := range map[string]int{"+x": 1, "u+rwx": 1, "a+rx": 1, "755": 1, "0755": 1, "0710": 1, "644": 0, "0600": 0, "u+rw": 0} {
		found, err := fetchfail.Findings("curl -sSL -o x " + url + "\nchmod " + mode + " x")
		if err != nil {
			t.Fatal(err)
		}
		if len(found) != want {
			t.Errorf("chmod %s: got %v, want %d finding(s)", mode, found, want)
		}
	}
}
