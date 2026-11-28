# Lasso

Multi-repo Git workspace and worktree hygiene CLI (`project`, `setup`, `guard`,
`worktree`, `work-item`, `version` API 2). Keep this repository slim and
runtime-neutral.

- Contract: [`docs/contracts/requirements.md`](docs/contracts/requirements.md)
- Gate: `nix develop -c just verify`
- Package build: `nix build .#default`
- Keep CLI API version 2 compatible (`lasso version --format=json` reports `"api_version": 2`).
- Never reintroduce a third-layer module package manager, runtime-specific
  policy forks, or execution-state mirrors.
