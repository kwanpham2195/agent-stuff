package check

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"path"
	"strings"

	"github.com/kwanpham2195/agent-stuff/internal/gitx"
)

var formatSkippedSegments = map[string]bool{
	"evidence":  true,
	"archive":   true,
	"archives":  true,
	".obsidian": true,
	".trash":    true,
	".vale":     true,
	"templates": true,
}

type formatChecker struct{}

func (formatChecker) Name() string {
	return "format"
}

func (formatChecker) Run(ctx context.Context, snap *gitx.Snapshot, _ Request) ([]Finding, error) {
	var targets []*gitx.FileEntry
	for _, p := range snap.ChangedOrder {
		entry := snap.Changed[p]
		if entry == nil || !entry.DataLoaded {
			continue
		}
		if entry.Mode != "100644" && entry.Mode != "100755" {
			continue
		}
		if hasNUL(entry.Data) {
			continue
		}
		ext := strings.ToLower(path.Ext(entry.Path))
		if ext != ".md" && ext != ".markdown" {
			continue
		}
		if hasSkippedFormatSegment(entry.Path) {
			continue
		}
		targets = append(targets, entry)
	}
	if len(targets) == 0 {
		return nil, nil
	}

	oxfmtBin, err := exec.LookPath("oxfmt")
	if err != nil {
		return nil, fmt.Errorf("check.format is enabled but oxfmt was not found on PATH: %w", err)
	}

	var findings []Finding
	for _, entry := range targets {
		cmd := exec.CommandContext(ctx, oxfmtBin, "--stdin-filepath", entry.Path)
		cmd.Dir = snap.RepoRoot
		cmd.Stdin = bytes.NewReader(entry.Data)
		var stdout, stderr bytes.Buffer
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr
		if err := cmd.Run(); err != nil {
			return nil, fmt.Errorf("oxfmt failed on %s: %w (%s)", entry.Path, err, strings.TrimSpace(stderr.String()))
		}
		if !bytes.Equal(stdout.Bytes(), entry.Data) {
			findings = append(findings, Finding{
				Checker:  "format",
				Rule:     "oxfmt",
				Severity: SeverityError,
				Path:     entry.Path,
				Line:     1,
				Message:  "not formatted with oxfmt",
			})
		}
	}

	return findings, nil
}

func hasSkippedFormatSegment(relPath string) bool {
	for seg := range strings.SplitSeq(relPath, "/") {
		if formatSkippedSegments[seg] {
			return true
		}
	}
	return false
}
