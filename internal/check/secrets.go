package check

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"unicode"

	"github.com/kwanpham2195/agent-stuff/internal/gitx"
)

const (
	privacyAllowMarker  = "privacy-check: allow"
	hygieneAllowMarker  = "context-lint: allow secret-like"
	allowSecretPathsEnv = "CONTEXT_ALLOW_SECRET_PATHS"
	maxSecretsPerTarget = 20
)

type secretRule struct {
	name     string
	pattern  *regexp.Regexp
	validate func(match string, submatches []string, line string, matchEnd int) bool
}

var secretRules = []secretRule{
	{
		name:    "private-key",
		pattern: regexp.MustCompile(`-----BEGIN [A-Z0-9 ]*PRIVATE KEY(?: BLOCK)?-----`),
		validate: func(string, []string, string, int) bool {
			return true
		},
	},
	{
		name:    "aws-key",
		pattern: regexp.MustCompile(`\b(?:AKIA|ASIA)[0-9A-Z]{16}\b`),
		validate: func(match string, _ []string, _ string, _ int) bool {
			return uniqueCharCount(match) >= 8
		},
	},
	{
		name:    "github-token",
		pattern: regexp.MustCompile(`\b(?:gh[pousr]_[A-Za-z0-9]{20,}|github_pat_[A-Za-z0-9_]{20,})\b`),
		validate: func(match string, _ []string, _ string, _ int) bool {
			return uniqueCharCount(match) >= 8
		},
	},
	{
		name:    "anthropic-key",
		pattern: regexp.MustCompile(`\bsk-ant-[A-Za-z0-9_-]{20,}`),
		validate: func(match string, _ []string, _ string, _ int) bool {
			return uniqueCharCount(match) >= 8
		},
	},
	{
		name:    "openai-key",
		pattern: regexp.MustCompile(`\bsk-(?:proj-|svcacct-)?[A-Za-z0-9_-]{16,}`),
		validate: func(match string, _ []string, _ string, _ int) bool {
			if strings.HasPrefix(match, "sk-ant-") {
				return false
			}
			return uniqueCharCount(match) >= 8
		},
	},
	{
		name:    "stripe-key",
		pattern: regexp.MustCompile(`\b[rs]k_(?:live|test)_[0-9A-Za-z]{12,}`),
		validate: func(match string, _ []string, _ string, _ int) bool {
			return uniqueCharCount(match) >= 8
		},
	},
	{
		name:    "gitlab-npm-token",
		pattern: regexp.MustCompile(`\b(?:glpat-|npm_)[A-Za-z0-9_-]{12,}`),
		validate: func(match string, _ []string, _ string, _ int) bool {
			return uniqueCharCount(match) >= 8
		},
	},
	{
		name:    "slack-token",
		pattern: regexp.MustCompile(`\bxox[abposr]-[A-Za-z0-9-]{10,}`),
		validate: func(match string, _ []string, _ string, _ int) bool {
			return uniqueCharCount(match) >= 8
		},
	},
	{
		name:    "google-api-key",
		pattern: regexp.MustCompile(`\bAIza[0-9A-Za-z_-]{35}\b`),
		validate: func(match string, _ []string, _ string, _ int) bool {
			return uniqueCharCount(match) >= 8
		},
	},
	{
		name:    "jwt",
		pattern: regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{6,}\.[A-Za-z0-9_-]{6,}\.[A-Za-z0-9_-]{8,}\b`),
		validate: func(match string, _ []string, _ string, _ int) bool {
			return uniqueCharCount(match) >= 8
		},
	},
	{
		name:    "bearer-credential",
		pattern: regexp.MustCompile(`(?i)\bBearer\s+([A-Za-z0-9._~+/=-]{8,})`),
		validate: func(_ string, sub []string, _ string, _ int) bool {
			if len(sub) < 2 {
				return false
			}
			tok := sub[1]
			return hasDigit(tok) && uniqueCharCount(tok) >= 8
		},
	},
	{
		name:    "credential-url",
		pattern: regexp.MustCompile(`(?i)\b[a-z][a-z0-9+.-]*://[^/\s:@]*:([^/\s@]+)@`),
		validate: func(_ string, sub []string, _ string, _ int) bool {
			if len(sub) < 2 {
				return false
			}
			return uniqueCharCount(sub[1]) >= 8
		},
	},
	{
		name:    "dotnet-xml-secret",
		pattern: regexp.MustCompile(`(?i)<add\b[^<>]+>`),
		validate: func(match string, _ []string, _ string, _ int) bool {
			return isDotNetXMLSecretTag(match)
		},
	},
	{
		name:    "kv-secret",
		pattern: regexp.MustCompile(`(?i)\b(?:[a-z0-9]+[_-]){0,4}(?:password|passwd|passphrase|pwd|(?:client)?secret|(?:api|auth|access|refresh)?token|(?:api|access|private|signing|cert|account|shared[_-]?access)[_-]?key)(?:[_-](?:token|key|access|secret)){0,3}\b["']?\s*[:=]\s*(?:(["'])([A-Za-z0-9_+./@=-]{8,})(["'])|([A-Za-z0-9_+./@=-]{8,}))`),
		validate: func(_ string, sub []string, line string, matchEnd int) bool {
			if len(sub) < 5 {
				return false
			}
			if sub[2] != "" {
				if sub[1] != sub[3] {
					return false
				}
				val := sub[2]
				return uniqueCharCount(val) >= 8 && (len(val) >= 12 || (hasLetter(val) && hasDigitOrSymbol(val)))
			}
			// Unquoted identifier immediately followed by "(" is a function call, not a secret literal.
			if matchEnd < len(line) && line[matchEnd] == '(' {
				return false
			}
			val := sub[4]
			return val != "" && uniqueCharCount(val) >= 8 && hasLetter(val) && hasDigitOrSymbol(val)
		},
	},
}

var (
	dotnetXMLAttrRE      = regexp.MustCompile(`(?i)\b(key|value)\s*=\s*(?:"([^"]*)"|'([^']*)')`)
	dotnetXMLSecretKeyRE = regexp.MustCompile(`(?i)(?:password|passwd|passphrase|pwd|secret|token|(?:api|signing|cert|account|shared[_-]?access)[_-]?key|connectionstring)`)
)

func isDotNetXMLSecretTag(tag string) bool {
	var keyVal, secretVal string
	for _, sub := range dotnetXMLAttrRE.FindAllStringSubmatch(tag, -1) {
		val := sub[2]
		if val == "" {
			val = sub[3]
		}
		if strings.EqualFold(sub[1], "key") {
			keyVal = val
		} else {
			secretVal = val
		}
	}
	if keyVal == "" || len(secretVal) < 8 || !dotnetXMLSecretKeyRE.MatchString(keyVal) {
		return false
	}
	return uniqueCharCount(secretVal) >= 8 && (len(secretVal) >= 12 || (hasLetter(secretVal) && hasDigitOrSymbol(secretVal)))
}

type secretsChecker struct{}

func (secretsChecker) Name() string {
	return "secrets"
}

func (secretsChecker) Run(_ context.Context, snap *gitx.Snapshot, req Request) ([]Finding, error) {
	allowedPaths := parseAllowedSecretPaths(req.EnvLookup(allowSecretPathsEnv))
	var findings []Finding

	if snap.Mode == gitx.SnapshotPush {
		for _, pc := range snap.PushCommits {
			msgTarget := fmt.Sprintf("commit/%s/message", pc.SHA)
			findings = append(findings, scanTextSecrets(msgTarget, []byte(pc.Message))...)
			for _, p := range pc.ChangedOrder {
				if allowedPaths[p] {
					continue
				}
				findings = append(findings, scanEntrySecrets(pc.Changed[p])...)
			}
		}
		return findings, nil
	}

	for _, p := range snap.ChangedOrder {
		if allowedPaths[p] {
			continue
		}
		findings = append(findings, scanEntrySecrets(snap.Changed[p])...)
	}
	return findings, nil
}

func scanEntrySecrets(entry *gitx.FileEntry) []Finding {
	if entry == nil {
		return nil
	}
	var findings []Finding
	if kind, ok := containsSecret(entry.Path); ok {
		findings = append(findings, Finding{
			Checker:  "secrets",
			Rule:     kind,
			Severity: SeverityError,
			Path:     "[redacted filename]",
			Line:     1,
			Message:  fmt.Sprintf("possible %s [redacted] in filename; remove it or replace with a placeholder", kind),
		})
	}
	if !entry.DataLoaded || hasNUL(entry.Data) {
		return findings
	}
	findings = append(findings, scanTextSecrets(entry.Path, entry.Data)...)
	if len(findings) > maxSecretsPerTarget {
		findings = findings[:maxSecretsPerTarget]
	}
	return findings
}

func scanTextSecrets(filePath string, data []byte) []Finding {
	if len(data) == 0 || hasNUL(data) {
		return nil
	}
	var findings []Finding
	for i, line := range splitNormalizedLines(data) {
		if hasSecretAllowMarker(line) {
			continue
		}
		for _, rule := range secretRules {
			if ruleMatchesLine(rule, line) {
				findings = append(findings, Finding{
					Checker:  "secrets",
					Rule:     rule.name,
					Severity: SeverityError,
					Path:     filePath,
					Line:     i + 1,
					Message:  fmt.Sprintf("possible %s [redacted]; remove it or replace with a placeholder", rule.name),
				})
				if len(findings) >= maxSecretsPerTarget {
					return findings
				}
			}
		}
	}
	return findings
}

func containsSecret(line string) (string, bool) {
	for _, rule := range secretRules {
		if ruleMatchesLine(rule, line) {
			return rule.name, true
		}
	}
	return "", false
}

func ruleMatchesLine(rule secretRule, line string) bool {
	locs := rule.pattern.FindAllStringSubmatchIndex(line, -1)
	for _, loc := range locs {
		if len(loc) < 2 || loc[0] < 0 {
			continue
		}
		sub := make([]string, len(loc)/2)
		for i := range sub {
			start, end := loc[2*i], loc[2*i+1]
			if start >= 0 && end >= start {
				sub[i] = line[start:end]
			}
		}
		if rule.validate(sub[0], sub, line, loc[1]) {
			return true
		}
	}
	return false
}

func hasSecretAllowMarker(line string) bool {
	return strings.Contains(line, privacyAllowMarker) || strings.Contains(line, hygieneAllowMarker)
}

func parseAllowedSecretPaths(raw string) map[string]bool {
	out := make(map[string]bool)
	for item := range strings.SplitSeq(raw, ",") {
		trimmed := strings.TrimSpace(item)
		if trimmed != "" {
			out[trimmed] = true
		}
	}
	return out
}

func uniqueCharCount(s string) int {
	var seen [128]bool
	extra := make(map[rune]bool)
	count := 0
	for _, r := range s {
		if r < 128 {
			if !seen[r] {
				seen[r] = true
				count++
			}
			continue
		}
		if !extra[r] {
			extra[r] = true
			count++
		}
	}
	return count
}

func hasDigit(s string) bool {
	for _, r := range s {
		if r >= '0' && r <= '9' {
			return true
		}
	}
	return false
}

func hasLetter(s string) bool {
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') {
			return true
		}
	}
	return false
}

func hasDigitOrSymbol(s string) bool {
	for _, r := range s {
		if unicode.IsDigit(r) || r == '_' || r == '+' || r == '/' || r == '@' || r == '=' || r == '-' {
			return true
		}
	}
	return false
}
