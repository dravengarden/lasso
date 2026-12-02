// AI-friendly JSDoc taste invariant linter for TypeScript DSL schema files.
// Enforces that exported contract `interface`s, `type`s, and `define*` factory
// functions carry non-empty JSDoc documentation (and `@example` on `define*`),
// so AI agents understand contract semantics from reading the schema alone.

import { createDiagnostic, type Diagnostic } from "./diagnostics.ts";

/**
 * Inspect a TypeScript schema source file for missing JSDoc on exported
 * contract declarations (`export interface`, `export function define*`) and
 * `readonly` properties inside exported interfaces.
 */
export function lintContractJsdoc(source: string, file: string): readonly Diagnostic[] {
  const diagnostics: Diagnostic[] = [];
  const lines = source.split("\n");

  const findPrecedingJsdoc = (lineIndex: number): string | undefined => {
    let i = lineIndex - 1;
    while (i >= 0 && (lines[i] ?? "").trim() === "") {
      i--;
    }
    if (i < 0 || !(lines[i] ?? "").trim().endsWith("*/")) {
      return undefined;
    }
    const block: string[] = [];
    while (i >= 0) {
      const trimmed = (lines[i] ?? "").trim();
      block.unshift(trimmed);
      if (trimmed.startsWith("/**")) {
        return block.join("\n");
      }
      if (trimmed.startsWith("/*")) {
        return undefined; // ordinary block comment, not JSDoc
      }
      i--;
    }
    return undefined;
  };

  let insideExportedInterface: string | undefined;
  let braceDepth = 0;

  for (let i = 0; i < lines.length; i++) {
    const line = lines[i] ?? "";
    const trimmed = line.trim();

    const ifaceMatch = /^export\s+interface\s+([A-Za-z0-9_]+)/.exec(trimmed);
    if (ifaceMatch !== null) {
      const ifaceName = ifaceMatch[1] ?? "";
      const doc = findPrecedingJsdoc(i);
      if (doc === undefined || doc.replace(/[/*\s]/g, "").length < 8) {
        diagnostics.push(
          createDiagnostic({
            code: "MISSING_INTERFACE_JSDOC",
            file,
            field: ifaceName,
            message: `Exported contract interface \`${ifaceName}\` is missing a JSDoc description.`,
            fix: `Add a \`/** ... */\` JSDoc block above \`export interface ${ifaceName}\` describing its meaning and invariants.`,
          }),
        );
      }
      if (trimmed.includes("{") && !trimmed.includes("}")) {
        insideExportedInterface = ifaceName;
        braceDepth = 1;
      }
      continue;
    }

    const fnMatch = /^export\s+function\s+(define[A-Za-z0-9_]*)\b/.exec(trimmed);
    if (fnMatch !== null) {
      const fnName = fnMatch[1] ?? "";
      const doc = findPrecedingJsdoc(i);
      if (doc === undefined) {
        diagnostics.push(
          createDiagnostic({
            code: "MISSING_FACTORY_JSDOC",
            file,
            field: fnName,
            message: `Contract factory \`${fnName}\` is missing JSDoc documentation.`,
            fix: `Add a \`/** ... @example ... */\` JSDoc block above \`export function ${fnName}\`.`,
          }),
        );
      } else if (!doc.includes("@example")) {
        diagnostics.push(
          createDiagnostic({
            code: "MISSING_FACTORY_EXAMPLE",
            file,
            field: fnName,
            message: `Contract factory \`${fnName}\` JSDoc must include an \`@example\` snippet.`,
            fix: `Add a minimal valid \`@example\` block to the JSDoc of \`${fnName}\`.`,
          }),
        );
      }
      continue;
    }

    if (insideExportedInterface !== undefined) {
      if (braceDepth === 1) {
        const propMatch = /^readonly\s+([A-Za-z0-9_]+)\??\s*:/.exec(trimmed);
        if (propMatch !== null) {
          const propName = propMatch[1] ?? "";
          // Skip `never` exclusion markers that are self-explanatory on discriminated variants.
          if (!trimmed.includes(": never;")) {
            const doc = findPrecedingJsdoc(i);
            if (doc === undefined || doc.replace(/[/*\s]/g, "").length < 5) {
              diagnostics.push(
                createDiagnostic({
                  code: "MISSING_FIELD_JSDOC",
                  file,
                  field: `${insideExportedInterface}.${propName}`,
                  message: `Contract field \`${insideExportedInterface}.${propName}\` is missing JSDoc documentation.`,
                  fix: `Add a concise \`/** ... */\` JSDoc comment above \`${propName}\` explaining its semantics, format, and prohibitions.`,
                }),
              );
            }
          }
        }
      }
      for (const ch of trimmed) {
        if (ch === "{") braceDepth++;
        else if (ch === "}") braceDepth--;
      }
      if (braceDepth <= 0) {
        insideExportedInterface = undefined;
        braceDepth = 0;
      }
    }
  }

  return diagnostics;
}
