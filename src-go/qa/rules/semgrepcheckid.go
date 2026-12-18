package rules

import (
	"go/ast"
	"go/constant"
	"go/types"
	"reflect"
	"strconv"
	"strings"

	"golang.org/x/tools/go/analysis"
)

// semgrepCheckIDKey is the key of semgrep's JSON report that names the rule a finding is of.
const semgrepCheckIDKey = "check_id"

// semgrepReportPkg owns semgrep's report, and semgrepRuleAccessor is its one reader of the key.
const (
	semgrepReportPkg    = "internal/semgrepreport"
	semgrepRuleAccessor = "Result.Rule"
)

const semgrepCheckIDMessage = "semgrep's raw check_id read outside semgrepreport.Result.Rule (project_semgrep_check_id); call r.Rule(), the rule's own id under every --config form"

// SemgrepCheckID holds the reading of semgrep's raw check_id to semgrepreport's one accessor.
var SemgrepCheckID = &analysis.Analyzer{
	Name: "project_semgrep_check_id",
	Doc: `project_semgrep_check_id flags, in every package (test files included), a read of semgrep's
raw check_id anywhere but semgrepreport's Result.Rule:

- a selector of a struct field that encoding/json fills from the key check_id (a json tag naming
  it, with or without options, or a tagless field whose name folds onto it, such as Check_ID),
  directly, through a pointer or promoted from an embedded struct;
- the declaration of such a field outside package semgrepreport (a second decoder of the key);
- an index of a string-keyed map by a constant "check_id" that is not the target of an
  assignment.

Building a result (a composite literal naming the field or the key), writing the key into a
map, and a field of that name decoding another key are not flagged.

semgrep qualifies check_id with the dotted directory of the --config path, relative to the
working directory, or absolute when the config is outside it, unless --no-rewrite-rule-ids is
passed. The raw value therefore names one rule differently on every machine and invocation, and
carries the checkout's path into what a person reads (issue #646: qa-changed printed
home.runner.work.fedora-desktop.fedora-desktop..semgrep.<rule>). A comparison of the raw value
with a rule's id holds only for the invocation it was written against.

Not caught: a read through reflection, a json.RawMessage or a generic JSON walker, a key held
in a variable, and a report read by a program in another language.

How to fix: decode the report with semgrepreport.Decode (or into semgrepreport.Result) and name
a finding's rule with r.Rule(), which is the rule's own id whatever --config form found it.`,
	Run:        perPass(runSemgrepCheckID),
	ResultType: noResultType,
}

func runSemgrepCheckID(pass *analysis.Pass) {
	owner := ownedBy(pass.Pkg.Path(), semgrepReportPkg)
	for _, f := range pass.Files {
		written := mapIndexTargets(f)
		for _, decl := range f.Decls {
			if owner && funcName(decl) == semgrepRuleAccessor {
				continue
			}
			ast.Inspect(decl, func(n ast.Node) bool {
				if semgrepCheckIDRead(pass, n, owner, written) {
					pass.Reportf(n.Pos(), semgrepCheckIDMessage)
				}
				return true
			})
		}
	}
}

// semgrepCheckIDRead is whether n reads check_id, or (outside the owner) declares a field that
// decodes it.
func semgrepCheckIDRead(pass *analysis.Pass, n ast.Node, owner bool, written map[*ast.IndexExpr]bool) bool {
	switch n := n.(type) {
	case *ast.SelectorExpr:
		return selectsCheckIDField(pass, n)
	case *ast.Field:
		return !owner && declaresCheckIDField(n)
	case *ast.IndexExpr:
		return !written[n] && indexesCheckIDKey(pass, n)
	}
	return false
}

// selectsCheckIDField is whether sel selects a struct field encoding/json fills from check_id.
func selectsCheckIDField(pass *analysis.Pass, sel *ast.SelectorExpr) bool {
	selection := pass.TypesInfo.Selections[sel]
	if selection == nil || selection.Kind() != types.FieldVal {
		return false
	}
	t := selection.Recv()
	path := selection.Index()
	for i, idx := range path {
		st, ok := derefUnder(t).(*types.Struct)
		if !ok || idx >= st.NumFields() {
			return false
		}
		if i == len(path)-1 {
			return decodesCheckID(st.Field(idx).Name(), st.Tag(idx))
		}
		t = st.Field(idx).Type()
	}
	return false
}

// derefUnder is t's underlying type, through one pointer.
func derefUnder(t types.Type) types.Type {
	if p, ok := t.Underlying().(*types.Pointer); ok {
		return p.Elem().Underlying()
	}
	return t.Underlying()
}

// declaresCheckIDField is whether a struct field declaration decodes check_id.
func declaresCheckIDField(f *ast.Field) bool {
	tag := ""
	if f.Tag != nil {
		unquoted, err := strconv.Unquote(f.Tag.Value)
		if err != nil {
			return false
		}
		tag = unquoted
	}
	for _, name := range f.Names {
		if decodesCheckID(name.Name, tag) {
			return true
		}
	}
	return false
}

// decodesCheckID is whether encoding/json fills a field of this name and tag from check_id: its
// tag names the key, or it has no tag name and its own name folds onto the key.
func decodesCheckID(name, tag string) bool {
	jsonName := strings.Split(reflect.StructTag(tag).Get("json"), ",")[0]
	if jsonName != "" {
		return jsonName == semgrepCheckIDKey
	}
	return strings.EqualFold(name, semgrepCheckIDKey)
}

// indexesCheckIDKey is whether ix indexes a string-keyed map by the constant check_id.
func indexesCheckIDKey(pass *analysis.Pass, ix *ast.IndexExpr) bool {
	m, ok := pass.TypesInfo.TypeOf(ix.X).Underlying().(*types.Map)
	if !ok {
		return false
	}
	if b, isBasic := m.Key().Underlying().(*types.Basic); !isBasic || b.Info()&types.IsString == 0 {
		return false
	}
	tv, ok := pass.TypesInfo.Types[ix.Index]
	return ok && tv.Value != nil && tv.Value.Kind() == constant.String && constant.StringVal(tv.Value) == semgrepCheckIDKey
}

// mapIndexTargets is every index expression f assigns to, which writes the key and reads nothing.
func mapIndexTargets(f *ast.File) map[*ast.IndexExpr]bool {
	targets := map[*ast.IndexExpr]bool{}
	ast.Inspect(f, func(n ast.Node) bool {
		if as, ok := n.(*ast.AssignStmt); ok {
			for _, lhs := range as.Lhs {
				if ix, isIndex := lhs.(*ast.IndexExpr); isIndex {
					targets[ix] = true
				}
			}
		}
		return true
	})
	return targets
}
