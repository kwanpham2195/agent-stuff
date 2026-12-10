// Package harness defines per-harness instruction projections, skill bundle
// discovery, and git info/exclude block formatting.
package harness

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/kwanpham2195/agent-stuff/internal/config"
)

// ManagedMarker tags generated global harness instruction files owned by agentctl.
const ManagedMarker = "<!-- managed by agentctl -->"

// ManagedSkillMarkerName is the manifest file inside managed code-root skill copies.
const ManagedSkillMarkerName = ".agentctl-managed.json"

// ClaudeRuleMarkerName tracks agentctl-managed copies in .claude/rules/.
const ClaudeRuleMarkerName = ".agentctl-managed.json"

// DisplayPath formats target relative to homeDir with "~/" when possible so
// generated instruction files remain portable, falling back to absPath.
func DisplayPath(absPath, homeDir string) string {
	if homeDir != "" {
		if absPath == homeDir {
			return "~"
		}
		if rest, ok := strings.CutPrefix(absPath, homeDir+string(filepath.Separator)); ok {
			return "~/" + filepath.ToSlash(rest)
		}
	}
	return absPath
}

// ClaudeGlobalContent returns the generated ~/.claude/CLAUDE.md contents.
func ClaudeGlobalContent(agentHome, homeDir string) []byte {
	base := DisplayPath(agentHome, homeDir)
	return fmt.Appendf(nil, "%s\n@%s/AGENTS.md\n\n@%s/USER.md\n", ManagedMarker, base, base)
}

// CursorGlobalContent returns the generated ~/.cursor/rules/agents.mdc contents.
func CursorGlobalContent(agentHome, homeDir string) []byte {
	base := DisplayPath(agentHome, homeDir)
	return fmt.Appendf(
		nil,
		"---\ndescription: Shared global instructions\nalwaysApply: true\n---\n\n%s\nRead `%s/AGENTS.md` before your first action in every session and follow it. Resolve its relative links from `%s/`.\n",
		ManagedMarker, base, base,
	)
}

// HasManagedMarker reports whether content contains a line equal to ManagedMarker.
func HasManagedMarker(content []byte) bool {
	for line := range strings.SplitSeq(string(content), "\n") {
		if strings.TrimRight(line, "\r") == ManagedMarker {
			return true
		}
	}
	return false
}

// ListGlobalSkills returns public and private skill bundle directories under
// $AGENT_HOME/skills/ containing a regular SKILL.md file (skipping folders
// without SKILL.md such as references/).
func ListGlobalSkills(agentHome string) (map[string]string, error) {
	skillsRoot := filepath.Join(agentHome, "skills")
	entries, err := os.ReadDir(skillsRoot)
	if os.IsNotExist(err) {
		return map[string]string{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read global skills %s: %w", skillsRoot, err)
	}

	found := make(map[string]string)
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		bundle := filepath.Join(skillsRoot, name)
		info, err := os.Stat(bundle)
		if err != nil || !info.IsDir() {
			continue
		}
		skillMD, err := os.Stat(filepath.Join(bundle, "SKILL.md"))
		if err != nil || !skillMD.Mode().IsRegular() {
			continue
		}
		found[name] = bundle
	}
	return found, nil
}

// ListWorkspaceSkills returns non-symlink skill bundle directories under
// <wsDir>/skills/ matching <id>-* and containing a regular SKILL.md file.
func ListWorkspaceSkills(wsDir string, id config.WorkspaceID) (map[string]string, error) {
	skillsRoot := filepath.Join(wsDir, "skills")
	entries, err := os.ReadDir(skillsRoot)
	if os.IsNotExist(err) {
		return map[string]string{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read workspace skills %s: %w", skillsRoot, err)
	}

	prefix := string(id) + "-"
	found := make(map[string]string)
	for _, entry := range entries {
		name := entry.Name()
		if entry.Type()&os.ModeSymlink != 0 || !entry.IsDir() {
			continue
		}
		if !strings.HasPrefix(name, prefix) || len(name) <= len(prefix) {
			continue
		}
		skillMD, err := os.Stat(filepath.Join(skillsRoot, name, "SKILL.md"))
		if err != nil || !skillMD.Mode().IsRegular() {
			continue
		}
		found[name] = filepath.Join(skillsRoot, name)
	}
	return found, nil
}
