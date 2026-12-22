package reconcile_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kwanpham2195/agent-stuff/internal/config"
	"github.com/kwanpham2195/agent-stuff/internal/reconcile"
	"github.com/kwanpham2195/agent-stuff/internal/source"
)

// installedHome syncs a small source repository into a fresh agent home.
func installedHome(t *testing.T) (config.Config, reconcile.Options, string) {
	t.Helper()
	tmp := t.TempDir()
	repo := filepath.Join(tmp, "src")
	write := func(rel, body string) {
		t.Helper()
		path := filepath.Join(repo, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	runGit(t, repo, "init", "--initial-branch=main")
	runGit(t, repo, "config", "user.name", "Test")
	runGit(t, repo, "config", "user.email", "test@example.com")
	write("AGENTS.md", "# Agents\n")
	write("model-policy.yaml", "roles: {}\n")
	write("skills/references/a.md", "a\n")
	write("skills/references/b.md", "b\n")
	runGit(t, repo, "add", "-A")
	runGit(t, repo, "commit", "-m", "one")

	cfg, err := config.DefaultConfig(filepath.Join(tmp, "agents"), filepath.Join(tmp, "home"))
	if err != nil {
		t.Fatal(err)
	}
	cfg.Harnesses.Enabled = nil
	cfg.Check.Format = false
	cache := filepath.Join(tmp, "cache")
	if _, err := source.Sync(t.Context(), source.SyncOptions{
		CacheDir: cache, AgentHome: cfg.AgentHome, SourceRepo: repo, PinnedRef: "main",
	}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(config.ConfigPath(cfg.AgentHome), []byte("version = 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return cfg, reconcile.Options{CacheDir: cache}, repo
}

func findings(t *testing.T, cfg config.Config, opts reconcile.Options, name string) (reconcile.DoctorStatus, string) {
	t.Helper()
	rep, err := reconcile.RunDoctor(t.Context(), cfg, opts)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range rep.Checks {
		if c.Name == name {
			var msgs []string
			for _, f := range c.Findings {
				msgs = append(msgs, f.Path+" "+f.Message)
			}
			t.Logf("%s %s: %s", name, c.Status, strings.Join(msgs, "\n"))
			return c.Status, strings.Join(msgs, "\n")
		}
	}
	t.Fatalf("no %s check in %+v", name, rep.Checks)
	return "", ""
}

func TestDoctorInstalledFiles(t *testing.T) {
	for _, tc := range []struct {
		name   string
		damage func(home string) error
		status reconcile.DoctorStatus
		want   string
	}{
		{"healthy", func(string) error { return nil }, reconcile.StatusOK, ""},
		{"deleted AGENTS.md", func(h string) error { return os.Remove(filepath.Join(h, "AGENTS.md")) }, reconcile.StatusFail, "AGENTS.md); run agentctl update"},
		{"deleted references", func(h string) error { return os.RemoveAll(filepath.Join(h, "skills", "references")) }, reconcile.StatusFail, "2 installed files are missing"},
		{"deleted model policy", func(h string) error { return os.Remove(filepath.Join(h, "model-policy.yaml")) }, reconcile.StatusFail, "model-policy.yaml"},
		{"changed file", func(h string) error {
			path := filepath.Join(h, "AGENTS.md")
			if err := os.Chmod(path, 0o644); err != nil {
				return err
			}
			return os.WriteFile(path, []byte("mine\n"), 0o644)
		}, reconcile.StatusWarn, "discards those edits, so save them first"},
		{"missing and changed", func(h string) error {
			path := filepath.Join(h, "AGENTS.md")
			if err := os.Chmod(path, 0o644); err != nil {
				return err
			}
			if err := os.WriteFile(path, []byte("mine\n"), 0o644); err != nil {
				return err
			}
			return os.Remove(filepath.Join(h, "model-policy.yaml"))
		}, reconcile.StatusFail, "(model-policy.yaml); save your local edits listed below first"},
		{"unreadable file", func(h string) error {
			return os.Chmod(filepath.Join(h, "skills", "references", "a.md"), 0)
		}, reconcile.StatusFail, "restore read access"},
		{"lost state", func(h string) error { return os.Remove(source.StatePath(h)) }, reconcile.StatusFail, "the record of installed files is missing"},
		{"nothing installed", func(h string) error {
			for _, rel := range []string{"AGENTS.md", "model-policy.yaml", "skills"} {
				if err := os.RemoveAll(filepath.Join(h, rel)); err != nil {
					return err
				}
			}
			return os.Remove(source.StatePath(h))
		}, reconcile.StatusFail, "no shared files are installed; run agentctl setup"},
		{"empty state", func(h string) error {
			return os.WriteFile(source.StatePath(h), []byte(`{"version":1}`), 0o644)
		}, reconcile.StatusFail, "the record of installed files is missing"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			cfg, opts, _ := installedHome(t)
			if err := tc.damage(cfg.AgentHome); err != nil {
				t.Fatal(err)
			}
			status, msg := findings(t, cfg, opts, "installed-files")
			if status != tc.status || !strings.Contains(msg, tc.want) {
				t.Errorf("got %s %q, want %s containing %q", status, msg, tc.status, tc.want)
			}
		})
	}
}

func TestDoctorModelPolicy(t *testing.T) {
	for _, name := range []string{"model-policy.yaml", "model-policy.local.yaml"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			cfg, opts, _ := installedHome(t)
			if status, msg := findings(t, cfg, opts, "model-policy"); status != reconcile.StatusOK {
				t.Fatalf("healthy: %s %s", status, msg)
			}
			path := filepath.Join(cfg.AgentHome, name)
			_ = os.Remove(path)
			if err := os.WriteFile(path, []byte("roles: [unclosed\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			status, msg := findings(t, cfg, opts, "model-policy")
			if status != reconcile.StatusFail || !strings.Contains(msg, name) {
				t.Errorf("got %s %q", status, msg)
			}
		})
	}
}

func TestDoctorOldBinary(t *testing.T) {
	t.Parallel()
	cfg, opts, repo := installedHome(t)
	sync := func(rel string) string {
		t.Helper()
		if err := os.WriteFile(filepath.Join(repo, rel), []byte("package x // "+rel+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		runGit(t, repo, "add", "-A")
		runGit(t, repo, "commit", "-m", rel)
		res, err := source.Sync(t.Context(), source.SyncOptions{
			CacheDir: opts.CacheDir, AgentHome: cfg.AgentHome, SourceRepo: repo, PinnedRef: "main",
		})
		if err != nil {
			t.Fatal(err)
		}
		return res.CommitSHA
	}
	built := sync("notes.md")
	sync("more.md")
	sync("main_test.go")
	opts.BuildRevision = built[:12]
	if status, msg := findings(t, cfg, opts, "installed-files"); status != reconcile.StatusOK {
		t.Fatalf("same Go code: %s %s", status, msg)
	}
	sync("main.go")
	if status, msg := findings(t, cfg, opts, "installed-files"); status != reconcile.StatusWarn || !strings.Contains(msg, "rebuild agentctl") {
		t.Errorf("different Go code: %s %q", status, msg)
	}
	opts.BuildRevision = strings.Repeat("0", 40)
	if status, msg := findings(t, cfg, opts, "installed-files"); status != reconcile.StatusOK {
		t.Errorf("unknown build commit: %s %s", status, msg)
	}
}

func TestDoctorReportsMissingWorkspaceFolder(t *testing.T) {
	t.Parallel()
	cfg, opts, _ := installedHome(t)
	gone := filepath.Join(t.TempDir(), "gone")
	cfg.Workspaces = map[config.WorkspaceID]config.WorkspaceConfig{"demo": {ID: "demo", Path: gone}}
	status, msg := findings(t, cfg, opts, "config")
	if status != reconcile.StatusFail || !strings.Contains(msg, "workspace demo path missing") {
		t.Errorf("got %s %q", status, msg)
	}
}

func TestCursorRuleNeedsCursorFolder(t *testing.T) {
	t.Parallel()
	cfg, opts, _ := installedHome(t)
	cfg.Harnesses.Enabled = []string{"cursor"}
	planned := func() bool {
		t.Helper()
		plan, err := reconcile.BuildPlan(t.Context(), cfg, opts)
		if err != nil {
			t.Fatal(err)
		}
		for _, a := range plan.Actions {
			if strings.HasSuffix(a.Path, "agents.mdc") {
				return true
			}
		}
		return false
	}
	if planned() {
		t.Error("cursor rule planned without a Cursor folder")
	}
	if err := os.MkdirAll(cfg.Harnesses.Paths.Cursor, 0o755); err != nil {
		t.Fatal(err)
	}
	if !planned() {
		t.Error("cursor rule not planned with a Cursor folder")
	}
}
