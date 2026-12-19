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
    key_first = '<add key="DbPassword" value="not-a-real-secret-value" />'
    value_first = '<add value="not-a-real-secret-value" key="SigningKey" />'
    non_secret = '<add key="AppName" value="MyService" />'

    assert classify.redact(key_first) == "[redacted]"
    assert classify.redact(value_first) == "[redacted]"
    assert classify.redact(non_secret) == non_secret


def test_redact_dotnet_xml_linear_time_on_adversarial_input():
    payload_a = '<add key="password" ' * 1000
    payload_b = "<add " * 16000

    start = time.monotonic()
    assert classify.redact(payload_a) == payload_a
    assert classify.redact(payload_b) == payload_b
    elapsed = time.monotonic() - start
    assert elapsed < 1.0, f"redact took {elapsed:.2f}s on adversarial <add input"


def test_redact_expanded_secret_names_and_punctuation():
    cases = [
        "passphrase=example-passphrase-123",
        "Pwd=ExampleDbPass123;User=app",
        "db_pwd=example-db-pwd-123",
        "userPwd=example-user-pwd-123",
        "signing_key: example-signing-val",
        "cert_key=example-cert-val",
        "account_key=example-account-val",
        "shared_access_key=example-sas-val",
        "password=ab;cdefghijk",
        '"password": "abc;defghijkl"',
        "password=abcd<efghijkl>",
    ]
    for case in cases:
        out = classify.redact(case)
        assert "[redacted]" in out, case
        assert "example-" not in out.lower(), case
        assert "cdefghijk" not in out, case
        assert "defghijkl" not in out, case
        assert "efghijkl" not in out, case

    # Connection string keeps the trailing non-secret key intact.
    assert classify.redact("Pwd=ExampleDbPass123;User=app") == "[redacted];User=app"


def test_redact_before_slice_does_not_leak_boundary_secret():
    prefix = "x" * 1990
    secret = "signing_key=boundary-secret-value-99999"
    full = prefix + secret
    sliced = classify.redact(full)[:2000]
    assert "boundary-secret" not in sliced
    assert sliced.endswith("[redacted]")
