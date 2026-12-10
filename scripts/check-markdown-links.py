"""Check Markdown links in the checkout and in a scratch synced stage."""

from __future__ import annotations

import os
import re
import shutil
import subprocess
import sys
from functools import lru_cache
from html.parser import HTMLParser
from pathlib import Path
from tempfile import TemporaryDirectory
from urllib.parse import unquote, urlsplit

try:
    from markdown_it import MarkdownIt
except ModuleNotFoundError:
    sys.exit("Missing Markdown parser. Run python3 -m pip install markdown-it-py.")

ROOT = Path(__file__).resolve().parents[1]
MARKDOWN = MarkdownIt().enable("table").enable("strikethrough")
EXTERNAL_SKILLS = {
    Path("skills/agent-browser/SKILL.md"),
    Path("skills/technical-writing/SKILL.md"),
    Path("skills/writing-guidelines/SKILL.md"),
}
SYNCED_ROOTS = (
    "AGENTS.md",
    "model-policy.yaml",
    "context/templates",
    "scripts/find-sessions.py",
    "skills",
)
TEMPLATE_LINKS = {
    (Path("context/templates/workspace.md"), ".agents/workspace/decisions.md"),
    (Path("context/templates/workspace.md"), "AGENTS.local.md"),
    (Path("skills/product-description/references/README-template.md"), "glossary.md"),
    (
        Path("skills/product-description/references/document-template.md"),
        "assets/{feature}-states.png",
    ),
}
FRONTMATTER = re.compile(r"\A---\n.*?\n---(?:\n|$)", re.DOTALL)


class HtmlLinks(HTMLParser):
    def __init__(self):
        super().__init__()
        self.anchors = set()
        self.links = []

    def handle_starttag(self, tag, attrs):
        attrs = dict(attrs)
        anchor = attrs.get("id") or (attrs.get("name") if tag == "a" else None)
        if anchor:
            self.anchors.add(anchor)
        target = {"a": "href", "img": "src"}.get(tag)
        if target and attrs.get(target):
            self.links.append(attrs[target])


@lru_cache(maxsize=None)
def markdown(path):
    source = path.read_text(encoding="utf-8-sig")
    frontmatter = FRONTMATTER.match(source)
    offset = source[: frontmatter.end()].count("\n") if frontmatter else 0
    if frontmatter:
        source = source[frontmatter.end() :]
    return MARKDOWN.parse(source), offset


@lru_cache(maxsize=None)
def anchors(path):
    html = HtmlLinks()
    if path.suffix.lower() in {".html", ".htm"}:
        html.feed(path.read_text(encoding="utf-8"))
        return html.anchors

    headings = set()
    tokens, _ = markdown(path)
    for index, token in enumerate(tokens):
        if token.type == "heading_open":
            title = "".join(
                part.content if part.type != "softbreak" else " "
                for part in tokens[index + 1].children
                if part.type in {"text", "code_inline", "softbreak"}
            )
            base = re.sub(r"[^\w -]", "", title.lower()).replace(" ", "-")
            slug = base
            duplicate = 1
            while slug in headings:
                slug = f"{base}-{duplicate}"
                duplicate += 1
            headings.add(slug)
        for part in token.children or [token]:
            if part.type in {"html_inline", "html_block"}:
                html.feed(part.content)
    return headings | html.anchors


def links(path):
    tokens, offset = markdown(path)
    for token in tokens:
        if token.map is None:
            continue
        html = HtmlLinks()
        line = token.map[0] + offset + 1
        for part in token.children or [token]:
            if part.type == "link_open":
                yield line, part.attrGet("href")
            elif part.type == "image":
                yield line, part.attrGet("src")
            elif part.type in {"html_inline", "html_block"}:
                html.feed(part.content)
        for target in html.links:
            yield line, target


def check_links(root, paths):
    broken = 0
    for path in paths:
        name = path.relative_to(root)
        for line, target in links(path):
            url = urlsplit(target)
            if url.scheme or url.netloc:
                continue
            relative = unquote(url.path)
            if relative.startswith("/"):
                destination = (root / relative.lstrip("/")).resolve()
            else:
                destination = (path.parent / relative).resolve() if relative else path
            reference = f"{name}:{line}: {target}"
            if not destination.is_relative_to(root):
                print(f"{reference} leaves the tree")
            elif not destination.exists():
                if (
                    not url.fragment
                    and destination.relative_to(root) in EXTERNAL_SKILLS
                ):
                    print(f"External skill: {reference}")
                    continue
                if (name, unquote(target)) in TEMPLATE_LINKS:
                    print(f"Generated template target: {reference}")
                    continue
                print(f"{reference} has no destination")
            elif url.fragment and destination.suffix.lower() in {
                ".md",
                ".html",
                ".htm",
            }:
                if unquote(url.fragment) in anchors(destination):
                    continue
                print(f"{reference} has no matching anchor")
            else:
                continue
            broken += 1
    print(f"{len(paths)} Markdown files checked, {broken} broken links")
    return broken == 0


def stage_scratch_install(root: Path, dest: Path) -> None:
    dest.mkdir(parents=True, exist_ok=True)
    for rel in SYNCED_ROOTS:
        src = root / rel
        if not src.exists():
            continue
        target = dest / rel
        target.parent.mkdir(parents=True, exist_ok=True)
        if src.is_dir():
            shutil.copytree(src, target, symlinks=True, dirs_exist_ok=True)
        else:
            shutil.copy2(src, target)


def main():
    sources = subprocess.check_output(
        [
            "git",
            "ls-files",
            "-z",
            "--cached",
            "--others",
            "--exclude-standard",
            "--",
            "*.md",
        ],
        cwd=ROOT,
    )
    paths = sorted({ROOT / os.fsdecode(name) for name in sources.split(b"\0") if name})
    print("Checking links in the repository", flush=True)
    repo_ok = check_links(ROOT, [path for path in paths if path.is_file()])

    with TemporaryDirectory(prefix="agent-stuff-") as scratch_home:
        print("Checking links in a scratch install", flush=True)
        installed = Path(scratch_home).resolve() / ".agents"
        stage_scratch_install(ROOT, installed)
        installed_ok = check_links(installed, sorted(installed.rglob("*.md")))

    return 0 if repo_ok and installed_ok else 1


if __name__ == "__main__":
    sys.exit(main())
