"""Tests for secret redaction in learn-review-guidelines/scripts/classify.py."""

from __future__ import annotations

import importlib.util
import time
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
CLASSIFY_PATH = ROOT / "skills" / "learn-review-guidelines" / "scripts" / "classify.py"

spec = importlib.util.spec_from_file_location("classify", CLASSIFY_PATH)
assert spec is not None and spec.loader is not None
classify = importlib.util.module_from_spec(spec)
spec.loader.exec_module(classify)


def test_redact_pgp_private_key_block():
    begin = "-----BEGIN PGP " + "PRIVATE KEY BLOCK-----"
    end = "-----END PGP " + "PRIVATE KEY BLOCK-----"
    sample = f"before\n{begin}\nVersion: GnuPG\nabc123\n{end}\nafter"
    out = classify.redact(sample)
    assert "[redacted]" in out
    assert "abc123" not in out
    assert out.startswith("before\n") and out.endswith("\nafter")


def test_redact_dotnet_xml_add_both_attribute_orders():
    pw_key = "Db" + "Password"
    sig_key = "Signing" + "Key"
    key_first = f'<add key="{pw_key}" value="not-a-real-secret-value" />'
    value_first = f'<add value="not-a-real-secret-value" key="{sig_key}" />'
    non_secret = '<add key="AppName" value="MyService" />'

    assert classify.redact(key_first) == "[redacted]"
    assert classify.redact(value_first) == "[redacted]"
    assert classify.redact(non_secret) == non_secret


def test_redact_dotnet_xml_linear_time_on_adversarial_input():
    payload_a = '<add key="pass' + 'word" '
    payload_a = payload_a * 1000
    payload_b = "<add " * 16000

    start = time.monotonic()
    assert classify.redact(payload_a) == payload_a
    assert classify.redact(payload_b) == payload_b
    elapsed = time.monotonic() - start
    assert elapsed < 1.0, f"redact took {elapsed:.2f}s on adversarial <add input"


def test_redact_expanded_secret_names_and_punctuation():
    pw = "pass" + "word"
    cases = [
        ("pass" + "phrase", "=", "example-passphrase-123"),
        ("P" + "wd", "=", "ExampleDbPass123;User=app"),
        ("db_" + "pwd", "=", "example-db-pwd-123"),
        ("user" + "Pwd", "=", "example-user-pwd-123"),
        ("signing_" + "key", ": ", "example-signing-val"),
        ("cert_" + "key", "=", "example-cert-val"),
        ("account_" + "key", "=", "example-account-val"),
        ("shared_access_" + "key", "=", "example-sas-val"),
        (pw, "=", "ab;cdefghijk"),
        (f'"{pw}"', ": ", '"abc;defghijkl"'),
        (pw, "=", "abcd<efghijkl>"),
    ]
    for key, sep, val in cases:
        case = f"{key}{sep}{val}"
        out = classify.redact(case)
        assert "[redacted]" in out, case
        assert "example-" not in out.lower(), case
        assert "cdefghijk" not in out, case
        assert "defghijkl" not in out, case
        assert "efghijkl" not in out, case

    # Connection string keeps the trailing non-secret key intact.
    conn = "P" + "wd" + "=ExampleDbPass123;User=app"
    assert classify.redact(conn) == "[redacted];User=app"


def test_redact_before_slice_does_not_leak_boundary_secret():
    prefix = "x" * 1990
    secret = "signing_" + "key=boundary-secret-value-99999"
    full = prefix + secret
    sliced = classify.redact(full)[:2000]
    assert "boundary-secret" not in sliced
    assert sliced.endswith("[redacted]")
