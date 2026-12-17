import re
import shutil
import subprocess
from pathlib import Path

import pytest

ROOT = Path(__file__).resolve().parents[1]
SCRIPT = ROOT / "skills" / "mermaid-png" / "scripts" / "mermaid-png.mjs"


def write_fake_pele(
    tmp_path: Path, width: int = 500, height: int = 120, diag_type: str = "flowchart"
) -> Path:
    pele = tmp_path / "fake-pele.mjs"
    pele.write_text(
        "export class PeleError extends Error {}\n"
        "export function render(source) {\n"
        f'  const svg = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 {width} {height}" '
        f'width="{width}" height="{height}" style="--_bg:var(--pele-bg,#fff)">'
        '<rect x="10" y="10" width="80" height="40" fill="var(--pele-surface)"/></svg>`;\n'
        f'  return {{ type: "{diag_type}", svg }};\n'
        "}\n"
    )
    return pele


def run_renderer(
    tmp_path: Path,
    mmd_text: str,
    out_name: str = "out.svg",
    width: int = 500,
    height: int = 120,
    diag_type: str = "flowchart",
) -> tuple[subprocess.CompletedProcess[str], str]:
    pele = write_fake_pele(tmp_path, width=width, height=height, diag_type=diag_type)
    mmd = tmp_path / "diagram.mmd"
    out = tmp_path / out_name
    mmd.write_text(mmd_text)
    proc = subprocess.run(
        ["node", str(SCRIPT), str(pele), str(mmd), str(out)],
        capture_output=True,
        text=True,
    )
    content = out.read_text() if out.exists() else ""
    return proc, content


@pytest.mark.skipif(shutil.which("node") is None, reason="node is not installed")
def test_diagram_without_legend_stays_unchanged(tmp_path: Path):
    proc, svg = run_renderer(tmp_path, "flowchart LR\n  A --> B\n")
    assert proc.returncode == 0, proc.stderr
    assert proc.stderr == ""
    assert "pele-legend" not in svg
    assert 'viewBox="0 0 500 120"' in svg
    assert 'width="500" height="120"' in svg


@pytest.mark.skipif(shutil.which("node") is None, reason="node is not installed")
def test_legend_resolves_classdef_styles_and_expands_svg(tmp_path: Path):
    mmd = (
        "%% legend: custom=Our Service, legacy=Old Path, point=Alert\n"
        "flowchart LR\n"
        "  classDef custom,other fill:#eaf1fb,stroke:#8fb0dc,color:#1f4e8c\n"
        "  classDef legacy fill:#f3f4f5,stroke:#b8bcc1,stroke-dasharray:4 3\n"
        "  classDef point color:#b4473f\n"
        "  A:::custom --> B:::legacy\n"
    )
    proc, svg = run_renderer(tmp_path, mmd)
    assert proc.returncode == 0, proc.stderr
    assert proc.stderr == ""
    assert 'class="pele-legend"' in svg
    assert 'fill="#eaf1fb" stroke="#8fb0dc"' in svg
    assert (
        'fill="#f3f4f5" stroke="#b8bcc1" stroke-width="1.5" stroke-dasharray="4 3"'
        in svg
    )
    assert 'fill="#b4473f" stroke="#b4473f"' in svg
    assert ">Our Service</text>" in svg
    assert ">Old Path</text>" in svg
    assert ">Alert</text>" in svg
    assert "var(" not in svg
    assert "color-mix(" not in svg

    vb = re.search(r'viewBox="([^"]+)"', svg)
    assert vb is not None
    vx, vy, vw, vh = [float(x) for x in vb.group(1).split()]
    assert (vx, vy, vw) == (0.0, 0.0, 500.0)
    assert vh > 120.0
    assert f'height="{int(vh)}"' in svg


@pytest.mark.skipif(shutil.which("node") is None, reason="node is not installed")
def test_legend_supports_builtin_palette_and_rgb_commas(tmp_path: Path):
    mmd = (
        "%% legend: external=Vendor API, rgb(234, 241, 251)=Our API, rgba(46, 125, 79, 0.9)=Done\n"
        "sequenceDiagram\n"
        "  A->>B: ping\n"
    )
    proc, svg = run_renderer(tmp_path, mmd)
    assert proc.returncode == 0, proc.stderr
    assert proc.stderr == ""
    assert 'fill="#f3eefb" stroke="#b9a3dc"' in svg
    assert 'fill="rgb(234, 241, 251)" stroke="#' in svg
    assert 'fill="rgba(46, 125, 79, 0.9)" stroke="#' in svg
    assert ">Vendor API</text>" in svg
    assert ">Our API</text>" in svg
    assert ">Done</text>" in svg
    assert "var(" not in svg
    assert "color-mix(" not in svg


@pytest.mark.skipif(shutil.which("node") is None, reason="node is not installed")
def test_legend_wraps_rows_and_widens_very_narrow_diagrams(tmp_path: Path):
    mmd = (
        "%% legend: start=Very Long Domain Legend Label, bad=Failure Path\n"
        "flowchart TD\n"
        "  A --> B\n"
    )
    proc, svg = run_renderer(tmp_path, mmd, width=140, height=180)
    assert proc.returncode == 0, proc.stderr
    assert proc.stderr == ""

    vb = re.search(r'viewBox="([^"]+)"', svg)
    assert vb is not None
    vx, vy, vw, vh = [float(x) for x in vb.group(1).split()]
    assert vw > 140.0
    assert vx < 0.0
    assert vh > 180.0
    rect_ys = sorted(
        {
            float(y)
            for y in re.findall(r'<g class="pele-legend"[\s\S]*?<\/g>', svg)
            for y in re.findall(r'<rect[^>]*\by="([\d.]+)"', y)
        }
    )
    assert len(rect_ys) == 2


@pytest.mark.skipif(shutil.which("node") is None, reason="node is not installed")
def test_legend_html_keeps_theme_variables_and_escapes_xml(tmp_path: Path):
    mmd = (
        "---\n"
        "title: Ignore %% legend: bogus=Ignored\n"
        "---\n"
        '%% legend: start=Auth & "SSO"\n'
        "%% legend: bad=<5xx Error>\n"
        "flowchart LR\n"
        "  A --> B\n"
    )
    proc, html = run_renderer(tmp_path, mmd, out_name="out.html")
    assert proc.returncode == 0, proc.stderr
    assert proc.stderr == ""
    assert 'class="pele-legend"' in html
    assert 'font-family="var(--pele-font)"' in html
    assert 'fill="var(--pele-muted)"' in html
    assert "Auth &amp; &quot;SSO&quot;" in html
    assert "&lt;5xx Error&gt;" in html
    assert "Ignored" not in html


@pytest.mark.skipif(shutil.which("node") is None, reason="node is not installed")
@pytest.mark.parametrize(
    ("directive", "expected_err"),
    [
        ("%% legend:   ", "empty legend directive"),
        ("%% legend: missing_equals", "invalid legend entry"),
        ("%% legend: =MissingKey", "invalid legend entry"),
        ("%% legend: start=", "invalid legend entry"),
        ("%% legend: extrnal=Typo", 'unknown legend key "extrnal"'),
        ("%% legend: constructor=ProtoKey", 'unknown legend key "constructor"'),
        ("%% legend: rgba(255,0,0,)=BadAlpha", 'unknown legend key "rgba(255,0,0,)"'),
    ],
)
def test_legend_rejects_invalid_directives(
    tmp_path: Path, directive: str, expected_err: str
):
    proc, _ = run_renderer(tmp_path, f"{directive}\nflowchart LR\n  A --> B\n")
    assert proc.returncode == 1
    assert expected_err in proc.stderr


@pytest.mark.skipif(shutil.which("node") is None, reason="node is not installed")
def test_legend_preserves_dollar_patterns_in_labels(tmp_path: Path):
    mmd = "%% legend: start=US $& UK, bad=$$ Cost $'\nflowchart LR\n  A --> B\n"
    proc, svg = run_renderer(tmp_path, mmd)
    assert proc.returncode == 0, proc.stderr
    assert proc.stderr == ""
    assert svg.count("</svg>") == 1
    assert ">US $&amp; UK</text>" in svg
    assert ">$$ Cost $'</text>" in svg


@pytest.mark.skipif(shutil.which("node") is None, reason="node is not installed")
def test_legend_ignores_quoted_multiline_directives_and_reads_semicolon_classdef(
    tmp_path: Path,
):
    mmd = (
        "flowchart LR\n"
        '  A["Line 1\n'
        "%% legend: not-a-directive\n"
        "classDef bad fill:#000000\n"
        'Line 4"]:::bad--"Edge 1\n'
        "%% legend: also-not-a-directive\n"
        'Edge 3"-->B["C:\\"]:::custom; classDef bad fill:#123456\n'
        "  B --> C; classDef custom fill:#abcdef,stroke:#334455\n"
        "%% legend: bad=Failure, custom=Custom\n"
    )
    proc, svg = run_renderer(tmp_path, mmd)
    assert proc.returncode == 0, proc.stderr
    assert proc.stderr == ""
    assert 'fill="#123456"' in svg
    assert 'fill="#000000"' not in svg
    assert 'fill="#abcdef" stroke="#334455"' in svg
    assert ">Failure</text>" in svg
    assert ">Custom</text>" in svg


@pytest.mark.skipif(shutil.which("node") is None, reason="node is not installed")
def test_legend_widens_narrow_diagram_for_wide_cjk_glyphs(tmp_path: Path):
    mmd = (
        "%% legend: bad=商品の仕入れ在庫管理システム, start=他\n"
        "flowchart TD\n"
        "  A --> B\n"
    )
    proc, svg = run_renderer(tmp_path, mmd, width=80, height=160)
    assert proc.returncode == 0, proc.stderr
    assert proc.stderr == ""
    vb = re.search(r'viewBox="([^"]+)"', svg)
    assert vb is not None
    vx, _, vw, _ = [float(x) for x in vb.group(1).split()]
    # 14 fullwidth glyphs at 13px need ~182px text + 21px swatch/gap + 32px padding (>= 235px).
    assert vw >= 235.0
    assert vx < 0.0


@pytest.mark.skipif(shutil.which("node") is None, reason="node is not installed")
def test_legend_survives_literal_quotes_in_sequence_and_state_lines(tmp_path: Path):
    seq = (
        "sequenceDiagram\n"
        '  Alice->>Bob: Send the " character\n'
        "  %% legend: start=Visible\n"
        '  Bob-->>Alice: Received the " character\n'
    )
    proc, svg = run_renderer(tmp_path, seq, diag_type="sequence")
    assert proc.returncode == 0, proc.stderr
    assert 'class="pele-legend"' in svg
    assert ">Visible</text>" in svg

    state = (
        "stateDiagram-v2\n"
        '  state "Line 1\n'
        "%% legend: not-a-directive\n"
        'Line 3" as s1\n'
        '  s1 --> s2 : "Send character\n'
        "  %% legend: start=State Visible\n"
        '  s2 --> s3 : "Received character\n'
    )
    proc2, svg2 = run_renderer(tmp_path, state, out_name="state.svg", diag_type="state")
    assert proc2.returncode == 0, proc2.stderr
    assert 'class="pele-legend"' in svg2
    assert ">State Visible</text>" in svg2


@pytest.mark.skipif(shutil.which("node") is None, reason="node is not installed")
def test_legend_widens_narrow_diagram_for_uppercase_cyrillic(tmp_path: Path):
    mmd = (
        "%% legend: bad=УПРАВЛЕНИЕ ЗАЩИЩЁННЫМИ ХРАНИЛИЩАМИ И ШИФРОВАНИЕМ, start=他\n"
        "flowchart TD\n"
        "  A --> B\n"
    )
    proc, svg = run_renderer(tmp_path, mmd, width=80, height=160)
    assert proc.returncode == 0, proc.stderr
    assert proc.stderr == ""
    vb = re.search(r'viewBox="([^"]+)"', svg)
    assert vb is not None
    vx, _, vw, _ = [float(x) for x in vb.group(1).split()]
    # 44 uppercase Cyrillic letters + 4 spaces at 13px need ~500+ px plus swatch and padding.
    assert vw >= 550.0
    assert vx < 0.0
