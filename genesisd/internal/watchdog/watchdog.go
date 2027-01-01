package watchdog

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
)

// CrashReport captures diagnostic details when a candidate deploy fails or the live server dies,
// ready to be handed directly to the Kimi K + GLM SRE contractors.
type CrashReport struct {
	FailedCommit   string    `json:"failed_commit"`
	RolledBackTo   string    `json:"rolled_back_to"`
	Phase          string    `json:"phase"` // "test", "build", "healthz", "runtime_crash"
	ErrorMessage   string    `json:"error_message"`
	CapturedOutput string    `json:"captured_output"`
	OccurredAt     time.Time `json:"occurred_at"`
}

// Supervisor manages a society's mutable Git fork: building into a staging binary outside the
// Git tree, testing with stripped secrets and strict timeouts, reaping exited children, probing
// /healthz, and automatically rolling back to lastGoodCommit on failure.
type Supervisor struct {
	forkDir        string
	dbPath         string
	listenAddr     string
	baseURL        string
	genesisToken   string
	binPath         string
	candidatePath   string
	initialCitizens int
	initialSeed     uint64
	defaultModel    string
	pool            string
	societyName     string
	lifeMu          sync.Mutex // Serializes Start / Stop / DeployCurrentHead
	procMu         sync.Mutex
	cmd            *exec.Cmd
	exitCh         chan error
	lastGoodCommit string
	logBuf         *ringBuffer
	httpClient     *http.Client
}

// NewSupervisor creates a watchdog for a society fork directory.
// Places compiled binaries outside forkDir so git add/reset can never touch binaries or live DBs.
func NewSupervisor(forkDir, dbPath, listenAddr, baseURL, genesisToken string) (*Supervisor, error) {
	absFork, err := filepath.Abs(forkDir)
	if err != nil {
		return nil, fmt.Errorf("resolve forkDir: %w", err)
	}
	absDB, err := filepath.Abs(dbPath)
	if err != nil {
		return nil, fmt.Errorf("resolve dbPath: %w", err)
	}
	// Refuse to put live SQLite database inside mutable Git fork (git reset --hard would destroy data!).
	rel, err := filepath.Rel(absFork, absDB)
	if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return nil, fmt.Errorf("dbPath %q must reside outside mutable forkDir %q", absDB, absFork)
	}

	binDir := filepath.Join(filepath.Dir(absFork), "bin")
	return &Supervisor{
		forkDir:       absFork,
		dbPath:        absDB,
		listenAddr:    listenAddr,
		baseURL:       strings.TrimRight(baseURL, "/"),
		genesisToken:  genesisToken,
		binPath:       filepath.Join(binDir, "society"),
		candidatePath: filepath.Join(binDir, "society.candidate"),
		logBuf:        newRingBuffer(64 << 10),
		httpClient:    &http.Client{Timeout: 3 * time.Second},
	}, nil
}

// InitFork atomically initializes an independent mutable Git repo for a society from templateDir.
// Uses a staging directory + atomic rename so interrupted boots never leave a broken .git dir.
func InitFork(templateDir, forkDir string) (string, error) {
	if head, err := HeadCommit(forkDir); err == nil && head != "" {
		return head, nil
	}

	absFork, err := filepath.Abs(forkDir)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(absFork), 0o755); err != nil {
		return "", err
	}
	// Clean any partial non-committed leftover at target before atomic staging.
	_ = os.RemoveAll(absFork)

	stageDir, err := os.MkdirTemp(filepath.Dir(absFork), ".society-init-*")
	if err != nil {
		return "", err
	}
	cleanupStage := true
	defer func() {
		if cleanupStage {
			_ = os.RemoveAll(stageDir)
		}
	}()

	if err := copyDir(templateDir, stageDir); err != nil {
		return "", fmt.Errorf("copy society template: %w", err)
	}
	// If cloning a core-backed thin society fork (`society-fork-template`), resolve the local
	// `replace github.com/self-governing-society/society => ../society` directive to the exact core module path
	// so both `data/<soc>/repo` and temporary contractor worktrees always import the shared core!
	if absTpl, aerr := filepath.Abs(templateDir); aerr == nil {
		goModPath := filepath.Join(stageDir, "go.mod")
		if rawMod, rerr := os.ReadFile(goModPath); rerr == nil && strings.Contains(string(rawMod), "replace github.com/self-governing-society/society => ../society") {
			coreDir := filepath.Join(filepath.Dir(absTpl), "society")
			updatedMod := strings.ReplaceAll(string(rawMod), "replace github.com/self-governing-society/society => ../society", "replace github.com/self-governing-society/society => "+coreDir)
			_ = os.WriteFile(goModPath, []byte(updatedMod), 0o644)
		}
	}
	// Seed strict .gitignore inside the fork so binaries/DBs can never be committed by contractors.
	forkIgnore := "/bin/\n*.db\n*.db-wal\n*.db-shm\n*.test\n*.candidate\n"
	if err := os.WriteFile(filepath.Join(stageDir, ".gitignore"), []byte(forkIgnore), 0o644); err != nil {
		return "", err
	}

	cmds := [][]string{
		{"init", "-b", "main"},
		{"config", "user.name", "Society Genesis"},
		{"config", "user.email", "genesis@society.local"},
		{"add", "-A"},
		{"commit", "-m", "Genesis commit: Founding Constitution"},
	}
	for _, args := range cmds {
		if out, err := runGit(context.Background(), stageDir, args...); err != nil {
			return "", fmt.Errorf("git %v failed: %w\n%s", args, err, out)
		}
	}

	if err := os.Rename(stageDir, absFork); err != nil {
		return "", fmt.Errorf("atomic finalize fork: %w", err)
	}
	cleanupStage = false
	return HeadCommit(absFork)
}

// HeadCommit returns the current Git HEAD hash of repoDir.
func HeadCommit(repoDir string) (string, error) {
	out, err := runGit(context.Background(), repoDir, "rev-parse", "HEAD")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(out), nil
}

// SetInitialSeed configures automatic founder seeding on first boot (no-op when citizens already exist).
func (s *Supervisor) SetInitialSeed(citizens int, seed uint64, defaultModel string) {
	s.procMu.Lock()
	defer s.procMu.Unlock()
	s.initialCitizens = citizens
	s.initialSeed = seed
	s.defaultModel = defaultModel
}

// CapturedLogs returns the recent stdout/stderr ring buffer from the society process.
func (s *Supervisor) CapturedLogs() string {
	return s.logBuf.String()
}

// LastGoodCommit returns the last verified healthy commit hash.
func (s *Supervisor) LastGoodCommit() string {
	s.procMu.Lock()
	defer s.procMu.Unlock()
	return s.lastGoodCommit
}

// IsRunning reports whether the supervised society child process is currently alive.
func (s *Supervisor) IsRunning() bool {
	s.procMu.Lock()
	defer s.procMu.Unlock()
	return s.cmd != nil
}

// sanitizedBuildEnv constructs an allowlisted env for `go test` / `go build` that strictly strips
// FIREWORKS_API_KEY, BRAVE_API_KEY, and GENESIS_TOKEN so mutable citizen/contractor code
// cannot exfiltrate API keys or forge God decrees during tests.
func sanitizedBuildEnv() []string {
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

// BuildAndTest runs `go test -timeout 30s ./...` and compiles the society binary to outBin
// in an isolated process group with secret-stripped env so infinite-loop tests cannot hang genesisd.
func (s *Supervisor) BuildAndTest(ctx context.Context, outBin string) (string, error) {
	env := sanitizedBuildEnv()

	testCmd := exec.CommandContext(ctx, "go", "test", "-timeout", "30s", "./...")
	testCmd.Dir = s.forkDir
	testCmd.Env = env
	testCmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	testCmd.Cancel = func() error {
		if testCmd.Process != nil {
			return syscall.Kill(-testCmd.Process.Pid, syscall.SIGKILL)
		}
		return nil
	}
	testCmd.WaitDelay = 3 * time.Second
	testOut, err := testCmd.CombinedOutput()
	if err != nil {
		return string(testOut), fmt.Errorf("go test failed: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outBin), 0o755); err != nil {
		return string(testOut), err
	}
	buildCmd := exec.CommandContext(ctx, "go", "build", "-o", outBin, "./cmd/society")
	buildCmd.Dir = s.forkDir
	buildCmd.Env = env
	buildCmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	buildCmd.Cancel = func() error {
		if buildCmd.Process != nil {
			return syscall.Kill(-buildCmd.Process.Pid, syscall.SIGKILL)
		}
		return nil
	}
	buildCmd.WaitDelay = 3 * time.Second
	buildOut, err := buildCmd.CombinedOutput()
	combined := string(testOut) + "\n" + string(buildOut)
	if err != nil {
		return combined, fmt.Errorf("go build failed: %w", err)
	}
	return combined, nil
}

// Start compiles (if needed), launches society in its own process group with a reaper goroutine,
// and waits for /healthz while watching for early child exit.
func (s *Supervisor) Start(ctx context.Context) error {
	s.lifeMu.Lock()
	defer s.lifeMu.Unlock()

	if s.IsRunning() {
		return nil
	}

	head, err := HeadCommit(s.forkDir)
	if err != nil {
		return err
	}
	if needsRebuild(s.binPath, s.forkDir) {
		if out, err := s.BuildAndTest(ctx, s.candidatePath); err != nil {
			return fmt.Errorf("initial build failed: %w\n%s", err, out)
		}
		if err := os.Rename(s.candidatePath, s.binPath); err != nil {
			return err
		}
	}

	exitCh, err := s.launchProcess()
	if err != nil {
		return err
	}
	s.procMu.Lock()
	seedCount := s.initialCitizens
	s.procMu.Unlock()
	startTimeout := 15 * time.Second
	if seedCount > 100 {
		startTimeout = 60 * time.Second
	}
	if err := s.waitHealthyOrExit(ctx, exitCh, startTimeout); err != nil {
		_ = s.stopUnlocked()
		return fmt.Errorf("society failed initial health check: %w\nlogs:\n%s", err, s.logBuf.String())
	}

	s.procMu.Lock()
	s.lastGoodCommit = head
	s.initialCitizens = 0 // Seed completed; clear so subsequent restarts never re-pass seed flags
	s.procMu.Unlock()
	return nil
}

// Stop terminates the supervised society process group cleanly and awaits its reaper.
func (s *Supervisor) Stop() error {
	s.lifeMu.Lock()
	defer s.lifeMu.Unlock()
	return s.stopUnlocked()
}

func (s *Supervisor) stopUnlocked() error {
	s.procMu.Lock()
	cmd := s.cmd
	exitCh := s.exitCh
	s.procMu.Unlock()

	if cmd == nil || cmd.Process == nil {
		return nil
	}
	pgid := cmd.Process.Pid
	_ = syscall.Kill(-pgid, syscall.SIGTERM)

	select {
	case <-exitCh:
	case <-time.After(4 * time.Second):
		_ = syscall.Kill(-pgid, syscall.SIGKILL)
		select {
		case <-exitCh:
		case <-time.After(2 * time.Second):
		}
	}
	return nil
}

// DeployCurrentHead builds a staging candidate binary first (leaving the healthy server running
// if tests/build fail!), swaps the binary, restarts, and verifies /healthz.
// On ANY failure, uses a detached rollback context to reset --hard + git clean -fd back to
// lastGoodCommit, ensures the healthy server is running, and returns a structured CrashReport.
func (s *Supervisor) DeployCurrentHead(ctx context.Context) (*CrashReport, error) {
	s.lifeMu.Lock()
	defer s.lifeMu.Unlock()

	failedHead, err := HeadCommit(s.forkDir)
	if err != nil {
		return nil, err
	}
	s.procMu.Lock()
	prevGood := s.lastGoodCommit
	s.procMu.Unlock()
	if prevGood == "" {
		if parent, perr := runGit(ctx, s.forkDir, "rev-parse", "HEAD~1"); perr == nil {
			prevGood = strings.TrimSpace(parent)
		}
	}

	rollback := func(phase, msg, logs string, liveKilled bool) (*CrashReport, error) {
		report := &CrashReport{
			FailedCommit:   failedHead,
			RolledBackTo:   prevGood,
			Phase:          phase,
			ErrorMessage:   msg,
			CapturedOutput: truncateStr(logs, 8192),
			OccurredAt:     time.Now().UTC(),
		}

		// Detached rollback context so an expired caller ctx NEVER aborts recovery!
		rbCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 90*time.Second)
		defer cancel()

		_ = os.Remove(s.candidatePath)
		if liveKilled {
			_ = s.stopUnlocked()
		}

		if prevGood != "" && prevGood != failedHead {
			if out, rerr := runGit(rbCtx, s.forkDir, "reset", "--hard", prevGood); rerr != nil {
				return report, fmt.Errorf("rollback reset to %s failed: %w (%s)", prevGood, rerr, out)
			}
			if out, cerr := runGit(rbCtx, s.forkDir, "clean", "-fd"); cerr != nil {
				return report, fmt.Errorf("rollback clean failed: %w (%s)", cerr, out)
			}
		}

		// Only rebuild/restart if we actually stopped the live process (or it died).
		if liveKilled || !s.IsRunning() {
			if _, berr := s.BuildAndTest(rbCtx, s.candidatePath); berr != nil {
				return report, fmt.Errorf("rollback rebuild failed: %w", berr)
			}
			if rerr := os.Rename(s.candidatePath, s.binPath); rerr != nil {
				return report, fmt.Errorf("rollback rename failed: %w", rerr)
			}
			exitCh, lerr := s.launchProcess()
			if lerr != nil {
				return report, fmt.Errorf("rollback launch failed: %w", lerr)
			}
			if herr := s.waitHealthyOrExit(rbCtx, exitCh, 15*time.Second); herr != nil {
				_ = s.stopUnlocked()
				return report, fmt.Errorf("rollback healthz failed: %w", herr)
			}
		}
		return report, nil
	}

	// Stage 1: Test & compile candidate binary BEFORE disturbing the live running server!
	out, err := s.BuildAndTest(ctx, s.candidatePath)
	if err != nil {
		phase := "build"
		if strings.Contains(err.Error(), "go test") {
			phase = "test"
		}
		return rollback(phase, err.Error(), out, false)
	}

	// Stage 2: Stop old process, swap binary, launch candidate, verify /healthz.
	if err := s.stopUnlocked(); err != nil {
		return nil, err
	}
	if err := os.Rename(s.candidatePath, s.binPath); err != nil {
		return rollback("build", err.Error(), "", true)
	}
	exitCh, err := s.launchProcess()
	if err != nil {
		return rollback("healthz", err.Error(), s.logBuf.String(), true)
	}
	if err := s.waitHealthyOrExit(ctx, exitCh, 12*time.Second); err != nil {
		return rollback("healthz", err.Error(), s.logBuf.String(), true)
	}

	s.procMu.Lock()
	s.lastGoodCommit = failedHead
	s.procMu.Unlock()
	return nil, nil
}

// HealthCheck performs a single /healthz probe against society and drains the body for keep-alive reuse.
func (s *Supervisor) HealthCheck(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.baseURL+"/healthz", nil)
	if err != nil {
		return err
	}
	resp, err := s.httpClient.Do(req)
	if err != nil {
		return err
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("healthz status %d", resp.StatusCode)
	}
	return nil
}

func (s *Supervisor) waitHealthyOrExit(ctx context.Context, exitCh <-chan error, timeout time.Duration) error {
	deadline := time.NewTimer(timeout)
	defer deadline.Stop()
	ticker := time.NewTicker(150 * time.Millisecond)
	defer ticker.Stop()

	var lastErr error
	for {
		select {
		case exitErr := <-exitCh:
			return fmt.Errorf("society process exited prematurely: %v", exitErr)
		case <-ctx.Done():
			return ctx.Err()
		case <-deadline.C:
			return fmt.Errorf("timed out waiting for healthz: %w", lastErr)
		case <-ticker.C:
			if err := s.HealthCheck(ctx); err == nil {
				return nil
			} else {
				lastErr = err
			}
		}
	}
}

// SetPool configures the society gene pool ("philosophers", "mixed", "adversarial", or "everyday") and display name passed on first seed.
func (s *Supervisor) SetPool(pool, societyName string) {
	s.pool = pool
	s.societyName = societyName
}

func (s *Supervisor) launchProcess() (chan error, error) {
	s.procMu.Lock()
	defer s.procMu.Unlock()

	if s.cmd != nil {
		return nil, fmt.Errorf("society process already running")
	}

	s.logBuf.Reset()
	// Pass GENESIS_TOKEN via stripped env (never via CLI argv /proc/cmdline, never passing API keys).
	env := append(sanitizedBuildEnv(), "GENESIS_TOKEN="+s.genesisToken)
	args := []string{
		"--addr", s.listenAddr,
		"--db", s.dbPath,
	}
	if s.initialCitizens > 0 {
		args = append(args, "--seed-citizens", fmt.Sprintf("%d", s.initialCitizens))
		if s.initialSeed > 0 {
			args = append(args, "--seed", fmt.Sprintf("%d", s.initialSeed))
		}
		if s.defaultModel != "" {
			args = append(args, "--default-model", s.defaultModel)
		}
		if s.pool != "" {
			args = append(args, "--pool", s.pool)
		}
		if s.societyName != "" {
			args = append(args, "--society-name", s.societyName)
		}
	}
	cmd := exec.Command(s.binPath, args...)
	cmd.Dir = s.forkDir
	cmd.Env = env
	cmd.Stdout = s.logBuf
	cmd.Stderr = s.logBuf
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Pdeathsig: syscall.SIGTERM}
	cmd.WaitDelay = 3 * time.Second

	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start society binary: %w", err)
	}
	exitCh := make(chan error, 1)
	s.cmd = cmd
	s.exitCh = exitCh

	// Dedicated reaper goroutine prevents zombies and clears s.cmd immediately on crash/exit.
	go func(c *exec.Cmd, ch chan error) {
		err := c.Wait()
		s.procMu.Lock()
		if s.cmd == c {
			s.cmd = nil
			s.exitCh = nil
		}
		s.procMu.Unlock()
		ch <- err
		close(ch)
	}(cmd, exitCh)

	return exitCh, nil
}

func runGit(ctx context.Context, dir string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	cmd.Env = sanitizedBuildEnv()
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func copyDir(src, dst string) error {
	return filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		if rel == ".git" || strings.HasPrefix(rel, ".git"+string(os.PathSeparator)) || rel == "bin" {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			return nil // Skip symlinks safely when copying template
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		in, err := os.Open(path)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, info.Mode().Perm())
		if err != nil {
			return err
		}
		if _, err := io.Copy(out, in); err != nil {
			_ = out.Close()
			return err
		}
		return out.Close()
	})
}

func truncateStr(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[len(s)-max:]
}

// needsRebuild returns true if binPath is missing or if any Go source or go.mod
// in forkDir (or its local `replace` core module directory) is newer than binPath.
// This ensures upgrades to the shared core module automatically roll out to every
// society binary on its next start.
func needsRebuild(binPath, forkDir string) bool {
	binInfo, err := os.Stat(binPath)
	if err != nil {
		return true
	}
	binMod := binInfo.ModTime()

	dirs := []string{forkDir}
	if modBytes, err := os.ReadFile(filepath.Join(forkDir, "go.mod")); err == nil {
		for _, line := range strings.Split(string(modBytes), "\n") {
			trimmed := strings.TrimSpace(line)
			if !strings.HasPrefix(trimmed, "replace ") || !strings.Contains(trimmed, "=>") {
				continue
			}
			parts := strings.SplitN(trimmed, "=>", 2)
			if len(parts) != 2 {
				continue
			}
			target := strings.TrimSpace(parts[1])
			if fields := strings.Fields(target); len(fields) > 0 {
				target = fields[0]
			}
			if target == "" {
				continue
			}
			if !filepath.IsAbs(target) {
				target = filepath.Join(forkDir, target)
			}
			if st, serr := os.Stat(target); serr == nil && st.IsDir() {
				dirs = append(dirs, target)
			}
		}
	}

	newer := false
	for _, dir := range dirs {
		_ = filepath.WalkDir(dir, func(path string, d os.DirEntry, werr error) error {
			if werr != nil || newer {
				return nil
			}
			if d.IsDir() {
				name := d.Name()
				if name == ".git" || name == "bin" || name == "data" || name == "node_modules" {
					return filepath.SkipDir
				}
				return nil
			}
			name := d.Name()
			if !strings.HasSuffix(name, ".go") && name != "go.mod" && name != "go.sum" {
				return nil
			}
			if info, ierr := d.Info(); ierr == nil && info.ModTime().After(binMod) {
				newer = true
				return filepath.SkipAll
			}
			return nil
		})
		if newer {
			return true
		}
	}
	return false
}

type ringBuffer struct {
	mu  sync.Mutex
	max int
	buf bytes.Buffer
}

func newRingBuffer(max int) *ringBuffer {
	return &ringBuffer{max: max}
}

func (r *ringBuffer) Write(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.buf.Write(p)
	if r.buf.Len() > r.max {
		excess := r.buf.Len() - r.max
		r.buf.Next(excess)
	}
	return len(p), nil
}

func (r *ringBuffer) String() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.buf.String()
}

func (r *ringBuffer) Reset() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.buf.Reset()
}
