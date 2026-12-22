package hook

import (
	"slices"
	"strings"
)

// heredoc is one "<<" redirection. body is filled once the tokenizer reaches it.
type heredoc struct {
	delim     string
	quoted    bool // a quoted delimiter turns off expansion in the body
	stripTabs bool // "<<-"
	fd        int
	body      string
}

// readHeredoc reads the delimiter after "<<" at s[i:] and returns the index
// after it, or nil when no delimiter follows.
func readHeredoc(s string, i int) (*heredoc, int) {
	h := &heredoc{}
	if i < len(s) && s[i] == '-' {
		h.stripTabs = true
		i++
	}
	for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
		i++
	}
	var delim strings.Builder
	for i < len(s) && !strings.ContainsRune(" \t\r\n;&|<>()", rune(s[i])) {
		switch s[i] {
		case '\'', '"':
			h.quoted = true
			body, _, _ := strings.Cut(s[i+1:], s[i:i+1])
			delim.WriteString(body)
			i = min(i+len(body)+2, len(s))
		case '\\':
			h.quoted = true
			if i+1 < len(s) {
				delim.WriteByte(s[i+1])
			}
			i += 2
		default:
			delim.WriteByte(s[i])
			i++
		}
	}
	h.delim = delim.String()
	if h.delim == "" {
		return nil, i
	}
	return h, min(i, len(s))
}

// maxHeredocMisses bounds the searches of a whole script for a closing line that
// is not there.
const maxHeredocMisses = 8

// skipHeredocs reads the bodies that start at s[i:], in order, and returns the
// index after the last one. A body with no closing line, and any after it, is left
// to be read as commands, so that "<<" used as a shift cannot hide them. inSubstitution also
// accepts a closing line that ends the surrounding "$(".
func skipHeredocs(s string, i int, pending []*heredoc, inSubstitution bool, misses *int) int {
	for _, h := range pending {
		if *misses >= maxHeredocMisses {
			return i
		}
		var body strings.Builder
		found := false
		for pos := i; pos < len(s) && !found; {
			line, next := readHeredocLine(s, pos, !h.quoted)
			text := line
			if h.stripTabs {
				text = strings.TrimLeft(line, "\t")
			}
			switch {
			case text == h.delim:
				found = true
				i = min(next, len(s))
			case inSubstitution && strings.HasPrefix(text, h.delim+")"):
				found = true
				i = pos + strings.Index(s[pos:], h.delim+")") + len(h.delim)
			default:
				body.WriteString(text + "\n")
			}
			pos = next
		}
		if !found {
			*misses++
			return i
		}
		h.body = body.String()
	}
	return i
}

// readHeredocLine returns the line at s[pos:] and the index of the next one. With
// join, a line that ends in an unescaped backslash continues on the next, as Bash
// reads the body of an unquoted heredoc.
func readHeredocLine(s string, pos int, join bool) (string, int) {
	var joined strings.Builder
	for {
		line, _, more := strings.Cut(s[pos:], "\n")
		pos += len(line) + 1
		backslashes := len(line) - len(strings.TrimRight(line, `\`))
		if join && more && backslashes%2 == 1 {
			joined.WriteString(line[:len(line)-1])
			continue
		}
		if joined.Len() == 0 {
			return line, pos
		}
		joined.WriteString(line)
		return joined.String(), pos
	}
}

// stdinPaths are the files that name the shell's own standard input.
var stdinPaths = []string{"/dev/stdin", "/dev/fd/0", "/proc/self/fd/0"}

// shellOnlyParses reports whether a shell started with args checks syntax without
// running anything: -n or -o noexec.
func shellOnlyParses(args []string) bool {
	parses := false
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--rcfile" || a == "--init-file" {
			i++
			continue
		}
		if strings.HasPrefix(a, "--") && a != "--" {
			continue
		}
		if len(a) < 2 || a == "--" || a[0] != '-' && a[0] != '+' {
			break
		}
		on := a[0] == '-'
		for _, ch := range a[1:] {
			switch ch {
			case 'n':
				parses = on
			case 'o', 'O':
				i++
				if ch == 'o' && i < len(args) && args[i] == "noexec" {
					parses = on
				}
			}
		}
	}
	return parses
}

// shellReadsStdin reports whether a shell started with args takes its script from
// standard input: no -c, and no script file unless -s makes operands arguments.
func shellReadsStdin(args []string) bool {
	fromStdin := false
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "-" || a == "--":
			rest := args[i+1:]
			return fromStdin || len(rest) == 0 || slices.Contains(stdinPaths, rest[0])
		case a == "--rcfile" || a == "--init-file":
			i++
		case strings.HasPrefix(a, "--"):
		case len(a) > 1 && (a[0] == '-' || a[0] == '+'):
			for _, ch := range a[1:] {
				switch ch {
				case 'c':
					return false
				case 's':
					fromStdin = true
				case 'o', 'O':
					i++
				}
			}
		default:
			return fromStdin || slices.Contains(stdinPaths, a)
		}
	}
	return true
}

// groupInput maps the index of each token in a compound command to the heredocs
// redirected to that compound command as a whole.
func groupInput(tokens []shellToken) map[int][]*heredoc {
	out := make(map[int][]*heredoc)
	var open []int
	commandStart := true
	for i, tok := range tokens {
		if tok.isSub || tok.isRedir {
			continue
		}
		closes := false
		switch {
		case tok.isSep:
			commandStart = true
			switch tok.text {
			case "(":
				open = append(open, i)
			case ")":
				closes = true
			}
		case commandStart && !tok.quoted:
			switch tok.text {
			case "{", "if", "while", "until", "for", "select":
				open = append(open, i)
				commandStart = tok.text != "for" && tok.text != "select"
			case "}", "fi", "done":
				closes = true
				commandStart = false
			case "then", "do", "else", "elif", "!":
			default:
				commandStart = false
			}
		default:
			commandStart = false
		}
		if !closes || len(open) == 0 {
			continue
		}
		start := open[len(open)-1]
		open = open[:len(open)-1]
		for j := i + 1; j < len(tokens) && !tokens[j].isSep; j++ {
			if h := tokens[j].heredoc; h != nil && h.fd == 0 {
				for k := start; k < i; k++ {
					out[k] = append(out[k], h)
				}
			}
		}
	}
	return out
}

// heredocSubstitutions returns the command substitutions that the shell runs
// while expanding the body of an unquoted heredoc.
func heredocSubstitutions(body string) []string {
	var out []string
	for i := 0; i < len(body); {
		switch {
		case body[i] == '\\':
			i += 2
		case body[i] == '`':
			inner, end := scanBacktick(body, i+1)
			out = append(out, inner)
			i = end
		case strings.HasPrefix(body[i:], "$("):
			inner, end := scanDollarParen(body, i+2)
			out = append(out, inner)
			i = end
		default:
			i++
		}
	}
	return out
}
