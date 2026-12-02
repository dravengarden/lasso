import { describe, expect, test } from "bun:test";
import { inspectGitSource } from "../plugins/lasso-hooks/hooks/pre-tool-use-git.ts";
import { evaluatePreToolUsePayload } from "../plugins/lasso-hooks/hooks/pre-tool-use.ts";
import { shellReadOnly } from "../plugins/lasso-hooks/hooks/shell-read-only.ts";

describe("Lasso PreToolUse TypeScript hooks", () => {
  test("classifies read-only vs mutating shell commands accurately", () => {
    expect(shellReadOnly("git status && git log -n 5")).toBe(true);
    expect(shellReadOnly("git stash list")).toBe(true);
    expect(shellReadOnly("git stash show")).toBe(true);
    expect(shellReadOnly("git stash push")).toBe(false);
    expect(shellReadOnly("rg --pre=evil pattern")).toBe(false);
    expect(shellReadOnly("sort -o /tmp/out file.txt")).toBe(false);
    expect(shellReadOnly("sort -u file.txt")).toBe(true);
    expect(shellReadOnly("echo hi > /dev/null")).toBe(true);
    expect(shellReadOnly("echo hi > /tmp/out")).toBe(false);
    expect(shellReadOnly("echo $(whoami)")).toBe(false);
  });

  test("blocks high-risk Git and wrapper invocations while allowing safe forms", () => {
    expect(inspectGitSource("git pull --ff-only")).not.toBe(null);
    expect(inspectGitSource("sudo -u draven /usr/bin/git push --force origin main")).not.toBe(null);
    expect(inspectGitSource("git push origin +HEAD:main")).not.toBe(null);
    expect(inspectGitSource("git push origin :obsolete")).not.toBe(null);
    expect(inspectGitSource("git -c alias.nuke='reset --hard' nuke")).not.toBe(null);
    expect(inspectGitSource("bash -lc 'git reset --hard HEAD'")).not.toBe(null);
    expect(inspectGitSource("git reset --soft HEAD~1")).toBe(null);
    expect(inspectGitSource("git restore --staged file.txt")).toBe(null);
    expect(inspectGitSource("git restore file.txt")).not.toBe(null);
    expect(inspectGitSource("git clean -nd")).toBe(null);
    expect(inspectGitSource("git clean -fd")).not.toBe(null);
    expect(inspectGitSource("git stash list")).toBe(null);
    expect(inspectGitSource("git stash pop")).not.toBe(null);
  });

  test("normalizes Grok/Claude/Codex tool envelopes in combined hook", () => {
    const reason = evaluatePreToolUsePayload({
      toolName: "run_terminal_command",
      toolInput: { command: "git push --force origin main" },
    });
    expect(reason).not.toBe(null);
    expect(reason ?? "").toContain("Force-push");

    const allowed = evaluatePreToolUsePayload({
      toolName: "run_terminal_command",
      toolInput: { command: "git status" },
    });
    expect(allowed).toBe(null);
  });
});
