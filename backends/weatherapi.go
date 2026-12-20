package backends

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/schachmat/wego/iface"
)

const weatherapiDefaultURI = "https://api.weatherapi.com/v1/forecast.json?key=%s&q=%s&days=%s&aqi=no&alerts=yes&lang=%s"

type weatherapiAlert struct {
	Headline string `json:"headline"`
	Severity string `json:"severity"`
	Event    string `json:"event"`
	Desc     string `json:"desc"`
	Expires  string `json:"expires"`
}

type weatherapiResponse struct {
	Location struct {
		Name    string   `json:"name"`
		Country string   `json:"country"`
		Lat     *float32 `json:"lat"`
		Lon     *float32 `json:"lon"`
		TzID    string   `json:"tz_id"`
	} `json:"location"`
	Current  weatherapiCurrent `json:"current"`
	Forecast struct {
		List []weatherapiForecastDay `json:"forecastday"`
	} `json:"forecast"`
	Alerts struct {
		Alert []weatherapiAlert `json:"alert"`
	} `json:"alerts"`
}

type weatherapiCurrent struct {
	LastUpdatedEpoch int64    `json:"last_updated_epoch"`
	TempC            *float32 `json:"temp_c"`
	FeelsLikeC       *float32 `json:"feelslike_c"`
	Humidity         *int     `json:"humidity"`
	Condition        struct {
		Code int    `json:"code"`
		Desc string `json:"text"`
	} `json:"condition"`
	WindspeedKmph *float32 `json:"wind_kph"`
	WindGustKmph  *float32 `json:"gust_kph"`
	WinddirDegree *int     `json:"wind_degree"`
	PrecipMM      *float32 `json:"precip_mm"`
	VisKM         *float32 `json:"vis_km"`
}

type weatherapiAstro struct {
	Sunrise  string `json:"sunrise"`
	Sunset   string `json:"sunset"`
	Moonrise string `json:"moonrise"`
	Moonset  string `json:"moonset"`
}

type weatherapiForecastDay struct {
	Date      string            `json:"date"`
	DateEpoch int64             `json:"date_epoch"`
	Astro     weatherapiAstro   `json:"astro"`
	Hour      []weatherapiHour  `json:"hour"`
}

type weatherapiHour struct {
	TimeEpoch  int64    `json:"time_epoch"`
	TempC      *float32 `json:"temp_c"`
	FeelsLikeC *float32 `json:"feelslike_c"`
	Humidity   *int     `json:"humidity"`
	Condition  struct {
		Code int    `json:"code"`
		Desc string `json:"text"`
	} `json:"condition"`
	WindspeedKmph       *float32 `json:"wind_kph"`
	WindGustKmph        *float32 `json:"gust_kph"`
	WinddirDegree       *int     `json:"wind_degree"`
	ChanceOfRainPercent *int     `json:"chance_of_rain"`
	PrecipMM            *float32 `json:"precip_mm"`
	VisKM               *float32 `json:"vis_km"`
}

type weatherapiConfig struct {
	apiKey     string
	apiKeyFile string
	debug      bool
	lang       string
	baseURL    string
}

var weatherapiCodes = map[int]iface.WeatherCode{
	1000: iface.CodeSunny,
	1003: iface.CodePartlyCloudy,
	1006: iface.CodeCloudy,
	1009: iface.CodeVeryCloudy,
	1030: iface.CodeVeryCloudy,
	1063: iface.CodeLightRain,
	1066: iface.CodeLightSnow,
	1069: iface.CodeLightSleet,
	1071: iface.CodeLightShowers,
	1072: iface.CodeLightShowers,
	1087: iface.CodeThunderyShowers,
	1114: iface.CodeHeavySnow,
	1117: iface.CodeHeavySnowShowers,
	1135: iface.CodeFog,
	1147: iface.CodeFog,
	1150: iface.CodeLightRain,
	1153: iface.CodeLightRain,
	1168: iface.CodeLightRain,
	1171: iface.CodeLightRain,
	1180: iface.CodeLightRain,
	1183: iface.CodeLightRain,
	1186: iface.CodeHeavyRain,
	1189: iface.CodeHeavyRain,
	1192: iface.CodeHeavyShowers,
	1195: iface.CodeHeavyRain,
	1198: iface.CodeLightRain,
	1201: iface.CodeHeavyRain,
	1204: iface.CodeLightSleet,
	1207: iface.CodeLightSleetShowers,
	1210: iface.CodeLightSnow,
	1213: iface.CodeLightSnow,
	1216: iface.CodeHeavySnow,
	1219: iface.CodeHeavySnow,
	1222: iface.CodeHeavySnow,
	1225: iface.CodeHeavySnow,
	1237: iface.CodeHeavySnow,
	1240: iface.CodeLightShowers,
	1243: iface.CodeHeavyShowers,
	1246: iface.CodeThunderyShowers,
	1249: iface.CodeLightSleetShowers,
	1252: iface.CodeLightSleetShowers,
	1255: iface.CodeLightSnowShowers,
	1258: iface.CodeHeavySnowShowers,
	1261: iface.CodeLightSnowShowers,
	1264: iface.CodeHeavySnowShowers,
	1273: iface.CodeThunderyShowers,
	1276: iface.CodeThunderyHeavyRain,
	1279: iface.CodeThunderySnowShowers,
	1282: iface.CodeThunderySnowShowers,
}

func (c *weatherapiConfig) Setup() {
	flag.StringVar(&c.apiKey, "weatherapi-api-key", "", "weatherapi backend: the api `KEY` to use")
	flag.StringVar(&c.apiKeyFile, "weatherapi-api-key-file", "", "weatherapi backend: the path to a `FILE` containing the api key")
	flag.StringVar(&c.lang, "weatherapi-lang", "", "weatherapi backend: the `LANGUAGE` to request from weatherapi (empty inherits --lang, default en)")
	flag.BoolVar(&c.debug, "weatherapi-debug", false, "weatherapi backend: print raw requests and responses")
}

func (c *weatherapiConfig) Lang() string        { return c.lang }
func (c *weatherapiConfig) SetLang(lang string) { c.lang = lang }

func (c *weatherapiConfig) fetch(ctx context.Context, apiURL, apiKey string) (*weatherapiResponse, error) {
	var resp weatherapiResponse
	if err := fetchJSON(ctx, apiURL, apiKey, c.debug, &resp); err != nil {
		return nil, fmt.Errorf("weatherapi: %w", err)
	}
	return &resp, nil
}

func parseWeatherAPIAstroTime(date time.Time, raw string) time.Time {
	s := strings.TrimSpace(raw)
	if s == "" {
		return time.Time{}
	}
	for _, layout := range []string{"03:04 PM", "3:04 PM"} {
		if t, err := time.Parse(layout, s); err == nil {
			return time.Date(date.Year(), date.Month(), date.Day(), t.Hour(), t.Minute(), 0, 0, date.Location())
		}
	}
	return time.Time{}
}

func (c *weatherapiConfig) parseDaily(days []weatherapiForecastDay, numdays int, loc *time.Location) []iface.Day {
	if numdays <= 0 {
		return nil
	}
	var ret []iface.Day
	for i, day := range days {
		if i == numdays {
			break
		}
		baseDate := time.Unix(day.DateEpoch, 0).In(loc)
		if day.Date != "" {
			if parsed, err := time.ParseInLocation("2006-01-02", day.Date, loc); err == nil {
				baseDate = parsed
			}
		}
		d := iface.Day{
			Date: baseDate,
			Astronomy: iface.Astro{
				Sunrise:  parseWeatherAPIAstroTime(baseDate, day.Astro.Sunrise),
				Sunset:   parseWeatherAPIAstroTime(baseDate, day.Astro.Sunset),
				Moonrise: parseWeatherAPIAstroTime(baseDate, day.Astro.Moonrise),
				Moonset:  parseWeatherAPIAstroTime(baseDate, day.Astro.Moonset),
			},
		}
		if day.DateEpoch != 0 {
			d.Date = time.Unix(day.DateEpoch, 0).In(loc)
		}
		for _, hour := range day.Hour {
			slot, err := c.parseHour(hour, loc)
			if err != nil {
				log.Println("weatherapi: error parsing hourly condition:", err)
				continue
			}
			d.Slots = append(d.Slots, slot)
		}
		ret = append(ret, d)
	}
	return ret
}

func (c *weatherapiConfig) parseHour(h weatherapiHour, loc *time.Location) (iface.Cond, error) {
	ret := iface.Cond{
		Code:                iface.CodeUnknown,
		Desc:                h.Condition.Desc,
		TempC:               h.TempC,
		FeelsLikeC:          h.FeelsLikeC,
		Humidity:            h.Humidity,
		WindspeedKmph:       h.WindspeedKmph,
		WindGustKmph:        h.WindGustKmph,
		WinddirDegree:       h.WinddirDegree,
		ChanceOfRainPercent: h.ChanceOfRainPercent,
		Time:                time.Unix(h.TimeEpoch, 0).In(loc),
	}
	if h.PrecipMM != nil {
		ret.PrecipM = ptr(mmToM(float64(*h.PrecipMM)))
	}
	if h.VisKM != nil {
		ret.VisibleDistM = ptr(kmToM(float64(*h.VisKM)))
	}
	if val, ok := weatherapiCodes[h.Condition.Code]; ok {
		ret.Code = val
	}
	return ret, nil
}

func (c *weatherapiConfig) parseCurrent(cur weatherapiCurrent, loc *time.Location) iface.Cond {
	ret := iface.Cond{
		Code:          iface.CodeUnknown,
		Desc:          cur.Condition.Desc,
		TempC:         cur.TempC,
		FeelsLikeC:    cur.FeelsLikeC,
		Humidity:      cur.Humidity,
		WindspeedKmph: cur.WindspeedKmph,
		WindGustKmph:  cur.WindGustKmph,
		WinddirDegree: cur.WinddirDegree,
	}
	if cur.LastUpdatedEpoch > 0 {
		ret.Time = time.Unix(cur.LastUpdatedEpoch, 0).In(loc)
	}
	if cur.PrecipMM != nil {
		ret.PrecipM = ptr(mmToM(float64(*cur.PrecipMM)))
	}
	if cur.VisKM != nil {
		ret.VisibleDistM = ptr(kmToM(float64(*cur.VisKM)))
	}
	if val, ok := weatherapiCodes[cur.Condition.Code]; ok {
		ret.Code = val
	}
	return ret
}

func parseWeatherAPIAlerts(alerts []weatherapiAlert) []iface.Alert {
	if len(alerts) == 0 {
		return nil
	}
	out := make([]iface.Alert, 0, len(alerts))
	for _, a := range alerts {
		title := a.Event
		if title == "" {
			title = a.Headline
		}
		desc := a.Desc
		if desc == "" {
			desc = a.Headline
		}
		var expires time.Time
		if a.Expires != "" {
			if t, err := time.Parse(time.RFC3339, a.Expires); err == nil {
				expires = t
			}
		}
		out = append(out, iface.Alert{
			Title:       title,
			Severity:    a.Severity,
			Description: desc,
			Expires:     expires,
		})
	}
	return out
}

func (c *weatherapiConfig) Fetch(ctx context.Context, location string, numdays int) (iface.Data, error) {
	apiKey, err := requireAPIKey(c.apiKey, c.apiKeyFile, "weatherapi", "https://weatherapi.com/signup.aspx")
	if err != nil {
		return iface.Data{}, err
	}

	reqDays := numdays
	if reqDays <= 0 {
		reqDays = 1
	}
	base := c.baseURL
	if base == "" {
		base = weatherapiDefaultURI
	}
	lang := strings.TrimSpace(c.lang)
	if lang == "" {
		lang = "en"
	}
	reqURL := fmt.Sprintf(base, apiKey, url.QueryEscape(location), strconv.Itoa(reqDays), url.QueryEscape(lang))
	resp, err := c.fetch(ctx, reqURL, apiKey)
	if err != nil {
		return iface.Data{}, err
	}

	loc := time.Local
	if resp.Location.TzID != "" {
		if l, err := time.LoadLocation(resp.Location.TzID); err == nil {
			loc = l
		}
	}

	ret := iface.Data{
		Current:  c.parseCurrent(resp.Current, loc),
		Location: fmt.Sprintf("%s, %s", resp.Location.Name, resp.Location.Country),
		Alerts:   parseWeatherAPIAlerts(resp.Alerts.Alert),
	}
	if resp.Location.Lat != nil && resp.Location.Lon != nil {
		ret.GeoLoc = &iface.LatLon{Latitude: *resp.Location.Lat, Longitude: *resp.Location.Lon}
	}
	if numdays <= 0 {
		return ret, nil
	}
	ret.Forecast = c.parseDaily(resp.Forecast.List, numdays, loc)
	return ret, nil
}

func init() {
	iface.AllBackends["weatherapi"] = &weatherapiConfig{}
}
