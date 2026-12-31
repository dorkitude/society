package llm

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// InferenceLogRecord is the unified JSONL schema emitted for EVERY LLM call
// (citizens, Dream-Weaver, contractors, experiments, and agent chats), sharded on
// YYYY/MM/DD/<type>/<society>-<type>-YYYYMMDD-HH.jsonl for seamless cloud object archival.
type InferenceLogRecord struct {
	Timestamp       string         `json:"timestamp"`
	Type            string         `json:"type"`
	Society         string         `json:"society,omitempty"`
	Tick            int64          `json:"tick,omitempty"`
	ActorID         string         `json:"actor_id,omitempty"`
	JobID           string         `json:"job_id,omitempty"`
	Provider        string         `json:"provider"`
	BaseURL         string         `json:"base_url,omitempty"`
	Model           string         `json:"model"`
	ReasoningEffort string         `json:"reasoning_effort,omitempty"`
	Temperature     float64        `json:"temperature,omitempty"`
	MaxTokens       int            `json:"max_tokens,omitempty"`
	PromptMessages  []Message      `json:"prompt_messages"`
	ReasoningText   string         `json:"reasoning_text,omitempty"`
	OutputText      string         `json:"output_text,omitempty"`
	FinishReason    string         `json:"finish_reason,omitempty"`
	InputTokens     int            `json:"input_tokens"`
	CacheReadTokens int            `json:"cache_read_tokens,omitempty"`
	ReasoningTokens int            `json:"reasoning_tokens,omitempty"`
	OutputTokens    int            `json:"output_tokens"`
	TotalTokens     int            `json:"total_tokens"`
	CostUSD         float64        `json:"cost_usd"`
	LatencyMS       int64          `json:"latency_ms"`
	HTTPStatus      int            `json:"http_status,omitempty"`
	Error           string         `json:"error,omitempty"`
	Metadata        map[string]any `json:"metadata,omitempty"`
}

// InferenceLogger appends timestamped JSONL records into YYYY/MM/DD/<type>/ shards.
type InferenceLogger struct {
	mu      sync.Mutex
	baseDir string
	society string
}

// NewInferenceLogger initializes a thread-safe JSONL spool logger rooted at baseDir.
func NewInferenceLogger(baseDir, society string) *InferenceLogger {
	return &InferenceLogger{
		baseDir: strings.TrimSpace(baseDir),
		society: sanitizeSlug(society, "society"),
	}
}

func sanitizeSlug(s, fallback string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(s)) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			b.WriteRune(r)
		} else if r == ' ' || r == '/' || r == '.' {
			b.WriteByte('_')
		}
	}
	out := strings.Trim(b.String(), "_-")
	if out == "" {
		return fallback
	}
	return out
}

func inferProvider(baseURL string) string {
	u := strings.ToLower(strings.TrimSpace(baseURL))
	switch {
	case strings.Contains(u, "fireworks"):
		return "fireworks"
	case strings.Contains(u, "featherless"):
		return "featherless"
	case strings.Contains(u, "openai"):
		return "openai"
	case strings.Contains(u, "anthropic"):
		return "anthropic"
	case strings.Contains(u, "google") || strings.Contains(u, "gemini"):
		return "google"
	case u == "":
		return "unknown"
	default:
		return "openai_compat"
	}
}

func inferLogType(req CompletionRequest) string {
	if t := sanitizeSlug(req.LogType, ""); t != "" {
		return t
	}
	switch strings.ToUpper(strings.TrimSpace(req.CitizenID)) {
	case "DREAM_WEAVER", "SHAMANIC_TRANCE":
		return "dream_weaver"
	case "CONTRACTOR_AUTHOR":
		return "contractor_author"
	case "CONTRACTOR_REVIEWER":
		return "contractor_reviewer"
	}
	if strings.HasPrefix(strings.ToLower(string(req.SpendCategory)), "contractor") || strings.HasPrefix(strings.ToLower(string(req.SpendCategory)), "sre") {
		return "contractor_misc"
	}
	return "citizen_turn"
}

// extractThinkAndOutput splits optional inline <think>...</think> blocks from output text
// and merges them with provider-supplied reasoning_content / reasoning fields.
func extractThinkAndOutput(content, reasoningContent, reasoningAlt string) (reasoning, output string) {
	var parts []string
	if rc := strings.TrimSpace(reasoningContent); rc != "" {
		parts = append(parts, rc)
	}
	if ra := strings.TrimSpace(reasoningAlt); ra != "" && ra != strings.TrimSpace(reasoningContent) {
		parts = append(parts, ra)
	}
	cleanOut := content
	if sIdx := strings.Index(cleanOut, "<think>"); sIdx != -1 {
		if eIdx := strings.Index(cleanOut[sIdx:], "</think>"); eIdx != -1 {
			inner := strings.TrimSpace(cleanOut[sIdx+len("<think>") : sIdx+eIdx])
			if inner != "" {
				parts = append(parts, inner)
			}
			cleanOut = strings.TrimSpace(cleanOut[:sIdx] + cleanOut[sIdx+eIdx+len("</think>"):])
		}
	} else if eIdx := strings.Index(cleanOut, "</think>"); eIdx != -1 {
		// Some reasoning endpoints omit the opening <think> tag and only emit </think>
		inner := strings.TrimSpace(cleanOut[:eIdx])
		if inner != "" {
			parts = append(parts, inner)
		}
		cleanOut = strings.TrimSpace(cleanOut[eIdx+len("</think>"):])
	}
	return strings.Join(parts, "\n---\n"), cleanOut
}

// Write appends one JSONL record to <baseDir>/YYYY/MM/DD/<type>/<society>-<type>-YYYYMMDD-HH.jsonl.
func (l *InferenceLogger) Write(rec InferenceLogRecord) error {
	if l == nil || l.baseDir == "" {
		return nil
	}
	now := time.Now().UTC()
	if rec.Timestamp == "" {
		rec.Timestamp = now.Format(time.RFC3339Nano)
	} else if parsed, err := time.Parse(time.RFC3339Nano, rec.Timestamp); err == nil {
		now = parsed.UTC()
	}
	logType := sanitizeSlug(rec.Type, "inference")
	rec.Type = logType
	if rec.Society == "" {
		rec.Society = l.society
	}
	soc := sanitizeSlug(rec.Society, "society")

	dir := filepath.Join(l.baseDir, now.Format("2006"), now.Format("01"), now.Format("02"), logType)
	fname := fmt.Sprintf("%s-%s-%s.jsonl", soc, logType, now.Format("20060102-15"))
	fullPath := filepath.Join(dir, fname)

	line, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	line = append(line, '\n')

	l.mu.Lock()
	defer l.mu.Unlock()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(fullPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	_, werr := f.Write(line)
	cerr := f.Close()
	if werr != nil {
		return werr
	}
	return cerr
}
