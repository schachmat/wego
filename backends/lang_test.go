package backends

import (
	"context"
	"flag"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/schachmat/wego/iface"
)

func TestLangBackendsInterfaceAndDefaults(t *testing.T) {
	origCL := flag.CommandLine
	fs := flag.NewFlagSet("test-lang-backends", flag.ContinueOnError)
	flag.CommandLine = fs
	defer func() { flag.CommandLine = origCL }()

	cases := []struct {
		name     string
		backend  iface.Backend
		flagName string
	}{
		{"owm", &owmConfig{}, "owm-lang"},
		{"weatherapi", &weatherapiConfig{}, "weatherapi-lang"},
		{"caiyun", &caiyunConfig{}, "caiyun-lang"},
		{"wwo", &wwoConfig{}, "wwo-lang"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			lb, ok := tc.backend.(iface.LangBackend)
			if !ok {
				t.Fatalf("%s does not implement iface.LangBackend", tc.name)
			}
			tc.backend.Setup()
			f := fs.Lookup(tc.flagName)
			if f == nil {
				t.Fatalf("expected flag %q to be registered", tc.flagName)
			}
			if f.DefValue != "" {
				t.Errorf("%s default = %q, want empty string", tc.flagName, f.DefValue)
			}
			lb.SetLang("de")
			if got := lb.Lang(); got != "de" {
				t.Errorf("Lang() = %q, want %q", got, "de")
			}
			lb.SetLang("")
			if got := lb.Lang(); got != "" {
				t.Errorf("Lang() after reset = %q, want empty", got)
			}
		})
	}
}

func TestLangBackendsEmptyDefaultsToEnAndEscapes(t *testing.T) {
	var owmLang, waLang string
	var caiyunLangs []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/owm":
			owmLang = r.URL.Query().Get("lang")
			_, _ = w.Write(loadFixture(t, "owm/forecast.json"))
		case "/weatherapi":
			waLang = r.URL.Query().Get("lang")
			_, _ = w.Write(loadFixture(t, "weatherapi/forecast.json"))
		case "/caiyun":
			caiyunLangs = append(caiyunLangs, r.URL.Query().Get("lang"))
			if r.URL.Query().Get("granu") == "realtime" {
				_, _ = w.Write([]byte(`{"status":"ok","timezone":"UTC"}`))
				return
			}
			_, _ = w.Write(loadFixture(t, "caiyun/forecast.json"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	owm := &owmConfig{apiKey: "k", baseURL: srv.URL + "/owm?%s&appid=%s&lang=%s"}
	if _, err := owm.Fetch(context.Background(), "Berlin", 0); err != nil {
		t.Fatalf("owm fetch error: %v", err)
	}
	if owmLang != "en" {
		t.Errorf("owm lang = %q, want %q", owmLang, "en")
	}

	wa := &weatherapiConfig{apiKey: "k", baseURL: srv.URL + "/weatherapi?key=%s&q=%s&days=%s&lang=%s"}
	if _, err := wa.Fetch(context.Background(), "London", 0); err != nil {
		t.Fatalf("weatherapi fetch error: %v", err)
	}
	if waLang != "en" {
		t.Errorf("weatherapi lang = %q, want %q", waLang, "en")
	}

	cy := &caiyunConfig{apiKey: "k", baseURL: srv.URL + "/caiyun?key=%s&loc=%s&lang=%s&d=%s&h=%s&b=%s&granu=%s"}
	if _, err := cy.Fetch(context.Background(), "39.9,116.4", 0); err != nil {
		t.Fatalf("caiyun empty lang fetch error: %v", err)
	}
	if len(caiyunLangs) != 2 || caiyunLangs[0] != "en" || caiyunLangs[1] != "en" {
		t.Errorf("caiyun empty langs = %v, want [en en]", caiyunLangs)
	}

	caiyunLangs = nil
	cy.SetLang("zh TW&evil=1")
	if _, err := cy.Fetch(context.Background(), "39.9,116.4", 0); err != nil {
		t.Fatalf("caiyun escaped lang fetch error: %v", err)
	}
	if len(caiyunLangs) != 2 || caiyunLangs[0] != "zh TW&evil=1" || caiyunLangs[1] != "zh TW&evil=1" {
		t.Errorf("caiyun escaped langs = %v, want [zh TW&evil=1 zh TW&evil=1]", caiyunLangs)
	}
}
