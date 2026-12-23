"""The rule coupled-pin-skipped-silently (Defence Before Fix; CLAUDE/QA.md, issue #763).

The unattended self-update (Plan 00137) runs only the plays on its allowlist
(`helpers/self_update/unattended-plays.json`). A release pin, a file matching
`affected_plays.PIN_FILE` (`files/usr/local/share/<tool>/<name>.pin`), that an allowlisted play
reads and a play off the list reads too is **coupled**: a change to it runs the one play and
skips the other, so the host is left with two releases side by side.

What reads a pin is the mapper's own answer, `affected_plays.play_inputs`: a pin named by the
play text, a task file it includes, or a vars file it loads. No list of pins is written by hand.

Two pins are coupled by value too (`affected_plays.value_coupled_pins`, read from the pin
files' own key names): ccy-release.pin's `ccy_teamchat_version` records teamchat-release.pin's
`teamchat_version`, which the Go test ccy-release-drift holds equal, so a bump changes both. An
allowlisted reader of either pin then runs while a reader off the list of the other is skipped,
with no play reading both.

A pin is read through a Go module too (`affected_plays.go_module_couplings`): src-go/go.mod
requires the teamchat module at the version teamchat-release.pin's `teamchat_version` names,
so a play that compiles that module's vendored packages into a command (the element plays'
agent-bus-lightning and teamchat-lightning) reads the pin, and its build falls out of step with
the release the allowlisted play installs when the cycle skips it.

A coupled pin whose skipped reader is not named, with that pin, on the mapper's marker line
(`SKIP-NOT-ALLOWED <play> coupled-pin <pin> ...`) is a finding: the cycle announces what the
mapper names, so a skip the line does not name is a silent one. The rule does not ask that the
skipped play run unattended (the allowlist is the owner's), only that its skip is reported.

Run it:
  python3 -m helpers.self_update.coupled_pins            # findings; exit 1 on any
  python3 -m helpers.self_update.coupled_pins --sweep    # every pin and the plays that read it

stdout carries only marker lines: `VALUE <pin> <key> <other-pin> <other-key>` for each value
coupling, `GOMOD <pin> <key> <go.mod> <module> <version>` for each Go module coupling, and `READS <pin> allowlisted|not-allowlisted <play>` (a pin no play reads is
`READS <pin> - -`) with `--sweep`, and `coupled-pin-skipped-silently <pin> <play>:
<why>` for each finding. Either way, while any pin has an allowlisted reader, a play off the
list holding a reference the mapper cannot follow is `UNFOLLOWED <play> <where>`: it may read a
coupled pin through it, unseen, but the rule cannot say it does, so it is no finding (the
real-tree test holds the list). Exit: 0 no finding, 1 a finding, 2 no answer (bad allowlist,
git failed).
"""

from __future__ import annotations

import argparse
import io
import os
import sys
from dataclasses import dataclass
from typing import TextIO

sys.path.insert(0, os.path.dirname(os.path.dirname(os.path.dirname(os.path.realpath(__file__)))))

from helpers.self_update import affected_plays as ap

RULE_ID = "coupled-pin-skipped-silently"
EXIT_OK = 0
EXIT_FINDING = 1
EXIT_ERROR = 2


@dataclass(frozen=True)
class Reader:
    play: str
    allowed: bool


@dataclass(frozen=True)
class Coupled:
    """A pin, a reader of it the cycle skips, and the allowlisted readers the cycle runs."""

    pin: str
    skipped: str
    run: tuple[str, ...]


def pin_files(repo_root: str) -> list[str]:
    return [path for path in ap.checkout_files(repo_root) if ap.PIN_FILE.fullmatch(path)]


@dataclass(frozen=True)
class Survey:
    """Every pin with the candidate plays that read it, in play order, and each play off the
    allowlist with the references the mapper cannot follow (`ap.Inputs.unresolved`): through
    one it may read a pin neither this rule nor the mapper sees, since the mapper collects such
    a reference only for a play it runs or would run."""

    found: dict[str, list[Reader]]
    unfollowed: dict[str, list[str]]


def survey(repo_root: str) -> Survey:
    allowed = set(ap.load_allowlist(repo_root))
    pins = pin_files(repo_root)
    go_couplings = ap.go_module_couplings(repo_root)
    found: dict[str, list[Reader]] = {pin: [] for pin in pins}
    unfollowed: dict[str, list[str]] = {}
    for play in ap.candidate_plays(repo_root):
        inputs = ap.play_inputs(repo_root, play)
        for pin in pins:
            if ap.reads_pin(inputs, pin, go_couplings):
                found[pin].append(Reader(play, allowed=play in allowed))
        if inputs.unresolved and play not in allowed:
            unfollowed[play] = list(inputs.unresolved)
    return Survey(found, unfollowed)


def readers(repo_root: str) -> dict[str, list[Reader]]:
    """Every pin, and every candidate play that reads it, in play order."""
    return survey(repo_root).found


def coupled(found: dict[str, list[Reader]], couplings: list[ap.ValueCoupling]) -> list[Coupled]:
    """Each pin's skipped readers, where an allowlisted play reads the pin or a pin coupled
    with it by value (`ap.value_coupled_pins`): a bump of the pair runs that play."""
    pairs = []
    for pin in sorted(found):
        sharers = [pin, *sorted(ap.partners(couplings, pin))]
        run = tuple(dict.fromkeys(r.play for other in sharers for r in found.get(other, []) if r.allowed))
        if run:
            pairs.extend(Coupled(pin, reader.play, run) for reader in found[pin] if not reader.allowed)
    return pairs


def silent(pairs: list[Coupled], marker_lines: list[str]) -> list[Coupled]:
    """The pairs whose skip the mapper's marker lines do not name with the pin."""
    named: set[tuple[str, str]] = set()
    for line in marker_lines:
        words = line.split(" ")
        if words[0] == "SKIP-NOT-ALLOWED" and words[2:3] == ["coupled-pin"]:
            named.update((pin, words[1]) for pin in words[3:])
    return [pair for pair in pairs if (pair.pin, pair.skipped) not in named]


def mapper_lines(repo_root: str, pins: list[str]) -> list[str]:
    """The mapper's marker lines for a change to every one of `pins`. Raises ValueError."""
    out, err = io.StringIO(), io.StringIO()
    if ap.main(["--repo-root", repo_root, "--changed", *pins], stdout=out, stderr=err) == ap.EXIT_ERROR:
        raise ValueError(err.getvalue().strip())
    return out.getvalue().splitlines()


def _repo_root_default() -> str:
    return os.path.dirname(os.path.dirname(os.path.dirname(os.path.realpath(__file__))))


def main(argv: list[str] | None = None, *, stdout: TextIO | None = None, stderr: TextIO | None = None) -> int:
    out: TextIO = stdout if stdout is not None else sys.stdout
    err: TextIO = stderr if stderr is not None else sys.stderr
    parser = argparse.ArgumentParser(description=(__doc__ or "").split("\n\n", 1)[0])
    parser.add_argument("--repo-root", default=_repo_root_default())
    parser.add_argument("--sweep", action="store_true", help="print every pin and the plays that read it")
    args = parser.parse_args(argv)
    try:
        surveyed = survey(args.repo_root)
        found = surveyed.found
        couplings = ap.value_coupled_pins(args.repo_root)
        pairs = coupled(found, couplings)
        # A bump of a value-coupled pin changes its partner too, so the mapper is asked about both.
        asked = sorted({p.pin for p in pairs} | {o for p in pairs for o in ap.partners(couplings, p.pin)})
        findings = silent(pairs, mapper_lines(args.repo_root, asked)) if pairs else []
    except ValueError as error:
        err.write(f"coupled-pins: {error}\n")
        return EXIT_ERROR
    # With no allowlisted reader of any pin, nothing a skipped play reads can be coupled.
    if any(reader.allowed for pin_readers in found.values() for reader in pin_readers):
        for play, wheres in surveyed.unfollowed.items():
            for where in wheres:
                out.write(f"UNFOLLOWED {play} {where}\n")
    if args.sweep:
        for c in couplings:
            out.write(f"VALUE {c.pin} {c.key} {c.other} {c.other_key}\n")
        for g in ap.go_module_couplings(args.repo_root):
            out.write(f"GOMOD {g.pin} {g.key} {g.go_mod} {g.module} {g.version}\n")
        for pin in sorted(found):
            for reader in found[pin]:
                out.write(f"READS {pin} {'allowlisted' if reader.allowed else 'not-allowlisted'} {reader.play}\n")
            if not found[pin]:
                out.write(f"READS {pin} - -\n")
        return EXIT_OK
    for pair in findings:
        via = sorted(ap.partners(couplings, pair.pin))
        out.write(
            f"{RULE_ID} {pair.pin} {pair.skipped}: the unattended cycle runs {' '.join(pair.run)} on a change "
            f"to this pin{' (value coupled to ' + ' '.join(via) + ')' if via else ''} and skips this play, "
            "and the mapper's SKIP-NOT-ALLOWED line does not name the pin, "
            "so the host is left with two releases and nothing says so\n"
        )
    return EXIT_FINDING if findings else EXIT_OK


if __name__ == "__main__":
    sys.exit(main())
