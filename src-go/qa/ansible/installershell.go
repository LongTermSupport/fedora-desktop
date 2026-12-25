package ansible

import (
	"errors"
	"io/fs"
	"path"
	"regexp"
	"strconv"
	"strings"
)

// systemInstallDir holds the kickstart files and the scripts run around an install.
const systemInstallDir = "fedora-install"

var (
	kickstartScript = regexp.MustCompile(`^%(?:pre|preinstall|post|onerror|traceback)\b`)
	interpreter     = regexp.MustCompile(`--interpreter[= ]\s*(\S+)`)
	shellProgram    = regexp.MustCompile(`(?:^|/)(?:ba)?sh$`)
)

// installerShell is the shell of the installer's folder: its bash files, and each script section
// of its kickstart files. A tree without the folder has none.
func installerShell(fsys fs.FS) []includeText {
	entries, err := fs.ReadDir(fsys, systemInstallDir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return []includeText{{rel: systemInstallDir, first: 1, taskAt: systemInstallDir, readFail: err.Error()}}
	}
	var out []includeText
	for _, entry := range entries {
		rel := path.Join(systemInstallDir, entry.Name())
		ext := path.Ext(rel)
		if entry.IsDir() || ext != ".bash" && ext != ".cfg" {
			continue
		}
		data, err := fs.ReadFile(fsys, rel)
		switch {
		case err != nil:
			out = append(out, includeText{rel: rel, first: 1, taskAt: rel, readFail: err.Error()})
		case ext == ".bash":
			out = append(out, includeText{rel: rel, first: 1, text: string(data), taskAt: rel})
		default:
			out = append(out, kickstartShell(rel, string(data))...)
		}
	}
	return out
}

// kickstartShell is each script section of one kickstart file whose interpreter is a shell, which
// it is when the section names none.
func kickstartShell(rel, text string) []includeText {
	var out []includeText
	open := false
	for i, line := range strings.SplitAfter(text, "\n") {
		switch {
		case strings.HasPrefix(line, "%end"):
			open = false
		case !open && kickstartScript.MatchString(line):
			named := interpreter.FindStringSubmatch(line)
			if named != nil && !shellProgram.MatchString(named[1]) {
				continue
			}
			open = true
			out = append(out, includeText{rel: rel, first: i + 2, taskAt: rel + ":" + strconv.Itoa(i+1)})
		case open:
			out[len(out)-1].text += line
		}
	}
	return out
}
