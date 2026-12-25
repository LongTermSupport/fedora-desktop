package wsi

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

// deadlineError is what execx.OS returns for a command its context's deadline ended.
func deadlineError() error { return fmt.Errorf("run gdbus: %w", context.DeadlineExceeded) }

const (
	ctrlV      = "key 29:1 47:1 47:0 29:0"
	ctrlShiftV = "key 29:1 42:1 47:1 47:0 42:0 29:0"
	shiftIns   = "key 42:1 110:1 110:0 42:0"
	enterKey   = "key 28:1 28:0"
	ctrlS      = "key 29:1 31:1 31:0 29:0"
	ctrlEnter  = "key 29:1 28:1 28:0 29:0"
	editor     = "('org.gnome.TextEditor', false, true, true, false)"
	unfocused  = "('org.gnome.TextEditor', false, true, false, false)"
	closedWin  = "('', false, false, false, true)"
)

// paste runs one auto-paste dictation on Wayland with the panel answering replies in turn.
func paste(t *testing.T, replies []string, args ...string) (*kit, int) {
	t.Helper()
	k := newKit(t)
	k.desktop()
	k.pasteKeys = replies
	code := k.exec(append([]string{"-a"}, args...)...)
	return k, int(code)
}

func repeat(s string, n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = s
	}
	return out
}

func TestW30ThePanelNamesTheKeyAndTheSave(t *testing.T) {
	k, code := paste(t, []string{editor}, "--paste-with-shift", "1")
	if code != 0 || k.keys() != ctrlV+" | "+enterKey+" | "+ctrlS {
		t.Fatalf("exit %d keys %q: %s", code, k.keys(), k.errb.String())
	}
	// Once before the paste and once before the Enter (W33)
	if k.asked != 2 || k.copied["wl-copy"] != "Hello world" {
		t.Fatalf("asked %d copied %q", k.asked, k.copied)
	}
	k.wantStderr("[WSI] Pasting into 'org.gnome.TextEditor': Ctrl+V, then Ctrl+S")
	k.wantStderr("'org.gnome.TextEditor' still has focus before the Enter")
	k.wantStderr("[WSI] Save simulated via Ctrl+S")
	// No fixed wait before the paste: the read-back is the gate (W32)
	if st := k.states(); st[len(st)-1] != "SUCCESS" || !slices.Equal(k.sleeps[len(k.sleeps)-1:], []time.Duration{300 * time.Millisecond}) || slices.Contains(k.sleeps, 50*time.Millisecond) {
		t.Fatalf("states %q sleeps %v", st, k.sleeps)
	}
	if n := k.notes(); n[len(n)-1] != "'Hello world'|'audio-input-microphone'|3000" {
		t.Fatalf("notes %q", n)
	}

	k, code = paste(t, []string{"('kitty', true, false, true, false)"}, "--paste-with-shift", "0")
	if code != 0 || k.keys() != ctrlShiftV+" | "+enterKey {
		t.Fatalf("a terminal, whatever was chosen at Insert: exit %d keys %q", code, k.keys())
	}
	k, code = paste(t, []string{editor}, "--paste-with-shift", "1", "--no-auto-enter")
	if code != 0 || k.keys() != ctrlV+" | "+ctrlS {
		t.Fatalf("no Enter: keys %q", k.keys())
	}
	k, code = paste(t, []string{"('kitty', true, false)"}, "--paste-with-shift", "0")
	if code != 0 || k.keys() != ctrlShiftV+" | "+enterKey {
		t.Fatalf("a three-field answer: keys %q", k.keys())
	}
}

// pasteRuled is paste with a paste-rules.json in place.
func pasteRuled(t *testing.T, rules string, replies []string, args ...string) (*kit, int) {
	t.Helper()
	k := newKit(t)
	k.desktop()
	dir := filepath.Join(k.home, ".config", "speech-to-text")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "paste-rules.json"), []byte(rules), 0o600); err != nil {
		t.Fatal(err)
	}
	k.pasteKeys = replies
	return k, int(k.exec(append([]string{"-a"}, args...)...))
}

const lightning = "('org.lightning_matrix.Lightning', false, false, true, false)"

// Lightning sends a message on Ctrl+Enter; a plain Enter only adds a line (issue #726).
func TestW36ARuleSendsCtrlEnterForLightning(t *testing.T) {
	rules := `[{"app": "^org\\.lightning_matrix\\.Lightning$", "send_keys": "Ctrl+Enter"}]`
	k, code := pasteRuled(t, rules, []string{lightning}, "--paste-with-shift", "1")
	if code != 0 || k.keys() != ctrlV+" | "+ctrlEnter {
		t.Fatalf("exit %d keys %q: %s", code, k.keys(), k.errb.String())
	}
	k.wantStderr("[WSI] Pasting into 'org.lightning_matrix.Lightning' (paste rule 1): Ctrl+V, then Ctrl+Enter")
	// The rule's send is judged before like the Enter (W33): asked again before it
	if k.asked != 2 {
		t.Fatalf("asked %d", k.asked)
	}

	k, code = pasteRuled(t, rules, []string{lightning}, "--paste-with-shift", "1", "--no-auto-enter")
	if code != 0 || k.keys() != ctrlV {
		t.Fatalf("--no-auto-enter sends nothing: keys %q", k.keys())
	}

	// No rule matches: the defaults, the editor's save included
	k, code = pasteRuled(t, rules, []string{editor}, "--paste-with-shift", "1")
	if code != 0 || k.keys() != ctrlV+" | "+enterKey+" | "+ctrlS {
		t.Fatalf("no match: keys %q", k.keys())
	}
	// No panel answer, no window class: no rule
	k, code = pasteRuled(t, rules, nil, "--paste-with-shift", "1")
	if code != 0 || k.keys() != ctrlShiftV+" | "+enterKey {
		t.Fatalf("no answer: keys %q", k.keys())
	}
}

func TestW36ARuleReplacesThePasteAndTheWholeSend(t *testing.T) {
	rules := `[{"app": "TextEditor", "paste_keys": "Ctrl+Shift+V", "send_keys": "Enter Ctrl+S"},
		{"app": "TextEditor", "send_keys": "none"}]`
	k, code := pasteRuled(t, rules, []string{editor}, "--paste-with-shift", "1")
	if code != 0 || k.keys() != ctrlShiftV+" | "+enterKey+" | "+ctrlS {
		t.Fatalf("exit %d keys %q: %s", code, k.keys(), k.errb.String())
	}
	k.wantStderr("[WSI] Pasting into 'org.gnome.TextEditor' (paste rule 1): Ctrl+Shift+V, then Enter Ctrl+S")

	// none: the panel's save is replaced too, and nothing is due, so no second question
	k, code = pasteRuled(t, `[{"app": "TextEditor", "send_keys": "none"}]`, []string{editor}, "--paste-with-shift", "1")
	if code != 0 || k.keys() != ctrlV || k.asked != 1 {
		t.Fatalf("none: exit %d keys %q asked %d", code, k.keys(), k.asked)
	}
	k.wantStderr("(paste rule 1): Ctrl+V, then nothing")
}

func TestW36ARuleKeyFailureIsAProblemAndThePasteStands(t *testing.T) {
	k := newKit(t)
	k.desktop()
	dir := filepath.Join(k.home, ".config", "speech-to-text")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "paste-rules.json"), []byte(`[{"app": "Lightning", "send_keys": "Ctrl+Enter Ctrl+S"}]`), 0o600); err != nil {
		t.Fatal(err)
	}
	k.pasteKeys = []string{lightning}
	k.run.On([]string{"ydotool", "key", "29:1", "28:1"}, execx.Result{ExitCode: 3})
	if code := k.exec("-a", "--paste-with-shift", "1"); code != 0 {
		t.Fatalf("the paste stands: exit %d", code)
	}
	k.wantStderr("[ERROR] ydotool Ctrl+Enter simulation failed (exit code: 3)")
	if k.keys() != ctrlV+" | "+ctrlEnter {
		t.Fatalf("the send stops at its first failure: keys %q", k.keys())
	}
}

func TestW36XDGConfigHomeIsWhereTheRulesAre(t *testing.T) {
	k := newKit(t)
	k.desktop()
	cfg := filepath.Join(k.home, "cfg")
	k.env["XDG_CONFIG_HOME"] = cfg
	if err := os.MkdirAll(filepath.Join(cfg, "speech-to-text"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfg, "speech-to-text", "paste-rules.json"), []byte(`[{"app": "Lightning", "send_keys": "Ctrl+Enter"}]`), 0o600); err != nil {
		t.Fatal(err)
	}
	k.pasteKeys = []string{lightning}
	if code := k.exec("-a", "--paste-with-shift", "1"); code != 0 || k.keys() != ctrlV+" | "+ctrlEnter {
		t.Fatalf("exit %d keys %q", code, k.keys())
	}
}

// A bad rule stops the run before it records, with the cause named; it is never skipped.
func TestW36ABadRuleFailsBeforeTheRecording(t *testing.T) {
	for _, c := range []struct{ rules, cause string }{
		{`[{"app": "(", "send_keys": "Enter"}]`, `rule 1: app pattern "(" does not compile`},
		{`[{"app": "x", "send_keys": "Ctrl+Entr"}]`, `rule 1 send_keys: unknown key "Entr"`},
	} {
		k, code := pasteRuled(t, c.rules, []string{lightning}, "--paste-with-shift", "1")
		if code != 1 || k.called("pw-record") || k.keys() != "" {
			t.Fatalf("%s: exit %d keys %q recorded %v", c.rules, code, k.keys(), k.called("pw-record"))
		}
		k.wantStderr("[ERROR] Cannot use the paste rules in " + filepath.Join(k.home, ".config", "speech-to-text", "paste-rules.json") + ": " + c.cause)
	}

	// Without auto-paste the file is not read
	k := newKit(t)
	k.desktop()
	dir := filepath.Join(k.home, ".config", "speech-to-text")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "paste-rules.json"), []byte(`not json`), 0o600); err != nil {
		t.Fatal(err)
	}
	if code := k.exec(); code != 0 {
		t.Fatalf("no -a: exit %d: %s", code, k.errb.String())
	}
}

func TestW30APanelThatCannotAnswerLeavesTheKeyChosenAtInsert(t *testing.T) {
	k, code := paste(t, nil, "--paste-with-shift", "1")
	if code != 0 || k.keys() != ctrlShiftV+" | "+enterKey {
		t.Fatalf("exit %d keys %q", code, k.keys())
	}
	k.wantStderr("WARN: The panel did not say how to paste into the focused window (gdbus exited 1: Error: GDBus.Error:org.freedesktop.DBus.Error.UnknownMethod: No such method); using the key chosen at Insert")

	k = newKit(t)
	k.desktop()
	k.run.On([]string{"gdbus", "call", "--session", "--dest", "org.gnome.Shell"}, execx.Result{})
	k.run.OnError([]string{"gdbus", "call", "--session", "--dest", "org.gnome.Shell"}, deadlineError())
	if code := k.exec("-a", "--paste-with-shift", "0"); code != 0 || k.keys() != ctrlV+" | "+enterKey {
		t.Fatalf("exit %d keys %q", code, k.keys())
	}
	k.wantStderr("(no answer within 2 s)")
}

func TestW30FocusIsWaitedForThenMustSettle(t *testing.T) {
	replies := append([]string{unfocused, unfocused}, editor)
	k, code := paste(t, replies, "--paste-with-shift", "1")
	if code != 0 || k.keys() != ctrlV+" | "+enterKey+" | "+ctrlS {
		t.Fatalf("exit %d keys %q", code, k.keys())
	}
	if k.asked != 3+5+1 {
		t.Fatalf("asked %d", k.asked)
	}
	k.wantStderr("WARN: 'org.gnome.TextEditor' lost focus during the dictation; waiting for the panel to give it focus back")
	k.wantStderr("'org.gnome.TextEditor' has focus back; pasting once it has kept it for 5 more checks, 0.1 s apart")
	k.wantStderr("Waiting 1.0 s before the Enter: focus was given back for this paste")
	k.wantStderr("'org.gnome.TextEditor' still has focus before the Enter")

	k, code = paste(t, []string{unfocused, editor, editor, unfocused, editor}, "--paste-with-shift", "1")
	if code != 0 || k.asked != 4+1+5+1 || k.keys() != ctrlV+" | "+enterKey+" | "+ctrlS {
		t.Fatalf("a loss while settling starts the settle again: asked %d keys %q", k.asked, k.keys())
	}
	k.wantStderr("WARN: 'org.gnome.TextEditor' lost focus again before the paste")
}

func TestW33FocusIsAskedAgainBeforeTheEnterAfterARetake(t *testing.T) {
	retaken := append([]string{unfocused}, repeat(editor, 6)...)
	k, code := paste(t, append(append(retaken, unfocused), editor), "--paste-with-shift", "1")
	if code != 0 || k.asked != 7+1+1+5 || k.keys() != ctrlV+" | "+enterKey+" | "+ctrlS {
		t.Fatalf("exit %d asked %d keys %q", code, k.asked, k.keys())
	}
	k.wantStderr("WARN: 'org.gnome.TextEditor' lost focus again after the paste; giving it focus back before the Enter")
	k.wantStderr("'org.gnome.TextEditor' has kept focus again; sending the Enter")

	k, code = paste(t, append(retaken, closedWin), "--paste-with-shift", "1")
	if code != 1 || k.keys() != ctrlV {
		t.Fatalf("closed after the paste: exit %d keys %q", code, k.keys())
	}
	k.wantStderr("[ERROR] The text was pasted but not sent: the window this dictation started in was closed")
	if n := k.notes(); n[len(n)-1] != "'The text was pasted but not sent: the window this dictation started in was closed. No Enter was pressed.'|'dialog-error'|0" {
		t.Fatalf("notes %q", n)
	}
	if !slices.Contains(k.states(), "ERROR") {
		t.Fatalf("states %q", k.states())
	}

	k, code = paste(t, append(retaken, "('kitty', true, false)"), "--paste-with-shift", "1")
	if code != 0 || k.keys() != ctrlV+" | "+enterKey+" | "+ctrlS {
		t.Fatalf("a panel that does not pin: exit %d keys %q", code, k.keys())
	}
	k.wantStderr("the panel does not pin focus, so it cannot say whether the window still has it; sending the Enter")
}

// Owner sheet A13: the target is asked again before every Enter or save, not only after a
// retake; with no retake the wait stays 0.3 s.
func TestW33FocusIsAskedAgainBeforeEveryEnter(t *testing.T) {
	const notSent = "'The text was pasted but not sent: the window this dictation started in was closed. No Enter was pressed.'|'dialog-error'|0"
	k, code := paste(t, []string{editor, closedWin}, "--paste-with-shift", "1")
	if code != 1 || k.keys() != ctrlV || k.asked != 2 {
		t.Fatalf("closed after the paste: exit %d keys %q asked %d", code, k.keys(), k.asked)
	}
	k.wantStderr("[ERROR] The text was pasted but not sent: the window this dictation started in was closed")
	if n := k.notes(); n[len(n)-1] != notSent {
		t.Fatalf("notes %q", n)
	}
	if slices.Contains(k.sleeps, enterDelayAfterRetake) || !slices.Contains(k.sleeps, enterDelay) {
		t.Fatalf("no retake, so no 1 s wait: sleeps %v", k.sleeps)
	}

	k, code = paste(t, append([]string{editor}, repeat(unfocused, focusPolls+1)...), "--paste-with-shift", "1")
	if code != 1 || k.keys() != ctrlV {
		t.Fatalf("focus lost after the paste: exit %d keys %q", code, k.keys())
	}
	k.wantStderr("WARN: 'org.gnome.TextEditor' lost focus again after the paste; giving it focus back before the Enter")
	k.wantStderr("[ERROR] The text was pasted but not sent: the window this dictation started in would not take focus back")

	k, code = paste(t, []string{editor, closedWin}, "--paste-with-shift", "1", "--no-auto-enter")
	if code != 1 || k.keys() != ctrlV {
		t.Fatalf("the save alone is checked too: exit %d keys %q", code, k.keys())
	}

	k, code = paste(t, []string{"('kitty', true, false, true, false)", closedWin}, "--paste-with-shift", "0", "--no-auto-enter")
	if code != 0 || k.keys() != ctrlShiftV || k.asked != 1 {
		t.Fatalf("no key after the paste, nothing to ask: exit %d keys %q asked %d", code, k.keys(), k.asked)
	}
}

func TestW31NothingIsPressedForAClosedOrUnfocusedWindow(t *testing.T) {
	k, code := paste(t, []string{closedWin}, "--paste-with-shift", "1")
	if code != 1 || k.keys() != "" || k.copied["wl-copy"] != "Hello world" {
		t.Fatalf("exit %d keys %q copied %q", code, k.keys(), k.copied)
	}
	if n := k.notes(); n[len(n)-1] != "'Nothing was pasted: the window this dictation started in was closed. The text is on the clipboard: Ctrl+V.'|'dialog-error'|0" {
		t.Fatalf("notes %q", n)
	}
	k, code = paste(t, []string{unfocused}, "--paste-with-shift", "1")
	if code != 1 || k.keys() != "" || k.asked != 21 {
		t.Fatalf("exit %d keys %q asked %d", code, k.keys(), k.asked)
	}
	k.wantStderr("Nothing was pasted: the window this dictation started in would not take focus back")
}

// Issue #106: the panel says another Ptyxis tab is showing than at Insert; the text stays
// on the clipboard and nothing is pressed, before the paste or before its Enter.
func TestW31NothingIsPressedIntoAnotherTab(t *testing.T) {
	const otherTab = "('org.gnome.Ptyxis', true, false, true, false, true)"
	const sameTab = "('org.gnome.Ptyxis', true, false, true, false, false)"
	k, code := paste(t, []string{otherTab}, "--paste-with-shift", "1")
	if code != 1 || k.keys() != "" || k.asked != 1 || k.copied["wl-copy"] != "Hello world" {
		t.Fatalf("exit %d keys %q asked %d copied %q", code, k.keys(), k.asked, k.copied)
	}
	if n := k.notes(); n[len(n)-1] != "'Nothing was pasted: the terminal tab this dictation started in is no longer the one showing. The text is on the clipboard: Ctrl+V.'|'dialog-error'|0" {
		t.Fatalf("notes %q", n)
	}

	k, code = paste(t, []string{sameTab}, "--paste-with-shift", "0")
	if code != 0 || k.keys() != ctrlShiftV+" | "+enterKey {
		t.Fatalf("the same tab: exit %d keys %q", code, k.keys())
	}

	unfocusedTab := "('org.gnome.Ptyxis', true, false, false, false, false)"
	retaken := append([]string{unfocusedTab}, repeat(sameTab, 6)...)
	k, code = paste(t, append(retaken, otherTab), "--paste-with-shift", "1")
	if code != 1 || k.keys() != ctrlShiftV {
		t.Fatalf("another tab before the Enter: exit %d keys %q", code, k.keys())
	}
	k.wantStderr("[ERROR] The text was pasted but not sent: the terminal tab this dictation started in is no longer the one showing")
}

func TestW29TheLegacyPasteIsPrimaryAndShiftInsert(t *testing.T) {
	k, code := paste(t, []string{editor})
	if code != 0 || k.keys() != shiftIns+" | "+enterKey || k.asked != 0 || k.copied["wl-copy -p"] != "Hello world" {
		t.Fatalf("exit %d keys %q asked %d copied %q", code, k.keys(), k.asked, k.copied)
	}
	for _, c := range k.run.Calls() {
		if c.Name == "ydotool" && !slices.Equal(c.Env, []string{"YDOTOOL_SOCKET=" + k.socket}) {
			t.Fatalf("ydotool env %q", c.Env)
		}
	}
}

func TestW32AndW34KeyFailures(t *testing.T) {
	k := newKit(t)
	k.desktop()
	k.pasteKeys = []string{editor}
	k.run.On([]string{"ydotool", "key", "29:1", "47:1"}, execx.Result{ExitCode: 5})
	if code := k.exec("-a", "--paste-with-shift", "1"); code != 1 {
		t.Fatalf("exit %d", code)
	}
	k.wantStderr("[ERROR] ydotool Ctrl+V simulation failed (exit code: 5)")

	k = newKit(t)
	k.desktop()
	k.pasteKeys = []string{editor}
	k.run.On([]string{"ydotool", "key", "28:1"}, execx.Result{ExitCode: 3})
	k.run.On([]string{"ydotool", "key", "29:1", "31:1"}, execx.Result{ExitCode: 4})
	if code := k.exec("-a", "--paste-with-shift", "1"); code != 0 {
		t.Fatalf("the paste stands: exit %d", code)
	}
	k.wantStderr("[ERROR] ydotool Enter key simulation failed (exit code: 3)")
	k.wantStderr("[ERROR] The text was pasted but the save (Ctrl+S) failed (exit code: 4)")
	if st := k.states(); st[len(st)-1] != "SUCCESS" {
		t.Fatalf("states %q", st)
	}

	k = newKit(t)
	k.desktop()
	k.run.On([]string{"ydotool"}, execx.Result{ExitCode: 9})
	if code := k.exec("-a"); code != 1 {
		t.Fatalf("exit %d", code)
	}
	k.wantStderr("[ERROR] ydotool key simulation failed (exit code: 9)")
}

func TestW29TheSocketAndTheSessionAreCheckedBeforeThePaste(t *testing.T) {
	k := newKit(t)
	k.desktop()
	k.onState["TRANSCRIBING"] = func() { k.missing = append(k.missing, "socket") }
	if code := k.exec("-a"); code != 1 {
		t.Fatalf("exit %d", code)
	}
	k.wantStderr("[ERROR] ydotool socket disappeared before paste")

	k = newKit(t)
	k.env["XDG_SESSION_TYPE"] = "mir"
	k.env["DISPLAY"] = ":1"
	if code := k.exec("-a"); code != 1 {
		t.Fatalf("exit %d", code)
	}
	k.wantStderr("[ERROR] Unknown window manager for clipboard: mir")
	if strings.Contains(k.keys(), "key") {
		t.Fatal("keys were pressed")
	}
}

// lastReadBack is the index of the last selection read-back among the calls, -1 for none.
func (k *kit) lastReadBack() int {
	last := -1
	for i, line := range k.calls() {
		if strings.HasPrefix(line, "wl-paste ") || strings.HasPrefix(line, "xsel -o") {
			last = i
		}
	}
	return last
}

// firstKey is the index of the first ydotool chord among the calls, -1 for none.
func (k *kit) firstKey() int {
	return slices.IndexFunc(k.calls(), func(line string) bool { return strings.HasPrefix(line, "ydotool ") })
}

func countOf(ds []time.Duration, d time.Duration) int {
	n := 0
	for _, x := range ds {
		if x == d {
			n++
		}
	}
	return n
}

func TestW32ThePasteWaitsUntilTheSelectionReadsBackAsTheText(t *testing.T) {
	k := newKit(t)
	k.desktop()
	k.pasteKeys = []string{editor}
	k.staleReads = 3 // wl-copy returned before the compositor gave it the selection
	if code := k.exec("-a", "--paste-with-shift", "1"); code != 0 || k.keys() != ctrlV+" | "+enterKey+" | "+ctrlS {
		t.Fatalf("exit %d keys %q: %s", code, k.keys(), k.errb.String())
	}
	if k.reads != 4 || k.firstKey() < k.lastReadBack() {
		t.Fatalf("reads %d, first key at %d, last read-back at %d: %q", k.reads, k.firstKey(), k.lastReadBack(), k.calls())
	}
	if n := countOf(k.sleeps, clipboardPoll); n != 3 {
		t.Fatalf("%d polls, want 3: %v", n, k.sleeps)
	}
}

func TestW32ASelectionThatNeverTakesTheTextIsNeverPasted(t *testing.T) {
	k := newKit(t)
	k.desktop()
	k.pasteKeys = []string{editor}
	k.staleReads = 1 << 20
	if code := k.exec("-a", "--paste-with-shift", "1"); code != 1 || k.keys() != "" {
		t.Fatalf("exit %d keys %q", code, k.keys())
	}
	if k.reads != clipboardReads {
		t.Fatalf("reads %d, want %d", k.reads, clipboardReads)
	}
	why := "Nothing was pasted: the CLIPBOARD selection did not take the text of this dictation within 3 s (it still held other text, 22 characters)"
	k.wantStderr("[ERROR] " + why)
	if n := k.notes(); n[len(n)-1] != "'"+why+". Copy Last Transcription in the panel menu has the text.'|'dialog-error'|0" {
		t.Fatalf("notes %q", n)
	}
	if !slices.Contains(k.states(), "ERROR") {
		t.Fatalf("states %q", k.states())
	}
}

func TestW32AReadBackThatFailsIsNamed(t *testing.T) {
	k := newKit(t)
	k.desktop()
	k.pasteKeys = []string{editor}
	k.run.On([]string{"wl-paste"}, execx.Result{ExitCode: 1, Stderr: []byte("Nothing is copied\n")})
	if code := k.exec("-a", "--paste-with-shift", "1"); code != 1 || k.keys() != "" {
		t.Fatalf("exit %d keys %q", code, k.keys())
	}
	k.wantStderr("within 3 s (it still held nothing readable: wl-paste exited 1: Nothing is copied)")
}

func TestW32TheReadBackFollowsTheSelectionAndTheSession(t *testing.T) {
	cases := []struct {
		session, display string
		args             []string
		read             string
	}{
		{"wayland", "", []string{"--paste-with-shift", "0"}, "wl-paste -n"},
		{"wayland", "", nil, "wl-paste -n -p"},
		{"x11", ":1", []string{"--paste-with-shift", "0"}, "xsel -ob"},
		{"x11", ":1", nil, "xsel -op"},
	}
	for _, c := range cases {
		k := newKit(t)
		k.env["XDG_SESSION_TYPE"] = c.session
		k.env["WAYLAND_DISPLAY"] = "wayland-0"
		k.env["DISPLAY"] = c.display
		k.pasteKeys = []string{editor}
		if code := k.exec(append([]string{"-a"}, c.args...)...); code != 0 {
			t.Fatalf("%+v: exit %d: %s", c, code, k.errb.String())
		}
		if !slices.Contains(k.calls(), c.read) || k.reads != 1 {
			t.Fatalf("%+v: reads %d calls %q", c, k.reads, k.calls())
		}
	}
}

func TestW27AHungCopyFailsTheAutoPaste(t *testing.T) {
	k := newKit(t)
	k.desktop()
	k.pasteKeys = []string{editor}
	k.run.OnError([]string{"wl-copy"}, fmt.Errorf("run wl-copy: %w", context.DeadlineExceeded))
	if code := k.exec("-a", "--paste-with-shift", "1"); code != 1 || k.keys() != "" || k.reads != 0 {
		t.Fatalf("exit %d keys %q reads %d", code, k.keys(), k.reads)
	}
	k.wantStderr("[ERROR] Copying the text to the CLIPBOARD selection failed: run wl-copy: context deadline exceeded")
}
