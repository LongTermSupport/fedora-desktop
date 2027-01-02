package rules

import (
	"go/ast"
	"path"
	"regexp"
	"strings"

	"golang.org/x/tools/go/analysis"
)

// curlFails is a curl word that makes an HTTP error a failure: --fail, --fail-with-body, or an f in a
// group of short flags before any flag that takes the rest of the word as its value.
var curlFails = regexp.MustCompile(`^(?:--fail|--fail-with-body|-[#0-9aBgGiIjJklLMnNOpqRsSvVZ]*f.*)$`)

// curlWriteOut is a word that ends in --write-out or -w, whose value is the next word.
var curlWriteOut = regexp.MustCompile(`^(?:--write-out|-[#0-9aBgGiIjJklLMnNOpqRsSvVZ]*w)$`)

// curlJoinedStatus is --write-out or -w with a format in the same word that prints the HTTP status.
var curlJoinedStatus = regexp.MustCompile(`(?s)^(?:--write-out=|-[#0-9aBgGiIjJklLMnNOpqRsSvVZ]*w).*%\{(?:http_code|response_code)\}`)

// curlStatus is a format that prints the HTTP status.
var curlStatus = regexp.MustCompile(`%\{(?:http_code|response_code)\}`)

// CurlNoFail holds every curl request to noticing an HTTP error.
var CurlNoFail = &analysis.Analyzer{
	Name: "project_curl_no_fail",
	Doc: `project_curl_no_fail holds a curl request to noticing an HTTP error.

curl exits 0 when a server answers with an HTTP error, so the error page is taken for the answer.

Flagged: an execx.Cmd literal whose Name is the constant curl (or a path ending in it) and whose words
hold neither --fail, --fail-with-body or a short f, nor a --write-out format that prints the HTTP
status. Args held in a variable are read from every value the file gives it; words the rule cannot see
are flagged.

Not caught: a program name built at run time or kept in a table, a flag added on one path only, and a
printed status that nothing reads.

How to fix: add --fail, or print the status with -w '%{http_code}' and judge it.`,
	Run:        perPass(runCurlNoFail),
	ResultType: noResultType,
}

func runCurlNoFail(pass *analysis.Pass) {
	for _, f := range pass.Files {
		for n := range ast.Preorder(f) {
			lit, ok := n.(*ast.CompositeLit)
			if !ok || !isExecxCmd(pass.TypesInfo.TypeOf(lit)) {
				continue
			}
			name, args := curlFields(lit)
			if name == nil || path.Base(constOrEmpty(pass, name)) != "curl" {
				continue
			}
			if !curlNoticesErrors(curlWords(pass, f, args)) {
				pass.Reportf(lit.Pos(), "curl without --fail: an HTTP error exits 0 and its page is taken for the answer; add --fail, or print and judge the HTTP status (project_curl_no_fail)")
			}
		}
	}
}

// curlFields is the Name and the Args a command literal gives, nil for one it does not.
func curlFields(lit *ast.CompositeLit) (name, args ast.Expr) {
	for _, elt := range lit.Elts {
		kv, ok := elt.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		key, ok := kv.Key.(*ast.Ident)
		if !ok {
			continue
		}
		switch key.Name {
		case "Name":
			name = kv.Value
		case "Args":
			args = kv.Value
		}
	}
	return name, args
}

// curlNoticesErrors reports whether words make an HTTP error a failure, or print the HTTP status.
func curlNoticesErrors(words []string) bool {
	for i, word := range words {
		if curlFails.MatchString(word) || curlJoinedStatus.MatchString(word) {
			return true
		}
		if curlWriteOut.MatchString(word) && i+1 < len(words) && curlStatus.MatchString(words[i+1]) {
			return true
		}
	}
	return false
}

// curlWords is every constant string in args, or in the values file gives the variable args names.
func curlWords(pass *analysis.Pass, file *ast.File, args ast.Expr) []string {
	if args == nil {
		return nil
	}
	id, ok := ast.Unparen(args).(*ast.Ident)
	if !ok {
		return constWords(pass, args)
	}
	held := pass.TypesInfo.ObjectOf(id)
	var words []string
	for n := range ast.Preorder(file) {
		var names, values []ast.Expr
		switch n := n.(type) {
		case *ast.AssignStmt:
			names, values = n.Lhs, n.Rhs
		case *ast.ValueSpec:
			for _, name := range n.Names {
				names = append(names, name)
			}
			values = n.Values
		}
		if len(names) != len(values) {
			continue
		}
		for i, name := range names {
			if to, isIdent := name.(*ast.Ident); isIdent && pass.TypesInfo.ObjectOf(to) == held {
				words = append(words, constWords(pass, values[i])...)
			}
		}
	}
	return words
}

func constWords(pass *analysis.Pass, node ast.Expr) []string {
	var words []string
	for n := range ast.Preorder(node) {
		if expr, ok := n.(ast.Expr); ok {
			if s := constOrEmpty(pass, expr); strings.TrimSpace(s) != "" {
				words = append(words, s)
			}
		}
	}
	return words
}
