#!/usr/bin/env python3
"""List saved agent sessions for a workspace's directories across harnesses.

Reads session metadata only (id, directory, title, last activity, model) from
Claude Code, Codex, Antigravity, Pi and OpenCode. T3 Code threads are not
covered; search them through the T3 MCP tools. Transcript text is never printed.
"""

import argparse
import itertools
import json
import os
import shutil
import sqlite3
import sys
import tempfile
import tomllib
from contextlib import closing
from datetime import datetime, timezone
from pathlib import Path
from urllib.parse import unquote, urlparse

HOME = Path.home()
CLAUDE_HOME = Path(
    os.environ.get("CLAUDE_HOME")
    or os.environ.get("CLAUDE_CONFIG_DIR")
    or HOME / ".claude"
)
CODEX_HOME = Path(os.environ.get("CODEX_HOME") or HOME / ".codex")
AGENT_HOME = Path(os.environ.get("AGENT_HOME") or HOME / ".agents")
HEAD_LINES = 400
TITLE_LIMIT = 100


def expand_workspace_path(raw: str, home: Path, agent_home: Path) -> str:
    value = raw.strip()
    if not value:
        return ""
    if value == "~":
        return os.path.normpath(str(home))
    if value.startswith("~/"):
        return os.path.normpath(str(home / value[2:]))
    if value in ("$AGENT_HOME", "${AGENT_HOME}"):
        return os.path.normpath(str(agent_home))
    if value.startswith("$AGENT_HOME/"):
        return os.path.normpath(str(agent_home / value[len("$AGENT_HOME/") :]))
    if value.startswith("${AGENT_HOME}/"):
        return os.path.normpath(str(agent_home / value[len("${AGENT_HOME}/") :]))
    return os.path.normpath(value)


def workspace_directories(
    workspace: str, agent_home: Path, workspaces_file: Path | None = None
) -> list[str]:
    toml_path = (workspaces_file or (agent_home / "workspaces.toml")).expanduser()
    try:
        data = tomllib.loads(toml_path.read_text(encoding="utf-8"))
    except FileNotFoundError:
        return []
    except tomllib.TOMLDecodeError as error:
        raise ValueError(f"invalid workspaces.toml ({toml_path}): {error}") from error
    workspaces = data.get("workspaces")
    if not isinstance(workspaces, dict):
        return []
    ws = workspaces.get(workspace)
    if not isinstance(ws, dict):
        return []

    home = Path.home()
    candidates: list[str] = []
    raw_path = ws.get("path")
    if isinstance(raw_path, str) and raw_path.strip():
        candidates.append(raw_path)
    else:
        candidates.append(str(agent_home / "workspaces" / workspace))
    for key in ("code_roots", "extra_dirs"):
        items = ws.get(key)
        if isinstance(items, list):
            candidates.extend(item for item in items if isinstance(item, str))

    expanded = [expand_workspace_path(item, home, agent_home) for item in candidates]
    return list(dict.fromkeys(p for p in expanded if p))


def inside(cwd, directories):
    if not cwd:
        return False
    norm_cwd = os.path.normpath(cwd)
    real_cwd = os.path.realpath(cwd)
    for directory in directories:
        if not directory:
            continue
        norm_d = os.path.normpath(directory)
        real_d = os.path.realpath(directory)
        if norm_cwd == norm_d or norm_cwd.startswith(norm_d.rstrip("/") + "/"):
            return True
        if real_cwd == real_d or real_cwd.startswith(real_d.rstrip("/") + "/"):
            return True
    return False


def clip(text):
    text = " ".join((text or "").split())
    return text[:TITLE_LIMIT]


def iso_from_ms(value):
    return datetime.fromtimestamp(value / 1000, timezone.utc).strftime("%Y-%m-%d %H:%M")


def iso_from_mtime(path):
    return datetime.fromtimestamp(path.stat().st_mtime, timezone.utc).strftime(
        "%Y-%m-%d %H:%M"
    )


def first_text(content):
    if isinstance(content, str):
        return content
    if isinstance(content, list):
        for part in content:
            if isinstance(part, dict) and part.get("type") in ("text", "input_text"):
                return part.get("text", "")
    return ""


def head(path):
    with path.open(encoding="utf-8", errors="replace") as stream:
        for line in itertools.islice(stream, HEAD_LINES):
            try:
                entry = json.loads(line)
            except json.JSONDecodeError:
                continue
            if isinstance(entry, dict):
                yield entry


def claude_sessions(directories):
    root = CLAUDE_HOME / "projects"
    for path in root.glob("*/*.jsonl"):
        cwd = title = prompt = branch = None
        for entry in head(path):
            cwd = cwd or entry.get("cwd")
            branch = branch or entry.get("gitBranch")
            if entry.get("type") == "ai-title":
                title = entry.get("aiTitle")
            if entry.get("type") == "user" and not prompt:
                prompt = first_text(entry.get("message", {}).get("content"))
        if cwd and inside(cwd, directories):
            yield dict(
                harness="claude",
                id=path.stem,
                cwd=cwd,
                last=iso_from_mtime(path),
                title=clip(title or prompt),
                model="",
                ref=str(path),
                branch=branch or "",
            )


def codex_sessions(directories, subagents=False):
    database = CODEX_HOME / "state_5.sqlite"
    if not database.exists():
        return
    connection = sqlite3.connect(f"{database.absolute().as_uri()}?mode=ro", uri=True)
    rows = connection.execute(
        "SELECT id, cwd, COALESCE(name, title), first_user_message, updated_at_ms, model, rollout_path,"
        " git_branch, archived FROM threads"
        + (
            ""
            if subagents
            else " WHERE COALESCE(thread_source, '') NOT IN ('subagent', 'guardian_review')"
            " AND id NOT IN (SELECT child_thread_id FROM thread_spawn_edges)"
            " AND first_user_message NOT LIKE 'Act as the % sub-agent%'"
        )
    )
    for sid, cwd, title, prompt, updated, model, rollout, branch, archived in rows:
        if inside(cwd, directories):
            yield dict(
                harness="codex",
                id=sid,
                cwd=cwd,
                last=iso_from_ms(updated or 0),
                title=clip(title or prompt),
                model=model or "",
                ref=rollout,
                branch=branch or "",
                archived=bool(archived),
            )
    connection.close()


def pi_sessions(directories):
    for path in (HOME / ".pi/agent/sessions").glob("*/*.jsonl"):
        cwd = prompt = model = None
        for entry in head(path):
            if entry.get("type") == "session":
                cwd = entry.get("cwd")
            elif entry.get("type") == "model_change":
                model = entry.get("modelId")
            elif entry.get("type") == "message" and not prompt:
                message = entry.get("message", {})
                if message.get("role") == "user":
                    prompt = first_text(message.get("content"))
        if cwd and inside(cwd, directories):
            yield dict(
                harness="pi",
                id=path.stem.split("_", 1)[-1],
                cwd=cwd,
                last=iso_from_mtime(path),
                title=clip(prompt),
                model=model or "",
                ref=str(path),
                branch="",
            )


def opencode_sessions(directories):
    database = HOME / ".local/share/opencode/opencode.db"
    if not database.exists():
        return
    connection = sqlite3.connect(f"file:{database}?mode=ro", uri=True)
    rows = connection.execute(
        "SELECT id, directory, title, time_updated, model, time_archived FROM session"
        " WHERE parent_id IS NULL"
    )
    for sid, cwd, title, updated, model, archived in rows:
        if inside(cwd, directories):
            yield dict(
                harness="opencode",
                id=sid,
                cwd=cwd,
                last=iso_from_ms(updated or 0),
                title=clip(title),
                model=str(model or ""),
                ref=str(database),
                branch="",
                archived=bool(archived),
            )
    connection.close()


def antigravity_store_roots():
    override = os.environ.get("ANTIGRAVITY_HOME")
    if override:
        return [Path(override).expanduser()]
    gemini_home = Path(os.environ.get("GEMINI_HOME") or HOME / ".gemini").expanduser()
    return [gemini_home / "antigravity-cli", gemini_home / "antigravity"]


def _iso_from_agy_time(raw):
    text = (raw or "").strip()
    if not text:
        return ""
    if text.endswith("Z"):
        text = text[:-1] + "+00:00"
    try:
        dt = datetime.fromisoformat(text)
    except ValueError:
        return ""
    if dt.year <= 1:
        return ""
    if dt.tzinfo is None:
        dt = dt.replace(tzinfo=timezone.utc)
    return dt.astimezone(timezone.utc).strftime("%Y-%m-%d %H:%M")


def _strip_user_request_wrapper(text):
    stripped = text.strip()
    if stripped.startswith("<USER_REQUEST>"):
        body, _, _ = stripped[len("<USER_REQUEST>") :].partition("</USER_REQUEST>")
        return body.strip()
    return stripped


def _agy_transcript_meta(path):
    model = prompt = ""
    for entry in head(path):
        if not model and entry.get("type") == "PLANNER_RESPONSE":
            candidate = entry.get("model")
            if isinstance(candidate, str) and candidate.strip():
                model = candidate.strip()
        if not prompt and (
            entry.get("type") == "USER_INPUT"
            or entry.get("source") in ("USER", "USER_EXPLICIT")
        ):
            content = entry.get("content")
            if isinstance(content, str) and content.strip():
                prompt = _strip_user_request_wrapper(content)
        if model and prompt:
            break
    return model, prompt


def _matched_agy_workspace(raw_uris, directories):
    try:
        uris = json.loads(raw_uris or "[]")
    except json.JSONDecodeError:
        return ""
    if not isinstance(uris, list):
        return ""
    for uri in uris:
        if not isinstance(uri, str):
            continue
        parsed = urlparse(uri)
        if parsed.scheme != "file" or not parsed.path:
            continue
        candidate = unquote(parsed.path)
        if inside(candidate, directories):
            return candidate
    return ""


def _read_agy_summary_rows(database):
    with tempfile.TemporaryDirectory(prefix="find-sessions-agy-") as tmpdir:
        tmp_path = Path(tmpdir)
        snap_db = tmp_path / database.name
        shutil.copy2(database, snap_db)
        for suffix in ("-wal", "-shm"):
            sidecar = Path(f"{database}{suffix}")
            try:
                shutil.copy2(sidecar, tmp_path / f"{database.name}{suffix}")
            except FileNotFoundError:
                pass
        with closing(
            sqlite3.connect(f"{snap_db.absolute().as_uri()}?mode=ro", uri=True)
        ) as connection:
            cols = {
                row[1]
                for row in connection.execute(
                    "PRAGMA table_info(conversation_summaries)"
                ).fetchall()
            }
            if not cols:
                return []
            parent_expr = (
                "parent_conversation_id" if "parent_conversation_id" in cols else "''"
            )
            return connection.execute(
                f"SELECT conversation_id, title, last_modified_time, workspace_uris, {parent_expr}"
                " FROM conversation_summaries"
            ).fetchall()


def antigravity_sessions(directories, subagents=False):
    by_id = {}
    for store in antigravity_store_roots():
        database = store / "conversation_summaries.db"
        if not database.exists():
            continue
        try:
            rows = _read_agy_summary_rows(database)
        except (OSError, sqlite3.Error) as error:
            print(f"warning: {database}: {error}", file=sys.stderr)
            continue
        for sid, title, last_mod, raw_uris, parent_id in rows:
            if not subagents and parent_id:
                continue
            if not sid or Path(sid).name != sid or sid in (".", ".."):
                continue
            cwd = _matched_agy_workspace(raw_uris, directories)
            if not cwd:
                continue
            transcript = (
                store
                / "brain"
                / sid
                / ".system_generated"
                / "logs"
                / "transcript.jsonl"
            )
            has_transcript = transcript.exists()
            last = _iso_from_agy_time(last_mod)
            model = prompt = ""
            if has_transcript:
                try:
                    if not last:
                        last = iso_from_mtime(transcript)
                    model, prompt = _agy_transcript_meta(transcript)
                except OSError:
                    has_transcript = False
            record = dict(
                harness="antigravity",
                id=sid,
                cwd=cwd,
                last=last,
                title=clip(title or prompt),
                model=model,
                ref=str(transcript if has_transcript else database),
                branch="",
            )
            prev = by_id.get(sid)
            if prev is None or record["last"] > prev["last"]:
                by_id[sid] = record
    return list(by_id.values())


def find(directories, since=None, subagents=False):
    found = []
    sources = (
        claude_sessions,
        lambda d: codex_sessions(d, subagents),
        lambda d: antigravity_sessions(d, subagents),
        pi_sessions,
        opencode_sessions,
    )
    for source in sources:
        try:
            found.extend(source(directories))
        except (OSError, sqlite3.Error) as error:
            print(f"warning: {error}", file=sys.stderr)
    if since:
        found = [s for s in found if s["last"] >= since]
    return sorted(found, key=lambda s: s["last"], reverse=True)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument(
        "--workspace", help="workspace id; reads directories from workspaces.toml"
    )
    parser.add_argument(
        "--agent-home",
        type=Path,
        default=AGENT_HOME,
        help="override the agent home directory (defaults to $AGENT_HOME or ~/.agents)",
    )
    parser.add_argument(
        "--workspaces-file",
        type=Path,
        default=None,
        help="override the path to workspaces.toml",
    )
    parser.add_argument(
        "--dir", action="append", default=[], help="extra directory (repeatable)"
    )
    parser.add_argument("--since", help="only sessions active on or after YYYY-MM-DD")
    parser.add_argument(
        "--subagents",
        action="store_true",
        help="include Codex and Antigravity subagent threads",
    )
    parser.add_argument("--limit", type=int, default=40)
    parser.add_argument("--json", action="store_true")
    args = parser.parse_args()
    directories = list(args.dir)
    if args.workspace:
        try:
            directories += workspace_directories(
                args.workspace, args.agent_home.expanduser(), args.workspaces_file
            )
        except ValueError as error:
            parser.error(str(error))
    if not directories:
        if args.workspace:
            parser.error(
                "no registered directories for workspace in workspaces.toml; use --dir"
            )
        parser.error("give --workspace or --dir")
    sessions = find(directories, args.since, args.subagents)[: args.limit]
    if args.json:
        print(json.dumps(sessions, indent=2))
        return
    for s in sessions:
        print(
            f"{s['last']}  {s['harness']:<11} {s['id'][:13]:<13} {s['model'][:18]:<18} {s['title']}"
        )
        print(f"    {s['cwd']}" + (f"  [{s['branch']}]" if s["branch"] else ""))


if __name__ == "__main__":
    main()
