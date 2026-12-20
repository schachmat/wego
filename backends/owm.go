package backends

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/schachmat/wego/iface"
)

const owmDefaultURI = "https://api.openweathermap.org/data/2.5/forecast?%s&appid=%s&units=metric&lang=%s"

type owmConfig struct {
	apiKey     string
	apiKeyFile string
	lang       string
	debug      bool
	baseURL    string
}

type owmResponse struct {
	Cod  string `json:"cod"`
	City struct {
		Name  string `json:"name"`
		Coord struct {
			Lat *float32 `json:"lat"`
			Lon *float32 `json:"lon"`
		} `json:"coord"`
		Country  string `json:"country"`
		TimeZone int64  `json:"timezone"`
		SunRise  int64  `json:"sunrise"`
		SunSet   int64  `json:"sunset"`
	} `json:"city"`
	List []owmDataBlock `json:"list"`
}

type owmDataBlock struct {
	Dt   int64 `json:"dt"`
	Main struct {
		TempC      *float32 `json:"temp"`
		FeelsLikeC *float32 `json:"feels_like"`
		Humidity   *int     `json:"humidity"`
	} `json:"main"`
	Weather []struct {
		Description string `json:"description"`
		ID          int    `json:"id"`
	} `json:"weather"`
	Wind struct {
		Speed *float32 `json:"speed"`
		Gust  *float32 `json:"gust"`
		Deg   *float32 `json:"deg"`
	} `json:"wind"`
	Visibility *float32 `json:"visibility"`
	Pop        *float32 `json:"pop"`
	Rain       struct {
		MM3h *float32 `json:"3h"`
	} `json:"rain"`
	Snow struct {
		MM3h *float32 `json:"3h"`
	} `json:"snow"`
}

type owmErrorResponse struct {
	Code    any    `json:"cod"`
	Message string `json:"message"`
}

func (e owmErrorResponse) Error() string {
	return fmt.Sprintf("owm: error response (%v): %s", e.Code, e.Message)
}

func (r *owmErrorResponse) UnmarshalJSON(data []byte) error {
	var raw struct {
		Code    any    `json:"cod"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	switch v := raw.Code.(type) {
	case string:
		r.Code = v
	case float64:
		r.Code = strconv.Itoa(int(v))
	default:
		return fmt.Errorf("unexpected cod type")
	}
	r.Message = raw.Message
	return nil
}

var owmCodes = map[int]iface.WeatherCode{
	200: iface.CodeThunderyShowers,
	201: iface.CodeThunderyShowers,
	210: iface.CodeThunderyShowers,
	230: iface.CodeThunderyShowers,
	231: iface.CodeThunderyShowers,
	202: iface.CodeThunderyHeavyRain,
	211: iface.CodeThunderyHeavyRain,
	212: iface.CodeThunderyHeavyRain,
	221: iface.CodeThunderyHeavyRain,
	232: iface.CodeThunderyHeavyRain,
	300: iface.CodeLightRain,
	301: iface.CodeLightRain,
	310: iface.CodeLightRain,
	311: iface.CodeLightRain,
	313: iface.CodeLightRain,
	321: iface.CodeLightRain,
	302: iface.CodeHeavyRain,
	312: iface.CodeHeavyRain,
	314: iface.CodeHeavyRain,
	500: iface.CodeLightShowers,
	501: iface.CodeLightShowers,
	502: iface.CodeHeavyShowers,
	503: iface.CodeHeavyShowers,
	504: iface.CodeHeavyShowers,
	511: iface.CodeLightSleet,
	520: iface.CodeLightShowers,
	521: iface.CodeLightShowers,
	522: iface.CodeHeavyShowers,
	531: iface.CodeHeavyShowers,
	600: iface.CodeLightSnow,
	601: iface.CodeLightSnow,
	602: iface.CodeHeavySnow,
	611: iface.CodeLightSleet,
	612: iface.CodeLightSleetShowers,
	615: iface.CodeLightSleet,
	616: iface.CodeLightSleet,
	620: iface.CodeLightSnowShowers,
	621: iface.CodeLightSnowShowers,
	622: iface.CodeHeavySnowShowers,
	701: iface.CodeFog,
	711: iface.CodeFog,
	721: iface.CodeFog,
	741: iface.CodeFog,
	731: iface.CodeUnknown,
	751: iface.CodeUnknown,
	761: iface.CodeUnknown,
	762: iface.CodeUnknown,
	771: iface.CodeUnknown,
	781: iface.CodeUnknown,
	800: iface.CodeSunny,
	801: iface.CodePartlyCloudy,
	802: iface.CodeCloudy,
	803: iface.CodeVeryCloudy,
	804: iface.CodeVeryCloudy,
	900: iface.CodeUnknown,
	901: iface.CodeUnknown,
	902: iface.CodeUnknown,
	903: iface.CodeUnknown,
	904: iface.CodeUnknown,
	905: iface.CodeUnknown,
	906: iface.CodeUnknown,
	951: iface.CodeUnknown,
	952: iface.CodeUnknown,
	953: iface.CodeUnknown,
	954: iface.CodeUnknown,
	955: iface.CodeUnknown,
	956: iface.CodeUnknown,
	957: iface.CodeUnknown,
	958: iface.CodeUnknown,
	959: iface.CodeUnknown,
	960: iface.CodeUnknown,
	961: iface.CodeUnknown,
	962: iface.CodeUnknown,
}

func (c *owmConfig) Setup() {
	flag.StringVar(&c.apiKey, "owm-api-key", "", "owm backend: the api `KEY` to use")
	flag.StringVar(&c.apiKeyFile, "owm-api-key-file", "", "owm backend: the path to a `FILE` containing the api key")
	flag.StringVar(&c.lang, "owm-lang", "", "owm backend: the `LANGUAGE` to request from OpenWeatherMap (empty inherits --lang, default en)")
	flag.BoolVar(&c.debug, "owm-debug", false, "owm backend: print raw requests and responses")
}

func (c *owmConfig) Lang() string        { return c.lang }
func (c *owmConfig) SetLang(lang string) { c.lang = lang }

func owmErrorResponseHandler(body []byte, safeURL string) error {
	var resp owmErrorResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return fmt.Errorf("owm: unable to unmarshal error response (%s): %w", safeURL, err)
	}
	return resp
}

func (c *owmConfig) fetch(ctx context.Context, rawURL, apiKey string) (*owmResponse, error) {
	var resp owmResponse
	if err := fetchJSON(ctx, rawURL, apiKey, c.debug, &resp); err != nil {
		var statusErr *httpStatusError
		if errors.As(err, &statusErr) {
			return nil, owmErrorResponseHandler(statusErr.Body, statusErr.URL)
		}
		return nil, fmt.Errorf("owm: %w", err)
	}
	if resp.Cod != "200" {
		return nil, fmt.Errorf("owm: erroneous response cod %q", resp.Cod)
	}
	return &resp, nil
}

func (c *owmConfig) parseCond(b owmDataBlock, loc *time.Location) iface.Cond {
	var ret iface.Cond
	ret.Code = iface.CodeUnknown
	if len(b.Weather) > 0 {
		ret.Desc = b.Weather[0].Description
		if val, ok := owmCodes[b.Weather[0].ID]; ok {
			ret.Code = val
		}
	}
	ret.Humidity = b.Main.Humidity
	ret.TempC = b.Main.TempC
	ret.FeelsLikeC = b.Main.FeelsLikeC
	if b.Wind.Deg != nil {
		ret.WinddirDegree = ptr(int(*b.Wind.Deg))
	}
	if b.Wind.Speed != nil {
		ret.WindspeedKmph = ptr(msToKmh(float64(*b.Wind.Speed)))
	}
	if b.Wind.Gust != nil {
		ret.WindGustKmph = ptr(msToKmh(float64(*b.Wind.Gust)))
	}
	if b.Visibility != nil {
		ret.VisibleDistM = ptr(*b.Visibility)
	}
	if b.Pop != nil {
		ret.ChanceOfRainPercent = ptr(fracToPct(float64(*b.Pop)))
	}
	if b.Rain.MM3h != nil || b.Snow.MM3h != nil {
		var total float64
		if b.Rain.MM3h != nil {
			total += float64(*b.Rain.MM3h)
		}
		if b.Snow.MM3h != nil {
			total += float64(*b.Snow.MM3h)
		}
		ret.PrecipM = ptr(mmToM(total / 3.0))
	}
	t := time.Unix(b.Dt, 0)
	if loc != nil {
		t = t.In(loc)
	}
	ret.Time = t
	return ret
}

func (c *owmConfig) Fetch(ctx context.Context, location string, numdays int) (iface.Data, error) {
	var ret iface.Data
	apiKey, err := requireAPIKey(c.apiKey, c.apiKeyFile, "owm", "https://home.openweathermap.org/users/sign_up")
	if err != nil {
		return iface.Data{}, err
	}

	var locParam string
	if lat, lon, ok := parseLatLon(location); ok {
		locParam = fmt.Sprintf("lat=%s&lon=%s",
			strconv.FormatFloat(lat, 'f', -1, 64),
			strconv.FormatFloat(lon, 'f', -1, 64))
	} else if len(location) > 0 && location[0] >= '0' && location[0] <= '9' {
		locParam = "zip=" + url.QueryEscape(location)
	} else {
		locParam = "q=" + url.QueryEscape(location)
	}

	base := c.baseURL
	if base == "" {
		base = owmDefaultURI
	}
	lang := strings.TrimSpace(c.lang)
	if lang == "" {
		lang = "en"
	}
	resp, err := c.fetch(ctx, fmt.Sprintf(base, locParam, apiKey, url.QueryEscape(lang)), apiKey)
	if err != nil {
		return iface.Data{}, err
	}
	if len(resp.List) == 0 {
		return iface.Data{}, fmt.Errorf("owm: no weather data returned")
	}

	loc := time.UTC
	if resp.City.TimeZone != 0 {
		loc = time.FixedZone("", int(resp.City.TimeZone))
	}

	ret.Current = c.parseCond(resp.List[0], loc)
	ret.Location = fmt.Sprintf("%s, %s", resp.City.Name, resp.City.Country)
	if resp.City.Coord.Lat != nil && resp.City.Coord.Lon != nil {
		ret.GeoLoc = &iface.LatLon{
			Latitude:  *resp.City.Coord.Lat,
			Longitude: *resp.City.Coord.Lon,
		}
	}

	if numdays <= 0 {
		return ret, nil
	}

	slots := make([]iface.Cond, 0, len(resp.List))
	for _, b := range resp.List {
		slots = append(slots, c.parseCond(b, loc))
	}
	ret.Forecast = groupSlotsByDay(slots, numdays, loc)

	if len(ret.Forecast) > 0 {
		if resp.City.SunRise != 0 {
			ret.Forecast[0].Astronomy.Sunrise = time.Unix(resp.City.SunRise, 0).In(loc)
		}
		if resp.City.SunSet != 0 {
			ret.Forecast[0].Astronomy.Sunset = time.Unix(resp.City.SunSet, 0).In(loc)
		}
	}
	return ret, nil
}

func init() {
	iface.AllBackends["owm"] = &owmConfig{}
}
