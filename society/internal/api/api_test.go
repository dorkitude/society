package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/self-governing-society/society/internal/api"
	"github.com/self-governing-society/society/internal/genome"
	"github.com/self-governing-society/society/internal/store"
)

func TestHTTPAPIAuthAntiSpoofingAndDashboard(t *testing.T) {
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()

	ctx := context.Background()
	raw := genome.GenerateCitizens(genome.GenerateOptions{Seed: 55, Count: 4})
	for _, c := range raw {
		if _, err := st.CreateCitizen(ctx, c); err != nil {
			t.Fatal(err)
		}
	}

	const secret = "genesis-secret-test"
	ts := httptest.NewServer(api.NewServer(st, secret))
	defer ts.Close()

	// Healthz + Dashboard render cleanly (and dashboard has no inline onclick XSS handler).
	dash, err := http.Get(ts.URL + "/")
	if err != nil || dash.StatusCode != http.StatusOK {
		t.Fatalf("dashboard failed: err=%v status=%v", err, dash)
	}
	var dashBuf bytes.Buffer
	_, _ = dashBuf.ReadFrom(dash.Body)
	_ = dash.Body.Close()
	if strings.Contains(dashBuf.String(), "onclick=") {
		t.Fatalf("dashboard should not use inline onclick handlers")
	}

	// Unauthenticated POST mutation to /api/v1/bills MUST fail with 401!
	spoofReq, _ := http.NewRequest("POST", ts.URL+"/api/v1/bills", bytes.NewBufferString(`{"proposer_id":"`+raw[0].ID+`","title":"Spoof","summary":"Spoof","bill_type":"policy","funding_source":"treasury"}`))
	spoofResp, err := http.DefaultClient.Do(spoofReq)
	if err != nil || spoofResp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 on unauthenticated mutation, got %v err=%v", spoofResp, err)
	}
	_ = spoofResp.Body.Close()

	// Authenticated listing creation + unauthenticated RAG spoof MUST NOT leak paid private content!
	listReq, _ := http.NewRequest("POST", ts.URL+"/api/v1/market/listings", bytes.NewBufferString(`{
		"seller_id":"`+raw[0].ID+`",
		"kind":"knowledge_scroll",
		"title":"Paid Secret Scroll",
		"description":"Top secret research",
		"content":"Classified superconducting formula xyzzy999",
		"price_credits":50
	}`))
	listReq.Header.Set("X-Genesis-Token", secret)
	listResp, err := http.DefaultClient.Do(listReq)
	if err != nil || listResp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 creating listing, got %v err=%v", listResp, err)
	}
	_ = listResp.Body.Close()

	// Unauthenticated caller passing ?citizen_id=<seller> MUST NOT see private scroll!
	ragSpoof, err := http.Get(ts.URL + "/api/v1/rag/search?citizen_id=" + raw[0].ID + "&q=xyzzy999")
	if err != nil || ragSpoof.StatusCode != http.StatusOK {
		t.Fatalf("rag search failed: %v", err)
	}
	var ragBuf bytes.Buffer
	_, _ = ragBuf.ReadFrom(ragSpoof.Body)
	_ = ragSpoof.Body.Close()
	if strings.Contains(ragBuf.String(), "xyzzy999") {
		t.Fatalf("unauthenticated RAG query leaked private scroll via citizen_id spoofing!")
	}

	// Internal tick advance with valid token works atomically.
	req2, _ := http.NewRequest("POST", ts.URL+"/internal/v1/ticks/advance", nil)
	req2.Header.Set("X-Genesis-Token", secret)
	okResp, err := http.DefaultClient.Do(req2)
	if err != nil || okResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 advancing tick, got %v err=%v", okResp, err)
	}
	var tickOut struct {
		CurrentTick int64 `json:"current_tick"`
	}
	_ = json.NewDecoder(okResp.Body).Decode(&tickOut)
	_ = okResp.Body.Close()
	if tickOut.CurrentTick != 1 {
		t.Fatalf("expected tick 1, got %d", tickOut.CurrentTick)
	}
}
