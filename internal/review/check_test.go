package review_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/kwanpham2195/agent-stuff/internal/review"
)

func newFile() *review.File {
	return &review.File{Version: review.SchemaVersion, Targets: map[string]*review.Target{}}
}

func launch(request string) review.Launch {
	l := review.Launch{Tool: "Agent", Session: "s1", At: time.Unix(0, 0).UTC()}
	if request != "" {
		l.Request = &request
	}
	return l
}

func TestParseRef(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		text string
		want review.Ref
		ok   bool
	}{
		{"full line", "Review this.\nreview-of: 20261221-x target=design-draft rev=8a2bc7f\nmore", review.Ref{"20261221-x", "design-draft", "8a2bc7f"}, true},
		{"no rev", "review-of: w target=pr-12", review.Ref{"w", "pr-12", ""}, true},
		{"trailing space and CRLF", "review-of: w target=t rev=r \r\nnext", review.Ref{"w", "t", "r"}, true},
		{"indented", "  \treview-of: w target=t rev=abcdef1", review.Ref{"w", "t", "abcdef1"}, true},
		{"list item", "- review-of: w target=t rev=abcdef1", review.Ref{"w", "t", "abcdef1"}, true},
		{"numbered item", "2. review-of: w target=t rev=abcdef1", review.Ref{"w", "t", "abcdef1"}, true},
		{"quote", "> review-of: w target=t rev=abcdef1", review.Ref{"w", "t", "abcdef1"}, true},
		{"bold line", "**review-of: w target=t rev=abcdef1**", review.Ref{"w", "t", "abcdef1"}, true},
		{"bold key", "**review-of:** w target=t rev=abcdef1", review.Ref{"w", "t", "abcdef1"}, true},
		{"backticks", "`review-of: w target=t rev=abcdef1`", review.Ref{"w", "t", "abcdef1"}, true},
		{"backtick values", "review-of: `w` target=`t` rev=`abcdef1`", review.Ref{"w", "t", "abcdef1"}, true},
		{"list bold backticks", "* **`review-of: w target=t rev=abcdef1`**\r\nx", review.Ref{"w", "t", "abcdef1"}, true},
		{"trailing text", "review-of: w target=t rev=abcdef1 (second pass)", review.Ref{"w", "t", "abcdef1"}, true},
		{"trailing period", "review-of: w target=t rev=abcdef1.", review.Ref{"w", "t", "abcdef1"}, true},
		{"after placeholder", "review-of: <work-id> target=<artifact> rev=<revision>\nreview-of: w target=t rev=abcdef1", review.Ref{"w", "t", "abcdef1"}, true},
		{"markup, no rev", "- `review-of: w target=pr-12`", review.Ref{"w", "pr-12", ""}, true},
		{"placeholder", "review-of: <work-id> target=<artifact> rev=<revision>", review.Ref{}, false},
		{"quoted placeholder", "  `review-of: <work-id> target=<artifact> rev=<commit>`", review.Ref{}, false},
		{"mid-sentence backticks", "Add the `review-of: w target=t rev=abcdef1` line.", review.Ref{}, false},
		{"trailing text without rev", "review-of: w target=t and more", review.Ref{}, false},
		{"trailing text after non-hash rev", "review-of: w target=t rev=head and more", review.Ref{}, false},
		{"not at line start", "please review-of: w target=t", review.Ref{}, false},
		{"missing target", "review-of: w rev=r", review.Ref{}, false},
		{"no line", "research the API", review.Ref{}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, ok := review.ParseRef(tc.text)
			if ok != tc.ok || got != tc.want {
				t.Fatalf("ParseRef = %+v, %v; want %+v, %v", got, ok, tc.want, tc.ok)
			}
		})
	}
}

// The design example: seven launches on one revision make one round, two rechecks
// make rounds 2 and 3, a fourth revision is denied until a grant.
func TestCheckDesignExample(t *testing.T) {
	t.Parallel()
	f := newFile()
	for range 7 {
		if d := review.Check(f, "design-draft", "8a2bc7f", launch(""), true); !d.Allowed {
			t.Fatalf("goldfish launch denied: %+v", d)
		}
	}
	for _, rev := range []string{"c41d0e2", "91f3a7b"} {
		if d := review.Check(f, "design-draft", rev, launch(""), true); !d.Allowed || d.Joined {
			t.Fatalf("recheck on %s = %+v, want a new allowed round", rev, d)
		}
	}
	d := review.Check(f, "design-draft", "fourth01", launch(""), true)
	if d.Allowed || d.Used != 3 || d.Limit != 3 {
		t.Fatalf("fourth revision = %+v, want denied at 3 of 3", d)
	}
	if !strings.Contains(d.Reason, "3 of 3 rounds for design-draft") || !strings.Contains(d.Reason, "agentctl review grant") {
		t.Errorf("reason = %q", d.Reason)
	}
	// A retry on an earlier revision still joins its round after the ceiling.
	if d := review.Check(f, "design-draft", "c41d0e2", launch(""), true); !d.Allowed || !d.Joined {
		t.Fatalf("retry on round 2 = %+v, want joined", d)
	}
	if err := review.AddGrant(f, "design-draft", "one more review for the draft", time.Now()); err != nil {
		t.Fatal(err)
	}
	if d := review.Check(f, "design-draft", "fourth01", launch(""), true); !d.Allowed || d.Limit != 4 {
		t.Fatalf("after grant = %+v, want allowed with limit 4", d)
	}
	if d := review.Check(f, "design-draft", "fifth001", launch(""), true); d.Allowed {
		t.Fatalf("grant allowed more than one round: %+v", d)
	}
	if got := len(f.Targets["design-draft"].Rounds[0].Launches); got != 7 {
		t.Errorf("round 1 launches = %d, want 7", got)
	}
}

func TestCheckRetryByRequestID(t *testing.T) {
	t.Parallel()
	f := newFile()
	review.Check(f, "t", "", launch("req-1"), true)
	review.Check(f, "t", "", launch("req-2"), true)
	review.Check(f, "t", "", launch("req-3"), true)
	if d := review.Check(f, "t", "", launch("req-2"), true); !d.Allowed || !d.Joined {
		t.Fatalf("retry by request id = %+v, want joined", d)
	}
	d := review.Check(f, "t", "", launch(""), true)
	if d.Allowed {
		t.Fatalf("launch without rev past ceiling allowed: %+v", d)
	}
	if !strings.Contains(d.Reason, "Add `rev=`") {
		t.Errorf("missing-rev hint absent: %q", d.Reason)
	}
}

func TestCheckMissingRevOpensRoundEachTime(t *testing.T) {
	t.Parallel()
	f := newFile()
	for i := range 3 {
		if d := review.Check(f, "t", "", launch(""), true); !d.Allowed || d.Used != i+1 {
			t.Fatalf("launch %d = %+v", i+1, d)
		}
	}
}

func TestGrantsIgnoredWithoutWorkReferenceOrQuote(t *testing.T) {
	t.Parallel()
	f := newFile()
	f.Targets[review.SessionTarget] = &review.Target{
		Ceiling: 1,
		Grants:  []review.Grant{{Quote: "yes"}},
		Rounds:  []review.Round{{Rev: "a"}},
	}
	if d := review.Check(f, review.SessionTarget, "b", launch(""), false); d.Allowed {
		t.Fatalf("session store used a grant: %+v", d)
	}
	if !strings.Contains(review.Check(f, review.SessionTarget, "b", launch(""), false).Reason, "review-of:") {
		t.Error("session denial does not ask for a review-of line")
	}
	f.Targets["w"] = &review.Target{Ceiling: 1, Grants: []review.Grant{{Quote: "  "}}, Rounds: []review.Round{{Rev: "a"}}}
	if d := review.Check(f, "w", "b", launch(""), true); d.Allowed {
		t.Fatalf("empty-quote grant counted: %+v", d)
	}
	if err := review.AddGrant(f, "w", " ", time.Now()); !errors.Is(err, review.ErrEmptyQuote) {
		t.Fatalf("AddGrant empty quote err = %v", err)
	}
}
