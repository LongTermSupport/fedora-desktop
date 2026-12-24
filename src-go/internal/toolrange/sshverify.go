package toolrange

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

// SSHVerifier checks a signature with ssh-keygen, against one key given for one namespace.
type SSHVerifier struct{ Runner execx.Runner }

// principal is the name the one allowed key is listed under; ssh-keygen needs one.
const principal = "signer"

// Verify implements Verifier. A refusal and a signature file ssh-keygen cannot read are both
// "does not verify"; any other failure is an error.
func (s SSHVerifier) Verify(ctx context.Context, key, namespace string, message, signature []byte) (ok bool, err error) {
	if !publicKey.MatchString(key) {
		return false, fmt.Errorf("%w: %q is not a public key", ErrRow, key) // it becomes a line of a file
	}
	dir, err := os.MkdirTemp("", "toolrange-")
	if err != nil {
		return false, err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(dir)) }()
	signers, sigFile := filepath.Join(dir, "allowed_signers"), filepath.Join(dir, "signature")
	line := principal + ` namespaces="` + namespace + `" ` + key + "\n"
	if err = errors.Join(os.WriteFile(signers, []byte(line), 0o600), os.WriteFile(sigFile, signature, 0o600)); err != nil {
		return false, err
	}
	res, err := s.Runner.Run(ctx, execx.Cmd{
		Name:  "ssh-keygen",
		Args:  []string{"-Y", "verify", "-f", signers, "-I", principal, "-n", namespace, "-s", sigFile},
		Stdin: bytes.NewReader(message),
	})
	// It prints the same words when it cannot read the key, and then names that file as well.
	refused := strings.HasPrefix(string(res.Stdout), "Could not verify signature.")
	if execx.ExitedNonZero(err) && refused && !strings.Contains(string(res.Stderr), signers) {
		return false, nil
	}
	return err == nil, err
}

// ID implements Verifier: the fingerprint as ssh-keygen -l prints it.
func (SSHVerifier) ID(key string) (string, error) {
	_, encoded, _ := strings.Cut(key, " ")
	blob, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || len(blob) == 0 {
		return "", fmt.Errorf("%w: %q is not a public key", ErrRow, key)
	}
	sum := sha256.Sum256(blob)
	return "SHA256:" + base64.RawStdEncoding.EncodeToString(sum[:]), nil
}
