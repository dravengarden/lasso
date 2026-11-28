# Lasso core requirements

Normative product contract for Lasso, a slim multi-repo Git workspace and
worktree hygiene CLI for multi-agent hosts.

## LR-1: Native runtimes and hosted control planes own live execution

Agent runtimes (Antigravity, Claude Code, Codex, Grok) and hosted session
control planes (such as Cowboy) own live conversations, goals, plans, reviews,
memories, and session worktrees. Lasso MUST NOT mirror execution state.

## LR-2: Native capability before local implementation

Every core addition must identify native runtime/control-plane coverage, the
narrowest extension surface, the residual multi-repo host gap, and a deletion
trigger.

## LR-3: Enforce safety at runtime-agnostic boundaries first

Prefer self-checking CLIs, Git-layer guards (`lasso guard`), and host/control-plane
boundaries over runtime-specific tool hooks. Keep `plugins/lasso-hooks` only as
defense-in-depth for direct CLI paths.

## LR-4: Core allowlist

Lasso core owns only:

- declarative project identity (`project-defs/`) and stable checkout bootstrap (`setup`)
- runtime-agnostic Git safety guards (`guard`)
- state-free worktree placement, inventory, and conservative fallback GC (`worktree`)
- minimal durable work items (`work-item`)
- a small canonical plugin pair (`plugins/lasso-core`, `plugins/lasso-hooks`)

Lasso does NOT ship a third-layer module package manager, language convention
packs, release plugins, memory sync engines, or static documentation websites.

## LR-5: Documentation is indexed

Owned `docs/` trees maintain `docs/INDEX.md` with full Markdown coverage
enforced by `scripts/check-docs-index.sh`.

## Acceptance

`just verify` must pass on the product repository.
