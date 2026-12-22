package check

import (
	"context"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"

	"github.com/kwanpham2195/agent-stuff/internal/config"
	"github.com/kwanpham2195/agent-stuff/internal/gitx"
)

var (
	forbiddenLegacyKeys = map[string]bool{
		"progress":               true,
		"next_action":            true,
		"blocker":                true,
		"updated":                true,
		"workflow_stage":         true,
		"current_artifact":       true,
		"checkpoint_date_source": true,
		"brief_checked_at":       true,
		"brief_attention":        true,
	}
	ownerThreadRE = regexp.MustCompile(
		`^t3-thread://(?:v1/(?:[A-Za-z0-9._~:-]|%[0-9A-Fa-f]{2})+|v2/(?:[A-Za-z0-9._~:-]|%[0-9A-Fa-f]{2})+/(?:[A-Za-z0-9._~:-]|%[0-9A-Fa-f]{2})+)$`,
	)
	recordIDRE     = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
	workIndexRE    = regexp.MustCompile(`^work/([^/]+)/index\.md$`)
	projectIdxRE   = regexp.MustCompile(`^projects/([^/]+)/index\.md$`)
	decisionDocRE  = regexp.MustCompile(`^(?:(work|projects)/([^/]+)|knowledge)/decisions/[^/]+\.md$`)
	isoDateRE      = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	validWorkflows = map[string]bool{
		"oneshot":  true,
		"rpi":      true,
		"prd":      true,
		"freeform": true,
	}
	validRecordStatuses = map[string]bool{
		"open":    true,
		"done":    true,
		"dropped": true,
	}
	validWorkspaceStatuses = map[string]bool{
		"active":   true,
		"archived": true,
		"inactive": true,
	}
)

type frontmatterChecker struct{}

func (frontmatterChecker) Name() string {
	return "frontmatter"
}

func (frontmatterChecker) Run(ctx context.Context, snap *gitx.Snapshot, req Request) ([]Finding, error) {
	wsID := effectiveWorkspaceID(ctx, snap, req)
	var findings []Finding
	records := &recordSet{snap: snap}

	for _, p := range snap.ChangedOrder {
		entry := snap.Changed[p]
		if entry == nil || !entry.DataLoaded {
			continue
		}
		if entry.Mode != "100644" && entry.Mode != "100755" {
			continue
		}
		if hasNUL(entry.Data) || !utf8.Valid(entry.Data) {
			continue
		}
		ext := strings.ToLower(path.Ext(entry.Path))
		if ext != ".md" && ext != ".markdown" {
			continue
		}

		findings = append(findings, validateMarkdownFrontmatter(ctx, snap, entry.Path, entry.Data, req.WorkspaceID, wsID)...)

		linked, err := records.check(ctx, entry.Path, entry.Data)
		if err != nil {
			return nil, err
		}
		findings = append(findings, linked...)
	}

	return findings, nil
}

func validateMarkdownFrontmatter(
	ctx context.Context,
	snap *gitx.Snapshot,
	relPath string,
	data []byte,
	explicitWSID, detectedWSID config.WorkspaceID,
) []Finding {
	workMatch := workIndexRE.FindStringSubmatch(relPath)
	projMatch := projectIdxRE.FindStringSubmatch(relPath)
	isWork := len(workMatch) == 2
	isProj := len(projMatch) == 2
	requiresRecordFM := isWork || isProj

	raw, _, _, hasFM, err := extractFrontmatter(data)
	if err != nil {
		return []Finding{{
			Checker:  "frontmatter",
			Rule:     "unterminated-frontmatter",
			Severity: SeverityError,
			Path:     relPath,
			Line:     1,
			Message:  err.Error(),
		}}
	}
	if !hasFM {
		if requiresRecordFM {
			return []Finding{{
				Checker:  "frontmatter",
				Rule:     "missing-frontmatter",
				Severity: SeverityError,
				Path:     relPath,
				Line:     1,
				Message:  "canonical record requires YAML frontmatter",
			}}
		}
		return nil
	}

	_, fields, dups, err := parseYAMLMapping(raw)
	if err != nil {
		return []Finding{{
			Checker:  "frontmatter",
			Rule:     "invalid-yaml",
			Severity: SeverityError,
			Path:     relPath,
			Line:     1,
			Message:  fmt.Sprintf("invalid frontmatter YAML: %v", err),
		}}
	}

	var findings []Finding
	if len(dups) > 0 {
		findings = append(findings, Finding{
			Checker:  "frontmatter",
			Rule:     "duplicate-key",
			Severity: SeverityError,
			Path:     relPath,
			Line:     1,
			Message:  fmt.Sprintf("duplicate frontmatter keys: %s", strings.Join(dups, ", ")),
		})
	}

	if otNode, ok := fields["owner_thread"]; ok {
		if val, ok := scalarString(otNode); !ok || !ownerThreadRE.MatchString(val) {
			findings = append(findings, Finding{
				Checker:  "frontmatter",
				Rule:     "owner-thread",
				Severity: SeverityError,
				Path:     relPath,
				Line:     otNode.Line + 1,
				Message:  "owner_thread must be a t3-thread://v1/<thread> or t3-thread://v2/<environment>/<thread> link",
			})
		}
	}

	typeVal, _ := scalarString(fields["type"])
	if relPath == "AGENTS.md" && (typeVal == "workspace" || explicitWSID != "") {
		findings = append(findings, validateWorkspaceFrontmatter(relPath, fields, explicitWSID)...)
		return findings
	}

	if isWork || isProj {
		kind := "work"
		expectedID := ""
		if isWork {
			expectedID = workMatch[1]
		} else {
			kind = "project"
			expectedID = projMatch[1]
		}
		findings = append(findings, validateRecordFrontmatter(ctx, snap, relPath, fields, kind, expectedID, detectedWSID)...)
		return findings
	}

	if decMatch := decisionDocRE.FindStringSubmatch(relPath); len(decMatch) == 3 && typeVal == "decision" {
		findings = append(findings, validateDecisionFrontmatter(relPath, fields, decMatch[1], decMatch[2])...)
	}

	return findings
}

func validateWorkspaceFrontmatter(relPath string, fields map[string]*yaml.Node, explicitWSID config.WorkspaceID) []Finding {
	var findings []Finding

	if bad := findLegacyKeys(fields); len(bad) > 0 {
		findings = append(findings, Finding{
			Checker:  "frontmatter",
			Rule:     "legacy-frontmatter-key",
			Severity: SeverityError,
			Path:     relPath,
			Line:     1,
			Message:  fmt.Sprintf("forbidden legacy frontmatter properties: %s", strings.Join(bad, ", ")),
		})
	}

	if t, ok := scalarString(fields["type"]); !ok || t != "workspace" {
		findings = append(findings, Finding{
			Checker:  "frontmatter",
			Rule:     "workspace-frontmatter",
			Severity: SeverityError,
			Path:     relPath,
			Line:     fieldLine(fields, "type"),
			Message:  `workspace AGENTS.md must set type: workspace`,
		})
	}

	idVal, ok := scalarString(fields["id"])
	if !ok {
		findings = append(findings, Finding{
			Checker:  "frontmatter",
			Rule:     "workspace-frontmatter",
			Severity: SeverityError,
			Path:     relPath,
			Line:     fieldLine(fields, "id"),
			Message:  "workspace AGENTS.md must set non-empty id",
		})
	} else if parsedID, err := config.ParseWorkspaceID(idVal); err != nil {
		findings = append(findings, Finding{
			Checker:  "frontmatter",
			Rule:     "workspace-frontmatter",
			Severity: SeverityError,
			Path:     relPath,
			Line:     fieldLine(fields, "id"),
			Message:  err.Error(),
		})
	} else if explicitWSID != "" && parsedID != explicitWSID {
		findings = append(findings, Finding{
			Checker:  "frontmatter",
			Rule:     "workspace-frontmatter",
			Severity: SeverityError,
			Path:     relPath,
			Line:     fieldLine(fields, "id"),
			Message:  fmt.Sprintf("workspace id %q does not match registered workspace %q", parsedID, explicitWSID),
		})
	}

	if st, ok := scalarString(fields["status"]); !ok || !validWorkspaceStatuses[st] {
		findings = append(findings, Finding{
			Checker:  "frontmatter",
			Rule:     "workspace-frontmatter",
			Severity: SeverityError,
			Path:     relPath,
			Line:     fieldLine(fields, "status"),
			Message:  "workspace status must be active, archived, or inactive",
		})
	}

	shNode, hasShared := fields["shared"]
	if !hasShared || shNode.Kind != yaml.ScalarNode || shNode.Tag != "!!bool" {
		findings = append(findings, Finding{
			Checker:  "frontmatter",
			Rule:     "workspace-frontmatter",
			Severity: SeverityError,
			Path:     relPath,
			Line:     fieldLine(fields, "shared"),
			Message:  "workspace shared must be a boolean (true or false)",
		})
	}

	return findings
}

func validateRecordFrontmatter(
	ctx context.Context,
	snap *gitx.Snapshot,
	relPath string,
	fields map[string]*yaml.Node,
	kind, expectedID string,
	detectedWSID config.WorkspaceID,
) []Finding {
	var findings []Finding

	if bad := findLegacyKeys(fields); len(bad) > 0 {
		findings = append(findings, Finding{
			Checker:  "frontmatter",
			Rule:     "legacy-frontmatter-key",
			Severity: SeverityError,
			Path:     relPath,
			Line:     1,
			Message:  fmt.Sprintf("forbidden legacy frontmatter properties: %s", strings.Join(bad, ", ")),
		})
	}

	if t, ok := scalarString(fields["type"]); !ok || t != kind {
		findings = append(findings, Finding{
			Checker:  "frontmatter",
			Rule:     "record-metadata",
			Severity: SeverityError,
			Path:     relPath,
			Line:     fieldLine(fields, "type"),
			Message:  fmt.Sprintf("record type must be %q", kind),
		})
	}

	wsVal, ok := scalarString(fields["workspace"])
	if !ok {
		findings = append(findings, Finding{
			Checker:  "frontmatter",
			Rule:     "record-metadata",
			Severity: SeverityError,
			Path:     relPath,
			Line:     fieldLine(fields, "workspace"),
			Message:  "workspace must be nonempty text",
		})
	} else if detectedWSID != "" && wsVal != string(detectedWSID) {
		findings = append(findings, Finding{
			Checker:  "frontmatter",
			Rule:     "record-metadata",
			Severity: SeverityError,
			Path:     relPath,
			Line:     fieldLine(fields, "workspace"),
			Message:  fmt.Sprintf("workspace %q does not match repository workspace %q", wsVal, detectedWSID),
		})
	}

	if idVal, ok := scalarString(fields["id"]); !ok || idVal != expectedID {
		findings = append(findings, Finding{
			Checker:  "frontmatter",
			Rule:     "record-metadata",
			Severity: SeverityError,
			Path:     relPath,
			Line:     fieldLine(fields, "id"),
			Message:  fmt.Sprintf("id must match %q", expectedID),
		})
	}

	if _, ok := scalarString(fields["title"]); !ok {
		findings = append(findings, Finding{
			Checker:  "frontmatter",
			Rule:     "record-metadata",
			Severity: SeverityError,
			Path:     relPath,
			Line:     fieldLine(fields, "title"),
			Message:  "title must be nonempty text",
		})
	}

	if st, ok := scalarString(fields["status"]); !ok || !validRecordStatuses[st] {
		findings = append(findings, Finding{
			Checker:  "frontmatter",
			Rule:     "record-metadata",
			Severity: SeverityError,
			Path:     relPath,
			Line:     fieldLine(fields, "status"),
			Message:  "status must be open, done, or dropped",
		})
	}

	if jobNode, hasJob := fields["job"]; hasJob {
		if _, ok := scalarString(jobNode); !ok {
			findings = append(findings, Finding{
				Checker:  "frontmatter",
				Rule:     "record-metadata",
				Severity: SeverityError,
				Path:     relPath,
				Line:     jobNode.Line + 1,
				Message:  "job must be nonempty text",
			})
		}
	}

	if ownerNode, hasOwner := fields["owner"]; hasOwner {
		if _, ok := scalarString(ownerNode); !ok {
			findings = append(findings, Finding{
				Checker:  "frontmatter",
				Rule:     "record-metadata",
				Severity: SeverityError,
				Path:     relPath,
				Line:     ownerNode.Line + 1,
				Message:  "owner must be nonempty text",
			})
		}
	}

	if wfNode, hasWF := fields["workflow"]; hasWF {
		if wf, ok := scalarString(wfNode); !ok || !validWorkflows[wf] {
			findings = append(findings, Finding{
				Checker:  "frontmatter",
				Rule:     "record-metadata",
				Severity: SeverityError,
				Path:     relPath,
				Line:     wfNode.Line + 1,
				Message:  "workflow must be oneshot, rpi, prd, or freeform",
			})
		}
	}

	if kind == "work" {
		findings = append(findings, validateWorkRelationships(ctx, snap, relPath, expectedID, fields)...)
	}

	return findings
}

func validateWorkRelationships(
	ctx context.Context,
	snap *gitx.Snapshot,
	relPath, workID string,
	fields map[string]*yaml.Node,
) []Finding {
	var findings []Finding

	var projectID string
	if projNode, hasProj := fields["project"]; hasProj {
		val, ok := scalarString(projNode)
		if !ok || !recordIDRE.MatchString(val) {
			findings = append(findings, Finding{
				Checker:  "frontmatter",
				Rule:     "invalid-project",
				Severity: SeverityError,
				Path:     relPath,
				Line:     projNode.Line + 1,
				Message:  "project must be a nonempty record ID, not a path",
			})
		} else {
			projectID = val
			projPath := fmt.Sprintf("projects/%s/index.md", projectID)
			projData, found, err := snap.ReadIndexBlob(ctx, projPath)
			if err != nil {
				findings = append(findings, Finding{
					Checker:  "frontmatter",
					Rule:     "invalid-project",
					Severity: SeverityError,
					Path:     relPath,
					Line:     projNode.Line + 1,
					Message:  fmt.Sprintf("read referenced project %s: %v", projPath, err),
				})
			} else if !found {
				findings = append(findings, Finding{
					Checker:  "frontmatter",
					Rule:     "missing-project",
					Severity: SeverityError,
					Path:     relPath,
					Line:     projNode.Line + 1,
					Message:  fmt.Sprintf("referenced project %s is missing", projPath),
				})
			} else if err := checkReferencedRecord(projData, "project", projectID); err != nil {
				findings = append(findings, Finding{
					Checker:  "frontmatter",
					Rule:     "invalid-project",
					Severity: SeverityError,
					Path:     relPath,
					Line:     projNode.Line + 1,
					Message:  fmt.Sprintf("referenced project %s is invalid: %v", projPath, err),
				})
			}
		}
	}

	parentNode, hasParent := fields["parent"]
	if !hasParent {
		return findings
	}

	parentID, ok := scalarString(parentNode)
	if !ok || !recordIDRE.MatchString(parentID) {
		return append(findings, Finding{
			Checker:  "frontmatter",
			Rule:     "invalid-parent",
			Severity: SeverityError,
			Path:     relPath,
			Line:     parentNode.Line + 1,
			Message:  "parent must be a nonempty record ID, not a path",
		})
	}
	if _, hasProj := fields["project"]; !hasProj {
		findings = append(findings, Finding{
			Checker:  "frontmatter",
			Rule:     "parent-requires-project",
			Severity: SeverityError,
			Path:     relPath,
			Line:     parentNode.Line + 1,
			Message:  "parent requires a project property",
		})
		return findings
	}

	visited := map[string]bool{workID: true}
	cur := parentID
	for cur != "" {
		if visited[cur] {
			findings = append(findings, Finding{
				Checker:  "frontmatter",
				Rule:     "parent-cycle",
				Severity: SeverityError,
				Path:     relPath,
				Line:     parentNode.Line + 1,
				Message:  fmt.Sprintf("parent ancestry contains a self-reference or cycle at %q", cur),
			})
			break
		}
		visited[cur] = true

		ancFields, foundPath, err := readAncestorWorkFrontmatter(ctx, snap, cur)
		if err != nil {
			findings = append(findings, Finding{
				Checker:  "frontmatter",
				Rule:     "missing-parent",
				Severity: SeverityError,
				Path:     relPath,
				Line:     parentNode.Line + 1,
				Message:  err.Error(),
			})
			break
		}

		ancProj, _ := scalarString(ancFields["project"])
		if projectID != "" && ancProj != projectID {
			findings = append(findings, Finding{
				Checker:  "frontmatter",
				Rule:     "parent-project-mismatch",
				Severity: SeverityError,
				Path:     relPath,
				Line:     parentNode.Line + 1,
				Message:  fmt.Sprintf("parent %s (%s) must belong to project %q", cur, foundPath, projectID),
			})
			break
		}

		nextNode, hasNext := ancFields["parent"]
		if !hasNext {
			break
		}
		nextParent, ok := scalarString(nextNode)
		if !ok || !recordIDRE.MatchString(nextParent) {
			findings = append(findings, Finding{
				Checker:  "frontmatter",
				Rule:     "invalid-parent",
				Severity: SeverityError,
				Path:     relPath,
				Line:     parentNode.Line + 1,
				Message:  fmt.Sprintf("ancestor %s has invalid parent ID", foundPath),
			})
			break
		}
		cur = nextParent
	}

	return findings
}

func checkReferencedRecord(data []byte, wantType, wantID string) error {
	raw, _, _, hasFM, err := extractFrontmatter(data)
	if err != nil || !hasFM {
		return fmt.Errorf("missing valid frontmatter")
	}
	_, fields, _, err := parseYAMLMapping(raw)
	if err != nil {
		return err
	}
	if t, _ := scalarString(fields["type"]); t != wantType {
		return fmt.Errorf("expected type %q, got %q", wantType, t)
	}
	if id, _ := scalarString(fields["id"]); id != wantID {
		return fmt.Errorf("expected id %q, got %q", wantID, id)
	}
	if _, ok := scalarString(fields["title"]); !ok {
		return fmt.Errorf("missing title")
	}
	return nil
}

func readAncestorWorkFrontmatter(ctx context.Context, snap *gitx.Snapshot, workID string) (map[string]*yaml.Node, string, error) {
	candidates := []string{
		fmt.Sprintf("work/%s/index.md", workID),
		fmt.Sprintf("work/%s/agent/state.md", workID),
	}
	for _, cand := range candidates {
		data, ok, err := snap.ReadIndexBlob(ctx, cand)
		if err != nil {
			return nil, "", fmt.Errorf("read ancestor %s: %w", cand, err)
		}
		if !ok {
			continue
		}
		raw, _, _, hasFM, err := extractFrontmatter(data)
		if err != nil || !hasFM {
			return nil, "", fmt.Errorf("ancestor %s lacks valid frontmatter", cand)
		}
		_, fields, _, err := parseYAMLMapping(raw)
		if err != nil {
			return nil, "", fmt.Errorf("ancestor %s has invalid YAML: %v", cand, err)
		}
		return fields, cand, nil
	}
	return nil, "", fmt.Errorf("referenced parent work item %q is missing", workID)
}

func validateDecisionFrontmatter(relPath string, fields map[string]*yaml.Node, location, ownerID string) []Finding {
	var findings []Finding
	required := []string{"decision", "why", "approved_by"}
	if location == "work" {
		required = append(required, "work")
	}
	for _, k := range []string{"work", "project"} {
		if _, ok := fields[k]; ok && !slices.Contains(required, k) {
			required = append(required, k)
		}
	}
	for _, k := range required {
		if _, ok := scalarString(fields[k]); !ok {
			findings = append(findings, Finding{
				Checker:  "frontmatter",
				Rule:     "decision-metadata",
				Severity: SeverityError,
				Path:     relPath,
				Line:     fieldLine(fields, k),
				Message:  fmt.Sprintf("%s must be nonempty text", k),
			})
		}
	}

	if location == "work" {
		if w, _ := scalarString(fields["work"]); w != ownerID {
			findings = append(findings, Finding{
				Checker:  "frontmatter",
				Rule:     "decision-metadata",
				Severity: SeverityError,
				Path:     relPath,
				Line:     fieldLine(fields, "work"),
				Message:  fmt.Sprintf("work must match %q", ownerID),
			})
		}
	}
	if location == "projects" && fields["project"] != nil {
		if p, _ := scalarString(fields["project"]); p != ownerID {
			findings = append(findings, Finding{
				Checker:  "frontmatter",
				Rule:     "decision-metadata",
				Severity: SeverityError,
				Path:     relPath,
				Line:     fieldLine(fields, "project"),
				Message:  fmt.Sprintf("project must match %q", ownerID),
			})
		}
	}

	dateNode := fields["date"]
	dateStr := ""
	if dateNode != nil && dateNode.Kind == yaml.ScalarNode && (dateNode.Tag == "!!str" || dateNode.Tag == "!!timestamp") {
		dateStr = strings.TrimSpace(dateNode.Value)
	}
	if !isoDateRE.MatchString(dateStr) {
		findings = append(findings, Finding{
			Checker:  "frontmatter",
			Rule:     "decision-metadata",
			Severity: SeverityError,
			Path:     relPath,
			Line:     fieldLine(fields, "date"),
			Message:  "date must be an ISO YYYY-MM-DD date",
		})
	} else if _, err := time.Parse("2006-01-02", dateStr); err != nil {
		findings = append(findings, Finding{
			Checker:  "frontmatter",
			Rule:     "decision-metadata",
			Severity: SeverityError,
			Path:     relPath,
			Line:     fieldLine(fields, "date"),
			Message:  "date must be a valid ISO YYYY-MM-DD date",
		})
	}

	if rejNode, hasRej := fields["rejected"]; hasRej && rejNode.Kind != yaml.SequenceNode {
		findings = append(findings, Finding{
			Checker:  "frontmatter",
			Rule:     "decision-metadata",
			Severity: SeverityError,
			Path:     relPath,
			Line:     rejNode.Line + 1,
			Message:  "rejected must be a YAML list",
		})
	}

	return findings
}

func findLegacyKeys(fields map[string]*yaml.Node) []string {
	var found []string
	for k := range fields {
		if forbiddenLegacyKeys[k] {
			found = append(found, k)
		}
	}
	slices.Sort(found)
	return found
}

func scalarString(node *yaml.Node) (string, bool) {
	if node == nil || node.Kind != yaml.ScalarNode || node.Tag != "!!str" {
		return "", false
	}
	trimmed := strings.TrimSpace(node.Value)
	if trimmed == "" {
		return "", false
	}
	return trimmed, true
}

func fieldLine(fields map[string]*yaml.Node, key string) int {
	if node, ok := fields[key]; ok && node != nil && node.Line > 0 {
		return node.Line + 1
	}
	return 1
}
