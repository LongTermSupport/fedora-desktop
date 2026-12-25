"""Tests for helpers.self_update.affected_plays — which plays a set of changed paths touches.

A play's own file is not all it deploys: a change to the ccy lib or launcher changes what
`play-claude-yolo.yml` puts on the host (Plan 00137 research §2). This maps changed paths
to the plays that deploy them, then splits the result by the unattended allowlist (D2).

A reference the mapper cannot follow is REPORTED, never dropped: a missed dependency is a
play that silently never re-runs, which is exactly the defect this plan exists to remove.
"""

from __future__ import annotations

import io
import json
import os
import subprocess
import sys
import tempfile
import textwrap
import unittest
from unittest import mock

sys.path.insert(0, os.path.join(os.path.dirname(__file__), "..", "..", ".."))

from helpers.self_update import affected_plays as ap
from tests.helpers.git_pair import GitPair

REPO_ROOT = os.path.abspath(os.path.join(os.path.dirname(__file__), "..", "..", ".."))
CLAUDE_PLAY = "playbooks/imports/play-claude-yolo.yml"
ROOT = "{{ root_dir }}"
CONFIG_ROOT = "{{ lookup('ansible.builtin.config', 'CONFIG_FILE') | dirname }}"
FREEZE_PLAYS = (
    "playbooks/imports/optional/common/play-podfreeze.yml",
    "playbooks/imports/optional/common/play-lxcfreeze.yml",
)
KIT_UI = "src-go/vendor/github.com/LongTermSupport/lts-agentic-go-kit/ui"
CCY_RELEASE_PIN = "files/usr/local/share/ccy/ccy-release.pin"
TEAMCHAT_RELEASE_PIN = "files/usr/local/share/teamchat/teamchat-release.pin"


def _go_list_deps(module: str, command: str) -> list[str]:
    """The repo-relative directories of every package of the checkout the command at the
    repo-relative `command` (`<module>/cmd/<name>`) builds from, as the Go toolchain lists them
    (vendored ones included; a module without a vendor tree builds from the module cache,
    which is not the checkout), with the build's GOFLAGS."""
    vendored = os.path.isdir(os.path.join(REPO_ROOT, module, "vendor"))
    env = {**os.environ, "GOTOOLCHAIN": "local", "GOFLAGS": "-mod=vendor" if vendored else ""}
    result = subprocess.run(
        ["go", "list", "-deps", "-f", "{{if not .Standard}}{{.Dir}}{{end}}", "./" + command[len(module) + 1:]],
        cwd=os.path.join(REPO_ROOT, module),
        env=env,
        capture_output=True,
        text=True,
        check=True,
    )
    module_root = os.path.join(REPO_ROOT, module) + os.sep
    return [os.path.relpath(line, REPO_ROOT) for line in result.stdout.splitlines() if line.startswith(module_root)]


def _write(root: str, rel: str, text: str) -> None:
    path = os.path.join(root, rel)
    os.makedirs(os.path.dirname(path), exist_ok=True)
    with open(path, "w", encoding="utf-8") as handle:
        handle.write(textwrap.dedent(text))


def _isolated_git_env() -> dict[str, str]:
    """The environment helpers/CLAUDE.md requires of a test that runs git."""
    env = {key: value for key, value in os.environ.items()
           if key not in ("GIT_CONFIG_COUNT", "GIT_CONFIG_PARAMETERS")}
    env.update(GIT_CONFIG_GLOBAL=os.devnull, GIT_CONFIG_NOSYSTEM="1")
    return env


class Fixture:
    """A throwaway checkout shaped like this one: playbooks/imports/, files/, tasks/, helpers/.
    It is a git checkout with nothing committed: the mapper lists a directory through git
    (`checkout_files`), and an untracked file that is not ignored is checkout content."""

    def __init__(self) -> None:
        self._tmp = tempfile.TemporaryDirectory()
        self.root = self._tmp.name
        subprocess.run(["git", "-C", self.root, "init", "-q"], check=True, capture_output=True, env=_isolated_git_env())

    def play(self, rel: str, body: str) -> str:
        _write(self.root, rel, body)
        return rel

    def file(self, rel: str, text: str = "x\n") -> str:
        _write(self.root, rel, text)
        return rel

    def allow(self, plays: list[str]) -> None:
        _write(self.root, ap.ALLOWLIST_PATH, json.dumps(plays))

    def close(self) -> None:
        self._tmp.cleanup()


class FixtureCase(unittest.TestCase):
    def setUp(self) -> None:
        self.fx = Fixture()
        self.addCleanup(self.fx.close)


class TestInputs(FixtureCase):
    def test_a_literal_root_dir_path_is_an_exact_input(self) -> None:
        self.fx.file("files/bin/tool")
        play = self.fx.play("playbooks/imports/play-a.yml", f"""
            - hosts: desktop
              tasks:
                - ansible.builtin.copy:
                    src: "{ROOT}/files/bin/tool"
        """)
        inputs = ap.play_inputs(self.fx.root, play)
        self.assertIn("files/bin/tool", inputs.exact)
        self.assertEqual(inputs.unresolved, [])

    def test_the_config_file_lookup_is_the_same_root(self) -> None:
        self.fx.file("vars/list.yml")
        play = self.fx.play("playbooks/imports/play-a.yml", f"""
            - hosts: desktop
              vars_files:
                - "{CONFIG_ROOT}/vars/list.yml"
        """)
        self.assertIn("vars/list.yml", ap.play_inputs(self.fx.root, play).exact)

    def test_a_directory_input_covers_everything_under_it(self) -> None:
        self.fx.file("files/plugins/one.json")
        play = self.fx.play("playbooks/imports/play-a.yml", f"""
            - hosts: desktop
              tasks:
                - ansible.builtin.copy:
                    src: "{ROOT}/files/plugins/"
        """)
        self.assertTrue(ap.affects(ap.play_inputs(self.fx.root, play), "files/plugins/new/two.json"))

    def test_an_existing_directory_without_a_slash_is_still_a_directory(self) -> None:
        self.fx.file("extensions/ext@x/extension.js")
        play = self.fx.play("playbooks/imports/play-a.yml", f"""
            - hosts: desktop
              vars:
                extension_src: "{ROOT}/extensions/ext@x"
        """)
        self.assertTrue(ap.affects(ap.play_inputs(self.fx.root, play), "extensions/ext@x/extension.js"))

    def test_a_templated_tail_maps_to_its_literal_prefix(self) -> None:
        """Conservative: every file under the prefix counts, because the loop that fills
        the template in is not something a regex can evaluate."""
        self.fx.file("files/home/.local/bin/tool")
        play = self.fx.play("playbooks/imports/play-a.yml", f"""
            - hosts: desktop
              tasks:
                - ansible.builtin.copy:
                    src: "{ROOT}/files/home/.local/bin/{{{{ item }}}}"
        """)
        inputs = ap.play_inputs(self.fx.root, play)
        self.assertTrue(ap.affects(inputs, "files/home/.local/bin/anything"))
        self.assertFalse(ap.affects(inputs, "files/home/.local/share/other"))

    def test_a_full_line_comment_is_not_an_input(self) -> None:
        play = self.fx.play("playbooks/imports/play-a.yml", f"""
            - hosts: desktop
              # formerly deployed {ROOT}/files/old-thing
              tasks: []
        """)
        self.assertNotIn("files/old-thing", ap.play_inputs(self.fx.root, play).exact)

    def test_included_task_files_are_followed_transitively(self) -> None:
        self.fx.file("files/lib/shared-lib.bash")
        self.fx.file("tasks/deploy-shared-lib.yml", f"""
            - ansible.builtin.copy:
                src: "{ROOT}/files/lib/shared-lib.bash"
        """)
        play = self.fx.play("playbooks/imports/play-a.yml", f"""
            - hosts: desktop
              tasks:
                - ansible.builtin.include_tasks: "{ROOT}/tasks/deploy-shared-lib.yml"
        """)
        inputs = ap.play_inputs(self.fx.root, play)
        self.assertIn("tasks/deploy-shared-lib.yml", inputs.exact)
        self.assertIn("files/lib/shared-lib.bash", inputs.exact)

    def test_import_playbook_is_relative_to_the_importing_file(self) -> None:
        self.fx.file("files/x")
        self.fx.play("playbooks/imports/play-b.yml", f"""
            - hosts: desktop
              tasks:
                - ansible.builtin.copy:
                    src: "{ROOT}/files/x"
        """)
        play = self.fx.play("playbooks/imports/play-a.yml", """
            - import_playbook: play-b.yml
        """)
        inputs = ap.play_inputs(self.fx.root, play)
        self.assertIn("playbooks/imports/play-b.yml", inputs.exact)
        self.assertIn("files/x", inputs.exact)

    def test_a_helper_module_brings_itself_and_what_it_imports(self) -> None:
        self.fx.file("helpers/alpha/cli.py", "from helpers.beta import core\n")
        self.fx.file("helpers/beta/core.py", "X = 1\n")
        play = self.fx.play("playbooks/imports/play-a.yml", """
            - hosts: desktop
              tasks:
                - ansible.builtin.command:
                    argv:
                      - python3
                      - -m
                      - helpers.alpha.cli
        """)
        inputs = ap.play_inputs(self.fx.root, play)
        self.assertTrue(ap.affects(inputs, "helpers/alpha/cli.py"))
        self.assertTrue(ap.affects(inputs, "helpers/beta/core.py"))

    def test_a_lookup_plugin_of_the_checkout_brings_itself_and_what_it_runs(self) -> None:
        """Ansible runs the plugin while it templates the play: a change to it, to the helper it
        imports or to the data that helper reads changes what the play deploys (Plan 00299)."""
        self.fx.file("lookup_plugins/release_of.py", "def run():\n    from helpers.rel import reader\n")
        self.fx.file("helpers/rel/reader.py", 'RANGES = "vars/ranges.yml"\n')
        self.fx.file("vars/ranges.yml")
        for call in ("lookup('release_of', 'x')", 'query("release_of", "x")', "q( 'release_of' )"):
            with self.subTest(call=call):
                play = self.fx.play("playbooks/imports/play-a.yml", f"""
                    - hosts: desktop
                      vars:
                        release: >-
                          {{{{ {call} }}}}
                """)
                inputs = ap.play_inputs(self.fx.root, play)
                for path in ("lookup_plugins/release_of.py", "helpers/rel/reader.py", "vars/ranges.yml"):
                    self.assertTrue(ap.affects(inputs, path), path)

    def test_a_with_loop_runs_the_lookup_it_names(self) -> None:
        self.fx.file("lookup_plugins/release_of.py", "X = 1\n")
        play = self.fx.play("playbooks/imports/play-a.yml", """
            - hosts: desktop
              tasks:
                - ansible.builtin.debug:
                  with_release_of: [x]
        """)
        self.assertTrue(ap.affects(ap.play_inputs(self.fx.root, play), "lookup_plugins/release_of.py"))

    def test_a_lookup_name_may_hold_a_digit_or_a_capital(self) -> None:
        self.fx.file("lookup_plugins/Pin_v2.py", "X = 1\n")
        for text in ("vars: {x: \"{{ lookup('Pin_v2') }}\"}", "tasks: [{debug: }]\n  with_Pin_v2: [x]"):
            with self.subTest(text=text):
                play = self.fx.play("playbooks/imports/play-a.yml", f"- hosts: desktop\n  {text}\n")
                self.assertTrue(ap.affects(ap.play_inputs(self.fx.root, play), "lookup_plugins/Pin_v2.py"))

    def test_a_lookup_ansible_ships_is_no_input(self) -> None:
        self.fx.file("lookup_plugins/other.py", "X = 1\n")
        play = self.fx.play("playbooks/imports/play-a.yml", """
            - hosts: desktop
              vars:
                shown: "{{ lookup('env', 'DISPLAY') }}"
        """)
        inputs = ap.play_inputs(self.fx.root, play)
        self.assertFalse(ap.affects(inputs, "lookup_plugins/other.py"))
        self.assertEqual(inputs.unresolved, [])

    def test_a_sibling_module_the_run_module_never_imports_is_not_an_input(self) -> None:
        """Plan 00141: play-gnome-shell-extensions runs helpers.gnome.apply_enabled_extensions,
        and was judged stale when the play ledger changed, because a QA module beside it,
        check_panel_contract.py, imports the ledger. Nothing the play runs imports either."""
        self.fx.file("helpers/gnome/apply.py", "from helpers.gnome import bus\n")
        self.fx.file("helpers/gnome/bus.py", "X = 1\n")
        self.fx.file("helpers/gnome/contract.py", "from helpers.ledger import store\n")
        self.fx.file("helpers/ledger/store.py", "X = 1\n")
        play = self.fx.play("playbooks/imports/play-a.yml", """
            - hosts: desktop
              tasks:
                - ansible.builtin.command:
                    argv: [python3, -m, helpers.gnome.apply]
        """)
        inputs = ap.play_inputs(self.fx.root, play)
        self.assertTrue(ap.affects(inputs, "helpers/gnome/apply.py"))
        self.assertTrue(ap.affects(inputs, "helpers/gnome/bus.py"))
        self.assertFalse(ap.affects(inputs, "helpers/gnome/contract.py"))
        self.assertFalse(ap.affects(inputs, "helpers/ledger/store.py"))

    def test_imports_anywhere_relative_ones_and_child_runs_are_followed(self) -> None:
        """A function-level import runs when the function does, and a module a helper starts
        as a child (`[sys.executable, "-m", "helpers.x.y"]`) runs too. A name in a docstring
        does not run."""
        self.fx.file("helpers/tool/cli.py", '''
            """Mentions helpers.tool.prose only."""
            import sys


            def main():
                from . import near
                from helpers.other import (
                    far,
                )
                return [sys.executable, "-m", "helpers.tool.child"]
        ''')
        for name in ("near", "child", "prose"):
            self.fx.file(f"helpers/tool/{name}.py", "X = 1\n")
        self.fx.file("helpers/other/far.py", "X = 1\n")
        play = self.fx.play("playbooks/imports/play-a.yml", "- command: python3 -m helpers.tool.cli\n")
        inputs = ap.play_inputs(self.fx.root, play)
        for rel in ("helpers/tool/near.py", "helpers/tool/child.py", "helpers/other/far.py"):
            self.assertTrue(ap.affects(inputs, rel), rel)
        self.assertFalse(ap.affects(inputs, "helpers/tool/prose.py"))

    def test_a_copied_helper_file_brings_its_imports_and_not_its_package(self) -> None:
        self.fx.file("helpers/rec/recovery.py", "from helpers.rec import core\n")
        self.fx.file("helpers/rec/core.py", "X = 1\n")
        self.fx.file("helpers/rec/unrelated.py", "X = 1\n")
        play = self.fx.play("playbooks/imports/play-a.yml", f"""
            - ansible.builtin.copy:
                src: "{ROOT}/helpers/rec/recovery.py"
        """)
        inputs = ap.play_inputs(self.fx.root, play)
        self.assertTrue(ap.affects(inputs, "helpers/rec/core.py"))
        self.assertFalse(ap.affects(inputs, "helpers/rec/unrelated.py"))

    def test_a_copied_helper_directory_is_an_input_whole(self) -> None:
        self.fx.file("helpers/rec/one.py", "from helpers.dep import x\n")
        self.fx.file("helpers/dep/x.py", "X = 1\n")
        play = self.fx.play("playbooks/imports/play-a.yml", f"""
            - ansible.builtin.copy:
                src: "{ROOT}/helpers/rec/"
        """)
        inputs = ap.play_inputs(self.fx.root, play)
        self.assertTrue(ap.affects(inputs, "helpers/rec/later.json"))
        self.assertTrue(ap.affects(inputs, "helpers/dep/x.py"))

    def test_a_data_file_a_run_module_reads_beside_itself_is_an_input(self) -> None:
        """Modules, not packages, are inputs, so what a module reads inside its own package
        is counted as a read."""
        self.fx.file("helpers/tool/data.json", "{}\n")
        self.fx.file("helpers/tool/other.json", "{}\n")
        self.fx.file("helpers/tool/cli.py", """
            import os

            DATA = os.path.join(os.path.dirname(os.path.realpath(__file__)), "data.json")
        """)
        play = self.fx.play("playbooks/imports/play-a.yml", "- command: python3 -m helpers.tool.cli\n")
        inputs = ap.play_inputs(self.fx.root, play)
        self.assertTrue(ap.affects(inputs, "helpers/tool/data.json"))
        self.assertFalse(ap.affects(inputs, "helpers/tool/other.json"))

    def test_a_dotted_word_that_is_not_a_helper_package_is_ignored(self) -> None:
        play = self.fx.play("playbooks/imports/play-a.yml", """
            - hosts: desktop
              # see helpers.yml and helpers.bash
              tasks:
                - ansible.builtin.debug:
                    msg: "helpers.github is not a package"
        """)
        self.assertEqual(ap.play_inputs(self.fx.root, play).prefixes, set())

    def test_the_play_file_itself_is_an_input(self) -> None:
        play = self.fx.play("playbooks/imports/play-a.yml", "- hosts: desktop\n")
        self.assertTrue(ap.affects(ap.play_inputs(self.fx.root, play), play))


class TestDestinations(FixtureCase):
    """Where a play puts files on the host (issue #323): the `dest:` of every copy and
    template task in the play and the task files it walks, as written, for
    `changed_plays` to look for on a host where the play has no ledger record."""

    def test_copy_and_template_dests_are_kept_as_written_in_walk_order(self) -> None:
        self.fx.file("files/bin/tool")
        self.fx.file("tasks/more.yml", """
            - name: Config
              ansible.builtin.template:
                src: tool.conf.j2
                dest: "/home/{{ user_login }}/.config/tool.conf"
        """)
        play = self.fx.play("playbooks/imports/play-a.yml", f"""
            - hosts: desktop
              tasks:
                - ansible.builtin.copy:
                    src: "{ROOT}/files/bin/tool"
                    dest: /usr/local/bin/tool
                - ansible.builtin.include_tasks: "{ROOT}/tasks/more.yml"
        """)
        self.assertEqual(ap.play_inputs(self.fx.root, play).dests,
                         ["/usr/local/bin/tool", "/home/{{ user_login }}/.config/tool.conf"])

    def test_a_dest_of_any_other_module_is_not_kept(self) -> None:
        play = self.fx.play("playbooks/imports/play-a.yml", """
            - hosts: desktop
              tasks:
                - ansible.builtin.lineinfile:
                    dest: /etc/hosts
                    line: "x"
                - ansible.builtin.get_url:
                    url: https://example.com/tool
                    dest: /usr/local/bin
                - ansible.builtin.git:
                    repo: https://example.com/repo.git
                    dest: /opt/repo
        """)
        self.assertEqual(ap.play_inputs(self.fx.root, play).dests, [])


class TestLoopedReferences(FixtureCase):
    """A templated tail the play text fills in with literals names those paths, not the
    directory above them (Plan 00229, Task 1.5): a loop of names over files/home/.local/bin/
    deploys those names, and a change to any other script there is not this play's."""

    def _inputs(self, tasks: str, *, vars_block: str = "") -> ap.Inputs:
        play = self.fx.play("playbooks/imports/play-a.yml",
                            "- hosts: desktop\n" + vars_block + "  tasks:\n" + tasks)
        return ap.play_inputs(self.fx.root, play)

    def test_a_loop_of_literal_names_is_those_files(self) -> None:
        inputs = self._inputs(f"""\
    - name: Deploy the scripts
      ansible.builtin.copy:
        src: "{ROOT}/files/home/.local/bin/{{{{ item }}}}"
        dest: /home/u/.local/bin/{{{{ item }}}}
      loop:
        - lan-scan
        - qnap-finder
""")
        self.assertEqual(inputs.unresolved, [])
        self.assertTrue(ap.affects(inputs, "files/home/.local/bin/lan-scan"))
        self.assertTrue(ap.affects(inputs, "files/home/.local/bin/qnap-finder"))
        self.assertFalse(ap.affects(inputs, "files/home/.local/bin/wsi-stream"))

    def test_with_items_and_a_literal_suffix_are_read(self) -> None:
        inputs = self._inputs(f"""\
    - ansible.builtin.template:
        src: "{ROOT}/files/units/{{{{ item }}}}.j2"
        dest: /home/u/.config/systemd/user/{{{{ item }}}}
      with_items:
        - "one.service"
""")
        self.assertTrue(ap.affects(inputs, "files/units/one.service.j2"))
        self.assertFalse(ap.affects(inputs, "files/units/two.service.j2"))

    def test_a_loop_over_a_list_variable_of_literals_is_those_files(self) -> None:
        inputs = self._inputs(f"""\
    - ansible.builtin.stat:
        path: "{ROOT}/files/{{{{ item }}}}"
      loop: "{{{{ swap_paths }}}}"
""", vars_block="""\
  vars:
    swap_paths:
      - usr/local/share/bus/server.pin
      - etc/systemd/system/bus@.service
""")
        self.assertEqual(inputs.unresolved, [])
        self.assertTrue(ap.affects(inputs, "files/usr/local/share/bus/server.pin"))
        self.assertTrue(ap.affects(inputs, "files/etc/systemd/system/bus@.service"))
        self.assertFalse(ap.affects(inputs, "files/home/.local/bin/wsi-stream"))

    def test_an_attribute_of_a_nested_list_variable_in_a_vars_file_is_read(self) -> None:
        self.fx.file("extensions/one@fedora-desktop/extension.js")
        self.fx.file("extensions/two@fedora-desktop/metadata.json")
        self.fx.file("vars/extensions.yml", """\
            extensions:
              system:
                - uuid: from-a-package@example.com
              custom:
                - name: One
                  uuid: one@fedora-desktop
                - name: Two
                  uuid: two@fedora-desktop
        """)
        inputs = self._inputs(f"""\
    - ansible.builtin.copy:
        src: "{ROOT}/extensions/{{{{ item.uuid }}}}/"
        dest: /home/u/.local/share/gnome-shell/extensions/{{{{ item.uuid }}}}/
      loop: "{{{{ extensions.custom }}}}"
      loop_control:
        label: "{{{{ item.uuid }}}}"
""", vars_block=f"""\
  vars_files:
    - "{ROOT}/vars/extensions.yml"
""")
        self.assertTrue(ap.affects(inputs, "extensions/one@fedora-desktop/extension.js"))
        self.assertTrue(ap.affects(inputs, "extensions/two@fedora-desktop/metadata.json"))
        self.assertFalse(ap.affects(inputs, "extensions/from-a-package@example.com/x.js"))
        self.assertFalse(ap.affects(inputs, "extensions/speech-to-text@fedora-desktop/x.js"))

    def test_a_scalar_variable_the_play_sets_is_its_value(self) -> None:
        self.fx.file("extensions/ext@x/extension.js")
        inputs = self._inputs("""\
    - ansible.builtin.debug:
        msg: "{{ extension_src }}"
""", vars_block=f"""\
  vars:
    extension_name: ext@x
    extension_src: "{ROOT}/extensions/{{{{ extension_name }}}}"
""")
        self.assertTrue(ap.affects(inputs, "extensions/ext@x/extension.js"))
        self.assertFalse(ap.affects(inputs, "extensions/other@x/extension.js"))

    def test_a_loop_it_cannot_read_keeps_the_directory(self) -> None:
        """No input is lost: a loop built by a filter is not evaluated, so the prefix stays."""
        self.fx.file("files/lab/old.bash")
        inputs = self._inputs(f"""\
    - ansible.builtin.copy:
        src: "{ROOT}/files/lab/{{{{ item }}}}"
        dest: /home/u/lab/{{{{ item }}}}
      loop: >-
        {{{{ lookup('ansible.builtin.fileglob', root_dir ~ '/files/lab/*.bash', wantlist=true)
           | map('basename') }}}}
""")
        self.assertTrue(ap.affects(inputs, "files/lab/new.bash"))

    def test_a_list_item_that_is_not_a_literal_keeps_the_directory(self) -> None:
        self.fx.file("files/bin/fixed")
        inputs = self._inputs(f"""\
    - ansible.builtin.copy:
        src: "{ROOT}/files/bin/{{{{ item }}}}"
        dest: /home/u/bin/{{{{ item }}}}
      loop:
        - fixed
        - "{{{{ chosen_tool }}}}"
""")
        self.assertTrue(ap.affects(inputs, "files/bin/anything"))

    def test_a_scalar_variable_no_walked_file_sets_keeps_the_directory(self) -> None:
        self.fx.file("extensions/one@x/extension.js")
        inputs = self._inputs(f"""\
    - ansible.builtin.copy:
        src: "{ROOT}/extensions/{{{{ from_the_inventory }}}}/"
        dest: /home/u/x/
""")
        self.assertTrue(ap.affects(inputs, "extensions/anything/extension.js"))

    def test_a_renamed_loop_variable_keeps_the_directory(self) -> None:
        self.fx.file("files/bin/one")
        inputs = self._inputs(f"""\
    - ansible.builtin.copy:
        src: "{ROOT}/files/bin/{{{{ item }}}}"
        dest: /home/u/bin/
      loop:
        - one
      loop_control:
        loop_var: tool
""")
        self.assertTrue(ap.affects(inputs, "files/bin/anything"))


class TestUnresolved(FixtureCase):
    def _unresolved(self, body: str) -> list[str]:
        play = self.fx.play("playbooks/imports/play-a.yml", body)
        return ap.play_inputs(self.fx.root, play).unresolved

    def test_a_src_from_an_unknown_variable_is_reported(self) -> None:
        found = self._unresolved("""
            - hosts: desktop
              tasks:
                - ansible.builtin.copy:
                    src: "{{ mystery }}/thing"
        """)
        self.assertEqual(len(found), 1)
        self.assertIn("{{ mystery }}/thing", found[0])

    def test_a_src_from_a_root_dir_variable_is_not_reported(self) -> None:
        self.assertEqual(self._unresolved(f"""
            - hosts: desktop
              vars:
                extension_src: "{ROOT}/extensions/ext"
              tasks:
                - ansible.builtin.copy:
                    src: "{{{{ extension_src }}}}/{{{{ item }}}}"
        """), [])

    def test_a_src_from_a_url_variable_is_not_reported(self) -> None:
        self.assertEqual(self._unresolved("""
            - hosts: desktop
              vars:
                toolUrl: "https://example.com/{{ version }}/tool.tar.gz"
              tasks:
                - ansible.builtin.unarchive:
                    src: "{{ toolUrl }}"
        """), [])

    def test_host_paths_urls_loop_items_and_registered_results_are_not_reported(self) -> None:
        self.assertEqual(self._unresolved("""
            - hosts: desktop
              tasks:
                - ansible.builtin.tempfile:
                    state: directory
                  register: download_dir
                - ansible.builtin.copy:
                    src: /usr/local/bin/thing
                    remote_src: true
                - ansible.builtin.copy:
                    src: "/home/{{ user_login }}/.bashrc"
                - ansible.builtin.unarchive:
                    src: "https://example.com/{{ version }}.tar.xz"
                - ansible.builtin.copy:
                    src: "{{ item }}"
                - ansible.builtin.copy:
                    src: "{{ item.src }}"
                - ansible.builtin.copy:
                    src: "{{ download_dir.path }}/x.tar.gz"
        """), [])

    def test_a_src_the_managed_host_reads_is_not_reported(self) -> None:
        """slurp and fetch read `src` on the managed host, and so does a copy or unarchive with
        `remote_src`: it never names a checkout file, whatever variable builds it (#315)."""
        self.assertEqual(self._unresolved("""
            - hosts: desktop
              tasks:
                - name: Read a CA
                  become: true
                  ansible.builtin.slurp:
                    src: "{{ ca_files[item.key] }}"
                  loop: "{{ teams }}"
                - ansible.builtin.fetch:
                    src: "{{ remote_log }}"
                    dest: /tmp/x
                - slurp:
                    src: "{{ other_file }}"
                - name: Copy on the host
                  ansible.builtin.copy:
                    src: "{{ staged_file }}"
                    dest: /etc/x
                    remote_src: true
                - ansible.builtin.unarchive:
                    remote_src: yes
                    src: "{{ downloaded }}"
                    dest: /opt/x
        """), [])

    def test_a_link_target_is_not_reported(self) -> None:
        """The file module's `src` is the path a link points at, on the managed host: it never
        names a checkout file, whatever variable builds it."""
        self.assertEqual(self._unresolved("""
            - hosts: desktop
              tasks:
                - name: Link a program
                  ansible.builtin.file:
                    src: "{{ lib_dir }}/program-{{ digest }}"
                    dest: /usr/local/bin/program
                    state: link
                - file:
                    src: "{{ digest }}"
                    dest: /opt/x/current
                    state: link
        """), [])

    def test_a_src_beside_a_remote_src_false_is_still_reported(self) -> None:
        found = self._unresolved("""
            - hosts: desktop
              tasks:
                - ansible.builtin.copy:
                    src: "{{ mystery }}"
                    dest: /etc/x
                    remote_src: false
        """)
        self.assertEqual(len(found), 1)

    def test_a_rooted_slurp_src_is_still_an_input(self) -> None:
        self.fx.file("files/ca.pem")
        play = self.fx.play("playbooks/imports/play-a.yml", f"""
            - hosts: desktop
              tasks:
                - ansible.builtin.slurp:
                    src: "{ROOT}/files/ca.pem"
        """)
        inputs = ap.play_inputs(self.fx.root, play)
        self.assertIn("files/ca.pem", inputs.exact)
        self.assertEqual(inputs.unresolved, [])

    def test_a_relative_src_that_does_not_exist_is_reported(self) -> None:
        self.assertEqual(len(self._unresolved("""
            - hosts: desktop
              tasks:
                - ansible.builtin.copy:
                    src: somewhere/missing.conf
        """)), 1)

    def test_an_unresolved_reference_in_an_included_file_names_that_file(self) -> None:
        self.fx.file("tasks/inc.yml", """
            - ansible.builtin.copy:
                src: "{{ mystery }}"
        """)
        found = self._unresolved(f"""
            - hosts: desktop
              tasks:
                - ansible.builtin.include_tasks: "{ROOT}/tasks/inc.yml"
        """)
        self.assertEqual(len(found), 1)
        self.assertIn("tasks/inc.yml", found[0])


class TestQuotedValueWithComment(FixtureCase):
    """A quoted scalar with a comment after it is read without its quotes, as YAML reads it."""

    def test_unquote_strips_the_quotes_before_a_trailing_comment(self) -> None:
        self.assertEqual(ap._unquote('"{{ root_dir }}/vars/x.yml"   # why'), "{{ root_dir }}/vars/x.yml")
        self.assertEqual(ap._unquote("'a/b'  # c"), "a/b")
        self.assertEqual(ap._unquote('"a # b"  # c'), "a # b")
        self.assertEqual(ap._unquote("plain/value  # c"), "plain/value")

    def test_a_commented_rooted_vars_file_is_an_input_not_unresolved(self) -> None:
        self.fx.file("vars/x.yml", "x: 1\n")
        play = self.fx.play("playbooks/imports/play-a.yml", f"""
            - hosts: desktop
              vars_files:
                - "{ROOT}/vars/x.yml"   # x
        """)
        inputs = ap.play_inputs(self.fx.root, play)
        self.assertIn("vars/x.yml", inputs.exact)
        self.assertEqual(inputs.unresolved, [])


class TestHostOnlyPaths(FixtureCase):
    """A path built from a variable a walked file sets to an inventory variable with an
    absolute default (`{{ key | default('/home/...') }}`) is a host path, never a checkout
    file, so it is no input and not UNRESOLVED. When the checkout sets that inventory
    variable anywhere the walker can see, the path is not known to be a host path."""

    VARS = """\
        key_path: "{{ host_key | default('/home/' + user_login + '/.ssh/id') }}"
    """

    def _play(self) -> str:
        """The vars file is read after the use, so the answer cannot depend on line order."""
        return self.fx.play("playbooks/imports/play-a.yml", f"""
            - hosts: desktop
              tasks:
                - ansible.builtin.copy:
                    src: "{{{{ key_path }}}}.pub"
                    dest: /tmp/key.pub
            - hosts: desktop
              vars_files:
                - "{ROOT}/vars/signing.yml"
        """)

    def test_a_host_only_path_is_not_reported_wherever_its_vars_file_is_read(self) -> None:
        self.fx.file("vars/signing.yml", self.VARS)
        inputs = ap.play_inputs(self.fx.root, self._play())
        self.assertEqual(inputs.unresolved, [])
        self.assertIn("vars/signing.yml", inputs.exact)

    def test_an_inventory_variable_the_checkout_sets_stays_unresolved(self) -> None:
        self.fx.file("vars/signing.yml", self.VARS + "host_key: \"{{ root_dir }}/keys/id\"\n")
        self.assertEqual(len(ap.play_inputs(self.fx.root, self._play()).unresolved), 1)

    def test_an_inventory_variable_group_vars_sets_stays_unresolved(self) -> None:
        self.fx.file("vars/signing.yml", self.VARS)
        self.fx.file(ap.INVENTORY_GROUP_VARS, "host_key: keys/id\n")
        self.assertEqual(len(ap.play_inputs(self.fx.root, self._play()).unresolved), 1)

    def test_a_relative_default_stays_unresolved(self) -> None:
        self.fx.file("vars/signing.yml", "key_path: \"{{ host_key | default('keys/id') }}\"\n")
        self.assertEqual(len(ap.play_inputs(self.fx.root, self._play()).unresolved), 1)


class TestUntrackedTrees(FixtureCase):
    """A directory reference that holds no checkout content (issue #191) is no input: git never
    reports a change there, and play_text would walk scratch files and named pipes."""

    def _git(self, *args: str) -> None:
        subprocess.run(["git", "-C", self.fx.root, *args], check=True, capture_output=True, env=_isolated_git_env())

    def _inputs(self) -> ap.Inputs:
        play = self.fx.play("playbooks/imports/play-a.yml", """
            - hosts: desktop
              tasks:
                - ansible.builtin.assert:
                    that: decisions.startswith(root_dir ~ '/scratch/')
                - ansible.builtin.copy:
                    src: "{{ root_dir }}/files/conf/"
                    dest: /etc/conf/
                - ansible.builtin.file:
                    path: "{{ root_dir }}/spool/requests/"
                    state: directory
        """)
        self.fx.file("files/conf/a.conf")
        self.fx.file("scratch/.gitignore", "*\n")
        self.fx.file("scratch/run.log")
        return ap.play_inputs(self.fx.root, play)

    def test_in_a_checkout_a_tree_without_tracked_content_is_local_not_a_prefix(self) -> None:
        self._inputs()
        self._git("add", "-A")
        inputs = ap.play_inputs(self.fx.root, "playbooks/imports/play-a.yml")
        self.assertEqual(inputs.prefixes, {"files/conf/"})
        self.assertEqual(inputs.local, {"scratch/", "spool/requests/"})
        self.assertFalse(ap.affects(inputs, "scratch/run.log"))
        self.assertTrue(ap.affects(inputs, "files/conf/a.conf"))

    def test_an_untracked_tree_git_does_not_ignore_is_checkout_content(self) -> None:
        # Issue #198: a new directory not yet committed is an input, as git would publish it.
        inputs = self._inputs()
        self.assertEqual(inputs.prefixes, {"files/conf/"})
        self.assertEqual(inputs.local, {"scratch/", "spool/requests/"})

    def test_a_root_that_is_no_checkout_is_refused_never_walked(self) -> None:
        # Issue #198: without git nothing says which files are ignored, and a walk would count
        # every one of them, so the mapper fails rather than falling back to one.
        with tempfile.TemporaryDirectory() as root:
            _write(root, "playbooks/imports/play-a.yml", """
                - hosts: desktop
                  tasks:
                    - ansible.builtin.copy:
                        src: "{{ root_dir }}/files/conf/"
                        dest: /etc/conf/
            """)
            _write(root, "files/conf/a.conf", "a\n")
            with self.assertRaisesRegex(ValueError, "git rev-parse"):
                ap.play_inputs(root, "playbooks/imports/play-a.yml")
            with self.assertRaisesRegex(ValueError, "git rev-parse"):
                ap.candidate_plays(root)

    def test_a_root_inside_a_checkout_is_refused(self) -> None:
        inner = os.path.join(self.fx.root, "inner")
        os.makedirs(inner)
        with self.assertRaisesRegex(ValueError, "not the top of one"):
            ap.checkout_files(inner)


class TestTheRootsOwnRepository(unittest.TestCase):
    """Each question to git is about `repo_root`, whatever repository the environment names."""

    def setUp(self) -> None:
        scratch = tempfile.TemporaryDirectory()
        self.addCleanup(scratch.cleanup)
        self.pair = GitPair(scratch.name)

    def test_checkout_files_lists_its_own_root_and_refuses_a_directory_in_another(self) -> None:
        for variables in self.pair.environments():
            with self.subTest(variables=sorted(variables)), self.pair.named(variables):
                self.assertEqual(ap.checkout_files(self.pair.own), ["own.txt"])
                with self.assertRaisesRegex(ValueError, "not the top of one"):
                    ap.checkout_files(self.pair.copy)

    def test_changed_between_reads_its_own_root_and_refuses_a_directory_in_another(self) -> None:
        for variables in self.pair.environments():
            with self.subTest(variables=sorted(variables)), self.pair.named(variables):
                self.assertEqual(ap.changed_between(self.pair.own, *self.pair.commits[self.pair.own]), ["own.txt"])
                with self.assertRaisesRegex(ValueError, "not the top of one"):
                    ap.changed_between(self.pair.copy, *self.pair.commits[self.pair.copy])


class TestJoinedReferences(FixtureCase):
    """`root_dir ~ '/x'` and `root_dir + '/x'` are checkout references too (Plan 00192 3.6)."""

    def _inputs(self, line: str) -> ap.Inputs:
        play = self.fx.play("playbooks/imports/play-a.yml", f"""
            - hosts: desktop
              vars:
                value: >-
                  {line}
        """)
        return ap.play_inputs(self.fx.root, play)

    def test_a_joined_file_is_an_exact_input(self) -> None:
        self.fx.file(".qa-versions")
        inputs = self._inputs("{{ lookup('ansible.builtin.file', root_dir ~ '/.qa-versions') }}")
        self.assertIn(".qa-versions", inputs.exact)
        self.assertEqual(inputs.unresolved, [])

    def test_a_joined_glob_is_its_literal_prefix(self) -> None:
        self.fx.file("files/share/lab/old.bash")
        inputs = self._inputs("{{ lookup('fileglob', root_dir ~ '/files/share/lab/*.bash') }}")
        self.assertTrue(ap.affects(inputs, "files/share/lab/new.bash"))
        self.assertFalse(ap.affects(inputs, "files/share/other.bash"))

    def test_a_joined_prefix_with_a_templated_tail_is_a_prefix(self) -> None:
        self.fx.file("files/conf/a.conf")
        inputs = self._inputs("{{ lookup('file', root_dir + '/files/conf/' + item.item) }}")
        self.assertTrue(ap.affects(inputs, "files/conf/anything"))

    def test_a_join_with_no_literal_path_is_reported(self) -> None:
        inputs = self._inputs("{{ root_dir ~ '/' ~ some_path }}")
        self.assertEqual(len(inputs.unresolved), 1)
        self.assertIn("play-a.yml:5:", inputs.unresolved[0])


GO_MOD = "module example.com/m\n\ngo 1.26.0\n"
BUILD_TASK = """
    - ansible.builtin.command:
        argv: [go, build, -o, "/tmp/{{ go_command_name }}", "./cmd/{{ go_command_name }}"]
        chdir: "{{ root_dir ~ '/src-go' }}"
"""


class GoFixtureCase(FixtureCase):
    """A src-go module with one command, `tool`, and the build task file."""

    def setUp(self) -> None:
        super().setUp()
        fx = self.fx
        fx.file("src-go/go.mod", GO_MOD)
        fx.file("src-go/go.sum", "")
        fx.file("src-go/vendor/modules.txt", "# github.com/x/y v1.0.0\n")
        fx.file("src-go/cmd/tool/main.go", """
            package main

            import (
            \t"fmt"
            \tui "example.com/m/internal/ui"
            \t_ "example.com/m/internal/blank"
            \t// "example.com/m/internal/commented"
            \t"github.com/x/y"
            )

            func main() { fmt.Println(ui.X, y.Y) }
        """)
        fx.file("src-go/cmd/tool/main_test.go", 'package main\n\nimport "example.com/m/internal/testonly"\n')
        fx.file("src-go/internal/ui/ui.go", """
            package ui

            import "example.com/m/internal/term"

            //go:embed assets/*
            var X = term.T
        """)
        fx.file("src-go/internal/ui/assets/help.txt")
        fx.file("src-go/internal/ui/sub/sub.go", "package sub\n")
        fx.file("src-go/internal/term/term.go", "package term\n\nconst T = 1\n")
        fx.file("src-go/internal/blank/blank.go", "package blank\n")
        fx.file("src-go/internal/commented/c.go", "package commented\n")
        fx.file("src-go/internal/testonly/t.go", "package testonly\n")
        fx.file("src-go/vendor/github.com/x/y/y.go", 'package y\n\nimport . "github.com/x/z"\n\nconst Y = Z\n')
        fx.file("src-go/vendor/github.com/x/z/z.go", "package z\n\nconst Z = 1\n")
        fx.file("tasks/build-go-command.yml", BUILD_TASK)

    def _play(self, go_vars: str, extra_vars: str = "") -> ap.Inputs:
        play = self.fx.play("playbooks/imports/play-a.yml", f"""
            - hosts: desktop
              vars:
                root_dir: "{CONFIG_ROOT}"
            {textwrap.indent(textwrap.dedent(extra_vars), "    ")}
              tasks:
                - ansible.builtin.import_tasks: "{ROOT}/tasks/build-go-command.yml"
                  vars:
            {textwrap.indent(textwrap.dedent(go_vars), "          ")}
        """)
        return ap.play_inputs(self.fx.root, play)


class TestGoBuilds(GoFixtureCase):
    """A play that builds a Go command counts every package the command imports, within the
    module and from its vendor tree, so a shared package change marks every such play stale."""

    def test_every_package_the_command_imports_is_an_input(self) -> None:
        inputs = self._play("go_command_name: tool\n")
        self.assertEqual(inputs.unresolved, [])
        for path in (
            "src-go/cmd/tool/main.go",
            "src-go/internal/ui/ui.go",
            "src-go/internal/ui/new_file.go",
            "src-go/internal/term/term.go",
            "src-go/internal/blank/blank.go",
            "src-go/vendor/github.com/x/y/y.go",
            "src-go/vendor/github.com/x/z/z.go",
            "src-go/go.mod",
            "src-go/go.sum",
            "src-go/vendor/modules.txt",
        ):
            self.assertTrue(ap.affects(inputs, path), path)
        self.assertIn("src-go", inputs.go_modules)

    def test_what_the_command_does_not_build_is_not_an_input(self) -> None:
        inputs = self._play("go_command_name: tool\n")
        for path in (
            "src-go/internal/commented/c.go",
            "src-go/internal/testonly/t.go",
            "src-go/internal/ui/ui_test.go",
            "src-go/internal/ui/sub/sub.go",
            "src-go/cmd/tool/main_test.go",
            "src-go/qa/tool.go",
        ):
            self.assertFalse(ap.affects(inputs, path), path)

    def test_an_embedded_directory_is_an_input(self) -> None:
        inputs = self._play("go_command_name: tool\n")
        self.assertTrue(ap.affects(inputs, "src-go/internal/ui/assets/help.txt"))
        self.assertTrue(ap.affects(inputs, "src-go/internal/ui/assets/new/more.txt"))

    def test_a_templated_command_name_resolves_through_the_play_vars(self) -> None:
        """The freeze plays' shape: the task file names `{{ freeze_tool }}`, the play sets it."""
        inputs = self._play('go_command_name: "{{ tool_name }}"\n', "tool_name: tool\n")
        self.assertEqual(inputs.unresolved, [])
        self.assertTrue(ap.affects(inputs, "src-go/internal/term/term.go"))

    def test_a_templated_command_name_nobody_sets_is_reported(self) -> None:
        inputs = self._play('go_command_name: "{{ tool_name }}"\n')
        self.assertEqual(len(inputs.unresolved), 1)
        self.assertIn("tool_name", inputs.unresolved[0])

    def test_a_command_the_module_does_not_have_is_reported(self) -> None:
        inputs = self._play("go_command_name: missing\n")
        self.assertEqual(len(inputs.unresolved), 1)
        self.assertIn("src-go/cmd/missing", inputs.unresolved[0])

    def test_a_pinned_external_module_brings_no_src_go_input(self) -> None:
        inputs = self._play(
            "go_command_name: viewer\n"
            'go_command_module: "github.com/o/viewer/cmd/viewer@{{ viewer_version }}"\n'
        )
        self.assertEqual(inputs.unresolved, [])
        self.assertFalse(ap.affects(inputs, "src-go/internal/ui/ui.go"))
        self.assertFalse(ap.affects(inputs, "src-go/go.mod"))

    def test_a_module_built_with_no_command_named_is_reported(self) -> None:
        inputs = self._play("other_var: 1\n")
        self.assertEqual(len(inputs.unresolved), 1)
        self.assertIn("go_command_name", inputs.unresolved[0])


class TestGoChanges(GoFixtureCase):
    """Plan 00192 Task 3.8: a changed Go file is named as its package and the commands built
    from it, so a play stale from Go code alone gives a reason a person can read."""

    def _two_commands(self) -> ap.Inputs:
        """tool imports ui and term; other imports term only."""
        self.fx.file("src-go/cmd/other/main.go", 'package main\n\nimport "example.com/m/internal/term"\n')
        play = self.fx.play("playbooks/imports/play-a.yml", f"""
            - hosts: desktop
              vars:
                root_dir: "{CONFIG_ROOT}"
              tasks:
                - ansible.builtin.import_tasks: "{ROOT}/tasks/build-go-command.yml"
                  vars:
                    go_command_name: tool
                - ansible.builtin.import_tasks: "{ROOT}/tasks/build-go-command.yml"
                  vars:
                    go_command_name: other
        """)
        return ap.play_inputs(self.fx.root, play)

    def test_each_package_knows_the_commands_built_from_it(self) -> None:
        inputs = self._two_commands()
        self.assertEqual(inputs.unresolved, [])
        self.assertEqual(inputs.go_builders["src-go/internal/term"], {"tool", "other"})
        self.assertEqual(inputs.go_builders["src-go/internal/ui"], {"tool"})
        self.assertEqual(inputs.go_builders["src-go/cmd/other"], {"other"})
        self.assertEqual(inputs.go_builders["src-go/vendor/github.com/x/z"], {"tool"})

    def test_changed_files_are_grouped_by_package_in_the_order_seen(self) -> None:
        inputs = self._two_commands()
        changes = ap.go_changes(inputs, [
            "playbooks/imports/play-a.yml",
            "src-go/internal/term/term.go",
            "src-go/internal/ui/ui.go",
            "src-go/internal/ui/new_file.go",
            "src-go/internal/ui/ui_test.go",
            "src-go/internal/commented/c.go",
        ])
        self.assertEqual(list(changes), ["src-go/internal/term", "src-go/internal/ui"])
        self.assertEqual(changes["src-go/internal/term"], {"tool", "other"})
        self.assertEqual(changes["src-go/internal/ui"], {"tool"})

    def test_no_go_change_is_an_empty_answer(self) -> None:
        inputs = self._play("go_command_name: tool\n")
        self.assertEqual(ap.go_changes(inputs, ["src-go/go.mod", "playbooks/imports/play-a.yml"]), {})


class TestHelperReads(FixtureCase):
    """Plan 00192 Task 3.7: a helper a play runs reads checkout files outside its package, as
    helpers/github_scopes/cli.py reads vars/github-required-scopes.yml through `__file__`."""

    def _play_running(self, module: str) -> ap.Inputs:
        play = self.fx.play("playbooks/imports/play-a.yml", f"""
            - hosts: desktop
              tasks:
                - ansible.builtin.command:
                    argv: [python3, -m, {module}]
                    chdir: "{ROOT}"
        """)
        return ap.play_inputs(self.fx.root, play)

    def test_a_path_built_from_file_is_an_input(self) -> None:
        self.fx.file("vars/required.yml")
        self.fx.file("helpers/tool/cli.py", """
            import pathlib

            DEFAULT = pathlib.Path(__file__).resolve().parents[2] / "vars" / "required.yml"
        """)
        inputs = self._play_running("helpers.tool.cli")
        self.assertTrue(ap.affects(inputs, "vars/required.yml"))
        self.assertEqual(inputs.unresolved, [])

    def test_an_os_path_join_from_file_is_an_input(self) -> None:
        self.fx.file("vars/required.yml")
        self.fx.file("helpers/tool/cli.py", """
            import os

            from helpers.tool import two

            DEFAULT = os.path.join(os.path.dirname(os.path.dirname(os.path.dirname(
                os.path.realpath(__file__)))), "vars", "required.yml")
        """)
        self.fx.file("helpers/tool/two.py",
                     'D = os.path.join(os.path.dirname(os.path.realpath(__file__)), "..", "..", "vars")\n')
        inputs = self._play_running("helpers.tool.cli")
        self.assertTrue(ap.affects(inputs, "vars/anything.yml"))

    def test_a_bare_climb_is_no_input_and_no_unresolved(self) -> None:
        """The module itself and the file it reads beside itself are inputs; the climbs to
        a directory are not."""
        self.fx.file("helpers/tool/data.json", "{}\n")
        self.fx.file("helpers/tool/cli.py", """
            import os
            import pathlib

            ROOT = os.path.dirname(os.path.dirname(os.path.dirname(os.path.realpath(__file__))))
            TOP = pathlib.Path(__file__).resolve().parents[2]
            DATA = pathlib.Path(__file__).parent / "data.json"
        """)
        inputs = self._play_running("helpers.tool.cli")
        self.assertEqual(inputs.unresolved, [])
        self.assertEqual(
            inputs.exact, {"playbooks/imports/play-a.yml", "helpers/tool/cli.py", "helpers/tool/data.json"}
        )

    def test_file_in_prose_or_a_pattern_is_not_a_read(self) -> None:
        self.fx.file("helpers/tool/cli.py", """
            '''A path built from `__file__` and "vars"/"x".'''
            PATTERN = r"Path\\(__file__\\)\\.parent / 'vars'"
        """)
        self.assertEqual(self._play_running("helpers.tool.cli").unresolved, [])

    def test_a_file_use_it_cannot_read_is_reported(self) -> None:
        self.fx.file("helpers/tool/cli.py", 'X = str(__file__) + "/../../vars"\n')
        inputs = self._play_running("helpers.tool.cli")
        self.assertEqual(len(inputs.unresolved), 1)
        self.assertTrue(inputs.unresolved[0].startswith("helpers/tool/cli.py:1:"))

    def test_a_literal_checkout_path_is_an_input(self) -> None:
        self.fx.file("files/share/pin.txt")
        self.fx.file("files/share/dir/a.txt")
        self.fx.file(".pins")
        self.fx.file(".claude/settings.json")
        self.fx.file("helpers/tool/cli.py", """
            PIN = "files/share/pin.txt"
            DIR = 'files/share/dir'
            PINS = ".pins"
            PROJECT = ".claude"
            GONE = "files/never/there"
            # "files/share/commented.txt"
        """)
        inputs = self._play_running("helpers.tool.cli")
        self.assertIn("files/share/pin.txt", inputs.exact)
        self.assertIn(".pins", inputs.exact)
        self.assertTrue(ap.affects(inputs, "files/share/dir/new.txt"))
        self.assertFalse(ap.affects(inputs, ".claude/settings.json"))
        self.assertFalse(ap.affects(inputs, "files/never/there"))

    def test_a_literal_play_is_an_input_but_is_not_walked(self) -> None:
        """A helper that names a play reads it, or names it; it does not deploy what it deploys."""
        self.fx.file("files/x")
        self.fx.play("playbooks/imports/play-b.yml", f"- copy:\n    src: \"{ROOT}/files/x\"\n")
        self.fx.file("helpers/tool/cli.py", 'PLAY = "playbooks/imports/play-b.yml"\n')
        inputs = self._play_running("helpers.tool.cli")
        self.assertIn("playbooks/imports/play-b.yml", inputs.exact)
        self.assertNotIn("files/x", inputs.exact)

    def test_a_literal_declared_not_an_input_of_its_module_is_not_one(self) -> None:
        self.fx.file("docs/x.md")
        self.fx.file("helpers/tool/cli.py", 'HINT = "docs/x.md"\n')
        self.assertTrue(ap.affects(self._play_running("helpers.tool.cli"), "docs/x.md"))
        declared = {"helpers/tool/cli.py": {"docs/x.md": "named in a message"}}
        with mock.patch.dict(ap.NOT_PLAY_INPUTS, declared):
            self.assertFalse(ap.affects(self._play_running("helpers.tool.cli"), "docs/x.md"))


class TestScriptReads(FixtureCase):
    """Plan 00192 Task 3.7: a script a play runs sources its library and builds and runs a Go
    tool that reads checkout files, as scripts/qa-toolchain.bash does."""

    def setUp(self) -> None:
        super().setUp()
        fx = self.fx
        fx.file("src-go/go.mod", "module example.com/m\n\ngo 1.26\n")
        fx.file("src-go/qa/go.mod", "module example.com/m/qa\n\ngo 1.26\n")
        fx.file("src-go/qa/go.sum", "")
        fx.file("src-go/qa/cmd/qa-x/main.go", 'package main\n\nimport "example.com/m/qa/pins"\n\nfunc main() { pins.Read() }\n')
        fx.file("src-go/qa/pins/pins.go", """
            package pins

            const pinFile = ".pins"

            var goMods = []string{"src-go/go.mod", "no/such/file"}

            func Read() {}
        """)
        fx.file("src-go/qa/pins/pins_test.go", 'package pins\n\nconst fixture = "src-go/testonly.txt"\n')
        fx.file("src-go/testonly.txt")
        fx.file("src-go/qa/other/other.go", "package other\n")
        fx.file(".pins")
        fx.file("scripts/lib/go-tool.bash", "#!/usr/bin/bash\nrun_go_tool() {\n    :\n}\n")
        fx.file("scripts/qa-x.bash", """
            #!/usr/bin/env bash
            SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
            source "$SCRIPT_DIR/lib/go-tool.bash"
            source /usr/local/lib/host.bash
            run_go_tool qa-x --scripts "$SCRIPT_DIR" "$@"
        """)

    def _play(self, script: str = "scripts/qa-x.bash") -> ap.Inputs:
        play = self.fx.play("playbooks/imports/play-a.yml", f"""
            - hosts: desktop
              tasks:
                - ansible.builtin.command:
                    cmd: "{ROOT}/{script}"
        """)
        return ap.play_inputs(self.fx.root, play)

    def test_the_sourced_library_is_an_input(self) -> None:
        inputs = self._play()
        self.assertIn("scripts/lib/go-tool.bash", inputs.exact)
        self.assertEqual(inputs.unresolved, [])

    def test_the_go_tool_and_its_packages_are_inputs(self) -> None:
        inputs = self._play()
        self.assertIn("src-go/qa/cmd/qa-x", inputs.go_commands)
        self.assertIn("src-go/qa", inputs.go_modules)
        for path in ("src-go/qa/cmd/qa-x/main.go", "src-go/qa/pins/pins.go", "src-go/qa/go.mod", "src-go/qa/go.sum"):
            self.assertTrue(ap.affects(inputs, path), path)
        self.assertFalse(ap.affects(inputs, "src-go/qa/other/other.go"))
        self.assertEqual(ap.go_changes(inputs, ["src-go/qa/pins/pins.go"]), {"src-go/qa/pins": {"qa-x"}})

    def test_the_checkout_files_the_go_tool_names_are_inputs(self) -> None:
        inputs = self._play()
        self.assertIn("src-go/go.mod", inputs.exact)
        self.assertIn(".pins", inputs.exact)
        self.assertFalse(ap.affects(inputs, "src-go/testonly.txt"))

    def test_a_go_tool_the_module_does_not_have_is_reported(self) -> None:
        self.fx.file("scripts/qa-y.bash", "#!/usr/bin/env bash\nrun_go_tool qa-missing\n")
        inputs = self._play("scripts/qa-y.bash")
        self.assertEqual(len(inputs.unresolved), 1)
        self.assertIn("src-go/qa/cmd/qa-missing", inputs.unresolved[0])

    def test_a_main_module_command_is_built_from_src_go(self) -> None:
        self.fx.file("src-go/cmd/setup/main.go", "package main\n\nfunc main() {}\n")
        self.fx.file("scripts/setup.bash", "#!/usr/bin/env bash\nrun_go_command setup \"$@\"\n")
        inputs = self._play("scripts/setup.bash")
        self.assertIn("src-go/cmd/setup", inputs.go_commands)
        self.assertTrue(ap.affects(inputs, "src-go/cmd/setup/main.go"))


class TestAllowlist(FixtureCase):
    def test_a_list_of_existing_plays_loads(self) -> None:
        play = self.fx.play("playbooks/imports/play-a.yml", "- hosts: desktop\n")
        self.fx.allow([play])
        self.assertEqual(ap.load_allowlist(self.fx.root), [play])

    def test_a_malformed_allowlist_is_refused(self) -> None:
        for bad in ('{"plays": []}', "not json", '["playbooks/imports/play-a.yml", 3]', "[]x"):
            with self.subTest(bad=bad):
                _write(self.fx.root, ap.ALLOWLIST_PATH, bad)
                with self.assertRaises(ValueError):
                    ap.load_allowlist(self.fx.root)

    def test_a_play_that_does_not_exist_is_refused(self) -> None:
        self.fx.allow(["playbooks/imports/play-gone.yml"])
        with self.assertRaises(ValueError):
            ap.load_allowlist(self.fx.root)

    def test_a_path_outside_playbooks_imports_is_refused(self) -> None:
        self.fx.file("scripts/evil.yml")
        for bad in ("scripts/evil.yml", "playbooks/imports/../../scripts/evil.yml", "/etc/passwd"):
            with self.subTest(bad=bad):
                self.fx.allow([bad])
                with self.assertRaises(ValueError):
                    ap.load_allowlist(self.fx.root)

    def test_a_duplicate_entry_is_refused(self) -> None:
        play = self.fx.play("playbooks/imports/play-a.yml", "- hosts: desktop\n")
        self.fx.allow([play, play])
        with self.assertRaises(ValueError):
            ap.load_allowlist(self.fx.root)


class TestDecide(FixtureCase):
    def setUp(self) -> None:
        super().setUp()
        self.fx.file("files/lib/lib.bash")
        self.fx.file("files/other/tool")
        self.allowed = self.fx.play("playbooks/imports/play-allowed.yml", f"""
            - hosts: desktop
              tasks:
                - ansible.builtin.copy:
                    src: "{ROOT}/files/lib/lib.bash"
        """)
        self.other = self.fx.play("playbooks/imports/play-other.yml", f"""
            - hosts: desktop
              tasks:
                - ansible.builtin.copy:
                    src: "{ROOT}/files/other/tool"
        """)
        self.fx.allow([self.allowed])

    def test_an_allowlisted_affected_play_is_run(self) -> None:
        report = ap.decide(self.fx.root, ["files/lib/lib.bash"])
        self.assertEqual(report.run, [self.allowed])
        self.assertEqual(report.skipped, [])

    def test_an_affected_play_not_on_the_list_is_skipped_by_name(self) -> None:
        report = ap.decide(self.fx.root, ["files/other/tool"])
        self.assertEqual(report.run, [])
        self.assertEqual(report.skipped, [self.other])

    def test_a_change_that_touches_nothing_deployed_affects_nothing(self) -> None:
        report = ap.decide(self.fx.root, ["docs/readme.md"])
        self.assertEqual((report.run, report.skipped), ([], []))

    def test_unresolved_references_of_an_allowlisted_play_are_always_reported(self) -> None:
        """Even when nothing changed: an allowlisted play is one we would run unattended, so
        a dependency we cannot see is a run we might silently miss."""
        self.fx.play("playbooks/imports/play-allowed.yml", """
            - hosts: desktop
              tasks:
                - ansible.builtin.copy:
                    src: "{{ mystery }}"
        """)
        report = ap.decide(self.fx.root, ["docs/readme.md"])
        self.assertEqual([play for play, _ in report.unresolved], [self.allowed])

    def test_plays_outside_imports_are_not_candidates(self) -> None:
        self.fx.play("playbooks/playbook-main.yml", "- import_playbook: imports/play-other.yml\n")
        self.fx.play("playbooks/dev/play-dev.yml", f"""
            - hosts: desktop
              tasks:
                - ansible.builtin.copy:
                    src: "{ROOT}/files/other/tool"
        """)
        self.assertEqual(ap.decide(self.fx.root, ["files/other/tool"]).skipped, [self.other])

    def test_nested_optional_plays_are_candidates(self) -> None:
        nested = self.fx.play("playbooks/imports/optional/common/play-n.yml", f"""
            - hosts: desktop
              tasks:
                - ansible.builtin.copy:
                    src: "{ROOT}/files/other/tool"
        """)
        self.assertIn(nested, ap.decide(self.fx.root, ["files/other/tool"]).skipped)

    def test_a_play_name_that_is_not_a_regular_file_is_refused_naming_it(self) -> None:
        # A dangling link or a named pipe called play-x.yml would otherwise silently stop being
        # a candidate play, so a change it depends on would never run it.
        os.symlink("play-gone.yml", os.path.join(self.fx.root, "playbooks/imports/play-dangling.yml"))
        with self.assertRaisesRegex(ValueError, "playbooks/imports/play-dangling.yml is not a regular file"):
            ap.candidate_plays(self.fx.root)


class TestCoupledPins(FixtureCase):
    """A pin an allowlisted play and a play off the list both read: its skipped reader is
    named with the pin (rule coupled-pin-skipped-silently), so the cycle can say so."""

    PIN = "files/usr/local/share/tool/tool-release.pin"

    def _reader(self, rel: str, src: str) -> str:
        return self.fx.play(rel, f"""
            - hosts: desktop
              tasks:
                - ansible.builtin.copy:
                    src: "{ROOT}/{src}"
        """)

    def setUp(self) -> None:
        super().setUp()
        self.fx.file(self.PIN)
        self.fx.file("files/other/tool")
        self.allowed = self._reader("playbooks/imports/play-allowed.yml", self.PIN)
        self.other = self._reader("playbooks/imports/play-other.yml", self.PIN)
        self.plain = self._reader("playbooks/imports/play-plain.yml", "files/other/tool")
        self.fx.allow([self.allowed])

    def test_the_skipped_reader_of_a_coupled_pin_is_named_with_it(self) -> None:
        report = ap.decide(self.fx.root, [self.PIN, "files/other/tool"])
        self.assertEqual(report.run, [self.allowed])
        self.assertEqual(report.skipped, [self.other, self.plain])
        self.assertEqual(report.coupled, [(self.other, self.PIN)])

    def test_a_pin_no_running_play_reads_couples_nothing(self) -> None:
        self.fx.allow([self.plain])
        self.assertEqual(ap.decide(self.fx.root, [self.PIN]).coupled, [])

    def test_a_shared_input_that_is_not_a_pin_couples_nothing(self) -> None:
        self._reader("playbooks/imports/play-other.yml", "files/other/tool")
        self._reader("playbooks/imports/play-allowed.yml", "files/other/tool")
        self.assertEqual(ap.decide(self.fx.root, ["files/other/tool"]).coupled, [])

    def test_the_skip_line_names_the_pin(self) -> None:
        out, err = io.StringIO(), io.StringIO()
        code = ap.main(["--repo-root", self.fx.root, "--changed", self.PIN, "files/other/tool"], stdout=out, stderr=err)
        self.assertEqual(code, ap.EXIT_OK, err.getvalue())
        self.assertEqual(out.getvalue().splitlines(), [
            f"RUN {self.allowed}",
            f"SKIP-NOT-ALLOWED {self.other} coupled-pin {self.PIN}",
            f"SKIP-NOT-ALLOWED {self.plain}",
        ])


class TestValueCoupledPins(FixtureCase):
    """Two pins coupled by value, not by a shared reader: tool's pin records other's
    `other_version` as `tool_other_version` (its own tool's prefix, then the other pin's key,
    which is named for the other pin's tool),
    as ccy-release.pin records teamchat-release.pin's teamchat_version as ccy_teamchat_version.
    The allowlisted play reads only tool's pin and the play off the list only other's, so a
    bump of both runs the one and skips the other: the skip is named with other's pin."""

    PIN = "files/usr/local/share/tool/tool-release.pin"
    OTHER_PIN = "files/usr/local/share/other/other-release.pin"

    def _reader(self, rel: str, src: str) -> str:
        return self.fx.play(rel, f"""
            - hosts: desktop
              tasks:
                - ansible.builtin.copy:
                    src: "{ROOT}/{src}"
        """)

    def setUp(self) -> None:
        super().setUp()
        self.fx.file(self.PIN, "# tool_other_version: in a comment, not a key\ntool_version: v1\ntool_other_version: v2\n")
        self.fx.file(self.OTHER_PIN, "other_version: v2\nother_sha256:\n  other_version: nested, not a key\n")
        self.allowed = self._reader("playbooks/imports/play-allowed.yml", self.PIN)
        self.other = self._reader("playbooks/imports/play-other.yml", self.OTHER_PIN)
        self.fx.allow([self.allowed])

    def test_a_key_named_for_its_tool_and_another_pins_key_couples_the_two_pins(self) -> None:
        self.assertEqual(ap.value_coupled_pins(self.fx.root), [
            ap.ValueCoupling(self.PIN, "tool_other_version", self.OTHER_PIN, "other_version"),
        ])

    def test_the_same_key_in_two_pins_or_a_nested_key_couples_nothing(self) -> None:
        """Two tuwunel.pin files both hold tuwunel_version; neither records the other's. third's
        pin holds other_version too, but a key not named for its own pin's tool is no pin's own
        record, so tool_other_version records other's pin alone."""
        self.fx.file("files/usr/local/share/third/third.pin", "other_version: v2\n  third_other_version: nested\n")
        self.assertEqual(len(ap.value_coupled_pins(self.fx.root)), 1)

    def test_the_skipped_reader_of_a_value_coupled_pin_is_named_with_it(self) -> None:
        report = ap.decide(self.fx.root, [self.PIN, self.OTHER_PIN])
        self.assertEqual((report.run, report.skipped), ([self.allowed], [self.other]))
        self.assertEqual(report.coupled, [(self.other, self.OTHER_PIN)])

    def test_the_coupling_holds_both_ways(self) -> None:
        self.fx.allow([self.other])
        self.assertEqual(ap.decide(self.fx.root, [self.PIN, self.OTHER_PIN]).coupled, [(self.allowed, self.PIN)])

    def test_with_no_running_reader_of_either_pin_nothing_is_coupled(self) -> None:
        self.assertEqual(ap.decide(self.fx.root, [self.OTHER_PIN]).coupled, [])

    def test_the_skip_line_names_the_value_coupled_pin(self) -> None:
        out, err = io.StringIO(), io.StringIO()
        code = ap.main(["--repo-root", self.fx.root, "--changed", self.PIN, self.OTHER_PIN], stdout=out, stderr=err)
        self.assertEqual(code, ap.EXIT_OK, err.getvalue())
        self.assertEqual(out.getvalue().splitlines(), [
            f"RUN {self.allowed}",
            f"SKIP-NOT-ALLOWED {self.other} coupled-pin {self.OTHER_PIN}",
        ])


class TestPseudoVersionCoupling(FixtureCase):
    """A go.mod may require a module at a Go pseudo-version, `vX.Y.Z-<14-digit time>-<12 hex>`,
    whose hex is the start of the commit it builds. A pin key naming the module that holds that
    commit in full (ccy-release.pin's ccy_source_commit) holds the same build, so the two are
    coupled exactly as an equal version is (rule coupled-pin-skipped-silently)."""

    PIN = "files/usr/local/share/ccy/ccy-release.pin"
    COMMIT = "87839822185f74b0e38a2dfcf9ac356a2c190619"
    MODULE = "example.com/x/lts-agentic-ccy"

    def _go_mod(self, *requires: str) -> None:
        self.fx.file("src-go/go.mod", "module example.com/m\n\ngo 1.26.0\n\nrequire (\n"
                     + "".join(f"\t{r}\n" for r in requires) + ")\n")

    def setUp(self) -> None:
        super().setUp()
        self.fx.file(self.PIN, f"ccy_version: v0.1.0\nccy_source_commit: {self.COMMIT}\n")

    def test_a_pseudo_version_whose_hash_starts_the_pins_commit_is_coupled(self) -> None:
        for version in (
            f"v0.0.0-20261201120000-{self.COMMIT[:12]}",
            f"v0.1.1-0.20261201120000-{self.COMMIT[:12]}",
            f"v0.2.0-rc.1.0.20261201120000-{self.COMMIT[:12]}",
        ):
            with self.subTest(version=version):
                self._go_mod(f"{self.MODULE} {version}")
                self.assertEqual(ap.go_module_couplings(self.fx.root), [
                    ap.GoModuleCoupling(self.PIN, "ccy_source_commit", "src-go/go.mod", self.MODULE, version),
                ])

    def test_a_pseudo_version_whose_hash_does_not_start_the_commit_couples_nothing(self) -> None:
        self._go_mod(f"{self.MODULE} v0.0.0-20261201120000-{self.COMMIT[1:13]}")
        self.assertEqual(ap.go_module_couplings(self.fx.root), [])

    def test_an_unrelated_modules_pseudo_version_couples_nothing(self) -> None:
        """src-go/qa/go.mod requires golang.org/x/telemetry at a pseudo-version; no pin key names
        telemetry, even when its hash happens to start a pin's commit."""
        self._go_mod(f"golang.org/x/telemetry v0.0.0-20261010193011-{self.COMMIT[:12]} // indirect")
        self.assertEqual(ap.go_module_couplings(self.fx.root), [])

    def test_a_pseudo_version_is_never_matched_against_a_value_that_is_no_commit(self) -> None:
        self.fx.file(self.PIN, f"ccy_source_commit: {self.COMMIT[:12]}\n")
        self._go_mod(f"{self.MODULE} v0.0.0-20261201120000-{self.COMMIT[:12]}")
        self.assertEqual(ap.go_module_couplings(self.fx.root), [])


class TestCli(FixtureCase):
    def _main(self, *argv: str) -> tuple[int, str, str]:
        out, err = io.StringIO(), io.StringIO()
        code = ap.main(["--repo-root", self.fx.root, *argv], stdout=out, stderr=err)
        return code, out.getvalue(), err.getvalue()

    def setUp(self) -> None:
        super().setUp()
        self.fx.file("files/lib/lib.bash")
        self.play = self.fx.play("playbooks/imports/play-a.yml", f"""
            - hosts: desktop
              tasks:
                - ansible.builtin.copy:
                    src: "{ROOT}/files/lib/lib.bash"
        """)
        self.fx.allow([self.play])

    def test_markers_on_stdout_and_exit_zero(self) -> None:
        code, out, _ = self._main("--changed", "files/lib/lib.bash")
        self.assertEqual(code, ap.EXIT_OK)
        self.assertEqual(out, f"RUN {self.play}\n")

    def test_nothing_changed_prints_nothing(self) -> None:
        code, out, _ = self._main("--changed", "docs/x.md")
        self.assertEqual((code, out), (ap.EXIT_OK, ""))

    def test_an_unresolved_allowlisted_play_is_its_own_exit_status(self) -> None:
        self.fx.play("playbooks/imports/play-a.yml", """
            - hosts: desktop
              tasks:
                - ansible.builtin.copy:
                    src: "{{ mystery }}"
        """)
        code, out, _ = self._main("--changed", "docs/x.md")
        self.assertEqual(code, ap.EXIT_UNRESOLVED)
        self.assertTrue(out.startswith(f"UNRESOLVED {self.play} "))

    def test_a_bad_allowlist_is_an_error_not_an_empty_answer(self) -> None:
        _write(self.fx.root, ap.ALLOWLIST_PATH, "nope")
        code, out, err = self._main("--changed", "files/lib/lib.bash")
        self.assertEqual((code, out), (ap.EXIT_ERROR, ""))
        self.assertIn("allowlist", err)

    def test_old_and_new_shas_come_from_git(self) -> None:
        # The machine's own git config stays out: a global `commit.gpgsign` would make these
        # fixture commits depend on the host's signing key. Config passed through the
        # environment outranks GIT_CONFIG_GLOBAL, so it goes too.
        env = {k: v for k, v in os.environ.items()
               if k not in ("GIT_CONFIG_COUNT", "GIT_CONFIG_PARAMETERS")}
        env |= {"GIT_CONFIG_GLOBAL": os.devnull, "GIT_CONFIG_NOSYSTEM": "1"}

        def git(*args: str) -> None:
            subprocess.run(["git", "-C", self.fx.root, *args], check=True, capture_output=True,
                           env=env)

        git("init", "-q")
        git("-c", "user.email=t@example.com", "-c", "user.name=t", "add", "-A")
        git("-c", "user.email=t@example.com", "-c", "user.name=t", "commit", "-qm", "a")
        old = subprocess.run(["git", "-C", self.fx.root, "rev-parse", "HEAD"], check=True,
                             capture_output=True, text=True, env=env).stdout.strip()
        self.fx.file("files/lib/lib.bash", "changed\n")
        git("-c", "user.email=t@example.com", "-c", "user.name=t", "commit", "-qam", "b")
        code, out, _ = self._main("--old", old, "--new", "HEAD")
        self.assertEqual((code, out), (ap.EXIT_OK, f"RUN {self.play}\n"))

    def test_an_unknown_sha_is_an_error(self) -> None:
        subprocess.run(["git", "-C", self.fx.root, "init", "-q"], check=True, capture_output=True)
        code, _, err = self._main("--old", "0" * 40, "--new", "HEAD")
        self.assertEqual(code, ap.EXIT_ERROR)
        self.assertTrue(err)


class TestRealRepo(unittest.TestCase):
    """The mapper against this checkout: the mandatory cases from Plan 00137 Task 1.3."""

    def test_a_ccy_release_pin_change_runs_the_claude_and_freeze_plays(self) -> None:
        """Plan 00270 Task 4.3: ccy, cc and the freeze tools are the pinned release's."""
        report = ap.decide(REPO_ROOT, [CCY_RELEASE_PIN])
        self.assertIn(CLAUDE_PLAY, report.run)
        changed = report.run + report.skipped
        for play in FREEZE_PLAYS:
            self.assertIn(play, changed)

    def test_a_teamchat_release_pin_change_runs_the_claude_play(self) -> None:
        """Issue #763: a ccy release that moved the teamchat pin left the host's teamchat behind,
        because only the teamchat play, off the allowlist, installed it. The claude play now
        installs it through the shared task file, so the unattended cycle runs that play."""
        report = ap.decide(REPO_ROOT, [TEAMCHAT_RELEASE_PIN])
        self.assertIn(CLAUDE_PLAY, report.run)
        self.assertIn("tasks/teamchat-release-install.yml", ap.play_inputs(REPO_ROOT, CLAUDE_PLAY).exact)

    def test_a_change_to_the_checkouts_ccy_tree_runs_no_ccy_play(self) -> None:
        """Plan 00270 Task 4.3: the checkout's ccy tree is not deployed."""
        for path in ("files/var/local/claude-yolo/lib/tmux-session.bash", "files/var/local/claude-code/cc"):
            report = ap.decide(REPO_ROOT, [path])
            with self.subTest(path=path):
                self.assertNotIn(CLAUDE_PLAY, report.run + report.skipped)

    def test_a_docs_only_change_runs_and_skips_nothing(self) -> None:
        report = ap.decide(REPO_ROOT, ["docs/ccy.md", "CLAUDE/Plan/README.md"])
        self.assertEqual((report.run, report.skipped), ([], []))

    def test_the_ledgers_own_code_does_not_make_the_gnome_plays_stale(self) -> None:
        """Plan 00141: these three run only helpers.gnome modules that import no ledger code,
        and were judged stale by a change to the ledger's code."""
        ledger_code = [
            "helpers/play_ledger/group_vars.py",
            "helpers/play_ledger/health_refresh.py",
            "helpers/self_update/affected_plays.py",
        ]
        for play in (
            "playbooks/imports/play-gnome-shell-extensions.yml",
            "playbooks/imports/optional/common/play-fedora-desktop-panel.yml",
            "playbooks/imports/optional/hardware-specific/play-displaylink.yml",
        ):
            inputs = ap.play_inputs(REPO_ROOT, play)
            with self.subTest(play=play):
                self.assertTrue(ap.affects(inputs, "helpers/gnome/apply_enabled_extensions.py"))
                self.assertEqual([path for path in ledger_code if ap.affects(inputs, path)], [])

    def test_the_main_run_provisions_teamchat_before_the_claude_play_installs_it(self) -> None:
        """The claude play installs the pinned teamchat into the group and directories that only
        the teamchat play creates, and refuses where they are absent; the teamchat play stays
        after the vpn play, since a team may listen on a WireGuard address."""
        with open(os.path.join(REPO_ROOT, "playbooks", "playbook-main.yml"), encoding="utf-8") as main:
            order = [
                os.path.basename(line.split(":", 1)[1].strip())
                for line in main
                if line.lstrip("- ").startswith("import_playbook:")
            ]
        self.assertLess(order.index("play-vpn.yml"), order.index("play-teamchat.yml"))
        self.assertLess(order.index("play-teamchat.yml"), order.index(os.path.basename(CLAUDE_PLAY)))

    def test_the_seeded_allowlist_is_the_claude_play(self) -> None:
        self.assertEqual(ap.load_allowlist(REPO_ROOT), [CLAUDE_PLAY])

    def test_the_claude_play_has_no_unresolved_reference(self) -> None:
        self.assertEqual(ap.play_inputs(REPO_ROOT, CLAUDE_PLAY).unresolved, [])

    def test_the_freeze_plays_build_no_go_from_the_checkout(self) -> None:
        """Plan 00270 Task 4.3: podfreeze and lxcfreeze are the pinned ccy release's binaries,
        so a change to a Go package they were once built from runs neither play."""
        for play in FREEZE_PLAYS:
            changes = ap.go_changes(ap.play_inputs(REPO_ROOT, play), [f"{KIT_UI}/ui.go"])
            self.assertEqual(changes, {}, play)

    def test_every_go_command_counts_the_packages_go_list_names(self) -> None:
        """The oracle is the toolchain: `go list -deps` of each command a play builds."""
        for play in ap.candidate_plays(REPO_ROOT):
            inputs = ap.play_inputs(REPO_ROOT, play)
            for command in sorted(inputs.go_commands):
                module = max((m for m in inputs.go_modules if command.startswith(m + "/")), key=len)
                for package in _go_list_deps(module, command):
                    self.assertIn(package, inputs.go_packages, f"{play}: {command} imports {package}")

    def test_every_play_building_go_names_its_commands(self) -> None:
        builders = [
            play for play in ap.candidate_plays(REPO_ROOT)
            if "tasks/build-go-command.yml" in ap.play_inputs(REPO_ROOT, play).exact
        ]
        self.assertGreater(len(builders), 10)
        for play in builders:
            inputs = ap.play_inputs(REPO_ROOT, play)
            self.assertIn("src-go", inputs.go_modules, play)
            self.assertFalse([u for u in inputs.unresolved if "go_command" in u], play)

    def test_a_required_scopes_change_runs_the_github_play(self) -> None:
        """Plan 00192 Task 3.7: helpers/github_scopes reads the file through `__file__`."""
        report = ap.decide(REPO_ROOT, ["vars/github-required-scopes.yml"])
        self.assertIn("playbooks/imports/play-github-cli-multi.yml", report.run + report.skipped)

    def test_what_the_qa_toolchain_check_reads_runs_the_python_play(self) -> None:
        """Plan 00192 Task 3.7: play-python runs scripts/qa-toolchain.bash, which sources
        scripts/lib/go-tool.bash to build src-go/qa/cmd/qa-toolchain, which reads both go.mods."""
        for path in ("scripts/lib/go-tool.bash", "src-go/go.mod", "src-go/qa/go.mod", "src-go/qa/toolchain/pins.go"):
            report = ap.decide(REPO_ROOT, [path])
            self.assertIn("playbooks/imports/play-python.yml", report.run + report.skipped, path)
        inputs = ap.play_inputs(REPO_ROOT, "playbooks/imports/play-python.yml")
        self.assertEqual(ap.go_changes(inputs, ["src-go/qa/toolchain/pins.go"]), {"src-go/qa/toolchain": {"qa-toolchain"}})

    def test_the_signing_plays_have_nothing_unresolved(self) -> None:
        """vars/git-signing.yml is read through a commented, quoted vars_files item, and
        git_signing_key_path is a host path (host_vars' git_signing_key, or ~/.ssh/id)."""
        for play in ("playbooks/imports/play-git-configure-and-tools.yml",
                     "playbooks/imports/play-github-cli-multi.yml"):
            inputs = ap.play_inputs(REPO_ROOT, play)
            self.assertEqual(inputs.unresolved, [], play)
            self.assertIn("vars/git-signing.yml", inputs.exact, play)

    def test_no_unresolved_value_is_still_quoted_or_a_followed_reference(self) -> None:
        """Guard for the class 'a scalar is classified with YAML syntax still on it': a
        value the reader left quoted, or a rooted path the rooted scan already made an
        input, is never a reference it could not follow."""
        for play in ap.candidate_plays(REPO_ROOT):
            inputs = ap.play_inputs(REPO_ROOT, play)
            for entry in inputs.unresolved:
                value = entry.split(": ", 1)[1]
                self.assertFalse(value.startswith(("'", '"')), entry)
                rooted = ap._ROOTED.match(value)
                if rooted and not rooted.group(2):
                    self.assertNotIn(rooted.group(1), inputs.exact, entry)

    def test_every_import_play_parses(self) -> None:
        """Parsing never crashes on a real play. The per-play unresolved counts are what
        Plan 00137's report records; they are printed so a drift is visible in the log."""
        plays = ap.candidate_plays(REPO_ROOT)
        self.assertGreater(len(plays), 30)
        counts = {play: len(ap.play_inputs(REPO_ROOT, play).unresolved) for play in plays}
        noisy = {play: n for play, n in counts.items() if n}
        sys.stderr.write(f"\n  unresolved per play: {noisy or 'none'}\n")


if __name__ == "__main__":
    unittest.main()
