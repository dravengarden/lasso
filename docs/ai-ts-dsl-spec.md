# AI-Friendly TypeScript DSL Specification (`lasso/dsl`)

This specification defines the normative rules for authoring TypeScript
configuration DSLs and declarative contracts across Lasso and its workspace
instances (such as Columbus). Its goal is **zero-iteration AI authoring**: an
agent should write a valid contract on the first attempt from reading the schema
alone, and repair any violation in one edit from the diagnostic output.

## 1. Type Design Rules (Flat, Named, Closed)

1. **Named `interface`s and discriminated unions only**: model every variant as
   a separate named `interface` discriminated by a literal field (`kind`,
   `type`, `status`, `mode`).
2. **Explicit mutual exclusion**: mark forbidden variant fields as
   `readonly field?: never;` so `tsgo` fails immediately at the exact field.
3. **No complex type gymnastics**: avoid deeply nested conditional or mapped
   types whose expanded compiler errors obscure which field is wrong.
4. **Zero `any` and zero `unknown`**: every schema, validator, and manifest
   compiles under `strict`, `exactOptionalPropertyTypes`,
   `noUncheckedIndexedAccess`, `verbatimModuleSyntax`, `erasableSyntaxOnly`, and
   `"types": []`.
5. **Single-source `as const` enums (`defineEnum`)**: drive compile-time union
   types, runtime allow-lists, and diagnostic `expected` messages from one
   `defineEnum([... ] as const)` declaration.
6. **Zero runtime `node_modules` dependencies**: `src/dsl/` is self-contained
   and mirrored byte-for-byte into consuming workspaces (e.g.
   `schema/lasso-dsl/`), imported via repo-relative paths with `bunfig.toml`
   setting `auto = "disable"`.

## 2. Mandatory JSDoc Contract

Every exported contract `interface`, every `readonly` property (except `: never`
exclusion markers), and every `define*` factory function must carry structured
JSDoc covering:

1. **Meaning**: what durable fact the field represents.
2. **Format & path base**: regex/pattern or which directory relative paths
   resolve against.
3. **Prohibitions ("Never")**: forbidden values (secrets, raw IPs, `..`,
   symlinks, runtime state).
4. **Registration & `@example`** (on `define*` entrypoints): where the file is
   registered and a minimal valid snippet.

`src/dsl/jsdoc-lint.ts` enforces JSDoc coverage mechanically as a taste
invariant.

## 3. Inert Declarative Grammar (Zero Runtime Execution)

Declarative workspace contracts (`lasso.config.ts`,
`project-defs/<name>/project.ts`, `work-items/active/<id>/item.ts`) are parsed
as inert data by `src/dsl/inert-parser.ts` without evaluating JavaScript:

- Only `import type { ... }` plus **one** value import matching the exact
  canonical `(modulePath, helperName)` allow-list are allowed.
- Only one `export const <name> = <helper>({ ... });` or `export default
  <helper>({ ... });` containing pure JSON-compatible literals is allowed.
- Spreads (`...x`), computed keys, `__proto__`, `toJSON`, duplicate keys,
  interpolated template literals, and arbitrary expressions are rejected.
- Compiler suppression directives (`@ts-nocheck`, `@ts-ignore`,
  `@ts-expect-error`) are forbidden in authored contracts and adapters (keep
  negative tests in dedicated test files).
- Returned values are recursively frozen (`deepFreeze`).

## 4. Self-Repairing Diagnostics (`Diagnostic`)

Every validator collects **all** errors in one pass (never fail-fast) and emits
redacted `Diagnostic` records:

```text
[UNKNOWN_KEY] project-defs/foo/project.ts#default_branch
  message:  Undeclared property on closed contract object.
  got:      "default_branch"
  expected: keys in ["kind", "repo", "defaultBranch"]
  suggest:  defaultBranch
  fix:      Did you mean "defaultBranch"? Rename this property or remove it.
```

All diagnostic fields are built from trusted templates and sanitized parameters
so credentials, tokens, and URL userinfo are never disclosed in text or JSON
logs.
