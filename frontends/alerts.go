package frontends

import (
	"fmt"
	"strings"

	"github.com/schachmat/wego/iface"
)

func isHighSeverityAlert(severity string) bool {
	s := strings.ToLower(severity)
	return strings.Contains(s, "extreme") || strings.Contains(s, "severe") || strings.Contains(s, "warning")
}

func formatAlertLine(a iface.Alert, colored bool) string {
	bang := "!"
	if colored {
		if isHighSeverityAlert(a.Severity) {
			bang = "\033[38;5;196;1m!\033[0m"
		} else {
			bang = "\033[38;5;226;1m!\033[0m"
		}
	}
	line := bang + " "
	if a.Severity != "" {
		line += "[" + a.Severity + "] "
	}
	line += a.Title
	if a.URI != "" {
		line += " (" + a.URI + ")"
	}
	return line
}

func formatAlertMarkdown(a iface.Alert) string {
	line := fmt.Sprintf("> ⚠️ **%s**", a.Title)
	if a.Severity != "" {
		line += fmt.Sprintf(" *(%s)*", a.Severity)
	}
	if a.URI != "" {
		line += fmt.Sprintf(" — [Details](%s)", a.URI)
	}
	return line
}
