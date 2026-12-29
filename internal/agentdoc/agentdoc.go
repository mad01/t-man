// Package agentdoc renders t-man's agent-facing operating doc and error hints
// from one set of mechanical facts. t-man fills Facts from its own constants,
// so the rendered text cannot drift from the code that runs.
package agentdoc

import (
	"fmt"
	"strings"
	"text/template"
)

// Facts holds the mechanical facts rendered into the operating doc and error
// hints. Values come from t-man's own constants so docs cannot drift from
// code.
type Facts struct {
	Name      string // component name, e.g. "t-man"
	Bin       string // installed binary name, e.g. "t-man"
	Purpose   string // one-line purpose
	StorePath string // default on-disk store location; empty if none
	LogPath   string // default log location; empty if none
	HasDoctor bool   // whether the binary ships a doctor subcommand
}

// Render executes the operating doc (text/template source) with f. A
// placeholder that names no Facts field is an error, so a typo fails tests
// instead of reaching readers.
func Render(doc string, f Facts) (string, error) {
	tmpl, err := template.New("operating").Option("missingkey=error").Parse(doc)
	if err != nil {
		return "", fmt.Errorf("agentdoc: parse operating doc: %w", err)
	}
	var b strings.Builder
	if err := tmpl.Execute(&b, f); err != nil {
		return "", fmt.Errorf("agentdoc: render operating doc: %w", err)
	}
	return b.String(), nil
}

// Hint wraps err with a pointer to the tool's self-diagnosis: the doctor
// command when it has one, else the operating doc. It returns nil when err is
// nil; otherwise the result unwraps to err.
func Hint(err error, f Facts) error {
	if err == nil {
		return nil
	}
	if f.HasDoctor {
		return fmt.Errorf("%w (run '%s doctor' to diagnose)", err, f.Bin)
	}
	return fmt.Errorf("%w (see '%s docs' for troubleshooting)", err, f.Bin)
}
