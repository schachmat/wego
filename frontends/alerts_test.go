package frontends

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/schachmat/wego/iface"
)

func TestAlertFormatters(t *testing.T) {
	severe := iface.Alert{
		Title:    "Hurricane Warning",
		Severity: "Extreme",
		URI:      "https://alerts.example/1",
	}
	advisory := iface.Alert{Title: "Dense Fog"}

	coloredSevere := formatAlertLine(severe, true)
	if !strings.Contains(coloredSevere, "\033[38;5;196;1m!\033[0m") || !strings.Contains(coloredSevere, "[Extreme] Hurricane Warning (https://alerts.example/1)") {
		t.Errorf("unexpected colored severe alert: %q", coloredSevere)
	}
	coloredAdvisory := formatAlertLine(advisory, true)
	if !strings.Contains(coloredAdvisory, "\033[38;5;226;1m!\033[0m") || !strings.Contains(coloredAdvisory, "Dense Fog") {
		t.Errorf("unexpected colored advisory alert: %q", coloredAdvisory)
	}
	plain := formatAlertLine(severe, false)
	if strings.Contains(plain, "\033[") || plain != "! [Extreme] Hurricane Warning (https://alerts.example/1)" {
		t.Errorf("unexpected plain alert: %q", plain)
	}
	md := formatAlertMarkdown(severe)
	if md != "> ⚠️ **Hurricane Warning** *(Extreme)* — [Details](https://alerts.example/1)" {
		t.Errorf("unexpected markdown alert: %q", md)
	}
}

func TestFrontendsRenderAlerts(t *testing.T) {
	origMono := monochrome
	defer func() { monochrome = origMono }()
	monochrome = false
	t.Setenv("NO_COLOR", "1")

	data := sampleWeatherData()
	data.Forecast = nil
	data.Alerts = []iface.Alert{
		{Title: "Wind Advisory", Severity: "Moderate", URI: "https://alerts.example/w"},
	}

	aatOut := captureStdout(t, func() { (&aatConfig{}).Render(data, iface.UnitsMetric) })
	if !strings.Contains(aatOut, "! [Moderate] Wind Advisory (https://alerts.example/w)") {
		t.Errorf("expected alert in ascii-art-table output:\n%s", aatOut)
	}

	emojiOut := captureStdout(t, func() { (&emojiConfig{}).Render(data, iface.UnitsMetric) })
	if !strings.Contains(emojiOut, "! [Moderate] Wind Advisory (https://alerts.example/w)") {
		t.Errorf("expected alert in emoji output:\n%s", emojiOut)
	}

	mdOut := captureStdout(t, func() { (&mdConfig{}).Render(data, iface.UnitsMetric) })
	if !strings.Contains(mdOut, "> ⚠️ **Wind Advisory** *(Moderate)* — [Details](https://alerts.example/w)") {
		t.Errorf("expected alert in markdown output:\n%s", mdOut)
	}

	jsonOut := captureStdout(t, func() { (&jsnConfig{noIndent: true}).Render(data, iface.UnitsMetric) })
	var decoded iface.Data
	if err := json.Unmarshal([]byte(jsonOut), &decoded); err != nil {
		t.Fatalf("failed to decode json: %v", err)
	}
	if len(decoded.Alerts) != 1 || decoded.Alerts[0].Title != "Wind Advisory" {
		t.Errorf("unexpected json alerts: %+v", decoded.Alerts)
	}

	// Empty alerts are omitted from json and produce no alert markers elsewhere.
	noAlerts := data
	noAlerts.Alerts = nil
	noAlertsJSON := captureStdout(t, func() { (&jsnConfig{noIndent: true}).Render(noAlerts, iface.UnitsMetric) })
	if strings.Contains(noAlertsJSON, `"Alerts"`) {
		t.Errorf("expected Alerts to be omitted when empty, got %s", noAlertsJSON)
	}
	noAlertsAAT := captureStdout(t, func() { (&aatConfig{}).Render(noAlerts, iface.UnitsMetric) })
	if strings.Contains(noAlertsAAT, "! [") {
		t.Errorf("unexpected alert line when Alerts is empty:\n%s", noAlertsAAT)
	}
}
