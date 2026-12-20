package backends

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/schachmat/wego/iface"
)

var CAIYUNAPI = "https://api.caiyunapp.com/v2.6/%s/%s/weather?lang=%s&dailysteps=%s&hourlysteps=%s&alert=true&unit=metric:v2&begin=%s&granu=%s"

const (
	CAIYUNDATE_TMPL = "2006-01-02T15:04-07:00"
)

type CaiyunConfig struct {
	apiKey     string
	apiKeyFile string
	lang       string
	debug      bool
}

func (c *CaiyunConfig) Setup() {
	flag.StringVar(&c.apiKey, "caiyun-api-key", "", "caiyun backend: the api `KEY` to use")
	flag.StringVar(&c.apiKeyFile, "caiyun-api-key-file", "", "caiyun backend: the path to a `FILE` containing the api key")
	flag.StringVar(&c.lang, "caiyun-lang", "en", "caiyun backend: the `LANGUAGE` to request from caiyunapp.com/")
	flag.BoolVar(&c.debug, "caiyun-debug", false, "caiyun backend: print raw requests and responses")
}

var SkyconToIfaceCode map[string]iface.WeatherCode

func init() {
	SkyconToIfaceCode = map[string]iface.WeatherCode{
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
}

func ParseCoordinates(latlng string) (float64, float64, error) {
	s := strings.Split(latlng, ",")
	if len(s) != 2 {
		return 0, 0, fmt.Errorf("input %v split to %v parts", latlng, len(s))
	}

	lat, err := strconv.ParseFloat(s[0], 64)
	if err != nil {
		return 0, 0, fmt.Errorf("parse Coodinates failed input %v get parts %v", latlng, s[0])
	}

	lng, err := strconv.ParseFloat(s[1], 64)
	if err != nil {
		return 0, 0, fmt.Errorf("parse Coodinates failed input %v get parts %v", latlng, s[1])
	}
	return lat, lng, nil
}

func (c *CaiyunConfig) GetWeatherDataFromLocalBegin(lng float64, lat float64, numdays int) (*CaiyunWeather, error) {
	cyLocation := fmt.Sprintf("%v,%v", lng, lat)

	localBegin, err := func() (*time.Time, error) {
		now := time.Now()
		url := fmt.Sprintf(
			CAIYUNAPI, c.apiKey, cyLocation, c.lang,
			strconv.FormatInt(int64(numdays), 10), strconv.FormatInt(int64(numdays)*24, 10),
			strconv.FormatInt(now.Unix(), 10),
			"realtime",
		)
		url += "&fields=temperature"
		resp, err := httpClient.Get(url)
		if err != nil {
			return nil, fmt.Errorf("%s", RedactAPIKey(err.Error(), c.apiKey))
		}
		defer func() { _ = resp.Body.Close() }()
		if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
			body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
			return nil, fmt.Errorf("caiyun: http status %d: %s", resp.StatusCode, RedactAPIKey(strings.TrimSpace(string(body)), c.apiKey))
		}
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			return nil, err
		}
		if c.debug {
			log.Printf("caiyun request phase 1 %v \n%v\n", RedactAPIKey(url, c.apiKey), string(body))
		}
		weatherData := &CaiyunWeather{}
		if err := json.Unmarshal(body, weatherData); err != nil {
			return nil, err
		}

		loc, err := time.LoadLocation(weatherData.Timezone)
		if err != nil {
			return nil, fmt.Errorf("invalid timezone %q: %w", weatherData.Timezone, err)
		}
		localNow := now.In(loc)
		localBegin := time.Date(localNow.Year(), localNow.Month(), localNow.Day(), 0, 0, 0, 0, loc)
		return &localBegin, nil
	}()
	if err != nil {
		return nil, err
	}

	url := fmt.Sprintf(
		CAIYUNAPI, c.apiKey, cyLocation, c.lang,
		strconv.FormatInt(int64(numdays), 10), strconv.FormatInt(int64(numdays)*24, 10),
		strconv.FormatInt(localBegin.Unix(), 10),
		"realtime,minutely,hourly,daily",
	)
	resp, err := httpClient.Get(url)
	if err != nil {
		return nil, fmt.Errorf("%s", RedactAPIKey(err.Error(), c.apiKey))
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return nil, fmt.Errorf("caiyun: http status %d: %s", resp.StatusCode, RedactAPIKey(strings.TrimSpace(string(body)), c.apiKey))
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if c.debug {
		log.Printf("caiyun request phase 2 %v \n%v\n", RedactAPIKey(url, c.apiKey), string(body))
	}
	weatherData := &CaiyunWeather{}
	if err := json.Unmarshal(body, weatherData); err != nil {
		return nil, err
	}
	return weatherData, nil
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
		return time.Time{}, fmt.Errorf("invalid astro time %q", hhmm)
	}
	hour, err := strconv.Atoi(s[0])
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid astro hour in %q: %w", hhmm, err)
	}
	minute, err := strconv.Atoi(s[1])
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid astro minute in %q: %w", hhmm, err)
	}
	return time.Date(date.Year(), date.Month(), date.Day(), hour, minute, 0, 0, date.Location()), nil
}

func parseCaiyunData(weatherData *CaiyunWeather, numdays int) (iface.Data, error) {
	res := iface.Data{}
	res.Current.Desc = weatherData.Result.Minutely.Description + "\t" + weatherData.Result.Hourly.Description

	res.Current.TempC = func() *float32 {
		x := float32(weatherData.Result.Realtime.Temperature)
		return &x
	}()
	if code, ok := SkyconToIfaceCode[weatherData.Result.Realtime.Skycon]; ok {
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
	res.Current.WinddirDegree = func() *int {
		x := int(weatherData.Result.Realtime.Wind.Direction)
		return &x
	}()
	res.Current.WindspeedKmph = func() *float32 {
		x := float32(weatherData.Result.Realtime.Wind.Speed)
		return &x
	}()
	res.Current.PrecipM = func() *float32 {
		x := float32(weatherData.Result.Realtime.Precipitation.Local.Intensity) / 1000
		return &x
	}()
	res.Current.FeelsLikeC = func() *float32 {
		x := float32(weatherData.Result.Realtime.ApparentTemperature)
		return &x
	}()
	res.Current.Humidity = func() *int {
		x := int(weatherData.Result.Realtime.Humidity * 100)
		return &x
	}()
	if len(weatherData.Result.Minutely.Probability) > 0 {
		x := int(weatherData.Result.Minutely.Probability[0] * 100)
		res.Current.ChanceOfRainPercent = &x
	}
	// Caiyun unit=metric:v2 returns visibility in km; convert to meters.
	res.Current.VisibleDistM = func() *float32 {
		x := float32(weatherData.Result.Realtime.Visibility) * 1000
		return &x
	}()
	loc, err := time.LoadLocation(weatherData.Timezone)
	if err != nil {
		return iface.Data{}, fmt.Errorf("invalid timezone %q: %w", weatherData.Timezone, err)
	}
	res.Current.Time = time.Now().In(loc)

	dailyDataSlice := []iface.Day{}
	days := 0
	if numdays > 0 {
		weatherDailyData := weatherData.Result.Daily
		if len(weatherDailyData.Temperature) == 0 {
			return iface.Data{}, fmt.Errorf("caiyun: missing daily temperature data")
		}
		days = min(numdays, len(weatherDailyData.Temperature))
		if len(weatherDailyData.Astro) < days {
			return iface.Data{}, fmt.Errorf("caiyun: incomplete daily astro data: got %d, need %d", len(weatherDailyData.Astro), days)
		}
	}
	for i := 0; i < days; i++ {
		weatherDailyData := weatherData.Result.Daily
		dayDate, err := time.Parse(CAIYUNDATE_TMPL, weatherDailyData.Temperature[i].Date)
		if err != nil {
			return iface.Data{}, fmt.Errorf("invalid daily date %q: %w", weatherDailyData.Temperature[i].Date, err)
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
			slotTime, err := time.Parse(CAIYUNDATE_TMPL, houryTmp.Datetime)
			if err != nil {
				return iface.Data{}, fmt.Errorf("invalid hourly date %q: %w", houryTmp.Datetime, err)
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
			dailyData.Slots = append(dailyData.Slots, iface.Cond{
				TempC: func() *float32 {
					x := float32(houryTmp.Value)
					return &x
				}(),
				VisibleDistM: func() *float32 {
					x := float32(weatherHourlyData.Visibility[index].Value) * 1000
					return &x
				}(),
				Humidity: func() *int {
					x := int(weatherHourlyData.Humidity[index].Value * 100)
					return &x
				}(),
				WindspeedKmph: func() *float32 {
					x := float32(weatherHourlyData.Wind[index].Speed)
					return &x
				}(),
				WinddirDegree: func() *int {
					x := int(weatherHourlyData.Wind[index].Direction)
					return &x
				}(),
				Time: slotTime,
				Code: func() iface.WeatherCode {
					if code, ok := SkyconToIfaceCode[weatherHourlyData.Skycon[index].Value]; ok {
						return code
					}
					return iface.CodeUnknown
				}(),
				PrecipM: func() *float32 {
					x := float32(weatherHourlyData.Precipitation[index].Value) / 1000
					return &x
				}(),
				FeelsLikeC: func() *float32 {
					x := float32(weatherHourlyData.ApparentTemperature[index].Value)
					return &x
				}(),
			})
		}

		dailyDataSlice = append(dailyDataSlice, dailyData)
	}
	res.Forecast = dailyDataSlice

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
	return res, nil
}

func (c *CaiyunConfig) Fetch(location string, numdays int) (iface.Data, error) {
	apiKey, err := ResolveAPIKey(c.apiKey, c.apiKeyFile)
	if err != nil {
		return iface.Data{}, fmt.Errorf("failed to read caiyun API key file: %w", err)
	}
	if apiKey == "" {
		return iface.Data{}, fmt.Errorf("no caiyun API key specified")
	}
	c.apiKey = apiKey

	if c.debug {
		log.Printf("caiyun location %v", location)
	}
	coords, displayName, err := ResolveLatLon(location)
	if err != nil {
		return iface.Data{}, err
	}
	lat, lng, err := ParseCoordinates(coords)
	if err != nil {
		return iface.Data{}, err
	}
	weatherData, err := c.GetWeatherDataFromLocalBegin(lng, lat, numdays)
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
	iface.AllBackends["caiyunapp.com"] = &CaiyunConfig{}
}

type CaiyunWeather struct {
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
			Status      string  `json:"status"`
			Temperature float64 `json:"temperature"`
			Humidity    float64 `json:"humidity"`
			Cloudrate   float64 `json:"cloudrate"`
			Skycon      string  `json:"skycon"`
			Visibility  float64 `json:"visibility"`
			Dswrf       float64 `json:"dswrf"`
			Wind        struct {
				Speed     float64 `json:"speed"`
				Direction float64 `json:"direction"`
			} `json:"wind"`
			Pressure            float64 `json:"pressure"`
			ApparentTemperature float64 `json:"apparent_temperature"`
			Precipitation       struct {
				Local struct {
					Status     string  `json:"status"`
					Datasource string  `json:"datasource"`
					Intensity  float64 `json:"intensity"`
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
