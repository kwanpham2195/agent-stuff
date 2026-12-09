#!/usr/bin/env python3
"""Show what changed upstream in the paths that wrapped skills load.

Usage: upstream-diff.py <repository> [--to REV] [--patch] [--check]

--check only confirms that every wrapped path exists at the pinned revision, and that a wrapper of a
single upstream SKILL.md keeps that file's frontmatter word for word.
"""

from __future__ import annotations

import argparse
import fnmatch
import json
import re
import subprocess
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
PINS = ROOT / "skills" / "references" / "upstream-pins.json"
CHECKOUT = ROOT / "skills" / "librarian" / "checkout.sh"
UPSTREAM_LINE = re.compile(r"^Upstream: `([^`]+)`((?: · `[^`]+`)+)\s*$", re.MULTILINE)


def wrapped_paths(repository: str) -> dict[str, list[str]]:
    """Map each wrapper skill name to the upstream paths it loads from `repository`."""
    found: dict[str, list[str]] = {}
    for skill in sorted((ROOT / "skills").glob("*/SKILL.md")):
        match = UPSTREAM_LINE.search(skill.read_text(encoding="utf-8"))
        if match and match.group(1) == repository:
            found[skill.parent.name] = re.findall(r"`([^`]+)`", match.group(2))
    return found


def frontmatter(text: str) -> str:
    """Return the YAML frontmatter block of a SKILL.md, or an empty string."""
    return text[: text.index("\n---", 4) + 4] if text.startswith("---\n") else ""


def git(checkout: str, *args: str) -> str:
    return subprocess.run(
        ["git", "-C", checkout, *args], check=True, capture_output=True, text=True
    ).stdout


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("repository")
    parser.add_argument(
        "--to", help="target revision; default is the upstream default branch"
    )
    parser.add_argument("--patch", action="store_true", help="print the full diff")
    parser.add_argument(
        "--check", action="store_true", help="only check paths at the pin"
    )
    args = parser.parse_args()

    pins = json.loads(PINS.read_text(encoding="utf-8"))
    pin = pins.get(args.repository)
    if not pin:
        print(
            f"No pin for {args.repository} in {PINS.relative_to(ROOT)}", file=sys.stderr
        )
        return 1
    wrappers = wrapped_paths(args.repository)
    if not wrappers:
        print(f"No wrapped skills load {args.repository}", file=sys.stderr)
        return 1

    checkout = (
        subprocess.run(
            ["bash", str(CHECKOUT), args.repository, "--path-only", "--force-update"],
            check=True,
            capture_output=True,
            text=True,
        )
        .stdout.strip()
        .splitlines()[-1]
    )
    if subprocess.run(
        ["git", "-C", checkout, "cat-file", "-e", f"{pin}^{{commit}}"]
    ).returncode:
        git(checkout, "fetch", "origin", pin)

    files = git(checkout, "ls-tree", "-r", "--name-only", pin).splitlines()
    missing = [
        f"{name}: {path}"
        for name, paths in wrappers.items()
        for path in paths
        if not any(
            f == path or f.startswith(path) or fnmatch.fnmatch(f, path) for f in files
        )
    ]
    for name, paths in wrappers.items():
        if (
            len(paths) == 1
            and paths[0].endswith("SKILL.md")
            and not any(m.startswith(f"{name}: ") for m in missing)
        ):
            upstream = git(checkout, "show", f"{pin}:{paths[0]}")
            local = (ROOT / "skills" / name / "SKILL.md").read_text(encoding="utf-8")
            if frontmatter(upstream) != frontmatter(local):
                missing.append(f"{name}: frontmatter differs from {paths[0]}")
    for line in missing:
        print(f"At pin {pin[:12]}: {line}", file=sys.stderr)
    if missing:
        return 1
    if args.check:
        print(f"OK: {len(wrappers)} wrappers resolve at {args.repository}@{pin[:12]}")
        return 0

    target = args.to or git(checkout, "rev-parse", "origin/HEAD").strip()
    pathspecs = sorted({path for paths in wrappers.values() for path in paths})
    print(f"{args.repository}: {pin[:12]}..{target[:12]}")
    stat = git(checkout, "diff", "--stat", pin, target, "--", *pathspecs)
    print(stat or "No changes in wrapped paths.")
    if args.patch and stat:
        print(git(checkout, "diff", pin, target, "--", *pathspecs))
    return 0


if __name__ == "__main__":
    sys.exit(main())
