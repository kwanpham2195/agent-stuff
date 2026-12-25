package review

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// refMarkup is the bold or code markup that may surround any part of the line.
const refMarkup = "(?:\\*\\*|`)*"

// refPattern matches a whole review-of line, optionally indented, in a list or a
// quote. Text may follow a rev that is a commit hash.
var refPattern = regexp.MustCompile(`(?m)^[ \t]*(?:(?:>|(?:[-*+]|\d+[.)])[ \t])[ \t]*)*` + refMarkup +
	`review-of:` + refMarkup + `[ \t]+` + refMarkup + `(\S+?)` + refMarkup +
	`[ \t]+` + refMarkup + `target=` + refMarkup + `(\S+?)` + refMarkup +
	`(?:[ \t]+` + refMarkup + `rev=` + refMarkup +
	`(?:([0-9a-f]{7,64})` + refMarkup + `(?:[.,;:)]*(?:[ \t].*)?)?|(\S+?)` + refMarkup + `))?[ \t]*\r?$`)

// ErrEmptyQuote is returned when a grant has no quoted user words.
var ErrEmptyQuote = errors.New("a grant needs the user's quoted words")

// Ref is a parsed `review-of: <work-id> target=<artifact> rev=<revision>` line.
type Ref struct {
	Work   string
	Target string
	Rev    string
}

// ParseRef returns the first review reference line in text. It skips the
// template line with the <work-id> placeholder, which briefs quote.
func ParseRef(text string) (Ref, bool) {
	for _, m := range refPattern.FindAllStringSubmatch(text, -1) {
		if m[1] != "<work-id>" {
			// At most one of the two rev groups matches.
			return Ref{Work: m[1], Target: m[2], Rev: m[3] + m[4]}, true
		}
	}
	return Ref{}, false
}

// Decision is the outcome of checking one review launch.
type Decision struct {
	Allowed bool
	// Joined is true when the launch joined an existing round.
	Joined bool
	// Used and Limit are the rounds used after this launch and the rounds allowed.
	Used  int
	Limit int
	// Reason explains a denial.
	Reason string
}

// Check applies the decision rule to one launch on target and records the launch
// in f when it is allowed. A launch joins an existing round when its revision
// matches that round or its request ID matches an earlier launch. Otherwise it
// opens a new round when rounds used are below the ceiling plus grants. A launch
// without a revision always opens its own round. Grants count only when
// grantsApply is true, that is for stores keyed by a work item.
func Check(f *File, target, rev string, launch Launch, grantsApply bool) Decision {
	t := f.Targets[target]
	if t == nil {
		t = &Target{Ceiling: DefaultCeiling}
		f.Targets[target] = t
	}
	if t.Ceiling <= 0 {
		t.Ceiling = DefaultCeiling
	}
	limit := t.Limit(grantsApply)

	if i := joinIndex(t, rev, launch.Request); i >= 0 {
		t.Rounds[i].Launches = append(t.Rounds[i].Launches, launch)
		return Decision{Allowed: true, Joined: true, Used: len(t.Rounds), Limit: limit}
	}
	if len(t.Rounds) < limit {
		t.Rounds = append(t.Rounds, Round{Rev: rev, Launches: []Launch{launch}})
		return Decision{Allowed: true, Used: len(t.Rounds), Limit: limit}
	}
	return Decision{Used: len(t.Rounds), Limit: limit, Reason: denyReason(target, len(t.Rounds), limit, rev, grantsApply)}
}

// Limit returns the rounds allowed for t: its ceiling plus, when grantsApply is
// true, one per grant with a non-empty quote.
func (t *Target) Limit(grantsApply bool) int {
	if t == nil {
		return DefaultCeiling
	}
	limit := t.Ceiling
	if limit <= 0 {
		limit = DefaultCeiling
	}
	if grantsApply {
		for _, g := range t.Grants {
			if strings.TrimSpace(g.Quote) != "" {
				limit++
			}
		}
	}
	return limit
}

func joinIndex(t *Target, rev string, request *string) int {
	for i, r := range t.Rounds {
		if rev != "" && r.Rev == rev {
			return i
		}
		if request == nil || *request == "" {
			continue
		}
		for _, l := range r.Launches {
			if l.Request != nil && *l.Request == *request {
				return i
			}
		}
	}
	return -1
}

func denyReason(target string, used, limit int, rev string, grantsApply bool) string {
	var b strings.Builder
	fmt.Fprintf(&b, "review ceiling reached: %d of %d rounds for %s.", used, limit, target)
	if grantsApply {
		b.WriteString(" Ask the user whether to allow one more round. If they agree, run `agentctl review grant <work-id> " + target + " --quote \"<their words>\"`.")
	} else {
		b.WriteString(" Start the brief with `review-of: <work-id> target=<artifact> rev=<revision>` to count against a work item, and ask the user before more reviews.")
	}
	if rev == "" {
		b.WriteString(" Add `rev=` so retries on the same revision join one round.")
	}
	return b.String()
}

// AddGrant records one extra round for target with the user's quoted words.
func AddGrant(f *File, target, quote string, now time.Time) error {
	if strings.TrimSpace(quote) == "" {
		return ErrEmptyQuote
	}
	t := f.Targets[target]
	if t == nil {
		t = &Target{Ceiling: DefaultCeiling}
		f.Targets[target] = t
	}
	t.Grants = append(t.Grants, Grant{Quote: quote, At: now.UTC()})
	return nil
}
