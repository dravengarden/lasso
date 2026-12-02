<div align="center">
  <img src="site/assets/lasso-logo.png" alt="Purple star wrapped with a golden lasso" width="104" height="104" />
  <h1>Lasso</h1>
  <p><strong>Keep every repo fenced. Keep every agent fast.</strong></p>
  <p>
    A slim, zero-dependency multi-repo Git workspace CLI, inert TypeScript DSL library, and runtime-agnostic safety guardrail for multi-agent hosts.
  </p>
  <p>
    <a href="https://dravengarden.github.io/lasso/"><strong>Website &amp; Docs</strong></a> ·
    <a href="docs/architecture.md">Architecture</a> ·
    <a href="docs/ai-ts-dsl-spec.md">AI TS DSL Spec</a> ·
    <a href="SECURITY.md">Security</a> ·
    <a href="CHANGELOG.md">Changelog</a>
  </p>
  <p>
    <code>TypeScript</code> · <code>Bun 1.4.5</code> · <code>Zero node_modules</code> · <code>0 Python / 0 Go</code> · <code>Apache-2.0</code>
  </p>
</div>

---

Modern coding agents (Claude Code, Codex, Antigravity, Grok) already manage their own sessions, task branches, and worktrees. What they do **not** own is the shared multi-repository host state underneath them: stable checkouts used by headless automation, cross-repo worktree hygiene, Git-layer protection against accidental force-pushes or shared stashes, and declarative workspace contracts.

**Lasso** fills that exact narrow layer—nothing more, nothing less:

1. **Declarative project registry** (`lasso.config.ts` + `project-defs/<name>/project.ts` + drift-checked `project-defs/index.ts` exporting `ProjectId`, with full API 2 compatibility for legacy `project.toml`).
2. **Runtime-agnostic Git guards** (`lasso guard install`) installed as pure POSIX `/bin/sh` hooks in each repository's common Git directory (`pre-commit`, `reference-transaction`, `pre-push`).
3. **Cross-repo worktree inventory and conservative GC** (`lasso worktree`) — proven across 835 live worktrees in **4.66 s** with `/proc` liveness, gitlink, reflog, and private-ref safety.
4. **Minimal durable work items** (`lasso work-item`) for Git-auditable cross-session handoffs and architectural decisions.
5. **Zero-dependency AI-friendly TS DSL (`src/dsl/`)** — zero-eval inert TS parser, closed-schema validation, `deepFreeze`, 4-part JSDoc linter, hop-by-hop anti-bounce symlink containment, and secret-redacting self-repairing diagnostics.
6. **Built-in TypeScript/Bun PreToolUse hooks** (`lasso hook pre-tool-use`) — zero Python, isolated from untrusted repo `bunfig.toml`/`.env`/`BUN_OPTIONS`, protecting stable checkouts and high-risk Git/NixOS commands across Claude, Codex, and Grok.

## Architecture at a glance

```text
workspace-root/
├── lasso.config.ts                    # Workspace identity & active agent runtimes
├── project-defs/
│   ├── index.ts                       # Auto-generated ProjectId union (drift-checked)
│   └── <project>/project.ts           # Inert external or subdir project contract
├── projects/<project>/                # Stable checkouts guarded by POSIX /bin/sh hooks
├── work-items/
│   ├── dsl.ts                         # Typed WorkItem<ProjectId> adapter
│   └── active/<id>/item.ts            # Durable cross-session handoffs only
└── schema/lasso-dsl/                  # Byte-verified mirror of Lasso src/dsl/
```

## Quick start

### Nix (recommended)

```bash
# Run directly from the flake
nix run github:dravengarden/lasso -- version --format=json

# Build the hardened Bun-wrapped bundle (default)
nix build github:dravengarden/lasso#default

# Build a self-contained baseline x86_64-linux glibc executable (no Nix on target host)
nix build github:dravengarden/lasso#standalone
```

### Workspace bootstrap

```bash
# Inspect root discovery, format, and toolchain
lasso doctor

# Validate workspace contracts & index parity (strictly read-only)
lasso validate --format=json

# Clone missing external projects and install POSIX /bin/sh Git safety guards
lasso setup
```

### Declarative TypeScript contracts

```ts
// project-defs/api/project.ts
import { defineProject } from "../../schema/lasso-dsl/contracts.ts";

export const project = defineProject({
  kind: "external",
  repo: "git@github.com:org/api.git",
  defaultBranch: "main",
});
```

Every contract file is parsed by Lasso's **zero-eval inert TS parser**—no arbitrary code executes when `lasso validate`, `lasso project list`, or `lasso worktree gc` reads your workspace. Every validation failure emits a self-repairing diagnostic (`code`, `file`, `field`, `got`, `expected`, `didYouMean`, `fix`) with automatic secret redaction.

## CLI reference

| Command | Purpose |
|---|---|
| `lasso version [--format=json]` | Print CLI version, API version (`2`), Bun runtime, and source revision |
| `lasso doctor [--format=json]` | Diagnose workspace root precedence, format (`ts` / `legacy`), and toolchain |
| `lasso validate [--typecheck] [--format=json]` | Read-only contract, index-parity, and symlink-containment verification |
| `lasso setup [--only=a,b] [--no-guards]` | Idempotently clone external projects and install POSIX Git guards |
| `lasso guard install\|status\|remove [--only=a,b]` | Manage pure `/bin/sh` `pre-commit`, `reference-transaction`, and `pre-push` hooks |
| `lasso project list\|path\|add\|update\|rm\|sync-index` | Manage project registry and safe fast-forward updates of stable checkouts |
| `lasso worktree create\|list\|remove\|gc` | Cross-repo task worktree inventory and conservative fallback garbage collection |
| `lasso work-item list\|new\|show\|path\|validate\|rm` | Manage durable cross-session coordination records |
| `lasso hook pre-tool-use [--policy=combined\|git\|worktree]` | Built-in TypeScript/Bun PreToolUse guardrail for Claude, Codex, and Grok |

## Repository layout

| Path | Ownership |
|---|---|
| `src/dsl/` | Zero-dependency AI-friendly TS DSL library (`inert-parser`, `schema`, `diagnostics`, `fs-guard`, `emit`, `jsdoc-lint`, `contracts`) |
| `src/core/` | Git runner, root discovery, POSIX guard installer, projects, worktrees & GC, work items |
| `src/cli/` & `src/main.ts` | Self-repairing flag parser, table/JSON/YAML formatters, CLI entrypoint |
| `src/legacy/` | Full API 2 read/write compatibility for `lasso.toml`, `project.toml`, and `item.yaml` |
| `plugins/lasso-core/` | Reusable agent skills (`project`, `work-item`, `verify-change`) |
| `plugins/lasso-hooks/` | Zero-Python `PreToolUse` (TS/Bun) & `SessionStart` (POSIX sh) agent guardrails |
| `site/` | Zero-tracker static documentation website published to GitHub Pages |
| `docs/` & `conventions/` | Normative contracts, AI TS DSL specification, and operational conventions |
| `tests/` | Unit, type-level (`@ts-expect-error`), hook, and real-Git integration tests |

## Development

```bash
nix develop -c just verify      # oxfmt + oxlint + skills + tsgo + bun test + docs + site
nix develop -c just build       # local ./bin/lasso development wrapper
nix build .#default             # hardened Nix-wrapped bundle (+ hostile bunfig/env installCheck)
nix build .#standalone          # offline baseline x86_64-linux glibc SEA executable
```

## Documentation

- [Documentation Index](docs/INDEX.md)
- [Architecture](docs/architecture.md)
- [AI-Friendly TypeScript DSL Specification](docs/ai-ts-dsl-spec.md)
- [Normative Requirements](docs/contracts/requirements.md)
- [Agent Runtime Compatibility](docs/contracts/agent-runtimes.md)
- [Security Model](SECURITY.md) · [Contributing](CONTRIBUTING.md) · [Changelog](CHANGELOG.md)

## License

[Apache License 2.0](LICENSE)
