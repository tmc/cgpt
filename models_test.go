package cgpt

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/spf13/pflag"
	"github.com/tmc/langchaingo/llms"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestTrustedRouterRequest(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "openai-key")
	t.Setenv("OPENROUTER_API_KEY", "openrouter-key")
	t.Setenv("TRUSTEDROUTER_API_KEY", "trustedrouter-key")

	fs := pflag.NewFlagSet("test", pflag.ContinueOnError)
	fs.String("backend", "anthropic", "")
	fs.String("model", "", "")
	if err := fs.Parse([]string{"--backend=trustedrouter"}); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadConfig("", io.Discard, fs)
	if err != nil {
		t.Fatal(err)
	}

	var got *http.Request
	client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		got = req
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader(`{"choices":[{"message":{"role":"assistant","content":"hi"}}]}`)),
			Request:    req,
		}, nil
	})}
	model, err := InitializeModel(cfg, WithHTTPClient(client))
	if err != nil {
		t.Fatal(err)
	}
	out, err := llms.GenerateFromSinglePrompt(context.Background(), model, "hello")
	if err != nil {
		t.Fatal(err)
	}
	if out != "hi" {
		t.Errorf("response = %q, want %q", out, "hi")
	}
	if want := "https://api.trustedrouter.com/v1/chat/completions"; got.URL.String() != want {
		t.Errorf("URL = %q, want %q", got.URL, want)
	}
	if want := "Bearer trustedrouter-key"; got.Header.Get("Authorization") != want {
		t.Errorf("Authorization = %q, want %q", got.Header.Get("Authorization"), want)
	}
	if want := "cgpt"; got.Header.Get("X-Title") != want {
		t.Errorf("X-Title = %q, want %q", got.Header.Get("X-Title"), want)
	}
}

func TestTrustedRouterNeedsItsOwnKey(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "openai-key")
	cfg := &Config{
		Backend:          "trustedrouter",
		Model:            "openai/gpt-5.6-luna",
		OpenAIAPIKey:     "openai-key",
		OpenRouterAPIKey: "openrouter-key",
	}
	if _, err := InitializeModel(cfg); err == nil || !strings.Contains(err.Error(), "TRUSTEDROUTER_API_KEY") {
		t.Errorf("InitializeModel error = %v, want one naming TRUSTEDROUTER_API_KEY", err)
	}
}

func TestDetectBackendForRouters(t *testing.T) {
	for model, want := range map[string]string{
		"trustedrouter/auto":          "trustedrouter",
		"anthropic/claude-sonnet-4.6": "openrouter",
	} {
		if got, ok := detectBackendFromModel(model); !ok || got != want {
			t.Errorf("detectBackendFromModel(%q) = %q, %v, want %q", model, got, ok, want)
		}
	}
}
