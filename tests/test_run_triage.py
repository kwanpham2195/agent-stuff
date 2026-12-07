import importlib.util
import io
import json
import shutil
import urllib.parse

import pytest
from conftest import ROOT

SCRIPT = ROOT / "skills/install-triage/scripts/run_triage.py"


@pytest.fixture
def triage(tmp_path, monkeypatch):
    """The tool layer installed in a fresh automation root, with HTTP faked."""
    root = tmp_path / "automation"
    (root / "memory").mkdir(parents=True)
    shutil.copy(SCRIPT, root / "run_triage.py")
    config = {
        "name": "Triage",
        "scan_channels": [{"id": "C1", "name": "support"}],
        "summary_channel": {"id": "C9", "name": "triage"},
        "ticket_system": "jira",
        "default_destination": {"key": "OPN", "name": "Onboarding"},
        "approved_destinations": ["OPN"],
    }
    secrets = {
        "SLACK_BOT_TOKEN": "xoxb-test",
        "JIRA_BASE_URL": "https://example.atlassian.net",
        "JIRA_EMAIL": "bot@example.com",
        "JIRA_API_TOKEN": "token",
    }
    (root / "memory/config.json").write_text(json.dumps(config))
    (root / "memory/secrets.json").write_text(json.dumps(secrets))
    spec = importlib.util.spec_from_file_location("run_triage", root / "run_triage.py")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    calls = []
    routes = {}

    def fake_http(req, timeout=30):
        url = urllib.parse.urlsplit(req.full_url)
        query = dict(urllib.parse.parse_qsl(url.query))
        body = json.loads(req.data) if req.data and "json" in str(req.headers) else None
        calls.append((req.get_method(), url.path, query, body))
        handler = routes.get(url.path)
        if handler is None:
            raise AssertionError(f"unexpected request {url.path}")
        return handler(query, body)

    monkeypatch.setattr(module, "_http", fake_http)
    return module, root, routes, calls


def invoke(module, capsys, name, stdin=None, args=(), monkeypatch=None):
    if stdin is not None:
        monkeypatch.setattr("sys.stdin", io.StringIO(json.dumps(stdin)))
    try:
        module.COMMANDS[name](list(args))
    except SystemExit as stop:
        assert stop.code != 0, "a command exits only on failure"
    return json.loads(capsys.readouterr().out)


def test_recorded_message_is_not_rediscovered_and_finalize_writes_run(
    triage, capsys, monkeypatch
):
    module, root, routes, _ = triage
    routes["/api/auth.test"] = lambda q, b: {"ok": True}
    routes["/api/conversations.history"] = lambda q, b: {
        "ok": True,
        "messages": [{"ts": "1.0", "text": "Login fails on Safari"}],
    }
    routes["/api/chat.getPermalink"] = lambda q, b: {
        "ok": True,
        "permalink": "https://x.slack.com/archives/C1/p10",
    }

    first = invoke(module, capsys, "discover")
    assert [c["ts"] for c in first["candidates"]] == ["1.0"]

    decision = {"channel_id": "C1", "ts": "1.0", "action": "skipped_not_actionable"}
    invoke(module, capsys, "record-decision", decision, monkeypatch=monkeypatch)
    second = invoke(module, capsys, "discover")
    assert second["candidates"] == []
    assert second["already_processed"] == {"C1:1.0": "skipped_not_actionable"}

    totals = {"scanned": 1, "consumed": 1, "evaluated": 1, "na": 1}
    out = invoke(module, capsys, "finalize", totals, monkeypatch=monkeypatch)
    assert "Messages evaluated: 1" in open(out["report"]).read()
    assert "not_actionable=1" in (root / "memory/notes.md").read_text()
    assert (root / "VISUAL.html").exists()
    assert (root / "data/.gitignore").read_text() == "*\n"


def test_jira_permalink_search_queries_exact_escaped_jql(triage, capsys):
    module, _, routes, calls = triage
    issue = {"id": "10", "key": "OPN-7", "fields": {"summary": "Login fails"}}

    def search(query, _body):
        found = query["jql"].startswith("issue in")
        return {"issues": [issue] if found else []}

    routes["/rest/api/3/search/jql"] = search
    url = 'https://x.slack.com/archives/C1/p10?a="b"\\c'
    out = invoke(module, capsys, "ticket-search-permalink", args=[url])
    assert [(h["identifier"], h["matched_via"]) for h in out["hits"]] == [
        ("OPN-7", "remote_link")
    ]
    assert [c[2]["jql"] for c in calls] == [
        'issue in issuesWithRemoteLinksByGlobalId("https://x.slack.com/archives/C1/p10")',
        'text ~ "https://x.slack.com/archives/C1/p10"',
        'text ~ "https://x.slack.com/archives/C1/p10?a=\\"b\\"\\\\c"',
    ]


def test_failed_remote_link_lookup_is_an_error_not_a_miss(triage, capsys):
    module, _, routes, _ = triage

    def search(query, _body):
        if query["jql"].startswith("issue in"):
            raise RuntimeError("jira GET /rest/api/3/search/jql: 400")
        return {"issues": []}

    routes["/rest/api/3/search/jql"] = search
    out = invoke(module, capsys, "ticket-search-permalink",
                 args=["https://x.slack.com/archives/C1/p10"])  # fmt: skip
    assert out["ok"] is False and "remote_link" in out["error"]


def test_jira_create_links_slack_with_permalink_as_global_id(
    triage, capsys, monkeypatch
):
    module, _, routes, calls = triage
    routes["/rest/api/3/issue"] = lambda q, b: {"id": "10", "key": "OPN-7"}
    routes["/rest/api/3/issue/10/remotelink"] = lambda q, b: {"id": 1}
    body = {
        "project_key": "OPN",
        "title": "Login fails on Safari",
        "description": "Users cannot log in.",
        "slack_url": "https://x.slack.com/archives/C1/p10?thread_ts=1.0",
    }
    out = invoke(module, capsys, "ticket-create", body, monkeypatch=monkeypatch)
    assert out["ticket"]["url"] == "https://example.atlassian.net/browse/OPN-7"
    created, link = calls[0][3], calls[1][3]
    assert created["fields"]["description"]["content"][-1]["content"][0]["text"] == (
        "Users cannot log in."
    )
    assert link["globalId"] == "https://x.slack.com/archives/C1/p10"


def test_slack_channels_follows_pagination(triage, capsys):
    module, _, routes, _ = triage
    pages = {
        "": {"ok": True, "channels": [{"id": "C1", "name": "support"}],
             "response_metadata": {"next_cursor": "next"}},
        "next": {"ok": True, "channels": [{"id": "C2", "name": "eng", "is_private": True}]},
    }  # fmt: skip
    routes["/api/conversations.list"] = lambda q, b: pages[q.get("cursor", "")]
    out = invoke(module, capsys, "slack-channels")
    assert [(c["id"], c["is_private"]) for c in out["channels"]] == [
        ("C1", False),
        ("C2", True),
    ]


def test_ticket_writes_outside_approved_destinations_are_refused(
    triage, capsys, monkeypatch
):
    module, _, routes, calls = triage
    routes["/rest/api/3/issue/20"] = lambda q, b: {"fields": {"project": {"key": "HR"}}}
    body = {"project_key": "HR", "title": "t", "description": "d"}
    created = invoke(module, capsys, "ticket-create", body, monkeypatch=monkeypatch)
    link = {"issue_id": "20", "url": "https://x.slack.com/archives/C1/p10"}
    linked = invoke(module, capsys, "ticket-link-slack", link, monkeypatch=monkeypatch)
    assert created["ok"] is False and linked["ok"] is False
    assert [c[1] for c in calls] == ["/rest/api/3/issue/20"]


def test_slack_writes_stay_in_configured_channels(triage, capsys, monkeypatch):
    module, _, routes, calls = triage
    routes["/api/chat.postMessage"] = lambda q, b: {"ok": True, "ts": "2.0"}
    reply = {"channel": "C9", "ts": "1.0", "text": "Filed OPN-7"}
    refused = invoke(module, capsys, "slack-reply", reply, monkeypatch=monkeypatch)
    post = {"channel": "C9", "text": "1 filed"}
    posted = invoke(module, capsys, "slack-post", post, monkeypatch=monkeypatch)
    assert refused["ok"] is False and posted["ok"] is True
    assert len(calls) == 1


def test_bot_token_goes_only_to_slack_hosted_files(triage, monkeypatch):
    module, _, _, _ = triage
    sent = []
    monkeypatch.setattr(
        module.urllib.request.OpenerDirector, "open",
        lambda self, req, timeout=None: sent.append(req.full_url),
    )  # fmt: skip
    errors = []
    external = {"name": "a.png", "is_external": True,
                "url_private": "https://files.slack.com/a.png"}  # fmt: skip
    assert module._downloadable(external, errors) is None
    with pytest.raises(RuntimeError):
        module._slack_download("https://evil.example/files.slack.com/a", "xoxb")
    with pytest.raises(RuntimeError):
        module._slack_download("http://files.slack.com/a", "xoxb")
    assert sent == [] and errors == ["a.png: hosted outside Slack; skipped"]


def test_run_log_append_keeps_an_edit_saved_after_the_read(triage, monkeypatch):
    module, root, _, _ = triage
    notes = root / "memory/notes.md"
    notes.write_text("## Tuning\n")
    real_read = module._read_notes_text

    def read_then_user_edits():
        result = real_read()
        notes.write_text("## Tuning\n- user edit\n")
        return result

    monkeypatch.setattr(module, "_read_notes_text", read_then_user_edits)
    warns = []
    module.append_notes("- run line\n", warns)
    assert notes.read_text() == "## Tuning\n- user edit\n- run line\n"
    assert warns == []


def test_deferred_message_is_offered_after_it_leaves_the_window(
    triage, capsys, monkeypatch
):
    module, _, routes, calls = triage
    old = {"ts": "100.0", "text": "Export times out"}
    routes["/api/auth.test"] = lambda q, b: {"ok": True}
    routes["/api/chat.getPermalink"] = lambda q, b: {"ok": True, "permalink": "p"}
    routes["/api/conversations.history"] = lambda q, b: (
        {"ok": True, "messages": [old]} if q.get("latest") == "100.0"
        else {"ok": True, "messages": []}
    )  # fmt: skip
    deferred = {"channel_id": "C1", "ts": "100.0", "action": "deferred",
                "reason": "jira search: 503"}  # fmt: skip
    invoke(module, capsys, "record-decision", deferred, monkeypatch=monkeypatch)
    out = invoke(module, capsys, "discover")
    assert [c["ts"] for c in out["candidates"]] == ["100.0"]

    done = {"channel_id": "C1", "ts": "100.0", "action": "skipped_not_actionable"}
    invoke(module, capsys, "record-decision", done, monkeypatch=monkeypatch)
    assert invoke(module, capsys, "discover")["candidates"] == []


def test_bundled_message_stays_open_until_its_own_decision(triage, capsys, monkeypatch):
    module, _, routes, _ = triage
    routes["/api/auth.test"] = lambda q, b: {"ok": True}
    routes["/api/chat.getPermalink"] = lambda q, b: {"ok": True, "permalink": "p"}
    routes["/api/conversations.history"] = lambda q, b: {
        "ok": True, "messages": [{"ts": "1.0", "text": "Fix login. Add CSV export."}],
    }  # fmt: skip
    first = {"channel_id": "C1", "ts": "1.0", "action": "created", "ask": "1",
             "ticket_id": "10", "ticket_url": "u"}  # fmt: skip
    invoke(module, capsys, "record-decision", first, monkeypatch=monkeypatch)
    again = invoke(module, capsys, "discover")["candidates"]
    assert [a["ask"] for a in again[0]["asks_decided"]] == ["1"]

    message = {"channel_id": "C1", "ts": "1.0", "action": "created"}
    invoke(module, capsys, "record-decision", message, monkeypatch=monkeypatch)
    assert invoke(module, capsys, "discover")["candidates"] == []


def test_thread_sync_is_refused_outside_scan_channels(triage, capsys, monkeypatch):
    module, _, routes, calls = triage
    body = {"project_key": "OPN", "title": "t", "description": "d",
            "slack_url": "https://x.slack.com/archives/C7/p10",
            "sync_to_thread": True}  # fmt: skip
    out = invoke(module, capsys, "ticket-create", body, monkeypatch=monkeypatch)
    assert out["ok"] is False and calls == []


def test_check_access_fails_when_the_bot_cannot_join_a_channel(triage, capsys):
    module, _, routes, _ = triage
    module.slack_scopes = lambda token: set(module.REQUIRED_SLACK_SCOPES)
    routes["/api/auth.test"] = lambda q, b: {"ok": True}
    routes["/api/conversations.info"] = lambda q, b: {
        "ok": True, "channel": {"is_member": q["channel"] == "C9"},
    }  # fmt: skip
    routes["/api/conversations.join"] = lambda q, b: {"ok": False, "error": "x"}
    routes["/rest/api/3/mypermissions"] = lambda q, b: {
        "permissions": {p: {"havePermission": True} for p in q["permissions"].split(",")}
    }  # fmt: skip
    out = invoke(module, capsys, "check-access")
    failed = [c["check"] for c in out["checks"] if not c["ok"]]
    assert out["ok"] is False and failed == ["slack scan channel #support"]


def test_unfinished_thread_read_is_flagged_incomplete(triage):
    module, _, routes, _ = triage
    pages = {
        "": {"ok": True, "messages": [{"ts": "1.0"}, {"ts": "1.1", "text": "same"}],
             "has_more": True, "response_metadata": {"next_cursor": "n"}},
        "n": {"ok": False, "error": "ratelimited"},
    }  # fmt: skip
    routes["/api/conversations.replies"] = lambda q, b: pages[q.get("cursor", "")]
    replies, complete = module.fetch_thread_replies("C1", "1.0", "xoxb", [])
    assert [r["ts"] for r in replies] == ["1.1"] and complete is False


def test_old_deferral_survives_retention(triage, capsys, monkeypatch):
    module, _, _, _ = triage
    deferred = {"channel_id": "C1", "ts": "100.0", "action": "deferred"}
    invoke(module, capsys, "record-decision", deferred, monkeypatch=monkeypatch)
    conn = module.init_db()
    conn.execute("UPDATE deferred_messages SET created_at = datetime('now','-30 days')")
    conn.commit()
    invoke(module, capsys, "finalize", {}, monkeypatch=monkeypatch)
    rows = module.init_db().execute("SELECT COUNT(*) FROM deferred_messages")
    assert rows.fetchone()[0] == 1


def _notes_sha(text):
    import hashlib

    return hashlib.sha256(text.encode("utf-8")).hexdigest()


def test_tuning_edit_and_run_log_append_never_interleave(triage, capsys, monkeypatch):
    import fcntl
    import threading
    import types

    module, root, _, _ = triage
    notes = root / "memory/notes.md"
    start = "## Tuning\n- skip #design\n\n## Run log\n"
    notes.write_text(start)
    append_waiting = threading.Event()

    def flock(fd, op):
        try:
            fcntl.flock(fd, op)
        except BlockingIOError:
            append_waiting.set()  # the run's append found the edit's lock held
            raise

    monkeypatch.setattr(
        module, "fcntl", types.SimpleNamespace(**{**vars(fcntl), "flock": flock})
    )
    real_read = module._read_notes_text
    edit_has_read = threading.Event()

    def read_then_wait():
        result = real_read()
        if threading.current_thread() is not threading.main_thread():
            edit_has_read.set()
            assert append_waiting.wait(5), "the append never tried the lock"
        return result

    monkeypatch.setattr(module, "_read_notes_text", read_then_wait)
    monkeypatch.setattr(
        "sys.stdin",
        io.StringIO(
            json.dumps(
                {
                    "base_sha256": _notes_sha(start),
                    "old_text": "- skip #design\n",
                    "new_text": "",
                }
            )
        ),
    )
    edit = threading.Thread(target=module.cmd_notes_edit, args=([],))
    edit.start()
    assert edit_has_read.wait(5)
    warns = []
    module.append_notes("- run line\n", warns)
    edit.join()
    assert notes.read_text() == "## Tuning\n\n## Run log\n- run line\n"
    assert warns == []


def test_notes_edit_waits_for_a_lock_held_by_another_process(
    triage, capsys, monkeypatch
):
    import subprocess
    import sys
    import time

    module, root, _, _ = triage
    notes = root / "memory/notes.md"
    notes.write_text("## Tuning\n")
    holder = subprocess.Popen(
        [
            sys.executable,
            "-c",
            "import fcntl, os, sys, time\n"
            "fd = os.open(sys.argv[1], os.O_RDWR | os.O_CREAT)\n"
            "fcntl.flock(fd, fcntl.LOCK_EX)\n"
            "print('held', flush=True)\n"
            "time.sleep(5)\n",
            str(root / "memory/.notes.lock"),
        ],
        stdout=subprocess.PIPE,
        text=True,
    )
    try:
        assert holder.stdout.readline().strip() == "held"
        monkeypatch.setattr(module, "NOTES_LOCK_WAIT_SECS", 0.3)
        started = time.monotonic()
        result = invoke(
            module,
            capsys,
            "notes-edit",
            {
                "base_sha256": _notes_sha("## Tuning\n"),
                "old_text": "",
                "new_text": "- b",
            },
            monkeypatch=monkeypatch,
        )
        assert time.monotonic() - started >= 0.3
        assert result["ok"] is False
        assert notes.read_text() == "## Tuning\n"
    finally:
        holder.kill()
        holder.wait()


def test_finalize_adds_one_run_log_heading_under_the_lock(triage):
    module, root, _, _ = triage
    notes = root / "memory/notes.md"
    notes.write_text("## Tuning\n- mentions ## Run log inline\n")
    warns = []
    module.append_notes("- first\n", warns, heading="## Run log")
    module.append_notes("- second\n", warns, heading="## Run log")
    assert notes.read_text() == (
        "## Tuning\n- mentions ## Run log inline\n\n## Run log\n- first\n- second\n"
    )


def test_tuning_edit_cannot_join_or_add_headings(triage, capsys, monkeypatch):
    import os

    module, root, _, _ = triage
    notes = root / "memory/notes.md"
    text = "## Tuning\r\n- a\r\n\r\n## Run log\r\n- run\r\n"
    notes.write_bytes(text.encode())
    os.chmod(notes, 0o600)
    joined = invoke(
        module,
        capsys,
        "notes-edit",
        {"base_sha256": _notes_sha(text), "old_text": "- a\r\n\r\n", "new_text": "x"},
        monkeypatch=monkeypatch,
    )
    assert joined["applied"] is True
    after = notes.read_bytes().decode()
    assert after == "## Tuning\r\nx\n## Run log\r\n- run\r\n"
    assert oct(os.stat(notes).st_mode & 0o777) == "0o600"
    notes.write_text("## Tuning\n- a\n## Tuning\n")
    twice = invoke(
        module,
        capsys,
        "notes-edit",
        {
            "base_sha256": _notes_sha("## Tuning\n- a\n## Tuning\n"),
            "old_text": "",
            "new_text": "- b",
        },
        monkeypatch=monkeypatch,
    )
    assert twice["ok"] is False
    notes.write_text("## Tuning")
    at_eof = invoke(
        module,
        capsys,
        "notes-edit",
        {"base_sha256": _notes_sha("## Tuning"), "old_text": "", "new_text": "- b"},
        monkeypatch=monkeypatch,
    )
    assert at_eof["applied"] is True
    assert notes.read_text() == "## Tuning\n- b\n"


def test_tuning_edit_is_refused_when_notes_changed_since_the_read(
    triage, capsys, monkeypatch
):
    module, root, _, _ = triage
    notes = root / "memory/notes.md"
    notes.write_text("## Tuning\n- a\n")
    stale = _notes_sha("## Tuning\n")
    result = invoke(
        module,
        capsys,
        "notes-edit",
        {"base_sha256": stale, "old_text": "", "new_text": "- b"},
        monkeypatch=monkeypatch,
    )
    assert result["applied"] is False
    assert result["text"] == "## Tuning\n- a\n"
    assert notes.read_text() == "## Tuning\n- a\n"


def test_tuning_edit_stays_inside_the_tuning_section(triage, capsys, monkeypatch):
    module, root, _, _ = triage
    notes = root / "memory/notes.md"
    text = "## Tuning\n- a\n\n## Run log\n- 2026-12-07 run\n"
    notes.write_text(text)
    added = invoke(
        module,
        capsys,
        "notes-edit",
        {"base_sha256": _notes_sha(text), "old_text": "", "new_text": "- b"},
        monkeypatch=monkeypatch,
    )
    assert added["applied"] is True
    assert notes.read_text() == "## Tuning\n- a\n- b\n\n## Run log\n- 2026-12-07 run\n"
    current = notes.read_text()
    outside = invoke(
        module,
        capsys,
        "notes-edit",
        {
            "base_sha256": _notes_sha(current),
            "old_text": "- 2026-12-07 run",
            "new_text": "",
        },
        monkeypatch=monkeypatch,
    )
    assert outside["ok"] is False
    heading = invoke(
        module,
        capsys,
        "notes-edit",
        {"base_sha256": _notes_sha(current), "old_text": "", "new_text": "## Run log"},
        monkeypatch=monkeypatch,
    )
    assert heading["ok"] is False
    assert notes.read_text() == current
