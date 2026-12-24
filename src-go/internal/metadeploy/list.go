// Package metadeploy is the meta-deploy command (issue 488): it runs the entries of
// CLAUDE/Plan/meta-deploy.list, in order, each unit's output captured to a log, and prints a
// summary whose exit status is the batch's verdict. The list is written by hand and validated
// whole before anything runs; --only <entry> runs just the named entries and leaves the rest
// queued.
//
// Expectations (M1-M8, M10 and M11 have a test in list_test.go or app_test.go, M9 one in
// scripts/test-meta-deploy.bash, which drives the wrapper):
//
//	M1  The whole list is validated before anything runs: a line that is neither blank, a
//	    whole-line comment nor an entry is refused naming its line; an entry with nothing
//	    runnable behind it is refused.
//	M2  An empty queue prints that there is nothing to run and exits 0.
//	M3  --only <entry> (repeatable, also --only=<entry>) runs just the entries carrying that
//	    name, in list order, and leaves the queue file as it was. The name is the entry's
//	    first word as written in the list, or its whole line (whitespace collapsed); --list
//	    shows the whole line, quoted, beside each entry with words or whose file name differs.
//	M4  An --only name no entry carries is refused with exit 64, before anything runs, naming it
//	    and listing the queued entries; the path alone is refused when two entries share it,
//	    unless one entry's whole line is that bare path, which then runs; both refusals are
//	    reported together. An --only without a name is exit 64 too, and an unknown argument
//	    after an --only value says to quote an entry's line with arguments.
//	M5  Every unit runs with stdin from /dev/null, PLAN_ASSUME_YES, RUN_BASH_OFFER_ISSUE=0 and
//	    RUN_BASH_HEADLESS=0, the owner-steps directory, and without the wrapper's GOFLAGS,
//	    GOTOOLCHAIN and META_DEPLOY_PLAN_ROOT.
//	M6  A plan folder runs triage (non-gating), deploy, triage again (only after a deploy that
//	    passed) and acceptance; acceptance is skipped, and counted bad, when the deploy failed.
//	M7  Exit 2 is COULD NOT ESTABLISH for an acceptance script and a failure for any other unit;
//	    a unit that exited 0 with a process still holding its output has passed, and its log
//	    and its summary row say it left a process holding its output.
//	M8  Every unit's output is teed to a log in the capture directory; the summary names each
//	    unit, counts failed, skipped and non-gating runs, prints the owner's steps last in
//	    file-name order, is written to summary.txt, and the exit status is 1 if any unit is bad.
//	M9  CLAUDE/Plan/meta-deploy.bash is the one way in: it builds this command and execs it.
//	M10 An entry may carry one guard word, when-hostvar=<key>, for a unit only some hosts run: it
//	    runs only when the checkout's host_vars has <key> as a top-level key (any value; the
//	    play's own assert judges it), and is otherwise reported as SKIP (not on this host) and
//	    counted apart from failures, so it does not fail the batch. The word is never passed to
//	    the unit; --list shows it and whether this host runs the entry. An empty key, a key that
//	    is not a variable name, another word starting when- or a second guard is refused naming
//	    its line; a host_vars file that cannot be read or parsed is refused before anything
//	    runs, and is read only when a selected entry carries a guard. --list, which runs
//	    nothing, still validates the list without one (the CCY container's checkout, CI's),
//	    marking each guard "cannot tell here" and saying on stderr why a run would refuse.
//	M11 An entry that would run a plan script whose header (the comment lines it opens with) says
//	    it is "never queued in meta-deploy", any case, is refused naming its line and the script:
//	    such a script asks the owner something and is run by hand (issue #707). A plan folder is
//	    judged by the scripts it runs, not by its other scripts.
package metadeploy

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/LongTermSupport/lts-agentic-go-kit/fsx"
)

var (
	blankOrComment = regexp.MustCompile(`^\s*(#.*)?$`)
	entryName      = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*(/[A-Za-z0-9][A-Za-z0-9._-]*)*$`)
	unitName       = regexp.MustCompile(`^(playbooks/.+\.yml|[^/]+/[^/]+\.bash|changed-plays(-[A-Za-z0-9][A-Za-z0-9._-]*)?)$`)
)

const changedPlays = "changed-plays"

// hostVarsFile is the checkout's host_vars, from its root: what a when-hostvar= guard reads.
const hostVarsFile = "environment/localhost/host_vars/localhost.yml"

const guardPrefix = "when-hostvar="

// hostVarName is an Ansible variable name, the only kind of key a guard can name.
var hostVarName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// takeGuard is words without its guard word, and the host_vars key that word names (M10). Every
// word starting with when- is a guard word, so a mistyped one is refused, never passed to the unit
// as an argument.
func takeGuard(words []string) (kept []string, guard string, err error) {
	for _, w := range words {
		if !strings.HasPrefix(w, "when-") {
			kept = append(kept, w)
			continue
		}
		key, ok := strings.CutPrefix(w, guardPrefix)
		switch {
		case !ok:
			return nil, "", fmt.Errorf("unknown guard word %s: the one guard word is %s<host_vars key>", w, guardPrefix)
		case guard != "":
			return nil, "", fmt.Errorf("more than one guard word (%s%s and %s): an entry takes one", guardPrefix, guard, w)
		case key == "":
			return nil, "", fmt.Errorf("%s names no host_vars key", guardPrefix)
		case !hostVarName.MatchString(key):
			return nil, "", fmt.Errorf("%s is not a host_vars variable name (letters, digits and _, not starting with a digit)", key)
		}
		guard = key
	}
	return kept, guard, nil
}

// isChangedPlays is whether name is the changed-plays entry or one of its suffixed copies
// (changed-plays-after-pin): the list may run the checkout's changed plays more than once, each
// at its place in the queue, and a name is how --only picks one, so no two may be alike.
func isChangedPlays(name string) bool {
	return name == changedPlays || strings.HasPrefix(name, changedPlays+"-")
}

// Entry is one queued run: its name as written in the list, the words after it, and what it
// runs. A plan folder runs its triage, deploy and acceptance scripts; any other entry is one
// executable unit.
type Entry struct {
	Name  string
	Words []string
	Path  string
	// Line is the entry's whole line as listed, its words joined by one space; --only takes it
	// as well as Name.
	Line string
	// Guard is the host_vars key a when-hostvar= word names, or "" for an entry every host runs.
	Guard string
	// dir is true when Path is a plan folder.
	dir bool
}

// IsPlanFolder reports whether the entry is a plan folder, not one script or playbook.
func (e Entry) IsPlanFolder() bool { return e.dir }

// ReadList reads and validates the whole list at listFile. A line that is neither blank, a
// comment nor an entry is an error naming its line, and so is an entry with nothing runnable
// behind it: a green run that deployed less than the list says is worse than a refusal.
func ReadList(listFile, planRoot, repoRoot string) ([]Entry, error) {
	body, err := os.ReadFile(listFile)
	if err != nil {
		return nil, fmt.Errorf("cannot read the queue %s: %w", listFile, err)
	}
	var entries []Entry
	seen := map[string]int{} // an entry's whole line, to the line it first stood on
	for i, line := range strings.Split(string(body), "\n") {
		if blankOrComment.MatchString(line) {
			continue
		}
		e, err := parseEntry(line, planRoot, repoRoot)
		if err != nil {
			return nil, fmt.Errorf("%s line %d: %w", listFile, i+1, err)
		}
		if first, dup := seen[e.Line]; dup {
			return nil, fmt.Errorf("%s: duplicate entry %s (lines %d and %d): --only could not tell them apart and the unit would run twice; delete the repeat, or for a repeated changed-plays give it a suffix (changed-plays-<why>)", listFile, e.Line, first, i+1)
		}
		seen[e.Line] = i + 1
		if err := e.runnable(); err != nil {
			return nil, fmt.Errorf("%w. Fix %s", err, listFile)
		}
		if err := e.queueable(); err != nil {
			return nil, fmt.Errorf("%s line %d: %w", listFile, i+1, err)
		}
		entries = append(entries, e)
	}
	return entries, nil
}

func parseEntry(line, planRoot, repoRoot string) (Entry, error) {
	words := strings.Fields(line)
	name := words[0]
	rest, guard, err := takeGuard(words[1:])
	if err != nil {
		return Entry{}, err
	}
	bad := !entryName.MatchString(name) || strings.Contains(line, "#")
	if !bad && (strings.Contains(name, "/") || isChangedPlays(name)) {
		bad = !unitName.MatchString(name) || (len(rest) > 0 && !strings.HasPrefix(name, "playbooks/"))
	}
	if bad {
		return Entry{}, fmt.Errorf("is not an entry: %s (an entry is a plan folder named as it sits in CLAUDE/Plan/, without CLAUDE/Plan/ in front, with optional triage words, a playbooks/ path with optional ansible-playbook arguments such as --tags, <plan folder>/<script>.bash or changed-plays alone (a repeat is named changed-plays-<why>); a comment is a whole line starting with #)", line)
	}
	e := Entry{Name: name, Words: rest, Path: filepath.Join(planRoot, name), Line: strings.Join(words, " "), Guard: guard}
	switch {
	case strings.HasPrefix(name, "playbooks/"):
		e.Path = filepath.Join(repoRoot, name)
	case isChangedPlays(name):
		// The checkout's own run.bash, asked for every play changed since it ran here; which
		// plays is decided when the entry runs, after the entries above it.
		e.Path = filepath.Join(repoRoot, "run.bash")
		e.Words = []string{"--changed", "--yes"}
	}
	info, found, err := lookAt(e.Path)
	if err != nil {
		return Entry{}, err
	}
	e.dir = found && info.IsDir()
	return e, nil
}

// lookAt is the file at path and true, or false when nothing is there (or a name above it is a
// file); a path that cannot be looked at (a loop, no permission above it) is an error, never
// absence.
func lookAt(path string) (os.FileInfo, bool, error) {
	info, err := os.Stat(path)
	if err != nil {
		if fsx.Absent(err) {
			return nil, false, nil
		}
		return nil, false, fmt.Errorf("cannot look at %s: %w", path, err)
	}
	return info, true, nil
}

// present is whether anything is at path; see lookAt for a path that cannot be looked at.
func present(path string) (bool, error) {
	_, found, err := lookAt(path)
	return found, err
}

// executable is whether path is a file with an execute bit; see lookAt for a path that cannot be
// looked at.
func executable(path string) (bool, error) {
	info, found, err := lookAt(path)
	if err != nil || !found {
		return false, err
	}
	return info.Mode()&0o111 != 0, nil
}

func (e Entry) runnable() error {
	ok, err := executable(e.Path)
	if err != nil {
		return err
	}
	if !ok {
		return errors.New(e.nothingRunnable())
	}
	if e.dir {
		for _, s := range planScripts {
			ok, err := executable(filepath.Join(e.Path, s))
			if err != nil {
				return err
			}
			if ok {
				return nil
			}
		}
		return errors.New(e.nothingRunnable())
	}
	return nil
}

// planScripts are the scripts a plan folder entry runs, those of them that are executable.
var planScripts = []string{"deploy.bash", "acceptance.bash", "triage.bash"}

// neverQueued is how an owner-run tool's header says what it is: a script that asks the owner
// something is never queued in meta-deploy (CLAUDE/AgentNotes.md, issue #707).
var neverQueued = regexp.MustCompile(`(?i)\bnever queued in meta-deploy\b`)

// queueable refuses an entry that would run a plan script whose header says it is never queued
// (M11): meta-deploy runs unattended, and that script asks the owner something.
func (e Entry) queueable() error {
	if strings.HasPrefix(e.Name, "playbooks/") || isChangedPlays(e.Name) {
		return nil
	}
	scripts := []string{e.Path}
	if e.dir {
		scripts = nil
		for _, s := range planScripts {
			p := filepath.Join(e.Path, s)
			ok, err := executable(p)
			if err != nil {
				return err
			}
			if ok {
				scripts = append(scripts, p)
			}
		}
	}
	for _, p := range scripts {
		says, err := saysNeverQueued(p)
		if err != nil {
			return err
		}
		if says {
			return fmt.Errorf("%s says it is never queued in meta-deploy (its header): it asks the owner something, so it is run by hand at a terminal. Take its entry out of the list and hand over its one line instead", p)
		}
	}
	return nil
}

// saysNeverQueued is whether the script at path says so in its header, the comment lines it
// opens with (its shebang among them); the first line that is not a comment ends the header.
func saysNeverQueued(path string) (bool, error) {
	body, err := os.ReadFile(path)
	if err != nil {
		return false, fmt.Errorf("cannot read %s to see whether it says it is never queued: %w", path, err)
	}
	for line := range strings.SplitSeq(string(body), "\n") {
		if !strings.HasPrefix(line, "#") {
			return false, nil
		}
		if neverQueued.MatchString(line) {
			return true, nil
		}
	}
	return false, nil
}

func (e Entry) nothingRunnable() string {
	return fmt.Sprintf("nothing runnable at %s: a plan folder needs an executable triage.bash, deploy.bash or acceptance.bash (it may have been archived into Completed/ or renamed), an entry may also be an executable playbook or plan script", e.Path)
}

// Select is the entries named by only, in list order; with no names it is every entry. A name is
// an entry's path, or its whole line as listed (whitespace collapsed); a whole line wins. A name
// no entry carries is refused, listing the queued entries, so a typo never reads as a run that
// did less than asked; so is a path alone that two entries share, unless one entry's whole line
// is that bare path, which then runs.
func Select(entries []Entry, only []string) ([]Entry, error) {
	if len(only) == 0 {
		return entries, nil
	}
	linesOf := map[string][]string{}
	isLine := map[string]bool{}
	var lines []string
	for _, e := range entries {
		if !isLine[e.Line] {
			lines = append(lines, e.Line)
			linesOf[e.Name] = append(linesOf[e.Name], e.Line)
		}
		isLine[e.Line] = true
	}
	var unknown, shared []string
	want := map[string]bool{}
	for _, n := range only {
		n = strings.Join(strings.Fields(n), " ")
		switch {
		case isLine[n]:
			want[n] = true
		case len(linesOf[n]) == 1:
			want[linesOf[n][0]] = true
		case len(linesOf[n]) > 1:
			shared = append(shared, fmt.Sprintf("%s is the path of more than one entry; name one by its whole line:\n  %s", n, strings.Join(linesOf[n], "\n  ")))
		default:
			unknown = append(unknown, n)
		}
	}
	if len(unknown) > 0 && len(lines) == 0 {
		return nil, fmt.Errorf("--only %s: the queue is empty, so there is no entry to run", strings.Join(unknown, ", "))
	}
	var refusals []string
	if len(unknown) > 0 {
		refusals = append(refusals, fmt.Sprintf("--only names no queued entry: %s. A name is an entry's path, optionally followed by its arguments (a plan folder's triage words) exactly as listed. The queued entries are:\n  %s", strings.Join(unknown, ", "), strings.Join(lines, "\n  ")))
	}
	for _, s := range shared {
		refusals = append(refusals, "--only "+s)
	}
	if len(refusals) > 0 {
		return nil, errors.New(strings.Join(refusals, "\n"))
	}
	var picked []Entry
	for _, e := range entries {
		if want[e.Line] {
			picked = append(picked, e)
		}
	}
	return picked, nil
}
