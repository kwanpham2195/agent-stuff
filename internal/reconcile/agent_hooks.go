package reconcile

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"github.com/kwanpham2195/agent-stuff/internal/config"
	"github.com/kwanpham2195/agent-stuff/internal/fsx"
	"github.com/kwanpham2195/agent-stuff/internal/harness"
)

var agentHookHarnesses = []string{"claude", "codex", "antigravity"}

func agentHookDirReady(cfg config.Config, harnessName string) bool {
	if harnessName == "antigravity" {
		return dirExists(cfg.Harnesses.Paths.Antigravity)
	}
	return true
}

func enabledAgentHookSet(cfg config.Config, enabledHarnesses map[string]bool) map[string]bool {
	out := make(map[string]bool, len(cfg.Hooks.AgentHooks))
	for _, h := range cfg.Hooks.AgentHooks {
		if enabledHarnesses[h] {
			out[h] = true
		}
	}
	return out
}

func (b *planBuilder) planAgentHookJSONConfigs(enabledHarnesses map[string]bool) error {
	wantHooks := enabledAgentHookSet(b.cfg, enabledHarnesses)
	execPath := resolveExecPath(b.opts)
	for _, harnessName := range agentHookHarnesses {
		if !wantHooks[harnessName] || !agentHookDirReady(b.cfg, harnessName) {
			continue
		}
		targetPath, ok := harness.AgentHookTargetPath(b.cfg, harnessName)
		if !ok {
			continue
		}
		canonTarget, err := fsx.CanonicalizeLocation(targetPath)
		if err != nil {
			return fmt.Errorf("canonicalize %s hook config %s: %w", harnessName, targetPath, err)
		}

		var existing []byte
		linfo, lerr := os.Lstat(canonTarget)
		if lerr != nil {
			if !errors.Is(lerr, fs.ErrNotExist) {
				return fmt.Errorf("stat %s: %w", canonTarget, lerr)
			}
		} else {
			if linfo.IsDir() {
				b.add(Action{Kind: ActionConflict, Path: canonTarget, Reason: "path is a directory"}, operation{kind: opNone})
				continue
			}
			if linfo.Mode()&os.ModeSymlink != 0 && !b.opts.Force {
				b.add(Action{
					Kind:   ActionConflict,
					Path:   canonTarget,
					Reason: "existing symlink at hook settings path (re-run with --force to replace)",
				}, operation{kind: opNone})
				continue
			}
			existing, err = os.ReadFile(canonTarget)
			if err != nil {
				return fmt.Errorf("read %s: %w", canonTarget, err)
			}
		}

		merged, changed, err := harness.MergeAgentHooksJSON(existing, harnessName, execPath)
		if err != nil {
			b.add(Action{Kind: ActionConflict, Path: canonTarget, Reason: err.Error()}, operation{kind: opNone})
			continue
		}
		if !changed {
			b.add(Action{
				Kind:   ActionKeep,
				Path:   canonTarget,
				Reason: harnessName + " agent hooks up to date",
			}, operation{kind: opNone})
			continue
		}

		kind := ActionUpdate
		reason := "merge " + harnessName + " agent hooks"
		mode := fs.FileMode(0o644)
		if len(existing) == 0 {
			kind = ActionCreate
			reason = "create " + harnessName + " agent hooks"
		} else if lerr == nil {
			mode = linfo.Mode().Perm()
		}

		b.add(Action{
			Kind:   kind,
			Path:   canonTarget,
			Reason: reason,
		}, operation{
			kind:     opMergeAgentHooks,
			path:     canonTarget,
			target:   harnessName,
			execPath: execPath,
			data:     merged,
			mode:     mode,
		})
	}
	return nil
}

func applyMergeAgentHooks(op operation) error {
	if err := os.MkdirAll(filepath.Dir(op.path), 0o755); err != nil {
		return fmt.Errorf("create hook settings dir for %s: %w", op.path, err)
	}

	cur, err := os.ReadFile(op.path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			mode := op.mode
			if mode == 0 {
				mode = 0o644
			}
			return fsx.WriteFileAtomic(op.path, op.data, mode)
		}
		return fmt.Errorf("read %s before merge: %w", op.path, err)
	}

	mode := op.mode
	if mode == 0 {
		mode = 0o644
	}
	if info, statErr := os.Stat(op.path); statErr == nil {
		mode = info.Mode().Perm()
	}

	bakPath := op.path + ".agentctl.bak"
	if _, bakErr := os.Lstat(bakPath); errors.Is(bakErr, fs.ErrNotExist) {
		if err := fsx.WriteFileAtomic(bakPath, cur, mode); err != nil {
			return fmt.Errorf("write backup %s: %w", bakPath, err)
		}
	} else if bakErr != nil {
		return fmt.Errorf("check backup %s: %w", bakPath, bakErr)
	}

	freshMerged, changed, err := harness.MergeAgentHooksJSON(cur, op.target, op.execPath)
	if err != nil {
		return fmt.Errorf("merge %s hooks in %s: %w", op.target, op.path, err)
	}
	if !changed {
		return nil
	}
	return fsx.WriteFileAtomic(op.path, freshMerged, mode)
}

func checkAgentHookConfigs(cfg config.Config) []DoctorFinding {
	enabledHarnesses := make(map[string]bool, len(cfg.Harnesses.Enabled))
	for _, h := range cfg.Harnesses.Enabled {
		enabledHarnesses[h] = true
	}
	wantHooks := enabledAgentHookSet(cfg, enabledHarnesses)

	var findings []DoctorFinding
	for _, harnessName := range agentHookHarnesses {
		if !wantHooks[harnessName] || !agentHookDirReady(cfg, harnessName) {
			continue
		}
		targetPath, ok := harness.AgentHookTargetPath(cfg, harnessName)
		if !ok {
			continue
		}
		canonTarget, err := fsx.CanonicalizeLocation(targetPath)
		if err != nil {
			findings = append(findings, DoctorFinding{
				Severity: StatusFail,
				Path:     targetPath,
				Message:  fmt.Sprintf("canonicalize %s hook settings: %v", harnessName, err),
			})
			continue
		}

		data, err := os.ReadFile(canonTarget)
		if err != nil {
			msg := fmt.Sprintf("read %s hook settings: %v", harnessName, err)
			if errors.Is(err, fs.ErrNotExist) {
				msg = fmt.Sprintf("%s agent hook config %s is missing (run agentctl apply)", harnessName, canonTarget)
			}
			findings = append(findings, DoctorFinding{
				Severity: StatusFail,
				Path:     canonTarget,
				Message:  msg,
			})
			continue
		}

		for _, problem := range harness.CheckAgentHooksJSON(data, harnessName) {
			findings = append(findings, DoctorFinding{
				Severity: StatusFail,
				Path:     canonTarget,
				Message:  fmt.Sprintf("%s: %s", harnessName, problem),
			})
		}
	}
	return findings
}

// checkCodexHookTrust warns when Codex will skip an installed agentctl hook. Codex
// runs a hook only after the user trusts its exact definition, so every change
// agentctl makes to an entry turns it off until then.
func checkCodexHookTrust(ctx context.Context, cfg config.Config, opts Options) []DoctorFinding {
	if opts.ListCodexHooks == nil || !slices.Contains(cfg.Harnesses.Enabled, "codex") ||
		!slices.Contains(cfg.Hooks.AgentHooks, "codex") || !agentHookDirReady(cfg, "codex") {
		return nil
	}
	path, ok := harness.AgentHookTargetPath(cfg, "codex")
	if !ok {
		return nil
	}
	hooks, err := opts.ListCodexHooks(ctx, cfg.Harnesses.Paths.Codex)
	if errors.Is(err, harness.ErrCodexNotInstalled) {
		return nil
	}
	var problems []string
	switch {
	case errors.Is(err, harness.ErrNoCodexTrustState):
		problems = []string{"Codex skips the agentctl hooks: it has not trusted any hook yet (review and trust them with /hooks in Codex)"}
	case err != nil:
		problems = []string{fmt.Sprintf("could not check Codex hook trust: %v", err)}
	default:
		problems = harness.CheckCodexHookTrust(hooks, path)
	}
	var findings []DoctorFinding
	for _, p := range problems {
		findings = append(findings, DoctorFinding{Severity: StatusWarn, Path: path, Message: p})
	}
	return findings
}
