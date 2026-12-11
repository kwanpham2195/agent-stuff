import os
import subprocess
from pathlib import Path

import pytest

ROOT = Path(__file__).resolve().parents[1]
HARNESS_HOMES = {
    "AGENT_HOME",
    "ANTIGRAVITY_HOME",
    "CLAUDE_HOME",
    "CLAUDE_CONFIG_DIR",
    "CODEX_HOME",
    "CURSOR_HOME",
    "GEMINI_HOME",
}


@pytest.fixture
def home(tmp_path, monkeypatch):
    path = tmp_path / "fixture home"
    path.mkdir()
    for name in os.environ.keys() & HARNESS_HOMES:
        monkeypatch.delenv(name)
    for name in list(os.environ):
        if name.startswith("GIT_"):
            monkeypatch.delenv(name)
    monkeypatch.setenv("HOME", str(path))
    monkeypatch.setenv("GIT_CONFIG_GLOBAL", str(path / ".gitconfig"))
    monkeypatch.setenv("GIT_CONFIG_NOSYSTEM", "1")
    return path


@pytest.fixture
def run(home):
    def command(*args, cwd=ROOT, check=True, env=None):
        return subprocess.run(
            args,
            cwd=cwd,
            env=env,
            check=check,
            text=True,
            capture_output=True,
        )

    return command


@pytest.fixture
def git_repo(tmp_path, run):
    repo = tmp_path / "workspace"
    repo.mkdir()
    run("git", "init", "--quiet", "--initial-branch=main", cwd=repo)
    run("git", "config", "user.name", "Test Author", cwd=repo)
    run("git", "config", "user.email", "author@example.test", cwd=repo)
    return repo
