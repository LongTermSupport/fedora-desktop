package fetch

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// GitCLI is Git over the git binary, run with an argument list and never a shell string. Dir is
// a clone of the skill repository, Remote where it is fetched from, AllowedSigners the file
// naming the pinned signer's public key (the ssh allowed-signers format).
type GitCLI struct {
	Dir            string
	Remote         string
	AllowedSigners string
}

// run runs git in the clone and returns its stdout and its stderr.
func (g GitCLI) run(ctx context.Context, args ...string) (string, string, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", g.Dir}, args...)...)
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	err := cmd.Run()
	if err != nil {
		err = fmt.Errorf("git %s: %w: %s", args[0], err, strings.TrimSpace(errOut.String()))
	}
	return out.String(), errOut.String(), err
}

// Init makes Dir a bare repository, making the directory if need be; over one already there it
// changes nothing.
func (g GitCLI) Init(ctx context.Context) error {
	if err := os.MkdirAll(g.Dir, 0o700); err != nil {
		return err
	}
	_, _, err := g.run(ctx, "init", "--bare", "--quiet")
	return err
}

// Fetch brings every tag of the remote in, forced so a moved tag shows as moved, and drops those
// the remote no longer has.
func (g GitCLI) Fetch(ctx context.Context) error {
	if g.Remote == "" || strings.HasPrefix(g.Remote, "-") {
		return errors.New("the skill repository's remote is not set, or is an option")
	}
	_, _, err := g.run(ctx, "fetch", "--force", "--prune", "--no-tags", g.Remote, "+refs/tags/*:refs/tags/*")
	return err
}

// Refs lists the clone's tags with their object types and ids.
func (g GitCLI) Refs(ctx context.Context) ([]Ref, error) {
	out, _, err := g.run(ctx, "for-each-ref", "--format=%(refname)%09%(objecttype)%09%(objectname)", "refs/tags")
	if err != nil {
		return nil, err
	}
	var refs []Ref
	for line := range strings.SplitSeq(strings.TrimSpace(out), "\n") {
		if line == "" {
			continue
		}
		parts := strings.Split(line, "\t")
		if len(parts) != 3 {
			return nil, fmt.Errorf("git for-each-ref printed %q, which is not name, type, object", line)
		}
		typ := Lightweight
		if parts[1] == "tag" {
			typ = Annotated
		}
		refs = append(refs, Ref{Name: parts[0], Type: typ, Object: parts[2]})
	}
	return refs, nil
}

// Verify runs git verify-tag against the allowed signers. A tag with no signature and one
// signed by a key outside the allowed signers are told apart by what git says; any other failure
// is an error, not a verdict.
func (g GitCLI) Verify(ctx context.Context, ref string) (Verdict, error) {
	if g.AllowedSigners == "" {
		return 0, errors.New("no allowed-signers file is configured")
	}
	_, stderr, err := g.run(ctx, "-c", "gpg.format=ssh", "-c", "gpg.ssh.allowedSignersFile="+g.AllowedSigners, "verify-tag", ref)
	if err == nil {
		return Good, nil
	}
	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		return 0, err
	}
	switch {
	case strings.Contains(stderr, "no signature found"):
		return Unsigned, nil
	case strings.Contains(stderr, "No principal matched") || strings.Contains(stderr, "no principal matched"):
		return WrongSigner, nil
	}
	return 0, err
}

// ReadFiles reads each name from the commit the tag object names.
func (g GitCLI) ReadFiles(ctx context.Context, object string, names []string) (map[string][]byte, error) {
	files := make(map[string][]byte, len(names))
	for _, name := range names {
		out, _, err := g.run(ctx, "cat-file", "blob", object+"^{commit}:"+name)
		if err != nil {
			return nil, err
		}
		files[name] = []byte(out)
	}
	return files, nil
}
