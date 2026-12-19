package agentcli

import (
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/mad01/t-man/internal/agentdoc"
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
