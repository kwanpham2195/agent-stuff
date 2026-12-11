import json
import sqlite3
import sys
from contextlib import closing

import pytest


def write_claude_session(config, workspace, session_id):
    session = config / "projects/example" / f"{session_id}.jsonl"
    session.parent.mkdir(parents=True, exist_ok=True)
    session.write_text(
        json.dumps(
            {
                "type": "user",
                "cwd": str(workspace),
                "message": {"content": "Review settings"},
            }
        )
        + "\n"
        + json.dumps({"type": "ai-title", "aiTitle": "Settings review"})
        + "\n"
    )
    return session


def write_codex_session(config, workspace, session_id):
    config.mkdir(parents=True, exist_ok=True)
    with closing(sqlite3.connect(config / "state_5.sqlite")) as database:
        database.executescript("""
            CREATE TABLE threads (
                id TEXT PRIMARY KEY, cwd TEXT, name TEXT, title TEXT, first_user_message TEXT,
                updated_at_ms INTEGER, model TEXT, rollout_path TEXT, git_branch TEXT,
                archived INTEGER, thread_source TEXT
            );
            CREATE TABLE thread_spawn_edges (child_thread_id TEXT);
        """)
        database.execute(
            "INSERT INTO threads VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
            (
                session_id,
                str(workspace),
                "Settings task",
                "Initial title",
                "Review settings",
                1700000000000,
                "sample-model",
                "rollout.jsonl",
                "main",
                0,
                "user",
            ),
        )
        database.commit()


@pytest.mark.parametrize(
    ("claude_variable", "custom_codex"),
    [(None, False), ("CLAUDE_CONFIG_DIR", False), ("CLAUDE_HOME", True)],
)
def test_finds_sessions_in_configured_homes(
    home, run, monkeypatch, claude_variable, custom_codex
):
    workspace = home / "project"
    claude_home = home / ".claude"
    codex_home = home / ".codex"
    if claude_variable:
        claude_home = home / "claude-config"
        monkeypatch.setenv(claude_variable, str(claude_home))
        write_claude_session(home / ".claude", workspace, "default-claude")
        if claude_variable == "CLAUDE_HOME":
            alternate = home / "alternate-config"
            monkeypatch.setenv("CLAUDE_CONFIG_DIR", str(alternate))
            write_claude_session(alternate, workspace, "alternate-claude")
    if custom_codex:
        codex_home = home / "codex-config"
        monkeypatch.setenv("CODEX_HOME", str(codex_home))
        write_codex_session(home / ".codex", workspace, "default-codex")

    claude_file = write_claude_session(claude_home, workspace / "src", "claude-session")
    write_claude_session(claude_home, home / "project-other", "unrelated-session")
    write_codex_session(codex_home, workspace, "codex-session")

    result = run(
        sys.executable, "scripts/find-sessions.py", "--dir", workspace, "--json"
    )
    assert result.stderr == ""
    sessions = {row["id"]: row for row in json.loads(result.stdout)}
    assert set(sessions) == {"claude-session", "codex-session"}
    assert sessions["claude-session"]["harness"] == "claude"
    assert sessions["claude-session"]["title"] == "Settings review"
    assert sessions["claude-session"]["ref"] == str(claude_file)
    assert sessions["codex-session"]["harness"] == "codex"
    assert sessions["codex-session"]["title"] == "Settings task"
    assert sessions["codex-session"]["cwd"] == str(workspace)


def test_reads_workspace_directories_from_workspaces_toml(home, run):
    agent_home = home / ".agents"
    agent_home.mkdir(parents=True, exist_ok=True)
    ws_dir = agent_home / "workspaces" / "demo"
    code_root = home / "project"
    extra_dir = agent_home / "notes" / "demo"
    for folder in (ws_dir, code_root, extra_dir, home / "other"):
        folder.mkdir(parents=True, exist_ok=True)

    (agent_home / "workspaces.toml").write_text(
        '[workspaces.demo]\npath = "$AGENT_HOME/workspaces/demo"\n'
        'code_roots = ["~/project"]\n'
        'extra_dirs = ["${AGENT_HOME}/notes/demo"]\n'
    )

    write_claude_session(home / ".claude", code_root, "code-session")
    write_claude_session(home / ".claude", extra_dir, "extra-session")
    write_claude_session(home / ".claude", home / "other", "other-session")

    result = run(
        sys.executable,
        "scripts/find-sessions.py",
        "--workspace",
        "demo",
        "--agent-home",
        str(agent_home),
        "--json",
    )
    sessions = {row["id"]: row for row in json.loads(result.stdout)}
    assert set(sessions) == {"code-session", "extra-session"}

    missing = run(
        sys.executable,
        "scripts/find-sessions.py",
        "--workspace",
        "unknown",
        "--agent-home",
        str(agent_home),
        check=False,
    )
    assert missing.returncode != 0
    assert "workspaces.toml" in missing.stderr


def test_workspaces_toml_default_path_symlinks_override_and_malformed(home, run):
    agent_home = home / ".agents"
    default_ws = agent_home / "workspaces" / "implicit"
    real_code = home / "real-repo"
    symlink_code = home / "linked-repo"
    default_ws.mkdir(parents=True, exist_ok=True)
    real_code.mkdir(parents=True, exist_ok=True)
    symlink_code.symlink_to(real_code)

    (agent_home / "workspaces.toml").write_text(
        f'[workspaces.implicit]\n[workspaces.sym]\ncode_roots = ["{symlink_code}"]\n'
    )

    write_claude_session(home / ".claude", default_ws, "implicit-ws-session")
    write_claude_session(home / ".claude", real_code / "sub", "symlink-code-session")

    implicit = run(
        sys.executable,
        "scripts/find-sessions.py",
        "--workspace",
        "implicit",
        "--agent-home",
        str(agent_home),
        "--json",
    )
    assert {row["id"] for row in json.loads(implicit.stdout)} == {"implicit-ws-session"}

    sym = run(
        sys.executable,
        "scripts/find-sessions.py",
        "--workspace",
        "sym",
        "--agent-home",
        str(agent_home),
        "--json",
    )
    assert {row["id"] for row in json.loads(sym.stdout)} == {"symlink-code-session"}

    custom_toml = home / "custom-workspaces.toml"
    alt_dir = home / "alt-dir"
    alt_dir.mkdir(parents=True, exist_ok=True)
    write_claude_session(home / ".claude", alt_dir, "alt-file-session")
    custom_toml.write_text(f'[workspaces.alt]\ncode_roots = ["{alt_dir}"]\n')

    alt = run(
        sys.executable,
        "scripts/find-sessions.py",
        "--workspace",
        "alt",
        "--workspaces-file",
        str(custom_toml),
        "--json",
    )
    assert {row["id"] for row in json.loads(alt.stdout)} == {"alt-file-session"}

    bad_toml = home / "bad-workspaces.toml"
    bad_toml.write_text("[workspaces.bad\n")
    malformed = run(
        sys.executable,
        "scripts/find-sessions.py",
        "--workspace",
        "bad",
        "--workspaces-file",
        str(bad_toml),
        check=False,
    )
    assert malformed.returncode != 0
    assert "invalid workspaces.toml" in malformed.stderr
    assert "Traceback" not in malformed.stderr


def write_antigravity_session(
    store,
    workspaces,
    session_id,
    *,
    title="",
    last_modified_time="2026-12-10 12:00:00+00:00",
    parent_id="",
    model="gemini-4-carbon-low",
    user_prompt="<USER_REQUEST>\nCheck cache rules\n</USER_REQUEST>",
    wal=False,
    write_transcript=True,
):
    store.mkdir(parents=True, exist_ok=True)
    db_path = store / "conversation_summaries.db"
    with closing(sqlite3.connect(db_path)) as database:
        if wal:
            database.execute("PRAGMA journal_mode=WAL")
        database.execute(
            """
            CREATE TABLE IF NOT EXISTS conversation_summaries (
                conversation_id TEXT PRIMARY KEY,
                title TEXT NOT NULL DEFAULT "",
                last_modified_time TEXT NOT NULL,
                workspace_uris TEXT NOT NULL,
                parent_conversation_id TEXT NOT NULL DEFAULT ""
            )
            """
        )
        uris = [w.as_uri() for w in workspaces]
        database.execute(
            "INSERT INTO conversation_summaries VALUES (?, ?, ?, ?, ?)",
            (session_id, title, last_modified_time, json.dumps(uris), parent_id),
        )
        database.commit()
    if write_transcript:
        transcript = (
            store / "brain" / session_id / ".system_generated/logs/transcript.jsonl"
        )
        transcript.parent.mkdir(parents=True, exist_ok=True)
        transcript.write_text(
            json.dumps(
                {
                    "step_index": 0,
                    "source": "USER_EXPLICIT",
                    "type": "USER_INPUT",
                    "content": user_prompt,
                }
            )
            + "\n"
            + json.dumps(
                {
                    "step_index": 1,
                    "source": "MODEL",
                    "type": "PLANNER_RESPONSE",
                    "model": model,
                    "content": "Done",
                }
            )
            + "\n"
        )
        return transcript
    return db_path


def test_finds_antigravity_sessions_wal_subagents_and_overrides(home, run, monkeypatch):
    workspace = home / "my project"
    workspace.mkdir(parents=True, exist_ok=True)
    other = home / "other-project"
    other.mkdir(parents=True, exist_ok=True)

    gemini_home = home / "custom-gemini"
    monkeypatch.setenv("GEMINI_HOME", str(gemini_home))

    # CLI store with WAL, multi-root workspace_uris (%20 encoded), zero-time fallback, and subagent row.
    cli_store = gemini_home / "antigravity-cli"
    t1 = write_antigravity_session(
        cli_store,
        [other, workspace],
        "agy-main-1",
        title="Cache investigation",
        last_modified_time="2026-12-10 08:30:00.123456+00:00",
        model="gemini-4-neon-high",
        wal=True,
    )
    t_fallback = write_antigravity_session(
        cli_store,
        [workspace],
        "agy-fallback-2",
        title="",
        last_modified_time="0001-01-01 00:00:00+00:00",
        user_prompt=(
            "<USER_REQUEST>\nInspect fallback title\n</USER_REQUEST>\n"
            "<ADDITIONAL_METADATA>\nlocal time: 2026-12-10\n</ADDITIONAL_METADATA>"
        ),
        wal=True,
    )
    write_antigravity_session(
        cli_store,
        [workspace],
        "agy-child-3",
        title="Child subagent",
        parent_id="agy-main-1",
        wal=True,
    )

    # Secondary store (<GEMINI_HOME>/antigravity) is also discovered; unrelated non-GEMINI_HOME stores are excluded.
    app_store = gemini_home / "antigravity"
    write_antigravity_session(
        app_store,
        [workspace],
        "agy-app-4",
        title="App session",
    )
    other_host_store = home / "other-host/antigravity"
    write_antigravity_session(
        other_host_store,
        [workspace],
        "other-host-ignored",
        title="Other host session",
    )

    # Keep an uncheckpointed WAL write open to exercise live -wal/-shm sidecar snapshot copying.
    with closing(sqlite3.connect(cli_store / "conversation_summaries.db")) as wal_conn:
        wal_conn.execute("PRAGMA journal_mode=WAL")
        wal_conn.execute("PRAGMA wal_autocheckpoint=0")
        wal_conn.execute(
            "INSERT INTO conversation_summaries VALUES (?, ?, ?, ?, ?)",
            (
                "agy-wal-live",
                "Live WAL session",
                "2026-12-10 12:00:00+00:00",
                json.dumps([workspace.as_uri()]),
                "",
            ),
        )
        wal_conn.commit()
        assert (cli_store / "conversation_summaries.db-wal").stat().st_size > 0

        res = run(
            sys.executable, "scripts/find-sessions.py", "--dir", workspace, "--json"
        )
        assert res.stderr == ""
        by_id = {row["id"]: row for row in json.loads(res.stdout)}
        assert set(by_id) == {
            "agy-main-1",
            "agy-fallback-2",
            "agy-wal-live",
            "agy-app-4",
        }
        assert by_id["agy-main-1"]["harness"] == "antigravity"
        assert by_id["agy-main-1"]["cwd"] == str(workspace)
        assert by_id["agy-main-1"]["model"] == "gemini-4-neon-high"
        assert by_id["agy-main-1"]["last"] == "2026-12-10 08:30"
        assert by_id["agy-main-1"]["ref"] == str(t1)

        assert by_id["agy-fallback-2"]["title"] == "Inspect fallback title"
        assert by_id["agy-fallback-2"]["last"] != ""
        assert by_id["agy-fallback-2"]["ref"] == str(t_fallback)
        assert by_id["agy-wal-live"]["title"] == "Live WAL session"

        # --subagents includes parent_conversation_id rows while still excluding non-standalone stores.
        res_sub = run(
            sys.executable,
            "scripts/find-sessions.py",
            "--dir",
            workspace,
            "--subagents",
            "--json",
        )
        assert {row["id"] for row in json.loads(res_sub.stdout)} == {
            "agy-main-1",
            "agy-fallback-2",
            "agy-wal-live",
            "agy-child-3",
            "agy-app-4",
        }

    # ANTIGRAVITY_HOME overrides GEMINI_HOME store discovery.
    custom_store = home / "solo-agy-store"
    write_antigravity_session(custom_store, [workspace], "agy-solo-5", title="Solo")
    monkeypatch.setenv("ANTIGRAVITY_HOME", str(custom_store))
    res_override = run(
        sys.executable, "scripts/find-sessions.py", "--dir", workspace, "--json"
    )
    assert {row["id"] for row in json.loads(res_override.stdout)} == {"agy-solo-5"}

    # One broken store warns on stderr without dropping healthy stores.
    monkeypatch.delenv("ANTIGRAVITY_HOME")
    (app_store / "conversation_summaries.db").write_bytes(b"not a sqlite database")
    res_broken = run(
        sys.executable, "scripts/find-sessions.py", "--dir", workspace, "--json"
    )
    assert "warning:" in res_broken.stderr
    assert {row["id"] for row in json.loads(res_broken.stdout)} == {
        "agy-main-1",
        "agy-fallback-2",
        "agy-wal-live",
    }
