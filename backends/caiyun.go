package backends

import (
	"context"
	"flag"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/schachmat/wego/iface"
)

const (
	caiyunDefaultURI = "https://api.caiyunapp.com/v2.6/%s/%s/weather?lang=%s&dailysteps=%s&hourlysteps=%s&alert=true&unit=metric:v2&begin=%s&granu=%s"
	caiyunDateLayout = "2006-01-02T15:04-07:00"
)

type caiyunConfig struct {
	apiKey     string
	apiKeyFile string
	lang       string
	debug      bool
	baseURL    string
}

func (c *caiyunConfig) Setup() {
	flag.StringVar(&c.apiKey, "caiyun-api-key", "", "caiyun backend: the api `KEY` to use")
	flag.StringVar(&c.apiKeyFile, "caiyun-api-key-file", "", "caiyun backend: the path to a `FILE` containing the api key")
	flag.StringVar(&c.lang, "caiyun-lang", "", "caiyun backend: the `LANGUAGE` to request from caiyunapp.com/ (empty inherits --lang, default en)")
	flag.BoolVar(&c.debug, "caiyun-debug", false, "caiyun backend: print raw requests and responses")
}

func (c *caiyunConfig) Lang() string        { return c.lang }
func (c *caiyunConfig) SetLang(lang string) { c.lang = lang }

var caiyunCodes = map[string]iface.WeatherCode{
	"CLEAR_DAY":           iface.CodeSunny,
	"CLEAR_NIGHT":         iface.CodeSunny,
	"PARTLY_CLOUDY_DAY":   iface.CodePartlyCloudy,
	"PARTLY_CLOUDY_NIGHT": iface.CodePartlyCloudy,
	"CLOUDY":              iface.CodeCloudy,
	"LIGHT_HAZE":          iface.CodeUnknown,
	"MODERATE_HAZE":       iface.CodeUnknown,
	"HEAVY_HAZE":          iface.CodeUnknown,
	"LIGHT_RAIN":          iface.CodeLightRain,
	"MODERATE_RAIN":       iface.CodeLightRain,
	"HEAVY_RAIN":          iface.CodeHeavyRain,
	"STORM_RAIN":          iface.CodeHeavyRain,
	"FOG":                 iface.CodeFog,
	"LIGHT_SNOW":          iface.CodeLightSnow,
	"MODERATE_SNOW":       iface.CodeLightSnow,
	"HEAVY_SNOW":          iface.CodeHeavySnow,
	"STORM_SNOW":          iface.CodeHeavySnow,
	"DUST":                iface.CodeUnknown,
	"SAND":                iface.CodeUnknown,
	"WIND":                iface.CodeUnknown,
}

func (c *caiyunConfig) getWeatherDataFromLocalBegin(ctx context.Context, lng float64, lat float64, numdays int, apiKey string) (*caiyunWeather, error) {
	cyLocation := fmt.Sprintf("%v,%v", lng, lat)
	fetchDays := max(numdays, 1)
	dailySteps := strconv.Itoa(fetchDays)
	hourlySteps := strconv.Itoa(fetchDays * 24)
	base := c.baseURL
	if base == "" {
		base = caiyunDefaultURI
	}

	lang := strings.TrimSpace(c.lang)
	if lang == "" {
		lang = "en"
	}
	escapedLang := url.QueryEscape(lang)

	now := time.Now()
	phase1URL := fmt.Sprintf(
		base, apiKey, cyLocation, escapedLang,
		dailySteps, hourlySteps,
		strconv.FormatInt(now.Unix(), 10),
		"realtime",
	) + "&fields=temperature"

	var phase1 caiyunWeather
	if err := fetchJSON(ctx, phase1URL, apiKey, c.debug, &phase1); err != nil {
		return nil, fmt.Errorf("caiyun: %w", err)
	}
	loc, err := time.LoadLocation(phase1.Timezone)
	if err != nil {
		return nil, fmt.Errorf("caiyun: invalid timezone %q: %w", phase1.Timezone, err)
	}
	localNow := now.In(loc)
	localBegin := time.Date(localNow.Year(), localNow.Month(), localNow.Day(), 0, 0, 0, 0, loc)

	phase2URL := fmt.Sprintf(
		base, apiKey, cyLocation, escapedLang,
		dailySteps, hourlySteps,
		strconv.FormatInt(localBegin.Unix(), 10),
		"realtime,minutely,hourly,daily",
	)
	var weatherData caiyunWeather
	if err := fetchJSON(ctx, phase2URL, apiKey, c.debug, &weatherData); err != nil {
		return nil, fmt.Errorf("caiyun: %w", err)
	}
	return &weatherData, nil
}

func caiyunAlertSeverity(code string) string {
	if len(code) < 2 {
		return ""
	}
	switch code[len(code)-2:] {
	case "01":
		return "Advisory"
	case "02":
		return "Watch"
	case "03":
		return "Warning"
	case "04":
		return "Extreme"
	default:
		return ""
	}
}

func parseCaiyunClockTime(date time.Time, hhmm string) (time.Time, error) {
	s := strings.Split(hhmm, ":")
	if len(s) < 2 {
		return time.Time{}, fmt.Errorf("caiyun: invalid astro time %q", hhmm)
	}
	hour, err := strconv.Atoi(s[0])
	if err != nil {
		return time.Time{}, fmt.Errorf("caiyun: invalid astro hour in %q: %w", hhmm, err)
	}
	minute, err := strconv.Atoi(s[1])
	if err != nil {
		return time.Time{}, fmt.Errorf("caiyun: invalid astro minute in %q: %w", hhmm, err)
	}
	return time.Date(date.Year(), date.Month(), date.Day(), hour, minute, 0, 0, date.Location()), nil
}

func parseCaiyunData(weatherData *caiyunWeather, numdays int) (iface.Data, error) {
	res := iface.Data{}
	res.Current.Desc = weatherData.Result.Minutely.Description + "\t" + weatherData.Result.Hourly.Description

	rt := weatherData.Result.Realtime
	if rt.Temperature != nil {
		res.Current.TempC = ptr(float32(*rt.Temperature))
	}
	if code, ok := caiyunCodes[rt.Skycon]; ok {
		res.Current.Code = code
	} else {
		res.Current.Code = iface.CodeUnknown
	}
	if adcodes := weatherData.Result.Alert.Adcodes; len(adcodes) != 0 {
		switch len(adcodes) {
		case 3:
			res.Location = adcodes[1].Name + adcodes[2].Name
		case 2:
			res.Location = adcodes[0].Name + adcodes[1].Name
		case 1:
			res.Location = adcodes[0].Name
		}
	}
	if rt.Wind.Direction != nil {
		res.Current.WinddirDegree = ptr(int(*rt.Wind.Direction))
	}
	// Caiyun unit=metric:v2 already returns wind speed in km/h.
	if rt.Wind.Speed != nil {
		res.Current.WindspeedKmph = ptr(float32(*rt.Wind.Speed))
	}
	if rt.Precipitation.Local.Intensity != nil {
		res.Current.PrecipM = ptr(mmToM(*rt.Precipitation.Local.Intensity))
	}
	if rt.ApparentTemperature != nil {
		res.Current.FeelsLikeC = ptr(float32(*rt.ApparentTemperature))
	}
	if rt.Humidity != nil {
		res.Current.Humidity = ptr(fracToPct(*rt.Humidity))
	}
	if len(weatherData.Result.Minutely.Probability) > 0 {
		res.Current.ChanceOfRainPercent = ptr(fracToPct(weatherData.Result.Minutely.Probability[0]))
	}
	// Caiyun unit=metric:v2 returns visibility in km; convert to meters.
	if rt.Visibility != nil {
		res.Current.VisibleDistM = ptr(kmToM(*rt.Visibility))
	}
	loc, err := time.LoadLocation(weatherData.Timezone)
	if err != nil {
		return iface.Data{}, fmt.Errorf("caiyun: invalid timezone %q: %w", weatherData.Timezone, err)
	}
	res.Current.Time = time.Now().In(loc)

	if len(weatherData.Location) >= 2 {
		res.GeoLoc = &iface.LatLon{
			Latitude:  float32(weatherData.Location[0]),
			Longitude: float32(weatherData.Location[1]),
		}
	}
	for _, a := range weatherData.Result.Alert.Content {
		res.Alerts = append(res.Alerts, iface.Alert{
			Title:       a.Title,
			Severity:    caiyunAlertSeverity(a.Code),
			Description: a.Description,
		})
	}

	if numdays <= 0 {
		return res, nil
	}

	weatherDailyData := weatherData.Result.Daily
	if len(weatherDailyData.Temperature) == 0 {
		return iface.Data{}, fmt.Errorf("caiyun: missing daily temperature data")
	}
	days := min(numdays, len(weatherDailyData.Temperature))
	if len(weatherDailyData.Astro) < days {
		return iface.Data{}, fmt.Errorf("caiyun: incomplete daily astro data: got %d, need %d", len(weatherDailyData.Astro), days)
	}

	dailyDataSlice := make([]iface.Day, 0, days)
	for i := 0; i < days; i++ {
		dayDate, err := time.Parse(caiyunDateLayout, weatherDailyData.Temperature[i].Date)
		if err != nil {
			return iface.Data{}, fmt.Errorf("caiyun: invalid daily date %q: %w", weatherDailyData.Temperature[i].Date, err)
		}
		sunrise, err := parseCaiyunClockTime(dayDate, weatherDailyData.Astro[i].Sunrise.Time)
		if err != nil {
			return iface.Data{}, err
		}
		sunset, err := parseCaiyunClockTime(dayDate, weatherDailyData.Astro[i].Sunset.Time)
		if err != nil {
			return iface.Data{}, err
		}

		dailyData := iface.Day{
			Date:  dayDate,
			Slots: []iface.Cond{},
			Astronomy: iface.Astro{
				Sunrise: sunrise,
				Sunset:  sunset,
			},
		}

		dateStr := dayDate.Format("2006-01-02")
		weatherHourlyData := weatherData.Result.Hourly

		for index, houryTmp := range weatherHourlyData.Temperature {
			if !strings.Contains(houryTmp.Datetime, dateStr) {
				continue
			}
			slotTime, err := time.Parse(caiyunDateLayout, houryTmp.Datetime)
			if err != nil {
				return iface.Data{}, fmt.Errorf("caiyun: invalid hourly date %q: %w", houryTmp.Datetime, err)
			}
			if index >= len(weatherHourlyData.Visibility) {
				return iface.Data{}, fmt.Errorf("caiyun: incomplete hourly visibility data at index %d", index)
			}
			if index >= len(weatherHourlyData.Humidity) {
				return iface.Data{}, fmt.Errorf("caiyun: incomplete hourly humidity data at index %d", index)
			}
			if index >= len(weatherHourlyData.Wind) {
				return iface.Data{}, fmt.Errorf("caiyun: incomplete hourly wind data at index %d", index)
			}
			if index >= len(weatherHourlyData.Skycon) {
				return iface.Data{}, fmt.Errorf("caiyun: incomplete hourly skycon data at index %d", index)
			}
			if index >= len(weatherHourlyData.Precipitation) {
				return iface.Data{}, fmt.Errorf("caiyun: incomplete hourly precipitation data at index %d", index)
			}
			if index >= len(weatherHourlyData.ApparentTemperature) {
				return iface.Data{}, fmt.Errorf("caiyun: incomplete hourly apparent_temperature data at index %d", index)
			}
			code := iface.CodeUnknown
			if c, ok := caiyunCodes[weatherHourlyData.Skycon[index].Value]; ok {
				code = c
			}
			dailyData.Slots = append(dailyData.Slots, iface.Cond{
				TempC:         ptr(float32(houryTmp.Value)),
				VisibleDistM:  ptr(kmToM(weatherHourlyData.Visibility[index].Value)),
				Humidity:      ptr(fracToPct(weatherHourlyData.Humidity[index].Value)),
				WindspeedKmph: ptr(float32(weatherHourlyData.Wind[index].Speed)),
				WinddirDegree: ptr(int(weatherHourlyData.Wind[index].Direction)),
				Time:          slotTime,
				Code:          code,
				PrecipM:       ptr(mmToM(weatherHourlyData.Precipitation[index].Value)),
				FeelsLikeC:    ptr(float32(weatherHourlyData.ApparentTemperature[index].Value)),
			})
		}

		dailyDataSlice = append(dailyDataSlice, dailyData)
	}
	res.Forecast = dailyDataSlice
	return res, nil
}

func (c *caiyunConfig) Fetch(ctx context.Context, location string, numdays int) (iface.Data, error) {
	apiKey, err := requireAPIKey(c.apiKey, c.apiKeyFile, "caiyun", "")
	if err != nil {
		return iface.Data{}, err
	}

	debugf(c.debug, "caiyun location %v", location)
	coords, displayName, err := ResolveLatLon(ctx, location)
	if err != nil {
		return iface.Data{}, fmt.Errorf("caiyun: %w", err)
	}
	lat, lng, ok := parseLatLon(coords)
	if !ok {
		return iface.Data{}, fmt.Errorf("caiyun: invalid coordinates %q: expected lat,lon", coords)
	}
	weatherData, err := c.getWeatherDataFromLocalBegin(ctx, lng, lat, numdays, apiKey)
	if err != nil {
		return iface.Data{}, err
	}
	data, err := parseCaiyunData(weatherData, numdays)
	if err != nil {
		return iface.Data{}, err
	}
	if data.Location == "" {
		data.Location = displayName
	}
	return data, nil
}

func init() {
	iface.AllBackends["caiyun"] = &caiyunConfig{}
}

type caiyunWeather struct {
	Status     string    `json:"status"`
	APIVersion string    `json:"api_version"`
	APIStatus  string    `json:"api_status"`
	Lang       string    `json:"lang"`
	Unit       string    `json:"unit"`
	Tzshift    int       `json:"tzshift"`
	Timezone   string    `json:"timezone"`
	ServerTime int       `json:"server_time"`
	Location   []float64 `json:"location"`
	Result     struct {
		Alert struct {
			Status  string `json:"status"`
			Content []struct {
				Province      string    `json:"province"`
				Status        string    `json:"status"`
				Code          string    `json:"code"`
				Description   string    `json:"description"`
				RegionID      string    `json:"regionId"`
				County        string    `json:"county"`
				Pubtimestamp  int       `json:"pubtimestamp"`
				Latlon        []float64 `json:"latlon"`
				City          string    `json:"city"`
				AlertID       string    `json:"alertId"`
				Title         string    `json:"title"`
				Adcode        string    `json:"adcode"`
				Source        string    `json:"source"`
				Location      string    `json:"location"`
				RequestStatus string    `json:"request_status"`
			} `json:"content"`
			Adcodes []struct {
				Adcode int    `json:"adcode"`
				Name   string `json:"name"`
			} `json:"adcodes"`
		} `json:"alert"`
		Realtime struct {
			Status      string   `json:"status"`
			Temperature *float64 `json:"temperature"`
			Humidity    *float64 `json:"humidity"`
			Cloudrate   float64  `json:"cloudrate"`
			Skycon      string   `json:"skycon"`
			Visibility  *float64 `json:"visibility"`
			Dswrf       float64  `json:"dswrf"`
			Wind        struct {
				Speed     *float64 `json:"speed"`
				Direction *float64 `json:"direction"`
			} `json:"wind"`
			Pressure            float64  `json:"pressure"`
			ApparentTemperature *float64 `json:"apparent_temperature"`
			Precipitation       struct {
				Local struct {
					Status     string   `json:"status"`
					Datasource string   `json:"datasource"`
					Intensity  *float64 `json:"intensity"`
				} `json:"local"`
				Nearest struct {
					Status    string  `json:"status"`
					Distance  float64 `json:"distance"`
					Intensity float64 `json:"intensity"`
				} `json:"nearest"`
			} `json:"precipitation"`
			AirQuality struct {
				Pm25 int     `json:"pm25"`
				Pm10 int     `json:"pm10"`
				O3   int     `json:"o3"`
				So2  int     `json:"so2"`
				No2  int     `json:"no2"`
				Co   float64 `json:"co"`
				Aqi  struct {
					Chn int `json:"chn"`
					Usa int `json:"usa"`
				} `json:"aqi"`
				Description struct {
					Chn string `json:"chn"`
					Usa string `json:"usa"`
				} `json:"description"`
			} `json:"air_quality"`
			LifeIndex struct {
				Ultraviolet struct {
					Index float64 `json:"index"`
					Desc  string  `json:"desc"`
				} `json:"ultraviolet"`
				Comfort struct {
					Index int    `json:"index"`
					Desc  string `json:"desc"`
				} `json:"comfort"`
			} `json:"life_index"`
		} `json:"realtime"`
		Minutely struct {
			Status          string    `json:"status"`
			Datasource      string    `json:"datasource"`
			Precipitation2H []float64 `json:"precipitation_2h"`
			Precipitation   []float64 `json:"precipitation"`
			Probability     []float64 `json:"probability"`
			Description     string    `json:"description"`
		} `json:"minutely"`
		Hourly struct {
			Status        string `json:"status"`
			Description   string `json:"description"`
			Precipitation []struct {
				Datetime string  `json:"datetime"`
				Value    float64 `json:"value"`
			} `json:"precipitation"`
			Temperature []struct {
				Datetime string  `json:"datetime"`
				Value    float64 `json:"value"`
			} `json:"temperature"`
			ApparentTemperature []struct {
				Datetime string  `json:"datetime"`
				Value    float64 `json:"value"`
			} `json:"apparent_temperature"`
			Wind []struct {
				Datetime  string  `json:"datetime"`
				Speed     float64 `json:"speed"`
				Direction float64 `json:"direction"`
			} `json:"wind"`
			Humidity []struct {
				Datetime string  `json:"datetime"`
				Value    float64 `json:"value"`
			} `json:"humidity"`
			Cloudrate []struct {
				Datetime string  `json:"datetime"`
				Value    float64 `json:"value"`
			} `json:"cloudrate"`
			Skycon []struct {
				Datetime string `json:"datetime"`
				Value    string `json:"value"`
			} `json:"skycon"`
			Pressure []struct {
				Datetime string  `json:"datetime"`
				Value    float64 `json:"value"`
			} `json:"pressure"`
			Visibility []struct {
				Datetime string  `json:"datetime"`
				Value    float64 `json:"value"`
			} `json:"visibility"`
			Dswrf []struct {
				Datetime string  `json:"datetime"`
				Value    float64 `json:"value"`
			} `json:"dswrf"`
			AirQuality struct {
				Aqi []struct {
					Datetime string `json:"datetime"`
					Value    struct {
						Chn int `json:"chn"`
						Usa int `json:"usa"`
					} `json:"value"`
				} `json:"aqi"`
				Pm25 []struct {
					Datetime string `json:"datetime"`
					Value    int    `json:"value"`
				} `json:"pm25"`
			} `json:"air_quality"`
		} `json:"hourly"`
		Daily struct {
			Status string `json:"status"`
			Astro  []struct {
				Date    string `json:"date"`
				Sunrise struct {
					Time string `json:"time"`
				} `json:"sunrise"`
				Sunset struct {
					Time string `json:"time"`
				} `json:"sunset"`
			} `json:"astro"`
			Precipitation []struct {
				Date string  `json:"date"`
				Max  float64 `json:"max"`
				Min  float64 `json:"min"`
				Avg  float64 `json:"avg"`
			} `json:"precipitation"`
			Temperature []struct {
				Date string  `json:"date"`
				Max  float64 `json:"max"`
				Min  float64 `json:"min"`
				Avg  float64 `json:"avg"`
			} `json:"temperature"`
			Temperature08H20H []struct {
				Date string  `json:"date"`
				Max  float64 `json:"max"`
				Min  float64 `json:"min"`
				Avg  float64 `json:"avg"`
			} `json:"temperature_08h_20h"`
			Temperature20H32H []struct {
				Date string  `json:"date"`
				Max  float64 `json:"max"`
				Min  float64 `json:"min"`
				Avg  float64 `json:"avg"`
			} `json:"temperature_20h_32h"`
			Wind []struct {
				Date string `json:"date"`
				Max  struct {
					Speed     float64 `json:"speed"`
					Direction float64 `json:"direction"`
				} `json:"max"`
				Min struct {
					Speed     float64 `json:"speed"`
					Direction float64 `json:"direction"`
				} `json:"min"`
				Avg struct {
					Speed     float64 `json:"speed"`
					Direction float64 `json:"direction"`
				} `json:"avg"`
			} `json:"wind"`
			Wind08H20H []struct {
				Date string `json:"date"`
				Max  struct {
					Speed     float64 `json:"speed"`
					Direction float64 `json:"direction"`
				} `json:"max"`
				Min struct {
					Speed     float64 `json:"speed"`
					Direction float64 `json:"direction"`
				} `json:"min"`
				Avg struct {
					Speed     float64 `json:"speed"`
					Direction float64 `json:"direction"`
				} `json:"avg"`
			} `json:"wind_08h_20h"`
			Wind20H32H []struct {
				Date string `json:"date"`
				Max  struct {
					Speed     float64 `json:"speed"`
					Direction float64 `json:"direction"`
				} `json:"max"`
				Min struct {
					Speed     float64 `json:"speed"`
					Direction float64 `json:"direction"`
				} `json:"min"`
				Avg struct {
					Speed     float64 `json:"speed"`
					Direction float64 `json:"direction"`
				} `json:"avg"`
			} `json:"wind_20h_32h"`
			Humidity []struct {
				Date string  `json:"date"`
				Max  float64 `json:"max"`
				Min  float64 `json:"min"`
				Avg  float64 `json:"avg"`
			} `json:"humidity"`
			Cloudrate []struct {
				Date string  `json:"date"`
				Max  float64 `json:"max"`
				Min  float64 `json:"min"`
				Avg  float64 `json:"avg"`
			} `json:"cloudrate"`
			Pressure []struct {
				Date string  `json:"date"`
				Max  float64 `json:"max"`
				Min  float64 `json:"min"`
				Avg  float64 `json:"avg"`
			} `json:"pressure"`
			Visibility []struct {
				Date string  `json:"date"`
				Max  float64 `json:"max"`
				Min  float64 `json:"min"`
				Avg  float64 `json:"avg"`
			} `json:"visibility"`
			Dswrf []struct {
				Date string  `json:"date"`
				Max  float64 `json:"max"`
				Min  float64 `json:"min"`
				Avg  float64 `json:"avg"`
			} `json:"dswrf"`
			AirQuality struct {
				Aqi []struct {
					Date string `json:"date"`
					Max  struct {
						Chn int `json:"chn"`
						Usa int `json:"usa"`
					} `json:"max"`
					Avg struct {
						Chn float64 `json:"chn"`
						Usa float64 `json:"usa"`
					} `json:"avg"`
					Min struct {
						Chn int `json:"chn"`
						Usa int `json:"usa"`
					} `json:"min"`
				} `json:"aqi"`
				Pm25 []struct {
					Date string  `json:"date"`
					Max  int     `json:"max"`
					Avg  float64 `json:"avg"`
					Min  int     `json:"min"`
				} `json:"pm25"`
			} `json:"air_quality"`
			Skycon []struct {
				Date  string `json:"date"`
				Value string `json:"value"`
			} `json:"skycon"`
			Skycon08H20H []struct {
				Date  string `json:"date"`
				Value string `json:"value"`
			} `json:"skycon_08h_20h"`
			Skycon20H32H []struct {
				Date  string `json:"date"`
				Value string `json:"value"`
			} `json:"skycon_20h_32h"`
			LifeIndex struct {
				Ultraviolet []struct {
					Date  string `json:"date"`
					Index string `json:"index"`
					Desc  string `json:"desc"`
				} `json:"ultraviolet"`
				CarWashing []struct {
					Date  string `json:"date"`
					Index string `json:"index"`
					Desc  string `json:"desc"`
				} `json:"carWashing"`
				Dressing []struct {
					Date  string `json:"date"`
					Index string `json:"index"`
					Desc  string `json:"desc"`
				} `json:"dressing"`
				Comfort []struct {
					Date  string `json:"date"`
					Index string `json:"index"`
					Desc  string `json:"desc"`
				} `json:"comfort"`
				ColdRisk []struct {
					Date  string `json:"date"`
					Index string `json:"index"`
					Desc  string `json:"desc"`
				} `json:"coldRisk"`
			} `json:"life_index"`
		} `json:"daily"`
		Primary          int    `json:"primary"`
		ForecastKeypoint string `json:"forecast_keypoint"`
	} `json:"result"`
}
