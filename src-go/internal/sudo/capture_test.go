package sudo

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/execx"
)

func TestCaptureRunsSudoNAndKeepsBothStreamsSeparate(t *testing.T) {
	f := &execx.Fake{}
	f.On([]string{"sudo", "-n", "lxc-ls", "-1"}, execx.Result{Stdout: []byte("a\nb\n"), Stderr: []byte("sudo: unable to resolve host\n")})
	s := newSudo(f, true)
	res, err := s.Capture(context.Background(), "lxc-ls", "-1")
	if err != nil {
		t.Fatal(err)
	}
	if string(res.Stdout) != "a\nb\n" || string(res.Stderr) != "sudo: unable to resolve host\n" {
		t.Errorf("streams %q / %q", res.Stdout, res.Stderr)
	}
	if said(s) != "" {
		t.Errorf("Capture must not copy stderr to the terminal, wrote %q", said(s))
	}
}

func TestCaptureFailureReturnsTheResultWithItsStderr(t *testing.T) {
	f := &execx.Fake{}
	f.On([]string{"sudo", "-n", "lxc-info"}, execx.Result{Stderr: []byte("lxc-info: no such container\n"), ExitCode: 1})
	s := newSudo(f, true)
	res, err := s.Capture(context.Background(), "lxc-info")
	var exitErr *execx.ExitError
	if !errors.As(err, &exitErr) || exitErr.Code != 1 {
		t.Fatalf("want the exit error, got %v", err)
	}
	if string(res.Stderr) != "lxc-info: no such container\n" || said(s) != "" {
		t.Errorf("stderr %q, terminal %q", res.Stderr, said(s))
	}
	if errors.Is(err, ErrNeedsPassword) {
		t.Error("a command's own failure is not a password prompt")
	}
}

func TestCapturePasswordWantedIsErrNeedsPassword(t *testing.T) {
	f := &execx.Fake{}
	f.On([]string{"sudo", "-n"}, execx.Result{Stderr: []byte("sudo: a password is required\n"), ExitCode: 1})
	s := newSudo(f, true)
	_, err := s.Capture(context.Background(), "true")
	if !errors.Is(err, ErrNeedsPassword) {
		t.Fatalf("got %v", err)
	}
}

// lxc-attach makes every stdio it is handed the container root's, so a caller that attaches
// hands it a pipe of its own as stdin, never the inherited one or /dev/null.
func TestCaptureInHandsTheCommandItsStdin(t *testing.T) {
	f := &execx.Fake{}
	var got string
	f.OnFunc([]string{"sudo", "-n", "lxc-attach"}, func(c execx.Cmd) (execx.Result, error) {
		b, err := io.ReadAll(c.Stdin)
		got = string(b)
		return execx.Result{Stdout: []byte("ok\n")}, err
	})
	s := newSudo(f, true)
	res, err := s.CaptureIn(context.Background(), strings.NewReader("text\n"), "lxc-attach", "-n", "c")
	if err != nil {
		t.Fatal(err)
	}
	if got != "text\n" || string(res.Stdout) != "ok\n" {
		t.Errorf("stdin %q, stdout %q", got, res.Stdout)
	}
}

func TestCaptureInPasswordWantedIsErrNeedsPassword(t *testing.T) {
	f := &execx.Fake{}
	f.On([]string{"sudo", "-n", "true"}, execx.Result{ExitCode: 1, Stderr: []byte("sudo: a password is required\n")})
	if _, err := newSudo(f, true).CaptureIn(context.Background(), strings.NewReader(""), "true"); !errors.Is(err, ErrNeedsPassword) {
		t.Fatalf("got %v", err)
	}
}
