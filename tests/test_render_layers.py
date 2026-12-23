import html
import json
import re
import shutil
import subprocess
import sys

import pytest
from conftest import ROOT

RENDER = ROOT / "skills/pull-request-layer-manifest/scripts/render_layers.py"
VALIDATE = ROOT / "skills/pull-request-layer-manifest/scripts/validate_manifest.py"
KIT = ROOT / "skills/visual-explainer/kit/render.mjs"


def git(repo, *args):
    return subprocess.run(
        ["git", "-C", str(repo), *args], check=True, capture_output=True, text=True
    ).stdout.strip()


@pytest.fixture
def pr(home, tmp_path):
    """A base and a head commit: an edit, an addition, a deletion, a path with a space and a Latin-1 line."""
    path = tmp_path / "repo"
    path.mkdir()
    git(path, "init", "-q")
    git(path, "config", "user.email", "test@example.com")
    git(path, "config", "user.name", "Test")
    (path / "app.py").write_text(
        "def keep():\n    return 1\n\n\ndef old():\n    return 2\n"
    )
    (path / "my notes.md").write_text("first\nsecond\n")
    (path / "gone.py").write_text("x = 1\n")
    git(path, "add", ".")
    git(path, "commit", "-qm", "base")
    base = git(path, "rev-parse", "HEAD")
    (path / "app.py").write_text(
        "def keep():\n    return 1\n\n\ndef restore():\n    return 3\n"
    )
    (path / "my notes.md").write_text("first\nchanged\n")
    (path / "latin.txt").write_bytes(b"caf\xe9\n")
    (path / "gone.py").unlink()
    git(path, "add", "-A")
    git(path, "commit", "-qm", "head")
    return path, base, git(path, "rev-parse", "HEAD")


def manifest(base, head, **extra):
    data = {
        "prUrl": "https://github.com/o/r/pull/1",
        "baseSha": base,
        "headSha": head,
        "overview": "Restore replaces old.\n\nNotes: one line changes.",
        "productChanges": [],
        "internalChanges": [],
        "primaryLayers": [
            {
                "id": "restore",
                "name": "Restore",
                "summary": "Replace old with restore.",
                "segments": [{"path": "app.py"}],
            },
            {
                "id": "other",
                "name": "Other files",
                "summary": "Notes, a removed module and a Latin-1 file.",
                "sublayers": [
                    {
                        "id": "notes",
                        "name": "Notes",
                        "segments": [{"path": "my notes.md"}],
                    },
                    {
                        "id": "gone",
                        "name": "Removed module",
                        "segments": [{"path": "gone.py"}],
                    },
                    {
                        "id": "latin",
                        "name": "Latin-1",
                        "segments": [{"path": "latin.txt"}],
                    },
                ],
            },
        ],
    }
    data.update(extra)
    return data


def render(path, data, tmp_path, *args):
    file = tmp_path / "manifest.json"
    file.write_text(json.dumps(data))
    done = subprocess.run(
        [sys.executable, "-I", str(RENDER), "--repo", str(path), *args, str(file)],
        capture_output=True,
    )
    assert done.returncode == 0, done.stderr
    return done.stdout.decode("utf-8")  # fails if the page is not valid UTF-8


def section(page, section_id):
    """The visible diff rows, the summary counts and the link targets of one section."""
    body = re.search(
        rf'<details data-section="{section_id}"[^>]*>(.*?)</details>', page, re.S
    ).group(1)
    rows = [
        html.unescape(re.sub(r"<[^>]+>", "", r))
        for r in re.findall(r'<div class="d-(?:new|old)">(.*?)</div>', body, re.S)
    ]
    counts = re.search(r'<span class="l-n">([^<]*)</span>', body).group(1)
    links = [html.unescape(h) for h in re.findall(r'href="([^"]*)"', body)]
    return rows, counts, links, body


def validator_sections(path, data):
    done = subprocess.run(
        [sys.executable, "-I", str(VALIDATE), "--repo", str(path)],
        input=json.dumps(data),
        capture_output=True,
        text=True,
    )
    result = json.loads(done.stdout)
    assert result["status"] == "valid", result
    return {s["layerId"]: s for s in result["sections"]}


def test_sections_show_their_claimed_lines(pr, tmp_path):
    path, base, head = pr
    data = manifest(base, head)
    page = render(path, data, tmp_path)
    rows, _, links, _ = section(page, "restore")
    assert rows == [
        "5- def old():",
        "6-     return 2",
        "5+ def restore():",
        "6+     return 3",
    ]
    assert links == [
        f"https://github.com/o/r/blob/{base}/app.py#L5-L6",
        f"https://github.com/o/r/blob/{head}/app.py#L5-L6",
    ]
    for layer_id, size in validator_sections(path, data).items():
        assert (
            section(page, layer_id)[1] == f"+{size['additions']} −{size['deletions']}"
        )
    assert "every changed line in exactly one section" in page


@pytest.mark.parametrize(
    ("pr_host", "link_host", "linked"),
    [
        ("git.example.com", "git.example.com", "git.example.com"),
        ("Git.Example.com", "GIT.example.com", "git.example.com"),
        ("git.example.com:8443", "git.example.com:8443", "git.example.com:8443"),
    ],
)
def test_a_named_link_host_gets_links(pr, tmp_path, pr_host, link_host, linked):
    path, base, head = pr
    data = manifest(base, head, prUrl=f"https://{pr_host}/o/r/pull/1")
    page = render(path, data, tmp_path, "--link-host", link_host)
    assert section(page, "restore")[2] == [
        f"https://{linked}/o/r/blob/{base}/app.py#L5-L6",
        f"https://{linked}/o/r/blob/{head}/app.py#L5-L6",
    ]


def test_a_host_other_than_the_link_host_gets_no_links(pr, tmp_path):
    path, base, head = pr
    other = manifest(base, head, prUrl="https://git.example.com/o/r/pull/1")
    assert section(render(path, other, tmp_path), "restore")[2] == []
    github = manifest(base, head)
    page = render(path, github, tmp_path, "--link-host", "git.example.com")
    assert section(page, "restore")[2] == []


@pytest.mark.parametrize(
    "link_host",
    ["example.com/x", "user@example.com", "example.com.", "", "https://example.com"],
)
def test_a_link_host_must_be_a_host_name(pr, tmp_path, link_host):
    path, base, head = pr
    file = tmp_path / "manifest.json"
    file.write_text(json.dumps(manifest(base, head)))
    done = subprocess.run(
        [
            sys.executable,
            "-I",
            str(RENDER),
            "--repo",
            str(path),
            "--link-host",
            link_host,
            str(file),
        ],
        capture_output=True,
    )
    assert done.returncode != 0 and b"--link-host" in done.stderr


def test_paths_git_quotes_still_show_their_lines(pr, tmp_path):
    path, base, head = pr
    rows, _, links, _ = section(render(path, manifest(base, head), tmp_path), "notes")
    assert rows == ["2- second", "2+ changed"]
    assert links == [
        f"https://github.com/o/r/blob/{base}/my%20notes.md#L2",
        f"https://github.com/o/r/blob/{head}/my%20notes.md#L2",
    ]


def test_removed_lines_link_to_the_base(pr, tmp_path):
    path, base, _ = pr
    _, _, links, _ = section(render(path, manifest(base, pr[2]), tmp_path), "gone")
    assert links == [f"https://github.com/o/r/blob/{base}/gone.py#L1"]


def test_bytes_that_are_not_utf8_stay_visible(pr, tmp_path):
    path, base, head = pr
    rows, _, _, _ = section(render(path, manifest(base, head), tmp_path), "latin")
    assert rows == ["1+ caf\\xe9"]


def test_unclaimed_lines_are_listed(pr, tmp_path):
    path, base, head = pr
    data = manifest(base, head)
    data["primaryLayers"] = data["primaryLayers"][:1]
    page = render(path, data, tmp_path)
    assert "some lines unassigned or claimed twice" in page
    unassigned = page[page.index("Changed lines no section explains") :]
    for name in ("my notes.md", "gone.py", "latin.txt"):
        assert name in unassigned


def test_unchanged_lines_surround_a_change(tmp_path):
    lines = [f"line {n}" for n in range(1, 31)]
    edited = [*lines]
    edited[9] = "line ten"
    del edited[19]
    path, base, head = small_repo(
        tmp_path,
        "context",
        {"a.txt": "\n".join([*lines, ""]).encode()},
        {"a.txt": "\n".join([*edited, ""]).encode()},
    )
    body = section(render(path, one_layer(base, head, ["a.txt"]), tmp_path), "all")[3]
    shown = [
        html.unescape(re.sub(r"<[^>]+>", "", r)).strip()
        for r in re.findall(r'<div class="d-(?:ctx|new|old|hunk)">(.*?)</div>', body)
    ]
    assert [re.sub(r"\s+", " ", r) for r in shown] == [
        "Line 7",
        "7 line 7",
        "8 line 8",
        "9 line 9",
        "10- line 10",
        "10+ line ten",
        "11 line 11",
        "12 line 12",
        "13 line 13",
        "Line 17",
        "17 line 17",
        "18 line 18",
        "19 line 19",
        "20- line 20",
        "20 line 21",
        "21 line 22",
        "22 line 23",
    ]
    assert "line <mark>10</mark>" in body and "line <mark>ten</mark>" in body


def test_lines_of_another_section_are_not_shown_as_context(tmp_path):
    path, base, head = small_repo(
        tmp_path, "split", {"a.txt": b"top\n"}, {"a.txt": b"top\none\ntwo\nthree\n"}
    )
    data = one_layer(base, head, ["a.txt"])
    data["primaryLayers"] = [
        {
            "id": f"part{n}",
            "name": "Part",
            "summary": "Part.",
            "segments": [
                {"path": "a.txt", "side": "new", "startLine": a, "endLine": b}
                for a, b in spans
            ],
        }
        for n, spans in enumerate([[(2, 2), (4, 4)], [(3, 3)]])
    ]
    rows, _, _, body = section(render(path, data, tmp_path), "part0")
    assert rows == ["2+ one", "4+ three"]
    assert "Lines here belong to another section." in body and "two" not in body


def test_a_large_page_stays_within_the_line_budget(tmp_path):
    names = [f"f{n}.txt" for n in range(8)]
    text = "".join(f"{n}\n" for n in range(250)).encode()
    path, base, head = small_repo(
        tmp_path, "large", {"a": b"a\n"}, {"a": b"a\n", **{n: text for n in names}}
    )
    data = one_layer(base, head, names)
    data["primaryLayers"] = [
        {"id": n, "name": n, "summary": n, "segments": [{"path": n}]} for n in names
    ]
    page = render(path, data, tmp_path)
    assert 1400 < page.count('<div class="d-new">') <= 1500
    assert "more changed lines not shown." in page


def test_a_change_links_to_the_layer_with_the_closest_line(pr, tmp_path):
    path, base, head = pr
    data = manifest(base, head)
    segment = {"path": "app.py", "side": "new"}
    data["primaryLayers"][0].pop("sublayers", None)
    data["primaryLayers"][0]["segments"] = [
        {"path": "app.py", "side": "old"},
        {**segment, "startLine": 5, "endLine": 5},
    ]
    data["primaryLayers"].append(
        {
            "id": "body",
            "name": "Body",
            "summary": "Body.",
            "segments": [{**segment, "startLine": 6, "endLine": 6}],
        }
    )
    data["internalChanges"] = [
        {
            "impact": "minor",
            "title": "T",
            "summary": "S",
            "whyItMatters": "W",
            "refs": [{"path": "app.py", "line": 6}],
        }
    ]
    last = len(data["primaryLayers"])
    page = render(path, data, tmp_path)
    assert re.findall(r'class="jump" href="#layer-(\d+)"', page) == [str(last)]


def test_long_sections_are_capped(pr, tmp_path):
    path, base, head = pr
    rows, _, _, body = section(
        render(path, manifest(base, head), tmp_path, "--max-lines", "1"), "restore"
    )
    assert rows == ["5- def old():"]
    assert "3 more changed lines not shown." in body


def test_manifest_text_cannot_inject_markup(pr, tmp_path):
    path, base, head = pr
    data = manifest(
        base,
        head,
        prUrl='https://github.com/o/r" onmouseover="x/pull/1',
        overview='<img src=x onerror="alert(1)">',
    )
    data["primaryLayers"][0]["name"] = '"><script>alert(1)</script>'
    page = render(path, data, tmp_path)
    assert "<img" not in page and "<script>alert" not in page
    assert "onmouseover" not in re.sub(
        r"&[a-z]+;", "", " ".join(re.findall(r"<a [^>]*>", page))
    )
    assert "github.com/o/r/blob" not in page  # a malformed PR URL gets no links


@pytest.mark.skipif(not shutil.which("node"), reason="node is not installed")
def test_kit_renders_the_page(pr, tmp_path):
    path, base, head = pr
    source = tmp_path / "layers.src.html"
    source.write_text(render(path, manifest(base, head), tmp_path))
    out = tmp_path / "layers.html"
    done = subprocess.run(
        ["node", str(KIT), str(source), "-o", str(out), "--no-check"],
        capture_output=True,
        text=True,
    )
    assert done.returncode == 0, done.stdout + done.stderr
    page = out.read_text()
    assert 'data-surface="chat"' in page and "fonts.googleapis.com" not in page


def test_a_rename_links_both_sides(home, tmp_path):
    path = tmp_path / "rename"
    path.mkdir()
    git(path, "init", "-q")
    git(path, "config", "user.email", "test@example.com")
    git(path, "config", "user.name", "Test")
    body = "".join(f"line {n}\n" for n in range(1, 11))
    (path / "old.py").write_text(body)
    git(path, "add", ".")
    git(path, "commit", "-qm", "base")
    base = git(path, "rev-parse", "HEAD")
    git(path, "mv", "old.py", "new.py")
    (path / "new.py").write_text(body.replace("line 3\n", "line three\n"))
    git(path, "commit", "-qam", "head")
    head = git(path, "rev-parse", "HEAD")
    data = manifest(base, head)
    data["primaryLayers"] = [
        {
            "id": "move",
            "name": "Move",
            "summary": "Rename and edit.",
            "segments": [{"path": "new.py"}],
        }
    ]
    rows, _, links, _ = section(render(path, data, tmp_path), "move")
    assert rows == ["3- line 3", "3+ line three"]
    assert links == [
        f"https://github.com/o/r/blob/{base}/old.py#L3",
        f"https://github.com/o/r/blob/{head}/new.py#L3",
    ]


def test_page_is_utf8_whatever_the_terminal(pr, tmp_path):
    path, base, head = pr
    file = tmp_path / "manifest.json"
    file.write_text(
        json.dumps(manifest(base, head, overview="Café"), ensure_ascii=False),
        encoding="utf-8",
    )
    done = subprocess.run(
        # not -I: it ignores PYTHONIOENCODING
        [sys.executable, str(RENDER), "--repo", str(path), str(file)],
        capture_output=True,
        env={"PYTHONIOENCODING": "ascii", "PATH": "/usr/bin:/bin"},
    )
    assert done.returncode == 0, done.stderr
    assert "Café" in done.stdout.decode("utf-8")


def test_overview_labels_are_bold_paragraphs(pr, tmp_path):
    path, base, head = pr
    data = manifest(
        base, head, overview="Lead.\n\n**State:** Read `src/**/<b>/**` <b>."
    )
    page = render(path, data, tmp_path)
    assert (
        "<p><strong>State:</strong> Read <code>src/**/&lt;b&gt;/**</code> &lt;b&gt;.</p>"
        in page
    )


def test_a_missing_final_newline_is_shown(home, tmp_path):
    path = tmp_path / "eol"
    path.mkdir()
    git(path, "init", "-q")
    git(path, "config", "user.email", "test@example.com")
    git(path, "config", "user.name", "Test")
    (path / "a.txt").write_text("same")
    git(path, "add", ".")
    git(path, "commit", "-qm", "base")
    base = git(path, "rev-parse", "HEAD")
    (path / "a.txt").write_text("same\n")
    git(path, "commit", "-qam", "head")
    data = manifest(base, git(path, "rev-parse", "HEAD"))
    data["primaryLayers"] = [
        {
            "id": "eol",
            "name": "EOL",
            "summary": "Add it.",
            "segments": [{"path": "a.txt"}],
        }
    ]
    rows, counts, _, _ = section(render(path, data, tmp_path), "eol")
    assert rows == ["1- same (no newline at end of file)", "1+ same"]
    assert counts == "+1 −1"


def kit(page, tmp_path):
    source = tmp_path / "layers.src.html"
    source.write_text(page)
    out = tmp_path / "layers.html"
    done = subprocess.run(
        ["node", str(KIT), str(source), "-o", str(out), "--no-check"],
        capture_output=True,
        text=True,
    )
    assert done.returncode == 0, done.stdout + done.stderr
    return out.read_text()


ARCH = {
    "nodes": [
        {
            "id": "ve-ah",
            "label": "Route",
            "kind": "route",
            "group": "Web app",
            "change": "modified",
        },
        {"id": "coord", "label": "Coordinator", "kind": "service", "group": "API"},
        {
            "id": "store",
            "label": "Store",
            "kind": "datastore",
            "group": "API",
            "change": "added",
        },
        {"id": "old", "label": "Old job", "kind": "job", "change": "removed"},
    ],
    "edges": [
        {"from": "ve-ah", "to": "coord", "kind": "calls"},
        {"from": "coord", "to": "store", "kind": "writes"},
        {
            "from": "ve-ah",
            "to": "store",
            "kind": "reads",
            "label": "reads session rows",
        },
        {
            "from": "ve-ah",
            "to": "store",
            "kind": "writes",
            "label": "writes session rows",
        },
    ],
}


def test_architecture_is_mermaid_with_generated_ids(pr, tmp_path):
    path, base, head = pr
    page = render(path, manifest(base, head, architecture=ARCH), tmp_path)
    source = html.unescape(
        re.search(r'<pre class="mermaid"[^>]*>(.*?)</pre>', page, re.S).group(1)
    )
    assert source.splitlines() == [
        "flowchart TD",
        '  subgraph g1["Web app"]',
        '    p1["Route<br/>route #183; changed"]',
        "  end",
        '  subgraph g2["API"]',
        '    p2["Coordinator<br/>service"]',
        '    p3[("Store<br/>datastore #183; new")]',
        "  end",
        '  p4["Old job<br/>job #183; removed"]',
        '  p1 -->|"calls"| p2',
        '  p2 -->|"writes"| p3',
        '  p1 -->|"reads session rows"| p3',
        '  p1 -->|"writes session rows"| p3',
        "  classDef changed stroke-width:2.5px",
        "  classDef removed stroke-dasharray:5 4",
        "  class p1,p3 changed",
        "  class p4 removed",
    ]


@pytest.mark.skipif(not shutil.which("node"), reason="node is not installed")
def test_kit_draws_the_architecture_and_keeps_labels_literal(pr, tmp_path):
    path, base, head = pr
    arch = json.loads(json.dumps(ARCH))
    arch["nodes"][1]["label"] = 'A "b"] --> <i>x</i> & #quot; `y` %% z'
    page = kit(
        render(path, manifest(base, head, architecture=arch), tmp_path), tmp_path
    )
    svg = re.search(r'<div class="ve-mermaid".*?</div>', page, re.S).group(0)
    # Pele wraps a long label over several lines; join them back
    labels = [
        html.unescape(
            " ".join(re.findall(r">([^<>]*)</tspan>", t)) or re.sub(r"<[^>]+>", "", t)
        )
        for t in re.findall(r"<text\b[^>]*>(.*?)</text>", svg, re.S)
    ]
    assert any(t.startswith('A "b"] --> <i>x</i> & #quot; `y` %% z') for t in labels)
    assert "font-style" not in svg
    for text in ("Web app", "API", "reads session rows", "writes session rows"):
        assert text in labels


def test_layer_summaries_keep_their_bullets(pr, tmp_path):
    path, base, head = pr
    data = manifest(base, head)
    data["primaryLayers"][0]["summary"] = (
        "Why it changes.\n\n- Read the input.\n- Save the `<result>`."
    )
    page = render(path, data, tmp_path)
    assert (
        "<p>Why it changes.</p><ul><li>Read the input.</li><li>Save the <code>&lt;result&gt;</code>.</li></ul>"
        in page
    )


def mermaid_source(page):
    pre = re.search(r'<pre class="mermaid"[^>]*>(.*?)</pre>', page, re.S).group(1)
    return html.unescape(pre).splitlines()


def test_groups_that_point_back_name_their_group_on_each_part(pr, tmp_path):
    path, base, head = pr
    arch = {
        "nodes": [
            {"id": "page", "label": "Page", "kind": "ui", "group": "Web app"},
            {"id": "api", "label": "Route", "kind": "route", "group": "API"},
            {"id": "view", "label": "View", "kind": "ui", "group": "Web app"},
        ],
        "edges": [
            {"from": "page", "to": "api", "kind": "calls"},
            {"from": "api", "to": "view", "kind": "returns"},
        ],
    }
    source = mermaid_source(
        render(path, manifest(base, head, architecture=arch), tmp_path)
    )
    assert not any("subgraph" in x for x in source)
    assert '  p1["Page<br/>ui #183; Web app"]' in source


@pytest.mark.skipif(not shutil.which("node"), reason="node is not installed")
def test_entity_spellings_stay_literal(pr, tmp_path):
    path, base, head = pr
    arch = {
        "nodes": [{"id": "a", "label": "Read &amp; save", "kind": "job"}],
        "edges": [],
    }
    page = kit(
        render(path, manifest(base, head, architecture=arch), tmp_path), tmp_path
    )
    assert ">Read &amp;amp; save<" in page


def test_files_follow_the_manifest_order(pr, tmp_path):
    path, base, head = pr
    data = manifest(base, head)
    data["primaryLayers"] = [
        {
            "id": "all",
            "name": "All",
            "summary": "Everything.",
            "segments": [
                {"path": p} for p in ("my notes.md", "latin.txt", "app.py", "gone.py")
            ],
        }
    ]
    body = section(render(path, data, tmp_path), "all")[3]
    files = [
        html.unescape(f)
        for f in re.findall(r'<span class="d-file"><b>([^<]*)</b></span>', body)
    ]
    assert files == ["my notes.md", "latin.txt", "app.py", "gone.py"]


def test_loops_go_inside_the_part(pr, tmp_path):
    path, base, head = pr
    arch = {
        "nodes": [{"id": "w", "label": "Worker", "kind": "job"}],
        "edges": [
            {"from": "w", "to": "w", "kind": "calls", "label": f"step {n}"}
            for n in range(7)
        ],
    }
    source = mermaid_source(
        render(path, manifest(base, head, architecture=arch), tmp_path)
    )
    assert not any("-->" in x for x in source)
    assert (
        '  p1["Worker<br/>job<br/>#8635; step 0, step 1, step 2, step 3, step 4, step 5, step 6"]'
        in source
    )


def small_repo(tmp_path, name, before, after):
    """A repository with one base and one head commit; before and after map paths to bytes."""
    path = tmp_path / name
    path.mkdir()
    git(path, "init", "-q")
    git(path, "config", "user.email", "test@example.com")
    git(path, "config", "user.name", "Test")
    git(path, "config", "core.autocrlf", "false")
    for p, b in before.items():
        (path / p).parent.mkdir(parents=True, exist_ok=True)
        (path / p).write_bytes(b)
    git(path, "add", "-A")
    git(path, "commit", "-qm", "base")
    base = git(path, "rev-parse", "HEAD")
    for p in before:
        (path / p).unlink()
    for p, b in after.items():
        (path / p).parent.mkdir(parents=True, exist_ok=True)
        (path / p).write_bytes(b)
    git(path, "add", "-A")
    git(path, "commit", "-qm", "head")
    return path, base, git(path, "rev-parse", "HEAD")


def one_layer(base, head, paths):
    data = manifest(base, head)
    data["primaryLayers"] = [
        {
            "id": "all",
            "name": "All",
            "summary": "All.",
            "segments": [{"path": p} for p in paths],
        }
    ]
    return data


def test_a_pure_rename_shows_both_paths(home, tmp_path):
    path, base, head = small_repo(
        tmp_path, "mv", {"old.sh": b"echo hi\n"}, {"new.sh": b"echo hi\n"}
    )
    _, _, links, body = section(
        render(path, one_layer(base, head, ["new.sh"]), tmp_path), "all"
    )
    assert '<span class="d-file">old.sh → new.sh</span>' in body
    assert links == [
        f"https://github.com/o/r/blob/{base}/old.sh",
        f"https://github.com/o/r/blob/{head}/new.sh",
    ]


def test_line_ending_changes_are_visible(home, tmp_path):
    path, base, head = small_repo(
        tmp_path, "crlf", {"a.txt": b"same\r\n"}, {"a.txt": b"same\n"}
    )
    rows = section(render(path, one_layer(base, head, ["a.txt"]), tmp_path), "all")[0]
    assert rows == ["1- same (ends with CRLF)", "1+ same"]


def test_a_mode_change_is_shown(home, tmp_path):
    path, base, _ = small_repo(tmp_path, "mode", {"run.sh": b"echo\n"}, {})
    git(path, "reset", "-q", "--hard", base)
    (path / "run.sh").chmod(0o755)
    git(path, "commit", "-qam", "chmod")
    head = git(path, "rev-parse", "HEAD")
    body = section(render(path, one_layer(base, head, ["run.sh"]), tmp_path), "all")[3]
    assert '<div class="d-note">old mode 100644<br>new mode 100755</div>' in body


def test_a_bare_carriage_return_at_the_end_is_shown(home, tmp_path):
    path, base, head = small_repo(tmp_path, "cr", {"a.txt": b"x\r"}, {"a.txt": b"x"})
    rows = section(render(path, one_layer(base, head, ["a.txt"]), tmp_path), "all")[0]
    assert rows == [
        "1- x (ends with a bare carriage return, no newline at end of file)",
        "1+ x (no newline at end of file)",
    ]


def test_old_side_refs_say_so(pr, tmp_path):
    path, base, head = pr
    ref = {"path": "app.py", "line": 5}
    change = {"impact": "minor", "title": "T", "summary": "S", "whyItMatters": "W"}
    change["refs"] = [dict(ref, side="old"), dict(ref, side="new")]
    data = manifest(base, head, prUrl="https://gitlab.example/o/r/merge_requests/1")
    data["internalChanges"] = [change]
    page = render(path, data, tmp_path)
    assert (
        '<span><code title="app.py">app.py:5</code> (before)</span>'
        ' <span><code title="app.py">app.py:5</code></span>'
    ) in page


def test_a_mode_change_shows_beside_text_edits(home, tmp_path):
    path, base, _ = small_repo(tmp_path, "mode2", {"run.sh": b"echo\n"}, {})
    git(path, "reset", "-q", "--hard", base)
    (path / "run.sh").write_bytes(b"echo hi\n")
    (path / "run.sh").chmod(0o755)
    git(path, "commit", "-qam", "edit and chmod")
    head = git(path, "rev-parse", "HEAD")
    rows, _, _, body = section(
        render(path, one_layer(base, head, ["run.sh"]), tmp_path), "all"
    )
    assert '<div class="d-note">old mode 100644<br>new mode 100755</div>' in body
    assert rows == ["1- echo", "1+ echo hi"]


def test_a_carriage_return_differs_from_a_typed_backslash_r(home, tmp_path):
    path, base, head = small_repo(
        tmp_path, "cr2", {"a.txt": b"x\r"}, {"a.txt": b"x\\r"}
    )
    rows = section(render(path, one_layer(base, head, ["a.txt"]), tmp_path), "all")[0]
    assert rows[0] != rows[1].replace("+", "-", 1)
    assert rows[1] == "1+ x\\r (no newline at end of file)"


def test_carriage_returns_inside_a_line_stay_on_it(home, tmp_path):
    path, base, head = small_repo(
        tmp_path, "cr3", {"a.txt": b"x\r\r"}, {"a.txt": b"x\r"}
    )
    rows, _, _, body = section(
        render(path, one_layer(base, head, ["a.txt"]), tmp_path), "all"
    )
    assert "\r" not in body
    assert rows == [
        "1- x\u240d (ends with a bare carriage return, no newline at end of file)",
        "1+ x (ends with a bare carriage return, no newline at end of file)",
    ]


def test_manifest_text_with_raw_bytes_still_renders(pr, tmp_path):
    path, base, head = pr
    name = b"caf\xe9.txt".decode("utf-8", "surrogateescape")
    data = manifest(
        base, head, overview=f"Adds {name}.\n\n**Odd:** {chr(0xD800)} {name} too."
    )
    data["architecture"] = {
        "nodes": [{"id": "a", "label": name, "kind": "file"}],
        "edges": [],
    }
    page = render(path, data, tmp_path)
    assert "Adds caf\\xe9.txt." in page and "\\ud800 caf\\xe9.txt too" in page
    assert "caf#92;xe9.txt" in page


def test_long_diff_lines_and_where_paths_preserve_markup_contract(home, tmp_path):
    long_path = (
        "api/internal/handler/rest/v2/sessions/expired_card_authorization_errors.go"
    )
    old_line = "const oldValue = " + ("x" * 160)
    new_first = "const newFirst = " + ("y" * 160)
    new_second = "const newSecond = 42"
    path, base, head = small_repo(
        tmp_path,
        "wrap",
        {long_path: f"{old_line}\n".encode("utf-8")},
        {long_path: f"{new_first}\n\n{new_second}\n".encode("utf-8")},
    )
    data = one_layer(base, head, [long_path])
    data["productChanges"] = [
        {
            "impact": "minor",
            "title": "Return structured message",
            "surface": "Session start",
            "before": "Generic error",
            "after": "Specific error",
            "refs": [{"path": long_path, "line": 1}],
        }
    ]
    data["internalChanges"] = [
        {
            "impact": "minor",
            "category": "logging",
            "title": "Include order id",
            "summary": "Emit structured log context.",
            "whyItMatters": "Helps trace failed captures.",
            "refs": [{"path": long_path, "line": 1}],
        }
    ]
    page = render(path, data, tmp_path)
    rows, _, _, body = section(page, "all")
    assert rows == [f"1- {old_line}", f"1+ {new_first}", "2+ ", f"3+ {new_second}"]
    assert '<div class="diff" style="--d-nw:5ch">' in body
    assert (
        '<div class="d-old"><span class="d-n">1</span><span class="d-m">- </span>'
        in body
    )
    assert (
        '<div class="d-new"><span class="d-n">2</span><span class="d-m">+ </span></div>'
        in body
    )
    assert "user-select: none" not in page
    assert (
        f'<code title="{long_path}">sessions/{long_path.rpartition("/")[2]}:1</code>'
        in page
    )
    if shutil.which("node"):
        built = kit(page, tmp_path)
        chat_main_rules = re.findall(
            r':root\[data-surface="chat"\]\s+main\s*\{([^}]*)\}', built
        )
        assert len(chat_main_rules) >= 2

        def decls(body: str) -> dict[str, str]:
            return {
                k.strip(): v.strip()
                for part in body.split(";")
                if ":" in part
                for k, v in [part.split(":", 1)]
            }

        assert decls(chat_main_rules[0]).get("padding") == "0"
        override = decls(chat_main_rules[-1])
        assert override.get("max-width") == "64rem"
        assert override.get("padding") not in (None, "", "0")
