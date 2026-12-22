package wsi

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

// The paste target's timing (W30, W33).
const (
	pasteKeyTimeout       = 2 * time.Second
	focusPoll             = 100 * time.Millisecond
	focusPolls            = 20
	focusSettlePolls      = 5
	enterDelayAfterRetake = time.Second
	enterDelay            = 300 * time.Millisecond
)

// The selection read-back that gates the paste keys (W32): wl-copy can return, or hang,
// without the compositor ever giving it the selection, and the keys would then paste the
// text that was there before. clipboardReads bounds the reads; the timeout is the deadline.
const (
	clipboardTimeout = 3 * time.Second
	clipboardPoll    = 50 * time.Millisecond
	clipboardReads   = 60
	wlPasteBin       = "wl-paste"
)

// The window the paste goes to, as the panel last described it.
const (
	targetReady     = "ready"
	targetClosed    = "closed"
	targetUnfocused = "unfocused"
	targetOtherTab  = "other-tab"
)

// The ydotool chords (linux/input-event-codes.h: 29 Ctrl, 42 Shift, 47 V, 110 Insert,
// 28 Enter, 31 S; :1 press, :0 release).
const (
	ctrlDown, ctrlUp   = "29:1", "29:0"
	shiftDown, shiftUp = "42:1", "42:0"
	vDown, vUp         = "47:1", "47:0"
	gvTrue             = "true"
	ydotoolBin         = "ydotool"
)

var (
	keysCtrlV      = []string{ctrlDown, vDown, vUp, ctrlUp}
	keysCtrlShiftV = []string{ctrlDown, shiftDown, vDown, vUp, shiftUp, ctrlUp}
	keysShiftIns   = []string{shiftDown, "110:1", "110:0", shiftUp}
	keysEnter      = []string{"28:1", "28:0"}
	keysCtrlS      = []string{ctrlDown, "31:1", "31:0", ctrlUp}
)

// pasteAnswer is PasteKey's reply: ('<wm_class>', with_shift, save_after[, focused, gone[,
// tab_changed]]).
var pasteAnswer = regexp.MustCompile(`^\('((?:\\.|[^'\\])*)', (true|false), (true|false)(?:, (true|false), (true|false)(?:, (true|false))?)?\)$`)

// answer is one PasteKey reply; focused is "" from a panel that does not pin focus, and
// tabChanged "" from one that does not watch a terminal's tabs.
type answer struct {
	wm, withShift, save, focused, gone, tabChanged string
}

// pasteKey asks the panel once; nil and the reason when it cannot say (W30).
func (r *run) pasteKey(ctx context.Context) (*answer, string) {
	tctx, cancel := context.WithTimeout(ctx, pasteKeyTimeout)
	defer cancel()
	var stdout, stderr bytes.Buffer
	_, err := r.env.Runner.Run(tctx, execx.Cmd{
		Name: gdbusBin,
		Args: []string{
			"call", optSession, "--dest", "org.gnome.Shell",
			optObjectPath, panelPath, "--method", panelIface + ".PasteKey",
		},
		Stdout: &stdout,
		Stderr: &stderr,
	})
	reply := strings.TrimRight(stdout.String(), "\n")
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return nil, "no answer within 2 s"
		}
		if why := strings.TrimSpace(stderr.String()); why != "" {
			return nil, why
		}
		return nil, err.Error()
	}
	m := pasteAnswer.FindStringSubmatch(reply)
	if m == nil {
		return nil, reply
	}
	return &answer{wm: m[1], withShift: m[2], save: m[3], focused: m[4], gone: m[5], tabChanged: m[6]}, ""
}

// focusWait counts the answers of one askPanel.
type focusWait struct {
	unfocused, settled int
	enter              bool
}

// askPanel is W30 (before the paste) and W33 (enter: before the Enter after a retake): it
// sets the target, and before the paste the keys and the save.
func (r *run) askPanel(ctx context.Context, enter bool) {
	w := &focusWait{enter: enter}
	for {
		a, why := r.pasteKey(ctx)
		if a == nil {
			r.cannotSay(why, enter)
			return
		}
		if a.gone == gvTrue {
			r.target = targetClosed
			return
		}
		if a.tabChanged == gvTrue {
			r.target = targetOtherTab
			return
		}
		if r.judge(w, a) {
			return
		}
		r.env.Sleep(focusPoll)
	}
}

func (r *run) cannotSay(why string, enter bool) {
	r.target = targetReady
	if enter {
		r.log.info("WARN: The panel did not say whether the window has focus before the Enter (" + why + "); sending it")
		return
	}
	r.log.info("WARN: The panel did not say how to paste into the focused window (" + why + "); using the key chosen at Insert")
	r.saveAfter = false
	r.rule = nil
}

// judge takes one answer from a panel that still has the window; true once decided.
func (r *run) judge(w *focusWait, a *answer) bool {
	action := "pasting"
	if w.enter {
		action = "sending the Enter"
	}
	if a.focused != "false" {
		if w.unfocused == 0 || w.settled == focusSettlePolls {
			r.target = targetReady
			r.settle(w, a)
			return true
		}
		if w.settled == 0 {
			r.log.info(fmt.Sprintf("'%s' has focus back; %s once it has kept it for %d more checks, 0.1 s apart", a.wm, action, focusSettlePolls))
		}
		w.settled++
		return false
	}
	switch {
	case w.unfocused == 0 && w.enter:
		r.log.info("WARN: '" + a.wm + "' lost focus again after the paste; giving it focus back before the Enter")
	case w.unfocused == 0:
		r.log.info("WARN: '" + a.wm + "' lost focus during the dictation; waiting for the panel to give it focus back")
	case w.settled > 0:
		before := "paste"
		if w.enter {
			before = "Enter"
		}
		r.log.info("WARN: '" + a.wm + "' lost focus again before the " + before)
	}
	r.refocused = true
	w.settled = 0
	w.unfocused++
	if w.unfocused > focusPolls {
		r.target = targetUnfocused
		return true
	}
	return false
}

// settle records what a focused answer decides.
func (r *run) settle(w *focusWait, a *answer) {
	if w.enter {
		switch {
		case a.focused == "":
			r.log.info("'" + a.wm + "': the panel does not pin focus, so it cannot say whether the window still has it; sending the Enter")
		case w.unfocused == 0:
			r.log.info("'" + a.wm + "' still has focus before the Enter")
		default:
			r.log.info("'" + a.wm + "' has kept focus again; sending the Enter")
		}
		return
	}
	r.pasteWithShift = "0"
	keys := "Ctrl+V"
	if a.withShift == gvTrue {
		r.pasteWithShift, keys = "1", "Ctrl+Shift+V"
	}
	r.saveAfter = a.save == gvTrue
	n, rule := matchRule(r.rules, a.wm)
	r.rule = rule
	if rule == nil {
		if r.saveAfter {
			keys += ", then Ctrl+S"
		}
		r.log.info("Pasting into '" + a.wm + "': " + keys)
		return
	}
	if rule.paste != nil {
		keys = chordNames(rule.paste)
	}
	switch {
	case rule.sendSet:
		r.saveAfter = false
		keys += ", then " + chordNames(rule.send)
	case r.saveAfter:
		keys += ", then Ctrl+S"
	}
	r.log.info(fmt.Sprintf("Pasting into '%s' (paste rule %d): %s", a.wm, n, keys))
}

// targetWhy is why the window pinned at Insert cannot take the keys (W31).
func (r *run) targetWhy() string {
	switch r.target {
	case targetClosed:
		return "the window this dictation started in was closed"
	case targetOtherTab:
		return "the terminal tab this dictation started in is no longer the one showing"
	}
	return "the window this dictation started in would not take focus back"
}

// press is one ydotool chord through the daemon's socket.
func (r *run) press(ctx context.Context, keys []string) error {
	_, err := r.env.Runner.Run(ctx, execx.Cmd{
		Name: ydotoolBin,
		Args: append([]string{"key"}, keys...),
		Env:  []string{"YDOTOOL_SOCKET=" + r.socket},
	})
	return err
}

// autoPaste is W29-W35.
func (r *run) autoPaste(ctx context.Context, text string) error {
	if r.pasteWithShift != "" {
		r.askPanel(ctx, false)
	}
	r.log.debug(fmt.Sprintf("Text length: %d characters", len([]rune(text))))
	isSocket, lookErr := r.env.IsSocket(r.socket)
	if lookErr != nil {
		err := r.fail(ctx, "ydotool socket cannot be looked at: "+r.socket+": "+lookErr.Error())
		r.log.toFile("Service may have crashed during recording")
		return err
	}
	if !isSocket {
		err := r.fail(ctx, "ydotool socket disappeared before paste")
		r.log.toFile("Service may have crashed during recording")
		return err
	}
	selection := selectionClipboard
	if r.pasteWithShift == "" {
		selection = selectionPrimary
	}
	if !r.knownSession() {
		return r.fail(ctx, "Unknown window manager for clipboard: "+r.session)
	}
	cctx, cancel := context.WithTimeout(ctx, clipboardTimeout)
	defer cancel()
	if err := r.copyOrFail(cctx, selection, text, true); err != nil {
		return err
	}
	if r.target != targetReady {
		why := r.targetWhy()
		err := r.fail(ctx, "Nothing was pasted: "+why)
		r.panel.notify(ctx, "Nothing was pasted: "+why+". The text is on the clipboard: Ctrl+V.", errorIcon, notifyStaysMS)
		return err
	}
	if err := r.confirmSelection(cctx, ctx, selection, text); err != nil {
		return err
	}
	if err := r.pressPaste(ctx); err != nil {
		return err
	}
	r.log.debug("Paste simulated successfully")
	if err := r.beforeEnter(ctx); err != nil {
		return err
	}
	r.enterAndSave(ctx)
	r.panel.notifyState(ctx, stateSuccess, preview(text), "")
	return nil
}

// pressPaste is W32's paste key, or the matched rule's paste_keys (W36).
func (r *run) pressPaste(ctx context.Context) error {
	chords := []chord{{name: "key", keys: keysShiftIns}}
	switch r.pasteWithShift {
	case "1":
		chords = []chord{{name: "Ctrl+Shift+V", keys: keysCtrlShiftV}}
	case "0":
		chords = []chord{{name: "Ctrl+V", keys: keysCtrlV}}
	}
	if r.rule != nil && r.rule.paste != nil {
		chords = r.rule.paste
	}
	for _, c := range chords {
		if err := r.press(ctx, c.keys); err != nil {
			return r.fail(ctx, fmt.Sprintf("ydotool %s simulation failed (exit code: %d)", c.name, exitCodeOf(err)))
		}
	}
	return nil
}

// sendDue is whether anything is sent after the paste: a rule's send_keys (W36), else the
// Enter unless --no-auto-enter, or the save.
func (r *run) sendDue() bool {
	if r.rule != nil && r.rule.sendSet {
		return !r.o.skipEnter && len(r.rule.send) > 0
	}
	return !r.o.skipEnter || r.saveAfter
}

// confirmSelection is W32's gate: the selection is read back until it holds text; cctx
// carries the deadline, ctx outlives it for the failure's own messages.
func (r *run) confirmSelection(cctx, ctx context.Context, selection, text string) error {
	held := "nothing yet"
	for read := 1; read <= clipboardReads; read++ {
		got, why := r.readSelection(cctx, selection)
		if why == "" && (got == text || got == text+"\n") {
			r.log.debug(fmt.Sprintf("The %s selection holds the text (read %d)", selection, read))
			return nil
		}
		held = fmt.Sprintf("other text, %d characters", len([]rune(got)))
		if why != "" {
			held = "nothing readable: " + why
		}
		if cctx.Err() != nil {
			break
		}
		r.env.Sleep(clipboardPoll)
	}
	why := fmt.Sprintf("Nothing was pasted: the %s selection did not take the text of this dictation within %d s (it still held %s)",
		selection, int(clipboardTimeout/time.Second), held)
	err := r.fail(ctx, why)
	r.panel.notify(ctx, why+". Copy Last Transcription in the panel menu has the text.", errorIcon, notifyStaysMS)
	return err
}

// readSelection is what the selection holds now, or why it could not be read.
func (r *run) readSelection(ctx context.Context, selection string) (string, string) {
	cmd := execx.Cmd{Name: wlPasteBin, Args: []string{"-n"}}
	if selection == selectionPrimary {
		cmd.Args = append(cmd.Args, "-p")
	}
	if r.session == sessionX11 {
		cmd = execx.Cmd{Name: xselBin, Args: []string{"-ob"}}
		if selection == selectionPrimary {
			cmd.Args = []string{"-op"}
		}
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if _, err := r.env.Runner.Run(ctx, cmd); err != nil {
		if why := strings.TrimSpace(stderr.String()); why != "" {
			return "", cmd.Name + ": " + why
		}
		return "", err.Error()
	}
	return stdout.String(), ""
}

// beforeEnter is W33: the wait, then the panel asked again before any Enter or save, since
// focus can move during the wait after any paste. A retake can be undone by whatever took
// focus during the dictation, so it is given longer to show. Without --paste-with-shift
// no window was pinned at Insert, so there is nothing to ask about.
func (r *run) beforeEnter(ctx context.Context) error {
	keyDue := r.sendDue()
	if !r.refocused || !keyDue {
		r.env.Sleep(enterDelay)
	} else {
		r.log.info("Waiting 1.0 s before the Enter: focus was given back for this paste")
		r.env.Sleep(enterDelayAfterRetake)
	}
	if !keyDue || r.o.pasteWithShift == "" {
		return nil
	}
	r.askPanel(ctx, true)
	if r.target == targetReady {
		return nil
	}
	why := r.targetWhy()
	err := r.fail(ctx, "The text was pasted but not sent: "+why)
	r.panel.notify(ctx, "The text was pasted but not sent: "+why+". No Enter was pressed.", errorIcon, notifyStaysMS)
	return err
}

// enterAndSave is W33's Enter and W34's save, or a rule's send_keys in their place (W36); a
// failure leaves the paste standing.
func (r *run) enterAndSave(ctx context.Context) {
	if r.rule != nil && r.rule.sendSet {
		r.sendRuleKeys(ctx)
		return
	}
	if r.o.skipEnter {
		r.log.debug("Enter key skipped (--no-auto-enter)")
	} else if err := r.press(ctx, keysEnter); err != nil {
		r.problem(ctx, fmt.Sprintf("ydotool Enter key simulation failed (exit code: %d)", exitCodeOf(err)))
	}
	if !r.saveAfter {
		return
	}
	if err := r.press(ctx, keysCtrlS); err != nil {
		r.problem(ctx, fmt.Sprintf("The text was pasted but the save (Ctrl+S) failed (exit code: %d)", exitCodeOf(err)))
		return
	}
	r.log.info("Save simulated via Ctrl+S")
}

// sendRuleKeys presses a rule's send_keys in order, stopping at the first that fails.
func (r *run) sendRuleKeys(ctx context.Context) {
	if r.o.skipEnter {
		r.log.debug("Send keys skipped (--no-auto-enter)")
		return
	}
	for _, c := range r.rule.send {
		if err := r.press(ctx, c.keys); err != nil {
			r.problem(ctx, fmt.Sprintf("ydotool %s simulation failed (exit code: %d)", c.name, exitCodeOf(err)))
			return
		}
	}
}
