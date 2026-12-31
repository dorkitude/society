package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/self-governing-society/genesisd/internal/config"
	"github.com/self-governing-society/genesisd/internal/ledger"
)

// Message represents a chat completion turn.
type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// CompletionRequest describes an LLM call routed through genesisd.
type CompletionRequest struct {
	BaseURL           string // Optional override for secondary OpenAI-compatible providers
	APIKey            string // Optional override API key (empty + BaseURL set => keyless proxy, no Authorization header)
	ModelID           string
	AdapterID         string // Reserved for v2 Fireworks serverless Multi-LoRA
	Messages          []Message
	MaxTokens         int
	Temperature       float64
	JSONMode          bool
	ReasoningEffort   string // Optional: "low" | "medium" | "high" for reasoning models
	SpendCategory     ledger.SpendCategory
	CitizenID         string
	EstimatedMicroUSD int64
	InputUSDPer1M     float64
	OutputUSDPer1M    float64
}

// CompletionResponse returns model output and exact metered usage.
type CompletionResponse struct {
	Content        string
	ModelUsed      string
	InputTokens    int
	OutputTokens   int
	ActualMicroUSD int64
}

// Client abstracts LLM inference (Fireworks Serverless in production, MockClient in tests/dry-runs).
type Client interface {
	Complete(ctx context.Context, req CompletionRequest) (CompletionResponse, error)
}

// FireworksClient calls Fireworks AI's OpenAI-compatible serverless inference API with
// strict USD budget reservation and metering through genesisd's Ledger.
type FireworksClient struct {
	baseURL    string
	apiKey     string
	httpClient *http.Client
	led        *ledger.Ledger
}

// NewFireworksClient constructs a metered Fireworks serverless client.
func NewFireworksClient(baseURL, apiKey string, led *ledger.Ledger) *FireworksClient {
	return &FireworksClient{
		baseURL: strings.TrimRight(baseURL, "/"),
		apiKey:  apiKey,
		httpClient: &http.Client{
			Timeout: 360 * time.Second,
		},
		led: led,
	}
}

// ResolveModel selects the Fireworks model string, honoring v2 serverless LoRA adapter IDs when set.
func ResolveModel(modelID, adapterID string) string {
	if strings.TrimSpace(adapterID) != "" {
		return strings.TrimSpace(adapterID)
	}
	return strings.TrimSpace(modelID)
}

// worstCaseEstimateMicroUSD computes a conservative pre-flight USD reservation from message bytes & MaxTokens.
func worstCaseEstimateMicroUSD(req CompletionRequest) (inRate, outRate float64, est int64) {
	inRate = req.InputUSDPer1M
	outRate = req.OutputUSDPer1M
	// Guard against callers omitting rates: fall back to conservative flagship pricing so real USD is never undercounted.
	if inRate <= 0 {
		inRate = 0.90
	}
	if outRate <= 0 {
		outRate = 2.70
	}
	var promptBytes int
	for _, m := range req.Messages {
		promptBytes += len(m.Content) + len(m.Role) + 16
	}
	approxInTok := promptBytes/3 + 64
	maxOut := req.MaxTokens
	if maxOut <= 0 {
		maxOut = 1200
	}
	floor := config.EstimateTokenMicroUSD(approxInTok, maxOut, inRate, outRate)
	est = req.EstimatedMicroUSD
	if est < floor {
		est = floor
	}
	if est < 1 {
		est = 1
	}
	return inRate, outRate, est
}

// Complete executes a budget-governed chat completion against Fireworks or an optional secondary OpenAI-compatible endpoint.
func (c *FireworksClient) Complete(ctx context.Context, req CompletionRequest) (CompletionResponse, error) {
	endpointBase := c.baseURL
	authKey := c.apiKey
	if strings.TrimSpace(req.BaseURL) != "" {
		endpointBase = strings.TrimRight(strings.TrimSpace(req.BaseURL), "/")
		authKey = strings.TrimSpace(req.APIKey) // Empty allowed for keyless proxies
	} else if authKey == "" {
		return CompletionResponse{}, fmt.Errorf("FIREWORKS_API_KEY not configured")
	}
	model := ResolveModel(req.ModelID, req.AdapterID)
	if model == "" {
		return CompletionResponse{}, fmt.Errorf("model_id is required")
	}
	if req.MaxTokens <= 0 {
		req.MaxTokens = 1200
	}

	inRate, outRate, est := worstCaseEstimateMicroUSD(req)
	payload := map[string]any{
		"model":       model,
		"messages":    req.Messages,
		"max_tokens":  req.MaxTokens,
		"temperature": req.Temperature,
	}
	if req.JSONMode {
		payload["response_format"] = map[string]string{"type": "json_object"}
	}
	if strings.TrimSpace(req.ReasoningEffort) != "" {
		payload["reasoning_effort"] = strings.TrimSpace(req.ReasoningEffort)
	}
	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return CompletionResponse{}, err
	}

	month := ledger.MonthKey(time.Now())
	var resID string
	if c.led != nil {
		resID, err = c.led.ReserveBudget(ctx, month, req.SpendCategory, model, req.CitizenID, est)
		if err != nil {
			return CompletionResponse{}, err
		}
	}

	finalizeDetached := func(inTok, outTok int, micro int64) {
		if c.led == nil || resID == "" {
			return
		}
		cleanCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		_ = c.led.FinalizeSpend(cleanCtx, resID, inTok, outTok, micro)
	}

	var resp *http.Response
	var respBytes []byte
	const maxAttempts = 4
	for attempt := 0; attempt < maxAttempts; attempt++ {
		if attempt > 0 {
			backoff := time.Duration(1<<uint(attempt)) * time.Second // 2s, 4s, 8s
			select {
			case <-ctx.Done():
				finalizeDetached(0, 0, 0)
				return CompletionResponse{}, fmt.Errorf("fireworks retry cancelled: %w", ctx.Err())
			case <-time.After(backoff):
			}
		}
		httpReq, reqErr := http.NewRequestWithContext(ctx, http.MethodPost, endpointBase+"/chat/completions", bytes.NewReader(bodyBytes))
		if reqErr != nil {
			finalizeDetached(0, 0, 0)
			return CompletionResponse{}, reqErr
		}
		if authKey != "" {
			httpReq.Header.Set("Authorization", "Bearer "+authKey)
		}
		httpReq.Header.Set("Content-Type", "application/json")

		resp, err = c.httpClient.Do(httpReq)
		if err != nil {
			// On local timeout/cancellation AFTER dispatch, keep the conservative reservation so
			// real upstream inference isn't zeroed out.
			finalizeDetached(0, 0, est)
			return CompletionResponse{}, fmt.Errorf("fireworks request: %w", err)
		}
		respBytes, err = io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		_ = resp.Body.Close()
		if err != nil {
			finalizeDetached(0, 0, est)
			return CompletionResponse{}, fmt.Errorf("read fireworks response: %w", err)
		}
		if (resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == http.StatusServiceUnavailable || resp.StatusCode == http.StatusBadGateway) && attempt < maxAttempts-1 {
			continue
		}
		break
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		// Explicit upstream HTTP error (4xx/5xx): no successful completion billed -> release reservation.
		finalizeDetached(0, 0, 0)
		return CompletionResponse{}, fmt.Errorf("fireworks HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(respBytes)))
	}

	var parsed struct {
		Choices []struct {
			FinishReason string `json:"finish_reason"`
			Message      struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
		Usage struct {
			PromptTokens     int `json:"prompt_tokens"`
			CompletionTokens int `json:"completion_tokens"`
		} `json:"usage"`
	}
	if err := json.Unmarshal(respBytes, &parsed); err != nil {
		// Malformed/truncated body after 200 OK: keep conservative reservation.
		finalizeDetached(0, 0, est)
		return CompletionResponse{}, fmt.Errorf("decode fireworks json: %w", err)
	}
	if len(parsed.Choices) == 0 {
		// Keep actual usage if reported, otherwise conservative est.
		actual := config.EstimateTokenMicroUSD(parsed.Usage.PromptTokens, parsed.Usage.CompletionTokens, inRate, outRate)
		if actual == 0 {
			actual = est
		}
		finalizeDetached(parsed.Usage.PromptTokens, parsed.Usage.CompletionTokens, actual)
		return CompletionResponse{}, fmt.Errorf("fireworks returned zero choices")
	}

	actualMicro := config.EstimateTokenMicroUSD(parsed.Usage.PromptTokens, parsed.Usage.CompletionTokens, inRate, outRate)
	if actualMicro == 0 {
		actualMicro = est
	}
	finalizeDetached(parsed.Usage.PromptTokens, parsed.Usage.CompletionTokens, actualMicro)

	content := parsed.Choices[0].Message.Content
	if strings.TrimSpace(content) == "" {
		return CompletionResponse{}, fmt.Errorf("fireworks returned empty content (finish_reason=%q, out_tokens=%d)", parsed.Choices[0].FinishReason, parsed.Usage.CompletionTokens)
	}

	return CompletionResponse{
		Content:        content,
		ModelUsed:      model,
		InputTokens:    parsed.Usage.PromptTokens,
		OutputTokens:   parsed.Usage.CompletionTokens,
		ActualMicroUSD: actualMicro,
	}, nil
}

// MockClient is a deterministic, budget-aware LLM client for tests and offline simulations.
type MockClient struct {
	mu      sync.Mutex
	Handler func(req CompletionRequest) (string, error)
	Calls   []CompletionRequest
	Led     *ledger.Ledger
}

// Complete invokes Handler, records budget spend against Led if attached, and logs the call.
func (m *MockClient) Complete(ctx context.Context, req CompletionRequest) (CompletionResponse, error) {
	model := ResolveModel(req.ModelID, req.AdapterID)
	inRate, outRate, est := worstCaseEstimateMicroUSD(req)
	month := ledger.MonthKey(time.Now())
	var resID string
	if m.Led != nil {
		var err error
		resID, err = m.Led.ReserveBudget(ctx, month, req.SpendCategory, model, req.CitizenID, est)
		if err != nil {
			return CompletionResponse{}, err
		}
	}

	finalizeDetached := func(inTok, outTok int, micro int64) {
		if m.Led == nil || resID == "" {
			return
		}
		cleanCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		_ = m.Led.FinalizeSpend(cleanCtx, resID, inTok, outTok, micro)
	}

	m.mu.Lock()
	m.Calls = append(m.Calls, req)
	h := m.Handler
	m.mu.Unlock()

	if h == nil {
		finalizeDetached(0, 0, 0)
		return CompletionResponse{}, fmt.Errorf("mock llm handler not configured")
	}
	out, err := h(req)
	if err != nil {
		finalizeDetached(0, 0, 0)
		return CompletionResponse{}, err
	}

	inTok := 500
	outTok := 150
	actual := config.EstimateTokenMicroUSD(inTok, outTok, inRate, outRate)
	finalizeDetached(inTok, outTok, actual)
	return CompletionResponse{
		Content:        out,
		ModelUsed:      model,
		InputTokens:    inTok,
		OutputTokens:   outTok,
		ActualMicroUSD: actual,
	}, nil
}
