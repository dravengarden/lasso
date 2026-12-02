# Lasso Architecture

Lasso is organized as a slim, layered TypeScript codebase compiled and executed
with Bun 1.4.5 and zero third-party `node_modules` dependencies.

## Design boundary

Lasso owns **host-level multi-repo mechanics** and **shared contract
primitives**. It explicitly excludes:

- Agent chat/session/task execution state (owned by Claude Code, Codex,
  Antigravity, Grok, and Cowboy)
- Host infrastructure, NixOS modules, cloud registries, and deployment
  transactions (owned by workspace instances such as Columbus)
- Third-layer package managers or plugin marketplaces

## Module layers

```text
src/
├── dsl/          Zero-dependency contract & diagnostic library (mirrored by consumers)
│   ├── index.ts          Public barrel
│   ├── contracts.ts      WorkspaceConfig, Project, WorkItem schemas & validators
│   ├── inert-parser.ts   Zero-eval declarative TS lexer/parser & adapter checker
│   ├── schema.ts         Closed-object check, deepFreeze, defineEnum, plain-JSON guard
│   ├── diagnostics.ts    Redacting self-repairing Diagnostic & didYouMean
│   ├── fs-guard.ts       Hop-by-hop anti-bounce symlink containment & parity check
│   ├── emit.ts           Allowlisted atomic emitter with pure read-only --check
│   ├── jsdoc-lint.ts     4-part JSDoc linter for contract schemas
│   └── runtime.d.ts      Minimal strict Node/Bun ambient types ("types": [])
├── core/         Workspace & Git mechanics
│   ├── git.ts            Safe subprocess Git helpers
│   ├── root.ts           Dual-format (TS + legacy TOML) root discovery & loading
│   ├── guard.ts          Pure POSIX /bin/sh Git hook installer & verifier
│   ├── projects.ts       Project add/rm/list/path/update/sync-index
│   ├── worktree.ts       Cross-repo worktree inventory & conservative GC
│   └── work-items.ts     Durable work-item CRUD & validation
├── legacy/       API 2 read/write codecs for lasso.toml, project.toml, item.yaml
├── cli/          Self-repairing flag parser and table/json/yaml output helpers
└── main.ts       CLI router (including `lasso hook pre-tool-use`)

plugins/
├── lasso-core/   Runtime-neutral skills (project, work-item, verify-change)
└── lasso-hooks/  Zero-Python TS/Bun PreToolUse guardrails + POSIX SessionStart hook
```

## Packaging & delivery

| Artifact | Flake output | Target hosts | Isolation mechanism |
|---|---|---|---|
| **Hardened Bun wrapper** | `.#default` | NixOS & Nix-managed macOS/Linux (`hawk`, `falcon`) | `env -u BUN_OPTIONS bun --config=<store>/lasso-bunfig.toml --no-env-file` |
| **Standalone ELF** | `.#standalone` | Non-Nix `x86_64-linux` hosts (`ovh`) | Offline `--compile-executable-path` unpatched baseline Bun + `--no-compile-autoload-dotenv` + `--no-compile-autoload-bunfig` |
| **Pinned Bun runtime** | `.#bun` | Consuming dev shells (e.g. Columbus) | Official Bun 1.4.5 archive pinned by SHA-256 in `nix/bun.nix` |

## Consumer mirror boundary

Workspace instances like Columbus vendor `src/dsl/`, `plugins/lasso-core/`, and
`plugins/lasso-hooks/` from their pinned `flake.lock` Lasso revision and verify
**byte-for-byte parity** in CI (`check-harness-plugin.sh`). No npm registry or
runtime download is required.
