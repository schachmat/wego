package backends

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/schachmat/wego/iface"
)

type wwoCond struct {
	TmpCor        *int                     `json:"chanceofrain,string"`
	TmpCode       int                      `json:"weatherCode,string"`
	TmpDesc       []struct{ Value string } `json:"weatherDesc"`
	FeelsLikeC    *float32                 `json:",string"`
	PrecipMM      *float32                 `json:"precipMM,string"`
	TmpTempC      *float32                 `json:"tempC,string"`
	TmpTempC2     *float32                 `json:"temp_C,string"`
	TmpTime       *int                     `json:"time,string"`
	VisibleDistKM *float32                 `json:"visibility,string"`
	WindGustKmph  *float32                 `json:",string"`
	WinddirDegree *int                     `json:"winddirDegree,string"`
	WindspeedKmph *float32                 `json:"windspeedKmph,string"`
}

type wwoDay struct {
	Astronomy []struct {
		Moonrise string
		Moonset  string
		Sunrise  string
		Sunset   string
	}
	Date   string
	Hourly []wwoCond
}

type wwoResponse struct {
	Data struct {
		CurCond []wwoCond              `json:"current_condition"`
		Err     []struct{ Msg string } `json:"error"`
		Req     []struct {
			Query string `json:"query"`
			Type  string `json:"type"`
		} `json:"request"`
		Days []wwoDay `json:"weather"`
	} `json:"data"`
}

type wwoCoordinateResp struct {
	Search struct {
		Result []struct {
			Longitude *float32 `json:"longitude,string"`
			Latitude  *float32 `json:"latitude,string"`
		} `json:"result"`
	} `json:"search_api"`
}

type wwoConfig struct {
	apiKey        string
	apiKeyFile    string
	language      string
	debug         bool
	baseURL       string
	searchBaseURL string
}

const (
	wwoDefaultSearchURI  = "https://api.worldweatheronline.com/premium/v1/search.ashx?"
	wwoDefaultWeatherURI = "https://api.worldweatheronline.com/premium/v1/weather.ashx?"
)

var wwoCodes = map[int]iface.WeatherCode{
	113: iface.CodeSunny,
	116: iface.CodePartlyCloudy,
	119: iface.CodeCloudy,
	122: iface.CodeVeryCloudy,
	143: iface.CodeFog,
	176: iface.CodeLightShowers,
	179: iface.CodeLightSleetShowers,
	182: iface.CodeLightSleet,
	185: iface.CodeLightSleet,
	200: iface.CodeThunderyShowers,
	227: iface.CodeLightSnow,
	230: iface.CodeHeavySnow,
	248: iface.CodeFog,
	260: iface.CodeFog,
	263: iface.CodeLightShowers,
	266: iface.CodeLightRain,
	281: iface.CodeLightSleet,
	284: iface.CodeLightSleet,
	293: iface.CodeLightRain,
	296: iface.CodeLightRain,
	299: iface.CodeHeavyShowers,
	302: iface.CodeHeavyRain,
	305: iface.CodeHeavyShowers,
	308: iface.CodeHeavyRain,
	311: iface.CodeLightSleet,
	314: iface.CodeLightSleet,
	317: iface.CodeLightSleet,
	320: iface.CodeLightSnow,
	323: iface.CodeLightSnowShowers,
	326: iface.CodeLightSnowShowers,
	329: iface.CodeHeavySnow,
	332: iface.CodeHeavySnow,
	335: iface.CodeHeavySnowShowers,
	338: iface.CodeHeavySnow,
	350: iface.CodeLightSleet,
	353: iface.CodeLightShowers,
	356: iface.CodeHeavyShowers,
	359: iface.CodeHeavyRain,
	362: iface.CodeLightSleetShowers,
	365: iface.CodeLightSleetShowers,
	368: iface.CodeLightSnowShowers,
	371: iface.CodeHeavySnowShowers,
	374: iface.CodeLightSleetShowers,
	377: iface.CodeLightSleet,
	386: iface.CodeThunderyShowers,
	389: iface.CodeThunderyHeavyRain,
	392: iface.CodeThunderySnowShowers,
	395: iface.CodeHeavySnowShowers,
}

func wwoParseCond(cond wwoCond, date time.Time) (ret iface.Cond) {
	ret.ChanceOfRainPercent = cond.TmpCor

	ret.Code = iface.CodeUnknown
	if val, ok := wwoCodes[cond.TmpCode]; ok {
		ret.Code = val
	}

	if len(cond.TmpDesc) > 0 {
		ret.Desc = cond.TmpDesc[0].Value
	}

	ret.TempC = cond.TmpTempC2
	if cond.TmpTempC != nil {
		ret.TempC = cond.TmpTempC
	}
	ret.FeelsLikeC = cond.FeelsLikeC

	if cond.PrecipMM != nil {
		ret.PrecipM = ptr(mmToM(float64(*cond.PrecipMM)))
	}

	ret.Time = date
	if cond.TmpTime != nil {
		year, month, day := date.Date()
		hour, min := *cond.TmpTime/100, *cond.TmpTime%100
		ret.Time = time.Date(year, month, day, hour, min, 0, 0, time.UTC)
	}

	if cond.VisibleDistKM != nil {
		ret.VisibleDistM = ptr(kmToM(float64(*cond.VisibleDistKM)))
	}

	if cond.WinddirDegree != nil && *cond.WinddirDegree >= 0 {
		ret.WinddirDegree = ptr(*cond.WinddirDegree % 360)
	}

	ret.WindspeedKmph = cond.WindspeedKmph
	ret.WindGustKmph = cond.WindGustKmph

	return
}

func wwoParseDay(day wwoDay, index int) (ret iface.Day) {
	//TODO: Astronomy

	ret.Date = time.Now().Add(time.Hour * 24 * time.Duration(index))
	date, err := time.Parse("2006-01-02", day.Date)
	if err == nil {
		ret.Date = date
	}

	if len(day.Hourly) > 0 {
		for _, slot := range day.Hourly {
			ret.Slots = append(ret.Slots, wwoParseCond(slot, ret.Date))
		}
	}

	return
}

func wwoUnmarshalLang(body []byte, r *wwoResponse, lang string) error {
	var rv map[string]interface{}
	if err := json.Unmarshal(body, &rv); err != nil {
		return err
	}
	if data, ok := rv["data"].(map[string]interface{}); ok {
		if ccs, ok := data["current_condition"].([]interface{}); ok {
			for _, cci := range ccs {
				cc, ok := cci.(map[string]interface{})
				if !ok {
					continue
				}
				langs, ok := cc["lang_"+lang].([]interface{})
				if !ok || len(langs) == 0 {
					continue
				}
				weatherDesc, ok := cc["weatherDesc"].([]interface{})
				if !ok || len(weatherDesc) == 0 {
					continue
				}
				weatherDesc[0] = langs[0]
			}
		}
		if ws, ok := data["weather"].([]interface{}); ok {
			for _, wi := range ws {
				w, ok := wi.(map[string]interface{})
				if !ok {
					continue
				}
				if hs, ok := w["hourly"].([]interface{}); ok {
					for _, hi := range hs {
						h, ok := hi.(map[string]interface{})
						if !ok {
							continue
						}
						langs, ok := h["lang_"+lang].([]interface{})
						if !ok || len(langs) == 0 {
							continue
						}
						weatherDesc, ok := h["weatherDesc"].([]interface{})
						if !ok || len(weatherDesc) == 0 {
							continue
						}
						weatherDesc[0] = langs[0]
					}
				}
			}
		}
	}
	var buf bytes.Buffer
	if err := json.NewEncoder(&buf).Encode(rv); err != nil {
		return err
	}
	return json.NewDecoder(&buf).Decode(r)
}

func (c *wwoConfig) Setup() {
	flag.StringVar(&c.apiKey, "wwo-api-key", "", "worldweatheronline backend: the api `KEY` to use")
	flag.StringVar(&c.apiKeyFile, "wwo-api-key-file", "", "worldweatheronline backend: the path to a `FILE` containing the api key")
	flag.StringVar(&c.language, "wwo-lang", "en", "worldweatheronline backend: the `LANGUAGE` to request from worldweatheronline")
	flag.BoolVar(&c.debug, "wwo-debug", false, "worldweatheronline backend: print raw requests and responses")
}

func (c *wwoConfig) getCoordinatesFromAPI(ctx context.Context, queryParams []string, apiKey string, res chan *iface.LatLon) {
	searchBase := c.searchBaseURL
	if searchBase == "" {
		searchBase = wwoDefaultSearchURI
	}
	requri := searchBase + strings.Join(queryParams, "&")

	var coordResp wwoCoordinateResp
	if err := fetchJSON(ctx, requri, apiKey, c.debug, &coordResp); err != nil {
		log.Println("worldweatheronline: unable to fetch geo location:", err)
		res <- nil
		return
	}

	r := coordResp.Search.Result
	if len(r) < 1 || r[0].Latitude == nil || r[0].Longitude == nil {
		log.Println("worldweatheronline: malformed geo location response")
		res <- nil
		return
	}

	res <- &iface.LatLon{Latitude: *r[0].Latitude, Longitude: *r[0].Longitude}
}

func (c *wwoConfig) Fetch(loc string, numdays int) (iface.Data, error) {
	apiKey, err := requireAPIKey(c.apiKey, c.apiKeyFile, "worldweatheronline", "")
	if err != nil {
		return iface.Data{}, err
	}

	fetchDays := max(numdays, 1)
	params := []string{"key=" + apiKey}
	if len(loc) > 0 {
		params = append(params, "q="+url.QueryEscape(loc))
	}
	params = append(params, "format=json", "num_of_days="+strconv.Itoa(fetchDays), "tp=3")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	coordChan := make(chan *iface.LatLon, 1)
	searchParams := append([]string(nil), params...)
	go c.getCoordinatesFromAPI(ctx, searchParams, apiKey, coordChan)

	if c.language != "" {
		params = append(params, "lang="+url.QueryEscape(c.language))
	}
	base := c.baseURL
	if base == "" {
		base = wwoDefaultWeatherURI
	}
	requri := base + strings.Join(params, "&")

	body, err := fetchBytes(ctx, requri, apiKey, nil, c.debug)
	if err != nil {
		return iface.Data{}, fmt.Errorf("worldweatheronline: %w", err)
	}

	var resp wwoResponse
	if c.language == "" {
		if err = json.Unmarshal(body, &resp); err != nil {
			return iface.Data{}, fmt.Errorf("worldweatheronline: unable to parse weather data: %w", err)
		}
	} else {
		if err = wwoUnmarshalLang(body, &resp, c.language); err != nil {
			return iface.Data{}, fmt.Errorf("worldweatheronline: unable to parse weather data: %w", err)
		}
	}

	if len(resp.Data.Req) < 1 {
		if len(resp.Data.Err) >= 1 {
			return iface.Data{}, fmt.Errorf("worldweatheronline: %s", resp.Data.Err[0].Msg)
		}
		return iface.Data{}, fmt.Errorf("worldweatheronline: malformed response")
	}

	ret := iface.Data{
		Location: resp.Data.Req[0].Type + ": " + resp.Data.Req[0].Query,
		GeoLoc:   <-coordChan,
	}

	if len(resp.Data.CurCond) > 0 {
		ret.Current = wwoParseCond(resp.Data.CurCond[0], time.Now())
	}

	if resp.Data.Days != nil && numdays > 0 {
		days := resp.Data.Days
		if len(days) > numdays {
			days = days[:numdays]
		}
		for i, day := range days {
			ret.Forecast = append(ret.Forecast, wwoParseDay(day, i))
		}
	}

	return ret, nil
}

func init() {
	iface.AllBackends["worldweatheronline"] = &wwoConfig{}
}
