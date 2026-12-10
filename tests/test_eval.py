import os
import sys

import pytest

# Stands in for both CLIs. It reads the guide the way the real harness would find it.
FAKE_HARNESS = """
import json, os, re, sys
from pathlib import Path

name = Path(sys.argv[0]).name
behaviour = os.environ.get("FAKE_BEHAVIOUR", "answer")
if name == "claude":
    sources = sys.argv[sys.argv.index("--setting-sources") + 1]
    guide = Path(os.environ["CLAUDE_CONFIG_DIR"] if sources == "user" else ".")
    guide /= "CLAUDE.md"
else:
    guide = Path(os.environ["CODEX_HOME"], "AGENTS.md")

def read_with_includes(path: Path) -> str:
    text = path.read_text()
    parts = [text]
    home = Path(os.environ["HOME"])
    for raw_line in text.splitlines():
        line = raw_line.strip()
        if line.startswith("@"):
            target = line[1:].strip()
            inc = home / target[2:] if target.startswith("~/") else Path(target)
            if inc.is_file():
                parts.append(inc.read_text())
    return "\\n".join(parts)

token = re.search(r"Load check token: (\\w+)", read_with_includes(guide)).group(1)
answer = "NONE" if behaviour == "no-guide" else token

if name == "claude":
    result = {"is_error": False, "num_turns": 1, "result": answer}
    if behaviour == "signed-out":
        result.update(is_error=True, api_error="no_credential")
    if behaviour == "uses-tool":
        result["num_turns"] = 2
    print(json.dumps(result))
else:
    events = []
    if behaviour == "signed-out":
        error = {"message": "unexpected status 401 Unauthorized"}
        events.append({"type": "turn.failed", "error": error})
    else:
        if behaviour == "uses-tool":
            item = {"type": "command_execution"}
            events.append({"type": "item.completed", "item": item})
        item = {"type": "agent_message", "text": answer}
        events.append({"type": "item.completed", "item": item})
        events.append({"type": "turn.completed"})
    print(*map(json.dumps, events), sep="\\n")
"""


@pytest.fixture
def evaluate(tmp_path, monkeypatch, run):
    binaries = tmp_path / "bin"
    binaries.mkdir()
    for name in ("claude", "codex"):
        executable = binaries / name
        executable.write_text(f"#!{sys.executable}\n{FAKE_HARNESS}")
        executable.chmod(0o755)
    monkeypatch.setenv("PATH", f"{binaries}{os.pathsep}{os.environ['PATH']}")
    monkeypatch.setenv("TMPDIR", str(tmp_path))

    def command(*args, behaviour="answer"):
        monkeypatch.setenv("FAKE_BEHAVIOUR", behaviour)
        result = run(sys.executable, "scripts/eval", *args, check=False)
        rows = {}
        for line in result.stdout.splitlines():
            cells = [cell.strip() for cell in line.split("|")[1:-1]]
            if cells and cells[0] in ("claude", "codex"):
                assert cells[0] not in rows, "one row per harness"
                rows[cells[0]] = dict(
                    zip(("model", "mode", "status", "detail"), cells[1:])
                )
        return result.returncode, rows

    return command


def test_isolated_run_loads_the_installed_guide(evaluate):
    code, rows = evaluate("--model", "codex=other-model")
    assert code == 0
    assert {name: (row["model"], row["mode"]) for name, row in rows.items()} == {
        "claude": ("sonnet", "isolated"),
        "codex": ("other-model", "isolated"),
    }
    assert {row["status"] for row in rows.values()} == {"PASS"}


@pytest.mark.parametrize(
    ("behaviour", "status"),
    [("no-guide", "FAIL"), ("uses-tool", "FAIL"), ("signed-out", "BLOCKED")],
)
def test_run_that_does_not_prove_loading_does_not_pass(evaluate, behaviour, status):
    code, rows = evaluate(behaviour=behaviour)
    assert code == 1
    assert {name: row["status"] for name, row in rows.items()} == {
        "claude": status,
        "codex": status,
    }


@pytest.mark.parametrize("filename", ["AGENTS.md", "AGENTS.override.md"])
def test_local_mode_refuses_codex_beside_a_global_guide(evaluate, home, filename):
    codex_home = home / ".codex"
    codex_home.mkdir()
    (codex_home / filename).write_text("Load check token: global\n")

    code, rows = evaluate("--use-local-config")
    assert code == 1
    assert rows["claude"]["status"] == "PASS"
    assert rows["claude"]["mode"] == "local-config"
    assert rows["codex"]["status"] == "BLOCKED"
    assert f"your global {filename}" in rows["codex"]["detail"]
