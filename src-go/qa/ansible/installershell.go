package ansible

import (
	"errors"
	"io/fs"
	"path"
	"regexp"
	"slices"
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

// installerShell is the shell of the installer's folder and those in it: its bash and sh files, and
// each script section of its kickstart files. A tree without the folder has none.
func installerShell(fsys fs.FS) []includeText {
	var out []includeText
	unread := func(rel string, err error) {
		out = append(out, includeText{rel: rel, first: 1, taskAt: rel, readFail: err.Error()})
	}
	err := fs.WalkDir(fsys, systemInstallDir, func(rel string, entry fs.DirEntry, err error) error {
		if err != nil {
			if !errors.Is(err, fs.ErrNotExist) || rel != systemInstallDir {
				unread(rel, err)
			}
			return nil
		}
		if !entry.Type().IsRegular() || !slices.Contains([]string{".bash", ".sh", ".cfg"}, path.Ext(rel)) {
			return nil
		}
		data, err := fs.ReadFile(fsys, rel)
		switch {
		case err != nil:
			unread(rel, err)
		case path.Ext(rel) == ".cfg":
			out = append(out, kickstartShell(rel, string(data))...)
		default:
			out = append(out, includeText{rel: rel, first: 1, text: string(data), taskAt: rel})
		}
		return nil
	})
	if err != nil {
		unread(systemInstallDir, err)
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
