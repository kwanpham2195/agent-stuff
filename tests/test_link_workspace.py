import subprocess
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
LINKER = ROOT / "scripts/link-workspace"
PRIVACY = ROOT / "scripts/check-context-privacy.py"


def make_workspace(
    tmp_path: Path, ws_id: str = "example-workspace"
) -> tuple[Path, Path, Path]:
    context_root = tmp_path / "context"
    ws_dir = context_root / "workspaces" / ws_id
    code_root = tmp_path / "code-root"
    (ws_dir / "skills" / f"{ws_id}-helper").mkdir(parents=True)
    code_root.mkdir(parents=True)

    (ws_dir / "AGENTS.md").write_text(
        f"---\ntype: workspace\nid: {ws_id}\nstatus: active\nshared: true\n"
        "schema: 1\nmin_check_version: 1\nupdated: 2026-12-10\n---\n\n"
        "# Example Workspace\n\n"
        "[Decisions](.agents/workspace/decisions.md)\n\n"
        "@[local rules](AGENTS.local.md)\n",
        encoding="utf-8",
    )
    (ws_dir / "decisions.md").write_text("# Decisions\n", encoding="utf-8")
    (ws_dir / "skills" / f"{ws_id}-helper" / "SKILL.md").write_text(
        f"---\nname: {ws_id}-helper\ndescription: Helper skill.\n---\n\n# V1\n",
        encoding="utf-8",
    )
    (context_root / "index.md").write_text(
        f"# Local context\n\n- [Example](workspaces/{ws_id}/AGENTS.md)\n\n"
        f"## Machine-local workspace data\n\n### {ws_id}\n"
        f"- Registered directories:\n  - `{code_root}`\n",
        encoding="utf-8",
    )
    return context_root, ws_dir, code_root


def test_a4_no_local_file_creates_no_broken_links_and_syncs_when_added(tmp_path, run):
    context_root, ws_dir, code_root = make_workspace(tmp_path)

    run(sys.executable, LINKER, ws_dir, code_root)
    assert (code_root / "AGENTS.md").resolve() == (ws_dir / "AGENTS.md").resolve()
    assert (code_root / "CLAUDE.md").resolve() == (ws_dir / "AGENTS.md").resolve()
    assert (code_root / ".agents/workspace").resolve() == ws_dir.resolve()
    assert not (code_root / "AGENTS.local.md").exists()
    assert not (code_root / "AGENTS.local.md").is_symlink()
    assert not (code_root / "CLAUDE.local.md").exists()
    assert not (code_root / "CLAUDE.local.md").is_symlink()
    assert (code_root / ".claude/skills/example-workspace-helper").is_symlink()
    assert (code_root / ".agents/skills/example-workspace-helper").is_dir()
    assert not (code_root / ".agents/skills/example-workspace-helper").is_symlink()
    assert (
        code_root / ".agents/skills/example-workspace-helper/.link-workspace-managed"
    ).is_file()

    run(sys.executable, LINKER, ws_dir, code_root, "--check")

    # Add local file and re-sync
    local_file = context_root / "notes/example-workspace/AGENTS.local.md"
    local_file.parent.mkdir(parents=True)
    local_file.write_text("# Local rules\n", encoding="utf-8")
    run(sys.executable, LINKER, ws_dir, code_root, "--sync")
    assert (code_root / "AGENTS.local.md").resolve() == local_file.resolve()
    assert (code_root / "CLAUDE.local.md").resolve() == local_file.resolve()
    run(sys.executable, LINKER, ws_dir, code_root, "--check")

    # Remove local file: --check flags dangling links, --sync cleans them up
    local_file.unlink()
    check = run(sys.executable, LINKER, ws_dir, code_root, "--check", check=False)
    assert check.returncode == 1
    assert "dangling link" in check.stderr

    run(sys.executable, LINKER, ws_dir, code_root, "--sync")
    assert not (code_root / "AGENTS.local.md").is_symlink()
    assert not (code_root / "CLAUDE.local.md").is_symlink()
    run(sys.executable, LINKER, ws_dir, code_root, "--check")


def test_a5_check_reports_dangling_foreign_stale_and_tracked_problems(tmp_path, run):
    _, ws_dir, code_root = make_workspace(tmp_path)
    run("git", "init", "-b", "main", code_root)
    run("git", "config", "user.name", "Test", cwd=code_root)
    run("git", "config", "user.email", "test@example.test", cwd=code_root)
    (code_root / "AGENTS.md").write_text("# Tracked repo rules\n", encoding="utf-8")
    run("git", "add", "AGENTS.md", cwd=code_root)
    run("git", "commit", "-m", "track AGENTS.md", cwd=code_root)

    run(sys.executable, LINKER, ws_dir, code_root)

    # 1. Tracked AGENTS.md reported by --check
    check = run(sys.executable, LINKER, ws_dir, code_root, "--check", check=False)
    assert check.returncode == 1
    assert "tracked in Git code root" in check.stderr

    # 2. Foreign symlink for CLAUDE.md
    other = tmp_path / "other.md"
    other.write_text("# Other\n", encoding="utf-8")
    (code_root / "CLAUDE.md").unlink()
    (code_root / "CLAUDE.md").symlink_to(other)

    # 3. Dangling symlink in .claude/skills
    (code_root / ".claude/skills/example-workspace-broken").symlink_to(
        tmp_path / "does-not-exist"
    )

    # 4. Stale managed copy after upstream edit
    (ws_dir / "skills/example-workspace-helper/SKILL.md").write_text(
        "---\nname: example-workspace-helper\ndescription: Updated.\n---\n\n# V2\n",
        encoding="utf-8",
    )

    check = run(sys.executable, LINKER, ws_dir, code_root, "--check", check=False)
    assert check.returncode == 1
    assert "link points elsewhere" in check.stderr
    assert "dangling link" in check.stderr
    assert "stale managed copy" in check.stderr


def test_k2_git_code_root_keeps_tracked_agents_and_adds_no_untracked_files(
    tmp_path, run
):
    _, ws_dir, code_root = make_workspace(tmp_path)
    run("git", "init", "-b", "main", code_root)
    run("git", "config", "user.name", "Test", cwd=code_root)
    run("git", "config", "user.email", "test@example.test", cwd=code_root)
    original = "# Repo-owned AGENTS.md\n"
    (code_root / "AGENTS.md").write_text(original, encoding="utf-8")
    run("git", "add", "AGENTS.md", cwd=code_root)
    run("git", "commit", "-m", "init", cwd=code_root)

    run(sys.executable, LINKER, ws_dir, code_root)
    assert (code_root / "AGENTS.md").read_text(encoding="utf-8") == original
    assert not (code_root / "AGENTS.md").is_symlink()
    assert (code_root / "CLAUDE.md").is_symlink()

    status = run("git", "status", "--porcelain", cwd=code_root).stdout.strip()
    assert status == "", f"expected clean git status, got: {status!r}"


def test_f1_local_file_never_touches_shared_repo_and_reads_private_root_index_only(
    tmp_path, run
):
    context_root, ws_dir, code_root = make_workspace(tmp_path)
    run("git", "init", "-b", "main", ws_dir)
    run("git", "config", "user.name", "Test", cwd=ws_dir)
    run("git", "config", "user.email", "test@example.test", cwd=ws_dir)
    run("git", "add", "-A", cwd=ws_dir)
    run("git", "commit", "-m", "init workspace", cwd=ws_dir)

    local_file = context_root / "notes/example-workspace/AGENTS.local.md"
    local_file.parent.mkdir(parents=True)
    local_file.write_text("# Personal token: secret-local-pref\n", encoding="utf-8")

    # Omit code_root: must read from private context/index.md
    run(sys.executable, LINKER, ws_dir, "--sync")
    assert (code_root / "AGENTS.local.md").resolve() == local_file.resolve()

    # Shared workspace repo must remain completely clean and pass privacy check
    assert run("git", "status", "--porcelain", cwd=ws_dir).stdout.strip() == ""
    run(sys.executable, PRIVACY, "--all", cwd=ws_dir)


def test_f2_preserves_unmanaged_files_and_prunes_only_managed_copies(tmp_path, run):
    _, ws_dir, code_root = make_workspace(tmp_path)

    # Pre-existing real AGENTS.md and unmanaged skill folder
    (code_root / "AGENTS.md").write_text("# Real local file\n", encoding="utf-8")
    unmanaged_skill = code_root / ".agents/skills/example-workspace-custom"
    unmanaged_skill.mkdir(parents=True)
    (unmanaged_skill / "SKILL.md").write_text("# Custom\n", encoding="utf-8")

    res = run(sys.executable, LINKER, ws_dir, code_root)
    assert "existing file is not a managed link" in res.stderr
    assert (code_root / "AGENTS.md").read_text(
        encoding="utf-8"
    ) == "# Real local file\n"
    assert not (code_root / "AGENTS.md").is_symlink()
    assert (unmanaged_skill / "SKILL.md").read_text(encoding="utf-8") == "# Custom\n"

    # Managed skill copy is updated when source changes
    (ws_dir / "skills/example-workspace-helper/SKILL.md").write_text(
        "---\nname: example-workspace-helper\ndescription: V2\n---\n\n# V2\n",
        encoding="utf-8",
    )
    run(sys.executable, LINKER, ws_dir, code_root, "--sync")
    assert "# V2" in (
        code_root / ".agents/skills/example-workspace-helper/SKILL.md"
    ).read_text(encoding="utf-8")

    # Managed skill copy is pruned when removed upstream; unmanaged folder stays
    for child in (ws_dir / "skills/example-workspace-helper").iterdir():
        child.unlink()
    (ws_dir / "skills/example-workspace-helper").rmdir()
    run(sys.executable, LINKER, ws_dir, code_root, "--sync")
    assert not (code_root / ".agents/skills/example-workspace-helper").exists()
    assert not (code_root / ".claude/skills/example-workspace-helper").exists()
    assert (unmanaged_skill / "SKILL.md").is_file()


def test_hooks_sync_on_pull_and_checkout(home, tmp_path, run):
    run(ROOT / "scripts/install")
    hooks = home / ".agents/context/hooks"
    context_root = home / ".agents/context"
    ws_id = "example-workspace"
    ws_dir = context_root / "workspaces" / ws_id
    code_root = tmp_path / "code-root"
    code_root.mkdir()

    # Seed bare remote
    remote = tmp_path / "remote.git"
    run("git", "init", "--bare", "-b", "main", remote)
    author = tmp_path / "author"
    run("git", "clone", remote, author)
    run("git", "config", "user.name", "Author", cwd=author)
    run("git", "config", "user.email", "author@example.test", cwd=author)
    (author / "AGENTS.md").write_text(
        "---\nshared: true\nschema: 1\nmin_check_version: 1\n---\n# V1\n",
        encoding="utf-8",
    )
    (author / "skills" / f"{ws_id}-one").mkdir(parents=True)
    (author / "skills" / f"{ws_id}-one" / "SKILL.md").write_text(
        "# One\n", encoding="utf-8"
    )
    run("git", "add", "-A", cwd=author)
    run("git", "commit", "-m", "v1", cwd=author)
    run("git", "push", "-u", "origin", "main", cwd=author)
    v1_sha = run("git", "rev-parse", "HEAD", cwd=author).stdout.strip()

    # Clone into context workspaces/<id>, register code_root, configure hooks
    run("git", "clone", remote, ws_dir)
    run("git", "config", "--local", "core.hooksPath", hooks, cwd=ws_dir)
    (context_root / "index.md").write_text(
        f"# Local context\n\n- [Example](workspaces/{ws_id}/AGENTS.md)\n\n"
        f"## Machine-local workspace data\n\n### {ws_id}\n"
        f"- Registered directories:\n  - `{code_root}`\n",
        encoding="utf-8",
    )
    run(sys.executable, home / ".agents/scripts/link-workspace", ws_dir, code_root)
    assert (code_root / ".agents/skills" / f"{ws_id}-one").is_dir()

    # Push a second skill upstream and pull -> post-merge syncs it
    (author / "skills" / f"{ws_id}-two").mkdir(parents=True)
    (author / "skills" / f"{ws_id}-two" / "SKILL.md").write_text(
        "# Two\n", encoding="utf-8"
    )
    run("git", "add", "-A", cwd=author)
    run("git", "commit", "-m", "v2", cwd=author)
    run("git", "push", "origin", "main", cwd=author)

    subprocess.run(["git", "pull", "--ff-only"], cwd=ws_dir, check=True)
    assert (code_root / ".agents/skills" / f"{ws_id}-two" / "SKILL.md").is_file()
    assert (code_root / ".claude/skills" / f"{ws_id}-two").is_symlink()

    # Checkout v1 -> post-checkout prunes skill two
    subprocess.run(["git", "checkout", v1_sha], cwd=ws_dir, check=True)
    assert not (code_root / ".agents/skills" / f"{ws_id}-two").exists()
    assert not (code_root / ".claude/skills" / f"{ws_id}-two").exists()
