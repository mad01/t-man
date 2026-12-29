package agentcli

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/mad01/t-man/internal/agentdoc"
	"github.com/mad01/t-man/internal/doctor"
)

// splitFacts is a sample tool whose binary is named apart from its
// component, so the command shows it uses the binary.
var splitFacts = agentdoc.Facts{
	Name: "sample-store", Bin: "sample",
	Purpose:   "sample backing store",
	StorePath: "~/.local/share/sample",
}

func TestDocsCommand(t *testing.T) {
	cmd := DocsCommand("Store in {{.StorePath}}, run {{.Bin}}.\n", splitFacts)
	if got := cmd.Use; got != "docs" {
		t.Errorf("Use = %q, want %q", got, "docs")
	}
	if !strings.Contains(cmd.Short, "sample") {
		t.Errorf("Short = %q, want it to name the binary", cmd.Short)
	}

	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(io.Discard)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	want := "Store in ~/.local/share/sample, run sample.\n"
	if got := out.String(); got != want {
		t.Errorf("output = %q, want %q", got, want)
	}
}

func TestDocsCommandBadTemplate(t *testing.T) {
	cmd := DocsCommand("see {{.NoSuchField}}", splitFacts)
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	if err := cmd.Execute(); err == nil {
		t.Error("Execute() = nil, want a render error for an unknown placeholder")
	}
}

func TestDoctorCommand(t *testing.T) {
	built := false
	var checkErr error
	cmd := DoctorCommand(splitFacts, func(context.Context) []doctor.Check {
		built = true
		return []doctor.Check{
			{Name: "alpha", Run: func(context.Context) error { return checkErr }},
		}
	})
	if built {
		t.Fatal("checks built at construction time, want lazily at run time")
	}

	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(io.Discard)
	cmd.SetArgs(nil)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	want := "ok alpha\nall checks passed; for semantics and gotchas run 'sample docs'\n"
	if got := out.String(); got != want {
		t.Errorf("output = %q, want %q", got, want)
	}

	out.Reset()
	checkErr = errors.New("boom")
	if err := cmd.Execute(); err == nil {
		t.Error("Execute() = nil with a failing check, want an error")
	}
	if got := out.String(); got != "FAIL alpha: boom\n" {
		t.Errorf("output = %q, want %q", got, "FAIL alpha: boom\n")
	}
}
