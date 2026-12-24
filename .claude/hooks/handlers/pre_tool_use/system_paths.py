"""SystemPathsHandler - prevents direct editing of deployed system files.

Enforces infrastructure-as-code principle: edit project files in files/
directory and deploy via Ansible, never edit deployed files directly.
"""

import os
import sys
from pathlib import Path
from typing import Any, ClassVar

# Add daemon to path for imports
sys.path.insert(0, str(Path(__file__).parent.parent.parent / "hooks-daemon/src"))

from claude_code_hooks_daemon.core import Decision, GatingResult
from claude_code_hooks_daemon.core.acceptance_test import AcceptanceTest, TestType, ToolPayload
from claude_code_hooks_daemon.core.handler_bases import PreToolUseHandlerBase
from claude_code_hooks_daemon.core.rule import Rule
from claude_code_hooks_daemon.core.utils import get_file_path

# Sentinel files whose presence at a directory confirms it is the project root.
# Used by _resolve_project_root() to guard against a wrong parents[N] depth.
_ROOT_SENTINELS = (".claude/settings.json", "CLAUDE.md")

RULE_ID = "R-SYSTEM-PATH-DEPLOYED-FILE-EDIT"

# ccy's launcher, libs, cc files and image build context are installed from the pinned ccy
# release (Plan 00270 Task 4.3), so their source is ccy's own repository, and the one file this
# repository changes to ship a change is the pin.
CCY_RELEASE_SOURCE = (
    "files/usr/local/share/ccy/ccy-release.pin (the file comes from the pinned ccy release: "
    "change it in the ccy repository the pin's @see line names, release it, then move the pin)"
)
CCY_RELEASE_DIRS = ("/var/local/claude-yolo/", "/var/local/claude-code/", "/opt/claude-yolo/")


def _ccy_release_source(file_path: str) -> str:
    """Return where a file of ccy's release is changed: this tree's copy while it holds one, and the pin."""
    held = f"files{file_path}"
    if Path(_resolve_project_root(), held).is_file():
        return f"{held} (this tree's copy), and what is installed is {CCY_RELEASE_SOURCE}"
    return CCY_RELEASE_SOURCE


_RULE = Rule(
    rule_id=RULE_ID,
    blocked="a Write or Edit of a deployed system file under /etc, /var, /usr, /opt, /root or /home",
    why="A deployed file edited in place bypasses version control and drifts from the project source",
    fix="Edit the project file under files/ and deploy it with an Ansible playbook",
    verbose=(
        "WHY: files under /etc, /var, /usr, /opt, /root and /home are deployed from this\n"
        "project by Ansible. An in-place edit is not version controlled, is not reproducible on a\n"
        "fresh install and is overwritten by the next deploy.\n\n"
        "DO INSTEAD: edit the project source (files/etc/..., files/var/local/..., files/usr/...)\n"
        "and run the playbook that deploys it."
    ),
)


def _resolve_project_root() -> str:
    """Return the project root directory (with trailing slash).

    Derives the root from this file's own location (five parents up), then
    verifies the result by checking for a sentinel file.  If the depth
    assumption is wrong, falls back to the CLAUDE_PROJECT_DIR env var.
    Raises RuntimeError if neither source yields a verifiable root so that
    a misconfiguration fails loudly rather than silently mis-exempting paths.
    """
    # This file lives at:
    #   <project_root>/.claude/hooks/handlers/pre_tool_use/system_paths.py
    # so project_root is five parents up.
    derived = Path(__file__).resolve().parents[4]
    if any((derived / sentinel).exists() for sentinel in _ROOT_SENTINELS):
        return str(derived) + "/"

    # Depth assumption appears wrong — fall back to the env var if available.
    env_root = os.environ.get("CLAUDE_PROJECT_DIR", "").strip()
    if env_root:
        # Relative would mean relative to the daemon's working directory, which is not the project
        if not os.path.isabs(env_root):
            raise RuntimeError(
                f"system_paths handler: CLAUDE_PROJECT_DIR={env_root!r} is not absolute.  "
                "Cannot determine project root — refusing to run to avoid mis-exempting system paths."
            )
        env_path = Path(env_root).resolve()
        if any((env_path / sentinel).exists() for sentinel in _ROOT_SENTINELS):
            return str(env_path) + "/"
        raise RuntimeError(
            f"system_paths handler: CLAUDE_PROJECT_DIR={env_root!r} does not "
            f"contain a sentinel ({_ROOT_SENTINELS}).  Cannot determine project "
            "root — refusing to run to avoid mis-exempting system paths."
        )

    raise RuntimeError(
        f"system_paths handler: derived project root {derived!r} (parents[4] of "
        f"{__file__!r}) does not contain a sentinel ({_ROOT_SENTINELS}) and "
        "CLAUDE_PROJECT_DIR is not set.  Cannot determine project root — refusing "
        "to run to avoid mis-exempting system paths."
    )


def _claude_projects_root(path: str) -> str | None:
    """Return the Claude Code projects directory *path* lies lexically under, else None.

    Matches /root/.claude/projects/... and /home/<user>/.claude/projects/...
    by prefix on the normalised path, not a substring match, so a crafted path
    like /var/evil/.claude/projects/../../etc/passwd (normalised to /etc/passwd)
    cannot bypass the block.
    """
    if path.startswith("/root/.claude/projects/"):
        return "/root/.claude/projects"
    # /home/<user>/.claude/projects/  — match exactly three leading components
    # before .claude so we don't accidentally exempt /home/user/work/.claude/...
    if path.startswith("/home/"):
        parts = Path(path).parts  # ('/', 'home', '<user>', '.claude', 'projects', ...)
        if len(parts) >= 5 and parts[3] == ".claude" and parts[4] == "projects":
            return "/".join(parts[:5]).replace("//", "/")
    return None


def _normalise(file_path: str) -> str:
    """Return *file_path* with `.`, `..` and repeated slashes folded, leading ones included.

    POSIX keeps a leading `//`, and `//etc/hosts` would then match no blocked prefix.
    """
    path = os.path.normpath(file_path)
    if path.startswith("//"):
        path = "/" + path.lstrip("/")
    return path


def _absolute(file_path: str) -> str:
    """Return *file_path* absolute: a relative tool path is the project's, taken from its root.

    The daemon's working directory is not the agent's project, so a relative path is never
    resolved against it (CLAUDE/QA.md "hook-path-resolved-against-cwd").
    """
    if not os.path.isabs(file_path):
        file_path = os.path.join(_resolve_project_root(), file_path)
    return file_path


def _realpath(path: str) -> str:
    """Return the path *path* (absolute) reaches once symlinks are followed."""
    if not os.path.isabs(path):
        raise ValueError(f"system_paths handler: {path!r} is not absolute")
    return os.path.realpath(path)


def _resolves_under(file_path: str, root: str) -> bool:
    """Return True if *file_path*, resolved as the kernel would, lies under *root*'s target.

    The ORIGINAL path is resolved, not its lexical normalisation: `root/link/../x` with
    link -> /etc/ssh normalises to root/x but is written to /etc/x.
    """
    real_root = _realpath(root)
    return _realpath(file_path).startswith(real_root + os.sep)


def _is_claude_projects_path(file_path: str) -> bool:
    """Return True if *file_path* is under a Claude Code agent runtime directory.

    The exempt directory may itself be a symlink (in the CCY container /root/.claude
    links to the project's .claude/ccy), so the path is judged twice: lexically under
    the projects directory, and, once symlinks are followed, still under the projects
    directory's own target. A link planted inside it that leaves it is not exempt.
    """
    root = _claude_projects_root(_normalise(file_path))
    return root is not None and _resolves_under(file_path, root)


def _project_spellings(real_root: str) -> list[str]:
    """Return the prefixes (trailing slash) the project root may be written as.

    The resolved root, and the root as this file was loaded and as CLAUDE_PROJECT_DIR
    names it, each only when it resolves to the same directory: a checkout reached
    through a symlinked parent is still the project, and nothing else becomes it. A
    relative CLAUDE_PROJECT_DIR names nothing (it would be relative to the daemon).
    """
    candidates = [str(Path(__file__).parents[4]), os.environ.get("CLAUDE_PROJECT_DIR", "").strip()]
    spellings = [real_root]
    for candidate in candidates:
        if os.path.isabs(candidate) and _realpath(candidate) + "/" == real_root:
            spellings.append(_normalise(candidate).rstrip("/") + "/")
    return spellings


def _is_project_path(file_path: str) -> bool:
    """Return True if *file_path* is in the project both as written and where it lands.

    `<project>/link/x` with link -> /etc is written to /etc/x, so the lexical prefix
    alone does not make a path the project's.
    """
    real_root = _resolve_project_root()
    lexical = _normalise(file_path)
    if not any(lexical.startswith(prefix) for prefix in _project_spellings(real_root)):
        return False
    return _realpath(file_path).startswith(real_root)


class SystemPathsHandler(PreToolUseHandlerBase):
    """Block Write/Edit operations on deployed system files.

    Enforces infrastructure-as-code principle: edit project files in files/
    directory and deploy via Ansible, never edit deployed files directly.

    Blocked paths: /etc/, /var/, /usr/, /opt/, /root/, /home/
    Allowed paths: /workspace/*, relative paths
    """

    # System paths that should NEVER be edited directly
    BLOCKED_PATHS: ClassVar[list[str]] = [
        "/etc/",
        "/var/",
        "/usr/",
        "/opt/",
        "/root/",
        "/home/",
    ]

    # Deployed files under CCY_RELEASE_DIRS that this repository still builds or writes itself;
    # every other file there comes from the pinned ccy release.
    INSTALLED_UNDER_ANOTHER_NAME: ClassVar[dict[str, str]] = {
        "/var/local/claude-code/chat-client-info": "src-go/cmd/chat-client-info",
        "/var/local/claude-yolo/checkout": "playbooks/imports/play-claude-yolo.yml (it records the checkout)",
    }

    def __init__(self) -> None:
        super().__init__(name="prevent-system-file-edits", priority=8, terminal=True)

    def matches(self, hook_input: dict[str, Any]) -> bool:
        """Check if operation targets a deployed system file.

        Args:
            hook_input: Hook input dict with tool_name and tool_input

        Returns:
            True if attempting to Write/Edit a system file, False otherwise
        """
        tool_name = hook_input.get("tool_name")

        # Only check Write and Edit tools (Read is fine, Bash handled by Ansible)
        if tool_name not in ["Write", "Edit"]:
            return False

        file_path = get_file_path(hook_input)
        if not file_path:
            return False
        file_path = _absolute(file_path)
        # Exempt the active Claude Code project directory. When Claude runs on
        # the HOST (not inside a /workspace CCY container), the project itself
        # lives under /home/<user>/..., and legitimately editing its own files
        # must not be confused with editing deployed system files.
        # _resolve_project_root() verifies the derived path against a sentinel
        # so a wrong parents[N] depth fails loudly instead of silently
        # over-exempting an unrelated directory.
        if _is_project_path(file_path):
            return False

        # Exempt the Claude Code agent's own runtime directory. This holds
        # the agent's memory, session state, todos and plans — it is not
        # deployed system config.
        # Use a resolved-prefix check (not a substring match) so a crafted
        # path containing /.claude/projects/ mid-string cannot bypass the block.
        if _is_claude_projects_path(file_path):
            return False

        # Blocked if either the folded path (`//etc/x`, `/tmp/../etc/x`) or the path the
        # write lands on once symlinks are followed (`/bin/x` -> /usr/bin/x,
        # `/proc/self/root/etc/x`) is under a system prefix.
        reached = (_normalise(file_path), _realpath(file_path))
        return any(path.startswith(blocked) for path in reached for blocked in self.BLOCKED_PATHS)

    def handle(self, hook_input: dict[str, Any]) -> GatingResult:
        """Block the operation with helpful message about infrastructure-as-code.

        Args:
            hook_input: Hook input dict

        Returns:
            GatingResult denying under R-SYSTEM-PATH-DEPLOYED-FILE-EDIT, with guidance on proper workflow
        """
        file_path = get_file_path(hook_input)
        if not file_path:
            return GatingResult(decision=Decision.ALLOW)

        # Determine the project equivalent path, of where a relative path lands
        project_path = self._get_project_path(_normalise(_absolute(file_path)))

        return GatingResult.deny(
            (
                f"Target: {file_path}\n\n"
                f"This is a deployed file on the actual system filesystem. Directly editing\n"
                f"deployed files bypasses version control and creates configuration drift.\n\n"
                f"✓ CORRECT APPROACH:\n"
                f"1. Edit the project file in: {project_path}\n"
                f"2. Deploy using Ansible:\n"
                f"   ansible-playbook playbooks/imports/[appropriate-playbook].yml\n\n"
                f"This ensures:\n"
                f"  - Changes are version controlled\n"
                f"  - Changes can be reviewed and tested\n"
                f"  - Changes are reproducible across environments\n"
                f"  - Configuration remains consistent\n\n"
                f"See CLAUDE.md 'INFRASTRUCTURE AS CODE - ANSIBLE-ONLY DEPLOYMENT' for details."
            )
        ).under_rule(_RULE)

    def get_rules(self) -> list[Rule]:
        """Return the single Rule backing this handler's deny."""
        return [_RULE]

    def get_claude_md(self) -> str | None:
        """Return CLAUDE.md guidance for this handler."""
        blocked = ", ".join(self.BLOCKED_PATHS)
        return (
            "## system_paths — do not edit deployed system files directly\n\n"
            f"Writing or editing files under system paths ({blocked}) is blocked.\n"
            "These are deployed files managed by Ansible.\n\n"
            "**Edit the project source instead**:\n"
            "- `/etc/foo` → `files/etc/foo`\n"
            "- `/var/local/foo` → `files/var/local/foo`\n"
            "- `/usr/bin/foo` → `files/usr/bin/foo`\n\n"
            "Then deploy via Ansible playbook."
        )

    def get_acceptance_tests(self) -> list[AcceptanceTest]:
        """Return acceptance tests for SystemPathsHandler.

        Each drives the Edit tool on a path that cannot exist: an Edit of a missing file
        fails, so nothing changes even if the guard missed the denied one.
        """
        return [
            AcceptanceTest(
                title="Block Edit of a deployed /etc/ system path",
                command="Use the Edit tool on /etc/zz-nonexistent-acceptance-safe-test.conf",
                tool_payload=ToolPayload(
                    tool_name="Edit",
                    tool_input={
                        "file_path": "/etc/zz-nonexistent-acceptance-safe-test.conf",
                        "old_string": "a",
                        "new_string": "b",
                    },
                ),
                description="Blocks direct editing of deployed system config files",
                expected_decision=Decision.DENY,
                expected_message_patterns=[rf"BLOCKED \[{RULE_ID}\]", r"CORRECT APPROACH"],
                safety_notes="The file does not exist, so an Edit that got through would fail",
                test_type=TestType.BLOCKING,
            ),
            AcceptanceTest(
                title="Allow Edit of a project path",
                command="Use the Edit tool on a missing file under untracked/acceptance/ in the project",
                tool_payload=ToolPayload(
                    tool_name="Edit",
                    tool_input={
                        # Absolute (R-ABSOLUTE-PATH-REQUIRED denies a relative path first) and under
                        # the one directory the harness lets a probe act in.
                        "file_path": "$CLAUDE_PROJECT_DIR/untracked/acceptance/zz-nonexistent-acceptance-safe-test.txt",
                        "old_string": "a",
                        "new_string": "b",
                    },
                ),
                description="Permits editing project files",
                expected_decision=Decision.ALLOW,
                expected_message_patterns=[],
                safety_notes="The file does not exist, so the Edit fails after the guard allows it",
                test_type=TestType.BLOCKING,
            ),
        ]

    def _get_project_path(self, file_path: str) -> str:
        """Determine the correct project path for a system file.

        Args:
            file_path: System file path

        Returns:
            Suggested project path for editing
        """
        if file_path in self.INSTALLED_UNDER_ANOTHER_NAME:
            return self.INSTALLED_UNDER_ANOTHER_NAME[file_path]
        if file_path.startswith(CCY_RELEASE_DIRS):
            return _ccy_release_source(file_path)
        if file_path.startswith("/var/local/"):
            return f"files/var/local/{file_path.split('/var/local/', 1)[1]}"
        if file_path.startswith("/etc/"):
            return f"files/etc/{file_path.split('/etc/', 1)[1]}"
        if file_path.startswith("/usr/local/"):
            return f"files/usr/local/{file_path.split('/usr/local/', 1)[1]}"
        if file_path.startswith("/usr/"):
            return f"files/usr/{file_path.split('/usr/', 1)[1]}"
        if file_path.startswith("/opt/"):
            return f"files/opt/{file_path.split('/opt/', 1)[1]}"
        if file_path.startswith("/root/"):
            return "Use Ansible to configure root user files (playbooks/imports/play-*.yml)"
        if file_path.startswith("/home/"):
            return "Use Ansible to configure user home directory files (playbooks/imports/play-*.yml)"
        return "files/[appropriate-subdirectory]/"
