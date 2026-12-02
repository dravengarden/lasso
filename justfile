# Lasso product task runner (TypeScript / Bun 1.4.5)
set shell := ["bash", "-euo", "pipefail", "-c"]

default:
    @just --list

# Bundle local ./bin/lasso wrapper for development
build:
    #!/usr/bin/env bash
    set -euo pipefail
    rev=$(git rev-parse --short=12 HEAD 2>/dev/null || echo unknown)
    mkdir -p bin dist
    bun build ./src/main.ts \
        --target=bun \
        --outfile=./dist/lasso.js \
        --define 'LASSO_BUILD_VERSION="1.0.0"' \
        --define "LASSO_BUILD_REVISION=\"${rev}\""
    bun_bin=$(command -v bun)
    cat > bin/lasso <<WRAPPER
    #!/bin/sh
    exec env -u BUN_OPTIONS "${bun_bin}" --config="$PWD/bunfig.toml" --no-env-file run "$PWD/dist/lasso.js" "\$@"
    WRAPPER
    chmod 0755 bin/lasso

alias install := build

fmt:
    oxfmt src tests plugins/lasso-hooks/hooks

format-check:
    oxfmt --check src tests plugins/lasso-hooks/hooks

lint:
    oxlint
    bash scripts/check-skills.sh

typecheck:
    tsgo --noEmit

test:
    bun test tests

docs-index-check:
    bash scripts/check-docs-index.sh

site-check:
    bash scripts/check-site.sh

verify: format-check lint typecheck test docs-index-check site-check
    @echo "verify ok"

doctor:
    command -v bun
    command -v tsgo
    command -v oxlint
    command -v oxfmt
    command -v git
    test -x bin/lasso || just build
    ./bin/lasso version --format=json
