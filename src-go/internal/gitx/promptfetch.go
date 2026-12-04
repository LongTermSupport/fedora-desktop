package gitx

import (
	"context"
	"fmt"
	"slices"
	"strings"
)

// SSHCommand is the ssh command a fetch at dir runs: core.sshCommand as git would choose it,
// where a value from the repository's own config must be the per-account shape (trustedSSH in
// harden.go); set is false when no config names one. A repository whose own config names a
// program or another ssh command is refused, as is a config git cannot read.
func (g *Git) SSHCommand(ctx context.Context, dir string) (string, bool, error) {
	r, err := within(dir)
	if err != nil {
		return "", false, err
	}
	entries, err := g.repositoryConfig(ctx, r)
	if err != nil {
		return "", false, err
	}
	return trustedSSH(dir, entries)
}

// FetchUnattended fetches the remotes of the checkout at dir with nobody to answer: ssh runs
// as sshCommand (the caller puts it in BatchMode) behind the gate for the host's trusted
// remotes, an https remote gets none of the host's logins (httpsSkipped), git asks on no terminal and through no askpass program, and stdin is /dev/null. A checkout whose own config names a program, or a
// remote that is not https or ssh (checkedRemote), is refused first.
func (g *Git) FetchUnattended(ctx context.Context, dir, sshCommand string) error {
	r, err := within(dir)
	if err != nil {
		return err
	}
	t, err := g.checkedRemote(ctx, r)
	if err != nil {
		return err
	}
	t.ssh = sshCommand
	t.helpers = nil
	c := command(r, t, "-c", "core.askPass=", "fetch", "--quiet", uploadPackArg)
	c.Env = append(c.Env, "GIT_TERMINAL_PROMPT=0", "SSH_ASKPASS_REQUIRE=never")
	c.Unset = append(c.Unset, "GIT_ASKPASS", "SSH_ASKPASS")
	_, err = g.runCmd(ctx, c)
	return httpsSkipped(t.config, t.remotes.noted(err))
}

// httpsSkipped is err with, when the checkout has an https remote, why the unattended fetch gave
// it no login (the owner's answer to Q14, #471): every checkout may be one a container mounts,
// and the container could rewrite its https settings (certificate checking, say) between the
// check and git reading them, so only the host's ssh keys, behind the gate, are used.
func httpsSkipped(entries []configEntry, err error) error {
	if err == nil {
		return nil
	}
	var https []string
	for _, urls := range remoteURLs(entries) {
		for _, u := range urls {
			if rewritten := rewriteURL(entries, u); strings.HasPrefix(rewritten, "https://") {
				https = append(https, rewritten)
			}
		}
	}
	if len(https) == 0 {
		return err
	}
	slices.Sort(https)
	return fmt.Errorf("%w (the prompt's fetch gave %s no login: a container that mounts the checkout could rewrite its https settings between the check and git reading them, so the host's https logins are skipped here; an ssh remote is fetched with your keys)",
		err, strings.Join(https, ", "))
}
