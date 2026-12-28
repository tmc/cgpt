package cgpt

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/tmc/langchaingo/llms"
	"github.com/tmc/langchaingo/llms/anthropic"
	"github.com/tmc/langchaingo/llms/googleai"
	"github.com/tmc/langchaingo/llms/ollama"
	"github.com/tmc/langchaingo/llms/openai"
)

// InferenceProviderOption is a function that modifies the model options
type InferenceProviderOption func(*inferenceProviderOptions)

type inferenceProviderOptions struct {
	httpClient *http.Client
}

// WithHTTPClient sets a custom HTTP client for the model
func WithHTTPClient(client *http.Client) InferenceProviderOption {
	return func(mo *inferenceProviderOptions) {
		mo.httpClient = client
	}
}

// InitializeModel initializes the model with the given configuration and options.
func InitializeModel(cfg *Config, opts ...InferenceProviderOption) (llms.Model, error) {
	mo := &inferenceProviderOptions{}
	for _, opt := range opts {
		opt(mo)
	}

	constructor, ok := modelConstructors[cfg.Backend]
	if !ok {
		return nil, fmt.Errorf("unknown backend %q", cfg.Backend)
	}

	return constructor(cfg, mo)
}

type modelConstructor func(*Config, *inferenceProviderOptions) (llms.Model, error)

var modelConstructors = map[string]modelConstructor{
	"openai": func(cfg *Config, mo *inferenceProviderOptions) (llms.Model, error) {
		options := []openai.Option{openai.WithModel(cfg.Model)}
		if cfg.OpenAIAPIKey != "" {
			options = append(options, openai.WithToken(cfg.OpenAIAPIKey))
		}
		if mo.httpClient != nil {
			options = append(options, openai.WithHTTPClient(mo.httpClient))
		}

		return openai.New(options...)
	},
	"openrouter": func(cfg *Config, mo *inferenceProviderOptions) (llms.Model, error) {
		options := []openai.Option{
			openai.WithModel(cfg.Model),
			openai.WithBaseURL("https://openrouter.ai/api/v1"),
		}
		// Use OpenRouter API key from config or fallback to OpenAI key
		apiKey := cfg.OpenRouterAPIKey
		if apiKey == "" {
			apiKey = cfg.OpenAIAPIKey // Fallback to OpenAI key field
		}
		if apiKey != "" {
			options = append(options, openai.WithToken(apiKey))
		}
		if mo.httpClient != nil {
			options = append(options, openai.WithHTTPClient(mo.httpClient))
		}

		return openai.New(options...)
	},
	"trustedrouter": func(cfg *Config, mo *inferenceProviderOptions) (llms.Model, error) {
		// Without a token langchaingo reads OPENAI_API_KEY, which must not be sent here.
		if cfg.TrustedRouterAPIKey == "" {
			return nil, errors.New("missing the TrustedRouter API key, set it in the TRUSTEDROUTER_API_KEY environment variable")
		}
		httpClient := mo.httpClient
		if httpClient == nil {
			httpClient = http.DefaultClient
		}

		return openai.New(
			openai.WithModel(cfg.Model),
			openai.WithBaseURL("https://api.trustedrouter.com/v1"),
			openai.WithToken(cfg.TrustedRouterAPIKey),
			openai.WithHTTPClient(titledClient{httpClient}),
		)
	},
	"anthropic": func(cfg *Config, mo *inferenceProviderOptions) (llms.Model, error) {
		options := []anthropic.Option{anthropic.WithModel(cfg.Model)}
		if cfg.AnthropicAPIKey != "" {
			options = append(options, anthropic.WithToken(cfg.AnthropicAPIKey))
		}
		if strings.Contains(cfg.Model, "sonnet") {
			options = append(options, anthropic.WithAnthropicBetaHeader(anthropic.MaxTokensAnthropicSonnet35))
		}
		if mo.httpClient != nil {
			options = append(options, anthropic.WithHTTPClient(mo.httpClient))
		}
		return anthropic.New(options...)
	},
	"ollama": func(cfg *Config, mo *inferenceProviderOptions) (llms.Model, error) {
		options := []ollama.Option{ollama.WithModel(cfg.Model)}
		if mo.httpClient != nil {
			options = append(options, ollama.WithHTTPClient(mo.httpClient))
		}
		return ollama.New(options...)
	},
	"googleai": func(cfg *Config, mo *inferenceProviderOptions) (llms.Model, error) {
		options := []googleai.Option{googleai.WithDefaultModel(cfg.Model)}
		if cfg.GoogleAPIKey != "" {
			options = append(options, googleai.WithAPIKey(cfg.GoogleAPIKey))
		}
		if mo.httpClient != nil {
			options = append(options, googleai.WithHTTPClient(mo.httpClient))
		}
		return googleai.New(context.Background(), options...)
	},
	"dummy": func(cfg *Config, mo *inferenceProviderOptions) (llms.Model, error) {
		return NewDummyBackend()
	},
}

// titledClient sends the app name along with each request.
type titledClient struct {
	*http.Client
}

func (c titledClient) Do(req *http.Request) (*http.Response, error) {
	req.Header.Set("X-Title", "cgpt")
	return c.Client.Do(req)
}
