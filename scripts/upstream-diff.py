#!/usr/bin/env python3
"""Show what changed upstream in the paths that wrapped skills load.

Usage: upstream-diff.py <repository> [--to REV] [--patch] [--check]

--check confirms that every wrapped path exists at the pinned revision, and that a wrapper of a
single upstream SKILL.md keeps upstream's parsed YAML frontmatter and agents/openai.yaml identical
except for invocation policy (disable-model-invocation and policy.allow_implicit_invocation).
"""

from __future__ import annotations

import argparse
import base64
import binascii
import datetime
import fnmatch
import hashlib
import json
import math
import re
import subprocess
import sys
from pathlib import Path

try:
    import yaml
except ModuleNotFoundError:
    yaml = None  # type: ignore[assignment]

ROOT = Path(__file__).resolve().parents[1]
PINS = ROOT / "skills" / "references" / "upstream-pins.json"
CHECKOUT = ROOT / "skills" / "librarian" / "checkout.sh"
UPSTREAM_LINE = re.compile(r"^Upstream: `([^`]+)`((?: · `[^`]+`)+)\s*$", re.MULTILINE)
OPENING_FRONTMATTER_RE = re.compile(r"^---[ \t]*(?:\r?\n|$)")
FRONTMATTER_RE = re.compile(
    r"^---[ \t]*\r?\n(.*?\r?\n)??---[ \t]*(?=\r?\n|$)", re.DOTALL
)
MAP_TAG = "tag:yaml.org,2002:map"
SEQ_TAG = "tag:yaml.org,2002:seq"
MERGE_TAG = "tag:yaml.org,2002:merge"
VALUE_TAG = "tag:yaml.org,2002:value"
NULL_TAG = "tag:yaml.org,2002:null"
BOOL_TAG = "tag:yaml.org,2002:bool"
INT_TAG = "tag:yaml.org,2002:int"
FLOAT_TAG = "tag:yaml.org,2002:float"
STR_TAG = "tag:yaml.org,2002:str"
BINARY_TAG = "tag:yaml.org,2002:binary"
TIMESTAMP_TAG = "tag:yaml.org,2002:timestamp"
SET_TAG = "tag:yaml.org,2002:set"
OMAP_TAG = "tag:yaml.org,2002:omap"
PAIRS_TAG = "tag:yaml.org,2002:pairs"
SCALAR_TAGS = frozenset(
    {NULL_TAG, BOOL_TAG, INT_TAG, FLOAT_TAG, STR_TAG, BINARY_TAG, TIMESTAMP_TAG}
)
MERGE_SOURCE_TAGS = frozenset({MAP_TAG, SET_TAG})
NULL_VALUES = frozenset({"", "~", "null", "Null", "NULL"})
STRICT_BOOL_VALUES = frozenset({"true", "True", "TRUE", "false", "False", "FALSE"})
BOOL_VALUES = STRICT_BOOL_VALUES | frozenset(
    {"yes", "Yes", "YES", "no", "No", "NO", "on", "On", "ON", "off", "Off", "OFF"}
)
INT_RE = re.compile(
    r"(?:[-+]?0b[0-1][0-1_]*|[-+]?0[0-7_]+|[-+]?(?:0|[1-9][0-9_]*)|[-+]?0x[0-9a-fA-F][0-9a-fA-F_]*|[-+]?[1-9][0-9_]*(?::[0-5]?[0-9])+)"
)
FLOAT_RE = re.compile(
    r"(?:[-+]?(?:[0-9][0-9_]*)\.[0-9_]*(?:[eE][-+]?[0-9]+)?|[-+]?\.[0-9][0-9_]*(?:[eE][-+]?[0-9]+)?|[-+]?(?:0|[1-9][0-9_]*)(?:[eE][-+]?[0-9]+)?|[-+]?[0-9][0-9_]*(?::[0-5]?[0-9])+\.[0-9_]*|[-+]?\.(?:inf|Inf|INF)|\.(?:nan|NaN|NAN))"
)
BASE64_RE = re.compile(
    r"(?:[A-Za-z0-9+/]{4})*(?:[A-Za-z0-9+/]{2}==|[A-Za-z0-9+/]{3}=)?"
)


def _require_yaml():
    if yaml is None:
        raise RuntimeError("Missing YAML parser. Run python3 -m pip install pyyaml.")
    return yaml


def wrapped_paths(repository: str) -> dict[str, list[str]]:
    """Map each wrapper skill name to the upstream paths it loads from `repository`."""
    found: dict[str, list[str]] = {}
    for skill in sorted((ROOT / "skills").glob("*/SKILL.md")):
        match = UPSTREAM_LINE.search(skill.read_text(encoding="utf-8"))
        if match and match.group(1) == repository:
            found[skill.parent.name] = re.findall(r"`([^`]+)`", match.group(2))
    return found


def _digest(payload: object) -> str:
    encoded = json.dumps(payload, separators=(",", ":"), ensure_ascii=False).encode(
        "utf-8"
    )
    return hashlib.sha256(encoded).hexdigest()


NULL_DIGEST = _digest(["scalar", "null", ""])


def _is_strict_bool(node: yaml.Node) -> bool:
    y = _require_yaml()
    return (
        isinstance(node, y.ScalarNode)
        and node.tag == BOOL_TAG
        and node.value in STRICT_BOOL_VALUES
    )


def _canonicalize_scalar(node: yaml.ScalarNode, loader: yaml.SafeLoader) -> str:
    y = _require_yaml()
    if node.tag not in SCALAR_TAGS:
        raise ValueError(f"invalid YAML scalar tag: {node.tag}")
    if node.tag == NULL_TAG:
        if node.value not in NULL_VALUES:
            raise ValueError(f"invalid YAML null scalar: {node.value!r}")
        return NULL_DIGEST
    if node.tag == STR_TAG:
        return _digest(["scalar", "str", node.value])
    if node.tag == BINARY_TAG:
        compact = re.sub(r"[ \t\r\n]+", "", node.value)
        if not BASE64_RE.fullmatch(compact):
            raise ValueError(f"invalid YAML binary scalar: {node.value!r}")
        try:
            raw = base64.b64decode(compact.encode("ascii"), validate=True)
        except (UnicodeEncodeError, binascii.Error, ValueError) as exc:
            raise ValueError(f"invalid YAML binary scalar: {exc}") from exc
        return _digest(["scalar", "bytes", raw.hex()])
    if node.tag == BOOL_TAG and node.value not in BOOL_VALUES:
        raise ValueError(f"invalid YAML bool scalar: {node.value!r}")
    if node.tag == INT_TAG and not INT_RE.fullmatch(node.value):
        raise ValueError(f"invalid YAML int scalar: {node.value!r}")
    if node.tag == FLOAT_TAG and not FLOAT_RE.fullmatch(node.value):
        raise ValueError(f"invalid YAML float scalar: {node.value!r}")
    if node.tag == TIMESTAMP_TAG:
        ts_match = y.SafeLoader.timestamp_regexp.fullmatch(node.value)
        if not ts_match:
            raise ValueError(f"invalid YAML timestamp: {node.value!r}")
        tz_hour_raw = ts_match.group("tz_hour")
        tz_minute_raw = ts_match.group("tz_minute")
        if tz_hour_raw is not None and int(tz_hour_raw) > 23:
            raise ValueError(f"invalid YAML timestamp offset: {node.value!r}")
        if tz_minute_raw is not None and int(tz_minute_raw) > 59:
            raise ValueError(f"invalid YAML timestamp offset: {node.value!r}")

    try:
        val = loader.construct_object(node)
    except (
        y.YAMLError,
        ValueError,
        KeyError,
        IndexError,
        OverflowError,
        TypeError,
    ) as exc:
        raise ValueError(f"invalid YAML scalar: {exc}") from exc

    if val is None:
        return NULL_DIGEST
    if isinstance(val, bool):
        return _digest(["scalar", "bool", "true" if val else "false"])
    if isinstance(val, int):
        return _digest(["scalar", "int", str(val)])
    if isinstance(val, float):
        if math.isnan(val):
            float_repr = "nan"
        elif val == 0.0 and math.copysign(1.0, val) < 0:
            float_repr = "-0.0"
        else:
            float_repr = repr(val)
        return _digest(["scalar", "float", float_repr])
    if isinstance(val, str):
        return _digest(["scalar", "str", val])
    if isinstance(val, bytes):
        return _digest(["scalar", "bytes", val.hex()])
    if isinstance(val, datetime.datetime):
        offset = val.utcoffset()
        if offset is not None:
            # Convert offset-aware timestamps via exact integer microseconds so extreme dates never overflow astimezone().
            local_us = (
                (val.toordinal() - 1) * 86_400
                + val.hour * 3600
                + val.minute * 60
                + val.second
            ) * 1_000_000 + val.microsecond
            offset_us = (
                offset.days * 86_400 + offset.seconds
            ) * 1_000_000 + offset.microseconds
            return _digest(["scalar", "datetime-utc", str(local_us - offset_us)])
        return _digest(["scalar", "datetime-naive", val.isoformat()])
    if isinstance(val, datetime.date):
        return _digest(["scalar", "date", val.isoformat()])
    return _digest(["scalar", node.tag, repr(val)])


def _canonicalize_mapping_key(
    k_node: yaml.Node,
    loader: yaml.SafeLoader,
    visiting: set[int],
    memo: dict[int, str],
    merge_memo: dict[int, dict[str, tuple[yaml.Node, yaml.Node]]],
) -> str:
    y = _require_yaml()
    if isinstance(k_node, y.ScalarNode) and k_node.tag == VALUE_TAG:
        if k_node.value != "=":
            raise ValueError(f"invalid YAML value key: {k_node.value!r}")
        # PyYAML accepts `=` (tag:yaml.org,2002:value) as string key "=" without mutating shared AST nodes.
        return _str_key_digest("=")
    return _canonicalize_node(k_node, loader, visiting, memo, merge_memo)


def _resolve_mapping_entries(
    node: yaml.MappingNode,
    loader: yaml.SafeLoader,
    visiting: set[int],
    memo: dict[int, str],
    merge_memo: dict[int, dict[str, tuple[yaml.Node, yaml.Node]]],
) -> dict[str, tuple[yaml.Node, yaml.Node]]:
    y = _require_yaml()
    node_id = id(node)
    if node_id in merge_memo:
        return merge_memo[node_id]
    if node_id in visiting:
        raise ValueError("cyclic YAML alias")
    visiting.add(node_id)
    try:
        explicit: dict[str, tuple[yaml.Node, yaml.Node]] = {}
        merge_nodes: list[yaml.Node] = []
        saw_merge = False
        for k_node, v_node in node.value:
            if isinstance(k_node, y.ScalarNode) and k_node.tag == MERGE_TAG:
                if k_node.value != "<<":
                    raise ValueError(f"invalid YAML merge key: {k_node.value!r}")
                if saw_merge:
                    raise ValueError("duplicate YAML merge key")
                saw_merge = True
                merge_nodes.append(v_node)
                continue
            ck = _canonicalize_mapping_key(k_node, loader, visiting, memo, merge_memo)
            if ck in explicit:
                raise ValueError("duplicate YAML key")
            explicit[ck] = (k_node, v_node)

        merged: dict[str, tuple[yaml.Node, yaml.Node]] = {}
        for merge_target in merge_nodes:
            if (
                isinstance(merge_target, y.MappingNode)
                and merge_target.tag in MERGE_SOURCE_TAGS
            ):
                targets = [merge_target]
            elif (
                isinstance(merge_target, y.SequenceNode)
                and merge_target.tag == SEQ_TAG
                and all(
                    isinstance(item, y.MappingNode) and item.tag in MERGE_SOURCE_TAGS
                    for item in merge_target.value
                )
            ):
                targets = list(merge_target.value)
            else:
                raise ValueError("invalid YAML merge target")

            for target_map in targets:
                target_entries = _resolve_mapping_entries(
                    target_map, loader, visiting, memo, merge_memo
                )
                for ck, pair in target_entries.items():
                    if ck in explicit or ck in merged:
                        _canonicalize_node(pair[1], loader, visiting, memo, merge_memo)
                        continue
                    merged[ck] = pair

        merged.update(explicit)
        if node.tag == SET_TAG:
            for _, v_node in merged.values():
                if (
                    _canonicalize_node(v_node, loader, visiting, memo, merge_memo)
                    != NULL_DIGEST
                ):
                    raise ValueError("invalid YAML set member value")
        merge_memo[node_id] = merged
        return merged
    finally:
        visiting.discard(node_id)


def _canonicalize_node(
    node: yaml.Node,
    loader: yaml.SafeLoader,
    visiting: set[int],
    memo: dict[int, str],
    merge_memo: dict[int, dict[str, tuple[yaml.Node, yaml.Node]]],
) -> str:
    y = _require_yaml()
    node_id = id(node)
    if node_id in memo:
        return memo[node_id]
    if node_id in visiting:
        raise ValueError("cyclic YAML alias")
    visiting.add(node_id)
    try:
        if isinstance(node, y.ScalarNode):
            digest = _canonicalize_scalar(node, loader)
        elif isinstance(node, y.SequenceNode):
            if node.tag == SEQ_TAG:
                items = [
                    _canonicalize_node(el, loader, visiting, memo, merge_memo)
                    for el in node.value
                ]
                digest = _digest(["sequence", SEQ_TAG, items])
            elif node.tag in (OMAP_TAG, PAIRS_TAG):
                items_kv: list[list[str]] = []
                seen_keys: set[str] = set()
                for el in node.value:
                    if not (
                        isinstance(el, y.MappingNode)
                        and el.tag == MAP_TAG
                        and len(el.value) == 1
                    ):
                        raise ValueError(f"invalid YAML {node.tag} entry")
                    el_id = id(el)
                    if el_id in visiting:
                        raise ValueError("cyclic YAML alias")
                    visiting.add(el_id)
                    try:
                        k_node, v_node = el.value[0]
                        ck = _canonicalize_node(
                            k_node, loader, visiting, memo, merge_memo
                        )
                        if node.tag == OMAP_TAG:
                            if ck in seen_keys:
                                raise ValueError("duplicate YAML key")
                            seen_keys.add(ck)
                        cv = _canonicalize_node(
                            v_node, loader, visiting, memo, merge_memo
                        )
                        items_kv.append([ck, cv])
                    finally:
                        visiting.discard(el_id)
                digest = _digest(["sequence", node.tag, items_kv])
            else:
                raise ValueError(f"invalid YAML sequence tag: {node.tag}")
        elif isinstance(node, y.MappingNode):
            if node.tag not in (MAP_TAG, SET_TAG):
                raise ValueError(f"invalid YAML mapping tag: {node.tag}")
            visiting.remove(node_id)
            try:
                effective = _resolve_mapping_entries(
                    node, loader, visiting, memo, merge_memo
                )
            finally:
                visiting.add(node_id)
            pairs = sorted(
                [
                    ck,
                    _canonicalize_node(v_node, loader, visiting, memo, merge_memo),
                ]
                for ck, (_, v_node) in effective.items()
            )
            digest = _digest(["mapping", node.tag, pairs])
        else:
            raise ValueError(f"unsupported YAML node: {type(node).__name__}")
        memo[node_id] = digest
        return digest
    finally:
        visiting.discard(node_id)


def _compose_single(text: str, label: str) -> tuple[yaml.Node | None, yaml.SafeLoader]:
    y = _require_yaml()
    loader = y.SafeLoader(text)
    try:
        node = loader.get_single_node()
    except y.YAMLError as exc:
        loader.dispose()
        raise ValueError(f"invalid YAML in {label}: {exc}") from exc
    return node, loader


def _str_key_digest(value: str) -> str:
    return _digest(["scalar", "str", value])


def frontmatter_without_invocation(text: str) -> tuple[str, str]:
    """Return canonical YAML frontmatter digest excluding root disable-model-invocation."""
    y = _require_yaml()
    if not OPENING_FRONTMATTER_RE.match(text):
        return ("absent", "")
    match = FRONTMATTER_RE.match(text)
    if not match:
        raise ValueError("unterminated YAML frontmatter")
    body = match.group(1) or ""
    node, loader = _compose_single(body, "frontmatter")
    try:
        if node is None:
            return ("empty", "")
        memo: dict[int, str] = {}
        merge_memo: dict[int, dict[str, tuple[yaml.Node, yaml.Node]]] = {}
        visiting: set[int] = set()
        if not (isinstance(node, y.MappingNode) and node.tag == MAP_TAG):
            return (
                "yaml",
                _canonicalize_node(node, loader, visiting, memo, merge_memo),
            )

        effective = dict(
            _resolve_mapping_entries(node, loader, visiting, memo, merge_memo)
        )
        dmi_key = _str_key_digest("disable-model-invocation")
        removed = False
        if dmi_key in effective:
            _, v_node = effective.pop(dmi_key)
            if not _is_strict_bool(v_node):
                raise ValueError("disable-model-invocation must be a boolean")
            removed = True

        if removed and not effective:
            return ("empty", "")
        pairs = sorted(
            [
                ck,
                _canonicalize_node(v_node, loader, visiting, memo, merge_memo),
            ]
            for ck, (_, v_node) in effective.items()
        )
        return ("yaml", _digest(["mapping", MAP_TAG, pairs]))
    finally:
        loader.dispose()


def _normalize_policy_mapping(
    node: yaml.MappingNode,
    loader: yaml.SafeLoader,
    visiting: set[int],
    memo: dict[int, str],
    merge_memo: dict[int, dict[str, tuple[yaml.Node, yaml.Node]]],
) -> tuple[str | None, bool]:
    """Strip allow_implicit_invocation from an ordinary policy MappingNode."""
    effective = dict(_resolve_mapping_entries(node, loader, visiting, memo, merge_memo))
    allow_key = _str_key_digest("allow_implicit_invocation")
    if allow_key not in effective:
        return _canonicalize_node(node, loader, visiting, memo, merge_memo), False

    _, cv_node = effective.pop(allow_key)
    if not _is_strict_bool(cv_node):
        raise ValueError("policy.allow_implicit_invocation must be a boolean")
    if not effective:
        return None, True
    pairs = sorted(
        [
            ck,
            _canonicalize_node(v_node, loader, visiting, memo, merge_memo),
        ]
        for ck, (_, v_node) in effective.items()
    )
    return _digest(["mapping", MAP_TAG, pairs]), True


def openai_yaml_without_invocation(text: str | None) -> tuple[str, str]:
    """Return canonical agents/openai.yaml digest excluding policy.allow_implicit_invocation."""
    y = _require_yaml()
    if text is None:
        return ("absent", "")
    node, loader = _compose_single(text, "agents/openai.yaml")
    try:
        if node is None:
            return ("empty", "")
        memo: dict[int, str] = {}
        merge_memo: dict[int, dict[str, tuple[yaml.Node, yaml.Node]]] = {}
        visiting: set[int] = set()
        if not (isinstance(node, y.MappingNode) and node.tag == MAP_TAG):
            return (
                "yaml",
                _canonicalize_node(node, loader, visiting, memo, merge_memo),
            )

        effective = dict(
            _resolve_mapping_entries(node, loader, visiting, memo, merge_memo)
        )
        policy_key = _str_key_digest("policy")
        removed_invocation = False
        pairs: list[list[str]] = []

        for ck, (_, v_node) in effective.items():
            if (
                ck == policy_key
                and isinstance(v_node, y.MappingNode)
                and v_node.tag == MAP_TAG
            ):
                policy_digest, policy_removed = _normalize_policy_mapping(
                    v_node, loader, visiting, memo, merge_memo
                )
                if policy_removed:
                    removed_invocation = True
                if policy_digest is not None:
                    pairs.append([ck, policy_digest])
                continue
            pairs.append(
                [ck, _canonicalize_node(v_node, loader, visiting, memo, merge_memo)]
            )

        if removed_invocation and not pairs:
            return ("absent", "")
        return ("yaml", _digest(["mapping", MAP_TAG, sorted(pairs)]))
    finally:
        loader.dispose()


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

    if yaml is None:
        print(
            "Missing YAML parser. Run python3 -m pip install pyyaml.", file=sys.stderr
        )
        return 1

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
    file_set = set(files)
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
            try:
                upstream_fm = frontmatter_without_invocation(upstream)
            except ValueError as exc:
                missing.append(f"{name}: {exc} in upstream {paths[0]}")
                upstream_fm = None
            try:
                local_fm = frontmatter_without_invocation(local)
            except ValueError as exc:
                missing.append(f"{name}: {exc} in local SKILL.md")
                local_fm = None
            if (
                upstream_fm is not None
                and local_fm is not None
                and upstream_fm != local_fm
            ):
                missing.append(f"{name}: frontmatter differs from {paths[0]}")

            parent = Path(paths[0]).parent.as_posix()
            upstream_openai_path = (
                "agents/openai.yaml"
                if parent == "."
                else f"{parent}/agents/openai.yaml"
            )
            upstream_openai = (
                git(checkout, "show", f"{pin}:{upstream_openai_path}")
                if upstream_openai_path in file_set
                else None
            )
            local_openai_file = ROOT / "skills" / name / "agents" / "openai.yaml"
            local_openai = (
                local_openai_file.read_text(encoding="utf-8")
                if local_openai_file.is_file()
                else None
            )
            try:
                upstream_openai_ast = openai_yaml_without_invocation(upstream_openai)
            except ValueError as exc:
                missing.append(f"{name}: {exc} in upstream {upstream_openai_path}")
                upstream_openai_ast = None
            try:
                local_openai_ast = openai_yaml_without_invocation(local_openai)
            except ValueError as exc:
                missing.append(f"{name}: {exc} in local agents/openai.yaml")
                local_openai_ast = None
            if (
                upstream_openai_ast is not None
                and local_openai_ast is not None
                and upstream_openai_ast != local_openai_ast
            ):
                missing.append(
                    f"{name}: agents/openai.yaml differs from {upstream_openai_path}"
                )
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
