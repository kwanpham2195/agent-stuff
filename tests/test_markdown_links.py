import shutil
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]


def test_markdown_links_must_resolve_in_checkout_and_install(git_repo, run):
    for name in (
        "scripts/check-markdown-links.py",
        "scripts/check-context-privacy.py",
        "scripts/find-sessions.py",
        "scripts/link-workspace",
        "scripts/install",
        "context/hooks/pre-commit",
        "context/templates/index.md",
        "templates/USER.md",
        "model-policy.yaml",
    ):
        target = git_repo / name
        target.parent.mkdir(parents=True, exist_ok=True)
        shutil.copy2(ROOT / name, target)

    # Use small documents so the link under test is the only dependency.
    (git_repo / "README.md").write_text("# Repository guide\n")
    guide = git_repo / "skills/example/SKILL.md"
    guide.parent.mkdir(parents=True)
    guide.write_text(
        "# Start\n\n[Linked heading][heading]\n\n[heading]: <Local Guide.md#details-1>\n"
        "\n`[sample](placeholder.md)`\n"
    )
    target = guide.with_name("Local Guide.md")
    target.write_text("# Details\n\n## Details\n")
    args = (sys.executable, "scripts/check-markdown-links.py")

    (git_repo / "AGENTS.md").write_text(
        "# Agent instructions\n\n[Guide](/skills/example/SKILL.md#start)\n"
    )
    run(*args, cwd=git_repo)

    target.write_text("# Details\n")
    bad_anchor = run(*args, cwd=git_repo, check=False)
    assert bad_anchor.returncode == 1
    assert bad_anchor.stdout.count("has no matching anchor") == 2

    guide.write_text(
        "# Start\n\n[Repository guide](../../README.md#repository-guide)\n"
    )
    missing_install_target = run(*args, cwd=git_repo, check=False)
    assert missing_install_target.returncode == 1
    repo_output, install_output = missing_install_target.stdout.split(
        "Checking links in a scratch install"
    )
    assert "0 broken links" in repo_output
    assert "../../README.md#repository-guide has no destination" in install_output
