"""Validate a pull request layer manifest against the Git diff it describes.

Usage:
  python3 validate_manifest.py [--repo DIR] < manifest.json

Run it in a checkout that has the manifest's `baseSha` and `headSha` commits. It diffs
`baseSha..headSha` with Git, checks that the layers claim every changed line exactly once, checks
the manifest's structure, and checks that every insight ref points at real code.

Success prints `{"status": "valid", "stage": "local_validation", ...}` on stdout and exits 0, with
`sectionSizeWarnings` and `labelWarnings`, which never fail validation, and `sections`, the
changed-line count of every leaf section. A failure prints structured JSON on stderr and exits 1:
- `invalid_manifest` (stage `input`): `issues` lists fields that break the manifest schema.
- `local_diff_unavailable`: Git could not diff the manifest's revisions in this checkout.
- `invalid_coverage`: `uncovered`, `overlaps`, `sublayerIssues` and `emptySegments`.
- `invalid_insights`: `insightIssues` entries of `field` and `message`.
"""

from __future__ import annotations

import argparse
import json
import re
import subprocess
import sys

SHA = re.compile(r"^[0-9a-f]{40}([0-9a-f]{24})?$")
HUNK = re.compile(rb"^@@ -(\d+)(?:,\d+)? \+(\d+)(?:,\d+)? @@")
WARN_LINES, HARD_CAP = 300, 1000
NODE_KINDS = {
    "page", "component", "hook", "route", "middleware", "cli", "client", "policy", "data_access",
    "coordinator", "service", "schema", "prompt", "tool", "module", "store", "datastore",
    "migration", "message", "job", "workflow", "config", "infra", "package", "external",
}  # fmt: skip
CODE_KINDS = {
    "page", "component", "hook", "store", "schema", "service", "client", "policy", "data_access",
    "coordinator", "module", "middleware",
}  # fmt: skip
EDGE_KINDS = {
    "calls", "renders", "reads", "writes", "publishes", "triggers", "implements", "configures",
    "deploys",
}  # fmt: skip
CHANGES = {"added", "modified", "removed", "context"}
CATEGORIES = {
    "compatibility",
    "contract",
    "rollout",
    "operations",
    "safety",
    "performance",
}
HEADER = "header"  # claim token for a file whose diff has no changed lines (binary, rename, mode)
ROUTE_LABEL = re.compile(r"^(?:[A-Z]+ )?/\S*$|^[A-Za-z_][\w.]*$")
DIFF_OPTIONS = [
    "--no-ext-diff", "--no-textconv", "--find-renames", "--no-color", "--submodule=short",
    "--inter-hunk-context=0", "--ignore-submodules=none", "--no-relative", "--src-prefix=a/", "--dst-prefix=b/",
]  # fmt: skip


class Invalid(Exception):
    def __init__(self, code: str, **fields):
        super().__init__(code)
        self.payload = {"status": "invalid", "code": code, **fields}


def git(repo: str, *args: str) -> subprocess.CompletedProcess:
    """Run Git and keep its output as bytes, so paths and lines are never re-split or re-decoded."""
    return subprocess.run(["git", "-C", repo, *args], capture_output=True)


def decode(raw: bytes) -> str:
    # surrogateescape round-trips any byte, so a path from Git compares equal to the same JSON path.
    return raw.decode("utf-8", "surrogateescape")


def is_int(value) -> bool:
    return isinstance(value, int) and not isinstance(value, bool)


def is_text(value) -> bool:
    return isinstance(value, str) and bool(value)


# ---------------------------------------------------------------- schema


def check_schema(m) -> list[dict]:
    issues: list[dict] = []

    def need(cond: bool, field: str, issue: str) -> None:
        if not cond:
            issues.append({"field": field, "issue": issue})

    if not isinstance(m, dict):
        return [{"field": "", "issue": "not_an_object"}]
    for key in ("prUrl", "baseSha", "headSha", "overview"):
        need(is_text(m.get(key)), key, "required_string")
    for key in ("baseSha", "headSha"):
        need(
            isinstance(m.get(key), str) and bool(SHA.match(m[key])),
            key,
            "full_commit_sha",
        )
    for key in ("howItFitsTogether", "diagram"):
        need(key not in m, key, "legacy_field")
    ids: set[str] = set()

    def track(item_id, field: str) -> None:
        need(is_text(item_id), field, "required_string")
        if is_text(item_id):
            need(item_id not in ids, field, f"duplicate_id:{item_id}")
            ids.add(item_id)

    def check_segments(segments, field: str) -> None:
        need(
            isinstance(segments, list) and bool(segments),
            field,
            "required_nonempty_list",
        )
        for i, seg in enumerate(segments if isinstance(segments, list) else []):
            f = f"{field}[{i}]"
            if not isinstance(seg, dict):
                need(False, f, "not_an_object")
                continue
            need(
                is_text(seg.get("path")) and "\0" not in seg["path"],
                f"{f}.path",
                "required_string",
            )
            if "side" in seg:
                need(seg["side"] in ("old", "new"), f"{f}.side", "invalid_side")
            if "startLine" in seg or "endLine" in seg:
                need("side" in seg, f"{f}.side", "ranged_segment_needs_side")
                start, end = seg.get("startLine"), seg.get("endLine")
                need(is_int(start) and is_int(end) and 1 <= start <= end, f"{f}.startLine",
                     "invalid_range")  # fmt: skip

    def check_refs(refs, field: str, required: bool) -> None:
        if refs is None and not required:
            return
        need(isinstance(refs, list) and (bool(refs) or not required), field,
             "required_nonempty_list")  # fmt: skip
        refs = refs if isinstance(refs, list) else []
        need(len(refs) <= 8, field, "too_big")
        for k, ref in enumerate(refs):
            r = f"{field}[{k}]"
            if not isinstance(ref, dict):
                need(False, r, "not_an_object")
                continue
            need(
                is_text(ref.get("path")) and "\0" not in ref["path"],
                f"{r}.path",
                "required_string",
            )
            need(ref.get("side", "new") in ("old", "new"), f"{r}.side", "invalid_side")
            if "line" in ref:
                need(
                    is_int(ref["line"]) and ref["line"] >= 1,
                    f"{r}.line",
                    "invalid_line",
                )
            if "endLine" in ref:
                need(is_int(ref.get("line")) and is_int(ref["endLine"])
                     and ref["endLine"] > ref["line"], f"{r}.endLine",
                     "endLine_needs_earlier_line")  # fmt: skip
            if "symbol" in ref:
                need(is_text(ref["symbol"]), f"{r}.symbol", "required_string")

    layers = m.get("primaryLayers")
    need(
        isinstance(layers, list) and bool(layers),
        "primaryLayers",
        "required_nonempty_list",
    )
    for i, layer in enumerate(layers if isinstance(layers, list) else []):
        f = f"primaryLayers[{i}]"
        if not isinstance(layer, dict):
            need(False, f, "not_an_object")
            continue
        track(layer.get("id"), f"{f}.id")
        need(is_text(layer.get("name")), f"{f}.name", "required_string")
        need(is_text(layer.get("summary")), f"{f}.summary", "required_string")
        if "sublayers" not in layer:
            check_segments(layer.get("segments"), f"{f}.segments")
            continue
        subs = layer["sublayers"]
        need(
            isinstance(subs, list) and len(subs) >= 2, f"{f}.sublayers", "at_least_two"
        )
        if "segments" in layer:
            check_segments(layer["segments"], f"{f}.segments")
        for j, sub in enumerate(subs if isinstance(subs, list) else []):
            g = f"{f}.sublayers[{j}]"
            if not isinstance(sub, dict):
                need(False, g, "not_an_object")
                continue
            track(sub.get("id"), f"{g}.id")
            need(is_text(sub.get("name")), f"{g}.name", "required_string")
            need("summary" not in sub, f"{g}.summary", "sublayer_has_no_summary")
            need("sublayers" not in sub, f"{g}.sublayers", "one_level_of_sublayers")
            check_segments(sub.get("segments"), f"{g}.segments")
    if isinstance(layers, list):
        names = [la.get("name") for la in layers if isinstance(la, dict)]
        if "Tests" in names:
            need(names[-1] == "Tests", "primaryLayers", "tests_layer_must_be_last")

    for key in ("productChanges", "internalChanges"):
        items = m.get(key)
        need(isinstance(items, list), key, "required_list")
        items = items if isinstance(items, list) else []
        need(len(items) <= 25, key, "too_big")
        for i, item in enumerate(items):
            f = f"{key}[{i}]"
            if not isinstance(item, dict):
                need(False, f, "not_an_object")
                continue
            track(item.get("id"), f"{f}.id")
            need(
                item.get("impact") in ("major", "minor"), f"{f}.impact", "invalid_enum"
            )
            if key == "productChanges":
                fields = ("title", "surface", "after")
                need(len(str(item.get("surface", ""))) <= 80, f"{f}.surface", "too_big")
                if "before" in item:
                    need(is_text(item["before"]), f"{f}.before", "required_string")
            else:
                fields = ("title", "summary", "whyItMatters")
                category = item.get("category")
                need(isinstance(category, str) and category in CATEGORIES, f"{f}.category",
                     "invalid_enum")  # fmt: skip
            for name in fields:
                need(is_text(item.get(name)), f"{f}.{name}", "required_string")
            check_refs(item.get("refs"), f"{f}.refs", True)

    if "architecture" in m:
        check_architecture(m["architecture"], need, track, check_refs)
    return issues


def check_architecture(arch, need, track, check_refs) -> None:
    if not isinstance(arch, dict):
        need(False, "architecture", "not_an_object")
        return
    nodes, edges = arch.get("nodes"), arch.get("edges")
    need(isinstance(nodes, list) and 2 <= len(nodes) <= 20, "architecture.nodes",
         "between_2_and_20")  # fmt: skip
    need(
        isinstance(edges, list) and len(edges) <= 30, "architecture.edges", "at_most_30"
    )
    nodes = nodes if isinstance(nodes, list) else []
    edges = edges if isinstance(edges, list) else []
    groups: dict = {}
    for i, node in enumerate(nodes):
        f = f"architecture.nodes[{i}]"
        if not isinstance(node, dict):
            need(False, f, "not_an_object")
            continue
        track(node.get("id"), f"{f}.id")
        kind, change = node.get("kind"), node.get("change")
        need(isinstance(kind, str) and kind in NODE_KINDS, f"{f}.kind", "invalid_enum")
        need(
            isinstance(change, str) and change in CHANGES, f"{f}.change", "invalid_enum"
        )
        label = node.get("label")
        need(
            is_text(label) and len(label) <= 40,
            f"{f}.label",
            "required_string_at_most_40",
        )
        members = node.get("members")
        if "members" in node:
            need(isinstance(members, list) and len(members) <= 8
                 and all(isinstance(x, str) and 0 < len(x) <= 80 for x in members),
                 f"{f}.members", "too_big")  # fmt: skip
        if isinstance(kind, str) and kind in CODE_KINDS:
            need(isinstance(members, list) and len(members) >= 1, f"{f}.members",
                 "between_1_and_8")  # fmt: skip
        group = node.get("group")
        need(group is None or isinstance(group, str), f"{f}.group", "invalid_group")
        groups.setdefault(group if isinstance(group, str) else None, []).append(i)
        # Changed in-repo nodes cite their definition; context and external nodes may omit refs.
        cited = isinstance(change, str) and change != "context" and kind != "external"
        check_refs(node.get("refs"), f"{f}.refs", cited)
    need(len(groups) <= 4, "architecture.nodes", "at_most_4_groups")
    for group, members in groups.items():
        need(len(members) <= 8, "architecture.nodes", f"group_over_8_nodes:{group}")
    node_ids = {
        n.get("id") for n in nodes if isinstance(n, dict) and is_text(n.get("id"))
    }
    touched = set()
    for i, edge in enumerate(edges):
        f = f"architecture.edges[{i}]"
        if not isinstance(edge, dict):
            need(False, f, "not_an_object")
            continue
        for end in ("from", "to"):
            target = edge.get(end)
            need(
                isinstance(target, str) and target in node_ids,
                f"{f}.{end}",
                "unknown_node",
            )
            touched.add(target if isinstance(target, str) else None)
        kind = edge.get("kind")
        need(isinstance(kind, str) and kind in EDGE_KINDS, f"{f}.kind", "invalid_enum")
        label = edge.get("label")
        need(
            is_text(label) and len(label) <= 24,
            f"{f}.label",
            "required_string_at_most_24",
        )
    for i, node in enumerate(nodes):
        if isinstance(node, dict):
            need(
                is_text(node.get("id")) and node["id"] in touched,
                f"architecture.nodes[{i}]",
                "node_without_edge",
            )


# ---------------------------------------------------------------- diff


def require_commits(repo: str, *shas: str) -> None:
    for sha in shas:
        kind = git(repo, "cat-file", "-t", sha)
        if kind.returncode or kind.stdout.strip() != b"commit":
            detail = decode(kind.stderr).strip()[-300:] or f"{sha} is not a commit"
            raise Invalid("local_diff_unavailable", detail=detail)


def changed_lines(repo: str, base: str, head: str) -> dict[str, dict]:
    """Map each changed file to its old-side and new-side changed line numbers."""
    return {
        key: {k: f[k] for k in ("status", "oldPath", "old", "new")}
        for key, f in parse_diff(repo, base, head).items()
    }


HEADER_FACT = re.compile(
    rb"(old mode|new mode|new file mode|deleted file mode|similarity index|Binary files) "
)


def parse_diff(repo: str, base: str, head: str) -> dict[str, dict]:
    """Map each changed file to its status, old path, changed line numbers and diff rows.

    Paths come from the NUL-delimited file list, never from patch headers, which Git quotes or
    pads. Rows are ("hunk", header bytes) or (side, line number, line bytes) in patch order.
    """
    require_commits(repo, base, head)
    status = git(repo, "diff", *DIFF_OPTIONS, "--name-status", "-z", f"{base}..{head}")
    diff = git(repo, "diff", *DIFF_OPTIONS, "-U0", f"{base}..{head}")
    if status.returncode or diff.returncode:
        detail = decode(status.stderr or diff.stderr).strip()[-500:]
        raise Invalid("local_diff_unavailable", detail=detail)
    parts = status.stdout.split(b"\0")
    entries = []
    i = 0
    while i < len(parts) and parts[i]:
        code = decode(parts[i])[0]
        if code in "RC":
            entries.append((code, decode(parts[i + 1]), decode(parts[i + 2])))
            i += 3
        else:
            entries.append((code, decode(parts[i + 1]), decode(parts[i + 1])))
            i += 2
    chunks = re.split(rb"^diff --git .*\n", diff.stdout, flags=re.M)[1:]
    files: dict[str, dict] = {}
    at = 0
    for code, old_path, new_path in entries:
        # A type change (T), such as a file replaced by a symlink, is a deletion chunk followed by
        # an addition chunk for the same path.
        take = 2 if code == "T" else 1
        if at + take > len(chunks):
            raise Invalid(
                "local_diff_unavailable",
                detail="could not pair the diff with its file list",
            )
        old: set[int] = set()
        new: set[int] = set()
        rows: list[tuple] = []
        header: list[bytes] = []
        for chunk in chunks[at : at + take]:
            o = n = 0
            started = False
            for line in chunk.split(b"\n"):
                h = HUNK.match(line)
                if h:
                    o, n = int(h.group(1)), int(h.group(2))
                    started = True
                    rows.append(("hunk", line))
                    continue
                if not started:
                    # file headers come before the first hunk; keep the ones a reviewer needs,
                    # such as a mode change, a rename's similarity or a binary file
                    if HEADER_FACT.match(line):
                        header.append(line)
                    continue
                if line.startswith(b"-"):
                    old.add(o)
                    rows.append(("old", o, line[1:]))
                    o += 1
                elif line.startswith(b"+"):
                    new.add(n)
                    rows.append(("new", n, line[1:]))
                    n += 1
                elif line.startswith(b" "):
                    o += 1
                    n += 1
                elif line.startswith(b"\\") and rows and rows[-1][0] != "hunk":
                    # `\ No newline at end of file` belongs to the row above; it is not a line
                    rows[-1] = (*rows[-1], "no newline at end of file")
        at += take
        key = old_path if code == "D" else new_path
        files[key] = {"status": code, "oldPath": old_path, "newPath": new_path,
                      "old": old, "new": new, "rows": rows, "header": header}  # fmt: skip
    if at != len(chunks):
        raise Invalid(
            "local_diff_unavailable",
            detail="could not pair the diff with its file list",
        )
    return files


def ranges(lines) -> list[list[int]]:
    out: list[list[int]] = []
    for n in sorted(lines):
        if out and n == out[-1][1] + 1:
            out[-1][1] = n
        else:
            out.append([n, n])
    return out


# ---------------------------------------------------------------- coverage


def claims_of(segments: list[dict], files: dict, field: str, empty: list, overlaps: list,
              layer_id: str) -> set:  # fmt: skip
    claimed: set = set()
    for i, seg in enumerate(segments):
        path = seg["path"]
        f = files.get(path)
        if f is None:
            empty.append(
                {"field": f"{field}[{i}]", "segment": seg, "reason": "path_not_in_diff"}
            )
            continue
        got: set = set()
        for side in [seg["side"]] if "side" in seg else ["old", "new"]:
            for n in f[side]:
                if "startLine" not in seg or seg["startLine"] <= n <= seg["endLine"]:
                    got.add((path, side, n))
        if "side" not in seg and not f["old"] and not f["new"]:
            got.add((path, HEADER, 0))
        if not got:
            empty.append(
                {"field": f"{field}[{i}]", "segment": seg, "reason": "no_changed_lines"}
            )
        twice = got & claimed
        if twice:
            overlaps.append({"layerIds": [layer_id], "field": f"{field}[{i}]",
                             "tokens": sorted(twice)[:20]})  # fmt: skip
        claimed |= got
    return claimed


def check_coverage(m: dict, files: dict) -> tuple[dict, list[dict], list[dict]]:
    leaves: list[tuple[str, set]] = []
    sub_issues: list[dict] = []
    empty: list[dict] = []
    overlaps: list[dict] = []
    for i, layer in enumerate(m["primaryLayers"]):
        f = f"primaryLayers[{i}]"
        if "sublayers" not in layer:
            claims = claims_of(
                layer["segments"], files, f"{f}.segments", empty, overlaps, layer["id"]
            )
            leaves.append((layer["id"], claims))
            continue
        union: set = set()
        for j, sub in enumerate(layer["sublayers"]):
            field = f"{f}.sublayers[{j}].segments"
            leaves.append(
                (
                    sub["id"],
                    claims_of(
                        sub["segments"], files, field, empty, overlaps, sub["id"]
                    ),
                )
            )
            union |= leaves[-1][1]
        if "segments" in layer:
            own = claims_of(
                layer["segments"], files, f"{f}.segments", empty, [], layer["id"]
            )
            if own != union:
                sub_issues.append({"layerId": layer["id"], "issue": "parent_segments_differ_from_children",
                                   "onlyInParent": len(own - union), "onlyInChildren": len(union - own)})  # fmt: skip
    owners: dict = {}
    for layer_id, claims in leaves:
        for token in claims:
            owners.setdefault(token, []).append(layer_id)
    shared: dict = {}
    for (path, side, n), ids in owners.items():
        if len(ids) > 1:
            shared.setdefault((path, side, tuple(ids)), []).append(n)
    overlaps += [{"path": p, "side": s, "layerIds": list(ids), "lines": ranges(ns)}
                 for (p, s, ids), ns in shared.items()]  # fmt: skip
    uncovered = []
    for path, f in files.items():
        for side in ("old", "new"):
            missing = {n for n in f[side] if (path, side, n) not in owners}
            if missing:
                uncovered.append({"path": path, "side": side, "lines": ranges(missing)})
        if not f["old"] and not f["new"] and (path, HEADER, 0) not in owners:
            uncovered.append({"path": path, "side": HEADER, "changedLineBounds": [0, 0],
                              "reason": "header-only change needs a whole-file segment without side"})  # fmt: skip
    result = {"uncovered": uncovered, "overlaps": overlaps, "sublayerIssues": sub_issues,
              "emptySegments": empty}  # fmt: skip
    sizes, warnings = [], []
    for layer_id, claims in leaves:
        adds = sum(1 for _, side, _ in claims if side == "new")
        dels = sum(1 for _, side, _ in claims if side == "old")
        size = {
            "layerId": layer_id,
            "additions": adds,
            "deletions": dels,
            "changedLines": adds + dels,
        }
        sizes.append(size)
        if adds + dels > WARN_LINES:
            warnings.append({**size, "exceedsHardCap": adds + dels > HARD_CAP})
    return result, warnings, sizes


# ---------------------------------------------------------------- insights


def check_insights(m: dict, files: dict, repo: str) -> tuple[list[dict], list[dict]]:
    issues: list[dict] = []
    labels: list[dict] = []
    cache: dict = {}
    changed_new = {k for k, f in files.items() if f["status"] != "D"}
    changed_old = {f["oldPath"] for f in files.values() if f["status"] != "A"}

    def text(side: str, path: str):
        key = (side, path)
        if key not in cache:
            rev = m["headSha"] if side == "new" else m["baseSha"]
            shown = git(repo, "show", f"{rev}:{path}")
            # Split on LF only, as Git numbers lines, then decode each line for matching.
            body = shown.stdout.split(b"\n")
            if body and body[-1] == b"":
                body.pop()
            cache[key] = [decode(x) for x in body] if shown.returncode == 0 else None
        return cache[key]

    def check_item(refs, field: str) -> tuple[bool, bool, bool]:
        """Whether the refs cite a changed file, cite a symbol definition, and cite the old side."""
        cites_changed = cites_symbol = cites_old = (
            False  # cites_old: an old-side definition
        )
        for k, ref in enumerate(refs or []):
            r = f"{field}.refs[{k}]"
            side, path = ref.get("side", "new"), ref["path"]
            changed = path in (changed_new if side == "new" else changed_old)
            cites_changed |= changed
            lines = text(side, path)
            if lines is None:
                near = [
                    p for p in files if p.rsplit("/", 1)[-1] == path.rsplit("/", 1)[-1]
                ]
                hint = f" Closest changed path: {near[0]}." if near else ""
                issues.append(
                    {
                        "field": r,
                        "message": f"{path} does not exist on the {side} side.{hint}",
                    }
                )
                continue
            bad_bounds = False
            for key in ("line", "endLine"):
                if key in ref and ref[key] > len(lines):
                    bad_bounds = True
                    issues.append({"field": f"{r}.{key}",
                                   "message": f"{key} {ref[key]} is past the end of {path} ({len(lines)} lines)."})  # fmt: skip
            if "symbol" in ref:
                name = ref["symbol"].split(".")[-1]
                word = re.compile(rf"(?<![\w$]){re.escape(name)}(?![\w$])")
                if "line" not in ref:
                    issues.append(
                        {
                            "field": f"{r}.symbol",
                            "message": "symbol needs the line that defines it.",
                        }
                    )
                elif not bad_bounds and not word.search(lines[ref["line"] - 1]):
                    hits = [n for n, t in enumerate(lines, 1) if word.search(t)][:10]
                    issues.append({"field": f"{r}.symbol",
                                   "message": f"line {ref['line']} does not name {name}; lines that do: {hits}"})  # fmt: skip
                elif not bad_bounds and changed:
                    cites_symbol = True
                    cites_old |= side == "old"
        return cites_changed, cites_symbol, cites_old

    for key in ("productChanges", "internalChanges"):
        for i, item in enumerate(m.get(key, [])):
            if not check_item(item.get("refs"), f"{key}[{i}]")[0]:
                issues.append(
                    {
                        "field": f"{key}[{i}].refs",
                        "message": "cites no file this PR changes.",
                    }
                )
    for i, node in enumerate((m.get("architecture") or {}).get("nodes", [])):
        f = f"architecture.nodes[{i}]"
        _, cites_symbol, cites_old = check_item(node.get("refs"), f)
        if node.get("change") != "context" and node.get("kind") != "external":
            if not cites_symbol:
                issues.append({"field": f"{f}.refs",
                               "message": "cite a changed file at a definition, with symbol and line."})  # fmt: skip
            if node.get("change") == "removed" and not cites_old:
                issues.append(
                    {
                        "field": f"{f}.refs",
                        "message": "a removed node cites its old-side definition, with symbol and line.",
                    }
                )
        label, kind = node.get("label", ""), node.get("kind", "")
        if label.endswith("…") or label.endswith("..."):
            labels.append(
                {
                    "field": f"{f}.label",
                    "message": "label is cut short; use a shorter name.",
                }
            )
        if kind == "prompt" and not re.match(
            r"^(System prompt|System reminder|Tool description|Skill):", label
        ):
            labels.append(
                {"field": f"{f}.label", "message": "prompt label needs its prefix."}
            )
        if kind == "route" and not ROUTE_LABEL.match(label):
            labels.append({"field": f"{f}.label",
                           "message": "route label is not a method and path, a path family, or an RPC name."})  # fmt: skip
        if kind not in CODE_KINDS and re.search(rf"\b{re.escape(kind)}\b", label, re.I):
            labels.append(
                {
                    "field": f"{f}.label",
                    "message": f"exact name repeats its kind ({kind}).",
                }
            )
    return issues, labels


def validate(m, repo: str) -> dict:
    issues = check_schema(m)
    if issues:
        raise Invalid("invalid_manifest", stage="input", issues=issues)
    files = changed_lines(repo, m["baseSha"], m["headSha"])
    coverage, warnings, sizes = check_coverage(m, files)
    if any(coverage.values()):
        raise Invalid("invalid_coverage", **coverage, sectionSizeWarnings=warnings)
    insight_issues, labels = check_insights(m, files, repo)
    if insight_issues:
        raise Invalid(
            "invalid_insights",
            insightIssues=insight_issues,
            sectionSizeWarnings=warnings,
        )
    return {"status": "valid", "stage": "local_validation", "sectionSizeWarnings": warnings,
            "labelWarnings": labels, "sections": sizes}  # fmt: skip


def main() -> None:
    parser = argparse.ArgumentParser(
        description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter
    )
    parser.add_argument(
        "--repo",
        default=".",
        help="checkout to diff in (default: the current directory)",
    )
    args = parser.parse_args()
    try:
        manifest = json.load(sys.stdin)
    except json.JSONDecodeError as error:
        print(json.dumps({"status": "invalid", "code": "invalid_manifest", "stage": "input",
                          "issues": [{"field": "", "issue": f"invalid_json: {error}"}]}), file=sys.stderr)  # fmt: skip
        sys.exit(1)
    try:
        print(json.dumps(validate(manifest, args.repo), indent=2))
    except Invalid as error:
        print(json.dumps(error.payload, indent=2, default=str), file=sys.stderr)
        sys.exit(1)


if __name__ == "__main__":
    main()
