// Package gitguard installs deterministic, runtime-agnostic Git hooks into a
// repository's common Git directory. Every runtime (Codex, Claude Code,
// Antigravity, Grok, or a direct shell) passes through Git itself, so these
// guards enforce core workspace safety invariants even when a runtime does not
// execute client-side tool hooks.
package gitguard

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/dravengarden/lasso/internal/gitx"
)

const (
	// Marker identifies hook files owned by Lasso so upgrades are idempotent
	// and operator-written hooks are never overwritten.
	Marker = "# lasso-managed-git-guard"

	hookPreCommit            = "pre-commit"
	hookReferenceTransaction = "reference-transaction"
	hookPrePush              = "pre-push"
)

// Status describes the outcome of installing, inspecting, or removing guards
// for one repository.
type Status struct {
	Repo          string            `json:"repo"`
	CommonGitDir  string            `json:"common_git_dir,omitempty"`
	DefaultBranch string            `json:"default_branch"`
	State         string            `json:"state"` // installed | unchanged | removed | skipped | partial | error
	Detail        string            `json:"detail,omitempty"`
	Hooks         map[string]string `json:"hooks,omitempty"`
}

var managedHooks = []string{
	hookPreCommit,
	hookReferenceTransaction,
	hookPrePush,
}

// Install writes or updates Lasso-managed Git guards in repo's common Git
// directory. Existing non-Lasso hooks and custom core.hooksPath settings are
// preserved and reported rather than overwritten.
func Install(ctx context.Context, repo, defaultBranch string) (Status, error) {
	branch := strings.TrimSpace(defaultBranch)
	if branch == "" {
		branch = resolveDefaultBranch(ctx, repo)
	}
	st := Status{
		Repo:          repo,
		DefaultBranch: branch,
		Hooks:         make(map[string]string, len(managedHooks)),
	}

	commonDir, customHooksPath, err := inspectRepoHooks(ctx, repo)
	if err != nil {
		st.State = "error"
		st.Detail = err.Error()
		return st, err
	}
	st.CommonGitDir = commonDir
	if customHooksPath != "" {
		st.State = "skipped"
		st.Detail = fmt.Sprintf("custom core.hooksPath=%q; leaving hooks unmanaged", customHooksPath)
		return st, nil
	}

	hooksDir := filepath.Join(commonDir, "hooks")
	if err := os.MkdirAll(hooksDir, 0o755); err != nil {
		st.State = "error"
		st.Detail = err.Error()
		return st, fmt.Errorf("create hooks dir %s: %w", hooksDir, err)
	}

	scripts := map[string]string{
		hookPreCommit:            renderPreCommit(),
		hookReferenceTransaction: renderReferenceTransaction(branch),
		hookPrePush:              renderPrePush(branch),
	}

	changed := 0
	skipped := 0
	for _, name := range managedHooks {
		path := filepath.Join(hooksDir, name)
		want := scripts[name]
		existing, readErr := os.ReadFile(path)
		switch {
		case readErr == nil:
			if !strings.Contains(string(existing), Marker) {
				st.Hooks[name] = "skipped-custom"
				skipped++
				continue
			}
			if string(existing) == want && isExecutable(path) {
				st.Hooks[name] = "unchanged"
				continue
			}
		case !errors.Is(readErr, os.ErrNotExist):
			st.State = "error"
			st.Detail = readErr.Error()
			return st, fmt.Errorf("read hook %s: %w", path, readErr)
		}

		if err := writeHookAtomically(path, want); err != nil {
			st.State = "error"
			st.Detail = err.Error()
			return st, err
		}
		st.Hooks[name] = "installed"
		changed++
	}

	switch {
	case skipped > 0 && changed == 0:
		st.State = "partial"
		st.Detail = "one or more non-Lasso hooks were preserved"
	case skipped > 0:
		st.State = "partial"
		st.Detail = "installed missing guards; preserved non-Lasso hooks"
	case changed > 0:
		st.State = "installed"
		st.Detail = fmt.Sprintf("guards active for default branch %q", branch)
	default:
		st.State = "unchanged"
		st.Detail = fmt.Sprintf("guards already up to date for %q", branch)
	}
	return st, nil
}

// Inspect reports the current guard state for repo without modifying files.
func Inspect(ctx context.Context, repo, defaultBranch string) (Status, error) {
	branch := strings.TrimSpace(defaultBranch)
	if branch == "" {
		branch = resolveDefaultBranch(ctx, repo)
	}
	st := Status{
		Repo:          repo,
		DefaultBranch: branch,
		Hooks:         make(map[string]string, len(managedHooks)),
	}

	commonDir, customHooksPath, err := inspectRepoHooks(ctx, repo)
	if err != nil {
		st.State = "error"
		st.Detail = err.Error()
		return st, err
	}
	st.CommonGitDir = commonDir
	if customHooksPath != "" {
		st.State = "skipped"
		st.Detail = fmt.Sprintf("custom core.hooksPath=%q", customHooksPath)
		return st, nil
	}

	hooksDir := filepath.Join(commonDir, "hooks")
	scripts := map[string]string{
		hookPreCommit:            renderPreCommit(),
		hookReferenceTransaction: renderReferenceTransaction(branch),
		hookPrePush:              renderPrePush(branch),
	}

	okCount := 0
	for _, name := range managedHooks {
		path := filepath.Join(hooksDir, name)
		data, readErr := os.ReadFile(path)
		switch {
		case errors.Is(readErr, os.ErrNotExist):
			st.Hooks[name] = "missing"
		case readErr != nil:
			st.Hooks[name] = "error"
		case !strings.Contains(string(data), Marker):
			st.Hooks[name] = "custom"
		case string(data) == scripts[name] && isExecutable(path):
			st.Hooks[name] = "installed"
			okCount++
		default:
			st.Hooks[name] = "outdated"
		}
	}

	switch {
	case okCount == len(managedHooks):
		st.State = "installed"
	case okCount == 0:
		st.State = "missing"
	default:
		st.State = "partial"
	}
	return st, nil
}

// Remove deletes only Lasso-managed hooks from repo's common Git directory.
func Remove(ctx context.Context, repo string) (Status, error) {
	st := Status{
		Repo:  repo,
		Hooks: make(map[string]string, len(managedHooks)),
	}
	commonDir, customHooksPath, err := inspectRepoHooks(ctx, repo)
	if err != nil {
		st.State = "error"
		st.Detail = err.Error()
		return st, err
	}
	st.CommonGitDir = commonDir
	if customHooksPath != "" {
		st.State = "skipped"
		st.Detail = fmt.Sprintf("custom core.hooksPath=%q", customHooksPath)
		return st, nil
	}

	hooksDir := filepath.Join(commonDir, "hooks")
	removed := 0
	for _, name := range managedHooks {
		path := filepath.Join(hooksDir, name)
		data, readErr := os.ReadFile(path)
		switch {
		case errors.Is(readErr, os.ErrNotExist):
			st.Hooks[name] = "absent"
		case readErr != nil:
			return st, fmt.Errorf("read hook %s: %w", path, readErr)
		case !strings.Contains(string(data), Marker):
			st.Hooks[name] = "preserved-custom"
		default:
			if err := os.Remove(path); err != nil {
				return st, fmt.Errorf("remove hook %s: %w", path, err)
			}
			st.Hooks[name] = "removed"
			removed++
		}
	}
	if removed > 0 {
		st.State = "removed"
	} else {
		st.State = "unchanged"
	}
	return st, nil
}

func inspectRepoHooks(ctx context.Context, repo string) (string, string, error) {
	commonDir, err := gitx.Out(ctx, repo, "git", "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return "", "", fmt.Errorf("resolve git common dir for %s: %w", repo, err)
	}
	hooksPath, err := gitx.Out(ctx, repo, "git", "config", "--get", "core.hooksPath")
	if err != nil {
		hooksPath = ""
	}
	return strings.TrimSpace(commonDir), strings.TrimSpace(hooksPath), nil
}

func resolveDefaultBranch(ctx context.Context, repo string) string {
	ref, err := gitx.Out(ctx, repo, "git", "symbolic-ref", "--quiet", "refs/remotes/origin/HEAD")
	if err == nil {
		if b, ok := strings.CutPrefix(strings.TrimSpace(ref), "refs/remotes/origin/"); ok && b != "" {
			return b
		}
	}
	return "main"
}

func isExecutable(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode()&0o111 != 0
}

func writeHookAtomically(path, content string) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".lasso-guard-*")
	if err != nil {
		return fmt.Errorf("create temp hook in %s: %w", dir, err)
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath) //nolint:errcheck // cleaned up on failure

	if _, err := tmp.WriteString(content); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write temp hook %s: %w", tmpPath, err)
	}
	if err := tmp.Chmod(0o755); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("chmod temp hook %s: %w", tmpPath, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp hook %s: %w", tmpPath, err)
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return fmt.Errorf("install hook %s: %w", path, err)
	}
	return nil
}

func shellSingleQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

const hookPathPrelude = `for _p in /run/current-system/sw/bin /nix/var/nix/profiles/default/bin /usr/local/bin /usr/bin /bin; do
    if [ -d "$_p" ]; then
        case ":${PATH:-}:" in
            *":$_p:"*) ;;
            *) PATH="${PATH:+${PATH}:}$_p" ;;
        esac
    fi
done
export PATH
`

func renderPreCommit() string {
	return `#!/bin/sh
` + Marker + ` v1
# Runtime-agnostic Git guard: refuse direct commits in the stable main worktree.
set -eu
` + hookPathPrelude + `
if [ "${LASSO_ALLOW_STABLE_COMMIT:-0}" = "1" ]; then
    exit 0
fi

git_dir=$(git rev-parse --path-format=absolute --git-dir 2>/dev/null || true)
common_dir=$(git rev-parse --path-format=absolute --git-common-dir 2>/dev/null || true)

if [ -n "$git_dir" ] && [ -n "$common_dir" ] && [ "$git_dir" = "$common_dir" ]; then
    printf 'lasso git-guard: refusing direct commit in the stable checkout (%s).
' "${PWD}" >&2
    printf 'Create or use an isolated linked worktree (lasso worktree create <task> --project=<name>),
' >&2
    printf 'or set LASSO_ALLOW_STABLE_COMMIT=1 for intentional operator maintenance.
' >&2
    exit 1
fi
`
}

func renderReferenceTransaction(defaultBranch string) string {
	return `#!/bin/sh
` + Marker + ` v1
# Runtime-agnostic Git guard: block refs/stash writes and destructive/non-FF
# updates to the default branch across every agent runtime and shell.
set -eu
` + hookPathPrelude + `
state=${1:-}
if [ "$state" != "prepared" ]; then
    exit 0
fi

default_branch=` + shellSingleQuote(defaultBranch) + `
protected_ref="refs/heads/${default_branch}"
common_dir=$(git rev-parse --path-format=absolute --git-common-dir 2>/dev/null || true)
packed_refs="${common_dir}/packed-refs"

is_zero_oid() {
    case "$1" in
        ""|*[!0]*) return 1 ;;
        *) return 0 ;;
    esac
}

is_pack_refs_loose_prune() {
    [ -n "$common_dir" ] && [ -f "${common_dir}/$2" ] && [ -f "$packed_refs" ] || return 1
    grep -Fxq "$1 $2" "$packed_refs"
}

while read -r old_oid new_oid refname; do
    [ -n "${refname:-}" ] || continue

    if [ "$refname" = "refs/stash" ] && [ "${LASSO_ALLOW_STASH:-0}" != "1" ]; then
        if ! is_zero_oid "$new_oid"; then
            current=$(git rev-parse --verify --quiet refs/stash 2>/dev/null || true)
            if [ "$current" != "$new_oid" ]; then
                printf 'lasso git-guard: refusing git stash (refs/stash is shared across all worktrees).
' >&2
                printf 'Use a commit on your isolated branch, or set LASSO_ALLOW_STASH=1 to override.
' >&2
                exit 1
            fi
        fi
        continue
    fi

    if [ "$refname" = "$protected_ref" ] && [ "${LASSO_ALLOW_NON_FF:-0}" != "1" ]; then
        if is_zero_oid "$new_oid"; then
            if is_pack_refs_loose_prune "$old_oid" "$refname"; then
                continue
            fi
            printf 'lasso git-guard: refusing deletion of default branch %s.
' "$refname" >&2
            printf 'Set LASSO_ALLOW_NON_FF=1 only for intentional branch maintenance.
' >&2
            exit 1
        fi
        if ! is_zero_oid "$old_oid" && [ "$old_oid" != "$new_oid" ]; then
            if ! git merge-base --is-ancestor "$old_oid" "$new_oid" 2>/dev/null; then
                printf 'lasso git-guard: refusing non-fast-forward update to %s (%.12s -> %.12s).
'                     "$refname" "$old_oid" "$new_oid" >&2
                printf 'Create a new commit instead of resetting/amending %s, or set LASSO_ALLOW_NON_FF=1.
'                     "$default_branch" >&2
                exit 1
            fi
        fi
    fi
done
`
}

func renderPrePush(defaultBranch string) string {
	return `#!/bin/sh
` + Marker + ` v1
# Runtime-agnostic Git guard: refuse deleting or force-pushing the remote
# default branch across every agent runtime and shell.
set -eu
` + hookPathPrelude + `
if [ "${LASSO_ALLOW_FORCE_PUSH:-0}" = "1" ]; then
    exit 0
fi

default_branch=` + shellSingleQuote(defaultBranch) + `
protected_ref="refs/heads/${default_branch}"

is_zero_oid() {
    case "$1" in
        ""|*[!0]*) return 1 ;;
        *) return 0 ;;
    esac
}

while read -r _local_ref local_oid remote_ref remote_oid; do
    [ -n "${remote_ref:-}" ] || continue
    [ "$remote_ref" = "$protected_ref" ] || continue

    if is_zero_oid "$local_oid"; then
        printf 'lasso git-guard: refusing deletion of remote default branch %s.
' "$remote_ref" >&2
        printf 'Set LASSO_ALLOW_FORCE_PUSH=1 only with explicit approval.
' >&2
        exit 1
    fi
    if ! is_zero_oid "$remote_oid" && [ "$remote_oid" != "$local_oid" ]; then
        if ! git merge-base --is-ancestor "$remote_oid" "$local_oid" 2>/dev/null; then
            printf 'lasso git-guard: refusing non-fast-forward push to %s (%.12s -> %.12s).
'                 "$remote_ref" "$remote_oid" "$local_oid" >&2
            printf 'Fetch and integrate upstream first, or set LASSO_ALLOW_FORCE_PUSH=1 with explicit approval.
' >&2
            exit 1
        fi
    fi
done
`
}
