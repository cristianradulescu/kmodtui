package ui

import (
	"fmt"
	"strings"

	"github.com/cristianradulescu/gocuikit"
	"github.com/cristianradulescu/gocuikit/termsafe"
)

// kmodtui's palette over gocuikit's SGR helpers. dim is faint (SGR 2),
// not gocuikit's gray, to keep kmodtui's look.
func bold(s string) string   { return gocuikit.Bold(s) }
func dim(s string) string    { return gocuikit.Color(s, "2") }
func red(s string) string    { return gocuikit.Color(s, gocuikit.FgRed) }
func green(s string) string  { return gocuikit.Color(s, gocuikit.FgGreen) }
func yellow(s string) string { return gocuikit.Color(s, gocuikit.FgYellow) }
func cyan(s string) string   { return gocuikit.Color(s, gocuikit.FgCyan) }

// padLeft right-aligns s in w terminal cells.
func padLeft(s string, w int) string {
	if n := gocuikit.StringWidth(s); n < w {
		return strings.Repeat(" ", w-n) + s
	}
	return s
}

// shortSize formats a byte count compactly for list columns: 12K, 20.6M.
func shortSize(b int64) string {
	switch {
	case b < 1024:
		return fmt.Sprintf("%dB", b)
	case b < 1024*1024:
		return fmt.Sprintf("%dK", b/1024)
	default:
		return fmt.Sprintf("%.1fM", float64(b)/(1024*1024))
	}
}

// longSize formats a byte count for the details view: 20.6 MiB (21585920 bytes).
func longSize(b int64) string {
	switch {
	case b < 1024:
		return fmt.Sprintf("%d bytes", b)
	case b < 1024*1024:
		return fmt.Sprintf("%.1f KiB (%d bytes)", float64(b)/1024, b)
	default:
		return fmt.Sprintf("%.1f MiB (%d bytes)", float64(b)/(1024*1024), b)
	}
}

// joinLimit joins items with ", ", keeping at most max and noting the rest.
func joinLimit(items []string, max int) string {
	if len(items) == 0 {
		return dim("—")
	}
	if len(items) <= max {
		return strings.Join(items, ", ")
	}
	return strings.Join(items[:max], ", ") + dim(fmt.Sprintf(" … (+%d more)", len(items)-max))
}

// shellQuote quotes s for a POSIX shell when it contains special characters.
func shellQuote(s string) string {
	if s != "" && !strings.ContainsAny(s, " \t\n*?[]$`\"'\\|&;<>(){}#~!") {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// errText renders an error for display. Error text can embed command stderr
// and file contents, so it is made safe like any other external text.
func errText(err error) string { return termsafe.Error(err) }
