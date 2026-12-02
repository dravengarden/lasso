# Plugins & Ecosystem

Lasso is intentionally small at its core so it can act as a clean,
vendor-neutral foundation for multi-repository engineering and AI agent
ecosystems.

## How the ecosystem layers fit together

```text
┌──────────────────────────────────────────────────────────────────────┐
│  Your AI Coding Agents & Orchestrators                               │
│  Claude Code · Codex · Antigravity · Cursor · OpenCode · Custom UIs  │
├──────────────────────────────────────────────────────────────────────┤
│  Optional Harness Plugins (early feedback & reusable workflows)      │
│  plugins/lasso-core (skills)  ·  plugins/lasso-hooks (PreToolUse)    │
├──────────────────────────────────────────────────────────────────────┤
│  Lasso Core (runtime-neutral substrate)                              │
│  lasso CLI · Static TypeScript DSL (src/dsl/) · POSIX Git Guards     │
├──────────────────────────────────────────────────────────────────────┤
│  Nix-first Host & Repository Layer                                   │
│  Nix Flakes · Git repositories · Isolated worktrees                  │
└──────────────────────────────────────────────────────────────────────┘
```

Each layer has a strict responsibility:

- **Agent runtimes & orchestrators** own chats, plans, model routing,
  subagents, reviews, and session state.
- **Lasso plugins** give hook- and skill-capable agents ergonomic workflows and
  early safety checks before commands even execute.
- **Lasso core** enforces universal invariants in Git hooks, CLI commands, and
  statically validated TypeScript contracts.

## Built-in plugins

Lasso ships a canonical plugin marketplace (`.claude-plugin/marketplace.json`)
with dual manifests (`.claude-plugin/plugin.json` and
`.codex-plugin/plugin.json`) so the same plugins work across multiple agent
harnesses without forking logic.

### 1. `plugins/lasso-core` — Reusable workspace skills

Provides focused, portable `SKILL.md` workflows that teach any agent how to
operate a multi-repo workspace consistently:

| Skill | Purpose |
|---|---|
| `project` | Register, inspect, or safely fast-forward projects in `project-defs/` |
| `work-item` | Create, update, and close durable Git-tracked cross-session handoffs (`feature`, `bug`, `design`, `migration`, `ops`, `spike` templates) |
| `verify-change` | Route verification to the actual owning repository's quality gate instead of guessing commands |

Routine one-line CLI flags belong in `lasso --help`, not bloated wrapper
skills—keeping prompt token overhead low.

### 2. `plugins/lasso-hooks` — Defense-in-depth agent guardrails

Adds early, fail-closed safety checks for harnesses that support `SessionStart`
and `PreToolUse` hooks:

- **`SessionStart` (`session-start-context.sh`)**: inspects the current working
  directory and Git worktree status at session startup and injects concise
  workspace context so the agent immediately knows where it is operating.
- **`PreToolUse` (`lasso hook pre-tool-use`)**: intercepts shell commands and
  file edits (`Bash`, `apply_patch`, `Edit`, `Write`, `NotebookEdit`) before
  execution:
  - Blocks direct edits inside protected primary checkouts (including following
    dangling symlinks so symlink tricks cannot bypass the fence).
  - Blocks destructive Git commands (`push --force`, `reset --hard`, `clean -f`,
    unsafe `stash` or inline Git aliases).
  - Fails closed (`exit 2`) if the guardrail runtime cannot execute.

Even if an agent does **not** support `PreToolUse` hooks—or if a user runs
commands directly from a terminal—Lasso's Git-layer hooks (`lasso guard
install`) still protect every repository automatically.

## Extending Lasso in your own ecosystem

### 1. Reuse the TypeScript DSL (`src/dsl/`) for domain schemas

Consuming workspaces do not need npm registries or third-party build plugins to
adopt Lasso's static TypeScript DSL. Mirror `src/dsl/` directly into your
repository (for example, `schema/lasso-dsl/`) and build your own strongly typed
contracts on top of the exact same primitives:

- `defineEnum(...)` — single source of truth for TS union types, runtime
  allow-lists, and diagnostic suggestions.
- `inert-parser.ts` — static zero-eval TypeScript contract parser.
- `schema.ts` — closed-object checks, `deepFreeze`, and plain-JSON guards.
- `diagnostics.ts` — secret-redacting, self-repairing error messages with
  `didYouMean`.
- `fs-guard.ts` — anti-bounce symlink containment and 1:1 directory parity
  checks.
- `jsdoc-lint.ts` — mechanical JSDoc validation for schema fields and helpers.

In production fleets, teams use this exact pattern to define machine
inventories, external cloud resource registries, service catalogs, and
workspace contracts in one unified TypeScript style—all verified in CI with
zero external dependencies.

### 2. Compose with NixOS fleets and custom harnesses

- **Pin Lasso in `flake.nix`**: consume `github:dravengarden/lasso` as a flake
  input so `lasso`, `bun`, and mirrored plugins stay locked to a single audited
  revision.
- **Integrate with any orchestrator via `--format=json`**: commands such as
  `lasso doctor`, `lasso validate`, `lasso project list`, and
  `lasso worktree list` emit stable machine-readable JSON for dashboards, CI
  gates, and MCP tools.
- **Add workspace-specific skills cleanly**: keep your organization's domain
  skills in your workspace repo while inheriting Lasso's generic workspace
  mechanics from upstream.

## What stays out of Lasso

To remain reliable and composable over years of use, Lasso intentionally avoids
becoming a monolith:

- No third-layer package manager or remote plugin auto-downloader
- No mirrored chat transcripts, session queues, or agent memory databases
- No build-system replacement (pair Lasso with Nix, `just`, Bazel, Cargo, etc.)
- No vendor-specific lock-in for model routing or UI
