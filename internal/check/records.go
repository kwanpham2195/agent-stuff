package check

import (
	"context"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/kwanpham2195/agent-stuff/internal/gitx"
)

var (
	recordPathRE         = regexp.MustCompile(`^(work|projects)/([^/]+)/(index\.md|agent/state\.md)$`)
	closureHeadingRE     = regexp.MustCompile(`^ {0,3}##[ \t]+Closure[ \t]*#*[ \t]*$`)
	sectionHeadingRE     = regexp.MustCompile(`^ {0,3}#{1,2}([ \t]|$)`)
	subHeadingRE         = regexp.MustCompile(`^ {0,3}#{3,6}([ \t]|$)`)
	closurePlaceholderRE = regexp.MustCompile(`<Empty while open\.[^>]*>`)
)

// recordSet checks how work and project records relate to each other. It reads
// other records from the snapshot and lists them only when a rule needs a scan.
type recordSet struct {
	snap    *gitx.Snapshot
	scanned []scannedRecord
	loaded  bool
}

type scannedRecord struct {
	path, kind, id string
	fields         map[string]*yaml.Node
}

// check returns the relationship findings for one changed record. Paths that are
// not canonical records, and records with unusable frontmatter (reported by the
// frontmatter rules), yield nothing.
func (s *recordSet) check(ctx context.Context, relPath string, data []byte) ([]Finding, error) {
	var kind, id string
	if m := workIndexRE.FindStringSubmatch(relPath); m != nil {
		kind, id = "work", m[1]
	} else if m := projectIdxRE.FindStringSubmatch(relPath); m != nil {
		kind, id = "projects", m[1]
	} else {
		return nil, nil
	}
	body, bodyLine, fields, _, ok := parseRecord(data)
	if !ok {
		return nil, nil
	}

	var findings []Finding
	report := func(rule string, line int, format string, args ...any) {
		findings = append(findings, Finding{
			Checker:  "frontmatter",
			Rule:     rule,
			Severity: SeverityError,
			Path:     relPath,
			Line:     line,
			Message:  fmt.Sprintf(format, args...),
		})
	}

	var supersedes []string
	for _, key := range []string{"related", "supersedes"} {
		targets, problems := recordIDList(fields[key])
		for _, p := range problems {
			report("invalid-"+key, fieldLine(fields, key), "%s %s", key, p)
		}
		for _, target := range targets {
			if target == id {
				report("invalid-"+key, fieldLine(fields, key), "%s must not name the record itself", key)
				continue
			}
			found, err := s.exists(ctx, target)
			if err != nil {
				return nil, err
			}
			if !found {
				report("missing-"+key, fieldLine(fields, key), "%s names %q, which is not a work item or project", key, target)
				continue
			}
			if key == "supersedes" {
				supersedes = append(supersedes, target)
			}
		}
	}

	if len(supersedes) > 0 {
		looped, err := s.supersedesLoopsTo(ctx, id, supersedes)
		if err != nil {
			return nil, err
		}
		if looped {
			report("supersedes-cycle", fieldLine(fields, "supersedes"), "supersedes chain loops back to %q", id)
		}
		others, err := s.records(ctx)
		if err != nil {
			return nil, err
		}
		for _, target := range supersedes {
			for _, other := range others {
				if other.path == relPath {
					continue
				}
				theirs, _ := recordIDList(other.fields["supersedes"])
				if slices.Contains(theirs, target) {
					report("duplicate-supersedes", fieldLine(fields, "supersedes"),
						"%q is also superseded by %s", target, other.path)
				}
			}
		}
	}

	status, _ := scalarString(fields["status"])
	closed := status == "done" || status == "dropped"
	if closed && !hasClosureText(body) {
		line := bodyLine
		for i, l := range strings.Split(body, "\n") {
			if closureHeadingRE.MatchString(l) {
				line = bodyLine + i
				break
			}
		}
		report("missing-closure", line, "a %s record needs a ## Closure section with text", status)
	}

	switch {
	case kind == "projects" && closed:
		others, err := s.records(ctx)
		if err != nil {
			return nil, err
		}
		for _, other := range others {
			project, _ := scalarString(other.fields["project"])
			otherStatus, _ := scalarString(other.fields["status"])
			if other.kind == "work" && project == id && otherStatus == "open" {
				report("closed-project-open-work", fieldLine(fields, "status"),
					"project is %s but %s is still open", status, other.path)
			}
		}
	case kind == "work" && status == "open":
		project, ok := scalarString(fields["project"])
		if !ok || !recordIDRE.MatchString(project) {
			break
		}
		projectPath := "projects/" + project + "/index.md"
		projectData, found, err := s.snap.ReadIndexBlob(ctx, projectPath)
		if err != nil && !found {
			return nil, fmt.Errorf("read %s: %w", projectPath, err)
		}
		_, _, projectFields, ambiguous, ok := parseRecord(projectData)
		if !ok || ambiguous {
			break
		}
		if st, _ := scalarString(projectFields["status"]); st == "done" || st == "dropped" {
			report("closed-project-open-work", fieldLine(fields, "project"),
				"open work item belongs to %s, which is %s", projectPath, st)
		}
	}

	return findings, nil
}

// parseRecord reads a record's frontmatter. ambiguous means it repeats a key, so
// scans of other records skip it.
func parseRecord(data []byte) (body string, bodyLine int, fields map[string]*yaml.Node, ambiguous, ok bool) {
	raw, body, bodyLine, hasFM, err := extractFrontmatter(data)
	if err != nil || !hasFM {
		return "", 0, nil, false, false
	}
	_, fields, dups, err := parseYAMLMapping(raw)
	if err != nil {
		return "", 0, nil, false, false
	}
	return body, bodyLine, fields, len(dups) > 0, true
}

// recordIDList reads a property that is one record ID or a list of them. An
// absent, null or empty value is an empty list. Each problem completes a
// sentence that starts with the property name.
func recordIDList(node *yaml.Node) (ids, problems []string) {
	if node == nil {
		return nil, nil
	}
	if node.Kind == yaml.AliasNode {
		node = node.Alias
	}
	items := []*yaml.Node{node}
	switch {
	case node.Kind == yaml.SequenceNode:
		items = node.Content
	case node.Kind == yaml.ScalarNode && (node.Tag == "!!null" || node.Tag == "!!str" && strings.TrimSpace(node.Value) == ""):
		return nil, nil
	}
	for _, item := range items {
		value, ok := scalarString(item)
		switch {
		case !ok:
			problems = append(problems, "must be a record ID or a list of record IDs")
		case !recordIDRE.MatchString(value):
			problems = append(problems, fmt.Sprintf("must use record IDs, not %q", value))
		case !slices.Contains(ids, value):
			ids = append(ids, value)
		}
	}
	return ids, problems
}

func recordCandidates(id string) []string {
	return []string{
		"work/" + id + "/index.md",
		"work/" + id + "/agent/state.md",
		"projects/" + id + "/index.md",
	}
}

func (s *recordSet) exists(ctx context.Context, id string) (bool, error) {
	for _, p := range recordCandidates(id) {
		// An oversized record is reported as found together with an error.
		_, found, err := s.snap.ReadIndexBlob(ctx, p)
		if found {
			return true, nil
		}
		if err != nil {
			return false, fmt.Errorf("read %s: %w", p, err)
		}
	}
	return false, nil
}

// supersedesLoopsTo reports whether following supersedes from targets reaches id.
func (s *recordSet) supersedesLoopsTo(ctx context.Context, id string, targets []string) (bool, error) {
	visited := make(map[string]bool)
	queue := slices.Clone(targets)
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		if cur == id {
			return true, nil
		}
		if visited[cur] {
			continue
		}
		visited[cur] = true
		for _, p := range recordCandidates(cur) {
			data, found, err := s.snap.ReadIndexBlob(ctx, p)
			if err != nil && !found {
				return false, fmt.Errorf("read %s: %w", p, err)
			}
			if !found {
				continue
			}
			if _, _, fields, ambiguous, ok := parseRecord(data); ok && !ambiguous {
				next, _ := recordIDList(fields["supersedes"])
				queue = append(queue, next...)
			}
			break
		}
	}
	return false, nil
}

// records returns every record with readable frontmatter. A legacy state.md is
// skipped when the same work item has an index.md.
func (s *recordSet) records(ctx context.Context) ([]scannedRecord, error) {
	if s.loaded {
		return s.scanned, nil
	}
	for _, prefix := range []string{"work", "projects"} {
		if err := s.snap.PreloadPrefix(ctx, prefix); err != nil {
			return nil, fmt.Errorf("load %s records: %w", prefix, err)
		}
	}
	all := maps.Clone(s.snap.IndexEntries)
	maps.Copy(all, s.snap.Changed)

	for _, p := range slices.Sorted(maps.Keys(all)) {
		m := recordPathRE.FindStringSubmatch(p)
		if m == nil || all[p].Mode == "120000" || all[p].Mode == "160000" {
			continue
		}
		kind, id := m[1], m[2]
		if m[3] != "index.md" {
			if _, hasIndex := all["work/"+id+"/index.md"]; hasIndex || kind != "work" {
				continue
			}
		}
		data, found, err := s.snap.ReadIndexBlob(ctx, p)
		if err != nil && !found {
			return nil, fmt.Errorf("read %s: %w", p, err)
		}
		if _, _, fields, ambiguous, ok := parseRecord(data); found && ok && !ambiguous {
			s.scanned = append(s.scanned, scannedRecord{path: p, kind: kind, id: id, fields: fields})
		}
	}
	s.loaded = true
	return s.scanned, nil
}

// hasClosureText reports whether a ## Closure section holds anything besides
// headings, HTML comments and the template placeholder. Headings inside code
// fences and comments do not start or end a section.
func hasClosureText(body string) bool {
	var (
		text      strings.Builder
		inClosure bool
		inComment bool
		fenceChar byte
		fenceLen  int
	)
	for line := range strings.SplitSeq(body, "\n") {
		if fenceLen > 0 {
			if isClosingFenceLine(line, fenceChar, fenceLen) {
				fenceLen = 0
			} else if inClosure {
				text.WriteString(line + "\n")
			}
			continue
		}
		if !inComment {
			if ch, n, ok := isOpeningFenceLine(line); ok {
				fenceChar, fenceLen = ch, n
				continue
			}
		}
		var visible string
		visible, inComment = stripHTMLComments(line, inComment)
		switch {
		case closureHeadingRE.MatchString(visible):
			inClosure = true
		case sectionHeadingRE.MatchString(visible):
			inClosure = false
		case inClosure && !subHeadingRE.MatchString(visible):
			text.WriteString(visible + "\n")
		}
	}
	return strings.TrimSpace(closurePlaceholderRE.ReplaceAllString(text.String(), "")) != ""
}

// stripHTMLComments removes comment text from one line. A "<!--" inside a code
// span does not open a comment.
func stripHTMLComments(line string, inComment bool) (string, bool) {
	var out strings.Builder
	for {
		if inComment {
			_, rest, closed := strings.Cut(line, "-->")
			if !closed {
				return out.String(), true
			}
			line = rest
		}
		masked, _ := extractAndMaskCodeSpans(line, 0)
		start := strings.Index(masked, "<!--")
		if start < 0 {
			out.WriteString(line)
			return out.String(), false
		}
		out.WriteString(line[:start])
		line, inComment = line[start+len("<!--"):], true
	}
}
