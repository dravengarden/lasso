package worktree

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func commitFile(t *testing.T, dir, name, content, message string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", name)
	runGit(t, dir, "-c", "user.name=Lasso Test", "-c", "user.email=test@example.invalid",
		"commit", "-m", message)
}

// ageTree moves every timestamp GC treats as activity into the past.
func ageTree(t *testing.T, path string, age time.Duration) {
	t.Helper()
	old := time.Now().Add(-age)
	gitDir, err := exec.Command("git", "-C", path, "rev-parse", "--absolute-git-dir").Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, root := range []string{path, string(gitDir[:len(gitDir)-1])} {
		if err := filepath.Walk(root, func(p string, _ os.FileInfo, err error) error {
			if err != nil {
				return err
			}
			return os.Chtimes(p, old, old)
		}); err != nil {
			t.Fatal(err)
		}
	}
}

func TestSquashMergedBranchIsMerged(t *testing.T) {
	ctx := context.Background()
	f := newWorktreeFixture(t)
	path, _, err := Create(ctx, f.repo, f.wtRoot, "alpha", "squashed", CreateOptions{From: "origin/main"})
	if err != nil {
		t.Fatal(err)
	}
	commitFile(t, path, "a.txt", "one\n", "first")
	commitFile(t, path, "b.txt", "two\n", "second")
	if isMerged(ctx, f.repo, "codex/squashed", "", "main") {
		t.Fatal("unmerged branch reported merged")
	}
	// Upstream lands the same change as one squashed commit.
	commitFile(t, f.writer, "a.txt", "one\n", "squash part")
	commitFile(t, f.writer, "b.txt", "two\n", "squash")
	runGit(t, f.writer, "push", "origin", "main")
	runGit(t, f.repo, "fetch", "origin")
	if !isMerged(ctx, f.repo, "codex/squashed", "", "main") {
		t.Fatal("squash-merged branch reported unmerged")
	}
	// A branch with a change upstream lacks stays unmerged.
	commitFile(t, path, "c.txt", "three\n", "third")
	if isMerged(ctx, f.repo, "codex/squashed", "", "main") {
		t.Fatal("branch with an unlanded change reported merged")
	}
}

func TestPruneRegenerableAcceptsOnlyCacheDirectories(t *testing.T) {
	ctx := context.Background()
	f := newWorktreeFixture(t)
	if err := os.WriteFile(filepath.Join(f.repo, ".git", "info", "exclude"),
		[]byte("node_modules/\ntarget/\nprivate-data\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	caches, _, err := Create(ctx, f.repo, f.wtRoot, "alpha", "caches", CreateOptions{From: "origin/main"})
	if err != nil {
		t.Fatal(err)
	}
	mixed, _, err := Create(ctx, f.repo, f.wtRoot, "alpha", "mixed", CreateOptions{From: "origin/main"})
	if err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{caches, mixed} {
		for _, sub := range []string{"web/node_modules/pkg", "target/debug"} {
			if err := os.MkdirAll(filepath.Join(dir, sub), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, sub, "f"), []byte("x"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := os.WriteFile(filepath.Join(mixed, "private-data"), []byte("irreplaceable"), 0o600); err != nil {
		t.Fatal(err)
	}
	plain, err := PlanGC(ctx, f.wtRoot, f.repos(), "", GCOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if got := gotByEntry(plain, "alpha/caches"); got != "skip: ignored content" {
		t.Fatalf("default caches = %q", got)
	}
	done, err := RunGC(ctx, f.wtRoot, f.repos(), "", GCOptions{PruneRegenerable: true})
	if err != nil {
		t.Fatal(err)
	}
	if got := gotByEntry(done, "alpha/caches"); got != "remove" {
		t.Fatalf("regenerable caches = %q", got)
	}
	if got := gotByEntry(done, "alpha/mixed"); got != "skip: ignored content" {
		t.Fatalf("mixed ignored content = %q", got)
	}
	if _, err := os.Stat(caches); !os.IsNotExist(err) {
		t.Fatal("cache-only worktree still present")
	}
	if _, err := os.Stat(filepath.Join(mixed, "private-data")); err != nil {
		t.Fatal("worktree with private ignored data was removed")
	}
}

func TestIdleAgeCountsFileAndGitActivity(t *testing.T) {
	ctx := context.Background()
	f := newWorktreeFixture(t)
	path, _, err := Create(ctx, f.repo, f.wtRoot, "alpha", "idle", CreateOptions{From: "origin/main"})
	if err != nil {
		t.Fatal(err)
	}
	ageTree(t, path, 10*24*time.Hour)
	if days := ageDays(path); days < 9 {
		t.Fatalf("aged worktree idle days = %d", days)
	}
	// Editing a tracked file deep in the tree is activity even though the
	// worktree root's own mtime does not move.
	now := time.Now()
	if err := os.Chtimes(filepath.Join(path, "README.md"), now, now); err != nil {
		t.Fatal(err)
	}
	if days := ageDays(path); days != 0 {
		t.Fatalf("recent edit idle days = %d", days)
	}
	actions, err := PlanGC(ctx, f.wtRoot, f.repos(), "", GCOptions{MinAge: 7 * 24 * time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	if got := gotByEntry(actions, "alpha/idle"); got != "skip: too young" {
		t.Fatalf("recently edited worktree = %q", got)
	}
}

func TestGCSkipsWorktreeInUse(t *testing.T) {
	if _, err := os.Stat("/proc/self/cwd"); err != nil {
		t.Skip("no /proc")
	}
	ctx := context.Background()
	f := newWorktreeFixture(t)
	path, _, err := Create(ctx, f.repo, f.wtRoot, "alpha", "busy", CreateOptions{From: "origin/main"})
	if err != nil {
		t.Fatal(err)
	}
	holder := exec.Command("sleep", "30")
	holder.Dir = path
	if err := holder.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = holder.Process.Kill(); _ = holder.Wait() }()
	done, err := RunGC(ctx, f.wtRoot, f.repos(), "", GCOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if got := gotByEntry(done, "alpha/busy"); got != "skip: in use" {
		t.Fatalf("busy worktree = %q", got)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal("busy worktree was removed")
	}
}

func TestNixOutLinksAndSiteBuildsAreRegenerable(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "site-dist", "a"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/nix/store/0000000000000000000000000000000a-x", filepath.Join(root, "result-web")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/elsewhere", filepath.Join(root, "result")); err != nil {
		t.Fatal(err)
	}
	if !onlyRegenerable(root, []string{"site-dist/", "result-web"}) {
		t.Fatal("site build and nix out-link should be regenerable")
	}
	if onlyRegenerable(root, []string{"result"}) {
		t.Fatal("a result link outside /nix/store is user content")
	}
	if onlyRegenerable(root, []string{"dist/"}) {
		t.Fatal("dist can hold evidence and must stay protected")
	}
}

func TestDetachedWorktreeIsJudgedByHead(t *testing.T) {
	ctx := context.Background()
	f := newWorktreeFixture(t)
	contained := filepath.Join(f.wtRoot, "alpha", "detached")
	runGit(t, f.repo, "worktree", "add", "--detach", contained, "origin/main")
	ahead := filepath.Join(f.wtRoot, "alpha", "detached-ahead")
	runGit(t, f.repo, "worktree", "add", "--detach", ahead, "origin/main")
	commitFile(t, ahead, "new.txt", "unlanded\n", "unlanded")
	done, err := RunGC(ctx, f.wtRoot, f.repos(), "", GCOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if got := gotByEntry(done, "alpha/detached"); got != "remove" {
		t.Fatalf("detached contained worktree = %q", got)
	}
	if got := gotByEntry(done, "alpha/detached-ahead"); got != "skip: unmerged" {
		t.Fatalf("detached worktree with an unlanded commit = %q", got)
	}
	if _, err := os.Stat(ahead); err != nil {
		t.Fatal("detached worktree with an unlanded commit was removed")
	}
}

func TestRegenerableAncestorCoversListedFiles(t *testing.T) {
	root := t.TempDir()
	// Git lists a partly tracked cache's files one by one.
	if !onlyRegenerable(root, []string{".rumdl_cache/CACHEDIR.TAG", ".rumdl_cache/0.1.94/"}) {
		t.Fatal("files inside a regenerable cache should be regenerable")
	}
	if onlyRegenerable(root, []string{"notes/CACHEDIR.TAG"}) {
		t.Fatal("a file outside any cache directory is user content")
	}
}

func TestDeclaredPathsAreExactAndAlwaysCarryTheirAge(t *testing.T) {
	root := t.TempDir()
	for _, dir := range []string{"apps/web/dist/assets", "src/build", "keep", "dist/target"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "src/build/runbook.md"), []byte("hand written"), 0o600); err != nil {
		t.Fatal(err)
	}
	declared := []string{"apps/web/dist", "build", "dist"}
	if ok, uses := classifyIgnored(root, []string{"apps/web/dist/", "target/"}, true, declared); !ok || !uses {
		t.Fatalf("declared path = ok %v uses %v", ok, uses)
	}
	if ok, uses := classifyIgnored(root, []string{"target/"}, true, declared); !ok || uses {
		t.Fatalf("regenerable only = ok %v uses %v", ok, uses)
	}
	// A declared name at another depth is not the declared path.
	if ok, _ := classifyIgnored(root, []string{"src/build/"}, true, declared); ok {
		t.Fatal("src/build must not match the declared top-level build")
	}
	if ok, _ := classifyIgnored(root, []string{"src/build/handoff.local"}, true, declared); ok {
		t.Fatal("a file below src/build must not match the declared top-level build")
	}
	// A regenerable match inside a declared path still needs the longer age.
	if ok, uses := classifyIgnored(root, []string{"dist/target/"}, true, declared); !ok || !uses {
		t.Fatalf("regenerable inside declared = ok %v uses %v", ok, uses)
	}
	// An untracked parent holding a declared path is walked, and counts.
	if ok, uses := classifyIgnored(root, []string{"apps/"}, true, declared); !ok || !uses {
		t.Fatalf("parent of declared = ok %v uses %v", ok, uses)
	}
	if err := os.WriteFile(filepath.Join(root, "keep", "f"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if ok, _ := classifyIgnored(root, []string{"keep/"}, true, declared); ok {
		t.Fatal("an untracked directory with real files must preserve the tree")
	}
	if ok, _ := classifyIgnored(root, []string{"apps/web/dist/", "private-data"}, true, declared); ok {
		t.Fatal("undeclared ignored files must still preserve the tree")
	}
	// A file or symlink named like a declared or cached directory is not one.
	if err := os.WriteFile(filepath.Join(root, "dist-file"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if ok, _ := classifyIgnored(root, []string{"dist"}, true, declared); ok {
		t.Fatal("an ignored file named dist must not match the declared directory")
	}
	if ok, _ := classifyIgnored(root, []string{"target"}, true, declared); ok {
		t.Fatal("an ignored file or symlink named target is not a cache directory")
	}
	// A wrapper holding only caches does not impose the declared age.
	if err := os.MkdirAll(filepath.Join(root, "apps/node_modules/pkg"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(root, "apps/web")); err != nil {
		t.Fatal(err)
	}
	if ok, uses := classifyIgnored(root, []string{"apps/"}, true, declared); !ok || uses {
		t.Fatalf("cache-only wrapper = ok %v uses %v", ok, uses)
	}
	// Leading spaces are significant: " build/" is not "build/".
	if ok, _ := classifyIgnored(root, []string{" build/"}, true, declared); ok {
		t.Fatal("a path with a leading space must not match a declared path")
	}
	// Declarations alone do not enable the regenerable Nix out-link exception.
	if err := os.Symlink("/nix/store/0000000000000000000000000000000a-x", filepath.Join(root, "result")); err != nil {
		t.Fatal(err)
	}
	if ok, _ := classifyIgnored(root, []string{"result"}, false, declared); ok {
		t.Fatal("a Nix out-link needs --prune-regenerable")
	}
	// Symlinks inside a walked directory count as content, never followed.
	if err := os.MkdirAll(filepath.Join(root, "linkdir"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "apps"), filepath.Join(root, "linkdir", "apps")); err != nil {
		t.Fatal(err)
	}
	if ok, _ := classifyIgnored(root, []string{"linkdir/"}, true, declared); ok {
		t.Fatal("a symlink inside a walked directory must preserve the tree")
	}
}

// settledAge ages a tree and then its refreshed index: Git rewrites the
// index once it sees the changed file times, which would otherwise read as
// fresh activity.
func settledAge(t *testing.T, path string, age time.Duration) {
	t.Helper()
	ageTree(t, path, age)
	if err := exec.Command("git", "-C", path, "status", "--porcelain").Run(); err != nil {
		t.Fatal(err)
	}
	ageTree(t, path, age)
	if err := exec.Command("git", "-C", path, "status", "--porcelain").Run(); err != nil {
		t.Fatal(err)
	}
	gitDir, err := exec.Command("git", "-C", path, "rev-parse", "--absolute-git-dir").Output()
	if err != nil {
		t.Fatal(err)
	}
	// Newer than every file, or Git treats entries as racily clean and
	// rewrites the index again on the next status.
	stamp := time.Now().Add(-age + time.Minute)
	if err := os.Chtimes(filepath.Join(string(gitDir[:len(gitDir)-1]), "index"), stamp, stamp); err != nil {
		t.Fatal(err)
	}
}

func TestDeclaredIgnoredContentThroughGC(t *testing.T) {
	ctx := context.Background()
	f := newWorktreeFixture(t)
	if err := os.WriteFile(filepath.Join(f.repo, ".git", "info", "exclude"),
		[]byte("dist/\nbuild/\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mk := func(name string, dirs ...string) string {
		path, _, err := Create(ctx, f.repo, f.wtRoot, "alpha", name, CreateOptions{From: "origin/main"})
		if err != nil {
			t.Fatal(err)
		}
		for _, dir := range dirs {
			if err := os.MkdirAll(filepath.Join(path, dir), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(path, dir, "out"), []byte("x"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		return path
	}
	week := 7 * 24 * time.Hour
	opts := GCOptions{MinAge: week, PruneRegenerable: true, PruneIgnored: []string{"dist"}, PruneIgnoredMinAge: 2 * week}
	young := mk("young", "dist")
	old := mk("old", "dist")
	nested := mk("nested", "src/build")
	late := mk("late")
	settledAge(t, young, 10*24*time.Hour)
	settledAge(t, old, 20*24*time.Hour)
	settledAge(t, nested, 20*24*time.Hour)
	settledAge(t, late, 20*24*time.Hour)

	plan, err := PlanGC(ctx, f.wtRoot, f.repos(), "", opts)
	if err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]string{
		"alpha/young":  "skip: declared ignored content too young",
		"alpha/old":    "remove",
		"alpha/nested": "skip: ignored content",
		"alpha/late":   "remove",
	} {
		if got := gotByEntry(plan, key); got != want {
			t.Fatalf("plan %s = %q, want %q", key, got, want)
		}
	}
	// Declared content created after RunGC's own plan refreshes the idle
	// time that the pre-removal recheck samples after listing.
	gcBeforeRecheck = func(e Entry) {
		if e.Path == late {
			if err := os.MkdirAll(filepath.Join(late, "dist"), 0o755); err != nil {
				t.Error(err)
			}
		}
	}
	t.Cleanup(func() { gcBeforeRecheck = nil })
	done, err := RunGC(ctx, f.wtRoot, f.repos(), "", opts)
	if err != nil {
		t.Fatal(err)
	}
	if got := gotByEntry(done, "alpha/old"); got != "remove" {
		t.Fatalf("run old = %q", got)
	}
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatal("aged declared tree was not removed")
	}
	if got := gotByEntry(done, "alpha/late"); got != "skip: declared ignored content too young" {
		t.Fatalf("late declared content = %q", got)
	}
	if _, err := os.Stat(late); err != nil {
		t.Fatal("tree with declared content created after planning was removed")
	}
	if _, err := os.Stat(filepath.Join(nested, "src/build/out")); err != nil {
		t.Fatal("src/build content must survive")
	}
	if _, err := PlanGC(ctx, f.wtRoot, f.repos(), "", GCOptions{PruneIgnored: []string{"."}}); err == nil {
		t.Fatal("invalid declared path accepted at the GC entry point")
	}
}

func TestDeclaredPathOccupiedByFileOrSpacedNameThroughGC(t *testing.T) {
	ctx := context.Background()
	f := newWorktreeFixture(t)
	if err := os.WriteFile(filepath.Join(f.repo, ".git", "info", "exclude"),
		[]byte("/dist\n/ dist/\n/target\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mk := func(name string, setup func(string)) {
		path, _, err := Create(ctx, f.repo, f.wtRoot, "alpha", name, CreateOptions{From: "origin/main"})
		if err != nil {
			t.Fatal(err)
		}
		setup(path)
		settledAge(t, path, 30*24*time.Hour)
	}
	mk("file", func(path string) {
		if err := os.WriteFile(filepath.Join(path, "dist"), []byte("notes"), 0o600); err != nil {
			t.Fatal(err)
		}
	})
	mk("link", func(path string) {
		if err := os.Symlink("README.md", filepath.Join(path, "target")); err != nil {
			t.Fatal(err)
		}
	})
	mk("spaced", func(path string) {
		if err := os.MkdirAll(filepath.Join(path, " dist"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(path, " dist", "notes"), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	})
	opts := GCOptions{MinAge: time.Hour, PruneRegenerable: true, PruneIgnored: []string{"dist"}, PruneIgnoredMinAge: time.Hour}
	done, err := RunGC(ctx, f.wtRoot, f.repos(), "", opts)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"file", "link", "spaced"} {
		if got := gotByEntry(done, "alpha/"+name); got != "skip: ignored content" {
			t.Fatalf("%s = %q", name, got)
		}
	}
}

func TestValidatePruneIgnored(t *testing.T) {
	if err := ValidatePruneIgnored([]string{"dist", ".lab", "apps/control-worker/build"}); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"", ".", "..", ".git", "a/../b", "/abs", "a/", "./a", "*", "di?t", "a/.git/b", "node_modules/pkg/dist", "target"} {
		if ValidatePruneIgnored([]string{bad}) == nil {
			t.Fatalf("%q accepted", bad)
		}
	}
}
