package reconcile

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/kwanpham2195/agent-stuff/internal/check"
	"github.com/kwanpham2195/agent-stuff/internal/config"
	"github.com/kwanpham2195/agent-stuff/internal/fsx"
	"github.com/kwanpham2195/agent-stuff/internal/gitx"
	"github.com/kwanpham2195/agent-stuff/internal/harness"
	"github.com/kwanpham2195/agent-stuff/internal/hook"
	"github.com/kwanpham2195/agent-stuff/internal/source"
)

const (
	// MaxGlobalAgentsWords is the global AGENTS.md soft word cap.
	MaxGlobalAgentsWords = 1400

	// CodexCombinedAgentsBytes is the combined Codex instruction warning threshold (32 KiB).
	CodexCombinedAgentsBytes = 32 * 1024
)

// DoctorStatus summarizes health severity ("ok", "warn", or "fail").
type DoctorStatus string

const (
	StatusOK   DoctorStatus = "ok"
	StatusWarn DoctorStatus = "warn"
	StatusFail DoctorStatus = "fail"
)

// DoctorFinding describes a single diagnostic message inside a check.
type DoctorFinding struct {
	Severity DoctorStatus `json:"severity"`
	Path     string       `json:"path,omitempty"`
	Message  string       `json:"message"`
}

// DoctorCheck captures results for one diagnostic category.
type DoctorCheck struct {
	Name     string          `json:"name"`
	Status   DoctorStatus    `json:"status"`
	Findings []DoctorFinding `json:"findings,omitempty"`
}

// DoctorReport aggregates all Slice 1 health diagnostics without writing files.
type DoctorReport struct {
	Healthy bool          `json:"healthy"`
	Checks  []DoctorCheck `json:"checks"`
}

var (
	includePattern    = regexp.MustCompile(`@\[[^\]]+\]\(([^)]+)\)`)
	fenceOpenPattern  = regexp.MustCompile("^ {0,3}(`{3,}|~{3,})")
	schemePrefixRegex = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9+.-]*://`)
)

// RunDoctor performs read-only diagnostics across reconciliation drift,
// config reachability and skill collisions, instruction sizes, workspace skills,
// Git hooksPath, and optional oxfmt availability.
func RunDoctor(ctx context.Context, cfg config.Config, opts Options) (DoctorReport, error) {
	plan, err := BuildPlan(ctx, cfg, opts)
	if err != nil {
		return DoctorReport{}, err
	}

	checks := []DoctorCheck{
		buildReconcileCheck(plan),
	}

	checks = append(checks, buildInstalledCheck(ctx, cfg, opts), buildModelPolicyCheck(cfg))

	cfgCheck, err := buildConfigReachabilityCheck(cfg)
	if err != nil {
		return DoctorReport{}, err
	}
	checks = append(checks, cfgCheck)

	sizeCheck, err := buildInstructionSizeCheck(cfg)
	if err != nil {
		return DoctorReport{}, err
	}
	checks = append(checks, sizeCheck)

	wsSkillsCheck, err := buildWorkspaceSkillsCheck(ctx, cfg)
	if err != nil {
		return DoctorReport{}, err
	}
	checks = append(checks, wsSkillsCheck)

	hooksCheck, err := buildHooksCheck(ctx, cfg, opts)
	if err != nil {
		return DoctorReport{}, err
	}
	checks = append(checks, hooksCheck)
	checks = append(checks, buildFormatterCheck(cfg))

	healthy := true
	for _, c := range checks {
		if c.Status == StatusFail {
			healthy = false
			break
		}
	}
	return DoctorReport{Healthy: healthy, Checks: checks}, nil
}

func buildReconcileCheck(plan Plan) DoctorCheck {
	var findings []DoctorFinding
	for _, a := range plan.Actions {
		switch a.Kind {
		case ActionSkipTracked:
			findings = append(findings, DoctorFinding{
				Severity: StatusWarn,
				Path:     a.Path,
				Message:  fmt.Sprintf("SkipTracked (%s)", a.Reason),
			})
		case ActionCreate, ActionUpdate, ActionRemove, ActionConflict:
			msg := string(a.Kind)
			if a.Reason != "" {
				msg += ": " + a.Reason
			}
			findings = append(findings, DoctorFinding{
				Severity: StatusFail,
				Path:     a.Path,
				Message:  msg,
			})
		}
	}
	return DoctorCheck{
		Name:     "reconcile",
		Status:   worstStatus(findings),
		Findings: findings,
	}
}

func buildConfigReachabilityCheck(cfg config.Config) (DoctorCheck, error) {
	var findings []DoctorFinding

	collisions, err := source.DetectCollisions(cfg.AgentHome)
	if err != nil {
		findings = append(findings, DoctorFinding{
			Severity: StatusFail,
			Path:     source.StatePath(cfg.AgentHome),
			Message:  fmt.Sprintf("read ownership state: %v", err),
		})
	} else {
		for _, c := range collisions {
			findings = append(findings, DoctorFinding{
				Severity: StatusFail,
				Path:     c,
				Message:  "public-vs-private skill collision under $AGENT_HOME/skills",
			})
		}
	}

	for _, id := range selectedWorkspaceIDs(cfg, "") {
		ws := cfg.Workspaces[id]
		if !dirExists(ws.Path) {
			findings = append(findings, DoctorFinding{
				Severity: StatusFail,
				Path:     ws.Path,
				Message:  fmt.Sprintf("workspace %s path missing or not a directory", id),
			})
		}
		for _, root := range ws.CodeRoots {
			if !dirExists(root) {
				findings = append(findings, DoctorFinding{
					Severity: StatusFail,
					Path:     root,
					Message:  fmt.Sprintf("workspace %s code_root missing or not a directory", id),
				})
			}
		}
		for _, extra := range ws.ExtraDirs {
			if !dirExists(extra) {
				findings = append(findings, DoctorFinding{
					Severity: StatusFail,
					Path:     extra,
					Message:  fmt.Sprintf("workspace %s extra_dir missing or not a directory", id),
				})
			}
		}
		if ws.LocalRulesExplicit {
			info, err := os.Stat(ws.LocalRules)
			if err != nil || !info.Mode().IsRegular() {
				findings = append(findings, DoctorFinding{
					Severity: StatusFail,
					Path:     ws.LocalRules,
					Message:  fmt.Sprintf("workspace %s configured local_rules missing or unreadable", id),
				})
			}
		} else if _, err := os.Lstat(ws.LocalRules); err == nil {
			resolved, statErr := os.Stat(ws.LocalRules)
			if statErr != nil || !resolved.Mode().IsRegular() {
				findings = append(findings, DoctorFinding{
					Severity: StatusFail,
					Path:     ws.LocalRules,
					Message:  fmt.Sprintf("workspace %s local_rules is not a regular readable file", id),
				})
			}
		}
	}

	return DoctorCheck{
		Name:     "config",
		Status:   worstStatus(findings),
		Findings: findings,
	}, nil
}

func buildInstructionSizeCheck(cfg config.Config) (DoctorCheck, error) {
	var findings []DoctorFinding

	globalPath := filepath.Join(cfg.AgentHome, "AGENTS.md")
	var globalBytes []byte
	if data, err := os.ReadFile(globalPath); err == nil {
		globalBytes = data
		words := len(strings.Fields(string(data)))
		if words > MaxGlobalAgentsWords {
			findings = append(findings, DoctorFinding{
				Severity: StatusWarn,
				Path:     globalPath,
				Message:  fmt.Sprintf("global AGENTS.md has %d words (cap %d)", words, MaxGlobalAgentsWords),
			})
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return DoctorCheck{}, fmt.Errorf("read %s: %w", globalPath, err)
	}

	codexEnabled := slices.Contains(cfg.Harnesses.Enabled, "codex")
	agEnabled := slices.Contains(cfg.Harnesses.Enabled, "antigravity")

	for _, id := range selectedWorkspaceIDs(cfg, "") {
		ws := cfg.Workspaces[id]
		wsAgents := filepath.Join(ws.Path, "AGENTS.md")
		rawWS, err := os.ReadFile(wsAgents)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return DoctorCheck{}, fmt.Errorf("read %s: %w", wsAgents, err)
		}

		if agEnabled {
			expanded := expandAntigravityIncludes(wsAgents, ws.LocalRules, map[string]bool{})
			size := len(expanded)
			switch {
			case size > cfg.Check.HardWorkspaceAgentsBytes:
				findings = append(findings, DoctorFinding{
					Severity: StatusFail,
					Path:     wsAgents,
					Message: fmt.Sprintf(
						"expanded Antigravity rules %d bytes exceed hard limit %d bytes",
						size, cfg.Check.HardWorkspaceAgentsBytes,
					),
				})
			case size > cfg.Check.MaxWorkspaceAgentsBytes:
				findings = append(findings, DoctorFinding{
					Severity: StatusWarn,
					Path:     wsAgents,
					Message: fmt.Sprintf(
						"expanded Antigravity rules %d bytes exceed warning limit %d bytes",
						size, cfg.Check.MaxWorkspaceAgentsBytes,
					),
				})
			}
		}

		if codexEnabled {
			combined := len(globalBytes) + len(rawWS)
			if combined > CodexCombinedAgentsBytes {
				findings = append(findings, DoctorFinding{
					Severity: StatusWarn,
					Path:     wsAgents,
					Message: fmt.Sprintf(
						"combined global + workspace Codex instructions %d bytes exceed %d bytes",
						combined, CodexCombinedAgentsBytes,
					),
				})
			}
		}
	}

	return DoctorCheck{
		Name:     "instruction-sizes",
		Status:   worstStatus(findings),
		Findings: findings,
	}, nil
}

func expandAntigravityIncludes(filePath, localRulesPath string, activeStack map[string]bool) string {
	canon, err := fsx.CanonicalizePath(filePath)
	if err != nil {
		return ""
	}
	if activeStack[canon] {
		return ""
	}
	raw, err := os.ReadFile(canon)
	if err != nil {
		return ""
	}
	activeStack[canon] = true
	defer delete(activeStack, canon)

	baseDir := filepath.Dir(canon)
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
			if isClosingFence(line, fenceChar, fenceLen) {
				fenceLen = 0
				fenceChar = 0
			}
			continue
		}
		if ch, n := openingFence(line); n > 0 {
			fenceChar = ch
			fenceLen = n
			out.WriteString(line)
			continue
		}

		replaced := includePattern.ReplaceAllStringFunc(line, func(match string) string {
			sub := includePattern.FindStringSubmatch(match)
			if len(sub) != 2 {
				return match
			}
			target := strings.TrimSpace(sub[1])
			if target == "" || schemePrefixRegex.MatchString(target) {
				return match
			}
			resolved := filepath.Join(baseDir, filepath.FromSlash(target))
			if _, statErr := os.Stat(resolved); errors.Is(statErr, fs.ErrNotExist) && target == "AGENTS.local.md" && localRulesPath != "" {
				resolved = localRulesPath
			}
			return expandAntigravityIncludes(resolved, localRulesPath, activeStack)
		})
		out.WriteString(replaced)
	}
	return out.String()
}

func openingFence(line string) (byte, int) {
	m := fenceOpenPattern.FindStringSubmatch(line)
	if len(m) != 2 {
		return 0, 0
	}
	return m[1][0], len(m[1])
}

func isClosingFence(line string, ch byte, minLen int) bool {
	trimmed := strings.TrimLeft(line, " ")
	if len(line)-len(trimmed) > 3 {
		return false
	}
	n := 0
	for n < len(trimmed) && trimmed[n] == ch {
		n++
	}
	if n < minLen {
		return false
	}
	return strings.TrimSpace(trimmed[n:]) == ""
}

func buildWorkspaceSkillsCheck(ctx context.Context, cfg config.Config) (DoctorCheck, error) {
	globalMap, err := harness.ListGlobalSkills(cfg.AgentHome)
	if err != nil {
		return DoctorCheck{}, err
	}
	globalSet := make(map[string]struct{}, len(globalMap))
	for name := range globalMap {
		globalSet[name] = struct{}{}
	}

	var findings []DoctorFinding
	for _, id := range selectedWorkspaceIDs(cfg, "") {
		ws := cfg.Workspaces[id]
		skillsDir := filepath.Join(ws.Path, "skills")
		info, err := os.Stat(skillsDir)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			findings = append(findings, DoctorFinding{
				Severity: StatusFail,
				Path:     skillsDir,
				Message:  fmt.Sprintf("stat workspace skills dir: %v", err),
			})
			continue
		}
		if !info.IsDir() {
			findings = append(findings, DoctorFinding{
				Severity: StatusFail,
				Path:     skillsDir,
				Message:  "workspace skills path is not a directory",
			})
			continue
		}

		skillFindings, err := check.CheckSkills(ctx, check.NewDirSkillTree(skillsDir), check.SkillsOptions{
			WorkspaceID:  id,
			GlobalSkills: globalSet,
		})
		if err != nil {
			return DoctorCheck{}, fmt.Errorf("check workspace %s skills: %w", id, err)
		}
		for _, sf := range skillFindings {
			sev := StatusFail
			if sf.Severity == check.SeverityWarning {
				sev = StatusWarn
			}
			msg := sf.Message
			if sf.Line > 0 {
				msg = fmt.Sprintf("line %d: %s", sf.Line, sf.Message)
			}
			findingPath := filepath.Join(ws.Path, filepath.FromSlash(sf.Path))
			findings = append(findings, DoctorFinding{
				Severity: sev,
				Path:     findingPath,
				Message:  msg,
			})
		}
	}

	return DoctorCheck{
		Name:     "workspace-skills",
		Status:   worstStatus(findings),
		Findings: findings,
	}, nil
}

func buildHooksCheck(ctx context.Context, cfg config.Config, opts Options) (DoctorCheck, error) {
	findings := checkAgentHookConfigs(cfg)
	findings = append(findings, checkCodexHookTrust(ctx, cfg, opts)...)
	if cfg.Hooks.GitHooks {
		useConfigHooks, gitSupports, err := resolveUseConfigHooks(ctx, opts.GitHookMode)
		if err != nil {
			return DoctorCheck{}, err
		}
		if useConfigHooks {
			cfgFindings, err := buildConfigHooksDoctorFindings(ctx, cfg, gitSupports)
			if err != nil {
				return DoctorCheck{}, err
			}
			findings = append(findings, cfgFindings...)
		} else {
			wantHooksDir := config.HooksDir(cfg.AgentHome)
			for _, id := range selectedWorkspaceIDs(cfg, "") {
				ws := cfg.Workspaces[id]
				info, inRepo, err := gitx.RepoInfo(ctx, ws.Path)
				if err != nil {
					return DoctorCheck{}, err
				}
				if !inRepo {
					continue
				}
				localVal, ok, err := gitx.LocalHooksPath(ctx, ws.Path)
				if err != nil {
					return DoctorCheck{}, err
				}
				if !ok {
					findings = append(findings, DoctorFinding{
						Severity: StatusFail,
						Path:     info.TopLevel,
						Message:  fmt.Sprintf("workspace %s core.hooksPath unset (want %s)", id, wantHooksDir),
					})
					continue
				}
				canonLocal, err := resolveHooksPathValue(localVal, info.TopLevel, cfg.HomeDir, cfg.AgentHome)
				if err != nil || canonLocal != wantHooksDir {
					findings = append(findings, DoctorFinding{
						Severity: StatusFail,
						Path:     info.TopLevel,
						Message:  fmt.Sprintf("workspace %s core.hooksPath is %q (want %s)", id, localVal, wantHooksDir),
					})
				}
			}
		}
	}

	return DoctorCheck{
		Name:     "hooks",
		Status:   worstStatus(findings),
		Findings: findings,
	}, nil
}

func buildConfigHooksDoctorFindings(ctx context.Context, cfg config.Config, gitSupports bool) ([]DoctorFinding, error) {
	var findings []DoctorFinding
	wantHooksDir := config.HooksDir(cfg.AgentHome)
	seenWSRepos := make(map[string]bool)
	seenRootRepos := make(map[string]bool)

	checkHook := func(repoDir, hookName, event string) error {
		cur, err := gitx.LocalConfigHook(ctx, repoDir, hookName)
		if err != nil {
			return err
		}
		wantFragment := "hook git --no-forward " + event
		if !cur.Exists || len(cur.Events) != 1 || cur.Events[0] != event || len(cur.Commands) != 1 || !strings.Contains(cur.Commands[0], wantFragment) {
			findings = append(findings, DoctorFinding{
				Severity: StatusFail,
				Path:     repoDir,
				Message:  fmt.Sprintf("%s missing or outdated for event %s", hookName, event),
			})
			return nil
		}
		if !gitSupports {
			return nil
		}
		state, err := gitx.ConfigHookStatus(ctx, repoDir, event, hookName)
		if err != nil {
			return err
		}
		switch state {
		case gitx.ConfigHookDisabled:
			findings = append(findings, DoctorFinding{
				Severity: StatusFail,
				Path:     repoDir,
				Message:  fmt.Sprintf("%s is disabled in Git hook list (%s)", hookName, event),
			})
		case gitx.ConfigHookMissing:
			findings = append(findings, DoctorFinding{
				Severity: StatusFail,
				Path:     repoDir,
				Message:  fmt.Sprintf("%s is not active in Git hook list (%s)", hookName, event),
			})
		}
		return nil
	}

	wsIDs := selectedWorkspaceIDs(cfg, "")
	for _, id := range wsIDs {
		ws := cfg.Workspaces[id]
		info, inRepo, err := gitx.RepoInfo(ctx, ws.Path)
		if err != nil {
			return nil, err
		}
		if !inRepo || seenWSRepos[info.CommonDir] {
			continue
		}
		seenWSRepos[info.CommonDir] = true

		if localVal, ok, err := gitx.LocalHooksPath(ctx, info.TopLevel); err != nil {
			return nil, err
		} else if ok {
			canonLocal, resolveErr := resolveHooksPathValue(localVal, info.TopLevel, cfg.HomeDir, cfg.AgentHome)
			if resolveErr == nil && canonLocal == wantHooksDir {
				findings = append(findings, DoctorFinding{
					Severity: StatusFail,
					Path:     info.TopLevel,
					Message:  fmt.Sprintf("workspace %s still sets legacy agentctl core.hooksPath (run agentctl apply to migrate)", id),
				})
			}
		}

		for _, event := range hook.WorkspaceConfigHookEvents {
			if err := checkHook(info.TopLevel, hook.GitConfigHookName(event), event); err != nil {
				return nil, err
			}
		}
	}

	for _, id := range wsIDs {
		ws := cfg.Workspaces[id]
		for _, root := range ws.CodeRoots {
			info, inRepo, err := gitx.RepoInfo(ctx, root)
			if err != nil {
				return nil, err
			}
			if !inRepo || seenWSRepos[info.CommonDir] || seenRootRepos[info.CommonDir] {
				continue
			}
			seenRootRepos[info.CommonDir] = true

			for _, event := range hook.CodeRootConfigHookEvents {
				if err := checkHook(info.TopLevel, hook.GitConfigHookName(event), event); err != nil {
					return nil, err
				}
			}
		}
	}

	return findings, nil
}

func buildFormatterCheck(cfg config.Config) DoctorCheck {
	if !cfg.Check.Format {
		return DoctorCheck{Name: "formatter", Status: StatusOK}
	}
	if _, err := exec.LookPath("oxfmt"); err != nil {
		return DoctorCheck{
			Name:   "formatter",
			Status: StatusFail,
			Findings: []DoctorFinding{{
				Severity: StatusFail,
				Message:  "check.format is enabled but oxfmt was not found on PATH",
			}},
		}
	}
	return DoctorCheck{Name: "formatter", Status: StatusOK}
}

func worstStatus(findings []DoctorFinding) DoctorStatus {
	status := StatusOK
	for _, f := range findings {
		if f.Severity == StatusFail {
			return StatusFail
		}
		if f.Severity == StatusWarn {
			status = StatusWarn
		}
	}
	return status
}

func dirExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}
