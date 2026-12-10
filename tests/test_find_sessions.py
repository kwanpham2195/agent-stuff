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
