# Security review methodology

Adapted from Factory's `security-review` skill. Every Pass 1 reviewer gets this file verbatim. Supply chain registry commands follow the network policy in [security-review](../SKILL.md#network-policy).

## STRIDE Threat Categories

Analyze all changes against these threat categories:

### Spoofing (S)

- Weak or bypassable authentication mechanisms
- Session hijacking vectors (predictable session IDs, missing secure flags)
- Token exposure (JWTs in URLs, tokens in logs, missing expiration)
- Missing identity verification on sensitive operations

### Tampering (T)

- SQL/NoSQL injection (string concatenation in queries, unsanitized parameters)
- Command injection (user input in shell commands, exec/spawn with untrusted data)
- XSS (unescaped user input in HTML/template contexts, innerHTML usage). When checking for XSS in template literals:
  - Flag any template literal that contains HTML tags AND `${}` interpolation, even if the interpolated variable appears safe in the current scope — in production, variables may originate from user input via function parameters, API responses, or database reads
  - Examples: `` `<h1>${title}</h1>` ``, `` `<div>${content}</div>` ``, `` `<a href="${url}">` ``
- Mass assignment / over-posting (accepting arbitrary fields from requests)
- Unsafe deserialization (pickle, yaml.load, JSON.parse of untrusted data with reviver)
- Path traversal (user input in file paths without sanitization)

### Repudiation (R)

- Missing audit logs for security-critical operations (auth, payments, admin actions)
- Unsigned or unverified transactions
- Missing request correlation IDs for traceability

### Information Disclosure (I)

- IDOR (Insecure Direct Object References) — accessing resources by ID without authorization checks
- Verbose error messages exposing stack traces, internal paths, or system details
- Hardcoded secrets, API keys, passwords, or credentials in source code
- Sensitive data in logs (PII, tokens, passwords)
- Missing access controls on sensitive endpoints or data
- Timing side-channels in secret comparisons

### Denial of Service (D)

- Missing rate limiting on public or authentication endpoints
- Resource exhaustion vectors (unbounded allocations, missing pagination limits)
- ReDoS (regular expressions vulnerable to catastrophic backtracking). When checking for ReDoS:
  - Flag regex literals AND variables holding dangerous patterns (nested quantifiers, overlapping alternation)
  - Trace regex variables: if a regex with a dangerous pattern is assigned to a variable (e.g., `var r = /pattern/`), flag every call site that uses that variable (`r.test(x)`, `str.match(r)`, `new RegExp(r)`, etc.)
  - Common dangerous patterns: `(a+)+`, `(a|a)+`, `(a+)*`, `(\w+[-.]?\w+)*` (email-like patterns with nested repetition)
- Missing timeouts on external calls (HTTP, database, file I/O)

### Elevation of Privilege (E)

- Missing authorization checks on privileged operations
- Role/permission manipulation (user can modify their own roles)
- Privilege escalation through parameter tampering
- Missing CSRF protection on state-changing endpoints
- Insecure default permissions

## OWASP Top 10 (Web Application Security)

In addition to STRIDE, check all changes against the OWASP Top 10:2021:

| ID  | Risk                                           | What to look for in the diff                                                                                  |
| --- | ---------------------------------------------- | ------------------------------------------------------------------------------------------------------------- |
| A01 | **Broken Access Control**                      | Missing authz checks, CORS misconfig, metadata manipulation, IDOR, force browsing                             |
| A02 | **Cryptographic Failures**                     | Plaintext transmission, weak/deprecated algorithms (MD5, SHA1, DES), hardcoded keys, missing TLS              |
| A03 | **Injection**                                  | SQL/NoSQL/OS/LDAP injection, XSS, template injection — any unsanitized input reaching an interpreter          |
| A04 | **Insecure Design**                            | Missing rate limits on sensitive flows, no abuse-case protections, trust boundary violations                  |
| A05 | **Security Misconfiguration**                  | Default credentials, unnecessary features enabled, overly permissive cloud/container settings, verbose errors |
| A06 | **Vulnerable and Outdated Components**         | Known-vulnerable dependencies, unmaintained packages (see also Supply Chain Analysis below)                   |
| A07 | **Identification and Authentication Failures** | Weak passwords permitted, credential stuffing possible, missing MFA on sensitive ops, session fixation        |
| A08 | **Software and Data Integrity Failures**       | Missing integrity verification on updates/pipelines, insecure deserialization, unsigned artifacts             |
| A09 | **Security Logging and Monitoring Failures**   | Auditable events not logged, logs missing user context, no alerting on auth failures                          |
| A10 | **Server-Side Request Forgery (SSRF)**         | Unvalidated user-supplied URLs fetched server-side, missing allow-list for outbound requests                  |

## OWASP Top 10 for LLM Applications (2025)

When the codebase involves LLM integrations, AI agents, or generative AI features, also check for:

| ID    | Risk                                 | What to look for in the diff                                                                                                                      |
| ----- | ------------------------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------- |
| LLM01 | **Prompt Injection**                 | User input concatenated into prompts without sanitization, missing input/output boundaries, system prompt exposed to user manipulation            |
| LLM02 | **Sensitive Information Disclosure** | PII/secrets in training data, prompts, or LLM responses; missing output filtering; conversation data logged without redaction                     |
| LLM03 | **Supply Chain**                     | Untrusted model sources, unverified model checksums, vulnerable ML dependencies, poisoned pre-trained models                                      |
| LLM04 | **Data and Model Poisoning**         | User-influenced fine-tuning without validation, tainted RAG data sources, missing data provenance checks                                          |
| LLM05 | **Improper Output Handling**         | LLM output rendered as HTML/code without sanitization, output passed to shell/eval/SQL, missing output validation before downstream use           |
| LLM06 | **Excessive Agency**                 | LLM granted write/delete/admin tool access without confirmation, missing human-in-the-loop for destructive actions, overly broad tool permissions |
| LLM07 | **System Prompt Leakage**            | System prompts retrievable via user queries, prompt content in error messages, system instructions not isolated from user context                 |
| LLM08 | **Vector and Embedding Weaknesses**  | Missing access control on vector DB queries, no tenant isolation in embeddings, adversarial input to embedding pipeline                           |
| LLM09 | **Misinformation**                   | LLM output used for decisions without verification, no factual grounding mechanism, missing confidence indicators                                 |
| LLM10 | **Unbounded Consumption**            | No token/request limits on LLM calls, missing cost caps, recursive agent loops without termination bounds                                         |

**When to apply:** Flag LLM-related issues only when the code in scope (the diff, or the pinned tree in full-project mode) includes code that interacts with language models, embeddings, vector databases, AI agents, or prompt construction. Do not apply these checks to codebases with no AI/LLM integration.

## Supply Chain Analysis

When the diff modifies package manifests or lock files, perform these checks:

### New dependency age check

For every **newly added** dependency (not version bumps of existing ones), check its publish date:

When offline mode is enabled:

1. Do not execute either registry command below.
2. Record `Registry freshness: SKIPPED-OFFLINE` for each affected dependency.
3. Continue all repository-local supply-chain checks.

In connected mode:

```bash
PACKAGE="<package-name>"

# npm: honors the registry and credentials configured in the target
# environment's .npmrc
npm view "$PACKAGE" time --json

# PyPI-compatible JSON API: override for an approved internal mirror
PYPI_JSON_BASE_URL="${PYPI_JSON_BASE_URL:-https://pypi.org}"
curl --fail --silent --show-error --connect-timeout 5 --max-time 15 \
  "${PYPI_JSON_BASE_URL%/}/pypi/${PACKAGE}/json" |
  jq '[.releases[][] | .upload_time_iso_8601] | min'
```

`PIP_INDEX_URL` is not used for this lookup because its `/simple` index does not guarantee the `/pypi/<package>/json` API. Set `PYPI_JSON_BASE_URL` to a PyPI-compatible internal JSON endpoint when connected policy permits that mirror.

If a configured registry is unreachable, requires unavailable authentication, omits the requested metadata, or does not implement the JSON API:

1. Record `Registry freshness: SKIPPED (<reason>)`.
2. Continue the audit.
3. Do not manufacture a publish date.

**Flag any package published less than 7 days ago** as `[P1] [SUPPLY-CHAIN]`. Very new packages are a common vector for typosquatting and supply chain attacks. Use the first publish date: npm's `created` time, or the earliest PyPI upload. Include the package name, publish date, and download count in the finding; when the registry gives no download count, say so.

### Additional supply chain checks

- **Typosquatting**: Does the package name closely resemble a popular package? (e.g., `colorsss` vs `colors`, `lodahs` vs `lodash`)
- **Install scripts**: Does the package define `preinstall`, `postinstall`, or `install` scripts that execute arbitrary code?
- **Maintainer changes**: Flag a dependency only when local evidence confirms it was recently transferred to a new maintainer. A changed scope, source repository or registry URL in the manifest or lockfile is a clue, not proof: a registry mirror migration changes URLs too. Do not look up maintainers in a registry
- **Pinning**: Are dependencies pinned to exact versions or using wide ranges like `*` or `>=`?

## Severity Definitions

| Severity     | Criteria                                               | Examples                                                                                              |
| ------------ | ------------------------------------------------------ | ----------------------------------------------------------------------------------------------------- |
| **CRITICAL** | Immediately exploitable, high impact, no auth required | RCE, hardcoded production secrets, auth bypass, unauthenticated admin endpoints                       |
| **HIGH**     | Exploitable with conditions, significant impact        | SQL injection behind auth, stored XSS, IDOR on sensitive data, package < 7 days old                   |
| **MEDIUM**   | Requires specific conditions, moderate impact          | CSRF on state-changing ops, information disclosure, missing rate limits, prompt injection behind auth |
| **LOW**      | Difficult to exploit, low impact                       | Verbose errors in non-production, missing security headers                                            |

## Analysis Approach

### For each file under review (changed file in diff mode, or every source file in full-project mode):

1. **Identify security-relevant code**: Authentication, authorization, data validation, cryptography, network calls, file I/O, database queries, user input handling, LLM/AI integrations
2. **Trace data flow**: Follow user input from entry point through processing to output/storage
3. **Check trust boundaries**: Where does untrusted data cross into trusted contexts?
4. **Verify security controls**: Are inputs validated? Are outputs encoded? Are permissions checked?
5. **Map to OWASP**: For each finding, identify which OWASP Top 10 (or LLM Top 10) category it falls under

### Systematic checks:

- **Input validation**: Is all user input validated before use? Are there allow-lists vs deny-lists?
- **Output encoding**: Is output properly encoded for its context (HTML, SQL, shell, URL)?
- **Authentication**: Are all sensitive endpoints authenticated? Is the auth mechanism sound?
- **Authorization**: Is authorization checked at the data/operation level, not just the route level?
- **Cryptography**: Are strong algorithms used? Are keys properly managed? Is randomness cryptographic?
- **Error handling**: Do errors leak sensitive information? Are security failures handled safely?
- **Dependencies**: Are new dependencies from trusted sources? Do they have known vulnerabilities? Are they recently published?
- **LLM safety**: If applicable — are prompts sanitized? Are outputs validated? Are tool permissions scoped?

### Full-project mode — review strategy:

In full-project mode, every source file must be read and analyzed. Use this strategy to organize the work:

1. **Enumerate all source files** at the pinned commit using `git ls-tree -r --name-only <commit>`, and read each with `git show <commit>:<path>` (exclude `node_modules/`, `dist/`, `build/`, vendored/generated code)
2. **Group files into parallel batches** by directory, module, or feature area — aim for roughly equal-sized groups
3. **Each subagent reads every file** in its assigned group and applies the full STRIDE + OWASP analysis
4. **Cross-reference across groups**: After initial review, trace data flows that cross group boundaries (e.g., a route handler in one group calling a database utility in another)
5. **Review config and infra files** (env examples, CI configs, Dockerfiles, infra-as-code) for secrets, overly permissive settings, or insecure defaults
6. **Run Supply Chain Analysis** on all dependency manifests and lock files

## Reporting Gate

### Report if at least one is true:

- Exploitable vulnerability with a realistic attack path
- Hardcoded secret or credential in source code
- Missing authentication or authorization on sensitive operation
- Injection vulnerability (SQL, XSS, command, prompt injection, etc.) with reachable user input
- Data exposure through logging, error messages, or insecure storage
- Newly added dependency published less than 7 days ago
- Supply chain risk confirmed by local evidence: a likely typosquatted name, an unexpected install script, or a recent maintainer change
- LLM output used unsanitized in a security-sensitive context (HTML rendering, code execution, database queries)

### Do NOT report:

- Theoretical vulnerabilities without a realistic trigger path
- Missing security headers in non-production code
- Defensive suggestions without a concrete exploit scenario
- Best-practice recommendations that don't address actual vulnerabilities
- Issues in test code that don't affect production security
- LLM-related findings in codebases with no AI/LLM integration
- Insecure transport (ws://, http://) to localhost, 127.0.0.1 or ::1 — loopback traffic does not traverse a network
- Synchronous I/O (readFileSync, statSync, etc.) — this is a performance concern, not a security vulnerability
- Code bugs, syntax errors, or type errors that cause runtime failures — a crash is not a security exploit
- Chained attacks that require a separate pre-existing vulnerability (e.g., prototype pollution) to become exploitable
- Missing authentication or authorization when middleware, decorators, or gateway configuration may handle it outside the visible code
- Findings that depend on user-controlled input where that input does not actually flow to the flagged location — verify the taint chain before reporting

## Confidence Requirements

- Base findings strictly on the code under review (diff or full codebase) and repository context, plus the registry metadata the Supply Chain Analysis permits
- False positives are very costly — only report high-confidence findings
- Trace the full data flow before reporting injection vulnerabilities
- Verify that reported auth/authz issues aren't handled elsewhere (middleware, decorators, etc.)
- If confidence is low, do not report the finding
