## 19:34 · correction · 17:15 — clean-paste keybinding after the rename

Correction to Task 2.4 (8d076477d): the `clean-paste` rename broke Ctrl+Alt+V in two ways.
register-shortcut.py found its GNOME keybinding slot only by command == CP_BINARY, so after the
rename the existing slot (running ~/.local/bin/clean-paste) was not found: the play added a
second slot on the same binding and left the old slot pointing at the removed file. And the
registrar writes through `dbus-run-session`, so the logged-in GNOME session is not told of the
change and runs the old command until the next login.

Fix: find_slot also matches CP_FORMER_BINARY (the play passes the old path), so the old slot is
rewritten in place; tests/helpers/clean_paste/test_register_shortcut.py was red without it (no
find_slot) and is green with it. The old name stays one release as a forwarding shim, with its
class-table row, for Task 3.3 to remove. This fix must reach F44 before any host run of the
Task 2.4 rename.
