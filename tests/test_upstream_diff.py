import importlib.util
import json
import os
import shutil
import sys
from pathlib import Path

import pytest
import yaml
from conftest import ROOT


def _child_python_env() -> dict[str, str]:
    env = os.environ.copy()
    yaml_parent = str(Path(yaml.__file__).resolve().parents[1])
    existing = env.get("PYTHONPATH")
    env["PYTHONPATH"] = (
        f"{yaml_parent}{os.pathsep}{existing}" if existing else yaml_parent
    )
    return env


def _load_upstream_diff():
    path = ROOT / "scripts" / "upstream-diff.py"
    spec = importlib.util.spec_from_file_location("upstream_diff", path)
    assert spec is not None and spec.loader is not None
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


MOD = _load_upstream_diff()


def test_frontmatter_ignores_disable_model_invocation_only() -> None:
    upstream = (
        "---\n"
        "name: how\n"
        'description: "Use for how questions."\n'
        "disable-model-invocation: true\n"
        "---\n"
    )
    local_removed = '---\nname: how\ndescription: "Use for how questions."\n---\n'
    local_false = (
        "---\n"
        "name: how\n"
        'description: "Use for how questions."\n'
        "disable-model-invocation: false\n"
        "---\n"
    )
    assert MOD.frontmatter_without_invocation(
        upstream
    ) == MOD.frontmatter_without_invocation(local_removed)
    assert MOD.frontmatter_without_invocation(
        upstream
    ) == MOD.frontmatter_without_invocation(local_false)


def test_frontmatter_handles_indented_root_and_multiline_quoted_values() -> None:
    indented_true = (
        "---\n"
        "  name: how\n"
        '  description: "Use for how."\n'
        "  disable-model-invocation: true\n"
        "---\n"
    )
    indented_false = indented_true.replace("true", "false")
    assert MOD.frontmatter_without_invocation(
        indented_true
    ) == MOD.frontmatter_without_invocation(indented_false)

    quoted_first = (
        '---\nname: how\ndescription: "line 1\ndisable-model-invocation: first"\n---\n'
    )
    quoted_second = quoted_first.replace("first", "second")
    assert MOD.frontmatter_without_invocation(
        quoted_first
    ) != MOD.frontmatter_without_invocation(quoted_second)


def test_frontmatter_keep_chomping_and_validation_errors() -> None:
    base_one = "---\nname: how\ndescription: |+\n  hello\n---\n"
    base_two = "---\nname: how\ndescription: |+\n  hello\n\n---\n"
    base_two_flag = "---\nname: how\ndescription: |+\n  hello\n\ndisable-model-invocation: true\n---\n"
    assert MOD.frontmatter_without_invocation(
        base_one
    ) != MOD.frontmatter_without_invocation(base_two)
    assert MOD.frontmatter_without_invocation(
        base_one
    ) != MOD.frontmatter_without_invocation(base_two_flag)
    assert MOD.frontmatter_without_invocation(
        base_two
    ) == MOD.frontmatter_without_invocation(base_two_flag)
    assert MOD.frontmatter_without_invocation(
        f"{base_one}\nBody\n\n---\n"
    ) == MOD.frontmatter_without_invocation(base_one)

    renamed = base_one.replace("name: how", "name: why")
    extra_key = base_one.replace("\n---", "\nargument-hint: foo\n---")
    assert MOD.frontmatter_without_invocation(
        base_one
    ) != MOD.frontmatter_without_invocation(renamed)
    assert MOD.frontmatter_without_invocation(
        base_one
    ) != MOD.frontmatter_without_invocation(extra_key)

    assert MOD.frontmatter_without_invocation("# No frontmatter\n") == ("absent", "")
    assert MOD.frontmatter_without_invocation("---\n---\n") == ("empty", "")
    assert MOD.frontmatter_without_invocation(
        "---\ndisable-model-invocation: true\n---\n"
    ) == ("empty", "")

    with pytest.raises(ValueError, match="unterminated"):
        MOD.frontmatter_without_invocation("---\nname: how\n")
    with pytest.raises(ValueError, match="boolean"):
        MOD.frontmatter_without_invocation(
            '---\nname: how\ndisable-model-invocation: "true"\n---\n'
        )
    with pytest.raises(ValueError, match="boolean"):
        MOD.frontmatter_without_invocation(
            "---\nname: how\ndisable-model-invocation: yes\n---\n"
        )
    with pytest.raises(ValueError, match="duplicate"):
        MOD.frontmatter_without_invocation("---\nname: how\nname: why\n---\n")


def test_invocation_validation_for_yaml_merge_keys() -> None:
    fm_merged_quoted = (
        '---\ndefaults: &d\n  disable-model-invocation: "false"\n'
        "name: how\n<<: *d\n---\n"
    )
    with pytest.raises(ValueError, match="boolean"):
        MOD.frontmatter_without_invocation(fm_merged_quoted)

    fm_merged_valid_a = (
        "---\ndefaults: &d\n  disable-model-invocation: true\nname: how\n<<: *d\n---\n"
    )
    fm_merged_valid_b = (
        "---\ndefaults: &d\n  disable-model-invocation: false\nname: how\n<<: *d\n---\n"
    )
    fm_merged_overridden = (
        '---\ndefaults: &d\n  disable-model-invocation: "false"\n'
        "name: how\ndisable-model-invocation: true\n<<: *d\n---\n"
    )
    assert MOD.frontmatter_without_invocation(
        fm_merged_valid_a
    ) != MOD.frontmatter_without_invocation(fm_merged_valid_b)
    # Replacing defaults's flag changes defaults itself, while toggling the explicit override does not.
    assert MOD.frontmatter_without_invocation(
        fm_merged_overridden
    ) == MOD.frontmatter_without_invocation(
        fm_merged_overridden.replace(
            "disable-model-invocation: true", "disable-model-invocation: false"
        )
    )

    policy_merged_quoted = (
        'defaults: &d\n  allow_implicit_invocation: "false"\npolicy:\n  <<: *d\n'
    )
    with pytest.raises(ValueError, match="boolean"):
        MOD.openai_yaml_without_invocation(policy_merged_quoted)

    policy_merged_valid = "defaults: &d\n  allow_implicit_invocation: true\n  other: 1\npolicy:\n  <<: *d\n"
    policy_merged_toggled = (
        "defaults: &d\n  allow_implicit_invocation: true\n  other: 1\n"
        "policy:\n  <<: *d\n  allow_implicit_invocation: false\n"
    )
    assert MOD.openai_yaml_without_invocation(
        policy_merged_valid
    ) == MOD.openai_yaml_without_invocation(policy_merged_toggled)

    # Sequence merge precedence: earlier target wins over later target.
    seq_merge_true = (
        "a: &a {allow_implicit_invocation: true}\n"
        'b: &b {allow_implicit_invocation: "false"}\n'
        "policy:\n  <<: [*a, *b]\n"
    )
    assert MOD.openai_yaml_without_invocation(seq_merge_true)
    seq_merge_quoted_first = (
        'a: &a {allow_implicit_invocation: "false"}\n'
        "b: &b {allow_implicit_invocation: true}\n"
        "policy:\n  <<: [*a, *b]\n"
    )
    with pytest.raises(ValueError, match="boolean"):
        MOD.openai_yaml_without_invocation(seq_merge_quoted_first)

    # Overridden inherited merge entries still validate invalid merges and cycles.
    with pytest.raises(ValueError, match="invalid YAML merge target"):
        MOD.openai_yaml_without_invocation(
            "<<: {policy: {<<: false}}\npolicy:\n  allow_implicit_invocation: false\n"
        )
    with pytest.raises(ValueError, match="invalid YAML merge target"):
        MOD.openai_yaml_without_invocation(
            "a: &a {x: 1}\nb: &b {x: {<<: false}}\nc:\n  <<: [*a, *b]\n"
        )
    with pytest.raises(ValueError, match="cyclic"):
        MOD.openai_yaml_without_invocation("c: &c\n  <<:\n    k: [*c]\n  k: 1\n")
    with pytest.raises(ValueError, match="invalid YAML timestamp"):
        MOD.openai_yaml_without_invocation("<<: {x: !!timestamp garbage}\nx: 1\n")


def test_semantic_scalar_canonicalization_tags_and_acyclic_alias_dag() -> None:
    absent = MOD.openai_yaml_without_invocation(None)
    assert MOD.openai_yaml_without_invocation(
        "policy:\n"
    ) == MOD.openai_yaml_without_invocation("policy: null\n")
    assert MOD.openai_yaml_without_invocation(
        "policy:\n"
    ) == MOD.openai_yaml_without_invocation("policy: ~\n")
    assert MOD.openai_yaml_without_invocation(
        "policy:\n"
    ) != MOD.openai_yaml_without_invocation('policy: ""\n')

    assert MOD.openai_yaml_without_invocation(
        "count: 1\n"
    ) == MOD.openai_yaml_without_invocation("count: 0x1\n")
    assert MOD.openai_yaml_without_invocation(
        "count: 1\n"
    ) != MOD.openai_yaml_without_invocation("count: true\n")
    assert MOD.openai_yaml_without_invocation(
        "count: 1\n"
    ) != MOD.openai_yaml_without_invocation('count: "1"\n')
    assert MOD.openai_yaml_without_invocation(
        "x: .nan\n"
    ) == MOD.openai_yaml_without_invocation("x: .nan\n")

    with pytest.raises(ValueError, match="duplicate"):
        MOD.openai_yaml_without_invocation("1: a\n0x1: b\n")

    # Tagged mappings like !!set are preserved intact and reject non-null members.
    with pytest.raises(ValueError, match="invalid YAML set member value"):
        MOD.openai_yaml_without_invocation(
            "policy: !!set {allow_implicit_invocation: false}\n"
        )
    assert (
        MOD.openai_yaml_without_invocation(
            "policy: !!set {allow_implicit_invocation: null}\n"
        )
        != absent
    )
    for bad_set in (
        "!!set {a: 1}\n",
        "!!set {<<: {a: 1}, b: null}\n",
        "{<<: !!set {a: 1}, b: 1}\n",
        "{<<: !!set {a: 1}, a: 2}\n",
    ):
        with pytest.raises(ValueError, match="invalid YAML set member value"):
            MOD.openai_yaml_without_invocation(bad_set)

    assert MOD.openai_yaml_without_invocation(
        "!!set {<<: {a: 1}, a: null}\n"
    ) == MOD.openai_yaml_without_invocation("!!set {a: null}\n")
    assert MOD.openai_yaml_without_invocation(
        "{<<: !!set {a: null}, b: 1}\n"
    ) == MOD.openai_yaml_without_invocation("{a: null, b: 1}\n")
    assert MOD.openai_yaml_without_invocation(
        "{<<: [!!set {a: null}, {b: 2}]}\n"
    ) == MOD.openai_yaml_without_invocation("{a: null, b: 2}\n")
    assert MOD.openai_yaml_without_invocation(
        "policy:\n  <<: !!set {extra: null}\n  allow_implicit_invocation: false\n"
    ) == MOD.openai_yaml_without_invocation("policy: {extra: null}\n")

    # Deep acyclic alias DAG (24 levels = 2^24 leaf paths) memoizes in O(V+E).
    def make_dag(leaf: str) -> str:
        lines = [f"a0: &a0 {leaf}"]
        for idx in range(1, 25):
            lines.append(f"a{idx}: &a{idx} [*a{idx - 1}, *a{idx - 1}]")
        lines.append("policy:")
        lines.append("  allow_implicit_invocation: false")
        return "\n".join(lines) + "\n"

    dag_a = make_dag("[1, 1]")
    dag_a_flipped = dag_a.replace("false", "true")
    dag_b = make_dag("[1, 2]")
    assert MOD.openai_yaml_without_invocation(
        dag_a
    ) == MOD.openai_yaml_without_invocation(dag_a_flipped)
    assert MOD.openai_yaml_without_invocation(
        dag_a
    ) != MOD.openai_yaml_without_invocation(dag_b)

    with pytest.raises(ValueError, match="cyclic"):
        MOD.openai_yaml_without_invocation("a: &a [*a]\n")
    with pytest.raises(ValueError, match="cyclic"):
        MOD.openai_yaml_without_invocation("a: &a\n  <<: *a\n")

    # Malformed explicit scalar tags and timestamps fail cleanly as ValueError.
    with pytest.raises(ValueError, match="invalid YAML bool scalar"):
        MOD.frontmatter_without_invocation("---\nname: !!bool maybe\n---\n")
    with pytest.raises(ValueError, match="invalid YAML int scalar"):
        MOD.openai_yaml_without_invocation("x: !!int ''\n")
    with pytest.raises(ValueError, match="invalid YAML timestamp"):
        MOD.frontmatter_without_invocation("---\ndate: !!timestamp garbage\n---\n")
    with pytest.raises(ValueError, match="invalid YAML timestamp"):
        MOD.openai_yaml_without_invocation("x: !!timestamp garbage\n")
    with pytest.raises(ValueError, match="invalid YAML null scalar"):
        MOD.openai_yaml_without_invocation("x: !!null bogus\n")

    for bad_yaml in (
        "x: !!map foo\n",
        "x: !!seq foo\n",
        "x: !!set foo\n",
        "x: !!omap foo\n",
        "x: !!pairs foo\n",
        "x: !!int [1]\n",
        "x: !!map [1]\n",
        "x: !!int {a: 1}\n",
        "x: !!seq {a: 1}\n",
        "x: !custom foo\n",
        "x: !custom [1]\n",
        "x: !custom {a: 1}\n",
        "x: !!omap [1]\n",
        "x: !!omap [{a: 1, b: 2}]\n",
        "x: !!omap [{a: 1}, {a: 2}]\n",
        'x: !!binary "YWJj$ZA=="\n',
        "x: !!int 1:60\n",
        "x: !!float inf\n",
        "!!merge bogus: {a: 1}\n",
        "policy: {!!value bogus: 1}\n",
    ):
        with pytest.raises(ValueError):
            MOD.openai_yaml_without_invocation(bad_yaml)

    # Valid explicit typed nodes still canonicalize accurately.
    assert MOD.openai_yaml_without_invocation(
        "x: !!omap [{a: 1}, {b: 2}]\n"
    ) != MOD.openai_yaml_without_invocation("x: !!pairs [{a: 1}, {b: 2}]\n")
    assert MOD.openai_yaml_without_invocation("x: !!pairs [{a: 1}, {a: 2}]\n")
    assert MOD.openai_yaml_without_invocation(
        "!!set {<<: {a: null}, b: null}\n"
    ) == MOD.openai_yaml_without_invocation("!!set {a: null, b: null}\n")
    assert MOD.openai_yaml_without_invocation(
        'x: !!binary "YWJj\\nZA=="\n'
    ) == MOD.openai_yaml_without_invocation('x: !!binary "YWJjZA=="\n')
    assert MOD.openai_yaml_without_invocation(
        "x: !!float 123\n"
    ) == MOD.openai_yaml_without_invocation("x: 123.0\n")
    assert MOD.openai_yaml_without_invocation(
        "x: !!float 123\n"
    ) != MOD.openai_yaml_without_invocation("x: 123\n")
    assert MOD.openai_yaml_without_invocation(
        "x: !!float 1e5\n"
    ) == MOD.openai_yaml_without_invocation("x: 100000.0\n")

    # Trailing newlines and invalid timestamp offsets fail validation instead of normalizing.
    for bad_typed in (
        'x: !!int "1\\n"\n',
        'x: !!float "1.0\\n"\n',
        'x: !!timestamp "2001-12-14\\n"\n',
        'x: !!timestamp "2001-12-14T00:00:00Z\\n"\n',
        "x: !!timestamp 2020-01-01T00:00:00+01:60\n",
        "x: !!timestamp 2020-01-01T00:00:00-00:99\n",
        "x: !!timestamp 2020-01-01T00:00:00+24:00\n",
    ):
        with pytest.raises(ValueError):
            MOD.openai_yaml_without_invocation(bad_typed)

    assert MOD.openai_yaml_without_invocation(
        "x: !!timestamp 2020-01-01T00:00:00+23:59\n"
    ) != MOD.openai_yaml_without_invocation("x: !!timestamp 2020-01-01T00:00:00Z\n")

    # Extreme offset-aware timestamps compare by exact UTC instant without astimezone overflow.
    assert MOD.openai_yaml_without_invocation(
        "t: 0001-01-01T00:00:00+01:00\n"
    ) == MOD.openai_yaml_without_invocation("t: 0001-01-01T01:00:00+02:00\n")
    assert MOD.openai_yaml_without_invocation(
        "t: 0001-01-01T00:00:00+01:00\n"
    ) != MOD.openai_yaml_without_invocation("t: 0001-01-01T00:00:00Z\n")
    assert MOD.openai_yaml_without_invocation(
        "t: 0001-01-01T00:00:00Z\n"
    ) != MOD.openai_yaml_without_invocation("t: 0001-01-01T00:00:00\n")
    assert MOD.openai_yaml_without_invocation(
        "t: 9999-12-31T23:59:59-02:00\n"
    ) == MOD.openai_yaml_without_invocation("t: 9999-12-31T21:59:59-04:00\n")

    # `=` mapping key (tag:yaml.org,2002:value) matches string "=" as key while failing in value position.
    assert MOD.openai_yaml_without_invocation(
        "policy: {=: 1}\n"
    ) == MOD.openai_yaml_without_invocation("policy: {'=': 1}\n")
    assert MOD.openai_yaml_without_invocation(
        "policy: {=: 1, allow_implicit_invocation: false}\n"
    ) == MOD.openai_yaml_without_invocation("policy: {'=': 1}\n")
    assert MOD.openai_yaml_without_invocation(
        "!!set {=: null}\n"
    ) == MOD.openai_yaml_without_invocation("!!set {'=': null}\n")
    with pytest.raises(ValueError, match="duplicate"):
        MOD.openai_yaml_without_invocation("policy: {=: 1, '=': 2}\n")
    with pytest.raises(ValueError, match="invalid YAML scalar"):
        MOD.openai_yaml_without_invocation("a: =\n")
    with pytest.raises(ValueError, match="invalid YAML scalar"):
        MOD.openai_yaml_without_invocation("policy: {&k =: 1}\nother: *k\n")


def test_openai_yaml_block_flow_anchors_and_empty_states() -> None:
    only_false = "policy:\n  allow_implicit_invocation: false\n"
    only_true = "policy:\n  allow_implicit_invocation: true\n"
    only_inline = "policy: { allow_implicit_invocation: false }\n"
    multiline_flow = "policy: {\n  allow_implicit_invocation: false\n}\n"
    trailing_comma_flow = "policy: {\n  allow_implicit_invocation: true,\n}\n"
    indented_next_line_flow = "policy:\n  {allow_implicit_invocation: false}\n"
    doc_marker = "---\n  policy:\n    allow_implicit_invocation: false\n"

    absent = MOD.openai_yaml_without_invocation(None)
    assert MOD.openai_yaml_without_invocation(only_false) == absent
    assert MOD.openai_yaml_without_invocation(only_true) == absent
    assert MOD.openai_yaml_without_invocation(only_inline) == absent
    assert MOD.openai_yaml_without_invocation(multiline_flow) == absent
    assert MOD.openai_yaml_without_invocation(trailing_comma_flow) == absent
    assert MOD.openai_yaml_without_invocation(indented_next_line_flow) == absent
    assert MOD.openai_yaml_without_invocation(doc_marker) == absent

    # Empty, bare, and empty-map policies must stay distinct from absent.
    assert MOD.openai_yaml_without_invocation("") != absent
    assert MOD.openai_yaml_without_invocation("# comment\n") != absent
    assert MOD.openai_yaml_without_invocation("policy:\n") != absent
    assert MOD.openai_yaml_without_invocation("policy: {}\n") != absent
    assert MOD.openai_yaml_without_invocation("policy:\n  {}\n") != absent

    # Flow siblings with apostrophes and YAML anchors preserve sibling edits accurately.
    flow_true = "policy: {allow_implicit_invocation: true, note: don't change}\n"
    flow_false = "policy: {allow_implicit_invocation: false, note: don't change}\n"
    flow_changed = "policy: {allow_implicit_invocation: false, note: don't edit}\n"
    assert MOD.openai_yaml_without_invocation(
        flow_true
    ) == MOD.openai_yaml_without_invocation(flow_false)
    assert MOD.openai_yaml_without_invocation(
        flow_true
    ) != MOD.openai_yaml_without_invocation(flow_changed)

    anchored_first = "policy: {note: &n 'x, allow_implicit_invocation: first, y', allow_implicit_invocation: true}\n"
    anchored_second = "policy: {note: &n 'x, allow_implicit_invocation: second, y', allow_implicit_invocation: false}\n"
    anchored_toggled = "policy: {note: &n 'x, allow_implicit_invocation: first, y', allow_implicit_invocation: false}\n"
    assert MOD.openai_yaml_without_invocation(
        anchored_first
    ) == MOD.openai_yaml_without_invocation(anchored_toggled)
    assert MOD.openai_yaml_without_invocation(
        anchored_first
    ) != MOD.openai_yaml_without_invocation(anchored_second)

    with pytest.raises(ValueError, match="boolean"):
        MOD.openai_yaml_without_invocation(
            'policy:\n  allow_implicit_invocation: "false"\n'
        )
    with pytest.raises(ValueError, match="duplicate"):
        MOD.openai_yaml_without_invocation("policy:\n  other: 1\n  other: 2\n")


def test_openai_yaml_preserves_keep_chomping_and_sibling_keys() -> None:
    prompt_no_nl = "interface:\n  default_prompt: |+\n    hello"
    prompt_one = "interface:\n  default_prompt: |+\n    hello\n"
    prompt_two = "interface:\n  default_prompt: |+\n    hello\n\n"
    prompt_two_with_policy = "interface:\n  default_prompt: |+\n    hello\n\npolicy:\n  allow_implicit_invocation: false\n"
    assert MOD.openai_yaml_without_invocation(
        prompt_no_nl
    ) != MOD.openai_yaml_without_invocation(prompt_one)
    assert MOD.openai_yaml_without_invocation(
        prompt_one
    ) != MOD.openai_yaml_without_invocation(prompt_two)
    assert MOD.openai_yaml_without_invocation(
        prompt_one
    ) != MOD.openai_yaml_without_invocation(prompt_two_with_policy)
    assert MOD.openai_yaml_without_invocation(
        prompt_two
    ) == MOD.openai_yaml_without_invocation(prompt_two_with_policy)

    # Keep-chomping sibling inside policy preserves trailing blank lines.
    folded_one = "policy:\n  notes: >+\n    hello\n  allow_implicit_invocation: false\n"
    folded_two = (
        "policy:\n  notes: >+\n    hello\n\n  allow_implicit_invocation: false\n"
    )
    assert MOD.openai_yaml_without_invocation(
        folded_one
    ) != MOD.openai_yaml_without_invocation(folded_two)

    # Removing policy between |+ scalar and metadata preserves |+ blank count accurately.
    mid_one = "interface:\n  default_prompt: |+\n    hello\nmetadata:\n  a: 1\n"
    mid_one_policy = "interface:\n  default_prompt: |+\n    hello\npolicy:\n  allow_implicit_invocation: false\n\nmetadata:\n  a: 1\n"
    mid_two = "interface:\n  default_prompt: |+\n    hello\n\nmetadata:\n  a: 1\n"
    assert MOD.openai_yaml_without_invocation(
        mid_one
    ) == MOD.openai_yaml_without_invocation(mid_one_policy)
    assert MOD.openai_yaml_without_invocation(
        mid_one_policy
    ) != MOD.openai_yaml_without_invocation(mid_two)

    # Multiline quoted sibling value inside policy catches edits.
    quoted_a = 'policy:\n  note: "line 1\nallow_implicit_invocation: first"\n  allow_implicit_invocation: true\n'
    quoted_b = 'policy:\n  note: "line 1\nallow_implicit_invocation: second"\n  allow_implicit_invocation: false\n'
    assert MOD.openai_yaml_without_invocation(
        quoted_a
    ) != MOD.openai_yaml_without_invocation(quoted_b)


def test_cli_check_covers_root_and_nested_wrappers(git_repo, tmp_path, run) -> None:
    (git_repo / "SKILL.md").write_text(
        '---\nname: root-skill\ndescription: "Root trigger."\ndisable-model-invocation: true\n---\n',
        encoding="utf-8",
    )
    (git_repo / "agents").mkdir()
    (git_repo / "agents" / "openai.yaml").write_text(
        'interface:\n  display_name: "Root"\npolicy:\n  allow_implicit_invocation: false\nnote: null\ncount: 1\n',
        encoding="utf-8",
    )
    nested_dir = git_repo / "nested" / "skills" / "how"
    nested_dir.mkdir(parents=True)
    (nested_dir / "SKILL.md").write_text(
        '---\nname: how\ndescription: "Nested trigger."\ndisable-model-invocation: true\n---\n',
        encoding="utf-8",
    )
    (git_repo / "plain").mkdir()
    (git_repo / "plain" / "SKILL.md").write_text(
        "# Plain upstream without frontmatter\n", encoding="utf-8"
    )
    run("git", "add", ".", cwd=git_repo)
    run("git", "commit", "-m", "seed upstream", cwd=git_repo)
    pin = run("git", "rev-parse", "HEAD", cwd=git_repo).stdout.strip()

    fake_root = tmp_path / "repo"
    (fake_root / "scripts").mkdir(parents=True)
    cli_path = fake_root / "scripts" / "upstream-diff.py"
    shutil.copy2(ROOT / "scripts" / "upstream-diff.py", cli_path)
    (fake_root / "skills" / "references").mkdir(parents=True)
    (fake_root / "skills" / "references" / "upstream-pins.json").write_text(
        json.dumps({"acme/repo": pin}), encoding="utf-8"
    )
    (fake_root / "skills" / "librarian").mkdir(parents=True)
    checkout_script = fake_root / "skills" / "librarian" / "checkout.sh"
    checkout_script.write_text(
        f"#!/bin/sh\nprintf '%s\\n' '{git_repo}'\n", encoding="utf-8"
    )
    checkout_script.chmod(0o755)

    # Wrapper 1: root SKILL.md + matching interface + overridden invocation policy.
    root_wrap = fake_root / "skills" / "root-wrap"
    (root_wrap / "agents").mkdir(parents=True)
    (root_wrap / "SKILL.md").write_text(
        '---\nname: root-skill\ndescription: "Root trigger."\n---\n\nUpstream: `acme/repo` · `SKILL.md`\n',
        encoding="utf-8",
    )
    (root_wrap / "agents" / "openai.yaml").write_text(
        'interface:\n  display_name: "Root"\npolicy:\n  allow_implicit_invocation: true\nnote: null\ncount: 1\n',
        encoding="utf-8",
    )

    # Wrapper 2: nested SKILL.md + policy-only agents/openai.yaml (upstream has no openai.yaml).
    nested_wrap = fake_root / "skills" / "how-wrap"
    (nested_wrap / "agents").mkdir(parents=True)
    (nested_wrap / "SKILL.md").write_text(
        '---\nname: how\ndescription: "Nested trigger."\n---\n\nUpstream: `acme/repo` · `nested/skills/how/SKILL.md`\n',
        encoding="utf-8",
    )
    (nested_wrap / "agents" / "openai.yaml").write_text(
        "policy:\n  allow_implicit_invocation: true\n",
        encoding="utf-8",
    )

    child_env = _child_python_env()

    # `--help` works in isolated Python without PyYAML, while `--check` reports the missing dependency.
    help_res = run(
        sys.executable,
        "-I",
        "-S",
        str(cli_path),
        "--help",
        cwd=fake_root,
        check=False,
    )
    assert help_res.returncode == 0
    assert "usage:" in help_res.stdout

    no_yaml_res = run(
        sys.executable,
        "-I",
        "-S",
        str(cli_path),
        "acme/repo",
        "--check",
        cwd=fake_root,
        check=False,
    )
    assert no_yaml_res.returncode == 1
    assert "Missing YAML parser" in no_yaml_res.stderr

    ok_res = run(
        sys.executable,
        str(cli_path),
        "acme/repo",
        "--check",
        cwd=fake_root,
        env=child_env,
        check=False,
    )
    assert ok_res.returncode == 0
    assert "OK: 2 wrappers resolve" in ok_res.stdout

    # Changing root interface must fail and report root agents/openai.yaml.
    (root_wrap / "agents" / "openai.yaml").write_text(
        'interface:\n  display_name: "Changed"\npolicy:\n  allow_implicit_invocation: true\nnote: null\ncount: 1\n',
        encoding="utf-8",
    )
    iface_fail = run(
        sys.executable,
        str(cli_path),
        "acme/repo",
        "--check",
        cwd=fake_root,
        env=child_env,
        check=False,
    )
    assert iface_fail.returncode == 1
    assert (
        "root-wrap: agents/openai.yaml differs from agents/openai.yaml"
        in iface_fail.stderr
    )
    (root_wrap / "agents" / "openai.yaml").write_text(
        'interface:\n  display_name: "Root"\npolicy:\n  allow_implicit_invocation: true\nnote: null\ncount: 1\n',
        encoding="utf-8",
    )

    # Invalid `!!null bogus` must fail instead of comparing equal to `null`.
    (root_wrap / "agents" / "openai.yaml").write_text(
        'interface:\n  display_name: "Root"\npolicy:\n  allow_implicit_invocation: true\nnote: !!null bogus\ncount: 1\n',
        encoding="utf-8",
    )
    null_fail = run(
        sys.executable,
        str(cli_path),
        "acme/repo",
        "--check",
        cwd=fake_root,
        env=child_env,
        check=False,
    )
    assert null_fail.returncode == 1
    assert "invalid YAML null scalar" in null_fail.stderr

    # Trailing newline on explicit int scalar and invalid timezone offset fail CLI `--check`.
    (root_wrap / "agents" / "openai.yaml").write_text(
        'interface:\n  display_name: "Root"\npolicy:\n  allow_implicit_invocation: true\nnote: null\ncount: !!int "1\\n"\n',
        encoding="utf-8",
    )
    nl_fail = run(
        sys.executable,
        str(cli_path),
        "acme/repo",
        "--check",
        cwd=fake_root,
        env=child_env,
        check=False,
    )
    assert nl_fail.returncode == 1
    assert "invalid YAML int scalar" in nl_fail.stderr

    (root_wrap / "agents" / "openai.yaml").write_text(
        'interface:\n  display_name: "Root"\npolicy:\n  allow_implicit_invocation: true\nnote: null\ncount: 1\nt: !!timestamp 2020-01-01T00:00:00+01:60\n',
        encoding="utf-8",
    )
    offset_fail = run(
        sys.executable,
        str(cli_path),
        "acme/repo",
        "--check",
        cwd=fake_root,
        env=child_env,
        check=False,
    )
    assert offset_fail.returncode == 1
    assert "invalid YAML timestamp offset" in offset_fail.stderr

    (root_wrap / "agents" / "openai.yaml").write_text(
        'interface:\n  display_name: "Root"\npolicy:\n  allow_implicit_invocation: true\nnote: null\ncount: 1\n',
        encoding="utf-8",
    )

    # Adding unexpected interface to nested wrapper must fail against nested path.
    (nested_wrap / "agents" / "openai.yaml").write_text(
        'interface:\n  display_name: "Extra"\npolicy:\n  allow_implicit_invocation: true\n',
        encoding="utf-8",
    )
    nested_fail = run(
        sys.executable,
        str(cli_path),
        "acme/repo",
        "--check",
        cwd=fake_root,
        env=child_env,
        check=False,
    )
    assert nested_fail.returncode == 1
    assert (
        "how-wrap: agents/openai.yaml differs from nested/skills/how/agents/openai.yaml"
        in nested_fail.stderr
    )

    # Non-boolean invocation policy in openai.yaml must fail with exit code 1.
    (nested_wrap / "agents" / "openai.yaml").write_text(
        'policy:\n  allow_implicit_invocation: "yes"\n',
        encoding="utf-8",
    )
    bool_fail = run(
        sys.executable,
        str(cli_path),
        "acme/repo",
        "--check",
        cwd=fake_root,
        env=child_env,
        check=False,
    )
    assert bool_fail.returncode == 1
    assert "allow_implicit_invocation must be a boolean" in bool_fail.stderr
    (nested_wrap / "agents" / "openai.yaml").write_text(
        "policy:\n  allow_implicit_invocation: true\n",
        encoding="utf-8",
    )

    # Editing SKILL.md description must fail frontmatter check.
    (nested_wrap / "SKILL.md").write_text(
        '---\nname: how\ndescription: "Edited trigger."\n---\n\nUpstream: `acme/repo` · `nested/skills/how/SKILL.md`\n',
        encoding="utf-8",
    )
    desc_fail = run(
        sys.executable,
        str(cli_path),
        "acme/repo",
        "--check",
        cwd=fake_root,
        env=child_env,
        check=False,
    )
    assert desc_fail.returncode == 1
    assert (
        "how-wrap: frontmatter differs from nested/skills/how/SKILL.md"
        in desc_fail.stderr
    )
    (nested_wrap / "SKILL.md").write_text(
        '---\nname: how\ndescription: "Nested trigger."\n---\n\nUpstream: `acme/repo` · `nested/skills/how/SKILL.md`\n',
        encoding="utf-8",
    )

    # Malformed scalar tag and malformed timestamp in local frontmatter fail CLI cleanly without traceback.
    (nested_wrap / "SKILL.md").write_text(
        '---\nname: !!bool maybe\ndescription: "Nested trigger."\n---\n\nUpstream: `acme/repo` · `nested/skills/how/SKILL.md`\n',
        encoding="utf-8",
    )
    scalar_fail = run(
        sys.executable,
        str(cli_path),
        "acme/repo",
        "--check",
        cwd=fake_root,
        env=child_env,
        check=False,
    )
    assert scalar_fail.returncode == 1
    assert "how-wrap: invalid YAML bool scalar" in scalar_fail.stderr
    assert "Traceback" not in scalar_fail.stderr

    (nested_wrap / "SKILL.md").write_text(
        '---\nname: how\ndescription: "Nested trigger."\ndate: !!timestamp garbage\n---\n\nUpstream: `acme/repo` · `nested/skills/how/SKILL.md`\n',
        encoding="utf-8",
    )
    ts_fail = run(
        sys.executable,
        str(cli_path),
        "acme/repo",
        "--check",
        cwd=fake_root,
        env=child_env,
        check=False,
    )
    assert ts_fail.returncode == 1
    assert "how-wrap: invalid YAML timestamp" in ts_fail.stderr
    assert "Traceback" not in ts_fail.stderr
    (nested_wrap / "SKILL.md").write_text(
        '---\nname: how\ndescription: "Nested trigger."\n---\n\nUpstream: `acme/repo` · `nested/skills/how/SKILL.md`\n',
        encoding="utf-8",
    )

    # Unterminated local frontmatter must fail even when upstream has no frontmatter.
    plain_wrap = fake_root / "skills" / "plain-wrap"
    plain_wrap.mkdir(parents=True)
    (plain_wrap / "SKILL.md").write_text(
        "---\nname: plain\nUpstream: `acme/repo` · `plain/SKILL.md`\n",
        encoding="utf-8",
    )
    unterm_fail = run(
        sys.executable,
        str(cli_path),
        "acme/repo",
        "--check",
        cwd=fake_root,
        env=child_env,
        check=False,
    )
    assert unterm_fail.returncode == 1
    assert "plain-wrap: unterminated YAML frontmatter" in unterm_fail.stderr
