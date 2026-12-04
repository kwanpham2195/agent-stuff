import shutil
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]


def test_eval_validates_checked_in_probes_without_a_harness(run):
    result = run(sys.executable, "scripts/eval", "--validate")
    assert "behaviour probes" in result.stdout


def test_eval_rejects_a_malformed_matcher(tmp_path, run):
    scripts = tmp_path / "scripts"
    probes = tmp_path / "evals"
    scripts.mkdir()
    probes.mkdir()
    shutil.copyfile(ROOT / "scripts/eval", scripts / "eval")
    (tmp_path / "guide.md").write_text("# Guide\n")
    (probes / "bad.yaml").write_text(
        " - id: example\n"
        "   question: What is the heading?\n"
        "   rule: {path: guide.md, quote: Guide}\n"
        "   required: ['[']\n"
        "   forbidden: []\n"
    )

    result = run(
        sys.executable, "scripts/eval", "--validate", cwd=tmp_path, check=False
    )
    assert result.returncode == 1
    assert "bad.yaml, probe 1" in result.stderr
    assert "unterminated character set" in result.stderr
