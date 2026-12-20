package backends

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
)

const maxErrorBodySnippet = 512

func debugf(on bool, format string, args ...any) {
	if on {
		log.Printf(format, args...)
	}
}

type httpStatusError struct {
	URL        string
	StatusCode int
	Status     string
	Body       []byte
}

func (e *httpStatusError) Error() string {
	snippet := strings.TrimSpace(string(e.Body))
	if len(snippet) > maxErrorBodySnippet {
		snippet = snippet[:maxErrorBodySnippet] + "..."
	}
	if snippet == "" {
		return fmt.Sprintf("http status %d (%s)", e.StatusCode, e.URL)
	}
	return fmt.Sprintf("http status %d (%s): %s", e.StatusCode, e.URL, snippet)
}

func fetchBytes(ctx context.Context, rawURL, secret string, headers map[string]string, debug bool) ([]byte, error) {
	safeURL := RedactAPIKey(rawURL, secret)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, fmt.Errorf("create request (%s): %s", safeURL, RedactAPIKey(err.Error(), secret))
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}

	debugf(debug, "fetching %s", safeURL)
	res, err := httpClient.Do(req)
	if err != nil {
		var urlErr *url.Error
		if errors.As(err, &urlErr) && urlErr.Err != nil && (secret == "" || !strings.Contains(urlErr.Err.Error(), secret)) {
			return nil, fmt.Errorf("request failed (%s): %w", safeURL, urlErr.Err)
		}
		if secret != "" && strings.Contains(err.Error(), secret) {
			return nil, fmt.Errorf("request failed (%s): %s", safeURL, RedactAPIKey(err.Error(), secret))
		}
		return nil, fmt.Errorf("request failed (%s): %w", safeURL, err)
	}
	defer func() { _ = res.Body.Close() }()

	body, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, fmt.Errorf("read response (%s): %w", safeURL, err)
	}
	debugf(debug, "response (%s):\n%s", safeURL, RedactAPIKey(string(body), secret))

	if res.StatusCode < http.StatusOK || res.StatusCode >= http.StatusMultipleChoices {
		return nil, &httpStatusError{
			URL:        safeURL,
			StatusCode: res.StatusCode,
			Status:     res.Status,
			Body:       []byte(RedactAPIKey(string(body), secret)),
		}
	}
	return body, nil
}

func fetchJSONWithHeaders(ctx context.Context, rawURL, secret string, headers map[string]string, debug bool, out any) error {
	body, err := fetchBytes(ctx, rawURL, secret, headers, debug)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(body, out); err != nil {
		safeURL := RedactAPIKey(rawURL, secret)
		return fmt.Errorf("parse json (%s): %w", safeURL, err)
	}
	return nil
}

func fetchJSON(ctx context.Context, rawURL, secret string, debug bool, out any) error {
	return fetchJSONWithHeaders(ctx, rawURL, secret, nil, debug, out)
}
