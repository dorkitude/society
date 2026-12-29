package contractors_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/self-governing-society/genesisd/internal/config"
	"github.com/self-governing-society/genesisd/internal/contractors"
	"github.com/self-governing-society/genesisd/internal/ledger"
	"github.com/self-governing-society/genesisd/internal/llm"
	"github.com/self-governing-society/genesisd/internal/watchdog"
)

func freePort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	p := l.Addr().(*net.TCPAddr).Port
	_ = l.Close()
	return p
}

func TestContractorCrossReviewContextSymlinkSafetyAndMutualMerge(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()
	templateDir := filepath.Join("..", "..", "..", "society")
	forkDir := filepath.Join(tmp, "society-fork")
	dbPath := filepath.Join(tmp, "society.db")

	if _, err := watchdog.InitFork(templateDir, forkDir); err != nil {
		t.Fatal(err)
	}

	port := freePort(t)
	addr := fmt.Sprintf("127.0.0.1:%d", port)
	sup, err := watchdog.NewSupervisor(forkDir, dbPath, addr, "http://"+addr, "tok-test")
	if err != nil {
		t.Fatal(err)
	}
	if err := sup.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = sup.Stop() }()

	cfg := config.DefaultConfig(tmp, "TestSociety")
	cfg.SocietyForkDir = forkDir
	led, err := ledger.Open(":memory:", cfg.MonthlyBudgetMicroUSD(), cfg.SREReservePercent)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = led.Close() }()
	_, _ = led.MintToTreasury(ctx, 1000, "seed", 0)

	var mu sync.Mutex
	authorCalls := 0
	reviewCalls := 0
	sawGoModInPrompt := false

	mockLLM := &llm.MockClient{
		Led: led,
		Handler: func(req llm.CompletionRequest) (string, error) {
			mu.Lock()
			defer mu.Unlock()
			if req.CitizenID == "CONTRACTOR_AUTHOR" {
				authorCalls++
				if len(req.Messages) > 1 && strings.Contains(req.Messages[1].Content, "module github.com/self-governing-society/society") {
					sawGoModInPrompt = true
				}
				switch authorCalls {
				case 1:
					// Round 1: Attempt unsafe path traversal -> rejected cleanly!
					raw, _ := json.Marshal(contractors.AuthorProposal{
						Summary: "Unsafe attempt",
						Files:   []contractors.FileEdit{{Path: "../escape.go", Content: "package bad"}},
						Vote:    "merge",
					})
					return string(raw), nil
				case 2:
					// Round 2: Valid Go file + a test that creates an untracked junk artifact during `go test`!
					// Clean re-apply & explicit staging MUST strip the test artifact before git diff / commit!
					raw, _ := json.Marshal(contractors.AuthorProposal{
						Summary: "Add society motto constant",
						Files: []contractors.FileEdit{
							{
								Path:    "internal/models/motto.go",
								Content: "package models\n\nconst SocietyMotto = \"In Evidence We Trust\"\n",
							},
							{
								Path:    "internal/models/motto_test.go",
								Content: "package models\n\nimport (\n\t\"os\"\n\t\"testing\"\n)\n\nfunc TestSocietyMotto(t *testing.T) {\n\t_ = os.WriteFile(\"test_junk_artifact.txt\", []byte(\"leaked\"), 0o644)\n\tif SocietyMotto == \"\" { t.Fatal(\"empty\") }\n}\n",
							},
						},
						Vote: "merge",
					})
					return string(raw), nil
				default:
					raw, _ := json.Marshal(contractors.AuthorProposal{
						Summary: "Add society motto constant + clean unit test + surgical patch on server.go comment",
						Files: []contractors.FileEdit{
							{
								Path:    "internal/models/motto.go",
								Content: "package models\n\nconst SocietyMotto = \"In Evidence We Trust\"\n",
							},
							{
								Path:    "internal/models/motto_test.go",
								Content: "package models\n\nimport \"testing\"\n\nfunc TestSocietyMotto(t *testing.T) {\n\tif SocietyMotto == \"\" { t.Fatal(\"empty\") }\n}\n",
							},
						},
						Patches: []contractors.FilePatch{
							{
								Path:        "internal/api/server.go",
								Target:      "package api",
								Replacement: "// Society API server (patched by contractor test)\npackage api",
							},
						},
						Vote: "merge",
					})
					return string(raw), nil
				}
			}

			// Reviewer (GLM)
			reviewCalls++
			if reviewCalls == 1 {
				// Confirm test_junk_artifact.txt was NOT staged as a file in git diff!
				if strings.Contains(req.Messages[1].Content, "b/internal/models/test_junk_artifact.txt") {
					return "", fmt.Errorf("test artifact leaked into staged diff!")
				}
				raw, _ := json.Marshal(contractors.ReviewDecision{
					Vote:     "request_changes",
					Comments: "Remove unnecessary test file write in TestSocietyMotto.",
				})
				return string(raw), nil
			}
			raw, _ := json.Marshal(contractors.ReviewDecision{
				Vote:     "merge",
				Comments: "Clean diff, unit test passes, ready to merge.",
			})
			return string(raw), nil
		},
	}

	orch := contractors.NewOrchestrator(cfg, led, mockLLM, sup)
	res, err := orch.ExecuteJob(ctx, contractors.JobInput{
		JobID:       "bill-motto-1",
		Title:       "Add Society Motto Constant",
		SpecMD:      "Define models.SocietyMotto and add a unit test.",
		CurrentTick: 5,
	})
	if err != nil {
		t.Fatalf("ExecuteJob failed: %v", err)
	}
	if !sawGoModInPrompt {
		t.Fatalf("expected contractor author prompt to include go.mod context")
	}
	if res.MergedCommit == "" || res.Rounds != 3 || res.CreditsCharged != cfg.ContractorJobBaseCost {
		t.Fatalf("unexpected JobResult: %+v", res)
	}

	// Verify test_junk_artifact.txt did NOT get committed into the society fork!
	if _, err := os.Stat(filepath.Join(forkDir, "internal", "models", "test_junk_artifact.txt")); !os.IsNotExist(err) {
		t.Fatalf("test_junk_artifact.txt leaked into merged main branch!")
	}
	content, err := os.ReadFile(filepath.Join(forkDir, "internal", "models", "motto.go"))
	if err != nil || !strings.Contains(string(content), "In Evidence We Trust") {
		t.Fatalf("merged file missing in fork: err=%v content=%q", err, string(content))
	}
	if err := sup.HealthCheck(ctx); err != nil {
		t.Fatalf("society unhealthy after contractor deploy: %v", err)
	}
	if err := led.VerifyConservation(ctx); err != nil {
		t.Fatalf("conservation violated: %v", err)
	}
}
