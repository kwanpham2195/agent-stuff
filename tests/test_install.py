from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
INSTALL = ROOT / "scripts/install"


def test_fresh_install_and_harness_links(home, run):
    run(INSTALL, "--claude", "--codex", "--cursor")

    agent_home = home / ".agents"
    for source, installed in (
        ("AGENTS.md", "AGENTS.md"),
        ("model-policy.yaml", "model-policy.yaml"),
        ("templates/USER.md", "USER.md"),
        ("context/templates/index.md", "context/index.md"),
        ("context/templates/index.md", "context/templates/index.md"),
        ("skills/recall/SKILL.md", "skills/recall/SKILL.md"),
    ):
        assert (agent_home / installed).read_bytes() == (ROOT / source).read_bytes()
    assert (agent_home / "context/workspaces").is_dir()
    assert (agent_home / "context/hooks/pre-commit").stat().st_mode & 0o111
    assert (agent_home / "scripts/find-sessions.py").stat().st_mode & 0o111
    assert (home / ".claude/CLAUDE.md").readlink() == agent_home / "AGENTS.md"
    assert (home / ".claude/skills").readlink() == agent_home / "skills"
    assert (home / ".codex/AGENTS.md").readlink() == agent_home / "AGENTS.md"
    cursor_rule = (home / ".cursor/rules/agents.mdc").read_text()
    assert (
        "alwaysApply: true" in cursor_rule
        and str(agent_home / "AGENTS.md") in cursor_rule
    )

    second = run(INSTALL, "--claude", "--codex", "--cursor", check=False)
    assert second.returncode == 1
    assert "destinations already exist" in second.stderr
    assert (home / ".claude/skills").readlink() == agent_home / "skills"


def test_update_refreshes_shipped_files_and_preserves_local_edits(home, run):
    run(INSTALL)
    agent_home = home / ".agents"
    retained = {
        "AGENTS.md": "Local instructions\n",
        "USER.md": "Local profile\n",
        "model-policy.yaml": "model: local\n",
        "context/index.md": "# Local index\n",
        "context/workspaces/sample/AGENTS.md": "# Workspace records\n",
        "skills/recall/extra.md": "# Local file\n",
    }
    for name, content in retained.items():
        path = agent_home / name
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(content)

    updated = (
        "skills/recall/SKILL.md",
        "context/templates/work.md",
        "scripts/find-sessions.py",
        "context/hooks/pre-commit",
    )
    for name in updated:
        (agent_home / name).write_text("Previous version\n")
    hook = agent_home / "context/hooks/pre-commit"
    old_backup = hook.with_suffix(".bak")
    old_backup.write_text("Existing backup\n")

    run(INSTALL, "--update")
    for name, content in retained.items():
        assert (agent_home / name).read_text() == content
    for name in updated:
        assert (agent_home / name).read_bytes() == (ROOT / name).read_bytes()
    assert old_backup.read_text() == "Existing backup\n"
    assert hook.with_suffix(".1.bak").read_text() == "Previous version\n"

    before = {
        path.relative_to(agent_home): path.read_bytes()
        for path in agent_home.rglob("*")
        if path.is_file()
    }
    run(INSTALL, "--update")
    after = {
        path.relative_to(agent_home): path.read_bytes()
        for path in agent_home.rglob("*")
        if path.is_file()
    }
    assert after == before
