package cli

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/LongTermSupport/lts-agentic-go-kit/term"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/exits"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/skills/check"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/skills/fetch"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/skills/store"
)

// skillsSource and skillsNow are the skill repository and the clock, which a test replaces.
var (
	skillsSource = func(repo, clone, signers string) (check.Source, error) {
		git := fetch.GitCLI{Dir: clone, Remote: repo, AllowedSigners: signers}
		if err := git.Init(context.Background()); err != nil {
			return nil, err
		}
		return fetch.Fetcher{Git: git}, nil
	}
	skillsNow = time.Now
)

const (
	flagRepo     = "repo"
	flagStore    = "store"
	flagSigners  = "signers"
	flagInterval = "interval"
	// defaultInterval is the check's interval when --interval is not given.
	defaultInterval = "6h"
	// cloneDir is the skill repository's clone, in the store's directory.
	cloneDir = "repo"
)

const msgSkillsInterval exits.Template = "teamchat skills check --interval takes a duration from 1h to 12h, {}"

// flagText is the flag's value, empty when it was not given.
func flagText(inv Invocation, name string) string {
	v, given := inv.Flag(name)
	if !given {
		return ""
	}
	return v
}

// runSkillsCheck is `skills check --repo R --store DIR --signers FILE [--interval D]`, the
// host's periodic skill check (Plan 00014 Task 3.1): a lifecycle verb a host timer runs, never an
// agent's. R is the skill repository's URL or path, DIR the store (with the clone and the last
// check's state beside it), FILE the pinned signer's allowed-signers file. Stdout is one line,
// "updated V", "unchanged V" or "not-due V" with the version in use; a failed check exits
// non-zero with the failure named on stderr, the last good version still in place.
func runSkillsCheck(e Env, inv Invocation) term.ExitCode {
	text := defaultInterval
	if v := flagText(inv, flagInterval); v != "" {
		text = v
	}
	interval, err := check.ParseInterval(text)
	if err != nil {
		return exits.Write(e.Stderr, usage(msgSkillsInterval, exits.Name(text)))
	}
	dir := flagText(inv, flagStore)
	cfg, err := skillsConfig(flagText(inv, flagRepo), dir, flagText(inv, flagSigners), interval)
	if err != nil {
		return exits.Write(e.Stderr, err)
	}
	res, err := check.Run(context.Background(), cfg)
	if err != nil {
		return exits.Write(e.Stderr, fmt.Errorf("skills check %s: %w", res.ErrName, err))
	}
	_, err = fmt.Fprintf(e.Stdout, "%s %s\n", res.Outcome, res.New)
	return exits.Write(e.Stderr, err)
}

// skillsConfig reads the pinned signer's file, which names the signer by its digest, and builds
// the check's source and store.
func skillsConfig(repo, dir, signers string, interval time.Duration) (check.Config, error) {
	keys, err := os.ReadFile(filepath.Clean(signers))
	if err != nil {
		return check.Config{}, fmt.Errorf("reading the pinned signer's file: %w", err)
	}
	sum := sha256.Sum256(keys)
	src, err := skillsSource(repo, filepath.Join(dir, cloneDir), signers)
	if err != nil {
		return check.Config{}, fmt.Errorf("preparing the skill repository: %w", err)
	}
	return check.Config{
		Source: src, Store: store.Store{Dir: dir}, Dir: dir, Interval: interval,
		Signer: "sha256:" + hex.EncodeToString(sum[:]), Now: skillsNow,
	}, nil
}
