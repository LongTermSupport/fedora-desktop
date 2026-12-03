package ccylaunch

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/checkoutfile"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/stdinread"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// F16, the bash launcher's saved launch configuration (LastLaunch), which only the front reads
// and writes, always through internal/checkoutfile:
//
//   - `--read-launch-config CHECKOUT` hands the file back one `KEY<TAB>value` line per key, in
//     the file's order, for the bash to take with `read` (no source, no eval); no file is exit 0
//     and nothing. The file is read strictly (parseLastLaunch): a file that cannot be read or is
//     malformed is exit 1, one stderr line naming the path and the cause, nothing on stdout, and
//     the file is never changed.
//   - `--write-launch-config CHECKOUT` writes the text on stdin as the file, refusing text the
//     reader would refuse.
//   - `--launch-network CHECKOUT` prints the network the file joins (nothing for none or no
//     file); with `--forget NETWORK` it blanks LAST_NETWORK when it names NETWORK.
//
// CHECKOUT is an absolute path. Which keys a format needs, and what a format other than this
// ccy's means, is the launcher's to decide. Answered under CCY_LEGACY too: the bash launcher asks
// them, so handing them over would ask the bash itself.

const (
	launchConfigFlag   = "--read-launch-config"
	writeConfigFlag    = "--write-launch-config"
	launchNetworkFlag  = "--launch-network"
	launchConfigUsage  = "usage: claude-yolo " + launchConfigFlag + " CHECKOUT\n"
	writeConfigUsage   = "usage: claude-yolo " + writeConfigFlag + " CHECKOUT < TEXT\n"
	launchNetworkUsage = "usage: claude-yolo " + launchNetworkFlag + " CHECKOUT [--forget NETWORK]\n"
	maxLaunchConfig    = 64 << 10
)

// launchConfig is F16's read.
func (f Front) launchConfig() term.ExitCode {
	if len(f.Args) != 2 || !filepath.IsAbs(f.Args[1]) {
		return f.usage(launchConfigUsage)
	}
	saved, err := f.savedChoices(f.Args[1])
	if err != nil {
		return f.fail("ccy: cannot read the saved launch configuration " + err.Error())
	}
	var out strings.Builder
	for _, s := range saved.settings {
		out.WriteString(s.Key + "\t" + s.Value + "\n")
	}
	var p term.Printer
	p.Print(f.Stdout, out.String())
	if err := p.Err(); err != nil {
		return f.fail("ccy: could not write the saved launch configuration: " + err.Error())
	}
	return term.ExitOK
}

// saved is a checkout's saved choices as read: its real path, the file's bytes (nil for no
// file) and its settings.
type saved struct {
	checkout string
	content  []byte
	settings []setting
}

// savedChoices reads the file in the checkout at dir, read once, so what is judged is what is
// handed back. err is a file that does not read, its path first.
func (f Front) savedChoices(dir string) (saved, error) {
	checkout, err := checkoutfile.RealCheckout(dir)
	if err != nil {
		return saved{}, fmt.Errorf("in %s: %w", dir, err)
	}
	s := saved{checkout: checkout}
	content, present, err := checkoutfile.ReadFile(checkout, LastLaunch)
	if err != nil || !present {
		return s, err
	}
	if s.settings, err = parseLastLaunch(content); err != nil {
		return s, fmt.Errorf("%s: %w", lastLaunchPath(checkout), err)
	}
	s.content = content
	return s, nil
}

// writeLaunchConfig is F16's write.
func (f Front) writeLaunchConfig() term.ExitCode {
	if len(f.Args) != 2 || !filepath.IsAbs(f.Args[1]) {
		return f.usage(writeConfigUsage)
	}
	if f.Stdin == nil {
		return f.fail("ccy: " + writeConfigFlag + " writes its standard input, and there is none")
	}
	text, err := stdinread.Read(f.Stdin, stdinread.Options{
		Prog: "claude-yolo " + writeConfigFlag, Err: f.Stderr, Limit: maxLaunchConfig + 1,
		GiveUpAfter: stdinread.PipedGiveUp, RefuseTerminal: true, Clock: f.InputClock, IsTerminal: f.IsTerminal,
	})
	if err != nil {
		return f.fail("ccy: could not read the launch configuration to save: " + err.Error())
	}
	if len(text) > maxLaunchConfig {
		return f.fail("ccy: the launch configuration to save is longer than any ccy writes")
	}
	return f.saveChoices(f.Args[1], text, "")
}

// saveChoices writes text as the checkout's saved choices, saying said on stdout.
func (f Front) saveChoices(dir string, text []byte, said string) term.ExitCode {
	checkout, err := checkoutfile.RealCheckout(dir)
	if err != nil {
		return f.fail("ccy: cannot save the launch configuration in " + dir + ": " + err.Error())
	}
	if err := writeLastLaunch(checkout, text); err != nil {
		return f.fail("ccy: " + err.Error())
	}
	return f.say(said)
}

// launchNetwork is F16's network question and forget.
func (f Front) launchNetwork() term.ExitCode {
	forget := len(f.Args) == 4 && f.Args[2] == "--forget" && f.Args[3] != ""
	if (len(f.Args) != 2 && !forget) || !filepath.IsAbs(f.Args[1]) {
		return f.usage(launchNetworkUsage)
	}
	s, err := f.savedChoices(f.Args[1])
	if err != nil {
		return f.fail("ccy: cannot read the saved launch configuration " + err.Error())
	}
	var named string
	for _, setting := range s.settings {
		if setting.Key == "LAST_NETWORK" {
			named = setting.Value
		}
	}
	if !forget {
		if named == "" {
			return term.ExitOK
		}
		return f.say(named + "\n")
	}
	network := f.Args[3]
	if s.content == nil || named != network {
		return term.ExitOK
	}
	// The file parsed strictly, so the network is on exactly this line, once.
	text := strings.Replace("\n"+string(s.content), "\nLAST_NETWORK=\""+network+"\"\n", "\nLAST_NETWORK=\"\"\n", 1)[1:]
	return f.saveChoices(s.checkout, []byte(text), "Cleared "+network+" from the Quick Launch configuration ("+lastLaunchPath(s.checkout)+").\n")
}

// say prints text on stdout; nothing is exit 0 too.
func (f Front) say(text string) term.ExitCode {
	var p term.Printer
	p.Print(f.Stdout, text)
	if err := p.Err(); err != nil {
		return f.fail("ccy: could not write the answer: " + err.Error())
	}
	return term.ExitOK
}
