package cli

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dravengarden/lasso/internal/config"
)

func TestWorktreeRepoForUsesWorkspaceNameAndExternalLasso(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	remote := filepath.Join(t.TempDir(), "columbus.git")
	lassoRemote := filepath.Join(t.TempDir(), "lasso.git")

	initBareWithMain(t, remote)
	initBareWithMain(t, lassoRemote)

	cloneInto(t, remote, root)
	if err := os.WriteFile(filepath.Join(root, "lasso.toml"), []byte("name = \"columbus\"\nruntimes = [\"codex\"]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	lassoDir := filepath.Join(root, "projects", "lasso")
	cloneInto(t, lassoRemote, lassoDir)

	registry := &config.Root{
		Projects: map[string]config.Project{
			"lasso": {
				Kind:          config.KindExternal,
				Repo:          lassoRemote,
				DefaultBranch: "main",
			},
		},
	}

	wsRepo, err := worktreeRepoFor(ctx, registry, root, "columbus")
	if err != nil {
		t.Fatalf("worktreeRepoFor(columbus): %v", err)
	}
	if wsRepo.Project != "columbus" || wsRepo.Repo != root || wsRepo.DefaultBranch != "main" {
		t.Fatalf("columbus repo = %+v", wsRepo)
	}

	lassoRepo, err := worktreeRepoFor(ctx, registry, root, "lasso")
	if err != nil {
		t.Fatalf("worktreeRepoFor(lasso): %v", err)
	}
	if lassoRepo.Project != "lasso" || lassoRepo.Repo != lassoDir || lassoRepo.DefaultBranch != "main" {
		t.Fatalf("external lasso repo = %+v", lassoRepo)
	}

	// Collision between lasso.toml name and project-defs/<name> must fail closed.
	registry.Projects["columbus"] = config.Project{Kind: config.KindSubdir}
	if _, err := worktreeRepoFor(ctx, registry, root, "columbus"); err == nil || !strings.Contains(err.Error(), "collides") {
		t.Fatalf("expected collision error, got %v", err)
	}
	delete(registry.Projects, "columbus")

	// Without origin/HEAD, workspaceDefaultBranch must fail closed (""), never guess "main".
	runGitCmd(t, root, "remote", "set-head", "origin", "-d")
	if branch := workspaceDefaultBranch(ctx, root); branch != "" {
		t.Fatalf("workspaceDefaultBranch without origin/HEAD = %q, want empty", branch)
	}
}

func initBareWithMain(t *testing.T, bare string) {
	t.Helper()
	work := t.TempDir()
	runGitCmd(t, t.TempDir(), "init", "--bare", "--initial-branch=main", bare)
	runGitCmd(t, t.TempDir(), "clone", bare, work)
	if err := os.WriteFile(filepath.Join(work, "README.md"), []byte("ok\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGitCmd(t, work, "add", "README.md")
	runGitCmd(t, work, "-c", "user.name=Test", "-c", "user.email=test@example.invalid", "commit", "-m", "init")
	runGitCmd(t, work, "push", "-u", "origin", "main")
}

func cloneInto(t *testing.T, remote, dst string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		t.Fatal(err)
	}
	runGitCmd(t, filepath.Dir(dst), "clone", remote, dst)
}

func runGitCmd(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}
