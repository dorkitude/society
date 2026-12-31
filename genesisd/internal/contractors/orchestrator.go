package contractors

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/google/uuid"
	"github.com/self-governing-society/genesisd/internal/config"
	"github.com/self-governing-society/genesisd/internal/ledger"
	"github.com/self-governing-society/genesisd/internal/llm"
	"github.com/self-governing-society/genesisd/internal/watchdog"
)

const (
	MaxReviewRounds     = 4
	MaxPromptContextLen = 64 << 10 // 64 KiB budget so Kimi/GLM always see go.mod, db.go & server.go
)

var (
	ErrMergeRejected = errors.New("contractors did not reach mutual merge agreement")
	ErrUnsafePath    = errors.New("contractor proposed unsafe file path outside worktree")
)

// FileEdit describes a full-file write (ideal for new files like internal/api/corps.go).
type FileEdit struct {
	Path    string `json:"path"`
	Content string `json:"content"`
}

// FilePatch describes a surgical search-and-replace edit on an existing file (avoids reprinting 600-line files!).
type FilePatch struct {
	Path        string `json:"path"`
	Target      string `json:"target"`
	Replacement string `json:"replacement"`
}

// AuthorProposal is the structured JSON contract required from the authoring contractor (Kimi K or GLM).
type AuthorProposal struct {
	Summary string      `json:"summary"`
	Files   []FileEdit  `json:"files,omitempty"`
	Patches []FilePatch `json:"patches,omitempty"`
	Vote    string      `json:"vote"` // Must be "merge" when author believes PR is ready
}

// ReviewDecision is the structured JSON contract required from the reviewing contractor (the OTHER model family).
type ReviewDecision struct {
	Vote     string `json:"vote"` // "merge" or "request_changes"
	Comments string `json:"comments"`
}

// JobInput describes a passed code_change bill or an emergency SRE crash incident.
type JobInput struct {
	JobID         string
	Title         string
	SpecMD        string
	IsSREIncident bool
	CrashReport   *watchdog.CrashReport
	CurrentTick   int64
	SwapOrder     bool // false: Kimi authors -> GLM reviews; true: GLM authors -> Kimi reviews
	SkipLedgerFee bool
}

// JobResult summarizes the outcome of a Kimi K <-> GLM cross-review PR cycle.
type JobResult struct {
	MergedCommit   string
	AuthorModel    string
	ReviewerModel  string
	Rounds         int
	ReviewComments []string
	CreditsCharged int64
}

// Orchestrator coordinates the society's two non-voting infrastructure contractors (Kimi K on Fireworks + GLM)
// exclusively via genesisd: isolated git worktree -> Context-aware Author PR -> Safe symlink-checked apply
// -> Secret-stripped go test -> Clean re-apply & explicit path staging (zero test artifacts, hooks disabled)
// -> Cross-Review -> Mutual "merge" -> Watchdog live deploy + rollback.
type Orchestrator struct {
	cfg   config.Config
	led   *ledger.Ledger
	llmCl llm.Client
	sup   *watchdog.Supervisor
	mu    sync.Mutex // Serializes merges into the society's main branch
}

// NewOrchestrator constructs a Kimi K + GLM cross-review coordinator.
func NewOrchestrator(cfg config.Config, led *ledger.Ledger, llmCl llm.Client, sup *watchdog.Supervisor) *Orchestrator {
	return &Orchestrator{
		cfg:   cfg,
		led:   led,
		llmCl: llmCl,
		sup:   sup,
	}
}

// ExecuteJob runs the full Author -> Test -> Clean Stage -> Cross-Review -> Mutual Merge -> Deploy loop.
func (o *Orchestrator) ExecuteJob(ctx context.Context, in JobInput) (JobResult, error) {
	o.mu.Lock()
	defer o.mu.Unlock()

	if strings.TrimSpace(in.Title) == "" {
		return JobResult{}, fmt.Errorf("job title required")
	}
	if in.JobID == "" {
		in.JobID = "job-" + uuid.NewString()
	}

	authorModel := o.cfg.ContractorKimiModel
	reviewerModel := o.cfg.ContractorGLMModel
	if in.SwapOrder {
		authorModel, reviewerModel = reviewerModel, authorModel
	}

	spendCat := ledger.SpendContractor
	baseFee := o.cfg.ContractorJobBaseCost
	if in.IsSREIncident {
		spendCat = ledger.SpendSREIncident
		baseFee = o.cfg.SREIncidentCost
	}

	var chargedCredits int64
	if !in.SkipLedgerFee && o.led != nil && baseFee > 0 {
		month := ledger.MonthKey(time.Now())
		fee, err := o.led.InflatedPrice(ctx, month, baseFee)
		if err != nil {
			return JobResult{}, err
		}
		reason := fmt.Sprintf("CONTRACTOR_JOB:%s", in.JobID)
		if in.IsSREIncident {
			reason = fmt.Sprintf("SRE_INCIDENT:%s", in.JobID)
		}
		_, err = o.led.Transfer(ctx, ledger.AccountTreasury, ledger.AccountSinkCompute, fee, reason, in.CurrentTick, "contractor-"+in.JobID)
		if errors.Is(err, ledger.ErrDuplicateIdemKey) {
			// Job fee already settled on an earlier retry attempt; proceed safely!
		} else if err != nil {
			if !in.IsSREIncident || !errors.Is(err, ledger.ErrInsufficientFunds) {
				return JobResult{}, fmt.Errorf("charge contractor sink: %w", err)
			}
		} else {
			chargedCredits = fee
		}
	}

	// Ensure fork is on clean main and record preMergeHead for bulletproof rollback.
	if _, err := runGitSafe(ctx, o.cfg.SocietyForkDir, "checkout", "main"); err != nil {
		return JobResult{}, fmt.Errorf("checkout main: %w", err)
	}
	preMergeHead, err := watchdog.HeadCommit(o.cfg.SocietyForkDir)
	if err != nil {
		return JobResult{}, err
	}

	branchName := fmt.Sprintf("pr-%s-%s", sanitizeBranch(in.JobID), uuid.NewString()[:8])
	wtDir, err := os.MkdirTemp("", "society-wt-*")
	if err != nil {
		return JobResult{}, err
	}
	_ = os.Remove(wtDir)

	if out, err := runGitSafe(ctx, o.cfg.SocietyForkDir, "worktree", "add", "-b", branchName, wtDir, "main"); err != nil {
		return JobResult{}, fmt.Errorf("create worktree: %w\n%s", err, out)
	}
	defer func() {
		cleanCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
		defer cancel()
		_, _ = runGitSafe(cleanCtx, o.cfg.SocietyForkDir, "worktree", "remove", "--force", wtDir)
		_, _ = runGitSafe(cleanCtx, o.cfg.SocietyForkDir, "branch", "-D", branchName)
		_ = os.RemoveAll(wtDir)
	}()

	repoFiles := listRepoFiles(wtDir)
	contextExcerpts := loadRelevantContext(wtDir, repoFiles, in)
	var reviewFeedback string
	var currentDiff string
	var allComments []string

	for round := 1; round <= MaxReviewRounds; round++ {
		log.Printf("[contractor %s] round %d/%d: authoring with %s", in.JobID, round, MaxReviewRounds, authorModel)
		repoFiles = listRepoFiles(wtDir)
		// 1. Author Phase (with go.mod + relevant existing file contents + cumulative branch diff on round 2+)
		authorPrompt := buildAuthorPrompt(in, repoFiles, contextExcerpts, currentDiff, reviewFeedback, round)
		authorResp, err := o.llmCl.Complete(ctx, llm.CompletionRequest{
			ModelID:         authorModel,
			Messages:        []llm.Message{{Role: "system", Content: contractorAuthorSystem}, {Role: "user", Content: authorPrompt}},
			MaxTokens:       32768,
			Temperature:     0.15,
			JSONMode:        true,
			ReasoningEffort: "medium",
			SpendCategory:   spendCat,
			CitizenID:       "CONTRACTOR_AUTHOR",
			LogType:         "contractor_author",
			JobID:           in.JobID,
			Metadata:        map[string]any{"round": round, "title": in.Title, "is_sre": in.IsSREIncident},
			InputUSDPer1M:   o.cfg.ContractorInputUSDPer1M,
			OutputUSDPer1M:  o.cfg.ContractorOutputUSDPer1M,
		})
		if err != nil {
			log.Printf("[contractor %s] round %d author LLM error: %v", in.JobID, round, err)
			return JobResult{AuthorModel: authorModel, ReviewerModel: reviewerModel, Rounds: round, CreditsCharged: chargedCredits}, fmt.Errorf("author round %d: %w", round, err)
		}

		var prop AuthorProposal
		if err := json.Unmarshal([]byte(extractJSON(authorResp.Content)), &prop); err != nil {
			reviewFeedback = fmt.Sprintf("Round %d: Invalid JSON output (%v). Return strict JSON using small `patches` on existing/prior-round files (do NOT reprint unchanged files).", round, err)
			log.Printf("[contractor %s] round %d invalid author JSON (len=%d): %v", in.JobID, round, len(authorResp.Content), err)
			continue
		}
		if len(prop.Files) == 0 && len(prop.Patches) == 0 {
			reviewFeedback = fmt.Sprintf("Round %d: Proposal contained zero files or patches.", round)
			log.Printf("[contractor %s] round %d empty proposal", in.JobID, round)
			continue
		}
		log.Printf("[contractor %s] round %d authored %d files + %d patches: %s", in.JobID, round, len(prop.Files), len(prop.Patches), truncate(prop.Summary, 160))

		// Reset worktree to latest WIP checkpoint (preserving prior rounds' files!) and apply validated files + patches.
		if _, err := runGitSafe(ctx, wtDir, "reset", "--hard", "HEAD"); err != nil {
			return JobResult{}, err
		}
		if _, err := runGitSafe(ctx, wtDir, "clean", "-fdx"); err != nil {
			return JobResult{}, err
		}
		cleanPaths, err := applyProposalSafely(wtDir, prop)
		if err != nil {
			_, _ = runGitSafe(ctx, wtDir, "reset", "--hard", "HEAD")
			_, _ = runGitSafe(ctx, wtDir, "clean", "-fdx")
			reviewFeedback = fmt.Sprintf("Round %d: Failed to apply edits/patches: %v", round, err)
			log.Printf("[contractor %s] round %d apply failed: %v", in.JobID, round, err)
			continue
		}

		// Stage ONLY explicit validated paths and reject symlinks BEFORE running `go test`,
		// then checkpoint them onto the PR branch so subsequent rounds can patch them incrementally!
		addArgs := append([]string{"add", "--"}, cleanPaths...)
		if out, err := runGitSafe(ctx, wtDir, addArgs...); err != nil {
			return JobResult{}, fmt.Errorf("git add explicit paths: %w\n%s", err, out)
		}
		if stageInfo, err := runGitSafe(ctx, wtDir, "ls-files", "--stage"); err == nil && strings.Contains(stageInfo, "120000 ") {
			_, _ = runGitSafe(ctx, wtDir, "reset", "--hard", "HEAD")
			_, _ = runGitSafe(ctx, wtDir, "clean", "-fdx")
			reviewFeedback = fmt.Sprintf("Round %d: Symlinks are forbidden in the society repository.", round)
			continue
		}
		if statusOut, err := runGitSafe(ctx, wtDir, "status", "--porcelain"); err == nil && strings.TrimSpace(statusOut) != "" {
			if out, err := runGitSafe(ctx, wtDir, "commit", "-m", fmt.Sprintf("wip round %d", round)); err != nil {
				return JobResult{}, fmt.Errorf("commit wip round %d: %w\n%s", round, err, out)
			}
		}
		diffOut, err := runGitSafe(ctx, wtDir, "diff", "main..HEAD")
		if err != nil {
			return JobResult{}, err
		}
		currentDiff = diffOut

		// 1b. Security AST Guard: reject forbidden OS/exec/raw-network imports or outbound HTTP calls in laws/ BEFORE `go test` runs!
		if astErr := validateLawsASTSafe(wtDir); astErr != nil {
			reviewFeedback = fmt.Sprintf("Round %d: SECURITY AST GUARD REJECTED PATCH:\n%s\nRemove forbidden imports or outbound HTTP calls from laws/*.go.", round, astErr.Error())
			log.Printf("[contractor %s] round %d AST guard rejected patch: %v", in.JobID, round, astErr)
			continue
		}

		// 2. Automated Verification Gate (secret-stripped go test with timeout & pgid kill)
		testOut, testErr := runGoTestSafe(ctx, wtDir)
		// Clean any artifacts created during `go test` immediately so zero test files enter Git history.
		if _, rerr := runGitSafe(ctx, wtDir, "reset", "--hard", "HEAD"); rerr != nil {
			return JobResult{}, rerr
		}
		if _, cerr := runGitSafe(ctx, wtDir, "clean", "-fdx"); cerr != nil {
			return JobResult{}, cerr
		}
		if testErr != nil {
			reviewFeedback = fmt.Sprintf("Round %d: `go test ./...` FAILED:\n%s\nYour Round %d files are ALREADY saved in the worktree—send ONLY small surgical `patches` (or revised `files`) to fix the errors above!", round, truncate(testOut, 4000), round)
			log.Printf("[contractor %s] round %d go test failed: %s", in.JobID, round, truncate(testOut, 400))
			continue
		}
		log.Printf("[contractor %s] round %d go test PASSED; requesting cross-review from %s", in.JobID, round, reviewerModel)

		if strings.TrimSpace(diffOut) == "" {
			reviewFeedback = fmt.Sprintf("Round %d: Empty git diff; no effective changes made.", round)
			continue
		}

		// 4. Cross-Review Phase (the OTHER model family reviews exact cumulative diff + test output)
		reviewPrompt := buildReviewerPrompt(in, prop.Summary, diffOut, testOut, round)
		revResp, err := o.llmCl.Complete(ctx, llm.CompletionRequest{
			ModelID:         reviewerModel,
			Messages:        []llm.Message{{Role: "system", Content: contractorReviewerSystem}, {Role: "user", Content: reviewPrompt}},
			MaxTokens:       12288,
			Temperature:     0.1,
			JSONMode:        true,
			ReasoningEffort: "medium",
			SpendCategory:   spendCat,
			CitizenID:       "CONTRACTOR_REVIEWER",
			LogType:         "contractor_reviewer",
			JobID:           in.JobID,
			Metadata:        map[string]any{"round": round, "title": in.Title, "is_sre": in.IsSREIncident},
			InputUSDPer1M:   o.cfg.ContractorInputUSDPer1M,
			OutputUSDPer1M:  o.cfg.ContractorOutputUSDPer1M,
		})
		if err != nil {
			return JobResult{AuthorModel: authorModel, ReviewerModel: reviewerModel, Rounds: round, CreditsCharged: chargedCredits}, fmt.Errorf("reviewer round %d: %w", round, err)
		}

		var dec ReviewDecision
		if err := json.Unmarshal([]byte(extractJSON(revResp.Content)), &dec); err != nil {
			reviewFeedback = fmt.Sprintf("Round %d: Reviewer produced invalid JSON (%v); requesting another round.", round, err)
			log.Printf("[contractor %s] round %d invalid reviewer JSON: %v", in.JobID, round, err)
			continue
		}
		log.Printf("[contractor %s] round %d reviewer (%s) vote=%s: %s", in.JobID, round, reviewerModel, dec.Vote, truncate(dec.Comments, 200))
		allComments = append(allComments, fmt.Sprintf("[Round %d, vote=%s] %s", round, dec.Vote, dec.Comments))

		// 5. Mutual "merge" Gate (squash WIP checkpoints into one clean PR commit before merging)
		if strings.EqualFold(strings.TrimSpace(prop.Vote), "merge") && strings.EqualFold(strings.TrimSpace(dec.Vote), "merge") {
			if out, err := runGitSafe(ctx, wtDir, "reset", "--soft", "main"); err != nil {
				return JobResult{}, fmt.Errorf("squash wip commits: %w\n%s", err, out)
			}
			commitMsg := fmt.Sprintf("Society PR [%s]: %s\n\nAuthor: %s\nReviewer: %s\nRounds: %d\nReview: %s",
				in.JobID, in.Title, authorModel, reviewerModel, round, dec.Comments)
			if out, err := runGitSafe(ctx, wtDir, "commit", "-m", commitMsg); err != nil {
				return JobResult{}, fmt.Errorf("commit PR: %w\n%s", err, out)
			}
			if out, err := runGitSafe(ctx, o.cfg.SocietyForkDir, "merge", "--no-ff", branchName, "-m", "Merge "+branchName+": "+in.Title); err != nil {
				cleanCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
				_, _ = runGitSafe(cleanCtx, o.cfg.SocietyForkDir, "merge", "--abort")
				cancel()
				return JobResult{}, fmt.Errorf("merge PR into main: %w\n%s", err, out)
			}
			mergedHead, err := watchdog.HeadCommit(o.cfg.SocietyForkDir)
			if err != nil {
				return JobResult{}, err
			}

			// Deploy live via watchdog; on fatal error, force-reset main back to preMergeHead using detached ctx.
			if o.sup != nil {
				crash, err := o.sup.DeployCurrentHead(ctx)
				if err != nil {
					cleanCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
					_, _ = runGitSafe(cleanCtx, o.cfg.SocietyForkDir, "reset", "--hard", preMergeHead)
					_, _ = runGitSafe(cleanCtx, o.cfg.SocietyForkDir, "clean", "-fd")
					cancel()
					return JobResult{}, fmt.Errorf("watchdog deploy error: %w", err)
				}
				if crash != nil {
					return JobResult{
						AuthorModel:    authorModel,
						ReviewerModel:  reviewerModel,
						Rounds:         round,
						ReviewComments: allComments,
						CreditsCharged: chargedCredits,
					}, fmt.Errorf("merged PR %s failed deploy (%s) and was rolled back to %s: %s", mergedHead, crash.Phase, crash.RolledBackTo, crash.ErrorMessage)
				}
			}

			return JobResult{
				MergedCommit:   mergedHead,
				AuthorModel:    authorModel,
				ReviewerModel:  reviewerModel,
				Rounds:         round,
				ReviewComments: allComments,
				CreditsCharged: chargedCredits,
			}, nil
		}

		reviewFeedback = fmt.Sprintf("Round %d Reviewer (%s) requested changes: %s", round, reviewerModel, dec.Comments)
	}

	return JobResult{
		AuthorModel:    authorModel,
		ReviewerModel:  reviewerModel,
		Rounds:         MaxReviewRounds,
		ReviewComments: allComments,
		CreditsCharged: chargedCredits,
	}, fmt.Errorf("%w after %d rounds (last feedback: %s)", ErrMergeRejected, MaxReviewRounds, reviewFeedback)
}

// applyProposalSafely applies both full `files` and surgical `patches` with full path/symlink safety.
// When the repository is a core-backed thin society fork (contains `laws/register.go`), it enforces
// a strict sandbox so citizen-proposed PRs may ONLY modify files under `laws/` and can NEVER tamper
// with `go.mod`, `cmd/society/main.go`, or the centrally-upgraded immutable core package!
func applyProposalSafely(wtDir string, prop AuthorProposal) ([]string, error) {
	if _, err := os.Stat(filepath.Join(wtDir, "laws", "register.go")); err == nil {
		for _, f := range prop.Files {
			clean := filepath.ToSlash(filepath.Clean(strings.TrimSpace(f.Path)))
			if !strings.HasPrefix(clean, "laws/") || strings.Contains(clean, "..") {
				return nil, fmt.Errorf("core sandbox violation: citizen PRs may only edit files under laws/, forbidden path %q", f.Path)
			}
		}
		for _, p := range prop.Patches {
			clean := filepath.ToSlash(filepath.Clean(strings.TrimSpace(p.Path)))
			if !strings.HasPrefix(clean, "laws/") || strings.Contains(clean, "..") {
				return nil, fmt.Errorf("core sandbox violation: citizen PRs may only patch files under laws/, forbidden path %q", p.Path)
			}
		}
	}
	seen := map[string]bool{}
	var allPaths []string

	if len(prop.Files) > 0 {
		fp, err := applyEditsSafely(wtDir, prop.Files)
		if err != nil {
			return nil, err
		}
		for _, p := range fp {
			if !seen[p] {
				seen[p] = true
				allPaths = append(allPaths, p)
			}
		}
	}

	absRoot, err := filepath.EvalSymlinks(wtDir)
	if err != nil {
		return nil, err
	}
	absRoot, err = filepath.Abs(absRoot)
	if err != nil {
		return nil, err
	}

	for _, patch := range prop.Patches {
		cleanRel, target, err := validateWorktreePath(absRoot, patch.Path)
		if err != nil {
			return nil, err
		}
		if patch.Target == "" {
			return nil, fmt.Errorf("patch for %q has empty target", cleanRel)
		}
		raw, err := os.ReadFile(target)
		if err != nil {
			return nil, fmt.Errorf("read %q for patch: %w", cleanRel, err)
		}
		src := string(raw)
		if !strings.Contains(src, patch.Target) {
			return nil, fmt.Errorf("patch target not found in %q", cleanRel)
		}
		updated := strings.Replace(src, patch.Target, patch.Replacement, 1)
		f, err := os.OpenFile(target, os.O_WRONLY|os.O_TRUNC|syscall.O_NOFOLLOW, 0o644)
		if err != nil {
			return nil, fmt.Errorf("write patched %q: %w", cleanRel, err)
		}
		if _, err := f.WriteString(updated); err != nil {
			_ = f.Close()
			return nil, err
		}
		if err := f.Close(); err != nil {
			return nil, err
		}
		if !seen[cleanRel] {
			seen[cleanRel] = true
			allPaths = append(allPaths, cleanRel)
		}
	}
	return allPaths, nil
}

func validateWorktreePath(absRoot, rawPath string) (string, string, error) {
	cleanRel := filepath.Clean(strings.TrimSpace(rawPath))
	if cleanRel == "" || cleanRel == "." || cleanRel == ".." || filepath.IsAbs(cleanRel) || strings.HasPrefix(cleanRel, ".."+string(os.PathSeparator)) {
		return "", "", fmt.Errorf("%w: %q", ErrUnsafePath, rawPath)
	}
	parts := strings.Split(cleanRel, string(os.PathSeparator))
	for _, p := range parts {
		low := strings.ToLower(p)
		if low == ".git" || low == ".gitmodules" || low == ".gitattributes" || p == ".." {
			return "", "", fmt.Errorf("%w: forbidden path segment %q in %q", ErrUnsafePath, p, rawPath)
		}
	}
	target := filepath.Join(absRoot, cleanRel)
	rel, err := filepath.Rel(absRoot, target)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return "", "", fmt.Errorf("%w: %q escapes worktree", ErrUnsafePath, rawPath)
	}
	cur := absRoot
	for i := 0; i < len(parts)-1; i++ {
		cur = filepath.Join(cur, parts[i])
		info, lerr := os.Lstat(cur)
		if lerr == nil {
			if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
				return "", "", fmt.Errorf("%w: symlink or non-dir ancestor %q", ErrUnsafePath, cur)
			}
		} else if os.IsNotExist(lerr) {
			if err := os.Mkdir(cur, 0o755); err != nil {
				return "", "", err
			}
		} else {
			return "", "", lerr
		}
	}
	if info, lerr := os.Lstat(target); lerr == nil && info.Mode()&os.ModeSymlink != 0 {
		return "", "", fmt.Errorf("%w: target %q is a symlink", ErrUnsafePath, rawPath)
	}
	return cleanRel, target, nil
}

// applyEditsSafely validates every edit path against directory traversal, reserved Git metadata files,
// and symlink escapes (walking every ancestor via os.Lstat and writing with O_NOFOLLOW).
func applyEditsSafely(wtDir string, edits []FileEdit) ([]string, error) {
	absRoot, err := filepath.EvalSymlinks(wtDir)
	if err != nil {
		return nil, err
	}
	absRoot, err = filepath.Abs(absRoot)
	if err != nil {
		return nil, err
	}

	paths := make([]string, 0, len(edits))
	for _, e := range edits {
		cleanRel, target, err := validateWorktreePath(absRoot, e.Path)
		if err != nil {
			return nil, err
		}
		f, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC|syscall.O_NOFOLLOW, 0o644)
		if err != nil {
			return nil, fmt.Errorf("write %q: %w", cleanRel, err)
		}
		if _, err := f.WriteString(e.Content); err != nil {
			_ = f.Close()
			return nil, err
		}
		if err := f.Close(); err != nil {
			return nil, err
		}
		paths = append(paths, cleanRel)
	}
	return paths, nil
}

// loadRelevantContext reads go.mod and any existing repo files mentioned in SpecMD / CrashReport
// so contractors never blindly overwrite existing code without seeing it first.
func loadRelevantContext(wtDir string, repoFiles []string, in JobInput) string {
	var sb strings.Builder
	searchText := strings.ToLower(in.Title + " " + in.SpecMD)
	if in.CrashReport != nil {
		searchText += " " + strings.ToLower(in.CrashReport.ErrorMessage+" "+in.CrashReport.CapturedOutput)
	}

	var priority []string
	for _, f := range repoFiles {
		low := strings.ToLower(f)
		if low == "go.mod" ||
			low == "internal/slugid/slugid.go" ||
			low == "internal/api/server.go" ||
			low == "internal/store/db.go" ||
			strings.Contains(searchText, low) ||
			strings.Contains(searchText, strings.ToLower(filepath.Base(f))) {
			priority = append(priority, f)
		}
	}
	for _, f := range priority {
		if sb.Len() >= MaxPromptContextLen {
			break
		}
		raw, err := os.ReadFile(filepath.Join(wtDir, f))
		if err != nil {
			continue
		}
		remaining := MaxPromptContextLen - sb.Len()
		content := string(raw)
		if len(content) > remaining {
			content = content[:remaining] + "\n...[truncated]"
		}
		fmt.Fprintf(&sb, "--- FILE: %s ---\n%s\n\n", f, content)
	}
	return sb.String()
}

func sanitizedEnv() []string {
	allow := map[string]bool{
		"PATH": true, "HOME": true, "USER": true, "TMPDIR": true,
		"GOPATH": true, "GOMODCACHE": true, "GOCACHE": true, "GOROOT": true,
		"CGO_ENABLED": true, "GOFLAGS": true, "GOPROXY": true, "LANG": true,
	}
	var env []string
	for _, kv := range os.Environ() {
		k, _, ok := strings.Cut(kv, "=")
		if ok && allow[k] {
			env = append(env, kv)
		}
	}
	return env
}

// runGitSafe executes git with core.hooksPath=/dev/null so untrusted code cannot plant/trigger Git hooks.
func runGitSafe(ctx context.Context, dir string, args ...string) (string, error) {
	fullArgs := append([]string{"-c", "core.hooksPath=/dev/null"}, args...)
	cmd := exec.CommandContext(ctx, "git", fullArgs...)
	cmd.Dir = dir
	cmd.Env = sanitizedEnv()
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func runGoTestSafe(ctx context.Context, dir string) (string, error) {
	cmd := exec.CommandContext(ctx, "go", "test", "-timeout", "30s", "./...")
	cmd.Dir = dir
	cmd.Env = sanitizedEnv()
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process != nil {
			return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		}
		return nil
	}
	cmd.WaitDelay = 3 * time.Second
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func listRepoFiles(dir string) []string {
	var files []string
	_ = filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return nil
		}
		if rel == ".git" || strings.HasPrefix(rel, ".git"+string(os.PathSeparator)) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.IsDir() {
			files = append(files, rel)
		}
		return nil
	})
	return files
}

func sanitizeBranch(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' {
			b.WriteRune(r)
		} else {
			b.WriteByte('-')
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		return "change"
	}
	return out
}

func extractJSON(raw string) string {
	s := strings.TrimSpace(raw)
	if endThink := strings.LastIndex(s, "</think>"); endThink != -1 {
		s = strings.TrimSpace(s[endThink+len("</think>"):])
	}
	if strings.HasPrefix(s, "```") {
		if idx := strings.Index(s, "\n"); idx != -1 {
			s = s[idx+1:]
		}
		if end := strings.LastIndex(s, "```"); end != -1 {
			s = s[:end]
		}
	}
	s = strings.TrimSpace(s)
	start := strings.Index(s, "{")
	end := strings.LastIndex(s, "}")
	if start >= 0 && end > start {
		return s[start : end+1]
	}
	return s
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max] + "\n...[truncated]"
}

const contractorAuthorSystem = `You are a non-voting Go infrastructure contractor (in-world: one of the Visiting Wizards — The Weaver) for this self-governing society codebase.
Citizens write World Charters in in-world fantasy prose describing new civic institutions, registries, or mechanics; translate their institutional specification cleanly into minimal, race-free Go tables, API endpoints, and unit tests in society/.
IMPORTANT: To stay concise and avoid truncation, ALWAYS put new logic in NEW files via "files" (e.g. internal/api/feature.go, internal/api/feature_test.go) and use small surgical "patches" (exact target -> replacement) for existing large files like internal/api/server.go and internal/store/db.go. NEVER reprint an entire existing large file!
Respond ONLY with strict JSON:
{"summary":"...","files":[{"path":"relative/new_file.go","content":"..."}],"patches":[{"path":"internal/api/server.go","target":"exact existing snippet","replacement":"updated snippet"}],"vote":"merge"}`

const contractorReviewerSystem = `You are a non-voting Go senior code reviewer for this self-governing society codebase.
Audit the git diff and test output for bugs, security leaks, race conditions, or broken invariants.
Vote "merge" ONLY if the diff is clean, safe, tested, and matches the specification; otherwise vote "request_changes" with concrete fixes.
Respond ONLY with strict JSON:
{"vote":"merge"|"request_changes","comments":"..."}`

func buildAuthorPrompt(in JobInput, files []string, excerpts string, currentDiff string, feedback string, round int) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "Round %d/%d\nJob ID: %s\nTitle: %s\n\nSpecification:\n%s\n\n", round, MaxReviewRounds, in.JobID, in.Title, in.SpecMD)
	if in.IsSREIncident && in.CrashReport != nil {
		fmt.Fprintf(&sb, "EMERGENCY SRE CRASH REPORT:\nPhase: %s\nError: %s\nOutput:\n%s\n\n", in.CrashReport.Phase, in.CrashReport.ErrorMessage, in.CrashReport.CapturedOutput)
	}
	fmt.Fprintf(&sb, "Repository files:\n%s\n\n", strings.Join(files, "\n"))
	if excerpts != "" && strings.TrimSpace(currentDiff) == "" {
		fmt.Fprintf(&sb, "Relevant existing files:\n%s\n", excerpts)
	}
	if strings.TrimSpace(currentDiff) != "" {
		fmt.Fprintf(&sb, "IMPORTANT: Your prior round's files and patches are ALREADY committed on this PR branch! Return `\"files\": []` and emit ONLY tiny surgical `patches` (keep your total JSON under 8 KB!) to fix ONLY the specific issues in the feedback below. NEVER reprint entire files!\n\nCurrent PR diff on branch (main..HEAD):\n%s\n", truncate(currentDiff, 36000))
	}
	if feedback != "" {
		fmt.Fprintf(&sb, "\nPrevious feedback to address:\n%s\n", feedback)
	}
	return sb.String()
}

func buildReviewerPrompt(in JobInput, summary, diff, testOut string, round int) string {
	return fmt.Sprintf("Round %d/%d\nJob ID: %s\nTitle: %s\nSpecification:\n%s\n\nAuthor Summary: %s\n\nGit Diff:\n%s\n\n`go test ./...` Output:\n%s\n",
		round, MaxReviewRounds, in.JobID, in.Title, in.SpecMD, summary, truncate(diff, 48000), truncate(testOut, 3000))
}
