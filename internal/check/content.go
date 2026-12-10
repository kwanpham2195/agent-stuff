package check

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"path"
	"regexp"
	"strings"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"

	"github.com/kwanpham2195/agent-stuff/internal/gitx"
)

var (
	conflictMarkerRE = regexp.MustCompile(`^[ \t]*(?:<{7}|>{7}|\|{7})(?:[ \t].*)?$`)
	uriSchemeRE      = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]*:`)
)

type contentChecker struct{}

func (contentChecker) Name() string {
	return "content"
}

func (contentChecker) Run(ctx context.Context, snap *gitx.Snapshot, req Request) ([]Finding, error) {
	var findings []Finding
	for _, unmergedPath := range snap.Unmerged {
		findings = append(findings, Finding{
			Checker:  "content",
			Rule:     "unmerged",
			Severity: SeverityError,
			Path:     unmergedPath,
			Line:     1,
			Message:  "unmerged index entry",
		})
	}

	allowData, _, err := snap.ReadIndexBlob(ctx, ".privacy-allow")
	if err != nil {
		return nil, fmt.Errorf("read .privacy-allow: %w", err)
	}
	allowGlobs := parsePrivacyAllow(allowData)
	isWorkspaceRepo := effectiveWorkspaceID(ctx, snap, req) != ""

	for _, p := range snap.ChangedOrder {
		entry := snap.Changed[p]
		if entry == nil || entry.Unmerged {
			continue
		}

		if entry.Mode == "120000" {
			findings = append(findings, Finding{
				Checker:  "content",
				Rule:     "symlink",
				Severity: SeverityError,
				Path:     entry.Path,
				Line:     1,
				Message:  "staged symlink is not a regular file",
			})
			continue
		}
		if entry.Mode != "100644" && entry.Mode != "100755" {
			findings = append(findings, Finding{
				Checker:  "content",
				Rule:     "non-regular",
				Severity: SeverityError,
				Path:     entry.Path,
				Line:     1,
				Message:  fmt.Sprintf("unsupported git mode %q (expected regular file)", entry.Mode),
			})
			continue
		}
		if !entry.DataLoaded {
			continue
		}

		ext := strings.ToLower(path.Ext(entry.Path))
		textStructured := isTextOrStructuredExt(ext)
		allowedBinary := matchesAnyGlob(allowGlobs, entry.Path)

		if hasNUL(entry.Data) {
			if !textStructured && allowedBinary {
				continue
			}
			findings = append(findings, Finding{
				Checker:  "content",
				Rule:     "nul-byte",
				Severity: SeverityError,
				Path:     entry.Path,
				Line:     1,
				Message:  "contains NUL byte",
			})
			continue
		}
		if !utf8.Valid(entry.Data) {
			if !textStructured && allowedBinary {
				continue
			}
			findings = append(findings, Finding{
				Checker:  "content",
				Rule:     "invalid-utf8",
				Severity: SeverityError,
				Path:     entry.Path,
				Line:     1,
				Message:  "contains invalid UTF-8 bytes",
			})
			continue
		}

		for i, line := range splitNormalizedLines(entry.Data) {
			if conflictMarkerRE.MatchString(line) {
				findings = append(findings, Finding{
					Checker:  "content",
					Rule:     "conflict-marker",
					Severity: SeverityError,
					Path:     entry.Path,
					Line:     i + 1,
					Message:  "merge conflict marker",
				})
			}
		}

		switch ext {
		case ".json":
			if err := validateJSONSyntax(entry.Data); err != nil {
				findings = append(findings, Finding{
					Checker:  "content",
					Rule:     "json-syntax",
					Severity: SeverityError,
					Path:     entry.Path,
					Line:     1,
					Message:  fmt.Sprintf("invalid JSON syntax: %v", err),
				})
			}
		case ".yaml", ".yml":
			if err := validateYAMLSyntax(entry.Data); err != nil {
				findings = append(findings, Finding{
					Checker:  "content",
					Rule:     "yaml-syntax",
					Severity: SeverityError,
					Path:     entry.Path,
					Line:     1,
					Message:  fmt.Sprintf("invalid YAML syntax: %v", err),
				})
			}
		case ".md", ".markdown":
			if !isTemplateMarkdown(entry.Path) {
				findings = append(findings, checkRelativeMarkdownLinks(snap, entry, isWorkspaceRepo)...)
			}
		}
	}

	return findings, nil
}

func isTextOrStructuredExt(ext string) bool {
	switch ext {
	case ".md", ".markdown", ".json", ".yaml", ".yml", ".toml":
		return true
	default:
		return false
	}
}

func validateJSONSyntax(data []byte) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	var v any
	if err := dec.Decode(&v); err != nil {
		return err
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		if err == nil {
			return errors.New("unexpected trailing JSON token")
		}
		return err
	}
	return nil
}

func validateYAMLSyntax(data []byte) error {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	for {
		var doc yaml.Node
		err := dec.Decode(&doc)
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

func isTemplateMarkdown(relPath string) bool {
	base := strings.ToLower(path.Base(relPath))
	if strings.Contains(base, "template") {
		return true
	}
	for seg := range strings.SplitSeq(relPath, "/") {
		if seg == "templates" {
			return true
		}
	}
	return false
}

func checkRelativeMarkdownLinks(snap *gitx.Snapshot, entry *gitx.FileEntry, isWorkspaceRepo bool) []Finding {
	scan := scanMarkdown(entry.Data)
	var findings []Finding

	for _, link := range scan.Links {
		raw := strings.TrimSpace(link.Target)
		if raw == "" || strings.HasPrefix(raw, "#") || strings.HasPrefix(raw, "?") {
			continue
		}
		if uriSchemeRE.MatchString(raw) ||
			strings.HasPrefix(raw, "//") ||
			strings.HasPrefix(raw, "/") ||
			strings.HasPrefix(raw, "~") ||
			strings.HasPrefix(raw, "$") ||
			strings.HasPrefix(raw, "{") ||
			strings.HasPrefix(raw, "<") {
			continue
		}

		noQuery := raw
		if idx := strings.IndexByte(noQuery, '?'); idx >= 0 {
			noQuery = noQuery[:idx]
		}
		if idx := strings.IndexByte(noQuery, '#'); idx >= 0 {
			noQuery = noQuery[:idx]
		}
		if strings.TrimSpace(noQuery) == "" {
			continue
		}

		unescaped, err := url.PathUnescape(noQuery)
		if err != nil {
			findings = append(findings, Finding{
				Checker:  "content",
				Rule:     "broken-link",
				Severity: SeverityError,
				Path:     entry.Path,
				Line:     link.Line,
				Message:  fmt.Sprintf("invalid escaped link target %q", link.Target),
			})
			continue
		}
		unescaped = strings.TrimSpace(unescaped)
		if unescaped == "" {
			continue
		}
		if entry.Path == "AGENTS.md" && (unescaped == "AGENTS.local.md" || unescaped == "CLAUDE.local.md") {
			continue
		}

		var resolved string
		if rest, ok := strings.CutPrefix(unescaped, ".agents/workspace/"); ok {
			resolved = path.Clean(rest)
		} else {
			resolved = path.Clean(path.Join(path.Dir(entry.Path), unescaped))
		}

		if resolved == "." || resolved == ".." || strings.HasPrefix(resolved, "../") {
			findings = append(findings, Finding{
				Checker:  "content",
				Rule:     "broken-link",
				Severity: SeverityError,
				Path:     entry.Path,
				Line:     link.Line,
				Message:  fmt.Sprintf("relative link %q escapes repository root", link.Target),
			})
			continue
		}

		if !snap.HasPathOrDir(resolved) {
			if !isWorkspaceRepo && isBuiltInExternalSkillPath(resolved) {
				continue
			}
			findings = append(findings, Finding{
				Checker:  "content",
				Rule:     "broken-link",
				Severity: SeverityError,
				Path:     entry.Path,
				Line:     link.Line,
				Message:  fmt.Sprintf("broken relative Markdown link %q (resolved to %s)", link.Target, resolved),
			})
		}
	}

	return findings
}
