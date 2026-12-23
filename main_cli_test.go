package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRunCLIModeDispatch(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	handled, err := runCLI(ctx, nil, strings.NewReader(""), io.Discard, io.Discard, "")
	if handled || err != nil {
		t.Fatalf("expected GUI default with no flags, got handled=%v err=%v", handled, err)
	}

	// Test --mcp mode initializes unified stdio server cleanly without opening GUI.
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	defer inW.Close()
	defer outW.Close()

	done := make(chan error, 1)
	go func() {
		h, runErr := runCLI(ctx, []string{"--mcp", "--server", "http://127.0.0.1:4319", "--workspace", t.TempDir()}, inR, outW, io.Discard, "")
		if !h {
			done <- os.ErrInvalid
			return
		}
		done <- runErr
	}()

	req, _ := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "initialize",
		"params":  map[string]any{"protocolVersion": "2024-11-05"},
	})
	_, _ = inW.Write(append(req, '\n'))

	reader := bufio.NewReader(outR)
	line, err := reader.ReadString('\n')
	if err != nil {
		t.Fatalf("read MCP initialize reply: %v", err)
	}
	if !strings.Contains(line, `"name":"flashflow"`) {
		t.Fatalf("expected unified flashflow server info, got %s", line)
	}

	reqTools, _ := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      2,
		"method":  "tools/list",
		"params":  map[string]any{},
	})
	_, _ = inW.Write(append(reqTools, '\n'))
	toolsLine, err := reader.ReadString('\n')
	if err != nil {
		t.Fatalf("read MCP tools/list reply: %v", err)
	}
	var parsed struct {
		Result struct {
			Tools []any `json:"tools"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(toolsLine), &parsed); err != nil || len(parsed.Result.Tools) != 46 {
		t.Fatalf("expected 46 unified tools in embedded --mcp mode, got %d (%v)", len(parsed.Result.Tools), err)
	}

	_ = inW.Close()
	if err := <-done; err != nil {
		t.Fatalf("embedded --mcp exited with error: %v", err)
	}

	// Test --install registers the app executable itself with --mcp arg.
	cfgFile := filepath.Join(t.TempDir(), "mcp_config.json")
	exePath := filepath.Join(t.TempDir(), "flashflow.exe")
	if err := os.WriteFile(exePath, []byte("fixture"), 0700); err != nil {
		t.Fatal(err)
	}
	var installOut bytes.Buffer
	handled, err = runCLI(ctx, []string{"--install", "antigravity", "--config", cfgFile}, strings.NewReader(""), &installOut, io.Discard, exePath)
	if !handled || err != nil {
		t.Fatalf("--install failed: handled=%v err=%v", handled, err)
	}
	cfgBytes, _ := os.ReadFile(cfgFile)
	if !strings.Contains(string(cfgBytes), `flashflow.exe`) || !strings.Contains(string(cfgBytes), `"--mcp"`) {
		t.Fatalf("expected single binary + --mcp in config, got:\n%s", string(cfgBytes))
	}
}

func TestMCPModeRejectsOtherModesBeforeWriting(t *testing.T) {
	dir := t.TempDir()
	for _, args := range [][]string{
		{"--mcp", "--seed", filepath.Join(dir, "rules")},
		{"--mcp", "--install", "codex", "--config", filepath.Join(dir, "config.toml")},
		{"--mcp", "extra"},
	} {
		var output bytes.Buffer
		handled, err := runCLI(context.Background(), args, strings.NewReader(""), &output, io.Discard, "")
		if !handled || err == nil || output.Len() != 0 {
			t.Fatalf("unexpected result for %v: %v %v %s", args, handled, err, output.String())
		}
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Fatalf("unexpected writes: %v %v", entries, err)
	}
}
