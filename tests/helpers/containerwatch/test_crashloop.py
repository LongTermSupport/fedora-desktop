"""Crash-loop detection: restart-rate and absolute gates.

Plan 00132. These tests encode behaviour that was established against a REAL
crash loop on the host, not invented at a desk:

  - the offending container reached 131,377 restarts at ~130/minute
  - the next-highest container on the same host had 19, for its whole lifetime
  - every other container had exactly 0, and stayed at 0

and one defect that only the true-negative run exposed: `RestartCount` is
cumulative and never resets, so an absolute threshold keeps firing for ever on a
container that has already been stopped. The `running` gate exists for that, and
`test_absolute_does_not_fire_once_stopped` is the regression.
"""

import contextlib
import io
import os
import pathlib
import shutil
import sys
import tempfile
import unittest

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parents[3]))

from helpers.containerwatch import cli, crashloop


class InjectMustNotDestroyTheBaselineTests(unittest.TestCase):
    """`--inject` is a test seam, and a test seam must not damage production state.

    The injected scan samples nothing, so it has no restart counts of its own. It
    still WRITES report.json, atomically replacing the previous tick's file — so
    omitting the counts erases them just as surely as writing an empty mapping
    would. The rate gate then has no baseline to difference against and is blind
    for a full window after anyone exercises the notification path.
    """

    def test_carry_forward_keeps_the_previous_counts(self):
        previous = {"restart_counts": {"id-a": 42}, "crashloop_coverage": {"checked": ["podman"]}}
        counts, coverage = cli.carry_forward_baseline(previous)
        self.assertEqual(counts, {"id-a": 42})
        self.assertEqual(coverage, {"checked": ["podman"]})

    def test_carry_forward_from_a_report_without_counts_yields_none(self):
        # Not {}: an empty mapping is a claim that every container was at zero,
        # which would difference the whole host against zero on the next tick.
        counts, coverage = cli.carry_forward_baseline({})
        self.assertIsNone(counts)
        self.assertIsNone(coverage)

    def test_carry_forward_from_a_corrupt_report_yields_none(self):
        counts, coverage = cli.carry_forward_baseline(None)
        self.assertIsNone(counts)
        self.assertIsNone(coverage)


class CoverageIsStatedEvenWhenCleanTests(unittest.TestCase):
    """A blind scan and a clean host must not print the same thing.

    `sample_restarts` returns None when the engine cannot be reached — a socket
    problem, a permissions problem, a timeout. If the coverage statement is only
    emitted alongside a finding, then the tick where every engine failed renders
    as "OK — 0 findings", which is the exact reading `engine_coverage`'s own
    docstring calls out as indistinguishable from a clean result.
    """

    def _report(self, *, findings, coverage):
        return {"findings": findings, "crashloop_coverage": coverage}

    def test_a_clean_report_still_names_the_engines_checked(self):
        out = cli.render_list(
            self._report(
                findings=[],
                coverage={"checked": ["podman"], "not_checked": [], "unsupported": ["lxc"]},
            )
        )
        self.assertIn("No findings", out)
        self.assertIn("podman", out)

    def test_a_clean_report_names_an_engine_that_was_not_checked(self):
        out = cli.render_list(
            self._report(
                findings=[],
                coverage={"checked": ["podman"], "not_checked": ["docker"], "unsupported": []},
            )
        )
        self.assertIn("docker", out)

    def test_status_flags_an_unchecked_engine_rather_than_reporting_ok(self):
        out = cli.render_status(
            self._report(
                findings=[],
                coverage={"checked": [], "not_checked": ["podman"], "unsupported": []},
            )
        )
        self.assertNotEqual(out, "container-watch: OK — 0 findings")
        self.assertIn("podman", out)

    def test_status_says_ok_when_everything_present_was_checked(self):
        out = cli.render_status(
            self._report(
                findings=[],
                coverage={"checked": ["podman"], "not_checked": [], "unsupported": ["lxc"]},
            )
        )
        self.assertIn("OK", out)
        self.assertIn("0 findings", out)

    def test_a_report_with_no_coverage_key_still_renders(self):
        # Every report written before this feature existed is in that state.
        self.assertIn("No findings", cli.render_list({"findings": []}))
        self.assertIn("OK", cli.render_status({"findings": []}))


class CrashLoopExecHintTests(unittest.TestCase):
    """A crash-loop finding must carry usable guidance, like a process finding does.

    The panel offers every finding a click that copies `exec_hint`. With no hint
    the click answered "No inspect hint for <container>" — the one finding that
    can take the desktop down being also the one the UI had nothing to say about.

    `logs`, not `exec`: a crash-looping container is mostly NOT running, so
    `exec` would fail on most attempts, and why it keeps dying is in its logs.
    """

    def test_rootless_podman_hint_reads_logs(self):
        self.assertEqual(
            crashloop.build_exec_hint(engine="podman", container_name="c-a"),
            "podman logs --tail 50 c-a",
        )

    def test_docker_hint_uses_the_docker_spelling(self):
        self.assertEqual(
            crashloop.build_exec_hint(engine="docker", container_name="c-a"),
            "docker logs --tail 50 c-a",
        )

    def test_an_unknown_engine_does_not_invent_a_command(self):
        # A confident-looking command for an engine we did not identify is worse
        # than none: it would be pasted into a shell.
        hint = crashloop.build_exec_hint(engine="weird", container_name="c-a")
        self.assertTrue(hint.startswith("#"), hint)
        self.assertIn("weird", hint)

    def test_evaluate_attaches_the_hint_to_every_finding(self):
        findings = crashloop.evaluate(
            previous={"id-a": 0},
            current={"id-a": 500},
            running={"id-a": True},
            elapsed_s=120.0,
            names={"id-a": "c-a"},
            engines={"id-a": "docker"},
        )
        self.assertEqual(len(findings), 1)
        self.assertEqual(findings[0]["exec_hint"], "docker logs --tail 50 c-a")

    def test_the_hint_names_the_container_not_the_raw_id(self):
        findings = crashloop.evaluate(
            previous={"id-a": 0},
            current={"id-a": 500},
            running={"id-a": True},
            elapsed_s=120.0,
            names={"id-a": "friendly-name"},
        )
        self.assertIn("friendly-name", findings[0]["exec_hint"])


class RestartDeltaTests(unittest.TestCase):
    """The rate signal: how many restarts happened between two ticks."""

    def test_delta_is_the_difference_between_ticks(self):
        self.assertEqual(crashloop.restart_delta(previous=100, current=260), 160)

    def test_unchanged_count_is_zero_delta(self):
        self.assertEqual(crashloop.restart_delta(previous=19, current=19), 0)

    def test_no_previous_sample_yields_none_not_zero(self):
        # None and 0 must not collapse: 0 means "measured, nothing happened",
        # None means "not measurable yet". Returning 0 here would let a first
        # tick assert a container is healthy on no evidence at all.
        self.assertIsNone(crashloop.restart_delta(previous=None, current=500))

    def test_a_recreated_container_counts_backwards_and_is_not_measurable(self):
        # Removing and recreating a container resets RestartCount to 0, so the
        # delta goes negative. That is not a rate; it is a different container
        # wearing the same id slot.
        self.assertIsNone(crashloop.restart_delta(previous=900, current=3))


class ScaledThresholdTests(unittest.TestCase):
    """The bound is stated per production tick and scaled to real elapsed time."""

    def test_threshold_scales_with_elapsed_time(self):
        self.assertEqual(
            crashloop.scaled_rate_threshold(per_tick=10, tick_s=120, elapsed_s=60), 5
        )

    def test_a_full_tick_uses_the_stated_bound(self):
        self.assertEqual(
            crashloop.scaled_rate_threshold(per_tick=10, tick_s=120, elapsed_s=120), 10
        )

    def test_scaling_rounds_down_but_never_below_one(self):
        # Rounding UP would make a short interval STRICTER than the production
        # tick and manufacture findings the real probe would not raise.
        self.assertEqual(
            crashloop.scaled_rate_threshold(per_tick=10, tick_s=120, elapsed_s=1), 1
        )

    def test_nonsensical_elapsed_time_does_not_produce_a_zero_threshold(self):
        # A zero threshold would flag every container on the host, since every
        # delta is >= 0. Clamping to 1 fails toward silence, not toward noise.
        self.assertEqual(
            crashloop.scaled_rate_threshold(per_tick=10, tick_s=120, elapsed_s=0), 1
        )


class EvaluateTests(unittest.TestCase):
    """The decision, over a whole sample of containers."""

    def _evaluate(self, previous, current, running, elapsed_s=120.0):
        return crashloop.evaluate(
            previous=previous,
            current=current,
            running=running,
            elapsed_s=elapsed_s,
            rate_per_tick=10,
            tick_s=120,
            absolute_threshold=1000,
        )

    def test_the_real_offender_is_flagged_on_rate(self):
        # ~130 restarts/min sustained: the measured behaviour of the live loop.
        out = self._evaluate(
            previous={"loop": 131_000},
            current={"loop": 131_260},
            running={"loop": True},
        )
        self.assertEqual([f["container_id"] for f in out], ["loop"])
        self.assertIn("rate", out[0]["reasons"])
        self.assertEqual(out[0]["restart_delta"], 260)

    def test_a_static_healthy_host_produces_nothing(self):
        # Every other container on the real host sat at exactly 0 and stayed
        # there. A healthy host is not merely low on this metric, it is static.
        out = self._evaluate(
            previous={"a": 0, "b": 0, "c": 0},
            current={"a": 0, "b": 0, "c": 0},
            running={"a": True, "b": True, "c": True},
        )
        self.assertEqual(out, [])

    def test_real_historical_churn_is_not_flagged(self):
        # The nearest borderline case on the host: 19 lifetime restarts, no
        # current churn. If this ever flags, the thresholds are wrong.
        out = self._evaluate(
            previous={"busy": 19},
            current={"busy": 19},
            running={"busy": True},
        )
        self.assertEqual(out, [])

    def test_absolute_catches_a_loop_already_running_at_first_tick(self):
        # No previous sample, so rate is unmeasurable. Without this gate a loop
        # that predates the watchdog is invisible until the SECOND tick.
        out = self._evaluate(
            previous={},
            current={"loop": 131_377},
            running={"loop": True},
        )
        self.assertEqual([f["container_id"] for f in out], ["loop"])
        self.assertIn("absolute", out[0]["reasons"])
        self.assertIsNone(out[0]["restart_delta"])

    def test_absolute_does_not_fire_once_stopped(self):
        # THE REGRESSION. RestartCount is cumulative and never resets, so after
        # the loop was stopped the absolute test went on flagging 131,377 for
        # ever -- an alarm nobody can clear is one the operator learns to
        # ignore, and what they would learn to ignore is this exact signal.
        # A container that is not running cannot be looping.
        out = self._evaluate(
            previous={"loop": 131_377},
            current={"loop": 131_377},
            running={"loop": False},
        )
        self.assertEqual(out, [])

    def test_both_gates_can_fire_together(self):
        out = self._evaluate(
            previous={"loop": 131_000},
            current={"loop": 131_377},
            running={"loop": True},
        )
        self.assertEqual(sorted(out[0]["reasons"]), ["absolute", "rate"])

    def test_rate_fires_on_a_running_container_below_the_absolute_floor(self):
        # A NEW loop: churning hard but nowhere near 1000 cumulative yet. This
        # is the case the absolute gate cannot catch, and the reason both exist.
        out = self._evaluate(
            previous={"fresh": 2},
            current={"fresh": 140},
            running={"fresh": True},
        )
        self.assertEqual([f["container_id"] for f in out], ["fresh"])
        self.assertEqual(out[0]["reasons"], ["rate"])

    def test_a_container_that_vanished_between_ticks_is_not_reported(self):
        out = self._evaluate(
            previous={"gone": 50_000},
            current={},
            running={},
        )
        self.assertEqual(out, [])

    def test_findings_are_ordered_worst_first(self):
        out = self._evaluate(
            previous={"mild": 0, "severe": 0},
            current={"mild": 40, "severe": 400},
            running={"mild": True, "severe": True},
        )
        self.assertEqual([f["container_id"] for f in out], ["severe", "mild"])


class FindingShapeTests(unittest.TestCase):
    """The finding must be self-describing: a count alone is not actionable."""

    def test_finding_carries_what_a_human_needs_to_act(self):
        finding = crashloop.make_finding(
            container_id="abc123",
            container_name="some-container",
            engine="podman",
            restart_count=131_377,
            restart_delta=260,
            elapsed_s=120.0,
            reasons=["rate", "absolute"],
        )
        self.assertEqual(finding["kind"], "crashloop")
        self.assertEqual(finding["container_id"], "abc123")
        self.assertEqual(finding["container_name"], "some-container")
        self.assertEqual(finding["engine"], "podman")
        self.assertEqual(finding["restart_count"], 131_377)
        self.assertEqual(finding["restart_delta"], 260)
        self.assertEqual(finding["reasons"], ["rate", "absolute"])

    def test_kind_distinguishes_it_from_a_cpu_finding(self):
        # The existing findings are process-shaped (host_pid, cmd, cpu_pct); a
        # crash-loop finding is container-shaped and has no process at all. A
        # consumer must be able to tell them apart without guessing from keys.
        finding = crashloop.make_finding(
            container_id="abc123",
            container_name="n",
            engine="podman",
            restart_count=1,
            restart_delta=None,
            elapsed_s=None,
            reasons=["absolute"],
        )
        self.assertEqual(finding["kind"], "crashloop")
        self.assertNotIn("host_pid", finding)
        self.assertNotIn("cpu_pct", finding)

    def test_rate_per_minute_is_derived_not_left_to_the_reader(self):
        finding = crashloop.make_finding(
            container_id="a",
            container_name="n",
            engine="podman",
            restart_count=500,
            restart_delta=260,
            elapsed_s=120.0,
            reasons=["rate"],
        )
        self.assertEqual(finding["restarts_per_min"], 130)

    def test_rate_per_minute_is_none_when_not_measurable(self):
        finding = crashloop.make_finding(
            container_id="a",
            container_name="n",
            engine="podman",
            restart_count=500,
            restart_delta=None,
            elapsed_s=None,
            reasons=["absolute"],
        )
        self.assertIsNone(finding["restarts_per_min"])


class ParseInspectTests(unittest.TestCase):
    """Parsing the engine's inspect output — previously untested."""

    def test_a_well_formed_line_is_parsed(self):
        counts, running, names = crashloop.parse_inspect_lines(
            "abc\t131377\ttrue\t/some-container\n"
        )
        self.assertEqual(counts, {"abc": 131377})
        self.assertEqual(running, {"abc": True})
        self.assertEqual(names, {"abc": "some-container"})

    def test_false_running_is_parsed_as_false_not_truthy_string(self):
        # The string "false" is truthy in Python. Getting this wrong would
        # re-introduce the permanent false alarm the running gate exists to stop.
        _, running, _ = crashloop.parse_inspect_lines("abc\t9\tfalse\t/x\n")
        self.assertIs(running["abc"], False)

    def test_a_malformed_line_is_skipped_not_guessed_at(self):
        counts, _, _ = crashloop.parse_inspect_lines("abc\t5\ttrue\t/x\ngarbage\n")
        self.assertEqual(counts, {"abc": 5})

    def test_a_non_numeric_count_is_dropped(self):
        counts, running, _ = crashloop.parse_inspect_lines("abc\t<none>\ttrue\t/x\n")
        self.assertEqual(counts, {})
        self.assertEqual(running, {})

    def test_a_name_with_no_leading_slash_survives(self):
        _, _, names = crashloop.parse_inspect_lines("abc\t1\ttrue\tplain\n")
        self.assertEqual(names["abc"], "plain")

    def test_empty_output_yields_empty_mappings(self):
        self.assertEqual(crashloop.parse_inspect_lines(""), ({}, {}, {}))


class EngineCoverageTests(unittest.TestCase):
    """An engine skipped without saying so reads as an engine found clean."""

    def test_coverage_names_what_was_checked_and_what_was_not(self):
        coverage = crashloop.engine_coverage(checked=["podman"], available=["podman", "docker"])
        self.assertEqual(coverage["checked"], ["podman"])
        self.assertEqual(coverage["not_checked"], ["docker"])

    def test_lxc_is_always_declared_unsupported_rather_than_omitted(self):
        # LXC exposes no restart counter, so it can never be checked. Leaving it
        # out entirely would let a reader assume it was covered.
        coverage = crashloop.engine_coverage(checked=["podman"], available=["podman"])
        self.assertIn("lxc", coverage["unsupported"])

    def test_an_engine_present_but_unsampled_is_reported_as_not_checked(self):
        coverage = crashloop.engine_coverage(checked=[], available=["podman", "docker"])
        self.assertEqual(sorted(coverage["not_checked"]), ["docker", "podman"])


class AllowlistTests(unittest.TestCase):
    """Suppression must be per-container, and must not happen by accident.

    The watchdog's existing `core.matches_allowlist` was written for
    process-shaped findings and matches `cmd` with fnmatch. A crash-loop finding
    has NO cmd, and `fnmatch("", "*")` is TRUE — so reusing it meant an entry
    carrying `cmd_pattern: "*"`, written to quieten a noisy container's CPU
    findings, would ALSO have silently muted every crash-loop alarm on the host.
    Muting the alarm that exists to prevent a desktop-killing loop, as a side
    effect of tuning an unrelated one, is the worst failure this file can have.
    """

    FINDING = {"kind": "crashloop", "container_name": "noisy", "restart_count": 5}

    def test_an_exact_name_suppresses(self):
        self.assertTrue(
            crashloop.matches_allowlist(self.FINDING, [{"container_name": "noisy"}])
        )

    def test_a_different_name_does_not(self):
        self.assertFalse(
            crashloop.matches_allowlist(self.FINDING, [{"container_name": "other"}])
        )

    def test_a_catch_all_cmd_pattern_does_not_mute_the_alarm(self):
        # THE REGRESSION. This entry is about processes, not containers.
        self.assertFalse(
            crashloop.matches_allowlist(self.FINDING, [{"cmd_pattern": "*"}])
        )

    def test_a_name_qualified_by_a_cmd_pattern_does_not_mute_it_either(self):
        # "allow THIS PROCESS in this container" is not "allow this container to
        # crash-loop". Only an unqualified name entry means the latter.
        self.assertFalse(
            crashloop.matches_allowlist(
                self.FINDING, [{"container_name": "noisy", "cmd_pattern": "*node*"}]
            )
        )

    def test_an_empty_entry_matches_nothing(self):
        self.assertFalse(crashloop.matches_allowlist(self.FINDING, [{}]))

    def test_an_empty_allowlist_matches_nothing(self):
        self.assertFalse(crashloop.matches_allowlist(self.FINDING, []))


class PreviousSampleTests(unittest.TestCase):
    """Reading the last tick's counts back out of report.json.

    The rate gate needs a previous sample, and the watchdog's own report is
    already written every tick and read by the CLI -- so it is the state store,
    and no second one is introduced.
    """

    def test_counts_and_timestamp_are_recovered(self):
        counts, generated_at = crashloop.previous_sample(
            {"generated_at": 1000, "restart_counts": {"a": 5, "b": 0}}
        )
        self.assertEqual(counts, {"a": 5, "b": 0})
        self.assertEqual(generated_at, 1000)

    def test_a_report_from_before_this_feature_yields_no_previous_counts(self):
        # Every report already on disk predates this field. It must read as "no
        # basis to measure a rate" rather than as "every container was at zero",
        # which would flag the whole host on the first tick after an upgrade.
        counts, generated_at = crashloop.previous_sample(
            {"generated_at": 1000, "findings": []}
        )
        self.assertEqual(counts, {})
        self.assertEqual(generated_at, 1000)

    def test_a_missing_report_is_not_an_error(self):
        counts, generated_at = crashloop.previous_sample({})
        self.assertEqual(counts, {})
        self.assertIsNone(generated_at)

    def test_a_corrupt_counts_block_is_discarded_not_trusted(self):
        counts, _ = crashloop.previous_sample(
            {"generated_at": 1, "restart_counts": "not-a-mapping"}
        )
        self.assertEqual(counts, {})

    def test_non_integer_counts_are_dropped_individually(self):
        counts, _ = crashloop.previous_sample(
            {"generated_at": 1, "restart_counts": {"good": 7, "bad": None}}
        )
        self.assertEqual(counts, {"good": 7})


class PreviousReportForRateTests(unittest.TestCase):
    """A corrupt cache must not stop the scan that would overwrite it."""

    def setUp(self):
        self._tmp = tempfile.mkdtemp()
        self._prev_runtime = os.environ.get("XDG_RUNTIME_DIR")
        os.environ["XDG_RUNTIME_DIR"] = self._tmp
        os.makedirs(os.path.join(self._tmp, "container-watch"), exist_ok=True)

    def tearDown(self):
        if self._prev_runtime is None:
            os.environ.pop("XDG_RUNTIME_DIR", None)
        else:
            os.environ["XDG_RUNTIME_DIR"] = self._prev_runtime
        shutil.rmtree(self._tmp, ignore_errors=True)

    def _write(self, text):
        with open(cli.report_path(), "w", encoding="utf-8") as fh:
            fh.write(text)

    def test_a_valid_report_is_returned(self):
        self._write('{"generated_at": 7, "restart_counts": {"a": 3}}')
        self.assertEqual(cli.previous_report_for_rate()["restart_counts"], {"a": 3})

    def test_a_truncated_report_does_not_raise(self):
        # A half-written file is exactly what a killed tick leaves behind. The
        # scan must still run and write a good one over it.
        self._write('{"generated_at": 7, "restart_c')
        self.assertEqual(cli.previous_report_for_rate(), {})

    def test_a_corrupt_report_leaves_the_rate_gate_inactive_not_wrong(self):
        self._write("this is not json")
        counts, generated_at = crashloop.previous_sample(cli.previous_report_for_rate())
        self.assertEqual(counts, {})
        self.assertIsNone(generated_at)

    def test_the_failure_is_announced_on_stderr(self):
        # Silent degradation would hide a report that is corrupt every tick.
        self._write("nope")
        err = io.StringIO()
        with contextlib.redirect_stderr(err):
            cli.previous_report_for_rate()
        self.assertIn("unreadable", err.getvalue())


class ElapsedTests(unittest.TestCase):
    """Elapsed time drives the scaled threshold, so a bad value is dangerous."""

    def test_elapsed_is_the_gap_between_reports(self):
        self.assertEqual(crashloop.elapsed_since(previous_at=1000, now=1120), 120.0)

    def test_no_previous_report_means_no_elapsed(self):
        self.assertIsNone(crashloop.elapsed_since(previous_at=None, now=1120))

    def test_a_clock_that_went_backwards_is_rejected(self):
        # Rather than yielding a negative elapsed, which would scale the
        # threshold to the clamp of 1 and flag any container that restarted once.
        self.assertIsNone(crashloop.elapsed_since(previous_at=2000, now=1000))


if __name__ == "__main__":
    unittest.main()
