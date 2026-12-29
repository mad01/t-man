package doctor

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/mad01/t-man/internal/agentdoc"
)

// splitFacts is a sample tool whose binary is named apart from its
// component, so the summary line shows it names the binary.
var splitFacts = agentdoc.Facts{Name: "sample-store", Bin: "sample"}

func check(name string, err error) Check {
	return Check{Name: name, Run: func(context.Context) error { return err }}
}

func TestRun(t *testing.T) {
	const passed = "all checks passed; for semantics and gotchas run 'sample docs'\n"
	tests := []struct {
		name    string
		checks  []Check
		want    string
		wantErr string
	}{
		{
			name:   "all pass",
			checks: []Check{check("alpha", nil), check("beta", nil)},
			want:   "ok alpha\nok beta\n" + passed,
		},
		{
			name:    "one fails and the rest still run",
			checks:  []Check{check("alpha", errors.New("boom")), check("beta", nil)},
			want:    "FAIL alpha: boom\nok beta\n",
			wantErr: "doctor: 1 of 2 checks failed",
		},
		{
			name:   "skip counts as a pass and keeps its note",
			checks: []Check{check("alpha", Skip("nothing to examine"))},
			want:   "ok alpha (nothing to examine)\n" + passed,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var b strings.Builder
			err := Run(context.Background(), &b, splitFacts, tc.checks)
			if got := b.String(); got != tc.want {
				t.Errorf("Run output = %q, want %q", got, tc.want)
			}
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("Run() error = %v, want nil", err)
				}
				return
			}
			if err == nil || err.Error() != tc.wantErr {
				t.Errorf("Run() error = %v, want %q", err, tc.wantErr)
			}
		})
	}
}
