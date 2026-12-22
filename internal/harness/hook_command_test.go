package harness_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kwanpham2195/agent-stuff/internal/harness"
)

// Codex skips a changed hook until the user trusts it again.
func TestPreToolHookCommandIsPinned(t *testing.T) {
	t.Parallel()
	for _, h := range []string{"claude", "codex", "antigravity"} {
		for execPath, want := range map[string]string{
			"": `b=$(command -v agentctl 2>/dev/null || true); [ -n "$b" ] || exit 0; exec "$b" hook agent ` + h + ` pre-tool`,
			"/opt/agentctl": `b=$(command -v agentctl 2>/dev/null || true); [ -n "$b" ] || b='/opt/agentctl'; [ -x "$b" ] || exit 0; exec "$b" hook agent ` +
				h + ` pre-tool`,
		} {
			if got := harness.BuildAgentHookCommand(execPath, h, "pre-tool"); got != want {
				t.Errorf("%s %q:\n got %s\nwant %s", h, execPath, got, want)
			}
		}
	}
}

func TestSessionStartHookSaysAgentctlIsMissing(t *testing.T) {
	t.Parallel()
	gone := filepath.Join(t.TempDir(), "it's gone", "agentctl")
	for _, h := range []string{"claude", "codex", "antigravity"} {
		for _, execPath := range []string{"", gone} {
			cmd := exec.CommandContext(t.Context(), "/bin/sh", "-c", harness.BuildAgentHookCommand(execPath, h, "session-start"))
			cmd.Env = []string{"PATH=" + t.TempDir()}
			cmd.Stderr = os.Stderr
			out, err := cmd.Output()
			if err != nil {
				t.Fatalf("%s %q: %v", h, execPath, err)
			}
			var reply struct {
				HookSpecificOutput struct {
					HookEventName     string `json:"hookEventName"`
					AdditionalContext string `json:"additionalContext"`
				} `json:"hookSpecificOutput"`
				InjectSteps []struct {
					SystemMessage struct {
						SystemMessage string `json:"systemMessage"`
					} `json:"systemMessage"`
				} `json:"injectSteps"`
			}
			if err := json.Unmarshal(out, &reply); err != nil {
				t.Fatalf("%s %q: %v in %q", h, execPath, err, out)
			}
			msg := reply.HookSpecificOutput.AdditionalContext
			if h == "antigravity" {
				if len(reply.InjectSteps) != 1 {
					t.Fatalf("antigravity reply %q", out)
				}
				msg = reply.InjectSteps[0].SystemMessage.SystemMessage
			} else if reply.HookSpecificOutput.HookEventName != "SessionStart" {
				t.Errorf("%s event %q", h, out)
			}
			if !strings.Contains(msg, "agentctl is missing") || !strings.Contains(msg, "guards are off") {
				t.Errorf("%s message %q", h, msg)
			}
		}
	}
}
