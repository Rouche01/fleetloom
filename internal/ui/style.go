// Package ui provides thin ANSI styling for human CLI output.
// Color is TTY-gated and respects NO_COLOR / FORCE_COLOR=0.
package ui

import (
	"io"
	"os"

	"golang.org/x/term"
)

// Style wraps strings with ANSI codes when Enabled is true.
type Style struct {
	enabled bool
}

// For returns a Style bound to w (typically cmd.OutOrStdout()).
func For(w io.Writer) Style {
	return Style{enabled: Enabled(w)}
}

// Enabled reports whether ANSI styling should be applied to w.
// Disabled when NO_COLOR is set, FORCE_COLOR=0, or w is not a terminal.
func Enabled(w io.Writer) bool {
	if os.Getenv("NO_COLOR") != "" {
		return false
	}
	if os.Getenv("FORCE_COLOR") == "0" {
		return false
	}
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	return term.IsTerminal(int(f.Fd()))
}

// Bold emphasizes primary labels / headers.
func (s Style) Bold(text string) string { return wrap(s.enabled, "1", text) }

// Dim de-emphasizes secondary detail lines.
func (s Style) Dim(text string) string { return wrap(s.enabled, "2", text) }

// Success is green (ok / reachable / recommended).
func (s Style) Success(text string) string { return wrap(s.enabled, "32", text) }

// Warn is yellow (degraded / soft pressure).
func (s Style) Warn(text string) string { return wrap(s.enabled, "33", text) }

// Error is red (unreachable / hard failures).
func (s Style) Error(text string) string { return wrap(s.enabled, "31", text) }

// Accent is cyan (neutral highlights / section labels).
func (s Style) Accent(text string) string { return wrap(s.enabled, "36", text) }

func wrap(enabled bool, code, text string) string {
	if !enabled || text == "" {
		return text
	}
	return "\x1b[" + code + "m" + text + "\x1b[0m"
}
