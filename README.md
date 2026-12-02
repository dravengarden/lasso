# Lasso

**A slim multi-repo Git workspace, worktree hygiene CLI, and zero-dependency
AI-friendly TypeScript DSL library for multi-agent hosts (Bun 1.4.5).**

Lasso owns the host-state and workspace-contract problems that individual agent
runtimes do not see across repositories:

1. **Declarative project registry** (`project-defs/<name>/project.ts` +
   deterministic `project-defs/index.ts`, with full API 2 read/write
   compatibility for legacy `project.toml`) and idempotent stable checkout
   bootstrap (`lasso setup`, `lasso project`).
2. **Runtime-agnostic Git safety guards** (`lasso guard install`) installed as
   pure POSIX `/bin/sh` hooks in each repository's common Git directory
   (`pre-commit`, `reference-transaction`, `pre-push`) — protecting stable
   checkouts, blocking shared `refs/stash`, and preventing destructive
   default-branch rewrites across every runtime and shell.
3. **Cross-repo worktree inventory and conservative fallback GC** (`lasso worktree`).
4. **Minimal durable work items** (`lasso work-item`) for Git-auditable handoffs.
5. **Zero-dependency AI-friendly TS DSL core** (`src/dsl/`, see
   [`docs/ai-ts-dsl-spec.md`](docs/ai-ts-dsl-spec.md)): zero-eval inert TS
   contract parser, closed-schema validation, redacting self-repairing
   diagnostics, hop-by-hop symlink guards, and allowlisted atomic emission.

## Commands

```bash
lasso version --format=json
lasso doctor [--format=json]
lasso validate [--typecheck] [--format=json]
lasso setup [--only=a,b] [--no-guards]
lasso guard install|status|remove [--only=a,b]
lasso project list|path|add|update|rm|sync-index
lasso worktree create|list|remove|gc
lasso work-item list|new|show|path|validate|rm
```

## Development

```bash
nix develop -c just verify
nix build .#default
```

## License

[Apache License 2.0](LICENSE)
