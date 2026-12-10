package check

import (
	"regexp"
	"strings"
)

type mdLink struct {
	Line                 int
	Target               string
	IsAntigravityInclude bool
}

type codeSpan struct {
	Line int
	Text string
}

type markdownScan struct {
	Links     []mdLink
	CodeSpans []codeSpan
}

var (
	mdFenceOpenPattern = regexp.MustCompile("^ {0,3}(`{3,}|~{3,})(.*)$")
	mdRefDefPattern    = regexp.MustCompile(
		`^ {0,3}\[[^^\]]` + `[^\]]*\]:[ \t]+(?:<([^>\n]+)>|([^ \t\r\n]+))(?:[ \t]+(?:"[^"\n]*"|'[^'\n]*'|\([^)\n]*\)))?[ \t]*$`,
	)
)

func scanMarkdown(data []byte) markdownScan {
	text := strings.TrimPrefix(string(data), "\ufeff")
	norm := strings.ReplaceAll(text, "\r\n", "\n")
	lines := strings.Split(norm, "\n")

	startIdx := 0
	if len(lines) > 0 && lines[0] == "---" {
		for i := 1; i < len(lines); i++ {
			if strings.TrimRight(lines[i], " \t") == "---" {
				startIdx = i + 1
				break
			}
		}
	}

	var out markdownScan
	var fenceChar byte
	var fenceLen int

	for i := startIdx; i < len(lines); i++ {
		lineNo := i + 1
		line := lines[i]

		if fenceLen > 0 {
			if isClosingFenceLine(line, fenceChar, fenceLen) {
				fenceChar = 0
				fenceLen = 0
			}
			continue
		}

		if ch, n, ok := isOpeningFenceLine(line); ok {
			fenceChar = ch
			fenceLen = n
			continue
		}

		masked, spans := extractAndMaskCodeSpans(line, lineNo)
		out.CodeSpans = append(out.CodeSpans, spans...)

		if refMatch := mdRefDefPattern.FindStringSubmatch(masked); len(refMatch) == 3 {
			target := refMatch[1]
			if target == "" {
				target = refMatch[2]
			}
			if target != "" {
				out.Links = append(out.Links, mdLink{
					Line:   lineNo,
					Target: target,
				})
			}
			continue
		}

		out.Links = append(out.Links, extractInlineLinks(masked, lineNo)...)
	}

	return out
}

func isOpeningFenceLine(line string) (byte, int, bool) {
	m := mdFenceOpenPattern.FindStringSubmatch(line)
	if len(m) != 3 {
		return 0, 0, false
	}
	fence := m[1]
	rest := m[2]
	if fence[0] == '`' && strings.Contains(rest, "`") {
		return 0, 0, false
	}
	return fence[0], len(fence), true
}

func isClosingFenceLine(line string, ch byte, minLen int) bool {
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

func extractAndMaskCodeSpans(line string, lineNo int) (string, []codeSpan) {
	if !strings.Contains(line, "`") {
		return line, nil
	}
	buf := []byte(line)
	var spans []codeSpan

	for i := 0; i < len(line); {
		if line[i] != '`' || isEscapedByte(line, i) {
			i++
			continue
		}
		tickLen := 0
		for i+tickLen < len(line) && line[i+tickLen] == '`' {
			tickLen++
		}
		openEnd := i + tickLen
		closeIdx := findMatchingBackticks(line, openEnd, tickLen)
		if closeIdx == -1 {
			i = openEnd
			continue
		}
		spans = append(spans, codeSpan{
			Line: lineNo,
			Text: line[openEnd:closeIdx],
		})
		for j := i; j < closeIdx+tickLen; j++ {
			buf[j] = ' '
		}
		i = closeIdx + tickLen
	}

	return string(buf), spans
}

func findMatchingBackticks(line string, start, wantLen int) int {
	for i := start; i < len(line); {
		if line[i] != '`' {
			i++
			continue
		}
		run := 0
		for i+run < len(line) && line[i+run] == '`' {
			run++
		}
		if run == wantLen {
			return i
		}
		i += run
	}
	return -1
}

func isEscapedByte(s string, idx int) bool {
	bs := 0
	for i := idx - 1; i >= 0 && s[i] == '\\'; i-- {
		bs++
	}
	return bs%2 == 1
}

func extractInlineLinks(line string, lineNo int) []mdLink {
	var links []mdLink
	for i := 0; i < len(line); i++ {
		if line[i] != '[' || isEscapedByte(line, i) {
			continue
		}
		isInclude := i > 0 && line[i-1] == '@' && !isEscapedByte(line, i-1)
		closeIdx := findClosingBracket(line, i+1)
		if closeIdx == -1 || closeIdx+1 >= len(line) || line[closeIdx+1] != '(' {
			continue
		}
		target, endParen, ok := parseLinkDestination(line, closeIdx+2)
		if !ok {
			continue
		}
		links = append(links, mdLink{
			Line:                 lineNo,
			Target:               target,
			IsAntigravityInclude: isInclude,
		})
		i = endParen
	}
	return links
}

func findClosingBracket(line string, start int) int {
	depth := 1
	for i := start; i < len(line); i++ {
		if isEscapedByte(line, i) {
			continue
		}
		switch line[i] {
		case '[':
			depth++
		case ']':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

func parseLinkDestination(line string, start int) (target string, endParen int, ok bool) {
	pos := start
	for pos < len(line) && (line[pos] == ' ' || line[pos] == '\t') {
		pos++
	}
	if pos >= len(line) {
		return "", 0, false
	}

	if line[pos] == '<' {
		pos++
		end := pos
		for end < len(line) && line[end] != '>' {
			if line[end] == '<' && !isEscapedByte(line, end) {
				return "", 0, false
			}
			end++
		}
		if end >= len(line) {
			return "", 0, false
		}
		target = line[pos:end]
		pos = end + 1
	} else {
		destStart := pos
		parenDepth := 0
		for pos < len(line) {
			ch := line[pos]
			if ch == ' ' || ch == '\t' {
				break
			}
			if ch == '(' && !isEscapedByte(line, pos) {
				parenDepth++
				pos++
				continue
			}
			if ch == ')' && !isEscapedByte(line, pos) {
				if parenDepth == 0 {
					break
				}
				parenDepth--
				pos++
				continue
			}
			pos++
		}
		if parenDepth != 0 {
			return "", 0, false
		}
		target = line[destStart:pos]
	}

	for pos < len(line) && (line[pos] == ' ' || line[pos] == '\t') {
		pos++
	}
	if pos < len(line) && line[pos] != ')' {
		// Skip optional quoted or parenthesized CommonMark title.
		quote := line[pos]
		closeQuote := quote
		switch quote {
		case '"', '\'':
		case '(':
			closeQuote = ')'
		default:
			return "", 0, false
		}
		pos++
		for pos < len(line) && (line[pos] != closeQuote || isEscapedByte(line, pos)) {
			pos++
		}
		if pos >= len(line) {
			return "", 0, false
		}
		pos++
		for pos < len(line) && (line[pos] == ' ' || line[pos] == '\t') {
			pos++
		}
	}

	if pos >= len(line) || line[pos] != ')' {
		return "", 0, false
	}
	return target, pos, true
}
