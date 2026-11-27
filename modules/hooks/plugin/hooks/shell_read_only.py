"""Classify shell commands that cannot mutate a Lasso checkout."""

from __future__ import annotations

import os
import re


ASSIGNMENT = re.compile(r"[A-Za-z_][A-Za-z0-9_]*=.*", re.DOTALL)
SHELL_PUNCTUATION = ";&|()<>\n"
SHELL_BOUNDARY = frozenset(";&|()\n")
GENERIC_READ_ONLY = frozenset(
    {
        "[",
        "basename",
        "cat",
        "cmp",
        "cut",
        "date",
        "df",
        "diff",
        "dirname",
        "du",
        "echo",
        "file",
        "free",
        "grep",
        "head",
        "hostname",
        "id",
        "jq",
        "ls",
        "pgrep",
        "printenv",
        "printf",
        "ps",
        "pwd",
        "readlink",
        "realpath",
        "rg",
        "sha256sum",
        "sort",
        "ss",
        "stat",
        "tail",
        "test",
        "tree",
        "tr",
        "type",
        "uname",
        "uniq",
        "wc",
        "which",
        "whoami",
    }
)
GIT_READ_ONLY = frozenset(
    {
        "blame",
        "cat-file",
        "check-attr",
        "check-ignore",
        "count-objects",
        "describe",
        "diff",
        "diff-index",
        "diff-tree",
        "fetch",
        "for-each-ref",
        "grep",
        "help",
        "log",
        "ls-files",
        "ls-remote",
        "ls-tree",
        "merge-base",
        "name-rev",
        "rev-list",
        "rev-parse",
        "shortlog",
        "show",
        "show-ref",
        "status",
        "version",
        "whatchanged",
    }
)


SORT_READ_ONLY_SHORT = frozenset("bdfgiMhnRrVucCz")
SORT_READ_ONLY_LONG = frozenset(
    {
        "--ignore-leading-blanks",
        "--dictionary-order",
        "--ignore-case",
        "--general-numeric-sort",
        "--human-numeric-sort",
        "--ignore-nonprinting",
        "--month-sort",
        "--numeric-sort",
        "--random-sort",
        "--reverse",
        "--version-sort",
        "--unique",
        "--check",
        "--zero-terminated",
        "--stable",
    }
)
TREE_READ_ONLY_SHORT = frozenset("adfghipqsuxACDFN")
TREE_READ_ONLY_VALUE_SHORT = frozenset({"-L", "-I", "-P"})


def strip_shell_comments_and_continuations(source: str) -> str:
    """Normalize Bash backslash-newline continuations and `#` comments.

    Preserves command-ending newlines even when a comment ends with a trailing
    backslash (Bash never treats `\\` inside a `#` comment as a continuation).
    """
    out: list[str] = []
    in_single = False
    in_double = False
    at_word_start = True
    i = 0
    n = len(source)
    while i < n:
        ch = source[i]
        if in_single:
            out.append(ch)
            if ch == "'":
                in_single = False
            i += 1
            continue
        if in_double:
            if ch == "\\" and i + 1 < n:
                nxt = source[i + 1]
                if nxt == "\n":
                    i += 2
                    continue
                out.append(ch)
                out.append(nxt)
                i += 2
                continue
            out.append(ch)
            if ch == '"':
                in_double = False
            i += 1
            continue
        if ch == "\\" and i + 1 < n:
            nxt = source[i + 1]
            if nxt == "\n":
                i += 2
                continue
            out.append(ch)
            out.append(nxt)
            at_word_start = False
            i += 2
            continue
        if ch == "#" and at_word_start:
            while i < n and source[i] != "\n":
                i += 1
            if i < n and source[i] == "\n":
                out.append("\n")
                at_word_start = True
                i += 1
            continue
        out.append(ch)
        if ch == "'":
            in_single = True
            at_word_start = False
        elif ch == '"':
            in_double = True
            at_word_start = False
        elif ch in " \t\r\n;&|()<>":
            at_word_start = True
        else:
            at_word_start = False
        i += 1
    return "".join(out)


def shell_tokens(command: str) -> list[tuple[str, bool]] | None:
    """Lex a Bash command into `(token, is_operator)` pairs.

    Preserves quoting so quoted literals such as `"<"` or `">"` are never
    confused with shell redirection or command-boundary operators.
    """
    cleaned = strip_shell_comments_and_continuations(command)
    tokens: list[tuple[str, bool]] = []
    current: list[str] = []
    has_word = False
    in_single = False
    in_double = False
    i = 0
    n = len(cleaned)

    def flush_word() -> None:
        nonlocal has_word
        if has_word:
            tokens.append(("".join(current), False))
            current.clear()
            has_word = False

    while i < n:
        ch = cleaned[i]
        if in_single:
            if ch == "'":
                in_single = False
            else:
                current.append(ch)
            i += 1
            continue
        if in_double:
            if ch == "\\" and i + 1 < n:
                nxt = cleaned[i + 1]
                if nxt in {'"', "\\", "$", "`"}:
                    current.append(nxt)
                else:
                    current.append(ch)
                    current.append(nxt)
                i += 2
                continue
            if ch == '"':
                in_double = False
            else:
                current.append(ch)
            i += 1
            continue
        if ch in " \t\r":
            flush_word()
            i += 1
            continue
        if ch == "\\":
            if i + 1 >= n:
                return None
            current.append(cleaned[i + 1])
            has_word = True
            i += 2
            continue
        if ch == "'":
            in_single = True
            has_word = True
            i += 1
            continue
        if ch == '"':
            in_double = True
            has_word = True
            i += 1
            continue
        if ch in SHELL_PUNCTUATION:
            flush_word()
            if ch == "\n":
                tokens.append(("\n", True))
                i += 1
                continue
            if i + 1 < n and cleaned[i : i + 2] in {"&&", "||", ";;", ">>", "<<", "<&", ">&", "&>", ">|"}:
                tokens.append((cleaned[i : i + 2], True))
                i += 2
                continue
            tokens.append((ch, True))
            i += 1
            continue
        current.append(ch)
        has_word = True
        i += 1
    if in_single or in_double:
        return None
    flush_word()
    return tokens


def shell_words(command: str) -> list[str] | None:
    tokens = shell_tokens(command)
    if tokens is None:
        return None
    return [word for word, _ in tokens]


def git_read_only(words: list[str]) -> bool:
    index = 1
    options_with_values = {"-C", "-c", "--config-env", "--git-dir", "--namespace", "--work-tree"}
    while index < len(words):
        word = words[index]
        if word in options_with_values:
            index += 2
            continue
        if any(word.startswith(f"{option}=") for option in options_with_values if option.startswith("--")):
            index += 1
            continue
        if word in {"--bare", "--literal-pathspecs", "--no-optional-locks", "--no-replace-objects"}:
            index += 1
            continue
        if word in {"--help", "--version"}:
            return index == len(words) - 1
        break
    if index >= len(words):
        return True
    subcommand = words[index]
    arguments = words[index + 1 :]
    if subcommand == "fetch":
        return "--update-head-ok" not in arguments and not any(
            ":" in argument for argument in arguments if not argument.startswith("--")
        )
    if subcommand in GIT_READ_ONLY:
        return not any(
            argument == "--output" or argument.startswith("--output=")
            for argument in arguments
        )
    if subcommand == "stash":
        return (
            len(arguments) >= 1
            and arguments[0] in {"list", "show"}
            and not any(
                argument == "--output" or argument.startswith("--output=")
                for argument in arguments[1:]
            )
        )
    if subcommand == "worktree":
        return not arguments or arguments[0] == "list"
    if subcommand == "remote":
        return not arguments or arguments[0] in {"-v", "get-url", "show"}
    if subcommand == "reflog":
        return not arguments or arguments[0] == "show"
    if subcommand == "tag":
        return not arguments or any(argument in {"-l", "--list"} for argument in arguments)
    if subcommand == "branch":
        listing = {
            "-a", "-r", "-v", "-vv", "--contains", "--format", "--list",
            "--merged", "--no-contains", "--no-merged", "--points-at", "--show-current",
        }
        return not arguments or any(argument.split("=", 1)[0] in listing for argument in arguments)
    return False


def simple_command_read_only(words: list[str]) -> bool:
    while words and ASSIGNMENT.fullmatch(words[0]):
        words = words[1:]
    if not words:
        return True
    if os.path.basename(words[0]) != words[0]:
        return False
    command = words[0]
    if command == "git":
        return git_read_only([command, *words[1:]])
    if command == "command":
        return len(words) >= 2 and words[1] in {"-v", "-V"}
    if command not in GENERIC_READ_ONLY:
        return False
    if command == "rg" and any(word == "--pre" or word.startswith("--pre=") for word in words[1:]):
        return False
    if command == "sort":
        index = 1
        while index < len(words):
            word = words[index]
            if word == "--":
                break
            if word == "-":
                index += 1
                continue
            if word.startswith("--"):
                if word not in SORT_READ_ONLY_LONG:
                    return False
                index += 1
                continue
            if word.startswith("-"):
                flags = word[1:]
                if flags in {"k", "t"}:
                    if index + 1 >= len(words):
                        return False
                    index += 2
                    continue
                if flags.startswith(("k", "t")) and len(flags) > 1:
                    index += 1
                    continue
                if not flags or any(ch not in SORT_READ_ONLY_SHORT for ch in flags):
                    return False
                index += 1
                continue
            index += 1
        return True
    if command == "tree":
        index = 1
        while index < len(words):
            word = words[index]
            if word == "--":
                break
            if word.startswith("--"):
                if word not in {"--noreport", "--dirsfirst", "--gitignore"}:
                    return False
                index += 1
                continue
            if word.startswith("-") and word != "-":
                if word in TREE_READ_ONLY_VALUE_SHORT:
                    if index + 1 >= len(words):
                        return False
                    index += 2
                    continue
                flags = word[1:]
                if not flags or any(ch not in TREE_READ_ONLY_SHORT for ch in flags):
                    return False
                index += 1
                continue
            index += 1
        return True
    return True


def shell_read_only(command: str) -> bool:
    if "$(" in command or "`" in command:
        return False
    tokens = shell_tokens(command)
    if tokens is None:
        return False
    current: list[str] = []
    index = 0
    while index < len(tokens):
        word, is_op = tokens[index]
        if is_op and word in {"<", ">", ">>", "<&", ">&"}:
            if current and current[-1].isdigit():
                current.pop()
            if index + 1 >= len(tokens):
                return False
            target, target_is_op = tokens[index + 1]
            if target_is_op:
                return False
            if word == "<":
                index += 2
                continue
            if word in {"<&", ">&"} and (target.isdigit() or target == "-"):
                index += 2
                continue
            if word in {">", ">>"} and target == "/dev/null":
                index += 2
                continue
            return False
        if is_op and ("<" in word or ">" in word):
            return False
        if is_op and word and all(character in SHELL_BOUNDARY for character in word):
            if not simple_command_read_only(current):
                return False
            current = []
        else:
            current.append(word)
        index += 1
    return simple_command_read_only(current)
