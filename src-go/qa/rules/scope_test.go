package rules

import (
	"slices"
	"testing"
)

// Every rule of All() and Reporting() has one scope, and every scope row names one of them: a new rule is
// sorted when it is added, so each repository the module splits into knows which rules it takes.
func TestEveryRuleHasOneScope(t *testing.T) {
	rules := slices.Concat(All(), Reporting())
	names := make([]string, 0, len(rules))
	for _, a := range rules {
		names = append(names, a.Name)
		if _, ok := ruleScopes[a.Name]; !ok {
			t.Errorf("%s has no scope in ruleScopes (generic, teamchat, ccy or stays; Plan 00270 Task 1.4)", a.Name)
		}
	}
	for name, s := range ruleScopes {
		if !slices.Contains(names, name) {
			t.Errorf("ruleScopes names %s, which is not a rule of All() or Reporting()", name)
		}
		if s < scopeGeneric || s > scopeStays {
			t.Errorf("%s has no known scope (%d)", name, s)
		}
	}
}

// Each scope is a repository's: the generic rules go to every repository, the rest to one.
func TestRuleScopeNames(t *testing.T) {
	want := map[ruleScope]string{scopeGeneric: "generic", scopeTeamchat: "teamchat", scopeCcy: "ccy", scopeStays: "stays"}
	for s, name := range want {
		if s.String() != name {
			t.Errorf("scope %d is %q, want %q", s, s.String(), name)
		}
	}
	if got := ruleScope(99).String(); got != "scope 99" {
		t.Errorf("an unknown scope reads %q", got)
	}
}
