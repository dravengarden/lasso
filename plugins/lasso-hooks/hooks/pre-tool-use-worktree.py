#!/usr/bin/env python3
"""Keep agent mutations out of Lasso stable integration checkouts.

The active agent runtime owns task checkout creation. This hook is deliberately
only a last-line guardrail for the stable checkouts that headless tools must
retain; it is not a worktree manager or a shell sandbox.

A registered linked worktree is never a stable checkout, including when the
runtime places it inside the Lasso root. Registration in `git worktree list`
is the test, so an ordinary directory cannot claim the exemption by name.
"""

from __future__ import annotations

import functools
import json
import os
import pathlib
import re
import subprocess
import sys

from shell_read_only import shell_read_only, shell_words


PATCH_FILE = re.compile(
    r"^\*\*\* (?:(?:Add|Delete|Update) File|Move to): (.+)$",
    re.MULTILINE,
)


def deny(reason: str) -> None:
    print(
        json.dumps(
            {
                "hookSpecificOutput": {
                    "hookEventName": "PreToolUse",
                    "permissionDecision": "deny",
                    "permissionDecisionReason": reason,
                }
            },
            separators=(",", ":"),
        )
    )


def git(cwd: pathlib.Path, *args: str) -> str | None:
    completed = subprocess.run(
        ["git", "-C", str(cwd), *args],
        check=False,
        stdout=subprocess.PIPE,
        stderr=subprocess.DEVNULL,
        text=True,
    )
    return completed.stdout.strip() if completed.returncode == 0 else None


def _config_path() -> pathlib.Path:
    for candidate in (
        os.environ.get("LASSO_CONFIG"),
        os.environ.get("COLUMBUS_CONFIG"),
        "/etc/columbus/config.json",
        "/etc/lasso/config.json",
    ):
        if not candidate:
            continue
        path = pathlib.Path(candidate)
        if path.is_file() or candidate in (
            os.environ.get("LASSO_CONFIG"),
            os.environ.get("COLUMBUS_CONFIG"),
        ):
            return path
    return pathlib.Path("/etc/lasso/config.json")


@functools.cache
def lasso_root() -> pathlib.Path:
    """Resolve the workspace root without inventing a personal home default.

    Explicit config `paths.root` wins over ambient LASSO_ROOT/COLUMBUS_ROOT so
    tests and host config.json can pin the stable checkout without env leakage.
    """
    try:
        value = json.loads(_config_path().read_text()).get("paths", {}).get("root")
        if isinstance(value, str) and value:
            return pathlib.Path(value).resolve()
    except (OSError, ValueError):
        pass
    for key in ("LASSO_ROOT", "COLUMBUS_ROOT"):
        value = os.environ.get(key, "").strip()
        if value:
            return pathlib.Path(value).resolve()
    cwd = pathlib.Path.cwd().resolve()
    for directory in (cwd, *cwd.parents):
        if (
            (directory / "project-defs" / "registry.toml").is_file()
            or (directory / "lasso.config.ts").is_file()
            or (directory / "project-defs" / "index.ts").is_file()
        ):
            return directory
    # Last resort: empty path that never matches real checkouts.
    return pathlib.Path("/").resolve()


def _host_protected_primaries() -> frozenset[pathlib.Path]:
    """Return any host-configured physical primary paths from config.json."""
    primaries: set[pathlib.Path] = set()
    try:
        cfg = json.loads(_config_path().read_text())
        extra = cfg.get("paths", {}).get("protected_primaries", [])
        if isinstance(extra, list):
            for item in extra:
                if isinstance(item, str) and item:
                    primaries.add(pathlib.Path(item).resolve())
    except (OSError, ValueError):
        pass
    return frozenset(primaries)


@functools.cache
def _registry_discovery() -> tuple[frozenset[pathlib.Path], str | None]:
    """Discover workspace + external stable primaries across TOML and TS registries.

    Always unions host-configured physical primaries so a shortened registry
    cannot disable protection on enrolled ZFS primaries, and reports an error
    string on mixed or unreadable registries so callers fail closed.
    """
    central = lasso_root()
    primaries: set[pathlib.Path] = {central, *_host_protected_primaries()}
    defs_dir = central / "project-defs"
    projects_dir = central / "projects"
    if not defs_dir.exists():
        return frozenset(primaries), None
    try:
        entries = list(defs_dir.iterdir())
    except OSError as exc:
        return frozenset(primaries), f"cannot inspect {defs_dir}: {exc}"

    saw_toml = (defs_dir / "registry.toml").is_file() or (central / "lasso.toml").is_file()
    saw_ts = (defs_dir / "index.ts").is_file() or (central / "lasso.config.ts").is_file()

    for entry in entries:
        if not entry.is_dir() or entry.name.startswith("."):
            continue
        has_toml = (entry / "project.toml").is_file()
        has_ts = (entry / "project.ts").is_file()
        if has_toml:
            saw_toml = True
        if has_ts:
            saw_ts = True
        if not (has_toml or has_ts):
            continue
        checkout = projects_dir / entry.name
        try:
            if checkout.exists():
                primaries.add(checkout.resolve())
        except OSError:
            continue

    if saw_toml and saw_ts:
        return (
            frozenset(primaries),
            f"mixed legacy TOML and TypeScript project definitions under {defs_dir}",
        )
    return frozenset(primaries), None


@functools.cache
def registered_primaries() -> frozenset[pathlib.Path]:
    """Return resolved roots of the workspace and every registered external clone."""
    primaries, _ = _registry_discovery()
    return primaries


def protected_primary(cwd: pathlib.Path) -> pathlib.Path | None:
    root_text = git(cwd, "rev-parse", "--show-toplevel")
    git_dir = git(cwd, "rev-parse", "--path-format=absolute", "--git-dir")
    common_dir = git(cwd, "rev-parse", "--path-format=absolute", "--git-common-dir")
    if not root_text or not git_dir or not common_dir or git_dir != common_dir:
        return None
    root = pathlib.Path(root_text).resolve()
    if root in registered_primaries():
        return root
    return None


@functools.cache
def linked_worktrees_for(primary: pathlib.Path) -> frozenset[pathlib.Path]:
    """Return live registered non-primary linked worktrees for a trusted primary.

    Disregards prunable rows and requires each listed worktree to have a live
    `.git` file pointing to a private gitdir under `<primary>/.git/worktrees/`
    whose `gitdir` backlink resolves back to that checkout.
    """
    listing = git(primary, "worktree", "list", "--porcelain")
    if not listing:
        return frozenset()
    worktrees_admin = (primary / ".git" / "worktrees").resolve()
    roots = set()
    for block in listing.split("\n\n"):
        root_text = None
        prunable = False
        for line in block.splitlines():
            if line.startswith("worktree "):
                root_text = line[len("worktree ") :].strip()
            elif line == "prunable" or line.startswith("prunable "):
                prunable = True
        if not root_text or prunable:
            continue
        try:
            root = pathlib.Path(root_text).resolve()
        except OSError:
            continue
        if root == primary:
            continue
        git_file = root / ".git"
        if git_file.is_symlink() or not git_file.is_file():
            continue
        git_dir_text = git(root, "rev-parse", "--path-format=absolute", "--git-dir")
        if not git_dir_text:
            continue
        try:
            git_dir = pathlib.Path(git_dir_text).resolve()
            if worktrees_admin not in git_dir.parents:
                continue
            backlink_raw = (git_dir / "gitdir").read_text().strip()
            backlink = pathlib.Path(backlink_raw)
            if not backlink.is_absolute():
                backlink = git_dir / backlink
            backlink_entry = backlink.parent.resolve() / backlink.name
            if backlink_entry != git_file:
                continue
        except OSError:
            continue
        roots.add(root)
    return frozenset(roots)


def linked_worktrees() -> frozenset[pathlib.Path]:
    """Return the Lasso repository's registered linked worktrees."""
    return linked_worktrees_for(lasso_root())


def in_linked_worktree(candidate: pathlib.Path) -> bool:
    """Return whether a resolved path lives inside a registered linked worktree."""
    for root in linked_worktrees():
        if candidate == root or root in candidate.parents:
            # Never exempt the repository's Git admin directory.
            if (root / ".git") in (candidate, *candidate.parents):
                return False
            return True
    # Check registered external primaries directly so targets inside nested
    # initialized submodules of a linked worktree keep their exemption.
    central = lasso_root()
    projects_dir = central / "projects"
    external_primaries = {p for p in registered_primaries() if p != central}
    matching_primaries = [
        primary
        for primary in external_primaries
        if candidate == primary or primary in candidate.parents
    ]
    if matching_primaries:
        for owner in matching_primaries:
            for root in linked_worktrees_for(owner):
                if candidate == root or root in candidate.parents:
                    if (root / ".git") in (candidate, *candidate.parents):
                        return False
                    return True
        return False
    if projects_dir in candidate.parents:
        probe = candidate if candidate.is_dir() else candidate.parent
        while not probe.exists() and probe != probe.parent:
            probe = probe.parent
        common_text = git(probe, "rev-parse", "--path-format=absolute", "--git-common-dir")
        if common_text:
            common = pathlib.Path(common_text).resolve()
            if common.name == ".git":
                owner = common.parent.resolve()
                if owner in external_primaries:
                    for root in linked_worktrees_for(owner):
                        if candidate == root or root in candidate.parents:
                            if (root / ".git") in (candidate, *candidate.parents):
                                return False
                            return True
    return False


def _match_protected_target(target: pathlib.Path) -> pathlib.Path | None:
    if in_linked_worktree(target):
        return None
    for root in registered_primaries():
        if target == root or root in target.parents:
            return root
    return None


def protected_path(value: str, cwd: pathlib.Path, *, literal: bool = True) -> pathlib.Path | None:
    raw = value if literal else value.strip().strip('"\'')
    candidate = pathlib.Path(raw)
    if not candidate.is_absolute():
        candidate = cwd / candidate
    targets: list[pathlib.Path] = []
    # Check both the entry itself (resolved parent + basename, protecting
    # symlinks inside a stable checkout pointing outside) and the fully
    # resolved target (protecting external symlinks pointing inside).
    try:
        if candidate.name:
            targets.append(candidate.parent.resolve() / candidate.name)
    except OSError:
        return lasso_root()
    try:
        targets.append(candidate.resolve())
    except OSError:
        return lasso_root()
    for target in targets:
        if matched := _match_protected_target(target):
            return matched
    return None


def referenced_protected_path(command: str, cwd: pathlib.Path) -> pathlib.Path | None:
    words = shell_words(command)
    if words is None:
        return protected_path(command, cwd, literal=False)
    roots = registered_primaries()
    for root in roots:
        # Catch a protected path that shell splitting hid inside a larger token,
        # then re-check the whole token so a linked worktree keeps its exemption.
        for match in re.finditer(rf"{re.escape(str(root))}(?:/|(?=$|[\s\"';&|)]))", command):
            token = re.split(r"[\s\"';&|()]", command[match.start() :], maxsplit=1)[0]
            if target := protected_path(token, cwd, literal=False):
                return target
    has_nix = any(os.path.basename(word) == "nix" for word in words)
    for word in words:
        candidates = [word]
        if "=" in word:
            candidates.append(word.split("=", 1)[1])
        if word.startswith("-") and not word.startswith("--") and "o" in word[1:]:
            attached = word[1:].split("o", 1)[1]
            if attached:
                candidates.append(attached)
        for candidate in candidates:
            if target := protected_path(candidate, cwd, literal=True):
                return target
            if has_nix and "#" in candidate:
                if target := protected_path(candidate.split("#", 1)[0], cwd, literal=True):
                    return target
    return None


def inspect_payload(payload: object) -> str | None:
    if not isinstance(payload, dict):
        return None
    tool_input = payload.get("tool_input", {})
    if not isinstance(tool_input, dict):
        tool_input = {}
    cwd = pathlib.Path(str(tool_input.get("workdir") or payload.get("cwd") or "."))
    tool = payload.get("tool_name")
    command = tool_input.get("command")
    if tool == "Bash" and (not isinstance(command, str) or shell_read_only(command)):
        return None

    _, discovery_error = _registry_discovery()
    if discovery_error is not None:
        return (
            f"Refusing mutation while Lasso registry discovery is incomplete ({discovery_error}). "
            "Repair the workspace registry before editing."
        )
    stable = protected_primary(cwd)
    if tool in {"Edit", "Write", "NotebookEdit"}:
        file_path = (
            tool_input.get("notebook_path") or tool_input.get("file_path")
            if tool == "NotebookEdit"
            else tool_input.get("file_path")
        )
        if not isinstance(file_path, str) or not file_path:
            return (
                f"Could not determine the {tool} target path. Refusing to bypass "
                "the Lasso stable-checkout guardrail."
            )
        if target := protected_path(file_path, cwd):
            return (
                f"{tool} targets Lasso stable integration checkout {target}. Create or resume an isolated task worktree from freshly fetched origin/main, then edit there."
            )
        if stable is not None:
            return (
                f"{stable} is a Lasso stable integration checkout. Resume or create an isolated task worktree from freshly fetched origin/main, then edit there."
            )
        return None
    if tool == "apply_patch":
        if isinstance(command, str):
            paths = PATCH_FILE.findall(command)
            for path in paths:
                if target := protected_path(path, cwd):
                    return (
                        f"Patch targets Lasso stable integration checkout {target}. Create or resume an isolated task worktree from freshly fetched origin/main, then edit there."
                    )
            if paths:
                if stable is not None:
                    return (
                        f"{stable} is a Lasso stable integration checkout. Set the tool working directory to the isolated task worktree before patching it."
                    )
                return None
        if stable is None:
            return None
        return (
            f"{stable} is a Lasso stable integration checkout. Resume or create an isolated task worktree from freshly fetched origin/main, then edit there."
        )
    if not isinstance(command, str):
        return None
    target = stable or referenced_protected_path(command, cwd)
    if target is not None:
        return (
            f"Refusing a shell command that is not provably read-only in stable checkout {target}. Use an isolated task worktree; deploy only a clean commit that contains fresh origin/main and the active machine revision."
        )
    return None


def main() -> None:
    try:
        payload = json.load(sys.stdin)
    except (OSError, ValueError):
        return
    if reason := inspect_payload(payload):
        deny(reason)


if __name__ == "__main__":
    main()
