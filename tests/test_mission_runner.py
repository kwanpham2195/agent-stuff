import re
import shutil
import subprocess
from pathlib import Path

import pytest

ROOT = Path(__file__).resolve().parents[1]


@pytest.mark.skipif(shutil.which("node") is None, reason="node is not installed")
def test_mission_runner_helpers_pass_their_node_tests():
    result = subprocess.run(
        ["node", "--test", str(ROOT / "tests" / "mission_runner.test.ts")],
        capture_output=True,
        text=True,
    )
    assert result.returncode == 0, result.stdout + result.stderr


MISSION_DOCS = [
    *sorted((ROOT / "skills").glob("mission*/**/*.md")),
    *sorted((ROOT / "skills" / "define-mission-skills").glob("**/*.md")),
    *sorted((ROOT / "skills" / "scrutiny-validator").glob("**/*.md")),
    *sorted((ROOT / "skills" / "user-testing-validator").glob("**/*.md")),
]


@pytest.mark.skipif(shutil.which("bash") is None, reason="bash is not installed")
@pytest.mark.parametrize(
    "path", MISSION_DOCS, ids=lambda path: str(path.relative_to(ROOT))
)
def test_mission_skill_shell_examples_parse(path):
    # Agents run these examples as written, so each must at least be valid bash.
    for block in re.findall(r"```(?:bash|sh)\n(.*?)```", path.read_text(), re.S):
        result = subprocess.run(
            ["bash", "-n"], input=block, capture_output=True, text=True
        )
        assert result.returncode == 0, f"{result.stderr}\n{block}"


@pytest.mark.parametrize(
    "path",
    [
        ROOT / "skills" / "scrutiny-validator" / "SKILL.md",
        ROOT / "skills" / "user-testing-validator" / "SKILL.md",
    ],
    ids=lambda path: str(path.relative_to(ROOT)),
)
def test_validator_delegate_task_examples_use_t3_arguments(path):
    # T3 Code's delegate_task takes `task` (required) and `title`, not `prompt` or `description`.
    calls = re.findall(r"delegate_task\(\{(.*?)\n\}\)", path.read_text(), re.S)
    assert calls, "no delegate_task example found"
    for call in calls:
        keys = re.findall(r"^  (\w+):", call, re.M)
        assert "task" in keys and "title" in keys, keys
        assert not {"prompt", "description"} & set(keys), keys
        assert "references/" in call, (
            "the task must tell the subagent which reference to follow"
        )
