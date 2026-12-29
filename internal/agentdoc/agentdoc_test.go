package agentdoc

import (
	"errors"
	"testing"
)

// splitFacts is a sample tool whose binary is named apart from its
// component, so each output shows which of the two names it uses.
var splitFacts = Facts{
	Name:      "sample-store",
	Bin:       "sample",
	Purpose:   "sample backing store",
	StorePath: "~/.local/share/sample",
	LogPath:   "~/.local/share/sample/sample.log",
}

func TestRender(t *testing.T) {
	tests := []struct {
		name    string
		doc     string
		want    string
		wantErr bool
	}{
		{
			name: "happy path",
			doc:  "Logs in {{.LogPath}}, store in {{.StorePath}}, run {{.Bin}}.",
			want: "Logs in ~/.local/share/sample/sample.log, store in ~/.local/share/sample, run sample.",
		},
		{
			name: "no placeholders",
			doc:  "plain text",
			want: "plain text",
		},
		{
			name:    "unknown placeholder",
			doc:     "see {{.StorePth}}",
			wantErr: true,
		},
		{
			name:    "malformed template",
			doc:     "see {{.StorePath",
			wantErr: true,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Render(tc.doc, splitFacts)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("Render(%q) = %q, want error", tc.doc, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("Render(%q) error: %v", tc.doc, err)
			}
			if got != tc.want {
				t.Errorf("Render(%q) = %q, want %q", tc.doc, got, tc.want)
			}
		})
	}
}

func TestHint(t *testing.T) {
	if got := Hint(nil, splitFacts); got != nil {
		t.Fatalf("Hint(nil) = %v, want nil", got)
	}

	base := errors.New("connection refused")

	t.Run("points at docs", func(t *testing.T) {
		got := Hint(base, splitFacts)
		if !errors.Is(got, base) {
			t.Errorf("Hint result does not wrap the original error: %v", got)
		}
		want := "connection refused (see 'sample docs' for troubleshooting)"
		if got.Error() != want {
			t.Errorf("Hint() = %q, want %q", got.Error(), want)
		}
	})

	t.Run("points at doctor when there is one", func(t *testing.T) {
		f := splitFacts
		f.HasDoctor = true
		want := "connection refused (run 'sample doctor' to diagnose)"
		if got := Hint(base, f); !errors.Is(got, base) || got.Error() != want {
			t.Errorf("Hint() = %q, want %q", got, want)
		}
	})

	t.Run("unwrap", func(t *testing.T) {
		got := Hint(base, splitFacts)
		if errors.Unwrap(got) != base {
			t.Errorf("errors.Unwrap(Hint()) = %v, want the original error", errors.Unwrap(got))
		}
	})
}

func TestOutputIsASCII(t *testing.T) {
	out := Hint(errors.New("boom"), splitFacts).Error()
	for _, r := range out {
		if r > 127 {
			t.Errorf("non-ASCII rune %q in output %q", r, out)
		}
	}
}
