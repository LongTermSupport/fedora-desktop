package lightning

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/matrixclients"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// lookKeys are a team's look (L18): the settings Lightning keeps in matrix-client.conf that are
// appearance only, as Lightning names them (QSettings keys, src/app/SettingsManager.cpp and its
// header), and the composer's Enter key, which the owner wants alike in every team. Never an
// account, session, homeserver, secret, window place, folder or file path: ui/importedFonts names font files, ui/language is the locale, and the account's own copy of a
// key ([accounts] <slug>\<key>) is the account's. Plan 00276's subagent report
// 261202-seed-look.md cites each key's source line.
var lookKeys = []string{
	"composer/enterInsertsNewline",
	"nhekoCompactWidths/shell/roomListExpandedWidth",
	"nhekoCompactWidths/shell/roomListWidth",
	"nhekoCompactWidths/shell/sidePanelWidth",
	"nhekoCompactWidths/shell/spacesRailWidth",
	"shell/memberPanelOpen",
	"shell/roomListExpandedWidth",
	"shell/roomListSort",
	"shell/roomListVisible",
	"shell/roomListWidth",
	"shell/sidePanelWidth",
	"shell/spaceBannerExpanded",
	"shell/spaceBannersVisible",
	"shell/spacesRailDepthStyle",
	"shell/spacesRailVisible",
	"shell/spacesRailWidth",
	"timeline/avatars",
	"timeline/collapseEmbeds",
	"timeline/largeEmoji",
	"timeline/messageActions",
	"timeline/reactions",
	"timeline/readReceipts",
	"ui/bubbleScope",
	"ui/clockFormat",
	"ui/compactRoomList",
	"ui/disableCursorBlink",
	"ui/hiddenComposerButtons",
	"ui/highContrast",
	"ui/interfaceZoom",
	"ui/layoutPreset",
	"ui/messageLayout",
	"ui/messageSpacing",
	"ui/monoFont",
	"ui/nameColorCorrection",
	"ui/nhekoCompact/messageLayout",
	"ui/nhekoCompact/messageSpacing",
	"ui/nhekoCompact/threadPlacement",
	"ui/reducedMotion",
	"ui/roomNavigationLayout",
	"ui/showBridgeBadges",
	"ui/showProfileColors",
	"ui/smoothScrolling",
	"ui/textRendering",
	"ui/textScale",
	"ui/theme",
	"ui/threadPlacement",
	"ui/threadStyle",
	"ui/uiFont",
	"ui/underlineLinks",
}

// lockIn is the file, in an instance, Lightning holds an flock(2) on for as long as it runs: its
// single-instance guard over its data root (src/app/SingleInstanceGuard.cpp), which works across
// Flatpak's pid namespaces.
const lockIn = "data/MatrixClient/matrix-client/instance-matrix-client.lock"

// accountsGroup is the INI section Lightning keeps each account's settings in, one key prefix
// (its slug) per account; a look key under it is that account's copy of the key.
const accountsGroup = "accounts"

// lookDefaults are look keys a seed may preset away from Lightning's default, each with that
// default: a team given another team's look takes the other team's value, or this one when its
// file has none (Lightning writes a setting only once it is changed). The spaces rail is shown
// by default (src/settings/SettingsSchemaTable.inc, spacesRailVisible, true), and a new team
// with no look source may be seeded with it hidden.
var lookDefaults = map[string]string{"shell/spacesRailVisible": "true"}

// lookFrom is the look a team's settings file gives another team: lookOf, with Lightning's
// default for each lookDefaults key the file does not hold.
func lookFrom(text string) map[string]string {
	look := lookOf(text)
	for name, value := range lookDefaults {
		if _, ok := look[name]; !ok {
			look[name] = value
		}
	}
	return look
}

// iniLines is a settings file's lines, without the newline ending the last.
func iniLines(text string) []string {
	return strings.Split(strings.TrimSuffix(text, "\n"), "\n")
}

// header is the section a "[name]" line opens.
func header(line string) (string, bool) {
	trimmed := strings.TrimSpace(line)
	if len(trimmed) < 2 || trimmed[0] != '[' || trimmed[len(trimmed)-1] != ']' {
		return "", false
	}
	return trimmed[1 : len(trimmed)-1], true
}

// keyName is a key line's setting as Lightning names it: QSettings writes the first part of a
// name as the section, the rest with "\" for "/", and a name with no group under [General].
func keyName(section, key string) string {
	name := strings.ReplaceAll(key, `\`, "/")
	if section == "General" {
		return name
	}
	return section + "/" + name
}

// lookOf is the look a settings file holds: each allow-listed key and its value as written.
func lookOf(text string) map[string]string {
	look := map[string]string{}
	section := ""
	for _, line := range iniLines(text) {
		if s, ok := header(line); ok {
			section = s
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if name := keyName(section, strings.TrimSpace(key)); ok && slices.Contains(lookKeys, name) {
			look[name] = strings.TrimSpace(value)
		}
	}
	return look
}

// withLook is text with look in it: each look key's line given the look's value (and each
// account's copy of it, so the account sees it too), a missing key added at the end of its
// section, a missing section at the end; every other line as it was.
func withLook(text string, look map[string]string) string {
	lines := iniLines(text)
	set, ends := setLook(lines, look)
	missing := map[string][]string{}
	for _, name := range lookKeys {
		value, found := look[name]
		group, rest, grouped := strings.Cut(name, "/")
		if found && grouped && !set[name] {
			missing[group] = append(missing[group], strings.ReplaceAll(rest, "/", `\`)+"="+value)
		}
	}
	out := make([]string, 0, len(lines)+len(look)+2*len(missing))
	for i, line := range lines {
		out = append(out, line)
		for _, group := range slices.Sorted(maps.Keys(ends)) {
			if ends[group] == i {
				out = append(out, missing[group]...)
				delete(missing, group)
			}
		}
	}
	for _, group := range slices.Sorted(maps.Keys(missing)) {
		if len(out) > 0 && strings.TrimSpace(out[len(out)-1]) != "" {
			out = append(out, "")
		}
		out = append(out, "["+group+"]")
		out = append(out, missing[group]...)
	}
	return strings.Join(out, "\n") + "\n"
}

// setLook gives each look key's line in lines, and each account's copy of one, the look's value.
// It is the look keys it found and the index of each section's last line.
func setLook(lines []string, look map[string]string) (map[string]bool, map[string]int) {
	set := map[string]bool{}
	ends := map[string]int{}
	section := ""
	for i, line := range lines {
		if s, ok := header(line); ok {
			section = s
			ends[s] = i
			continue
		}
		key, _, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		ends[section] = i
		name := keyName(section, key)
		if value, ok := look[name]; ok {
			lines[i] = key + "=" + value
			set[name] = true
		} else if value, ok := accountCopy(name, look); ok {
			lines[i] = key + "=" + value
		}
	}
	return set, ends
}

// accountCopy is the look's value for an account's own copy of a look key.
func accountCopy(name string, look map[string]string) (string, bool) {
	rest, ok := strings.CutPrefix(name, accountsGroup+"/")
	if !ok {
		return "", false
	}
	slug, key, ok := strings.Cut(rest, "/")
	if !ok || slug == "" {
		return "", false
	}
	value, ok := look[key]
	return value, ok
}

// readSettings is a settings file's text, false when there is none; anything there that is not
// a regular file is refused, never followed.
func readSettings(path string) (string, bool, error) {
	info, err := os.Lstat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return "", false, nil
	case err != nil:
		return "", false, err
	case !info.Mode().IsRegular():
		return "", false, refuse("%s is not a regular file", path)
	}
	data, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return "", false, err
	}
	return string(data), true, nil
}

// seedSettings is a new settings file's text (L7, L18): the homeserver, and with a look named
// the look of that team's settings file, or a NOLOOK line when it has none yet.
func (t tree) seedSettings(w *writer, e entry) (string, error) {
	seed := newSettings(e.baseURL)
	if e.lookFrom == "" {
		return seed, nil
	}
	from := filepath.Join(t.team(e.lookFrom), settingsIn)
	text, found, err := readSettings(from)
	if err != nil {
		return "", err
	}
	if !found {
		w.lines = append(w.lines, "NOLOOK\t"+from)
		return seed, nil
	}
	return withLook(seed, lookFrom(text)), nil
}

// newSettings is a new instance's settings file with no look source (L7): its homeserver, Enter
// inserting a newline in the composer (composer/enterInsertsNewline, false in Lightning by
// default), so a message is sent with Ctrl+Enter or the send button, the spaces rail hidden
// (shell/spacesRailVisible), so a new team opens with one sidebar, and closing the window
// keeping the instance running in the system tray (Plan 00265 R20). The tray key,
// shell/closeToTray, is false in Lightning by default (src/settings/SettingsSchemaTable.inc,
// closeToTray; src/app/SettingsManager.cpp, kCloseToTray), and on Linux it also puts up the tray
// icon (AppController::applyTrayState). It is behaviour, not appearance, so it is no look key: a
// team seeded from a look keeps it on, and copy-look never carries it.
func newSettings(baseURL string) string {
	return "[homeserver]\nurl=" + baseURL + "\n\n[composer]\nenterInsertsNewline=true\n\n[shell]\nspacesRailVisible=false\ncloseToTray=true\n"
}

// copyLookArgs is copy-look's two teams, from --from and --to, each given once (L19).
func copyLookArgs(args []string) (string, string, bool) {
	if len(args) != 4 {
		return "", "", false
	}
	given := map[string]string{}
	for i := 0; i < len(args); i += 2 {
		flag := args[i]
		if _, seen := given[flag]; seen || (flag != "--from" && flag != "--to") {
			return "", "", false
		}
		given[flag] = args[i+1]
	}
	return given["--from"], given["--to"], true
}

// copyLook copies the look of from's settings file into to's (L19), only while to's instance is
// closed, holding Lightning's own lock on it so none starts meanwhile. It does not ask the v2
// consent: it writes only the look's appearance keys into an instance that already exists, never a
// homeserver or a session.
func (a App) copyLook(list matrixclients.List, home, from, to string) term.ExitCode {
	for flag, team := range map[string]string{"--from": from, "--to": to} {
		if !teamName.MatchString(team) {
			return a.report(refuse("copy-look: %s must match %s", flag, teamPattern))
		}
	}
	if from == to {
		return a.report(refuse("copy-look: --from and --to must name two different teams"))
	}
	client, err := lightningClient(list)
	if err != nil {
		return a.fail(term.ExitFailure, err.Error())
	}
	t := tree{home: home, root: filepath.Join(home, client.FlatpakDir()), appID: client.AppID}
	source, found, err := readSettings(filepath.Join(t.team(from), settingsIn))
	if err != nil {
		return a.report(err)
	}
	if !found {
		return a.say("skipped: " + from + " has no Lightning settings file yet")
	}
	target := filepath.Join(t.team(to), settingsIn)
	info, err := os.Lstat(target)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return a.report(refuse("%s has no Lightning settings file (%s): apply writes it", to, target))
	case err != nil:
		return a.report(err)
	case !info.Mode().IsRegular():
		return a.report(refuse("%s is not a regular file", target))
	}
	lock, open, err := lockInstance(t.team(to))
	if err != nil {
		return a.report(err)
	}
	if open {
		return a.say("skipped: " + to + " is open")
	}
	code := a.writeLook(target, lookFrom(source), info.Mode().Perm())
	if lock != nil {
		if err := lock.Close(); err != nil {
			return a.fail(term.ExitFailure, "releasing "+to+"'s instance lock: "+err.Error())
		}
	}
	return code
}

// writeLook replaces target whole, at mode, with look in it, when that changes it.
func (a App) writeLook(target string, look map[string]string, mode fs.FileMode) term.ExitCode {
	text, found, err := readSettings(target)
	if err != nil {
		return a.report(err)
	}
	if !found {
		return a.report(refuse("%s went away while its look was copied", target))
	}
	next := withLook(text, look)
	if next == text {
		return term.ExitOK
	}
	tmp, err := temporary(target, next, mode)
	if err != nil {
		return a.report(err)
	}
	if err := os.Rename(tmp, target); err != nil {
		return a.report(errors.Join(err, os.Remove(tmp)))
	}
	return a.say("CHANGED\t" + target)
}

// say is one stdout line, then exit 0.
func (a App) say(line string) term.ExitCode {
	if err := writeAll(a.Stdout, line+"\n"); err != nil {
		return a.fail(term.ExitFailure, "writing the result: "+err.Error())
	}
	return term.ExitOK
}

// lockInstance takes the lock Lightning holds while a team's instance runs, as Lightning's own
// probe does (O_RDWR|O_CREAT, mode 0600, flock(2) LOCK_EX|LOCK_NB). It is the open lock, or
// open true when Lightning holds it. An instance never started has no data root and no lock.
func lockInstance(team string) (*os.File, bool, error) {
	path := filepath.Join(team, lockIn)
	info, err := os.Lstat(filepath.Dir(path))
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, false, nil
	case err != nil:
		return nil, false, err
	case !info.IsDir():
		return nil, false, refuse("%s is not a directory", filepath.Dir(path))
	}
	f, err := os.OpenFile(filepath.Clean(path), os.O_RDWR|os.O_CREATE|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, settingsMode)
	if err != nil {
		return nil, false, fmt.Errorf("opening %s: %w", path, err)
	}
	for {
		err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if !errors.Is(err, syscall.EINTR) {
			break
		}
	}
	switch {
	case errors.Is(err, syscall.EWOULDBLOCK):
		return nil, true, f.Close()
	case err != nil:
		return nil, false, errors.Join(fmt.Errorf("locking %s: %w", path, err), f.Close())
	}
	return f, false, nil
}
