#!/usr/bin/env python3
"""Render a validated pull request layer manifest as a visual-explainer page for a chat host.

Usage:
  python3 render_layers.py [--repo DIR] [--link-host HOST] [--max-lines 80] manifest.json \
    > layers.src.html
  node <visual-explainer>/kit/render.mjs layers.src.html -o layers.html --no-check

Run it in a checkout that has the manifest's `baseSha` and `headSha` commits, after
`validate_manifest.py` accepts the manifest. It reads the diff with the validator's own Git options,
so the line counts and the coverage mark match the validator. It writes a kit page source with
`data-surface="chat"`; the kit's renderer inlines the styles and scripts.

File and line links use GitHub's URL format. They appear only when the host in the manifest's
`prUrl` is `--link-host` (default `github.com`), such as a GitHub Enterprise host, so the page never
links to a server nobody named.
"""

from __future__ import annotations

import argparse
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
    parse_diff,
)

IMPACT_CHIP = {"major": "risk", "minor": "warn"}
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
    out = []
    if old:
        label = shown(f["oldPath"]) + (" (before)" if new else "")
        out.append(blob_link(gh, m["baseSha"], f["oldPath"], label, min(old), max(old)))
    if new:
        label = shown(f["newPath"]) + (" (after)" if old else "")
        out.append(blob_link(gh, m["headSha"], f["newPath"], label, min(new), max(new)))
    if not out and f["oldPath"] != f["newPath"]:  # a pure rename or copy: both places
        out.append(
            blob_link(gh, m["baseSha"], f["oldPath"], shown(f["oldPath"]) + " (before)")
        )
        out.append(
            blob_link(gh, m["headSha"], f["newPath"], shown(f["newPath"]) + " (after)")
        )
    elif not out:  # another header-only change: the side where the file exists
        side = ("baseSha", "oldPath") if f["status"] == "D" else ("headSha", "newPath")
        out.append(blob_link(gh, m[side[0]], f[side[1]], shown(path)))
    return out


def leaf_diff(
    claims: set, order: list[str], files: dict, gh: str | None, m: dict, cap: int
) -> str:
    """The section's diff rows, files in the manifest's segment order, capped at `cap` rows."""
    rows, done, total, max_num = [], 0, 0, 0
    links: list[str] = []
    rank = {p: i for i, p in reversed(list(enumerate(order)))}
    paths = sorted(
        {p for p, _, _ in claims}, key=lambda p: (rank.get(p, len(order)), p)
    )
    for path in paths:
        f = files[path]
        name = shown(path)
        if f["oldPath"] != f["newPath"]:
            name = f"{shown(f['oldPath'])} → {shown(f['newPath'])}"
        rows.append(f'<span class="d-file">{name}</span>')
        # Git's facts about the file, such as a mode change, show wherever the file does
        heads = [shown(h) for h in f.get("header", [])]
        if not heads and (path, HEADER, 0) in claims:
            heads = ["No text lines changed."]
        if heads:
            rows.append(f'<span class="d-note">{"<br>".join(heads)}</span>')
        hunk = None
        for entry in f["rows"]:
            if entry[0] == "hunk":
                hunk = entry[1]
                continue
            side, num, text = entry[:3]
            if (path, side, num) not in claims:
                continue
            total += 1
            if done >= cap:
                continue
            if hunk:
                rows.append(f'<span class="d-hunk">{shown(hunk)}</span>')
                hunk = None
            max_num = max(max_num, num)
            mark = "+" if side == "new" else "-"
            notes = []
            if text.endswith(b"\r"):  # HTML would drop the carriage return
                text = text[:-1]
                ending = "a bare carriage return" if len(entry) > 3 else "CRLF"
                notes.append(f"ends with {ending}")
            if len(entry) > 3:
                notes.append(entry[3])
            eol = f'<span class="d-eol"> ({", ".join(notes)})</span>' if notes else ""
            rows.append(
                f'<span class="d-{side}"><span class="d-n">{num}</span>'
                f'<span class="d-m">{mark} </span>{shown(text)}{eol}</span>'
            )
            done += 1
        if gh:
            links.extend(file_links(gh, m, f, path, claims))
    more = (
        f'<p class="d-more">{total - done} more changed lines not shown.</p>'
        if total > done
        else ""
    )
    link = (
        f'<p class="d-links">Open on GitHub: {" · ".join(links)}</p>' if links else ""
    )
    joined = "".join(rows)
    num_width = max(4, len(str(max_num))) + 1
    return f'<pre class="diff" style="--d-nw:{num_width}ch">{joined}</pre>{more}{link}'


def refs_cell(refs, gh: str | None, m: dict) -> str:
    out = []
    for r in refs or []:
        loc = f"{r['path']}:{r['line']}" if "line" in r else r["path"]
        label = f"<code>{shown(loc)}</code>"
        if r.get("side") == "old":
            label += " (before)"
        if gh:
            # an old-side ref cites the base path and numbering
            sha = m["baseSha"] if r.get("side") == "old" else m["headSha"]
            out.append(
                blob_link(gh, sha, r["path"], label, r.get("line"), r.get("endLine"))
            )
        else:
            out.append(label)
    return "<br>".join(out)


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
    return f"""<section>
<div class="sec-head"><p class="ve-label caps">Architecture</p><h2>Parts this change touches</h2></div>
<figure><div class="frame"><pre class="mermaid" aria-label="Architecture of the parts the pull request changes">{esc(source)}</pre></div>
<figcaption>Boxes with a title are the manifest's groups, such as a process or a service. When arrows run from one group to another and back, each part names its group instead. Callers sit above what they reach. Each arrow is labeled with its relation, such as a call, a write or a message, and ↻ lists what a part does to itself. Thick borders mark new or changed parts and dashed borders mark removed ones. Plain parts are context.</figcaption></figure>
</section>"""


def render(m: dict, repo: str, cap: int, link_host: str = "github.com") -> str:
    files = parse_diff(repo, m["baseSha"], m["headSha"])
    coverage, _, sizes = check_coverage(m, files)
    size = {s["layerId"]: s for s in sizes}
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

    body = [
        f"""<header>
<p class="eyebrow">Pull request layers</p>
<h1>{esc(pr_label(m.get("prUrl", "")))}</h1>
<p class="lead">{inline(lead)}</p>
<p class="meta">base {esc(m["baseSha"][:7])} → head {esc(m["headSha"][:7])} · {len(files)} files · +{adds} −{dels} · {chip}</p>
</header>"""
    ]
    if points:
        body.append(
            '<section class="points">'
            + "".join(f"<p>{inline(p)}</p>" for p in points)
            + "</section>"
        )

    product = m.get("productChanges") or []
    if product:
        rows = "".join(
            f'<tr><td><span class="chip {IMPACT_CHIP.get(c.get("impact"), "ok")}">{esc(c.get("impact", ""))}</span></td>'
            f"<td><b>{esc(c['title'])}</b><br><small>{esc(c.get('surface', ''))}</small></td>"
            f"<td>{'<small>Before</small> ' + esc(c['before']) + '<br>' if c.get('before') else ''}<small>After</small> {esc(c.get('after', ''))}</td>"
            f'<td class="refs" data-label="Where">{refs_cell(c.get("refs"), gh, m)}</td></tr>'
            for c in product
        )
        body.append(f"""<section><div class="sec-head"><p class="ve-label caps">Product</p><h2>What users see change</h2></div>
<div class="ve-table"><table class="t-product"><thead><tr><th>Impact</th><th>Change</th><th>Before and after</th><th class="refs">Where</th></tr></thead><tbody>{rows}</tbody></table></div></section>""")

    internal = m.get("internalChanges") or []
    if internal:
        rows = "".join(
            f'<tr><td><span class="chip {IMPACT_CHIP.get(c.get("impact"), "ok")}">{esc(c.get("impact", ""))}</span><br><small>{esc(c.get("category", ""))}</small></td>'
            f"<td><b>{esc(c['title'])}</b><br>{esc(c.get('summary', ''))}<br><small>Why it matters</small> {esc(c.get('whyItMatters', ''))}</td>"
            f'<td class="refs" data-label="Where">{refs_cell(c.get("refs"), gh, m)}</td></tr>'
            for c in internal
        )
        body.append(f"""<section><div class="sec-head"><p class="ve-label caps">Internal</p><h2>What maintainers must know</h2></div>
<div class="ve-table"><table class="t-internal"><thead><tr><th>Impact</th><th>Change</th><th class="refs">Where</th></tr></thead><tbody>{rows}</tbody></table></div></section>""")

    if m.get("architecture"):
        body.append(architecture(m["architecture"]))

    biggest = max((s["changedLines"] for s in sizes), default=1) or 1
    layer_html, open_first = [], True
    for layer in m["primaryLayers"]:
        leaves = layer.get("sublayers") or [layer]
        total = sum(size.get(x["id"], {}).get("changedLines", 0) for x in leaves)
        items = []
        for leaf in leaves:
            empty: list = []
            claims = claims_of(
                leaf.get("segments", []), files, leaf["id"], empty, [], leaf["id"]
            )
            s = size.get(
                leaf["id"], {"additions": 0, "deletions": 0, "changedLines": 0}
            )
            width = max(2, round(100 * s["changedLines"] / biggest))
            name = leaf["name"] if leaf is not layer else "Changes"
            items.append(
                f'<details data-section="{esc(leaf["id"])}"{" open" if open_first else ""}><summary><span class="l-name">{esc(name)}</span>'
                f'<span class="l-bar"><span style="width:{width}%"></span></span>'
                f'<span class="l-n">+{s["additions"]} −{s["deletions"]}</span></summary>'
                f"{leaf_diff(claims, [g.get('path', '') for g in leaf.get('segments', [])], files, gh, m, cap)}</details>"
            )
            open_first = False
        layer_html.append(
            f'<div class="layer"><h3>{esc(layer["name"])} <span class="l-total">{total} lines</span></h3>'
            f"{blocks(layer.get('summary', ''))}{''.join(items)}</div>"
        )
    body.append(f"""<section><div class="sec-head"><p class="ve-label caps">Layers</p><h2>Read the change in this order</h2></div>
{"".join(layer_html)}</section>""")

    if not covered:
        rows = "".join(
            f'<tr><td class="refs" data-label="File"><code>{shown(u["path"])}</code></td><td data-label="Side">{esc(u["side"])}</td><td data-label="Lines">{esc(", ".join(f"{a}-{b}" if a != b else str(a) for a, b in u.get("lines", [])))}</td></tr>'
            for u in coverage["uncovered"]
        ) + "".join(
            f'<tr><td class="refs" data-label="File"><code>{shown(o.get("path", ""))}</code></td><td data-label="Side">claimed by {esc(", ".join(o.get("layerIds", [])))}</td><td data-label="Lines">{esc(o.get("lines", ""))}</td></tr>'
            for o in coverage["overlaps"]
        )
        body.append(f"""<section><div class="sec-head"><p class="ve-label caps">Unassigned</p><h2>Changed lines no section explains</h2></div>
<div class="ve-table"><table class="t-unassigned"><thead><tr><th class="refs">File</th><th>Side</th><th>Lines</th></tr></thead><tbody>{rows}</tbody></table></div></section>""")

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
<style>
:root[data-surface="chat"] main {{ max-width: 64rem; margin: 0 auto; padding: var(--s-5) clamp(var(--s-4), 3vw, var(--s-6)); }}
:root[data-surface="chat"] header h1 {{ overflow-wrap: anywhere; }}
.ve-table {{ position: relative; }}
.ve-table table {{ table-layout: fixed; width: 100%; }}
.ve-table th, .ve-table td {{ padding: var(--s-3) var(--s-4); overflow-wrap: anywhere; word-break: normal; }}
.ve-table th.refs, .ve-table td.refs {{ padding-right: var(--s-5); }}
.t-product th:nth-child(1) {{ width: 6.5rem; }}
.t-product th:nth-child(2) {{ width: 24%; }}
.t-product th:nth-child(4) {{ width: 28%; }}
.t-internal th:nth-child(1) {{ width: 7.5rem; }}
.t-internal th:nth-child(3) {{ width: 32%; }}
.t-unassigned th:nth-child(1) {{ width: 55%; }}
.t-unassigned th:nth-child(2) {{ width: 22%; }}
@media (max-width: 44rem) {{
  .ve-table th, .ve-table td {{ padding: var(--s-3); }}
  .ve-table th.refs, .ve-table td.refs {{ padding-right: var(--s-4); }}
}}
.points {{ display: grid; gap: var(--s-2); }}
.points p {{ margin: 0; }}
.d-eol {{ color: var(--text-dim); font-style: italic; }}
.d-ctl {{ color: var(--text-dim); border: 1px solid currentColor; border-radius: 3px; padding: 0 1px; }}
.layer {{ display: grid; gap: var(--s-3); margin-bottom: var(--s-6); }}
.layer h3 {{ display: flex; gap: var(--s-3); align-items: baseline; }}
.l-total {{ font: 500 var(--t-label) var(--font-mono); color: var(--text-dim); }}
.layer details {{ min-width: 0; overflow: hidden; border: 1px solid var(--border); border-radius: var(--r-2); padding: var(--s-3) var(--s-4); background: var(--surface); }}
.layer summary {{ display: grid; grid-template-columns: minmax(0, 1fr) 8rem 6rem; gap: var(--s-3); align-items: center; margin: 0; color: var(--text); font: 500 var(--t-small) var(--font-body); }}
.l-bar {{ height: 6px; border-radius: 3px; background: var(--border); overflow: hidden; }}
.l-bar span {{ display: block; height: 100%; background: var(--accent); }}
.l-n {{ font: 500 var(--t-label) var(--font-mono); color: var(--text-dim); text-align: right; }}
pre.diff {{ margin-top: var(--s-3); padding: var(--s-3); line-height: 1.45; tab-size: 4; max-width: 100%; white-space: pre-wrap; overflow-wrap: anywhere; overflow-x: auto; }}
pre.diff > span {{ display: block; }}
pre.diff > .d-new, pre.diff > .d-old {{ padding-left: calc(var(--d-nw, 5ch) + 2ch); text-indent: calc((var(--d-nw, 5ch) + 2ch) * -1); padding-right: var(--s-2); }}
.d-file {{ font-weight: 600; color: var(--text); margin-top: var(--s-2); }}
.d-file:first-child {{ margin-top: 0; }}
.d-hunk, .d-note {{ color: var(--text-dim); }}
.d-new {{ color: var(--ok); background: color-mix(in srgb, var(--ok) 10%, transparent); }}
.d-old {{ color: var(--risk); background: color-mix(in srgb, var(--risk) 10%, transparent); }}
.d-n {{ display: inline-block; width: var(--d-nw, 5ch); padding-right: 1ch; text-indent: 0; color: var(--text-dim); text-align: right; white-space: pre; }}
.d-m {{ display: inline-block; width: 2ch; text-indent: 0; white-space: pre; }}
.d-more, .d-links {{ font: 500 var(--t-label) var(--font-mono); color: var(--text-dim); margin-top: var(--s-2); overflow-wrap: anywhere; }}
@media (max-width: 34rem) {{
  .layer summary {{ grid-template-columns: minmax(0, 1fr) 5rem; }}
  .l-bar {{ display: none; }}
  .ve-table table, .ve-table tbody {{ display: block; width: 100%; }}
  .ve-table thead {{ position: absolute; width: 1px; height: 1px; padding: 0; margin: -1px; overflow: hidden; clip-path: inset(50%); white-space: nowrap; border: 0; }}
  .ve-table tbody tr {{ display: grid; gap: var(--s-2); padding: var(--s-3) var(--s-4); border-bottom: 1px solid var(--border); }}
  .ve-table tbody tr:last-child {{ border-bottom: 0; }}
  .ve-table tbody td {{ display: block; min-width: 0; border-bottom: 0; padding: 0; }}
  .ve-table th.refs, .ve-table td.refs {{ padding-right: 0; }}
  .ve-table tbody td[data-label]::before {{ content: attr(data-label); display: block; font: 600 var(--t-label)/1.3 var(--font-mono); letter-spacing: .08em; text-transform: uppercase; color: var(--text-dim); margin-bottom: var(--s-1); }}
}}
</style>
</head>
<body><main>
{joined}
</main></body>
</html>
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
        "--max-lines", type=int, default=80, help="changed lines shown per section"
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
