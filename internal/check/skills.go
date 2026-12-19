package check

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"

	"github.com/kwanpham2195/agent-stuff/internal/config"
)

const (
	maxSkillNameLen     = 64
	maxSkillDescLen     = 1024
	warnSkillDescLen    = 350
	maxCompatibilityLen = 500
	deadSkillRef        = "github-pr-workflow"
	upstreamPinsRel     = "references/upstream-pins.json"
	externalSkillsFile  = "external-skills.json"
	skillLockFile       = ".skill-lock.json"
)

// SkillsOptions configures CheckSkills.
type SkillsOptions struct {
	WorkspaceID  config.WorkspaceID
	GlobalSkills map[string]struct{}
	CheckLocks   bool
	SkipSecrets  bool
}

var (
	skillNameRE      = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)
	siblingSubdirRE  = regexp.MustCompile(`^[A-Za-z0-9_.-]+/(?:references|scripts|templates)/`)
	upstreamLineRE   = regexp.MustCompile("(?m)^Upstream: `([^`]+)`(?: · `[^`]+`)+[ \\t]*$")
	sha256HexRE      = regexp.MustCompile(`^[0-9a-f]{64}$`)
	sha1HexRE        = regexp.MustCompile(`^[0-9a-f]{40}$`)
	allowedSkillKeys = map[string]bool{
		"name":                     true,
		"description":              true,
		"license":                  true,
		"compatibility":            true,
		"allowed-tools":            true,
		"metadata":                 true,
		"disable-model-invocation": true,
		"argument-hint":            true,
	}
	builtInExternalSkills = map[string]bool{
		"agent-browser":      true,
		"agent-memory-repo":  true,
		"terminal-control":   true,
		"writing-guidelines": true,
	}
	exactLocalRefFiles = map[string]bool{
		"PRD-TEMPLATE.md":    true,
		"ISSUE-TEMPLATE.md":  true,
		"UPSTREAM.md":        true,
		"TRACKER-MAPPING.md": true,
	}
	localRefSuffixes = []string{
		"/TRACKER-MAPPING.md",
		"/PRD-TEMPLATE.md",
		"/ISSUE-TEMPLATE.md",
		"/UPSTREAM.md",
	}
)

type externalSkillsManifest struct {
	excluded map[string]bool
	inSkills map[string]bool
	assets   map[string]map[string]string
}

func isBuiltInExternalSkillPath(repoRel string) bool {
	parts := strings.Split(repoRel, "/")
	return len(parts) >= 2 && parts[0] == "skills" && builtInExternalSkills[parts[1]]
}

// CheckSkills validates skills inside tree for both workspace skills and global/public skill repositories.
func CheckSkills(ctx context.Context, tree SkillTree, opts SkillsOptions) ([]Finding, error) {
	entries, err := tree.List(ctx)
	if err != nil {
		return nil, err
	}

	var extManifest *externalSkillsManifest
	if opts.WorkspaceID == "" {
		m, mFindings, err := loadExternalSkillsManifest(ctx, tree)
		if err != nil {
			return nil, err
		}
		if len(mFindings) > 0 {
			return mFindings, nil
		}
		extManifest = m
	}

	var findings []Finding
	ownedRoots := make(map[string]bool)
	var skillRelPaths []string
	var bundleFilePaths []string
	markdownByRoot := make(map[string][]string)

	topEntries := make(map[string]SkillEntry)
	for _, e := range entries {
		if !strings.Contains(e.RelPath, "/") {
			topEntries[e.RelPath] = e
		}
	}

	if opts.WorkspaceID != "" {
		wsPrefix := string(opts.WorkspaceID) + "-"
		hasEntrypoint := make(map[string]bool)
		for _, e := range entries {
			if !e.IsDir && !e.IsSymlink && strings.HasSuffix(e.RelPath, "/SKILL.md") {
				top := strings.SplitN(e.RelPath, "/", 2)[0]
				if e.RelPath == top+"/SKILL.md" {
					hasEntrypoint[top] = true
				}
			}
		}

		for _, name := range slices.Sorted(maps.Keys(topEntries)) {
			if strings.HasPrefix(name, ".") {
				continue
			}
			te := topEntries[name]
			if te.IsSymlink {
				findings = append(findings, Finding{
					Checker:  "skills",
					Rule:     "skill-symlink",
					Severity: SeverityError,
					Path:     skillDisplayPath(tree, name),
					Message:  fmt.Sprintf("workspace skill %q must be a real directory, not a symlink", name),
				})
				continue
			}
			if !te.IsDir {
				findings = append(findings, Finding{
					Checker:  "skills",
					Rule:     "skill-prefix",
					Severity: SeverityError,
					Path:     skillDisplayPath(tree, name),
					Message:  fmt.Sprintf("workspace skills must live in %s<name>/SKILL.md, got file %q", wsPrefix, name),
				})
				continue
			}
			if !strings.HasPrefix(name, wsPrefix) || len(name) <= len(wsPrefix) {
				findings = append(findings, Finding{
					Checker:  "skills",
					Rule:     "skill-prefix",
					Severity: SeverityError,
					Path:     skillDisplayPath(tree, name),
					Message:  fmt.Sprintf("workspace skill folder %q must start with %q", name, wsPrefix),
				})
			}
			if _, shadowed := opts.GlobalSkills[name]; shadowed {
				findings = append(findings, Finding{
					Checker:  "skills",
					Rule:     "skill-shadow",
					Severity: SeverityError,
					Path:     skillDisplayPath(tree, name),
					Message:  fmt.Sprintf("workspace skill %q shadows a global skill", name),
				})
			}
			if !hasEntrypoint[name] {
				findings = append(findings, Finding{
					Checker:  "skills",
					Rule:     "missing-skill-md",
					Severity: SeverityError,
					Path:     skillDisplayPath(tree, name),
					Message:  fmt.Sprintf("workspace skill folder %q is missing SKILL.md", name),
				})
				continue
			}
			ownedRoots[name] = true
		}
	} else {
		for _, e := range entries {
			if e.IsDir || e.IsSymlink {
				continue
			}
			top := strings.SplitN(e.RelPath, "/", 2)[0]
			if strings.HasPrefix(top, ".") {
				continue
			}
			if te, ok := topEntries[top]; ok && (te.IsSymlink || !te.IsDir) {
				continue
			}
			if extManifest != nil && extManifest.excluded[top] {
				continue
			}
			if path.Base(e.RelPath) == "SKILL.md" {
				ownedRoots[top] = true
			}
		}
	}

	for _, e := range entries {
		if e.IsDir || e.IsSymlink {
			continue
		}
		top := strings.SplitN(e.RelPath, "/", 2)[0]
		if !ownedRoots[top] {
			continue
		}
		bundleFilePaths = append(bundleFilePaths, e.RelPath)
		if path.Base(e.RelPath) == "SKILL.md" {
			skillRelPaths = append(skillRelPaths, e.RelPath)
		}
		if strings.EqualFold(path.Ext(e.RelPath), ".md") {
			markdownByRoot[top] = append(markdownByRoot[top], e.RelPath)
		}
	}
	slices.Sort(skillRelPaths)
	slices.Sort(bundleFilePaths)

	if opts.WorkspaceID == "" && extManifest != nil && len(skillRelPaths) == 0 {
		findings = append(findings, Finding{
			Checker:  "skills",
			Rule:     "missing-skill-md",
			Severity: SeverityError,
			Path:     tree.Root(),
			Message:  "no owned skill entrypoints found",
		})
		return findings, nil
	}

	seenNames := make(map[string]string)
	skillBodies := make(map[string][]byte, len(skillRelPaths))
	scannedSecrets := make(map[string]bool, len(bundleFilePaths))

	for _, rel := range skillRelPaths {
		data, err := tree.ReadFile(ctx, rel)
		if err != nil {
			findings = append(findings, Finding{
				Checker:  "skills",
				Rule:     "read-error",
				Severity: SeverityError,
				Path:     skillDisplayPath(tree, rel),
				Message:  fmt.Sprintf("read SKILL.md: %v", err),
			})
			continue
		}
		skillBodies[rel] = data
		scannedSecrets[rel] = true
		findings = append(findings, validateSkillFile(ctx, tree, rel, data, seenNames, opts, extManifest)...)
		if !opts.SkipSecrets {
			findings = append(findings, scanTextSecrets(skillDisplayPath(tree, rel), data)...)
		}
	}

	// Check Markdown links across non-template *.md files inside owned skill bundles.
	for _, top := range slices.Sorted(maps.Keys(markdownByRoot)) {
		paths := markdownByRoot[top]
		slices.Sort(paths)
		for _, mdRel := range paths {
			if path.Base(mdRel) == "SKILL.md" || isTemplateMarkdown(mdRel) {
				continue
			}
			data, err := tree.ReadFile(ctx, mdRel)
			if err != nil {
				findings = append(findings, Finding{
					Checker:  "skills",
					Rule:     "read-error",
					Severity: SeverityError,
					Path:     skillDisplayPath(tree, mdRel),
					Message:  fmt.Sprintf("read Markdown file: %v", err),
				})
				continue
			}
			scannedSecrets[mdRel] = true
			skillDir := top
			findings = append(findings, validateSkillMarkdownLinks(ctx, tree, mdRel, skillDir, data, opts.WorkspaceID != "", extManifest)...)
			if !opts.SkipSecrets {
				findings = append(findings, scanTextSecrets(skillDisplayPath(tree, mdRel), data)...)
			}
		}
	}

	// Scan remaining skill scripts, templates, and supporting text files for embedded secrets.
	if !opts.SkipSecrets {
		for _, rel := range bundleFilePaths {
			if scannedSecrets[rel] {
				continue
			}
			data, err := tree.ReadFile(ctx, rel)
			if err != nil {
				findings = append(findings, Finding{
					Checker:  "skills",
					Rule:     "read-error",
					Severity: SeverityError,
					Path:     skillDisplayPath(tree, rel),
					Message:  fmt.Sprintf("read skill file: %v", err),
				})
				continue
			}
			findings = append(findings, scanTextSecrets(skillDisplayPath(tree, rel), data)...)
		}
	}

	if opts.WorkspaceID == "" {
		pinFindings, err := validateUpstreamPins(ctx, tree, skillRelPaths, skillBodies)
		if err != nil {
			return nil, err
		}
		findings = append(findings, pinFindings...)

		if opts.CheckLocks {
			lockFindings, err := validateSkillLock(ctx, tree)
			if err != nil {
				return nil, err
			}
			findings = append(findings, lockFindings...)
		}
	}

	return findings, nil
}

func loadExternalSkillsManifest(ctx context.Context, tree SkillTree) (*externalSkillsManifest, []Finding, error) {
	raw, ok, err := tree.ReadParentFile(ctx, externalSkillsFile)
	if err != nil || !ok {
		return nil, nil, err
	}

	var parsed struct {
		Skills []struct {
			Name   string            `json:"name"`
			Assets map[string]string `json:"assets"`
		} `json:"skills"`
		Bundles []struct {
			Path string `json:"path"`
		} `json:"bundles"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, []Finding{{
			Checker:  "skills",
			Rule:     "external-skills-manifest",
			Severity: SeverityError,
			Path:     externalSkillsFile,
			Message:  fmt.Sprintf("invalid %s: %v", externalSkillsFile, err),
		}}, nil
	}

	m := &externalSkillsManifest{
		excluded: make(map[string]bool),
		inSkills: make(map[string]bool),
		assets:   make(map[string]map[string]string),
	}
	for _, item := range parsed.Skills {
		if item.Name != "" {
			m.excluded[item.Name] = true
			m.inSkills[item.Name] = true
			if len(item.Assets) > 0 {
				m.assets[item.Name] = item.Assets
			}
		}
	}
	for _, b := range parsed.Bundles {
		clean := strings.TrimPrefix(path.Clean(strings.ReplaceAll(b.Path, "\\", "/")), "./")
		parts := strings.Split(clean, "/")
		if len(parts) >= 3 && parts[0] == ".agents" && parts[1] == "skills" && parts[2] != "" {
			m.excluded[parts[2]] = true
		}
	}
	return m, nil, nil
}

func validateSkillFile(
	ctx context.Context,
	tree SkillTree,
	rel string,
	data []byte,
	seenNames map[string]string,
	opts SkillsOptions,
	extManifest *externalSkillsManifest,
) []Finding {
	disp := skillDisplayPath(tree, rel)
	rawFM, _, _, hasFM, err := extractFrontmatter(data)
	if err != nil {
		return []Finding{{
			Checker:  "skills",
			Rule:     "frontmatter",
			Severity: SeverityError,
			Path:     disp,
			Line:     1,
			Message:  err.Error(),
		}}
	}
	if !hasFM {
		return []Finding{{
			Checker:  "skills",
			Rule:     "frontmatter",
			Severity: SeverityError,
			Path:     disp,
			Line:     1,
			Message:  "missing YAML frontmatter",
		}}
	}

	_, fields, dups, err := parseYAMLMapping(rawFM)
	if err != nil {
		return []Finding{{
			Checker:  "skills",
			Rule:     "frontmatter",
			Severity: SeverityError,
			Path:     disp,
			Line:     1,
			Message:  fmt.Sprintf("invalid YAML frontmatter: %v", err),
		}}
	}

	var findings []Finding
	if len(dups) > 0 {
		findings = append(findings, Finding{
			Checker:  "skills",
			Rule:     "frontmatter",
			Severity: SeverityError,
			Path:     disp,
			Line:     1,
			Message:  fmt.Sprintf("duplicate frontmatter keys: %s", strings.Join(dups, ", ")),
		})
	}

	var unsupported []string
	for k := range fields {
		if !allowedSkillKeys[k] {
			unsupported = append(unsupported, k)
		}
	}
	if len(unsupported) > 0 {
		slices.Sort(unsupported)
		findings = append(findings, Finding{
			Checker:  "skills",
			Rule:     "unsupported-field",
			Severity: SeverityError,
			Path:     disp,
			Line:     1,
			Message:  fmt.Sprintf("unsupported frontmatter fields: %s", strings.Join(unsupported, ", ")),
		})
	}

	disableModelInvocation := false
	if dmiNode, hasDMI := fields["disable-model-invocation"]; hasDMI {
		if dmiNode.Kind != yaml.ScalarNode || dmiNode.Tag != "!!bool" {
			findings = append(findings, Finding{
				Checker:  "skills",
				Rule:     "invalid-field",
				Severity: SeverityError,
				Path:     disp,
				Line:     dmiNode.Line + 1,
				Message:  "`disable-model-invocation` must be a boolean",
			})
		} else {
			disableModelInvocation = dmiNode.Value == "true"
		}
	}

	if compNode, hasComp := fields["compatibility"]; hasComp {
		compVal, ok := scalarString(compNode)
		if !ok || utf8.RuneCountInString(compVal) > maxCompatibilityLen {
			findings = append(findings, Finding{
				Checker:  "skills",
				Rule:     "invalid-field",
				Severity: SeverityError,
				Path:     disp,
				Line:     compNode.Line + 1,
				Message:  fmt.Sprintf("`compatibility` must be nonempty text of at most %d characters", maxCompatibilityLen),
			})
		}
	}

	skillDir := path.Dir(rel)
	parentDirName := path.Base(skillDir)
	nameVal, ok := scalarString(fields["name"])
	if !ok {
		findings = append(findings, Finding{
			Checker:  "skills",
			Rule:     "missing-name",
			Severity: SeverityError,
			Path:     disp,
			Line:     fieldLine(fields, "name"),
			Message:  "missing non-empty `name`",
		})
	} else if prevRel, dup := seenNames[nameVal]; dup {
		findings = append(findings, Finding{
			Checker:  "skills",
			Rule:     "duplicate-name",
			Severity: SeverityError,
			Path:     disp,
			Line:     fieldLine(fields, "name"),
			Message:  fmt.Sprintf("duplicate skill name %q also in %s", nameVal, skillDisplayPath(tree, prevRel)),
		})
	} else {
		seenNames[nameVal] = rel
		if !skillNameRE.MatchString(nameVal) || len(nameVal) > maxSkillNameLen {
			findings = append(findings, Finding{
				Checker:  "skills",
				Rule:     "invalid-name",
				Severity: SeverityError,
				Path:     disp,
				Line:     fieldLine(fields, "name"),
				Message:  fmt.Sprintf("invalid skill name %q", nameVal),
			})
		}
		if nameVal != parentDirName {
			findings = append(findings, Finding{
				Checker:  "skills",
				Rule:     "name-mismatch",
				Severity: SeverityError,
				Path:     disp,
				Line:     fieldLine(fields, "name"),
				Message:  fmt.Sprintf("name %q must match skill directory %q", nameVal, parentDirName),
			})
		}
	}

	descVal, ok := scalarString(fields["description"])
	if !ok {
		findings = append(findings, Finding{
			Checker:  "skills",
			Rule:     "missing-description",
			Severity: SeverityError,
			Path:     disp,
			Line:     fieldLine(fields, "description"),
			Message:  "missing non-empty `description`",
		})
	} else {
		descLen := utf8.RuneCountInString(descVal)
		if descLen > maxSkillDescLen || strings.ContainsAny(descVal, "<>") {
			findings = append(findings, Finding{
				Checker:  "skills",
				Rule:     "invalid-description",
				Severity: SeverityError,
				Path:     disp,
				Line:     fieldLine(fields, "description"),
				Message:  "description must be at most 1024 characters without angle brackets",
			})
		}
		if descLen > warnSkillDescLen {
			findings = append(findings, Finding{
				Checker:  "skills",
				Rule:     "long-description",
				Severity: SeverityWarning,
				Path:     disp,
				Line:     fieldLine(fields, "description"),
				Message:  fmt.Sprintf("long description (%d chars)", descLen),
			})
		}
	}

	// Verify agents/openai.yaml invocation policy parity (*bool defaults to true).
	policyRel := path.Join(skillDir, "agents/openai.yaml")
	if tree.Exists(ctx, policyRel) {
		policyBytes, err := tree.ReadFile(ctx, policyRel)
		if err != nil {
			findings = append(findings, Finding{
				Checker:  "skills",
				Rule:     "invalid-openai-yaml",
				Severity: SeverityError,
				Path:     skillDisplayPath(tree, policyRel),
				Message:  fmt.Sprintf("read agents/openai.yaml: %v", err),
			})
		} else {
			allowImplicit, ok := parseAllowImplicitInvocation(policyBytes)
			if !ok {
				findings = append(findings, Finding{
					Checker:  "skills",
					Rule:     "invalid-openai-yaml",
					Severity: SeverityError,
					Path:     skillDisplayPath(tree, policyRel),
					Message:  "invalid agents/openai.yaml",
				})
			} else if disableModelInvocation != !allowImplicit {
				findings = append(findings, Finding{
					Checker:  "skills",
					Rule:     "invocation-policy-mismatch",
					Severity: SeverityError,
					Path:     disp,
					Message:  "disable-model-invocation and agents/openai.yaml policy.allow_implicit_invocation disagree",
				})
			}
		}
	} else if disableModelInvocation {
		findings = append(findings, Finding{
			Checker:  "skills",
			Rule:     "invocation-policy-mismatch",
			Severity: SeverityError,
			Path:     disp,
			Message:  "disable-model-invocation is true but agents/openai.yaml is missing",
		})
	}

	if strings.Contains(string(data), deadSkillRef) {
		findings = append(findings, Finding{
			Checker:  "skills",
			Rule:     "stale-skill-reference",
			Severity: SeverityError,
			Path:     disp,
			Message:  fmt.Sprintf("stale skill reference %q", deadSkillRef),
		})
	}

	isWorkspace := opts.WorkspaceID != ""
	bundleRoot := strings.SplitN(rel, "/", 2)[0]
	findings = append(findings, validateSkillMarkdownLinks(ctx, tree, rel, bundleRoot, data, isWorkspace, extManifest)...)
	if shouldCheckSkillBacktickRefs(rel, isWorkspace) {
		findings = append(findings, validateSkillBacktickRefs(ctx, tree, rel, bundleRoot, data, isWorkspace, extManifest)...)
	}

	return findings
}

func parseAllowImplicitInvocation(data []byte) (bool, bool) {
	if bytes.Contains(data, []byte{0}) {
		return false, false
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return false, false
	}
	if len(doc.Content) == 0 {
		return true, true
	}
	root := doc.Content[0]
	if root.Kind != yaml.MappingNode {
		return false, false
	}

	for i := 0; i+1 < len(root.Content); i += 2 {
		if root.Content[i].Value != "policy" {
			continue
		}
		pNode := root.Content[i+1]
		if pNode.Kind == yaml.ScalarNode && pNode.Tag == "!!null" {
			return true, true
		}
		if pNode.Kind != yaml.MappingNode {
			return false, false
		}
		for j := 0; j+1 < len(pNode.Content); j += 2 {
			if pNode.Content[j].Value != "allow_implicit_invocation" {
				continue
			}
			vNode := pNode.Content[j+1]
			if vNode.Kind != yaml.ScalarNode || vNode.Tag != "!!bool" {
				return false, false
			}
			return vNode.Value == "true", true
		}
	}
	return true, true
}

func shouldCheckSkillBacktickRefs(rel string, isWorkspace bool) bool {
	if isWorkspace {
		return true
	}
	top := strings.SplitN(rel, "/", 2)[0]
	if top == "pstack" || strings.HasPrefix(top, "plannotator") {
		return false
	}
	return true
}

func validateSkillMarkdownLinks(
	ctx context.Context,
	tree SkillTree,
	fileRel, bundleRoot string,
	data []byte,
	isWorkspace bool,
	extManifest *externalSkillsManifest,
) []Finding {
	scan := scanMarkdown(data)
	disp := skillDisplayPath(tree, fileRel)
	var findings []Finding

	for _, link := range scan.Links {
		raw := strings.TrimSpace(link.Target)
		if raw == "" || raw == "?" || strings.HasPrefix(raw, "#") || strings.HasPrefix(raw, "?") {
			continue
		}
		if uriSchemeRE.MatchString(raw) || strings.HasPrefix(raw, "//") || strings.HasPrefix(raw, "<") || strings.HasPrefix(raw, "{") {
			continue
		}

		noQuery := raw
		if idx := strings.IndexByte(noQuery, '?'); idx >= 0 {
			noQuery = noQuery[:idx]
		}
		if idx := strings.IndexByte(noQuery, '#'); idx >= 0 {
			noQuery = noQuery[:idx]
		}
		unescaped, err := url.PathUnescape(strings.TrimSpace(noQuery))
		if err != nil {
			findings = append(findings, Finding{
				Checker:  "skills",
				Rule:     "missing-reference",
				Severity: SeverityError,
				Path:     disp,
				Line:     link.Line,
				Message:  fmt.Sprintf("invalid link target %q", link.Target),
			})
			continue
		}
		if unescaped == "" {
			continue
		}

		if isWorkspace {
			if f, ok := checkWorkspaceSkillTarget(ctx, tree, fileRel, bundleRoot, disp, link.Line, link.Target, unescaped); !ok {
				findings = append(findings, f)
			}
			continue
		}

		if strings.HasPrefix(unescaped, "/") || strings.HasPrefix(unescaped, "~") || strings.HasPrefix(unescaped, "$") {
			continue
		}
		if !checkGlobalSkillTarget(ctx, tree, fileRel, unescaped, extManifest) {
			findings = append(findings, Finding{
				Checker:  "skills",
				Rule:     "missing-reference",
				Severity: SeverityError,
				Path:     disp,
				Line:     link.Line,
				Message:  fmt.Sprintf("missing referenced file %q", link.Target),
			})
		}
	}
	return findings
}

func validateSkillBacktickRefs(
	ctx context.Context,
	tree SkillTree,
	fileRel, bundleRoot string,
	data []byte,
	isWorkspace bool,
	extManifest *externalSkillsManifest,
) []Finding {
	upstreamLines := make(map[int]bool)
	for i, line := range splitNormalizedLines(data) {
		if strings.HasPrefix(line, "Upstream: ") {
			upstreamLines[i+1] = true
		}
	}

	scan := scanMarkdown(data)
	disp := skillDisplayPath(tree, fileRel)
	var findings []Finding

	for _, span := range scan.CodeSpans {
		if upstreamLines[span.Line] {
			continue
		}
		cleaned := strings.TrimSpace(span.Text)
		cleaned = strings.TrimLeft(cleaned, "<>,;:")
		cleaned = strings.TrimRight(cleaned, "<>,.;:")
		if cleaned == "" || strings.HasPrefix(cleaned, "http://") || strings.HasPrefix(cleaned, "https://") || strings.HasPrefix(cleaned, "mailto:") {
			continue
		}

		for tok := range strings.FieldsSeq(cleaned) {
			tok = strings.Trim(tok, "\"'()[],;:")
			tok = strings.TrimRight(tok, ".")
			if tok == "" || tok == "bash" || tok == "sh" || tok == "python" || tok == "python3" || tok == "node" {
				continue
			}
			if idx := strings.IndexByte(tok, '#'); idx >= 0 {
				tok = tok[:idx]
			}
			if !looksLikeSkillLocalRef(tok) {
				continue
			}

			if isWorkspace {
				if f, ok := checkWorkspaceSkillTarget(ctx, tree, fileRel, bundleRoot, disp, span.Line, tok, tok); !ok {
					findings = append(findings, f)
				}
				continue
			}

			if !checkGlobalSkillTarget(ctx, tree, fileRel, tok, extManifest) {
				findings = append(findings, Finding{
					Checker:  "skills",
					Rule:     "missing-reference",
					Severity: SeverityError,
					Path:     disp,
					Line:     span.Line,
					Message:  fmt.Sprintf("missing referenced file %q", tok),
				})
			}
		}
	}
	return findings
}

func looksLikeSkillLocalRef(tok string) bool {
	if strings.HasPrefix(tok, "<skill-dir>/") || strings.HasPrefix(tok, "$") || strings.HasPrefix(tok, "/") || strings.HasPrefix(tok, "~") {
		return false
	}
	for _, prefix := range []string{"references/", "scripts/", "templates/", "../", "./", "skills/", ".agents/workspace/"} {
		if strings.HasPrefix(tok, prefix) {
			return true
		}
	}
	if exactLocalRefFiles[tok] || siblingSubdirRE.MatchString(tok) {
		return true
	}
	for _, suf := range localRefSuffixes {
		if strings.HasSuffix(tok, suf) {
			return true
		}
	}
	return false
}

func checkWorkspaceSkillTarget(
	ctx context.Context,
	tree SkillTree,
	fileRel, bundleRoot, dispPath string,
	lineNo int,
	rawTarget, unescaped string,
) (Finding, bool) {
	if strings.HasPrefix(unescaped, "/") || strings.HasPrefix(unescaped, "~") {
		return Finding{
			Checker:  "skills",
			Rule:     "workspace-skill-link-escape",
			Severity: SeverityError,
			Path:     dispPath,
			Line:     lineNo,
			Message:  fmt.Sprintf("workspace skill link %q must stay inside its bundle or .agents/workspace/", rawTarget),
		}, false
	}
	if rest, ok := strings.CutPrefix(unescaped, ".agents/workspace/"); ok {
		cleanWS := path.Clean(rest)
		if cleanWS == "." || cleanWS == ".." || strings.HasPrefix(cleanWS, "../") {
			return Finding{
				Checker:  "skills",
				Rule:     "workspace-skill-link-escape",
				Severity: SeverityError,
				Path:     dispPath,
				Line:     lineNo,
				Message:  fmt.Sprintf("workspace skill link %q escapes workspace root", rawTarget),
			}, false
		}
		if !tree.ParentExists(ctx, cleanWS) {
			return Finding{
				Checker:  "skills",
				Rule:     "missing-reference",
				Severity: SeverityError,
				Path:     dispPath,
				Line:     lineNo,
				Message:  fmt.Sprintf("missing workspace file referenced by %q", rawTarget),
			}, false
		}
		return Finding{}, true
	}

	if strings.HasPrefix(unescaped, "skills/") {
		return Finding{
			Checker:  "skills",
			Rule:     "workspace-skill-link-escape",
			Severity: SeverityError,
			Path:     dispPath,
			Line:     lineNo,
			Message:  fmt.Sprintf("workspace skill link %q leaves bundle %s/", rawTarget, bundleRoot),
		}, false
	}

	joined := path.Clean(path.Join(path.Dir(fileRel), unescaped))
	if joined != bundleRoot && !strings.HasPrefix(joined, bundleRoot+"/") {
		return Finding{
			Checker:  "skills",
			Rule:     "workspace-skill-link-escape",
			Severity: SeverityError,
			Path:     dispPath,
			Line:     lineNo,
			Message:  fmt.Sprintf("workspace skill link %q escapes bundle %s/", rawTarget, bundleRoot),
		}, false
	}
	if !tree.Exists(ctx, joined) {
		return Finding{
			Checker:  "skills",
			Rule:     "missing-reference",
			Severity: SeverityError,
			Path:     dispPath,
			Line:     lineNo,
			Message:  fmt.Sprintf("missing referenced file %q", rawTarget),
		}, false
	}
	return Finding{}, true
}

func checkGlobalSkillTarget(
	ctx context.Context,
	tree SkillTree,
	fileRel, token string,
	extManifest *externalSkillsManifest,
) bool {
	if rest, ok := strings.CutPrefix(token, "skills/"); ok {
		cleanRest := path.Clean(rest)
		if checkTreeRefAvailable(ctx, tree, cleanRest, extManifest) {
			return true
		}
		topSeg := strings.SplitN(cleanRest, "/", 2)[0]
		if extManifest != nil && extManifest.inSkills[topSeg] {
			return false
		}
		return tree.ParentExists(ctx, token)
	}
	if strings.HasPrefix(token, "../") || strings.HasPrefix(token, "./") ||
		strings.HasPrefix(token, "references/") || strings.HasPrefix(token, "scripts/") || strings.HasPrefix(token, "templates/") {
		clean := path.Clean(path.Join(path.Dir(fileRel), token))
		if clean != ".." && !strings.HasPrefix(clean, "../") {
			return checkTreeRefAvailable(ctx, tree, clean, extManifest)
		}
		if parentRel, ok := strings.CutPrefix(clean, "../"); ok && !strings.HasPrefix(parentRel, "../") {
			if extManifest != nil && (parentRel == "context" || strings.HasPrefix(parentRel, "context/")) {
				return true
			}
			return tree.ParentExists(ctx, parentRel)
		}
		return false
	}

	if siblingSubdirRE.MatchString(token) {
		if checkTreeRefAvailable(ctx, tree, path.Clean(token), extManifest) {
			return true
		}
	}
	localClean := path.Clean(path.Join(path.Dir(fileRel), token))
	return checkTreeRefAvailable(ctx, tree, localClean, extManifest)
}

func checkTreeRefAvailable(ctx context.Context, tree SkillTree, rel string, extManifest *externalSkillsManifest) bool {
	if rel == "." || rel == ".." || strings.HasPrefix(rel, "../") {
		return false
	}
	topSeg := strings.SplitN(rel, "/", 2)[0]
	if extManifest != nil && extManifest.inSkills[topSeg] {
		assets := extManifest.assets[topSeg]
		subRel := strings.TrimPrefix(rel, topSeg+"/")
		expected, hasAsset := assets[subRel]
		if !hasAsset || !sha256HexRE.MatchString(expected) {
			return false
		}
		data, err := tree.ReadFile(ctx, rel)
		if err != nil {
			return false
		}
		sum := sha256.Sum256(data)
		return hex.EncodeToString(sum[:]) == expected
	}
	if tree.Exists(ctx, rel) {
		return true
	}
	if extManifest == nil && builtInExternalSkills[topSeg] {
		return true
	}
	return false
}

func validateUpstreamPins(
	ctx context.Context,
	tree SkillTree,
	skillRelPaths []string,
	skillBodies map[string][]byte,
) ([]Finding, error) {
	pins := make(map[string]string)
	var findings []Finding

	pinsBytes, err := tree.ReadFile(ctx, upstreamPinsRel)
	if err == nil {
		if jsonErr := json.Unmarshal(pinsBytes, &pins); jsonErr != nil {
			findings = append(findings, Finding{
				Checker:  "skills",
				Rule:     "invalid-upstream-pin",
				Severity: SeverityError,
				Path:     skillDisplayPath(tree, upstreamPinsRel),
				Message:  fmt.Sprintf("invalid JSON in upstream-pins.json: %v", jsonErr),
			})
		} else {
			for repo, rev := range pins {
				if !sha1HexRE.MatchString(rev) {
					findings = append(findings, Finding{
						Checker:  "skills",
						Rule:     "invalid-upstream-pin",
						Severity: SeverityError,
						Path:     skillDisplayPath(tree, upstreamPinsRel),
						Message:  fmt.Sprintf("upstream pin %q requires a full 40-char commit SHA, got %q", repo, rev),
					})
				}
			}
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("read %s: %w", upstreamPinsRel, err)
	}

	for _, rel := range skillRelPaths {
		text := string(skillBodies[rel])
		if !strings.Contains(text, "\nUpstream: ") && !strings.HasPrefix(text, "Upstream: ") {
			continue
		}
		disp := skillDisplayPath(tree, rel)
		m := upstreamLineRE.FindStringSubmatch(text)
		if len(m) != 2 {
			findings = append(findings, Finding{
				Checker:  "skills",
				Rule:     "malformed-upstream-line",
				Severity: SeverityError,
				Path:     disp,
				Message:  "malformed `Upstream:` line",
			})
			continue
		}
		if _, pinned := pins[m[1]]; !pinned {
			findings = append(findings, Finding{
				Checker:  "skills",
				Rule:     "missing-upstream-pin",
				Severity: SeverityError,
				Path:     disp,
				Message:  fmt.Sprintf("upstream repository %q has no entry in %s", m[1], upstreamPinsRel),
			})
		}
	}

	return findings, nil
}

func validateSkillLock(ctx context.Context, tree SkillTree) ([]Finding, error) {
	raw, ok, err := tree.ReadParentFile(ctx, skillLockFile)
	if err != nil || !ok {
		return nil, err
	}
	var parsed struct {
		Skills map[string]struct {
			SkillPath string `json:"skillPath"`
		} `json:"skills"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return []Finding{{
			Checker:  "skills",
			Rule:     "skill-lock",
			Severity: SeverityError,
			Path:     skillLockFile,
			Message:  fmt.Sprintf("invalid %s: %v", skillLockFile, err),
		}}, nil
	}

	var missing []string
	for _, name := range slices.Sorted(maps.Keys(parsed.Skills)) {
		sp := strings.TrimSpace(parsed.Skills[name].SkillPath)
		if sp != "" && !tree.ParentExists(ctx, sp) {
			missing = append(missing, fmt.Sprintf("%s -> %s", name, sp))
		}
	}
	if len(missing) == 0 {
		return nil, nil
	}
	sample := strings.Join(missing[:min(len(missing), 8)], "; ")
	if len(missing) > 8 {
		sample += fmt.Sprintf("; +%d more", len(missing)-8)
	}
	return []Finding{{
		Checker:  "skills",
		Rule:     "skill-lock",
		Severity: SeverityWarning,
		Path:     skillLockFile,
		Message:  fmt.Sprintf("%d missing skillPath entries: %s", len(missing), sample),
	}}, nil
}

func skillDisplayPath(tree SkillTree, rel string) string {
	return path.Join(path.Base(tree.Root()), rel)
}
