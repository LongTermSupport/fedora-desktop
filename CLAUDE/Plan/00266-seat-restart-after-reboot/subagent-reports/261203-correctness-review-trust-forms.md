# Correctness and security review: trusted-remote forms (1c0eb7ebe..5d815bc7b)

Scope: `src-go/internal/gitx/trusted.go`, `promptfetch.go`, the play's assert in
`playbooks/imports/play-git-configure-and-tools.yml`, and the tests. Worktree: `<worktree>`.
`go test -p 2 -count=1 ./internal/gitx/` passes on git 2.47.3. Experiments ran under
`<worktree>/untracked/scratch/credexp/`.

## Finding 1 (important): an org/name\* https entry wipes the logins of earlier entries in the same org

`scopedHelpers` emits the host's helper list once for each entry's scope, with each entry's own
`credentialGate`. It keeps the host's empty `credential.*.helper` values as they are. An empty
value is a reset, and git applies it across every helper collected so far, whichever key that
helper came from. `gh auth setup-git` writes exactly this pair:
`credential.https://github.com.helper=` (empty) followed by `!gh auth git-credential`.

The scope of an `org/name*` entry (`https://host/org/`) is wider than what its gate admits. So
when an `org/name*` entry comes later in the list, its reset clears the gated helpers of any
earlier entry whose scope also matches the request. Its own gate then refuses the request, and
git gives no login at all.

Concrete cases:

- The play writes the default `https://github.com/<owner>/` lines first. Suppose the owner adds
  `https://github.com/<owner>/tool*` to `git_trusted_remotes`. Then every other repository of
  `<owner>` (for example `<owner>/x.git`) loses its https login, although the default dir entry
  trusts it.
- Two entries `https://example.com/beta/tool*` and `https://example.com/beta/app*`: `beta/tool-x`
  gets no login. Only the last one listed works.
- The same happens to an exact `org/r` entry listed before a later `org/name*` entry.

Reproduced with real git `credential fill`. The keys were
`K=credential.https://example.com/beta/.helper`, set in order to `""`, `gate(tool)`, `""`,
`gate(app)`:

- `beta/tool-x` gave `fatal: could not read Username`.
- `beta/app-y` was answered.
- Without the empty values, both are answered.

The code before this change did not have this problem: its helpers were ungated, so the last
surviving helper answered for any request whose scope matched. G9 does not catch it because
`patternList` puts each form in its own org, and its host helpers include no reset.

Fix directions:

- Give each host helper one gate per host that admits the union of all entries, emitted once
  (not once per entry).
- Or apply the host's resets when building the list, so that no empty value is emitted after
  the command-scope reset.

Add a G9 case with a reset in the host helpers and two overlapping entries in one org.

## Checked and sound

- **Shell quoting.** Entry text reaches the gates only through `shellword.Quote`, which leaves
  only `[A-Za-z0-9_@%+=:,./-]` unquoted, so no glob characters are left bare. In the ssh gate,
  `uploadPackWord` escapes `'` the way git does. Request fields come in through `$(cat)`/`grep`
  into variables that are only ever compared, never evaluated. A newline in a credential field
  makes git die before any helper runs.
- **Pattern matching.**
  - `org/name` admits only `name` and `name.git`.
  - `org/name*` admits only names in one segment: the `*/*` case falls through without
    `return 0`.
  - `org/*` admits any depth.
  - A sibling org with the same prefix is never matched. `*..*` refuses `..` everywhere, after
    git has URL-decoded the path.
  - G8 and G9 cover the near misses.
- **Git protocol.**
  - git runs a `!` helper as `sh -c '<value> get|store|erase'`, so `gitx_cred get` reaches the
    real helper as `"$@"`.
  - Bare names map to `git credential-<name>` and absolute paths run as they are, matching
    git's `credential_do`.
  - Real fetch over HTTP (local 401 server): git sends `path=beta/tool.git`, which is the repo
    base and not `/info/refs`, with useHttpPath. The gate admitted it, and it refused
    `beta/tool/sub.git` and `beta/other.git`.
  - get and erase reached the helper with `path=` removed and `capability[]`/`wwwauth[]` kept,
    so host-keyed store/cache/gh behave as before.
  - The command-scope `credential.useHttpPath=true` comes last in git's config order (credential
    uses `select_all`, so later values win), so a checkout's URL-scoped `useHttpPath=false`
    cannot outrank it. Even if it did, `path` would be missing and the gate would refuse
    (fail-closed).
- **FetchUnattended** keeps only the reset; `httpsSkipped` only adds to the error message.

## Minor (fail-closed; nits)

- The gate compares `host=` literally. An entry with an explicit default port
  (`https://h:443/...`), or with a different host case, matches the URL scope but is refused by
  the gate. The play's regex allows `:port`.
- Through the list file directly, gitx accepts entries that the play refuses or that can never
  match: `https://host/` (an exact empty path, near-nothing rather than an error), single-segment
  or deeper paths, and `org/..*` / `a../x` (accepted, then always refused by `*..*`). There is no
  security impact.
- Behaviour changes, intended and documented in the journal and `meta-deploy.list`, that will
  stop some previously trusted remotes from working:
  - The default org list is now admin-only.
  - An older `org/` entry in `git_trusted_remotes` now fails the play.
  - The prompt fetch gives https remotes no login.
