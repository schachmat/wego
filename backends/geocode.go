package backends

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var (
	geocodeURI      = "https://geocoding-api.open-meteo.com/v1/search?name=%s&count=1&language=en&format=json"
	geocodeCacheDir = ""
	latLonRe        = regexp.MustCompile(`^-?[0-9]+(\.[0-9]+)?,-?[0-9]+(\.[0-9]+)?$`)
)

const geocodeCacheTTL = 30 * 24 * time.Hour

type geocodeResponse struct {
	Results []struct {
		Name        string  `json:"name"`
		CountryCode string  `json:"country_code"`
		Latitude    float64 `json:"latitude"`
		Longitude   float64 `json:"longitude"`
	} `json:"results"`
}

type geocodeCacheEntry struct {
	Expires     time.Time `json:"expires"`
	Lat         float32   `json:"lat"`
	Lon         float32   `json:"lon"`
	DisplayName string    `json:"display_name"`
}

func isLatLon(location string) bool {
	return latLonRe.MatchString(strings.TrimSpace(location))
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
	_ = os.WriteFile(path, data, 0600)
}

// GeocodeLocation resolves a free-text location name (e.g. "Los Angeles") to
// latitude, longitude, and a canonical display name using the keyless
// Open-Meteo Geocoding API, caching results under os.UserCacheDir()/wego
// (falling back to os.TempDir()) for 30 days.
func GeocodeLocation(location string) (float32, float32, string, error) {
	trimmed := strings.TrimSpace(location)
	if trimmed == "" {
		return 0, 0, "", fmt.Errorf("location cannot be empty")
	}

	cachePath := geocodeCachePath(trimmed)
	if entry, ok := loadGeocodeCache(cachePath); ok {
		return entry.Lat, entry.Lon, entry.DisplayName, nil
	}

	reqURL := fmt.Sprintf(geocodeURI, url.QueryEscape(trimmed))
	res, err := httpClient.Get(reqURL)
	if err != nil {
		return 0, 0, "", fmt.Errorf("unable to geocode location %q: %w", trimmed, err)
	}
	defer func() { _ = res.Body.Close() }()

	if res.StatusCode != http.StatusOK {
		return 0, 0, "", fmt.Errorf("unable to geocode location %q: http status %d", trimmed, res.StatusCode)
	}

	body, err := io.ReadAll(res.Body)
	if err != nil {
		return 0, 0, "", fmt.Errorf("unable to read geocode response for %q: %w", trimmed, err)
	}

	var resp geocodeResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return 0, 0, "", fmt.Errorf("unable to parse geocode response for %q: %w", trimmed, err)
	}
	if len(resp.Results) == 0 {
		return 0, 0, "", fmt.Errorf("could not geocode location %q: no results found", trimmed)
	}

	r := resp.Results[0]
	displayName := r.Name
	if r.CountryCode != "" {
		displayName = fmt.Sprintf("%s, %s", r.Name, r.CountryCode)
	}
	lat, lon := float32(r.Latitude), float32(r.Longitude)

	saveGeocodeCache(cachePath, geocodeCacheEntry{
		Expires:     time.Now().Add(geocodeCacheTTL),
		Lat:         lat,
		Lon:         lon,
		DisplayName: displayName,
	})
	return lat, lon, displayName, nil
}

// ResolveLatLon returns trimmed coordinates directly if location is already a
// "lat,lon" pair (making no network requests). Otherwise, it geocodes location
// via GeocodeLocation and returns formatted "lat,lon" coordinates along with
// the canonical display name.
func ResolveLatLon(location string) (string, string, error) {
	trimmed := strings.TrimSpace(location)
	if isLatLon(trimmed) {
		return trimmed, trimmed, nil
	}
	lat, lon, displayName, err := GeocodeLocation(trimmed)
	if err != nil {
		return "", "", err
	}
	return fmt.Sprintf("%.4f,%.4f", lat, lon), displayName, nil
}
