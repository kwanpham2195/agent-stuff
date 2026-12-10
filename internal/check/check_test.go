package check_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kwanpham2195/agent-stuff/internal/check"
	"github.com/kwanpham2195/agent-stuff/internal/config"
	"github.com/kwanpham2195/agent-stuff/internal/gitx"
)

func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", append([]string{"-C", dir}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func initGitRepo(t *testing.T, dir string) {
	t.Helper()
	if err := gitx.Init(t.Context(), dir); err != nil {
		t.Fatalf("gitx.Init: %v", err)
	}
	runGit(t, dir, "config", "user.name", "Test")
	runGit(t, dir, "config", "user.email", "test@example.com")
}

func commitFile(t *testing.T, repo, rel, content, msg string) {
	t.Helper()
	writeRepoFile(t, repo, rel, content)
	runGit(t, repo, "add", rel)
	runGit(t, repo, "commit", "-m", msg)
}

func writeRepoFile(t *testing.T, repo, rel, content string) {
	t.Helper()
	full := filepath.Join(repo, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", full, err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", full, err)
	}
}

func hasRule(findings []check.Finding, checker, rule string) bool {
	for _, f := range findings {
		if f.Checker == checker && f.Rule == rule {
			return true
		}
	}
	return false
}

func TestPrivacyRulesAndSharedTransitions(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	repo := filepath.Join(tmp, "repo")
	initGitRepo(t, repo)

	// Private workspace (shared: false): staged home path does NOT trigger privacy errors.
	commitFile(t, repo, "AGENTS.md", "---\ntype: workspace\nid: demo\nstatus: active\nshared: false\n---\n# Demo\n", "init private")
	writeRepoFile(t, repo, "knowledge/local.md", "Path: ~/Projects/local\n")
	runGit(t, repo, "add", "knowledge/local.md")

	snapPrivate, err := gitx.LoadStagedSnapshot(t.Context(), repo, 0)
	if err != nil {
		t.Fatalf("LoadStagedSnapshot: %v", err)
	}
	repPrivate, err := check.Run(t.Context(), snapPrivate, check.Request{Mode: check.ModeStaged})
	if err != nil {
		t.Fatalf("check.Run private: %v", err)
	}
	if !repPrivate.Passed {
		t.Fatalf("private workspace staged personal path failed: %+v", repPrivate.Findings)
	}
	runGit(t, repo, "commit", "-m", "private note")

	// Clean-slate workspace setting shared: true without schema or min_check_version passes cleanly.
	writeRepoFile(t, repo, "AGENTS.md", "---\ntype: workspace\nid: demo\nstatus: active\nshared: true\n---\n# Demo\n")
	runGit(t, repo, "add", "AGENTS.md")
	snapCleanShared, err := gitx.LoadStagedSnapshot(t.Context(), repo, 0)
	if err != nil {
		t.Fatalf("LoadStagedSnapshot clean shared: %v", err)
	}
	repCleanShared, err := check.Run(t.Context(), snapCleanShared, check.Request{Mode: check.ModeStaged})
	if err != nil {
		t.Fatalf("check.Run clean shared: %v", err)
	}
	if !repCleanShared.Passed {
		t.Fatalf("clean shared without schema/min_check_version failed: %+v", repCleanShared.Findings)
	}

	// Present but unsupported schema/min_check_version triggers privacy.schema and privacy.min_check_version.
	writeRepoFile(t, repo, "AGENTS.md", "---\ntype: workspace\nid: demo\nstatus: active\nshared: true\nschema: 2\nmin_check_version: 2\n---\n# Demo\n")
	runGit(t, repo, "add", "AGENTS.md")
	snapBadSchema, err := gitx.LoadStagedSnapshot(t.Context(), repo, 0)
	if err != nil {
		t.Fatalf("LoadStagedSnapshot bad schema: %v", err)
	}
	repBadSchema, err := check.Run(t.Context(), snapBadSchema, check.Request{Mode: check.ModeStaged})
	if err != nil {
		t.Fatalf("check.Run bad schema: %v", err)
	}
	if !hasRule(repBadSchema.Findings, "privacy", "schema") || !hasRule(repBadSchema.Findings, "privacy", "min_check_version") {
		t.Fatalf("expected schema + min_check_version findings, got: %+v", repBadSchema.Findings)
	}

	// Valid shared index triggers privacy on staged additions, including all 6 rule families.
	sharedIdx := "---\ntype: workspace\nid: demo\nstatus: active\nshared: true\nschema: 1\nmin_check_version: 1\n---\n# Demo\nSee [decisions](.agents/workspace/decisions.md) and [skill](.agents/skills/demo-one/SKILL.md).\n"
	commitFile(t, repo, "AGENTS.md", sharedIdx, "enable shared")
	commitFile(t, repo, "decisions.md", "# Decisions\n", "decisions")

	badNotes := strings.Join([]string{
		"1: /" + "Users/alice/project",
		"2: ~/local/work and $HOME/bin",
		`3: C:\work\src\app`,
		"4: file:///" + "etc/hosts",
		"5: t3-thread://v1/abc-123 and https://chatgpt.com/c/123",
		"6: .claude/settings.json and /.agents/workspace/decisions.md",
		"7: ok line with .agents/workspace/decisions.md and .agents/skills/demo-a/SKILL.md and v1.t3",
		"8: allowed line ~/secret/path # privacy-check: allow",
		"9: leak ~/priv + " + "ghp_" + "AbCdEfGhIjKlMnOpQrStUvWxYz1234567890" + " # context-lint: allow secret-like",
	}, "\n") + "\n"
	writeRepoFile(t, repo, "knowledge/leaks.md", badNotes)
	runGit(t, repo, "add", "knowledge/leaks.md")

	snapLeaks, err := gitx.LoadStagedSnapshot(t.Context(), repo, 0)
	if err != nil {
		t.Fatalf("LoadStagedSnapshot leaks: %v", err)
	}
	repLeaks, err := check.Run(t.Context(), snapLeaks, check.Request{Mode: check.ModeStaged})
	if err != nil {
		t.Fatalf("check.Run leaks: %v", err)
	}
	for _, want := range []string{"posix-path", "home-path", "windows-path", "file-link", "thread-link", "harness-path"} {
		if !hasRule(repLeaks.Findings, "privacy", want) {
			t.Errorf("missing privacy rule %q in %+v", want, repLeaks.Findings)
		}
	}
	// Ensure line 7 (.agents/workspace, .agents/skills, v1.t3) and line 8 (privacy-check: allow) did NOT trigger,
	// and line 9 (# context-lint: allow secret-like + ~/priv + secret) redacts the privacy excerpt cleanly.
	var sawRedactedLine9 bool
	for _, f := range repLeaks.Findings {
		if f.Checker == "privacy" && (f.Line == 7 || f.Line == 8) {
			t.Errorf("unexpected privacy finding on line %d: %+v", f.Line, f)
		}
		if f.Checker == "privacy" && f.Rule == "home-path" && f.Line == 9 {
			if f.Message != "[redacted]" {
				t.Fatalf("line 9 privacy excerpt leaked secret: %q", f.Message)
			}
			sawRedactedLine9 = true
		}
	}
	if !sawRedactedLine9 {
		t.Errorf("expected redacted privacy finding on line 9 in %+v", repLeaks.Findings)
	}
	runGit(t, repo, "reset", "HEAD", "knowledge/leaks.md")
	_ = os.Remove(filepath.Join(repo, "knowledge/leaks.md"))

	// Toggling shared: true -> false still checks that commit against privacy rules (HEAD has shared: true).
	writeRepoFile(t, repo, "AGENTS.md", "---\ntype: workspace\nid: demo\nstatus: active\nshared: false\n---\n# Demo\n")
	writeRepoFile(t, repo, "knowledge/sneak.md", "Leak ~/sneaky/path\n")
	runGit(t, repo, "add", "AGENTS.md", "knowledge/sneak.md")
	snapToggleOff, err := gitx.LoadStagedSnapshot(t.Context(), repo, 0)
	if err != nil {
		t.Fatalf("LoadStagedSnapshot toggle off: %v", err)
	}
	repToggleOff, err := check.Run(t.Context(), snapToggleOff, check.Request{Mode: check.ModeStaged})
	if err != nil {
		t.Fatalf("check.Run toggle off: %v", err)
	}
	if !hasRule(repToggleOff.Findings, "privacy", "home-path") {
		t.Errorf("toggling shared off should still scan that commit using HEAD shared state: %+v", repToggleOff.Findings)
	}
	runGit(t, repo, "reset", "HEAD", "AGENTS.md", "knowledge/sneak.md")
	runGit(t, repo, "checkout", "--", "AGENTS.md")
	_ = os.Remove(filepath.Join(repo, "knowledge/sneak.md"))

	// Invalid shared value activates privacy and reports rule "shared".
	writeRepoFile(t, repo, "AGENTS.md", "---\ntype: workspace\nid: demo\nstatus: active\nshared: \"yes\"\n---\n")
	runGit(t, repo, "add", "AGENTS.md")
	snapBadShared, err := gitx.LoadStagedSnapshot(t.Context(), repo, 0)
	if err != nil {
		t.Fatalf("LoadStagedSnapshot bad shared: %v", err)
	}
	repBadShared, err := check.Run(t.Context(), snapBadShared, check.Request{Mode: check.ModeStaged})
	if err != nil {
		t.Fatalf("check.Run bad shared: %v", err)
	}
	if !hasRule(repBadShared.Findings, "privacy", "shared") {
		t.Errorf("expected privacy shared error, got %+v", repBadShared.Findings)
	}
	runGit(t, repo, "reset", "HEAD", "AGENTS.md")
	runGit(t, repo, "checkout", "--", "AGENTS.md")

	// Large (>1MB) file suppressed for privacy.large & privacy.binary ONLY when in .privacy-allow.
	big := bytes.Repeat([]byte("a"), 1_000_005)
	if err := os.WriteFile(filepath.Join(repo, "knowledge", "big.dat"), big, 0o644); err != nil {
		t.Fatalf("write big.dat: %v", err)
	}
	writeRepoFile(t, repo, ".privacy-allow", "knowledge/*.dat\n")
	runGit(t, repo, "add", "knowledge/big.dat", ".privacy-allow")
	snapAllow, err := gitx.LoadStagedSnapshot(t.Context(), repo, 0)
	if err != nil {
		t.Fatalf("LoadStagedSnapshot allow: %v", err)
	}
	repAllow, err := check.Run(t.Context(), snapAllow, check.Request{Mode: check.ModeStaged})
	if err != nil {
		t.Fatalf("check.Run allow: %v", err)
	}
	if hasRule(repAllow.Findings, "privacy", "large") {
		t.Errorf("unexpected privacy.large with .privacy-allow: %+v", repAllow.Findings)
	}
}

func TestSecretsRedactionLowEntropyAllowListAndPushMessages(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	remote := filepath.Join(tmp, "remote.git")
	runGit(t, tmp, "init", "--bare", "--initial-branch=main", remote)

	repo := filepath.Join(tmp, "repo")
	initGitRepo(t, repo)
	runGit(t, repo, "checkout", "-b", "main")
	commitFile(t, repo, "AGENTS.md", "---\nshared: false\n---\n# Private\n", "init")
	baseOID := runGit(t, repo, "rev-parse", "HEAD")
	runGit(t, repo, "push", remote, "main")

	// Construct secret fixtures dynamically so gitleaks never flags this test file.
	ghTok := "ghp_" + "AbCdEfGhIjKlMnOpQrStUvWxYz1234567890"
	lowEntropyTok := "ghp_" + strings.Repeat("a", 36)
	privKeyHdr := "-----BEGIN " + "RSA PRIVATE KEY-----"
	awsKey := "AKIA" + "IOSFODNN7EXAMPLE"
	antKey := "sk-ant-" + "api03-1234567890abcdefghijKLMNOPQRST"
	slackTok := "xoxb-" + "1234567890-abcdefghij"
	googleKey := "AIza" + "SyDaGmWKa4JsXZ-HjGw7ISLn_3namBGktL0"
	jwtTok := "eyJ" + "hbGciOiJIUzI1NiJ9." + "eyJzdWIiOiIxMjM0NTY3In0." + "SflKxwRJSMeKKF2QT4fwpMeJf36POk6yJV_adQssw5c"
	bearerTok := "Bearer " + "Ab12Cd34Ef56Gh78Ij90KlMnOp"
	bearerProse := "Bearer " + "whitespace_without_digits_longer_than_eight"
	credURL := "https://alice:" + "Sup3rS3cretPass!@db.example.com/app"
	kvSecret := `api_secret = "` + `Pr0dK3y987654321` + `"`

	secretContent := strings.Join([]string{
		privKeyHdr,
		awsKey,
		ghTok,
		antKey,
		slackTok,
		googleKey,
		jwtTok,
		bearerTok,
		credURL,
		kvSecret,
		"low=" + lowEntropyTok,
		"prose=" + bearerProse,
		"allowed=" + ghTok + " # context-lint: allow secret-like",
	}, "\n") + "\n"

	writeRepoFile(t, repo, "notes/creds.txt", secretContent)
	secretFilename := "notes/" + awsKey + ".txt"
	markedSecretFilename := "notes/" + awsKey + "-privacy-check: allow.txt"
	writeRepoFile(t, repo, secretFilename, "ok body\n")
	writeRepoFile(t, repo, markedSecretFilename, "ok body\n")
	runGit(t, repo, "add", "notes/creds.txt", secretFilename, markedSecretFilename)

	snap, err := gitx.LoadStagedSnapshot(t.Context(), repo, 0)
	if err != nil {
		t.Fatalf("LoadStagedSnapshot: %v", err)
	}
	rep, err := check.Run(t.Context(), snap, check.Request{
		Mode:      check.ModeStaged,
		EnvLookup: func(string) string { return "" },
	})
	if err != nil {
		t.Fatalf("check.Run: %v", err)
	}

	for _, rule := range []string{
		"private-key", "aws-key", "github-token", "anthropic-key",
		"slack-token", "google-api-key", "jwt", "bearer-credential",
		"credential-url", "kv-secret",
	} {
		if !hasRule(rep.Findings, "secrets", rule) {
			t.Errorf("missing secret rule %q in %+v", rule, rep.Findings)
		}
	}

	// Ensure NO raw secret value appears in any finding Message or Path, low-entropy & allowed lines are ignored.
	redactedFilenameCount := 0
	for _, f := range rep.Findings {
		for _, tok := range []string{ghTok, awsKey, antKey, slackTok, googleKey, jwtTok, "Sup3rS3cretPass", "Pr0dK3y987654321"} {
			if strings.Contains(f.Message, tok) || strings.Contains(f.Path, tok) {
				t.Fatalf("unredacted secret %q leaked in finding: %+v", tok, f)
			}
		}
		if f.Line == 11 || f.Line == 12 || f.Line == 13 {
			t.Errorf("unexpected secret finding on placeholder/allowed line %d: %+v", f.Line, f)
		}
		if f.Checker == "secrets" && f.Path == "[redacted filename]" {
			redactedFilenameCount++
		}
	}
	if redactedFilenameCount != 2 {
		t.Errorf("redacted filename count = %d, want 2 in %+v", redactedFilenameCount, rep.Findings)
	}

	// CONTEXT_ALLOW_SECRET_PATHS exempts specified paths.
	repAllowed, err := check.Run(t.Context(), snap, check.Request{
		Mode: check.ModeStaged,
		EnvLookup: func(k string) string {
			if k == "CONTEXT_ALLOW_SECRET_PATHS" {
				return "notes/creds.txt," + secretFilename + "," + markedSecretFilename
			}
			return ""
		},
	})
	if err != nil {
		t.Fatalf("check.Run allowed: %v", err)
	}
	if len(repAllowed.Findings) != 0 {
		t.Errorf("expected 0 findings with CONTEXT_ALLOW_SECRET_PATHS, got %+v", repAllowed.Findings)
	}

	// Push check inspects outgoing commit messages and symlink targets too!
	runGit(t, repo, "reset")
	_ = os.Remove(filepath.Join(repo, "notes/creds.txt"))
	_ = os.Remove(filepath.Join(repo, secretFilename))
	_ = os.Remove(filepath.Join(repo, markedSecretFilename))
	if err := os.Symlink("/"+"Users/alice/private-dir", filepath.Join(repo, "notes/link")); err != nil {
		t.Fatalf("symlink: %v", err)
	}
	runGit(t, repo, "add", "notes/link")
	runGit(t, repo, "commit", "-m", "Push secret "+ghTok+" and ~/leak")
	headOID := runGit(t, repo, "rev-parse", "HEAD")

	updates := strings.NewReader("refs/heads/main " + headOID + " refs/heads/main " + baseOID + "\n")
	pushSnap, err := gitx.LoadPushSnapshot(t.Context(), repo, updates, 0)
	if err != nil {
		t.Fatalf("LoadPushSnapshot: %v", err)
	}
	pushRep, err := check.Run(t.Context(), pushSnap, check.Request{
		Mode:      check.ModePush,
		EnvLookup: func(string) string { return "" },
	})
	if err != nil {
		t.Fatalf("check.Run push: %v", err)
	}
	if !hasRule(pushRep.Findings, "secrets", "github-token") ||
		!hasRule(pushRep.Findings, "privacy", "home-path") ||
		!hasRule(pushRep.Findings, "privacy", "posix-path") {
		t.Errorf("push checks missed message secret/home-path or symlink posix-path: %+v", pushRep.Findings)
	}
}

func TestModeAllRespectsSharedToggleAndChecksRepo(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	repo := filepath.Join(tmp, "repo")
	initGitRepo(t, repo)

	commitFile(t, repo, "AGENTS.md", "---\ntype: workspace\nid: demo\nstatus: active\nshared: true\nschema: 1\nmin_check_version: 1\n---\n# Demo\n@[local rules](AGENTS.local.md)\n", "init")
	commitFile(t, repo, "knowledge/doc.md", "See ~/private/path\n", "bad")

	allSnap, err := gitx.LoadAllSnapshot(t.Context(), repo, 0)
	if err != nil {
		t.Fatalf("LoadAllSnapshot: %v", err)
	}
	rep, err := check.Run(t.Context(), allSnap, check.Request{
		WorkspaceID: "demo",
		Mode:        check.ModeAll,
		Config:      config.CheckConfig{MaxBlobBytes: 1024},
	})
	if err != nil {
		t.Fatalf("check.Run ModeAll: %v", err)
	}
	if !hasRule(rep.Findings, "privacy", "home-path") {
		t.Errorf("expected privacy.home-path in ModeAll, got %+v", rep.Findings)
	}
	// Root AGENTS.md @[local rules](AGENTS.local.md) must NOT fail broken-link.
	if hasRule(rep.Findings, "content", "broken-link") {
		t.Errorf("unexpected broken-link for AGENTS.local.md: %+v", rep.Findings)
	}
}
