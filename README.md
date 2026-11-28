# Lasso

**A slim multi-repo Git workspace and worktree hygiene CLI for multi-agent hosts.**

Lasso owns the host-state problems that frontier models and individual agent
runtimes do not see across repositories:

1. **Declarative project registry** (`project-defs/<name>/project.toml`) and
   idempotent stable checkout bootstrap (`lasso setup`, `lasso project`).
2. **Runtime-agnostic Git safety guards** (`lasso guard install`) installed in
   each repository's common Git directory (`pre-commit`, `reference-transaction`,
   `pre-push`) — protecting stable checkouts, blocking shared `refs/stash`, and
   preventing destructive default-branch rewrites across every runtime and shell.
3. **Cross-repo worktree inventory and conservative fallback GC** (`lasso worktree`).
4. **Minimal durable work items** (`lasso work-item`) for Git-auditable handoffs.

Live sessions, goals, plans, reviews, and cross-runtime memory belong to the
agent runtimes and session control plane (e.g. Cowboy + Matrix), not Lasso.

## Commands

```bash
lasso version --format=json
lasso setup [--only=a,b] [--no-guards]
lasso guard install|status|remove [--only=a,b]
lasso project list|path|add|update|rm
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
