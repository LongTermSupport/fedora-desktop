## 16:51 · action · —

Task 1.2, checkout-reading tests, `internal/teamchat/host/lxc/unit`: the maintenance-command test (issue #531) read the LXC seat document in `docs/` from inside a teamchat package. It moves to `internal/checkoutguards` (stays group) and uses `unit.Render`, `unit.Session` and `paths` through their exported API, with its session built there; no code of the package changes. The document is v1's by name (`v1names.LXCSeatDoc`), so the test goes when that document does.
