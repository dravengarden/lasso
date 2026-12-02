// Unified CLI output helpers (clean table, canonical JSON, minimal YAML, and
// stderr-only status lines so stdout remains strictly machine-parseable).

import process from "node:process";
import { formatDiagnosticsJson, formatDiagnosticsText, type Diagnostic } from "../dsl/index.ts";

export type OutputFormat = "table" | "json" | "yaml";

export function parseOutputFormat(raw: string | undefined): OutputFormat {
  if (raw === undefined || raw === "" || raw === "table") return "table";
  if (raw === "json" || raw === "yaml") return raw;
  throw new Error(`unsupported --format ${JSON.stringify(raw)} (expected table, json, or yaml)`);
}

export function printJson(value: object | readonly object[]): void {
  process.stdout.write(`${JSON.stringify(value, null, 2)}\n`);
}

function padCell(text: string, width: number): string {
  return text.length >= width ? text : `${text}${" ".repeat(width - text.length)}`;
}

export function printTable(
  title: string,
  headers: readonly string[],
  rows: readonly (readonly string[])[],
): void {
  const widths = headers.map((h, col) => {
    let w = h.length;
    for (const r of rows) {
      const cell = r[col] ?? "";
      if (cell.length > w) w = cell.length;
    }
    return w;
  });

  const lines: string[] = [];
  if (title.length > 0) lines.push(title);
  lines.push(headers.map((h, i) => padCell(h, widths[i] ?? h.length)).join("  "));
  lines.push(widths.map((w) => "-".repeat(w)).join("  "));
  for (const row of rows) {
    lines.push(row.map((c, i) => padCell(c, widths[i] ?? c.length)).join("  "));
  }
  process.stdout.write(`${lines.join("\n")}\n`);
}

export function printDiagnostics(diagnostics: readonly Diagnostic[], format: OutputFormat): void {
  if (format === "json") {
    process.stdout.write(formatDiagnosticsJson(diagnostics));
  } else {
    process.stderr.write(`${formatDiagnosticsText(diagnostics)}\n`);
  }
}
