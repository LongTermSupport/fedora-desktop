# Unit Q kit move: edits made by a program

The rule for an edit made by a program: it is written with the editor, proved on a copy, its result
is read whole and each changed file is put to the guards, and only then is it run on the real tree.

## Step 2, the rules

Three programs, each run once with the folder `src-go/qa/rules` as its argument. **All three broke
the rule**: they ran on the work tree and not on a copy first, and the second and third were written
from the shell and not with the editor. Put right before the commit: the whole diff was read, and
each of the 15 changed or new files was put to the guards, one at a time (0 refused, 0 not judged).
Two over-long comment lines the first program left were wrapped by hand. All other files of the step
were written with the editor.

### Program 1, written with the editor

It wires the reading of `CutShort` into `runnerverdictdropped.go`, adds the kit's row to `table.go`
and its cases to `rules_test.go`.

```python
"""Teach runnerverdictdropped.go and table.go the kit's runner: python3 -I x-kit2.py <rules dir>."""

import pathlib
import sys

rules = pathlib.Path(sys.argv[1])


def edit(name, pairs):
    path = rules / name
    text = path.read_text(encoding="utf-8")
    for old, new in pairs:
        if text.count(old) != 1:
            sys.exit(f"{name}: {text.count(old)} matches for {old[:60]!r}")
        text = text.replace(old, new)
    path.write_text(text, encoding="utf-8")


edit(
    "runnerverdictdropped.go",
    [
        (
            "read of the Code of a qa runner\nResult (qa/internal/proc) in a function that does not also read both of that Result's runner\nverdicts, TimedOut and Leftover. Returning",
            "read of the Code of a qa runner\nResult (qa/internal/proc, or the kit's qakit/proc) in a function that does not also read both of\nthat Result's runner verdicts, TimedOut and Leftover, or ask the kit's CutShort first. Returning",
        ),
        (
            "\nNot caught: the kit's execx,",
            "\nThe kit's CutShort answers for both verdicts, and counts only where it decides: a Code read is\njudged when it is reached only after CutShort answered nil for that run, as after\n\"if err := res.CutShort(); err != nil { return err }\". An answer thrown away, printed, taken from\nanother run or asked too late is reported. A function that returns the Result only with its answer\n(after such a check, or \"return res, res.CutShort()\") has judged it for its callers.\n\nNot caught: the kit's execx,",
        ),
        (
            "\nHow to fix: before reading res.Code, treat res.TimedOut and res.Leftover as a failure of the\ncommand, an error naming which, never a status;",
            "\nHow to fix: before reading res.Code, treat res.TimedOut and res.Leftover as a failure of the\ncommand, an error naming which (the kit's res.CutShort() is that error), never a status;",
        ),
        (
            "\tfor _, u := range collectResultUses(pass, fd.Body).byKey {\n\t\tif u.returned && u.leftover && u.timedOut {\n\t\t\tpass.ExportObjectFact(fn, &judgesRunFact{})\n\t\t\treturn\n\t\t}\n\t}\n}",
            "\tuses := collectResultUses(pass, fd.Body)\n\tjudges := handsOnAsked(pass, uses, fd)\n\tfor _, u := range uses.byKey {\n\t\tjudges = judges || (u.returned && u.leftover && u.timedOut)\n\t}\n\tif judges {\n\t\tpass.ExportObjectFact(fn, &judgesRunFact{})\n\t}\n}",
        ),
        (
            "// exportJudgesRun marks fd when it returns a Result whose two verdicts it reads.",
            "// exportJudgesRun marks fd when it returns a Result whose two verdicts it reads, or hands one on\n// only with CutShort's answer.",
        ),
        (
            "\tmoved map[token.Pos]token.Pos\n}\n",
            "\tmoved map[token.Pos]token.Pos\n\t// spans are the parts of the function reached only after a CutShort answered nil.\n\tspans []cutShortSpan\n}\n",
        ),
        (
            '\treturn fmt.Sprintf("%s#%d", base, since)\n}\n',
            '\treturn resultKeyAt(base, since)\n}\n\n// resultKeyAt is the key of the value base is given by the assignment at pos.\nfunc resultKeyAt(base string, pos token.Pos) string { return fmt.Sprintf("%s#%d", base, pos) }\n',
        ),
        (
            '\t\t\tall = append(all, fmt.Sprintf("%s#%d", base, at))\n',
            "\t\t\tall = append(all, resultKeyAt(base, at))\n",
        ),
        (
            "\t\tif span[0] <= a && a < span[1] && span[0] <= b && b < span[1] {\n",
            "\t\tif inSpan(span, a) && inSpan(span, b) {\n",
        ),
        (
            "\t\tmoved:    map[token.Pos]token.Pos{},\n\t}\n",
            "\t\tmoved:    map[token.Pos]token.Pos{},\n\t\tspans:    cutShortSpans(pass, body),\n\t}\n",
        ),
        (
            "\t\tmarkRead(uses.of(key), sel)\n",
            '\t\tif sel.Sel.Name == "Code" && uses.notCutShort(base, key, sel.X.Pos()) {\n\t\t\tcontinue\n\t\t}\n\t\tmarkRead(uses.of(key), sel)\n',
        ),
    ],
)
edit(
    "table.go",
    [
        (
            "// kitHome is owner's package path in kitModule, when owner is a kit unit or a package below one.\nfunc kitHome(owner string) (string, bool) {\n",
            '// kitTwins is kitHomes for a package that is still here while its callers move to the kit\'s: a rule\n// about it holds for both. Its row moves to kitHomes in the commit that deletes it here.\nvar kitTwins = map[string]string{"qa/internal/proc": "qakit/proc"}\n\n// kitHome is owner\'s package path in kitModule, when owner is a kit unit or a package below one.\nfunc kitHome(owner string) (string, bool) {\n\tif twin, ok := kitTwins[owner]; ok {\n\t\treturn kitModule + "/" + twin, true\n\t}\n',
        ),
    ],
)
edit(
    "rules_test.go",
    [
        (
            '\t\t{"github.com/other/kit/execx", "internal/execx", false},\n',
            '\t\t{"github.com/other/kit/execx", "internal/execx", false},\n\t\t{kitModule + "/qakit/proc", "qa/internal/proc", true},\n\t\t{kitModule + "/qakit/process", "qa/internal/proc", false},\n\t\t{kitModule + "/proc", "qa/internal/proc", false},\n\t\t{"github.com/other/kit/qakit/proc", "qa/internal/proc", false},\n',
        ),
    ],
)
```

### Program 2, written from the shell

It renames a constant of `runnercutshort.go` that clashed with one in `table.go`, and ends
`runnerverdictdropped_test.go` with one newline.

```python
import pathlib
import re
import sys

rules = pathlib.Path(sys.argv[1])
p = rules / "runnercutshort.go"
t = p.read_text(encoding="utf-8")
t, n = re.subn(r"\bnoResult\b", "answerNoResult", t)
p.write_text(t, encoding="utf-8")
q = rules / "runnerverdictdropped_test.go"
q.write_text(q.read_text(encoding="utf-8").rstrip("\n") + "\n", encoding="utf-8")
print(n)
```

### Program 3, written from the shell

It replaces two `switch` statements of `runnercutshort.go` that the linter wanted exhaustive.

```python
import pathlib
import sys

p = pathlib.Path(sys.argv[1]) / "runnercutshort.go"
t = p.read_text(encoding="utf-8")
for old, new in [
    (
        """		switch e.Op {
		case token.LAND, token.LOR:
			// Only "both true" and "both false" say something of each side.
			if (e.Op == token.LAND) == value {
				return append(f.nilWhen(e.X, value, binds), f.nilWhen(e.Y, value, binds)...)
			}
		case token.EQL, token.NEQ:
			if (e.Op == token.EQL) == value {
				return f.comparedWithNil(e, binds)
			}
		}
""",
        """		both, equal := token.LOR, token.NEQ
		if value {
			both, equal = token.LAND, token.EQL
		}
		if e.Op == both {
			// Only "both true" and "both false" say something of each side.
			return append(f.nilWhen(e.X, value, binds), f.nilWhen(e.Y, value, binds)...)
		}
		if e.Op == equal {
			return f.comparedWithNil(e, binds)
		}
""",
    ),
    (
        """			switch returnedAnswer(pass, uses, ret, stack) {
			case answerGiven:
				asked = true
			case answerMissing:
				silent = true
			}
""",
        """			answer := returnedAnswer(pass, uses, ret, stack)
			asked = asked || answer == answerGiven
			silent = silent || answer == answerMissing
""",
    ),
]:
    if t.count(old) != 1:
        sys.exit("no single match")
    t = t.replace(old, new)
p.write_text(t, encoding="utf-8")
```

## Step 4, the import paths of `proc`

One program, this repository's own `src-go/cmd/go-import-rewrite`, run from `src-go/`:

```bash
go run ./cmd/go-import-rewrite --root qa \
    --map github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/proc=github.com/LongTermSupport/lts-agentic-go-kit/qakit/proc
```

It was run on a copy first, then once on the real tree. 256 files changed, each by its import line
only. Each was put to the guards, one at a time: 0 refused, 0 not judged. The real tree's files are
byte for byte the copy's.

## Step 5, `cmdmain`, `cmdmaintest` and the old names

Two programs, each run on a copy first, then once on the real tree. Together they changed 130 files.
Each was put to the guards, one at a time: 0 refused, 0 not judged. The real tree's files are byte
for byte the copy's, but for `changed/classify_test.go` and `changed/walkers_test.go`, which were
then edited by hand.

### Program 1

`go-import-rewrite` again, for the two packages in one run:

```bash
go run ./cmd/go-import-rewrite --root qa \
    --map github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/cmdmain=github.com/LongTermSupport/lts-agentic-go-kit/qakit/cmdmain \
    --map github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/cmdmaintest=github.com/LongTermSupport/lts-agentic-go-kit/qakit/cmdmaintest
```

### Program 2, written with the editor

It takes the two deleted packages out of the globs of `scripts/qa-routing.tsv` and adds the checks
they ran to the row of the module's `go.mod` and `go.sum`, where a new kit version arrives. It takes
the checkout as its argument.

```python
import pathlib
import sys

GONE = {"src-go/qa/internal/cmdmain/*", "src-go/qa/internal/proc/*"}
KIT = "src-go/qa/go.mod,src-go/qa/go.sum"

path = pathlib.Path(sys.argv[1]) / "scripts" / "qa-routing.tsv"
rows = [line.split("\t") for line in path.read_text().split("\n")]
moved = set()
for row in rows:
    if len(row) < 3 or row[0].startswith("#"):
        continue
    globs = row[1].split(",")
    kept = [glob for glob in globs if glob not in GONE]
    if len(kept) == len(globs):
        continue
    if not kept:
        sys.exit(f"nothing left of the row {row}")
    moved.update(row[2].split(","))
    row[1] = ",".join(kept)
targets = [row for row in rows if len(row) > 2 and row[1] == KIT]
if len(targets) != 1 or not moved:
    sys.exit(f"{len(targets)} kit rows, {len(moved)} checks moved")
before = set(targets[0][2].split(","))
targets[0][2] = ",".join(sorted(before | moved))
path.write_text("\n".join("\t".join(row) for row in rows))
print(len(moved), "checks,", len(moved - before), "new on the kit's row:", *sorted(moved - before))
```
