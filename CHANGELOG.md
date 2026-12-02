# Changelog

All notable changes to Lasso are documented in this file. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and Semantic Versioning.

## [1.0.0] — 2026-12-02

### Added
- **Complete zero-dependency TypeScript rewrite on Bun 1.4.5** (`7d62409`),
  removing Go (`cmd/`, `internal/`, `go.mod`, `go.sum`) and keeping zero
  `node_modules`.
- **Shared AI-friendly TS DSL core (`src/dsl/`)**:
  - Zero-eval inert TypeScript contract parser (`inert-parser.ts`) rejecting
    arbitrary execution, spread injections, duplicate keys, and `@ts-*`
    suppression directives.
  - Strict closed-object validation, `deepFreeze`, `defineEnum`, and 4-part
    JSDoc linter (`schema.ts`, `jsdoc-lint.ts`).
  - Redacting self-repairing diagnostics with `didYouMean` suggestions
    (`diagnostics.ts`).
  - Hop-by-hop anti-bounce symlink containment and 1:1 registry parity guards
    (`fs-guard.ts`).
  - Allowlisted atomic artifact emitter with pure read-only `--check`
    (`emit.ts`).
- **Dual-format workspace support (API 2)**: full read/write support for both
  TypeScript workspaces (`lasso.config.ts`, `project-defs/<name>/project.ts`,
  `project-defs/index.ts`, `work-items/active/<id>/item.ts`) and legacy
  TOML/YAML workspaces (`lasso.toml`, `project.toml`, `item.yaml`), with
  fail-closed rejection of mixed-format registries.
- **Zero-Python PreToolUse hooks (`e41e5b0`, `3b90532`)**: ported all four
  Python hook scripts into strict TypeScript under `plugins/lasso-hooks/hooks/`
  and embedded them directly into `lasso hook pre-tool-use`, including dangling
  symlink resolution and safe unconfigured-host handling.
- **Hardened Nix packaging**:
  - `packages.default`: thin wrapper stripping `BUN_OPTIONS` and passing an
    immutable store `bunfig.toml` + `--no-env-file`, verified via hostile
    `installCheckPhase`.
  - `packages.standalone`: offline baseline `x86_64-linux` glibc single-file
    executable (`--compile-executable-path`, `--no-compile-autoload-dotenv`,
    `--no-compile-autoload-bunfig`) with zero `/nix/store/` runtime links.
- **Documentation website (`site/`) and GitHub Actions CI/Pages workflows**.

### Changed
- **Worktree GC performance**: live Hawk dry-run across 835 worktrees completed
  in **4.66 s** (down from 12.94 s in optimized Go and 72.55 s in initial Go),
  while preserving gitlink, reflog, `/proc` liveness, and pending-operation
  guards.
- `plugins/lasso-hooks/hooks/session-start-context.sh` detects both TypeScript
  and legacy TOML workspace roots (`23022d3`).

## [0.2.0] — 2026-11 (Legacy Go era)

- Slimmed Lasso to a focused multi-repo workspace CLI and added runtime-agnostic
  POSIX `/bin/sh` Git-layer guards (`6dad19b`, `6a36cb7`).
- Resolved workspace identity from `lasso.toml` and optimized worktree GC
  planning (`ce831f0`).
