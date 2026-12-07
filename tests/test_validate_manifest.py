import json
import subprocess
import sys

import pytest
from conftest import ROOT

SCRIPT = ROOT / "skills/pull-request-layer-manifest/scripts/validate_manifest.py"


def git(repo, *args):
    return subprocess.run(
        ["git", "-C", str(repo), *args], check=True, capture_output=True, text=True
    ).stdout.strip()


@pytest.fixture
def repo(home, tmp_path):
    path = tmp_path / "repo"
    path.mkdir()
    git(path, "init", "-q")
    git(path, "config", "user.email", "test@example.com")
    git(path, "config", "user.name", "Test")
    (path / "app.py").write_text(
        "def keep():\n    return 1\n\n\ndef old():\n    return 2\n"
    )
    (path / "logo.bin").write_bytes(b"\x00\x01")
    (path / "notes.md").write_text("notes\n")
    git(path, "add", ".")
    git(path, "commit", "-qm", "base")
    base = git(path, "rev-parse", "HEAD")
    (path / "app.py").write_text(
        "def keep():\n    return 1\n\n\ndef restore():\n    return 3\n"
    )
    (path / "app_test.py").write_text("def test_restore():\n    assert True\n")
    git(path, "mv", "notes.md", "docs.md")
    git(path, "add", ".")
    git(path, "commit", "-qm", "head")
    return path, base, git(path, "rev-parse", "HEAD")


def manifest(base, head, layers, **extra):
    return {
        "prUrl": "https://github.com/o/r/pull/1",
        "baseSha": base,
        "headSha": head,
        "overview": "Restore replaces old.",
        "productChanges": [],
        "internalChanges": [],
        "primaryLayers": layers,
        **extra,
    }


def run(repo, data):
    done = subprocess.run(
        [sys.executable, "-I", str(SCRIPT), "--repo", str(repo)],
        input=json.dumps(data),
        capture_output=True,
        text=True,
    )
    return done.returncode, json.loads(done.stdout or done.stderr)


def valid_layers():
    return [
        {
            "id": "restore",
            "name": "Restore",
            "summary": "Replace old with restore.",
            "segments": [{"path": "app.py"}, {"path": "docs.md"}],
        },
        {
            "id": "tests",
            "name": "Tests",
            "summary": "Cover restore.",
            "segments": [{"path": "app_test.py"}],
        },
    ]


def test_exact_coverage_passes(repo):
    path, base, head = repo
    code, out = run(path, manifest(base, head, valid_layers()))
    assert code == 0, out
    assert out["status"] == "valid"


def test_missing_old_side_and_rename_are_uncovered(repo):
    path, base, head = repo
    layers = valid_layers()
    layers[0]["segments"] = [
        {"path": "app.py", "side": "new", "startLine": 1, "endLine": 6}
    ]
    code, out = run(path, manifest(base, head, layers))
    assert code == 1
    assert out["code"] == "invalid_coverage"
    uncovered = {(u["path"], u["side"]) for u in out["uncovered"]}
    assert uncovered == {("app.py", "old"), ("docs.md", "header")}


def test_overlapping_claims_are_reported(repo):
    path, base, head = repo
    layers = valid_layers()
    layers[1]["segments"].append(
        {"path": "app.py", "side": "new", "startLine": 5, "endLine": 6}
    )
    code, out = run(path, manifest(base, head, layers))
    assert code == 1
    assert out["overlaps"][0]["layerIds"] == ["restore", "tests"]


def test_symbol_must_be_named_on_its_line(repo):
    path, base, head = repo
    change = {
        "id": "restore-change",
        "title": "Restore",
        "impact": "major",
        "surface": "API",
        "after": "Restore returns 3.",
        "refs": [{"path": "app.py", "line": 1, "symbol": "restore"}],
    }
    code, out = run(path, manifest(base, head, valid_layers(), productChanges=[change]))
    assert code == 1
    assert out["code"] == "invalid_insights"
    assert "lines that do: [5]" in out["insightIssues"][0]["message"]


def test_single_sublayer_and_tests_order_are_schema_errors(repo):
    path, base, head = repo
    layers = list(reversed(valid_layers()))
    layers[1]["sublayers"] = [
        {"id": "only", "name": "Only", "segments": [{"path": "app.py"}]}
    ]
    code, out = run(path, manifest(base, head, layers))
    assert code == 1
    issues = {i["issue"] for i in out["issues"]}
    assert {"at_least_two", "tests_layer_must_be_last"} <= issues


def test_type_change_and_hunk_context_config_are_counted_exactly(repo):
    path, _, head = repo
    git(path, "config", "diff.interHunkContext", "5")
    (path / "app.py").write_text(
        "def keep():\n    return 9\n\n\ndef restore():\n    return 4\n"
    )
    (path / "app_test.py").unlink()
    (path / "app_test.py").symlink_to("app.py")
    git(path, "add", ".")
    git(path, "commit", "-qm", "next")
    data = manifest(head, git(path, "rev-parse", "HEAD"), [
        {"id": "a", "name": "App", "summary": "s", "segments": [{"path": "app.py"}]},
        {"id": "t", "name": "Link", "summary": "s", "segments": [{"path": "app_test.py"}]},
    ])  # fmt: skip
    code, out = run(path, data)
    assert code == 0, out
    assert out["sections"][0]["changedLines"] == 4


def test_malformed_fields_are_schema_issues_not_crashes(repo):
    path, base, head = repo
    layers = valid_layers()
    layers[0]["sublayers"] = None
    change = {"id": "c", "title": "t", "impact": "minor", "summary": "s", "whyItMatters": "w",
              "category": [], "refs": [{"path": "app.py", "line": True}]}  # fmt: skip
    code, out = run(path, manifest(base, head, layers, internalChanges=[change]))
    assert code == 1
    assert out["code"] == "invalid_manifest"
    fields = {i["field"] for i in out["issues"]}
    assert {"primaryLayers[0].sublayers", "internalChanges[0].category",
            "internalChanges[0].refs[0].line"} <= fields  # fmt: skip


def test_overlap_inside_one_section_is_reported(repo):
    path, base, head = repo
    layers = valid_layers()
    layers[0]["segments"].append(
        {"path": "app.py", "side": "new", "startLine": 5, "endLine": 6}
    )
    code, out = run(path, manifest(base, head, layers))
    assert code == 1
    assert out["overlaps"][0]["layerIds"] == ["restore"]


def test_tree_ids_are_not_accepted_as_commits(repo):
    path, base, head = repo
    tree = git(path, "rev-parse", f"{head}^{{tree}}")
    code, out = run(path, manifest(base, tree, valid_layers()))
    assert code == 1
    assert out["code"] == "local_diff_unavailable"
