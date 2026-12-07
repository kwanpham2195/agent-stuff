import json
import shutil
import subprocess
import sys

from conftest import ROOT

SKILL = ROOT / "skills/cve-remediation"
FINDING = {
    "type": "sca", "repo": "acme/web", "vulnIds": ["CVE-2021-23337"],
    "title": "lodash", "severity": "high", "url": "https://example.com/1",
    "sourceFindingId": "1", "ecosystem": "npm", "package": "lodash",
    "installedVersion": "4.17.20", "fixedVersions": ["4.17.21"],
    "manifest": "package.json",
}  # fmt: skip
CONFIG = {
    "sources": [{"id": "rec", "kind": "records", "label": "Records",
                 "scope": {"path": "findings.jsonl", "read": "test"}}],
    "minSeverity": "high", "types": ["sca"], "repos": [],
    "review": {"plans": "all", "mergeLow": False},
    "environments": {"default": "", "repos": {}},
    "pace": {"preset": "continuous", "backlogPerRun": 10}, "notes": "",
}  # fmt: skip


def intake(work, scratch):
    """Run one intake as setup.md says: poll.py from the installed folder."""
    state = scratch / "state"
    shutil.copytree(work / "cve-remediation/state", state, dirs_exist_ok=True)
    (state / "findings.jsonl").write_text(json.dumps(FINDING) + "\n")
    done = subprocess.run(
        [sys.executable, "-I", str(work / "cve-remediation/poll.py"), "--tasks",
         "--state-dir", str(state), "--fixes-dir", str(scratch / "fixes")],
        capture_output=True, text=True, check=True,
    )  # fmt: skip
    return json.loads(done.stdout)


def install(tmp_path):
    work = tmp_path / "work"
    folder = work / "cve-remediation"
    (folder / "state").mkdir(parents=True)
    shutil.copy(SKILL / "files/poll.py", folder)
    (folder / "config.json").write_text(json.dumps(CONFIG))
    return work


def save_run(work, scratch):
    """Intake steps 3 and 5: keep the fix records and the cursor."""
    folder = work / "cve-remediation"
    (folder / "fixes").mkdir(exist_ok=True)
    for record in (scratch / "fixes").iterdir():
        shutil.copy(record, folder / "fixes")
    shutil.copy(scratch / "state/cursor.json", folder / "state")


def create_task(work, item):
    task = work / "tasks/TASK-1"
    task.mkdir(parents=True)
    (task / "task.json").write_text(json.dumps({
        "id": "TASK-1", "title": item["title"], "status": "in_progress",
        "stage": "triage", "notes": "", "fields": {}, "reports_applied": [],
        "links": item["links"] + [{"session_id": "thread-1"}],
        "created_at": "2026-12-07T03:00:00Z", "updated_at": "2026-12-07T03:00:00Z",
    }))  # fmt: skip


def test_saved_record_without_a_task_is_reported_again(tmp_path):
    """An intake that stopped after saving a record but before creating its
    task reports the fix again on the next run."""
    work = install(tmp_path)
    first = intake(work, tmp_path / "run1")
    save_run(work, tmp_path / "run1")
    again = intake(work, tmp_path / "run2")
    assert [(i["kind"], i.get("resent")) for i in again["items"]] == [("new", True)]
    assert again["items"][0]["links"] == first["items"][0]["links"]


def test_task_json_written_as_skill_md_says_stops_the_report(tmp_path):
    """poll.py reads the task.json shape SKILL.md defines, so a task that links
    the fix record ends its reporting."""
    work = install(tmp_path)
    first = intake(work, tmp_path / "run1")
    save_run(work, tmp_path / "run1")
    create_task(work, first["items"][0])
    assert intake(work, tmp_path / "run2")["items"] == []
