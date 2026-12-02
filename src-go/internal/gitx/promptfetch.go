package gitx

import "context"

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
// remotes, git asks on no terminal and through no askpass program, and stdin is /dev/null. A checkout whose own config names a program, or a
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
	c := command(r, t, "-c", "core.askPass=", "fetch", "--quiet", uploadPackArg)
	c.Env = append(c.Env, "GIT_TERMINAL_PROMPT=0", "SSH_ASKPASS_REQUIRE=never")
	c.Unset = append(c.Unset, "GIT_ASKPASS", "SSH_ASKPASS")
	_, err = g.runCmd(ctx, c)
	return t.remotes.noted(err)
}
