package gitguard

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func runGit(t *testing.T, dir string, env []string, args ...string) (string, error) {
	t.Helper()
	cmd := exec.CommandContext(context.Background(), "git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), env...)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func initTestRepo(t *testing.T) (repo string, remote string) {
	t.Helper()
	base := t.TempDir()
	remote = filepath.Join(base, "remote.git")
	repo = filepath.Join(base, "stable")
	if out, err := runGit(t, base, nil, "init", "--bare", "-b", "main", remote); err != nil {
		t.Fatalf("init bare: %v (%s)", err, out)
	}
	if out, err := runGit(t, base, nil, "clone", remote, repo); err != nil {
		t.Fatalf("clone: %v (%s)", err, out)
	}
	for _, kv := range [][2]string{{"user.email", "test@example.com"}, {"user.name", "Test"}} {
		if out, err := runGit(t, repo, nil, "config", kv[0], kv[1]); err != nil {
			t.Fatalf("config %s: %v (%s)", kv[0], err, out)
		}
	}
	if err := os.WriteFile(filepath.Join(repo, "a.txt"), []byte("one\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := runGit(t, repo, nil, "add", "a.txt"); err != nil {
		t.Fatalf("add: %v (%s)", err, out)
	}
	if out, err := runGit(t, repo, nil, "commit", "-m", "init"); err != nil {
		t.Fatalf("commit: %v (%s)", err, out)
	}
	if out, err := runGit(t, repo, nil, "push", "-u", "origin", "main"); err != nil {
		t.Fatalf("push: %v (%s)", err, out)
	}
	return repo, remote
}

func TestGuardsEndToEnd(t *testing.T) {
	ctx := t.Context()
	repo, _ := initTestRepo(t)

	// Install guards
	st, err := Install(ctx, repo, "main")
	if err != nil {
		t.Fatalf("Install: %v", err)
	}
	if st.State != "installed" {
		t.Fatalf("State = %q, want installed (%+v)", st.State, st)
	}

	// Idempotent re-install
	st2, err := Install(ctx, repo, "main")
	if err != nil {
		t.Fatalf("re-Install: %v", err)
	}
	if st2.State != "unchanged" {
		t.Fatalf("re-Install State = %q, want unchanged", st2.State)
	}

	// 1. Direct commit in stable checkout must be denied
	if err := os.WriteFile(filepath.Join(repo, "a.txt"), []byte("dirty\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := runGit(t, repo, nil, "commit", "-am", "bad stable commit"); err == nil {
		t.Fatalf("expected direct stable commit to fail, got: %s", out)
	} else if !strings.Contains(out, "refusing direct commit in the stable checkout") {
		t.Fatalf("unexpected error for stable commit: %s", out)
	}

	// 2. git stash must be denied
	if out, err := runGit(t, repo, nil, "stash", "push", "-m", "nope"); err == nil {
		t.Fatalf("expected git stash to fail, got: %s", out)
	} else if !strings.Contains(out, "refusing git stash") {
		t.Fatalf("unexpected error for git stash: %s", out)
	}

	// Restore clean stable checkout
	if out, err := runGit(t, repo, nil, "checkout", "--", "a.txt"); err != nil {
		t.Fatalf("checkout restore: %v (%s)", err, out)
	}

	// 3. Linked worktree commit must succeed
	wt := filepath.Join(t.TempDir(), "wt-task")
	if out, err := runGit(t, repo, nil, "worktree", "add", "-b", "task/one", wt, "main"); err != nil {
		t.Fatalf("worktree add: %v (%s)", err, out)
	}
	if err := os.WriteFile(filepath.Join(wt, "b.txt"), []byte("two\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := runGit(t, wt, nil, "add", "b.txt"); err != nil {
		t.Fatalf("wt add: %v (%s)", err, out)
	}
	if out, err := runGit(t, wt, nil, "commit", "-m", "linked worktree commit"); err != nil {
		t.Fatalf("linked worktree commit failed: %v (%s)", err, out)
	}

	// 4. git stash inside linked worktree is ALSO denied (refs/stash is shared)
	if err := os.WriteFile(filepath.Join(wt, "b.txt"), []byte("changed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := runGit(t, wt, nil, "stash"); err == nil {
		t.Fatalf("expected git stash in linked worktree to fail, got: %s", out)
	}
	if out, err := runGit(t, wt, nil, "checkout", "--", "b.txt"); err != nil {
		t.Fatalf("wt checkout restore: %v (%s)", err, out)
	}

	// 5. Fast-forward merge on main succeeds (even in stable checkout without creating a commit)
	if out, err := runGit(t, repo, nil, "merge", "--ff-only", "task/one"); err != nil {
		t.Fatalf("ff-only merge failed: %v (%s)", err, out)
	}
	if out, err := runGit(t, repo, nil, "push", "origin", "main"); err != nil {
		t.Fatalf("ff push failed: %v (%s)", err, out)
	}

	// 6. git pack-refs --all and git gc must NOT be broken by reference-transaction
	if out, err := runGit(t, repo, nil, "pack-refs", "--all"); err != nil {
		t.Fatalf("pack-refs failed under guard: %v (%s)", err, out)
	}
	if out, err := runGit(t, repo, nil, "gc", "--quiet"); err != nil {
		t.Fatalf("git gc failed under guard: %v (%s)", err, out)
	}

	// 7. Non-fast-forward reset on main must be denied
	if out, err := runGit(t, repo, nil, "reset", "--hard", "HEAD~1"); err == nil {
		t.Fatalf("expected non-FF reset on main to fail, got: %s", out)
	} else if !strings.Contains(out, "refusing non-fast-forward update to refs/heads/main") {
		t.Fatalf("unexpected error for reset on main: %s", out)
	}

	// 8. Force-pushing divergent commit to origin/main must be denied by pre-push
	if out, err := runGit(t, wt, nil, "reset", "--hard", "HEAD~1"); err != nil {
		t.Fatalf("reset on feature branch should work: %v (%s)", err, out)
	}
	if err := os.WriteFile(filepath.Join(wt, "c.txt"), []byte("diverge\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := runGit(t, wt, nil, "add", "c.txt"); err != nil {
		t.Fatalf("add c: %v (%s)", err, out)
	}
	if out, err := runGit(t, wt, nil, "commit", "-m", "divergent"); err != nil {
		t.Fatalf("commit c: %v (%s)", err, out)
	}
	if out, err := runGit(t, wt, nil, "push", "--force", "origin", "HEAD:main"); err == nil {
		t.Fatalf("expected force push to main to fail, got: %s", out)
	} else if !strings.Contains(out, "refusing non-fast-forward push to refs/heads/main") {
		t.Fatalf("unexpected error for force push: %s", out)
	}

	// 9. Remove cleans up only Lasso-managed hooks
	rem, err := Remove(ctx, repo)
	if err != nil {
		t.Fatalf("Remove: %v", err)
	}
	if rem.State != "removed" {
		t.Fatalf("Remove state = %q, want removed", rem.State)
	}
}

func TestInstallPreservesCustomHookAndCustomHooksPath(t *testing.T) {
	ctx := t.Context()
	repo, _ := initTestRepo(t)

	// Custom pre-commit must not be overwritten
	customPath := filepath.Join(repo, ".git", "hooks", "pre-commit")
	if err := os.WriteFile(customPath, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	st, err := Install(ctx, repo, "main")
	if err != nil {
		t.Fatalf("Install: %v", err)
	}
	if st.State != "partial" || st.Hooks[hookPreCommit] != "skipped-custom" {
		t.Fatalf("expected partial with skipped-custom pre-commit, got %+v", st)
	}
	data, err := os.ReadFile(customPath)
	if err != nil || strings.Contains(string(data), Marker) {
		t.Fatalf("custom pre-commit was clobbered: %q (err=%v)", string(data), err)
	}

	// Custom core.hooksPath skips installation safely
	if out, err := runGit(t, repo, nil, "config", "core.hooksPath", ".githooks"); err != nil {
		t.Fatalf("config hooksPath: %v (%s)", err, out)
	}
	st2, err := Install(ctx, repo, "main")
	if err != nil {
		t.Fatalf("Install with custom hooksPath: %v", err)
	}
	if st2.State != "skipped" {
		t.Fatalf("State = %q, want skipped", st2.State)
	}
}

func TestGuardsWorkUnderMinimalSystemdPath(t *testing.T) {
	ctx := t.Context()
	repo, _ := initTestRepo(t)
	if _, err := Install(ctx, repo, "main"); err != nil {
		t.Fatalf("Install: %v", err)
	}
	gitBin, err := exec.LookPath("git")
	if err != nil {
		t.Fatalf("LookPath git: %v", err)
	}
	minimalEnv := []string{
		"PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin",
		"HOME=" + t.TempDir(),
	}
	runMinimal := func(args ...string) (string, error) {
		cmd := exec.CommandContext(ctx, gitBin, args...)
		cmd.Dir = repo
		cmd.Env = minimalEnv
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	if out, err := runMinimal("fetch", "--prune", "origin", "main"); err != nil {
		t.Fatalf("git fetch failed under minimal systemd PATH: %v (%s)", err, out)
	}
	if err := os.WriteFile(filepath.Join(repo, "a.txt"), []byte("dirty\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := runMinimal("stash", "push", "-m", "blocked"); err == nil {
		t.Fatalf("expected git stash to be refused under minimal PATH, got: %s", out)
	} else if !strings.Contains(out, "refusing git stash") {
		t.Fatalf("unexpected error under minimal PATH: %s", out)
	}
}
