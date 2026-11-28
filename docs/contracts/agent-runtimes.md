# Agent runtimes

Lasso treats coding agent runtimes as interchangeable executors rather than a
single-vendor kernel/follower hierarchy.

| Runtime | Discovery | Primary safety boundary |
|---|---|---|
| Antigravity | `AGENTS.md`, skills, hosted MCP | `lasso guard` (Git layer) + hosted tool policy |
| Claude Code | `CLAUDE.md` → `AGENTS.md`, `.claude/`, `.claude-plugin/` | `lasso guard` + optional `lasso-hooks` |
| Codex | `AGENTS.md`, `.codex/`, `.codex-plugin/` | `lasso guard` + optional `lasso-hooks` |
| Grok Build | `AGENTS.md`, Claude-compatible `.claude-plugin/` | `lasso guard` + optional `lasso-hooks` |

Never synchronize transcripts, goals, or memories across runtimes inside Lasso.
