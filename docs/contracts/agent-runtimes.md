# Agent runtimes (Vendor-neutral support)

Lasso is built to work across **any** AI coding agent or human terminal
workflow—never locking your repositories into a single vendor's plugin system
or host assumptions.

## Layered compatibility

| Agent / Runtime | Discovery & Skills | Safety enforcement |
|---|---|---|
| **Claude Code** | `CLAUDE.md` → `AGENTS.md`, `.claude-plugin/` (`lasso-core`) | `lasso guard` (Git layer) + optional `lasso-hooks` (`PreToolUse`, `SessionStart`) |
| **Codex** | `AGENTS.md`, `.codex-plugin/` (`lasso-core`) | `lasso guard` (Git layer) + optional `lasso-hooks` (`PreToolUse`, `SessionStart`) |
| **Antigravity** | `AGENTS.md`, `SKILL.md`, standard CLI / MCP | `lasso guard` (Git layer) + hosted tool policy |
| **Cursor / OpenCode / Gemini CLI** | `AGENTS.md`, `SKILL.md`, standard CLI (`--format=json`) | `lasso guard` (Git layer) + `lasso validate` |
| **Grok Build** | `AGENTS.md`, `.claude-plugin/` compatible | `lasso guard` (Git layer) + optional `lasso-hooks` |
| **Human shell & CI** | `lasso --help`, `lasso doctor`, `lasso validate` | `lasso guard` (Git layer) |

## Why this matters

- **Mix and match freely**: run Claude Code on one task, Codex on another, and
  Antigravity on a third—all inside the same multi-repo workspace with
  identical Git safety guarantees.
- **No sync hacks**: Lasso never tries to synchronize transcripts, chat goals,
  or vendor memory files across runtimes. Each agent stays native; Lasso keeps
  the underlying Git workspace and contracts clean.
