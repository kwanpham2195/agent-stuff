package hook_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kwanpham2195/agent-stuff/internal/config"
	"github.com/kwanpham2195/agent-stuff/internal/fsx"
	"github.com/kwanpham2195/agent-stuff/internal/hook"
	"github.com/kwanpham2195/agent-stuff/internal/workspace"
)

func TestAgentHookSessionStartAndFailOpen(t *testing.T) {
	tmp := t.TempDir()
	homeDir, err := fsx.CanonicalizePath(tmp)
	if err != nil {
		t.Fatalf("canonicalize tmp: %v", err)
	}
	agentHome := filepath.Join(homeDir, ".agents")
	wsDir := filepath.Join(agentHome, "context", "workspaces", "demo")
	codeRoot := filepath.Join(homeDir, "Projects", "app")
	localRules := filepath.Join(agentHome, "local", "demo", "AGENTS.local.md")

	for _, dir := range []string{
		wsDir,
		filepath.Join(wsDir, "skills", "demo-build"),
		filepath.Join(codeRoot, ".git"),
		filepath.Join(codeRoot, "sub"),
		filepath.Dir(localRules),
	} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", dir, err)
		}
	}
	wsAgents := filepath.Join(wsDir, "AGENTS.md")
	if err := os.WriteFile(wsAgents, []byte("# Demo\n"), 0o644); err != nil {
		t.Fatalf("write ws AGENTS.md: %v", err)
	}
	if err := os.WriteFile(filepath.Join(wsDir, "skills", "demo-build", "SKILL.md"), []byte("---\nname: demo-build\ndescription: build helper\n---\n# Build\n"), 0o644); err != nil {
		t.Fatalf("write skill: %v", err)
	}
	if err := os.WriteFile(localRules, []byte("# Local\n"), 0o644); err != nil {
		t.Fatalf("write local rules: %v", err)
	}

	seedMainFiles(t, agentHome)

	cfg := config.Config{
		HomeDir:   homeDir,
		AgentHome: agentHome,
		Workspaces: map[config.WorkspaceID]config.WorkspaceConfig{
			"demo": {
				ID:         "demo",
				Path:       wsDir,
				CodeRoots:  []string{codeRoot},
				LocalRules: localRules,
				Grants: config.GrantsConfig{
					PushContext: "ask",
					IssueTarget: "github",
				},
			},
		},
	}

	resolver := func(ctx context.Context, c config.Config, dir string) (hook.ResolvedWorkspace, error) {
		res, err := workspace.Resolve(ctx, c, dir)
		if err != nil {
			switch {
			case errors.Is(err, workspace.ErrNoWorkspaceMatch):
				return hook.ResolvedWorkspace{}, hook.ErrNoWorkspaceMatch
			case errors.Is(err, workspace.ErrAmbiguousMatch):
				return hook.ResolvedWorkspace{}, fmt.Errorf("%w: %v", hook.ErrAmbiguousWorkspace, err)
			default:
				return hook.ResolvedWorkspace{}, err
			}
		}
		return hook.ResolvedWorkspace{
			WorkspaceID:  res.WorkspaceID,
			WorkspaceDir: res.WorkspaceDir,
			MatchKind:    res.MatchKind,
			MatchedRoot:  res.MatchedRoot,
			LocalRules:   res.LocalRules,
			PushContext:  res.Grants.PushContext,
			IssueTarget:  res.Grants.IssueTarget,
		}, nil
	}

	runHook := func(harnessName, eventName, stdinStr string, cfgErr error) (int, string, string) {
		var out, errBuf bytes.Buffer
		code := hook.DispatchAgent(t.Context(), hook.AgentOptions{
			Harness:          harnessName,
			Event:            eventName,
			Config:           cfg,
			ConfigErr:        cfgErr,
			Stdin:            strings.NewReader(stdinStr),
			Stdout:           &out,
			Stderr:           &errBuf,
			ResolveWorkspace: resolver,
		})
		return code, out.String(), errBuf.String()
	}

	// 1. Codex unlinked/shadowed: tracked AGENTS.md + AGENTS.override.md blocking parent symlink -> loaded_at_cwd: false & skills_dir present.
	if err := os.Symlink(wsAgents, filepath.Join(codeRoot, "AGENTS.md")); err != nil {
		t.Fatalf("symlink AGENTS.md: %v", err)
	}
	overrideFile := filepath.Join(codeRoot, "sub", "AGENTS.override.md")
	if err := os.WriteFile(overrideFile, []byte("override\n"), 0o644); err != nil {
		t.Fatalf("write override: %v", err)
	}
	if err := os.Symlink(wsAgents, filepath.Join(codeRoot, "sub", "AGENTS.md")); err != nil {
		t.Fatalf("symlink sub AGENTS.md: %v", err)
	}
	// Put a second .git inside sub to act as a ceiling hiding codeRoot/AGENTS.md while sub/AGENTS.override.md shadows sub/AGENTS.md.
	if err := os.MkdirAll(filepath.Join(codeRoot, "sub", ".git"), 0o755); err != nil {
		t.Fatalf("mkdir sub .git: %v", err)
	}

	subDir := filepath.Join(codeRoot, "sub")
	code, stdout, stderr := runHook("codex", "session-start", `{"cwd":"`+subDir+`","source":"compact"}`, nil)
	if code != 0 {
		t.Fatalf("codex session-start exit=%d stderr=%s", code, stderr)
	}
	if len(stdout) >= 500 {
		t.Fatalf("codex capsule size=%d, want < 500 bytes:\n%s", len(stdout), stdout)
	}
	var envObj struct {
		HookSpecificOutput struct {
			AdditionalContext string `json:"additionalContext"`
		} `json:"hookSpecificOutput"`
	}
	if err := json.Unmarshal([]byte(stdout), &envObj); err != nil {
		t.Fatalf("unmarshal stdout: %v\nraw: %s", err, stdout)
	}
	ctxText := envObj.HookSpecificOutput.AdditionalContext
	for _, want := range []string{"workspace: demo", "loaded_at_cwd: false", "skills_dir:", "local_rules:", "recall: resume/compact detected; reread active limits", "push_context=ask"} {
		if !strings.Contains(ctxText, want) {
			t.Errorf("codex capsule missing %q in:\n%s", want, ctxText)
		}
	}

	// 2. Claude must stop .claude/rules/demo.md at the nested sub/.git ceiling -> loaded_at_cwd: false.
	if err := os.MkdirAll(filepath.Join(codeRoot, ".claude", "rules"), 0o755); err != nil {
		t.Fatalf("mkdir claude rules: %v", err)
	}
	if err := os.WriteFile(filepath.Join(codeRoot, ".claude", "rules", "demo.md"), []byte("# Demo rule\n"), 0o644); err != nil {
		t.Fatalf("write claude rule: %v", err)
	}
	code, stdout, stderr = runHook("claude", "session-start", `{"cwd":"`+subDir+`","source":"resume"}`, nil)
	if code != 0 || len(stdout) >= 500 {
		t.Fatalf("claude session-start (nested .git) exit=%d len=%d stderr=%s", code, len(stdout), stderr)
	}
	if err := json.Unmarshal([]byte(stdout), &envObj); err != nil {
		t.Fatalf("unmarshal claude stdout (nested .git): %v", err)
	}
	ctxText = envObj.HookSpecificOutput.AdditionalContext
	if !strings.Contains(ctxText, "loaded_at_cwd: false") || !strings.Contains(ctxText, "skills_dir:") || !strings.Contains(ctxText, "recall:") {
		t.Errorf("expected loaded_at_cwd: false across nested .git ceiling, got:\n%s", ctxText)
	}

	// Remove nested sub/.git ceiling -> now outer .claude/rules/demo.md loads -> loaded_at_cwd: true & no skills_dir.
	if err := os.RemoveAll(filepath.Join(subDir, ".git")); err != nil {
		t.Fatalf("remove sub .git: %v", err)
	}
	code, stdout, stderr = runHook("claude", "session-start", `{"cwd":"`+subDir+`","source":"resume"}`, nil)
	if code != 0 || len(stdout) >= 500 {
		t.Fatalf("claude session-start exit=%d len=%d stderr=%s", code, len(stdout), stderr)
	}
	if err := json.Unmarshal([]byte(stdout), &envObj); err != nil {
		t.Fatalf("unmarshal claude stdout: %v", err)
	}
	ctxText = envObj.HookSpecificOutput.AdditionalContext
	if !strings.Contains(ctxText, "loaded_at_cwd: true") || strings.Contains(ctxText, "skills_dir:") || !strings.Contains(ctxText, "recall:") {
		t.Errorf("unexpected claude capsule:\n%s", ctxText)
	}

	// 3. Fail-open checks (malformed JSON, >1 MiB stdin, ConfigErr) -> exit 0; bad CLI harness/event -> exit 2.
	if code, _, _ := runHook("claude", "pre-tool", "{not-json", nil); code != 0 {
		t.Errorf("malformed JSON exit=%d, want 0", code)
	}
	if code, _, _ := runHook("codex", "pre-tool", strings.Repeat("x", (1<<20)+10), nil); code != 0 {
		t.Errorf("oversized stdin exit=%d, want 0", code)
	}
	if code, _, _ := runHook("claude", "session-start", `{}`, errors.New("broken toml")); code != 0 {
		t.Errorf("config error fail-open exit=%d, want 0", code)
	}
	if code, _, _ := runHook("cursor", "pre-tool", `{}`, nil); code != 2 {
		t.Errorf("invalid harness exit=%d, want 2", code)
	}
	if code, _, _ := runHook("claude", "stop", `{}`, nil); code != 2 {
		t.Errorf("invalid event exit=%d, want 2", code)
	}
}

func TestAgentHookPreToolBypassVectors(t *testing.T) {
	tmp := t.TempDir()
	homeDir, err := fsx.CanonicalizePath(tmp)
	if err != nil {
		t.Fatalf("canonicalize tmp: %v", err)
	}
	wsRepo := filepath.Join(homeDir, ".agents", "workspaces", "demo")
	codeRoot := filepath.Join(homeDir, "Projects", "app")
	outside := filepath.Join(homeDir, "outside")
	for _, d := range []string{filepath.Join(wsRepo, ".git"), filepath.Join(codeRoot, ".git"), outside} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", d, err)
		}
	}

	cfg := config.Config{
		HomeDir:   homeDir,
		AgentHome: filepath.Join(homeDir, ".agents"),
		Workspaces: map[config.WorkspaceID]config.WorkspaceConfig{
			"demo": {
				ID:        "demo",
				Path:      wsRepo,
				CodeRoots: []string{codeRoot},
			},
		},
	}

	resolver := func(ctx context.Context, c config.Config, dir string) (hook.ResolvedWorkspace, error) {
		res, err := workspace.Resolve(ctx, c, dir)
		if err != nil {
			switch {
			case errors.Is(err, workspace.ErrNoWorkspaceMatch):
				return hook.ResolvedWorkspace{}, hook.ErrNoWorkspaceMatch
			case errors.Is(err, workspace.ErrAmbiguousMatch):
				return hook.ResolvedWorkspace{}, fmt.Errorf("%w: %v", hook.ErrAmbiguousWorkspace, err)
			default:
				return hook.ResolvedWorkspace{}, err
			}
		}
		return hook.ResolvedWorkspace{
			WorkspaceID:  res.WorkspaceID,
			WorkspaceDir: res.WorkspaceDir,
			MatchKind:    res.MatchKind,
			MatchedRoot:  res.MatchedRoot,
		}, nil
	}

	cases := []struct {
		name     string
		harness  string
		toolName string
		cwd      string
		input    string
		wantExit int
	}{
		{
			name:     "global commit no-verify",
			harness:  "claude",
			toolName: "Bash",
			cwd:      outside,
			input:    `{"command":"git commit --no-verify -m wip"}`,
			wantExit: 2,
		},
		{
			name:     "global commit -anm",
			harness:  "claude",
			toolName: "Bash",
			cwd:      outside,
			input:    `{"command":"git commit -anm wip"}`,
			wantExit: 2,
		},
		{
			name:     "global push no-verify",
			harness:  "codex",
			toolName: "exec_command",
			cwd:      outside,
			input:    `{"cmd":"git push --no-verify origin main"}`,
			wantExit: 2,
		},
		{
			name:     "codex shell argv commit -n",
			harness:  "codex",
			toolName: "shell",
			cwd:      outside,
			input:    `{"command":["bash","-o","pipefail","-c","git commit -n -m x"]}`,
			wantExit: 2,
		},
		{
			name:     "workspace repo -c core.hooksPath via codex workdir",
			harness:  "codex",
			toolName: "shell",
			cwd:      outside,
			input:    `{"command":"git -ccore.hooksPath=/tmp commit -m x","workdir":"` + wsRepo + `"}`,
			wantExit: 2,
		},
		{
			name:     "workspace repo cd then command substitution",
			harness:  "claude",
			toolName: "Bash",
			cwd:      outside,
			input:    `{"command":"cd ` + wsRepo + ` && echo $(git --config-env=core.hooksPath=EV commit -m x)"}`,
			wantExit: 2,
		},
		{
			name:     "subshell cd does not escape workspace scope",
			harness:  "claude",
			toolName: "Bash",
			cwd:      wsRepo,
			input:    `{"command":"(cd ` + outside + ` && echo ok) && GIT_CONFIG_PARAMETERS=\"'core.hooksPath=/dev/null'\" git commit -m x"}`,
			wantExit: 2,
		},
		{
			name:     "workspace repo git config mutation via --file and GIT_CONFIG_KEY",
			harness:  "claude",
			toolName: "Bash",
			cwd:      outside,
			input:    `{"command":"git config -f ` + filepath.Join(wsRepo, ".git", "config") + ` unset core.hooksPath"}`,
			wantExit: 2,
		},
		{
			name:     "workspace repo GIT_CONFIG_KEY_0 + --work-tree",
			harness:  "claude",
			toolName: "Bash",
			cwd:      outside,
			input:    `{"command":"GIT_CONFIG_COUNT=1 GIT_CONFIG_KEY_0=core.hooksPath GIT_CONFIG_VALUE_0=/tmp git --work-tree=` + wsRepo + ` commit -m x"}`,
			wantExit: 2,
		},
		{
			name:     "allow push -n dry-run",
			harness:  "claude",
			toolName: "Bash",
			cwd:      wsRepo,
			input:    `{"command":"git push -n origin main"}`,
			wantExit: 0,
		},
		{
			name:     "allow commit message containing --no-verify and -mn",
			harness:  "claude",
			toolName: "Bash",
			cwd:      wsRepo,
			input:    `{"command":"git commit -m '--no-verify' && git commit -mn"}`,
			wantExit: 0,
		},
		{
			name:     "allow read-only git config core.hooksPath in workspace repo",
			harness:  "claude",
			toolName: "Bash",
			cwd:      wsRepo,
			input:    `{"command":"git config --get core.hooksPath && git config core.hooksPath"}`,
			wantExit: 0,
		},
		{
			name:     "allow core.hooksPath in non-workspace code root",
			harness:  "claude",
			toolName: "Bash",
			cwd:      codeRoot,
			input:    `{"command":"git -c core.hooksPath=/tmp/hooks commit -m x"}`,
			wantExit: 0,
		},
		{
			name:     "workspace repo -c hook.enabled=false",
			harness:  "claude",
			toolName: "Bash",
			cwd:      wsRepo,
			input:    `{"command":"git -c hook.agentctl-pre-commit.enabled=false commit -m x"}`,
			wantExit: 2,
		},
		{
			name:     "workspace repo --config-env hook.command",
			harness:  "claude",
			toolName: "Bash",
			cwd:      wsRepo,
			input:    `{"command":"git --config-env=hook.agentctl-pre-commit.command=EV commit -m x"}`,
			wantExit: 2,
		},
		{
			name:     "workspace repo git config --remove-section hook",
			harness:  "claude",
			toolName: "Bash",
			cwd:      wsRepo,
			input:    `{"command":"git config --remove-section hook.agentctl-pre-commit"}`,
			wantExit: 2,
		},
		{
			name:     "workspace repo git config remove-section subcommand",
			harness:  "claude",
			toolName: "Bash",
			cwd:      wsRepo,
			input:    `{"command":"git config remove-section hook.agentctl-pre-commit"}`,
			wantExit: 2,
		},
		{
			name:     "workspace repo git config --rename-section hook",
			harness:  "claude",
			toolName: "Bash",
			cwd:      wsRepo,
			input:    `{"command":"git config --rename-section hook.agentctl-pre-commit hook.off"}`,
			wantExit: 2,
		},
		{
			name:     "workspace repo GIT_CONFIG_PARAMETERS hook.enabled",
			harness:  "claude",
			toolName: "Bash",
			cwd:      wsRepo,
			input:    `{"command":"GIT_CONFIG_PARAMETERS=\"'hook.agentctl-pre-commit.enabled=false'\" git commit -m x"}`,
			wantExit: 2,
		},
		{
			name:     "workspace repo GIT_CONFIG_KEY_0 hook.enabled",
			harness:  "claude",
			toolName: "Bash",
			cwd:      wsRepo,
			input:    `{"command":"GIT_CONFIG_COUNT=1 GIT_CONFIG_KEY_0=hook.agentctl-pre-commit.enabled GIT_CONFIG_VALUE_0=false git commit -m x"}`,
			wantExit: 2,
		},
		{
			name:     "allow read-only git config hook entries in workspace repo",
			harness:  "claude",
			toolName: "Bash",
			cwd:      wsRepo,
			input:    `{"command":"git config --get hook.agentctl-pre-commit.command && git config hook.agentctl-pre-commit.enabled"}`,
			wantExit: 0,
		},
		{
			name:     "allow GIT_CONFIG_PARAMETERS with non-hook value containing hook substring",
			harness:  "claude",
			toolName: "Bash",
			cwd:      wsRepo,
			input:    `{"command":"GIT_CONFIG_PARAMETERS=\"'user.name=webhook.bot'\" git commit -m x"}`,
			wantExit: 0,
		},
		{
			name:     "allow hook config override in non-workspace code root",
			harness:  "claude",
			toolName: "Bash",
			cwd:      codeRoot,
			input:    `{"command":"git -c hook.agentctl-pre-commit.enabled=false commit -m x"}`,
			wantExit: 0,
		},
		{
			name:     "workspace repo git config --rename-section onto hook",
			harness:  "claude",
			toolName: "Bash",
			cwd:      wsRepo,
			input:    `{"command":"git config --rename-section foo.bar hook.agentctl-pre-commit"}`,
			wantExit: 2,
		},
		{
			name:     "workspace repo git config rename-section subcommand onto hook",
			harness:  "claude",
			toolName: "Bash",
			cwd:      wsRepo,
			input:    `{"command":"git config rename-section foo.bar hook.agentctl-pre-commit"}`,
			wantExit: 2,
		},
		{
			name:     "workspace repo git config --remove-section core",
			harness:  "claude",
			toolName: "Bash",
			cwd:      wsRepo,
			input:    `{"command":"git config --remove-section core"}`,
			wantExit: 2,
		},
		{
			name:     "workspace repo git config remove-section core subcommand",
			harness:  "claude",
			toolName: "Bash",
			cwd:      wsRepo,
			input:    `{"command":"git config remove-section core"}`,
			wantExit: 2,
		},
		{
			name:     "workspace repo git config --rename-section core",
			harness:  "claude",
			toolName: "Bash",
			cwd:      wsRepo,
			input:    `{"command":"git config --rename-section core backup"}`,
			wantExit: 2,
		},
		{
			name:     "workspace repo git config set --comment before hook key",
			harness:  "claude",
			toolName: "Bash",
			cwd:      wsRepo,
			input:    `{"command":"git config set --comment x hook.agentctl-pre-commit.enabled false"}`,
			wantExit: 2,
		},
		{
			name:     "workspace repo git config unset --value before hook key",
			harness:  "claude",
			toolName: "Bash",
			cwd:      wsRepo,
			input:    `{"command":"git config unset --value pre-commit hook.agentctl-pre-commit.event"}`,
			wantExit: 2,
		},
		{
			name:     "workspace repo GIT_CONFIG_PARAMETERS with CR separator",
			harness:  "claude",
			toolName: "Bash",
			cwd:      wsRepo,
			input:    `{"command":"GIT_CONFIG_PARAMETERS=\"'user.name=x'\r'hook.agentctl-pre-commit.enabled=false'\" git commit -m x"}`,
			wantExit: 2,
		},
		{
			name:     "allow git config --remove-section non-hook in workspace repo",
			harness:  "claude",
			toolName: "Bash",
			cwd:      wsRepo,
			input:    `{"command":"git config --remove-section branch.old"}`,
			wantExit: 0,
		},
		{
			name:     "allow git config set --comment benign key in workspace repo",
			harness:  "claude",
			toolName: "Bash",
			cwd:      wsRepo,
			input:    `{"command":"git config set --comment x user.name Alice"}`,
			wantExit: 0,
		},
		{
			name:     "allow literal single-quoted command",
			harness:  "claude",
			toolName: "Bash",
			cwd:      outside,
			input:    `{"command":"echo '$(git commit --no-verify)'"}`,
			wantExit: 0,
		},
		{
			name:     "brace refspec merge @{u} no-verify",
			harness:  "claude",
			toolName: "Bash",
			cwd:      outside,
			input:    `{"command":"git merge @{u} --no-verify"}`,
			wantExit: 2,
		},
		{
			name:     "brace refspec rebase HEAD@{1} no-verify",
			harness:  "claude",
			toolName: "Bash",
			cwd:      outside,
			input:    `{"command":"git rebase HEAD@{1} --no-verify"}`,
			wantExit: 2,
		},
		{
			name:     "braced env var commit -m ${MSG} --no-verify",
			harness:  "claude",
			toolName: "Bash",
			cwd:      outside,
			input:    `{"command":"git commit -m ${MSG} --no-verify"}`,
			wantExit: 2,
		},
		{
			name:     "tilde path in cd inside workspace repo",
			harness:  "claude",
			toolName: "Bash",
			cwd:      outside,
			input:    `{"command":"cd ~/.agents/workspaces/demo && git -c core.hooksPath=/tmp commit -m x"}`,
			wantExit: 2,
		},
		{
			name:     "AGENT_HOME var in git -C inside workspace repo",
			harness:  "claude",
			toolName: "Bash",
			cwd:      outside,
			input:    `{"command":"git -C $AGENT_HOME/workspaces/demo -c core.hooksPath=/tmp commit -m x"}`,
			wantExit: 2,
		},
		{
			name:     "tilde path in codex workdir inside workspace repo",
			harness:  "codex",
			toolName: "shell",
			cwd:      outside,
			input:    `{"command":"git -c core.hooksPath=/tmp commit -m x","workdir":"~/.agents/workspaces/demo"}`,
			wantExit: 2,
		},
		{
			name:     "optional-arg short -S followed by --no-verify",
			harness:  "claude",
			toolName: "Bash",
			cwd:      outside,
			input:    `{"command":"git commit -S --no-verify -m x"}`,
			wantExit: 2,
		},
		{
			name:     "optional-arg short -u followed by -n",
			harness:  "claude",
			toolName: "Bash",
			cwd:      outside,
			input:    `{"command":"git commit -u -n -m x"}`,
			wantExit: 2,
		},
		{
			name:     "optional-arg long --gpg-sign followed by --no-verify",
			harness:  "claude",
			toolName: "Bash",
			cwd:      outside,
			input:    `{"command":"git commit --gpg-sign --no-verify -m x"}`,
			wantExit: 2,
		},
		{
			name:     "optional-arg long --untracked-files followed by --no-verify",
			harness:  "claude",
			toolName: "Bash",
			cwd:      outside,
			input:    `{"command":"git commit --untracked-files --no-verify -m x"}`,
			wantExit: 2,
		},
		{
			name:     "allow optional-arg attached -uno",
			harness:  "claude",
			toolName: "Bash",
			cwd:      outside,
			input:    `{"command":"git commit -uno -m x"}`,
			wantExit: 0,
		},
		{
			name:     "fd redirection 2>&1 before --no-verify",
			harness:  "claude",
			toolName: "Bash",
			cwd:      outside,
			input:    `{"command":"git commit 2>&1 --no-verify -m x"}`,
			wantExit: 2,
		},
		{
			name:     "leading redirection 2>/dev/null before git",
			harness:  "claude",
			toolName: "Bash",
			cwd:      outside,
			input:    `{"command":"2>/dev/null git commit --no-verify -m x"}`,
			wantExit: 2,
		},
		{
			name:     "negation keyword before git commit",
			harness:  "claude",
			toolName: "Bash",
			cwd:      outside,
			input:    `{"command":"! git commit --no-verify -m x"}`,
			wantExit: 2,
		},
		{
			name:     "compound keyword then before git commit -n",
			harness:  "claude",
			toolName: "Bash",
			cwd:      outside,
			input:    `{"command":"if true; then git commit -n -m x; fi"}`,
			wantExit: 2,
		},
		{
			name:     "sh -c -- wrapper",
			harness:  "claude",
			toolName: "Bash",
			cwd:      outside,
			input:    `{"command":"sh -c -- \"git commit --no-verify -m x\""}`,
			wantExit: 2,
		},
		{
			name:     "nested command substitution in double quotes before --no-verify",
			harness:  "claude",
			toolName: "Bash",
			cwd:      outside,
			input:    `{"command":"git commit -m \"$(echo \"$(date)\")\" --no-verify"}`,
			wantExit: 2,
		},
		{
			name:     "env -- with assignment before git in workspace repo",
			harness:  "claude",
			toolName: "Bash",
			cwd:      wsRepo,
			input:    `{"command":"env -- GIT_CONFIG_PARAMETERS=\"'core.hooksPath=/tmp'\" git commit -m x"}`,
			wantExit: 2,
		},
		{
			name:     "allow command substitution immediately before && without panic",
			harness:  "claude",
			toolName: "Bash",
			cwd:      outside,
			input:    `{"command":"$(true)&& echo ok && ` + "`" + `true` + "`" + `&"}`,
			wantExit: 0,
		},
		{
			name:     "attached redirection on git executable",
			harness:  "claude",
			toolName: "Bash",
			cwd:      outside,
			input:    `{"command":"git>/dev/null commit --no-verify -m x"}`,
			wantExit: 2,
		},
		{
			name:     "attached redirection on --no-verify",
			harness:  "claude",
			toolName: "Bash",
			cwd:      outside,
			input:    `{"command":"git commit --no-verify>/dev/null -m x"}`,
			wantExit: 2,
		},
		{
			name:     "attached &> redirection on --no-verify",
			harness:  "claude",
			toolName: "Bash",
			cwd:      outside,
			input:    `{"command":"git commit --no-verify&>/dev/null -m x"}`,
			wantExit: 2,
		},
		{
			name:     "attached redirection after quoted subcommand",
			harness:  "claude",
			toolName: "Bash",
			cwd:      outside,
			input:    `{"command":"git \"commit\">>/tmp/log --no-verify -m x"}`,
			wantExit: 2,
		},
		{
			name:     "fd redirection with quoted target before git",
			harness:  "claude",
			toolName: "Bash",
			cwd:      outside,
			input:    `{"command":"2>\"/dev/null\" git commit --no-verify -m x"}`,
			wantExit: 2,
		},
		{
			name:     "allow quoted redirection literal inside commit message",
			harness:  "claude",
			toolName: "Bash",
			cwd:      outside,
			input:    `{"command":"git commit -m \">foo\""}`,
			wantExit: 0,
		},
		{
			name:     "bash long flag --norc before -c",
			harness:  "claude",
			toolName: "Bash",
			cwd:      outside,
			input:    `{"command":"bash --norc -c 'git commit --no-verify -m x'"}`,
			wantExit: 2,
		},
		{
			name:     "sh -c followed by -e option",
			harness:  "claude",
			toolName: "Bash",
			cwd:      outside,
			input:    `{"command":"sh -c -e 'git commit --no-verify -m x'"}`,
			wantExit: 2,
		},
		{
			name:     "sh -c followed by -o errexit option",
			harness:  "claude",
			toolName: "Bash",
			cwd:      outside,
			input:    `{"command":"sh -c -o errexit 'git commit --no-verify -m x'"}`,
			wantExit: 2,
		},
		{
			name:     "redirection into command substitution target",
			harness:  "claude",
			toolName: "Bash",
			cwd:      outside,
			input:    `{"command":"2>$(echo /dev/null) git commit --no-verify -m x"}`,
			wantExit: 2,
		},
		{
			name:     "redirection into quoted command substitution target",
			harness:  "claude",
			toolName: "Bash",
			cwd:      outside,
			input:    `{"command":"git commit >\"$(echo /dev/null)\" --no-verify -m x"}`,
			wantExit: 2,
		},
		{
			name:     "redirection into quoted > char before flag",
			harness:  "claude",
			toolName: "Bash",
			cwd:      outside,
			input:    `{"command":"git commit >\">\" --no-verify -m x"}`,
			wantExit: 2,
		},
		{
			name:     "sh -c with lone - end-of-options",
			harness:  "claude",
			toolName: "Bash",
			cwd:      outside,
			input:    `{"command":"sh -c - 'git commit --no-verify -m x'"}`,
			wantExit: 2,
		},
		{
			name:     "sh -co bundled option before script",
			harness:  "claude",
			toolName: "Bash",
			cwd:      outside,
			input:    `{"command":"sh -co errexit 'git commit --no-verify -m x'"}`,
			wantExit: 2,
		},
		{
			name:     "bash -O shopt option before -c",
			harness:  "claude",
			toolName: "Bash",
			cwd:      outside,
			input:    `{"command":"bash -O extglob -c 'git commit --no-verify -m x'"}`,
			wantExit: 2,
		},
		{
			name:     "heredoc operator <<- strips delimiter token instead of swallowing flag",
			harness:  "claude",
			toolName: "Bash",
			cwd:      outside,
			input:    `{"command":"git commit <<- -m --no-verify"}`,
			wantExit: 2,
		},
		{
			name:     "pipeline separator immediately after command-sub redirection",
			harness:  "claude",
			toolName: "Bash",
			cwd:      outside,
			input:    `{"command":"echo hi >$(echo /dev/null)| git commit --no-verify -m x"}`,
			wantExit: 2,
		},
		{
			name:     "background separator immediately after backtick redirection",
			harness:  "claude",
			toolName: "Bash",
			cwd:      outside,
			input:    `{"command":"echo hi >` + "`echo /dev/null`" + `& git commit --no-verify -m x"}`,
			wantExit: 2,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			payload := `{"cwd":` + mustJSONQuote(t, tc.cwd) + `,"tool_name":` + mustJSONQuote(t, tc.toolName) + `,"tool_input":` + tc.input + `}`
			var out, errBuf bytes.Buffer
			got := hook.DispatchAgent(t.Context(), hook.AgentOptions{
				Harness:          tc.harness,
				Event:            "pre-tool",
				Config:           cfg,
				Stdin:            strings.NewReader(payload),
				Stdout:           &out,
				Stderr:           &errBuf,
				ResolveWorkspace: resolver,
			})
			if got != tc.wantExit {
				t.Errorf("exit = %d, want %d (stderr=%q)", got, tc.wantExit, errBuf.String())
			}
		})
	}
}

func mustJSONQuote(t *testing.T, s string) string {
	t.Helper()
	b, err := json.Marshal(s)
	if err != nil {
		t.Fatalf("json marshal %q: %v", s, err)
	}
	return string(b)
}

func TestAntigravityAgentHooksSessionStartAndPreTool(t *testing.T) {
	tmp := t.TempDir()
	homeDir, err := fsx.CanonicalizePath(tmp)
	if err != nil {
		t.Fatalf("canonicalize tmp: %v", err)
	}
	agentHome := filepath.Join(homeDir, ".agents")
	wsDir := filepath.Join(agentHome, "workspaces", "demo")
	codeRoot := filepath.Join(homeDir, "Projects", "app")
	outside := filepath.Join(homeDir, "outside")
	subDir := filepath.Join(codeRoot, "sub")
	localRules := filepath.Join(agentHome, "local", "demo", "AGENTS.local.md")

	for _, dir := range []string{
		filepath.Join(wsDir, ".git"),
		filepath.Join(wsDir, "skills", "demo-build"),
		filepath.Join(codeRoot, ".git"),
		subDir,
		outside,
		filepath.Dir(localRules),
	} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", dir, err)
		}
	}
	wsAgents := filepath.Join(wsDir, "AGENTS.md")
	if err := os.WriteFile(wsAgents, []byte("# Demo\n"), 0o644); err != nil {
		t.Fatalf("write ws AGENTS.md: %v", err)
	}
	if err := os.WriteFile(filepath.Join(wsDir, "skills", "demo-build", "SKILL.md"), []byte("---\nname: demo-build\ndescription: build\n---\n# Build\n"), 0o644); err != nil {
		t.Fatalf("write skill: %v", err)
	}
	if err := os.WriteFile(localRules, []byte("# Local\n"), 0o644); err != nil {
		t.Fatalf("write local rules: %v", err)
	}

	cfg := config.Config{
		HomeDir:   homeDir,
		AgentHome: agentHome,
		Workspaces: map[config.WorkspaceID]config.WorkspaceConfig{
			"demo": {
				ID:         "demo",
				Path:       wsDir,
				CodeRoots:  []string{codeRoot},
				LocalRules: localRules,
				Grants: config.GrantsConfig{
					PushContext: "ask",
					IssueTarget: "local",
				},
			},
		},
	}

	resolver := func(ctx context.Context, c config.Config, dir string) (hook.ResolvedWorkspace, error) {
		res, err := workspace.Resolve(ctx, c, dir)
		if err != nil {
			switch {
			case errors.Is(err, workspace.ErrNoWorkspaceMatch):
				return hook.ResolvedWorkspace{}, hook.ErrNoWorkspaceMatch
			case errors.Is(err, workspace.ErrAmbiguousMatch):
				return hook.ResolvedWorkspace{}, fmt.Errorf("%w: %v", hook.ErrAmbiguousWorkspace, err)
			default:
				return hook.ResolvedWorkspace{}, err
			}
		}
		return hook.ResolvedWorkspace{
			WorkspaceID:  res.WorkspaceID,
			WorkspaceDir: res.WorkspaceDir,
			MatchKind:    res.MatchKind,
			MatchedRoot:  res.MatchedRoot,
			LocalRules:   res.LocalRules,
			PushContext:  res.Grants.PushContext,
			IssueTarget:  res.Grants.IssueTarget,
		}, nil
	}

	runAgy := func(eventName, stdinStr string) (int, string, string) {
		var out, errBuf bytes.Buffer
		code := hook.DispatchAgent(t.Context(), hook.AgentOptions{
			Harness:          "antigravity",
			Event:            eventName,
			Config:           cfg,
			Stdin:            strings.NewReader(stdinStr),
			Stdout:           &out,
			Stderr:           &errBuf,
			ResolveWorkspace: resolver,
		})
		return code, out.String(), errBuf.String()
	}

	// 1. SessionStart falls back to workspacePaths[0] when cwd is omitted and emits strict injectSteps shape.
	code, stdout, stderr := runAgy("session-start", `{"workspacePaths":[`+mustJSONQuote(t, subDir)+`]}`)
	if code != 0 || len(stdout) == 0 || len(stdout) >= 500 {
		t.Fatalf("antigravity session-start exit=%d len=%d stderr=%s out=%s", code, len(stdout), stderr, stdout)
	}
	var ssOut struct {
		InjectSteps []struct {
			SystemMessage struct {
				SystemMessage string `json:"systemMessage"`
			} `json:"systemMessage"`
		} `json:"injectSteps"`
	}
	if err := json.Unmarshal([]byte(stdout), &ssOut); err != nil {
		t.Fatalf("unmarshal session-start injectSteps: %v\nraw: %s", err, stdout)
	}
	if len(ssOut.InjectSteps) != 1 {
		t.Fatalf("injectSteps len = %d, want 1 (%s)", len(ssOut.InjectSteps), stdout)
	}
	msg := ssOut.InjectSteps[0].SystemMessage.SystemMessage
	if !strings.Contains(msg, "workspace: demo") || !strings.Contains(msg, "loaded_at_cwd: false") || !strings.Contains(msg, "skills_dir:") {
		t.Errorf("unexpected Antigravity SessionStart message:\n%s", msg)
	}

	// Symlink GEMINI.md at codeRoot -> loaded_at_cwd: true from subDir, unless a nested .git blocks walk.
	geminiLink := filepath.Join(codeRoot, "GEMINI.md")
	if err := os.Symlink(wsAgents, geminiLink); err != nil {
		t.Fatalf("symlink GEMINI.md: %v", err)
	}
	code, stdout, stderr = runAgy("session-start", `{"cwd":`+mustJSONQuote(t, subDir)+`}`)
	if code != 0 || json.Unmarshal([]byte(stdout), &ssOut) != nil || len(ssOut.InjectSteps) != 1 {
		t.Fatalf("antigravity session-start (GEMINI.md) exit=%d stderr=%s out=%s", code, stderr, stdout)
	}
	if !strings.Contains(ssOut.InjectSteps[0].SystemMessage.SystemMessage, "loaded_at_cwd: true") {
		t.Errorf("expected loaded_at_cwd: true via GEMINI.md, got:\n%s", ssOut.InjectSteps[0].SystemMessage.SystemMessage)
	}

	// Nested .git stops walk -> loaded_at_cwd: false again; AGENTS.md inside nested subDir sets loaded_at_cwd: true.
	if err := os.MkdirAll(filepath.Join(subDir, ".git"), 0o755); err != nil {
		t.Fatalf("mkdir nested .git: %v", err)
	}
	code, stdout, _ = runAgy("session-start", `{"cwd":`+mustJSONQuote(t, subDir)+`}`)
	if code != 0 || json.Unmarshal([]byte(stdout), &ssOut) != nil || !strings.Contains(ssOut.InjectSteps[0].SystemMessage.SystemMessage, "loaded_at_cwd: false") {
		t.Errorf("expected loaded_at_cwd: false across nested .git, got:\n%s", stdout)
	}
	if err := os.Symlink(wsAgents, filepath.Join(subDir, "AGENTS.md")); err != nil {
		t.Fatalf("symlink nested AGENTS.md: %v", err)
	}
	code, stdout, _ = runAgy("session-start", `{"cwd":`+mustJSONQuote(t, subDir)+`}`)
	if code != 0 || json.Unmarshal([]byte(stdout), &ssOut) != nil || !strings.Contains(ssOut.InjectSteps[0].SystemMessage.SystemMessage, "loaded_at_cwd: true") {
		t.Errorf("expected loaded_at_cwd: true via nested AGENTS.md, got:\n%s", stdout)
	}

	// 2. PreToolUse blocks bypass with exit 0 + stdout JSON {"decision":"deny","reason":...}.
	denyCases := []struct {
		name  string
		input string
	}{
		{
			name:  "run_command commit --no-verify",
			input: `{"cwd":` + mustJSONQuote(t, outside) + `,"toolCall":{"name":"run_command","args":{"CommandLine":"git commit --no-verify -m x"}}}`,
		},
		{
			name:  "run_command core.hooksPath in workspace repo",
			input: `{"workspacePaths":[` + mustJSONQuote(t, wsDir) + `],"toolCall":{"name":"run_command","args":{"CommandLine":"git -c core.hooksPath=/tmp commit -m x"}}}`,
		},
		{
			name:  "run_command args.Cwd overrides outer cwd into workspace repo",
			input: `{"cwd":` + mustJSONQuote(t, outside) + `,"toolCall":{"name":"run_command","args":{"CommandLine":"git -c core.hooksPath=/tmp commit -m x","Cwd":` + mustJSONQuote(t, wsDir) + `}}}`,
		},
		{
			name:  "run_command hook.enabled=false in workspace repo",
			input: `{"cwd":` + mustJSONQuote(t, wsDir) + `,"toolCall":{"name":"run_command","args":{"CommandLine":"git -c hook.agentctl-pre-commit.enabled=false commit -m x"}}}`,
		},
	}
	for _, tc := range denyCases {
		t.Run(tc.name, func(t *testing.T) {
			code, out, errStr := runAgy("pre-tool", tc.input)
			if code != 0 {
				t.Fatalf("antigravity pre-tool deny must exit 0 (not fail open/close mismatch), got %d (stderr=%s)", code, errStr)
			}
			var reply struct {
				Decision string `json:"decision"`
				Reason   string `json:"reason"`
			}
			if err := json.Unmarshal([]byte(out), &reply); err != nil {
				t.Fatalf("unmarshal deny reply: %v\nraw: %q", err, out)
			}
			if reply.Decision != "deny" || !strings.Contains(reply.Reason, "agentctl: blocked git hook bypass:") {
				t.Errorf("unexpected deny reply: %+v", reply)
			}
		})
	}

	// 3. Allowed/ignored calls and malformed args return exit 0 with empty stdout.
	allowCases := []struct {
		name  string
		input string
	}{
		{
			name:  "non-shell read_file tool",
			input: `{"cwd":` + mustJSONQuote(t, wsDir) + `,"toolCall":{"name":"read_file","args":{"CommandLine":"git commit --no-verify"}}}`,
		},
		{
			name:  "benign run_command",
			input: `{"cwd":` + mustJSONQuote(t, wsDir) + `,"toolCall":{"name":"run_command","args":{"CommandLine":"git status"}}}`,
		},
		{
			name:  "core.hooksPath in codeRoot (not workspace repo)",
			input: `{"cwd":` + mustJSONQuote(t, codeRoot) + `,"toolCall":{"name":"run_command","args":{"CommandLine":"git -c core.hooksPath=/tmp commit -m x"}}}`,
		},
		{
			name:  "malformed toolCall args fail open",
			input: `{"cwd":` + mustJSONQuote(t, wsDir) + `,"toolCall":{"name":"run_command","args":"not-an-object"}}`,
		},
	}
	for _, tc := range allowCases {
		t.Run(tc.name, func(t *testing.T) {
			code, out, _ := runAgy("pre-tool", tc.input)
			if code != 0 {
				t.Fatalf("exit = %d, want 0", code)
			}
			if strings.TrimSpace(out) != "" {
				t.Errorf("expected empty stdout on allow/fail-open, got %q", out)
			}
		})
	}
}

func TestDispatchAgentPreToolFailClosedAndSessionStartFailOpen(t *testing.T) {
	t.Parallel()

	cfg := config.Config{
		HomeDir:   t.TempDir(),
		AgentHome: t.TempDir(),
		Hooks: config.HooksConfig{
			PreToolOnFailure: "block",
		},
	}

	// SessionStart must stay fail-open even when PreToolOnFailure == "block".
	for _, harnessName := range []string{"claude", "codex", "antigravity"} {
		var out, errBuf bytes.Buffer
		code := hook.DispatchAgent(t.Context(), hook.AgentOptions{
			Harness: harnessName,
			Event:   "session-start",
			Config:  cfg,
			Stdin:   strings.NewReader("{bad json"),
			Stdout:  &out,
			Stderr:  &errBuf,
		})
		if code != 0 {
			t.Errorf("session-start %s exit = %d, want 0 (always fail-open)", harnessName, code)
		}
		if strings.TrimSpace(out.String()) != "" {
			t.Errorf("session-start %s unexpected stdout %q", harnessName, out.String())
		}
	}

	// Claude and Codex PreToolUse fail closed with exit 2 on malformed/oversized/empty payloads.
	claudeCodexCases := []struct {
		name    string
		harness string
		stdin   string
		wantSub string
	}{
		{name: "claude malformed json", harness: "claude", stdin: "{bad", wantSub: "(json)"},
		{name: "claude empty stdin", harness: "claude", stdin: "   ", wantSub: "(empty stdin)"},
		{name: "claude oversized stdin", harness: "claude", stdin: strings.Repeat("a", (1<<20)+10), wantSub: "1 MiB"},
		{name: "claude bad tool_input", harness: "claude", stdin: `{"tool_name":"Bash","tool_input":"oops"}`, wantSub: "(tool_input)"},
		{name: "codex unsupported command type", harness: "codex", stdin: `{"tool_name":"Bash","tool_input":{"command":123}}`, wantSub: "(command)"},
	}
	for _, tc := range claudeCodexCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var out, errBuf bytes.Buffer
			code := hook.DispatchAgent(t.Context(), hook.AgentOptions{
				Harness: tc.harness,
				Event:   "pre-tool",
				Config:  cfg,
				Stdin:   strings.NewReader(tc.stdin),
				Stdout:  &out,
				Stderr:  &errBuf,
			})
			if code != 2 {
				t.Fatalf("exit = %d, want 2 (stderr=%q)", code, errBuf.String())
			}
			if !strings.Contains(errBuf.String(), tc.wantSub) {
				t.Errorf("stderr = %q, want substring %q", errBuf.String(), tc.wantSub)
			}
		})
	}

	// Antigravity PreToolUse fails closed with exit 0 + JSON decision="deny" on stdout.
	agyCases := []struct {
		name    string
		stdin   string
		wantSub string
	}{
		{name: "malformed json", stdin: "{bad", wantSub: "(json)"},
		{name: "empty stdin", stdin: "", wantSub: "(empty stdin)"},
		{name: "malformed toolCall.args", stdin: `{"toolCall":{"name":"run_command","args":"not-an-object"}}`, wantSub: "(toolCall.args)"},
	}
	for _, tc := range agyCases {
		t.Run("antigravity "+tc.name, func(t *testing.T) {
			t.Parallel()
			var out, errBuf bytes.Buffer
			code := hook.DispatchAgent(t.Context(), hook.AgentOptions{
				Harness: "antigravity",
				Event:   "pre-tool",
				Config:  cfg,
				Stdin:   strings.NewReader(tc.stdin),
				Stdout:  &out,
				Stderr:  &errBuf,
			})
			if code != 0 {
				t.Fatalf("antigravity fail-closed exit = %d, want 0 (stderr=%q)", code, errBuf.String())
			}
			var reply struct {
				Decision string `json:"decision"`
				Reason   string `json:"reason"`
			}
			if err := json.Unmarshal(out.Bytes(), &reply); err != nil {
				t.Fatalf("unmarshal deny reply: %v (raw=%q)", err, out.String())
			}
			if reply.Decision != "deny" || !strings.Contains(reply.Reason, tc.wantSub) {
				t.Errorf("unexpected deny reply: %+v (want %q)", reply, tc.wantSub)
			}
		})
	}
}
