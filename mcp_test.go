package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestServeMCPEndToEnd(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "AlphaDir")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"one.go", "two.go", "notes.txt"} {
		if err := os.WriteFile(filepath.Join(sub, name), []byte("hello"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	callArgs, _ := json.Marshal(map[string]any{
		"name": "search_files",
		"arguments": map[string]any{
			"root":        dir,
			"query":       "alphadir",
			"max_results": 2,
		},
	})
	missingRootCall, _ := json.Marshal(map[string]any{
		"name":      "search_files",
		"arguments": map[string]any{"root": filepath.Join(dir, "does-not-exist")},
	})

	input := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"ping"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":` + string(callArgs) + `}`,
		`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":` + string(missingRootCall) + `}`,
		`{"jsonrpc":"2.0","id":6,"method":"tools/call","params":{"name":"unknown_tool"}}`,
		`{"jsonrpc":"2.0","id":7,"method":"nonexistent/method"}`,
		`{not-valid-json`,
	}, "\n") + "\n"

	var out bytes.Buffer
	if err := serveMCP(strings.NewReader(input), &out); err != nil {
		t.Fatalf("serveMCP failed: %v", err)
	}

	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	// 9 input lines minus 1 notification = 8 responses.
	if len(lines) != 8 {
		t.Fatalf("expected 8 responses, got %d:\n%s", len(lines), out.String())
	}

	var resp map[string]any

	// 1. initialize
	if err := json.Unmarshal([]byte(lines[0]), &resp); err != nil {
		t.Fatal(err)
	}
	res := resp["result"].(map[string]any)
	if res["protocolVersion"] != mcpProtocolVersion {
		t.Fatalf("unexpected protocolVersion: %v", res["protocolVersion"])
	}

	// 2. ping (id=2)
	if err := json.Unmarshal([]byte(lines[1]), &resp); err != nil {
		t.Fatal(err)
	}
	if resp["id"].(float64) != 2 || resp["error"] != nil {
		t.Fatalf("unexpected ping response: %v", resp)
	}

	// 3. tools/list (id=3)
	if err := json.Unmarshal([]byte(lines[2]), &resp); err != nil {
		t.Fatal(err)
	}
	tools := resp["result"].(map[string]any)["tools"].([]any)
	if len(tools) != 1 || tools[0].(map[string]any)["name"] != "search_files" {
		t.Fatalf("unexpected tools list: %v", tools)
	}

	// 4. tools/call search_files with case-insensitive parent dir + max_results truncation (id=4)
	if err := json.Unmarshal([]byte(lines[3]), &resp); err != nil {
		t.Fatal(err)
	}
	callRes := resp["result"].(map[string]any)
	if callRes["isError"] != nil {
		t.Fatalf("unexpected tool error: %v", callRes)
	}
	content := callRes["content"].([]any)[0].(map[string]any)["text"].(string)
	var payload searchFilesPayload
	if err := json.Unmarshal([]byte(content), &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Count != 2 || !payload.Truncated || len(payload.Files) != 2 {
		t.Fatalf("unexpected search payload: %+v", payload)
	}

	// 5. tools/call missing directory returns isError: true (id=5)
	if err := json.Unmarshal([]byte(lines[4]), &resp); err != nil {
		t.Fatal(err)
	}
	if resp["result"].(map[string]any)["isError"] != true {
		t.Fatalf("expected isError=true for missing root, got %v", resp)
	}

	// 6. unknown tool -> -32602 (id=6)
	if err := json.Unmarshal([]byte(lines[5]), &resp); err != nil {
		t.Fatal(err)
	}
	if resp["error"].(map[string]any)["code"].(float64) != -32602 {
		t.Fatalf("expected -32602, got %v", resp)
	}

	// 7. unknown method -> -32601 (id=7)
	if err := json.Unmarshal([]byte(lines[6]), &resp); err != nil {
		t.Fatal(err)
	}
	if resp["error"].(map[string]any)["code"].(float64) != -32601 {
		t.Fatalf("expected -32601, got %v", resp)
	}

	// 8. invalid JSON -> -32700
	if err := json.Unmarshal([]byte(lines[7]), &resp); err != nil {
		t.Fatal(err)
	}
	if resp["error"].(map[string]any)["code"].(float64) != -32700 {
		t.Fatalf("expected -32700, got %v", resp)
	}
}
