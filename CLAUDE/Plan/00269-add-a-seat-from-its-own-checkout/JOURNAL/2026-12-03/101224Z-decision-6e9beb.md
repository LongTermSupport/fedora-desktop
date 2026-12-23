## 10:12 · decision · T4.1 — two LXC seats of one role: both (A) and (B), built

Decision (the coordinator's, recorded here): two LXC seats of one team and role placed for one
checkout are told apart by BOTH ways of the write-up, (A) and (B), never by seat number (R90).

- (B), for pipes and scripts with no terminal (the renewal pipe runs over ssh): `--newest` or
  `--oldest` takes the seat placed last or first. Placed means its seat.json's issue time, which a
  renewal moves on: nothing in the container keeps a first-placement time, so a renewed seat
  becomes the newest. Of two issued at one instant, the lower seat number counts first (never
  shown).
- (A), at a terminal: a numbered menu on stderr (ui.Lines; stdout stays the handle) offers each
  seat in the launch chooser's words, `seatchoice.Row` (role, when it last ran from the seat's
  conversation.json, its conversation's first prompt from the transcript under `~/.claude` or
  `CLAUDE_CONFIG_DIR`) plus when it was placed. The menu key is the menu's, not a seat number.
- Neither and no terminal: refused (ambiguous-member), listing the same rows and naming both ways.
  The rows hold a person's prompt, which no exits fill could carry; `exits.Said` is the new fill
  (printable UTF-8, no control, 1-256 bytes).
- `guest remove` takes `--checkout` with `--role`, `--newest`, `--oldest` and the same choosing,
  identified off-host. `--key` is kept, in a one-of group with `--checkout`, as the host play's way
  (`lxccmd` gives every keyed op `--key`; the play knows the exact seat, so choosing would only
  risk the wrong one); `--role`/`--newest`/`--oldest` with `--key` is refused as usage.

Red then green: `guest/pick_test.go` (three tests) red on the stubbed API (no order taken, the old
"nothing yet names one" refusal, no rows); `cli` red with "has no flag --newest" and "has no flag
--checkout"; `exits` red on the undefined `Said`. All green after.

No defect class: this is new behaviour. The image now builds `internal/ui`, `internal/transcript`
and `internal/teams/seatchoice` into teamchat (image-source-paths regenerated; container 2.84.550).

Tooling: the write-outside-project hook judged `../untracked/scratch/x` from `/workspace`, not from
the command's own `cd` into the worktree, and blocked a write inside the repository.
