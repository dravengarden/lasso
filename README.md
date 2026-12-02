<div align="center">
  <img src="site/assets/lasso-logo.png" alt="Purple star wrapped with a golden lasso" width="104" height="104" />
  <h1>Lasso</h1>
  <p><strong>Keep every repo fenced. Keep every agent fast.</strong></p>
  <p>
    A <strong>Nix-first</strong>, vendor-neutral multi-repo workspace CLI, statically parsed TypeScript DSL, and safety guardrail for teams and AI coding agents.
  </p>
  <p>
    <a href="https://dravengarden.github.io/lasso/"><strong>Website</strong></a> ·
    <a href="docs/getting-started.md">Getting Started</a> ·
    <a href="docs/ai-ts-dsl-spec.md">TypeScript DSL</a> ·
    <a href="docs/plugins-and-ecosystem.md">Plugins &amp; Ecosystem</a> ·
    <a href="docs/architecture.md">Architecture</a> ·
    <a href="SECURITY.md">Security</a>
  </p>
  <p>
    <code>Production-proven</code> · <code>Nix-first</code> · <code>Vendor-neutral</code> · <code>Static TS DSL</code> · <code>Minimal dependencies</code> · <code>Apache-2.0</code>
  </p>
</div>

---

## Why Lasso?

When you work across many Git repositories with multiple AI coding agents running in parallel (Claude Code, Codex, Antigravity, Cursor, OpenCode, Gemini CLI, and plain terminals), four problems show up immediately:

1. **Agents accidentally mutate clean main checkouts** — committing, stashing, or force-pushing straight onto primary branches instead of working inside isolated Git worktrees.
2. **Stale worktrees pile up everywhere** — dozens of repos quickly accumulate hundreds of abandoned worktrees that waste disk space and clutter Git operations.
3. **Config files silently drift** — hand-edited YAML, TOML, or JSON repo lists break silently on typos, stale paths, or mismatched project names.
4. **Vendor lock-in** — encoding workflow rules inside one coding agent's proprietary settings breaks the moment you switch tools or run multiple agents side by side.

**Lasso** solves this exact layer cleanly and stays out of your way. It manages your multi-repo registry, enforces Git-level safety fences, keeps worktrees tidy across every repository, and ships portable plugins—without trying to replace your editor, agent runtime, or build system.

## Battle-tested in production

Lasso is not a prototype. It runs daily in production across multi-machine NixOS and Linux engineering fleets:

- **Millions of lines of code** organized across dozens of active polyglot repositories (Rust, Go, TypeScript, Nix, Swift, Web).
- **835 concurrent live Git worktrees** inventoried and conservatively garbage-collected across repositories in **4.66 seconds** with zero false deletions (checking active `/proc` handles, reflogs, submodules/gitlinks, and in-progress rebases or merges before pruning).
- **Fail-closed safety in daily multi-agent runs** — blocking accidental commits on stable checkouts, stray stashes, force-pushes, and leaked credentials in diagnostics before they cause damage.

## Core design principles

### 1. Minimal dependencies
Lasso ships as a self-contained bundle with **zero third-party `node_modules` dependencies** and installs **pure POSIX `/bin/sh` Git hooks** into your repositories. Once installed, your Git safety guards run with zero external runtime overhead.

### 2. TypeScript DSL — strongly typed, statically parsed
Instead of brittle YAML or JSON manifests, Lasso lets you declare your workspace, repositories, and durable work items in ordinary TypeScript (`defineConfig`, `defineProject`, `defineWorkItem`):

- **Real IDE & compiler help**: autocomplete, hover JSDoc, refactoring, and an auto-synced `ProjectId` union (`project-defs/index.ts`) that catches invalid project references at compile time.
- **No arbitrary code execution**: Lasso parses your `.ts` contracts statically from the AST as pure data—never `eval`ing or running user code during `lasso validate`, `lasso setup`, or CI checks.
- **Self-repairing diagnostics**: closed-schema validation catches unknown keys, suggests closest typos (`didYouMean`), reports exact `file#field` paths, and automatically redacts accidental secrets or tokens.

```ts
// project-defs/api/project.ts
import { defineProject } from "../../schema/lasso-dsl/contracts.ts";

export const project = defineProject({
  kind: "external",
  repo: "git@github.com:org/api.git",
  defaultBranch: "main",
});
```

If an agent or human writes `defaultBrnch: "main"`, `lasso validate` returns a deterministic, single-turn fix:

```text
[UNKNOWN_KEY] project-defs/api/project.ts#defaultBrnch
  message:  Undeclared property on closed contract object.
  got:      "defaultBrnch"
  expected: keys in ["kind", "repo", "defaultBranch"]
  suggest:  defaultBranch
  fix:      Rename "defaultBrnch" to "defaultBranch" or remove it.
```

See the full walkthrough and specification in [`docs/ai-ts-dsl-spec.md`](docs/ai-ts-dsl-spec.md).

### 3. Vendor-neutral across AI coding agents
Lasso refuses to lock your team into a single AI vendor. Safety and workspace discovery work across **Claude Code, Codex, Antigravity, Cursor, OpenCode, Gemini CLI, Grok Build**, and ordinary human shell sessions because enforcement is layered from the bottom up:

1. **Git layer (universal)**: pure POSIX `/bin/sh` hooks (`pre-commit`, `reference-transaction`, `pre-push`) protect every checkout regardless of which agent, IDE, or shell invokes `git`.
2. **CLI & JSON contract**: predictable commands with `--format=json` and structured exit codes that any agent or script can call directly.
3. **Portable conventions & optional native hooks**: standard `AGENTS.md` / `SKILL.md` skills for every agent, plus optional `PreToolUse` / `SessionStart` adapters where a harness supports them.

See [`docs/contracts/agent-runtimes.md`](docs/contracts/agent-runtimes.md).

### 4. Nix-first
Lasso treats **Nix** as a first-class foundation:

- **Reproducible by default**: pinned Flake outputs (`packages.default`, `devShells.default`, `packages.bun`) ensure every developer machine, CI runner, and headless agent host runs the exact same toolchain with zero drift.
- **Hardened wrapper**: the Nix package isolates startup from untrusted repo `.env`, `bunfig.toml`, and `BUN_OPTIONS`.
- **Standalone binary when Nix isn't present**: `nix build github:dravengarden/lasso#standalone` produces an offline `x86_64-linux` glibc executable with zero `/nix/store/` links for minimal Linux servers.

### 5. Plugins & composable ecosystem
Lasso stays intentionally slim so it fits naturally inside larger engineering stacks:

| Component | Role |
|---|---|
| `lasso` CLI | Multi-repo registry, Git guards, cross-repo worktrees & GC, durable work items, contract validation |
| `plugins/lasso-core` | Reusable agent skills (`project`, `work-item`, `verify-change`) packaged for `.claude-plugin/` and `.codex-plugin/` |
| `plugins/lasso-hooks` | Early defense-in-depth `PreToolUse` and `SessionStart` hooks that block unsafe commands before they even reach Git |
| `src/dsl/` | Reusable zero-dependency TypeScript DSL & diagnostic toolkit that consuming workspaces can mirror directly with zero package-manager overhead |

Because Lasso never takes over chat history, agent orchestration, cloud provisioning, or build graphs, it pairs cleanly with NixOS host fleets, external orchestrators, and custom repository schemas. See [`docs/plugins-and-ecosystem.md`](docs/plugins-and-ecosystem.md).

## Quick start

### Install or run with Nix (recommended)

```bash
# Run directly from the flake
nix run github:dravengarden/lasso -- doctor

# Build the hardened Nix package
nix build github:dravengarden/lasso#default

# Build a standalone x86_64-linux binary for non-Nix servers
nix build github:dravengarden/lasso#standalone
```

### Daily workspace workflow

```bash
# 1. Inspect workspace root discovery and environment health
lasso doctor

# 2. Validate TypeScript contracts and ProjectId index parity (read-only)
lasso validate --format=json

# 3. Clone missing repositories and install POSIX Git safety guards
lasso setup

# 4. Create an isolated task worktree for a registered project
lasso worktree create feat-auth --project api

# 5. Clean up stale worktrees safely across all repositories
lasso worktree gc
```

For a step-by-step zero-background tutorial, read [`docs/getting-started.md`](docs/getting-started.md).

## Workspace layout

```text
my-workspace/
├── lasso.config.ts               # Workspace identity & active agent runtimes
├── project-defs/
│   ├── index.ts                  # Auto-generated ProjectId union (drift-checked)
│   └── <name>/project.ts         # External repo or subdirectory project definition
├── projects/<name>/              # Clean primary checkouts guarded by Git hooks
├── work-items/
│   ├── dsl.ts                    # Typed WorkItem<ProjectId> helper
│   └── active/<id>/item.ts       # Optional Git-tracked cross-session handoffs
└── schema/lasso-dsl/             # Local mirror of Lasso src/dsl/
```

## CLI reference

| Command | Purpose |
|---|---|
| `lasso doctor [--format=json]` | Check workspace root discovery, config format, and toolchain health |
| `lasso validate [--typecheck] [--format=json]` | Statically validate contracts, `ProjectId` index parity, and symlink containment |
| `lasso setup [--only=a,b] [--no-guards]` | Clone missing external projects and install POSIX Git safety hooks |
| `lasso guard install\|status\|remove [--only=a,b]` | Manage `pre-commit`, `reference-transaction`, and `pre-push` Git guards |
| `lasso project list\|path\|add\|update\|rm\|sync-index` | Register repositories, resolve paths, and safely fast-forward primary checkouts |
| `lasso worktree create\|list\|remove\|gc` | Create, inspect, and conservatively garbage-collect worktrees across all repos |
| `lasso work-item list\|new\|show\|path\|validate\|rm` | Track durable cross-session blockers, handoffs, and decisions in Git |
| `lasso hook pre-tool-use [--policy=combined\|git\|worktree]` | Run fail-closed `PreToolUse` safety checks for hook-capable agent harnesses |
| `lasso version [--format=json]` | Print CLI version, build revision, and runtime metadata |

## Development

```bash
nix develop -c just verify      # format, lint, skills, typecheck, tests, docs, site
nix develop -c just build       # build local ./bin/lasso wrapper
nix build .#default             # Nix package + hostile-environment isolation check
nix build .#standalone          # standalone x86_64-linux binary
```

## Documentation

- [Getting Started](docs/getting-started.md) — zero-background walkthrough from Nix setup to multi-agent daily use
- [TypeScript DSL Guide & Spec](docs/ai-ts-dsl-spec.md) — why TypeScript, how static AST parsing works, and diagnostic rules
- [Plugins & Ecosystem](docs/plugins-and-ecosystem.md) — `lasso-core`, `lasso-hooks`, harness integration, and composing with larger stacks
- [Architecture](docs/architecture.md) — module boundaries, Nix packaging, and consumer mirror model
- [Agent Runtimes](docs/contracts/agent-runtimes.md) — vendor-neutral support matrix across coding agents
- [Normative Requirements](docs/contracts/requirements.md) — core scope boundaries and invariants
- [Documentation Index](docs/INDEX.md) · [Security](SECURITY.md) · [Contributing](CONTRIBUTING.md) · [Changelog](CHANGELOG.md)

## License

[Apache License 2.0](LICENSE)
