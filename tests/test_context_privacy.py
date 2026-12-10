import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
SHARED_INDEX = "---\nshared: true\nschema: 1\nmin_check_version: 1\n---\n# Workspace\n"


def test_checker_reports_a_machine_path_and_accepts_clean_text(git_repo, run):
    record = git_repo / "record.md"
    record.write_text("Checkout: ~/example/project\n")
    command = (sys.executable, ROOT / "scripts/check-context-privacy.py", record.name)
    rejected = run(*command, cwd=git_repo, check=False)
    assert rejected.returncode == 1
    assert "record.md:1" in rejected.stdout and "home-path" in rejected.stdout

    record.write_text("The project ships a settings guide.\n")
    assert run(*command, cwd=git_repo).returncode == 0


def test_installed_hooks_reject_staged_paths_and_outgoing_messages(
    home, git_repo, tmp_path, run
):
    run(ROOT / "scripts/install")
    hooks = home / ".agents/context/hooks"
    run("git", "config", "--local", "core.hooksPath", hooks, cwd=git_repo)
    index = git_repo / "AGENTS.md"
    index.write_text(SHARED_INDEX)
    run("git", "add", index.name, cwd=git_repo)
    run("git", "commit", "-m", "Initialize workspace", cwd=git_repo)

    record = git_repo / "record.md"
    record.write_text("Checkout: ~/example/project\n")
    run("git", "add", record.name, cwd=git_repo)
    record.write_text("The settings guide is ready.\n")
    rejected = run("git", "commit", "-m", "Add record", cwd=git_repo, check=False)
    assert rejected.returncode == 1
    assert "record.md:1" in rejected.stdout + rejected.stderr
    assert run("git", "show", "-s", "--format=%s", cwd=git_repo).stdout.strip() == (
        "Initialize workspace"
    )

    run("git", "add", record.name, cwd=git_repo)
    run("git", "commit", "-m", "Add record", cwd=git_repo)
    remote = tmp_path / "remote.git"
    run("git", "init", "--bare", "--initial-branch=main", remote, cwd=git_repo)
    run("git", "push", remote, "main", cwd=git_repo)
    pushed = run("git", "rev-parse", "main", cwd=remote).stdout

    run(
        "git", "commit", "--allow-empty", "-m", "Review ~/example/project", cwd=git_repo
    )
    rejected = run("git", "push", remote, "main", cwd=git_repo, check=False)
    assert rejected.returncode == 1
    assert "home-path" in rejected.stdout + rejected.stderr
    assert run("git", "rev-parse", "main", cwd=remote).stdout == pushed


def test_checker_reads_legacy_index_md_when_agents_md_is_absent(git_repo, run):
    (git_repo / "index.md").write_text("---\nshared: true\n---\n# Legacy\n")
    run("git", "add", "index.md", cwd=git_repo)
    rejected = run(
        sys.executable,
        ROOT / "scripts/check-context-privacy.py",
        "--staged",
        "--shared-only",
        cwd=git_repo,
        check=False,
    )
    assert rejected.returncode == 1
    assert "index.md:1: schema:" in rejected.stdout


def test_checker_allows_agents_workspace_relative_links(git_repo, run):
    agents = git_repo / "AGENTS.md"
    agents.write_text(
        f"{SHARED_INDEX}\nSee [decisions](.agents/workspace/decisions.md).\n"
    )
    command = (sys.executable, ROOT / "scripts/check-context-privacy.py", agents.name)
    assert run(*command, cwd=git_repo).returncode == 0
