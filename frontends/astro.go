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
	return fmt.Sprintf("Sunrise: %s  Sunset: %s", a.Sunrise.Format("15:04"), a.Sunset.Format("15:04"))
}

func formatSunAstroMarkdown(a iface.Astro) string {
	if !hasSunAstro(a) {
		return ""
	}
	return fmt.Sprintf("🌅 Sunrise: %s | 🌇 Sunset: %s", a.Sunrise.Format("15:04"), a.Sunset.Format("15:04"))
}
