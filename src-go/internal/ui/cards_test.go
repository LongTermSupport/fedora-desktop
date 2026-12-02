package ui

import (
	"context"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/execx"
)

// A card's lines are wrapped at the window, never cut: a line carried on is indented two columns
// past the line it continues, and a word wider than the line is broken between its characters.
func TestACardIsWrappedWithAHangingIndent(t *testing.T) {
	card := "abcdefghijklmnopqrstuvwxyz0123\n  one two three four five six seven\n  short"
	got := wrapCard(card, 26)
	want := "abcdefghijklmnopqrstuvwx\n  yz0123\n  one two three four\n    five six seven\n  short"
	if got != want {
		t.Fatalf("wrapCard\n%s\nwant\n%s", got, want)
	}
	for l := range strings.SplitSeq(got, "\n") {
		if Width(l) > 26 {
			t.Fatalf("line %q is wider than 26", l)
		}
	}
	if wrapCard("a b", 1) != "a\nb" {
		t.Fatalf("a window narrower than any indent still wraps: %q", wrapCard("a b", 1))
	}
}

// A screen of cards feeds fzf one record per card (--read0, a gap between them), each card
// wrapped at the window the heading is wrapped at, and hands back the chosen card's tag.
func TestCardsAreFedAsRecordsWrappedAtTheWindow(t *testing.T) {
	f := fakeColumns("40")
	f.On([]string{"fzf"}, execx.Result{Stdout: []byte("alpha\n  one two three four\n    five six seven\t1\n")})
	p := &Picker{Runner: f, Plain: true}
	got, err := p.Pick(context.Background(), testHead, PickSpec{
		Title: "t", Header: "legend", Cards: true,
		Rows: []string{"beta", "alpha\n  one two three four five six seven"}, Tags: []string{"0", "1"},
	})
	if err != nil || got.Tag != "1" || got.Row != "alpha\n  one two three four\n    five six seven" {
		t.Fatalf("got %+v, %v", got, err)
	}
	c := callOf(t, f, "fzf")
	for _, want := range []string{"--read0", "--gap", "--delimiter=\t", "--with-nth=1", "--height=70%"} {
		if !slices.Contains(c.Args, want) {
			t.Fatalf("args %q lack %s", c.Args, want)
		}
	}
	in, err := io.ReadAll(c.Stdin)
	if err != nil || string(in) != "beta\t0\x00alpha\n  one two three four\n    five six seven\t1\x00Exit\x00" {
		t.Fatalf("records fed %q, %v", in, err)
	}
}

// Without Cards a list is the newline-separated rows it always was.
func TestRowsAreNotRecordsUnlessAskedFor(t *testing.T) {
	args, err := PickSpec{Title: "t", Rows: []string{"a"}}.fzfArgs(testHead, false, 80)
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(args, "--read0") || slices.Contains(args, "--gap") {
		t.Fatalf("args %q", args)
	}
}

// The action rows and a row's menu are laid out as the list is: wrapped records, header wrapped.
func TestACardListsActionsAndMenusAreCardsToo(t *testing.T) {
	f := fakeColumns("40")
	n := 0
	f.OnFunc([]string{"fzf"}, func(execx.Cmd) (execx.Result, error) {
		n++
		if n == 1 {
			return execx.Result{Stdout: []byte("\nalpha\t0\n")}, nil
		}
		return execx.Result{Stdout: []byte("\nEnd it, and everything running in it, which is a long line\t0\n")}, nil
	})
	p := &Picker{Runner: f, Plain: true}
	long := "End it, and everything running in it, which is a long line"
	got, err := p.Pick(context.Background(), testHead, PickSpec{
		Title: "t", Cards: true, Rows: []string{"alpha"}, Tags: []string{"0"},
		Actions: []Action{{ID: "new", Label: "Start a new session in a folder whose name is long", Key: "ctrl-n"}},
		Menus: []Menu{{
			Title: "alpha", Header: "Enter choose\nalpha-with-a-name-far-wider-than-the-window: what to do",
			Actions: []Action{{ID: "end", Label: long, Key: "ctrl-x"}},
		}},
	})
	if err != nil || got.Action != "end" || got.Tag != "0" {
		t.Fatalf("got %+v, %v", got, err)
	}
	calls := drawn(f)
	if len(calls) != 2 {
		t.Fatalf("calls %v", calls)
	}
	list, err := io.ReadAll(calls[0].Stdin)
	if err != nil || !strings.Contains(string(list), "\x00Start a new session in\n  a folder whose name is\n  long   (Ctrl-N)\t1\x00") {
		t.Fatalf("the action row is not a wrapped card: %q, %v", list, err)
	}
	menu, err := io.ReadAll(calls[1].Stdin)
	if err != nil || !slices.Contains(calls[1].Args, "--read0") || strings.Contains(string(menu), long) {
		t.Fatalf("the menu is not laid out as cards: %q %q, %v", calls[1].Args, menu, err)
	}
	for _, a := range calls[1].Args {
		if !strings.HasPrefix(a, "--header=") {
			continue
		}
		for l := range strings.SplitSeq(a, "\n") {
			if Width(l) > 26+len("--header=") {
				t.Fatalf("the menu header line %q is cut, not wrapped", l)
			}
		}
	}
}

// A yes/no wraps its question, and its "Yes" row only when the row is wider than the window: a
// short one stays the plain list it always was.
func TestAConfirmWrapsItsQuestionAndALongYesRow(t *testing.T) {
	f := fakeColumns("40")
	f.On([]string{"fzf"}, execx.Result{Stdout: []byte("Yes, end 'a-session-name-far-wider-than-a-window'\n")})
	p := &Picker{Runner: f, Plain: true}
	long := "a-session-name-far-wider-than-a-window"
	yes, err := p.Confirm(context.Background(), testHead, "End "+long+"? Everything running in it will be killed.", "end '"+long+"'", false)
	if err != nil || !yes {
		t.Fatalf("got %v, %v", yes, err)
	}
	c := callOf(t, f, "fzf")
	if !slices.Contains(c.Args, "--read0") {
		t.Fatalf("a long yes row is not a card: %q", c.Args)
	}
	in, err := io.ReadAll(c.Stdin)
	if err != nil || strings.Contains(string(in), "'"+long+"'") || !strings.HasPrefix(string(in), "Yes, end\n  '") {
		t.Fatalf("the yes row is not wrapped: %q, %v", in, err)
	}
	for _, a := range c.Args {
		if h, ok := strings.CutPrefix(a, "--header="); ok {
			for l := range strings.SplitSeq(h, "\n") {
				if Width(l) > 40 {
					t.Fatalf("the question line %q is cut, not wrapped", l)
				}
			}
		}
	}
	short := fakeColumns("40")
	short.On([]string{"fzf"}, execx.Result{Stdout: []byte("Exit\n")})
	p = &Picker{Runner: short, Plain: true}
	if yes, err = p.Confirm(context.Background(), testHead, "End it?", "end 'a'", false); err != nil || yes {
		t.Fatalf("got %v, %v", yes, err)
	}
	if c = callOf(t, short, "fzf"); slices.Contains(c.Args, "--read0") {
		t.Fatalf("a short yes row became a card: %q", c.Args)
	}
}

// fzf with --read0 hands back a card with its newlines; with --expect the key is the first line.
func TestACardsKeyLineIsReadBeforeItsLines(t *testing.T) {
	f := fakeColumns("40")
	f.On([]string{"fzf"}, execx.Result{Stdout: []byte("ctrl-x\nalpha\n  detail\t0\n")})
	p := &Picker{Runner: f, Plain: true}
	got, err := p.Pick(context.Background(), testHead, PickSpec{
		Title: "t", Cards: true, Rows: []string{"alpha\n  detail"}, Tags: []string{"0"},
		Menus: []Menu{{Title: "alpha", Actions: []Action{{ID: "end", Label: "End it", Key: "ctrl-x"}}}},
	})
	if err != nil || got.Action != "end" || got.Row != "alpha\n  detail" {
		t.Fatalf("got %+v, %v", got, err)
	}
	f.On([]string{"fzf"}, execx.Result{Stdout: []byte("\nExit\n")})
	if _, err := p.Pick(context.Background(), testHead, PickSpec{
		Title: "t", Cards: true, Rows: []string{"alpha"}, Tags: []string{"0"},
		Menus: []Menu{{Title: "alpha", Actions: []Action{{ID: "end", Label: "End it", Key: "ctrl-x"}}}},
	}); !errors.Is(err, ErrLeave) {
		t.Fatalf("the Exit card leaves, got %v", err)
	}
}
