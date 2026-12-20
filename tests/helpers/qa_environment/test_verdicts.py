"""Unit tests for helpers/qa_environment/verdicts.py — comparing one machine's QA run
against another's.

Run from the repo root:

    python3 -m unittest tests.helpers.qa_environment.test_verdicts

The subject is Plan 00125's central claim: `./scripts/qa-all.bash` can reach a different
verdict per machine, and until the two outputs are put side by side nobody sees it. The
`js` stage counted 10 files in a container and 8 on a runner for weeks, reported as a pass
both times.
"""

from __future__ import annotations

import io
import pathlib
import sys
import tempfile
import unittest

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parents[3]))

from helpers.qa_environment import verdicts

# A CI log line carries the job name, the step name and an ISO timestamp before the
# payload, and the first line of a step also carries a UTF-8 BOM.
CI_PREFIX = "qa-all.bash\tRun full QA suite\t2026-09-15T23:17:44.5728745Z "


class TestParse(unittest.TestCase):
    def test_a_plain_stage_line(self):
        parsed = verdicts.parse("✓ bash: 258 files OK\n")
        self.assertEqual(parsed.stages, {"bash": [verdicts.Verdict("✓", "258 files OK")]})

    def test_each_symbol_is_recognised(self):
        parsed = verdicts.parse(
            "✓ bash: ok\n✗ docs: 8 finding(s) across 71 files\n⚠ shellcheck: 169 issues\n"
        )
        self.assertEqual(
            {name: lines[0].symbol for name, lines in parsed.stages.items()},
            {"bash": "✓", "docs": "✗", "shellcheck": "⚠"},
        )

    def test_a_ci_log_prefix_is_ignored(self):
        parsed = verdicts.parse(f"{CI_PREFIX}✓ js: 8 files OK\n")
        self.assertEqual(parsed.stages["js"][0].detail, "8 files OK")

    def test_ansi_colour_is_stripped(self):
        parsed = verdicts.parse("\x1b[32m✓ js\x1b[0m: 8 files OK\n")
        self.assertEqual(parsed.stages["js"], [verdicts.Verdict("✓", "8 files OK")])

    def test_the_run_summary_lines_are_not_stages(self):
        # `✗ QA FAILED: …` and `✓ QA passed: …` share the stage shape but are the run's
        # own verdict. Counting them as stages would make every failing run differ from
        # every passing one on a row that is not a gate.
        parsed = verdicts.parse(
            "✓ bash: 258 files OK\n✗ QA FAILED: helper unit tests\n✓ QA passed: 905 files\n"
        )
        self.assertEqual(list(parsed.stages), ["bash"])

    def test_indented_continuation_lines_are_not_stages(self):
        parsed = verdicts.parse(
            "✗ docs: 8 finding(s) across 71 files\n"
            "  .claude/rules/agent-docs.md:15  ../x.md  — target does not exist\n"
        )
        self.assertEqual(list(parsed.stages), ["docs"])

    def test_prose_mentioning_a_tick_is_not_a_stage(self):
        self.assertEqual(verdicts.parse("the gate prints ✓ when it is happy\n").stages, {})

    def test_a_stage_that_emits_several_lines_keeps_all_of_them_in_order(self):
        # `patterns` really does emit two: a ⚠ advisory about files semgrep parsed only
        # in part, then the ✓ pass line. Keeping only the last discards the advisory, so
        # a machine where semgrep parsed everything and one where it did not would
        # collapse to the same pass line and read as agreement — this tool's own subject,
        # one layer down.
        parsed = verdicts.parse(
            "⚠ patterns: 15 file(s) semgrep parsed only in part\n"
            "✓ patterns: 260 files OK\n"
        )
        self.assertEqual(
            parsed.stages["patterns"],
            [
                verdicts.Verdict("⚠", "15 file(s) semgrep parsed only in part"),
                verdicts.Verdict("✓", "260 files OK"),
            ],
        )

    def test_an_advisory_on_one_side_only_is_a_difference(self):
        partial = verdicts.parse(
            "⚠ patterns: 15 file(s) parsed only in part\n✓ patterns: 260 files OK\n"
        )
        clean = verdicts.parse("✓ patterns: 260 files OK\n")
        rows = verdicts.compare(partial.stages, clean.stages)
        self.assertEqual(rows[0].state, verdicts.DIFFERS)

    def test_a_tab_inside_the_detail_does_not_delete_the_line(self):
        # The harness prefix is tab-delimited, so a prefix pattern that does not also
        # require the timestamp matches a tab in the PAYLOAD and eats everything before
        # it. vmtest-manifest emits exactly this shape.
        parsed = verdicts.parse("✓ vmtest-manifest: scenarios=8\trunnable=8\n")
        self.assertEqual(parsed.stages["vmtest-manifest"][0].detail, "scenarios=8\trunnable=8")

    def test_coverage_counts_every_symbol_line_and_where_each_went(self):
        parsed = verdicts.parse(
            "✓ bash: 258 files OK\n⚠ shellcheck: 169 issues\n✓ QA passed: 905 files\n"
        )
        self.assertEqual(parsed.symbol_lines, 3)
        self.assertEqual(parsed.matched_lines, 2)
        self.assertEqual(parsed.summary_lines, 1)

    def test_a_gates_own_indented_bullets_are_not_counted_in_the_denominator(self):
        # `qa-patterns.bash:362` prints `  ✗ <file>` per failure. Counted, each one is a
        # phantom `unrecognised` — and `unrecognised` means "the parser lost a stage line",
        # so a failing gate would manufacture evidence of this parser being broken.
        parsed = verdicts.parse(
            "✗ patterns: 2/260 files failed → /tmp/x.json\n"
            "  ✗ scripts/a.bash\n"
            "    used a banned construct\n"
            "  ✗ scripts/b.bash\n"
            "    used a banned construct\n"
        )
        self.assertEqual(parsed.symbol_lines, 1)
        self.assertEqual(parsed.matched_lines, 1)

    def test_prose_mentioning_a_tick_is_not_counted_in_the_denominator_either(self):
        # The sibling of `test_prose_mentioning_a_tick_is_not_a_stage`, which asserts on
        # `.stages` only and so passed throughout while the count was wrong.
        parsed = verdicts.parse("the gate prints ✓ when it is happy\n")
        self.assertEqual(parsed.symbol_lines, 0)

    def test_a_ci_line_whose_timestamp_stopped_matching_still_reaches_the_denominator(self):
        # The whole point of counting on the raw line: if the harness prefix changes shape,
        # the line leaves the numerator, and it must NOT leave the denominator with it or
        # coverage reads 100% with the line silently gone.
        parsed = verdicts.parse("qa-all.bash\tRun full QA suite\tNOT-A-TIMESTAMP ✓ js: 11 files OK\n")
        self.assertEqual(parsed.symbol_lines, 1)
        self.assertEqual(parsed.matched_lines, 0)

    def test_colour_between_the_symbol_and_the_name_cannot_make_the_count_negative(self):
        # Numerator and denominator must be computed over text that agrees about ANSI,
        # or `matched + summary <= symbol_lines` stops holding and `unrecognised` goes
        # negative. No gate colours its symbols today; the invariant should not depend on
        # that staying true.
        parsed = verdicts.parse("✓\x1b[0m js: 8 files OK\n")
        self.assertEqual(parsed.symbol_lines, 1)
        self.assertEqual(parsed.matched_lines, 1)
        self.assertGreaterEqual(
            parsed.symbol_lines - parsed.matched_lines - parsed.summary_lines, 0
        )

    def test_trailing_whitespace_and_carriage_returns_do_not_change_the_detail(self):
        parsed = verdicts.parse("✓ js: 8 files OK  \r\n")
        self.assertEqual(parsed.stages["js"][0].detail, "8 files OK")

    def test_an_empty_input_parses_to_nothing_rather_than_failing(self):
        self.assertEqual(verdicts.parse("").stages, {})


class TestCompare(unittest.TestCase):
    def _v(self, symbol, detail):
        return [verdicts.Verdict(symbol, detail)]

    def test_identical_runs_report_every_stage_as_agreeing(self):
        here = {"bash": self._v("✓", "258 files OK")}
        there = {"bash": self._v("✓", "258 files OK")}
        rows = verdicts.compare(here, there)
        self.assertEqual([(r.name, r.state) for r in rows], [("bash", verdicts.AGREE)])

    def test_a_differing_detail_is_a_difference_even_when_both_passed(self):
        # The js stage: a pass on both machines, over a different number of files. This
        # is the case a pass/fail comparison cannot see, and the reason this compares
        # the whole line.
        here = {"js": self._v("✓", "10 files OK")}
        there = {"js": self._v("✓", "8 files OK")}
        rows = verdicts.compare(here, there)
        self.assertEqual(rows[0].state, verdicts.DIFFERS)
        self.assertEqual(rows[0].here[0].detail, "10 files OK")
        self.assertEqual(rows[0].there[0].detail, "8 files OK")

    def test_a_differing_symbol_is_a_difference(self):
        here = {"docs": self._v("✓", "71 files OK")}
        there = {"docs": self._v("✗", "8 finding(s) across 71 files")}
        self.assertEqual(verdicts.compare(here, there)[0].state, verdicts.DIFFERS)

    def test_a_stage_only_this_machine_ran(self):
        rows = verdicts.compare({"panel-sections": self._v("✓", "passed: 17")}, {})
        self.assertEqual(rows[0].state, verdicts.ONLY_HERE)
        self.assertEqual(rows[0].there, [])

    def test_a_stage_only_the_other_machine_ran(self):
        # The one that matters most: qa-all.bash exits at the first failing hard gate,
        # so a stage missing from one side may never have RUN there. Absence is not
        # agreement, and it must not be reported as one.
        rows = verdicts.compare({}, {"panel-sections": self._v("✗", "boom")})
        self.assertEqual(rows[0].state, verdicts.ONLY_THERE)
        self.assertEqual(rows[0].here, [])

    def test_rows_are_sorted_by_stage_name_so_two_reports_can_be_diffed(self):
        here = {"js": self._v("✓", "x"), "bash": self._v("✓", "x"), "docs": self._v("✓", "x")}
        rows = verdicts.compare(here, dict(here))
        self.assertEqual([r.name for r in rows], ["bash", "docs", "js"])

    def test_every_stage_from_both_sides_appears_exactly_once(self):
        here = {"a": self._v("✓", "1"), "b": self._v("✓", "2")}
        there = {"b": self._v("✓", "2"), "c": self._v("✓", "3")}
        rows = verdicts.compare(here, there)
        self.assertEqual([r.name for r in rows], ["a", "b", "c"])


class TestDifferences(unittest.TestCase):
    def test_only_the_non_agreeing_rows_are_counted(self):
        here = {"a": [verdicts.Verdict("✓", "1")], "b": [verdicts.Verdict("✓", "2")]}
        there = {"a": [verdicts.Verdict("✓", "1")], "b": [verdicts.Verdict("✗", "2")]}
        rows = verdicts.compare(here, there)
        self.assertEqual([r.name for r in verdicts.differences(rows)], ["b"])

    def test_a_one_sided_stage_counts_as_a_difference(self):
        rows = verdicts.compare({"a": [verdicts.Verdict("✓", "1")]}, {})
        self.assertEqual(len(verdicts.differences(rows)), 1)

    def test_the_side_with_no_recognised_line_is_not_said_to_have_not_run(self):
        """Issue #711: the stage may have run and printed lines the parser did not know."""
        rows = verdicts.compare({"a": [verdicts.Verdict("✓", "1")]}, {})
        report = "\n".join(verdicts._report(rows, "here", "there"))
        self.assertNotIn("did not run", report)
        self.assertIn("(no verdict line recognised)", report)


class TestMain(unittest.TestCase):
    """The entry point the triage script calls, given the same seams as the rest."""

    #: A capture is only comparable if it reached the end of a run, so every fixture
    #: that is meant to be VALID carries the closing line a real run emits.
    END = "\u2713 QA passed: 905 files checked\n"

    def _run(self, here_text, there_text, *, extra=(), terminate=True):
        if terminate:
            here_text += self.END
            there_text += self.END
        with tempfile.TemporaryDirectory() as tmp:
            here = pathlib.Path(tmp) / "here.txt"
            there = pathlib.Path(tmp) / "there.txt"
            here.write_text(here_text, encoding="utf-8")
            there.write_text(there_text, encoding="utf-8")
            out = io.StringIO()
            code = verdicts.main(
                ["--here", str(here), "--there", str(there), *extra], stdout=out
            )
        return code, out.getvalue()

    def test_it_reports_a_marker_line_the_caller_can_key_on(self):
        code, out = self._run("✓ js: 8 files OK\n", "✓ js: 8 files OK\n")
        self.assertEqual(code, 0)
        self.assertIn("QA-VERDICTS-DIFFERENCES 0", out)

    def test_a_difference_is_counted_and_both_sides_are_printed(self):
        code, out = self._run("✓ js: 10 files OK\n", "✓ js: 8 files OK\n")
        self.assertEqual(code, 0)
        self.assertIn("QA-VERDICTS-DIFFERENCES 1", out)
        self.assertIn("10 files OK", out)
        self.assertIn("8 files OK", out)

    def test_it_exits_zero_on_a_difference_because_triage_renders_no_verdict(self):
        # CLAUDE/PlanTriage.md R9: triage establishes facts, acceptance renders the
        # verdict. A divergence is the FINDING, not a failure of the fact-finding.
        code, _out = self._run("✓ js: 10 files OK\n", "✗ js: boom\n")
        self.assertEqual(code, 0)

    def test_parsing_nothing_from_a_side_fails_rather_than_reporting_agreement(self):
        # An empty capture reads as "no divergence" — the misleading-empty-result trap
        # CLAUDE/PlanTriage.md names. A log that yielded no stages means the capture
        # is broken, not that the machines agree.
        code, out = self._run("", "✓ js: 8 files OK\n", terminate=False)
        self.assertNotEqual(code, 0)
        self.assertIn("QA-VERDICTS-FAIL no-stages-parsed", out)

    def test_both_sides_empty_also_fails(self):
        code, out = self._run("", "", terminate=False)
        self.assertNotEqual(code, 0)
        self.assertIn("QA-VERDICTS-FAIL no-stages-parsed", out)

    def test_a_truncated_capture_fails_rather_than_inventing_did_not_run_rows(self):
        # The partial case, which the empty guard does not reach. A CI log cut short
        # parses a handful of stages cleanly, and every stage below the cut then renders
        # as a confident "that machine never ran this" — plausible, wrong, and exactly
        # the finding class this tool exists to produce.
        truncated = "✓ bash: 258 files OK\n✓ python: 146 files OK\n"
        full = "✓ bash: 258 files OK\n✓ python: 146 files OK\n✓ docs: 71 files OK\n" + self.END
        code, out = self._run(full, truncated, terminate=False)
        self.assertNotEqual(code, 0)
        # The marker names what is missing: any TERMINAL line, of which a run summary is
        # only one kind — an `exit 2` tool abort is the other, and is equally sufficient.
        self.assertIn("QA-VERDICTS-FAIL no-terminal-line --there", out)
        self.assertNotIn("only-here", out)

    def test_an_aborted_run_is_comparable_because_it_still_names_its_own_failure(self):
        # A run that exits at a failing gate is truncated in content but NOT in capture:
        # it prints its own `QA FAILED` line. Refusing that would refuse the most
        # interesting comparison there is.
        aborted = "✓ bash: 258 files OK\n✗ QA FAILED: helper unit tests\n"
        code, out = self._run("✓ bash: 258 files OK\n" + self.END, aborted, terminate=False)
        self.assertEqual(code, 0)
        self.assertNotIn("QA-VERDICTS-FAIL", out)

    def test_a_missing_tool_abort_is_a_terminal_state_not_a_truncated_capture(self):
        # qa-all.bash exits 2 on a missing tool, printing `ERROR: Missing required tools`
        # and NO `QA FAILED` line. A machine without semgrep or ansible-playbook is the
        # divergence this tool exists to compare, so refusing it as "truncated" would
        # refuse the headline case AND misdiagnose it as a broken download.
        aborted = (
            "✓ bash: 258 files OK\n"
            "ERROR: Missing required tools (semgrep). Install with: pipx install semgrep\n"
        )
        code, out = self._run("✓ bash: 258 files OK\n" + self.END, aborted, terminate=False)
        self.assertEqual(code, 0)
        self.assertNotIn("QA-VERDICTS-FAIL", out)
        self.assertIn("1 tool abort", out)

    def test_the_abort_names_the_missing_tool_rather_than_only_counting_it(self):
        # For an instrument whose whole subject is machine dependence, "semgrep" IS the
        # finding. A bare count leaves the reader a table of `only-there` rows and no
        # reason for any of them.
        aborted = (
            "✓ bash: 258 files OK\n"
            "ERROR: Missing required tools (semgrep). Install with: pipx install semgrep\n"
        )
        _code, out = self._run("✓ bash: 258 files OK\n" + self.END, aborted, terminate=False)
        self.assertIn("QA-VERDICTS-ABORT --there", out)
        self.assertIn("Missing required tools (semgrep)", out)

    def test_a_gate_that_could_not_produce_a_result_is_also_terminal(self):
        aborted = (
            "✓ bash: 258 files OK\n"
            "ERROR: docs gate could not produce a result (zero-file scan or checker crash).\n"
        )
        code, out = self._run("✓ bash: 258 files OK\n" + self.END, aborted, terminate=False)
        self.assertEqual(code, 0)
        self.assertNotIn("QA-VERDICTS-FAIL", out)

    def test_every_abort_the_go_runner_prints_is_a_terminal_state(self):
        # The Go qa-all prefixes each abort of its own (an unknown argument, an unwritable
        # report, an unreadable gate table) `ERROR: qa-all: `, so a capture ending that way
        # is an aborted run, not a truncated download.
        for message in (
            "ERROR: qa-all: unknown argument '--typo'",
            "ERROR: qa-all: cannot clear the previous report /tmp/qa-results.json: boom",
            "ERROR: qa-all: cannot write the report: boom",
            "ERROR: qa-all: cannot read the gate table: no such file",
            "ERROR: qa-all: working directory: boom",
        ):
            with self.subTest(message=message):
                aborted = "✓ bash: 258 files OK\n" + message + "\n"
                code, out = self._run("✓ bash: 258 files OK\n" + self.END, aborted, terminate=False)
                self.assertEqual(code, 0)
                self.assertNotIn("QA-VERDICTS-FAIL", out)
                self.assertIn("1 tool abort", out)

    def test_an_unrelated_error_line_is_not_mistaken_for_a_terminal_state(self):
        # The guard must stay narrow: prose beginning "ERROR:" from inside a gate is not
        # the run ending, and treating it as one would put the truncation hole back.
        noise = "✓ bash: 258 files OK\nERROR: the widget is misaligned\n"
        code, out = self._run("✓ bash: 258 files OK\n" + self.END, noise, terminate=False)
        self.assertNotEqual(code, 0)
        self.assertIn("QA-VERDICTS-FAIL no-terminal-line --there", out)

    def test_coverage_is_reported_for_each_side_before_the_table(self):
        _code, out = self._run("✓ js: 8 files OK\n", "✓ js: 8 files OK\n")
        self.assertIn("QA-VERDICTS-COVERAGE --here 1 of 2", out)
        self.assertIn("QA-VERDICTS-COVERAGE --there 1 of 2", out)
        self.assertLess(out.index("QA-VERDICTS-COVERAGE"), out.index("stage "))

    def test_an_unrecognised_symbol_line_is_counted_not_hidden(self):
        # If qa-all.bash grows a status line this parser does not understand, the count
        # says so rather than the line vanishing.
        _code, out = self._run("✓ js: 8 files OK\n✓ Something Odd Entirely\n",
                               "✓ js: 8 files OK\n")
        self.assertIn("1 unrecognised", out)

    def test_the_labels_for_each_side_are_overridable(self):
        _code, out = self._run(
            "✓ js: 10 files OK\n",
            "✓ js: 8 files OK\n",
            extra=("--here-label", "this container", "--there-label", "CI run 123"),
        )
        self.assertIn("this container", out)
        self.assertIn("CI run 123", out)


if __name__ == "__main__":
    unittest.main()
