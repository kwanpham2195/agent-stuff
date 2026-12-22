package harness_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kwanpham2195/agent-stuff/internal/harness"
)

// fakeCodex puts a codex script on PATH that runs body after reading the three requests.
func fakeCodex(t *testing.T, body string) {
	t.Helper()
	dir := t.TempDir()
	script := "#!/bin/sh\n[ \"$1\" = app-server ] || exit 9\nread -r a; read -r b; read -r c\n" + body
	if err := os.WriteFile(filepath.Join(dir, "codex"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

// trustedHome is a Codex home that already records trust for one hook.
func trustedHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	cfg := "[hooks.state.\"/x/hooks.json:stop:0:0\"]\ntrusted_hash = \"sha256:00\"\n"
	if err := os.WriteFile(filepath.Join(home, "config.toml"), []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}
	return home
}

func TestListCodexHooks(t *testing.T) {
	fakeCodex(t, `cat <<'JSON'
{"id":1,"result":{"userAgent":"codex"}}
{"method":"remoteControl/status/changed","params":{"id":2}}
{"id":2,"result":{"data":[{"cwd":"/x","hooks":[{"eventName":"preToolUse","command":"c","enabled":true,"trustStatus":"modified"}]}]}}
JSON
`)
	hooks, err := harness.ListCodexHooks(t.Context(), trustedHome(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(hooks) != 1 || hooks[0].EventName != "preToolUse" || !hooks[0].Enabled || hooks[0].TrustStatus != "modified" {
		t.Fatalf("hooks = %+v", hooks)
	}
}

func TestListCodexHooksErrors(t *testing.T) {
	t.Run("method unknown to an older codex", func(t *testing.T) {
		fakeCodex(t, `echo '{"id":2,"error":{"code":-32600,"message":"unknown method"}}'`)
		if _, err := harness.ListCodexHooks(t.Context(), trustedHome(t)); err == nil || !strings.Contains(err.Error(), "unknown method") {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("child keeps the pipes open past the deadline", func(t *testing.T) {
		fakeCodex(t, "sleep 5 &\nwait\n")
		ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
		defer cancel()
		start := time.Now()
		if _, err := harness.ListCodexHooks(ctx, trustedHome(t)); !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("err = %v, want deadline exceeded", err)
		}
		if d := time.Since(start); d > 3*time.Second {
			t.Fatalf("returned after %s", d)
		}
	})
	t.Run("a home without trust records does not start codex", func(t *testing.T) {
		fakeCodex(t, `touch "$CODEX_HOME/started"`)
		home := t.TempDir()
		if _, err := harness.ListCodexHooks(t.Context(), home); !errors.Is(err, harness.ErrNoCodexTrustState) {
			t.Fatalf("err = %v", err)
		}
		if entries, _ := os.ReadDir(home); len(entries) != 0 {
			t.Fatalf("home was written: %v", entries)
		}
	})
	t.Run("a codex Go refuses to run is not reported as missing", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.Mkdir(filepath.Join(dir, "bin"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "bin", "codex"), []byte("#!/bin/sh\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		t.Chdir(dir)
		t.Setenv("PATH", "bin")
		if _, err := harness.ListCodexHooks(t.Context(), trustedHome(t)); err == nil || errors.Is(err, harness.ErrCodexNotInstalled) {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("not installed", func(t *testing.T) {
		t.Setenv("PATH", t.TempDir())
		if _, err := harness.ListCodexHooks(t.Context(), trustedHome(t)); !errors.Is(err, harness.ErrCodexNotInstalled) {
			t.Fatalf("err = %v", err)
		}
	})
}
