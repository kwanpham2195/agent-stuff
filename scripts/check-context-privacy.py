#!/usr/bin/env python3
"""Check workspace records for private data."""

import argparse
from fnmatch import fnmatchcase
import os
from pathlib import Path
import re
import subprocess
import sys

CHECK_VERSION = 1
SCHEMA_VERSION = 1
MAX_BYTES = 1_000_000
ALLOW_MARKER = "privacy-check: allow"

RULES = {
    "posix-path": re.compile(
        r"""(?:^|[\s`"'‘’“”*_&\[(=:{,;<>|])"""
        r"/(?:Users|home|root|private|tmp|Volumes|mnt|opt|etc|srv|run|media|workspace|Library|Applications"
        r"|var/(?:folders|private|tmp|log|lib)|usr/(?:local|bin|sbin|lib))"
        r"""/(?=[^\s<>`"'‘’“”*)\]])"""
    ),
    "home-path": re.compile(r"(?:~/|\$(?:HOME\b|\{HOME\}))"),
    "windows-path": re.compile(
        r"(?<![\w/])(?:[a-z]:|%(?:USERPROFILE|APPDATA|LOCALAPPDATA|HOMEPATH|TEMP|TMP)%"
        r"|%HOMEDRIVE%%HOMEPATH%)[\\/][^\s]", re.I,
    ),
    "file-link": re.compile(r"\bfile://", re.I),
    "thread-link": re.compile(
        r"\b(?:[\w.+-]+-)?(?:thread|session|conversation)s?://"
        r"|\b(?:t3|codex|claude)://(?:threads?|sessions?|conversations?|chat)/"
        r"|\bhttps?://(?:(?:chatgpt\.com|chat\.openai\.com)/(?:c|share)"
        r"|claude\.ai/(?:chat|share)"
        r"|[^/\s]+/(?:threads?|sessions?|conversations?))/"
        r"|\bhttps?://claude\.ai/code/session[_/-]",
        re.I,
    ),
    "harness-path": re.compile(r"(?<![\w.-])\.(?:agents|claude|codex|cursor|opencode|pi|t3)(?![\w-]|\.\w)"),
    "secret": re.compile(
        r"-----BEGIN [A-Z ]*PRIVATE KEY-----"
        r"|\b(?:gh[pousr]_[A-Za-z0-9]{20,}|github_pat_[A-Za-z0-9_]{20,}"
        r"|(?:AKIA|ASIA)[A-Z0-9]{16}|(?:sk-|xox[baprs]-)[A-Za-z0-9_-]{16,}"
        r"|(?:glpat-|npm_|sk_(?:live|test)_)[A-Za-z0-9_-]{12,}"
        r"|AIza[A-Za-z0-9_-]{35})\b"
        r"|\beyJ[A-Za-z0-9_-]{6,}\.[A-Za-z0-9_-]{6,}\.[A-Za-z0-9_-]{8,}\b"
        r"|\bBearer\s+[A-Za-z0-9._~+/=-]{8,}"
        r"""|\b(?:[a-z0-9]+[_-]){0,4}(?:password|passwd|(?:client)?secret|(?:api|auth|access|refresh)?token|(?:api|access|private)[_-]?key)"""
        r"""(?:[_-](?:token|key|access|secret)){0,3}\b["']?\s*[:=]\s*"""
        r"""(?:["'][A-Za-z0-9_+./@=-]{12,}["']|["']?(?=[A-Za-z0-9_+./@=-]{8,})"""
        r"""(?=[A-Za-z0-9_+./@=-]*[a-z])[A-Za-z0-9_+./@=-]*[0-9_+/@=-][A-Za-z0-9_+./@=-]*)"""
        r"|\b[a-z][a-z0-9+.-]*://[^/\s:@]*:[^/\s@]+@",
        re.I,
    ),
}
RAW_EVIDENCE = re.compile(r"(?:^|/)evidence/[^/]+/raw/")


def git(*args, optional=False):
    result = subprocess.run(
        ["git", "--no-replace-objects", "--literal-pathspecs", *args],
        stdout=subprocess.PIPE, stderr=subprocess.PIPE,
    )
    if result.returncode:
        if optional and result.returncode == 1:
            return None
        raise ValueError(f"Git could not {args[0]}")
    return result.stdout


def blob(revision, path):
    # Distinguish a missing optional file from an unreadable object.
    object_id = git("rev-parse", "--verify", "--quiet", f"{revision}:{path}", optional=True)
    if object_id is None:
        return b""
    return git("cat-file", "blob", object_id.decode().strip())


def paths(output):
    return (os.fsdecode(path) for path in output.split(b"\0") if path)


def frontmatter(data):
    lines = data.decode("utf-8", errors="replace").lstrip("\ufeff").splitlines()
    if not lines or lines[0] != "---":
        return {}
    fields = {}
    for number, line in enumerate(lines[1:], 2):
        if line == "---":
            return fields
        match = re.fullmatch(r"[ \t]*(shared|schema|min_check_version)[ \t]*:[ \t]*([^#]*)(?:#.*)?", line, re.I)
        if match:
            key, value = match.groups()
            key = key.lower()
            fields[key] = (number, "" if key == "shared" and key in fields else value.strip())
    return {}


def is_shared(fields):
    return fields.get("shared", (0, ""))[1] == "true"


def invalid_shared(fields):
    return "shared" in fields and fields["shared"][1] not in ("true", "false")


def version_findings(fields):
    for key, predicate in (
        ("schema", lambda version: version == SCHEMA_VERSION),
        ("min_check_version", lambda version: version <= CHECK_VERSION),
    ):
        number, value = fields.get(key, (1, ""))
        if not re.fullmatch(r"[0-9]{1,9}", value) or not predicate(int(value)):
            yield "index.md", number, key, f"requires supported {key}"


def check_text(path, number, line):
    matched = [name for name, pattern in RULES.items() if pattern.search(line)]
    excerpt = "[redacted]" if "secret" in matched else line.strip()[:120]
    for name in matched:
        yield path, number, name, excerpt


def check_file(path, data, allowlist):
    yield from check_text(path, 1, path)
    allowed = any(fnmatchcase(path, pattern) for pattern in allowlist)
    if not allowed:
        if RAW_EVIDENCE.search(path):
            yield path, 1, "raw-evidence", "tracked raw evidence"
        if b"\0" in data:
            yield path, 1, "binary", "contains a NUL byte"
        if len(data) > MAX_BYTES:
            yield path, 1, "large", f"{len(data)} bytes exceeds {MAX_BYTES}"
    yield from check_lines(path, data)


def check_lines(path, data):
    for number, line in enumerate(data.decode("utf-8", errors="replace").splitlines(), 1):
        if ALLOW_MARKER not in line:
            yield from check_text(path, number, line)


def scan(fields, read_file, read_names, allow):
    if invalid_shared(fields):
        yield "index.md", fields["shared"][0], "shared", "use true or false"
    elif is_shared(fields):
        yield from version_findings(fields)
    allowlist = [
        line.strip() for line in allow.decode("utf-8").splitlines()
        if line.strip() and not line.lstrip().startswith("#")
    ]
    for path in read_names():
        yield from check_file(path, read_file(path), allowlist)


def outgoing_ranges(updates):
    for line in updates:
        _, local_oid, _, remote_oid = line.split()
        if not all(re.fullmatch(r"(?:[0-9a-f]{40}|[0-9a-f]{64})", oid)
                   for oid in (local_oid, remote_oid)):
            raise ValueError("invalid object ID in pre-push input")
        if not local_oid.strip("0"):
            continue
        revisions = [local_oid]
        if remote_oid.strip("0") and git("rev-parse", "--verify", "--quiet",
                                        f"{remote_oid}^{{commit}}", optional=True):
            revisions.append(f"^{remote_oid}")
        yield from git("rev-list", *revisions).decode().splitlines()


def changed_in_commit(commit):
    return dict.fromkeys(paths(git(
        "diff-tree", "--root", "-m", "-r", "--no-commit-id",
        "--no-renames", "--diff-filter=AMT", "--name-only", "-z", commit,
    )))


def pushed_findings():
    scanned = set()
    for commit in outgoing_ranges(sys.stdin):
        if commit not in scanned:
            scanned.add(commit)
            message = git("show", "--no-notes", "--no-show-signature", "-s", "--format=%B", commit)
            yield from check_lines(f"commit/{commit}/message", message)
            yield from scan(frontmatter(blob(commit, "index.md")),
                            lambda path: blob(commit, path),
                            lambda: changed_in_commit(commit),
                            blob(commit, ".privacy-allow"))


def worktree_file(path):
    file = Path(path)
    if file.is_symlink():
        return os.fsencode(os.readlink(file))
    if file.is_dir():
        raise ValueError(f"expected a file: {path}")
    return file.read_bytes()


def run(args):
    if args.push:
        yield from pushed_findings()
        return

    if args.staged:
        fields = frontmatter(blob("", "index.md"))
        if args.shared_only and not (is_shared(fields) or invalid_shared(fields)):
            if not is_shared(frontmatter(blob("HEAD", "index.md"))):
                return
        yield from scan(fields, lambda path: blob("", path), lambda: paths(git(
            "diff", "--cached", "--no-ext-diff", "--no-renames",
            "--diff-filter=AMT", "--name-only", "-z",
        )), blob("", ".privacy-allow"))
        return

    def names():
        if args.all:
            # Deleted worktree files have no content to review.
            return (path for path in paths(git("ls-files", "-z", "--cached"))
                    if os.path.lexists(path))
        return args.paths

    def read_file(path):
        if path == "index.md" and not os.path.lexists(path) and path not in args.paths:
            return b""
        return worktree_file(path)

    yield from scan(frontmatter(read_file("index.md")), read_file, names, blob("HEAD", ".privacy-allow"))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    mode = parser.add_mutually_exclusive_group()
    mode.add_argument("--staged", action="store_true", help="check staged Git blobs")
    mode.add_argument("--push", action="store_true", help="check outgoing commits from ref updates on stdin")
    mode.add_argument("--all", action="store_true", help="check tracked files in the working tree")
    parser.add_argument("--shared-only", action="store_true", help=argparse.SUPPRESS)
    parser.add_argument("paths", nargs="*", help="files to check")
    args = parser.parse_args()
    if bool(args.paths) == bool(args.staged or args.push or args.all):
        parser.error("choose --staged, --push, --all or explicit paths")
    if args.shared_only and not args.staged:
        parser.error("--shared-only requires --staged")

    try:
        root = os.fsdecode(git("rev-parse", "--show-toplevel")).rstrip("\n")
        args.paths = [os.path.relpath(path, root) for path in args.paths]
        if any(path == ".." or path.startswith("../") for path in args.paths):
            parser.error("explicit paths must be inside the repository")
        os.chdir(root)

        failed = False
        for path, number, rule, excerpt in run(args):
            if RULES["secret"].search(path):
                path = "[redacted filename]"
            print(f"{path}:{number}: {rule}: {excerpt}")
            failed = True
        return int(failed)
    except (OSError, ValueError) as error:
        parser.exit(2, f"{parser.prog}: {error}\n")


if __name__ == "__main__":
    sys.exit(main())
