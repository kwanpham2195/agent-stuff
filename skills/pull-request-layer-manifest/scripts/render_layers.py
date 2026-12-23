#!/usr/bin/env python3
"""Render a validated pull request layer manifest as a visual-explainer page for a chat host.

Usage:
  python3 render_layers.py [--repo DIR] [--link-host HOST] [--max-lines 300] manifest.json \
    > layers.src.html
  node <visual-explainer>/kit/render.mjs layers.src.html -o layers.html --no-check

Run it in a checkout that has the manifest's `baseSha` and `headSha` commits, after
`validate_manifest.py` accepts the manifest. It reads the diff with the validator's own Git options,
so the line counts and the coverage mark match the validator. It writes a kit page source with
`data-surface="chat"`; the kit's renderer inlines the styles and scripts.

The page opens on an overview and shows one layer at a time. Without scripts, or in print, every
layer shows in reading order. Each change comes with the unchanged lines around it, read from the
head commit.

File and line links use GitHub's URL format. They appear only when the host in the manifest's
`prUrl` is `--link-host` (default `github.com`), such as a GitHub Enterprise host, so the page never
links to a server nobody named.
"""

from __future__ import annotations

import argparse
import difflib
import html
import json
import re
import sys
from pathlib import Path
from urllib.parse import quote

sys.path.insert(0, str(Path(__file__).resolve().parent))
from validate_manifest import (  # noqa: E402
    HEADER,
    Invalid,
    check_coverage,
    claims_of,
    git,
    parse_diff,
)

IMPACT_CHIP = {"major": "risk", "minor": "warn"}
CONTEXT = 3  # unchanged lines shown on each side of a change
PAGE_LINES = (
    1500  # changed lines on the whole page, so it stays within a chat host's size limit
)
HUNK_AT = re.compile(rb"^@@ -\d+(?:,\d+)? \+(\d+)(?:,(\d+))? @@ ?(.*)", re.S)
WORDS = re.compile(r"\w+|\s+|.", re.S)
# a canonical GitHub owner and repository on the link host; anything else gets no links
HOST = r"[A-Za-z0-9-]+(?:\.[A-Za-z0-9-]+)*(?::[0-9]{1,5})?"
GITHUB_PR = re.compile(
    rf"https://({HOST})/([A-Za-z0-9-]+/[A-Za-z0-9._-]+)/pull/[0-9]+/?"
)


def readable(text: str) -> str:
    """Text that can be written as UTF-8. A path Git gave as raw bytes reaches the manifest as
    escaped surrogates; those bytes show as visible escapes such as \\xe9, as in the diff."""
    # a surrogate that stands for no byte shows as its own escape first, so the bytes still decode
    text = re.sub(
        r"[\ud800-\udc7f\udd00-\udfff]", lambda c: f"\\u{ord(c.group()):04x}", text
    )
    return text.encode("utf-8", "surrogateescape").decode("utf-8", "backslashreplace")


def esc(text) -> str:
    return html.escape(readable(str(text)), quote=True)


CONTROL = re.compile(r"[\x00-\x08\x0b-\x1f\x7f]")


def shown(text) -> str:
    """Escape text for display. Bytes that are not UTF-8 show as visible escapes such as \\xe9."""
    if isinstance(text, str):
        text = text.encode("utf-8", "surrogateescape")
    out = esc(text.decode("utf-8", "backslashreplace"))
    # HTML would turn a carriage return into a line break and hide other control characters, so
    # each shows as its Unicode control picture, marked so it differs from that character typed
    return CONTROL.sub(
        lambda c: (
            f'<span class="d-ctl" title="control character U+{ord(c.group()):04X}">'
            f"{chr(0x2400 + ord(c.group())) if c.group() != chr(127) else chr(0x2421)}</span>"
        ),
        out,
    )


def github_base(pr_url: str, link_host: str = "github.com") -> str | None:
    m = GITHUB_PR.fullmatch(pr_url or "")
    if not m or m.group(1).lower() != link_host.lower():
        return None
    return f"https://{m.group(1).lower()}/{m.group(2)}"


def inline(text: str) -> str:
    """Escape text, then show the overview's own formatting: `code` first, then **bold labels**."""
    out = []
    for i, part in enumerate(re.split(r"`([^`]+)`", text)):
        if i % 2:
            out.append(f"<code>{esc(part)}</code>")
        else:
            out.append(re.sub(r"\*\*(.+?)\*\*", r"<strong>\1</strong>", esc(part)))
    return "".join(out)


def blocks(text: str) -> str:
    """Paragraphs and short `- ` bullet lists, the Markdown a layer summary may use."""
    out = []
    for para in re.split(r"\n\s*\n", text.strip()):
        bullets, prose = [], []
        for line in para.splitlines():
            if re.match(r"\s*[-*] ", line):
                if prose:
                    out.append(f"<p>{inline(' '.join(prose))}</p>")
                    prose = []
                bullets.append(re.sub(r"\s*[-*] ", "", line, count=1))
            elif bullets and line.startswith((" ", "\t")):
                bullets[-1] += " " + line.strip()  # a wrapped bullet
            else:
                if bullets:
                    out.append(
                        "<ul>"
                        + "".join(f"<li>{inline(b)}</li>" for b in bullets)
                        + "</ul>"
                    )
                    bullets = []
                prose.append(line.strip())
        if prose:
            out.append(f"<p>{inline(' '.join(prose))}</p>")
        if bullets:
            out.append(
                "<ul>" + "".join(f"<li>{inline(b)}</li>" for b in bullets) + "</ul>"
            )
    return "".join(out)


def blob_link(gh: str, sha: str, path: str, label: str, start=None, end=None) -> str:
    quoted = quote(path.encode("utf-8", "surrogateescape"), safe="/")
    anchor = (
        f"#L{start}" + (f"-L{end}" if end and end != start else "") if start else ""
    )
    return f'<a href="{esc(f"{gh}/blob/{sha}/{quoted}{anchor}")}">{label}</a>'


def pr_label(pr_url: str) -> str:
    m = re.match(
        r"^https://[^/]+/([^/]+/[^/]+)/(?:pull|merge_requests)/(\d+)", pr_url or ""
    )
    return f"{m.group(1)} #{m.group(2)}" if m else pr_url or "Pull request"


def file_links(gh: str, m: dict, f: dict, path: str, claims: set) -> list[str]:
    """Link each claimed side: new lines at the head's path, old lines at the base's path."""
    new = [n for p, s, n in claims if p == path and s == "new"]
    old = [n for p, s, n in claims if p == path and s == "old"]
    both = bool(old and new) or (not old and not new and f["oldPath"] != f["newPath"])
    before = (gh, m["baseSha"], f["oldPath"], "Before ↗" if both else "GitHub ↗")
    after = (gh, m["headSha"], f["newPath"], "After ↗" if both else "GitHub ↗")
    if both and not new:  # a pure rename or copy: both places
        return [blob_link(*before), blob_link(*after)]
    if (
        not old and not new
    ):  # another header-only change: the side where the file exists
        return [blob_link(*(before if f["status"] == "D" else after))]
    return [
        blob_link(*side, min(lines), max(lines))
        for side, lines in ((before, old), (after, new))
        if lines
    ]


def text_of(line: bytes) -> str:
    return line.decode("utf-8", "surrogateescape")


def changed_words(old: str, new: str) -> tuple[str, str] | None:
    """Both lines as HTML with their differing words marked, or None when little is shared."""
    if max(len(old), len(new)) > 400:
        return None
    a, b = WORDS.findall(old), WORDS.findall(new)
    match = difflib.SequenceMatcher(None, a, b, autojunk=False)
    if match.ratio() < 0.5:
        return None
    out: tuple[list[str], list[str]] = ([], [])
    for op, a1, a2, b1, b2 in match.get_opcodes():
        for side, words in ((0, a[a1:a2]), (1, b[b1:b2])):
            if words:
                part = shown("".join(words))
                out[side].append(part if op == "equal" else f"<mark>{part}</mark>")
    return "".join(out[0]), "".join(out[1])


def row_text(entry: tuple) -> tuple[bytes, str]:
    """A changed line without its trailing carriage return, and a note on how the line ends."""
    text, notes = entry[2], []
    if text.endswith(b"\r"):  # HTML would drop the carriage return
        text = text[:-1]
        ending = "a bare carriage return" if len(entry) > 3 else "CRLF"
        notes.append(f"ends with {ending}")
    if len(entry) > 3:
        notes.append(entry[3])
    return text, f'<span class="d-eol"> ({", ".join(notes)})</span>' if notes else ""


def marked_rows(entries: list[tuple]) -> dict[tuple, str]:
    """HTML for lines replaced one for one, with the words that differ marked."""
    old = [e for e in entries if e[0] == "old"]
    new = [e for e in entries if e[0] == "new"]
    out: dict[tuple, str] = {}
    if len(old) == len(new):
        for a, b in zip(old, new):
            pair = changed_words(text_of(row_text(a)[0]), text_of(row_text(b)[0]))
            if pair:
                out[a[:2]], out[b[:2]] = pair
    return out


def hunks_of(rows: list[tuple]) -> list[dict]:
    """Each hunk's rows, its enclosing name, and the unchanged head lines `before` and `after` it."""
    out: list[dict] = []
    for entry in rows:
        if entry[0] != "hunk":
            out[-1]["rows"].append(entry)
            continue
        at = HUNK_AT.match(entry[1])
        start, count = int(at.group(1)), int(at.group(2) or 1)
        # a hunk that only removes lines names the head line above them
        before = start - 1 if count else start
        out.append(
            {
                "name": at.group(3),
                "before": before,
                "after": before + count + 1,
                "rows": [],
            }
        )
    return out


def head_lines(repo: str, m: dict, f: dict) -> list[bytes]:
    """The file's lines at the head commit, for the unchanged lines around each change."""
    if f["status"] in "ADT" or not f["rows"]:
        return []
    blob = git(repo, "cat-file", "blob", f"{m['headSha']}:{f['newPath']}")
    return blob.stdout.split(b"\n") if blob.returncode == 0 else []


def diff_row(kind: str, num: int, body: str) -> str:
    mark = {"new": "+", "old": "-", "ctx": " "}[kind]
    return (
        f'<div class="d-{kind}"><span class="d-n">{num}</span>'
        f'<span class="d-m">{mark} </span>{body}</div>'
    )


def file_diff(
    f: dict, path: str, claims: set, lines: list[bytes], room: int
) -> tuple[str, int]:
    """The file's claimed rows with the lines around them, and how many changed rows it shows."""
    rows: list[str] = []
    done, last = 0, 0  # `last` is the head line shown most recently
    hunks = hunks_of(f["rows"])
    for i, hunk in enumerate(hunks):
        mine = [e for e in hunk["rows"] if (path, *e[:2]) in claims]
        if not mine or done >= room:
            continue
        # context touches a change only when the lines beside it are this section's own
        first = hunk["before"] + 1
        if mine[0] is hunk["rows"][0]:
            floor = hunks[i - 1]["after"] if i else 1
            first = max(floor, last + 1, hunk["before"] - CONTEXT + 1)
        above = lines[first - 1 : hunk["before"]]
        if lines and (first > last + 1 or not rows):
            # Git names the nearest line above the change; skip it when the context shows it
            named = hunk["name"] and not any(x.startswith(hunk["name"]) for x in above)
            name = f" · {shown(hunk['name'])}" if named else ""
            rows.append(f'<div class="d-hunk">Line {max(first, 1)}{name}</div>')
        for n, line in enumerate(above, first):
            rows.append(diff_row("ctx", n, shown(line.removesuffix(b"\r"))))
        marked = marked_rows(mine)
        skipped = False
        for entry in hunk["rows"]:
            if (path, *entry[:2]) not in claims:
                if not skipped:
                    rows.append(
                        '<div class="d-hunk">Lines here belong to another section.</div>'
                    )
                skipped = True
                continue
            skipped = False
            if done >= room:
                break
            text, eol = row_text(entry)
            body = marked.get(entry[:2]) or shown(text)
            rows.append(diff_row(entry[0], entry[1], body + eol))
            done += 1
        last = hunk["after"] - 1
        if mine[-1] is hunk["rows"][-1] and done < room:
            stop = hunks[i + 1]["before"] if i + 1 < len(hunks) else len(lines)
            # a final newline leaves one empty piece after the last line
            stop = min(stop, len(lines) - (1 if lines and not lines[-1] else 0))
            for n in range(hunk["after"], min(stop, last + CONTEXT) + 1):
                rows.append(diff_row("ctx", n, shown(lines[n - 1].removesuffix(b"\r"))))
                last = n
    return "".join(rows), done


def leaf_diff(
    claims: set,
    order: list[str],
    files: dict,
    gh: str | None,
    m: dict,
    cap: int,
    repo: str,
) -> str:
    """One block per file, in the manifest's segment order, with at most `cap` changed rows."""
    out = []
    room = cap
    rank = {p: i for i, p in reversed(list(enumerate(order)))}
    paths = sorted(
        {p for p, _, _ in claims}, key=lambda p: (rank.get(p, len(order)), p)
    )
    for path in paths:
        f = files[path]
        folder, _, base = f["newPath"].rpartition("/")
        name = (
            f"{shown(folder)}/<b>{shown(base)}</b>"
            if folder
            else f"<b>{shown(base)}</b>"
        )
        if f["oldPath"] != f["newPath"]:
            name = f"{shown(f['oldPath'])} → {shown(f['newPath'])}"
        # Git's facts about the file, such as a mode change, show wherever the file does
        heads = [shown(h) for h in f.get("header", [])]
        if not heads and (path, HEADER, 0) in claims:
            heads = ["No text lines changed."]
        note = f'<div class="d-note">{"<br>".join(heads)}</div>' if heads else ""
        nums = [n for p, s, n in claims if p == path and s != HEADER]
        rows, done = "", 0
        if nums and room:
            rows, done = file_diff(f, path, claims, head_lines(repo, m, f), room)
            width = max(3, len(str(max(nums) + CONTEXT))) + 2
            rows = f'<div class="diff" style="--d-nw:{width}ch">{rows}</div>'
        room -= done
        more = (
            f'<p class="d-more">{len(nums) - done} more changed lines not shown.</p>'
            if len(nums) > done
            else ""
        )
        links = " ".join(file_links(gh, m, f, path, claims)) if gh else ""
        out.append(
            f'<div class="file"><div class="d-head"><span class="d-file">{name}</span>'
            f'<span class="d-links">{links}</span></div>{note}{rows}{more}</div>'
        )
    return "".join(out)


def refs_line(refs, gh: str | None, m: dict, homes: list[tuple[int, str, set]]) -> str:
    """The layers that hold a change, then each ref by its file's last two path parts."""
    layers: dict[int, str] = {}
    out = []
    for r in refs or []:
        side = r.get("side", "new")
        # a ref can name an unchanged line, such as a definition; its layer has the closest change
        near = [
            (s != side, abs(n - r.get("line", n)), k, name)
            for k, name, claims in homes
            for p, s, n in claims
            if p == r["path"]
        ]
        if near:
            _, _, k, name = min(near)
            layers[k] = name
        short = "/".join(r["path"].split("/")[-2:])
        loc = f"{short}:{r['line']}" if "line" in r else short
        label = f'<code title="{esc(r["path"])}">{shown(loc)}</code>'
        if side == "old":
            label += " (before)"
        if gh:
            # an old-side ref cites the base path and numbering
            sha = m["baseSha"] if side == "old" else m["headSha"]
            label = blob_link(
                gh, sha, r["path"], label, r.get("line"), r.get("endLine")
            )
        out.append(label)
    jumps = "".join(
        f'<a class="jump" href="#layer-{k}" data-go="{k}" title="{esc(name)}">Layer {k}</a>'
        for k, name in sorted(layers.items())
    )
    return f'<p class="c-refs">{jumps}{" ".join(f"<span>{x}</span>" for x in out)}</p>'


def change_card(c: dict, detail: str, body: str, refs: str) -> str:
    chip = IMPACT_CHIP.get(c.get("impact"), "ok")
    return (
        f'<article class="change"><div class="c-head"><h3>{inline(c["title"])}</h3>'
        f'<span class="chip {chip}">{esc(c.get("impact", ""))}</span>'
        f'<span class="c-kind">{esc(detail)}</span></div>{body}{refs}</article>'
    )


MERMAID_PLAIN = re.compile(r"[\w .,:;!?'/=+*~^$@-]", re.UNICODE)
CHANGE_NOTE = {"added": "new", "modified": "changed", "removed": "removed"}


def mermaid_text(text: str) -> str:
    """Quote text for a Mermaid label: anything Mermaid or its HTML reading could act on becomes a #code;."""
    # Pele decodes HTML entities once after Mermaid unquotes the label, so escape for that first
    text = html.escape(readable(str(text)), quote=False)
    return "".join(c if MERMAID_PLAIN.fullmatch(c) else f"#{ord(c)};" for c in text)


def has_cycle(links: set[tuple[str, str]]) -> bool:
    """Whether the directed links between groups contain a cycle."""
    after: dict[str, set[str]] = {}
    for a, b in links:
        after.setdefault(a, set()).add(b)
    state: dict[str, int] = {}  # 1 while on the current path, 2 when done

    def visit(n: str) -> bool:
        state[n] = 1
        for m in after.get(n, ()):
            if state.get(m) == 1 or (m not in state and visit(m)):
                return True
        state[n] = 2
        return False

    return any(n not in state and visit(n) for n in list(after))


def architecture(arch: dict) -> str:
    """The architecture as Mermaid, which the kit lays out and draws as SVG when it builds the page.

    Kit ids are generated (p1, g1), so no manifest id reaches the drawing.
    """
    nodes, edges = arch.get("nodes") or [], arch.get("edges") or []
    if not nodes:
        return ""
    pid = {nd["id"]: f"p{k + 1}" for k, nd in enumerate(nodes)}
    group_of = {nd["id"]: nd.get("group") or "" for nd in nodes}
    groups: list[str] = []
    for nd in nodes:
        if group_of[nd["id"]] not in groups:
            groups.append(group_of[nd["id"]])
    # Group boxes keep each group's parts together. When arrows run from one group to another and
    # back, the layout would have to point one of them upward, so the group goes on each part instead.
    links = {
        (group_of[e["from"]], group_of[e["to"]])
        for e in edges
        if e["from"] in pid
        and e["to"] in pid
        and group_of[e["from"]] != group_of[e["to"]]
    }
    boxed = not has_cycle(links)
    # What a part does to itself goes in its own box: a drawn loop's label can fall outside the drawing
    loops: dict[str, list[str]] = {}
    for e in edges:
        if e["from"] == e["to"] and e["from"] in pid:
            loops.setdefault(e["from"], []).append(e.get("label") or e.get("kind", ""))
    lines: list = ["flowchart TD"]
    for gi, g in enumerate(groups):
        box = boxed and g
        indent = "    " if box else "  "
        if box:
            lines.append(f'  subgraph g{gi + 1}["{mermaid_text(g)}"]')
        for nd in nodes:
            if group_of[nd["id"]] != g:
                continue
            facts = (
                nd.get("kind", ""),
                "" if boxed else g,
                CHANGE_NOTE.get(nd.get("change"), ""),
            )
            sub = " · ".join(x for x in facts if x)
            label = mermaid_text(nd["label"]) + (
                f"<br/>{mermaid_text(sub)}" if sub else ""
            )
            if loops.get(nd["id"]):
                itself = ", ".join(x for x in loops[nd["id"]] if x)
                label += f"<br/>{mermaid_text('↻ ' + itself)}"
            shape = '[("{}")]' if nd.get("kind") == "datastore" else '["{}"]'
            lines.append(indent + pid[nd["id"]] + shape.format(label))
        if box:
            lines.append("  end")
    for e in edges:
        if e["from"] in pid and e["to"] in pid and e["from"] != e["to"]:
            label = mermaid_text(e.get("label") or e.get("kind", ""))
            arrow = f'-->|"{label}"|' if label else "-->"
            lines.append(f"  {pid[e['from']]} {arrow} {pid[e['to']]}")
    lines += [
        "  classDef changed stroke-width:2.5px",
        "  classDef removed stroke-dasharray:5 4",
    ]
    for cls, kinds in (("changed", ("added", "modified")), ("removed", ("removed",))):
        ids = [pid[nd["id"]] for nd in nodes if nd.get("change") in kinds]
        if ids:
            lines.append(f"  class {','.join(ids)} {cls}")
    source = "\n".join(lines)
    caption = (
        "Thick borders mark new or changed parts. Dashed borders mark removed ones."
    )
    if loops:
        caption += " ↻ lists what a part does to itself."
    return f"""<section>
<h2>Parts this change touches</h2>
<figure><div class="frame"><pre class="mermaid" aria-label="Architecture of the parts the pull request changes">{esc(source)}</pre></div>
<figcaption><span class="swipe" hidden>Swipe the diagram sideways to see all of it. </span>{caption}</figcaption></figure>
</section>"""


def section_cap(sizes: list[dict], cap: int) -> int:
    """The largest per-section cap up to `cap` that keeps the page within PAGE_LINES."""
    lines = [s["changedLines"] for s in sizes]
    while cap > 1 and sum(min(n, cap) for n in lines) > PAGE_LINES:
        cap -= 1
    return cap


def counts(additions: int, deletions: int) -> str:
    return f"+{additions} −{deletions}"


def render(m: dict, repo: str, cap: int, link_host: str = "github.com") -> str:
    files = parse_diff(repo, m["baseSha"], m["headSha"])
    coverage, _, sizes = check_coverage(m, files)
    cap = section_cap(sizes, cap)
    size = {s["layerId"]: s for s in sizes}
    none = {"additions": 0, "deletions": 0, "changedLines": 0}
    gh = github_base(m.get("prUrl", ""), link_host)
    adds = sum(len(f["new"]) for f in files.values())
    dels = sum(len(f["old"]) for f in files.values())
    covered = not coverage["uncovered"] and not coverage["overlaps"]
    chip = (
        '<span class="chip ok">every changed line in exactly one section</span>'
        if covered
        else '<span class="chip warn">some lines unassigned or claimed twice</span>'
    )
    paras = [p.strip() for p in (m.get("overview") or "").split("\n\n") if p.strip()]
    lead, points = (paras[0] if paras else ""), paras[1:]

    layers = m["primaryLayers"]
    total = len(layers)
    homes: list[tuple[int, str, set]] = []
    map_rows, steps, views = [], [], []
    leaves_of = [layer.get("sublayers") or [layer] for layer in layers]
    lines_of = [
        sum(size.get(x["id"], none)["changedLines"] for x in leaves)
        for leaves in leaves_of
    ]
    biggest = max(lines_of, default=1) or 1
    for k, (layer, leaves) in enumerate(zip(layers, leaves_of), 1):
        items = []
        held: set = set()
        for leaf in leaves:
            segments = leaf.get("segments", [])
            claims = claims_of(segments, files, leaf["id"], [], [], leaf["id"])
            held |= claims
            s = size.get(leaf["id"], none)
            name = leaf["name"] if leaf is not layer else "Changes"
            items.append(
                f'<details data-section="{esc(leaf["id"])}" open><summary><span class="l-name">{esc(name)}</span>'
                f'<span class="l-n">{counts(s["additions"], s["deletions"])}</span></summary>'
                f"{leaf_diff(claims, [g.get('path', '') for g in segments], files, gh, m, cap, repo)}"
                f'<p class="l-done"><button type="button" data-read>Mark as read</button></p></details>'
            )
        homes.append((k, layer["name"], held))
        layer_adds = sum(size.get(x["id"], none)["additions"] for x in leaves)
        layer_dels = sum(size.get(x["id"], none)["deletions"] for x in leaves)
        width = max(2, round(100 * lines_of[k - 1] / biggest))
        parts = f"{len(leaves)} section{'s' if len(leaves) != 1 else ''}"
        map_rows.append(
            f'<li><a href="#layer-{k}" data-go="{k}"><span class="m-n">{k}</span>'
            f'<span class="m-name">{esc(layer["name"])}<small data-progress="{k}">{parts}</small></span>'
            f'<span class="l-bar"><span style="width:{width}%"></span></span>'
            f'<span class="l-n">{counts(layer_adds, layer_dels)}</span></a></li>'
        )
        steps.append(
            f'<a href="#layer-{k}" data-go="{k}" title="{esc(layer["name"])}" aria-label="Layer {k}: {esc(layer["name"])}"><span>{k}</span><span class="s-name">{esc(layer["name"])}</span></a>'
        )
        following = (
            f'<a class="next" href="#layer-{k + 1}" data-go="{k + 1}"><small>Next layer</small>{esc(layers[k]["name"])}</a>'
            if k < total
            else '<a class="next" href="#overview" data-go="0"><small>Last layer</small>Back to the overview</a>'
        )
        back = (
            f'<a href="#layer-{k - 1}" data-go="{k - 1}"><small>Previous layer</small>{esc(layers[k - 2]["name"])}</a>'
            if k > 1
            else '<a href="#overview" data-go="0"><small>Previous</small>Overview</a>'
        )
        views.append(
            f'<section class="view layer" id="layer-{k}" data-view="{k}">'
            f'<p class="ve-label caps">Layer {k} of {total}</p><h2 tabindex="-1">{esc(layer["name"])}</h2>'
            f'<div class="l-sum">{blocks(layer.get("summary", ""))}</div>{"".join(items)}'
            f'<nav class="l-nav" aria-label="Previous and next layer">{back}{following}</nav></section>'
        )

    body = [
        f"""<header>
<h1 tabindex="-1">{esc(pr_label(m.get("prUrl", "")))}</h1>
<p class="lead">{inline(lead)}</p>
<p class="meta"><span>{len(files)} files</span><span>{counts(adds, dels)}</span><span>{esc(m["baseSha"][:7])} → {esc(m["headSha"][:7])}</span>{chip}</p>
</header>"""
    ]
    if points:
        body.append(
            '<section class="points">'
            + "".join(f"<p>{inline(p)}</p>" for p in points)
            + "</section>"
        )
    if not covered:
        rows = "".join(
            f'<tr><td class="refs" data-label="File"><code>{shown(u["path"])}</code></td><td data-label="Side">{esc(u["side"])}</td><td data-label="Lines">{esc(", ".join(f"{a}-{b}" if a != b else str(a) for a, b in u.get("lines", [])))}</td></tr>'
            for u in coverage["uncovered"]
        ) + "".join(
            f'<tr><td class="refs" data-label="File"><code>{shown(o.get("path", ""))}</code></td><td data-label="Side">claimed by {esc(", ".join(o.get("layerIds", [])))}</td><td data-label="Lines">{esc(o.get("lines", ""))}</td></tr>'
            for o in coverage["overlaps"]
        )
        body.append(f"""<section><h2>Changed lines no section explains</h2>
<div class="ve-table"><table class="t-unassigned"><thead><tr><th class="refs">File</th><th>Side</th><th>Lines</th></tr></thead><tbody>{rows}</tbody></table></div></section>""")
    body.append(
        f'<section><h2>Read the change in this order</h2><ol class="map">{"".join(map_rows)}</ol></section>'
    )

    product = m.get("productChanges") or []
    if product:
        cards = []
        for c in product:
            sides = [("Before", c["before"])] if c.get("before") else []
            sides.append(("After", c.get("after", "")))
            detail = "".join(
                f"<div><small>{label}</small><p>{inline(text)}</p></div>"
                for label, text in sides
            )
            cards.append(
                change_card(
                    c,
                    c.get("surface", ""),
                    f'<div class="ba">{detail}</div>',
                    refs_line(c.get("refs"), gh, m, homes),
                )
            )
        body.append(
            f'<section><h2>What users see change</h2><div class="changes">{"".join(cards)}</div></section>'
        )

    internal = m.get("internalChanges") or []
    if internal:
        cards = [
            change_card(
                c,
                c.get("category", ""),
                f"<p>{inline(c.get('summary', ''))}</p>"
                f"<p><b>Why it matters:</b> {inline(c.get('whyItMatters', ''))}</p>",
                refs_line(c.get("refs"), gh, m, homes),
            )
            for c in internal
        ]
        body.append(
            f'<section><h2>What maintainers must know</h2><div class="changes">{"".join(cards)}</div></section>'
        )

    if m.get("architecture"):
        body.append(architecture(m["architecture"]))

    body.append(
        f'<section class="sources" aria-label="Sources"><p class="ve-label caps">Sources</p>'
        f"<p>{esc(m.get('prUrl', ''))} at <code>{esc(m['headSha'][:12])}</code>; line counts from the local Git diff.</p></section>"
    )
    title = esc(f"Layers: {pr_label(m.get('prUrl', ''))}")
    joined = "\n".join(body)
    return f"""<!doctype html>
<html lang="en" data-register="instrument" data-surface="chat">
<head>
<title>{title}</title>
<link rel="stylesheet" href="kit.css" data-ve-kit>
<style>{STYLE}</style>
</head>
<body><main data-key="{esc(m.get("prUrl", ""))}@{esc(m["headSha"])}">
<nav class="steps" aria-label="Layers"><a href="#overview" data-go="0">Overview</a>{"".join(steps)}<span class="s-read" role="status"></span></nav>
<div class="view overview" id="overview" data-view="0">
{joined}
</div>
{"".join(views)}
</main>
<script>{SCRIPT}</script></body>
</html>
"""


STYLE = """
:root { --tint: color-mix(in srgb, var(--accent) 16%, transparent); }
:root[data-surface="chat"] main { max-width: 64rem; margin: 0 auto; padding: var(--s-4) clamp(var(--s-2), 2vw, var(--s-5)); gap: var(--s-5); }
:root[data-surface="chat"] header h1 { overflow-wrap: anywhere; margin: 0; }
[hidden] { display: none !important; }
:focus:not(:focus-visible) { outline: none; }
h2[tabindex], h1[tabindex] { outline: none; }
.overview { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--s-7); }
.lead { max-width: 60ch; color: var(--text); }
.meta { display: flex; flex-wrap: wrap; gap: var(--s-2) var(--s-4); align-items: center; }
.meta .chip { white-space: normal; }
section > h2 { margin-bottom: var(--s-4); }
.points { display: grid; gap: var(--s-2); }
.points p { margin: 0; }

.steps { display: flex; flex-wrap: wrap; gap: var(--s-1); align-items: center; padding-bottom: var(--s-3); border-bottom: 1px solid var(--border); }
.steps a { min-width: 2.25rem; padding: var(--s-2); border-radius: var(--r-1); text-align: center; text-decoration: none; color: var(--text-dim); font: 500 var(--t-small) var(--font-body); font-variant-numeric: tabular-nums; }
.steps a:hover { color: var(--text); background: var(--tint); }
.steps a[aria-current] { color: var(--text); background: var(--tint); box-shadow: inset 0 -2px var(--accent); }
.steps a.is-read:not([aria-current]) { color: var(--ok); }
.s-name { display: none; }
.s-read { margin-left: auto; padding: var(--s-2) 0; white-space: nowrap; color: var(--text-dim); font: 500 var(--t-label) var(--font-body); }

.map { list-style: none; padding: 0; margin: 0; max-width: none; border: 1px solid var(--border); border-radius: var(--r-2); overflow: hidden; }
.map li + li { border-top: 1px solid var(--border); }
.map a { display: grid; grid-template-columns: 1.5rem minmax(0, 1fr) 6rem 6rem; gap: var(--s-3); align-items: center; padding: var(--s-3) var(--s-4); color: var(--text); text-decoration: none; }
.map a:hover { background: var(--tint); }
.map a:focus-visible { outline-offset: -2px; }
.m-n { color: var(--text-dim); font-variant-numeric: tabular-nums; }
.m-name { font-weight: 600; }
.m-name small { display: block; font-weight: 400; color: var(--text-dim); }
.map .is-read .m-n, .map .is-read small { color: var(--ok); }
.l-bar { height: 6px; border-radius: 3px; background: var(--border); overflow: hidden; }
.l-bar span { display: block; height: 100%; background: var(--accent); }
.l-n { font: 500 var(--t-label) var(--font-mono); color: var(--text-dim); text-align: right; white-space: nowrap; }

.changes { display: grid; }
.change { display: grid; gap: var(--s-2); padding: var(--s-4) 0; border-top: 1px solid var(--border); }
.c-head { display: flex; flex-wrap: wrap; gap: var(--s-1) var(--s-3); align-items: center; }
.c-kind { color: var(--text-dim); font-size: var(--t-small); }
.ba { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 16rem), 1fr)); gap: var(--s-3) var(--s-5); }
.ba small { color: var(--text-dim); }
.c-refs { display: flex; flex-wrap: wrap; gap: var(--s-1) var(--s-3); align-items: center; font-size: var(--t-small); overflow-wrap: anywhere; }
.c-refs a { color: var(--text-dim); }
.c-refs a.jump { color: var(--text); background: var(--tint); padding: 2px var(--s-2); border-radius: var(--r-1); text-decoration: none; font-weight: 600; }
.c-refs a:hover { color: var(--text); }

.layer { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--s-4); }
.layer > * { margin: 0; }
.l-sum { display: grid; gap: var(--s-3); max-width: 65ch; }
.layer details { min-width: 0; padding: 0; border: 0; color: var(--text); }
.layer summary { display: flex; gap: var(--s-3); align-items: baseline; margin: 0; padding: var(--s-3) var(--s-2); border-top: 1px solid var(--border); font: 600 var(--t-body) var(--font-body); color: var(--text); }
.layer summary::before { content: '▸'; color: var(--text-dim); transition: transform var(--fast) var(--ease); }
.layer summary { list-style: none; }
.layer summary:focus-visible { outline-offset: -2px; }
.layer summary::-webkit-details-marker { display: none; }
.layer details[open] > summary::before { transform: rotate(90deg); }
.layer summary .l-n { margin-left: auto; }
.layer details.is-read > summary .l-name { color: var(--text-dim); }
.layer details.is-read > summary .l-name::after { content: ' ✓ read'; color: var(--ok); font-weight: 500; font-size: var(--t-small); }
.l-done { margin: var(--s-3) 0 var(--s-4); }
.l-nav { display: flex; gap: var(--s-3); justify-content: space-between; border-top: 1px solid var(--border); padding-top: var(--s-4); }
.l-nav a { color: var(--text); text-decoration: none; padding: var(--s-2) var(--s-3); border: 1px solid var(--border); border-radius: var(--r-2); font-weight: 600; min-width: 0; }
.l-nav a:hover { border-color: var(--accent); }
.l-nav small { display: block; font-weight: 400; color: var(--text-dim); }
.l-nav .next { text-align: right; }

.file { border: 1px solid var(--border); border-radius: var(--r-2); overflow: hidden; }
.file + .file { margin-top: var(--s-3); }
.d-head { display: flex; flex-wrap: wrap; gap: var(--s-1) var(--s-4); justify-content: space-between; padding: var(--s-2) var(--s-3); background: var(--surface); font: 400 var(--t-small) var(--font-mono); }
.d-file { color: var(--text-dim); overflow-wrap: anywhere; min-width: 0; }
.d-file b { color: var(--text); font-weight: 600; }
.d-links { display: flex; gap: var(--s-3); }
.d-links a { color: var(--text-dim); font-family: var(--font-body); font-size: var(--t-label); }
.d-links a:hover { color: var(--text); }
.d-note, .d-more { padding: var(--s-2) var(--s-3); color: var(--text-dim); font-size: var(--t-small); border-top: 1px solid var(--border); }
.diff { border-top: 1px solid var(--border); font: 400 .8125rem/1.55 var(--font-mono); font-variant-ligatures: none; tab-size: 4; white-space: pre-wrap; overflow-wrap: anywhere; color: var(--text); }
.diff > .d-new, .diff > .d-old, .diff > .d-ctx { padding-left: calc(var(--d-nw, 4ch) + 2ch); text-indent: calc((var(--d-nw, 4ch) + 2ch) * -1); padding-right: var(--s-2); }
.d-hunk { padding: var(--s-1) var(--s-3); color: var(--text-dim); background: var(--surface); font-size: var(--t-label); }
.d-hunk:not(:first-child) { border-top: 1px solid var(--border); }
.d-ctx { color: var(--text-dim); }
.d-new { background: color-mix(in srgb, var(--ok) 12%, transparent); }
.d-old { background: color-mix(in srgb, var(--risk) 12%, transparent); }
.d-new .d-m { color: var(--ok); }
.d-old .d-m { color: var(--risk); }
.d-new mark { color: inherit; background: color-mix(in srgb, var(--ok) 34%, transparent); border-radius: 2px; }
.d-old mark { color: inherit; background: color-mix(in srgb, var(--risk) 34%, transparent); border-radius: 2px; }
.d-n { display: inline-block; width: var(--d-nw, 4ch); padding-right: 1ch; text-indent: 0; color: var(--text-dim); text-align: right; white-space: pre; }
.d-m { display: inline-block; width: 2ch; text-indent: 0; white-space: pre; }
.d-eol { color: var(--text-dim); font-style: italic; }
.d-ctl { color: var(--text-dim); border: 1px solid currentColor; border-radius: 3px; padding: 0 1px; }

.ve-table table { table-layout: fixed; width: 100%; }
.ve-table th, .ve-table td { overflow-wrap: anywhere; }
:root:not(.js) :is(.steps, .l-nav, .l-done) { display: none; }
:root:not(.js) .overview { margin-bottom: var(--s-6); }
/* room for the layer names: the steps become a list beside the page */
@media (min-width: 60rem) {
  :root.js[data-surface="chat"] main { max-width: 84rem; grid-template-columns: 14rem minmax(0, 1fr); gap: var(--s-6); align-items: start; }
  .js .view { grid-column: 2; }
  .js .steps { position: sticky; top: var(--s-4); flex-direction: column; flex-wrap: nowrap; align-items: stretch; border-bottom: 0; }
  .js .steps a { display: flex; gap: var(--s-3); text-align: left; }
  .js .steps a[aria-current] { box-shadow: inset 2px 0 var(--accent); }
  .s-name { display: block; min-width: 0; overflow-wrap: anywhere; }
  .s-read { margin: 0; padding: var(--s-2); }
}
/* phones: compact buttons, and one idea per line */
@media (max-width: 34rem) {
  .steps a { min-width: 2.125rem; min-height: 2.125rem; padding: var(--s-1) var(--s-2); display: grid; place-items: center; }
  .layer summary { min-height: 2.5rem; padding: var(--s-2); align-items: center; }
  .l-done button { min-height: 2.125rem; padding: var(--s-1) var(--s-3); font-size: .8125rem; }
  .l-nav { gap: var(--s-2); }
  .l-nav a { flex: 1 1 0; padding: var(--s-1) var(--s-2); font-size: var(--t-small); line-height: 1.4; }
  .l-nav small { font-size: var(--t-label); }
  .c-head h3 { flex-basis: 100%; }
  .c-refs { gap: var(--s-2) var(--s-3); }
  .c-refs a.jump { padding: var(--s-1) var(--s-2); }
  .diff { font-size: .75rem; }
  .diff > .d-new, .diff > .d-old, .diff > .d-ctx { padding-right: var(--s-1); }
  .frame { padding: var(--s-3); }
  .map a { grid-template-columns: 1.25rem minmax(0, 1fr) auto; }
  .map .l-bar { display: none; }
  .ve-table table, .ve-table tbody { display: block; width: 100%; }
  .ve-table thead { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); }
  .ve-table tbody tr { display: grid; gap: var(--s-2); padding: var(--s-3) var(--s-4); border-bottom: 1px solid var(--border); }
  .ve-table tbody td { display: block; min-width: 0; border-bottom: 0; padding: 0; }
  .ve-table tbody td[data-label]::before { content: attr(data-label); display: block; font-size: var(--t-label); color: var(--text-dim); }
}
@media print {
  .view[hidden] { display: grid !important; }
  .steps, .l-nav, .l-done { display: none !important; }
}
"""

SCRIPT = """
{
const root = document.documentElement, main = document.querySelector('main');
const views = [...document.querySelectorAll('[data-view]')];
const sections = [...document.querySelectorAll('details[data-section]')];
const key = 'layers:' + main.dataset.key;
// a sandboxed frame can refuse storage; the marks then last until the page closes
let read = new Set();
try { read = new Set(JSON.parse(localStorage.getItem(key)) || []); } catch {}
const save = () => { try { localStorage.setItem(key, JSON.stringify([...read])); } catch {} };
const layerOf = (d) => d.closest('[data-view]').dataset.view;

const paint = () => {
  const left = {};
  for (const d of sections) {
    const done = read.has(d.dataset.section), k = layerOf(d);
    d.classList.toggle('is-read', done);
    d.querySelector('[data-read]').textContent = done ? 'Mark as unread' : 'Mark as read';
    (left[k] ??= [0, 0])[0] += done; left[k][1]++;
  }
  for (const a of document.querySelectorAll('.steps [data-go], .map [data-go]')) {
    const n = left[a.dataset.go];
    a.classList.toggle('is-read', !!n && n[0] === n[1]);
  }
  for (const el of document.querySelectorAll('[data-progress]')) {
    const [done, all] = left[el.dataset.progress];
    el.textContent = (done ? done + ' of ' : '') + all + (all === 1 ? ' section' : ' sections') + (done ? ' read' : '');
  }
  const done = sections.filter((d) => read.has(d.dataset.section)).length;
  document.querySelector('.s-read').textContent = done + '/' + sections.length + ' read';
};
const show = (k) => {
  for (const v of views) v.hidden = v.dataset.view !== k;
  for (const a of document.querySelectorAll('.steps [data-go]')) {
    if (a.dataset.go === k) a.setAttribute('aria-current', 'step'); else a.removeAttribute('aria-current');
  }
};
document.addEventListener('click', (e) => {
  const go = e.target.closest('[data-go]');
  if (go) {
    e.preventDefault();
    show(go.dataset.go);
    if (!go.closest('.steps')) {
      views.find((v) => !v.hidden).querySelector('h1, h2').focus({ preventScroll: true });
      main.scrollIntoView();
    }
    return;
  }
  const mark = e.target.closest('[data-read]');
  if (!mark) return;
  const d = mark.closest('details'), id = d.dataset.section;
  if (read.delete(id)) d.open = true;
  else {
    read.add(id);
    d.open = false;
    const rest = [...d.parentElement.querySelectorAll('details')].filter((x) => !read.has(x.dataset.section));
    const next = rest.find((x) => d.compareDocumentPosition(x) & Node.DOCUMENT_POSITION_FOLLOWING) || rest[0];
    if (next) next.open = true;
    const at = next ? next.querySelector('summary') : d.parentElement.querySelector('.next');
    at.focus({ preventScroll: true });
    at.scrollIntoView({ block: next ? 'start' : 'nearest' });
  }
  save();
  paint();
});
root.classList.add('js');
const frame = document.querySelector('.overview .frame'), swipe = document.querySelector('.swipe');
if (frame) new ResizeObserver(() => { if (frame.clientWidth) swipe.hidden = frame.scrollWidth <= frame.clientWidth + 1; }).observe(frame);
// each layer opens on its first unread section, so its other section names stay in view
for (const v of views) {
  const own = [...v.querySelectorAll('details')], first = own.find((d) => !read.has(d.dataset.section));
  for (const d of own) d.open = d === first;
}
let closed = [];
addEventListener('beforeprint', () => { closed = sections.filter((d) => !d.open); for (const d of closed) d.open = true; });
addEventListener('afterprint', () => { for (const d of closed) d.open = false; });
paint();
show('0');
}
"""


def main() -> None:
    parser = argparse.ArgumentParser(
        description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter
    )
    parser.add_argument("manifest")
    parser.add_argument("--repo", default=".")
    parser.add_argument(
        "--link-host",
        default="github.com",
        help="host whose PR URLs get GitHub-style file links (default: github.com)",
    )
    parser.add_argument(
        "--max-lines",
        type=int,
        default=300,
        help="most changed lines shown per section (default: 300)",
    )
    args = parser.parse_args()
    if not re.fullmatch(HOST, args.link_host):
        parser.error(
            f"--link-host must be a host name, such as github.com: {args.link_host!r}"
        )
    manifest = json.loads(Path(args.manifest).read_text(encoding="utf-8"))
    try:
        page = render(manifest, args.repo, args.max_lines, args.link_host)
        sys.stdout.buffer.write(page.encode("utf-8", "backslashreplace"))
    except Invalid as error:
        print(json.dumps(error.payload, indent=2, default=str), file=sys.stderr)
        sys.exit(1)


if __name__ == "__main__":
    main()
