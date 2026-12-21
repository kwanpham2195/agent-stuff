package main_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kwanpham2195/agent-stuff/internal/fsx"
	"github.com/kwanpham2195/agent-stuff/internal/gitx"
)

func buildCLI(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "agentctl")
	cmd := exec.CommandContext(t.Context(), "go", "build", "-o", bin, ".")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build ./cmd/agentctl: %v\n%s", err, out)
	}
	return bin
}

func runCLI(t *testing.T, bin string, env []string, args ...string) (int, string, string) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), bin, args...)
	cmd.Env = env
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	code := 0
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			code = ee.ExitCode()
		} else {
			t.Fatalf("exec agentctl %v: %v", args, err)
		}
	}
	return code, stdout.String(), stderr.String()
}

func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	return runGitEnv(t, dir, nil, args...)
}

func runGitEnv(t *testing.T, dir string, env []string, args ...string) string {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", append([]string{"-C", dir}, args...)...)
	if env != nil {
		cmd.Env = env
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func testCLIEnv(bin, homeDir, agentHome string) []string {
	raw := os.Environ()
	env := make([]string, 0, len(raw)+3)
	for _, entry := range raw {
		if strings.HasPrefix(entry, "PATH=") || strings.HasPrefix(entry, "HOME=") || strings.HasPrefix(entry, "AGENT_HOME=") {
			continue
		}
		env = append(env, entry)
	}
	return append(env,
		"PATH="+filepath.Dir(bin)+string(os.PathListSeparator)+os.Getenv("PATH"),
		"HOME="+homeDir,
		"AGENT_HOME="+agentHome,
	)
}

func seedFakeAgentStuff(t *testing.T, dir string) {
	t.Helper()
	for _, rel := range []string{
		"AGENTS.md",
		"model-policy.yaml",
		"context/templates/workspace.md",
		"scripts/find-sessions.py",
		"skills/commit/SKILL.md",
	} {
		full := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", full, err)
		}
		mode := os.FileMode(0o644)
		if rel == "scripts/find-sessions.py" {
			mode = 0o755
		}
		if err := os.WriteFile(full, []byte("seed "+rel+"\n"), mode); err != nil {
			t.Fatalf("write %s: %v", full, err)
		}
	}
	runGit(t, filepath.Dir(dir), "init", dir)
	runGit(t, dir, "checkout", "-b", "main")
	runGit(t, dir, "config", "user.name", "Test")
	runGit(t, dir, "config", "user.email", "test@example.com")
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-m", "initial")
}

func TestCLIEndToEndLifecycleExitCodesAndJSON(t *testing.T) {
	t.Parallel()

	bin := buildCLI(t)
	tmp := t.TempDir()
	homeDir := filepath.Join(tmp, "userhome")
	agentHome := filepath.Join(homeDir, ".agents")
	cacheDir := filepath.Join(tmp, "cache")
	upstream := filepath.Join(tmp, "upstream")
	seedFakeAgentStuff(t, upstream)

	if err := os.MkdirAll(filepath.Join(homeDir, ".gemini", "config"), 0o755); err != nil {
		t.Fatalf("mkdir .gemini/config: %v", err)
	}

	env := testCLIEnv(bin, homeDir, agentHome)

	// Invalid config.toml returns exit 2.
	if err := os.MkdirAll(agentHome, 0o755); err != nil {
		t.Fatalf("mkdir agentHome: %v", err)
	}
	badConfigPath := filepath.Join(agentHome, "config.toml")
	if err := os.WriteFile(badConfigPath, []byte("version = 1\ntypo = 1\n"), 0o644); err != nil {
		t.Fatalf("write bad config: %v", err)
	}
	code, _, stderr := runCLI(t, bin, env, "diff")
	if code != 2 {
		t.Fatalf("diff invalid config exit = %d, want 2 (stderr=%s)", code, stderr)
	}
	if err := os.Remove(badConfigPath); err != nil {
		t.Fatalf("rm bad config: %v", err)
	}

	// Write config.toml pointing at local fake upstream.
	cfgTOML := "version = 1\n\n[home]\nsource_repo = \"" + upstream + "\"\npinned_ref = \"main\"\n"
	if err := os.WriteFile(badConfigPath, []byte(cfgTOML), 0o644); err != nil {
		t.Fatalf("write config.toml: %v", err)
	}

	// Run setup.
	code, stdout, stderr := runCLI(t, bin, env, "setup", "--cache-dir", cacheDir)
	if code != 0 {
		t.Fatalf("setup exit = %d, want 0\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}

	// Doctor healthy -> exit 0; diff clean -> exit 0.
	code, stdout, stderr = runCLI(t, bin, env, "doctor", "--json")
	if code != 0 {
		t.Fatalf("doctor --json exit = %d, want 0\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}
	var docParsed map[string]any
	if err := json.Unmarshal([]byte(stdout), &docParsed); err != nil {
		t.Fatalf("doctor --json invalid JSON: %v\n%s", err, stdout)
	}

	// Initialize workspace and link a repo with tracked CLAUDE.md.
	code, stdout, stderr = runCLI(t, bin, env, "workspace", "init", "demo")
	if code != 0 {
		t.Fatalf("workspace init exit = %d, want 0\n%s\n%s", code, stdout, stderr)
	}

	const (
		demoRunV1 = "---\nname: demo-run\ndescription: Run demo.\n---\nrun v1\n"
		demoRunV2 = "---\nname: demo-run\ndescription: Run demo.\n---\nrun v2\n"
	)
	wsSkill := filepath.Join(agentHome, "workspaces", "demo", "skills", "demo-run")
	if err := os.MkdirAll(wsSkill, 0o755); err != nil {
		t.Fatalf("mkdir wsSkill: %v", err)
	}
	if err := os.WriteFile(filepath.Join(wsSkill, "SKILL.md"), []byte(demoRunV1), 0o644); err != nil {
		t.Fatalf("write wsSkill: %v", err)
	}
	runGit(t, filepath.Join(agentHome, "workspaces", "demo"), "config", "user.name", "Test")
	runGit(t, filepath.Join(agentHome, "workspaces", "demo"), "config", "user.email", "test@example.com")
	runGit(t, filepath.Join(agentHome, "workspaces", "demo"), "add", ".")
	runGitEnv(t, filepath.Join(agentHome, "workspaces", "demo"), env, "commit", "-m", "ws skill")

	appRepo := filepath.Join(homeDir, "Projects", "app")
	if err := os.MkdirAll(appRepo, 0o755); err != nil {
		t.Fatalf("mkdir appRepo: %v", err)
	}
	runGit(t, filepath.Dir(appRepo), "init", appRepo)
	runGit(t, appRepo, "config", "user.name", "Test")
	runGit(t, appRepo, "config", "user.email", "test@example.com")
	if err := os.WriteFile(filepath.Join(appRepo, "CLAUDE.md"), []byte("tracked\n"), 0o644); err != nil {
		t.Fatalf("write tracked CLAUDE.md: %v", err)
	}
	runGit(t, appRepo, "add", "CLAUDE.md")
	runGit(t, appRepo, "commit", "-m", "initial")

	code, stdout, stderr = runCLI(t, bin, env, "workspace", "link", "demo", appRepo)
	if code != 0 {
		t.Fatalf("workspace link exit = %d, want 0\n%s\n%s", code, stdout, stderr)
	}
	if !strings.Contains(stdout, "SkipTracked") {
		t.Errorf("workspace link output missing SkipTracked:\n%s", stdout)
	}

	// diff --json -> exit 0 even with SkipTracked.
	code, stdout, stderr = runCLI(t, bin, env, "diff", "--json")
	if code != 0 {
		t.Fatalf("diff --json with SkipTracked exit = %d, want 0\n%s\n%s", code, stdout, stderr)
	}

	// Update workspace skill and trigger post-merge -> refreshes code-root copy under restricted PATH!
	if err := os.WriteFile(filepath.Join(wsSkill, "SKILL.md"), []byte(demoRunV2), 0o644); err != nil {
		t.Fatalf("update wsSkill: %v", err)
	}
	maj, minVal, err := gitx.GitVersion(t.Context())
	if err != nil {
		t.Fatalf("GitVersion: %v", err)
	}
	supportsConfigHooks := gitx.SupportsConfigHooks(maj, minVal)
	restrictedEnv := []string{"PATH=/usr/bin:/bin", "HOME=" + homeDir, "AGENT_HOME=" + agentHome}
	if supportsConfigHooks {
		hookCmd := exec.CommandContext(t.Context(), "git", "-C", filepath.Join(agentHome, "workspaces", "demo"), "hook", "run", "post-merge", "--", "0")
		hookCmd.Env = restrictedEnv
		if out, err := hookCmd.CombinedOutput(); err != nil {
			t.Fatalf("git hook run post-merge failed: %v\n%s", err, out)
		}
	} else {
		shimCmd := exec.CommandContext(t.Context(), filepath.Join(agentHome, "hooks", "post-merge"), "0")
		shimCmd.Dir = filepath.Join(agentHome, "workspaces", "demo")
		shimCmd.Env = restrictedEnv
		if out, err := shimCmd.CombinedOutput(); err != nil {
			t.Fatalf("post-merge shim failed: %v\n%s", err, out)
		}
	}
	copiedSkill, err := os.ReadFile(filepath.Join(appRepo, ".agents", "skills", "demo-run", "SKILL.md"))
	if err != nil || string(copiedSkill) != demoRunV2 {
		t.Fatalf("post-merge did not refresh managed skill copy: %q err=%v", copiedSkill, err)
	}
	if supportsConfigHooks {
		wtDir := filepath.Join(homeDir, "Projects", "app-wt")
		wtCmd := exec.CommandContext(t.Context(), "git", "-C", appRepo, "worktree", "add", wtDir, "-b", "wt-auto")
		wtCmd.Env = restrictedEnv
		if out, err := wtCmd.CombinedOutput(); err != nil {
			t.Fatalf("git worktree add failed: %v\n%s", err, out)
		}
		if _, err := os.Lstat(filepath.Join(wtDir, "AGENTS.md")); err != nil {
			t.Fatalf("worktree post-checkout missing AGENTS.md projection: %v", err)
		}
		wtSkill, err := os.ReadFile(filepath.Join(wtDir, ".agents", "skills", "demo-run", "SKILL.md"))
		if err != nil || string(wtSkill) != demoRunV2 {
			t.Fatalf("worktree post-checkout missing refreshed skill copy: %q err=%v", wtSkill, err)
		}
	}

	// Update upstream and run agentctl update -> updates synced AGENTS.md and restores 0444.
	if err := os.WriteFile(filepath.Join(upstream, "AGENTS.md"), []byte("v2 global\n"), 0o644); err != nil {
		t.Fatalf("update upstream AGENTS.md: %v", err)
	}
	runGit(t, upstream, "add", "AGENTS.md")
	runGit(t, upstream, "commit", "-m", "v2")
	code, stdout, stderr = runCLI(t, bin, env, "update", "--cache-dir", cacheDir)
	if code != 0 {
		t.Fatalf("update exit = %d, want 0\n%s\n%s", code, stdout, stderr)
	}

	// Relative CLI path (".") resolves against current working directory on workspace link/unlink.
	relRepo := filepath.Join(homeDir, "Projects", "relapp")
	if err := os.MkdirAll(relRepo, 0o755); err != nil {
		t.Fatalf("mkdir relRepo: %v", err)
	}
	linkCmd := exec.CommandContext(t.Context(), bin, "workspace", "link", "demo", ".")
	linkCmd.Dir = relRepo
	linkCmd.Env = env
	if out, err := linkCmd.CombinedOutput(); err != nil {
		t.Fatalf("workspace link relative '.' failed: %v\n%s", err, out)
	}
	if _, err := os.Lstat(filepath.Join(relRepo, "AGENTS.md")); err != nil {
		t.Fatalf("expected AGENTS.md link in relRepo: %v", err)
	}
	unlinkCmd := exec.CommandContext(t.Context(), bin, "workspace", "unlink", "demo", ".")
	unlinkCmd.Dir = relRepo
	unlinkCmd.Env = env
	if out, err := unlinkCmd.CombinedOutput(); err != nil {
		t.Fatalf("workspace unlink relative '.' failed: %v\n%s", err, out)
	}

	// Running resolve outside any registered workspace exits 1 cleanly.
	code, _, _ = runCLI(t, bin, env, "resolve")
	if code != 1 {
		t.Errorf("resolve exit = %d, want 1", code)
	}
}

func runCLIInDir(t *testing.T, bin, dir string, env []string, args ...string) (int, string, string) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), bin, args...)
	cmd.Dir = dir
	cmd.Env = env
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	code := 0
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			code = ee.ExitCode()
		} else {
			t.Fatalf("exec agentctl %v: %v", args, err)
		}
	}
	return code, stdout.String(), stderr.String()
}

func TestCLICheckModesSkillsAndGitHooksEndToEnd(t *testing.T) {
	t.Parallel()

	bin := buildCLI(t)
	tmp := t.TempDir()
	homeDir := filepath.Join(tmp, "userhome")
	agentHome := filepath.Join(homeDir, ".agents")
	remote := filepath.Join(tmp, "ws-remote.git")
	runGit(t, tmp, "init", "--bare", "--initial-branch=main", remote)

	env := testCLIEnv(bin, homeDir, agentHome)

	// Invalid check flags return exit 2.
	for _, badArgs := range [][]string{
		{"check"},
		{"check", "--staged", "--push"},
		{"check", "--all", "file.md"},
		{"check", "--skills", filepath.Join(tmp, "missing-skills-dir")},
	} {
		code, _, _ := runCLI(t, bin, env, badArgs...)
		if code != 2 {
			t.Errorf("%v exit = %d, want 2", badArgs, code)
		}
	}

	// Non-Git directory --skills lint works (clean=0, broken=1) with --json.
	plainSkills := filepath.Join(tmp, "plain-skills")
	if err := os.MkdirAll(filepath.Join(plainSkills, "clean-skill"), 0o755); err != nil {
		t.Fatalf("mkdir plainSkills: %v", err)
	}
	if err := os.WriteFile(
		filepath.Join(plainSkills, "clean-skill", "SKILL.md"),
		[]byte("---\nname: clean-skill\ndescription: Clean plain skill.\n---\n"),
		0o644,
	); err != nil {
		t.Fatalf("write clean SKILL.md: %v", err)
	}
	code, stdout, stderr := runCLI(t, bin, env, "check", "--skills", "--json", plainSkills)
	if code != 0 {
		t.Fatalf("check --skills clean exit = %d, want 0\n%s\n%s", code, stdout, stderr)
	}
	var parsed map[string]any
	if err := json.Unmarshal([]byte(stdout), &parsed); err != nil {
		t.Fatalf("invalid check JSON: %v\n%s", err, stdout)
	}
	if passed, _ := parsed["passed"].(bool); !passed {
		t.Fatalf("expected passed=true in JSON report: %s", stdout)
	}

	if err := os.WriteFile(filepath.Join(plainSkills, "clean-skill", "SKILL.md"), []byte("---\nname: wrong\ndescription: Mismatch.\n---\n"), 0o644); err != nil {
		t.Fatalf("break clean SKILL.md: %v", err)
	}
	code, stdout, _ = runCLI(t, bin, env, "check", "--skills", plainSkills)
	if code != 1 || !strings.Contains(stdout, "skills/name-mismatch") {
		t.Fatalf("check --skills invalid = (%d, %q), want (1, skills/name-mismatch)", code, stdout)
	}

	// Initialize a workspace with real hooks, configure user/remote, and commit clean baseline.
	code, stdout, stderr = runCLI(t, bin, env, "workspace", "init", "demo", "--remote", remote)
	if code != 0 {
		t.Fatalf("workspace init failed: %d\n%s\n%s", code, stdout, stderr)
	}
	wsDir := filepath.Join(agentHome, "workspaces", "demo")
	runGit(t, wsDir, "config", "user.name", "Test")
	runGit(t, wsDir, "config", "user.email", "test@example.com")
	runGit(t, wsDir, "branch", "-M", "main")
	runGit(t, wsDir, "add", ".")
	runGitEnv(t, wsDir, env, "commit", "-m", "initial clean workspace")
	runGitEnv(t, wsDir, env, "push", "-u", "origin", "main")

	maj, minVal, err := gitx.GitVersion(t.Context())
	if err != nil {
		t.Fatalf("GitVersion: %v", err)
	}
	supportsConfigHooks := gitx.SupportsConfigHooks(maj, minVal)

	// Install a repo-local pre-push hook to verify single execution, stdin forwarding, and exit code preservation (K2).
	localPrePush := filepath.Join(wsDir, ".git", "hooks", "pre-push")
	pushMarker := filepath.Join(tmp, "repo-prepush-stdin")
	if err := os.WriteFile(
		localPrePush,
		[]byte("#!/bin/sh\nin=$(cat)\nprintf '%s\\n' \"$in\" >> '"+pushMarker+"'\nexit 0\n"),
		0o755,
	); err != nil {
		t.Fatalf("write local pre-push: %v", err)
	}

	// Staged check via real `git commit`: unprefixed workspace skill blocks commit BEFORE repo changes land.
	badSkillDir := filepath.Join(wsDir, "skills", "noprefix")
	if err := os.MkdirAll(badSkillDir, 0o755); err != nil {
		t.Fatalf("mkdir badSkillDir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(badSkillDir, "SKILL.md"), []byte("---\nname: noprefix\ndescription: Bad prefix.\n---\n"), 0o644); err != nil {
		t.Fatalf("write bad SKILL.md: %v", err)
	}
	runGit(t, wsDir, "add", "skills/noprefix/SKILL.md")

	badCommitCmd := exec.CommandContext(t.Context(), "git", "-C", wsDir, "commit", "-m", "try bad skill")
	badCommitCmd.Env = env
	if out, err := badCommitCmd.CombinedOutput(); err == nil {
		t.Fatalf("expected git commit with unprefixed skill to fail pre-commit hook:\n%s", out)
	} else if !strings.Contains(string(out), "skill-prefix") {
		t.Fatalf("git commit failure missing skill-prefix output:\n%s", out)
	}
	_ = os.RemoveAll(badSkillDir)
	runGit(t, wsDir, "reset")

	// Clean commit with check --all / check <path> passing (exit 0).
	if err := os.MkdirAll(filepath.Join(wsDir, "knowledge"), 0o755); err != nil {
		t.Fatalf("mkdir knowledge: %v", err)
	}
	if err := os.WriteFile(filepath.Join(wsDir, "knowledge", "note.md"), []byte("# Clean note\n"), 0o644); err != nil {
		t.Fatalf("write clean note: %v", err)
	}
	runGit(t, wsDir, "add", "knowledge/note.md")
	commitCmd := exec.CommandContext(t.Context(), "git", "-C", wsDir, "commit", "-m", "clean note")
	commitCmd.Env = env
	if out, err := commitCmd.CombinedOutput(); err != nil {
		t.Fatalf("clean git commit failed: %v\n%s", err, out)
	}

	code, stdout, stderr = runCLIInDir(t, bin, wsDir, env, "check", "--all")
	if code != 0 {
		t.Fatalf("check --all clean exit = %d, want 0\n%s\n%s", code, stdout, stderr)
	}
	code, stdout, stderr = runCLIInDir(t, bin, wsDir, env, "check", "knowledge/note.md")
	if code != 0 {
		t.Fatalf("check <path> clean exit = %d, want 0\n%s\n%s", code, stdout, stderr)
	}

	// Clean push succeeds and forwards stdin to repo-local pre-push (K2).
	pushCmd := exec.CommandContext(t.Context(), "git", "-C", wsDir, "push", "origin", "main")
	pushCmd.Env = env
	if out, err := pushCmd.CombinedOutput(); err != nil {
		t.Fatalf("clean git push failed: %v\n%s", err, out)
	}
	forwarded, err := os.ReadFile(pushMarker)
	forwardedLines := strings.Split(strings.TrimSpace(string(forwarded)), "\n")
	if err != nil || len(forwardedLines) != 1 || !strings.Contains(forwardedLines[0], "refs/heads/main") {
		t.Fatalf("repo-local pre-push expected 1 invocation with forwarded stdin: %q err=%v", forwarded, err)
	}

	// Outgoing commit with private home path or secret in commit message blocks real `git push`.
	ghTok := "ghp_" + "AbCdEfGhIjKlMnOpQrStUvWxYz1234567890"
	if err := os.WriteFile(filepath.Join(wsDir, "knowledge", "note.md"), []byte("clean update\n"), 0o644); err != nil {
		t.Fatalf("update note: %v", err)
	}
	runGit(t, wsDir, "add", "knowledge/note.md")
	commitLeakMsg := exec.CommandContext(t.Context(), "git", "-C", wsDir, "commit", "-m", "leak "+ghTok+" ~/private")
	commitLeakMsg.Env = env
	if out, err := commitLeakMsg.CombinedOutput(); err != nil {
		t.Fatalf("commit with leaked message failed: %v\n%s", err, out)
	}

	beforeBlockedSHA := runGit(t, remote, "rev-parse", "refs/heads/main")
	_ = os.Remove(pushMarker)
	badPushCmd := exec.CommandContext(t.Context(), "git", "-C", wsDir, "push", "origin", "main")
	badPushCmd.Env = env
	if out, err := badPushCmd.CombinedOutput(); err == nil {
		t.Fatalf("expected git push with secret/home-path in commit message to be blocked:\n%s", out)
	} else {
		outStr := string(out)
		if !strings.Contains(outStr, "github-token") || !strings.Contains(outStr, "home-path") || strings.Contains(outStr, ghTok) {
			t.Fatalf("unexpected pre-push failure output (must redact token and report both rules):\n%s", outStr)
		}
	}
	if afterBlockedSHA := runGit(t, remote, "rev-parse", "refs/heads/main"); afterBlockedSHA != beforeBlockedSHA {
		t.Fatalf("remote ref advanced despite failed pre-push: before=%s after=%s", beforeBlockedSHA, afterBlockedSHA)
	}
	if !supportsConfigHooks {
		if _, err := os.Stat(pushMarker); err == nil {
			t.Fatal("repo-local pre-push ran even though agentctl check --push failed")
		}
	}
}

func TestAgentHookPreToolBlockSurvivesConfigLoadError(t *testing.T) {
	bin := buildCLI(t)
	homeDir := t.TempDir()
	agentHome := filepath.Join(homeDir, ".agents")
	if err := os.MkdirAll(agentHome, 0o755); err != nil {
		t.Fatalf("mkdir agentHome: %v", err)
	}

	// Valid pre_tool_on_failure = "block", plus an unknown key that makes config.Load fail.
	badCfg := "version = 1\nunknown_key = true\n\n[hooks]\npre_tool_on_failure = \"block\"\n"
	if err := os.WriteFile(filepath.Join(agentHome, "config.toml"), []byte(badCfg), 0o644); err != nil {
		t.Fatalf("write config.toml: %v", err)
	}

	env := testCLIEnv(bin, homeDir, agentHome)
	payload := `{"cwd":".","tool_name":"Bash","tool_input":{"command":"git status"}}`

	// Claude PreToolUse must fail closed (exit 2) on config load error when block is configured.
	cmd := exec.CommandContext(t.Context(), bin, "hook", "agent", "claude", "pre-tool")
	cmd.Env = env
	cmd.Stdin = strings.NewReader(payload)
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("expected non-zero exit for claude pre-tool on config error with block, got 0 (%s)", out)
	}
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) || exitErr.ExitCode() != 2 {
		t.Fatalf("claude pre-tool exit = %v, want exit 2 (%s)", err, out)
	}
	if !strings.Contains(string(out), "(config)") {
		t.Errorf("claude pre-tool output missing (config): %s", out)
	}

	// Antigravity PreToolUse must fail closed via exit 0 + JSON decision="deny".
	agyCmd := exec.CommandContext(t.Context(), bin, "hook", "agent", "antigravity", "pre-tool")
	agyCmd.Env = env
	agyCmd.Stdin = strings.NewReader(`{"toolCall":{"name":"run_command","args":{"CommandLine":"git status"}}}`)
	agyOut, err := agyCmd.Output()
	if err != nil {
		t.Fatalf("antigravity pre-tool exit error: %v", err)
	}
	var reply struct {
		Decision string `json:"decision"`
		Reason   string `json:"reason"`
	}
	if err := json.Unmarshal(agyOut, &reply); err != nil {
		t.Fatalf("unmarshal antigravity deny: %v (%q)", err, agyOut)
	}
	if reply.Decision != "deny" || !strings.Contains(reply.Reason, "(config)") {
		t.Errorf("unexpected antigravity deny reply: %+v", reply)
	}

	// SessionStart must still fail open even with pre_tool_on_failure = "block", and warn
	// that the review check is off.
	ssCmd := exec.CommandContext(t.Context(), bin, "hook", "agent", "claude", "session-start")
	ssCmd.Env = env
	ssCmd.Stdin = strings.NewReader(`{"cwd":"."}`)
	ssOut, err := ssCmd.Output()
	if err != nil {
		t.Fatalf("session-start should fail open on config error, got err=%v", err)
	}
	var warn struct {
		SystemMessage string `json:"systemMessage"`
	}
	if err := json.Unmarshal(ssOut, &warn); err != nil || !strings.Contains(warn.SystemMessage, "review check is off") {
		t.Errorf("session-start stdout = %q, want a review-check-off systemMessage", ssOut)
	}

	// A review launch fails open with the same warning, even under block.
	rvCmd := exec.CommandContext(t.Context(), bin, "hook", "agent", "claude", "pre-tool")
	rvCmd.Env = env
	rvCmd.Stdin = strings.NewReader(`{"cwd":".","tool_name":"Agent","tool_input":{"prompt":"review-of: w target=t rev=r"}}`)
	rvOut, err := rvCmd.Output()
	if err != nil || !strings.Contains(string(rvOut), "review check is off") {
		t.Errorf("review pre-tool on config error: err=%v stdout=%q", err, rvOut)
	}
}

func TestCLIReviewGrantStatusRevAndHook(t *testing.T) {
	bin := buildCLI(t)
	homeDir, err := fsx.CanonicalizePath(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	agentHome := filepath.Join(homeDir, ".agents")
	wsDir := filepath.Join(agentHome, "workspaces", "demo")
	if err := os.MkdirAll(filepath.Join(wsDir, "work", "20261221-x"), 0o755); err != nil {
		t.Fatal(err)
	}
	runGit(t, wsDir, "init", "--initial-branch=main")
	if err := os.WriteFile(filepath.Join(agentHome, "config.toml"), []byte("version = 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	wsTOML := "[workspaces.demo]\npath = \"" + wsDir + "\"\n"
	if err := os.WriteFile(filepath.Join(agentHome, "workspaces.toml"), []byte(wsTOML), 0o600); err != nil {
		t.Fatal(err)
	}
	env := testCLIEnv(bin, homeDir, agentHome)

	draft := filepath.Join(wsDir, "draft.md")
	if err := os.WriteFile(draft, []byte("hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, out, stderr := runCLIInDir(t, bin, wsDir, env, "review", "rev", draft); code != 0 || strings.TrimSpace(out) != "5891b5b5" {
		t.Fatalf("review rev: code=%d out=%q stderr=%q", code, out, stderr)
	}

	hookCall := func(rev string) int {
		t.Helper()
		payload := `{"cwd":"` + wsDir + `","session_id":"s1","tool_name":"Agent","tool_input":{"prompt":"review-of: 20261221-x target=draft rev=` + rev + `"}}`
		code, _, _ := runCLIWithStdin(t, bin, wsDir, payload, env, "hook", "agent", "claude", "pre-tool")
		return code
	}
	for _, rev := range []string{"abcdef1", "abcdef2", "abcdef3"} {
		if code := hookCall(rev); code != 0 {
			t.Fatalf("hook on %s exit=%d", rev, code)
		}
	}
	if code := hookCall("abcdef4"); code != 2 {
		t.Fatalf("fourth revision exit=%d, want 2", code)
	}

	if code, _, stderr := runCLIInDir(t, bin, wsDir, env, "review", "grant", "20261221-x", "draft", "--quote", " "); code == 0 || !strings.Contains(stderr, "quoted words") {
		t.Fatalf("empty quote grant: code=%d stderr=%q", code, stderr)
	}
	if code, _, stderr := runCLIInDir(t, bin, wsDir, env, "review", "grant", "20261299-none", "draft", "--quote", "ok"); code == 0 {
		t.Fatalf("grant for missing work item succeeded: stderr=%q", stderr)
	}
	if code, _, stderr := runCLIInDir(t, bin, wsDir, env, "review", "grant", "20261221-x", "draft", "--quote", "one more round"); code != 0 {
		t.Fatalf("grant: code=%d stderr=%q", code, stderr)
	}
	if code := hookCall("abcdef4"); code != 0 {
		t.Fatalf("after grant exit=%d, want 0", code)
	}
	if code := hookCall("abcdef5"); code != 2 {
		t.Fatalf("second extra round exit=%d, want 2", code)
	}
	code, out, stderr := runCLIInDir(t, bin, wsDir, env, "review", "status", "20261221-x")
	if code != 0 || !strings.Contains(out, "20261221-x draft: 4 of 4 rounds") || !strings.Contains(out, `"one more round"`) {
		t.Fatalf("status: code=%d out=%q stderr=%q", code, out, stderr)
	}
}
