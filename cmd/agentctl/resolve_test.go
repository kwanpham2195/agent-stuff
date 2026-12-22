package main_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kwanpham2195/agent-stuff/internal/fsx"
)

func runCLIWithStdin(t *testing.T, bin, dir, stdinStr string, env []string, args ...string) (int, string, string) {
	t.Helper()
	cmd := exec.Command(bin, args...)
	cmd.Dir = dir
	cmd.Env = env
	cmd.Stdin = strings.NewReader(stdinStr)
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	err := cmd.Run()
	if err == nil {
		return 0, outBuf.String(), errBuf.String()
	}
	if exitErr, ok := err.(*exec.ExitError); ok {
		return exitErr.ExitCode(), outBuf.String(), errBuf.String()
	}
	t.Fatalf("run %v: %v", args, err)
	return 0, "", ""
}

func TestCLISlice3ResolveApplyDoctorAndAgentHooksE2E(t *testing.T) {
	bin := buildCLI(t)
	tmp := t.TempDir()
	homeDir, err := fsx.CanonicalizePath(filepath.Join(tmp, "home"))
	if err != nil {
		t.Fatalf("canonicalize home: %v", err)
	}
	agentHome := filepath.Join(homeDir, ".agents")

	wsA := filepath.Join(agentHome, "workspaces", "alpha")
	wsB := filepath.Join(agentHome, "workspaces", "beta")
	codeRootA := filepath.Join(homeDir, "Projects", "app")
	extraDirA := filepath.Join(homeDir, "Notes")
	nestedB := filepath.Join(extraDirA, "subapp")
	localRulesA := filepath.Join(agentHome, "local", "alpha", "AGENTS.local.md")
	sharedTieDir := filepath.Join(homeDir, "SharedTie")
	outside := filepath.Join(homeDir, "Outside")
	wtA := filepath.Join(homeDir, "wt-alpha")
	remoteCloneA := filepath.Join(homeDir, "fresh-clone-alpha")

	for _, d := range []string{
		wsA, wsB, codeRootA, nestedB, extraDirA, filepath.Dir(localRulesA),
		sharedTieDir, outside, remoteCloneA,
		filepath.Join(homeDir, ".ssh"),
		filepath.Join(homeDir, ".claude"),
		filepath.Join(homeDir, ".codex"),
		filepath.Join(homeDir, ".gemini", "config"),
	} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", d, err)
		}
	}

	// Initialize workspace A, code root A, beta code root, and remote clone Git repos.
	for _, repo := range []string{wsA, codeRootA, nestedB, remoteCloneA} {
		runGit(t, repo, "init", "--initial-branch=main")
		runGit(t, repo, "config", "user.name", "Test")
		runGit(t, repo, "config", "user.email", "test@example.com")
	}
	if err := os.WriteFile(filepath.Join(wsA, "AGENTS.md"), []byte("# Alpha WS\n"), 0o644); err != nil {
		t.Fatalf("write alpha AGENTS.md: %v", err)
	}
	if err := os.WriteFile(localRulesA, []byte("# Local alpha\n"), 0o644); err != nil {
		t.Fatalf("write local rules: %v", err)
	}
	if err := os.WriteFile(filepath.Join(codeRootA, "README.md"), []byte("# app\n"), 0o644); err != nil {
		t.Fatalf("write README: %v", err)
	}
	runGit(t, codeRootA, "add", "README.md")
	runGit(t, codeRootA, "commit", "-m", "init")
	runGit(t, codeRootA, "worktree", "add", wtA, "-b", "wt-branch")

	// Set SSH alias Host -> HostName (including uppercase .GIT suffix) and test remote_only resolution.
	sshCfg := "Host gh-work\n  HostName github.com\n  User git\n"
	if err := os.WriteFile(filepath.Join(homeDir, ".ssh", "config"), []byte(sshCfg), 0o600); err != nil {
		t.Fatalf("write ssh config: %v", err)
	}
	runGit(t, remoteCloneA, "remote", "add", "origin", "git@gh-work:Org/AlphaRepo.GIT")

	if err := os.WriteFile(filepath.Join(wsB, "AGENTS.md"), []byte("# Beta WS\n"), 0o644); err != nil {
		t.Fatalf("write beta AGENTS.md: %v", err)
	}

	// Pre-seed global $AGENT_HOME files + Claude/Codex user JSON settings (K3).
	if err := os.WriteFile(filepath.Join(agentHome, "AGENTS.md"), []byte("# Global\n"), 0o444); err != nil {
		t.Fatalf("write global AGENTS.md: %v", err)
	}
	// Doctor requires an ownership state that matches the installed files.
	state := fmt.Sprintf(`{"version":1,"owned":{"AGENTS.md":{"mode":"0444","sha256":"%s"}}}`, fsx.BytesSHA256([]byte("# Global\n")))
	if err := os.WriteFile(filepath.Join(agentHome, ".agentctl-state.json"), []byte(state), 0o644); err != nil {
		t.Fatalf("write state: %v", err)
	}
	if err := os.WriteFile(filepath.Join(homeDir, ".claude", "settings.json"), []byte(`{"userKey":true,"hooks":{"Stop":[]}}`+"\n"), 0o600); err != nil {
		t.Fatalf("seed claude settings: %v", err)
	}
	if err := os.WriteFile(filepath.Join(homeDir, ".codex", "hooks.json"), []byte(`{"hooks":{"PostToolUse":[]}}`+"\n"), 0o644); err != nil {
		t.Fatalf("seed codex hooks: %v", err)
	}
	if err := os.WriteFile(filepath.Join(homeDir, ".gemini", "config", "hooks.json"), []byte(`{"user-lint":{"Stop":[]}}`+"\n"), 0o644); err != nil {
		t.Fatalf("seed antigravity hooks: %v", err)
	}

	configTOML := "version = 1\n[hooks]\ngit_hooks = true\nagent_hooks = [\"claude\", \"codex\", \"antigravity\"]\n"
	if err := os.WriteFile(filepath.Join(agentHome, "config.toml"), []byte(configTOML), 0o644); err != nil {
		t.Fatalf("write config.toml: %v", err)
	}
	wsTOML := `[workspaces.alpha]
path = ` + `"` + wsA + `"` + `
repo_ids = ["github.com/org/alpharepo"]
code_roots = [` + `"` + codeRootA + `"` + `]
extra_dirs = [` + `"` + extraDirA + `"` + `, ` + `"` + sharedTieDir + `"` + `]
local_rules = ` + `"` + localRulesA + `"` + `

[workspaces.alpha.grants]
push_context = "ask"
issue_target = "github"

[workspaces.beta]
path = ` + `"` + wsB + `"` + `
code_roots = [` + `"` + nestedB + `"` + `]
extra_dirs = [` + `"` + sharedTieDir + `"` + `]
`
	if err := os.WriteFile(filepath.Join(agentHome, "workspaces.toml"), []byte(wsTOML), 0o600); err != nil {
		t.Fatalf("write workspaces.toml: %v", err)
	}

	env := []string{"HOME=" + homeDir, "AGENT_HOME=" + agentHome, "PATH=" + os.Getenv("PATH")}

	// Apply reconciles global harnesses, JSON hooks (preserving user keys + .agentctl.bak), and code roots.
	code, _, stderr := runCLI(t, bin, env, "apply")
	if code != 0 {
		t.Fatalf("apply exit=%d stderr=%s", code, stderr)
	}
	code, out, stderr := runCLI(t, bin, env, "doctor", "--json")
	if code != 0 {
		t.Fatalf("doctor exit=%d out=%s stderr=%s", code, out, stderr)
	}

	// Merged JSON hook files embed the compiled agentctl fallback path (F3 / Finding 1).
	for _, hp := range []string{
		filepath.Join(homeDir, ".claude", "settings.json"),
		filepath.Join(homeDir, ".codex", "hooks.json"),
		filepath.Join(homeDir, ".gemini", "config", "hooks.json"),
	} {
		data, readErr := os.ReadFile(hp)
		if readErr != nil {
			t.Fatalf("read merged hook config %s: %v", hp, readErr)
		}
		if !strings.Contains(string(data), bin) {
			t.Errorf("merged hook config %s missing fallback exec path %s:\n%s", hp, bin, string(data))
		}
	}

	// Verify resolve cases (exact match_kind, longest-prefix, worktree, SSH remote_only, tie exit 2, miss exit 1).
	resolveChecks := []struct {
		dir      string
		wantExit int
		wantWS   string
		wantKind string
	}{
		{dir: wsA, wantExit: 0, wantWS: "alpha", wantKind: "workspace_dir"},
		{dir: codeRootA, wantExit: 0, wantWS: "alpha", wantKind: "code_root"},
		{dir: nestedB, wantExit: 0, wantWS: "beta", wantKind: "code_root"},
		{dir: extraDirA, wantExit: 0, wantWS: "alpha", wantKind: "extra_dir"},
		{dir: filepath.Dir(localRulesA), wantExit: 0, wantWS: "alpha", wantKind: "local_rules"},
		{dir: wtA, wantExit: 0, wantWS: "alpha", wantKind: "worktree"},
		{dir: remoteCloneA, wantExit: 0, wantWS: "alpha", wantKind: "remote_only"},
		{dir: sharedTieDir, wantExit: 2},
		{dir: outside, wantExit: 1},
	}
	for _, rc := range resolveChecks {
		code, out, stderr = runCLI(t, bin, env, "resolve", "--json", rc.dir)
		if code != rc.wantExit {
			t.Fatalf("resolve %s exit=%d want=%d (out=%q stderr=%q)", rc.dir, code, rc.wantExit, out, stderr)
		}
		if rc.wantExit == 0 {
			var res struct {
				WorkspaceID string `json:"workspace_id"`
				MatchKind   string `json:"match_kind"`
			}
			if err := json.Unmarshal([]byte(out), &res); err != nil {
				t.Fatalf("unmarshal resolve %s: %v", rc.dir, err)
			}
			if res.WorkspaceID != rc.wantWS || res.MatchKind != rc.wantKind {
				t.Errorf("resolve %s = (%q, %q), want (%q, %q)", rc.dir, res.WorkspaceID, res.MatchKind, rc.wantWS, rc.wantKind)
			}
		}
	}

	// E2E hook agent claude session-start and codex pre-tool via the compiled binary.
	code, out, stderr = runCLIWithStdin(t, bin, codeRootA, `{"cwd":"`+codeRootA+`","source":"startup"}`, env, "hook", "agent", "claude", "session-start")
	if code != 0 || len(out) == 0 || len(out) >= 500 {
		t.Fatalf("hook claude session-start exit=%d len=%d out=%q stderr=%q", code, len(out), out, stderr)
	}
	if !strings.Contains(out, "loaded_at_cwd: true") {
		t.Errorf("expected loaded_at_cwd: true in capsule: %s", out)
	}

	code, _, _ = runCLIWithStdin(t, bin, wsA, `{"cwd":"`+wsA+`","tool_name":"Bash","tool_input":{"command":"git -c core.hooksPath=/tmp commit -m x"}}`, env, "hook", "agent", "codex", "pre-tool")
	if code != 2 {
		t.Errorf("hook codex pre-tool core.hooksPath exit=%d, want 2", code)
	}

	code, _, _ = runCLIWithStdin(t, bin, codeRootA, `{"cwd":"`+codeRootA+`","tool_name":"Bash","tool_input":{"command":"git status"}}`, env, "hook", "agent", "codex", "pre-tool")
	if code != 0 {
		t.Errorf("hook codex pre-tool git status exit=%d, want 0", code)
	}

	code, out, stderr = runCLIWithStdin(t, bin, codeRootA, `{"workspacePaths":["`+codeRootA+`"]}`, env, "hook", "agent", "antigravity", "session-start")
	if code != 0 || !strings.Contains(out, `"injectSteps"`) || !strings.Contains(out, "loaded_at_cwd: true") {
		t.Errorf("hook antigravity session-start exit=%d out=%q stderr=%q", code, out, stderr)
	}
	code, out, stderr = runCLIWithStdin(t, bin, wsA, `{"cwd":"`+wsA+`","toolCall":{"name":"run_command","args":{"CommandLine":"git commit --no-verify -m x"}}}`, env, "hook", "agent", "antigravity", "pre-tool")
	if code != 0 || !strings.Contains(out, `"decision":"deny"`) {
		t.Errorf("hook antigravity pre-tool exit=%d out=%q stderr=%q", code, out, stderr)
	}

	// Verify monorepo subdir worktree resolves cleanly without ambiguous sibling collision.
	wtSub := filepath.Join(wtA, "pkg-beta")
	if err := os.MkdirAll(wtSub, 0o755); err != nil {
		t.Fatalf("mkdir wtSub: %v", err)
	}
	monoBetaRoot := filepath.Join(codeRootA, "pkg-beta")
	if err := os.MkdirAll(monoBetaRoot, 0o755); err != nil {
		t.Fatalf("mkdir monoBetaRoot: %v", err)
	}
	wsTOMLMono := wsTOML + "\n[workspaces.beta2]\npath = \"" + filepath.Join(agentHome, "workspaces", "beta2") + "\"\ncode_roots = [\"" + monoBetaRoot + "\"]\n"
	if err := os.WriteFile(filepath.Join(agentHome, "workspaces.toml"), []byte(wsTOMLMono), 0o600); err != nil {
		t.Fatalf("update workspaces.toml for mono worktree: %v", err)
	}
	code, out, stderr = runCLI(t, bin, env, "resolve", "--json", wtSub)
	if code != 0 {
		t.Fatalf("resolve monorepo worktree subdir exit=%d out=%q stderr=%q", code, out, stderr)
	}
	var monoRes struct {
		WorkspaceID string `json:"workspace_id"`
		MatchKind   string `json:"match_kind"`
	}
	if err := json.Unmarshal([]byte(out), &monoRes); err != nil {
		t.Fatalf("unmarshal monoRes: %v", err)
	}
	if monoRes.WorkspaceID != "beta2" || monoRes.MatchKind != "worktree" {
		t.Errorf("resolve monorepo worktree subdir = (%q, %q), want (beta2, worktree)", monoRes.WorkspaceID, monoRes.MatchKind)
	}
}
