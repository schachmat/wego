package frontends

import (
	"flag"
	"fmt"
	"strings"
	"time"

	runewidth "github.com/mattn/go-runewidth"
)

var uiLang string

func init() {
	flag.StringVar(&uiLang, "lang", "", "UI language (e.g. en, de, es, fr, it, pt, pt_br, nl, pl, sv, ru, zh, ja); defaults to backend *-lang or en")
}

type uiStrings struct {
	WeatherFor  string
	ForecastFor string
	Morning     string
	Noon        string
	Evening     string
	Night       string
	Sunrise     string
	Sunset      string
	Rise        string
	SolarNoon   string
	Set         string
	Weekdays    [7]string
	Months      [12]string
}

var translations = map[string]uiStrings{
	"en": {
		WeatherFor:  "Weather for",
		ForecastFor: "Forecast for",
		Morning:     "Morning",
		Noon:        "Noon",
		Evening:     "Evening",
		Night:       "Night",
		Sunrise:     "Sunrise",
		Sunset:      "Sunset",
		Rise:        "rise",
		SolarNoon:   "noon",
		Set:         "set",
		Weekdays:    [7]string{"Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"},
		Months:      [12]string{"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"},
	},
	"de": {
		WeatherFor:  "Wetter für",
		ForecastFor: "Vorhersage für",
		Morning:     "Morgen",
		Noon:        "Mittag",
		Evening:     "Abend",
		Night:       "Nacht",
		Sunrise:     "Aufgang",
		Sunset:      "Untergang",
		Rise:        "Auf",
		SolarNoon:   "Mittag",
		Set:         "Unter",
		Weekdays:    [7]string{"So", "Mo", "Di", "Mi", "Do", "Fr", "Sa"},
		Months:      [12]string{"Jan", "Feb", "Mär", "Apr", "Mai", "Jun", "Jul", "Aug", "Sep", "Okt", "Nov", "Dez"},
	},
	"es": {
		WeatherFor:  "Clima para",
		ForecastFor: "Pronóstico para",
		Morning:     "Mañana",
		Noon:        "Mediodía",
		Evening:     "Tarde",
		Night:       "Noche",
		Sunrise:     "Amanecer",
		Sunset:      "Atardecer",
		Rise:        "alba",
		SolarNoon:   "med.",
		Set:         "ocaso",
		Weekdays:    [7]string{"Dom", "Lun", "Mar", "Mié", "Jue", "Vie", "Sáb"},
		Months:      [12]string{"Ene", "Feb", "Mar", "Abr", "May", "Jun", "Jul", "Ago", "Sep", "Oct", "Nov", "Dic"},
	},
	"fr": {
		WeatherFor:  "Météo pour",
		ForecastFor: "Prévisions pour",
		Morning:     "Matin",
		Noon:        "Midi",
		Evening:     "Soir",
		Night:       "Nuit",
		Sunrise:     "Lever",
		Sunset:      "Coucher",
		Rise:        "lev.",
		SolarNoon:   "midi",
		Set:         "couch.",
		Weekdays:    [7]string{"Dim", "Lun", "Mar", "Mer", "Jeu", "Ven", "Sam"},
		Months:      [12]string{"Jan", "Fév", "Mar", "Avr", "Mai", "Juin", "Juil", "Août", "Sep", "Oct", "Nov", "Déc"},
	},
	"it": {
		WeatherFor:  "Meteo per",
		ForecastFor: "Previsioni per",
		Morning:     "Mattina",
		Noon:        "Mezzogiorno",
		Evening:     "Sera",
		Night:       "Notte",
		Sunrise:     "Alba",
		Sunset:      "Tramonto",
		Rise:        "alba",
		SolarNoon:   "mezz.",
		Set:         "tram.",
		Weekdays:    [7]string{"Dom", "Lun", "Mar", "Mer", "Gio", "Ven", "Sab"},
		Months:      [12]string{"Gen", "Feb", "Mar", "Apr", "Mag", "Giu", "Lug", "Ago", "Set", "Ott", "Nov", "Dic"},
	},
	"pt": {
		WeatherFor:  "Tempo para",
		ForecastFor: "Previsão para",
		Morning:     "Manhã",
		Noon:        "Meio-dia",
		Evening:     "Tarde",
		Night:       "Noite",
		Sunrise:     "Nascer",
		Sunset:      "Pôr do sol",
		Rise:        "nasc.",
		SolarNoon:   "meio",
		Set:         "pôr",
		Weekdays:    [7]string{"Dom", "Seg", "Ter", "Qua", "Qui", "Sex", "Sáb"},
		Months:      [12]string{"Jan", "Fev", "Mar", "Abr", "Mai", "Jun", "Jul", "Ago", "Set", "Out", "Nov", "Dez"},
	},
	"nl": {
		WeatherFor:  "Weer voor",
		ForecastFor: "Verwachting voor",
		Morning:     "Ochtend",
		Noon:        "Middag",
		Evening:     "Avond",
		Night:       "Nacht",
		Sunrise:     "Opkomst",
		Sunset:      "Ondergang",
		Rise:        "op",
		SolarNoon:   "mid.",
		Set:         "onder",
		Weekdays:    [7]string{"Zo", "Ma", "Di", "Wo", "Do", "Vr", "Za"},
		Months:      [12]string{"Jan", "Feb", "Mrt", "Apr", "Mei", "Jun", "Jul", "Aug", "Sep", "Okt", "Nov", "Dec"},
	},
	"pl": {
		WeatherFor:  "Pogoda dla",
		ForecastFor: "Prognoza dla",
		Morning:     "Rano",
		Noon:        "Południe",
		Evening:     "Wieczór",
		Night:       "Noc",
		Sunrise:     "Wschód",
		Sunset:      "Zachód",
		Rise:        "wsch.",
		SolarNoon:   "poł.",
		Set:         "zach.",
		Weekdays:    [7]string{"Nd", "Pn", "Wt", "Śr", "Cz", "Pt", "Sb"},
		Months:      [12]string{"Sty", "Lut", "Mar", "Kwi", "Maj", "Cze", "Lip", "Sie", "Wrz", "Paź", "Lis", "Gru"},
	},
	"sv": {
		WeatherFor:  "Väder för",
		ForecastFor: "Prognos för",
		Morning:     "Morgon",
		Noon:        "Middag",
		Evening:     "Kväll",
		Night:       "Natt",
		Sunrise:     "Uppgång",
		Sunset:      "Nedgång",
		Rise:        "upp",
		SolarNoon:   "mid.",
		Set:         "ner",
		Weekdays:    [7]string{"Sön", "Mån", "Tis", "Ons", "Tor", "Fre", "Lör"},
		Months:      [12]string{"Jan", "Feb", "Mar", "Apr", "Maj", "Jun", "Jul", "Aug", "Sep", "Okt", "Nov", "Dec"},
	},
	"ru": {
		WeatherFor:  "Погода для",
		ForecastFor: "Прогноз для",
		Morning:     "Утро",
		Noon:        "День",
		Evening:     "Вечер",
		Night:       "Ночь",
		Sunrise:     "Восход",
		Sunset:      "Закат",
		Rise:        "восх.",
		SolarNoon:   "полд.",
		Set:         "закат",
		Weekdays:    [7]string{"Вс", "Пн", "Вт", "Ср", "Чт", "Пт", "Сб"},
		Months:      [12]string{"Янв", "Фев", "Мар", "Апр", "Май", "Июн", "Июл", "Авг", "Сен", "Окт", "Ноя", "Дек"},
	},
	"zh": {
		WeatherFor:  "天气：",
		ForecastFor: "预报：",
		Morning:     "早晨",
		Noon:        "中午",
		Evening:     "傍晚",
		Night:       "夜间",
		Sunrise:     "日出",
		Sunset:      "日落",
		Rise:        "日出",
		SolarNoon:   "正午",
		Set:         "日落",
		Weekdays:    [7]string{"周日", "周一", "周二", "周三", "周四", "周五", "周六"},
		Months:      [12]string{"1月", "2月", "3月", "4月", "5月", "6月", "7月", "8月", "9月", "10月", "11月", "12月"},
	},
	"ja": {
		WeatherFor:  "天気：",
		ForecastFor: "予報：",
		Morning:     "朝",
		Noon:        "昼",
		Evening:     "夕",
		Night:       "夜",
		Sunrise:     "日の出",
		Sunset:      "日の入",
		Rise:        "出",
		SolarNoon:   "正午",
		Set:         "入",
		Weekdays:    [7]string{"日", "月", "火", "水", "木", "金", "土"},
		Months:      [12]string{"1月", "2月", "3月", "4月", "5月", "6月", "7月", "8月", "9月", "10月", "11月", "12月"},
	},
}

func normalizeLang(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	s = strings.ReplaceAll(s, "-", "_")
	if _, ok := translations[s]; ok {
		return s
	}
	if idx := strings.IndexByte(s, '_'); idx > 0 {
		base := s[:idx]
		if _, ok := translations[base]; ok {
			return base
		}
	}
	return "en"
}

func effectiveLang() string {
	if uiLang != "" {
		return normalizeLang(uiLang)
	}
	for _, name := range []string{"owm-lang", "weather-api-lang", "wwo-lang", "caiyun-lang"} {
		if f := flag.Lookup(name); f != nil {
			val := strings.TrimSpace(f.Value.String())
			if val != "" && !strings.EqualFold(val, "en") {
				return normalizeLang(val)
			}
		}
	}
	return "en"
}

func currentTranslations() uiStrings {
	if tr, ok := translations[effectiveLang()]; ok {
		return tr
	}
	return translations["en"]
}

func centerText(s string, width int) string {
	if runewidth.StringWidth(s) > width {
		s = runewidth.Truncate(s, width, "")
	}
	pad := width - runewidth.StringWidth(s)
	left := pad / 2
	right := pad - left
	return strings.Repeat(" ", left) + s + strings.Repeat(" ", right)
}

func formatDateAAT(t time.Time, tr uiStrings) string {
	return fmt.Sprintf("%s %02d. %s", tr.Weekdays[t.Weekday()], t.Day(), tr.Months[t.Month()-1])
}

func formatDateShortDay(t time.Time, tr uiStrings) string {
	return tr.Weekdays[t.Weekday()]
}

func formatDateMD(t time.Time, tr uiStrings) string {
	return fmt.Sprintf("%s %s %02d", tr.Weekdays[t.Weekday()], tr.Months[t.Month()-1], t.Day())
}
