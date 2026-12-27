package backends

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/schachmat/wego/iface"
)

var (
	geocodeURI      = "https://geocoding-api.open-meteo.com/v1/search?name=%s&count=1&language=en&format=json"
	timezoneURI     = "https://api.open-meteo.com/v1/forecast?timezone=auto&%s"
	geocodeCacheDir = ""

	// timezoneLookup allows ResolveLatLonZone to ask Open-Meteo for the time
	// zone of "lat,lon" locations. When false, the system time zone is used.
	timezoneLookup = true
)

// Setup registers the global backend flags. It is called once per invocation
// while flag.CommandLine is bound to the invocation's FlagSet.
func Setup() {
	flag.BoolVar(&timezoneLookup, "timezone-lookup", true, "Look up the time zone of lat,lon locations at Open-Meteo (rounded to about 10 km) for backends that only report UTC times (yrno, smhi); false uses the system time zone")
}

const geocodeCacheTTL = 30 * 24 * time.Hour

type geocodeResponse struct {
	Results []struct {
		Name        string  `json:"name"`
		CountryCode string  `json:"country_code"`
		Latitude    float64 `json:"latitude"`
		Longitude   float64 `json:"longitude"`
		Timezone    string  `json:"timezone"`
	} `json:"results"`
}

type geocodeCacheEntry struct {
	Expires     time.Time `json:"expires"`
	Lat         float32   `json:"lat"`
	Lon         float32   `json:"lon"`
	DisplayName string    `json:"display_name"`
	Timezone    string    `json:"timezone,omitempty"`
}

func parseCoordPart(s string) (float64, bool) {
	if s == "" || strings.ContainsAny(s, "eEpP_ \t\r\n") {
		return 0, false
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	return v, true
}

// parseLatLon strictly parses a "lat,lon" coordinate pair, enforcing
// latitude in [-90, 90] and longitude in [-180, 180].
func parseLatLon(s string) (lat, lon float64, ok bool) {
	parts := strings.Split(strings.TrimSpace(s), ",")
	if len(parts) != 2 {
		return 0, 0, false
	}
	lat, ok = parseCoordPart(parts[0])
	if !ok || lat < -90 || lat > 90 {
		return 0, 0, false
	}
	lon, ok = parseCoordPart(parts[1])
	if !ok || lon < -180 || lon > 180 {
		return 0, 0, false
	}
	return lat, lon, true
}

func latLonQuery(coords, latKey, lonKey string) (string, error) {
	lat, lon, ok := parseLatLon(coords)
	if !ok {
		return "", fmt.Errorf("invalid coordinates %q: expected lat,lon", coords)
	}
	return fmt.Sprintf("%s=%s&%s=%s",
		latKey, strconv.FormatFloat(lat, 'f', -1, 64),
		lonKey, strconv.FormatFloat(lon, 'f', -1, 64),
	), nil
}

func isLatLon(location string) bool {
	_, _, ok := parseLatLon(location)
	return ok
}

func geocodeCachePath(location string) string {
	dir := geocodeCacheDir
	if dir == "" {
		if userCacheDir, err := os.UserCacheDir(); err == nil {
			dir = filepath.Join(userCacheDir, "wego")
		} else {
			dir = os.TempDir()
		}
	}
	hash := sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(location))))
	return filepath.Join(dir, fmt.Sprintf("wego-geocode-%x.json", hash))
}

func loadGeocodeCache(path string) (geocodeCacheEntry, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return geocodeCacheEntry{}, false
	}
	var entry geocodeCacheEntry
	if err := json.Unmarshal(data, &entry); err != nil {
		return geocodeCacheEntry{}, false
	}
	if time.Now().After(entry.Expires) {
		return geocodeCacheEntry{}, false
	}
	return entry, true
}

func saveGeocodeCache(path string, entry geocodeCacheEntry) {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return
	}
	data, err := json.Marshal(entry)
	if err != nil {
		return
	}
	_ = iface.WriteFileAtomic(path, data, 0600)
}

// GeocodeLocation resolves a free-text location name (e.g. "Los Angeles") to
// latitude, longitude, and a canonical display name using the keyless
// Open-Meteo Geocoding API, caching results under os.UserCacheDir()/wego
// (falling back to os.TempDir()) for 30 days.
func GeocodeLocation(ctx context.Context, location string) (float32, float32, string, error) {
	entry, err := geocode(ctx, location)
	if err != nil {
		return 0, 0, "", err
	}
	return entry.Lat, entry.Lon, entry.DisplayName, nil
}

// geocode is GeocodeLocation returning the whole cache entry, including the
// time zone reported by the geocoder.
func geocode(ctx context.Context, location string) (geocodeCacheEntry, error) {
	trimmed := strings.TrimSpace(location)
	if trimmed == "" {
		return geocodeCacheEntry{}, fmt.Errorf("location cannot be empty")
	}

	cachePath := geocodeCachePath(trimmed)
	if entry, ok := loadGeocodeCache(cachePath); ok {
		return entry, nil
	}

	reqURL := fmt.Sprintf(geocodeURI, url.QueryEscape(trimmed))
	var resp geocodeResponse
	if err := fetchJSON(ctx, reqURL, "", false, &resp); err != nil {
		return geocodeCacheEntry{}, fmt.Errorf("unable to geocode location %q: %w", trimmed, err)
	}
	if len(resp.Results) == 0 {
		return geocodeCacheEntry{}, fmt.Errorf("could not geocode location %q: no results found", trimmed)
	}

	r := resp.Results[0]
	displayName := r.Name
	if r.CountryCode != "" {
		displayName = fmt.Sprintf("%s, %s", r.Name, r.CountryCode)
	}
	entry := geocodeCacheEntry{
		Expires:     time.Now().Add(geocodeCacheTTL),
		Lat:         float32(r.Latitude),
		Lon:         float32(r.Longitude),
		DisplayName: displayName,
		Timezone:    r.Timezone,
	}
	saveGeocodeCache(cachePath, entry)
	return entry, nil
}

// ResolveLatLon returns trimmed coordinates directly if location is already a
// "lat,lon" pair (making no network requests). Otherwise, it geocodes location
// via GeocodeLocation and returns formatted "lat,lon" coordinates along with
// the canonical display name.
func ResolveLatLon(ctx context.Context, location string) (string, string, error) {
	coords, displayName, _, err := resolveLatLon(ctx, location)
	return coords, displayName, err
}

func resolveLatLon(ctx context.Context, location string) (coords, displayName, timezone string, err error) {
	trimmed := strings.TrimSpace(location)
	if isLatLon(trimmed) {
		return trimmed, trimmed, "", nil
	}
	entry, err := geocode(ctx, trimmed)
	if err != nil {
		return "", "", "", err
	}
	return fmt.Sprintf("%.4f,%.4f", entry.Lat, entry.Lon), entry.DisplayName, entry.Timezone, nil
}

// ResolveLatLonZone is ResolveLatLon for backends whose API only reports UTC
// times, and also returns the time zone of the place. For city names the zone
// comes from the geocoding answer, so no extra request is made. For "lat,lon"
// locations (and geocode cache entries written before the zone was stored) it
// is looked up via ResolveTimezone, or the system time zone is used if
// --timezone-lookup=false.
func ResolveLatLonZone(ctx context.Context, location string) (string, string, *time.Location, error) {
	coords, displayName, timezone, err := resolveLatLon(ctx, location)
	if err != nil {
		return "", "", nil, err
	}
	if timezone != "" {
		if loc, err := time.LoadLocation(timezone); err == nil {
			return coords, displayName, loc, nil
		}
	}
	if !timezoneLookup {
		return coords, displayName, time.Local, nil
	}
	return coords, displayName, ResolveTimezone(ctx, coords), nil
}

// ResolveTimezone returns the time zone at coords ("lat,lon") for backends
// whose API only reports UTC times. It asks the keyless Open-Meteo API and
// caches the zone name for 30 days, like GeocodeLocation does. The coordinates
// are rounded to about 10 km first, so Open-Meteo doesn't get the exact place.
// If the lookup fails, the reason is logged and time.UTC is returned.
func ResolveTimezone(ctx context.Context, coords string) *time.Location {
	if lat, lon, ok := parseLatLon(coords); ok {
		coords = fmt.Sprintf("%.1f,%.1f", lat, lon)
	}
	cachePath := geocodeCachePath("timezone " + coords)
	if entry, ok := loadGeocodeCache(cachePath); ok && entry.Timezone != "" {
		if loc, err := time.LoadLocation(entry.Timezone); err == nil {
			return loc
		}
	}

	query, err := latLonQuery(coords, "latitude", "longitude")
	var resp openmeteoResponse
	if err == nil {
		err = fetchJSON(ctx, fmt.Sprintf(timezoneURI, query), "", false, &resp)
	}
	if err != nil {
		log.Printf("unable to look up the time zone of %s, showing times in UTC: %v", coords, err)
		return time.UTC
	}
	if resp.Timezone != "" {
		saveGeocodeCache(cachePath, geocodeCacheEntry{
			Expires:  time.Now().Add(geocodeCacheTTL),
			Timezone: resp.Timezone,
		})
	}
	return openmeteoLocation(&resp)
}
