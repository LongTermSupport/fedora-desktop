package changed

import (
	"context"
	"io/fs"
	"os"
	"slices"
	"strings"
	"testing"
)

// censusReads is whether the register census of qa/ansible (probecensus_test.go: censusDirs and
// censusTemplates) reads the repository file rel. The census walks these trees, so no Go source
// names the files and the name scan of goPathMentions cannot see the reader.
func censusReads(rel string) bool {
	if strings.HasPrefix(rel, "files/") {
		return strings.HasSuffix(rel, ".j2")
	}
	return (strings.HasSuffix(rel, ".yml") || strings.HasSuffix(rel, ".yaml")) && !strings.Contains(rel, "/host_vars/")
}

// A probe added to any play, or a read of one, needs a census row, so a change to any file the
// census reads runs the census: go-qa's diff mode sees only src-go/, and a landing whose diff
// holds only a play would otherwise pass and leave the protected line red.
func TestEveryFileTheRegisterCensusReadsIsRoutedToIt(t *testing.T) {
	s := realSession(t)
	kept := s.plan
	defer func() { s.plan = kept }()
	var unrouted []string
	for _, dir := range []string{"playbooks", "tasks", "vars", "environment", "files"} {
		judged := 0
		err := fs.WalkDir(os.DirFS(s.root), dir, func(rel string, d fs.DirEntry, err error) error {
			if err != nil || !d.Type().IsRegular() || !censusReads(rel) {
				return err
			}
			judged++
			s.plan = &plan{checks: map[string]*checkPlan{}, covered: map[string]bool{}}
			if err := s.classify(context.Background(), collected{existing: []string{rel}}); err != nil {
				return err
			}
			if s.plan.checks["go"] == nil || !runsPackage(s.plan, "qa/ansible") {
				unrouted = append(unrouted, rel)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		if judged == 0 {
			t.Errorf("no file under %s was judged: the walk has stopped finding what the census reads", dir)
		}
	}
	if len(unrouted) > 0 {
		t.Errorf("%d files the register census reads are not routed to qa/ansible by scripts/qa-routing.tsv, the first: %v", len(unrouted), unrouted[:min(3, len(unrouted))])
	}
}

func TestCensusReadsIsTheCensussOwnScope(t *testing.T) {
	read := []string{"playbooks/a.yml", "tasks/b.yaml", "files/etc/x.conf.j2"}
	notRead := []string{"files/etc/x.yml", "environment/localhost/host_vars/x.yml", "playbooks/README.md"}
	if slices.ContainsFunc(read, func(p string) bool { return !censusReads(p) }) || slices.ContainsFunc(notRead, censusReads) {
		t.Fatal("censusReads does not match what the census opens")
	}
}
