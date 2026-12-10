package check

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/kwanpham2195/agent-stuff/internal/gitx"
)

const (
	privacySchemaVersion  = 1
	privacyCheckVersion   = 1
	privacyMaxSharedBytes = 1_000_000
)

var (
	privacyPOSIXPathRE = regexp.MustCompile(
		`(?:^|[\s` + "`" + `"'‘’“”*_&\[(=:{,;<>|])` +
			`/(?:Users|home|root|private|tmp|Volumes|mnt|opt|etc|srv|run|media|workspace|Library|Applications` +
			`|var/(?:folders|private|tmp|log|lib)|usr/(?:local|bin|sbin|lib))` +
			`/[^\s<>` + "`" + `"'‘’“”*)\]]`,
	)
	privacyHomePathRE      = regexp.MustCompile(`(?:~/|\$(?:HOME\b|\{HOME\}))`)
	privacyWindowsPathCore = regexp.MustCompile(`(?i)(?:[a-z]:|%(?:USERPROFILE|APPDATA|LOCALAPPDATA|HOMEPATH|TEMP|TMP)%|%HOMEDRIVE%%HOMEPATH%)[\\/][^\s]`)
	privacyFileLinkRE      = regexp.MustCompile(`(?i)\bfile://`)
	privacyThreadLinkRE    = regexp.MustCompile(`(?i)\b(?:[\w.+-]+-)?(?:thread|session|conversation)s?://|\b(?:t3|codex|claude)://(?:threads?|sessions?|conversations?|chat)/|\bhttps?://(?:(?:chatgpt\.com|chat\.openai\.com)/(?:c|share)|claude\.ai/(?:chat|share)|[^/\s]+/(?:threads?|sessions?|conversations?))/|\bhttps?://claude\.ai/code/session[_/-]`)
	privacyHarnessCoreRE   = regexp.MustCompile(`\.(?:agents|claude|codex|cursor|opencode|pi|t3)`)
	privacyAllowedAgentsRE = regexp.MustCompile(`^\.agents/(?:skills/[A-Za-z0-9_-]+|workspace)/`)
	privacyRawEvidenceRE   = regexp.MustCompile(`(?:^|/)evidence/[^/]+/raw/`)
)

type privacyChecker struct{}

func (privacyChecker) Name() string {
	return "privacy"
}

func (privacyChecker) Run(ctx context.Context, snap *gitx.Snapshot, _ Request) ([]Finding, error) {
	if snap.Mode == gitx.SnapshotPush {
		return runPushPrivacy(snap), nil
	}

	idxPath, idxData, ok := currentWorkspaceIndex(ctx, snap)
	if !ok {
		idxPath = "AGENTS.md"
	}
	stagedFM := parsePrivacyFrontmatter(idxData)

	active := stagedFM.isShared() || stagedFM.invalidShared()
	if snap.Mode == gitx.SnapshotStaged && !active && snap.HasHEAD {
		headFM := parsePrivacyFrontmatter(snap.HeadIndexData)
		active = headFM.isShared() || headFM.invalidShared()
	}
	if !active {
		return nil, nil
	}

	allowData, _, err := snap.ReadIndexBlob(ctx, ".privacy-allow")
	if err != nil {
		return nil, fmt.Errorf("read .privacy-allow: %w", err)
	}
	allowGlobs := parsePrivacyAllow(allowData)

	var findings []Finding
	findings = append(findings, privacyIndexFindings(idxPath, stagedFM)...)
	for _, p := range snap.ChangedOrder {
		findings = append(findings, checkPrivacyFile(snap.Changed[p], allowGlobs)...)
	}
	return findings, nil
}

func runPushPrivacy(snap *gitx.Snapshot) []Finding {
	var findings []Finding
	for _, pc := range snap.PushCommits {
		msgTarget := fmt.Sprintf("commit/%s/message", pc.SHA)
		findings = append(findings, checkPrivacyTextLines(msgTarget, []byte(pc.Message))...)

		idxPath := pc.IndexPath
		if idxPath == "" {
			idxPath = "AGENTS.md"
		}
		fm := parsePrivacyFrontmatter(pc.IndexData)
		findings = append(findings, privacyIndexFindings(idxPath, fm)...)

		allowGlobs := parsePrivacyAllow(pc.PrivacyAllow)
		for _, p := range pc.ChangedOrder {
			findings = append(findings, checkPrivacyFile(pc.Changed[p], allowGlobs)...)
		}
	}
	return findings
}

func currentWorkspaceIndex(ctx context.Context, snap *gitx.Snapshot) (string, []byte, bool) {
	for _, candidate := range []string{"AGENTS.md", "index.md"} {
		data, ok, err := snap.ReadIndexBlob(ctx, candidate)
		if err == nil && ok {
			return candidate, data, true
		}
	}
	return "", nil, false
}

func privacyIndexFindings(idxPath string, fm privacyFrontmatter) []Finding {
	if fm.invalidShared() {
		return []Finding{{
			Checker:  "privacy",
			Rule:     "shared",
			Severity: SeverityError,
			Path:     idxPath,
			Line:     fm.shared.line,
			Message:  "use true or false",
		}}
	}
	if !fm.isShared() {
		return nil
	}

	var findings []Finding
	if fm.schema.present {
		if v, ok := parsePositiveDecimal(fm.schema.value); !ok || v != privacySchemaVersion {
			line := fm.schema.line
			if line == 0 {
				line = 1
			}
			findings = append(findings, Finding{
				Checker:  "privacy",
				Rule:     "schema",
				Severity: SeverityError,
				Path:     idxPath,
				Line:     line,
				Message:  "requires supported schema",
			})
		}
	}
	if fm.minCheckVersion.present {
		if v, ok := parsePositiveDecimal(fm.minCheckVersion.value); !ok || v > privacyCheckVersion {
			line := fm.minCheckVersion.line
			if line == 0 {
				line = 1
			}
			findings = append(findings, Finding{
				Checker:  "privacy",
				Rule:     "min_check_version",
				Severity: SeverityError,
				Path:     idxPath,
				Line:     line,
				Message:  "requires supported min_check_version",
			})
		}
	}
	return findings
}

func checkPrivacyFile(entry *gitx.FileEntry, allowGlobs []string) []Finding {
	if entry == nil {
		return nil
	}
	var findings []Finding
	findings = append(findings, checkPrivacyLine(entry.Path, 1, entry.Path)...)

	allowed := matchesAnyGlob(allowGlobs, entry.Path)
	isBinary := entry.DataLoaded && hasNUL(entry.Data)
	if !allowed {
		if privacyRawEvidenceRE.MatchString(entry.Path) {
			findings = append(findings, Finding{
				Checker:  "privacy",
				Rule:     "raw-evidence",
				Severity: SeverityError,
				Path:     entry.Path,
				Line:     1,
				Message:  "tracked raw evidence",
			})
		}
		if isBinary {
			findings = append(findings, Finding{
				Checker:  "privacy",
				Rule:     "binary",
				Severity: SeverityError,
				Path:     entry.Path,
				Line:     1,
				Message:  "contains a NUL byte",
			})
		}
		if entry.Size > privacyMaxSharedBytes {
			findings = append(findings, Finding{
				Checker:  "privacy",
				Rule:     "large",
				Severity: SeverityError,
				Path:     entry.Path,
				Line:     1,
				Message:  fmt.Sprintf("%d bytes exceeds %d", entry.Size, privacyMaxSharedBytes),
			})
		}
	}

	if entry.DataLoaded && !isBinary {
		findings = append(findings, checkPrivacyTextLines(entry.Path, entry.Data)...)
	}
	return findings
}

func checkPrivacyTextLines(filePath string, data []byte) []Finding {
	if len(data) == 0 || hasNUL(data) {
		return nil
	}
	var findings []Finding
	for i, line := range splitNormalizedLines(data) {
		if strings.Contains(line, privacyAllowMarker) {
			continue
		}
		findings = append(findings, checkPrivacyLine(filePath, i+1, line)...)
	}
	return findings
}

func checkPrivacyLine(filePath string, lineNo int, line string) []Finding {
	var matchedRules []string
	if privacyPOSIXPathRE.MatchString(line) {
		matchedRules = append(matchedRules, "posix-path")
	}
	if privacyHomePathRE.MatchString(line) {
		matchedRules = append(matchedRules, "home-path")
	}
	if matchWindowsPath(line) {
		matchedRules = append(matchedRules, "windows-path")
	}
	if privacyFileLinkRE.MatchString(line) {
		matchedRules = append(matchedRules, "file-link")
	}
	if privacyThreadLinkRE.MatchString(line) {
		matchedRules = append(matchedRules, "thread-link")
	}
	if matchHarnessPath(line) {
		matchedRules = append(matchedRules, "harness-path")
	}
	if len(matchedRules) == 0 {
		return nil
	}

	excerpt := truncateRunes(strings.TrimSpace(line), 120)
	if _, hasSecret := containsSecret(line); hasSecret {
		excerpt = "[redacted]"
	}

	out := make([]Finding, 0, len(matchedRules))
	for _, r := range matchedRules {
		out = append(out, Finding{
			Checker:  "privacy",
			Rule:     r,
			Severity: SeverityError,
			Path:     filePath,
			Line:     lineNo,
			Message:  excerpt,
		})
	}
	return out
}

func matchWindowsPath(line string) bool {
	for _, idx := range privacyWindowsPathCore.FindAllStringIndex(line, -1) {
		start := idx[0]
		if start > 0 {
			prev, _ := utf8.DecodeLastRuneInString(line[:start])
			if isWordRune(prev) || prev == '/' {
				continue
			}
		}
		return true
	}
	return false
}

func matchHarnessPath(line string) bool {
	for _, idx := range privacyHarnessCoreRE.FindAllStringIndex(line, -1) {
		start, end := idx[0], idx[1]
		if start > 0 {
			prev, _ := utf8.DecodeLastRuneInString(line[:start])
			if isWordRune(prev) || prev == '.' || prev == '-' {
				continue
			}
		}
		if end < len(line) {
			next, _ := utf8.DecodeRuneInString(line[end:])
			if isWordRune(next) || next == '-' {
				continue
			}
		}
		if line[start:end] == ".agents" {
			precededBySlash := start > 0 && line[start-1] == '/'
			if !precededBySlash && privacyAllowedAgentsRE.MatchString(line[start:]) {
				continue
			}
		}
		return true
	}
	return false
}

func isWordRune(r rune) bool {
	return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r)
}

func truncateRunes(s string, max int) string {
	n := 0
	for idx := range s {
		if n == max {
			return s[:idx]
		}
		n++
	}
	return s
}
