package rules

import (
	"go/ast"
	"go/types"
	"slices"

	"golang.org/x/tools/go/analysis"
)

// interruptibleWaits are the waits the kernel ends with EINTR when a signal handler runs.
var interruptibleWaits = []string{"Poll", "Ppoll", "Select", "Pselect", "EpollWait"}

// waitPackages are the packages whose functions of those names are the kernel's waits.
var waitPackages = []string{"golang.org/x/sys/unix", "syscall"}

// InterruptedWait forbids a kernel wait whose EINTR is not retried.
var InterruptedWait = &analysis.Analyzer{
	Name: "project_interrupted_wait",
	Doc: `project_interrupted_wait flags a call of poll, ppoll, select, pselect or epoll_wait whose function never tests for EINTR.

A call of Poll, Ppoll, Select, Pselect or EpollWait of golang.org/x/sys/unix or syscall is
flagged when the innermost function (declaration or literal) holding it uses neither package's
EINTR. Test files are judged too.

The kernel ends these waits early with EINTR when a signal handler runs, timeout 0 included,
and a Go process takes signals all the time: the runtime preempts a running goroutine with
SIGURG. A caller that reads EINTR as its answer answers wrongly at random, and more often on a
loaded host. The link's pidfd watch answered "the keeper has exited" on any poll error, so an
interrupted poll on a live keeper ended the link before the launch
(lts-agentic-teamchat#55, "the keeper went before the launch").

Not caught: a function that names EINTR without retrying the wait (a log of it), and a wait
reached through another function or a function value.

How to fix: retry the wait while it answers EINTR:

	for {
		n, err := unix.Poll(fds, 0)
		if errors.Is(err, unix.EINTR) {
			continue
		}
		...
	}`,
	Run:        perPass(runInterruptedWait),
	ResultType: noResultType,
}

func runInterruptedWait(pass *analysis.Pass) {
	for _, f := range pass.Files {
		var funcs []ast.Node
		ast.Inspect(f, func(n ast.Node) bool {
			if n == nil {
				funcs = funcs[:len(funcs)-1]
				return true
			}
			if call, ok := n.(*ast.CallExpr); ok && isInterruptibleWait(pass, call) && !usesEINTR(pass, innermostBody(funcs)) {
				pass.Reportf(call.Pos(), "an interrupted wait (EINTR) is taken for its answer: a signal (the runtime's preemption among them) ends this wait early; retry it while it answers EINTR")
			}
			funcs = append(funcs, n)
			return true
		})
	}
}

// innermostBody is the body of the innermost function on the stack of enclosing nodes, or nil
// outside any function.
func innermostBody(stack []ast.Node) *ast.BlockStmt {
	for i := len(stack) - 1; i >= 0; i-- {
		switch n := stack[i].(type) {
		case *ast.FuncDecl:
			return n.Body
		case *ast.FuncLit:
			return n.Body
		}
	}
	return nil
}

// isInterruptibleWait is whether call is one of the kernel's interruptible waits.
func isInterruptibleWait(pass *analysis.Pass, call *ast.CallExpr) bool {
	fn := calledFunc(pass, call)
	if fn == nil || fn.Pkg() == nil || !slices.Contains(waitPackages, fn.Pkg().Path()) {
		return false
	}
	sig, ok := fn.Type().(*types.Signature)
	return ok && sig.Recv() == nil && slices.Contains(interruptibleWaits, fn.Name())
}

// usesEINTR is whether body names either package's EINTR outside a nested function literal.
func usesEINTR(pass *analysis.Pass, body *ast.BlockStmt) bool {
	if body == nil {
		return false
	}
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		if found {
			return false
		}
		if _, isLit := n.(*ast.FuncLit); isLit {
			return false
		}
		if id, ok := n.(*ast.Ident); ok && id.Name == "EINTR" {
			obj := pass.TypesInfo.Uses[id]
			found = obj != nil && obj.Pkg() != nil && slices.Contains(waitPackages, obj.Pkg().Path())
		}
		return !found
	})
	return found
}
