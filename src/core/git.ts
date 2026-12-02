// Safe, bounded Git subprocess wrapper built on `Bun.spawn`.
// - Never invokes a shell (always passes explicit `["git", ...args]`).
// - Drains stdout and stderr concurrently to prevent pipe deadlocks.
// - Supports streaming NUL-delimited (`-z`) byte records with per-record byte
//   caps and fatal UTF-8 decoding so non-UTF-8 paths fail closed cleanly.
// - Reaps child processes on timeout or abort.

import process from "node:process";

const MAX_STDERR_BYTES = 64 * 1024;
const DEFAULT_MAX_STDOUT_BYTES = 16 * 1024 * 1024;
const DEFAULT_MAX_RECORD_BYTES = 32 * 1024;
const DEFAULT_TIMEOUT_MS = 120_000;

const UTF8_FATAL = new TextDecoder("utf-8", { fatal: true });
const UTF8_LOSSY = new TextDecoder("utf-8", { fatal: false });

export interface GitRunOptions {
  readonly cwd?: string;
  readonly env?: Readonly<Record<string, string | undefined>>;
  readonly timeoutMs?: number;
  readonly maxStdoutBytes?: number;
}

export interface GitResult {
  readonly exitCode: number;
  readonly stdout: string;
  readonly stderr: string;
  readonly stdoutTruncated: boolean;
  readonly timedOut: boolean;
}

export interface GitNulStreamResult {
  readonly exitCode: number;
  readonly stderr: string;
  readonly timedOut: boolean;
  readonly overflowed: boolean;
  readonly nonUtf8: boolean;
}

async function readBoundedBytes(
  stream: ReadableStream<Uint8Array> | number | null | undefined,
  maxBytes: number,
): Promise<{ readonly bytes: Uint8Array; readonly truncated: boolean }> {
  if (stream === null || stream === undefined || typeof stream === "number") {
    return { bytes: new Uint8Array(0), truncated: false };
  }
  const reader = stream.getReader();
  const chunks: Uint8Array[] = [];
  let total = 0;
  let truncated = false;
  try {
    while (true) {
      const { done, value } = await reader.read();
      if (done) break;
      if (value === undefined || value.length === 0) continue;
      if (total < maxBytes) {
        const take = Math.min(value.length, maxBytes - total);
        chunks.push(take === value.length ? value : value.subarray(0, take));
        total += take;
        if (take < value.length) truncated = true;
      } else {
        truncated = true;
      }
    }
  } finally {
    reader.releaseLock();
  }
  const out = new Uint8Array(total);
  let offset = 0;
  for (const chunk of chunks) {
    out.set(chunk, offset);
    offset += chunk.length;
  }
  return { bytes: out, truncated };
}

function buildGitEnv(
  extra?: Readonly<Record<string, string | undefined>>,
): Record<string, string | undefined> {
  const env: Record<string, string | undefined> = {
    ...process.env,
    GIT_TERMINAL_PROMPT: "0",
    ...extra,
  };
  return env;
}

/** Run `git` with explicit arguments and return bounded stdout/stderr. */
export async function runGit(args: readonly string[], options?: GitRunOptions): Promise<GitResult> {
  const cmd =
    options?.cwd !== undefined && options.cwd.length > 0
      ? ["git", "-C", options.cwd, ...args]
      : ["git", ...args];

  const proc = Bun.spawn(cmd, {
    env: buildGitEnv(options?.env),
    stdin: "ignore",
    stdout: "pipe",
    stderr: "pipe",
  });

  let timedOut = false;
  const timeoutMs = options?.timeoutMs ?? DEFAULT_TIMEOUT_MS;
  const timer = setTimeout(() => {
    timedOut = true;
    try {
      proc.kill("SIGKILL");
    } catch {
      // already exited
    }
  }, timeoutMs);

  try {
    const [outRes, errRes, exitCode] = await Promise.all([
      readBoundedBytes(proc.stdout, options?.maxStdoutBytes ?? DEFAULT_MAX_STDOUT_BYTES),
      readBoundedBytes(proc.stderr, MAX_STDERR_BYTES),
      proc.exited,
    ]);
    return {
      exitCode,
      stdout: UTF8_LOSSY.decode(outRes.bytes),
      stderr: UTF8_LOSSY.decode(errRes.bytes),
      stdoutTruncated: outRes.truncated,
      timedOut,
    };
  } finally {
    clearTimeout(timer);
  }
}

/** Run `git` and return trimmed stdout or `null` on failure. */
export async function gitOut(
  cwd: string,
  args: readonly string[],
  options?: Omit<GitRunOptions, "cwd">,
): Promise<string | null> {
  const res = await runGit(args, { ...options, cwd });
  if (res.exitCode !== 0 || res.timedOut || res.stdoutTruncated) {
    return null;
  }
  return res.stdout.trim();
}

/** Check whether a Git ref exists in `cwd`. */
export async function gitRefExists(cwd: string, ref: string): Promise<boolean> {
  const res = await runGit(["show-ref", "--verify", "--quiet", ref], { cwd });
  return res.exitCode === 0 && !res.timedOut;
}

/** Return the current branch name in `cwd`, or `""` when detached. */
export async function gitCurrentBranch(cwd: string): Promise<string> {
  const out = await gitOut(cwd, ["symbolic-ref", "--quiet", "--short", "HEAD"]);
  return out ?? "";
}

/**
 * Decode raw bytes strictly as UTF-8. Returns `null` if invalid UTF-8 bytes
 * are present (preventing replacement-character path collisions).
 */
export function decodeStrictUtf8(bytes: Uint8Array): string | null {
  try {
    return UTF8_FATAL.decode(bytes);
  } catch {
    return null;
  }
}

/**
 * Stream NUL-delimited (`-z`) records from a `git` command with bounded memory.
 * - Enforces a per-record byte cap (`maxRecordBytes`) and total record cap.
 * - Passes raw `Uint8Array` records to `onRecord`; returning `false` stops early
 *   and reaps the child cleanly.
 */
export async function streamGitNulRecords(
  args: readonly string[],
  onRecord: (record: Uint8Array) => boolean | void,
  options?: GitRunOptions & {
    readonly maxRecordBytes?: number;
    readonly maxRecords?: number;
  },
): Promise<GitNulStreamResult> {
  const cmd =
    options?.cwd !== undefined && options.cwd.length > 0
      ? ["git", "-C", options.cwd, ...args]
      : ["git", ...args];
  const maxRecordBytes = options?.maxRecordBytes ?? DEFAULT_MAX_RECORD_BYTES;
  const maxRecords = options?.maxRecords ?? 500_000;

  const proc = Bun.spawn(cmd, {
    env: buildGitEnv(options?.env),
    stdin: "ignore",
    stdout: "pipe",
    stderr: "pipe",
  });

  let timedOut = false;
  let overflowed = false;
  let nonUtf8 = false;
  const timeoutMs = options?.timeoutMs ?? DEFAULT_TIMEOUT_MS;
  const timer = setTimeout(() => {
    timedOut = true;
    try {
      proc.kill("SIGKILL");
    } catch {
      // already exited
    }
  }, timeoutMs);

  const consumeStdout = async (): Promise<void> => {
    if (proc.stdout === null || proc.stdout === undefined || typeof proc.stdout === "number") {
      return;
    }
    const reader = proc.stdout.getReader();
    let pending = new Uint8Array(0);
    let recordCount = 0;

    try {
      while (true) {
        const { done, value } = await reader.read();
        if (done) break;
        if (value === undefined || value.length === 0) continue;

        let start = 0;
        for (let i = 0; i < value.length; i++) {
          if (value[i] === 0) {
            const partLen = i - start;
            if (pending.length + partLen > maxRecordBytes) {
              overflowed = true;
              try {
                proc.kill("SIGKILL");
              } catch {
                // ignore
              }
              return;
            }
            const rec = new Uint8Array(pending.length + partLen);
            if (pending.length > 0) rec.set(pending, 0);
            if (partLen > 0) rec.set(value.subarray(start, i), pending.length);
            pending = new Uint8Array(0);
            start = i + 1;

            recordCount++;
            if (recordCount > maxRecords) {
              overflowed = true;
              try {
                proc.kill("SIGKILL");
              } catch {
                // ignore
              }
              return;
            }
            if (decodeStrictUtf8(rec) === null) {
              nonUtf8 = true;
            }
            const keepGoing = onRecord(rec);
            if (keepGoing === false) {
              try {
                proc.kill("SIGKILL");
              } catch {
                // ignore
              }
              return;
            }
          }
        }

        const remLen = value.length - start;
        if (remLen > 0) {
          if (pending.length + remLen > maxRecordBytes) {
            overflowed = true;
            try {
              proc.kill("SIGKILL");
            } catch {
              // ignore
            }
            return;
          }
          const nextPending = new Uint8Array(pending.length + remLen);
          nextPending.set(pending, 0);
          nextPending.set(value.subarray(start), pending.length);
          pending = nextPending;
        }
      }

      if (pending.length > 0) {
        if (decodeStrictUtf8(pending) === null) {
          nonUtf8 = true;
        }
        onRecord(pending);
      }
    } finally {
      try {
        await reader.cancel();
      } catch {
        // ignore
      }
      reader.releaseLock();
    }
  };

  try {
    const [, errRes, exitCode] = await Promise.all([
      consumeStdout(),
      readBoundedBytes(proc.stderr, MAX_STDERR_BYTES),
      proc.exited,
    ]);
    return {
      exitCode,
      stderr: UTF8_LOSSY.decode(errRes.bytes),
      timedOut,
      overflowed,
      nonUtf8,
    };
  } finally {
    clearTimeout(timer);
  }
}
