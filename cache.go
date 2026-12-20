package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/schachmat/wego/iface"
)

const cacheFilePermissions = 0600

type cacheEntry struct {
	Expires time.Time  `json:"expires"`
	Data    iface.Data `json:"data"`
}

func cacheFilePath(backend, location string, numdays int, lang string) string {
	key := fmt.Sprintf("%s|%s|%d|%s", backend, location, numdays, lang)
	hash := sha256.Sum256([]byte(key))
	return filepath.Join(os.TempDir(), fmt.Sprintf("wego-cache-%x.json", hash))
}

func loadCache(path string) (iface.Data, bool) {
	f, err := os.Open(path)
	if err != nil {
		return iface.Data{}, false
	}
	defer func() { _ = f.Close() }()

	var entry cacheEntry
	if err := json.NewDecoder(f).Decode(&entry); err != nil {
		return iface.Data{}, false
	}
	if time.Now().After(entry.Expires) {
		return iface.Data{}, false
	}
	return entry.Data, true
}

func saveCache(path string, data iface.Data, ttl time.Duration) error {
	entry := cacheEntry{
		Expires: time.Now().Add(ttl),
		Data:    data,
	}
	raw, err := json.Marshal(entry)
	if err != nil {
		return fmt.Errorf("encode cache data: %w", err)
	}
	if err := iface.WriteFileAtomic(path, raw, cacheFilePermissions); err != nil {
		return fmt.Errorf("write cache file %s: %w", path, err)
	}
	return nil
}
