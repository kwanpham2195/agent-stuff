import importlib.machinery
import importlib.util
import json
import os
import subprocess
import sys
from pathlib import Path

import pytest

ROOT = Path(__file__).resolve().parents[1]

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
answer = "NONE" if behaviour in ("no-guide", "bad-exit-model-fail") else token

if name == "claude":
    usage = {
        "input_tokens": 10,
        "cache_creation_input_tokens": 100,
        "cache_read_input_tokens": 1000,
        "output_tokens": 5,
    }
    result = {"is_error": False, "num_turns": 1, "result": answer, "usage": usage}
    if behaviour == "no-usage":
        del result["usage"]
    if behaviour == "signed-out":
        result.update(is_error=True, api_error="no_credential")
    if behaviour == "rate-limited":
        result.update(is_error=True, result="429 rate limit exceeded")
    if behaviour == "uses-tool":
        result["num_turns"] = 2
    print(json.dumps(result))
else:
    events = []
    if behaviour == "signed-out":
        error = {"message": "unexpected status 401 Unauthorized"}
        events.append({"type": "turn.failed", "error": error})
    elif behaviour == "rate-limited":
        error = {"message": "429 rate limit exceeded"}
        events.append({"type": "turn.failed", "error": error})
    else:
        if behaviour == "uses-tool":
            item = {"type": "command_execution"}
            events.append({"type": "item.completed", "item": item})
        item = {"type": "agent_message", "text": answer}
        events.append({"type": "item.completed", "item": item})
        done = {"type": "turn.completed"}
        if behaviour not in ("no-usage", "codex-no-usage"):
            done["usage"] = {"input_tokens": 2000, "cached_input_tokens": 1500, "output_tokens": 7}
        events.append(done)
    print(*map(json.dumps, events), sep="\\n")
sys.exit(3 if behaviour in ("bad-exit", "bad-exit-model-fail") else 0)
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
                    zip(("model", "mode", "status", "tokens", "detail"), cells[1:])
                )
        summary = next(
            (
                line
                for line in result.stdout.splitlines()
                if line.startswith("Summary:")
            ),
            "",
        )
        return result.returncode, rows, summary

    return command


def test_isolated_run_loads_the_installed_guide(evaluate):
    code, rows, summary = evaluate("--model", "codex=other-model")
    assert code == 0
    assert {name: (row["model"], row["mode"]) for name, row in rows.items()} == {
        "claude": ("sonnet", "isolated"),
        "codex": ("other-model", "isolated"),
    }
    assert {row["status"] for row in rows.values()} == {"PASS"}
    assert summary.startswith("Summary: pass=2 model_fail=0 infra_error=0.")


@pytest.mark.parametrize(
    ("behaviour", "status", "counts"),
    [
        ("no-guide", "MODEL_FAIL", "pass=0 model_fail=2 infra_error=0"),
        ("uses-tool", "MODEL_FAIL", "pass=0 model_fail=2 infra_error=0"),
        ("signed-out", "INFRA_ERROR", "pass=0 model_fail=0 infra_error=2"),
        ("rate-limited", "INFRA_ERROR", "pass=0 model_fail=0 infra_error=2"),
        ("bad-exit", "INFRA_ERROR", "pass=0 model_fail=0 infra_error=2"),
        ("bad-exit-model-fail", "INFRA_ERROR", "pass=0 model_fail=0 infra_error=2"),
    ],
)
def test_run_that_does_not_prove_loading_does_not_pass(
    evaluate, behaviour, status, counts
):
    code, rows, summary = evaluate(behaviour=behaviour)
    assert code == 1
    assert {name: row["status"] for name, row in rows.items()} == {
        "claude": status,
        "codex": status,
    }
    assert f"Summary: {counts}." in summary


def test_reports_token_usage_per_run_and_in_total(evaluate):
    _, rows, summary = evaluate()
    # Claude adds cache reads and writes to its input. Codex input already includes them.
    assert rows["claude"]["tokens"] == "1110 in / 5 out"
    assert rows["codex"]["tokens"] == "2000 in / 7 out"
    assert "Tokens: 3110 in / 12 out (2 of 2 runs reported usage)." in summary


def test_missing_usage_is_n_a_not_zero(evaluate):
    _, rows, summary = evaluate(behaviour="no-usage")
    assert {row["tokens"] for row in rows.values()} == {"n/a"}
    assert summary.endswith("Tokens: n/a (no run reported usage).")


def test_mixed_usage_counts_only_reporting_runs(evaluate):
    code, rows, summary = evaluate(behaviour="codex-no-usage")
    assert code == 0
    assert rows["claude"]["tokens"] == "1110 in / 5 out"
    assert rows["codex"]["tokens"] == "n/a"
    assert "Tokens: 1110 in / 5 out (1 of 2 runs reported usage)." in summary


def test_missing_one_cli_reports_infra_error_and_still_runs_other_harness(
    tmp_path, monkeypatch, run
):
    binaries = tmp_path / "bin"
    binaries.mkdir()
    claude = binaries / "claude"
    claude.write_text(f"#!{sys.executable}\n{FAKE_HARNESS}")
    claude.chmod(0o755)
    # Put only fake claude plus go/agentctl directory on PATH, excluding any codex binary.
    go_bin = subprocess.run(
        ["which", "go"], check=True, text=True, capture_output=True
    ).stdout.strip()
    clean_path = os.pathsep.join(
        [str(binaries), str(Path(go_bin).parent), "/usr/bin", "/bin"]
    )
    monkeypatch.setenv("PATH", clean_path)
    monkeypatch.setenv("TMPDIR", str(tmp_path))
    monkeypatch.setenv("FAKE_BEHAVIOUR", "answer")

    result = run(sys.executable, "scripts/eval", check=False)
    assert result.returncode == 1
    rows = {}
    for line in result.stdout.splitlines():
        cells = [cell.strip() for cell in line.split("|")[1:-1]]
        if cells and cells[0] in ("claude", "codex"):
            rows[cells[0]] = dict(
                zip(("model", "mode", "status", "tokens", "detail"), cells[1:])
            )
    assert rows["claude"]["status"] == "PASS"
    assert rows["codex"]["status"] == "INFRA_ERROR"
    assert "not on PATH" in rows["codex"]["detail"]
    assert "Summary: pass=1 model_fail=0 infra_error=1." in result.stdout
    assert "(1 of 2 runs reported usage)" in result.stdout


@pytest.mark.parametrize("filename", ["AGENTS.md", "AGENTS.override.md"])
def test_local_mode_refuses_codex_beside_a_global_guide(evaluate, home, filename):
    codex_home = home / ".codex"
    codex_home.mkdir()
    (codex_home / filename).write_text("Load check token: global\n")

    code, rows, _ = evaluate("--use-local-config")
    assert code == 1
    assert rows["claude"]["status"] == "PASS"
    assert rows["claude"]["mode"] == "local-config"
    assert rows["codex"]["status"] == "INFRA_ERROR"
    assert f"your global {filename}" in rows["codex"]["detail"]


@pytest.fixture
def eval_module():
    loader = importlib.machinery.SourceFileLoader(
        "eval_script", str(ROOT / "scripts/eval")
    )
    spec = importlib.util.spec_from_loader("eval_script", loader)
    module = importlib.util.module_from_spec(spec)
    loader.exec_module(module)
    return module


@pytest.mark.parametrize(
    "error",
    [
        subprocess.TimeoutExpired("claude", 1),
        FileNotFoundError(),
        PermissionError("permission denied"),
    ],
)
def test_timeout_and_missing_cli_are_infra_errors(
    eval_module, monkeypatch, tmp_path, error
):
    def fail(*args, **kwargs):
        raise error

    monkeypatch.setattr(eval_module.shutil, "which", lambda *a, **k: "/fake/claude")
    monkeypatch.setattr(eval_module.subprocess, "run", fail)
    status, _, tokens = eval_module.check_harness(
        "claude", "sonnet", False, "token", tmp_path, {}, tmp_path
    )
    assert (status, tokens) == ("INFRA_ERROR", None)


def test_unreadable_output_is_an_infra_error(eval_module, monkeypatch, tmp_path):
    monkeypatch.setattr(eval_module.shutil, "which", lambda *a, **k: "/fake/claude")
    monkeypatch.setattr(
        eval_module.subprocess, "run", lambda *a, **k: subprocess.CompletedProcess(a, 0)
    )
    status, detail, tokens = eval_module.check_harness(
        "claude", "sonnet", False, "token", tmp_path, {}, tmp_path
    )
    assert (status, tokens) == ("INFRA_ERROR", None)
    assert "unreadable output" in detail

    def unreadable_read_text(self, *args, **kwargs):
        raise PermissionError("cannot read output")

    monkeypatch.setattr(Path, "read_text", unreadable_read_text)
    status, detail, tokens = eval_module.check_harness(
        "claude", "sonnet", False, "token", tmp_path, {}, tmp_path
    )
    assert (status, tokens) == ("INFRA_ERROR", None)
    assert "unreadable output" in detail


def test_malformed_usage_is_not_counted(eval_module):
    for usage in (
        {"output_tokens": "5"},
        {"output_tokens": True},
        {"input_tokens": 3},
        {"output_tokens": 5},
        {"input_tokens": 1.5, "output_tokens": 5},
        {"input_tokens": -1, "output_tokens": 5},
        {"input_tokens": 1, "output_tokens": -2},
        [],
        None,
    ):
        claude_output = json.dumps(
            {"is_error": False, "num_turns": 1, "result": "t", "usage": usage}
        )
        assert eval_module.judge_claude(claude_output, "t") == ("PASS", "", None)
        codex_output = "\n".join(
            [
                json.dumps(
                    {
                        "type": "item.completed",
                        "item": {"type": "agent_message", "text": "t"},
                    }
                ),
                json.dumps({"type": "turn.completed", "usage": usage}),
            ]
        )
        assert eval_module.judge_codex(codex_output, "t") == ("PASS", "", None)

    for claude_bad_cache in (
        {"input_tokens": 1, "output_tokens": 2, "cache_read_input_tokens": -1},
        {"input_tokens": 1, "output_tokens": 2, "cache_creation_input_tokens": True},
    ):
        claude_output = json.dumps(
            {
                "is_error": False,
                "num_turns": 1,
                "result": "t",
                "usage": claude_bad_cache,
            }
        )
        assert eval_module.judge_claude(claude_output, "t") == ("PASS", "", None)


def test_malformed_claude_and_codex_outputs_do_not_pass_or_crash(eval_module):
    for bad_claude in (
        "[]",
        json.dumps({"num_turns": 1, "result": "t"}),
        json.dumps({"is_error": False, "num_turns": 1, "result": ["t"]}),
        json.dumps({"is_error": "no", "num_turns": 1, "result": "t"}),
        json.dumps({"is_error": False, "num_turns": True, "result": "t"}),
    ):
        with pytest.raises((ValueError, KeyError, TypeError)):
            eval_module.judge_claude(bad_claude, "t")

    # Token only in item.started (never completed) must not pass.
    started_only = "\n".join(
        [
            json.dumps(
                {"type": "item.started", "item": {"type": "agent_message", "text": "t"}}
            ),
            json.dumps(
                {
                    "type": "turn.completed",
                    "usage": {"input_tokens": 10, "output_tokens": 2},
                }
            ),
        ]
    )
    assert eval_module.judge_codex(started_only, "t") == (
        "MODEL_FAIL",
        "the answer does not contain the token",
        (10, 2),
    )

    # Missing item payload on an item.* event must raise instead of being skipped.
    missing_item = "\n".join(
        [
            json.dumps({"type": "item.completed"}),
            json.dumps(
                {
                    "type": "item.completed",
                    "item": {"type": "agent_message", "text": "t"},
                }
            ),
            json.dumps({"type": "turn.completed"}),
        ]
    )
    with pytest.raises((ValueError, KeyError, TypeError)):
        eval_module.judge_codex(missing_item, "t")

    # Leading-whitespace malformed JSONL line must raise instead of being silently skipped.
    malformed_jsonl = "\n".join(
        [
            "  not json",
            json.dumps(
                {
                    "type": "item.completed",
                    "item": {"type": "agent_message", "text": "t"},
                }
            ),
            json.dumps({"type": "turn.completed"}),
        ]
    )
    with pytest.raises((ValueError, KeyError, TypeError)):
        eval_module.judge_codex(malformed_jsonl, "t")
