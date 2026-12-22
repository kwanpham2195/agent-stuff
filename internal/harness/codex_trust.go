package harness

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/BurntSushi/toml"
)

const codexHooksQueryTimeout = 10 * time.Second

var (
	// ErrCodexNotInstalled reports that no codex binary is on PATH.
	ErrCodexNotInstalled = errors.New("codex not found on PATH")
	// ErrNoCodexTrustState reports that a Codex home records no hook trust at all.
	ErrNoCodexTrustState = errors.New("codex has not trusted any hook yet")
)

// CodexHook is one hook as Codex sees it, including whether Codex will run it.
type CodexHook struct {
	EventName   string `json:"eventName"`
	Command     string `json:"command"`
	SourcePath  string `json:"sourcePath"`
	Enabled     bool   `json:"enabled"`
	TrustStatus string `json:"trustStatus"`
}

// ListCodexHooks asks the installed Codex for its hooks in codexHome. Codex owns
// the trust hash format, so agentctl does not compute it. Starting Codex creates
// its state files in a new home, so ListCodexHooks starts it only in a home that
// already records hook trust, and returns ErrNoCodexTrustState otherwise.
func ListCodexHooks(ctx context.Context, codexHome string) (hooks []CodexHook, err error) {
	bin, err := exec.LookPath("codex")
	if errors.Is(err, exec.ErrNotFound) {
		return nil, ErrCodexNotInstalled
	}
	if err != nil {
		return nil, fmt.Errorf("find codex: %w", err)
	}
	if err := requireCodexTrustState(codexHome); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, codexHooksQueryTimeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, bin, "app-server")
	cmd.Dir = codexHome
	cmd.Env = append(os.Environ(), "CODEX_HOME="+codexHome)
	cmd.WaitDelay = time.Second
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start codex app-server: %w", err)
	}
	// The codex on PATH may be a wrapper whose child outlives it and holds the
	// pipes, so a timeout closes them too.
	stopClose := context.AfterFunc(ctx, func() {
		_ = stdin.Close()
		_ = stdout.Close()
	})
	defer func() {
		stopClose()
		// The answer is already read, or the query failed; the exit status adds nothing.
		_ = stdin.Close()
		cancel()
		_ = cmd.Wait()
	}()

	hooks, err = queryCodexHooks(stdin, stdout, codexHome)
	if ctxErr := ctx.Err(); err != nil && ctxErr != nil {
		return nil, fmt.Errorf("codex app-server: %w", ctxErr)
	}
	return hooks, err
}

func requireCodexTrustState(codexHome string) error {
	var cfg struct {
		Hooks struct {
			State map[string]any `toml:"state"`
		} `toml:"hooks"`
	}
	_, err := toml.DecodeFile(filepath.Join(codexHome, "config.toml"), &cfg)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("read Codex config: %w", err)
	}
	if len(cfg.Hooks.State) == 0 {
		return ErrNoCodexTrustState
	}
	return nil
}

// queryCodexHooks runs the app-server handshake and one hooks/list request.
func queryCodexHooks(w io.Writer, r io.Reader, cwd string) ([]CodexHook, error) {
	const listID = 2
	enc := json.NewEncoder(w)
	for _, msg := range []map[string]any{
		{"id": 1, "method": "initialize", "params": map[string]any{
			"clientInfo": map[string]string{"name": "agentctl", "version": "0"},
		}},
		{"method": "initialized"},
		{"id": listID, "method": "hooks/list", "params": map[string]any{"cwds": []string{cwd}}},
	} {
		if err := enc.Encode(msg); err != nil {
			return nil, fmt.Errorf("write to codex app-server: %w", err)
		}
	}

	dec := json.NewDecoder(bufio.NewReader(r))
	for {
		var msg struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
			Error  *struct {
				Message string `json:"message"`
			} `json:"error"`
			Result struct {
				Data []struct {
					Hooks []CodexHook `json:"hooks"`
				} `json:"data"`
			} `json:"result"`
		}
		if err := dec.Decode(&msg); err != nil {
			return nil, fmt.Errorf("read codex hooks/list: %w", err)
		}
		// Skip notifications, server requests and the initialize reply.
		if msg.Method != "" || string(msg.ID) != fmt.Sprint(listID) {
			continue
		}
		if msg.Error != nil {
			return nil, fmt.Errorf("codex hooks/list: %s", msg.Error.Message)
		}
		var hooks []CodexHook
		for _, entry := range msg.Result.Data {
			hooks = append(hooks, entry.Hooks...)
		}
		return hooks, nil
	}
}

// CheckCodexHookTrust returns a problem for each agentctl hook in hooksPath, the
// file agentctl manages, that Codex will skip.
func CheckCodexHookTrust(hooks []CodexHook, hooksPath string) []string {
	var problems []string
	found := false
	for _, h := range hooks {
		if !isManagedAgentHookCommand(h.Command, "codex") || !sameFile(h.SourcePath, hooksPath) {
			continue
		}
		found = true
		switch {
		case !h.Enabled:
			problems = append(problems, fmt.Sprintf("Codex skips the agentctl %s hook: it is disabled (enable it with /hooks in Codex)", h.EventName))
		case h.TrustStatus != "trusted" && h.TrustStatus != "managed":
			problems = append(problems, fmt.Sprintf("Codex skips the agentctl %s hook: trust status is %q (review and trust it with /hooks in Codex)", h.EventName, h.TrustStatus))
		}
	}
	if !found {
		problems = append(problems, "Codex lists no agentctl hook, so none runs (check that `hooks` is on under [features] in its config.toml)")
	}
	return problems
}

func sameFile(a, b string) bool {
	infoA, errA := os.Stat(a)
	infoB, errB := os.Stat(b)
	return errA == nil && errB == nil && os.SameFile(infoA, infoB)
}
