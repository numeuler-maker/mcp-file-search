package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

const (
	mcpProtocolVersion = "2024-11-05"
	mcpServerName      = "mcp-file-search"
	mcpServerVersion   = "0.1.0"
	defaultMaxResults  = 200
)

type jsonRPCRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type jsonRPCResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *jsonRPCError   `json:"error,omitempty"`
}

type jsonRPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type mcpToolCallParams struct {
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments,omitempty"`
}

type searchFilesArgs struct {
	Root       string `json:"root"`
	Query      string `json:"query"`
	MaxResults int    `json:"max_results"`
}

type mcpTextContent struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type mcpToolCallResult struct {
	Content []mcpTextContent `json:"content"`
	IsError bool             `json:"isError,omitempty"`
}

type searchFilesPayload struct {
	Count     int        `json:"count"`
	Truncated bool       `json:"truncated"`
	Files     []FileInfo `json:"files"`
}

func isNotification(id json.RawMessage) bool {
	s := strings.TrimSpace(string(id))
	return s == "" || s == "null"
}

func handleMCPRequest(line []byte) *jsonRPCResponse {
	var req jsonRPCRequest
	if err := json.Unmarshal(line, &req); err != nil {
		return &jsonRPCResponse{
			JSONRPC: "2.0",
			ID:      json.RawMessage("null"),
			Error:   &jsonRPCError{Code: -32700, Message: "parse error"},
		}
	}

	// JSON-RPC notifications (no id) must not receive a response.
	if isNotification(req.ID) {
		return nil
	}

	switch req.Method {
	case "initialize":
		return &jsonRPCResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"protocolVersion": mcpProtocolVersion,
				"capabilities": map[string]any{
					"tools": map[string]any{},
				},
				"serverInfo": map[string]any{
					"name":    mcpServerName,
					"version": mcpServerVersion,
				},
			},
		}

	case "ping":
		return &jsonRPCResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result:  map[string]any{},
		}

	case "tools/list":
		return &jsonRPCResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"tools": []map[string]any{
					{
						"name":        "search_files",
						"description": "Recursively scan a local directory and filter files by filename or parent directory keyword.",
						"inputSchema": map[string]any{
							"type": "object",
							"properties": map[string]any{
								"root": map[string]any{
									"type":        "string",
									"description": "Root directory path to scan.",
								},
								"query": map[string]any{
									"type":        "string",
									"description": "Optional case-insensitive substring matched against file name and parent directory name.",
								},
								"max_results": map[string]any{
									"type":        "integer",
									"description": "Maximum number of matched files to return (default 200).",
									"minimum":     1,
								},
							},
							"required": []string{"root"},
						},
					},
				},
			},
		}

	case "tools/call":
		var params mcpToolCallParams
		if err := json.Unmarshal(req.Params, &params); err != nil {
			return &jsonRPCResponse{
				JSONRPC: "2.0",
				ID:      req.ID,
				Error:   &jsonRPCError{Code: -32602, Message: "invalid params"},
			}
		}
		if params.Name != "search_files" {
			return &jsonRPCResponse{
				JSONRPC: "2.0",
				ID:      req.ID,
				Error:   &jsonRPCError{Code: -32602, Message: fmt.Sprintf("unknown tool: %s", params.Name)},
			}
		}

		var args searchFilesArgs
		if len(params.Arguments) > 0 {
			if err := json.Unmarshal(params.Arguments, &args); err != nil {
				return &jsonRPCResponse{
					JSONRPC: "2.0",
					ID:      req.ID,
					Error:   &jsonRPCError{Code: -32602, Message: "invalid tool arguments"},
				}
			}
		}
		if strings.TrimSpace(args.Root) == "" {
			return &jsonRPCResponse{
				JSONRPC: "2.0",
				ID:      req.ID,
				Error:   &jsonRPCError{Code: -32602, Message: "missing required argument: root"},
			}
		}
		maxResults := args.MaxResults
		if maxResults <= 0 {
			maxResults = defaultMaxResults
		}

		files, truncated, err := searchFiles(args.Root, args.Query, maxResults)
		if err != nil {
			return &jsonRPCResponse{
				JSONRPC: "2.0",
				ID:      req.ID,
				Result: mcpToolCallResult{
					Content: []mcpTextContent{{Type: "text", Text: fmt.Sprintf("scan failed: %v", err)}},
					IsError: true,
				},
			}
		}

		payloadBytes, err := json.Marshal(searchFilesPayload{
			Count:     len(files),
			Truncated: truncated,
			Files:     files,
		})
		if err != nil {
			return &jsonRPCResponse{
				JSONRPC: "2.0",
				ID:      req.ID,
				Error:   &jsonRPCError{Code: -32603, Message: "failed to encode result"},
			}
		}

		return &jsonRPCResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: mcpToolCallResult{
				Content: []mcpTextContent{{Type: "text", Text: string(payloadBytes)}},
			},
		}

	default:
		return &jsonRPCResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Error:   &jsonRPCError{Code: -32601, Message: fmt.Sprintf("method not found: %s", req.Method)},
		}
	}
}

func serveMCP(in io.Reader, out io.Writer) error {
	scanner := bufio.NewScanner(in)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	enc := json.NewEncoder(out)

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		resp := handleMCPRequest([]byte(line))
		if resp == nil {
			continue
		}
		if err := enc.Encode(resp); err != nil {
			return err
		}
	}
	return scanner.Err()
}
