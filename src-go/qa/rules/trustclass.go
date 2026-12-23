package rules

import (
	"go/ast"
	"go/token"
	"go/types"
	"strconv"

	"golang.org/x/tools/go/analysis"
)

// trustProtoPkg owns the trust classes and the one proof that decides one.
const trustProtoPkg = "internal/teamchat/proto"

// trustClassConsts are proto's names of the two classes of a proven reference.
var trustClassConsts = map[string]bool{"TrustTrusted": true, "TrustExternal": true}

// trustClassWords are the classes' wire spellings, flagged when given to a Trust field.
var trustClassWords = map[string]bool{"trusted": true, "external": true}

// trustField is the field name the literal half of the rule watches.
const trustField = "Trust"

// TrustClassUnproven keeps a reference's trust class to proto's proof of it.
var TrustClassUnproven = &analysis.Analyzer{
	Name: "project_trust_class_unproven",
	Doc: `project_trust_class_unproven forbids a reference's trust class written without its proof.

trusted and external are the two classes of a reference the member's forge check proved
(DESIGN-v2-A 9.3, 13.2); proto.ForgeCheck.Trust() alone decides one. History, which proves
nothing, labelled every reference external, so "not checked" read as a verdict (Plan 00265 R16).

Flagged, under internal/teamchat but outside internal/teamchat/proto, in files that are not
tests: any use of proto.TrustTrusted or proto.TrustExternal (assigned, a composite literal key,
compared, passed); and the string literal "trusted" or "external" given to a field named Trust
(an assignment to x.Trust or a Trust: key).

Not caught: a class spelled as a literal anywhere but a Trust field, a class carried through a
variable of another name, a value copied from another record that was itself unproven.

How to fix: take the class from the proof, ForgeCheck.Trust(); where nothing proved the
reference, say so with proto.TrustUnproven.`,
	Run:        perPass(runTrustClassUnproven),
	ResultType: noResultType,
}

func runTrustClassUnproven(pass *analysis.Pass) {
	if !inTeamchat(pass.Pkg.Path()) || ownedBy(pass.Pkg.Path(), trustProtoPkg) {
		return
	}
	for _, f := range pass.Files {
		if isTestFile(pass, f) {
			continue
		}
		ast.Inspect(f, func(n ast.Node) bool {
			checkTrustNode(pass, n)
			return true
		})
	}
}

// checkTrustNode judges one node: a name of a class constant, or a Trust field given a value.
func checkTrustNode(pass *analysis.Pass, n ast.Node) {
	switch n := n.(type) {
	case *ast.Ident:
		checkTrustConst(pass, n)
	case *ast.KeyValueExpr:
		if key, ok := n.Key.(*ast.Ident); ok && key.Name == trustField {
			checkTrustLiteral(pass, n.Value)
		}
	case *ast.AssignStmt:
		if len(n.Lhs) != len(n.Rhs) {
			return
		}
		for i, lhs := range n.Lhs {
			if sel, ok := lhs.(*ast.SelectorExpr); ok && sel.Sel.Name == trustField {
				checkTrustLiteral(pass, n.Rhs[i])
			}
		}
	}
}

// checkTrustConst reports a use of one of proto's class constants.
func checkTrustConst(pass *analysis.Pass, id *ast.Ident) {
	c, ok := pass.TypesInfo.Uses[id].(*types.Const)
	if !ok || c.Pkg() == nil || !trustClassConsts[c.Name()] || !ownedBy(c.Pkg().Path(), trustProtoPkg) {
		return
	}
	pass.Reportf(id.Pos(), "a trust class (proto.%s) named outside proto: only ForgeCheck.Trust() decides one, after the proof; "+
		"say proto.TrustUnproven where nothing proved the reference (project_trust_class_unproven)", c.Name())
}

// checkTrustLiteral reports a class's wire spelling given to a Trust field.
func checkTrustLiteral(pass *analysis.Pass, e ast.Expr) {
	lit, ok := e.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return
	}
	s, err := strconv.Unquote(lit.Value)
	if err != nil || !trustClassWords[s] {
		return
	}
	pass.Reportf(lit.Pos(), "a trust class (%q) given to a Trust field outside proto: only ForgeCheck.Trust() decides one, after "+
		"the proof; say proto.TrustUnproven where nothing proved the reference (project_trust_class_unproven)", s)
}
