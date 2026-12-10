package check

import (
	"context"
	"fmt"
	"path"
	"regexp"
	"strings"

	"github.com/kwanpham2195/agent-stuff/internal/config"
	"github.com/kwanpham2195/agent-stuff/internal/gitx"
)

const allowManyFilesEnv = "CONTEXT_ALLOW_MANY_FILES"

var (
	evidenceDirRE        = regexp.MustCompile(`^\d{8}-[a-z0-9][a-z0-9._-]*$`)
	hygieneRawEvidenceRE = regexp.MustCompile(`(?:^|/)evidence/[^/]+/raw/`)
	allowedRootEntries   = map[string]bool{
		"AGENTS.md":            true,
		"index.md":             true,
		"decisions.md":         true,
		"decisions-archive.md": true,
		"model-policy.yaml":    true,
		".privacy-allow":       true,
		".gitignore":           true,
		".oxfmtrc.json":        true,
		"README.md":            true,
		"work":                 true,
		"projects":             true,
		"archive":              true,
		"knowledge":            true,
		"issues":               true,
		"research":             true,
		"reports":              true,
		"agent-pickup":         true,
		"memory":               true,
		"skills":               true,
		"verification":         true,
	}
	allowedWorkChildDirs = map[string]bool{
		"ledger":   true,
		"review":   true,
		"evidence": true,
		"mission":  true,
	}
)

type hygieneChecker struct{}

func (hygieneChecker) Name() string {
	return "hygiene"
}

func (hygieneChecker) Run(ctx context.Context, snap *gitx.Snapshot, req Request) ([]Finding, error) {
	wsID := effectiveWorkspaceID(ctx, snap, req)
	isWorkspaceRepo := wsID != ""

	var findings []Finding
	addedCount := 0

	for _, p := range snap.ChangedOrder {
		entry := snap.Changed[p]
		if entry == nil {
			continue
		}
		if entry.Status == gitx.StatusAdded {
			addedCount++
		}

		isPureMove := entry.Status == gitx.StatusRenamed && entry.OldSHA != "" && entry.OldSHA == entry.SHA
		if !isPureMove && entry.Size > req.Config.MaxBlobBytes {
			findings = append(findings, Finding{
				Checker:  "hygiene",
				Rule:     "max-blob-size",
				Severity: SeverityError,
				Path:     entry.Path,
				Line:     1,
				Message:  fmt.Sprintf("blob size %d bytes exceeds %d-byte limit; store large outputs in ignored evidence/<yyyymmdd>-<slug>/raw/", entry.Size, req.Config.MaxBlobBytes),
			})
		}

		if hygieneRawEvidenceRE.MatchString(entry.Path) {
			findings = append(findings, Finding{
				Checker:  "hygiene",
				Rule:     "raw-evidence",
				Severity: SeverityError,
				Path:     entry.Path,
				Line:     1,
				Message:  "tracked raw evidence under evidence/*/raw/ is not allowed",
			})
		}

		if isWorkspaceRepo && entry.Path == "AGENTS.md" && entry.DataLoaded {
			expanded := expandSnapshotIncludes(ctx, snap, "AGENTS.md", map[string]bool{})
			size := len(expanded)
			switch {
			case size > req.Config.HardWorkspaceAgentsBytes:
				findings = append(findings, Finding{
					Checker:  "hygiene",
					Rule:     "workspace-agents-size",
					Severity: SeverityError,
					Path:     "AGENTS.md",
					Line:     1,
					Message:  fmt.Sprintf("expanded AGENTS.md is %d bytes, exceeding hard %d-byte limit", size, req.Config.HardWorkspaceAgentsBytes),
				})
			case size > req.Config.MaxWorkspaceAgentsBytes:
				findings = append(findings, Finding{
					Checker:  "hygiene",
					Rule:     "workspace-agents-size",
					Severity: SeverityWarning,
					Path:     "AGENTS.md",
					Line:     1,
					Message:  fmt.Sprintf("expanded AGENTS.md is %d bytes, exceeding %d-byte warning limit", size, req.Config.MaxWorkspaceAgentsBytes),
				})
			}
		}

		parts := strings.Split(entry.Path, "/")
		isAddition := entry.Status == gitx.StatusAdded || entry.Status == gitx.StatusRenamed || entry.Status == gitx.StatusCopied
		if snap.Mode == gitx.SnapshotStaged && isWorkspaceRepo && isAddition {
			findings = append(findings, checkWorkspacePlacement(parts, entry.Path, snap.HeadPaths)...)
		}

		if isWorkspaceRepo && len(parts) >= 2 && parts[0] == "skills" && !strings.HasPrefix(parts[1], ".") {
			findings = append(findings, checkWorkspaceSkillHygiene(parts, entry.Path, wsID, req.GlobalSkills)...)
		}
	}

	if snap.Mode == gitx.SnapshotStaged && addedCount > req.Config.MaxAddedFiles && req.EnvLookup(allowManyFilesEnv) != "1" {
		findings = append(findings, Finding{
			Checker:  "hygiene",
			Rule:     "max-added-files",
			Severity: SeverityError,
			Path:     ".",
			Message:  fmt.Sprintf("%d added files in one commit exceeds limit %d (set %s=1 to override)", addedCount, req.Config.MaxAddedFiles, allowManyFilesEnv),
		})
	}

	return findings, nil
}

func checkWorkspacePlacement(parts []string, fullPath string, headPaths map[string]bool) []Finding {
	if len(parts) >= 3 && parts[0] == "work" && parts[2] == "agent" {
		return []Finding{{
			Checker:  "hygiene",
			Rule:     "legacy-agent-dir",
			Severity: SeverityError,
			Path:     fullPath,
			Line:     1,
			Message:  "adding new paths under work/<id>/agent/ is disallowed; use index.md, ledger/, review/, evidence/, or mission/",
		}}
	}

	firstNew := -1
	for i := range parts {
		prefix := strings.Join(parts[:i+1], "/")
		if !headPaths[prefix] {
			firstNew = i
			break
		}
	}
	if firstNew == -1 {
		return nil
	}

	if firstNew <= 0 {
		if !allowedRootEntries[parts[0]] {
			return []Finding{{
				Checker:  "hygiene",
				Rule:     "placement",
				Severity: SeverityError,
				Path:     fullPath,
				Line:     1,
				Message:  fmt.Sprintf("new root entry %q is outside the documented workspace layout", parts[0]),
			}}
		}
	}
	if firstNew <= 1 && parts[0] == "work" && len(parts) == 2 {
		return []Finding{{
			Checker:  "hygiene",
			Rule:     "placement",
			Severity: SeverityError,
			Path:     fullPath,
			Line:     1,
			Message:  fmt.Sprintf("work entry %q must be a folder work/<id>/index.md, not a root file", parts[1]),
		}}
	}
	if firstNew <= 2 && parts[0] == "work" && len(parts) >= 3 {
		child := parts[2]
		validFile := child == "index.md" && len(parts) == 3
		validDir := allowedWorkChildDirs[child] && len(parts) > 3
		if !validFile && !validDir {
			return []Finding{{
				Checker:  "hygiene",
				Rule:     "placement",
				Severity: SeverityError,
				Path:     fullPath,
				Line:     1,
				Message:  fmt.Sprintf("new work entry %q is invalid; allowed work children are index.md, ledger/, review/, evidence/, and mission/", child),
			}}
		}
	}
	if firstNew <= 3 && parts[0] == "work" && len(parts) >= 4 && parts[2] == "evidence" {
		if len(parts) <= 4 || !evidenceDirRE.MatchString(parts[3]) {
			return []Finding{{
				Checker:  "hygiene",
				Rule:     "placement",
				Severity: SeverityError,
				Path:     fullPath,
				Line:     1,
				Message:  fmt.Sprintf("evidence must sit in a dated folder evidence/<yyyymmdd>-<slug>/, got %q", parts[3]),
			}}
		}
	}

	return nil
}

func checkWorkspaceSkillHygiene(parts []string, fullPath string, wsID config.WorkspaceID, globalSkills map[string]struct{}) []Finding {
	prefix := string(wsID) + "-"
	skillDir := parts[1]
	if len(parts) < 3 || !strings.HasPrefix(skillDir, prefix) || len(skillDir) <= len(prefix) {
		return []Finding{{
			Checker:  "hygiene",
			Rule:     "skill-prefix",
			Severity: SeverityError,
			Path:     fullPath,
			Line:     1,
			Message:  fmt.Sprintf("workspace skills must live under skills/%s<name>/ (got %q)", prefix, skillDir),
		}}
	}
	if _, shadowed := globalSkills[skillDir]; shadowed {
		return []Finding{{
			Checker:  "hygiene",
			Rule:     "skill-shadow",
			Severity: SeverityError,
			Path:     fullPath,
			Line:     1,
			Message:  fmt.Sprintf("workspace skill %q shadows a global skill", skillDir),
		}}
	}
	return nil
}

var agIncludeRE = regexp.MustCompile(`@\[[^\]]+\]\(([^)]+)\)`)

func expandSnapshotIncludes(ctx context.Context, snap *gitx.Snapshot, relPath string, active map[string]bool) string {
	clean := path.Clean(relPath)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") || active[clean] {
		return ""
	}
	raw, ok, err := snap.ReadIndexBlob(ctx, clean)
	if err != nil || !ok {
		return ""
	}
	active[clean] = true
	defer delete(active, clean)

	baseDir := path.Dir(clean)
	lines := strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n")
	var out strings.Builder
	var fenceChar byte
	var fenceLen int

	for i, line := range lines {
		if i > 0 {
			out.WriteByte('\n')
		}
		if fenceLen > 0 {
			out.WriteString(line)
			if isClosingFenceLine(line, fenceChar, fenceLen) {
				fenceLen = 0
				fenceChar = 0
			}
			continue
		}
		if ch, n, isOpen := isOpeningFenceLine(line); isOpen {
			fenceChar = ch
			fenceLen = n
			out.WriteString(line)
			continue
		}

		replaced := agIncludeRE.ReplaceAllStringFunc(line, func(match string) string {
			sub := agIncludeRE.FindStringSubmatch(match)
			if len(sub) != 2 {
				return match
			}
			target := strings.TrimSpace(sub[1])
			if target == "" || uriSchemeRE.MatchString(target) {
				return match
			}
			child := path.Clean(path.Join(baseDir, target))
			return expandSnapshotIncludes(ctx, snap, child, active)
		})
		out.WriteString(replaced)
	}
	return out.String()
}
