#!/usr/bin/env python3
"""Run named unittest modules and report how many tests ran and how many skipped —
as DATA in a file, not as prose for the caller to scrape back out of a stream.

Plan 00125's subject is a check whose clean result is indistinguishable from a blind
one. `unittest` counts a SKIPPED test inside `testsRun`, so `Ran 1464 tests` is
byte-identical whether a test asserted or skipped itself. Two machines running
different subsets of the same suite printed the same sentence for weeks, and the skip
count is the only thing that separates them.

WHY THE COUNTS ARE NOT SCRAPED FROM THE OUTPUT. Four readers were written against the
captured text and all four were wrong. The last of them parsed stderr alone, on the
claim that unittest's summary is always last there; a test that registers an `atexit`
handler printing to stderr disproves it, and that reader answered `Ran 3 tests` / `99`
for a run whose truth was `Ran 1 test` / `0`. A test can write anything to either
stream, in any order, so the text cannot be the source of truth — but the
`TestResult` object holds both numbers exactly, and nothing a test prints can alter
it. This writes those numbers to a path the CALLER names, so the payload never shares
a channel with anything a test can reach.

    python3 -m helpers.qa_environment.unittest_counts \\
        --counts-file /tmp/counts --counts-token <nonce> --tracked-modules 64 \\
        tests.helpers.pyenv.test_resolver ...

The counts file, whose whole format this is:

    token=<whatever --counts-token was given, omitted if it was not>
    tests=1464
    skipped=1
    modules=64
    tracked=64

Every key is always present: an absent key and a zero must not look alike, because one
means a clean run and the other means the reader has gone blind. The human-readable run
goes to stderr exactly as `python3 -m unittest` writes it, so an operator reading a
failure sees the same tracebacks as before.

THE FILE IS NOT UNREACHABLE, only much harder to reach than a stream. Its path travels in
`argv`, so a test that reads `sys.argv` can find and overwrite it — and this module's own
tests are themselves collected by the runner they test.

What protects the numbers there is WRITE ORDERING: the write below happens after
`runner.run(suite)` has returned, so anything a test wrote during the run is overwritten.
A write landing after this one — from `atexit`, or a thread outliving the run — beats that,
and nothing detects it.

`--counts-token` covers a different case, and only that one: a counts file written by
something that never read this run's `argv`, such as a stale file or a concurrent run. It
is not a lock against a test: the token is in the same `argv` as the path, so anything that
finds the file BY READING ARGV already has the token. Something that reaches it another way —
a hardcoded path, a stale file from a previous run — does not, which is what this check buys.

THE RUN IS HERMETIC AGAINST THE AGENT-BUS SESSION it was started from: the session variables
(`session_env.py`) are removed before the first module is imported, and a run that ends with one
back in the environment fails, naming it, because every test after the one that set it inherited
it. The counts are still written.

Read by `HelperCounts` in `src-go/qa/gates/readers.go`, which refuses a file that is
missing, empty, short a key, or not all digits.
"""

from __future__ import annotations

import argparse
import os
import pathlib
import sys
import unittest

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parents[2]))

from helpers.qa_environment import session_env


def counts_text(result, module_count, tracked_count, token):
    """Render a `TestResult`'s authoritative numbers as the counts file's content.

    `testsRun` INCLUDES skipped tests — that is the whole reason the skip count has to
    be reported alongside it rather than inferred from it.

    The two are NOT commensurable and neither is clamped to the other: `testsRun`
    counts test METHODS while `skipped` counts skip EVENTS, and one method registering
    several `subTest` skips reports more skips than tests. unittest's own summary says
    the same, so adjusting either here would make this file disagree with the run.

    `modules` is carried because a machine that COLLECTED a different set is the same
    defect one level up, and the test count alone cannot show it. `tracked` is how many
    the caller expected to collect: the two differ exactly when an untracked test file was
    discovered and run, which makes that run's counts incomparable with any other
    machine's. Both go in the stage line, because a coverage number reported only to a
    stream the caller discards on success is produced rather than delivered.

    `token` is whatever the caller asked to have echoed back, or None.
    """
    lines = []
    if token is not None:
        lines.append(f"token={token}")
    lines.append(f"tests={result.testsRun}")
    lines.append(f"skipped={len(result.skipped)}")
    lines.append(f"modules={module_count}")
    lines.append(f"tracked={tracked_count}")
    return "".join(f"{line}\n" for line in lines)


def main(argv=None, stream=None):
    """Run the named modules, write the counts file, return unittest's own verdict."""
    parser = argparse.ArgumentParser(
        prog="unittest_counts",
        description="Run unittest modules and record the run's size and skip count.",
    )
    parser.add_argument(
        "--counts-file",
        required=True,
        help="path to write the counts to, after the run completes",
    )
    parser.add_argument(
        "--counts-token",
        default=None,
        help="opaque value to echo back as `token=`, so the caller can tell its own "
        "counts file from one a test overwrote",
    )
    parser.add_argument(
        "--tracked-modules",
        type=int,
        required=True,
        help="how many modules the caller expected to collect. Recorded as `tracked=` so "
        "the stage line can show an untracked test file being run",
    )
    parser.add_argument(
        "--chdir",
        default=None,
        help="run the modules from this directory, as `cd DIR && python3 -m unittest` would: "
        "it becomes the working directory and the first entry of the import path "
        "(the plan-tests gate runs each plan folder's tests so)",
    )
    parser.add_argument(
        "modules",
        nargs="+",
        help="dotted module names, e.g. tests.helpers.pyenv.test_resolver",
    )
    # argparse raises SystemExit(2) on a missing --counts-file or an empty module list.
    # That is the intended behaviour: `Ran 0 tests ... OK` exiting 0 is the false pass
    # helpers/CLAUDE.md warns about, so an empty invocation must never look like a run.
    args = parser.parse_args(argv)
    # Resolved before any --chdir, so a relative path means where the caller started.
    counts_path = pathlib.Path(args.counts_file).resolve()
    if args.chdir is not None:
        folder = pathlib.Path(args.chdir).resolve()
        if not folder.is_dir():
            parser.error(f"--chdir {args.chdir} is not a directory")
        os.chdir(folder)
        sys.path.insert(0, str(folder))

    # Before the first import: no module, not even at its top level, sees the agent-bus
    # session this run was started from (session_env.py says why).
    session_env.scrub(os.environ)
    suite = unittest.TestLoader().loadTestsFromNames(args.modules)
    out = stream if stream is not None else sys.stderr
    runner = unittest.TextTestRunner(stream=out)
    result = runner.run(suite)
    leaked = session_env.session_names(os.environ)
    if leaked:
        out.write(f"ERROR: a test left {', '.join(leaked)} in the runner's environment, so every test after it "
                  "inherited it. A test sets a session variable for itself only: in the env= it passes, or "
                  "with mock.patch.dict(os.environ, ...).\n")

    # Written AFTER the suite, which is what makes a mid-run forgery harmless: whatever a
    # test put here is overwritten by this line. See the module docstring for what that
    # does and does not cover.
    counts_path.write_text(
        counts_text(result, len(args.modules), args.tracked_modules, args.counts_token),
        encoding="utf-8",
    )

    # `wasSuccessful()` rather than `failures or errors`: an unexpected success alone leaves
    # both lists empty while unittest itself reports FAILED, so checking them directly would
    # turn a red suite green.
    return 0 if result.wasSuccessful() and not leaked else 1


if __name__ == "__main__":
    sys.exit(main())
