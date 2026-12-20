package backends

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestResolveAPIKey_InlineKey(t *testing.T) {
	key, err := ResolveAPIKey("inline-secret", "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if key != "inline-secret" {
		t.Fatalf("expected 'inline-secret', got '%s'", key)
	}
}

func TestResolveAPIKey_KeyFromFile(t *testing.T) {
	tmpDir := t.TempDir()
	keyPath := filepath.Join(tmpDir, "key.txt")
	expectedKey := "test-secret-key-12345"

	if err := os.WriteFile(keyPath, []byte(expectedKey), 0600); err != nil {
		t.Fatalf("failed to create temp key file: %v", err)
	}

	key, err := ResolveAPIKey("", keyPath)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if key != expectedKey {
		t.Fatalf("expected '%s', got '%s'", expectedKey, key)
	}
}

func TestResolveAPIKey_TrailingWhitespaceAndNewlines(t *testing.T) {
	tmpDir := t.TempDir()

	testCases := []struct {
		name     string
		content  string
		expected string
	}{
		{
			name:     "trailing newline",
			content:  "my-secret-key\n",
			expected: "my-secret-key",
		},
		{
			name:     "trailing CRLF",
			content:  "my-secret-key\r\n",
			expected: "my-secret-key",
		},
		{
			name:     "trailing spaces and tabs",
			content:  "my-secret-key \t  ",
			expected: "my-secret-key",
		},
		{
			name:     "multiple trailing newlines and spaces",
			content:  "my-secret-key \r\n\n\t  \n",
			expected: "my-secret-key",
		},
		{
			name:     "leading and trailing whitespace and newlines",
			content:  "  \n\tmy-secret-key\r\n  ",
			expected: "my-secret-key",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			filePath := filepath.Join(tmpDir, tc.name+".txt")
			if err := os.WriteFile(filePath, []byte(tc.content), 0600); err != nil {
				t.Fatalf("failed to write test key file: %v", err)
			}

			key, err := ResolveAPIKey("", filePath)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if key != tc.expected {
				t.Fatalf("expected '%s', got '%s'", tc.expected, key)
			}
		})
	}
}

func TestResolveAPIKey_Precedence(t *testing.T) {
	tmpDir := t.TempDir()
	keyPath := filepath.Join(tmpDir, "file_key.txt")

	if err := os.WriteFile(keyPath, []byte("file-key-value"), 0600); err != nil {
		t.Fatalf("failed to write temp key file: %v", err)
	}

	// When both inline key and key file are present, inline key must take precedence
	key, err := ResolveAPIKey("inline-key-value", keyPath)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if key != "inline-key-value" {
		t.Fatalf("expected 'inline-key-value', got '%s'", key)
	}

	// Even if keyFile points to a non-existent file, inline key must still succeed without error
	nonExistentPath := filepath.Join(tmpDir, "non_existent.txt")
	key, err = ResolveAPIKey("inline-key-value", nonExistentPath)
	if err != nil {
		t.Fatalf("unexpected error when inline key takes precedence over missing file: %v", err)
	}
	if key != "inline-key-value" {
		t.Fatalf("expected 'inline-key-value', got '%s'", key)
	}
}

func TestResolveAPIKey_MissingFile(t *testing.T) {
	nonExistentPath := filepath.Join(t.TempDir(), "does_not_exist.txt")

	key, err := ResolveAPIKey("", nonExistentPath)
	if err == nil {
		t.Fatalf("expected error for missing key file, got nil with key '%s'", key)
	}
	if key != "" {
		t.Fatalf("expected empty key on error, got '%s'", key)
	}
}

func TestResolveAPIKey_BothEmpty(t *testing.T) {
	key, err := ResolveAPIKey("", "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if key != "" {
		t.Fatalf("expected empty key, got '%s'", key)
	}
}

func TestResolveAPIKey_WhitespaceOnlyFile(t *testing.T) {
	keyPath := filepath.Join(t.TempDir(), "whitespace.txt")
	if err := os.WriteFile(keyPath, []byte("  \t\r\n  \n"), 0600); err != nil {
		t.Fatalf("failed to write whitespace key file: %v", err)
	}

	key, err := ResolveAPIKey("", keyPath)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if key != "" {
		t.Fatalf("expected empty key for whitespace-only file, got %q", key)
	}
}

func TestResolveAPIKey_DirectoryError(t *testing.T) {
	dir := t.TempDir()

	key, err := ResolveAPIKey("", dir)
	if err == nil {
		t.Fatalf("expected error when keyFile is a directory, got nil with key %q", key)
	}
	if key != "" {
		t.Fatalf("expected empty key on error, got %q", key)
	}
}

func TestBackendFlagsRegistered(t *testing.T) {
	origCommandLine := flag.CommandLine
	flag.CommandLine = flag.NewFlagSet("test-backends", flag.ContinueOnError)
	defer func() { flag.CommandLine = origCommandLine }()

	// Call Setup on all backend configurations to ensure flags are registered
	owm := &owmConfig{}
	owm.Setup()

	caiyun := &caiyunConfig{}
	caiyun.Setup()

	openmeteo := &openmeteoConfig{}
	openmeteo.Setup()

	pirate := &pirateweatherConfig{}
	pirate.Setup()

	weather := &weatherapiConfig{}
	weather.Setup()

	weatherxu := &weatherxuConfig{}
	weatherxu.Setup()

	wwo := &wwoConfig{}
	wwo.Setup()

	expectedFlags := []string{
		"owm-api-key",
		"owm-api-key-file",
		"caiyun-api-key",
		"caiyun-api-key-file",
		"openmeteo-api-key",
		"openmeteo-api-key-file",
		"pirateweather-api-key",
		"pirateweather-api-key-file",
		"weatherapi-api-key",
		"weatherapi-api-key-file",
		"weatherapi-lang",
		"weatherapi-debug",
		"weatherxu-api-key",
		"weatherxu-api-key-file",
		"wwo-api-key",
		"wwo-api-key-file",
	}

	for _, flagName := range expectedFlags {
		f := flag.Lookup(flagName)
		if f == nil {
			t.Errorf("expected flag %s to be registered, but was nil", flagName)
		}
	}
	if f := flag.Lookup("weather-api-key"); f != nil {
		t.Errorf("expected removed flag weather-api-key not to be registered, got %v", f)
	}
}

func TestRedactAPIKey(t *testing.T) {
	tests := []struct {
		name   string
		in     string
		apiKey string
		want   string
	}{
		{"empty key leaves string unchanged", "https://example.test?key=abc", "", "https://example.test?key=abc"},
		{"replaces single occurrence", "https://example.test?key=secret123", "secret123", "https://example.test?key=REDACTED"},
		{"replaces multiple occurrences", "a=secret&b=secret", "secret", "a=REDACTED&b=REDACTED"},
		{"absent key leaves string unchanged", "https://example.test?q=Berlin", "secret123", "https://example.test?q=Berlin"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := RedactAPIKey(tc.in, tc.apiKey); got != tc.want {
				t.Errorf("RedactAPIKey(%q, %q) = %q, want %q", tc.in, tc.apiKey, got, tc.want)
			}
		})
	}
}

func TestRequireAPIKey(t *testing.T) {
	keyFile := writeTempKeyFile(t, "file-secret")
	if got, err := requireAPIKey("", keyFile, "demo", "https://example.test/signup"); err != nil || got != "file-secret" {
		t.Errorf("requireAPIKey file: got (%q, %v)", got, err)
	}
	if _, err := requireAPIKey("", "", "demo", "https://example.test/signup"); err == nil || !strings.Contains(err.Error(), "https://example.test/signup") {
		t.Errorf("expected signup URL in error, got %v", err)
	}
	if _, err := requireAPIKey("", "", "demo", ""); err == nil || !strings.Contains(err.Error(), "demo: no API key specified") {
		t.Errorf("expected bare missing key error, got %v", err)
	}
	if _, err := requireAPIKey("", filepath.Join(t.TempDir(), "missing"), "demo", ""); err == nil || !strings.Contains(err.Error(), "demo: failed to read API key file") {
		t.Errorf("expected prefixed file error, got %v", err)
	}
}
