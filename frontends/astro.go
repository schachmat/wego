package frontends

import (
	"fmt"

	"github.com/schachmat/wego/iface"
)

func hasSunAstro(a iface.Astro) bool {
	return !a.Sunrise.IsZero() && !a.Sunset.IsZero() && !a.Sunrise.Equal(a.Sunset)
}

func formatSunAstroPlain(a iface.Astro) string {
	if !hasSunAstro(a) {
		return ""
	}
	tr := currentTranslations()
	return fmt.Sprintf("%s: %s  %s: %s", tr.Sunrise, a.Sunrise.Format("15:04"), tr.Sunset, a.Sunset.Format("15:04"))
}

func formatSunAstroMarkdown(a iface.Astro) string {
	if !hasSunAstro(a) {
		return ""
	}
	tr := currentTranslations()
	return fmt.Sprintf("🌅 %s: %s | 🌇 %s: %s", tr.Sunrise, a.Sunrise.Format("15:04"), tr.Sunset, a.Sunset.Format("15:04"))
}
