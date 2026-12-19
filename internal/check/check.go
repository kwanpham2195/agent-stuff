// Package check implements batched repository and skill safety checks
// (privacy, secrets, content, hygiene, frontmatter, format, and skills).
package check

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/kwanpham2195/agent-stuff/internal/config"
	"github.com/kwanpham2195/agent-stuff/internal/gitx"
)

// Mode identifies which check pipeline to run.
type Mode string

const (
	ModeStaged Mode = "staged"
	ModePush   Mode = "push"
	ModeAll    Mode = "all"
	ModePaths  Mode = "paths"
	ModeSkills Mode = "skills"
)

// Severity classifies a check Finding as blocking ("error") or advisory ("warning").
type Severity string

const (
	SeverityError   Severity = "error"
	SeverityWarning Severity = "warning"
)

// Finding describes one rule violation or warning produced by a checker.
type Finding struct {
	Checker  string   `json:"checker"`
	Rule     string   `json:"rule"`
	Severity Severity `json:"severity"`
	Path     string   `json:"path"`
	Line     int      `json:"line,omitempty"`
	Message  string   `json:"message"`
}

// Request supplies contextual settings to Run.
type Request struct {
	WorkspaceID  config.WorkspaceID
	Mode         Mode
	GlobalSkills map[string]struct{}
	Config       config.CheckConfig
	EnvLookup    func(string) string
	WorkDir      string
}

// Report aggregates all findings for one check invocation.
type Report struct {
	Mode     Mode      `json:"mode"`
	Passed   bool      `json:"passed"`
	Findings []Finding `json:"findings,omitempty"`
}

type checker interface {
	Name() string
	Run(ctx context.Context, snap *gitx.Snapshot, req Request) ([]Finding, error)
}

// Run executes the active checkers for req.Mode against snap.
func Run(ctx context.Context, snap *gitx.Snapshot, req Request) (Report, error) {
	if snap == nil {
		return Report{}, fmt.Errorf("snapshot is required for mode %q", req.Mode)
	}
	req = normalizeRequest(req)

	var active []checker
	switch req.Mode {
	case ModePush:
		active = []checker{
			privacyChecker{},
			secretsChecker{},
		}
	case ModeStaged, ModeAll, ModePaths:
		active = []checker{
			privacyChecker{},
			secretsChecker{},
			contentChecker{},
			hygieneChecker{},
			frontmatterChecker{},
		}
		if req.Config.Format {
			active = append(active, formatChecker{})
		}
	default:
		return Report{}, fmt.Errorf("unsupported check mode %q", req.Mode)
	}

	var findings []Finding
	for _, c := range active {
		f, err := c.Run(ctx, snap, req)
		if err != nil {
			return Report{}, fmt.Errorf("%s checker: %w", c.Name(), err)
		}
		findings = append(findings, f...)
	}

	if shouldRunSnapshotSkills(snap, req.Mode) {
		wsID := effectiveWorkspaceID(ctx, snap, req)
		sf, err := CheckSkills(ctx, NewSnapshotSkillTree(snap, "skills"), SkillsOptions{
			WorkspaceID:  wsID,
			GlobalSkills: req.GlobalSkills,
			SkipSecrets:  true,
		})
		if err != nil {
			return Report{}, fmt.Errorf("skills checker: %w", err)
		}
		findings = append(findings, sf...)
	}

	passed := true
	for i := range findings {
		findings[i].Path = RedactPath(findings[i].Path)
		if findings[i].Severity == SeverityError {
			passed = false
		}
	}

	return Report{
		Mode:     req.Mode,
		Passed:   passed,
		Findings: findings,
	}, nil
}

func normalizeRequest(req Request) Request {
	if req.Config.MaxBlobBytes <= 0 {
		req.Config.MaxBlobBytes = 5242880
	}
	if req.Config.MaxWorkspaceAgentsBytes <= 0 {
		req.Config.MaxWorkspaceAgentsBytes = 20000
	}
	if req.Config.HardWorkspaceAgentsBytes <= 0 {
		req.Config.HardWorkspaceAgentsBytes = 24000
	}
	if req.Config.MaxAddedFiles <= 0 {
		req.Config.MaxAddedFiles = 2000
	}
	if req.EnvLookup == nil {
		req.EnvLookup = os.Getenv
	}
	return req
}

func shouldRunSnapshotSkills(snap *gitx.Snapshot, mode Mode) bool {
	switch mode {
	case ModeStaged:
		for _, p := range snap.ChangedOrder {
			if p == "skills" || strings.HasPrefix(p, "skills/") {
				return true
			}
		}
		return false
	case ModeAll:
		return snap.HasPathOrDir("skills")
	default:
		return false
	}
}

func effectiveWorkspaceID(ctx context.Context, snap *gitx.Snapshot, req Request) config.WorkspaceID {
	if req.WorkspaceID != "" {
		return req.WorkspaceID
	}
	data, ok, err := snap.ReadIndexBlob(ctx, "AGENTS.md")
	if err != nil || !ok {
		return ""
	}
	return DetectWorkspaceIDFromAgents(data)
}

// DetectWorkspaceIDFromAgents extracts a valid WorkspaceID from AGENTS.md
// frontmatter when `type: workspace` is set.
func DetectWorkspaceIDFromAgents(data []byte) config.WorkspaceID {
	raw, _, _, hasFM, err := extractFrontmatter(data)
	if err != nil || !hasFM {
		return ""
	}
	_, fields, _, err := parseYAMLMapping(raw)
	if err != nil {
		return ""
	}
	tNode := fields["type"]
	idNode := fields["id"]
	if tNode == nil || idNode == nil || tNode.Value != "workspace" {
		return ""
	}
	id, err := config.ParseWorkspaceID(strings.TrimSpace(idNode.Value))
	if err != nil {
		return ""
	}
	return id
}

// RedactPath replaces filenames matching secret patterns with "[redacted filename]".
func RedactPath(p string) string {
	if p == "" {
		return p
	}
	if _, matched := containsSecret(p); matched {
		return "[redacted filename]"
	}
	return p
}

func parsePrivacyAllow(data []byte) []string {
	if len(data) == 0 {
		return nil
	}
	text := strings.TrimPrefix(string(data), "\ufeff")
	var globs []string
	for line := range strings.SplitSeq(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		globs = append(globs, trimmed)
	}
	return globs
}

func matchesAnyGlob(globs []string, name string) bool {
	for _, g := range globs {
		if fnmatchCase(g, name) {
			return true
		}
	}
	return false
}

// fnmatchCase implements Python's fnmatch.fnmatchcase globbing (`*` matches `/`).
func fnmatchCase(pattern, name string) bool {
	return matchRunes([]rune(pattern), []rune(name))
}

func matchRunes(pat, str []rune) bool {
	for len(pat) > 0 {
		switch pat[0] {
		case '*':
			for len(pat) > 1 && pat[1] == '*' {
				pat = pat[1:]
			}
			pat = pat[1:]
			if len(pat) == 0 {
				return true
			}
			for i := 0; i <= len(str); i++ {
				if matchRunes(pat, str[i:]) {
					return true
				}
			}
			return false
		case '?':
			if len(str) == 0 {
				return false
			}
			pat = pat[1:]
			str = str[1:]
		case '[':
			if len(str) == 0 {
				return false
			}
			matched, nextPat, ok := matchCharClass(pat, str[0])
			if !ok {
				if str[0] != '[' {
					return false
				}
				pat = pat[1:]
				str = str[1:]
				continue
			}
			if !matched {
				return false
			}
			pat = nextPat
			str = str[1:]
		default:
			if len(str) == 0 || pat[0] != str[0] {
				return false
			}
			pat = pat[1:]
			str = str[1:]
		}
	}
	return len(str) == 0
}

func matchCharClass(pat []rune, r rune) (matched bool, rest []rune, valid bool) {
	if len(pat) < 2 || pat[0] != '[' {
		return false, nil, false
	}
	negate := false
	idx := 1
	if pat[idx] == '!' {
		negate = true
		idx++
	}
	start := idx
	for idx < len(pat) && (idx == start || pat[idx] != ']') {
		idx++
	}
	if idx >= len(pat) {
		return false, nil, false
	}
	body := pat[start:idx]
	inSet := false
	for i := 0; i < len(body); i++ {
		if i+2 < len(body) && body[i+1] == '-' {
			lo, hi := body[i], body[i+2]
			if lo <= r && r <= hi {
				inSet = true
			}
			i += 2
			continue
		}
		if body[i] == r {
			inSet = true
		}
	}
	if negate {
		inSet = !inSet
	}
	return inSet, pat[idx+1:], true
}

func extractFrontmatter(data []byte) (raw, body string, bodyStartLine int, hasFM bool, err error) {
	text := strings.TrimPrefix(string(data), "\ufeff")
	norm := strings.ReplaceAll(text, "\r\n", "\n")
	if !strings.HasPrefix(norm, "---\n") {
		return "", norm, 1, false, nil
	}

	lines := strings.Split(norm, "\n")
	closeIdx := -1
	for i := 1; i < len(lines); i++ {
		trimmed := strings.TrimRight(lines[i], " \t")
		if trimmed == "---" {
			closeIdx = i
			break
		}
	}
	if closeIdx == -1 {
		return "", "", 0, true, fmt.Errorf("opening frontmatter delimiter has no closing delimiter")
	}

	raw = strings.Join(lines[1:closeIdx], "\n")
	if closeIdx+1 < len(lines) {
		body = strings.Join(lines[closeIdx+1:], "\n")
	}
	return raw, body, closeIdx + 2, true, nil
}

func parseYAMLMapping(raw string) (*yaml.Node, map[string]*yaml.Node, []string, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(raw), &doc); err != nil {
		return nil, nil, nil, err
	}
	if doc.Kind != yaml.DocumentNode || len(doc.Content) == 0 {
		return nil, nil, nil, fmt.Errorf("frontmatter must contain a YAML mapping")
	}
	root := doc.Content[0]
	if root.Kind != yaml.MappingNode {
		return nil, nil, nil, fmt.Errorf("frontmatter must contain a YAML mapping")
	}

	fields := make(map[string]*yaml.Node, len(root.Content)/2)
	var dups []string
	dupSeen := make(map[string]bool)
	for i := 0; i+1 < len(root.Content); i += 2 {
		kNode := root.Content[i]
		vNode := root.Content[i+1]
		if _, exists := fields[kNode.Value]; exists {
			if !dupSeen[kNode.Value] {
				dups = append(dups, kNode.Value)
				dupSeen[kNode.Value] = true
			}
			continue
		}
		fields[kNode.Value] = vNode
	}
	return root, fields, dups, nil
}

type privacyField struct {
	present bool
	line    int
	value   string
}

type privacyFrontmatter struct {
	shared          privacyField
	schema          privacyField
	minCheckVersion privacyField
}

var privacyFMFieldRE = regexp.MustCompile(`(?i)^[ \t]*(shared|schema|min_check_version)[ \t]*:[ \t]*([^#]*)(?:#.*)?$`)

func parsePrivacyFrontmatter(data []byte) privacyFrontmatter {
	text := strings.TrimPrefix(string(data), "\ufeff")
	norm := strings.ReplaceAll(text, "\r\n", "\n")
	if !strings.HasPrefix(norm, "---\n") {
		return privacyFrontmatter{}
	}
	lines := strings.Split(norm, "\n")

	var out privacyFrontmatter
	closed := false
	for i := 1; i < len(lines); i++ {
		if lines[i] == "---" {
			closed = true
			break
		}
		m := privacyFMFieldRE.FindStringSubmatch(lines[i])
		if len(m) != 3 {
			continue
		}
		key := strings.ToLower(m[1])
		val := strings.TrimSpace(m[2])
		lineNo := i + 1
		switch key {
		case "shared":
			if out.shared.present {
				out.shared = privacyField{present: true, line: lineNo, value: ""}
			} else {
				out.shared = privacyField{present: true, line: lineNo, value: val}
			}
		case "schema":
			out.schema = privacyField{present: true, line: lineNo, value: val}
		case "min_check_version":
			out.minCheckVersion = privacyField{present: true, line: lineNo, value: val}
		}
	}
	if !closed {
		return privacyFrontmatter{}
	}
	return out
}

func (pf privacyFrontmatter) isShared() bool {
	return pf.shared.present && pf.shared.value == "true"
}

func (pf privacyFrontmatter) invalidShared() bool {
	return pf.shared.present && pf.shared.value != "true" && pf.shared.value != "false"
}

func parsePositiveDecimal(raw string) (int, bool) {
	if len(raw) == 0 || len(raw) > 9 {
		return 0, false
	}
	for i := range len(raw) {
		if raw[i] < '0' || raw[i] > '9' {
			return 0, false
		}
	}
	v, err := strconv.Atoi(raw)
	return v, err == nil
}

func splitNormalizedLines(data []byte) []string {
	s := strings.ReplaceAll(string(data), "\r\n", "\n")
	s = strings.TrimSuffix(s, "\n")
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

func hasNUL(data []byte) bool {
	return bytes.IndexByte(data, 0) >= 0
}
