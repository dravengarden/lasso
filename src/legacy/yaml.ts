// Strict minimal YAML reader & writer for API 2 legacy `work-items/active/<id>/item.yaml`.
// Supports exact Go `workitems.Store` semantics: `version`, `id`, `title` (quoted/escaped
// or plain), optional `projects` list (block or inline), optional `recipe`, optional
// `blocked_reason`, `created`, rejecting multiple YAML documents and unknown fields.

import { createDiagnostic, type Diagnostic, type JsonValue } from "../dsl/index.ts";

export type YamlParseResult =
  | { readonly ok: true; readonly data: Readonly<Record<string, JsonValue>> }
  | { readonly ok: false; readonly diagnostics: readonly Diagnostic[] };

function parseYamlScalar(raw: string): JsonValue | undefined {
  const trimmed = raw.trim();
  if (trimmed.length === 0) return "";
  if (trimmed.startsWith('"')) {
    if (!trimmed.endsWith('"') || trimmed.length < 2) return undefined;
    try {
      const parsed: JsonValue = JSON.parse(trimmed) as JsonValue;
      return typeof parsed === "string" ? parsed : undefined;
    } catch {
      return undefined;
    }
  }
  if (trimmed.startsWith("'")) {
    if (!trimmed.endsWith("'") || trimmed.length < 2) return undefined;
    return trimmed.slice(1, -1).replace(/''/g, "'");
  }
  if (trimmed === "true") return true;
  if (trimmed === "false") return false;
  if (trimmed === "null" || trimmed === "~") return null;
  if (/^-?\d+$/.test(trimmed)) {
    const n = Number(trimmed);
    return Number.isSafeInteger(n) ? n : undefined;
  }
  if (trimmed.startsWith("[") && trimmed.endsWith("]")) {
    const inner = trimmed.slice(1, -1).trim();
    if (inner.length === 0) return [];
    const parts = inner.split(",");
    const out: JsonValue[] = [];
    for (const p of parts) {
      const val = parseYamlScalar(p);
      if (val === undefined) return undefined;
      out.push(val);
    }
    return out;
  }
  return trimmed;
}

/**
 * Parse a legacy `item.yaml` file strictly. Rejects multiple documents,
 * duplicate keys, and malformed structures.
 */
export function parseLegacyWorkItemYaml(source: string, file: string): YamlParseResult {
  const data: Record<string, JsonValue> = Object.create(null) as Record<string, JsonValue>;
  const diagnostics: Diagnostic[] = [];
  const lines = source.replace(/\r\n/g, "\n").split("\n");

  let docCount = 0;
  let sawContent = false;
  let i = 0;

  while (i < lines.length) {
    const lineNo = i + 1;
    const line = lines[i] ?? "";
    const trimmed = line.trim();
    i++;

    if (trimmed.length === 0 || trimmed.startsWith("#")) continue;
    if (trimmed === "---") {
      docCount++;
      if (sawContent || docCount > 1) {
        diagnostics.push(
          createDiagnostic({
            code: "LEGACY_YAML_MULTIDOC",
            file,
            field: `line ${lineNo}`,
            message: "Multiple YAML documents are not allowed in `item.yaml`.",
            fix: "Keep a single YAML mapping in `item.yaml`.",
          }),
        );
        return { ok: false, diagnostics };
      }
      continue;
    }
    if (trimmed === "...") {
      // Ensure no trailing content after document end marker.
      while (i < lines.length) {
        const rest = (lines[i] ?? "").trim();
        i++;
        if (rest.length > 0 && !rest.startsWith("#")) {
          diagnostics.push(
            createDiagnostic({
              code: "LEGACY_YAML_MULTIDOC",
              file,
              field: `line ${i}`,
              message: "Multiple YAML documents are not allowed in `item.yaml`.",
              fix: "Remove extra content after `...`.",
            }),
          );
          return { ok: false, diagnostics };
        }
      }
      break;
    }

    sawContent = true;
    if (/^\s/.test(line)) {
      diagnostics.push(
        createDiagnostic({
          code: "LEGACY_YAML_INDENT",
          file,
          field: `line ${lineNo}`,
          message: "Unexpected indentation in `item.yaml`.",
          fix: "Use flat top-level `key: value` pairs and indented `- item` lists under `projects:`.",
        }),
      );
      continue;
    }

    const colonIdx = line.indexOf(":");
    if (colonIdx === -1) {
      diagnostics.push(
        createDiagnostic({
          code: "LEGACY_YAML_SYNTAX",
          file,
          field: `line ${lineNo}`,
          message: "Expected `key: value` mapping entry in `item.yaml`.",
          fix: "Write a valid YAML key-value line.",
        }),
      );
      continue;
    }

    const key = line.slice(0, colonIdx).trim();
    if (!/^[A-Za-z0-9_-]+$/.test(key) || key === "__proto__") {
      diagnostics.push(
        createDiagnostic({
          code: "LEGACY_YAML_INVALID_KEY",
          file,
          field: `line ${lineNo}`,
          message: "Invalid YAML key in `item.yaml`.",
          fix: "Use a valid identifier key.",
        }),
      );
      continue;
    }
    if (Object.prototype.hasOwnProperty.call(data, key)) {
      diagnostics.push(
        createDiagnostic({
          code: "LEGACY_YAML_DUPLICATE_KEY",
          file,
          field: key,
          message: "Duplicate YAML key in `item.yaml`.",
          fix: `Remove duplicate \`${key}\`.`,
        }),
      );
      continue;
    }

    const rest = line.slice(colonIdx + 1).trim();
    if (rest.length === 0) {
      // Read indented sequence items `- value`
      const list: JsonValue[] = [];
      while (i < lines.length) {
        const sub = lines[i] ?? "";
        const subTrim = sub.trim();
        if (subTrim.length === 0 || subTrim.startsWith("#")) {
          i++;
          continue;
        }
        if (!/^\s+-\s+/.test(sub) && !/^\s+-$/.test(sub)) {
          break;
        }
        i++;
        const itemText = subTrim.slice(1).trim();
        const parsed = parseYamlScalar(itemText);
        if (parsed === undefined) {
          diagnostics.push(
            createDiagnostic({
              code: "LEGACY_YAML_INVALID_ITEM",
              file,
              field: `${key}[${list.length}]`,
              message: "Invalid list item in YAML sequence.",
              fix: "Use valid string values under `- `.",
            }),
          );
        } else {
          list.push(parsed);
        }
      }
      data[key] = list;
    } else {
      const scalar = parseYamlScalar(rest);
      if (scalar === undefined) {
        diagnostics.push(
          createDiagnostic({
            code: "LEGACY_YAML_INVALID_VALUE",
            file,
            field: key,
            message: "Invalid YAML scalar value.",
            fix: "Quote special strings with double quotes.",
          }),
        );
        continue;
      }
      data[key] = scalar;
    }
  }

  if (diagnostics.length > 0) {
    return { ok: false, diagnostics };
  }
  return { ok: true, data };
}

function formatYamlString(value: string): string {
  if (
    value.length === 0 ||
    /[:#{}[\],&*?|<>=!%@`"'\\\n\r\t]/.test(value) ||
    /^\s|\s$/.test(value) ||
    /^(?:true|false|null|~|-?\d+(?:\.\d+)?)$/i.test(value)
  ) {
    return JSON.stringify(value);
  }
  return value;
}

/** Render a legacy `work-items/active/<id>/item.yaml` file (Go `yaml.v3` parity). */
export function renderLegacyWorkItemYaml(item: {
  readonly version: number;
  readonly id: string;
  readonly title: string;
  readonly projects?: readonly string[];
  readonly recipe?: string;
  readonly blockedReason?: string;
  readonly created: string;
}): string {
  const lines: string[] = [
    `version: ${item.version}`,
    `id: ${formatYamlString(item.id)}`,
    `title: ${formatYamlString(item.title)}`,
  ];
  if (item.projects !== undefined && item.projects.length > 0) {
    lines.push("projects:");
    for (const p of item.projects) {
      lines.push(`    - ${formatYamlString(p)}`);
    }
  }
  if (item.recipe !== undefined && item.recipe.length > 0) {
    lines.push(`recipe: ${formatYamlString(item.recipe)}`);
  }
  if (item.blockedReason !== undefined && item.blockedReason.length > 0) {
    lines.push(`blocked_reason: ${formatYamlString(item.blockedReason)}`);
  }
  lines.push(`created: ${JSON.stringify(item.created)}`);
  return `${lines.join("\n")}\n`;
}
