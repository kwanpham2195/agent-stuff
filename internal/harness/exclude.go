package harness

import (
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"github.com/kwanpham2195/agent-stuff/internal/config"
)

func escapeExcludeChars(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch c {
		case '\\', '*', '?', '[', ']':
			b.WriteByte('\\')
		}
		b.WriteByte(c)
	}
	return b.String()
}

// EscapeExcludePath escapes Gitignore pattern metacharacters in rel so literal
// directory names (for example pkg[one]) match verbatim inside .git/info/exclude.
func EscapeExcludePath(rel string) string {
	trimmed := strings.TrimPrefix(filepath.ToSlash(rel), "/")
	if trimmed == "" || trimmed == "." {
		return ""
	}
	trailingSpaces := 0
	for trailingSpaces < len(trimmed) && trimmed[len(trimmed)-1-trailingSpaces] == ' ' {
		trailingSpaces++
	}
	core := trimmed[:len(trimmed)-trailingSpaces]
	if trailingSpaces == 0 {
		return escapeExcludeChars(core)
	}
	return escapeExcludeChars(core) + strings.Repeat(`\ `, trailingSpaces)
}

// EscapeExcludeDirGlob joins an escaped relative directory prefix with an
// intentional glob suffix (such as .agentctl-*).
func EscapeExcludeDirGlob(relDir, globSuffix string) string {
	clean := normalizeExcludePrefix(relDir)
	if clean == "." {
		return globSuffix
	}
	return escapeExcludeChars(clean) + "/" + globSuffix
}

// RenderExcludeBlock updates or removes the fenced "# BEGIN agentctl (<id>)"
// block inside existing git info/exclude content while preserving user lines
// and blocks belonging to other workspaces. relPatterns must already contain
// valid Gitignore patterns (for literal paths, escape with EscapeExcludePath).
func RenderExcludeBlock(existing string, id config.WorkspaceID, relPatterns []string) string {
	begin := fmt.Sprintf("# BEGIN agentctl (%s)", id)
	end := fmt.Sprintf("# END agentctl (%s)", id)

	unique := make(map[string]struct{}, len(relPatterns))
	for _, rel := range relPatterns {
		trimmed := strings.TrimPrefix(filepath.ToSlash(rel), "/")
		if trimmed == "" || trimmed == "." {
			continue
		}
		unique["/"+trimmed] = struct{}{}
	}
	patterns := slices.Sorted(maps.Keys(unique))

	normalized := strings.ReplaceAll(existing, "\r\n", "\n")
	lines := strings.Split(normalized, "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}

	kept := make([]string, 0, len(lines))
	skipping := false
	justRemoved := false
	for _, line := range lines {
		if line == begin {
			skipping = true
			justRemoved = false
			continue
		}
		if skipping {
			if line == end {
				skipping = false
				justRemoved = true
			}
			continue
		}
		if justRemoved && strings.TrimSpace(line) == "" && (len(kept) == 0 || strings.TrimSpace(kept[len(kept)-1]) == "") {
			justRemoved = false
			continue
		}
		justRemoved = false
		kept = append(kept, line)
	}

	for len(kept) > 0 && strings.TrimSpace(kept[len(kept)-1]) == "" {
		kept = kept[:len(kept)-1]
	}

	if len(patterns) > 0 {
		if len(kept) > 0 {
			kept = append(kept, "")
		}
		kept = append(kept, begin)
		kept = append(kept, patterns...)
		kept = append(kept, end)
	}

	if len(kept) == 0 {
		return ""
	}
	return strings.Join(kept, "\n") + "\n"
}

// PruneExcludeSubtree strips patterns belonging to relPrefix inside
// "# BEGIN agentctl (<id>)" while preserving sibling subtrees (including
// matching prefixes for shared worktrees and nested descendant prefixes in
// keepPrefixes), removing the fence block if no patterns remain.
func PruneExcludeSubtree(existing string, id config.WorkspaceID, relPrefix string, keepPrefixes []string) string {
	cleanRel := normalizeExcludePrefix(relPrefix)
	var descendants []string
	for _, p := range keepPrefixes {
		cleanKeep := normalizeExcludePrefix(p)
		if cleanKeep == cleanRel {
			return existing
		}
		if cleanRel == "." {
			descendants = append(descendants, cleanKeep)
		} else if strings.HasPrefix(cleanKeep, cleanRel+"/") {
			descendants = append(descendants, cleanKeep)
		}
	}

	begin := fmt.Sprintf("# BEGIN agentctl (%s)", id)
	end := fmt.Sprintf("# END agentctl (%s)", id)

	normalized := strings.ReplaceAll(existing, "\r\n", "\n")
	lines := strings.Split(normalized, "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}

	var keptInBlock []string
	inBlock := false
	found := false
	for _, line := range lines {
		if line == begin {
			inBlock = true
			found = true
			continue
		}
		if !inBlock {
			continue
		}
		if line == end {
			inBlock = false
			continue
		}
		inRemoved := cleanRel == "." || matchesExcludeSubtree(line, cleanRel)
		inDescendant := false
		for _, d := range descendants {
			if matchesExcludeSubtree(line, d) {
				inDescendant = true
				break
			}
		}
		if !inRemoved || inDescendant {
			if trimmed := strings.TrimPrefix(line, "/"); trimmed != "" {
				keptInBlock = append(keptInBlock, trimmed)
			}
		}
	}
	if !found {
		return existing
	}
	return RenderExcludeBlock(existing, id, keptInBlock)
}

func normalizeExcludePrefix(raw string) string {
	cleaned := strings.Trim(filepath.ToSlash(raw), "/")
	if cleaned == "" || cleaned == "." {
		return "."
	}
	return cleaned
}

func matchesExcludeSubtree(line, rawPrefix string) bool {
	return line == "/"+EscapeExcludePath(rawPrefix) ||
		strings.HasPrefix(line, "/"+escapeExcludeChars(rawPrefix)+"/")
}
