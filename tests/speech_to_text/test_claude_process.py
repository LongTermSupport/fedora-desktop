"""_wsi-claude-process fails loudly, and runs as the token _wsi-claude-token names (Plans 00148, 00208).

Ctrl+Insert pasted raw transcripts for a whole session: claude answered "Not logged in"
(cc parks the desktop login while a named-token session runs), and the script printed
its input as if it were Claude's output and exited 0, so every caller reported success.

The real script is run from a temporary bin directory, beside a stub _wsi-claude-token
(which chooses the account; its own tests are src-go/internal/wsitoken's) and a stub
claude (which records the token it was given), with HOME pointing at a temporary tree.

Stdlib only. Run by scripts/test-wsi-stop-grace.bash.
"""

import os
import pathlib
import re
import shutil
import subprocess
import tempfile
import time
import unittest

# STT_TEST_BIN points at another copy of the scripts, e.g. an older revision, for a
# control run that must fail (as in stt_stubs.py)
SCRIPT = pathlib.Path(os.environ.get(
    "STT_TEST_BIN", pathlib.Path(__file__).resolve().parents[2] / "files/home/.local/bin")) / "_wsi-claude-process"
TOKEN = "sk-ant-oat01-" + "x" * 95

# Stands in for cc-claude, which checks the approval of what claude loads from its working
# folder (Plan 00266 Task A.7) and then becomes claude.
STUB_CLAUDE = """#!/bin/bash
# Records the token and folder it ran with, then answers as $STUB_CLAUDE_MODE says
printf '%s' "${CLAUDE_CODE_OAUTH_TOKEN:-}" > "$HOME/claude-saw-token"
printf '%s' "$PWD" > "$HOME/claude-saw-folder"
prompt=$(cat)
case "$STUB_CLAUDE_MODE" in
    echo-prompt) printf '%s\\n' "$prompt" ;;
    ok) echo "Rewritten by Claude." ;;
    logged-out) echo "Not logged in · Please run /login"; exit 1 ;;
    empty) ;;
    slow) sleep 10; echo "Too late." ;;
esac
"""


class ClaudeProcessTest(unittest.TestCase):

    def setUp(self):
        self.home = pathlib.Path(tempfile.mkdtemp())
        self.addCleanup(shutil.rmtree, self.home)
        self.bin = self.home / "bin"
        self.bin.mkdir()
        shutil.copy(SCRIPT, self.bin / "_wsi-claude-process")
        (self.bin / "_wsi-claude-process").chmod(0o755)
        # cc-claude is taken from its own folder (WSI_CC_CLAUDE_DIR, /var/local/claude-code on
        # a host), never from PATH, so a host's real one cannot stand in for this stub
        self.cc_dir = self.home / "claude-code"
        self.cc_dir.mkdir()
        (self.cc_dir / "cc-claude").write_text(STUB_CLAUDE)
        (self.cc_dir / "cc-claude").chmod(0o755)
        self.token_dir = self.home / ".claude-tokens/ccy/tokens"
        self.token_dir.mkdir(parents=True)
        prompts = self.home / ".config/speech-to-text"
        prompts.mkdir(parents=True)
        (prompts / "claude-prompt-corporate.txt").write_text("Rewrite: {TRANSCRIPTION}")
        (self.home / ".local/share/speech-to-text").mkdir(parents=True)

    def chooser(self, token_file="", fail="", seconds=0):
        """The stub _wsi-claude-token: takes `seconds`, then prints token_file, or fails
        saying `fail`."""
        stub = self.bin / "_wsi-claude-token"
        if fail:
            stub.write_text(f"#!/bin/bash\necho '_wsi-claude-token: {fail}' >&2\nexit 1\n")
        else:
            # No sleep at all for 0: the stub answers at once
            pause = f"sleep {seconds}\n" if seconds else ""
            stub.write_text(f"#!/bin/bash\n{pause}echo 'using the stub account' >&2\n"
                            f"printf '%s' '{token_file}'\n")
        stub.chmod(0o755)

    def recording_timeout(self):
        """A stub `timeout` ahead of the real one on PATH: it records the limit claude was
        given and runs claude with none, so a test of a 1 s limit judges the limit the
        script chose, and a loaded host's slow claude start cannot use it up. Returns the
        file the limit is written to."""
        stub = self.bin / "timeout"
        stub.write_text('#!/bin/bash\nprintf \'%s\' "$1" > "$HOME/claude-timeout"\nshift\nexec "$@"\n')
        stub.chmod(0o755)
        return self.home / "claude-timeout"

    def run_script(self, mode="ok", budget=None, args=()):
        env = {"HOME": str(self.home), "PATH": f"{self.bin}:/usr/bin:/bin",
               "STUB_CLAUDE_MODE": mode, "WSI_CC_CLAUDE_DIR": str(self.cc_dir)}
        if budget is not None:
            env["WSI_CLAUDE_TIMEOUT_SECONDS"] = str(budget)
        return subprocess.run([str(self.bin / "_wsi-claude-process"), *args, "raw words"],
                              capture_output=True, text=True, env=env, timeout=30, check=False)

    def saw_token(self):
        return (self.home / "claude-saw-token").read_text()

    def token_file(self):
        path = self.token_dir / "work.2099-01-01.token"
        path.write_text(TOKEN + "\n")
        return path

    def test_a_logged_out_claude_fails_with_its_reason_and_prints_nothing(self):
        self.chooser()
        result = self.run_script("logged-out")
        self.assertEqual(result.returncode, 1)
        self.assertEqual(result.stdout, "", "the raw text must never stand in for Claude's")
        self.assertIn("Not logged in", result.stderr)
        self.assertIn("as the desktop login", result.stderr)

    def test_no_claude_says_post_processing_needs_the_developer_install(self):
        """A consumer install (Plan 00228) has no claude and no ccy: the item says so plainly."""
        self.chooser()
        (self.cc_dir / "cc-claude").unlink()
        result = self.run_script()
        self.assertEqual((result.returncode, result.stdout), (1, ""))
        self.assertIn("only the developer install has", result.stderr)
        self.assertIn("plain dictation (Insert) works without it", result.stderr)

    def test_claude_starts_through_the_approval_check_in_the_prompt_folder(self):
        """Host claude starts only behind cc-claude's approval check (Plan 00266 Task A.7), and
        in the speech-to-text folder, so no checkout's hooks or CLAUDE.md files are loaded."""
        self.chooser()
        result = self.run_script()
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual((self.home / "claude-saw-folder").read_text(),
                         str(self.home / ".config/speech-to-text"))

    def test_an_empty_answer_fails(self):
        self.chooser()
        result = self.run_script("empty")
        self.assertEqual((result.returncode, result.stdout), (1, ""))
        self.assertIn("empty", result.stderr)

    def test_the_desktop_login_is_used_when_the_chooser_names_no_file(self):
        self.chooser()
        result = self.run_script()
        self.assertEqual((result.returncode, result.stdout.strip()), (0, "Rewritten by Claude."))
        self.assertEqual(self.saw_token(), "")

    def test_the_token_in_the_chosen_file_is_used(self):
        self.chooser(str(self.token_file()))
        result = self.run_script()
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(self.saw_token(), TOKEN)
        self.assertNotIn(TOKEN, result.stdout + result.stderr)

    def test_a_failed_run_names_the_token_it_ran_as(self):
        self.chooser(str(self.token_file()))
        result = self.run_script("logged-out")
        self.assertEqual(result.returncode, 1)
        self.assertIn("claude failed as the token 'work' (exit 1)", result.stderr)
        self.assertNotIn(TOKEN, result.stdout + result.stderr)

    def test_a_chooser_that_fails_stops_the_run_before_claude_with_its_reason(self):
        self.chooser(fail="no Claude token has allowance left: work: 5-hour 3%, 7-day 100%")
        result = self.run_script()
        self.assertEqual((result.returncode, result.stdout), (1, ""))
        self.assertEqual(result.stderr.strip(), "_wsi-claude-process: no Claude token has allowance "
                         "left: work: 5-hour 3%, 7-day 100%")
        self.assertFalse((self.home / "claude-saw-token").exists())

    def test_claude_gets_only_the_time_choosing_the_token_left(self):
        # The callers stop waiting at 180 s; the script's own limit (170 s) covers the
        # chooser too, so a slow usage read cannot push claude past the callers' limit and
        # turn the real reason into the caller's generic timeout.
        # The reason names the budget claude was given: 6 s undeducted, 4 s after a chooser
        # that took 2 s, less on a loaded machine, which has 3 s before the chooser uses up
        # the run (test-wall-clock-ceiling-under-a-second in CLAUDE/QA.md).
        self.chooser(seconds=2)
        result = self.run_script("slow", budget=6)
        self.assertEqual((result.returncode, result.stdout), (1, ""))
        self.assertRegex(result.stderr, r"claude failed as the desktop login \(exit 124\): "
                         r"no answer within [1-4] s of the 6 s this run has")

    def test_a_limit_outside_1_to_170_seconds_is_refused_before_anything_runs(self):
        # The callers pass the session environment through: a limit above 170 s would let
        # claude run past their own 180 s, and 0 or below would fail for a wrong reason.
        self.chooser()
        for value in ("abc", "0", "-5", "171", "999999", "", "1.5", "07x"):
            with self.subTest(value=value):
                result = self.run_script(budget=value)
                self.assertEqual((result.returncode, result.stdout), (1, ""))
                self.assertEqual(result.stderr.strip(), "_wsi-claude-process: WSI_CLAUDE_TIMEOUT_SECONDS "
                                 f"must be a whole number of seconds from 1 to 170, not '{value}'")
                self.assertFalse((self.home / "claude-saw-token").exists())

    def test_the_prompt_carries_the_transcription_and_any_tweak_on_a_line_of_its_own(self):
        self.chooser()
        (self.home / ".config/speech-to-text/claude-prompt-corporate.txt").write_text(
            "Rewrite: {TRANSCRIPTION}{TWEAK}")
        result = self.run_script("echo-prompt", args=("--tweak", "be brief"))
        self.assertEqual(result.stdout.strip(), "Rewrite: raw words\nAdditional instruction: be brief")
        result = self.run_script("echo-prompt")
        self.assertEqual(result.stdout.strip(), "Rewrite: raw words")

    SLOW_RUN_TRIES = 5

    def run_within_a_second(self, budget, before_each=lambda: None):
        """run_script, judged against the wall clock: only a run that took under a second
        of real time is returned, so a refusal of a 1 s limit in under a second (the
        script miscounted) fails the caller's assertions. A run the host stalled for a
        second or more is correctly refused at 1 s, and correctly given a second less at
        170 s, so it proves nothing either way and is tried again, up to SLOW_RUN_TRIES
        times. The script normally takes 20-150 ms; stalls of 1-8 s were seen at load 85-100.
        """
        for _ in range(self.SLOW_RUN_TRIES):
            before_each()
            started = time.monotonic()
            result = self.run_script(budget=budget)
            if time.monotonic() - started < 1.0:
                return result
        self.fail(f"every one of {self.SLOW_RUN_TRIES} runs took a second or more, so the limit "
                  "could not be judged: the host stalled them, or the script itself has become "
                  f"slow (exit {result.returncode}: {result.stderr})")

    def test_a_limit_inside_1_to_170_seconds_is_used(self):
        # claude is given the whole limit (the chooser answers at once) through the stub
        # timeout, so only the script's own work before claude runs against the 1 s
        self.chooser()
        limit = self.recording_timeout()
        for value in ("1", "170"):
            with self.subTest(value=value):
                result = self.run_within_a_second(value)
                self.assertEqual((result.returncode, result.stdout.strip()), (0, "Rewritten by Claude."),
                                 result.stderr)
                self.assertEqual(limit.read_text(), value, "claude was not given the whole limit")

    def test_a_run_that_crosses_a_second_of_the_clock_keeps_a_1_s_limit(self):
        # The run starts 0.01 s before the clock's next whole second, so it crosses it about
        # 0.01 s in, before the 0.03 s chooser has answered. bash's SECONDS, which counts
        # whole seconds of the clock, called that 1 s, left claude nothing and failed the
        # 1 s limit test_a_limit_inside_1_to_170_seconds_is_used accepts, at random, and
        # more often the longer a loaded host made the run.
        self.chooser(seconds=0.03)
        limit = self.recording_timeout()
        result = self.run_within_a_second(
            1, before_each=lambda: time.sleep((0.99 - time.time() % 1) % 1))
        self.assertEqual((result.returncode, result.stdout.strip()), (0, "Rewritten by Claude."),
                         result.stderr)
        self.assertEqual(limit.read_text(), "1", "claude was not given the whole limit")

    def test_a_chooser_that_used_up_the_limit_leaves_claude_unrun(self):
        self.chooser(seconds=3)
        result = self.run_script(budget=2)
        self.assertEqual((result.returncode, result.stdout), (1, ""))
        # No upper bound on the time taken: a stalled or loaded machine stretches the 3 s
        # chooser, and only "at least the 3 s it slept" is a fact of the code.
        took = re.search(r"choosing the token took (\d+) s of the 2 s this run has; "
                         r"claude was not run", result.stderr)
        self.assertIsNotNone(took, result.stderr)
        self.assertGreaterEqual(int(took.group(1)), 3, result.stderr)
        self.assertFalse((self.home / "claude-saw-token").exists())


if __name__ == "__main__":
    unittest.main()
