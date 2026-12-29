// Package doctor runs t-man's executable self-checks: the diagnostics behind
// `t-man doctor`, printed one line per check.
package doctor

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/mad01/t-man/internal/agentdoc"
)

// Check is one named diagnostic. Run returns nil when the check passes.
type Check struct {
	Name string
	Run  func(ctx context.Context) error
}

// skip reports a check that passed with something to say. Run prints it as
// "ok" with the note instead of a failure.
type skip struct{ note string }

func (s skip) Error() string { return s.note }

// Skip returns the error a Check.Run returns when nothing is wrong but the
// reader should know something: a check with nothing to examine, or one this
// user may not ask. Run prints "ok <name> (<note>)".
func Skip(note string) error { return skip{note} }

// Run executes checks in order, printing one line per check to w
// ("ok <name>" / "FAIL <name>: <err>"), and returns an error when any
// check failed. On a clean pass the last line points at the operating doc.
func Run(ctx context.Context, w io.Writer, f agentdoc.Facts, checks []Check) error {
	failed := 0
	for _, c := range checks {
		err := c.Run(ctx)
		var s skip
		switch {
		case err == nil:
			fmt.Fprintf(w, "ok %s\n", c.Name)
		case errors.As(err, &s):
			fmt.Fprintf(w, "ok %s (%s)\n", c.Name, s.note)
		default:
			failed++
			fmt.Fprintf(w, "FAIL %s: %v\n", c.Name, err)
		}
	}
	if failed > 0 {
		return fmt.Errorf("doctor: %d of %d checks failed", failed, len(checks))
	}
	fmt.Fprintf(w, "all checks passed; for semantics and gotchas run '%s docs'\n", f.Bin)
	return nil
}
