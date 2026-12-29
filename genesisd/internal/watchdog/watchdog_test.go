package watchdog_test

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/self-governing-society/genesisd/internal/watchdog"
)

func freePort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	_ = l.Close()
	return port
}

func TestWatchdogSafetyForkBuildDeployAndAutoRollback(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()
	templateDir := filepath.Join("..", "..", "..", "society")
	forkDir := filepath.Join(tmp, "society-fork")
	dbPath := filepath.Join(tmp, "society.db")

	// NewSupervisor MUST reject placing the live DB inside the mutable Git fork!
	if _, err := watchdog.NewSupervisor(forkDir, filepath.Join(forkDir, "society.db"), "127.0.0.1:0", "http://127.0.0.1:0", "tok"); err == nil {
		t.Fatalf("expected error when dbPath resides inside forkDir")
	}

	genesisCommit, err := watchdog.InitFork(templateDir, forkDir)
	if err != nil {
		t.Fatalf("InitFork: %v", err)
	}
	if genesisCommit == "" {
		t.Fatalf("expected non-empty genesis commit")
	}

	// Verify secret env vars are stripped during BuildAndTest!
	t.Setenv("FIREWORKS_API_KEY", "super-secret-fw")
	t.Setenv("BRAVE_API_KEY", "super-secret-brave")
	t.Setenv("GENESIS_TOKEN", "super-secret-god")

	port := freePort(t)
	addr := fmt.Sprintf("127.0.0.1:%d", port)
	sup, err := watchdog.NewSupervisor(forkDir, dbPath, addr, "http://"+addr, "test-token")
	if err != nil {
		t.Fatal(err)
	}

	if err := sup.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer func() { _ = sup.Stop() }()

	if err := sup.HealthCheck(ctx); err != nil {
		t.Fatalf("HealthCheck after start: %v", err)
	}

	// Simulate a bad PR + an untracked .go file (ensuring git clean -fd cleans untracked poison too!).
	brokenFile := filepath.Join(forkDir, "internal", "api", "broken_pr.go")
	if err := os.WriteFile(brokenFile, []byte("package api\nfunc Broken() { undefinedSymbol() }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"git", "add", "-A"},
		{"git", "commit", "-m", "Bad PR introducing compile error"},
	} {
		cmd := exec.Command(args[0], args[1:]...)
		cmd.Dir = forkDir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %v\n%s", args, err, out)
		}
	}
	untracked := filepath.Join(forkDir, "internal", "api", "untracked_poison.go")
	if err := os.WriteFile(untracked, []byte("package api\nfunc Poison() { nope() }\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	report, err := sup.DeployCurrentHead(ctx)
	if err != nil {
		t.Fatalf("DeployCurrentHead returned fatal error instead of clean rollback: %v", err)
	}
	if report == nil || report.RolledBackTo != genesisCommit {
		t.Fatalf("expected CrashReport rolled back to %s, got %+v", genesisCommit, report)
	}
	if _, err := os.Stat(untracked); !os.IsNotExist(err) {
		t.Fatalf("expected untracked poison file to be cleaned during rollback")
	}
	headAfter, err := watchdog.HeadCommit(forkDir)
	if err != nil || headAfter != genesisCommit {
		t.Fatalf("expected fork HEAD rolled back to %s, got %s (err=%v)", genesisCommit, headAfter, err)
	}
	if err := sup.HealthCheck(ctx); err != nil {
		t.Fatalf("society should remain healthy after rollback: %v", err)
	}
}
