package backends

import (
	"fmt"
	"os"
	"strings"
)

// ResolveAPIKey determines the API key to use based on key and keyFile.
// If key is non-empty, it takes precedence and is returned directly.
// If key is empty and keyFile is non-empty, the contents of keyFile are read
// with any leading and trailing whitespace and newlines trimmed.
// If both key and keyFile are empty, an empty string and nil error are returned.
func ResolveAPIKey(key, keyFile string) (string, error) {
	if key != "" {
		return key, nil
	}
	if keyFile == "" {
		return "", nil
	}
	data, err := os.ReadFile(keyFile)
	if err != nil {
		return "", fmt.Errorf("unable to read api key file %s: %w", keyFile, err)
	}
	return strings.TrimSpace(string(data)), nil
}

// RedactAPIKey replaces all occurrences of apiKey in s with "REDACTED".
// If apiKey is empty, s is returned unchanged.
func RedactAPIKey(s, apiKey string) string {
	if apiKey == "" {
		return s
	}
	return strings.ReplaceAll(s, apiKey, "REDACTED")
}

func requireAPIKey(key, keyFile, backend, signupURL string) (string, error) {
	resolved, err := ResolveAPIKey(key, keyFile)
	if err != nil {
		return "", fmt.Errorf("%s: failed to read API key file: %w", backend, err)
	}
	if resolved == "" {
		if signupURL != "" {
			return "", fmt.Errorf("%s: no API key specified; register at %s", backend, signupURL)
		}
		return "", fmt.Errorf("%s: no API key specified", backend)
	}
	return resolved, nil
}
