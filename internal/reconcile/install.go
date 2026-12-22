package reconcile

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/kwanpham2195/agent-stuff/internal/config"
	"github.com/kwanpham2195/agent-stuff/internal/fsx"
	"github.com/kwanpham2195/agent-stuff/internal/gitx"
	"github.com/kwanpham2195/agent-stuff/internal/source"
)

// maxListedFiles caps the paths one finding names.
const maxListedFiles = 3

// buildInstalledCheck compares the files the ownership state records with the
// disk, and the binary with the installed commit.
func buildInstalledCheck(ctx context.Context, cfg config.Config, opts Options) DoctorCheck {
	check := DoctorCheck{Name: "installed-files", Status: StatusOK}
	state, found, err := source.LoadState(cfg.AgentHome)
	if err != nil {
		// The config check reports an unreadable ownership state.
		return check
	}
	if !found || len(state.Owned) == 0 {
		if _, err := os.Lstat(config.ConfigPath(cfg.AgentHome)); err != nil {
			return check
		}
		check.Findings = []DoctorFinding{{
			Severity: StatusFail,
			Path:     source.StatePath(cfg.AgentHome),
			Message:  notInstalledMessage(cfg.AgentHome),
		}}
		check.Status = StatusFail
		return check
	}

	var missing, changed, unreadable []string
	for _, rel := range slices.Sorted(maps.Keys(state.Owned)) {
		path := filepath.Join(cfg.AgentHome, filepath.FromSlash(rel))
		info, err := os.Lstat(path)
		if errors.Is(err, fs.ErrNotExist) {
			missing = append(missing, rel)
			continue
		}
		if err != nil {
			unreadable = append(unreadable, rel)
			continue
		}
		if !info.Mode().IsRegular() {
			changed = append(changed, rel)
			continue
		}
		sum, err := fsx.FileSHA256(path)
		if err != nil {
			unreadable = append(unreadable, rel)
		} else if sum != state.Owned[rel].SHA256 {
			changed = append(changed, rel)
		}
	}
	if len(unreadable) > 0 {
		check.Findings = append(check.Findings, DoctorFinding{
			Severity: StatusFail,
			Path:     cfg.AgentHome,
			Message: fmt.Sprintf("%d installed files cannot be read (%s); restore read access, then run agentctl doctor again",
				len(unreadable), listFiles(unreadable)),
		})
	}
	if len(missing) > 0 {
		repair := "run agentctl update"
		if len(changed) > 0 {
			repair = "save your local edits listed below first, because agentctl update restores the missing files and discards those edits"
		}
		check.Findings = append(check.Findings, DoctorFinding{
			Severity: StatusFail,
			Path:     cfg.AgentHome,
			Message: fmt.Sprintf("%d installed files are missing (%s); %s",
				len(missing), listFiles(missing), repair),
		})
	}
	if len(changed) > 0 {
		check.Findings = append(check.Findings, DoctorFinding{
			Severity: StatusWarn,
			Path:     cfg.AgentHome,
			Message: fmt.Sprintf("%d installed files were changed (%s); agentctl update restores them and discards those edits, so save them first",
				len(changed), strings.Join(changed, ", ")),
		})
	}
	if goCodeDiffers(ctx, state, opts) {
		check.Findings = append(check.Findings, DoctorFinding{
			Severity: StatusWarn,
			Message: fmt.Sprintf("agentctl was built from %.7s, but the installed commit %.7s has different Go code; rebuild agentctl",
				opts.BuildRevision, state.CommitSHA),
		})
	}
	check.Status = worstStatus(check.Findings)
	return check
}

// notInstalledMessage tells an empty agent home from one that lost the record
// of its installed files. Setup refuses to overwrite files it has no record of.
func notInstalledMessage(agentHome string) string {
	for _, rel := range []string{"AGENTS.md", "model-policy.yaml", filepath.Join("skills", "references")} {
		if _, err := os.Lstat(filepath.Join(agentHome, rel)); err == nil {
			return "the record of installed files is missing, but shared files are present; restore it from a backup, " +
				"or run agentctl setup, move the files it lists out of the agent home, and run it again"
		}
	}
	return "no shared files are installed; run agentctl setup"
}

func listFiles(paths []string) string {
	if len(paths) <= maxListedFiles {
		return strings.Join(paths, ", ")
	}
	return strings.Join(paths[:maxListedFiles], ", ") + ", ..."
}

// goCodeDiffers reports whether the binary and the installed commit have
// different Go code. It reads only the existing source cache, and reports false
// when it cannot tell.
func goCodeDiffers(ctx context.Context, state source.State, opts Options) bool {
	if opts.BuildRevision == "" || state.CommitSHA == "" || state.SourceRepo == "" {
		return false
	}
	cacheBase := opts.CacheDir
	if cacheBase == "" {
		var err error
		if cacheBase, err = source.DefaultCacheDir(); err != nil {
			return false
		}
	}
	repo := source.RepoCacheDir(cacheBase, state.SourceRepo)
	if _, err := os.Stat(filepath.Join(repo, "HEAD")); err != nil {
		return false
	}
	_, err := gitx.Run(gitx.WithLocalOnly(gitx.WithCleanRepoEnv(ctx)), repo,
		"diff", "--quiet", opts.BuildRevision, state.CommitSHA, "--", "*.go", ":(exclude)*_test.go", "go.mod", "go.sum")
	var exit *exec.ExitError
	// Exit 1 means different; an unknown commit exits 128.
	return errors.As(err, &exit) && exit.ExitCode() == 1
}

// buildModelPolicyCheck requires the model policy files that exist to parse.
func buildModelPolicyCheck(cfg config.Config) DoctorCheck {
	var findings []DoctorFinding
	for _, name := range []string{"model-policy.yaml", "model-policy.local.yaml"} {
		path := filepath.Join(cfg.AgentHome, name)
		if err := parseYAMLFile(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			findings = append(findings, DoctorFinding{
				Severity: StatusFail,
				Path:     path,
				Message:  fmt.Sprintf("%s is not readable YAML: %v", name, err),
			})
		}
	}
	return DoctorCheck{Name: "model-policy", Status: worstStatus(findings), Findings: findings}
}

func parseYAMLFile(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	for {
		var doc any
		if err := dec.Decode(&doc); errors.Is(err, io.EOF) {
			return nil
		} else if err != nil {
			return err
		}
	}
}
